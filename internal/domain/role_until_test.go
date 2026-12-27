package domain_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/locales"
)

// realTime moves the test clock to the real time: the store compares the ends of roles with the database's own clock.
func (e *env) realTime() { e.clock.t = time.Now().UTC().Truncate(time.Second) }

// endNow makes every temporary role end a second ago, and the service clock agree.
func (e *env) endNow() {
	e.t.Helper()
	if _, err := e.db.Q(ctx).ExecContext(ctx, `UPDATE user_roles SET expires_at = ? WHERE expires_at IS NOT NULL`,
		time.Now().UTC().Add(-time.Second).Format("2006-01-02T15:04:05.000000000Z")); err != nil {
		e.t.Fatal(err)
	}
	e.realTime()
}

func (e *env) until(id int64, key string) *time.Time {
	e.t.Helper()
	for _, r := range e.get(id).Roles {
		if r.Key == key {
			return r.Until
		}
	}
	e.t.Fatalf("user %d does not hold %s", id, key)
	return nil
}

func untilErr(err error, field string) string {
	var v *domain.ValidationError
	if errors.As(err, &v) {
		return v.Fields[field]
	}
	return ""
}

func TestRoleUntilEndsByItself(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	e := a.env
	e.realTime()
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	e.roles.I18n = tr
	e.roles.Notifier = &domain.Notifier{R: e.r, Now: e.clock.Now, I18n: tr, DefaultLocale: func(ctxT) string { return "en" }}
	boss := e.mkUser("+380500001101", admin)
	news := e.mkRole("news", domain.PermFeedPublish)
	guest := e.mkUser("+380500001102", func(u *domain.User) { u.Locale = "en" })
	e.link(guest, "1102")
	res := e.mkResident("+380500001103", e.apt(e.house, 1))
	end := e.clock.t.Add(48 * time.Hour)
	for _, u := range []domain.User{guest, res} {
		if err := e.roles.Assign(ctx, u.ID, news.ID, &end, actor(boss)); err != nil {
			t.Fatal(err)
		}
	}
	if got := e.until(guest.ID, "news"); got == nil || !got.Equal(end) || !e.get(guest.ID).Can(domain.PermFeedPublish) {
		t.Fatalf("until = %v", got)
	}
	if n, err := e.roles.EndDue(ctx); err != nil || n != 0 {
		t.Fatalf("ended before time: %d, %v", n, err)
	}

	// The end holds before the sweep runs, in every reader.
	e.endNow()
	if u := e.get(guest.ID); u.HasRole() || u.Can(domain.PermFeedPublish) || e.userRoleRows(guest.ID) != 1 {
		t.Errorf("ended role still held: %+v", u.Roles)
	}
	if us, _, err := e.r.Users.List(ctx, domain.UserFilter{HasRole: true}); err != nil || len(us) != 1 {
		t.Errorf("holders of any role = %d, %v", len(us), err)
	}
	if n, err := e.r.Roles.CountHolders(ctx, news.ID, false); err != nil || n != 0 {
		t.Errorf("holders = %d, %v", n, err)
	}

	if n, err := e.roles.EndDue(ctx); err != nil || n != 2 {
		t.Fatalf("EndDue = %d, %v", n, err)
	}
	if e.userRoleRows(guest.ID) != 0 {
		t.Error("the row stayed")
	}
	if d := e.auditDetails(domain.ActRoleUnassigned); len(d) != 2 || d[0] != `{"reason":"ended","role":"news"}` {
		t.Errorf("audit = %q", d)
	}
	if u := e.get(guest.ID); u.AccessEndedAt == nil || !u.MayReapply() {
		t.Errorf("guest not marked: %+v", u)
	}
	if u := e.get(res.ID); u.AccessEndedAt != nil || u.MayReapply() {
		t.Errorf("resident marked: %+v", u)
	}
	var text string
	if err := e.db.QueryRow(`SELECT group_concat(payload) FROM outbox`).Scan(&text); err != nil ||
		strings.Count(text, "has ended") != 1 || !strings.Contains(text, "30 days") {
		t.Errorf("notices = %q, %v", text, err)
	}
	if n, err := e.roles.EndDue(ctx); err != nil || n != 0 {
		t.Errorf("again = %d, %v", n, err)
	}
}

