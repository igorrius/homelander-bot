package domain_test

import (
	"io"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type sinkEnv struct {
	*workerEnv
	sink *domain.PenaltySink
}

func newSinkEnv(t *testing.T) *sinkEnv {
	w := newWorkerEnv(t)
	k := &domain.PenaltySink{S: w.pen, Moderators: map[string]domain.Moderator{"telegram": w.mod}, BotUsername: "test_bot",
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return &sinkEnv{workerEnv: w, sink: k}
}

func (s *sinkEnv) message(id, from, text string) domain.GroupEvent {
	return domain.GroupEvent{Messenger: "telegram", ChatID: yardTG, MessageID: id, FromExternalID: from, FromName: "Person " + from,
		Text: text, Kind: "text", At: s.clock.t}
}

// command is an admin's reply to the target's message 77.
func (s *sinkEnv) command(from, text string) domain.GroupEvent {
	e := s.message("90", from, text)
	r := s.message("77", targetTG, "you are all idiots")
	e.Reply = &r
	return e
}

func (s *sinkEnv) tr(key string) string { return s.pen.I18n.T("en", key, nil, nil) }

func (s *sinkEnv) send(e domain.GroupEvent) { s.sink.OnGroupEvent(ctx, e) }

func (s *sinkEnv) penalties() []domain.Penalty {
	s.t.Helper()
	ps, _, err := s.r.Penalties.List(ctx, domain.PenaltyFilter{})
	s.must(err)
	return ps
}

// toAdmin returns the private texts queued for the admin.
func (s *sinkEnv) toAdmin() []string {
	s.t.Helper()
	items, err := s.r.Outbox.ListByOrigin(ctx, domain.PenaltyAdminOrigin(s.admin.ID))
	s.must(err)
	out := []string{}
	for _, it := range items {
		if it.To.ChatID != adminTG {
			s.t.Errorf("private text went to %q", it.To.ChatID)
		}
		out = append(out, it.Msg.Text)
	}
	return out
}

func TestSinkLogsAndSeesMembers(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.message("5", targetTG, "hi"))
	ids, err := s.r.Penalties.RecentMessages(ctx, s.yard.ID, targetTG, s.clock.t.Add(-time.Hour))
	if err != nil || !slices.Equal(ids, []string{"5"}) {
		t.Errorf("log = %v, %v", ids, err)
	}
	seen, err := s.r.Penalties.SeenMembers(ctx, "telegram", targetTG)
	if err != nil || len(seen) != 1 || seen[0].Name != "Person "+targetTG || seen[0].ChatID != s.yard.ID {
		t.Errorf("seen = %+v, %v", seen, err)
	}
}

func TestSinkOffDoesNothing(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	_, err := s.modules.SetEnabled(ctx, domain.PenaltiesCode, false, s.a)
	s.must(err)
	s.send(s.message("5", targetTG, "hi"))
	s.send(s.command(adminTG, "/mute 1h"))
	if ids, _ := s.r.Penalties.RecentMessages(ctx, s.yard.ID, targetTG, s.clock.t.Add(-time.Hour)); len(ids) != 0 {
		t.Errorf("logged while off: %v", ids)
	}
	if len(s.penalties()) != 0 || len(s.calls()) != 0 {
		t.Errorf("acted while off: %v", s.calls())
	}
}

func TestSinkIgnoresNonAdmin(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command("3000003", "/mute 1h"))
	if got := s.calls(); !slices.Equal(got, []string{"delete[90] " + yardTG}) {
		t.Errorf("calls = %v (only the command goes)", got)
	}
	if len(s.penalties()) != 0 {
		t.Error("a non-admin gave a penalty")
	}
	if items, _ := s.r.Outbox.Due(ctx, s.clock.t.Add(time.Hour), 10); len(items) != 0 {
		t.Errorf("queued %+v", items)
	}
}

func TestSinkAnonymousAdmin(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	e := s.command("", "/mute 1h")
	e.AnonymousAdmin = true
	s.send(e)
	if got := s.calls(); !slices.Equal(got, []string{"delete[90] " + yardTG}) || len(s.penalties()) != 0 {
		t.Errorf("calls = %v", got)
	}
}

func TestSinkMuteByReply(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/mute 24h rude"))
	ps := s.penalties()
	if len(ps) != 1 {
		t.Fatalf("penalties = %+v", ps)
	}
	p := ps[0]
	if p.Kind != domain.PenaltyMute || p.ExternalUserID != targetTG || p.Note != "rude" || p.IssuedVia != domain.ViaTelegram ||
		p.Evidence == nil || p.Evidence.Text != "you are all idiots" || p.Evidence.Kind != "text" || p.SourceMessageID != "77" {
		t.Errorf("penalty = %+v evidence %+v", p, p.Evidence)
	}
	if got := s.calls(); !slices.Equal(got, []string{"delete[90] " + yardTG}) {
		t.Errorf("immediate calls = %v (the command goes at once)", got)
	}
	s.run()
	if got := s.calls(); !slices.Contains(got, "delete[77] "+yardTG) || !slices.Contains(got, "restrict "+yardTG) {
		t.Errorf("worker calls = %v", got)
	}
	if texts := s.toAdmin(); len(texts) != 1 {
		t.Errorf("admin texts = %v", texts)
	}
}

func TestSinkPurgeUsesLog(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.clock.Advance(-3 * time.Hour)
	s.send(s.message("10", targetTG, "old"))
	s.clock.Advance(2 * time.Hour)
	s.send(s.message("11", targetTG, "recent"))
	s.send(s.message("12", "3000003", "someone else"))
	s.clock.Advance(time.Hour)
	s.send(s.message("77", targetTG, "you are all idiots"))
	s.send(s.command(adminTG, "/purge 2"))
	s.run()
	if got := s.calls(); !slices.Contains(got, "delete[11 77] "+yardTG) {
		t.Errorf("calls = %v", got)
	}
}

