package domain_test

import (
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const (
	yardTG   = "-1001000000111"
	yard2TG  = "-1001000000222"
	basicTG  = "-1000000000333"
	targetTG = "2000001"
)

type penaltyEnv struct {
	*chatEnv
	modules *domain.ModuleService
	pen     *domain.PenaltyService
	a       domain.Actor
	yard    domain.Chat
	yard2   domain.Chat
	basic   domain.Chat
	woken   int
}

func newPenaltyEnv(t *testing.T) *penaltyEnv {
	t.Helper()
	c := newChatEnv(t)
	p := &penaltyEnv{chatEnv: c, a: actor(c.admin)}
	p.modules = &domain.ModuleService{R: c.r, Now: c.clock.Now}
	n := c.notifier()
	p.pen = &domain.PenaltyService{R: c.r, Now: c.clock.Now, Modules: p.modules, Notifier: n, I18n: n.I18n,
		DefaultLocale: n.DefaultLocale, Wake: func() { p.woken++ }}
	p.modules.Defs = []domain.ModuleDef{p.pen.Def()}
	_, err := p.modules.SetEnabled(ctx, domain.PenaltiesCode, true, p.a)
	c.must(err)
	admRights := domain.BotRights{Status: domain.BotAdministrator, CanSend: true, CanRestrict: true, CanDelete: true}
	c.must(c.chats.BotAdded(ctx, forum(yardTG), adminTG, admRights))
	c.must(c.chats.BotAdded(ctx, forum(yard2TG), adminTG, admRights))
	c.must(c.chats.BotAdded(ctx, group(basicTG), adminTG, admRights))
	p.yard, p.yard2, p.basic = c.chat(yardTG), c.chat(yard2TG), c.chat(basicTG)
	return p
}

func (p *penaltyEnv) req(kind domain.PenaltyKind, d time.Duration, chats ...domain.Chat) domain.IssueRequest {
	r := domain.IssueRequest{Kind: kind, Messenger: "telegram", ExternalUserID: targetTG, Name: "Test Person", Via: domain.ViaTelegram}
	if d > 0 {
		r.Duration = &d
	}
	for _, c := range chats {
		r.ChatIDs = append(r.ChatIDs, c.ID)
	}
	return r
}

func (p *penaltyEnv) issue(r domain.IssueRequest) domain.Penalty {
	p.t.Helper()
	pen, err := p.pen.Issue(ctx, r, p.a)
	p.must(err)
	return pen
}

func (p *penaltyEnv) rows(id int64) []domain.PenaltyChat {
	p.t.Helper()
	rs, err := p.r.Penalties.Chats(ctx, id)
	p.must(err)
	return rs
}

func (p *penaltyEnv) ops(row domain.PenaltyChat) []string {
	p.t.Helper()
	as, err := p.r.Penalties.Actions(ctx, row.ID)
	p.must(err)
	out := []string{}
	for _, a := range as {
		out = append(out, a.Op)
	}
	return out
}

func TestParseDuration(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		in      string
		want    time.Duration
		forever bool
		bad     bool
	}{
		{"30m", 30 * time.Minute, false, false}, {"2h", 2 * time.Hour, false, false}, {"1d", 24 * time.Hour, false, false},
		{"7d", 7 * 24 * time.Hour, false, false}, {"forever", 0, true, false}, {"5m", 5 * time.Minute, false, false},
		{"4m", 0, false, true}, {"abc", 0, false, true}, {"", 0, false, true}, {"-1d", 0, false, true}, {"2x", 0, false, true},
	} {
		d, forever, err := domain.ParseDuration(tc.in)
		if tc.bad != (err != nil) || d != tc.want || forever != tc.forever {
			t.Errorf("ParseDuration(%q) = %v %v %v", tc.in, d, forever, err)
		}
	}
}

