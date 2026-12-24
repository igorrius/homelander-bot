package httpapi_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
)

// openVoting starts a voting of ten flats of 50 m²: question 1 is decided at the meeting by owners, 2 and 3 are on the
// sheet. It returns its path, the owned flat's record and the ids of the questions.
func openVoting(t *testing.T, e *apiEnv, tok string, revote bool) (at string, own float64, qs []float64) {
	t.Helper()
	e.api.Meetings.Now = func() time.Time { return time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC) }
	_, own = ownedFlat(t, e, tok)
	setAreas(e, tok)
	m := e.do("POST", meetingsPath, map[string]any{"title": "Збори"}, tok, "").json()
	at = fmt.Sprintf("%s/%v", meetingsPath, m["id"])
	b := draftBody(m)
	b["settings"].(map[string]any)["revote"] = revote
	b["questions"] = append([]any{map[string]any{"id": 0, "title": "Голова", "resolution": "Обрати.", "counting": "owner", "majority": 50,
		"onSheet": false, "withdrawn": false, "fileIds": []int64{}}}, b["questions"].([]any)...)
	r := e.do("PUT", at, b, tok, "")
	if r.Code != 200 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", at+"/start", map[string]any{"rev": r.json()["rev"]}, tok, "")
	if r.Code != 200 {
		t.Fatalf("start = %d %s", r.Code, r.Body)
	}
	for _, q := range r.json()["questions"].([]any) {
		qs = append(qs, q.(map[string]any)["id"].(float64))
	}
	return at, own, qs
}

func answers(qs []float64, as ...string) []map[string]any {
	out := []map[string]any{}
	for i, a := range as {
		if a != "" {
			out = append(out, map[string]any{"questionId": qs[i], "answer": a})
		}
	}
	return out
}

func sheetOf(shares any, as []map[string]any, more map[string]any) map[string]any {
	b := map[string]any{"way": "sheet", "signedOn": "2026-12-01", "shares": shares, "answers": as}
	for k, v := range more {
		b[k] = v
	}
	return b
}

func question(e *apiEnv, at, tok string, n int) map[string]any {
	e.t.Helper()
	return e.do("GET", at+"/results", nil, tok, "").json()["questions"].([]any)[n-1].(map[string]any)
}

