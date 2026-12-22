package httpapi_test

import (
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestCommunityLife(t *testing.T) {
	e, tok := adminEnv(t)
	const path = "/api/v1/admin/community/life"
	v := e.do("GET", path, nil, tok, "").json()
	if v["chats"] != nil || v["vehicles"] != nil || v["requests"] != nil {
		t.Fatalf("nothing happened yet = %v", v)
	}

	// Two apartments: one filled today, one 10 days ago.
	today := e.now
	if err := e.r.Residencies.Create(ctx, &domain.Residency{UserID: e.mkUser("+380501110001").ID, PremiseID: e.apt(e.house, 1),
		StatusID: e.owner.ID, CreatedAt: today}); err != nil {
		t.Fatal(err)
	}
	old := e.mkUser("+380501110002", func(u *domain.User) { u.FirstName = "Olena" })
	if err := e.r.Residencies.Create(ctx, &domain.Residency{UserID: old.ID, PremiseID: e.apt(e.house, 2), StatusID: e.owner.ID,
		CreatedAt: today.AddDate(0, 0, -10)}); err != nil {
		t.Fatal(err)
	}

	// The chats: a forum with a topic and a chat the bot was not accepted in.
	yard := domain.Chat{Messenger: "telegram", ExternalID: "-100", Kind: "supergroup", Title: "Yard", IsForum: true, State: domain.ChatAccepted, BotStatus: "administrator"}
	other := domain.Chat{Messenger: "telegram", ExternalID: "-200", Kind: "group", Title: "New", State: domain.ChatNew, BotStatus: "member"}
	for _, c := range []*domain.Chat{&yard, &other} {
		if err := e.r.Chats.Create(ctx, c); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.r.Topics.Create(ctx, &domain.Topic{ChatID: yard.ID, ExternalID: "7", Title: "Parking", FirstSeenAt: today, LastSeenAt: today}); err != nil {
		t.Fatal(err)
	}
	if err := e.r.Channels.Create(ctx, &domain.Channel{UserID: old.ID, Type: "telegram", ExternalID: "11", ChatID: "11", LinkedAt: today}); err != nil {
		t.Fatal(err)
	}
	sink := &domain.ChatActivitySink{R: e.r, Location: time.UTC, Log: slog.New(slog.DiscardHandler)}
	say := func(chat, thread, from, text, kind string, daysAgo int, bot bool) {
		sink.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: chat, ThreadID: thread, FromExternalID: from, Text: text,
			Kind: kind, FromBot: bot, At: today.AddDate(0, 0, -daysAgo)})
	}
	say("-100", "7", "11", "hi", "text", 0, false)
	say("-100", "7", "12", "", "photo", 0, false)
	say("-100", "", "11", "hi", "text", 0, false)
	say("-100", "", "11", "hi", "text", 9, false)
	say("-100", "", "99", "I am a bot", "text", 0, true)
	say("-100", "", "11", "/warn", "text", 0, false)
	say("-100", "", "13", "", "member_joined", 0, false)
	say("-200", "", "11", "not accepted", "text", 0, false)
	say("-300", "", "11", "unknown chat", "text", 0, false)
	for _, m := range []domain.SeenMember{
		{ChatID: yard.ID, ExternalUserID: "11", Name: "Olena", LastSeenAt: today},
		{ChatID: yard.ID, ExternalUserID: "12", Name: "Stranger", Username: "stranger", LastSeenAt: today},
		{ChatID: yard.ID, ExternalUserID: "14", Name: "Quiet", LastSeenAt: today.AddDate(0, 0, -20)},
		{ChatID: yard.ID, ExternalUserID: "15", Name: "Long gone", LastSeenAt: today.AddDate(0, 0, -60)},
		{ChatID: yard.ID, ExternalUserID: "777000", Name: "Telegram", LastSeenAt: today.AddDate(0, 0, -20)},
		{ChatID: other.ID, ExternalUserID: "16", Name: "Elsewhere", LastSeenAt: today},
	} {
		m.Messenger = "telegram"
		if err := e.r.Penalties.SeeMember(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.api.Modules.SetEnabled(ctx, domain.PenaltiesCode, true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	// A car, and a request nobody took.
	if _, err := e.api.Modules.SetEnabled(ctx, domain.VehiclesCode, true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if err := e.r.Vehicles.Create(ctx, &domain.Vehicle{UserID: old.ID, PlateNorm: "AA1234BB", CreatedAt: today, UpdatedAt: today}); err != nil {
		t.Fatal(err)
	}

	res := e.do("GET", path, nil, tok, "")
	v = res.json()
	obj := func(k string) map[string]any { m, _ := v[k].(map[string]any); return m }
	last := func(m map[string]any, back int) float64 {
		l := m["days"].([]any)
		return l[len(l)-1-back].(map[string]any)["n"].(float64)
	}
	reg := obj("registration")
	if reg == nil || reg["covered"] != float64(2) || reg["week"] != float64(1) || len(reg["days"].([]any)) != 30 ||
		last(reg, 0) != 2 || last(reg, 1) != 1 || last(reg, 11) != 0 {
		t.Errorf("registration = %v", reg)
	}
	ch := obj("chats")
	if ch == nil || ch["week"] != float64(3) || len(ch["days"].([]any)) != 10 || last(ch, 0) != 3 || last(ch, 1) != 0 || last(ch, 9) != 1 ||
		ch["writers"] != float64(2) || ch["unregistered"] != float64(2) {
		t.Errorf("chats = %v", ch)
	}
	if top := ch["topics"].([]any); len(top) != 2 || top[0].(map[string]any)["name"] != "Parking" || top[0].(map[string]any)["n"] != float64(2) ||
		top[1].(map[string]any)["name"] != "Yard" {
		t.Errorf("topics = %v", top)
	}
	if car := obj("vehicles"); car == nil || car["cars"] != float64(1) || car["owners"] != float64(1) || last(car, 0) != 1 || last(car, 1) != 0 {
		t.Errorf("vehicles = %v", car)
	}
	for _, s := range []string{"Olena", "Stranger", "AA1234BB", "+380"} {
		if strings.Contains(res.Body.String(), s) {
			t.Errorf("the cards name %q", s)
		}
	}

	// Who they are: people.view, and the username only with people.contacts.
	const who = "/api/v1/admin/community/unregistered"
	list := e.do("GET", who, nil, tok, "").jsonList()
	if len(list) != 2 || list[0].(map[string]any)["name"] != "Stranger" || list[0].(map[string]any)["username"] != "stranger" {
		t.Errorf("unregistered = %v", list)
	}
	_, viewer := e.holder("+380501110003", e.withRole("viewer", domain.PermPeopleView))
	if list := e.do("GET", who, nil, viewer, "").jsonList(); len(list) != 2 || list[0].(map[string]any)["username"] != nil {
		t.Errorf("without contacts = %v", list)
	}
	// A card needs the permission of its page.
	v = e.do("GET", path, nil, viewer, "").json()
	if v["registration"] != nil || v["vehicles"] != nil || v["chats"] == nil {
		t.Errorf("viewer = %v", v)
	}
	if r := e.do("GET", path, nil, e.login(old), ""); r.Code != 403 {
		t.Errorf("resident = %d", r.Code)
	}

	// Without the penalties module there is no list of who writes.
	if _, err := e.api.Modules.SetEnabled(ctx, domain.PenaltiesCode, false, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	v = e.do("GET", path, nil, tok, "").json()
	if ch := obj("chats"); ch["writers"] != nil || ch["unregistered"] != nil || ch["week"] != float64(3) {
		t.Errorf("penalties off = %v", ch)
	}
	if r := e.do("GET", who, nil, tok, ""); r.Code != 404 {
		t.Errorf("list with penalties off = %d", r.Code)
	}
}

func TestCommunityLifeRequests(t *testing.T) {
	e, tok := adminEnv(t)
	reqs := &domain.RequestService{R: e.r, Now: e.api.Projects.Now, Modules: e.api.Modules, Region: "UA"}
	e.api.Modules.Defs = append(e.api.Modules.Defs, reqs.Def())
	e.api.Life.Requests = reqs
	if err := e.api.Modules.EnsureAll(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.api.Modules.SetEnabled(ctx, domain.RequestsCode, true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	life := func() map[string]any {
		m, _ := e.do("GET", "/api/v1/admin/community/life", nil, tok, "").json()["requests"].(map[string]any)
		return m
	}
	if m := life(); m != nil {
		t.Fatalf("no requests yet = %v", m)
	}
	urg := domain.RequestUrgency{Name: "Normal", Color: "gray"}
	if err := e.r.Requests.SaveUrgency(ctx, &urg); err != nil {
		t.Fatal(err)
	}
	cat := domain.RequestCategory{Name: "Light", Process: "basic", DefaultUrgencyID: &urg.ID, Distribution: "dispatcher"}
	if err := e.r.Requests.SaveCategory(ctx, &cat); err != nil {
		t.Fatal(err)
	}
	closed := e.now.AddDate(0, 0, -8)
	for _, q := range []domain.Request{{CreatedAt: e.now}, {CreatedAt: e.now.AddDate(0, 0, -10), ClosedAt: &closed}} {
		q.Title, q.CategoryID, q.UrgencyID, q.Scope, q.Source, q.Process, q.State, q.UpdatedAt = "Lamp", cat.ID, urg.ID,
			"community", "panel", "basic", "new", e.now
		if err := e.r.Requests.Create(ctx, &q); err != nil {
			t.Fatal(err)
		}
		if q.ClosedAt != nil {
			if err := e.r.Requests.Update(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
	}
	m := life()
	if m == nil || m["open"] != float64(1) || m["unassigned"] != float64(1) || m["medianCloseHours"] != float64(48) {
		t.Fatalf("requests = %v", m)
	}
	w := m["weeks"].([]any)
	if len(w) != 6 || w[5].(map[string]any)["n"] != float64(1) || w[4].(map[string]any)["n"] != float64(1) || w[3].(map[string]any)["n"] != float64(0) {
		t.Errorf("weeks = %v", w)
	}
}
