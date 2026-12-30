// Package httpapi serves the JSON API, the health check and the web app.
package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/klauspost/compress/gzhttp"
	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/buildinfo"
	"github.com/igorrius/homelander-bot/internal/config"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/obs"
)

// Deps are the server's collaborators.
type Deps struct {
	DB     *sql.DB
	I18n   *i18n.Bundle
	Log    *slog.Logger
	Static fs.FS
}

// Server routes requests to the API, the health check and the web app.
type Server struct {
	cfg    config.Config
	deps   Deps
	api    *http.ServeMux
	spa    http.Handler
	mounts map[string]http.Handler
	// prefixes serve every path under a prefix (page files under /site/).
	prefixes []prefixMount
	auth     Authenticator
	spaMeta  SPAMeta
	// spaIcon gives the community icon's version, "" for the default icon.
	spaIcon  func(ctx context.Context) string
	spaHead  SPAHead
	requests metric.Float64Histogram // nil until Instrument
}

// Instrument makes the server's instruments from m: requests by method,
// route and status, and how long they took. Call it before Handler.
func (s *Server) Instrument(m metric.Meter) {
	s.requests = obs.Must(obs.Meter(m).Float64Histogram("http.server.request.duration", metric.WithUnit("s"),
		metric.WithDescription("HTTP requests by method, route and status, and how long each took."), obs.Seconds))
}

// New builds a server. API routes are registered later on API().
func New(cfg config.Config, d Deps) *Server {
	if d.Log == nil {
		d.Log = slog.Default()
	}
	s := &Server{cfg: cfg, deps: d, api: http.NewServeMux(), mounts: map[string]http.Handler{}}
	s.spa = newSPA(d.Static, func() SPAMeta { return s.spaMeta }, func() func(context.Context) string { return s.spaIcon },
		func() SPAHead { return s.spaHead })
	return s
}

// SetSPAMeta sets the link-preview title and description of /p/<slug> pages.
func (s *Server) SetSPAMeta(f SPAMeta) { s.spaMeta = f }

// API returns the mux for JSON routes. Patterns are full paths, e.g.
// "POST /api/v1/register".
func (s *Server) API() *http.ServeMux { return s.api }

// Mount serves h at exactly path (e.g. the Telegram webhook). Other paths
// under /telegram/ answer 404 instead of the web app.
func (s *Server) Mount(path string, h http.Handler) { s.mounts[path] = h }

type prefixMount struct {
	prefix string
	h      http.Handler
}

// MountPrefix serves h at every path that starts with prefix, ahead of the
// web app.
func (s *Server) MountPrefix(prefix string, h http.Handler) {
	s.prefixes = append(s.prefixes, prefixMount{prefix, h})
}

func (s *Server) prefix(p string) string {
	for _, m := range s.prefixes {
		if strings.HasPrefix(p, m.prefix) {
			return m.prefix
		}
	}
	return ""
}

func (s *Server) prefixHandler(p string) http.Handler {
	for _, m := range s.prefixes {
		if strings.HasPrefix(p, m.prefix) {
			return m.h
		}
	}
	return nil
}

// Handler returns the server's root handler with middleware applied.
func (s *Server) Handler() http.Handler {
	root := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/healthz":
			setRoute(r, p)
			s.healthz(w, r)
		case p == "/api" || strings.HasPrefix(p, "/api/"):
			s.serveAPI(w, r)
		case strings.HasPrefix(p, "/telegram/"):
			// The webhook's path is a secret: it never becomes a label.
			setRoute(r, "/telegram/")
			if s.mounts[p] != nil {
				s.mounts[p].ServeHTTP(w, r)
			} else {
				http.NotFound(w, r)
			}
		case s.mounts[p] != nil:
			setRoute(r, p)
			s.mounts[p].ServeHTTP(w, r)
		case s.prefixHandler(p) != nil:
			setRoute(r, s.prefix(p))
			s.prefixHandler(p).ServeHTTP(w, r)
		default:
			setRoute(r, "app")
			s.spa.ServeHTTP(w, r)
		}
	})
	return securityHeaders(logRequests(s.deps.Log, s.measure(recoverPanics(s.deps.Log, compress(root)))))
}

// compress gzips text responses (pages, scripts, styles, JSON, SVG) for
// clients that accept it, so an install without a compressing proxy in front
// still sends small responses. Images, fonts and archives are packed already;
// event streams are flushed piece by piece: both go as they are.
var compress = func() func(http.Handler) http.HandlerFunc {
	w, err := gzhttp.NewWrapper(gzhttp.EnableZstd(false), gzhttp.ContentTypeFilter(compressible))
	if err != nil {
		panic(err)
	}
	return w
}()

func compressible(ct string) bool {
	ct = strings.ToLower(strings.TrimSpace(ct))
	if strings.HasPrefix(ct, "text/") {
		return !strings.HasPrefix(ct, "text/event-stream")
	}
	for _, s := range []string{"json", "javascript", "xml", "wasm"} {
		if strings.Contains(ct, s) {
			return true
		}
	}
	return false
}

// buildHeader names the running build in every answer to the web app.
const buildHeader = "X-Homelander-Build"

func (s *Server) serveAPI(w http.ResponseWriter, r *http.Request) {
	// Handler only tells whether a route matches; ServeHTTP is what fills in
	// r.Pattern and the path values the route's handler reads.
	_, pattern := s.api.Handler(r)
	if pattern == "" {
		setRoute(r, "/api/ (no route)")
		WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	// "GET /api/v1/users/{id}": the method is a label of its own.
	if _, route, ok := strings.Cut(pattern, " "); ok {
		pattern = route
	}
	setRoute(r, pattern)
	if strings.HasPrefix(r.URL.Path, HooksPath) || strings.HasPrefix(r.URL.Path, DocumentUploadsPath) || strings.HasPrefix(r.URL.Path, ExtPath) {
		// A token, not a session: no cookie is read and no CSRF header asked for.
		s.api.ServeHTTP(w, r)
		return
	}
	// An open page compares it with the build it was loaded from (web/src/lib/release.ts).
	if b := strings.TrimSpace(buildinfo.Version + " " + buildinfo.FullCommit()); b != "" {
		w.Header().Set(buildHeader, b)
	}
	r, ok := s.prepareAPI(w, r)
	if !ok {
		return
	}
	s.api.ServeHTTP(w, r)
}

func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if s.deps.DB == nil || s.deps.DB.PingContext(ctx) != nil {
		WriteJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
		return
	}
	WriteJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// WriteJSON writes v as JSON with the given status.
func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// WriteError writes {"error":{"code":code}} with the given status.
func WriteError(w http.ResponseWriter, status int, code string) {
	WriteJSON(w, status, map[string]any{"error": map[string]string{"code": code}})
}
