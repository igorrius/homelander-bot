package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// HTTP guards of http.fetch.
const (
	moduleFetchPerRun   = 5
	moduleFetchTimeout  = 10 * time.Second
	moduleFetchMaxBody  = 512 << 10
	moduleFetchMaxSend  = 256 << 10
	moduleFetchRedirect = 3
)

var moduleFetchMethods = []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// moduleFetchReq is what a module asks http.fetch for.
type moduleFetchReq struct {
	URL     string            `json:"url"`
	Method  string            `json:"method"`
	Headers map[string]string `json:"headers"`
	// Body is a string sent as is, or anything else sent as JSON.
	Body    json.RawMessage `json:"body"`
	Timeout float64         `json:"timeout"` // seconds, at most 10
}

// moduleFetchResp is what the module gets back.
type moduleFetchResp struct {
	Status  int               `json:"status"`
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
	// JSON is the body parsed, when it is JSON.
	JSON json.RawMessage `json:"json,omitempty"`
}

// ModuleTestHTTP is an answer a test scenario gives to the module's requests
// whose URL starts with URL (and with this method, when set).
type ModuleTestHTTP struct {
	URL     string            `json:"url"`
	Method  string            `json:"method,omitempty"`
	Status  int               `json:"status,omitempty"` // default 200
	Headers map[string]string `json:"headers,omitempty"`
	// Body is a string, or JSON sent as JSON.
	Body json.RawMessage `json:"body,omitempty"`
}

// errPrivateAddress refuses a connection to an address inside the server's
// own networks: a module talks to the internet only.
var errPrivateAddress = errors.New("not a public address")

// errNotLocal refuses a local network connection to an address outside it,
// or to the server itself.
var errNotLocal = errors.New("not a local address")

// notPublic are ranges IsGlobalUnicast and IsPrivate let through that are
// not the public internet: shared, reserved and special-purpose IPv4
// (RFC 6890), and IPv6 ranges that carry an IPv4 address a gateway would
// reach for us (NAT64, 6to4, Teredo, IPv4-compatible) or are only for
// documentation.
var notPublic = func() []netip.Prefix {
	var out []netip.Prefix
	for _, p := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15",
		"198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"::/96", "64:ff9b::/96", "64:ff9b:1::/48", "2001::/32", "2001:db8::/32", "2002::/16", "100::/64",
	} {
		out = append(out, netip.MustParsePrefix(p))
	}
	return out
}()

func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	for _, p := range notPublic {
		if p.Contains(a) {
			return false
		}
	}
	return true
}

// moduleHTTPClient is the default client of http.fetch: direct (no proxy),
// and refusing every address that is not public, after DNS too.
func moduleHTTPClient() *http.Client {
	d := &net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
		ap, err := netip.ParseAddrPort(address)
		if err != nil || !publicAddr(ap.Addr()) {
			return errPrivateAddress
		}
		return nil
	}}
	return &http.Client{Transport: &http.Transport{Proxy: nil, DialContext: d.DialContext, ForceAttemptHTTP2: true,
		TLSHandshakeTimeout: 5 * time.Second, MaxIdleConns: 20, IdleConnTimeout: 90 * time.Second}}
}

func (r *ModuleRuntime) httpClient() *http.Client {
	r.httpOnce.Do(func() {
		if r.HTTP == nil {
			r.HTTP = moduleHTTPClient()
		}
	})
	return r.HTTP
}

