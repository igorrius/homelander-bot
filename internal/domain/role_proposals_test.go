package domain_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

var roleProposalSecret = []byte("test-secret")

// roleProposalEnv decides role proposals: boss is the Administrator behind the agent, other another Administrator.
// The proposal service sends no notice of its own, so the outbox holds only access alerts.
type roleProposalEnv struct {
	*env
	svc   *domain.ProposalService
	kinds map[string]domain.ProposalKind
	boss  domain.User
	other domain.User
	agent domain.Actor
}

func newRoleProposalEnv(t *testing.T) *roleProposalEnv {
	t.Helper()
	e := newEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	en := func(ctxT) string { return "en" }
	e.roles.Alerts = &domain.AccessAlerts{R: e.r, Notifier: &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: en},
		I18n: tr, DefaultLocale: en}
	e.roles.Region, e.roles.Secret = "UA", roleProposalSecret
	p := &roleProposalEnv{env: e, kinds: domain.RoleProposalKinds(e.roles, tr)}
	p.svc = &domain.ProposalService{R: e.r, Now: e.clock.Now, Kinds: p.kinds, I18n: tr, DefaultLocale: en,
		PublicURL: "https://home.example"}
	p.boss = e.mkUser("+380500001001", admin, func(u *domain.User) { u.IsMCP = true; u.FirstName, u.LastName = "Boss", "One" })
	e.link(p.boss, "1001")
	p.other = e.mkUser("+380500001002", admin)
	e.link(p.other, "1002")
	p.agent = domain.Actor{UserID: &p.boss.ID, Via: domain.ViaMCP, Client: "agent"} // no grant row: proposals reference grants
	return p
}

func (p *roleProposalEnv) assign(roleID int64, phone string) (domain.Proposal, error) {
	return p.svc.Propose(ctx, domain.ProposalRoleAssign, p.target(roleID, phone),
		domain.RoleAssignPayload{RoleID: roleID, Phone: phone}, "", p.agent)
}

// target is the role.assign target of the role and phone.
func (p *roleProposalEnv) target(roleID int64, phone string) string {
	p.t.Helper()
	target, err := p.roles.AssignTarget(roleID, phone)
	if err != nil {
		p.t.Fatal(err)
	}
	return target
}

func (p *roleProposalEnv) save(in domain.RoleSavePayload) (domain.Proposal, error) {
	return p.svc.Propose(ctx, domain.ProposalRoleSave, domain.RoleTarget(in.RoleID), in, "", p.agent)
}

func (p *roleProposalEnv) remove(roleID int64) (domain.Proposal, error) {
	return p.svc.Propose(ctx, domain.ProposalRoleDelete, domain.RoleTarget(roleID), domain.RoleDeletePayload{RoleID: roleID}, "", p.agent)
}

func (p *roleProposalEnv) mustPropose(pr domain.Proposal, err error) domain.Proposal {
	p.t.Helper()
	if err != nil {
		p.t.Fatal(err)
	}
	return pr
}

func (p *roleProposalEnv) apply(pr domain.Proposal, by domain.User) (domain.Proposal, error) {
	return p.svc.Apply(ctx, pr.ID, domain.PreviewHash(pr.Preview), actor(by))
}

func (p *roleProposalEnv) status(id int64) domain.ProposalStatus {
	p.t.Helper()
	pr, err := p.r.Proposals.Get(ctx, id)
	if err != nil {
		p.t.Fatal(err)
	}
	return pr.Status
}