func TestEffectivePermissionsStack(t *testing.T) {
	t.Parallel()
	mute := domain.Penalty{Kind: domain.PenaltyMute}
	noMedia := domain.Penalty{Kind: domain.PenaltyNoMedia}
	if got := domain.Effective([]domain.Penalty{mute, noMedia}); got != (domain.Permissions{}) {
		t.Errorf("mute + no_media = %+v", got)
	}
	want := domain.Permissions{Messages: true, Polls: true}
	if got := domain.Effective([]domain.Penalty{noMedia}); got != want {
		t.Errorf("no_media = %+v, want %+v", got, want)
	}
	if got := domain.Effective([]domain.Penalty{{Kind: domain.PenaltyWarning}, {Kind: domain.PenaltyBan}}); got != domain.AllPermissions {
		t.Errorf("warning + ban = %+v", got)
	}
	if got := domain.Effective(nil); got != domain.AllPermissions {
		t.Errorf("none = %+v", got)
	}
}

func TestIssueRequiresModule(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	_, err := p.modules.SetEnabled(ctx, domain.PenaltiesCode, false, p.a)
	p.must(err)
	if _, err := p.pen.Issue(ctx, p.req(domain.PenaltyMute, time.Hour, p.yard), p.a); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("Issue with module off = %v", err)
	}
}

func TestIssueRequiresHomelanderAdmin(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	resident := p.mkUser("+380500000002")
	p.link(resident, "1000002")
	if _, err := p.pen.Issue(ctx, p.req(domain.PenaltyMute, time.Hour, p.yard), actor(resident)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Issue by a resident = %v", err)
	}
	if _, err := p.pen.Issuer(ctx, "telegram", "1000002"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Issuer(resident) = %v", err)
	}
	p.mkUser("+380500000003", admin) // an admin with no linked Telegram account
	if _, err := p.pen.Issuer(ctx, "telegram", "1000003"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Issuer(unlinked) = %v", err)
	}
	off := p.mkUser("+380500000004", admin, func(u *domain.User) { u.Status = domain.StatusDisabled })
	p.link(off, "1000004")
	if _, err := p.pen.Issuer(ctx, "telegram", "1000004"); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("Issuer(disabled admin) = %v", err)
	}
	if u, err := p.pen.Issuer(ctx, "telegram", adminTG); err != nil || u.ID != p.admin.ID {
		t.Errorf("Issuer(admin) = %+v, %v", u, err)
	}
}

func TestIssueBasicGroupRefusesMute(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	for _, k := range []domain.PenaltyKind{domain.PenaltyMute, domain.PenaltyNoMedia, domain.PenaltyKick, domain.PenaltyBan} {
		_, err := p.pen.Issue(ctx, p.req(k, time.Hour, p.basic), p.a)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields["kind"] != "needs_supergroup" {
			t.Errorf("%s in a basic group = %v", k, err)
		}
	}
	if _, err := p.pen.Issue(ctx, p.req(domain.PenaltyWarning, 0, p.basic), p.a); err != nil {
		t.Errorf("warning in a basic group = %v", err)
	}
}

func TestIssueMuteQueuesApplyDeleteNotify(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	r := p.req(domain.PenaltyMute, 24*time.Hour, p.yard)
	r.DeleteMessageIDs = []string{"77"}
	pen := p.issue(r)
	rows := p.rows(pen.ID)
	if len(rows) != 1 || rows[0].State != domain.PenaltyActive || rows[0].EndsAt == nil || !rows[0].EndsAt.Equal(p.clock.t.Add(24*time.Hour)) {
		t.Fatalf("rows = %+v", rows)
	}
	if got := p.ops(rows[0]); len(got) != 3 || got[0] != domain.OpDelete || got[1] != domain.OpApply || got[2] != domain.OpNotify {
		t.Errorf("ops = %v", got)
	}
	if p.woken == 0 {
		t.Error("worker not woken")
	}
}

func TestWarningQueuesNoApply(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	r := p.req(domain.PenaltyWarning, 0, p.yard)
	r.DeleteMessageIDs = []string{"77"}
	pen := p.issue(r)
	rows := p.rows(pen.ID)
	if rows[0].State != domain.PenaltyDone {
		t.Errorf("warning row = %+v", rows[0])
	}
	if got := p.ops(rows[0]); len(got) != 1 || got[0] != domain.OpNotify {
		t.Errorf("warning ops = %v (a warning neither restricts nor deletes)", got)
	}
}

func TestIssueReplacesSameKind(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	first := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	second := p.issue(p.req(domain.PenaltyMute, 3*time.Hour, p.yard))
	if r := p.rows(first.ID)[0]; r.State != domain.PenaltyReplaced || r.LiftReason != "replaced" {
		t.Errorf("first = %+v", r)
	}
	if r := p.rows(second.ID)[0]; r.State != domain.PenaltyActive {
		t.Errorf("second = %+v", r)
	}
}