func TestRoleUntilRulesAndChange(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.realTime()
	boss := e.mkUser("+380500001111", admin)
	news := e.mkRole("news", domain.PermFeedPublish)
	u := e.mkUser("+380500001112")
	past, day, week := e.clock.t, e.clock.t.Add(24*time.Hour), e.clock.t.Add(7*24*time.Hour)

	if err := e.roles.Assign(ctx, u.ID, news.ID, &past, actor(boss)); untilErr(err, "until") != "past" {
		t.Errorf("past = %v", err)
	}
	if err := e.roles.Assign(ctx, u.ID, e.role(domain.RoleKeyAdmin).ID, &day, actor(boss)); untilErr(err, "until") != "admin" {
		t.Errorf("temporary Administrator = %v", err)
	}
	e.must(e.roles.Assign(ctx, u.ID, news.ID, &day, actor(boss)))
	e.must(e.roles.Assign(ctx, u.ID, news.ID, &day, actor(boss))) // the same: nothing
	e.must(e.roles.Assign(ctx, u.ID, news.ID, &week, actor(boss)))
	if got := e.until(u.ID, "news"); got == nil || !got.Equal(week) {
		t.Errorf("extended to %v", got)
	}
	e.must(e.roles.Assign(ctx, u.ID, news.ID, nil, actor(boss)))
	if got := e.until(u.ID, "news"); got != nil {
		t.Errorf("no end = %v", got)
	}
	if n := e.auditCount(domain.ActRoleUntilChanged); n != 2 {
		t.Errorf("changes audited = %d", n)
	}
	if n := e.auditCount(domain.ActRoleAssigned); n != 1 {
		t.Errorf("assigned audited = %d", n)
	}
	// Someone without roles.assign changes no end; an agent neither.
	writer := e.mkUser("+380500001113", holding("news"))
	for _, a := range []domain.Actor{actor(writer), agent(boss)} {
		if err := e.roles.Assign(ctx, u.ID, news.ID, &day, a); !errors.Is(err, domain.ErrForbidden) {
			t.Errorf("changed by %+v: %v", a, err)
		}
	}
	// A role that has ended but is still stored does not keep the role from being deleted or given again.
	e.must(e.roles.Assign(ctx, u.ID, news.ID, &day, actor(boss)))
	e.endNow()
	week = e.clock.t.Add(7 * 24 * time.Hour)
	e.must(e.roles.Assign(ctx, u.ID, news.ID, &week, actor(boss)))
	if got := e.until(u.ID, "news"); got == nil || !got.Equal(week) {
		t.Errorf("given again until %v", got)
	}
	e.endNow()
	e.must(e.roles.Delete(ctx, news.ID, actor(boss)))
}

func TestEraseAccessEnded(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.realTime()
	boss := e.mkUser("+380500001121", admin)
	news := e.mkRole("news", domain.PermFeedPublish)
	end := e.clock.t.Add(time.Hour)
	mk := func(phone string) domain.User {
		u := e.mkUser(phone)
		e.must(e.roles.Assign(ctx, u.ID, news.ID, &end, actor(boss)))
		return u
	}
	gone, back, early, owner := mk("+380500001122"), mk("+380500001123"), mk("+380500001124"), mk("+380500001125")
	e.must(e.r.Property.CreateOwner(ctx, &domain.Owner{Kind: domain.OwnerPerson, UserID: &owner.ID, Name: "Owner"}))
	// Taken back before its end: temporary all the same.
	e.must(e.roles.Unassign(ctx, early.ID, news.ID, actor(boss)))
	if e.get(early.ID).AccessEndedAt == nil {
		t.Error("access taken back early is not marked")
	}
	e.endNow()
	if n, err := e.roles.EndDue(ctx); err != nil || n != 3 {
		t.Fatalf("EndDue = %d, %v", n, err)
	}
	// One comes back for good: the mark goes with the next sweep.
	e.must(e.roles.Assign(ctx, back.ID, news.ID, nil, actor(boss)))
	if _, err := e.roles.EndDue(ctx); err != nil || e.get(back.ID).AccessEndedAt != nil {
		t.Errorf("mark stayed: %v", err)
	}
	e.clock.Advance(domain.AccessEndedKeep - time.Hour)
	if n, err := e.users.EraseAccessEnded(ctx); err != nil || n != 0 {
		t.Errorf("erased too early: %d, %v", n, err)
	}
	e.clock.Advance(2 * time.Hour)
	if n, err := e.users.EraseAccessEnded(ctx); err != nil || n != 2 {
		t.Errorf("erased = %d, %v", n, err)
	}
	for _, u := range []domain.User{gone, early} {
		if got := e.get(u.ID); got.ErasedAt == nil || got.FirstName != "" || got.AccessEndedAt != nil {
			t.Errorf("not erased: %+v", got)
		}
	}
	for _, u := range []domain.User{back, owner} {
		if e.get(u.ID).ErasedAt != nil {
			t.Errorf("%d erased", u.ID)
		}
	}
}