func TestRoleAssignProposalUnknownPhone(t *testing.T) {
	t.Parallel()
	p := newRoleProposalEnv(t)
	news := p.mkRole("news", domain.PermFeedPublish)
	known := p.mkResident("+380500001011", p.apt(p.house, 4), func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Known" })
	const unknown = "+380500001022"

	kp := p.mustPropose(p.assign(news.ID, known.Phone))
	up := p.mustPropose(p.assign(news.ID, unknown))
	if kp.Status != domain.ProposalPending || up.Status != domain.ProposalPending {
		t.Fatalf("statuses = %s, %s", kp.Status, up.Status)
	}
	// The summaries name the role and the masked phone only: they differ in the masked digits alone.
	if kp.Summary == up.Summary || strings.ReplaceAll(kp.Summary, domain.MaskPhone(known.Phone), domain.MaskPhone(unknown)) != up.Summary {
		t.Errorf("summaries = %q, %q", kp.Summary, up.Summary)
	}
	if want := "give the role «News» to " + domain.MaskPhone(unknown); up.Summary != want {
		t.Errorf("summary = %q, want %q", up.Summary, want)
	}
	for _, s := range []string{kp.Summary, up.Summary} {
		if strings.Contains(s, "Olena") || strings.Contains(s, "Known") || strings.Contains(s, "500001011") || strings.Contains(s, "500001022") {
			t.Errorf("summary tells too much: %q", s)
		}
	}
	// The panel's preview names the person found; nobody for an unknown phone.
	var kprev, uprev map[string]json.RawMessage
	if err := json.Unmarshal(kp.Preview, &kprev); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(up.Preview, &uprev); err != nil {
		t.Fatal(err)
	}
	if string(uprev["person"]) != "null" || len(uprev) != len(kprev) {
		t.Errorf("unknown preview = %s, known = %s", up.Preview, kp.Preview)
	}
	var prev domain.RoleAssignPreview
	if err := json.Unmarshal(kp.Preview, &prev); err != nil || prev.Person == nil || prev.Person.ID != known.ID ||
		prev.Person.Name != "Olena Known" || len(prev.Person.Premises) != 1 || prev.Person.Premises[0].Number != "4" ||
		prev.RoleName != "News" || prev.Phone != domain.MaskPhone(known.Phone) || !slices.Equal(prev.Permissions, news.Permissions) {
		t.Errorf("known preview = %s, %v", kp.Preview, err)
	}
	if !domain.ProposalHidesPreview(domain.ProposalRoleAssign) || domain.ProposalHidesPreview(domain.ProposalRoleSave) ||
		domain.ProposalHidesPreview(domain.ProposalRoleDelete) {
		t.Error("ProposalHidesPreview")
	}

	// An unknown phone stays pending until it is rejected: Recheck keeps it, Apply refuses and keeps it.
	if got, err := p.svc.Recheck(ctx, up.ID); err != nil || got.Status != domain.ProposalPending {
		t.Errorf("Recheck = %s, %v", got.Status, err)
	}
	if _, err := p.apply(up, p.other); !errors.Is(err, domain.ErrConflict) || p.status(up.ID) != domain.ProposalPending {
		t.Errorf("Apply unknown = %v, %s", err, p.status(up.ID))
	}
	if got, err := p.svc.Reject(ctx, up.ID, "who is this?", actor(p.other)); err != nil || got.Status != domain.ProposalRejected {
		t.Errorf("Reject = %s, %v", got.Status, err)
	}
	if p.userRoleRows(known.ID) != 0 {
		t.Error("a proposal gave a role")
	}

	// An erased person is nobody: no person in the preview, and Apply refuses and keeps the proposal.
	erased := p.mkUser("+380500001023", func(u *domain.User) { u.ErasedAt = ptr(p.clock.t) })
	ep := p.mustPropose(p.assign(news.ID, erased.Phone))
	if err := json.Unmarshal(ep.Preview, &uprev); err != nil || string(uprev["person"]) != "null" {
		t.Errorf("erased preview = %s, %v", ep.Preview, err)
	}
	if _, err := p.apply(ep, p.other); !errors.Is(err, domain.ErrConflict) || p.status(ep.ID) != domain.ProposalPending {
		t.Errorf("Apply erased = %v, %s", err, p.status(ep.ID))
	}
}

func TestRoleProposalApplierRules(t *testing.T) {
	t.Parallel()
	p := newRoleProposalEnv(t)
	news := p.mkRole("news", domain.PermFeedPublish)
	p.mkRole("assigner", domain.PermRolesAssign, domain.PermFeedPublish)
	p.mkRole("assignonly", domain.PermRolesAssign)
	p.mkRole("manageonly", domain.PermRolesManage)
	p.mkRole("editor", domain.PermRolesManage, domain.PermFeedPublish)
	self := p.mkUser("+380500001031", holding("assigner"))
	narrow := p.mkUser("+380500001032", holding("assignonly"))
	manager := p.mkUser("+380500001033", holding("manageonly"))
	editor := p.mkUser("+380500001034", holding("editor"))

	pr := p.mustPropose(p.assign(news.ID, self.Phone))
	if _, err := p.apply(pr, self); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("the person named applies = %v", err)
	}
	if _, err := p.apply(pr, narrow); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("an applier without the role's permissions = %v", err)
	}
	if _, err := p.apply(pr, manager); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("an applier with roles.manage only = %v", err)
	}
	if p.status(pr.ID) != domain.ProposalPending || p.holds(self.ID, "news") {
		t.Fatal("a refused apply changed something")
	}
	before := p.auditCount(domain.ActRoleAssigned)
	got, err := p.apply(pr, p.other)
	if err != nil || got.Status != domain.ProposalApplied || !p.holds(self.ID, "news") {
		t.Fatalf("Administrator applies = %+v, %v", got, err)
	}
	if string(got.Result) != `{"assigned":true,"role":"news"}` {
		t.Errorf("result = %s", got.Result)
	}
	if d := p.auditDetails(domain.ActRoleAssigned); len(d) != before+1 || d[len(d)-1] != `{"role":"news"}` {
		t.Errorf("role.assigned details = %q", d)
	}
	var by int64
	if err := p.db.QueryRow(`SELECT actor_user_id FROM audit_log WHERE action = ? ORDER BY id DESC LIMIT 1`,
		domain.ActRoleAssigned).Scan(&by); err != nil || by != p.other.ID {
		t.Errorf("role.assigned actor = %d, %v", by, err)
	}

	// role.save widening the role: the applier must hold what it adds.
	sv := p.mustPropose(p.save(domain.RoleSavePayload{RoleID: news.ID, Name: "News",
		Permissions: []domain.Permission{domain.PermFeedPublish, domain.PermPollsManage}}))
	var prev domain.RoleSavePreview
	if err := json.Unmarshal(sv.Preview, &prev); err != nil || !slices.Equal(prev.Added, []domain.Permission{domain.PermPollsManage}) ||
		len(prev.Removed) != 0 || prev.Holders != 1 || prev.OldName != "News" {
		t.Errorf("save preview = %s, %v", sv.Preview, err)
	}
	if _, err := p.apply(sv, editor); !errors.Is(err, domain.ErrForbidden) || p.status(sv.ID) != domain.ProposalPending {
		t.Errorf("an editor without polls.manage = %v", err)
	}
	if got, err := p.apply(sv, p.other); err != nil || got.Status != domain.ProposalApplied {
		t.Fatalf("Administrator applies save = %+v, %v", got, err)
	}
	if r := p.role("news"); !slices.Equal(r.Permissions, []domain.Permission{domain.PermFeedPublish, domain.PermPollsManage}) {
		t.Errorf("role after save = %v", r.Permissions)
	}

	// Administrator is never proposed, nor applied even by an Administrator.
	adminRole := p.role(domain.RoleKeyAdmin)
	if _, err := p.assign(adminRole.ID, narrow.Phone); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("propose to give Administrator = %v", err)
	}
	if _, err := p.save(domain.RoleSavePayload{RoleID: adminRole.ID, Name: "Admin"}); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("propose to change Administrator = %v", err)
	}
	if _, err := p.remove(adminRole.ID); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("propose to delete Administrator = %v", err)
	}
	for kind, payload := range map[string]any{
		domain.ProposalRoleAssign: domain.RoleAssignPayload{RoleID: adminRole.ID, Phone: narrow.Phone},
		domain.ProposalRoleSave:   domain.RoleSavePayload{RoleID: adminRole.ID, Name: "Admin"},
		domain.ProposalRoleDelete: domain.RoleDeletePayload{RoleID: adminRole.ID},
	} {
		raw, _ := json.Marshal(payload)
		if _, err := p.kinds[kind].Apply(ctx, raw, actor(p.other)); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("%s Apply on Administrator = %v", kind, err)
		}
	}
	if p.holds(narrow.ID, domain.RoleKeyAdmin) {
		t.Error("Administrator was given through a proposal")
	}
}

