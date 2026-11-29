package httpapi_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const (
	penYard   = "-1001000000111"
	penTarget = "2000001"
)

type penEnv struct {
	*apiEnv
	tok   string
	admin domain.User
	yard  domain.Chat
}

func newPenEnv(t *testing.T) *penEnv {
	e := newAPIEnv(t)
	adm := e.mkUser("+380500000099", admin)
	tok := e.login(adm)
	a := domain.Actor{UserID: &adm.ID}
	if _, err := e.api.Modules.SetEnabled(ctx, domain.PenaltiesCode, true, a); err != nil {
		t.Fatal(err)
	}
	info := domain.ChatInfo{Messenger: "telegram", ExternalID: penYard, Kind: domain.ChatKindSupergroup, Title: "Our yard"}
	if err := e.api.Chats.BotAdded(ctx, info, adm.Phone, domain.BotRights{Status: domain.BotAdministrator, CanSend: true, CanRestrict: true, CanDelete: true}); err != nil {
		t.Fatal(err)
	}
	yard, err := e.r.Chats.GetByExternal(ctx, "telegram", penYard)
	if err != nil || yard.State != domain.ChatAccepted {
		t.Fatalf("yard = %+v, %v", yard, err)
	}
	return &penEnv{apiEnv: e, tok: tok, admin: adm, yard: yard}
}

func (p *penEnv) issue(kind domain.PenaltyKind, d time.Duration) domain.Penalty {
	p.t.Helper()
	r := domain.IssueRequest{Kind: kind, Messenger: "telegram", ExternalUserID: penTarget, Name: "Test Person", ChatIDs: []int64{p.yard.ID},
		Via: domain.ViaPanel, Evidence: &domain.Evidence{Kind: "text", Text: "rude words", ChatID: p.yard.ID, MessageID: "77"}}
	if d > 0 {
		r.Duration = &d
	}
	pen, err := p.api.Penalties.Issue(ctx, r, domain.Actor{UserID: &p.admin.ID})
	if err != nil {
		p.t.Fatal(err)
	}
	return pen
}

func TestPenaltiesListActive(t *testing.T) {
	p := newPenEnv(t)
	mute := p.issue(domain.PenaltyMute, time.Hour)
	p.issue(domain.PenaltyWarning, 0)
	list, total := items(t, p.do("GET", "/api/v1/admin/penalties?active=1", nil, p.tok, ""))
	if total != 1 || len(list) != 1 {
		t.Fatalf("active = %v", list)
	}
	got := list[0].(map[string]any)
	person := got["person"].(map[string]any)
	chats := got["chats"].([]any)
	if got["id"] != float64(mute.ID) || got["kind"] != "mute" || got["state"] != "active" || person["externalId"] != penTarget ||
		len(chats) != 1 || chats[0].(map[string]any)["title"] != "Our yard" || got["issuedBy"].(map[string]any)["id"] != float64(p.admin.ID) {
		t.Errorf("item = %v", got)
	}
	if _, ok := got["evidence"]; ok {
		t.Error("the list carries evidence")
	}
	_, all := items(t, p.do("GET", "/api/v1/admin/penalties", nil, p.tok, ""))
	if all != 2 {
		t.Errorf("all = %v", all)
	}
}

func TestPenaltyDetailHasEvidenceAndChats(t *testing.T) {
	p := newPenEnv(t)
	pen := p.issue(domain.PenaltyMute, time.Hour)
	got := p.do("GET", fmt.Sprintf("/api/v1/admin/penalties/%d", pen.ID), nil, p.tok, "").json()
	ev := got["evidence"].(map[string]any)
	chats := got["chats"].([]any)
	audit := got["audit"].([]any)
	if ev["text"] != "rude words" || len(chats) != 1 || len(audit) != 1 || audit[0].(map[string]any)["action"] != "penalty.issued" {
		t.Errorf("detail = %v", got)
	}
	if got["notice"] != "pending" {
		t.Errorf("notice = %v", got["notice"])
	}
}

func TestPenaltyLiftOneChat(t *testing.T) {
	p := newPenEnv(t)
	pen := p.issue(domain.PenaltyMute, time.Hour)
	r := p.do("POST", fmt.Sprintf("/api/v1/admin/penalties/%d/lift", pen.ID), map[string]any{"chatId": p.yard.ID}, p.tok, "")
	if r.Code != 204 {
		t.Fatalf("lift = %d %s", r.Code, r.Body)
	}
	rows, _ := p.r.Penalties.Chats(ctx, pen.ID)
	if rows[0].State != domain.PenaltyLifted {
		t.Errorf("rows = %+v", rows)
	}
	if r := p.do("POST", fmt.Sprintf("/api/v1/admin/penalties/%d/lift", pen.ID), map[string]any{}, p.tok, ""); r.Code != 409 {
		t.Errorf("second lift = %d", r.Code)
	}
}

func TestPenaltiesPerson(t *testing.T) {
	p := newPenEnv(t)
	p.issue(domain.PenaltyWarning, 0)
	if err := p.r.Penalties.SeeMember(ctx, domain.SeenMember{ChatID: p.yard.ID, Messenger: "telegram", ExternalUserID: penTarget,
		Name: "Test Person", Username: "tester", LastSeenAt: p.now}); err != nil {
		t.Fatal(err)
	}
	got := p.do("GET", "/api/v1/admin/penalties/people/telegram/"+penTarget, nil, p.tok, "").json()
	person := got["person"].(map[string]any)
	if person["name"] != "Test Person" || person["username"] != "tester" || person["userId"] != nil || len(got["items"].([]any)) != 1 {
		t.Errorf("person = %v", got)
	}
	chats := person["chats"].([]any)
	if len(chats) != 1 || chats[0].(map[string]any)["title"] != "Our yard" {
		t.Errorf("seen in = %v", chats)
	}
}

func TestUserPenalties(t *testing.T) {
	p := newPenEnv(t)
	u := p.mkUser("+380500000010")
	if err := p.r.Channels.Create(ctx, &domain.Channel{UserID: u.ID, Type: "telegram", ExternalID: penTarget, ChatID: penTarget}); err != nil {
		t.Fatal(err)
	}
	p.issue(domain.PenaltyWarning, 0)
	got := p.do("GET", fmt.Sprintf("/api/v1/admin/users/%d/penalties", u.ID), nil, p.tok, "").json()
	if list := got["items"].([]any); len(list) != 1 || list[0].(map[string]any)["person"].(map[string]any)["userId"] != float64(u.ID) {
		t.Errorf("user penalties = %v", got)
	}
}

func TestPenaltiesModuleOff(t *testing.T) {
	p := newPenEnv(t)
	if _, err := p.api.Modules.SetEnabled(ctx, domain.PenaltiesCode, false, domain.Actor{UserID: &p.admin.ID}); err != nil {
		t.Fatal(err)
	}
	if r := p.do("GET", "/api/v1/admin/penalties", nil, p.tok, ""); r.Code != 404 {
		t.Errorf("module off = %d", r.Code)
	}
}

func TestPenaltiesNonAdmin(t *testing.T) {
	p := newPenEnv(t)
	tok := p.login(p.mkUser("+380500000011"))
	for _, path := range []string{"/api/v1/admin/penalties", "/api/v1/admin/penalties/1", "/api/v1/admin/penalties/people/telegram/1", "/api/v1/admin/users/1/penalties"} {
		if r := p.do("GET", path, nil, tok, ""); r.Code != 403 {
			t.Errorf("%s = %d", path, r.Code)
		}
	}
}
