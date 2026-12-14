package domain_test

import (
	"bytes"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

var invitationSecret = []byte("test-secret")

// invitations is the invitation service of the env.
func (e *env) invitations() *domain.InvitationService {
	return &domain.InvitationService{R: e.r, Now: e.clock.Now, Secret: invitationSecret, Region: "UA"}
}

// invitation returns the stored invitation with id.
func (e *env) invitation(id int64) domain.Invitation {
	e.t.Helper()
	inv, err := e.r.Invitations.Get(ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	return inv
}

// holdsText reports whether any value of any row of table holds s.
func (e *env) holdsText(table, s string) bool {
	e.t.Helper()
	rows, err := e.db.Query(`SELECT * FROM ` + table)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	cols, err := rows.Columns()
	if err != nil {
		e.t.Fatal(err)
	}
	for rows.Next() {
		vals := make([]sql.RawBytes, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			e.t.Fatal(err)
		}
		for _, v := range vals {
			if bytes.Contains(v, []byte(s)) {
				return true
			}
		}
	}
	return false
}

var invitationCode = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)

func TestInvitationCreateRules(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000700", admin)
	helper := e.mkRole("helper", domain.PermFeedPublish)
	contacts := e.mkRole("contacts", domain.PermPeopleContacts)
	adminRole := e.role(domain.RoleKeyAdmin)
	s := e.invitations()
	apt := e.apt(e.house, 1)

	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Olena"}, actor(boss)); fieldReason(err, "access") != "required" {
		t.Errorf("no role and no premise = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: " ", RoleIDs: []int64{helper.ID}}, actor(boss)); fieldReason(err, "firstName") != "required" {
		t.Errorf("empty first name = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Olena", RoleIDs: []int64{helper.ID}, Days: 31}, actor(boss)); fieldReason(err, "days") != "too_long" {
		t.Errorf("31 days = %v", err)
	}
	for _, r := range []domain.Role{contacts, adminRole} {
		if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Olena", RoleIDs: []int64{r.ID}}, actor(boss)); fieldReason(err, "phone") != "required" {
			t.Errorf("role %s without a phone = %v", r.Key, err)
		}
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Olena", Premises: []domain.InvitationPremise{{PremiseID: 9999, StatusID: e.owner.ID}}}, actor(boss)); fieldReason(err, "premises.0.premiseId") != "invalid" {
		t.Errorf("unknown premise = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Olena", RoleIDs: []int64{helper.ID}, Phone: "12"}, actor(boss)); fieldReason(err, "phone") != "invalid" {
		t.Errorf("bad phone = %v", err)
	}
	if n := e.auditCount(domain.ActInvitationCreated); n != 0 {
		t.Errorf("refused invitations audited: %d", n)
	}

	// The same with a phone: stored normalized.
	inv, _, err := s.Create(ctx, domain.NewInvitation{FirstName: " Olena ", LastName: "K", Phone: "050 000 0701",
		RoleIDs: []int64{contacts.ID}}, actor(boss))
	if err != nil {
		t.Fatalf("with a phone = %v", err)
	}
	if got := e.invitation(inv.ID); got.Phone != "+380500000701" || got.FirstName != "Olena" || got.Status != domain.InvitationOpen ||
		got.CreatedBy != boss.ID || len(got.RoleIDs) != 1 || got.RoleIDs[0] != contacts.ID {
		t.Errorf("stored = %+v", got)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Admin", Phone: "+380500000702", RoleIDs: []int64{adminRole.ID}}, actor(boss)); err != nil {
		t.Errorf("Administrator with a phone = %v", err)
	}

	// An ordinary role, no phone, default lifetime; the code is shown once and stored only hashed.
	inv, code, err := s.Create(ctx, domain.NewInvitation{FirstName: "Petro", RoleIDs: []int64{helper.ID},
		Premises: []domain.InvitationPremise{{PremiseID: apt, StatusID: e.owner.ID}}}, actor(boss))
	if err != nil {
		t.Fatalf("ordinary role without a phone = %v", err)
	}
	if !invitationCode.MatchString(code) {
		t.Errorf("code = %q", code)
	}
	got := e.invitation(inv.ID)
	if !bytes.Equal(got.CodeHash, domain.HashSecret(invitationSecret, code)) {
		t.Error("the stored hash is not HashSecret(secret, code)")
	}
	if !got.ExpiresAt.Equal(e.clock.t.Add(7*24*time.Hour)) || !got.CreatedAt.Equal(e.clock.t) {
		t.Errorf("created %v, expires %v", got.CreatedAt, got.ExpiresAt)
	}
	if len(got.Premises) != 1 || got.Premises[0] != (domain.InvitationPremise{PremiseID: apt, StatusID: e.owner.ID}) {
		t.Errorf("premises = %+v", got.Premises)
	}
	if byHash, err := e.r.Invitations.GetByCodeHash(ctx, domain.HashSecret(invitationSecret, code)); err != nil || byHash.ID != inv.ID {
		t.Errorf("GetByCodeHash = %+v, %v", byHash, err)
	}
	for _, table := range []string{"invitations", "invitation_roles", "invitation_premises", "invitation_claims", "audit_log"} {
		if e.holdsText(table, code) {
			t.Errorf("%s holds the raw code", table)
		}
	}
	if n := e.auditCount(domain.ActInvitationCreated); n != 3 {
		t.Errorf("invitation.created entries = %d", n)
	}
	if inv, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Long", RoleIDs: []int64{helper.ID}, Days: 30}, actor(boss)); err != nil ||
		!e.invitation(inv.ID).ExpiresAt.Equal(e.clock.t.Add(30*24*time.Hour)) {
		t.Errorf("30 days = %+v, %v", inv, err)
	}
	all, err := s.List(ctx)
	if err != nil || len(all) != 4 {
		t.Errorf("List = %d, %v", len(all), err)
	}
}

