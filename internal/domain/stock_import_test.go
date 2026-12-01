package domain_test

import (
	"bytes"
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