func TestIssueStacksDifferentKinds(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	media := p.issue(p.req(domain.PenaltyNoMedia, 24*time.Hour, p.yard))
	p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	if r := p.rows(media.ID)[0]; r.State != domain.PenaltyActive {
		t.Errorf("no_media after mute = %+v", r)
	}
	rows, _, err := p.r.Penalties.ActiveIn(ctx, p.yard.ID, "telegram", targetTG)
	if err != nil || len(rows) != 2 {
		t.Errorf("active = %+v, %v", rows, err)
	}
}

func TestBanWaitsForConfirmation(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyBan, 24*time.Hour, p.yard))
	if pen.ConfirmBy == nil || !pen.ConfirmBy.Equal(p.clock.t.Add(10*time.Minute)) {
		t.Fatalf("confirm by = %v", pen.ConfirmBy)
	}
	row := p.rows(pen.ID)[0]
	if row.State != domain.PenaltyPending || len(p.ops(row)) != 0 {
		t.Errorf("pending ban = %+v ops %v", row, p.ops(row))
	}
	got, err := p.pen.ConfirmBan(ctx, pen.ID, false, p.a)
	p.must(err)
	row = p.rows(pen.ID)[0]
	if got.Kind != domain.PenaltyBan || got.ConfirmBy != nil || row.State != domain.PenaltyActive {
		t.Errorf("confirmed = %+v row %+v", got, row)
	}
	if ops := p.ops(row); len(ops) != 2 || ops[0] != domain.OpApply || ops[1] != domain.OpNotify {
		t.Errorf("ops = %v", ops)
	}
	if _, err := p.pen.ConfirmBan(ctx, pen.ID, false, p.a); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second answer = %v", err)
	}
}

func TestBanFromPanelActsAtOnce(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	r := p.req(domain.PenaltyBan, 0, p.yard)
	r.Via = domain.ViaPanel
	pen := p.issue(r)
	if pen.ConfirmBy != nil || p.rows(pen.ID)[0].State != domain.PenaltyActive {
		t.Errorf("panel ban = %+v", pen)
	}
}

func TestConfirmBanAsMute(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	r := p.req(domain.PenaltyBan, 24*time.Hour, p.yard)
	r.SourceMessageID = "77"
	pen := p.issue(r)
	got, err := p.pen.ConfirmBan(ctx, pen.ID, true, p.a)
	p.must(err)
	row := p.rows(pen.ID)[0]
	if got.Kind != domain.PenaltyMute || row.State != domain.PenaltyActive || !row.EndsAt.Equal(p.clock.t.Add(24*time.Hour)) {
		t.Errorf("as mute = %+v row %+v", got, row)
	}
	if ops := p.ops(row); len(ops) != 3 || ops[0] != domain.OpDelete {
		t.Errorf("ops = %v (the replied message goes when muting instead)", ops)
	}
}

func TestConfirmBanStartsAtConfirmation(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyBan, 24*time.Hour, p.yard))
	p.clock.Advance(8 * time.Minute)
	got, err := p.pen.ConfirmBan(ctx, pen.ID, false, p.a)
	p.must(err)
	want := p.clock.t.Add(24 * time.Hour)
	row := p.rows(pen.ID)[0]
	if !got.StartsAt.Equal(p.clock.t) || got.EndsAt == nil || !got.EndsAt.Equal(want) || !row.EndsAt.Equal(want) {
		t.Errorf("starts %v ends %v row ends %v, want start %v end %v", got.StartsAt, got.EndsAt, row.EndsAt, p.clock.t, want)
	}
	stored, err := p.r.Penalties.Get(ctx, pen.ID)
	p.must(err)
	if !stored.StartsAt.Equal(p.clock.t) || !stored.EndsAt.Equal(want) {
		t.Errorf("stored = %+v", stored)
	}
}