func TestInvitationAccessUntil(t *testing.T) {
	t.Parallel()
	e := newInvEnv(t)
	e.realTime()
	day, month := e.clock.t.Add(24*time.Hour), e.clock.t.Add(30*24*time.Hour)
	create := func(in domain.NewInvitation) error {
		in.FirstName = "Olena"
		_, _, err := e.inv.Create(ctx, in, actor(e.boss))
		return err
	}
	past := e.clock.t
	if err := create(domain.NewInvitation{RoleIDs: []int64{e.helper.ID}, AccessUntil: &past}); untilErr(err, "accessUntil") != "past" {
		t.Errorf("past = %v", err)
	}
	if err := create(domain.NewInvitation{Premises: []domain.InvitationPremise{{PremiseID: e.apt(e.house, 1), StatusID: e.owner.ID}},
		AccessUntil: &day}); untilErr(err, "accessUntil") != "invalid" {
		t.Errorf("premises only = %v", err)
	}
	accept := func(until *time.Time, account, phone string) domain.User {
		t.Helper()
		code := e.invite(domain.NewInvitation{RoleIDs: []int64{e.helper.ID}, AccessUntil: until})
		if done, err := e.inv.OnStart(ctx, "telegram", account, account, domain.InvitationStartPrefix+code); err != nil || done {
			t.Fatalf("start = %v, %v", done, err)
		}
		act, ok, err := e.inv.AcceptClaim(ctx, "telegram", account, account, "", phone)
		if err != nil || !ok || act.User.ID == 0 {
			t.Fatalf("accept = %+v, %v, %v", act, ok, err)
		}
		return act.User
	}
	u := accept(&day, "77", "+380500000977")
	if inv, err := e.r.Invitations.Get(ctx, e.invID); err != nil || inv.AccessUntil == nil || !inv.ExpiresAt.Equal(day) {
		t.Errorf("invitation = %+v, %v", inv, err) // it can't outlive the access it gives
	}
	if got := e.until(u.ID, "helper"); got == nil || !got.Equal(day) {
		t.Errorf("until = %v", got)
	}
	accept(&month, "77", "+380500000977")
	if got := e.until(u.ID, "helper"); got == nil || !got.Equal(month) {
		t.Errorf("a later end = %v", got)
	}
	accept(&day, "77", "+380500000977")
	if got := e.until(u.ID, "helper"); got == nil || !got.Equal(month) {
		t.Errorf("an earlier end shortened the role to %v", got)
	}
	accept(nil, "77", "+380500000977")
	if got := e.until(u.ID, "helper"); got != nil {
		t.Errorf("no end = %v", got)
	}
}

// Someone whose temporary access ended may turn out to live here: they apply on the same account.
func TestAccessEndedMayApply(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.realTime()
	boss := e.mkUser("+380500001131", admin)
	news := e.mkRole("news", domain.PermFeedPublish)
	u := e.mkUser("+380500001132")
	end := e.clock.t.Add(time.Hour)
	e.must(e.roles.Assign(ctx, u.ID, news.ID, &end, actor(boss)))
	e.endNow()
	if _, err := e.roles.EndDue(ctx); err != nil {
		t.Fatal(err)
	}
	e.must(e.users.Apply(ctx, e.application(u.Phone), domain.Actor{}))
	if got := e.get(u.ID); got.Status != domain.StatusPendingApproval || !got.HasResidency {
		t.Errorf("not applied: %+v", got)
	}
}

func TestRoleAssignProposalUntil(t *testing.T) {
	t.Parallel()
	e := newRoleProposalEnv(t)
	e.realTime()
	news := e.mkRole("news", domain.PermFeedPublish)
	u := e.mkUser("+380500001141")
	end, past := e.clock.t.Add(48*time.Hour), e.clock.t.Add(-time.Hour)
	kind := e.kinds[domain.ProposalRoleAssign]
	payload := func(until *time.Time) []byte {
		b, err := json.Marshal(domain.RoleAssignPayload{RoleID: news.ID, Phone: u.Phone, Until: until})
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if _, _, err := kind.Check(ctx, payload(&past), "en"); untilErr(err, "until") != "past" {
		t.Errorf("past = %v", err)
	}
	p, summary, err := kind.Check(ctx, payload(&end), "en")
	if err != nil || p.(domain.RoleAssignPreview).Until == nil || !strings.Contains(summary, " until ") {
		t.Errorf("check = %+v, %q, %v", p, summary, err)
	}
	if _, err := kind.Apply(ctx, payload(&end), actor(e.boss)); err != nil {
		t.Fatal(err)
	}
	if got := e.until(u.ID, "news"); got == nil || !got.Equal(end) {
		t.Errorf("until = %v", got)
	}
}

// Merging accounts keeps the later end of a role both hold.
func TestMergeKeepsLaterEnd(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.realTime()
	boss := e.mkUser("+380500001151", admin)
	news, polls := e.mkRole("news", domain.PermFeedPublish), e.mkRole("polls", domain.PermPollsManage)
	from, into := e.mkUser("+380500001152"), e.mkUser("+380500001153")
	day, week := e.clock.t.Add(24*time.Hour), e.clock.t.Add(7*24*time.Hour)
	e.must(e.roles.Assign(ctx, from.ID, news.ID, &week, actor(boss)))
	e.must(e.roles.Assign(ctx, into.ID, news.ID, &day, actor(boss)))
	e.must(e.roles.Assign(ctx, from.ID, polls.ID, &day, actor(boss)))
	e.must(e.roles.Assign(ctx, into.ID, polls.ID, nil, actor(boss)))
	if _, err := (sqlite.Users{DB: e.db}).MergeRecords(ctx, from.ID, into.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.until(into.ID, "news"); got == nil || !got.Equal(week) {
		t.Errorf("news until %v", got)
	}
	if got := e.until(into.ID, "polls"); got != nil {
		t.Errorf("polls until %v", got)
	}
}