func TestInvitationNoEscalation(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.mkUser("+380500000710", admin)
	e.mkRole("inviter", domain.PermPeopleManage, domain.PermRolesAssign, domain.PermFeedPublish)
	e.mkRole("clerk", domain.PermPeopleManage, domain.PermFeedPublish)
	e.mkRole("viewer", domain.PermPeopleView, domain.PermRolesAssign)
	polls := e.mkRole("polls", domain.PermPollsManage)
	news := e.mkRole("news", domain.PermFeedPublish)
	everything := e.mkRole("everything")
	everything.Permissions = nil
	for _, d := range domain.PermissionCatalog {
		everything.Permissions = append(everything.Permissions, d.Key)
	}
	if err := e.r.Roles.Update(ctx, &everything); err != nil {
		t.Fatal(err)
	}
	inviter := e.mkUser("+380500000711", holding("inviter"))
	clerk := e.mkUser("+380500000712", holding("clerk"))
	viewer := e.mkUser("+380500000713", holding("viewer"))
	broad := e.mkUser("+380500000714", holding("everything"))
	s := e.invitations()
	premise := []domain.InvitationPremise{{PremiseID: e.apt(e.house, 2), StatusID: e.owner.ID}}

	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", RoleIDs: []int64{polls.ID}}, actor(inviter)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("a role wider than the inviter = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", RoleIDs: []int64{news.ID}}, actor(inviter)); err != nil {
		t.Errorf("a covered role = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", RoleIDs: []int64{news.ID}}, actor(clerk)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("a role without roles.assign = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", RoleIDs: []int64{999999}}, actor(clerk)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("an unknown role without roles.assign = %v, want forbidden (no probing)", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", Premises: premise}, actor(clerk)); err != nil {
		t.Errorf("premises only without roles.assign = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", Premises: premise}, actor(viewer)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("without people.manage = %v", err)
	}
	adminRole := e.role(domain.RoleKeyAdmin)
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", Phone: "+380500000715", RoleIDs: []int64{adminRole.ID}}, actor(broad)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Administrator by a non-Administrator = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", Premises: premise}, domain.Actor{Service: "mod"}); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("by a service = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", Premises: premise}, public); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("by nobody = %v", err)
	}
	if n := e.auditCount(domain.ActInvitationCreated); n != 2 {
		t.Errorf("invitation.created entries = %d, want 2", n)
	}
}

func TestInvitationRevokeAndExpire(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000720", admin)
	e.mkRole("inviter", domain.PermPeopleManage, domain.PermRolesAssign, domain.PermFeedPublish)
	inviter := e.mkUser("+380500000721", holding("inviter"))
	news := e.mkRole("news", domain.PermFeedPublish)
	polls := e.mkRole("polls", domain.PermPollsManage)
	s := e.invitations()

	first, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", RoleIDs: []int64{news.ID}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Revoke(ctx, first.ID, actor(inviter)); err != nil {
		t.Fatalf("revoke = %v", err)
	}
	if got := e.invitation(first.ID); got.Status != domain.InvitationRevoked || got.ClosedAt == nil {
		t.Errorf("after revoke = %+v", got)
	}
	if n := e.auditCount(domain.ActInvitationRevoked); n != 1 {
		t.Errorf("invitation.revoked entries = %d", n)
	}
	if err := s.Revoke(ctx, first.ID, actor(boss)); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("revoke again = %v", err)
	}

	wide, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "B", RoleIDs: []int64{polls.ID}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Revoke(ctx, wide.ID, actor(inviter)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("revoke a wider invitation = %v", err)
	}
	if err := s.Revoke(ctx, wide.ID, domain.Actor{Service: "mod"}); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("revoke by a service = %v", err)
	}
	if got := e.invitation(wide.ID); got.Status != domain.InvitationOpen {
		t.Errorf("a refused revoke changed it: %+v", got)
	}
	if err := s.Revoke(ctx, wide.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}

	due, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "C", RoleIDs: []int64{news.ID}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.r.Invitations.SetClaim(ctx, "telegram", "77", due.ID, e.clock.t); err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(7*24*time.Hour - time.Second)
	if n, err := s.ExpireDue(ctx); err != nil || n != 0 {
		t.Errorf("ExpireDue a second early = %d, %v", n, err)
	}
	e.clock.Advance(2 * time.Second)
	if n, err := s.ExpireDue(ctx); err != nil || n != 1 {
		t.Errorf("ExpireDue = %d, %v", n, err)
	}
	if got := e.invitation(due.ID); got.Status != domain.InvitationExpired || got.ClosedAt == nil {
		t.Errorf("after ExpireDue = %+v", got)
	}
	if n := e.auditCount(domain.ActInvitationExpired); n != 1 {
		t.Errorf("invitation.expired entries = %d", n)
	}
	if _, err := e.r.Invitations.TakeClaim(ctx, "telegram", "77", time.Time{}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("a stale claim survived: %v", err)
	}
	if n, err := s.ExpireDue(ctx); err != nil || n != 0 {
		t.Errorf("ExpireDue again = %d, %v", n, err)
	}
}

