package domain_test

import (
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// A pet shared at home is one record: the people of the flat see it, may edit it and are called; a landlord is not.
func TestPetHousehold(t *testing.T) {
	p := newPetEnv(t)
	flat := homeOf(p, p.a)
	join := func(n int, name, status string) domain.User {
		u := p.mkResident("+38050000001"+itoa(int64(n)), p.apt(p.house, 3+n), func(u *domain.User) { u.FirstName, u.Locale = name, "en" })
		p.link(u, itoa(int64(n))+"10")
		st, err := p.r.Statuses.List(ctx, true)
		p.must(err)
		for _, s := range st {
			if s.Code == status {
				p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: flat.PremiseID, StatusID: s.ID}))
			}
		}
		return u
	}
	wife := join(1, "Iryna", statusCode(p, flat.StatusID))
	other := "tenant"
	if statusCode(p, flat.StatusID) == "tenant" {
		other = "owner"
	}
	landlord := join(2, "Taras", other)
	in := domain.PetInput{Kind: "dog", About: "Lara", Tag: animalLink}
	mine := func(u domain.User) int {
		ps, err := p.svc.Mine(ctx, u.ID)
		p.must(err)
		return len(ps)
	}
	if mine(wife) != 0 {
		t.Fatal("a pet nobody shared is seen")
	}
	if _, err := p.svc.Update(ctx, wife.ID, p.lara.ID, in, actor(wife)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("edit before sharing = %v", err)
	}
	in.Household = true
	_, err := p.svc.Update(ctx, p.a.ID, p.lara.ID, in, actor(p.a))
	p.must(err)
	if mine(wife) != 1 || mine(landlord) != 0 || mine(p.b) != 2 {
		t.Fatalf("seen by wife %d, landlord %d, neighbour %d", mine(wife), mine(landlord), mine(p.b))
	}
	// She edits it, but the phone, the sharing and the removal stay with the owner.
	got, err := p.svc.Update(ctx, wife.ID, p.lara.ID, domain.PetInput{Kind: "dog", About: "Lara, in a red collar", Tag: animalLink, ShowPhone: true}, actor(wife))
	p.must(err)
	if got.UserID != p.a.ID || got.ShowPhone || !got.Household || got.About != "Lara, in a red collar" {
		t.Fatalf("edited = %+v", got)
	}
	if err := p.svc.Remove(ctx, wife.ID, p.lara.ID, actor(wife)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("remove = %v", err)
	}
	if _, err := p.svc.Found(ctx, wife.ID, domain.FoundInput{Code: animalLink}, actor(wife)); err == nil {
		t.Fatal("she called about her own dog")
	}
	// Both are called, and either may answer.
	c := p.found(p.b, domain.FoundInput{Code: animalLink})
	if _, ok := c.Target(wife.ID); !ok || len(c.Targets) != 2 {
		t.Fatalf("targets = %+v", c.Targets)
	}
	p.must(p.answer(wife, c, domain.AnswerComing))
	if err := p.answer(p.a, c, domain.AnswerComing); !errors.Is(err, domain.ErrCallClosed) {
		t.Fatalf("the second answer = %v", err)
	}
	c = p.found(p.c, domain.FoundInput{Kind: "dog", PhotoID: p.photo(p.c)})
	if len(c.Targets) != 3 { // both at home, and the neighbour with Rex
		t.Fatalf("photo targets = %+v", c.Targets)
	}
	// Withdrawing the consent takes the pet from both, and from what the calls remember.
	p.must(p.svc.Def().Purposes[0].OnWithdraw(ctx, p.a.ID, ""))
	c, err = p.r.PetCalls.Get(ctx, c.ID)
	p.must(err)
	for _, x := range c.Targets {
		if x.UserID != p.b.ID && x.About != "" {
			t.Fatalf("kept %+v", x)
		}
	}
	if mine(wife) != 0 {
		t.Fatal("still there")
	}
}

func homeOf(p *petEnv, u domain.User) domain.Residency {
	rs, err := p.r.Residencies.ListByUser(ctx, u.ID)
	p.must(err)
	return rs[0]
}

func statusCode(p *petEnv, id int64) string {
	st, err := p.r.Statuses.List(ctx, true)
	p.must(err)
	for _, s := range st {
		if s.ID == id {
			return s.Code
		}
	}
	return ""
}