// allowedURL checks that a URL is https on the default port to a host the
// manifest lists, or, when local lists it as an address in the building an
// admin allowed, http or https to it on any port. It also says which.
func allowedURL(m ModuleManifest, local []string, raw string) (*url.URL, bool, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || u.User != nil {
		return nil, false, modrt.Refuse("invalid", "%q is not an https:// URL", raw)
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if matchLocal(m.HTTP, host, port, u.Scheme) && matchLocal(local, host, port, u.Scheme) {
		return u, true, nil
	}
	if u.Scheme != "https" {
		return nil, false, modrt.Refuse("invalid", "%q is not an https:// URL", raw)
	}
	if port != "" && port != "443" {
		return nil, false, modrt.Refuse("forbidden", "only the default https port, unless an admin lists %s under the local network", u.Host)
	}
	if slices.Contains(m.HTTP, host) {
		return u, false, nil // the public client refuses a private address
	}
	return nil, false, modrt.Refuse("forbidden", "the manifest does not let the module call %s (http)", host)
}

// target checks a module's URL and returns the client to call it with:
// the public one, or the local network's one for an address an admin
// allowed. Redirects stay on hosts the module may call, on the same side.
func (r *ModuleRuntime) target(ctx context.Context, m ModuleManifest, raw string) (*url.URL, *http.Client, error) {
	ln, err := r.LocalNetwork(ctx)
	if err != nil {
		return nil, nil, err
	}
	u, local, err := allowedURL(m, ln.Hosts, raw)
	if err != nil {
		return nil, nil, err
	}
	c := *r.httpClient()
	if local {
		c = *r.localClient()
	}
	c.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= moduleFetchRedirect {
			return errors.New("too many redirects")
		}
		_, l, err := allowedURL(m, ln.Hosts, next.URL.String())
		if err == nil && l != local {
			return modrt.Refuse("forbidden", "a redirect between the local network and the internet")
		}
		return err
	}
	return u, &c, nil
}

func (req moduleFetchReq) body() ([]byte, string, error) {
	if len(req.Body) == 0 || string(req.Body) == "null" {
		return nil, "", nil
	}
	var s string
	if json.Unmarshal(req.Body, &s) == nil {
		return []byte(s), "text/plain; charset=utf-8", nil
	}
	return req.Body, "application/json", nil
}

// httpFetch makes one HTTPS request to a host the manifest lists. Its time
// is not counted against the module's time limit; it has its own.
func (run *moduleRun) httpFetch(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var req moduleFetchReq
	if err := arg(args, 0, &req); err != nil {
		return nil, err
	}
	if req.Method == "" {
		req.Method = http.MethodGet
	}
	req.Method = strings.ToUpper(req.Method)
	if !slices.Contains(moduleFetchMethods, req.Method) {
		return nil, modrt.Refuse("invalid", "method %s is not one of %s", req.Method, strings.Join(moduleFetchMethods, ", "))
	}
	u, client, err := run.rt.target(ctx, run.mod.Manifest, req.URL)
	if err != nil {
		return nil, err
	}
	body, ctype, err := req.body()
	if err != nil {
		return nil, err
	}
	if len(body) > moduleFetchMaxSend {
		return nil, modrt.Refuse("too_large", "a request body is at most %d KiB", moduleFetchMaxSend>>10)
	}
	if run.fetches >= moduleFetchPerRun {
		return nil, modrt.Refuse("limit", "at most %d requests per event", moduleFetchPerRun)
	}
	if run.dry {
		ln, err := run.rt.LocalNetwork(ctx)
		if err != nil {
			return nil, err
		}
		// A device may act on any request, a site only on one that is not a read.
		_, local, err := allowedURL(run.mod.Manifest, ln.Hosts, req.URL)
		if err != nil {
			return nil, err
		}
		if local || (req.Method != http.MethodGet && req.Method != http.MethodHead) {
			run.blocked = req.Method + " " + u.Host
			return nil, modrt.Refuse("shadow", "called from shadow mode or a test: %s was not sent", run.blocked)
		}
	}
	run.fetches++
	if run.test != nil {
		if mock, found := run.test.mock(req.Method, u.String()); found {
			return ok(mock)
		}
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			return nil, modrt.Refuse("test_needs_mock", "a test does not send %s requests: give the answer in the scenario's http", req.Method)
		}
	}
	timeout := moduleFetchTimeout
	if req.Timeout > 0 && time.Duration(req.Timeout*float64(time.Second)) < timeout {
		timeout = time.Duration(req.Timeout * float64(time.Second))
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	hr, err := http.NewRequestWithContext(cctx, req.Method, u.String(), bytes.NewReader(body))
	if err != nil {
		return nil, modrt.Refuse("invalid", "bad request")
	}
	for k, v := range req.Headers {
		switch strings.ToLower(k) {
		case "host", "connection", "content-length", "transfer-encoding", "proxy-authorization", "cookie":
			continue
		}
		hr.Header.Set(k, v)
	}
	if ctype != "" && hr.Header.Get("Content-Type") == "" {
		hr.Header.Set("Content-Type", ctype)
	}
	hr.Header.Set("User-Agent", "Homelander-module/"+run.mod.Code)
	resp, err := client.Do(hr)
	if err != nil {
		var rf *modrt.Refusal
		if errors.As(err, &rf) {
			return nil, rf
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return nil, modrt.Refuse("timeout", "%s did not answer in %s", u.Hostname(), timeout)
		}
		if errors.Is(err, errPrivateAddress) {
			return nil, modrt.Refuse("forbidden", "%s is not a public address", u.Hostname())
		}
		if errors.Is(err, errNotLocal) {
			return nil, modrt.Refuse("forbidden", "%s is not an address in the local network", u.Hostname())
		}
		return nil, modrt.Refuse("http_failed", "%s: %s", u.Hostname(), shortNetErr(err))
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, moduleFetchMaxBody+1))
	if err != nil {
		return nil, modrt.Refuse("http_failed", "%s: reading the answer: %s", u.Hostname(), shortNetErr(err))
	}
	if len(data) > moduleFetchMaxBody {
		return nil, modrt.Refuse("too_large", "the answer is larger than %d KiB", moduleFetchMaxBody>>10)
	}
	out := moduleFetchResp{Status: resp.StatusCode, Headers: map[string]string{}}
	for _, h := range []string{"Content-Type", "Content-Length", "Last-Modified", "ETag", "Date", "Location"} {
		if v := resp.Header.Get(h); v != "" {
			out.Headers[strings.ToLower(h)] = v
		}
	}
	out.fill(data)
	return ok(out)
}