func TestRoleAssignTarget(t *testing.T) {
	t.Parallel()
	p := newRoleProposalEnv(t)
	news := p.mkRole("news", domain.PermFeedPublish)
	const phone, another = "+380500001041", "+380500001042"

	first := p.mustPropose(p.assign(news.ID, phone))
	second := p.mustPropose(p.assign(news.ID, phone))
	if p.status(first.ID) != domain.ProposalSuperseded || p.status(second.ID) != domain.ProposalPending {
		t.Errorf("same role and phone: %s, %s", p.status(first.ID), p.status(second.ID))
	}
	third := p.mustPropose(p.assign(news.ID, another))
	if p.status(second.ID) != domain.ProposalPending || p.status(third.ID) != domain.ProposalPending {
		t.Errorf("another phone: %s, %s", p.status(second.ID), p.status(third.ID))
	}

	target := p.target(news.ID, phone)
	if second.Target != target || !regexp.MustCompile(`^role:\d+/assign:[0-9a-f]{16}$`).MatchString(target) {
		t.Errorf("target = %q", target)
	}
	if want := hex.EncodeToString(domain.HashSecret(roleProposalSecret, "role-assign:"+phone))[:16]; !strings.HasSuffix(target, "/assign:"+want) {
		t.Errorf("target = %q, want the HMAC %s", target, want)
	}
	hash := strings.TrimPrefix(target, domain.RoleTarget(news.ID)+"/assign:")
	if strings.Contains(hash, strings.TrimPrefix(phone, "+")) || strings.Contains(hash, phone[len(phone)-4:]) {
		t.Errorf("target %q holds the phone", target)
	}
	if target == p.target(news.ID, another) {
		t.Error("two phones, one target")
	}
}

