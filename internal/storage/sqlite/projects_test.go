package sqlite_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

func TestProjectsRoundTrip(t *testing.T) {
	c := newCatalog(t)
	r := sqlite.Projects{DB: c.premises.DB}
	h := c.house(t, "A", 1, 3)
	e := c.entrance(t, h.ID, 1, "")
	poll := mkPoll(t, sqlite.Polls{DB: c.premises.DB}, domain.PollOpen, t0.Add(time.Hour))
	u := mkUser(t, c.users, "+380500000101", "Lead", "One")
	label := domain.Label{Name: "residents", CreatedAt: t0, UpdatedAt: t0}
	if err := (sqlite.Labels{DB: c.premises.DB}).Create(ctx, &label); err != nil {
		t.Fatal(err)
	}
	at := t0.Add(time.Minute)
	p := domain.Project{Title: "Cameras", Summary: "Two cameras", Description: "Line 1\nLine 2", Status: domain.ProjectPreparation,
		Scope: domain.ScopeHouses, HouseIDs: []int64{h.ID}, EntranceIDs: []int64{e.ID}, PremiseTypes: []domain.PremiseType{domain.PremiseApartment},
		PlannedStart: "2026-12-01", PlannedEnd: "2027-01-31",
		PayWays:    []domain.PayWay{{Kind: domain.PayJar, URL: "https://example.com/jar"}, {Kind: domain.PayAccount, Recipient: "R", IBAN: "UA00", Purpose: "P"}},
		ShowOnSite: true, ShowExpenses: true, SitePage: "/cameras", PollIDs: []int64{poll.ID}, LabelIDs: []int64{label.ID}, PublishedAt: &at,
		CollectionOn: true, ExpensesOn: true, Progress: new(40),
		CreatedBy: &u.ID, UpdatedBy: &u.ID, CreatedAt: t0, UpdatedAt: t0}
	if err := r.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	got, err := r.Get(ctx, p.ID)
	if err != nil || !reflect.DeepEqual(got, p) {
		t.Fatalf("Get = %+v, %v\nwant %+v", got, err, p)
	}
	p.Scope, p.HouseIDs, p.PollIDs, p.LabelIDs, p.PublishedAt, p.ActualEnd = domain.ScopeCommunity, []int64{}, []int64{}, []int64{}, nil, "2027-02-01"
	p.CollectionOn, p.Progress = false, nil
	if err := r.Update(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if got, _ = r.Get(ctx, p.ID); !reflect.DeepEqual(got, p) {
		t.Fatalf("after Update = %+v\nwant %+v", got, p)
	}

	// Stages: one hidden, one open collection.
	mk := func(pos int, hidden, open bool, title string) (domain.ProjectStage, error) {
		s := domain.ProjectStage{ProjectID: p.ID, Position: pos, Hidden: hidden, Title: title, Status: domain.ProjectIdea,
			CollectionOpen: open, CreatedAt: t0, UpdatedAt: t0}
		return s, r.CreateStage(ctx, &s)
	}
	hidden, err := mk(0, true, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mk(1, true, false, ""); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second hidden stage: %v", err)
	}
	if _, err := mk(1, false, true, "Two"); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second open collection: %v", err)
	}
	target := int64(250050)
	hidden.Hidden, hidden.Title, hidden.Target, hidden.Suggest = false, "One", &target, domain.SuggestArea
	if err := r.UpdateStage(ctx, &hidden); err != nil {
		t.Fatal(err)
	}
	two, err := mk(1, false, false, "Two")
	if err != nil {
		t.Fatal(err)
	}
	stages, _ := r.Stages(ctx, p.ID)
	if len(stages) != 2 || !reflect.DeepEqual(stages[0], hidden) || stages[1].ID != two.ID {
		t.Fatalf("Stages = %+v", stages)
	}

	// Team.
	other := mkUser(t, c.users, "+380500000102", "Work", "Two")
	team := []domain.TeamMember{{UserID: u.ID, Perms: domain.ProjectPerms{Money: true, Work: true, Manage: true}, AddedBy: &u.ID, AddedAt: t0},
		{UserID: other.ID, Perms: domain.ProjectPerms{Work: true}, AddedAt: t0}}
	if err := r.SetTeam(ctx, p.ID, team); err != nil {
		t.Fatal(err)
	}
	for i := range team {
		team[i].ProjectID = p.ID
	}
	if got, _ := r.Team(ctx, p.ID); !reflect.DeepEqual(got, team) {
		t.Fatalf("Team = %+v", got)
	}
	if mine, _ := r.TeamOf(ctx, other.ID); mine[p.ID] != (domain.ProjectPerms{Work: true}) {
		t.Errorf("TeamOf = %v", mine)
	}
	if err := r.SetTeam(ctx, p.ID, []domain.TeamMember{{UserID: other.ID, AddedAt: t0}}); err == nil {
		t.Error("a member without ticks was stored")
	}
	if err := r.SetTeam(ctx, p.ID, team); err != nil {
		t.Fatal(err)
	}

	// Listing.
	draft := domain.Project{Title: "Barrier", Status: domain.ProjectIdea, Scope: domain.ScopeCommunity, CreatedAt: t0, UpdatedAt: t0}
	if err := r.Create(ctx, &draft); err != nil {
		t.Fatal(err)
	}
	yes := true
	list, total, err := r.List(ctx, domain.ProjectFilter{Published: &yes})
	if err != nil || total != 0 || len(list) != 0 {
		t.Fatalf("published = %v %d %v", list, total, err)
	}
	list, total, _ = r.List(ctx, domain.ProjectFilter{Statuses: []domain.ProjectStatus{domain.ProjectIdea, domain.ProjectPreparation}})
	if total != 2 || list[0].ID != draft.ID || list[1].PollIDs == nil {
		t.Fatalf("by status = %+v %d", list, total)
	}
	if list, _, _ = r.List(ctx, domain.ProjectFilter{IDs: []int64{p.ID}}); len(list) != 1 || list[0].ID != p.ID {
		t.Fatalf("by ids = %+v", list)
	}
	if list, _, _ = r.List(ctx, domain.ProjectFilter{IDs: []int64{}}); len(list) != 0 {
		t.Fatalf("no ids = %+v", list)
	}

	// Delete takes stages and team along.
	if err := r.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if s, _ := r.Stages(ctx, p.ID); len(s) != 0 {
		t.Errorf("stages left: %v", s)
	}
	if m, _ := r.TeamOf(ctx, u.ID); len(m) != 0 {
		t.Errorf("team left: %v", m)
	}
	if _, err := r.Get(ctx, p.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("Get deleted = %v", err)
	}
}

