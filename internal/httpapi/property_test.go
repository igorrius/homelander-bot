package httpapi_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
)

var testPDF = []byte("%PDF-1.4\n% sample\ntrailer << >>\n%%EOF\n")

// uploadDocument posts a document with its kind and links.
func uploadDocument(e *apiEnv, tok string, premise int64, data []byte, fields map[string]string) resp {
	e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", "витяг.pdf")
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest("POST", fmt.Sprintf("/api/v1/admin/premises/%d/documents", premise), &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
	req.RemoteAddr = "10.8.0.2:1"
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return resp{rec, e.t}
}

// ownedFlat records "Testowner Unique" owning flat 2, verified with a document; it returns the ownership id.
func ownedFlat(t *testing.T, e *apiEnv, tok string) (premise int64, ownership float64) {
	t.Helper()
	premise = e.apt(e.house, 2)
	r := e.do("POST", "/api/v1/admin/property/ownerships", map[string]any{"premiseId": premise,
		"newOwner": map[string]any{"kind": "person", "name": "Testowner Unique", "notes": "lives abroad"},
		"shareNum": 1, "shareDen": 1, "validFrom": "2020-01-01"}, tok, "")
	if r.Code != 201 || r.json()["state"] != "pending" || r.json()["share"] != "1/1" {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	ownership = r.json()["id"].(float64)
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/property/ownerships/%v/verify", ownership), nil, tok, ""); r.Code != 422 ||
		fieldOf(r, "document") != "required" {
		t.Fatalf("verify without a document = %d %s", r.Code, r.Body)
	}
	d := uploadDocument(e, tok, premise, testPDF, map[string]string{"kind": "extract", "ownershipIds": fmt.Sprint(ownership)})
	if d.Code != 201 || d.json()["contentType"] != "application/pdf" || d.json()["fileName"] != "витяг.pdf" {
		t.Fatalf("upload = %d %s", d.Code, d.Body)
	}
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/property/ownerships/%v/verify", ownership), nil, tok, ""); r.Code != 200 ||
		r.json()["state"] != "verified" {
		t.Fatalf("verify = %d %s", r.Code, r.Body)
	}
	return premise, ownership
}

func TestOwnershipFlowHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	premise, ownership := ownedFlat(t, e, tok)
	v := e.do("GET", fmt.Sprintf("/api/v1/admin/premises/%d/property", premise), nil, tok, "").json()
	os := v["ownerships"].([]any)
	shares := v["shares"].(map[string]any)
	if len(os) != 1 || os[0].(map[string]any)["state"] != "verified" || shares["sum"] != "1/1" || shares["ok"] != true ||
		len(v["documents"].([]any)) != 1 || v["owners"].([]any)[0].(map[string]any)["name"] != "Testowner Unique" {
		t.Fatalf("premise property = %v", v)
	}
	// Changing the share sends it back to checking; the queue shows it with the shares warning.
	r := e.do("PATCH", fmt.Sprintf("/api/v1/admin/property/ownerships/%v", ownership), map[string]any{"shareNum": 1, "shareDen": 2}, tok, "")
	if r.Code != 200 || r.json()["state"] != "pending" {
		t.Fatalf("patch = %d %s", r.Code, r.Body)
	}
	list, total := items(t, e.do("GET", "/api/v1/admin/property/queue", nil, tok, ""))
	it := list[0].(map[string]any)
	if total != 1 || it["kind"] != "ownership" || it["premise"].(map[string]any)["number"] != "2" || len(it["documents"].([]any)) != 1 ||
		it["shares"].(map[string]any)["sum"] != "0/1" {
		t.Fatalf("queue = %v", list)
	}
	if _, total := items(t, e.do("GET", "/api/v1/admin/property/queue?house=common", nil, tok, "")); total != 0 {
		t.Errorf("common queue = %v", total)
	}
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/property/ownerships/%v/reject", ownership), map[string]any{"reason": "share differs"}, tok, ""); r.Code != 200 ||
		r.json()["rejectReason"] != "share differs" {
		t.Errorf("reject = %d %s", r.Code, r.Body)
	}
	states := e.do("GET", fmt.Sprintf("/api/v1/admin/property/states?house=%d", e.house.ID), nil, tok, "").json()
	if len(states) != 10 || states[fmt.Sprint(premise)] != "none" {
		t.Errorf("states = %v", states)
	}
	if s := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json(); s["pendingProperty"] != float64(0) {
		t.Errorf("summary = %v", s)
	}
}

func TestOwnerCardAndSuggestions(t *testing.T) {
	e, tok := adminEnv(t)
	_, _ = ownedFlat(t, e, tok)
	list, total := items(t, e.do("GET", "/api/v1/admin/property/owners?q=testowner", nil, tok, ""))
	if total != 1 {
		t.Fatalf("owners = %v", list)
	}
	id := list[0].(map[string]any)["id"].(float64)
	card := e.do("GET", fmt.Sprintf("/api/v1/admin/property/owners/%v", id), nil, tok, "").json()
	if len(card["ownerships"].([]any)) != 1 || len(card["premises"].(map[string]any)) != 1 {
		t.Errorf("card = %v", card)
	}
	u := e.mkUser("+380500000042", func(u *domain.User) { u.FirstName, u.LastName = "Unique", "Testowner" })
	sug := e.do("GET", fmt.Sprintf("/api/v1/admin/property/owners/%v/suggestions", id), nil, tok, "")
	if !strings.Contains(sug.Body.String(), `"phone":"+380500000042"`) {
		t.Errorf("suggestions = %s", sug.Body)
	}
	r := e.do("PATCH", fmt.Sprintf("/api/v1/admin/property/owners/%v", id), map[string]any{"userId": u.ID}, tok, "")
	if r.Code != 200 || r.json()["owner"].(map[string]any)["userName"] != "Unique Testowner" {
		t.Errorf("link = %d %s", r.Code, r.Body)
	}
	r = e.do("PATCH", fmt.Sprintf("/api/v1/admin/property/owners/%v", id), map[string]any{"userId": nil}, tok, "")
	if r.json()["owner"].(map[string]any)["userId"] != nil {
		t.Errorf("unlink = %s", r.Body)
	}
}

func TestDocumentFileHeaders(t *testing.T) {
	e, tok := adminEnv(t)
	premise := e.apt(e.house, 3)
	d := uploadDocument(e, tok, premise, testPDF, map[string]string{"kind": "contract"})
	id := d.json()["id"].(float64)
	r := e.do("GET", fmt.Sprintf("/api/v1/admin/property/documents/%v/file", id), nil, tok, "")
	h := r.Header()
	if r.Code != 200 || r.Body.String() != string(testPDF) || h.Get("Content-Type") != "application/pdf" ||
		!strings.HasPrefix(h.Get("Content-Disposition"), "inline") || h.Get("Cache-Control") != "private, no-store" ||
		!strings.Contains(h.Get("Content-Security-Policy"), "frame-ancestors 'self'") || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("file = %d %v", r.Code, h)
	}
	if r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/property/documents/%v", id), map[string]any{"reason": ""}, tok, ""); r.Code != 422 {
		t.Errorf("delete without reason = %d", r.Code)
	}
	if r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/property/documents/%v", id), map[string]any{"reason": "a passport"}, tok, ""); r.Code != 204 {
		t.Fatalf("delete = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", fmt.Sprintf("/api/v1/admin/property/documents/%v/file", id), nil, tok, ""); r.Code != 404 {
		t.Errorf("file after delete = %d", r.Code)
	}
	docs := e.do("GET", fmt.Sprintf("/api/v1/admin/premises/%d/property", premise), nil, tok, "").json()["documents"].([]any)
	if del := docs[0].(map[string]any)["deleted"].(map[string]any); del["reason"] != "a passport" {
		t.Errorf("fact kept = %v", docs)
	}
}

func TestUploadTooLargeHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	big := append(append([]byte{}, testPDF...), make([]byte, domain.MaxDocumentSize)...)
	if r := uploadDocument(e, tok, e.apt(e.house, 1), big, map[string]string{"kind": "other"}); r.Code != 422 || fieldOf(r, "file") != "size" {
		t.Errorf("too large = %d %s", r.Code, r.Body)
	}
	if r := uploadDocument(e, tok, e.apt(e.house, 1), []byte("<html></html>"), map[string]string{"kind": "other"}); r.Code != 422 || fieldOf(r, "file") != "type" {
		t.Errorf("html = %d %s", r.Code, r.Body)
	}
}

func TestPropertyRoutesAdminOnly(t *testing.T) {
	e := newAPIEnv(t)
	tok := e.login(e.mkUser("+380500000077"))
	for _, path := range []string{"/api/v1/admin/property/queue", "/api/v1/admin/property/owners", "/api/v1/admin/property/states",
		fmt.Sprintf("/api/v1/admin/premises/%d/property", e.apt(e.house, 1))} {
		if r := e.do("GET", path, nil, tok, ""); r.Code != 403 {
			t.Errorf("%s as a resident = %d", path, r.Code)
		}
	}
}

func TestPropertyModuleOffRoutes(t *testing.T) {
	e, tok := adminEnv(t)
	if r := e.do("PUT", "/api/v1/admin/modules/property", map[string]any{"enabled": false}, tok, ""); r.Code != 200 {
		t.Fatalf("turn off = %d %s", r.Code, r.Body)
	}
	for _, path := range []string{"/api/v1/admin/property/queue", "/api/v1/admin/property/owners",
		fmt.Sprintf("/api/v1/admin/premises/%d/property", e.apt(e.house, 1))} {
		if r := e.do("GET", path, nil, tok, ""); r.Code != 404 || !strings.Contains(r.Body.String(), "module_disabled") {
			t.Errorf("%s off = %d %s", path, r.Code, r.Body)
		}
	}
	if r := uploadDocument(e, tok, e.apt(e.house, 1), testPDF, map[string]string{"kind": "other"}); r.Code != 404 {
		t.Errorf("upload off = %d", r.Code)
	}
}