func TestRoleDeleteRevokesInvitations(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000730", admin)
	temp := e.mkRole("temp", domain.PermFeedPublish)
	keep := e.mkRole("keep", domain.PermPollsManage)
	s := e.invitations()
	named, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "A", RoleIDs: []int64{temp.ID, keep.ID}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	other, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "B", RoleIDs: []int64{keep.ID}}, actor(boss))
	if err != nil {
		t.Fatal(err)
	}
	if err := e.roles.Delete(ctx, temp.ID, actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := e.invitation(named.ID); got.Status != domain.InvitationRevoked {
		t.Errorf("invitation naming the deleted role = %+v", got)
	}
	if got := e.invitation(other.ID); got.Status != domain.InvitationOpen {
		t.Errorf("another invitation = %+v", got)
	}
	if d := e.auditDetails(domain.ActInvitationRevoked); len(d) != 1 || d[0] != `{"reason":"role_deleted"}` {
		t.Errorf("invitation.revoked details = %q", d)
	}
}

func TestRoleNeedsPhone(t *testing.T) {
	t.Parallel()
	e := gateRoleEnv(t)
	risk, err := domain.RiskPermissions(ctx, e.r)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		r    domain.Role
		want bool
	}{
		{domain.Role{Key: domain.RoleKeyAdmin}, true},
		{domain.Role{Key: "x", Permissions: []domain.Permission{domain.PermAll}}, true},
		{domain.Role{Key: "x", Permissions: []domain.Permission{domain.PermPeopleContacts}}, true},
		{domain.Role{Key: "x", Permissions: []domain.Permission{domain.PermModulesManage}}, true},
		{domain.Role{Key: "x", Permissions: []domain.Permission{domain.PermPrivacyManage}}, true},
		{domain.Role{Key: "x", Permissions: []domain.Permission{domain.PermFeedPublish, domain.PermPeopleView}}, false},
		{domain.Role{Key: "x"}, false},
		// D6: a module's risky permission is risky like a core one.
		{domain.Role{Key: "x", Permissions: []domain.Permission{domain.ModulePermission("gate", "cameras.view")}}, true},
		{domain.Role{Key: "x", Permissions: []domain.Permission{domain.ModulePermission("gate", "open")}}, false},
	}
	for _, c := range cases {
		if got := domain.RoleNeedsPhone(c.r, risk); got != c.want {
			t.Errorf("RoleNeedsPhone(%+v) = %v", c.r, got)
		}
	}
}

func TestInvitationModuleRiskNeedsPhone(t *testing.T) {
	t.Parallel()
	e := gateRoleEnv(t)
	boss := e.mkUser("+380500000790", admin)
	cams := e.mkRole("cams", domain.ModulePermission("gate", "cameras.view"))
	opener := e.mkRole("opener", domain.ModulePermission("gate", "open"))
	s := e.invitations()
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Olena", RoleIDs: []int64{cams.ID}}, actor(boss)); fieldReason(err, "phone") != "required" {
		t.Errorf("a module risk role without a phone = %v", err)
	}
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Olena", RoleIDs: []int64{opener.ID}}, actor(boss)); err != nil {
		t.Errorf("a plain module role without a phone = %v", err)
	}
}

// TestAgentInvitesNobody: an invitation is accepted as its inviter, without the MCP flag, so one an agent made would
// give roles; an agent invites nobody, whatever it names.
func TestAgentInvitesNobody(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	boss := e.mkUser("+380500000790", admin, func(u *domain.User) { u.IsMCP = true })
	helper := e.mkRole("helper", domain.PermFeedPublish)
	s := e.invitations()
	for _, in := range []domain.NewInvitation{
		{FirstName: "Olena", RoleIDs: []int64{helper.ID}},
		{FirstName: "Olena", Premises: []domain.InvitationPremise{{PremiseID: e.apt(e.house, 1), StatusID: e.owner.ID}}},
	} {
		if _, _, err := s.Create(ctx, in, agent(boss)); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("agent invites = %v", err)
		}
	}
	if n := e.auditCount(domain.ActInvitationCreated); n != 0 {
		t.Errorf("invitation.created = %d", n)
	}
	// The same Administrator in the panel may.
	if _, _, err := s.Create(ctx, domain.NewInvitation{FirstName: "Olena", RoleIDs: []int64{helper.ID}}, actor(boss)); err != nil {
		t.Errorf("panel invites = %v", err)
	}
}
