package domain_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

// mkPoll stores an open or closed person poll directly and returns its id.
func (e *env) mkPoll(state string) int64 {
	e.t.Helper()
	res, err := e.db.Exec(`INSERT INTO polls (question, count_mode, ends_at, state, created_at, updated_at)
		VALUES ('q', 'person', '2027-01-01T00:00:00Z', ?, '2026-11-27T00:00:00Z', '2026-11-27T00:00:00Z')`, state)
	if err != nil {
		e.t.Fatal(err)
	}
	id, _ := res.LastInsertId()
	return id
}

func (e *env) ballot(poll int64, unit string, mask int) {
	e.t.Helper()
	if _, err := e.db.Exec(`INSERT INTO poll_ballots (poll_id, unit, mask, via, version, cast_at) VALUES (?, ?, ?, 'bot', 1, '2026-11-27T00:00:00Z')`,
		poll, unit, mask); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) ballots(poll int64) map[string]int {
	out := map[string]int{}
	rows, err := e.db.Query(`SELECT unit, mask FROM poll_ballots WHERE poll_id = ?`, poll)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var u string
		var m int
		_ = rows.Scan(&u, &m)
		out[u] = m
	}
	return out
}

func TestMergeAccounts(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	var events []coreEvent
	p.users.Events = func(_ context.Context, topic string, payload map[string]any) {
		events = append(events, coreEvent{topic, payload})
	}
	prim := p.mkResident("+380500000201", p.apt(p.house, 3))
	dup := p.mkResident("+380500000202", p.apt(p.house, 3))
	dup = p.withResidency(dup, p.apt(p.house, 5))
	p.link(prim, "1001")
	p.link(dup, "1002")
	p.session(dup)
	o, err := p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(p.house, 5),
		NewOwner: &domain.OwnerInput{Name: ptrOf("F L"), UserID: &dup.ID}, Share: &domain.Share{Num: 1, Den: 1}, ValidFrom: ptrOf("2020-01-01")}, p.a)
	p.must(err)
	if err := p.r.PersonNotes.Set(ctx, domain.PersonNote{UserID: dup.ID, Body: "second phone", UpdatedAt: p.clock.Now()}, "second phone"); err != nil {
		t.Fatal(err)
	}
	open, closed := p.mkPoll("open"), p.mkPoll("closed")
	both, onlyDup := p.mkPoll("open"), p.mkPoll("open")
	uP, uD := "u"+itoa(prim.ID), "u"+itoa(dup.ID)
	p.ballot(open, uD, 1)
	p.ballot(closed, uP, 1)
	p.ballot(closed, uD, 2)
	p.ballot(both, uP, 1)
	p.ballot(both, uD, 2)
	_ = onlyDup

	var v *domain.ValidationError
	if _, err := p.users.Merge(ctx, dup.ID, dup.ID, p.a); !errors.As(err, &v) || v.Fields["into"] != "same" {
		t.Errorf("into itself = %v", err)
	}

	// The preview tells what would happen and changes nothing.
	pre, err := p.users.MergePreview(ctx, dup.ID, prim.ID, p.a)
	p.must(err)
	if pre.Moves.Residencies != 1 || pre.Moves.ResidenciesKept != 1 || pre.Moves.Owners != 1 || pre.Moves.Ballots != 1 ||
		pre.Moves.BallotsDropped != 1 || pre.Channels["telegram"] != domain.MergeChannelUnlinked || !pre.Note ||
		pre.From.Phone != "+380500000202" || pre.Into.ID != prim.ID {
		t.Errorf("preview = %+v", pre)
	}
	if got := p.get(dup.ID); got.MergedInto != nil || got.Status != domain.StatusActive || !got.HasResidency {
		t.Errorf("preview changed the duplicate: %+v", got)
	}
	if len(events) != 0 || p.auditCount(domain.ActUserMerged) != 0 {
		t.Errorf("preview told: %v, audit %d", events, p.auditCount(domain.ActUserMerged))
	}

	rep, err := p.users.Merge(ctx, dup.ID, prim.ID, p.a)
	p.must(err)
	if rep.Moves != pre.Moves {
		t.Errorf("merge %+v != preview %+v", rep.Moves, pre.Moves)
	}
	got := p.get(dup.ID)
	if got.MergedInto == nil || *got.MergedInto != prim.ID || got.MergedAt == nil || got.Status != domain.StatusDisabled ||
		got.Phone != domain.ErasedPhone(dup.ID) || got.HasResidency || got.FirstName != "F" {
		t.Errorf("duplicate = %+v", got)
	}
	if p.sessions(dup) != 0 {
		t.Error("the duplicate's sessions kept")
	}
	rs, _ := p.r.Residencies.ListByUser(ctx, prim.ID)
	if len(rs) != 2 {
		t.Errorf("primary residencies = %+v", rs)
	}
	if c, _ := p.r.Channels.ListByUser(ctx, dup.ID); len(c) != 0 {
		t.Errorf("duplicate channels = %+v", c)
	}
	if c, _ := p.r.Channels.ListByUser(ctx, prim.ID); len(c) != 1 || c[0].ExternalID != "1001" {
		t.Errorf("primary channels = %+v", c)
	}
	rec, _ := p.r.Property.Ownership(ctx, o.ID)
	if owner, _ := p.r.Property.Owner(ctx, rec.OwnerID); owner.UserID == nil || *owner.UserID != prim.ID {
		t.Errorf("owner card = %+v", owner)
	}
	if n, err := p.r.PersonNotes.Get(ctx, prim.ID); err != nil || n.Body != "second phone" {
		t.Errorf("note = %+v, %v", n, err)
	}
	if b := p.ballots(open); b[uP] != 1 || len(b) != 1 {
		t.Errorf("open poll ballots = %v", b)
	}
	if b := p.ballots(both); b[uP] != 1 || len(b) != 1 {
		t.Errorf("second ballot kept: %v", b)
	}
	if b := p.ballots(closed); len(b) != 2 {
		t.Errorf("closed poll changed: %v", b)
	}
	if p.auditCount(domain.ActUserMerged) != 2 {
		t.Errorf("audit = %d", p.auditCount(domain.ActUserMerged))
	}
	if len(events) != 1 || events[0].topic != domain.UserMergedTopic || events[0].payload["from"] != dup.ID || events[0].payload["into"] != prim.ID {
		t.Errorf("events = %+v (no user.deactivated expected)", events)
	}

	// A merged account stays closed, and is gone for merging: neither side again.
	if err := p.users.Enable(ctx, dup.ID, p.a); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("enable a merged account = %v", err)
	}
	if _, err := p.users.Merge(ctx, dup.ID, prim.ID, p.a); !errors.As(err, &v) || v.Fields["from"] != "closed" {
		t.Errorf("merge again = %v", err)
	}
	other := p.mkUser("+380500000203")
	if _, err := p.users.Merge(ctx, other.ID, dup.ID, p.a); !errors.As(err, &v) || v.Fields["into"] != "closed" {
		t.Errorf("merge into a merged one = %v", err)
	}
}