// fill sets the body, and the parsed JSON when the body is JSON.
func (o *moduleFetchResp) fill(data []byte) {
	if !utf8.Valid(data) {
		o.Body = strings.ToValidUTF8(string(data), "�")
		return
	}
	o.Body = string(data)
	if t := bytes.TrimSpace(data); len(t) > 0 && (t[0] == '{' || t[0] == '[') && json.Valid(t) {
		o.JSON = t
	}
}

func shortNetErr(err error) string {
	var ue *url.Error
	if errors.As(err, &ue) {
		err = ue.Err
	}
	s := err.Error()
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// mock answers a test's request from the scenario.
func (t *moduleTest) mock(method, u string) (moduleFetchResp, bool) {
	for _, m := range slices.Concat(t.evHTTP, t.http) {
		if !strings.HasPrefix(u, m.URL) || (m.Method != "" && !strings.EqualFold(m.Method, method)) {
			continue
		}
		out := moduleFetchResp{Status: m.Status, Headers: map[string]string{}}
		if out.Status == 0 {
			out.Status = http.StatusOK
		}
		for k, v := range m.Headers {
			out.Headers[strings.ToLower(k)] = v
		}
		var s string
		if len(m.Body) > 0 && json.Unmarshal(m.Body, &s) != nil {
			s = string(m.Body)
			if out.Headers["content-type"] == "" {
				out.Headers["content-type"] = "application/json"
			}
		}
		out.fill([]byte(s))
		return out, true
	}
	return moduleFetchResp{}, false
}

// fetchSummary is what a test records of a request: not the whole answer.
func fetchSummary(result json.RawMessage) json.RawMessage {
	var r moduleFetchResp
	if json.Unmarshal(result, &r) != nil {
		return nil
	}
	return mustJSON(map[string]any{"status": r.Status, "bytes": len(r.Body)})
}