func TestSinkRefusesChatAdminTarget(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.mod.admins = map[string]bool{targetTG: true}
	s.send(s.command(adminTG, "/mute 1h"))
	if len(s.penalties()) != 0 {
		t.Error("punished a chat admin")
	}
	if texts := s.toAdmin(); len(texts) != 1 || !strings.Contains(texts[0], s.tr("bot.penalty.targetAdmin")) {
		t.Errorf("admin texts = %v", texts)
	}
}

func TestSinkNeedsReply(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.message("90", adminTG, "/mute 1h"))
	if len(s.penalties()) != 0 {
		t.Error("penalty without a reply")
	}
	if texts := s.toAdmin(); len(texts) != 1 || texts[0] != s.tr("bot.penalty.needsReply") {
		t.Errorf("admin texts = %v", texts)
	}
}

func TestSinkBadArguments(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/mute"))
	if texts := s.toAdmin(); len(texts) != 1 || texts[0] != s.tr("bot.penalty.error.command") {
		t.Errorf("admin texts = %v", texts)
	}
}

func TestSinkLift(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/mute 1h"))
	s.send(s.command(adminTG, "/lift"))
	if rows := s.rows(s.penalties()[0].ID); rows[0].State != domain.PenaltyLifted {
		t.Errorf("rows = %+v", rows)
	}
	if es, _, _ := s.r.Audit.List(ctx, domain.AuditFilter{Limit: 1}); es[0].Action != domain.ActPenaltyLifted || es[0].Details["via"] != domain.ViaTelegram {
		t.Errorf("lift audit = %+v", es[0])
	}
}

func TestSinkBasicGroupRefusal(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	e := s.command(adminTG, "/mute 1h")
	e.ChatID = basicTG
	s.send(e)
	if texts := s.toAdmin(); len(texts) != 1 || texts[0] != s.tr("bot.penalty.error.kind_needs_supergroup") {
		t.Errorf("admin texts = %v", texts)
	}
}

func newRulesSinkEnv(t *testing.T) (*sinkEnv, *rulesEnv) {
	s := newSinkEnv(t)
	r := withRules(s.penaltyEnv, s.mod)
	s.w.Pages = r.pg.pages
	return s, r
}

func TestSinkMuteWithRule(t *testing.T) {
	t.Parallel()
	s, r := newRulesSinkEnv(t)
	s.send(s.command(adminTG, "/mute 1h 3.1 rude"))
	ps := s.penalties()
	if len(ps) != 1 || ps[0].RulesPageID == nil || *ps[0].RulesPageID != r.yardRules.ID || ps[0].RulesAnchor != "3.1" || ps[0].Note != "rude" {
		t.Fatalf("penalties = %+v", ps)
	}
}

func TestSinkRuleInTopic(t *testing.T) {
	t.Parallel()
	s, r := newRulesSinkEnv(t)
	s.must(s.chats.TopicSeen(ctx, forum(yardTG), "42", "Parking", true))
	tp, err := s.r.Topics.GetByExternal(ctx, s.yard.ID, "42")
	s.must(err)
	st, err := r.pg.pages.Settings(ctx)
	s.must(err)
	st.RulesOverrides = append(st.RulesOverrides, domain.RulesOverride{ChatID: s.yard.ID, TopicID: &tp.ID, PageID: r.yard2Rules.ID})
	_, err = r.pg.pages.SaveSettings(ctx, st, s.a)
	s.must(err)
	e := s.command(adminTG, "/warn 7.1")
	e.ThreadID = "42"
	s.send(e)
	if ps := s.penalties(); len(ps) != 1 || *ps[0].RulesPageID != r.yard2Rules.ID {
		t.Fatalf("penalties = %+v", ps)
	}
}

func TestSinkRuleUnknown(t *testing.T) {
	t.Parallel()
	s, _ := newRulesSinkEnv(t)
	s.send(s.command(adminTG, "/mute 1h 9.9"))
	if len(s.penalties()) != 0 {
		t.Fatal("a penalty was given with an unknown rule")
	}
	want := s.pen.I18n.T("en", "bot.penalty.error.rule_unknown", map[string]any{"Rule": "9.9"}, nil)
	if texts := s.toAdmin(); len(texts) != 1 || texts[0] != want || !strings.Contains(want, "9.9") {
		t.Errorf("admin texts = %v", texts)
	}
	if got := s.calls(); len(got) != 1 || got[0] != "delete[90] "+yardTG {
		t.Errorf("calls = %v (only the command is deleted)", got)
	}
}

func TestSinkRuleFromOtherChatRefused(t *testing.T) {
	t.Parallel()
	s, _ := newRulesSinkEnv(t)
	s.send(s.command(adminTG, "/warn 7.1")) // 7.1 is in the parking chat's rules only
	if len(s.penalties()) != 0 {
		t.Fatal("cited another chat's rules")
	}
}

func TestSinkNoRulesPage(t *testing.T) {
	t.Parallel()
	s := newSinkEnv(t)
	s.send(s.command(adminTG, "/warn 3.1"))
	if len(s.penalties()) != 0 {
		t.Fatal("a penalty was given without rules")
	}
	if texts := s.toAdmin(); len(texts) != 1 || texts[0] != s.tr("bot.penalty.error.no_rules") {
		t.Errorf("admin texts = %v", texts)
	}
}
