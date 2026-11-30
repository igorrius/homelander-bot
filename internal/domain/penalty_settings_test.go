package domain_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestPenaltySettingsDefaults(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	st, err := p.pen.Settings(ctx)
	p.must(err)
	if !st.NotifyPerson || !slices.Equal(st.QuickDurations, []string{"1h", "1d", "7d"}) {
		t.Fatalf("defaults = %+v", st)
	}
	saved, err := p.pen.SaveSettings(ctx, domain.PenaltySettings{NotifyPerson: false, QuickDurations: []string{"30m", "2d"}}, p.a)
	p.must(err)
	st, err = p.pen.Settings(ctx)
	p.must(err)
	if st.NotifyPerson || !slices.Equal(st.QuickDurations, []string{"30m", "2d"}) || !slices.Equal(saved.QuickDurations, st.QuickDurations) {
		t.Fatalf("saved = %+v", st)
	}
}

func TestPenaltySettingsValidate(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	for _, q := range [][]string{{}, {"1h", "2h", "3h", "4h", "5h", "6h", "7h"}, {"forever"}, {"3m"}, {"abc"}} {
		_, err := p.pen.SaveSettings(ctx, domain.PenaltySettings{NotifyPerson: true, QuickDurations: q}, p.a)
		fieldErr(t, err, "quickDurations", "invalid")
	}
}

func TestNotifyOffQueuesNoNotice(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	_, err := p.pen.SaveSettings(ctx, domain.PenaltySettings{NotifyPerson: false, QuickDurations: []string{"1h"}}, p.a)
	p.must(err)
	pen := p.issue(p.req(domain.PenaltyMute, time.Hour, p.yard))
	if ops := p.ops(p.rows(pen.ID)[0]); slices.Contains(ops, domain.OpNotify) {
		t.Errorf("ops = %v", ops)
	}
}

func TestNoticeHasRule(t *testing.T) {
	t.Parallel()
	s, r := newRulesSinkEnv(t)
	s.send(s.command(adminTG, "/mute 1h 3.1"))
	p := s.penalties()[0]
	s.run()
	items := noticeItems(s, p)
	if len(items) != 1 {
		t.Fatalf("notice = %+v", items)
	}
	text := items[0].Msg.Text
	for _, want := range []string{"3.1", "No insults", "https://home.example/p/rules?v=1#3.1"} {
		if !strings.Contains(text, want) {
			t.Errorf("notice %q lacks %q", text, want)
		}
	}
	_ = r
}

func TestNoticeRuleHeadingNotRepeated(t *testing.T) {
	t.Parallel()
	s, _ := newRulesSinkEnv(t)
	s.send(s.command(adminTG, "/warn 3"))
	s.run()
	text := noticeItems(s, s.penalties()[0])[0].Msg.Text
	if strings.Count(text, "3.") > 1 || !strings.Contains(text, "Respect") {
		t.Errorf("notice = %q (the heading's own number once)", text)
	}
}

func TestNoticeRuleAdminsOnlyNoLink(t *testing.T) {
	t.Parallel()
	s, r := newRulesSinkEnv(t)
	vis := domain.VisAdmins
	_, err := r.pg.pages.UpdatePage(ctx, r.yardRules.ID, nil, &vis, s.a)
	s.must(err)
	s.send(s.command(adminTG, "/mute 1h 3.1"))
	s.run()
	text := noticeItems(s, s.penalties()[0])[0].Msg.Text
	if !strings.Contains(text, "No insults") || strings.Contains(text, "https://") {
		t.Errorf("notice = %q (text, no link)", text)
	}
}

func TestConfirmationHasRule(t *testing.T) {
	t.Parallel()
	s, _ := newRulesSinkEnv(t)
	s.send(s.command(adminTG, "/mute 1h 3.1"))
	texts := s.toAdmin()
	if len(texts) != 1 || !strings.Contains(texts[0], "3.1") || !strings.Contains(texts[0], "https://home.example/p/rules?v=1#3.1") ||
		strings.Contains(texts[0], "No insults") {
		t.Errorf("confirmation = %v", texts)
	}
}

func TestPenaltySettingsLowerCase(t *testing.T) {
	t.Parallel()
	p := newPenaltyEnv(t)
	st, err := p.pen.SaveSettings(ctx, domain.PenaltySettings{NotifyPerson: true, QuickDurations: []string{" 1D", "2H "}}, p.a)
	p.must(err)
	if !slices.Equal(st.QuickDurations, []string{"1d", "2h"}) {
		t.Errorf("saved = %v", st.QuickDurations)
	}
}
