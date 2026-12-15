package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

func TestRequestBot(t *testing.T) {
	r := newReqEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	m := &fakeMessenger{}
	r.svc.I18n, r.svc.Messengers = tr, domain.Messengers{"telegram": m}
	var next string
	r.svc.LoginLink = func(_ context.Context, _ int64, path string) (string, error) {
		next = path
		return "https://example.com/login/link#t=x", nil
	}
	r.link(r.a, "501")
	r.link(r.stranger, "502")

	if !r.svc.InMenuFor(ctx, r.a) || r.svc.InMenuFor(ctx, r.stranger) {
		t.Fatal("/request is for residents and staff filing for others")
	}
	if ok, err := r.svc.OnCommand(ctx, "telegram", "501", "501"); !ok || err != nil {
		t.Fatalf("/request = %v %v", ok, err)
	}
	if next != "/my/requests/new" || len(m.sends) != 1 || len(m.sends[0].Msg.Buttons) != 1 {
		t.Fatalf("link to %q, sent %+v", next, m.sends)
	}

	req := r.file(r.a, domain.NewRequest{})
	if _, err := r.svc.OnButton(ctx, "telegram", "502", "", "req:c:"+itoa(req.ID)); err != nil {
		t.Fatal(err)
	}
	if ok, _ := r.svc.OnText(ctx, "telegram", "502", "not mine"); ok {
		t.Fatal("someone who can't comment got a dialog")
	}
	if _, err := r.svc.OnButton(ctx, "telegram", "501", "", "req:c:"+itoa(req.ID)); err != nil {
		t.Fatal(err)
	}
	if ok, err := r.svc.OnText(ctx, "telegram", "501", "Буду вдома з 18:00"); !ok || err != nil {
		t.Fatalf("comment = %v %v", ok, err)
	}
	v := r.view(r.dispatcher, req.ID)
	last := v.Entries[len(v.Entries)-1]
	if last.Text != "Буду вдома з 18:00" || !last.Public {
		t.Fatalf("last entry = %+v", last)
	}
	if !strings.Contains(m.sends[len(m.sends)-1].Msg.Text, "додано") {
		t.Fatalf("answer = %q", m.sends[len(m.sends)-1].Msg.Text)
	}
	if ok, _ := r.svc.OnText(ctx, "telegram", "501", "again"); ok {
		t.Fatal("the dialog outlived its comment")
	}
}

// takers returns, per user id, whether their message about a new request carries "Take it".
func (r *reqEnv) takers() map[int64]bool {
	r.t.Helper()
	rows, err := r.db.Query(`SELECT coalesce(user_id, 0), instr(payload, 'req:t:') > 0 FROM outbox ORDER BY id`)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]bool{}
	for rows.Next() {
		var id int64
		var take bool
		if err := rows.Scan(&id, &take); err != nil {
			r.t.Fatal(err)
		}
		out[id] = take
	}
	return out
}

func TestRequestTeamTakes(t *testing.T) {
	r := newReqEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	r.svc.I18n = tr
	r.svc.Notifier = &domain.Notifier{R: r.r, Now: r.clock.Now, I18n: tr}
	second := r.get(r.mkUser("+380500000013", holding("plumbers"), func(u *domain.User) { u.FirstName = "Петро" }).ID)
	for i, u := range []domain.User{r.dispatcher, r.plumber, second, r.stranger} {
		r.link(u, itoa(int64(600+i)))
	}

	// A team-only category: its team hears of a new request with "Take it", the dispatchers don't.
	cat := r.cat
	cat.Distribution = domain.RequestDistTeam
	if _, err := r.svc.SaveCategory(ctx, cat, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	req := r.file(r.a, domain.NewRequest{})
	got := r.takers()
	if !got[r.plumber.ID] || !got[second.ID] || len(got) != 2 {
		t.Fatalf("told = %v", got)
	}
	if !r.view(r.plumber, req.ID).CanTake || r.view(r.dispatcher, req.ID).CanTake {
		t.Fatal("CanTake is for the team only")
	}
	// Someone not on the team can't take it; the first of the team gets it, the second hears who did.
	if _, err := r.svc.Take(ctx, r.stranger, req.ID, actor(r.stranger)); err == nil {
		t.Fatal("a stranger took the request")
	}
	rep, err := r.svc.OnButton(ctx, "telegram", "602", "", "req:t:"+itoa(req.ID))
	if err != nil || !strings.Contains(rep.Text, "Петро") || rep.Keep {
		t.Fatalf("take = %+v, %v", rep, err)
	}
	v := r.view(r.dispatcher, req.ID)
	if v.State != "accepted" || len(v.Assignees) != 1 || v.Assignees[0] != second.ID {
		t.Fatalf("after take: %s %v", v.State, v.Assignees)
	}
	if _, err := r.svc.Take(ctx, r.plumber, req.ID, actor(r.plumber)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second take = %v", err)
	}
	rep, _ = r.svc.OnButton(ctx, "telegram", "601", "", "req:t:"+itoa(req.ID))
	if !strings.Contains(rep.Text, "Петро") || rep.Toast == "" {
		t.Fatalf("late press = %+v", rep)
	}
	// The dispatcher still reassigns.
	if _, err := r.svc.Assign(ctx, r.dispatcher, req.ID, []int64{r.plumber.ID}, actor(r.dispatcher)); err != nil {
		t.Fatal(err)
	}

	// A dispatcher's category: no one may take, only the dispatchers hear.
	cat.Distribution = domain.RequestDistDispatcher
	if _, err := r.svc.SaveCategory(ctx, cat, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.db.Exec(`DELETE FROM outbox`); err != nil {
		t.Fatal(err)
	}
	req = r.file(r.a, domain.NewRequest{})
	if got := r.takers(); len(got) != 1 || got[r.dispatcher.ID] {
		t.Fatalf("dispatcher's category told %v", got)
	}
	if _, err := r.svc.Take(ctx, r.plumber, req.ID, actor(r.plumber)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("take in a dispatcher's category = %v", err)
	}
	// Both: the dispatchers and the team hear; a team needs roles.
	cat.Distribution, cat.TeamRoleIDs = domain.RequestDistBoth, nil
	if _, err := r.svc.SaveCategory(ctx, cat, domain.Actor{}); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("a taking team without roles = %v", err)
	}
}

// outboxTo returns the texts queued for a person, oldest first.
func (r *reqEnv) outboxTo(u domain.User) []string {
	r.t.Helper()
	rows, err := r.db.Query(`SELECT payload FROM outbox WHERE user_id = ? ORDER BY id`, u.ID)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := []string{}
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

func TestRequestDuplicates(t *testing.T) {
	r := newReqEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	r.svc.I18n = tr
	r.svc.Notifier = &domain.Notifier{R: r.r, Now: r.clock.Now, I18n: tr}
	r.link(r.a, "701")
	r.link(r.b, "702")
	// b reports the lift for the house; a reports the same from their flat (a private request).
	main := r.file(r.b, domain.NewRequest{Title: "Lift stopped", Scope: domain.RequestScopeHouse, HouseID: r.house.ID})
	dup := r.file(r.a, domain.NewRequest{Title: "Lift is dead"})
	private := r.file(r.b, domain.NewRequest{Title: "Lift again", Scope: domain.RequestScopePremise, PremiseID: r.apt(r.house, 2)})

	// Only a dispatcher merges; not into itself, not into a number that doesn't exist.
	if _, err := r.svc.Merge(ctx, r.plumber, dup.ID, main.Number, actor(r.plumber)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("plumber merges = %v", err)
	}
	for _, n := range []int64{dup.Number, 999} {
		if _, err := r.svc.Merge(ctx, r.dispatcher, dup.ID, n, actor(r.dispatcher)); !errors.As(err, new(*domain.ValidationError)) {
			t.Fatalf("merge into %d = %v", n, err)
		}
	}
	if !r.view(r.dispatcher, dup.ID).CanMerge {
		t.Fatal("dispatcher can't merge")
	}
	got, err := r.svc.Merge(ctx, r.dispatcher, dup.ID, main.Number, actor(r.dispatcher))
	if err != nil || got.State != domain.MergedState || got.ClosedAt == nil || got.DuplicateOf == nil || *got.DuplicateOf != main.ID {
		t.Fatalf("merged = %+v, %v", got, err)
	}
	if out := r.outboxTo(r.a); len(out) == 0 || !strings.Contains(out[len(out)-1], "№"+itoa(main.Number)) {
		t.Fatalf("a was not told of the merge: %v", out)
	}
	// A request merged into a duplicate goes to the main one.
	if _, err := r.svc.Merge(ctx, r.dispatcher, private.ID, dup.Number, actor(r.dispatcher)); err != nil {
		t.Fatal(err)
	}
	if v := r.view(r.dispatcher, private.ID); v.Main == nil || v.Main.ID != main.ID {
		t.Fatalf("private's main = %+v", v.Main)
	}
	// A duplicate takes no steps of its own; it is merged once.
	if _, err := r.svc.Move(ctx, r.dispatcher, dup.ID, "in_work", "x", true, actor(r.dispatcher)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("move a duplicate = %v", err)
	}
	if _, err := r.svc.Merge(ctx, r.dispatcher, dup.ID, main.Number, actor(r.dispatcher)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("merge twice = %v", err)
	}

	// The board shows the main request with its count; the team sees the list on it.
	board, _, err := r.svc.List(ctx, r.dispatcher, domain.RequestQuery{}, false)
	if err != nil || len(board) != 1 || board[0].ID != main.ID || board[0].Duplicates != 2 {
		t.Fatalf("board = %+v, %v", board, err)
	}
	if v := r.view(r.dispatcher, main.ID); len(v.DuplicateList) != 2 || v.DuplicateList[0].ID != dup.ID {
		t.Fatalf("duplicate list = %+v", v.DuplicateList)
	}
	// a sees the house's main request (a neighbour); its number and title are on a's duplicate.
	if v := r.view(r.a, dup.ID); v.Main == nil || !v.MainVisible || v.Main.Title != "Lift stopped" || v.CanMerge || v.CanUnmerge {
		t.Fatalf("a's view of the duplicate = %+v", v.Main)
	}

	// Closing the main request tells the duplicates' people, on their own requests.
	before := len(r.outboxTo(r.a))
	if _, err := r.svc.Move(ctx, r.dispatcher, main.ID, "closed", "Lift repaired", true, actor(r.dispatcher)); err != nil {
		t.Fatal(err)
	}
	out := r.outboxTo(r.a)
	if len(out) != before+1 || !strings.Contains(out[len(out)-1], "№"+itoa(dup.Number)) {
		t.Fatalf("a after the main closed: %v", out[before:])
	}

	// Undo: the duplicate opens again in the state it had.
	back, err := r.svc.Unmerge(ctx, r.dispatcher, dup.ID, actor(r.dispatcher))
	if err != nil || back.State != "new" || back.ClosedAt != nil || back.DuplicateOf != nil {
		t.Fatalf("unmerged = %+v, %v", back, err)
	}
	// A main about someone else's flat stays closed to the duplicate's author: only its number shows.
	flat := r.file(r.b, domain.NewRequest{Title: "Smell of gas", Scope: domain.RequestScopePremise, PremiseID: r.apt(r.house, 2)})
	if _, err := r.svc.Merge(ctx, r.dispatcher, back.ID, flat.Number, actor(r.dispatcher)); err != nil {
		t.Fatal(err)
	}
	if v := r.view(r.a, dup.ID); v.Main == nil || v.MainVisible || v.Main.Title != "" || v.Main.ID != 0 || v.Main.Number != flat.Number {
		t.Fatalf("a's view of a private main = %+v %v", v.Main, v.MainVisible)
	}
	// The search for a main request folds case in any script and matches every word.
	r.file(r.b, domain.NewRequest{Title: "Ліфт у секції 3 стоїть", Scope: domain.RequestScopeHouse, HouseID: r.house.ID})
	found, _, err := r.svc.List(ctx, r.dispatcher, domain.RequestQuery{Q: "ЛІФТ стоїть"}, false)
	if err != nil || len(found) != 1 || found[0].Title != "Ліфт у секції 3 стоїть" {
		t.Fatalf("search = %+v, %v", found, err)
	}
	if r.auditCount(domain.ActRequestMerged) != 3 || r.auditCount(domain.ActRequestUnmerged) != 1 {
		t.Fatalf("audit merged %d unmerged %d", r.auditCount(domain.ActRequestMerged), r.auditCount(domain.ActRequestUnmerged))
	}
}
