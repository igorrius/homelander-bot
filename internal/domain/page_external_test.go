package domain

import (
	"errors"
	"testing"
)

func TestExternalResources(t *testing.T) {
	for page, want := range map[string]string{
		`<a href="https://example.org">site</a><img src="/api/v1/assets/1"><script>fetch("/api")</script>`: "",
		`<script src="https://cdn.example.com/x.js"></script>`:                                             "https://cdn.example.com/x.js",
		`<link rel="stylesheet" href="//fonts.example.com/css">`:                                           "//fonts.example.com/css",
		`<link rel="canonical" href="https://example.org/">`:                                               "",
		`<img srcset="/a.png 1x, https://img.example.com/b.png 2x">`:                                       "https://img.example.com/b.png",
		`<div style="background:url('https://x.example/p.png')"></div>`:                                    "https://x.example/p.png",
		`<style>@import "https://x.example/a.css"; body{}</style>`:                                         "https://x.example/a.css",
		`<iframe src="HTTPS://tracker.example"></iframe>`:                                                  "HTTPS://tracker.example",
		`<style>body{background:url(data:image/png;base64,AA==)}</style>`:                                  "",
	} {
		if got := externalInHTML([]byte(page)); got != want {
			t.Errorf("%s: got %q, want %q", page, got, want)
		}
	}
	err := checkExternal(map[string][]byte{"index.html": []byte(`<p>ok</p>`), "a.css": []byte(`@font-face{src:url(https://f.example/f.woff2)}`)})
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Fields["files"] != "external_resource" || ve.Details["path"] != "a.css" {
		t.Errorf("css = %v", err)
	}
}