// TestRoleAssignTargetNeedsSecret: without the app secret anyone could compute the HMAC and read the phone back out of
// a target (phones are a small space), so no target is made.
func TestRoleAssignTargetNeedsSecret(t *testing.T) {
	t.Parallel()
	for _, secret := range [][]byte{nil, {}} {
		s := &domain.RoleService{Secret: secret}
		if target, err := s.AssignTarget(1, "+380500001041"); err == nil || target != "" {
			t.Errorf("secret %q: target = %q, %v", secret, target, err)
		}
	}
}

func TestAgentRoleProposalAlert(t *testing.T) {
	t.Parallel()
	p := newRoleProposalEnv(t)
	news := p.mkRole("news", domain.PermFeedPublish)
	p.mkRole("manager", domain.PermPeopleManage)
	staff := p.mkUser("+380500001051", holding("news", "manager"))
	p.link(staff, "1051")
	free := p.mkRole("free", domain.PermFeedPublish)
	spare := p.mkRole("spare", domain.PermFeedPublish)
	alerts := func() []string {
		var out []string
		for _, s := range p.outboxTexts() {
			if strings.Contains(s, "AI agent proposes wider rights") {
				out = append(out, s)
			}
		}
		return out
	}

	// A widening of a role in use: one alert to each active Administrator (boss and other), naming the agent's
	// Administrator and the summary.
	sv := p.mustPropose(p.save(domain.RoleSavePayload{RoleID: news.ID, Name: "News",
		Permissions: []domain.Permission{domain.PermFeedPublish, domain.PermPollsManage}}))
	got := alerts()
	if len(got) != 2 || !strings.Contains(got[0], "Boss One") || !strings.Contains(got[0], sv.Summary) {
		t.Fatalf("role.save alerts = %q", got)
	}
	as := p.mustPropose(p.assign(free.ID, "+380500001052"))
	if got = alerts(); len(got) != 4 || !strings.Contains(got[3], as.Summary) {
		t.Fatalf("role.assign alerts = %q", got)
	}
	// Deleting, narrowing, renaming, and widening a role nobody holds, is invited to or is proposed for are not
	// alerted (free has a pending role.assign now, so it is in use).
	p.mustPropose(p.remove(news.ID))
	p.mustPropose(p.save(domain.RoleSavePayload{RoleID: news.ID, Name: "Newsroom", Permissions: []domain.Permission{domain.PermFeedPublish}}))
	p.mustPropose(p.save(domain.RoleSavePayload{RoleID: spare.ID, Name: "Spare",
		Permissions: []domain.Permission{domain.PermFeedPublish, domain.PermPollsManage}}))
	if got = alerts(); len(got) != 4 {
		t.Errorf("alerts after delete, narrow and unheld = %q", got)
	}
	if n := len(p.outboxTexts()); n != 4 {
		t.Errorf("outbox = %d messages, want the 4 alerts only", n)
	}
}

