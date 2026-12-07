package sqlite_test

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func mkPoll(t *testing.T, r sqlite.Polls, state domain.PollState, ends time.Time) domain.Poll {
	t.Helper()
	opt := 0
	p := domain.Poll{
		Question: "Cameras in the yard?", Description: "Two cameras", Standard: true,
		Options:  []domain.PollOption{{Index: 0, Text: "for"}, {Index: 1, Text: "against"}},
		HouseIDs: []int64{1}, StatusIDs: []int64{1, 2}, LabelIDs: []int64{3},
		Count: domain.CountApartment, EndsAt: ends, ShowOnSite: true,
		RuleOption: &opt, RulePercent: 50, RuleBase: domain.RuleOfEligible,
		State: state, CreatedAt: t0, UpdatedAt: t0,
	}
	if err := r.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPollsRoundTrip(t *testing.T) {
	r := sqlite.Polls{DB: sqlitetest.New(t)}
	p := mkPoll(t, r, domain.PollDraft, t0.Add(48*time.Hour))
	got, err := r.Get(ctx, p.ID)
	if err != nil || !reflect.DeepEqual(got, p) {
		t.Fatalf("Get = %+v, %v\nwant %+v", got, err, p)
	}
	at := t0.Add(time.Hour)
	p.State, p.PublishedAt, p.Dirty, p.EditedAt = domain.PollClosed, &at, true, &at
	p.Result = &domain.PollResult{Counts: []int{3, 1}, Cast: 4, Eligible: 9}
	if err := r.Update(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if got, _ = r.Get(ctx, p.ID); !reflect.DeepEqual(got, p) {
		t.Fatalf("after Update = %+v\nwant %+v", got, p)
	}
	if err := r.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Get(ctx, p.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("Get deleted = %v", err)
	}
}

func TestPollsListAndDue(t *testing.T) {
	r := sqlite.Polls{DB: sqlitetest.New(t)}
	mkPoll(t, r, domain.PollDraft, t0.Add(-time.Hour))
	due := mkPoll(t, r, domain.PollOpen, t0.Add(-time.Minute))
	mkPoll(t, r, domain.PollOpen, t0.Add(time.Hour))
	got, err := r.Due(ctx, t0)
	if err != nil || len(got) != 1 || got[0].ID != due.ID {
		t.Fatalf("Due = %+v, %v", got, err)
	}
	open, _ := r.Open(ctx)
	if len(open) != 2 {
		t.Fatalf("Open = %d", len(open))
	}
	list, total, err := r.List(ctx, []domain.PollState{domain.PollOpen}, 1, 0)
	if err != nil || total != 2 || len(list) != 1 || list[0].ID <= due.ID {
		t.Fatalf("List = %d of %d, %v", len(list), total, err)
	}
}

func TestBallotVersion(t *testing.T) {
	db := sqlitetest.New(t)
	r := sqlite.Polls{DB: db}
	u := mkUser(t, sqlite.Users{DB: db}, "+380501112233", "Olena", "K")
	p := mkPoll(t, r, domain.PollOpen, t0.Add(time.Hour))
	unit := domain.PollUnit{PremiseID: 12}
	b := domain.Ballot{PollID: p.ID, Unit: unit, Mask: 1, CastBy: u.ID, Via: "telegram", CastAt: t0}
	if err := r.PutBallot(ctx, &b, 0); err != nil || b.Version != 1 {
		t.Fatalf("insert: version %d, %v", b.Version, err)
	}
	again := b
	if err := r.PutBallot(ctx, &again, 0); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second insert = %v, want conflict", err)
	}
	b.Mask = 2
	if err := r.PutBallot(ctx, &b, 1); err != nil || b.Version != 2 {
		t.Fatalf("update: version %d, %v", b.Version, err)
	}
	if err := r.PutBallot(ctx, &b, 1); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("stale update = %v, want conflict", err)
	}
	got, err := r.Ballot(ctx, p.ID, unit.Key())
	if err != nil || !reflect.DeepEqual(got, b) {
		t.Fatalf("Ballot = %+v, %v; want %+v", got, err, b)
	}
	all, _ := r.Ballots(ctx, p.ID)
	if len(all) != 1 {
		t.Fatalf("Ballots = %d", len(all))
	}
	c := domain.BallotChange{PollID: p.ID, Unit: unit, From: 1, To: 2, By: u.ID, Via: "cabinet", At: t0}
	if err := r.AddChange(ctx, &c); err != nil || c.ID == 0 {
		t.Fatal(err)
	}
	ch, _ := r.Changes(ctx, p.ID, unit.Key())
	if len(ch) != 1 || !reflect.DeepEqual(ch[0], c) {
		t.Fatalf("Changes = %+v", ch)
	}
}

