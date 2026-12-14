package domain_test

import (
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// appealEnv is a stats env with a resident linked to the punished account.
type appealEnv struct {
	*rulesEnv
	person domain.User
}

func newAppealEnv(t *testing.T) *appealEnv {
	t.Helper()
	e := newStatsEnv(t)
	e.pen.PublicURL = "https://home.example"
	person := e.mkUser("+380500000030")
	e.link(person, targetTG)
	return &appealEnv{rulesEnv: e, person: person}
}

func (e *appealEnv) outbox(origin string) []domain.OutboxItem {
	e.t.Helper()
	items, err := e.r.Outbox.ListByOrigin(ctx, origin)
	e.must(err)
	return items
}

func (e *appealEnv) audit(id int64, action string) ([]domain.AuditEntry, int, error) {
	e.t.Helper()
	all, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Target: domain.PenaltyTarget(id)})
	var out []domain.AuditEntry
	for _, a := range all {
		if a.Action == action {
			out = append(out, a)
		}
	}
	return out, len(out), err
}

func (e *appealEnv) view(id int64) domain.PenaltyView {
	e.t.Helper()
	vs, _, err := e.pen.List(ctx, domain.PenaltyFilter{})
	e.must(err)
	for _, v := range vs {
		if v.ID == id {
			return v
		}
	}
	e.t.Fatalf("no penalty %d", id)
	return domain.PenaltyView{}
}

func (e *appealEnv) appealable(id int64, at time.Time) (bool, *time.Time) {
	e.t.Helper()
	ok, until, err := e.pen.Appealable(ctx, e.view(id), at)
	e.must(err)
	return ok, until
}

func TestAppealable(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	t0 := e.clock.Now()
	warn := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	if ok, until := e.appealable(warn.ID, t0.Add(13*24*time.Hour)); !ok || until == nil || !until.Equal(t0.Add(14*24*time.Hour)) {
		t.Fatalf("warning in window: %v %v", ok, until)
	}
	if ok, _ := e.appealable(warn.ID, t0.Add(14*24*time.Hour+time.Second)); ok {
		t.Fatal("warning after 14 days")
	}
	forever := e.issue(e.req(domain.PenaltyMute, 0, e.yard2))
	if ok, until := e.appealable(forever.ID, t0.Add(20*24*time.Hour)); !ok || until != nil {
		t.Fatalf("active forever mute: %v %v", ok, until)
	}
	ban := e.issue(e.req(domain.PenaltyBan, time.Hour, e.yard)) // waits for the admin
	if ok, _ := e.appealable(ban.ID, t0); ok {
		t.Fatal("waiting ban")
	}
	annulled := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	annulled.AnnulledAt = &t0
	e.must(e.r.Penalties.Update(ctx, &annulled))
	if ok, _ := e.appealable(annulled.ID, t0); ok {
		t.Fatal("annulled")
	}
	failed := e.issue(e.req(domain.PenaltyMute, time.Hour, e.yard))
	rows := e.rows(failed.ID)
	rows[0].State = domain.PenaltyFailed
	e.must(e.r.Penalties.UpdateChat(ctx, &rows[0]))
	if ok, _ := e.appealable(failed.ID, t0); ok {
		t.Fatal("failed everywhere")
	}
	expired := domain.PenaltyAppeal{PenaltyID: warn.ID, Via: domain.ViaTelegram, State: domain.AppealExpired, CreatedAt: t0}
	e.must(e.r.PenaltyAppeals.Create(ctx, &expired))
	if ok, _ := e.appealable(warn.ID, t0); !ok {
		t.Fatal("expired appeal blocks")
	}
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, warn.ID, "unfair")
	e.must(err)
	if ok, _ := e.appealable(warn.ID, t0); ok {
		t.Fatal("open appeal")
	}
}

func TestAppealFromCabinet(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	other := e.mkUser("+380500000031")
	if _, err := e.pen.AppealFromCabinet(ctx, other.ID, pen.ID, "unfair"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("someone else's: %v", err)
	}
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "   ")
	fieldErr(t, err, "text", "required")
	_, err = e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, strings.Repeat("я", 1001))
	fieldErr(t, err, "text", "too_long")
	ap, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "  unfair  ")
	e.must(err)
	if ap.State != domain.AppealOpen || ap.Via != domain.ViaCabinet || ap.Text != "unfair" {
		t.Fatalf("appeal = %+v", ap)
	}
	es, _, _ := e.audit(pen.ID, domain.ActPenaltyAppealed)
	if len(es) != 1 || es[0].ActorUserID == nil || *es[0].ActorUserID != e.person.ID || es[0].Details["via"] != domain.ViaCabinet {
		t.Fatalf("audit = %+v", es)
	}
	if _, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "again"); !errors.Is(err, domain.ErrNotAppealable) {
		t.Fatalf("second: %v", err)
	}
}

