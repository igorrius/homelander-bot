package httpapi_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
)

// signCheck passes "ok:<tax number>", can't finish "retry" and refuses anything else.
type signCheck struct{}

func (signCheck) VerifySignature(_ context.Context, sig, _ []byte) (domain.SignatureCheck, error) {
	c := domain.SignatureCheck{Format: "CAdES-T", CertName: "Іваненко Іван", CertIssuer: "КНЕДП", CertSerial: "01", Qualified: true}
	switch s := string(sig); {
	case s == "garbage":
		return c, errors.New("not a signature")
	case strings.HasPrefix(s, "retry"):
		c.Outcome = domain.CheckRetry
	case strings.HasPrefix(s, "ok:"):
		c.Outcome, c.TaxID = domain.CheckPassed, s[3:]
	default:
		c.Outcome, c.Reason = domain.CheckFailed, domain.SigReasonOtherDocument
	}
	return c, nil
}

func (v signCheck) ReadSigner(ctx context.Context, sig, doc []byte) (domain.SignatureCheck, error) {
	return v.VerifySignature(ctx, sig, doc)
}

type cabinetVoting struct {
	*apiEnv
	admin string
	at    string // the panel's path
	my    string // the cabinet's
	own   float64
	qs    []float64
	now   time.Time
	owner domain.User
	tok   string
}

// cabinetEnv is a running voting whose only confirmed owner has an account, on the second day of the survey.
func cabinetEnv(t *testing.T, revote bool) *cabinetVoting {
	t.Helper()
	e, tok := meetingEnv(t)
	v := &cabinetVoting{apiEnv: e, admin: tok}
	m := e.api.Meetings
	e.api.Signatures = &domain.SignatureService{R: e.r, Now: func() time.Time { return v.now }, Modules: e.api.Modules, Store: docstore.New(t.TempDir()),
		Verifier: signCheck{}, Secret: []byte("test-secret"), Notifier: e.api.Notifier, I18n: e.api.Users.I18n, PublicURL: "https://example.com",
		Sources: map[string]domain.SignSource{domain.SignSourceMeeting: m.SignSource()}}
	m.Signatures, m.Notifier, m.PublicURL, m.Location = e.api.Signatures, e.api.Notifier, "https://example.com", time.UTC
	e.api.Modules.Defs = append(e.api.Modules.Defs, on(e.api.Signatures.Def()))
	if err := e.api.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	e.rebuild()
	v.at, v.own, v.qs = openVoting(t, e, tok, revote)
	v.my = strings.Replace(v.at, "/admin/", "/me/", 1)
	v.now = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	m.Now = func() time.Time { return v.now }
	v.owner = e.mkResident("+380500000077", e.apt(e.house, 2))
	v.tok = e.login(v.owner)
	card, err := e.r.Property.Owner(ctx, v.card())
	if err != nil {
		t.Fatal(err)
	}
	card.UserID = &v.owner.ID
	if err := e.r.Property.UpdateOwner(ctx, &card); err != nil {
		t.Fatal(err)
	}
	return v
}

// card is the owner's id in the register.
func (v *cabinetVoting) card() int64 {
	r := v.do("GET", v.at+"/voters", nil, v.admin, "").json()["items"].([]any)[0].(map[string]any)
	return int64(r["ownerId"].(float64))
}

func (v *cabinetVoting) mine(tok string) map[string]any {
	v.t.Helper()
	r := v.do("GET", v.my, nil, tok, "")
	if r.Code != 200 {
		v.t.Fatalf("my meeting = %d %s", r.Code, r.Body)
	}
	return r.json()
}

func (v *cabinetVoting) prepare(tok string, as ...string) resp {
	v.t.Helper()
	return v.do("POST", fmt.Sprintf("%s/votes/%v/sheet", v.my, v.own), map[string]any{"answers": answers(v.qs, as...)}, tok, "")
}

func (v *cabinetVoting) sign(tok string, doc any, body string) resp {
	v.t.Helper()
	return v.upload(tok, fmt.Sprintf("/api/v1/me/signatures/%v/sign", doc), body)
}

