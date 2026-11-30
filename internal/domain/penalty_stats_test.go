package domain_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestTookEffect(t *testing.T) {
	t.Parallel()
	by := time.Now()
	rows := func(states ...domain.PenaltyState) []domain.PenaltyChat {
		var out []domain.PenaltyChat
		for _, s := range states {
			out = append(out, domain.PenaltyChat{State: s})
		}
		return out
	}
	for _, c := range []struct {
		name string
		p    domain.Penalty
		rows []domain.PenaltyChat
		want bool
	}{
		{"pending ban", domain.Penalty{ConfirmBy: &by}, rows(domain.PenaltyPending), false},
		{"cancelled ban", domain.Penalty{}, rows(domain.PenaltyCancelled), false},
		{"failed everywhere", domain.Penalty{}, rows(domain.PenaltyFailed, domain.PenaltyFailed), false},
		{"failed in one chat", domain.Penalty{}, rows(domain.PenaltyFailed, domain.PenaltyActive), true},
		{"warning", domain.Penalty{}, rows(domain.PenaltyDone), true},
		{"expired mute", domain.Penalty{}, rows(domain.PenaltyExpired), true},
		{"lifted", domain.Penalty{}, rows(domain.PenaltyLifted), true},
	} {
		if got := domain.TookEffect(c.p, c.rows); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
		annulled := c.p
		annulled.AnnulledAt = &by
		if domain.Counted(annulled, c.rows) {
			t.Errorf("%s: annulled counted", c.name)
		}
		if domain.Counted(c.p, c.rows) != c.want {
			t.Errorf("%s: counted differs from took effect", c.name)
		}
	}
}

func TestRecentSkipsUncounted(t *testing.T) {
	t.Parallel()
	w := newWorkerEnv(t)
	w.issue(w.req(domain.PenaltyWarning, 0, w.yard))
	annulled := w.issue(w.req(domain.PenaltyWarning, 0, w.yard))
	now := w.clock.Now()
	annulled.AnnulledAt = &now
	w.must(w.r.Penalties.Update(ctx, &annulled))
	w.mod.errs["restrict "+yardTG] = []error{&domain.ModerationError{Kind: domain.ModRefused, Err: errors.New("admin")}}
	w.issue(w.req(domain.PenaltyMute, time.Hour, w.yard))
	w.run()
	ban := w.req(domain.PenaltyBan, time.Hour, w.yard)
	pen := w.issue(ban) // from the chat: waits for the answer
	w.must(w.pen.Lift(ctx, pen.ID, nil, domain.ViaPanel, w.a))
	warnings, mutes, err := w.pen.Recent(ctx, "telegram", targetTG, 30)
	w.must(err)
	if warnings != 1 || mutes != 0 {
		t.Fatalf("recent = %d warnings, %d mutes", warnings, mutes)
	}
}

// statsEnv is a rules env whose penalties service keeps penalties.stats.
func newStatsEnv(t *testing.T) *rulesEnv {
	t.Helper()
	e := newRulesEnv(t)
	e.pen.Data = e.data
	e.must(e.modules.EnsureAll(ctx))
	return e
}

func (e *rulesEnv) stats() (domain.DataItem, []string) {
	e.t.Helper()
	v, err := e.data.Get(ctx, domain.PenaltyStatsKey)
	e.must(err)
	var out []string
	for _, r := range v.Rows {
		var month, kind, rules, rule string
		var count int
		_ = json.Unmarshal(r.Cells["month"], &month)
		_ = json.Unmarshal(r.Cells["kind"], &kind)
		_ = json.Unmarshal(r.Cells["rules"], &rules)
		_ = json.Unmarshal(r.Cells["rule"], &rule)
		_ = json.Unmarshal(r.Cells["count"], &count)
		out = append(out, fmt.Sprintf("%s %s %s %s %d", month, kind, rules, rule, count))
	}
	return v.Item, out
}