func TestAppealFromCabinetOverWaiting(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	until := e.clock.Now().Add(30 * time.Minute)
	w := domain.PenaltyAppeal{PenaltyID: pen.ID, Via: domain.ViaTelegram, State: domain.AppealWaiting, WaitingUntil: &until,
		CreatedAt: e.clock.Now()}
	e.must(e.r.PenaltyAppeals.Create(ctx, &w))
	ap, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	if ap.ID != w.ID || ap.State != domain.AppealOpen || ap.Via != domain.ViaCabinet || ap.WaitingUntil != nil {
		t.Fatalf("appeal = %+v", ap)
	}
}

func TestAppealNoticeToAdmins(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	second := e.mkUser("+380500000032", admin)
	e.link(second, "2000032")
	e.mkUser("+380500000033", admin) // no messenger account
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, strings.Repeat("a", 600))
	e.must(err)
	items := e.outbox(domain.PenaltyAppealAdminsOrigin(pen.ID))
	if len(items) != 2 {
		t.Fatalf("notices = %d", len(items))
	}
	for _, it := range items {
		if it.UserID == nil || !strings.Contains(it.Msg.Text, "Test Person") || strings.Contains(it.Msg.Text, strings.Repeat("a", 501)) ||
			!strings.Contains(it.Msg.Text, strings.Repeat("a", 499)) {
			t.Errorf("text = %q", it.Msg.Text)
		}
		if len(it.Msg.Buttons) != 1 || it.Msg.Buttons[0].URL != "https://home.example/admin/modules/penalties/"+strconv.FormatInt(pen.ID, 10) {
			t.Errorf("buttons = %+v", it.Msg.Buttons)
		}
	}
}

func (e *appealEnv) labelOnYard() domain.Label {
	e.t.Helper()
	yard := e.yard
	yard.Muted, yard.State = false, domain.ChatAccepted
	e.must(e.r.Chats.Update(ctx, &yard))
	ls := e.labels()
	l, err := ls.Create(ctx, "admins chat", "", e.a)
	e.must(err)
	e.must(ls.SetLabels(ctx, domain.LabelTarget{Type: domain.TargetChat, ID: yard.ID}, []int64{l.ID}, e.a))
	_, err = e.pen.SaveSettings(ctx, domain.PenaltySettings{NotifyPerson: true, QuickDurations: []string{"1h"},
		AppealsTo: "labels", AppealLabelIDs: []int64{l.ID}}, e.a)
	e.must(err)
	return l
}

func TestAppealNoticeToLabels(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	e.labelOnYard()
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	items := e.outbox(domain.PenaltyAppealAdminsOrigin(pen.ID))
	if len(items) != 1 || items[0].UserID != nil || items[0].To.ChatID != yardTG {
		t.Fatalf("notices = %+v", items)
	}
}

func TestAppealNoticeFallsBackToAdmins(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	l := e.labelOnYard()
	e.must(e.labels().Delete(ctx, l.ID, e.a))
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	items := e.outbox(domain.PenaltyAppealAdminsOrigin(pen.ID))
	if len(items) != 1 || items[0].UserID == nil || *items[0].UserID != e.admin.ID {
		t.Fatalf("notices = %+v", items)
	}
}

func TestAcceptAppealLiftsActiveRowsOnly(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyMute, time.Hour, e.yard, e.yard2))
	e.must(e.pen.Lift(ctx, pen.ID, &e.yard2.ID, domain.ViaPanel, e.a))
	before := e.rows(pen.ID)
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	e.clock.Advance(time.Minute)
	ap, err := e.pen.DecideAppeal(ctx, pen.ID, true, "", e.a)
	e.must(err)
	if ap.State != domain.AppealAccepted || ap.DecidedBy == nil || *ap.DecidedBy != e.admin.ID {
		t.Fatalf("appeal = %+v", ap)
	}
	rows := e.rows(pen.ID)
	for i, r := range rows {
		switch r.ChatID {
		case e.yard.ID:
			if r.State != domain.PenaltyLifted || r.LiftReason != "appeal" || r.LiftedBy == nil || *r.LiftedBy != e.admin.ID {
				t.Errorf("yard row = %+v", r)
			}
			as, _ := e.r.Penalties.Actions(ctx, r.ID)
			if as[len(as)-1].Op != domain.OpLift {
				t.Errorf("no lift queued: %+v", as)
			}
		case e.yard2.ID:
			if r.State != before[i].State || r.LiftReason != "admin" {
				t.Errorf("yard2 row changed: %+v", r)
			}
		}
	}
	got, _ := e.r.Penalties.Get(ctx, pen.ID)
	if got.AnnulledAt == nil || !got.AnnulledAt.Equal(e.clock.Now()) {
		t.Fatalf("annulled = %v", got.AnnulledAt)
	}
	lifted, _, _ := e.audit(pen.ID, domain.ActPenaltyLifted)
	accepted, _, _ := e.audit(pen.ID, domain.ActPenaltyAppealAccepted)
	if len(lifted) != 1 || len(accepted) != 1 || accepted[0].Details["via"] != domain.ViaPanel {
		t.Fatalf("audit: lifted %d, accepted %+v", len(lifted), accepted)
	}
	if _, rows := e.stats(); len(rows) != 0 {
		t.Fatalf("stats = %v", rows)
	}
	sent := e.outbox(domain.PenaltyAppealOrigin(pen.ID))
	if len(sent) != 1 || sent[0].To.ChatID != targetTG || strings.Contains(sent[0].Msg.Text, "F L") {
		t.Fatalf("decision = %+v", sent)
	}
}

func TestAcceptAppealOnDoneWarning(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	rowsBefore := e.rows(pen.ID)
	_, err = e.pen.DecideAppeal(ctx, pen.ID, true, "sorry", e.a)
	e.must(err)
	as, _ := e.r.Penalties.Actions(ctx, rowsBefore[0].ID)
	for _, a := range as {
		if a.Op == domain.OpLift {
			t.Fatalf("lift queued for a warning: %+v", as)
		}
	}
	if got, _ := e.r.Penalties.Get(ctx, pen.ID); got.AnnulledAt == nil {
		t.Fatal("not annulled")
	}
	if sent := e.outbox(domain.PenaltyAppealOrigin(pen.ID)); len(sent) != 1 || !strings.Contains(sent[0].Msg.Text, "sorry") {
		t.Fatalf("decision = %+v", sent)
	}
}

func TestRejectAppeal(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	_, err = e.pen.DecideAppeal(ctx, pen.ID, false, " ", e.a)
	fieldErr(t, err, "answer", "required")
	ap, err := e.pen.DecideAppeal(ctx, pen.ID, false, "rules are rules", e.a)
	e.must(err)
	if ap.State != domain.AppealRejected || ap.Answer != "rules are rules" {
		t.Fatalf("appeal = %+v", ap)
	}
	if sent := e.outbox(domain.PenaltyAppealOrigin(pen.ID)); len(sent) != 1 || !strings.Contains(sent[0].Msg.Text, "rules are rules") {
		t.Fatalf("decision = %+v", sent)
	}
	es, _, _ := e.audit(pen.ID, domain.ActPenaltyAppealRejected)
	if len(es) != 1 || es[0].Details["answer"] != "rules are rules" {
		t.Fatalf("audit = %+v", es)
	}
	if got, _ := e.r.Penalties.Get(ctx, pen.ID); got.AnnulledAt != nil {
		t.Fatal("annulled on reject")
	}
	if _, err := e.pen.DecideAppeal(ctx, pen.ID, true, "", e.a); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("decide twice: %v", err)
	}
}

func TestAppealDecisionSentWhenNoticesOff(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	_, err := e.pen.SaveSettings(ctx, domain.PenaltySettings{NotifyPerson: false, QuickDurations: []string{"1h"}}, e.a)
	e.must(err)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err = e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	_, err = e.pen.DecideAppeal(ctx, pen.ID, true, "", e.a)
	e.must(err)
	if sent := e.outbox(domain.PenaltyAppealOrigin(pen.ID)); len(sent) != 1 {
		t.Fatalf("decision = %+v", sent)
	}
}

func TestDecideNeedsAdmin(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	if _, err := e.pen.DecideAppeal(ctx, pen.ID, true, "", actor(e.person)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("resident decides: %v", err)
	}
}

func TestAppealSettings(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	st, err := e.pen.Settings(ctx)
	e.must(err)
	if st.AppealsTo != "admins" || st.AppealLabelIDs == nil || len(st.AppealLabelIDs) != 0 {
		t.Fatalf("defaults = %+v", st)
	}
	l := e.labelOnYard()
	if st, _ := e.pen.Settings(ctx); st.AppealsTo != "labels" || len(st.AppealLabelIDs) != 1 || st.AppealLabelIDs[0] != l.ID {
		t.Fatalf("saved = %+v", st)
	}
	save := func(to string, ids []int64) error {
		_, err := e.pen.SaveSettings(ctx, domain.PenaltySettings{NotifyPerson: true, QuickDurations: []string{"1h"},
			AppealsTo: to, AppealLabelIDs: ids}, e.a)
		return err
	}
	fieldErr(t, save("labels", nil), "appealLabelIds", "required")
	fieldErr(t, save("labels", []int64{9999}), "appealLabelIds", "invalid")
	fieldErr(t, save("other", nil), "appealsTo", "invalid")
}