func TestConfirmMuteInsteadStartsAtConfirmation(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyBan, time.Hour, p.yard))
	p.clock.Advance(9 * time.Minute)
	got, err := p.pen.ConfirmBan(ctx, pen.ID, true, p.a)
	p.must(err)
	want := p.clock.t.Add(time.Hour)
	if got.Kind != domain.PenaltyMute || !got.EndsAt.Equal(want) || !p.rows(pen.ID)[0].EndsAt.Equal(want) {
		t.Errorf("mute instead = %+v row %+v", got, p.rows(pen.ID)[0])
	}
}

func TestConfirmForeverBanStaysForever(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyBan, 0, p.yard))
	p.clock.Advance(time.Minute)
	got, err := p.pen.ConfirmBan(ctx, pen.ID, false, p.a)
	p.must(err)
	if got.EndsAt != nil || p.rows(pen.ID)[0].EndsAt != nil || !got.StartsAt.Equal(p.clock.t) {
		t.Errorf("forever = %+v", got)
	}
}

func TestLiftAuditVia(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	p.must(p.pen.Lift(ctx, pen.ID, nil, domain.ViaPanel, p.a))
	es, _, err := p.r.Audit.List(ctx, domain.AuditFilter{Limit: 1})
	p.must(err)
	if es[0].Action != domain.ActPenaltyLifted || es[0].Details["via"] != domain.ViaPanel {
		t.Errorf("audit = %+v", es[0])
	}
}

func TestLiftOneChat(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	pen := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard, p.yard2))
	p.must(p.pen.Lift(ctx, pen.ID, &p.yard.ID, domain.ViaPanel, p.a))
	rows := p.rows(pen.ID)
	if rows[0].State != domain.PenaltyLifted || rows[0].LiftedBy == nil || *rows[0].LiftedBy != p.admin.ID || rows[1].State != domain.PenaltyActive {
		t.Fatalf("rows = %+v", rows)
	}
	if ops := p.ops(rows[0]); ops[len(ops)-1] != domain.OpLift {
		t.Errorf("ops = %v", ops)
	}
	p.must(p.pen.Lift(ctx, pen.ID, nil, domain.ViaPanel, p.a))
	if rows := p.rows(pen.ID); rows[1].State != domain.PenaltyLifted {
		t.Errorf("after lifting all = %+v", rows)
	}
}

func TestIssueAudit(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	target := p.mkUser("+380500000009")
	p.link(target, targetTG)
	pen := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	es, _, err := p.r.Audit.List(ctx, domain.AuditFilter{Limit: 5})
	p.must(err)
	e := es[0]
	if e.Action != domain.ActPenaltyIssued || e.Target != domain.PenaltyTarget(pen.ID) || e.ActorUserID == nil || *e.ActorUserID != p.admin.ID {
		t.Fatalf("audit = %+v", e)
	}
	if e.Details["via"] != domain.ViaTelegram || e.Details["user_id"] != float64(target.ID) || e.Details["kind"] != "mute" {
		t.Errorf("details = %v", e.Details)
	}
}

func TestRecentCounts(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	p.issue(p.req(domain.PenaltyWarning, 0, p.yard))
	p.clock.Advance(40 * 24 * time.Hour)
	p.issue(p.req(domain.PenaltyWarning, 0, p.yard))
	p.issue(p.req(domain.PenaltyWarning, 0, p.yard))
	p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	w, m, err := p.pen.Recent(ctx, "telegram", targetTG, 30)
	if err != nil || w != 2 || m != 1 {
		t.Errorf("Recent = %d %d, %v", w, m, err)
	}
}

func TestIssueNeedsModerationRights(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	weak := domain.ChatInfo{Messenger: "telegram", ExternalID: "-1001000000444", Kind: domain.ChatKindSupergroup, Title: "weak"}
	p.must(p.chats.BotAdded(ctx, weak, adminTG, domain.BotRights{Status: domain.BotAdministrator, CanSend: true, CanDelete: true}))
	_, err := p.pen.Issue(ctx, p.req(domain.PenaltyMute, time.Hour, p.chat(weak.ExternalID)), p.a)
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields["rights"] != "no_restrict" {
		t.Errorf("mute without the restrict right = %v", err)
	}
	if _, err := p.pen.Issue(ctx, p.req(domain.PenaltyWarning, 0, p.chat(weak.ExternalID)), p.a); err != nil {
		t.Errorf("a warning needs no rights: %v", err)
	}
}
