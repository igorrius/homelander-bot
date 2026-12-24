package httpapi_test

import (
	"bytes"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
	"github.com/igorrius/homelander-bot/internal/report"
)

const meetingsPath = "/api/v1/admin/meetings"

// meetingEnv is an API with the meetings module on, and an admin.
func meetingEnv(t *testing.T) (*apiEnv, string) {
	t.Helper()
	e, tok := adminEnv(t)
	i18n := e.api.Users.I18n
	e.api.Meetings = &domain.MeetingService{R: e.r, Now: e.api.Users.Now, Modules: e.api.Modules, I18n: i18n, DefaultLocale: e.api.Users.DefaultLocale,
		Draw: e.api.Reports.(*report.Renderer), Files: &domain.FileService{R: e.r, Now: e.api.Users.Now, Store: docstore.New(t.TempDir()), Secret: []byte("files-test-secret-0123456789abcdef")}}
	e.api.Modules.Defs = append(e.api.Modules.Defs, on(e.api.Meetings.Def()))
	if err := e.api.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Modules.SetEnabled(ctx, domain.PropertyCode, true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	e.rebuild()
	return e, tok
}

// setAreas gives every apartment of the house 50 m².
func setAreas(e *apiEnv, tok string) {
	e.t.Helper()
	ps, err := e.r.Premises.ByHouse(ctx, e.house.ID)
	if err != nil {
		e.t.Fatal(err)
	}
	for _, p := range ps {
		r := e.do("PATCH", fmt.Sprintf("/api/v1/admin/premises/%d", p.ID), map[string]any{"areaTotal": 5000}, tok, "")
		if r.Code != 200 {
			e.t.Fatalf("area = %d %s", r.Code, r.Body)
		}
	}
}

// draftBody is a whole draft as the editor sends it.
func draftBody(m map[string]any) map[string]any {
	q := func(title string) map[string]any {
		return map[string]any{"id": 0, "title": title, "resolution": "Затвердити **кошторис**.", "counting": "area", "majority": 50,
			"onSheet": true, "withdrawn": false, "fileIds": []int64{}}
	}
	return map[string]any{"rev": m["rev"], "title": m["title"], "organisation": "ОСББ «Тест»", "heldOn": "2026-11-20", "heldAt": "18:00",
		"place": "", "surveyFrom": "2026-11-21", "surveyTo": "2026-12-20", "intro": "", "surveyor": "Голова", "settings": m["settings"],
		"questions": []any{q("Кошторис"), q("Ремонт")}}
}

func issueCodes(m map[string]any) string {
	var out []string
	for _, i := range m["issues"].([]any) {
		x := i.(map[string]any)
		s := x["code"].(string)
		if x["blocks"] == true {
			s = "!" + s
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

func TestMeetingFromDraftToVoting(t *testing.T) {
	e, tok := meetingEnv(t)
	_, own := ownedFlat(t, e, tok)
	r := e.do("POST", meetingsPath, map[string]any{"title": "Збори 2026"}, tok, "")
	if r.Code != 201 {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	m := r.json()
	at := fmt.Sprintf("%s/%v", meetingsPath, m["id"])
	if got := issueCodes(m); !strings.Contains(got, "!no_organisation !no_date !no_survey !no_questions !no_area") || m["ready"] != false {
		t.Fatalf("issues of an empty draft = %q", got)
	}
	if a := m["settings"].(map[string]any)["answers"].(map[string]any); a["for"] != "За" || a["against"] != "Проти" || a["abstain"] != "" {
		t.Errorf("answers = %v", a)
	}
	if r := e.do("POST", at+"/start", map[string]any{"rev": m["rev"]}, tok, ""); r.Code != 422 || fieldOf(r, "issues") != "no_organisation" {
		t.Fatalf("start of an empty draft = %d %s", r.Code, r.Body)
	}

	// A template's mark blocks the start.
	b := draftBody(m)
	b["organisation"] = "ОСББ ${name}"
	r = e.do("PUT", at, b, tok, "")
	if r.Code != 200 || !strings.Contains(issueCodes(r.json()), "!placeholder") {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	if again := e.do("PUT", at, b, tok, ""); again.Code != 409 {
		t.Fatalf("a save over a newer one = %d %s", again.Code, again.Body)
	}
	setAreas(e, tok)
	m = r.json()
	b = draftBody(m)
	b["questions"].([]any)[0].(map[string]any)["id"] = m["questions"].([]any)[0].(map[string]any)["id"]
	r = e.do("PUT", at, b, tok, "")
	if r.Code != 200 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	m = r.json()
	roll := m["roll"].(map[string]any)
	if m["ready"] != true || roll["premises"] != 10.0 || roll["area"] != 50000.0 || roll["votes"] != 1.0 || roll["weight"] != 5000.0 ||
		roll["confirmed"] != 1.0 || issueCodes(m) != "unconfirmed signing_off" {
		t.Fatalf("draft = %s", r.Body)
	}

	r = e.do("POST", at+"/start", map[string]any{"rev": m["rev"]}, tok, "")
	if r.Code != 200 || r.json()["state"] != "open" {
		t.Fatalf("start = %d %s", r.Code, r.Body)
	}
	// Nothing of it changes any more, whatever happens to the register.
	if r := e.do("PUT", at, draftBody(r.json()), tok, ""); r.Code != 409 {
		t.Errorf("save after the start = %d", r.Code)
	}
	if r := e.do("DELETE", at, nil, tok, ""); r.Code != 409 {
		t.Errorf("delete after the start = %d", r.Code)
	}
	if r := e.do("PATCH", fmt.Sprintf("/api/v1/admin/property/ownerships/%v", own), map[string]any{"shareNum": 1, "shareDen": 2}, tok, ""); r.Code != 200 {
		t.Fatalf("patch = %d %s", r.Code, r.Body)
	}
	vs := e.do("GET", at+"/voters?q=2", nil, tok, "").json()
	v := vs["items"].([]any)[0].(map[string]any)
	if vs["total"] != 1.0 || v["owner"] != "Testowner Unique" || v["share"] != "1/1" || v["weight"] != 5000.0 {
		t.Fatalf("voters = %v", vs)
	}
	if got := e.do("GET", at, nil, tok, "").json()["roll"].(map[string]any); got["premises"] != 10.0 || got["area"] != 50000.0 {
		t.Errorf("roll after the start = %v", got)
	}

	// The sheet: blank, for the owner (journaled) and as pictures.
	for _, p := range []string{"/sheet", fmt.Sprintf("/sheet?ownership=%v", own)} {
		r := e.do("GET", at+p, nil, tok, "")
		if r.Code != 200 || r.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(r.Body.Bytes(), []byte("%PDF")) {
			t.Errorf("%s = %d %s", p, r.Code, r.Header())
		}
	}
	if r := e.do("GET", at+"/sheet?ownership=999", nil, tok, ""); r.Code != 404 {
		t.Errorf("a stranger's sheet = %d", r.Code)
	}
	if p := e.do("GET", at+"/sheet/preview?sample=1", nil, tok, "").json()["pages"].([]any); len(p) == 0 || !strings.HasPrefix(p[0].(string), "data:image/png;base64,") {
		t.Errorf("preview has %d pages", len(p))
	}
	if log := e.do("GET", "/api/v1/admin/audit?action=meetings.sheet", nil, tok, "").Body.String(); !strings.Contains(log, "meetings.sheet") {
		t.Errorf("audit = %s", log)
	}

	if r := e.do("POST", at+"/cancel", map[string]any{"reason": " "}, tok, ""); r.Code != 422 {
		t.Errorf("cancel without a reason = %d", r.Code)
	}
	if r := e.do("POST", at+"/cancel", map[string]any{"reason": "Помилка в кошторисі"}, tok, ""); r.Code != 200 || r.json()["state"] != "cancelled" {
		t.Fatalf("cancel = %d %s", r.Code, r.Body)
	}
	c := e.do("POST", meetingsPath, map[string]any{"title": "Повторні збори", "from": m["id"]}, tok, "").json()
	if len(c["questions"].([]any)) != 2 || c["organisation"] != "ОСББ «Тест»" || c["heldOn"] != "" || c["state"] != "draft" {
		t.Fatalf("copy = %v", c)
	}
	if r := e.do("DELETE", fmt.Sprintf("%s/%v", meetingsPath, c["id"]), nil, tok, ""); r.Code != 204 {
		t.Errorf("delete a draft = %d", r.Code)
	}
}

func TestMeetingValidation(t *testing.T) {
	e, tok := meetingEnv(t)
	m := e.do("POST", meetingsPath, map[string]any{"title": "Збори"}, tok, "").json()
	at := fmt.Sprintf("%s/%v", meetingsPath, m["id"])
	b := draftBody(m)
	b["surveyTo"], b["surveyFrom"] = "2026-11-10", "2026-11-19"
	b["settings"].(map[string]any)["answers"] = map[string]any{"for": "Так", "against": "так", "abstain": ""}
	b["questions"].([]any)[1].(map[string]any)["majority"] = 80
	r := e.do("PUT", at, b, tok, "")
	for f, want := range map[string]string{"surveyTo": "before_start", "surveyFrom": "before_meeting", "settings.answers.against": "same_word",
		"questions.1.majority": "out_of_range"} {
		if got := fieldOf(r, f); got != want {
			t.Errorf("%s = %q, want %q (%s)", f, got, want, r.Body)
		}
	}
	_, viewer := e.holder("+380500000002", e.withRole("viewer", domain.PermPeopleView))
	if r := e.do("GET", at, nil, viewer, ""); r.Code != 403 {
		t.Errorf("without meetings.manage = %d", r.Code)
	}
}

func TestMeetingFiles(t *testing.T) {
	e, tok := meetingEnv(t)
	m := e.do("POST", meetingsPath, map[string]any{"title": "Збори"}, tok, "").json()
	at := fmt.Sprintf("%s/%v", meetingsPath, m["id"])
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "кошторис.pdf")
	_, _ = fw.Write(testPDF)
	_ = mw.Close()
	req := httptest.NewRequest("POST", meetingsPath+"/files", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	f := resp{rec, t}.json()
	if rec.Code != 201 || f["name"] != "кошторис.pdf" {
		t.Fatalf("upload = %d %s", rec.Code, rec.Body)
	}
	b := draftBody(m)
	b["questions"].([]any)[0].(map[string]any)["fileIds"] = []any{f["id"]}
	r := e.do("PUT", at, b, tok, "")
	if r.Code != 200 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	m = r.json()
	if fs := m["questions"].([]any)[0].(map[string]any)["files"].([]any); len(fs) != 1 || fs[0].(map[string]any)["name"] != "кошторис.pdf" {
		t.Fatalf("files = %v", fs)
	}
	// A file of another record can't be taken, and one left out is deleted.
	b = draftBody(m)
	b["questions"].([]any)[1].(map[string]any)["fileIds"] = []any{9999}
	if r := e.do("PUT", at, b, tok, ""); fieldOf(r, "questions.1.files") != "invalid" {
		t.Errorf("an unknown file = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", at, draftBody(m), tok, ""); r.Code != 200 {
		t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	if _, err := e.api.Meetings.Files.Live(ctx, domain.FileOwnerMeeting, int64(f["id"].(float64))); err == nil {
		t.Error("the file no question has is still there")
	}
}
