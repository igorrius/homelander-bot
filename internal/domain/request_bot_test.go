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
