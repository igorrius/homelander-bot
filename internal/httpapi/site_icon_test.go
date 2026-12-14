package httpapi_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
	"testing/fstest"
)

// redPNG is a w×h red PNG.
func redPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.NRGBA{R: 255, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const iconIndex = `<!doctype html><html><head>
    <link rel="icon" href="/favicon.ico" sizes="32x32" />
    <link rel="icon" href="/favicon.svg" type="image/svg+xml" />
    <link rel="apple-touch-icon" href="/apple-touch-icon.png" />
    <link rel="manifest" href="/site.webmanifest" />
  </head><body><div id="root"></div></body></html>`

func TestSiteIcon(t *testing.T) {
	e, tok := adminEnv(t)
	e.static = fstest.MapFS{"index.html": {Data: []byte(iconIndex)}, "favicon.ico": {Data: []byte("default-ico")},
		"apple-touch-icon.png": {Data: []byte("default-apple")}}
	e.rebuild()

	// The default icon: nothing at /site-icon/, the built files elsewhere.
	if r := e.do("GET", "/site-icon/192.png", nil, "", ""); r.Code != 404 {
		t.Fatalf("default /site-icon = %d", r.Code)
	}
	if r := e.do("GET", "/favicon.ico", nil, "", ""); r.Code != 200 || r.Body.String() != "default-ico" {
		t.Fatalf("default favicon = %d %q", r.Code, r.Body)
	}
	for _, p := range []string{"/apple-touch-icon.png", "/apple-touch-icon-precomposed.png"} {
		if r := e.do("GET", p, nil, "", ""); r.Code != 200 || r.Body.String() != "default-apple" {
			t.Fatalf("default %s = %d %q", p, r.Code, r.Body)
		}
	}
	if r := e.do("GET", "/", nil, "", ""); !strings.Contains(r.Body.String(), `href="/favicon.svg"`) {
		t.Fatalf("default index = %s", r.Body)
	}
	if r := e.do("GET", "/api/v1/site", nil, "", ""); r.json()["iconUrl"] != "" {
		t.Fatalf("default iconUrl = %v", r.json()["iconUrl"])
	}

	// Bad pictures.
	if r := uploadFile(e, tok, "/api/v1/admin/site/icon", "file", []byte("plain text")); r.Code != 422 || fieldOf(r, "file") != "type" {
		t.Fatalf("text = %d %s", r.Code, r.Body)
	}
	if r := uploadFile(e, tok, "/api/v1/admin/site/icon", "file", redPNG(t, 32, 32)); r.Code != 422 || fieldOf(r, "file") != "too_small" {
		t.Fatalf("small = %d %s", r.Code, r.Body)
	}

	// A wide picture becomes the icon, fitted into a square.
	r := uploadFile(e, tok, "/api/v1/admin/site/icon", "file", redPNG(t, 200, 100))
	if r.Code != 200 {
		t.Fatalf("upload = %d %s", r.Code, r.Body)
	}
	iconURL, _ := r.json()["iconUrl"].(string)
	if !strings.HasPrefix(iconURL, "/site-icon/192.png?v=") {
		t.Fatalf("iconUrl = %q", iconURL)
	}
	v := strings.TrimPrefix(iconURL, "/site-icon/192.png?v=")
	for _, size := range []int{32, 180, 192, 512} {
		path := "/site-icon/" + itoa(int64(size)) + ".png?v=" + v
		r := e.do("GET", path, nil, "", "")
		if r.Code != 200 || r.Header().Get("Content-Type") != "image/png" || !strings.Contains(r.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("%s = %d %q %q", path, r.Code, r.Header().Get("Content-Type"), r.Header().Get("Cache-Control"))
		}
		img, err := png.Decode(bytes.NewReader(r.Body.Bytes()))
		if err != nil || img.Bounds().Dx() != size || img.Bounds().Dy() != size {
			t.Fatalf("%s: %v %v", path, err, img.Bounds())
		}
		// The top edge is padding: transparent, or white on the Apple icon.
		_, _, _, a := img.At(size/2, 0).RGBA()
		if want := size == 180; (a != 0) != want {
			t.Fatalf("%s: top alpha %d", path, a)
		}
		if _, _, b, _ := img.At(size/2, size/2).RGBA(); b != 0 {
			t.Fatalf("%s: centre is not the picture", path)
		}
	}
	// Reports draw the same icon.
	if img := e.api.Catalog.SiteIconImage(t.Context()); img == nil || img.Bounds().Dx() != 512 {
		t.Fatalf("report icon = %v", img)
	}
	if r := e.do("GET", "/site-icon/64.png", nil, "", ""); r.Code != 404 {
		t.Fatalf("other size = %d", r.Code)
	}
	if r := e.do("GET", "/favicon.ico", nil, "", ""); r.Code != 200 || r.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("favicon = %d %q", r.Code, r.Header().Get("Content-Type"))
	}
	// Apple devices that ask the fixed addresses get the same opaque 180 icon.
	want180 := e.do("GET", "/site-icon/180.png?v="+v, nil, "", "").Body.Bytes()
	for _, p := range []string{"/apple-touch-icon.png", "/apple-touch-icon-precomposed.png"} {
		r := e.do("GET", p, nil, "", "")
		if r.Code != 200 || r.Header().Get("Content-Type") != "image/png" || !bytes.Equal(r.Body.Bytes(), want180) ||
			strings.Contains(r.Header().Get("Cache-Control"), "immutable") {
			t.Fatalf("%s with icon = %d %q %q", p, r.Code, r.Header().Get("Content-Type"), r.Header().Get("Cache-Control"))
		}
	}
	page := e.do("GET", "/admin/site", nil, "", "").Body.String()
	if strings.Contains(page, "/favicon.svg") || strings.Contains(page, "/apple-touch-icon.png") ||
		!strings.Contains(page, `<link rel="apple-touch-icon" href="/site-icon/180.png?v=`+v+`" />`) ||
		!strings.Contains(page, `href="/site-icon/32.png?v=`+v+`"`) || !strings.Contains(page, `rel="manifest"`) {
		t.Fatalf("index with icon = %s", page)
	}
	man := e.do("GET", "/site.webmanifest", nil, "", "").json()
	icons := man["icons"].([]any)
	if icons[0].(map[string]any)["src"] != "/site-icon/192.png?v="+v || icons[1].(map[string]any)["src"] != "/site-icon/512.png?v="+v {
		t.Fatalf("manifest icons = %v", icons)
	}
	if r := e.do("GET", "/api/v1/site", nil, "", ""); r.json()["iconUrl"] != iconURL {
		t.Fatalf("public iconUrl = %v", r.json()["iconUrl"])
	}
	// A new icon gets a new version; the old address is no longer cached for long.
	r = uploadFile(e, tok, "/api/v1/admin/site/icon", "file", redPNG(t, 100, 100))
	if r.Code != 200 || r.json()["iconUrl"] == iconURL {
		t.Fatalf("second upload = %d %v", r.Code, r.json()["iconUrl"])
	}
	if r := e.do("GET", "/site-icon/192.png?v="+v, nil, "", ""); strings.Contains(r.Header().Get("Cache-Control"), "immutable") {
		t.Fatalf("stale version cached as immutable")
	}

	// Back to the default.
	r = e.do("DELETE", "/api/v1/admin/site/icon", nil, tok, "")
	if r.Code != 200 || r.json()["iconUrl"] != "" {
		t.Fatalf("reset = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/site-icon/192.png", nil, "", ""); r.Code != 404 {
		t.Fatalf("after reset = %d", r.Code)
	}
	if r := e.do("GET", "/favicon.ico", nil, "", ""); r.Body.String() != "default-ico" {
		t.Fatalf("favicon after reset = %q", r.Body)
	}
	if r := e.do("GET", "/apple-touch-icon-precomposed.png", nil, "", ""); r.Body.String() != "default-apple" {
		t.Fatalf("apple icon after reset = %q", r.Body)
	}
	if img := e.api.Catalog.SiteIconImage(t.Context()); img != nil {
		t.Fatal("report icon after reset")
	}
	audit := e.do("GET", "/api/v1/admin/audit", nil, tok, "").Body.String()
	if strings.Count(audit, "site.icon_set") != 2 || strings.Count(audit, "site.icon_reset") != 1 {
		t.Fatalf("audit = %s", audit)
	}
}