func TestRoleDeleteProposal(t *testing.T) {
	t.Parallel()
	p := newRoleProposalEnv(t)
	old := p.mkRole("old", domain.PermFeedPublish)
	a := p.mkUser("+380500001061", holding("old"))
	b := p.mkUser("+380500001062", holding("old"), func(u *domain.User) { u.Status = domain.StatusDisabled })
	p.inviteToRole(p.other, old.ID)

	pr := p.mustPropose(p.remove(old.ID))
	var prev domain.RoleDeletePreview
	if err := json.Unmarshal(pr.Preview, &prev); err != nil || prev.RoleID != old.ID || prev.Name != "Old" || prev.Holders != 2 || prev.Invitations != 1 {
		t.Errorf("preview = %s, %v", pr.Preview, err)
	}
	if pr.Summary != "delete the role «Old»" || pr.Target != domain.RoleTarget(old.ID) {
		t.Errorf("summary = %q, target = %q", pr.Summary, pr.Target)
	}
	got, err := p.apply(pr, p.other)
	if err != nil || got.Status != domain.ProposalApplied {
		t.Fatalf("Apply = %+v, %v", got, err)
	}
	if _, err := p.r.Roles.Get(ctx, old.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("role after delete = %v", err)
	}
	if p.holds(a.ID, "old") || p.holds(b.ID, "old") {
		t.Error("holders keep the role")
	}
	d := p.auditDetails(domain.ActRoleUnassigned)
	if len(d) != 2 {
		t.Fatalf("role.unassigned = %q", d)
	}
	for _, s := range d {
		if !strings.Contains(s, `"reason":"role_deleted"`) {
			t.Errorf("role.unassigned details = %q", s)
		}
	}
}

// TestRoleSavePreviewDescription: a role.save preview carries the stored description next to the new one, so the
// panel shows the applier what text they approve.
func TestRoleSavePreviewDescription(t *testing.T) {
	t.Parallel()
	p := newRoleProposalEnv(t)
	r, err := p.roles.Create(ctx, domain.RoleInput{Name: "Desk", Description: "Answers questions",
		Permissions: []domain.Permission{domain.PermFeedPublish}}, actor(p.other))
	if err != nil {
		t.Fatal(err)
	}
	sv := p.mustPropose(p.save(domain.RoleSavePayload{RoleID: r.ID, Name: "Desk", Description: "Writes the news",
		Permissions: []domain.Permission{domain.PermFeedPublish}}))
	var prev domain.RoleSavePreview
	if err := json.Unmarshal(sv.Preview, &prev); err != nil || prev.Description != "Writes the news" ||
		prev.OldDescription != "Answers questions" {
		t.Errorf("save preview = %s, %v", sv.Preview, err)
	}
}