func TestMergeMovesTelegramToPrimaryWithout(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	prim := p.mkUser("+380500000201")
	dup := p.mkUser("+380500000202")
	p.link(dup, "1002")
	rep, err := p.users.Merge(ctx, dup.ID, prim.ID, p.a)
	p.must(err)
	if rep.Channels["telegram"] != domain.MergeChannelMoved {
		t.Errorf("channels = %v", rep.Channels)
	}
	if c, _ := p.r.Channels.ListByUser(ctx, prim.ID); len(c) != 1 || c[0].ExternalID != "1002" {
		t.Errorf("primary channels = %+v", c)
	}
	// The duplicate's phone is free: the person can be found by it no more, someone may register with it.
	if _, err := p.r.Users.GetByPhone(ctx, "+380500000202"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("phone still taken: %v", err)
	}
}

func TestMergeRefusals(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	prim := p.mkUser("+380500000201")
	var v *domain.ValidationError
	// Administrator is never given by a merge.
	adm2 := p.mkUser("+380500000202", admin)
	if _, err := p.users.Merge(ctx, adm2.ID, prim.ID, p.a); !errors.As(err, &v) || v.Fields["from"] != "administrator" {
		t.Errorf("admin duplicate = %v", err)
	}
	// The first admin is never merged away.
	first := p.mkUser("+380500000203", func(u *domain.User) { u.Source = domain.SourceBootstrap })
	if _, err := p.users.Merge(ctx, first.ID, prim.ID, p.a); !errors.Is(err, domain.ErrFirstAdmin) {
		t.Errorf("first admin = %v", err)
	}
	// Two signing identities are two taxpayers.
	dup := p.mkUser("+380500000204")
	for i, id := range []int64{prim.ID, dup.ID} {
		if err := p.r.Signatures.SetIdentity(ctx, domain.SignIdentity{UserID: id, TaxHash: "h" + itoa(int64(i)), CertName: "x",
			ConfirmedAt: p.clock.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := p.users.Merge(ctx, dup.ID, prim.ID, p.a); !errors.As(err, &v) || v.Fields["from"] != "two_signers" {
		t.Errorf("two signers = %v", err)
	}
	if _, err := p.users.Merge(ctx, dup.ID, 99999, p.a); !errors.As(err, &v) || v.Fields["into"] != "not_found" {
		t.Errorf("unknown primary = %v", err)
	}
}

// An agent proposes a merge by phones; the check (in the proposal's transaction) changes nothing and tells no module;
// the agent's summary names only masked phones; applying merges.
func TestMergeProposal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	var events []coreEvent
	e.users.Events = func(_ context.Context, topic string, payload map[string]any) {
		events = append(events, coreEvent{topic, payload})
	}
	e.users.Secret = []byte("test-secret")
	en := func(context.Context) string { return "en" }
	svc := &domain.ProposalService{R: e.r, Now: e.clock.Now, Kinds: domain.PersonProposalKinds(e.users, tr), I18n: tr,
		DefaultLocale: en, PublicURL: "https://home.example"}
	boss := e.mkUser("+380500001001", admin, func(u *domain.User) { u.IsMCP = true })
	agent := domain.Actor{UserID: &boss.ID, Via: domain.ViaMCP, Client: "agent"}
	prim := e.mkResident("+380500000201", e.apt(e.house, 3))
	dup := e.mkResident("+380500000202", e.apt(e.house, 4))

	target, err := e.users.MergeTarget("+380500000202", "+380500000201")
	if err != nil {
		t.Fatal(err)
	}
	pr, err := svc.Propose(ctx, domain.ProposalPersonMerge, target,
		domain.PersonMergePayload{FromPhone: "0500000202", IntoPhone: "+380500000201"}, "", agent)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(pr.Summary, "+380500000202") || strings.Contains(pr.Summary, "+380500000201") {
		t.Errorf("summary shows a phone: %q", pr.Summary)
	}
	if got := e.get(dup.ID); got.MergedInto != nil || !got.HasResidency || len(events) != 0 {
		t.Fatalf("the check merged: %+v, events %v", got, events)
	}
	var prev domain.PersonMergePreview
	if err := json.Unmarshal(pr.Preview, &prev); err != nil || prev.Report == nil || prev.Report.Moves.Residencies != 1 {
		t.Fatalf("preview = %s, %v", pr.Preview, err)
	}
	if _, err := svc.Apply(ctx, pr.ID, domain.PreviewHash(pr.Preview), actor(boss)); err != nil {
		t.Fatal(err)
	}
	if got := e.get(dup.ID); got.MergedInto == nil || *got.MergedInto != prim.ID {
		t.Errorf("not merged: %+v", got)
	}
	if len(events) != 1 || events[0].topic != domain.UserMergedTopic {
		t.Errorf("events = %v", events)
	}
}