func TestPollMessages(t *testing.T) {
	db := sqlitetest.New(t)
	r := sqlite.Polls{DB: db}
	u := mkUser(t, sqlite.Users{DB: db}, "+380501112233", "Olena", "K")
	p := mkPoll(t, r, domain.PollOpen, t0.Add(time.Hour))
	ballot := domain.PollMessage{PollID: p.ID, Kind: "ballot", UserID: &u.ID, Unit: "h1a12", Messenger: "telegram",
		To: domain.Destination{ChatID: "7"}, MessageID: "100", CreatedAt: t0}
	ann := domain.PollMessage{PollID: p.ID, Kind: "announcement", Messenger: "telegram",
		To: domain.Destination{ChatID: "-5", ThreadID: "2"}, MessageID: "9", CreatedAt: t0}
	for _, m := range []*domain.PollMessage{&ballot, &ann} {
		if err := r.AddMessage(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.SupersedeBallots(ctx, p.ID, u.ID); err != nil {
		t.Fatal(err)
	}
	got, _ := r.Messages(ctx, p.ID, "ballot")
	ballot.Superseded = true
	if len(got) != 1 || !reflect.DeepEqual(got[0], ballot) {
		t.Fatalf("ballots = %+v", got)
	}
	if all, _ := r.Messages(ctx, p.ID, ""); len(all) != 2 || !reflect.DeepEqual(all[1], ann) {
		t.Fatalf("all = %+v", all)
	}
}

func TestRegisteredStatusSeeded(t *testing.T) {
	db := sqlitetest.New(t)
	r := sqlite.Statuses{DB: db}
	count := func() (domain.ResidencyStatus, int) {
		all, err := r.List(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		var found domain.ResidencyStatus
		n := 0
		for _, s := range all {
			if s.Code == "registered" {
				found, n = s, n+1
			}
		}
		return found, n
	}
	s, n := count()
	if n != 1 || s.Names["uk"] != "Мешканець" || s.Names["en"] != "Resident" || s.SortOrder != 3 {
		t.Fatalf("registered = %+v (%d)", s, n)
	}
	s.Names = domain.LocalizedText{"uk": "Прописаний", "en": "Registered"}
	if err := r.Update(ctx, &s); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Q(ctx).ExecContext(ctx, sqlite.RegisteredStatusSeed); err != nil {
		t.Fatal(err)
	}
	if again, n := count(); n != 1 || again.Names["uk"] != "Прописаний" {
		t.Fatalf("after re-seed = %+v (%d)", again, n)
	}
}

func TestResidentStatusRename(t *testing.T) {
	db := sqlitetest.New(t)
	r := sqlite.Statuses{DB: db}
	get := func() domain.ResidencyStatus {
		all, err := r.List(ctx, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range all {
			if s.Code == "registered" {
				return s
			}
		}
		t.Fatal("no registered status")
		return domain.ResidencyStatus{}
	}
	rename := func() {
		if _, err := db.Q(ctx).ExecContext(ctx, sqlite.ResidentStatusRename); err != nil {
			t.Fatal(err)
		}
	}
	// Seeded names, as before the rename: both change, other languages stay.
	s := get()
	s.Names = domain.LocalizedText{"uk": "Зареєстрований", "en": "Registered", "de": "Gemeldet"}
	if err := r.Update(ctx, &s); err != nil {
		t.Fatal(err)
	}
	rename()
	if got := get().Names; got["uk"] != "Мешканець" || got["en"] != "Resident" || got["de"] != "Gemeldet" {
		t.Fatalf("seeded names = %v", got)
	}
	// A name the admin changed stays; the untouched one still changes.
	s = get()
	s.Names = domain.LocalizedText{"uk": "Прописаний", "en": "Registered"}
	if err := r.Update(ctx, &s); err != nil {
		t.Fatal(err)
	}
	rename()
	if got := get().Names; got["uk"] != "Прописаний" || got["en"] != "Resident" {
		t.Fatalf("customised names = %v", got)
	}
}

func TestPollUnitKey(t *testing.T) {
	for _, u := range []domain.PollUnit{{PremiseID: 12}, {UserID: 42}} {
		got, err := domain.ParsePollUnit(u.Key())
		if err != nil || got != u {
			t.Fatalf("ParsePollUnit(%q) = %+v, %v", u.Key(), got, err)
		}
	}
	for _, bad := range []string{"", "x1", "h1", "h1a", "u", "ha1", "h1a1x"} {
		if _, err := domain.ParsePollUnit(bad); err == nil {
			t.Fatalf("ParsePollUnit(%q) ok", bad)
		}
	}
}

func TestPollEligibleKept(t *testing.T) {
	r := sqlite.NewRepos(sqlitetest.New(t)).Polls.(sqlite.Polls)
	p := mkPoll(t, r, domain.PollClosed, t0)
	units, kept, err := r.KeptEligible(ctx, p.ID)
	if err != nil || kept || len(units) != 0 {
		t.Fatalf("before = %v %v %v", units, kept, err)
	}
	want := []domain.EligibleUnit{{Unit: domain.PollUnit{PremiseID: 7}, PremiseID: 7}, {Unit: domain.PollUnit{UserID: 3}, PremiseID: 9},
		{Unit: domain.PollUnit{UserID: 4}}}
	if err := r.KeepEligible(ctx, p.ID, want); err != nil {
		t.Fatal(err)
	}
	units, kept, err = r.KeptEligible(ctx, p.ID)
	if err != nil || !kept || !reflect.DeepEqual(units, want) {
		t.Fatalf("after = %v %v %v", units, kept, err)
	}
	// Keeping again replaces the list; an empty list is still kept.
	q := mkPoll(t, r, domain.PollClosed, t0)
	if err := r.KeepEligible(ctx, q.ID, nil); err != nil {
		t.Fatal(err)
	}
	if units, kept, err := r.KeptEligible(ctx, q.ID); err != nil || !kept || len(units) != 0 {
		t.Fatalf("empty = %v %v %v", units, kept, err)
	}
	if _, _, err := r.KeptEligible(ctx, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("unknown poll = %v", err)
	}
}
