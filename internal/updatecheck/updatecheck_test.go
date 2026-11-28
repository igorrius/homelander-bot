package updatecheck

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestNewer(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"v0.4.0", "v0.3.9", true},
		{"v0.3.10", "v0.3.9", true},
		{"v1.0.0", "v0.99.99", true},
		{"v0.3.1", "v0.3.1", false},
		{"v0.3.0", "v0.3.1", false},
		{"v0.4.0-rc.1", "v0.3.1", false},
		{"v0.4.0", "v0.4.0-rc.1", false},
		{"v0.4.0", "", false},
		{"0.4.0", "v0.3.0", false},
	} {
		if got := Newer(tt.a, tt.b); got != tt.want {
			t.Errorf("Newer(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestNewOnlyForReleaseBuildsOnGitHub(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	for _, tt := range []struct{ version, repo string }{
		{"", "https://github.com/igorrius/homelander-bot"},
		{"45b60a6", "https://github.com/igorrius/homelander-bot"},
		{"v0.4.0-rc.1", "https://github.com/igorrius/homelander-bot"},
		{"v0.4.0", "https://gitlab.com/someone/fork"},
		{"v0.4.0", "https://github.com/igorrius"},
	} {
		if c := New(tt.version, tt.repo, log); c != nil {
			t.Errorf("New(%q, %q) = %+v, want nil", tt.version, tt.repo, c)
		}
	}
	c := New("v0.4.0", "https://github.com/igorrius/homelander-bot/", log)
	if c == nil || c.Repo != "igorrius/homelander-bot" {
		t.Fatalf("New = %+v", c)
	}
	var none *Checker
	if none.Available() != nil {
		t.Error("nil checker has an update")
	}
}

func TestCheck(t *testing.T) {
	var status atomic.Int32
	status.Store(200)
	tag := atomic.Value{}
	tag.Store("v0.5.0")
	var ua, path atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ua.Store(r.Header.Get("User-Agent"))
		path.Store(r.URL.Path)
		w.WriteHeader(int(status.Load()))
		_, _ = io.WriteString(w, `{"tag_name":"`+tag.Load().(string)+`","html_url":"https://github.com/o/r/releases/tag/`+tag.Load().(string)+`","body":"ignored"}`)
	}))
	defer srv.Close()
	c := New("v0.4.1", "https://github.com/o/r", slog.New(slog.NewTextHandler(io.Discard, nil)))
	c.APIBase, c.Client = srv.URL, srv.Client()
	ctx := context.Background()

	if c.Available() != nil {
		t.Fatal("update before any check")
	}
	c.Check(ctx)
	got := c.Available()
	if got == nil || got.Version != "v0.5.0" || got.URL != "https://github.com/o/r/releases/tag/v0.5.0" {
		t.Fatalf("Available = %+v", got)
	}
	if ua.Load() != "homelander/v0.4.1" || path.Load() != "/repos/o/r/releases/latest" {
		t.Errorf("request: UA %q, path %q", ua.Load(), path.Load())
	}

	// An error keeps the last good answer.
	status.Store(500)
	c.Check(ctx)
	if got := c.Available(); got == nil || got.Version != "v0.5.0" {
		t.Fatalf("after error: %+v", got)
	}

	// The same or an older release is no update; a junk tag is ignored.
	status.Store(200)
	tag.Store("v0.4.1")
	c.Check(ctx)
	if got := c.Available(); got != nil {
		t.Fatalf("same version: %+v", got)
	}
	tag.Store("nightly")
	c.Check(ctx)
	if got := c.Available(); got != nil {
		t.Fatalf("junk tag: %+v", got)
	}
}
