// Package updatecheck asks GitHub once a day for the newest release, so the
// admin panel can say that a newer version is out. It runs only for release
// builds and sends nothing but an anonymous request with a User-Agent.
package updatecheck

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Release is the newest release on GitHub.
type Release struct {
	Version string `json:"version"` // the tag, e.g. v0.4.0
	URL     string `json:"url"`     // its release page
}

const (
	firstDelay = 30 * time.Second
	interval   = 24 * time.Hour
	timeout    = 10 * time.Second
)

// Checker keeps the newest release in memory.
type Checker struct {
	Current string // the running version; must be a release tag
	Repo    string // owner/name
	APIBase string // https://api.github.com; a test server in tests
	Client  *http.Client
	Log     *slog.Logger

	mu     sync.Mutex
	latest *Release
}

var ghRepo = regexp.MustCompile(`^https://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+?)/?$`)

// New returns a checker for a build, or nil when this build never checks:
// the version is not a release tag (vX.Y.Z without a pre-release part) or
// the repository is not on github.com.
func New(version, repoURL string, log *slog.Logger) *Checker {
	if _, ok := parse(version); !ok {
		return nil
	}
	m := ghRepo.FindStringSubmatch(repoURL)
	if m == nil {
		return nil
	}
	return &Checker{Current: version, Repo: m[1], APIBase: "https://api.github.com", Client: &http.Client{Timeout: timeout}, Log: log}
}

// Run checks shortly after start, then every 24 hours, until ctx ends.
func (c *Checker) Run(ctx context.Context) {
	t := time.NewTimer(firstDelay)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		c.Check(ctx)
		t.Reset(interval)
	}
}

// Check asks GitHub once. A failure keeps the last good answer.
func (c *Checker) Check(ctx context.Context) {
	r, err := c.fetch(ctx)
	if err != nil {
		c.Log.Debug("update check failed", "err", err)
		return
	}
	c.mu.Lock()
	c.latest = &r
	c.mu.Unlock()
}

func (c *Checker) fetch(ctx context.Context) (Release, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.APIBase+"/repos/"+c.Repo+"/releases/latest", nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("User-Agent", "homelander/"+c.Current)
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := c.Client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("github: %s", res.Status)
	}
	var body struct {
		TagName string `json:"tag_name"`
		HTMLURL string `json:"html_url"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&body); err != nil {
		return Release{}, err
	}
	if _, ok := parse(body.TagName); !ok || !strings.HasPrefix(body.HTMLURL, "https://github.com/") {
		return Release{}, fmt.Errorf("github: unexpected release %q", body.TagName)
	}
	return Release{Version: body.TagName, URL: body.HTMLURL}, nil
}

// Available is the newest release when it is newer than the running one,
// else nil. A nil checker has nothing.
func (c *Checker) Available() *Release {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.latest == nil || !Newer(c.latest.Version, c.Current) {
		return nil
	}
	r := *c.latest
	return &r
}

var semver = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

// parse reads vX.Y.Z; anything else, pre-releases included, is not a release.
func parse(v string) ([3]int, bool) {
	m := semver.FindStringSubmatch(v)
	if m == nil {
		return [3]int{}, false
	}
	var out [3]int
	for i := range out {
		n, err := strconv.Atoi(m[i+1])
		if err != nil {
			return [3]int{}, false
		}
		out[i] = n
	}
	return out, true
}

// Newer reports whether release a is newer than b; false if either is not a
// release tag.
func Newer(a, b string) bool {
	x, ok1 := parse(a)
	y, ok2 := parse(b)
	if !ok1 || !ok2 {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return x[i] > y[i]
		}
	}
	return false
}
