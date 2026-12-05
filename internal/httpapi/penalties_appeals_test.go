package httpapi_test

import (
	"fmt"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// resident returns a resident linked to the punished account and their token.
func (p *penEnv) resident() (domain.User, string) {
	p.t.Helper()
	u := p.mkUser("+380500000098")
	if err := p.r.Channels.Create(ctx, &domain.Channel{UserID: u.ID, Type: "telegram", ExternalID: penTarget, ChatID: penTarget}); err != nil {
		p.t.Fatal(err)
	}
	return u, p.login(u)
}

func (p *penEnv) appeal(u domain.User, pen domain.Penalty) {
	p.t.Helper()
	if _, err := p.api.Penalties.AppealFromCabinet(ctx, u.ID, pen.ID, "unfair"); err != nil {
		p.t.Fatal(err)
	}
}

func TestAppealsAPI(t *testing.T) {
	p := newPenEnv(t)
	u, _ := p.resident()
	decided := p.issue(domain.PenaltyWarning, 0)
	p.appeal(u, decided)
	if _, err := p.api.Penalties.DecideAppeal(ctx, decided.ID, false, "no", domain.Actor{UserID: &p.admin.ID}); err != nil {
		t.Fatal(err)
	}
	open := p.issue(domain.PenaltyWarning, 0)
	p.appeal(u, open)
	r := p.do("GET", "/api/v1/admin/penalties/appeals", nil, p.tok, "")
	list, total := items(t, r)
	if r.Code != 200 || total != 2 || r.json()["open"] != float64(1) || len(list) != 2 {
		t.Fatalf("list = %d %s", r.Code, r.Body)
	}
	if v := p.do("GET", "/api/v1/admin/summary", nil, p.tok, "").json(); v["openAppeals"] != float64(1) {
		t.Errorf("summary openAppeals = %v", v["openAppeals"])
	}
	first := list[0].(map[string]any)
	ap, _ := first["appeal"].(map[string]any)
	pen, _ := first["penalty"].(map[string]any)
	if ap["state"] != "open" || ap["text"] != "unfair" || pen["id"] != float64(open.ID) {
		t.Fatalf("first = %v", first)
	}
	path := fmt.Sprintf("/api/v1/admin/penalties/%d/appeal", open.ID)
	if r := p.do("POST", path, map[string]any{"accept": false, "answer": ""}, p.tok, ""); r.Code != 422 || fields(r)["answer"] != "required" {
		t.Fatalf("reject without answer = %d %s", r.Code, r.Body)
	}
	if r := p.do("POST", path, map[string]any{"accept": true, "answer": "sorry"}, p.tok, ""); r.Code != 200 || r.json()["state"] != "accepted" {
		t.Fatalf("accept = %d %s", r.Code, r.Body)
	}
	d := p.do("GET", fmt.Sprintf("/api/v1/admin/penalties/%d", open.ID), nil, p.tok, "").json()
	dap, _ := d["appeal"].(map[string]any)
	if d["annulledAt"] == nil || dap["state"] != "accepted" || dap["answer"] != "sorry" || dap["delivery"] != "pending" ||
		dap["decidedBy"] == nil || dap["via"] != "cabinet" {
		t.Fatalf("detail = %v", d)
	}
	if r := p.do("POST", path, map[string]any{"accept": true}, p.tok, ""); r.Code != 409 {
		t.Fatalf("decide twice = %d", r.Code)
	}
	_, tok := p.resident2()
	if r := p.do("GET", "/api/v1/admin/penalties/appeals", nil, tok, ""); r.Code != 403 {
		t.Fatalf("resident = %d", r.Code)
	}
	if _, err := p.api.Modules.SetEnabled(ctx, domain.PenaltiesCode, false, domain.Actor{UserID: &p.admin.ID}); err != nil {
		t.Fatal(err)
	}
	if r := p.do("GET", "/api/v1/admin/penalties/appeals", nil, p.tok, ""); r.Code != 404 {
		t.Fatalf("module off = %d", r.Code)
	}
}

func (p *penEnv) resident2() (domain.User, string) {
	u := p.mkUser("+380500000097")
	return u, p.login(u)
}

func TestPenaltyDetailNoWaitingAppeal(t *testing.T) {
	p := newPenEnv(t)
	pen := p.issue(domain.PenaltyWarning, 0)
	if _, err := p.api.Penalties.StartAppeal(ctx, "telegram", penTarget, pen.ID); err != nil {
		t.Fatal(err)
	}
	d := p.do("GET", fmt.Sprintf("/api/v1/admin/penalties/%d", pen.ID), nil, p.tok, "").json()
	if d["appeal"] != nil || d["annulledAt"] != nil {
		t.Fatalf("detail = %v", d)
	}
}

func TestPenaltySettingsAppealFields(t *testing.T) {
	p := newPenEnv(t)
	got := p.do("GET", "/api/v1/admin/penalties/settings", nil, p.tok, "").json()
	if got["appealsTo"] != "admins" {
		t.Fatalf("defaults = %v", got)
	}
	r := p.do("PUT", "/api/v1/admin/penalties/settings", map[string]any{"notifyPerson": true, "quickDurations": []string{"1h"},
		"appealsTo": "labels", "appealLabelIds": []int64{}}, p.tok, "")
	if r.Code != 422 || fields(r)["appealLabelIds"] != "required" {
		t.Fatalf("labels without ids = %d %s", r.Code, r.Body)
	}
}
