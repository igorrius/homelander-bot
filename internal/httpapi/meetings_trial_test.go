package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// again saves another draft with these settings on top.
func (v *cabinetVoting) again(set map[string]any) (at string, m map[string]any) {
	v.t.Helper()
	m = v.do("POST", meetingsPath, map[string]any{"title": "Ще одні"}, v.admin, "").json()
	at = fmt.Sprintf("%s/%v", meetingsPath, m["id"])
	b := draftBody(m)
	for k, x := range set {
		b["settings"].(map[string]any)[k] = x
	}
	r := v.do("PUT", at, b, v.admin, "")
	if r.Code != 200 {
		v.t.Fatalf("save = %d %s", r.Code, r.Body)
	}
	return at, r.json()
}

func (v *cabinetVoting) told() []string {
	v.t.Helper()
	before := len(v.msgr.sent)
	if err := v.api.Meetings.TellDue(ctx); err != nil {
		v.t.Fatal(err)
	}
	v.deliver()
	var out []string
	for range v.msgr.sent[before:] {
		out = append(out, v.msgr.last())
	}
	return out
}

func (v *cabinetVoting) label(name string, people ...domain.User) int64 {
	v.t.Helper()
	l, err := v.api.Labels.Create(ctx, name, "", domain.Actor{})
	if err != nil {
		v.t.Fatal(err)
	}
	for _, u := range people {
		if err := v.r.Labels.Bind(ctx, l.ID, domain.LabelTarget{Type: domain.TargetUser, ID: u.ID}); err != nil {
			v.t.Fatal(err)
		}
	}
	return l.ID
}

func TestMeetingTrial(t *testing.T) {
	v := cabinetEnv(t, false)
	v.told() // the real voting's own invitation
	tester := v.mkResident("+380500000078", v.apt(v.house, 3))
	tok := v.login(tester)

	_, m := v.again(map[string]any{"trial": true})
	if got := issueCodes(m); !strings.Contains(got, "!no_labels") {
		t.Fatalf("a trial without labels = %q", got)
	}
	_, m = v.again(map[string]any{"trial": true, "labelIds": []int64{v.label("empty")}})
	if got := issueCodes(m); !strings.Contains(got, "!trial_nobody") {
		t.Fatalf("a trial of nobody = %q", got)
	}
	at, m := v.again(map[string]any{"trial": true, "tell": "nobody", "labelIds": []int64{v.label("testers", tester)}})
	if m["ready"] != true || m["tell"] != 1.0 || m["trial"] != true {
		t.Fatalf("trial = %v, issues %q", m, issueCodes(m))
	}
	r := v.do("POST", at+"/start", map[string]any{"rev": m["rev"]}, v.admin, "")
	if r.Code != 200 {
		t.Fatalf("start = %d %s", r.Code, r.Body)
	}
	if roll := r.json()["roll"].(map[string]any); roll["premises"] != 1.0 || roll["area"] != 4500.0 || roll["weight"] != 4500.0 {
		t.Errorf("roll = %v", roll)
	}
	if got := v.told(); len(got) != 1 || !strings.Contains(got[0], "(пробне)") {
		t.Errorf("told %q", got)
	}
	// The real owner neither sees nor reaches it.
	my := strings.Replace(at, "/admin/", "/me/", 1)
	if r := v.do("GET", "/api/v1/me/meetings", nil, v.tok, ""); strings.Contains(r.Body.String(), "Ще одні") {
		t.Errorf("the owner sees the trial: %s", r.Body)
	}
	for _, path := range []string{my, my + "/turnout"} {
		if r := v.do("GET", path, nil, v.tok, ""); r.Code != 404 {
			t.Errorf("%s for the owner = %d", path, r.Code)
		}
	}
	x := v.do("GET", my, nil, tok, "").json()
	vote := firstVote(x)
	if vote["no"] != "" || x["trial"] != true {
		t.Fatalf("the tester's vote = %v", vote)
	}
	qs := []map[string]any{}
	for _, q := range x["questions"].([]any) {
		qs = append(qs, map[string]any{"questionId": q.(map[string]any)["id"], "answer": "for"})
	}
	r = v.do("POST", fmt.Sprintf("%s/votes/%v/sheet", my, vote["id"]), map[string]any{"answers": qs}, tok, "")
	if r.Code != 201 {
		t.Fatalf("prepare = %d %s", r.Code, r.Body)
	}
	doc := r.json()["documentId"]
	if r := v.sign(tok, doc, "ok:777"); r.Code != 201 {
		t.Fatalf("sign = %d %s", r.Code, r.Body)
	}
	v.confirm(doc, true)
	if b := firstVote(v.do("GET", my, nil, tok, "").json())["ballot"]; b == nil {
		t.Error("the trial's vote did not count")
	}
	// The real voting is as it was.
	if n := v.do("GET", v.at+"/results", nil, v.admin, "").json()["turnout"].(map[string]any)["voted"]; n != 0.0 {
		t.Errorf("the real voting's turnout = %v", n)
	}
	// A copy of a trial is a real draft.
	id := at[strings.LastIndex(at, "/")+1:]
	var from int64
	_, _ = fmt.Sscan(id, &from)
	c := v.do("POST", meetingsPath, map[string]any{"title": "Справжні", "from": from}, v.admin, "").json()
	if set := c["settings"].(map[string]any); set["trial"] != false || set["tell"] != "voters" || len(set["labelIds"].([]any)) != 0 {
		t.Errorf("a copy's settings = %v", set)
	}
}

func TestMeetingTell(t *testing.T) {
	v := cabinetEnv(t, false)
	v.told()
	other := v.mkResident("+380500000078", v.apt(v.house, 3))
	for _, c := range []struct {
		tell   string
		labels []int64
		n      int
	}{
		{"voters", nil, 1},
		{"nobody", nil, 0},
		{"labels", []int64{v.label("owners", v.owner, other)}, 1}, // a label gives nobody a vote
		{"labels", []int64{v.label("others", other)}, 0},
	} {
		at, m := v.again(map[string]any{"tell": c.tell, "labelIds": c.labels})
		if m["tell"] != float64(c.n) {
			t.Errorf("%s: will tell %v, want %d", c.tell, m["tell"], c.n)
		}
		r := v.do("POST", at+"/start", map[string]any{"rev": m["rev"]}, v.admin, "")
		if r.Code != 200 {
			t.Fatalf("start = %d %s", r.Code, r.Body)
		}
		if roll := r.json()["roll"].(map[string]any); roll["votes"] != 1.0 {
			t.Errorf("%s changed who votes: %v", c.tell, roll)
		}
		if got := v.told(); len(got) != c.n {
			t.Errorf("%s: told %d, want %d", c.tell, len(got), c.n)
		}
	}
	if _, m := v.again(map[string]any{"tell": "labels"}); !strings.Contains(issueCodes(m), "!no_labels") {
		t.Errorf("no labels chosen = %q", issueCodes(m))
	}
}