func TestProjectsCountPremises(t *testing.T) {
	c := newCatalog(t)
	r := sqlite.Projects{DB: c.premises.DB}
	a := c.house(t, "A", 1, 4)
	b := c.house(t, "B", 1, 2)
	gone := c.house(t, "Gone", 1, 5)
	gone.Archived = true
	if err := c.houses.Update(ctx, &gone); err != nil {
		t.Fatal(err)
	}
	c.premise(t, a.ID, "Н-1", domain.PremiseNonresidential, nil)
	c.premise(t, a.ID, "П-1", domain.PremiseParking, nil)
	c.premise(t, 0, "К-1", domain.PremiseNonresidential, nil) // a community premise
	e := c.entrance(t, a.ID, 1, "")
	for _, n := range []int{1, 2} {
		p := c.apt(t, a, n)
		p.EntranceID = &e.ID
		if err := c.premises.Update(ctx, &p); err != nil {
			t.Fatal(err)
		}
	}
	flats := []domain.PremiseType{domain.PremiseApartment}
	both := []domain.PremiseType{domain.PremiseApartment, domain.PremiseNonresidential}
	for _, tc := range []struct {
		name   string
		scope  domain.ProjectScope
		houses []int64
		ents   []int64
		types  []domain.PremiseType
		want   int
	}{
		{"community flats", domain.ScopeCommunity, nil, nil, flats, 6},
		{"community both", domain.ScopeCommunity, nil, nil, both, 8},
		{"house A both", domain.ScopeHouses, []int64{a.ID}, nil, both, 5},
		{"houses A+B", domain.ScopeHouses, []int64{a.ID, b.ID}, nil, flats, 6},
		{"no houses", domain.ScopeHouses, nil, nil, flats, 0},
		{"entrance", domain.ScopeEntrances, nil, []int64{e.ID}, both, 2},
		{"no types", domain.ScopeCommunity, nil, nil, nil, 0},
	} {
		n, err := r.CountPremises(ctx, tc.scope, tc.houses, tc.ents, tc.types)
		if err != nil || n != tc.want {
			t.Errorf("%s = %d, %v; want %d", tc.name, n, err, tc.want)
		}
	}
}

func TestProjectStatusPostsAndMessages(t *testing.T) {
	c := newCatalog(t)
	r := sqlite.Projects{DB: c.premises.DB}
	p := domain.Project{Title: "Cameras", Status: domain.ProjectIdea, Scope: domain.ScopeCommunity, CreatedAt: t0, UpdatedAt: t0}
	if err := r.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if _, err := r.StatusPost(ctx, p.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("no posting = %v", err)
	}
	edited := t0.Add(time.Minute)
	sp := domain.StatusPost{ProjectID: p.ID, PostedAt: t0, Pin: true, FirstOutboxID: 7, EditedAt: &edited}
	if err := r.SaveStatusPost(ctx, sp); err != nil {
		t.Fatal(err)
	}
	sp.FirstOutboxID, sp.Pin = 9, false
	if err := r.SaveStatusPost(ctx, sp); err != nil {
		t.Fatal(err)
	}
	if got, err := r.StatusPost(ctx, p.ID); err != nil || !reflect.DeepEqual(got, sp) {
		t.Fatalf("StatusPost = %+v, %v", got, err)
	}
	if live, err := r.LiveStatusPosts(ctx); err != nil || len(live) != 1 {
		t.Fatalf("live = %+v, %v", live, err)
	}
	m := domain.ProjectMessage{ProjectID: p.ID, Messenger: "telegram", To: domain.Destination{ChatID: "-100", ThreadID: "5"}, MessageID: "42",
		OutboxID: 9, Text: "hi", CreatedAt: t0}
	if err := r.AddMessage(ctx, &m); err != nil || m.ID == 0 || m.State != domain.MessageLive {
		t.Fatalf("AddMessage = %+v, %v", m, err)
	}
	m.Text, m.State, m.EditedAt = "bye", domain.MessageFinal, &edited
	if err := r.UpdateMessage(ctx, m); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Messages(ctx, p.ID, domain.MessageFinal); err != nil || len(got) != 1 || !reflect.DeepEqual(got[0], m) {
		t.Fatalf("Messages = %+v, %v", got, err)
	}
	if got, _ := r.Messages(ctx, p.ID, domain.MessageLive); len(got) != 0 {
		t.Fatalf("live messages = %+v", got)
	}
	sp.FinalAt = &edited
	if err := r.SaveStatusPost(ctx, sp); err != nil {
		t.Fatal(err)
	}
	if live, _ := r.LiveStatusPosts(ctx); len(live) != 0 {
		t.Fatalf("live after final = %+v", live)
	}
	// Deleting the project takes its posting and copies with it.
	if err := r.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Messages(ctx, p.ID, ""); len(got) != 0 {
		t.Fatalf("messages after delete = %+v", got)
	}
}
