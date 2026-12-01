package httpapi_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
)

// submit posts a cabinet submission with its fields and files.
func submit(e *apiEnv, tok string, fields map[string]string, files ...[]byte) resp {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	for i, f := range files {
		fw, _ := mw.CreateFormFile("files", fmt.Sprintf("скан-%d.pdf", i+1))
		_, _ = fw.Write(f)
	}
	_ = mw.Close()
	req := httptest.NewRequest("POST", "/api/v1/me/property/submissions", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
	req.RemoteAddr = "10.8.0.3:1"
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return resp{rec, e.t}
}

// residentIn makes an active resident of the given flats of the test house and signs them in.
func residentIn(t *testing.T, e *apiEnv, phone, first, last string, flats ...int) (domain.User, string) {
	t.Helper()
	u := e.mkUser(phone, func(u *domain.User) { u.FirstName, u.LastName = first, last })
	for _, n := range flats {
		if err := e.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: e.apt(e.house, n), StatusID: e.owner.ID}); err != nil {
			t.Fatal(err)
		}
	}
	return u, e.login(u)
}

func ownerFields(premise int64) map[string]string {
	return map[string]string{"premiseId": fmt.Sprint(premise), "kind": "ownership", "shareNum": "1", "shareDen": "2",
		"validFrom": "2021-04-05", "documentKind": "extract"}
}

func TestCabinetSubmissionFlow(t *testing.T) {
	e, admTok := adminEnv(t)
	_, tok := residentIn(t, e, "+380500000011", "Olena", "Demo", 2)
	premise := e.apt(e.house, 2)
	r := submit(e, tok, ownerFields(premise), testPDF, testPDF)
	if r.Code != 201 || r.json()["state"] != "pending" || r.json()["kind"] != "ownership" || r.json()["withdrawable"] != true {
		t.Fatalf("submit = %d %s", r.Code, r.Body)
	}
	id := r.json()["id"].(float64)
	q := e.do("GET", "/api/v1/admin/property/queue", nil, admTok, "")
	list, total := items(t, q)
	if total != 1 {
		t.Fatalf("queue = %s", q.Body)
	}
	it := list[0].(map[string]any)
	if it["ownership"].(map[string]any)["source"] != "cabinet" || len(it["documents"].([]any)) != 2 || it["grantorOwns"] != true {
		t.Errorf("queue item = %v", it)
	}
	mine := e.do("GET", "/api/v1/me/property", nil, tok, "")
	if mine.Code != 200 {
		t.Fatalf("mine = %d %s", mine.Code, mine.Body)
	}
	ps := mine.json()["premises"].([]any)
	p0 := ps[0].(map[string]any)
	recs := p0["records"].([]any)
	if len(ps) != 1 || p0["premiseId"] != float64(premise) || p0["resident"] != true || len(recs) != 1 ||
		recs[0].(map[string]any)["share"] != "1/2" || len(recs[0].(map[string]any)["documents"].([]any)) != 2 {
		t.Fatalf("mine = %s", mine.Body)
	}
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/property/ownerships/%v/reject", id), map[string]any{"reason": "Нечитабельно"}, admTok, ""); r.Code != 200 {
		t.Fatalf("reject = %d %s", r.Code, r.Body)
	}
	got := e.do("GET", "/api/v1/me/property", nil, tok, "").json()["premises"].([]any)[0].(map[string]any)["records"].([]any)[0].(map[string]any)
	if got["state"] != "rejected" || got["rejectReason"] != "Нечитабельно" || got["withdrawable"] != false {
		t.Errorf("after reject = %v", got)
	}
	var queued int
	if err := e.db.QueryRow(`SELECT count(*) FROM outbox WHERE origin = ? AND payload LIKE '%Нечитабельно%'`,
		domain.PropertyOrigin(domain.SubmitOwnership, int64(id))).Scan(&queued); err != nil || queued != 1 {
		t.Errorf("the bot's message to the resident: %d, %v", queued, err)
	}
	home := e.do("GET", "/api/v1/me/home", nil, tok, "").json()["homes"].([]any)[0].(map[string]any)
	if home["premiseId"] != float64(premise) {
		t.Errorf("home = %v", home)
	}
}

