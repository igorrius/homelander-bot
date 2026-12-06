package domain_test

import (
	"slices"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (p *propEnv) status(code string) domain.ResidencyStatus {
	p.t.Helper()
	sts, err := p.r.Statuses.List(ctx, false)
	p.must(err)
	for _, st := range sts {
		if st.Code == code {
			return st
		}
	}
	p.t.Fatalf("no status %s", code)
	return domain.ResidencyStatus{}
}

// A resident registered in a flat who holds a power of attorney from its owner, someone who is not in the system
// at all, gets the owner's rights there once an admin checks the scan, and loses them when it ends.
func TestPOAGivesOwnerRights(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	owner, registered := p.status(domain.OwnerStatusCode), p.status("registered")
	flat := p.apt(p.house, 1)
	rep := p.mkUser("+380500000001")
	p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: rep.ID, PremiseID: flat, StatusID: registered.ID}))
	p.sync()
	ownerLabel, ok := p.statusLabel(owner.ID)
	if !ok {
		t.Fatal("no owner label")
	}
	polls := &domain.PollService{R: p.r, Now: p.clock.Now}
	poll := domain.Poll{Count: domain.CountApartment, StatusIDs: []int64{owner.ID}}
	eligible := func() []domain.PollUnit {
		t.Helper()
		us, err := polls.Eligible(ctx, poll, rep.ID)
		p.must(err)
		return us
	}

	poa, err := p.s.CreatePOA(ctx, domain.POAInput{PremiseID: flat, Grantor: ptrOf("Foreign Owner Sample"), RepUserID: &rep.ID,
		Scope: ptrOf("manage the flat"), ValidFrom: ptrOf("2026-01-01"), ValidTo: ptrOf("2026-12-31")}, p.a)
	if err != nil {
		t.Fatalf("poa without any ownership record = %v", err)
	}
	grantor, err := p.r.Property.Owner(ctx, poa.OwnerID)
	if err != nil || grantor.Name != "Foreign Owner Sample" || grantor.UserID != nil {
		t.Fatalf("grantor = %+v, %v", grantor, err)
	}
	if got := eligible(); len(got) != 0 {
		t.Errorf("unchecked poa gives rights: %v", got)
	}

	_, err = p.s.Upload(ctx, domain.UploadInput{PremiseID: flat, Kind: domain.DocPOA, FileName: "poa.pdf", Data: pdfBytes,
		POAIDs: []int64{poa.ID}}, p.a)
	p.must(err)
	_, err = p.s.VerifyPOA(ctx, poa.ID, p.a)
	p.must(err)
	if got := eligible(); len(got) != 1 || got[0].PremiseID != flat {
		t.Errorf("checked poa: eligible = %v", got)
	}
	if !slices.Contains(p.labelUsers(ownerLabel.ID), rep.ID) {
		t.Error("checked poa: no owner label")
	}
	rs, err := p.r.Residencies.ListByUser(ctx, rep.ID)
	p.must(err)
	rs, err = domain.WithProxyRights(ctx, p.r, p.clock.Now(), rs)
	if err != nil || rs[0].StatusID != registered.ID || rs[0].ProxyStatusID != owner.ID {
		t.Errorf("residency = %+v, %v (own status kept, owner added)", rs, err)
	}

	p.clock.Advance(40 * 24 * time.Hour) // past 2026-12-31
	if got := eligible(); len(got) != 0 {
		t.Errorf("ended poa gives rights: %v", got)
	}
	p.sync()
	if slices.Contains(p.labelUsers(ownerLabel.ID), rep.ID) {
		t.Error("ended poa: owner label kept")
	}
}

// Rejecting a checked power of attorney takes its rights away at once.
func TestPOARejectedTakesRights(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	owner, registered := p.status(domain.OwnerStatusCode), p.status("registered")
	flat := p.apt(p.house, 2)
	rep := p.mkUser("+380500000002")
	p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: rep.ID, PremiseID: flat, StatusID: registered.ID}))
	p.sync()
	ownerLabel, _ := p.statusLabel(owner.ID)
	poa, err := p.s.CreatePOA(ctx, domain.POAInput{PremiseID: flat, Grantor: ptrOf("Owner Sample"), RepUserID: &rep.ID,
		Scope: ptrOf("manage the flat"), ValidFrom: ptrOf("2026-01-01")}, p.a)
	p.must(err)
	_, err = p.s.Upload(ctx, domain.UploadInput{PremiseID: flat, Kind: domain.DocPOA, FileName: "poa.pdf", Data: pdfBytes,
		POAIDs: []int64{poa.ID}}, p.a)
	p.must(err)
	_, err = p.s.VerifyPOA(ctx, poa.ID, p.a)
	p.must(err)
	if !slices.Contains(p.labelUsers(ownerLabel.ID), rep.ID) {
		t.Fatal("no owner label")
	}
	_, err = p.s.RejectPOA(ctx, poa.ID, "the scan is unreadable", p.a)
	p.must(err)
	if slices.Contains(p.labelUsers(ownerLabel.ID), rep.ID) {
		t.Error("rejected poa: owner label kept")
	}
}

// A representative who does not live in the premise gets no rights there: the rights follow a residency.
func TestPOARightsNeedResidency(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	flat := p.apt(p.house, 3)
	rep := p.mkUser("+380500000003")
	p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: rep.ID, PremiseID: p.apt(p.house, 4), StatusID: p.status("registered").ID}))
	poa, err := p.s.CreatePOA(ctx, domain.POAInput{PremiseID: flat, Grantor: ptrOf("Owner Sample"), RepUserID: &rep.ID,
		Scope: ptrOf("manage the flat"), ValidFrom: ptrOf("2026-01-01")}, p.a)
	p.must(err)
	_, err = p.s.Upload(ctx, domain.UploadInput{PremiseID: flat, Kind: domain.DocPOA, FileName: "poa.pdf", Data: pdfBytes,
		POAIDs: []int64{poa.ID}}, p.a)
	p.must(err)
	_, err = p.s.VerifyPOA(ctx, poa.ID, p.a)
	p.must(err)
	rs, err := p.r.Residencies.ListByUser(ctx, rep.ID)
	p.must(err)
	rs, err = domain.WithProxyRights(ctx, p.r, p.clock.Now(), rs)
	if err != nil || len(rs) != 1 || rs[0].ProxyStatusID != 0 {
		t.Errorf("residencies = %+v, %v", rs, err)
	}
}