func (v *cabinetVoting) upload(tok, path, body string) resp {
	v.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "sheet.p7s")
	_, _ = fw.Write([]byte(body))
	_ = mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-Requested-With", "homelander")
	req.AddCookie(&http.Cookie{Name: httpapi.SessionCookie, Value: tok})
	rec := httptest.NewRecorder()
	v.h.ServeHTTP(rec, req)
	return resp{rec, v.t}
}

func firstVote(m map[string]any) map[string]any { return m["votes"].([]any)[0].(map[string]any) }

// confirm has the admin confirm the person's first certificate.
func (v *cabinetVoting) confirm(doc any, ok bool) {
	v.t.Helper()
	d := v.do("GET", fmt.Sprintf("/api/v1/admin/signatures/%v", doc), nil, v.admin, "").json()
	sigs := d["signatures"].([]any)
	sig := sigs[len(sigs)-1].(map[string]any)["id"]
	if r := v.do("POST", fmt.Sprintf("/api/v1/admin/signatures/%v/signatures/%v/review", doc, sig), map[string]any{"confirm": ok}, v.admin, ""); r.Code != 200 {
		v.t.Fatalf("review = %d %s", r.Code, r.Body)
	}
}

func TestMeetingCabinetVote(t *testing.T) {
	v := cabinetEnv(t, true)
	mine := v.mine(v.tok)
	vote := firstVote(mine)
	if vote["no"] != "" || vote["weight"] != 5000.0 || vote["ballot"] != nil || vote["sheet"] != nil || mine["results"] == nil || mine["seeTurnout"] != true {
		t.Fatalf("my vote = %v", mine)
	}
	if r := v.prepare(v.tok, "", "for"); r.Code != 422 || fieldOf(r, "answers.3") != "required" {
		t.Errorf("a missing answer = %d %s", r.Code, r.Body)
	}
	r := v.prepare(v.tok, "", "for", "against")
	if r.Code != 201 || r.json()["state"] != "unsigned" {
		t.Fatalf("prepare = %d %s", r.Code, r.Body)
	}
	first := r.json()["documentId"]
	if r := v.prepare(v.tok, "", "for", "against"); r.json()["documentId"] != first {
		t.Errorf("the same answers made another sheet: %s", r.Body)
	}
	pdf := v.do("GET", fmt.Sprintf("/api/v1/me/signatures/%v/document", first), nil, v.tok, "")
	if pdf.Code != 200 || !bytes.HasPrefix(pdf.Body.Bytes(), []byte("%PDF")) {
		t.Fatalf("the sheet = %d", pdf.Code)
	}
	// Other answers before signing: a new sheet, and the old one can't be signed.
	doc := v.prepare(v.tok, "", "for", "for").json()["documentId"]
	if doc == first {
		t.Fatal("other answers kept the old sheet")
	}
	if r := v.sign(v.tok, first, "ok:123"); r.Code != 404 {
		t.Errorf("signing the old sheet = %d %s", r.Code, r.Body)
	}
	if r := v.do("GET", "/api/v1/me/signatures", nil, v.tok, ""); strings.TrimSpace(r.Body.String()) != "[]" {
		t.Errorf("the sheets are listed among the documents: %s", r.Body)
	}
	if r := v.sign(v.tok, doc, "wrong"); r.Code != 201 || r.json()["status"] != "rejected" {
		t.Fatalf("a wrong signature = %d %s", r.Code, r.Body)
	}
	if r := v.sign(v.tok, doc, "ok:123"); r.json()["status"] != "confirm" {
		t.Fatalf("sign = %d %s", r.Code, r.Body)
	}
	if vote := firstVote(v.mine(v.tok)); vote["no"] != "checking" || vote["sheet"].(map[string]any)["state"] != "confirm" {
		t.Errorf("waiting = %v", vote)
	}
	if r := v.prepare(v.tok, "", "against", "for"); fieldOf(r, "vote") != "checking" {
		t.Errorf("another sheet while one is checked = %d %s", r.Code, r.Body)
	}
	if q := question(v.apiEnv, v.at, v.admin, 2); q["for"] != 0.0 {
		t.Errorf("counted before the check: %v", q)
	}
	// Whoever looks after the signatures sees whom to confirm, but not how they voted.
	_, keeper := v.holder("+380500000003", v.withRole("keeper", domain.PermSignaturesManage))
	d := v.do("GET", fmt.Sprintf("/api/v1/admin/signatures/%v", doc), nil, keeper, "")
	if d.Code != 200 {
		t.Fatalf("the document = %d", d.Code)
	}
	file := d.json()["file"].(map[string]any)["id"]
	for _, p := range []string{fmt.Sprintf("files/%v", file), "bundle", "copy"} {
		if r := v.do("GET", fmt.Sprintf("/api/v1/admin/signatures/%v/%s", doc, p), nil, keeper, ""); r.Code != 403 {
			t.Errorf("%s = %d", p, r.Code)
		}
	}
	if r := v.do("POST", fmt.Sprintf("/api/v1/admin/signatures/%v/cancel", doc), nil, v.admin, ""); r.Code != 409 {
		t.Errorf("an admin withdrew a voting sheet: %d", r.Code)
	}
	v.confirm(doc, true)
	vote = firstVote(v.mine(v.tok))
	if b, _ := vote["ballot"].(map[string]any); b == nil || b["electronic"] != true || b["signedOn"] != "2026-12-02" || len(b["answers"].([]any)) != 2 ||
		vote["sheet"].(map[string]any)["state"] != "counted" || vote["no"] != "" {
		t.Fatalf("counted = %v", vote)
	}
	if q := question(v.apiEnv, v.at, v.admin, 3); q["for"] != 5000.0 {
		t.Errorf("question 3 = %v", q)
	}
	res := v.do("GET", v.at+"/results", nil, v.admin, "").json()["turnout"].(map[string]any)
	if res["sheets"] != 1.0 || res["electronic"] != 1.0 || res["noScan"] != 0.0 || res["checking"] != 0.0 {
		t.Errorf("turnout = %v", res)
	}
	v.deliver()
	if m := v.msgr.last(); !strings.Contains(m, "зараховано") || !strings.Contains(m, "/my/meetings/") {
		t.Errorf("the bot wrote %q", m)
	}
	ballot := v.do("GET", v.at+"/ballots?state=electronic", nil, v.admin, "").json()["items"].([]any)[0].(map[string]any)
	if r := v.do("GET", fmt.Sprintf("%s/ballots/%v/bundle", v.at, ballot["id"]), nil, v.admin, ""); r.Code != 200 || r.Header().Get("Content-Type") != "application/zip" {
		t.Errorf("bundle = %d", r.Code)
	}

	// Changing the vote: the known certificate counts at once and the old sheet stays, annulled.
	doc = v.prepare(v.tok, "", "against", "for").json()["documentId"]
	if r := v.sign(v.tok, doc, "ok:123"); r.json()["status"] != "valid" {
		t.Fatalf("sign again = %d %s", r.Code, r.Body)
	}
	if q := question(v.apiEnv, v.at, v.admin, 2); q["for"] != 0.0 || q["against"] != 5000.0 {
		t.Errorf("after the change = %v", q)
	}
	if n := v.do("GET", v.at+"/ballots?state=annulled", nil, v.admin, "").json()["total"]; n != 1.0 {
		t.Errorf("annulled = %v", n)
	}
}

