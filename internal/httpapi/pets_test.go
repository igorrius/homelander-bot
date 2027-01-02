package httpapi_test

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
)

func (e *apiEnv) petPhoto(tok string) int64 {
	e.t.Helper()
	var pic, body bytes.Buffer
	if err := png.Encode(&pic, image.NewGray(image.Rect(0, 0, 8, 8))); err != nil {
		e.t.Fatal(err)
	}
	mw := multipart.NewWriter(&body)
	f, _ := mw.CreateFormFile("file", "dog.png")
	_, _ = f.Write(pic.Bytes())
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/me/pets/photo", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
	req.RemoteAddr = "10.8.0.3:1"
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	r := resp{rec, e.t}
	if r.Code != 201 {
		e.t.Fatalf("photo = %d %s", r.Code, r.Body)
	}
	return int64(r.json()["photoId"].(float64))
}

func TestPetsHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	e.api.Runtime = &domain.ModuleRuntime{Files: e.api.Pets.Files}
	e.rebuild()
	a := e.login(e.mkResident("+380500000001", e.apt(e.house, 1), func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Koval" }))
	b := e.login(e.mkResident("+380500000002", e.apt(e.house, 2), func(u *domain.User) { u.FirstName, u.LastName = "Petro", "Marchuk" }))
	if r := e.do("GET", "/api/v1/me/pets", nil, a, ""); r.Code != 404 || r.errCode() != "module_disabled" {
		t.Fatalf("off = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", "/api/v1/admin/modules/pets", map[string]any{"enabled": true}, tok, ""); r.Code != 200 {
		t.Fatalf("turn on = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/pets", nil, "", ""); r.Code != 401 {
		t.Fatalf("guest = %d", r.Code)
	}
	r := e.do("POST", "/api/v1/me/pets", map[string]any{"kind": "dog", "about": "Lara", "tag": "https://animal-id.net/s/A40417/7", "photoId": e.petPhoto(a)}, a, "")
	if r.Code != 201 || r.json()["tag"] != "A40417" || r.json()["photoUrl"] == "" {
		t.Fatalf("add = %d %s", r.Code, r.Body)
	}
	photo, _ := r.json()["photoUrl"].(string)
	for _, u := range []string{photo, photo + "&size=small"} {
		if p := e.do("GET", u, nil, a, ""); p.Code != 200 || p.Header().Get("Content-Type") != "image/jpeg" || p.Header().Get("Cache-Control") != "private, max-age=3600" ||
			p.Header().Get("Content-Length") != fmt.Sprint(p.Body.Len()) {
			t.Fatalf("photo %s = %d %v", u, p.Code, p.Header())
		}
	}
	path := fmt.Sprintf("/api/v1/me/pets/%d", int64(r.json()["id"].(float64)))
	for _, x := range [][2]string{{"PATCH", path}, {"DELETE", path}, {"POST", path + "/qr"}, {"DELETE", path + "/qr"}} {
		body := map[string]any{"kind": "dog", "about": "x"}
		if strings.HasSuffix(x[1], "/qr") {
			body = map[string]any{}
		}
		if r := e.do(x[0], x[1], body, b, ""); r.Code != 404 {
			t.Errorf("another's %s %s = %d", x[0], x[1], r.Code)
		}
	}
	// The code's page names nobody, and shows the phone only when the owner chose so.
	r = e.do("POST", path+"/qr", map[string]any{}, a, "")
	link, _ := r.json()["qrLink"].(string)
	if r.Code != 200 || !strings.HasPrefix(link, "https://example.com/c/") {
		t.Fatalf("code = %d %s", r.Code, r.Body)
	}
	page := "/api/v1/public/car-qr/" + strings.TrimPrefix(link, "https://example.com/c/")
	r = e.do("GET", page, nil, "", "")
	if r.Code != 200 || r.json()["kind"] != "pet" || r.json()["phone"] != "" || strings.Contains(r.Body.String(), "Lara") {
		t.Fatalf("page = %d %s", r.Code, r.Body)
	}
	if r := e.do("PATCH", path, map[string]any{"kind": "dog", "about": "Lara", "showPhone": true, "tag": "A40417"}, a, ""); r.Code != 200 || r.json()["photoId"].(float64) != 0 {
		t.Fatalf("patch = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", page, nil, "", ""); r.json()["phone"] != "+380500000001" {
		t.Fatalf("page with the phone = %s", r.Body)
	}

	// Found by the tag: the owner answers, the finder sees the owner only with their number.
	if r := e.do("POST", "/api/v1/me/pet-calls", map[string]any{"code": "B11111"}, b, ""); r.Code != 422 {
		t.Fatalf("unknown code = %d", r.Code)
	}
	r = e.do("POST", "/api/v1/me/pet-calls", map[string]any{"code": "AA0417", "note": "by the gate"}, b, "")
	if r.Code != 201 || r.json()["owners"].(float64) != 1 {
		t.Fatalf("found = %d %s", r.Code, r.Body)
	}
	answer := fmt.Sprintf("/api/v1/me/pet-calls/%d/answer", int64(r.json()["id"].(float64)))
	if r := e.do("POST", answer, map[string]any{"answer": "coming"}, b, ""); r.Code != 404 {
		t.Fatalf("the finder answers = %d", r.Code)
	}
	if r := e.do("POST", answer, map[string]any{"answer": "coming"}, a, ""); r.Code != 204 {
		t.Fatalf("answer = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/pet-calls", nil, b, ""); strings.Contains(r.Body.String(), "Koval") || strings.Contains(r.Body.String(), "+380500000001") {
		t.Fatalf("the finder sees the owner: %s", r.Body)
	}
	if r := e.do("POST", answer, map[string]any{"answer": "phone"}, a, ""); r.Code != 204 {
		t.Fatalf("phone = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/pet-calls", nil, b, ""); !strings.Contains(r.Body.String(), "+380500000001") {
		t.Fatalf("no phone: %s", r.Body)
	}
	r = e.do("POST", "/api/v1/me/pet-calls", map[string]any{"kind": "dog", "photoId": e.petPhoto(b)}, b, "")
	if r.Code != 201 {
		t.Fatalf("found by photo = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/me/pet-calls", nil, a, ""); strings.Count(r.Body.String(), "Marchuk") != 1 {
		t.Fatalf("the finder by photo is hidden, the one by the tag is not: %s", r.Body)
	}

	// Admins.
	if r := e.do("GET", "/api/v1/admin/pets", nil, a, ""); r.Code != 403 {
		t.Fatalf("resident lists all = %d", r.Code)
	}
	if _, total := items(t, e.do("GET", "/api/v1/admin/pets?q=lara", nil, tok, "")); total != 1 {
		t.Fatalf("search = %v", total)
	}
	if _, total := items(t, e.do("GET", "/api/v1/admin/pet-calls", nil, tok, "")); total != 2 {
		t.Fatalf("calls = %v", total)
	}
	if r := e.do("GET", "/api/v1/admin/pets/export.csv?lang=en", nil, tok, ""); r.Code != 200 || !strings.Contains(r.Body.String(), "Dog,Lara,A40417,Olena Koval") {
		t.Fatalf("export = %d %s", r.Code, r.Body)
	}
	set := e.do("GET", "/api/v1/admin/pets/settings", nil, tok, "").json()
	set["callHours"] = 100
	if r := e.do("PUT", "/api/v1/admin/pets/settings", set, tok, ""); r.Code != 422 {
		t.Fatalf("bad settings = %d", r.Code)
	}
	set["callHours"] = 48
	if r := e.do("PUT", "/api/v1/admin/pets/settings", set, tok, ""); r.Code != 200 || r.json()["callHours"].(float64) != 48 {
		t.Fatalf("settings = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", strings.Replace(path, "/me/", "/admin/", 1), nil, tok, ""); r.Code != http.StatusNoContent {
		t.Fatalf("admin delete = %d", r.Code)
	}
}
