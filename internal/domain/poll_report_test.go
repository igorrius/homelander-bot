package domain_test

import (
	"strconv"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// entranceHouse adds a house with entrances 1..entrances, each floors 1..floors
// with perFloor apartments, numbered on through the entrances.
func (p *pollEnv) entranceHouse(name string, entrances, floors, perFloor int) domain.House {
	p.t.Helper()
	h := domain.House{Name: name}
	p.must(p.r.Houses.Create(ctx, &h))
	n := 0
	for e := 1; e <= entrances; e++ {
		ent := domain.Entrance{HouseID: h.ID, Number: e}
		p.must(p.r.Entrances.Create(ctx, &ent))
		for f := 1; f <= floors; f++ {
			for k := 0; k < perFloor; k++ {
				n++
				floor := f
				pr := domain.Premise{HouseID: h.ID, EntranceID: &ent.ID, Floor: &floor, Number: strconv.Itoa(n), Type: domain.PremiseApartment,
					SortKey: domain.PremiseSortKey(strconv.Itoa(n)), Origin: domain.OriginMigrated}
				p.must(p.r.Premises.Create(ctx, &pr))
			}
		}
	}
	return h
}

// vote casts u's vote for premise n of h (mask: option bits).
func (p *pollEnv) vote(poll domain.Poll, u domain.User, h domain.House, n int, mask uint16) {
	p.t.Helper()
	_, err := p.polls.Cast(ctx, poll.ID, u.ID, p.unit(h, n), mask, 0, "telegram")
	p.must(err)
}

func TestTurnoutBySection(t *testing.T) {
	p := newPollEnv(t)
	he := p.entranceHouse("E", 2, 2, 1) // entrance 1: flats 1, 2; entrance 2: flats 3, 4
	common := p.mkPremise(0, "К-1", domain.PremiseNonresidential, nil)
	a := p.resident("+380501110001", he, 1, p.tenant)
	p.resident("+380501110002", he, 2, p.tenant)
	c := p.resident("+380501110003", he, 3, p.tenant)
	d := p.resident("+380501110004", p.house, 5, p.tenant)
	cm := p.mkUser("+380501110005")
	p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: cm.ID, PremiseID: common.ID, StatusID: p.tenant.ID}))
	poll := p.open()
	p.vote(poll, a, he, 1, 1)
	p.vote(poll, c, he, 3, 2)
	p.vote(poll, d, p.house, 5, 1)
	got, err := p.polls.TurnoutBySection(ctx, poll)
	p.must(err)
	type row struct {
		house           int64
		entrance        int
		voted, eligible int
	}
	var rows []row
	for _, s := range got {
		rows = append(rows, row{s.HouseID, s.EntranceNumber, s.Voted, s.Eligible})
	}
	want := []row{{p.house.ID, 0, 1, 1}, {he.ID, 1, 1, 2}, {he.ID, 2, 1, 1}, {0, 0, 0, 1}}
	if len(rows) != len(want) {
		t.Fatalf("sections = %+v", rows)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Fatalf("sections = %+v, want %+v", rows, want)
		}
	}

	// Person mode: a person with flats in two entrances counts once, in the first.
	two := p.resident("+380501110006", he, 4, p.tenant, he, 2, p.tenant)
	person := p.open(func(in *domain.PollInput) { in.Count = ptr(domain.CountPerson) })
	_, err = p.polls.Cast(ctx, person.ID, two.ID, domain.PollUnit{UserID: two.ID}, 1, 0, "cabinet")
	p.must(err)
	got, err = p.polls.TurnoutBySection(ctx, person)
	p.must(err)
	total := 0
	for _, s := range got {
		total += s.Eligible
		if s.HouseID == he.ID && s.EntranceNumber == 1 && (s.Eligible != 3 || s.Voted != 1) {
			t.Fatalf("entrance 1 in person mode = %+v", s)
		}
	}
	if total != 6 {
		t.Fatalf("people = %d in %+v", total, got)
	}
}
