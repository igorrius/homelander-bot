package domain_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const webhookSource = `
export function on_event(e) {
  const s = homelander.settings.get();
  const out = {};
  out.signed = homelander.http.send({url: "https://hooks.example.com/hook", body: {power: "on"}, sign: "secret"});
  homelander.http.send({url: "https://hooks.example.com/flaky", method: "PUT", body: "plain",
    headers: {"X-Homelander-Signature": "forged", "Authorization": "Bearer t"}});
  homelander.http.send({url: "https://hooks.example.com/gone"});
  for (const [k, r] of [["host", {url: "https://other.example.com/"}], ["sign", {url: "https://hooks.example.com/hook", sign: "name"}],
      ["method", {url: "https://hooks.example.com/hook", method: "HEAD"}]]) {
    try { homelander.http.send(r); out[k] = "queued"; } catch (err) { out[k] = err.code; }
  }
  homelander.kv.set("out", out);
  if (s.fail) {
    homelander.http.send({url: "https://hooks.example.com/hook", body: {never: true}});
    throw new Error("boom");
  }
}`

type hookCall struct {
	path, method, body, delivery, ts, sig, auth string
}

func TestModuleHTTPSend(t *testing.T) {
	t.Parallel()
	var (
		mu    sync.Mutex
		calls []hookCall
		flaky int
	)
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, hookCall{path: r.URL.Path, method: r.Method, body: string(b), delivery: r.Header.Get(domain.ModuleSendDelivery),
			ts: r.Header.Get(domain.ModuleSendTimestamp), sig: r.Header.Get(domain.ModuleSendSignature), auth: r.Header.Get("Authorization")})
		switch r.URL.Path {
		case "/hook":
			w.WriteHeader(http.StatusNoContent)
		case "/flaky":
			if flaky++; flaky == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
			}
		case "/gone":
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "no such hook")
		}
	}))
	defer srv.Close()
	e, rt := moduleEnv(t)
	rt.HTTP = tlsClient(srv)
	m := manifest("hooks", []string{"install", "settings.changed"}, []string{"hooks.*"}, nil)
	m.HTTP = []string{"hooks.example.com"}
	m.Settings.Fields = []domain.ModuleSettingField{
		{Key: "secret", Type: domain.SettingSecret, Label: map[string]string{"en": "Secret"}},
		{Key: "name", Type: domain.SettingText, Label: map[string]string{"en": "Name"}},
		{Key: "fail", Type: domain.SettingBool, Label: map[string]string{"en": "Fail"}},
	}
	install(t, rt, m, webhookSource)
	drain(t, rt)
	pending := func() int {
		t.Helper()
		n, err := e.r.InstalledModules.SendCount(ctx, "hooks")
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	// A new module is in shadow mode: its requests are logged, not sent.
	if n := pending(); n != 0 {
		t.Fatalf("shadow mode queued %d", n)
	}
	if l := logs(t, rt, "hooks"); !strings.Contains(l, "shadow mode: would send POST https://hooks.example.com/hook") {
		t.Errorf("log:\n%s", l)
	}
	if _, err := rt.SetShadow(ctx, "hooks", false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SaveSettings(ctx, "hooks", raw(`{"secret":"s3cret"}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	want := `{"signed":{"id":1,"queued":true},"host":"forbidden","sign":"invalid","method":"invalid"}`
	if got := kv(t, e, "hooks", "out"); got != want {
		t.Errorf("out = %s\nwant %s\nlog:\n%s", got, want, logs(t, rt, "hooks"))
	}
	if n := pending(); n != 3 {
		t.Fatalf("pending = %d, want 3", n)
	}
	if _, err := rt.SendOnce(ctx); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(calls) != 3 {
		t.Fatalf("calls = %+v", calls)
	}
	hook := calls[0]
	if hook.method != http.MethodPost || hook.body != `{"power":"on"}` || hook.delivery != "1" ||
		hook.sig != domain.ModuleSendSign("s3cret", hook.ts, []byte(hook.body)) || hook.ts == "" {
		t.Errorf("signed call = %+v", hook)
	}
	if f := calls[1]; f.method != http.MethodPut || f.body != "plain" || f.sig != "" || f.auth != "Bearer t" {
		t.Errorf("flaky call = %+v", f)
	}
	mu.Unlock()
	// /gone answered 404: given up at once; /flaky answered 503: tried again in a minute.
	if n := pending(); n != 1 {
		t.Errorf("pending after one round = %d", n)
	}
	l := logs(t, rt, "hooks")
	for _, s := range []string{"sent POST https://hooks.example.com/hook: 204", "gave up sending POST https://hooks.example.com/gone after 1 attempts",
		"no such hook", "sending PUT https://hooks.example.com/flaky failed, next try in 1m0s"} {
		if !strings.Contains(l, s) {
			t.Errorf("log lacks %q:\n%s", s, l)
		}
	}
	if n, _ := rt.SendOnce(ctx); n != 0 {
		t.Errorf("sent %d before its time", n)
	}
	e.clock.Advance(time.Minute)
	if n, err := rt.SendOnce(ctx); n != 1 || err != nil {
		t.Fatalf("retry = %d, %v", n, err)
	}
	mu.Lock()
	if len(calls) != 4 || calls[3].delivery != calls[1].delivery {
		t.Errorf("retry calls = %+v", calls)
	}
	mu.Unlock()
	if n := pending(); n != 0 {
		t.Errorf("pending after the retry = %d", n)
	}

	// A run that fails sends nothing: the requests go with its transaction.
	if _, err := rt.SaveSettings(ctx, "hooks", raw(`{"fail":true}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if n := pending(); n != 0 {
		t.Errorf("a failed run queued %d", n)
	}
}

func TestModuleTestRecordsHTTPSend(t *testing.T) {
	t.Parallel()
	_, rt := moduleEnv(t)
	m := manifest("hooks", []string{"install"}, []string{"hooks.*"}, nil)
	m.HTTP = []string{"hooks.example.com"}
	if _, err := rt.SaveDraft(ctx, m, `export function on_event() { homelander.http.send({url: "https://hooks.example.com/x", body: {a: 1}}); }`, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	res, err := rt.TestDraft(ctx, "hooks", domain.ModuleTestScenario{Events: []domain.ModuleTestEvent{{Type: "install"}}})
	if err != nil || !res.Passed || len(res.Actions) != 1 || res.Actions[0].Call != "http.send" {
		t.Fatalf("test = %+v, %v", res, err)
	}
}

// TestModuleLocalNetworkCalls: a module reaches a device in the building only
// once an admin lists its address too.
func TestModuleLocalNetworkCalls(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "lamp "+r.Method)
	}))
	defer srv.Close()
	e, rt := moduleEnv(t)
	dial := &net.Dialer{}
	rt.LocalHTTP = &http.Client{Transport: &http.Transport{DialContext: func(c context.Context, network, _ string) (net.Conn, error) {
		return dial.DialContext(c, network, srv.Listener.Addr().String())
	}}}
	m := manifest("lamp", []string{"install", "settings.changed"}, []string{"lamp.*"}, nil)
	m.HTTP = []string{"192.168.1.20:8123"}
	m.Settings.Fields = []domain.ModuleSettingField{{Key: "n", Type: domain.SettingNumber, Label: map[string]string{"en": "N"}}}
	install(t, rt, m, `
export function on_event() {
  try { homelander.kv.set("out", homelander.http.fetch("http://192.168.1.20:8123/api").body); } catch (err) { homelander.kv.set("out", err.code); }
}`)
	drain(t, rt)
	if got := kv(t, e, "lamp", "out"); got != `"invalid"` {
		t.Errorf("before the admin allows it = %s", got)
	}
	if _, err := rt.SaveLocalNetwork(ctx, domain.ModuleLocalNetwork{Hosts: []string{"192.168.1.20:8123"}}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SaveSettings(ctx, "lamp", raw(`{"n":1}`), domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	drain(t, rt)
	if got := kv(t, e, "lamp", "out"); got != `"lamp GET"` {
		t.Errorf("once allowed = %s\n%s", got, logs(t, rt, "lamp"))
	}
	if _, err := rt.SaveLocalNetwork(ctx, domain.ModuleLocalNetwork{Hosts: []string{"127.0.0.1:8123"}}, domain.Actor{}); err == nil {
		t.Error("the server itself was allowed")
	}
}
