package httpapi_test

import (
	"fmt"
	"strings"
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

// withRules turns the Pages module on and publishes a default rules page.
func (p *penEnv) withRules() domain.SimplePage {
	p.t.Helper()
	a := domain.Actor{UserID: &p.admin.ID}
	if _, err := p.api.Modules.SetEnabled(ctx, domain.PagesCode, true, a); err != nil {
		p.t.Fatal(err)
	}
	pages := p.api.SimplePages
	pg, d, err := pages.CreatePage(ctx, domain.NewPageInput{Slug: "rules", Visibility: domain.VisPublic, Title: domain.LocalizedText{"uk": "Правила"}}, a)
	if err != nil {
		p.t.Fatal(err)
	}
	body := domain.LocalizedText{"uk": "## 3. Respect\n1. No insults"}
	if d, err = pages.UpdateDraft(ctx, d.ID, domain.DraftInput{Body: &body, UpdatedAt: &d.UpdatedAt}, a); err != nil {
		p.t.Fatal(err)
	}
	if _, err := pages.Publish(ctx, d.ID, a); err != nil {
		p.t.Fatal(err)
	}
	if _, err := pages.SaveSettings(ctx, domain.PagesSettings{DefaultRulesPageID: &pg.ID}, a); err != nil {
		p.t.Fatal(err)
	}
	return pg
}

func (p *penEnv) issueBody(extra map[string]any) map[string]any {
	b := map[string]any{"kind": "mute", "messenger": "telegram", "externalId": penTarget, "name": "Test Person",
		"chatIds": []int64{p.yard.ID}, "duration": "1d", "note": "rude"}
	for k, v := range extra {
		b[k] = v
	}
	return b
}

func TestPenaltyIssueFromPanel(t *testing.T) {
	p := newPenEnv(t)
	pg := p.withRules()
	r := p.do("POST", "/api/v1/admin/penalties", p.issueBody(map[string]any{"rule": map[string]any{"pageId": pg.ID, "edition": 1, "anchor": "3.1"}}), p.tok, "")
	if r.Code != 201 {
		t.Fatalf("issue = %d %s", r.Code, r.Body)
	}
	got := r.json()
	rule, _ := got["rule"].(map[string]any)
	if got["kind"] != "mute" || got["issuedVia"] != "panel" || rule == nil || rule["anchor"] != "3.1" || rule["text"] != "No insults" ||
		rule["url"] != "https://example.com/p/rules?v=1#3.1" || rule["isCurrent"] != true || rule["title"] != "Правила" {
		t.Fatalf("issued = %v", got)
	}
	items, err := p.r.Outbox.ListByOrigin(ctx, domain.PenaltyAdminOrigin(p.admin.ID))
	if err != nil || len(items) != 0 {
		t.Errorf("admin got a Telegram confirmation: %+v %v", items, err)
	}
}

func TestPenaltyIssueValidation(t *testing.T) {
	p := newPenEnv(t)
	p.withRules()
	for _, c := range []struct {
		extra map[string]any
		field string
	}{
		{map[string]any{"chatIds": []int64{}}, "chats"},
		{map[string]any{"rule": map[string]any{"pageId": 999, "edition": 1, "anchor": "3.1"}}, "rule"},
		{map[string]any{"duration": "3m"}, "duration"},
	} {
		r := p.do("POST", "/api/v1/admin/penalties", p.issueBody(c.extra), p.tok, "")
		if r.Code != 422 || fields(r)[c.field] == nil {
			t.Errorf("%v → %d %s", c.extra, r.Code, r.Body)
		}
	}
	own := "2000099"
	if chans, _ := p.r.Channels.ListByUser(ctx, p.admin.ID); len(chans) > 0 {
		own = chans[0].ExternalID
	} else if err := p.r.Channels.Create(ctx, &domain.Channel{UserID: p.admin.ID, Type: "telegram", ExternalID: own, ChatID: own}); err != nil {
		t.Fatal(err)
	}
	r := p.do("POST", "/api/v1/admin/penalties", p.issueBody(map[string]any{"externalId": own}), p.tok, "")
	if r.Code != 422 || fields(r)["person"] != "self" {
		t.Errorf("self = %d %s", r.Code, r.Body)
	}
}

func TestPenaltyPreview(t *testing.T) {
	p := newPenEnv(t)
	pg := p.withRules()
	got := p.do("POST", "/api/v1/admin/penalties/preview", p.issueBody(map[string]any{"rule": map[string]any{"pageId": pg.ID, "edition": 1, "anchor": "3.1"}}), p.tok, "").json()
	notice, _ := got["notice"].(string)
	if !strings.Contains(notice, "No insults") || !strings.Contains(notice, "Our yard") || got["recent"].(map[string]any)["warnings"] != float64(0) {
		t.Fatalf("preview = %v", got)
	}
	if r := p.do("PUT", "/api/v1/admin/penalties/settings", map[string]any{"notifyPerson": false, "quickDurations": []string{"1h"}}, p.tok, ""); r.Code != 200 {
		t.Fatalf("settings = %d %s", r.Code, r.Body)
	}
	got = p.do("POST", "/api/v1/admin/penalties/preview", p.issueBody(nil), p.tok, "").json()
	if got["notice"] != nil {
		t.Errorf("notices off = %v", got)
	}
}

func TestPenaltyPeopleSearch(t *testing.T) {
	p := newPenEnv(t)
	if err := p.r.Penalties.SeeMember(ctx, domain.SeenMember{ChatID: p.yard.ID, Messenger: "telegram", ExternalUserID: penTarget,
		Name: "Seen Person", Username: "seen_one", LastSeenAt: p.now}); err != nil {
		t.Fatal(err)
	}
	got := p.do("GET", "/api/v1/admin/penalties/people?q=seen", nil, p.tok, "").json()
	list := got["items"].([]any)
	if len(list) != 1 {
		t.Fatalf("people = %v", got)
	}
	hit := list[0].(map[string]any)
	if hit["externalId"] != penTarget || hit["username"] != "seen_one" || hit["userId"] != nil || len(hit["chatIds"].([]any)) != 1 {
		t.Errorf("hit = %v", hit)
	}
}

func TestPenaltyPersonChats(t *testing.T) {
	p := newPenEnv(t)
	info := domain.ChatInfo{Messenger: "telegram", ExternalID: "-1000000000333", Kind: domain.ChatKindGroup, Title: "Old group"}
	if err := p.api.Chats.BotAdded(ctx, info, p.admin.Phone, domain.BotRights{Status: domain.BotAdministrator, CanSend: true, CanRestrict: true, CanDelete: true}); err != nil {
		t.Fatal(err)
	}
	got := p.do("GET", "/api/v1/admin/penalties/people/telegram/"+penTarget+"/chats?kind=mute", nil, p.tok, "").json()
	reasons := map[string]any{}
	for _, c := range got["items"].([]any) {
		m := c.(map[string]any)
		reasons[m["title"].(string)] = m["disabledReason"]
	}
	if reasons["Our yard"] != "" || reasons["Old group"] != "needs_supergroup" {
		t.Errorf("chats = %v", got)
	}
}

func TestPenaltyRules(t *testing.T) {
	p := newPenEnv(t)
	pg := p.withRules()
	got := p.do("GET", fmt.Sprintf("/api/v1/admin/penalties/rules?chatId=%d", p.yard.ID), nil, p.tok, "").json()
	pages := got["pages"].([]any)
	if len(pages) != 1 {
		t.Fatalf("rules = %v", got)
	}
	page := pages[0].(map[string]any)
	its := page["items"].([]any)
	if page["pageId"] != float64(pg.ID) || page["edition"] != float64(1) || len(its) != 2 || its[1].(map[string]any)["anchor"] != "3.1" ||
		its[1].(map[string]any)["text"] != "No insults" {
		t.Errorf("page = %v", page)
	}
}

func TestPenaltyChangeEnd(t *testing.T) {
	p := newPenEnv(t)
	pen := p.issue(domain.PenaltyMute, time.Hour)
	r := p.do("POST", fmt.Sprintf("/api/v1/admin/penalties/%d/end", pen.ID), map[string]any{"duration": "2d", "reason": "again"}, p.tok, "")
	if r.Code != 200 {
		t.Fatalf("end = %d %s", r.Code, r.Body)
	}
	rows, _ := p.r.Penalties.Chats(ctx, pen.ID)
	if !rows[0].EndsAt.Equal(p.now.Add(48 * time.Hour)) {
		t.Errorf("rows = %+v", rows)
	}
	if r := p.do("POST", fmt.Sprintf("/api/v1/admin/penalties/%d/end", pen.ID), map[string]any{"duration": "forever"}, p.tok, ""); r.Code != 200 {
		t.Errorf("forever = %d", r.Code)
	}
	if r := p.do("POST", fmt.Sprintf("/api/v1/admin/penalties/%d/end", pen.ID), map[string]any{"duration": "x"}, p.tok, ""); r.Code != 422 {
		t.Errorf("bad duration = %d", r.Code)
	}
}

func TestPenaltySettingsRoundTrip(t *testing.T) {
	p := newPenEnv(t)
	got := p.do("GET", "/api/v1/admin/penalties/settings", nil, p.tok, "").json()
	if got["notifyPerson"] != true || len(got["quickDurations"].([]any)) != 3 {
		t.Fatalf("defaults = %v", got)
	}
	if r := p.do("PUT", "/api/v1/admin/penalties/settings", map[string]any{"notifyPerson": true, "quickDurations": []string{"forever"}}, p.tok, ""); r.Code != 422 {
		t.Errorf("forever quick = %d", r.Code)
	}
}

func TestPenaltyDTORuleOldEdition(t *testing.T) {
	p := newPenEnv(t)
	pg := p.withRules()
	r := p.do("POST", "/api/v1/admin/penalties", p.issueBody(map[string]any{"rule": map[string]any{"pageId": pg.ID, "edition": 1, "anchor": "3.1"}}), p.tok, "")
	id := r.json()["id"]
	a := domain.Actor{UserID: &p.admin.ID}
	body := domain.LocalizedText{"uk": "## 3. Respect\n1. No insults\n2. New"}
	d, err := p.api.SimplePages.CreateDraft(ctx, pg.ID, nil, domain.DraftInput{Body: &body}, a)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.api.SimplePages.Publish(ctx, d.ID, a); err != nil {
		t.Fatal(err)
	}
	got := p.do("GET", fmt.Sprintf("/api/v1/admin/penalties/%v", id), nil, p.tok, "").json()
	if rule := got["rule"].(map[string]any); rule["isCurrent"] != false || rule["text"] != "No insults" {
		t.Errorf("rule = %v", rule)
	}
	if got["noticeOff"] != false {
		t.Errorf("noticeOff = %v", got["noticeOff"])
	}
}

func TestPenaltyPersonPaging(t *testing.T) {
	p := newPenEnv(t)
	for range 3 {
		p.issue(domain.PenaltyWarning, 0)
	}
	got := p.do("GET", "/api/v1/admin/penalties/people/telegram/"+penTarget+"?limit=2&offset=2", nil, p.tok, "").json()
	if len(got["items"].([]any)) != 1 || got["total"] != float64(3) {
		t.Errorf("person page = %v", got)
	}
	u := p.mkUser("+380500000012")
	if err := p.r.Channels.Create(ctx, &domain.Channel{UserID: u.ID, Type: "telegram", ExternalID: penTarget, ChatID: penTarget}); err != nil {
		t.Fatal(err)
	}
	got = p.do("GET", fmt.Sprintf("/api/v1/admin/users/%d/penalties?limit=2", u.ID), nil, p.tok, "").json()
	if len(got["items"].([]any)) != 2 || got["total"] != float64(3) {
		t.Errorf("user page = %v", got)
	}
}

func TestPenaltyNewRoutesGuarded(t *testing.T) {
	p := newPenEnv(t)
	tok := p.login(p.mkUser("+380500000013"))
	routes := [][2]string{{"GET", "/api/v1/admin/penalties/people?q=ab"}, {"GET", "/api/v1/admin/penalties/people/telegram/1/chats"},
		{"GET", "/api/v1/admin/penalties/rules"}, {"POST", "/api/v1/admin/penalties/preview"}, {"POST", "/api/v1/admin/penalties"},
		{"POST", "/api/v1/admin/penalties/1/end"}, {"GET", "/api/v1/admin/penalties/settings"}, {"PUT", "/api/v1/admin/penalties/settings"}}
	for _, rt := range routes {
		if r := p.do(rt[0], rt[1], map[string]any{}, tok, ""); r.Code != 403 {
			t.Errorf("non-admin %s %s = %d", rt[0], rt[1], r.Code)
		}
	}
	if _, err := p.api.Modules.SetEnabled(ctx, domain.PenaltiesCode, false, domain.Actor{UserID: &p.admin.ID}); err != nil {
		t.Fatal(err)
	}
	bodies := map[string]any{"/api/v1/admin/penalties/1/end": map[string]any{"duration": "1d"},
		"/api/v1/admin/penalties/settings": map[string]any{"notifyPerson": true, "quickDurations": []string{"1h"}}}
	for _, rt := range routes {
		var body any = p.issueBody(nil)
		if b, ok := bodies[rt[1]]; ok {
			body = b
		}
		if r := p.do(rt[0], rt[1], body, p.tok, ""); r.Code != 404 {
			t.Errorf("module off %s %s = %d", rt[0], rt[1], r.Code)
		}
	}
}

// fields returns the per-field reasons of a validation error answer.
func fields(r resp) map[string]any {
	e, _ := r.json()["error"].(map[string]any)
	f, _ := e["fields"].(map[string]any)
	return f
}

func TestUserCardChannelExternalID(t *testing.T) {
	p := newPenEnv(t)
	u := p.mkUser("+380500000014")
	if err := p.r.Channels.Create(ctx, &domain.Channel{UserID: u.ID, Type: "telegram", ExternalID: penTarget, ChatID: penTarget}); err != nil {
		t.Fatal(err)
	}
	got := p.do("GET", fmt.Sprintf("/api/v1/admin/users/%d", u.ID), nil, p.tok, "").json()
	if ch := got["channels"].([]any); len(ch) != 1 || ch[0].(map[string]any)["externalId"] != penTarget {
		t.Errorf("channels = %v", got["channels"])
	}
}

func TestPenaltyDTOConfirmBy(t *testing.T) {
	p := newPenEnv(t)
	d := time.Hour
	pen, err := p.api.Penalties.Issue(ctx, domain.IssueRequest{Kind: domain.PenaltyBan, Messenger: "telegram", ExternalUserID: penTarget,
		ChatIDs: []int64{p.yard.ID}, Duration: &d, Via: domain.ViaTelegram}, domain.Actor{UserID: &p.admin.ID})
	if err != nil {
		t.Fatal(err)
	}
	got := p.do("GET", fmt.Sprintf("/api/v1/admin/penalties/%d", pen.ID), nil, p.tok, "").json()
	if got["state"] != "pending" || got["confirmBy"] != pen.ConfirmBy.Format(time.RFC3339) {
		t.Errorf("waiting ban = %v", got)
	}
}