func TestMine(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	r := e.req(domain.PenaltyWarning, 0, e.yard)
	r.Rule = e.cite(e.yardRules, 1, "3.1")
	warn := e.issue(r)
	e.issue(e.req(domain.PenaltyMute, 0, e.yard2))
	find := func() domain.MyPenalty {
		t.Helper()
		mine, err := e.pen.Mine(ctx, e.person.ID)
		e.must(err)
		if len(mine) != 2 {
			t.Fatalf("mine = %d", len(mine))
		}
		for _, m := range mine {
			if m.ID == warn.ID {
				return m
			}
		}
		t.Fatal("warning missing")
		return domain.MyPenalty{}
	}
	m := find()
	if m.Rule == nil || m.Rule.AnchorText != "No insults" || !m.Appealable || m.AppealUntil == nil || m.Appeal != nil {
		t.Fatalf("warning = %+v", m)
	}
	pg := e.yardRules
	pg.Visibility = domain.VisAdmins
	e.must(e.r.SimplePages.UpdatePage(ctx, &pg))
	if m := find(); m.Rule != nil {
		t.Fatalf("admins-only rule shown: %+v", m.Rule)
	}
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, warn.ID, "unfair")
	e.must(err)
	if m := find(); m.Appeal == nil || m.Appeal.State != domain.AppealOpen || m.Appealable {
		t.Fatalf("after appeal = %+v", m)
	}
	other := e.mkUser("+380500000034")
	if mine, err := e.pen.Mine(ctx, other.ID); err != nil || len(mine) != 0 {
		t.Fatalf("someone else = %+v, %v", mine, err)
	}
}

func TestAppealSettingsAfterLabelDeleted(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	l := e.labelOnYard()
	e.must(e.labels().Delete(ctx, l.ID, e.a))
	st, err := e.pen.Settings(ctx)
	e.must(err)
	if st.AppealsTo != "admins" || len(st.AppealLabelIDs) != 0 {
		t.Fatalf("settings = %+v", st)
	}
	st.QuickDurations = []string{"2h"}
	if _, err := e.pen.SaveSettings(ctx, st, e.a); err != nil {
		t.Fatalf("save after the label went: %v", err)
	}
}

func TestMineSkipsWhatNeverHappened(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	e.issue(e.req(domain.PenaltyBan, time.Hour, e.yard)) // waits for the admin
	cancelled := e.issue(e.req(domain.PenaltyBan, time.Hour, e.yard))
	e.must(e.pen.Lift(ctx, cancelled.ID, nil, domain.ViaPanel, e.a))
	warn := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	mine, err := e.pen.Mine(ctx, e.person.ID)
	e.must(err)
	if len(mine) != 1 || mine[0].ID != warn.ID {
		t.Fatalf("mine = %+v", mine)
	}
}

func TestAppealNoticeLabelReachesNobody(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	e.labelOnYard()
	yard, _ := e.r.Chats.Get(ctx, e.yard.ID)
	yard.Muted = true
	e.must(e.r.Chats.Update(ctx, &yard))
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	items := e.outbox(domain.PenaltyAppealAdminsOrigin(pen.ID))
	if len(items) != 1 || items[0].UserID == nil || *items[0].UserID != e.admin.ID {
		t.Fatalf("notices = %+v", items)
	}
}

// TestAppealsGoToPenaltyManagers (roles spec §5.3): an appeal reaches, privately, the holders of penalties.manage
// (Administrators included) and not someone whose role gives other rights.
func TestAppealsGoToPenaltyManagers(t *testing.T) {
	t.Parallel()
	e := newAppealEnv(t)
	judge := e.mkUser("+380500000041", holding(e.mkRole("judge", domain.PermPenaltiesManage).Key))
	e.link(judge, "2000041")
	editor := e.mkUser("+380500000042", holding(e.mkRole("editor", domain.PermFeedPublish).Key))
	e.link(editor, "2000042")
	pen := e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
	e.must(err)
	to := map[int64]bool{}
	for _, it := range e.outbox(domain.PenaltyAppealAdminsOrigin(pen.ID)) {
		if it.UserID != nil {
			to[*it.UserID] = true
		}
	}
	if !to[judge.ID] || to[editor.ID] {
		t.Fatalf("appeal notices to %v (judge %d, editor %d)", to, judge.ID, editor.ID)
	}
}