func TestStatsTable(t *testing.T) {
	t.Parallel()
	e := newStatsEnv(t)
	it, rows := e.stats()
	var cols []string
	for _, c := range it.Columns {
		cols = append(cols, c.Name+":"+string(c.Type))
	}
	if strings.Join(cols, " ") != "month:text kind:text rules:text rule:text count:number" ||
		it.Visibility != domain.VisAdmins || it.Owner != domain.PenaltiesCode || len(rows) != 0 {
		t.Fatalf("item = %v %s %s, rows %v", cols, it.Visibility, it.Owner, rows)
	}
	e.clock.t = time.Date(2026, 10, 15, 12, 0, 0, 0, time.UTC)
	e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	e.clock.t = time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	for range 2 {
		r := e.req(domain.PenaltyWarning, 0, e.yard)
		r.Rule = e.cite(e.yardRules, 1, "3.1")
		e.issue(r)
	}
	e.issue(e.req(domain.PenaltyMute, time.Hour, e.yard))
	_, rows = e.stats()
	want := []string{"2026-11 mute   1", "2026-11 warning rules 3.1 2", "2026-10 warning   1"}
	if strings.Join(rows, "|") != strings.Join(want, "|") {
		t.Fatalf("rows = %q", rows)
	}
}

func TestStatsRefreshedOnIssueAndConfirm(t *testing.T) {
	t.Parallel()
	e := newStatsEnv(t)
	pen := e.issue(e.req(domain.PenaltyBan, time.Hour, e.yard)) // from the chat: waits
	if _, rows := e.stats(); len(rows) != 0 {
		t.Fatalf("waiting ban counted: %v", rows)
	}
	_, err := e.pen.ConfirmBan(ctx, pen.ID, false, e.a)
	e.must(err)
	if _, rows := e.stats(); len(rows) != 1 || !strings.Contains(rows[0], "ban") {
		t.Fatalf("after confirm: %v", rows)
	}
}

func TestStatsRefreshedWhenWorkerFails(t *testing.T) {
	t.Parallel()
	e := newStatsEnv(t)
	w := domain.NewPenaltyWorker(e.r, e.clock.Now, e.pen.Moderators, e.notifier(), discardLog())
	w.OnFailed = e.pen.RefreshStats
	e.mod.errs["restrict "+yardTG] = []error{&domain.ModerationError{Kind: domain.ModRefused, Err: errors.New("admin")}}
	e.issue(e.req(domain.PenaltyMute, time.Hour, e.yard))
	if _, rows := e.stats(); len(rows) != 1 {
		t.Fatalf("before: %v", rows)
	}
	_, err := w.RunOnce(ctx)
	e.must(err)
	if _, rows := e.stats(); len(rows) != 0 {
		t.Fatalf("refused mute still counted: %v", rows)
	}
}

func TestStatsWindowAndCap(t *testing.T) {
	e := newStatsEnv(t)
	e.clock.t = time.Date(2024, 10, 27, 12, 0, 0, 0, time.UTC) // 25 months back
	e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
	for _, m := range []time.Month{9, 10, 11} {
		e.clock.t = time.Date(2026, m, 10, 12, 0, 0, 0, time.UTC)
		e.issue(e.req(domain.PenaltyWarning, 0, e.yard))
		e.issue(e.req(domain.PenaltyMute, time.Hour, e.yard))
	}
	defer domain.SetPenaltyStatsCap(3)()
	e.must(e.pen.RefreshStats(ctx))
	_, rows := e.stats()
	if len(rows) != 2 || !strings.HasPrefix(rows[0], "2026-11") || !strings.HasPrefix(rows[1], "2026-11") {
		t.Fatalf("capped rows = %v", rows)
	}
	domain.SetPenaltyStatsCap(1000)
	e.must(e.pen.RefreshStats(ctx))
	if _, rows := e.stats(); len(rows) != 6 {
		t.Fatalf("window rows = %v", rows)
	}
}

func TestStatsKeepsAdminVisibility(t *testing.T) {
	t.Parallel()
	e := newStatsEnv(t)
	it, _ := e.stats()
	it.Visibility = domain.VisResidents
	e.must(e.r.Data.Update(ctx, &it))
	e.must(e.modules.EnsureAll(ctx))
	if it, _ := e.stats(); it.Visibility != domain.VisResidents {
		t.Fatalf("visibility = %s", it.Visibility)
	}
}

func discardLog() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }
