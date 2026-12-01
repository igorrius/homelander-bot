package domain_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const importHeader = "house,number,floor,type,area_total,area_living,rooms,notes\n"

func (e *env) importCSV(s *domain.StockService, body string, dryRun bool) domain.ImportResult {
	e.t.Helper()
	res, err := s.Import(ctx, []byte(importHeader+body), dryRun, domain.Actor{IP: "10.0.0.2"})
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

func outcomes(res domain.ImportResult) []domain.ImportOutcome {
	out := make([]domain.ImportOutcome, len(res.Lines))
	for i, l := range res.Lines {
		out[i] = l.Outcome
	}
	return out
}

func (e *env) premiseByNumber(house int64, number string) (domain.Premise, bool) {
	ps, err := e.r.Premises.ByHouse(ctx, house)
	e.must(err)
	for _, p := range ps {
		if p.Number == number {
			return p, true
		}
	}
	return domain.Premise{}, false
}

func TestImportDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	res := e.importCSV(s, "1,1,2,apartment,45.5,,,\n1,Н-1,1,nonresidential,120,,,\n", true)
	if !res.DryRun || res.Updated != 1 || res.Created != 1 || res.Lines[0].Outcome != domain.ImportUpdate {
		t.Fatalf("res = %+v", res)
	}
	if p, _ := e.premiseByNumber(e.house.ID, "1"); p.AreaTotal != nil || p.Floor != nil {
		t.Errorf("dry run wrote %+v", p)
	}
	if _, ok := e.premiseByNumber(e.house.ID, "Н-1"); ok || e.auditCount(domain.ActPremisesImported) != 0 {
		t.Error("dry run created a premise or an audit entry")
	}
}

func TestImportCreatesUpdatesAndAudits(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	res := e.importCSV(s, "1,1,,,45.5,30,2,\n1,2,,,,,,\n1,Н-1,1,nonresidential,120,,,shop\n", false)
	if got := outcomes(res); len(got) != 3 || got[0] != domain.ImportUpdate || got[1] != domain.ImportUnchanged || got[2] != domain.ImportCreate {
		t.Fatalf("outcomes = %v", got)
	}
	if res.Created != 1 || res.Updated != 1 || res.Unchanged != 1 || res.Skipped != 0 {
		t.Errorf("counts = %+v", res)
	}
	p, _ := e.premiseByNumber(e.house.ID, "1")
	if val(p.AreaTotal) != int64(4550) || val(p.AreaLiving) != int64(3000) || val(p.Rooms) != 2 || p.Origin != domain.OriginMigrated {
		t.Errorf("updated = %+v", p)
	}
	if c, ok := e.premiseByNumber(e.house.ID, "Н-1"); !ok || c.Origin != domain.OriginManual || val(c.AreaTotal) != int64(12000) || c.Notes != "shop" {
		t.Errorf("created = %+v", c)
	}
	if e.auditCount(domain.ActPremisesImported) != 1 || e.auditCount(domain.ActPremiseUpdated) != 0 || e.auditCount(domain.ActPremiseCreated) != 0 {
		t.Error("want exactly one premises.imported entry")
	}
	if d := e.lastAuditDetails(domain.ActPremisesImported); d == "" || !bytes.Contains([]byte(d), []byte(`"created":1`)) {
		t.Errorf("audit details = %s", d)
	}
	it, _ := e.r.Data.GetByKey(ctx, domain.PremisesStatsKey)
	rows, _ := e.r.Data.Rows(ctx, it.ID)
	if got := string(rows[len(rows)-1].Cells["area_total"]); got != "165.5" {
		t.Errorf("stats not refreshed: area_total %s", got)
	}
}

func TestImportMatchesByHouseAndNumber(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	other := e.mkHouse("Секція 2", 1, 3)
	res := e.importCSV(s, "секція 2,1,,,50,,,\n", false)
	if res.Lines[0].Outcome != domain.ImportUpdate || res.Lines[0].HouseID != other.ID {
		t.Fatalf("line = %+v", res.Lines[0])
	}
	if p, _ := e.premiseByNumber(other.ID, "1"); val(p.AreaTotal) != int64(5000) {
		t.Errorf("house 2 premise = %+v", p)
	}
	if p, _ := e.premiseByNumber(e.house.ID, "1"); p.AreaTotal != nil {
		t.Errorf("house 1 premise changed: %+v", p)
	}
}

func TestImportCommunityPremise(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	res := e.importCSV(s, ",К-1,1,technical,20,,,boiler\n", false)
	if res.Lines[0].Outcome != domain.ImportCreate || res.Lines[0].HouseID != 0 {
		t.Fatalf("line = %+v", res.Lines[0])
	}
	if p, ok := e.premiseByNumber(0, "К-1"); !ok || p.Type != domain.PremiseTechnical {
		t.Errorf("community premise = %+v", p)
	}
}