func TestMeetingCabinetVoteOnce(t *testing.T) {
	v := cabinetEnv(t, false)
	doc := v.prepare(v.tok, "", "for", "for").json()["documentId"]
	if r := v.sign(v.tok, doc, "ok:123"); r.Code != 201 {
		t.Fatalf("sign = %d %s", r.Code, r.Body)
	}
	// The board enters the same share from paper while the signature waits: the first one entered stands.
	if r := v.do("POST", v.at+"/ballots", sheetOf([]any{map[string]any{"ownershipId": v.own}}, answers(v.qs, "", "against", "against"),
		map[string]any{"signedOn": "2026-12-01"}), v.admin, ""); r.Code != 201 {
		t.Fatalf("paper = %d %s", r.Code, r.Body)
	}
	v.confirm(doc, true)
	vote := firstVote(v.mine(v.tok))
	if s := vote["sheet"].(map[string]any); s["state"] != "refused" || s["refused"] != "already_voted" {
		t.Errorf("sheet = %v", s)
	}
	if b := vote["ballot"].(map[string]any); b["electronic"] != false || vote["no"] != "already_voted" {
		t.Errorf("vote = %v", vote)
	}
	if q := question(v.apiEnv, v.at, v.admin, 2); q["against"] != 5000.0 || q["for"] != 0.0 {
		t.Errorf("question 2 = %v", q)
	}
	v.deliver()
	if m := v.msgr.last(); !strings.Contains(m, "не зараховано") {
		t.Errorf("the bot wrote %q", m)
	}
}

