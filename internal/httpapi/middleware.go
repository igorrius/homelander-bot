package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
)

const contentSecurityPolicy = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; " +
	"frame-ancestors 'none'; base-uri 'none'; form-action 'self'"

// registerCSP lets Telegram Web show the registration form as a Mini App in
// its frame; the mobile and desktop apps open it in a web view, which needs nothing.
// A module's form or page opened from the bot (/tg/form/<key>, /tg/page/<key>) is a Mini App too. No other page may
// be framed.
const registerCSP = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; " +
	"frame-ancestors 'self' https://web.telegram.org; base-uri 'none'; form-action 'self'"

// signWorkerCSP is the policy of the script that signs with a person's key file (web/src/lib/kep/kep.worker.ts). A
// worker has its own script's policy, not the page's: only here may WebAssembly be compiled (the signing engine), and
// nothing here may connect anywhere, so the code that holds the key and its password cannot send them.
const signWorkerCSP = "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'"

// signWorkerPath starts the path of the built worker script: Vite adds a hash of its content.
const signWorkerPath = "/assets/kep.worker-"

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		if r.URL.Path == "/register" || strings.HasPrefix(r.URL.Path, "/tg/form/") || strings.HasPrefix(r.URL.Path, "/tg/page/") {
			h.Set("Content-Security-Policy", registerCSP)
		} else if strings.HasPrefix(r.URL.Path, signWorkerPath) {
			h.Set("Content-Security-Policy", signWorkerCSP)
		} else {
			h.Set("Content-Security-Policy", contentSecurityPolicy)
		}
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	if r.status == 0 {
		r.status = code
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.ResponseWriter.Write(b)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// Flush passes a flush on, for streamed answers (the metrics dashboard's
// event stream asks for an http.Flusher).
func (r *statusRecorder) Flush() {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	_ = http.NewResponseController(r.ResponseWriter).Flush()
}

func logRequests(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w}
		next.ServeHTTP(rec, r)
		log.Debug("http request", "method", r.Method, "path", r.URL.Path,
			"status", rec.status, "duration", time.Since(start))
	})
}

func recoverPanics(log *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				if err, ok := p.(error); ok && errors.Is(err, http.ErrAbortHandler) {
					panic(p)
				}
				log.Error("panic in handler", "method", r.Method, "path", r.URL.Path, "panic", p)
				WriteError(w, http.StatusInternalServerError, "internal")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// routeKey holds the route of a request for its metrics: a pattern such as
// /api/v1/users/{id}, never the raw path, so labels stay few and carry no ids.
type routeKey struct{}

func setRoute(r *http.Request, route string) {
	if p, ok := r.Context().Value(routeKey{}).(*string); ok {
		*p = route
	}
}

var knownMethods = map[string]bool{http.MethodGet: true, http.MethodHead: true, http.MethodPost: true, http.MethodPut: true,
	http.MethodPatch: true, http.MethodDelete: true, http.MethodOptions: true}

// measure records every request's duration with its method, route and status.
func (s *Server) measure(next http.Handler) http.Handler {
	if s.requests == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		route := "other"
		r = r.WithContext(context.WithValue(r.Context(), routeKey{}, &route))
		rec := &statusRecorder{ResponseWriter: w}
		defer func() {
			method := r.Method
			if !knownMethods[method] {
				method = "_OTHER"
			}
			status := rec.status
			if status == 0 {
				status = http.StatusOK
			}
			s.requests.Record(context.Background(), time.Since(start).Seconds(), metric.WithAttributes(
				attribute.String("http.request.method", method), attribute.String("http.route", route),
				attribute.Int("http.response.status_code", status)))
		}()
		next.ServeHTTP(rec, r)
	})
}