func TestCabinetSubmissionPOAAndWithdraw(t *testing.T) {
	e, _ := adminEnv(t)
	_, tok := residentIn(t, e, "+380500000011", "Olena", "Demo", 3)
	_, other := residentIn(t, e, "+380500000012", "Ivan", "Sample", 3)
	r := submit(e, tok, map[string]string{"premiseId": fmt.Sprint(e.apt(e.house, 3)), "kind": "poa", "grantor": "Owner Abroad",
		"scope": "Голосування на зборах", "validFrom": "2025-01-01", "validTo": "2027-12-31"}, testPDF)
	if r.Code != 201 || r.json()["grantor"] != "Owner Abroad" || r.json()["validTo"] != "2027-12-31" {
		t.Fatalf("poa = %d %s", r.Code, r.Body)
	}
	path := fmt.Sprintf("/api/v1/me/property/poa/%v", r.json()["id"])
	if r := e.do("DELETE", path, nil, other, ""); r.Code != 404 {
		t.Errorf("someone else withdraws = %d", r.Code)
	}
	if r := e.do("DELETE", path, nil, tok, ""); r.Code != 204 {
		t.Fatalf("withdraw = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", "/api/v1/me/property/deed/1", nil, tok, ""); r.Code != 404 {
		t.Errorf("bad kind = %d", r.Code)
	}
}

func TestCabinetSubmissionRefusals(t *testing.T) {
	e, _ := adminEnv(t)
	_, tok := residentIn(t, e, "+380500000011", "Olena", "Demo", 2)
	if r := submit(e, tok, ownerFields(e.apt(e.house, 5)), testPDF); r.Code != 422 || fieldOf(r, "premiseId") != "not_yours" {
		t.Errorf("not theirs = %d %s", r.Code, r.Body)
	}
	if r := submit(e, tok, ownerFields(e.apt(e.house, 2))); r.Code != 422 || fieldOf(r, "files") != "required" {
		t.Errorf("no files = %d %s", r.Code, r.Body)
	}
	if r := submit(e, tok, ownerFields(e.apt(e.house, 2)), []byte("<html>")); r.Code != 422 || fieldOf(r, "files") != "type" {
		t.Errorf("html = %d %s", r.Code, r.Body)
	}
	big := append(append([]byte{}, testPDF...), make([]byte, domain.MaxDocumentSize)...)
	if r := submit(e, tok, ownerFields(e.apt(e.house, 2)), big); r.Code != 422 || fieldOf(r, "files") != "size" {
		t.Errorf("too large = %d %s", r.Code, r.Body)
	}
	f := ownerFields(e.apt(e.house, 2))
	f["shareNum"] = "x"
	if r := submit(e, tok, f, testPDF); r.Code != 422 || fieldOf(r, "share") != "invalid" {
		t.Errorf("bad share = %d %s", r.Code, r.Body)
	}
	if r := submit(e, "", ownerFields(e.apt(e.house, 2)), testPDF); r.Code != 401 {
		t.Errorf("signed out = %d", r.Code)
	}
}

// TestCabinetPropertyLeaksNothing: a co-owner sees the count of verified owners, never their names, shares,
// documents or ids; a neighbour sees nothing of either.
func TestCabinetPropertyLeaksNothing(t *testing.T) {
	e, admTok := adminEnv(t)
	premise, _ := ownedFlat(t, e, admTok) // "Testowner Unique" owns flat 2, verified, "витяг.pdf"
	u, tok := residentIn(t, e, "+380500000011", "Olena", "Demo", 2)
	_, ntok := residentIn(t, e, "+380500000012", "Ivan", "Neighbour", 2)
	r := submit(e, tok, ownerFields(premise), testPDF)
	if r.Code != 201 {
		t.Fatalf("submit = %d %s", r.Code, r.Body)
	}
	id := r.json()["id"].(float64)
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/property/ownerships/%v/verify", id), nil, admTok, ""); r.Code != 200 {
		t.Fatalf("verify = %d %s", r.Code, r.Body)
	}
	mine := e.do("GET", "/api/v1/me/property", nil, tok, "")
	p0 := mine.json()["premises"].([]any)[0].(map[string]any)
	if s, _ := p0["summary"].(map[string]any); s == nil || s["verified"] != float64(2) || s["total"] != float64(2) {
		t.Errorf("summary = %v", p0["summary"])
	}
	neighbour := e.do("GET", "/api/v1/me/property", nil, ntok, "")
	np := neighbour.json()["premises"].([]any)[0].(map[string]any)
	if np["summary"] != nil || len(np["records"].([]any)) != 0 {
		t.Errorf("neighbour = %s", neighbour.Body)
	}
	for who, body := range map[string]string{"co-owner": mine.Body.String(), "neighbour": neighbour.Body.String()} {
		for _, secret := range []string{"Testowner Unique", "lives abroad", "витяг.pdf", "ownerId", "userId", "createdBy"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s sees %q: %s", who, secret, body)
			}
		}
	}
	_ = u
}

func TestCabinetPropertyModuleOff(t *testing.T) {
	e, admTok := adminEnv(t)
	_, tok := residentIn(t, e, "+380500000011", "Olena", "Demo", 2)
	if r := e.do("PUT", "/api/v1/admin/modules/property", map[string]any{"enabled": false}, admTok, ""); r.Code != 200 {
		t.Fatalf("turn off = %d", r.Code)
	}
	if r := e.do("GET", "/api/v1/me/property", nil, tok, ""); r.Code != 404 || !strings.Contains(r.Body.String(), "module_disabled") {
		t.Errorf("mine off = %d %s", r.Code, r.Body)
	}
	if r := submit(e, tok, ownerFields(e.apt(e.house, 2)), testPDF); r.Code != 404 {
		t.Errorf("submit off = %d %s", r.Code, r.Body)
	}
	if r := e.do("DELETE", "/api/v1/me/property/ownership/1", nil, tok, ""); r.Code != 404 {
		t.Errorf("withdraw off = %d", r.Code)
	}
}