func TestMeetingCabinetClosedBeforeCheck(t *testing.T) {
	v := cabinetEnv(t, false)
	doc := v.prepare(v.tok, "", "for", "for").json()["documentId"]
	v.sign(v.tok, doc, "ok:123")
	if n := v.do("GET", v.at+"/results", nil, v.admin, "").json()["turnout"].(map[string]any)["checking"]; n != 1.0 {
		t.Errorf("checking = %v", n)
	}
	v.do("POST", v.at+"/close", nil, v.admin, "")
	v.confirm(doc, true)
	if s := firstVote(v.mine(v.tok))["sheet"].(map[string]any); s["refused"] != "closed" {
		t.Errorf("sheet = %v", s)
	}
	if r := v.do("POST", v.at+"/reopen", nil, v.admin, ""); r.Code != 200 {
		t.Fatalf("reopen = %d %s", r.Code, r.Body)
	}
	if q := question(v.apiEnv, v.at, v.admin, 2); q["for"] != 5000.0 {
		t.Errorf("not counted once reopened: %v", q)
	}
}

func TestMeetingCabinetRights(t *testing.T) {
	v := cabinetEnv(t, false)
	other := v.mkResident("+380500000078", v.apt(v.house, 3))
	tok := v.login(other)
	if vs := v.mine(tok)["votes"].([]any); len(vs) != 0 {
		t.Fatalf("a stranger votes: %v", vs)
	}
	if r := v.prepare(tok, "", "for", "for"); r.Code != 404 {
		t.Errorf("a stranger's sheet = %d %s", r.Code, r.Body)
	}
	// A representative votes under a checked power of attorney that acts now.
	poa := domain.PowerOfAttorney{PremiseID: v.apt(v.house, 2), OwnerID: v.card(), RepUserID: &other.ID, RepName: "Петренко Петро",
		Scope: "голосування", ValidFrom: "2026-01-01"}
	poa.State = domain.StatePending
	if err := v.r.Property.CreatePOA(ctx, &poa); err != nil {
		t.Fatal(err)
	}
	if vs := v.mine(tok)["votes"].([]any); len(vs) != 0 {
		t.Fatalf("an unchecked power of attorney votes: %v", vs)
	}
	poa.State = domain.StateVerified
	if err := v.r.Property.UpdatePOA(ctx, &poa); err != nil {
		t.Fatal(err)
	}
	if vote := firstVote(v.mine(tok)); vote["rep"] != true || vote["no"] != "" {
		t.Fatalf("the representative's vote = %v", vote)
	}
	doc := v.prepare(v.tok, "", "for", "for").json()["documentId"]
	if r := v.sign(tok, doc, "ok:9"); r.Code != 404 {
		t.Errorf("signing another's sheet = %d", r.Code)
	}
	v.sign(v.tok, doc, "ok:123")
	v.confirm(doc, true)
	// The owner voted: the representative sees that, not how.
	if b := firstVote(v.mine(tok))["ballot"].(map[string]any); b["answers"] != nil || b["documentId"] != 0.0 {
		t.Errorf("the representative sees the owner's answers: %v", b)
	}
	if b := firstVote(v.mine(v.tok))["ballot"].(map[string]any); len(b["answers"].([]any)) != 2 {
		t.Errorf("the owner does not see their own answers: %v", b)
	}
	// The owner may still print the sheet to fill in by hand.
	if r := v.do("GET", fmt.Sprintf("%s/votes/%v/sheet", v.my, v.own), nil, v.tok, ""); r.Code != 200 || r.Header().Get("Content-Type") != "application/pdf" {
		t.Errorf("print = %d %s", r.Code, r.Body)
	}
}