// TestNoOwnerDataOutsideAdmin: owners, shares and documents stay in the admin panel (design §6).
func TestNoOwnerDataOutsideAdmin(t *testing.T) {
	e, tok := adminEnv(t)
	premise, _ := ownedFlat(t, e, tok)
	resident := e.mkUser("+380500000055")
	if err := e.r.Residencies.Create(ctx, &domain.Residency{UserID: resident.ID, PremiseID: premise, StatusID: e.owner.ID}); err != nil {
		t.Fatal(err)
	}
	rtok := e.login(resident)
	bodies := map[string]string{}
	for _, path := range []string{"/api/v1/me", "/api/v1/me/home", "/api/v1/me/data", "/api/v1/site", "/api/v1/public/data"} {
		r := e.do("GET", path, nil, rtok, "")
		if r.Code != 200 {
			t.Fatalf("%s = %d %s", path, r.Code, r.Body)
		}
		bodies[path] = r.Body.String()
	}
	data := e.do("GET", "/api/v1/admin/data", nil, tok, "")
	bodies["admin data"] = data.Body.String()
	var list []map[string]any
	if err := json.Unmarshal(data.Body.Bytes(), &list); err != nil || len(list) == 0 {
		t.Fatalf("data list = %v", err)
	}
	for _, it := range list {
		key := it["key"].(string)
		if strings.HasPrefix(key, "property.") {
			t.Errorf("a data item of the property module: %s", key)
		}
		bodies[key] = e.do("GET", "/api/v1/admin/data/"+key, nil, tok, "").Body.String()
	}
	for where, body := range bodies {
		for _, secret := range []string{"Testowner Unique", "lives abroad", "витяг.pdf", "ownership"} {
			if strings.Contains(body, secret) {
				t.Errorf("%s shows %q", where, secret)
			}
		}
	}
	if r := e.do("POST", "/api/v1/admin/data", map[string]any{"key": "property.owners", "kind": "value", "valueType": "text"}, tok, ""); r.Code < 400 {
		t.Errorf("property. key not reserved: %d", r.Code)
	}
}

func TestPremisesListOwnershipFilter(t *testing.T) {
	e, tok := adminEnv(t)
	premise, _ := ownedFlat(t, e, tok)
	list, total := items(t, e.do("GET", "/api/v1/admin/premises?ownership=verified", nil, tok, ""))
	if total != 1 || list[0].(map[string]any)["id"] != float64(premise) {
		t.Errorf("verified = %v", list)
	}
	if _, total := items(t, e.do("GET", "/api/v1/admin/premises?ownership=none", nil, tok, "")); total != 9 {
		t.Errorf("none = %v", total)
	}
	if r := e.do("GET", "/api/v1/admin/premises?ownership=maybe", nil, tok, ""); r.Code != 422 {
		t.Errorf("bad filter = %d", r.Code)
	}
	if r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/premises/%d", premise), nil, tok, ""); r.Code != 422 {
		t.Errorf("delete owned premise = %d", r.Code)
	}
}

func TestAdminUploadForSomeoneElseNeedsAttestationHTTP(t *testing.T) {
	e, tok := adminEnv(t)
	p := e.withPrivacy()
	e.api.Property.Privacy = p
	t.Cleanup(func() { e.api.Property.Privacy = nil })
	premise := e.apt(e.house, 3)
	r := e.do("POST", "/api/v1/admin/property/ownerships", map[string]any{"premiseId": premise,
		"newOwner": map[string]any{"kind": "person", "name": "Kim Sample"}, "shareNum": 1, "shareDen": 1, "validFrom": "2020-01-01"}, tok, "")
	if r.Code != 201 {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	ownershipID := r.json()["id"]
	ownership := fmt.Sprint(ownershipID)
	if d := uploadDocument(e, tok, premise, testPDF, map[string]string{"kind": "extract", "ownershipIds": ownership}); d.Code != 422 ||
		fieldOf(d, "attestation") != "required" {
		t.Fatalf("upload without attestation = %d %s", d.Code, d.Body)
	}
	a := e.do("GET", "/api/v1/me/attestations/"+domain.PurposePropertyVerification+"?lang=en", nil, tok, "")
	if a.Code != 200 {
		t.Fatalf("attestation text = %d %s", a.Code, a.Body)
	}
	att := fmt.Sprint(a.json()["documentId"])
	d := uploadDocument(e, tok, premise, testPDF, map[string]string{"kind": "extract", "ownershipIds": ownership, "attestationDocumentId": att})
	if d.Code != 201 {
		t.Fatalf("upload with attestation = %d %s", d.Code, d.Body)
	}
	doc := d.json()["id"]
	// Attaching the scan to another record of someone else asks again.
	r = e.do("POST", "/api/v1/admin/property/ownerships", map[string]any{"premiseId": premise,
		"newOwner": map[string]any{"kind": "person", "name": "Sam Sample"}, "shareNum": 1, "shareDen": 2, "validFrom": "2021-01-01",
		"documentIds": []any{doc}}, tok, "")
	if r.Code != 422 || fieldOf(r, "attestation") != "required" {
		t.Fatalf("create with papers, no attestation = %d %s", r.Code, r.Body)
	}
	links := fmt.Sprintf("/api/v1/admin/property/documents/%v/links", doc)
	if r := e.do("PUT", links, map[string]any{"ownershipIds": []any{}, "poaIds": []any{}}, tok, ""); r.Code != 200 {
		t.Fatalf("detach = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", links, map[string]any{"ownershipIds": []any{ownershipID}}, tok, ""); r.Code != 422 || fieldOf(r, "attestation") != "required" {
		t.Fatalf("attach without attestation = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", links, map[string]any{"ownershipIds": []any{ownershipID}, "attestationDocumentId": a.json()["documentId"]}, tok, ""); r.Code != 200 {
		t.Fatalf("attach with attestation = %d %s", r.Code, r.Body)
	}
}

func TestOwnerListColumnsAndDeleteHTTP(t *testing.T) {
	e := routeEnv(t) // with the fields
	tok := e.login(e.mkUser("+380500000099", admin))
	_, ownership := ownedFlat(t, e, tok)
	if r := e.do("POST", "/api/v1/admin/fields", map[string]any{"code": "record_no", "entity": "ownership", "names": map[string]string{"en": "Record"},
		"type": "text", "listColumn": true, "rules": map[string]any{"unique": true}}, tok, ""); r.Code != 201 {
		t.Fatalf("field = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", fmt.Sprintf("/api/v1/admin/property/ownerships/%v/fields", ownership), map[string]any{"fields": map[string]any{
		"record_no": "54009687"}}, tok, ""); r.Code != 200 {
		t.Fatalf("value = %d %s", r.Code, r.Body)
	}
	list, _ := items(t, e.do("GET", "/api/v1/admin/property/owners?q=testowner", nil, tok, ""))
	row := list[0].(map[string]any)
	if fmt.Sprint(row["fields"]) != "map[record_no:[54009687]]" {
		t.Fatalf("owner row = %v", row)
	}
	// A card no record names can be deleted (with a reason); one with records cannot.
	id := row["id"].(float64)
	if r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/property/owners/%v", id), map[string]any{"reason": "x"}, tok, ""); r.Code != 422 ||
		fieldOf(r, "owner") != "has_records" {
		t.Fatalf("delete with records = %d %s", r.Code, r.Body)
	}
	r := e.do("POST", "/api/v1/admin/property/owners", map[string]any{"kind": "person", "name": "Empty Card"}, tok, "")
	if r.Code != 201 {
		t.Fatalf("create owner = %d %s", r.Code, r.Body)
	}
	empty, total := items(t, e.do("GET", "/api/v1/admin/property/owners?records=none", nil, tok, ""))
	if total != 1 || empty[0].(map[string]any)["name"] != "Empty Card" {
		t.Fatalf("no records = %v", empty)
	}
	eid := empty[0].(map[string]any)["id"].(float64)
	if r := e.do("DELETE", fmt.Sprintf("/api/v1/admin/property/owners/%v", eid), map[string]any{"reason": "made by mistake"}, tok, ""); r.Code != 204 {
		t.Fatalf("delete = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", fmt.Sprintf("/api/v1/admin/property/owners/%v", eid), nil, tok, ""); r.Code != 404 {
		t.Fatalf("after delete = %d", r.Code)
	}
}
