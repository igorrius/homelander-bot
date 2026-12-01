package domain_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (e *env) lastAuditDetails(action string) string {
	var d string
	_ = e.db.QueryRow(`SELECT details FROM audit_log WHERE action = ? ORDER BY id DESC LIMIT 1`, action).Scan(&d)
	return d
}

func TestUpdatePremiseAreas(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	_, err := s.Apply(ctx, e.house.ID, []domain.PremiseRule{apartments(1, 2, 5, 1)}, false, actor(adm))
	e.must(err)
	id := e.apt(e.house, 3)
	p, err := s.UpdatePremise(ctx, id, domain.PremiseInput{AreaTotal: ptr(int64(4550)), AreaLiving: ptr(int64(3800)), Rooms: ptr(2)}, actor(adm))
	if err != nil || *p.AreaTotal != 4550 || *p.AreaLiving != 3800 || *p.Rooms != 2 || p.Origin != domain.OriginRule {
		t.Fatalf("set: %+v, %v", p, err)
	}
	if d := e.lastAuditDetails(domain.ActPremiseUpdated); !strings.Contains(d, `"areaTotal":4550`) {
		t.Errorf("audit details = %s", d)
	}
	p, err = s.UpdatePremise(ctx, id, domain.PremiseInput{Notes: ptr("x")}, actor(adm))
	if err != nil || p.AreaTotal == nil || *p.AreaTotal != 4550 {
		t.Fatalf("keep: %+v, %v", p, err)
	}
	p, err = s.UpdatePremise(ctx, id, domain.PremiseInput{ClearAreaLiving: true, ClearRooms: true}, actor(adm))
	if err != nil || p.AreaLiving != nil || p.Rooms != nil || p.AreaTotal == nil {
		t.Fatalf("clear: %+v, %v", p, err)
	}
	c, err := s.CreatePremise(ctx, domain.PremiseInput{HouseID: &e.house.ID, Number: ptr("Н-1"), Type: ptr(domain.PremiseNonresidential),
		AreaTotal: ptr(int64(12000))}, actor(adm))
	if err != nil || *c.AreaTotal != 12000 {
		t.Fatalf("create: %+v, %v", c, err)
	}
}

func TestUpdatePremiseLivingMoreThanTotal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	id := e.apt(e.house, 1)
	_, err := s.UpdatePremise(ctx, id, domain.PremiseInput{AreaTotal: ptr(int64(4000)), AreaLiving: ptr(int64(4001))}, actor(adm))
	wantFields(t, err, map[string]string{"areaLiving": "more_than_total"})
	_, err = s.UpdatePremise(ctx, id, domain.PremiseInput{AreaTotal: ptr(int64(4000)), AreaLiving: ptr(int64(4000))}, actor(adm))
	e.must(err)
	// Lowering the total under the stored living area is refused too.
	_, err = s.UpdatePremise(ctx, id, domain.PremiseInput{AreaTotal: ptr(int64(3000))}, actor(adm))
	wantFields(t, err, map[string]string{"areaLiving": "more_than_total"})
}

func TestPremiseAreasOutOfRange(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	id := e.apt(e.house, 1)
	_, err := s.UpdatePremise(ctx, id, domain.PremiseInput{AreaTotal: ptr(int64(0)), AreaLiving: ptr(int64(10_000_001)), Rooms: ptr(51)}, actor(adm))
	wantFields(t, err, map[string]string{"areaTotal": "out_of_range", "areaLiving": "out_of_range", "rooms": "out_of_range"})
	_, err = s.UpdatePremise(ctx, id, domain.PremiseInput{Rooms: ptr(-1)}, actor(adm))
	wantFields(t, err, map[string]string{"rooms": "out_of_range"})
}

func TestAreas(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	for n, area := range map[int]int64{1: 4550, 2: 6200} {
		_, err := s.UpdatePremise(ctx, e.apt(e.house, n), domain.PremiseInput{AreaTotal: ptr(area), AreaLiving: ptr(area / 2)}, actor(adm))
		e.must(err)
	}
	_, err := s.CreatePremise(ctx, domain.PremiseInput{Number: ptr("K-1"), Type: ptr(domain.PremiseTechnical), AreaTotal: ptr(int64(2000))}, actor(adm))
	e.must(err)
	houses, total, err := s.Areas(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(houses) != 2 || houses[0].HouseID != e.house.ID || houses[0].HouseName != e.house.Name || houses[1].HouseID != 0 {
		t.Fatalf("houses = %+v", houses)
	}
	h := houses[0]
	if h.Premises != 10 || h.WithArea != 2 || h.Total != 10750 || h.Living != 5375 || h.ApartmentAverage() != 5375 {
		t.Errorf("house = %+v", h)
	}
	if total.Total != 12750 || total.Premises != 11 || total.ApartmentAverage() != 5375 {
		t.Errorf("total = %+v", total)
	}
}

func TestPremisesStatsArea(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	_, err := s.UpdatePremise(ctx, e.apt(e.house, 1), domain.PremiseInput{AreaTotal: ptr(int64(4550))}, actor(adm))
	e.must(err)
	_, err = s.UpdatePremise(ctx, e.apt(e.house, 2), domain.PremiseInput{AreaTotal: ptr(int64(6201))}, actor(adm))
	e.must(err)
	it, err := e.r.Data.GetByKey(ctx, domain.PremisesStatsKey)
	e.must(err)
	if !slicesContain(it.Columns, "area_total") {
		t.Fatalf("columns = %+v", it.Columns)
	}
	rows, _ := e.r.Data.Rows(ctx, it.ID)
	if got := string(rows[0].Cells["area_total"]); got != "107.51" {
		raw, _ := json.Marshal(rows)
		t.Errorf("house area_total = %s; rows %s", got, raw)
	}
	if got := string(rows[len(rows)-1].Cells["area_total"]); got != "107.51" {
		t.Errorf("total area_total = %s", got)
	}
}

func slicesContain(cols []domain.DataColumn, name string) bool {
	for _, c := range cols {
		if c.Name == name {
			return true
		}
	}
	return false
}