func TestMeetingCabinetOutsideSurvey(t *testing.T) {
	v := cabinetEnv(t, false)
	doc := v.prepare(v.tok, "", "for", "for").json()["documentId"]
	v.now = time.Date(2027, 3, 1, 10, 0, 0, 0, time.UTC)
	if vote := firstVote(v.mine(v.tok)); vote["no"] != "late" {
		t.Errorf("after the survey = %v", vote)
	}
	if r := v.sign(v.tok, doc, "ok:123"); r.Code != 422 || fieldOf(r, "file") != "vote_late" {
		t.Errorf("a late signature = %d %s", r.Code, r.Body)
	}
}

func TestMeetingReminders(t *testing.T) {
	v := cabinetEnv(t, false)
	m := v.api.Meetings
	sent := func() int {
		t.Helper()
		before := len(v.msgr.sent)
		if err := m.TellDue(ctx); err != nil {
			t.Fatal(err)
		}
		v.deliver()
		return len(v.msgr.sent) - before
	}
	v.now = time.Date(2026, 12, 2, 5, 0, 0, 0, time.UTC)
	if n := sent(); n != 0 {
		t.Errorf("wrote %d at night", n)
	}
	v.now = time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	if n := sent(); n != 1 || !strings.Contains(v.msgr.last(), "Почалося голосування") {
		t.Errorf("invited %d: %q", n, v.msgr.last())
	}
	if n := sent(); n != 0 {
		t.Errorf("invited again: %d", n)
	}
	if r := v.do("POST", v.at+"/remind", nil, v.admin, ""); fieldOf(r, "remind") != "too_often" {
		t.Errorf("reminded the same day = %d %s", r.Code, r.Body)
	}
	v.now = v.now.AddDate(0, 0, 2)
	if r := v.do("POST", v.at+"/remind", nil, v.admin, ""); r.Code != 200 || r.json()["people"] != 1.0 {
		t.Errorf("remind = %d %s", r.Code, r.Body)
	}
	v.deliver()
	doc := v.prepare(v.tok, "", "for", "for").json()["documentId"]
	v.sign(v.tok, doc, "ok:123")
	v.now = v.now.AddDate(0, 0, 2)
	if r := v.do("POST", v.at+"/remind", nil, v.admin, ""); fieldOf(r, "remind") != "nobody" {
		t.Errorf("reminding someone who signed = %d %s", r.Code, r.Body)
	}
}

func TestMeetingCabinetHidesResults(t *testing.T) {
	v := cabinetEnv(t, false)
	mt, err := v.r.Meetings.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	m := mt[0]
	m.Settings.Results, m.Settings.Turnout = domain.SeenByStaff, domain.SeenByStaff
	if err := v.r.Meetings.Update(ctx, &m); err != nil {
		t.Fatal(err)
	}
	if x := v.mine(v.tok); x["results"] != nil || x["seeTurnout"] != false {
		t.Errorf("shown = %v", x)
	}
	if r := v.do("GET", v.my+"/turnout", nil, v.tok, ""); r.Code != 403 {
		t.Errorf("turnout = %d", r.Code)
	}
	v.do("POST", v.at+"/close", nil, v.admin, "")
	if x := v.mine(v.tok); x["results"] == nil || x["seeTurnout"] != true {
		t.Errorf("hidden after closing = %v", x)
	}
	// Residents never see drafts.
	r := v.do("POST", meetingsPath, map[string]any{"title": "Наступні"}, v.admin, "")
	if r := v.do("GET", fmt.Sprintf("/api/v1/me/meetings/%v", r.json()["id"]), nil, v.tok, ""); r.Code != 404 {
		t.Errorf("a draft = %d", r.Code)
	}
	list := v.do("GET", "/api/v1/me/meetings", nil, v.tok, "")
	if !strings.Contains(list.Body.String(), `"votes"`) || strings.Contains(list.Body.String(), "Наступні") {
		t.Errorf("list = %s", list.Body)
	}
}