func TestImportUnknownHouse(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	res := e.importCSV(e.stock(), "Nowhere,1,,,50,,,\n", true)
	if l := res.Lines[0]; l.Outcome != domain.ImportError || l.Errors["house"] != "unknown" || res.Skipped != 1 {
		t.Errorf("line = %+v", l)
	}
}

func TestImportDuplicateLine(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	res := e.importCSV(e.stock(), "1,5,,,50,,,\n1, 5 ,,,60,,,\n", false)
	if res.Lines[0].Outcome != domain.ImportUpdate || res.Lines[1].Outcome != domain.ImportError || res.Lines[1].Errors["number"] != "duplicate" {
		t.Fatalf("lines = %+v", res.Lines)
	}
	if p, _ := e.premiseByNumber(e.house.ID, "5"); val(p.AreaTotal) != int64(5000) {
		t.Errorf("premise = %+v", p)
	}
}

func TestImportLivingMoreThanTotal(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	res := e.importCSV(s, "1,1,,,40,45,,\n1,2,,,50,30,,\n", false)
	if l := res.Lines[0]; l.Outcome != domain.ImportError || l.Errors["areaLiving"] != "more_than_total" {
		t.Fatalf("line 1 = %+v", l)
	}
	// A total below the living area already stored is refused too.
	res = e.importCSV(s, "1,2,,,25,,,\n", true)
	if l := res.Lines[0]; l.Outcome != domain.ImportError || l.Errors["areaLiving"] != "more_than_total" {
		t.Errorf("line = %+v", l)
	}
}

func TestImportEmptyCellKeeps(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	e.importCSV(s, "1,1,4,,45.5,30,2,quiet\n", false)
	res := e.importCSV(s, "1,1,,,46,,,\n", false)
	if l := res.Lines[0]; l.Outcome != domain.ImportUpdate || len(l.Changed) != 1 || l.Changed[0] != "areaTotal" {
		t.Fatalf("line = %+v", l)
	}
	p, _ := e.premiseByNumber(e.house.ID, "1")
	if val(p.AreaTotal) != int64(4600) || val(p.AreaLiving) != int64(3000) || val(p.Rooms) != 2 || p.Notes != "quiet" || val(p.Floor) != 4 {
		t.Errorf("premise = %+v", p)
	}
}

func TestImportFloorChangeMakesManual(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s, adm := e.stock(), e.mkUser("+380500000099", admin)
	_, err := s.Apply(ctx, e.house.ID, []domain.PremiseRule{apartments(1, 2, 5, 1)}, false, actor(adm))
	e.must(err)
	e.importCSV(s, "1,1,,,45,,,\n1,2,7,,,,,\n", false)
	if p, _ := e.premiseByNumber(e.house.ID, "1"); p.Origin != domain.OriginRule || p.RuleID == nil {
		t.Errorf("area only: %+v", p)
	}
	if p, _ := e.premiseByNumber(e.house.ID, "2"); p.Origin != domain.OriginManual || p.RuleID != nil || val(p.Floor) != 7 {
		t.Errorf("floor change: %+v", p)
	}
}

func TestImportSkipsErrorLines(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	res := e.importCSV(s, "1,1,,,abc,,,\n1,2,,,50,,,\n1,Н-9,,,10,,,\n", false)
	if got := outcomes(res); got[0] != domain.ImportError || got[1] != domain.ImportUpdate || got[2] != domain.ImportError {
		t.Fatalf("outcomes = %v", got)
	}
	if res.Lines[2].Errors["type"] != "required" || res.Skipped != 2 || res.Updated != 1 {
		t.Errorf("res = %+v", res)
	}
	if p, _ := e.premiseByNumber(e.house.ID, "2"); val(p.AreaTotal) != int64(5000) {
		t.Errorf("valid line not imported: %+v", p)
	}
}

func TestExportRoundTrip(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	e.importCSV(s, "1,1,3,apartment,45.5,30,2,\"quiet; sunny\"\n,К-1,1,technical,20,,,\n", false)
	for _, lang := range []string{"uk", "en"} {
		var buf bytes.Buffer
		e.must(s.Export(ctx, &buf, lang, nil))
		res, err := s.Import(ctx, buf.Bytes(), true, domain.Actor{IP: "10.0.0.2"})
		if err != nil || len(res.Lines) != 11 || res.Unchanged != 11 {
			t.Errorf("%s: %+v, %v\n%s", lang, res, err, buf.String())
		}
	}
	var one bytes.Buffer
	e.must(s.Export(ctx, &one, "en", ptr(int64(0))))
	if rows, err := domain.ParsePremiseCSV(one.Bytes()); err != nil || len(rows) != 1 || rows[0].Number != "К-1" {
		t.Errorf("community export = %+v, %v", rows, err)
	}
}