func uploadScan(t *testing.T, e *apiEnv, tok string) float64 {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "листок.pdf")
	_, _ = fw.Write(testPDF)
	_ = mw.Close()
	req := httptest.NewRequest("POST", meetingsPath+"/scans", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != 201 {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	return resp{rec, t}.json()["id"].(float64)
}

func TestMeetingPaperVotes(t *testing.T) {
	e, tok := meetingEnv(t)
	at, own, qs := openVoting(t, e, tok, false)
	post := func(b map[string]any) resp { return e.do("POST", at+"/ballots", b, tok, "") }
	mine := []any{map[string]any{"ownershipId": own}}

	// The form is strict: every question of the sheet, no other, a day within the survey.
	for name, c := range map[string]struct {
		body        map[string]any
		field, want string
	}{
		"missing":  {sheetOf(mine, answers(qs, "", "for"), nil), "answers.3", "required"},
		"offsheet": {sheetOf(mine, answers(qs, "for", "for", "for"), nil), "answers.1", "invalid"},
		"abstain":  {sheetOf(mine, answers(qs, "", "for", "abstain"), nil), "answers.3", "invalid"},
		"late":     {sheetOf(mine, answers(qs, "", "for", "for"), map[string]any{"signedOn": "2026-12-21"}), "signedOn", "outside_survey"},
		"nobody":   {sheetOf([]any{}, answers(qs, "", "for", "for"), nil), "shares", "required"},
	} {
		if r := post(c.body); r.Code != 422 || fieldOf(r, c.field) != c.want {
			t.Errorf("%s = %d %s", name, r.Code, r.Body)
		}
	}

	scan := uploadScan(t, e, tok)
	r := post(sheetOf(mine, answers(qs, "", "for", "against"), map[string]any{"fileIds": []any{scan}}))
	if r.Code != 201 || r.json()["weight"] != 5000.0 || len(r.json()["files"].([]any)) != 1 {
		t.Fatalf("sheet = %d %s", r.Code, r.Body)
	}
	first := r.json()["id"]
	if q := question(e, at, tok, 2); q["for"] != 5000.0 || q["total"] != 50000.0 || q["missing"] != 20001.0 || q["verdict"] != "waiting" {
		t.Errorf("question 2 = %v", q)
	}
	if r := post(sheetOf(mine, answers(qs, "", "for", "for"), map[string]any{"replace": true})); fieldOf(r, "shares") != "already_voted" {
		t.Errorf("a second sheet = %d %s", r.Code, r.Body)
	}
	// The chair is elected at the meeting: another question, so the same person may vote on it.
	if r := post(map[string]any{"way": "meeting", "shares": mine, "answers": answers(qs, "for")}); r.Code != 201 {
		t.Fatalf("at the meeting = %d %s", r.Code, r.Body)
	}
	if q := question(e, at, tok, 1); q["base"] != "present" || q["for"] != 1.0 || q["verdict"] != "accepted" {
		t.Errorf("question 1 = %v", q)
	}

	// An owner who is not in the list: only with a document, and never more than the premise.
	other := func(name, share string) []any {
		return []any{map[string]any{"premiseId": e.apt(e.house, 3), "ownerName": name, "share": share}}
	}
	if r := post(sheetOf(other("Нова Власниця", "2/3"), answers(qs, "", "for", "for"), nil)); fieldOf(r, "document") != "required" {
		t.Errorf("without a document = %d %s", r.Code, r.Body)
	}
	doc := map[string]any{"document": "Витяг № 123"}
	if r := post(sheetOf(other("Нова Власниця", "2/3"), answers(qs, "", "for", "for"), doc)); r.Code != 201 {
		t.Fatalf("a new owner = %d %s", r.Code, r.Body)
	}
	if r := post(sheetOf(other("нова  власниця", "1/3"), answers(qs, "", "for", "for"), doc)); fieldOf(r, "shares") != "already_voted" {
		t.Errorf("the same person again = %d %s", r.Code, r.Body)
	}
	if r := post(sheetOf(other("Інший Власник", "1/2"), answers(qs, "", "for", "for"), doc)); fieldOf(r, "shares") != "shares_over" {
		t.Errorf("more than the premise = %d %s", r.Code, r.Body)
	}
	if r := post(sheetOf(other("Інший Власник", "1/3"), nil, map[string]any{"invalid": "words"})); r.Code != 201 {
		t.Errorf("an invalid sheet = %d %s", r.Code, r.Body)
	}
	res := e.do("GET", at+"/results", nil, tok, "").json()["turnout"].(map[string]any)
	if res["full"] != 1.0 || res["part"] != 1.0 || res["voted"] != 8333.0 || res["invalid"] != 1.0 || res["noScan"] != 1.0 || res["atMeeting"] != 1.0 {
		t.Errorf("turnout = %v", res)
	}
	part := e.do("GET", at+"/turnout?state=part", nil, tok, "").json()
	if part["total"] != 1.0 || part["items"].([]any)[0].(map[string]any)["voted"] != 3333.0 {
		t.Errorf("part = %v", part)
	}
	found := e.do("GET", at+"/find-voters?q=3", nil, tok, "").json()["items"].([]any)[0].(map[string]any)
	if found["free"] != "1/3" || found["voters"].([]any)[0].(map[string]any)["voted"] != "sheet" {
		t.Errorf("found = %v", found)
	}

	// A mistake is annulled, kept, and the vote entered again.
	if r := e.do("POST", fmt.Sprintf("%s/ballots/%v/annul", at, first), map[string]any{"reason": "Помилка"}, tok, ""); r.Code != 204 {
		t.Fatalf("annul = %d %s", r.Code, r.Body)
	}
	if q := question(e, at, tok, 2); q["for"] != 3333.0 {
		t.Errorf("after annulling = %v", q)
	}
	if r := e.do("POST", fmt.Sprintf("%s/ballots/%v/annul", at, first), map[string]any{"reason": "Ще раз"}, tok, ""); r.Code != 409 {
		t.Errorf("annul twice = %d", r.Code)
	}
	r = post(sheetOf(mine, answers(qs, "", "for", "for"), nil))
	if r.Code != 201 {
		t.Fatalf("again = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", fmt.Sprintf("%s/ballots/%v/scans", at, r.json()["id"]), map[string]any{"fileIds": []any{uploadScan(t, e, tok)}}, tok, ""); r.Code != 204 {
		t.Errorf("a scan later = %d %s", r.Code, r.Body)
	}
	if l := e.do("GET", at+"/ballots?state=annulled", nil, tok, "").json(); l["total"] != 1.0 {
		t.Errorf("annulled = %v", l)
	}

	// Who voted how needs its own permission; the totals don't.
	_, clerk := e.holder("+380500000002", e.withRole("clerk", domain.PermMeetingsManage))
	if r := e.do("GET", at+"/ballots", nil, clerk, ""); r.Code != 403 {
		t.Errorf("ballots without meetings.votes = %d", r.Code)
	}
	if r := e.do("GET", at+"/results", nil, clerk, ""); r.Code != 200 {
		t.Errorf("results = %d", r.Code)
	}

	// Closed: final until reopened.
	if r := e.do("POST", at+"/close", nil, tok, ""); r.Code != 200 || r.json()["state"] != "closed" || r.json()["closedAt"] == nil {
		t.Fatalf("close = %d %s", r.Code, r.Body)
	}
	if q := question(e, at, tok, 2); q["verdict"] != "rejected" {
		t.Errorf("closed question = %v", q)
	}
	if r := post(sheetOf(other("Інший Власник", "1/3"), answers(qs, "", "for", "for"), doc)); r.Code != 409 {
		t.Errorf("a vote after closing = %d", r.Code)
	}
	if r := e.do("POST", at+"/reopen", nil, tok, ""); r.Code != 200 || r.json()["state"] != "open" {
		t.Errorf("reopen = %d %s", r.Code, r.Body)
	}
}

func TestMeetingRevote(t *testing.T) {
	e, tok := meetingEnv(t)
	at, own, qs := openVoting(t, e, tok, true)
	mine := []any{map[string]any{"ownershipId": own}}
	post := func(day, a string, replace bool) resp {
		return e.do("POST", at+"/ballots", sheetOf(mine, answers(qs, "", a, a), map[string]any{"signedOn": day, "replace": replace}), tok, "")
	}
	if r := post("2026-12-02", "against", false); r.Code != 201 {
		t.Fatalf("first = %d %s", r.Code, r.Body)
	}
	if r := post("2026-12-03", "for", false); fieldOf(r, "shares") != "already_voted" {
		t.Errorf("not asked to replace = %d %s", r.Code, r.Body)
	}
	if r := post("2026-12-01", "for", true); fieldOf(r, "signedOn") != "before_last" {
		t.Errorf("an older sheet = %d %s", r.Code, r.Body)
	}
	if r := post("2026-12-03", "for", true); r.Code != 201 {
		t.Fatalf("replace = %d %s", r.Code, r.Body)
	}
	if q := question(e, at, tok, 2); q["for"] != 5000.0 || q["against"] != 0.0 {
		t.Errorf("question = %v", q)
	}
	l := e.do("GET", at+"/ballots", nil, tok, "").json()["items"].([]any)
	if len(l) != 2 || l[1].(map[string]any)["annulReason"] != domain.ReplacedReason {
		t.Errorf("ballots = %v", l)
	}
}