const entranceHeader = "house,entrance,number,floor,type\n"

// entranceHouse is a house with entrances 1–2 (entrance 1 named "Секція А") and flats 1–4, two in each.
func (e *env) entranceHouse(s *domain.StockService) domain.House {
	e.t.Helper()
	h := e.mkHouse("A", 1, 0)
	rule := domain.PremiseRule{FloorFrom: 1, FloorTo: 1, PerFloor: 2, Type: domain.PremiseApartment, Start: 1, EntranceFrom: 1, EntranceTo: 2}
	_, err := s.Apply(ctx, h.ID, []domain.PremiseRule{rule}, false, domain.Actor{IP: "10.0.0.2"})
	e.must(err)
	es, _ := e.r.Entrances.ByHouse(ctx, h.ID)
	_, err = s.RenameEntrance(ctx, es[0].ID, "Секція А", domain.Actor{IP: "10.0.0.2"})
	e.must(err)
	return h
}

func TestImportEntrances(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	h := e.entranceHouse(s)
	file := entranceHeader + "A,2,1,,\n" + // into entrance 2
		"A,5,99,1,apartment\n" + // a new entrance 5
		"A,СЕКЦІЯ А,3,,\n" + // by name, any case
		"A,під’їзд 2,4,,\n" + // by the default name
		"A,Nowhere,77,1,apartment\n" + // unknown name
		",1,К-9,1,technical\n" + // community premises have no entrances
		"A,51,98,1,apartment\n" + // out of range
		"A,,2,,\n" // empty: keeps
	res, err := s.Import(ctx, []byte(file), true, domain.Actor{IP: "10.0.0.2"})
	e.must(err)
	want := []domain.ImportOutcome{domain.ImportUpdate, domain.ImportCreate, domain.ImportUpdate, domain.ImportUnchanged,
		domain.ImportError, domain.ImportError, domain.ImportError, domain.ImportUnchanged}
	if got := outcomes(res); !slices.Equal(got, want) {
		t.Fatalf("outcomes = %v, want %v", got, want)
	}
	if l := res.Lines[0]; !slices.Equal(l.Changed, []string{"entrance"}) || l.After.EntranceNumber != 2 {
		t.Errorf("line 2 = %+v", l)
	}
	for i, code := range map[int]string{4: "unknown", 5: "invalid", 6: "out_of_range"} {
		if res.Lines[i].Errors["entrance"] != code {
			t.Errorf("line %d errors = %v, want entrance: %s", i+2, res.Lines[i].Errors, code)
		}
	}
	if len(res.NewEntrances) != 1 || res.NewEntrances[0] != (domain.ImportEntrance{HouseID: h.ID, HouseName: "A", Number: 5}) {
		t.Errorf("new entrances = %+v", res.NewEntrances)
	}
	if es, _ := e.r.Entrances.ByHouse(ctx, h.ID); len(es) != 2 {
		t.Fatal("the dry run made an entrance")
	}
	_, err = s.Import(ctx, []byte(file), false, domain.Actor{IP: "10.0.0.2"})
	e.must(err)
	if p, _ := e.premiseByNumber(h.ID, "99"); p.EntranceNumber != 5 || p.EntranceID == nil {
		t.Errorf("premise 99 = %+v", p)
	}
	if p, _ := e.premiseByNumber(h.ID, "1"); p.EntranceNumber != 2 || p.Origin != domain.OriginManual {
		t.Errorf("premise 1 = %+v", p)
	}
	if p, _ := e.premiseByNumber(h.ID, "3"); p.EntranceName != "Секція А" {
		t.Errorf("premise 3 = %+v", p)
	}
}

func TestExportEntranceColumn(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	s := e.stock()
	h := e.entranceHouse(s)
	var buf bytes.Buffer
	e.must(s.Export(ctx, &buf, "en", &h.ID))
	lines := strings.Split(strings.TrimPrefix(buf.String(), "\ufeff"), "\r\n")
	if lines[0] != "house,entrance,number,floor,type,area_total,area_living,rooms,notes" || !strings.HasPrefix(lines[3], "A,2,3,1,") {
		t.Errorf("export = %q", lines)
	}
	var other bytes.Buffer
	e.must(s.Export(ctx, &other, "uk", &e.house.ID))
	if !strings.HasPrefix(strings.Split(other.String(), "\r\n")[1], "1;;1;") {
		t.Errorf("a premise without an entrance = %q", other.String())
	}
	res, err := s.Import(ctx, buf.Bytes(), true, domain.Actor{IP: "10.0.0.2"})
	if err != nil || res.Unchanged != 4 {
		t.Errorf("export read back = %+v, %v", res, err)
	}
}
