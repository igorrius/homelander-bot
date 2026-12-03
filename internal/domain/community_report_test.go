package domain_test

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/locales"
)

// commReport is a community over three houses and a community premise:
//
//   - house "1": apartments 1–10 (no floors) and parking places П-1…П-3; flat 1 has an active resident, flat 2 two,
//     flat 3 only an application waiting; П-1 has a resident. Flat 1 is owned (verified, 1/1), flat 2 by two
//     co-owners (verified 1/3 + 2/3), flat 3 waits for verification. Flats 1–4 have an area.
//   - house "Е": entrance 1 with flats 1–6 and entrance 2 with flats 7–12 (three floors of two); flats 1 and 7 have
//     a resident; flat 1 is half owned (verified 1/2).
//   - house "S": flats 1, 2 (a section of two: folded at the open level); flat 1 has a resident.
//   - the community premise "К-1" (non-residential).
//
// Residents and owners carry a distinctive name and phone that must never show.
type commReport struct {
	*propEnv
	svc    *domain.CommunityReportService
	he, hs domain.House
}

const ownerSecret = "Zakhariia Ownerenko"

func newCommReport(t *testing.T) *commReport {
	t.Helper()
	p := newProp(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	p.must(err)
	c := &commReport{propEnv: p, svc: &domain.CommunityReportService{R: p.r, Now: p.clock.Now, Modules: p.mods, I18n: tr, Location: time.UTC}}
	c.he = p.reportHouse("Е", 2, 3, 2)
	c.hs = p.mkHouse("S", 1, 2)
	for _, n := range []string{"П-1", "П-2", "П-3"} {
		p.mkPremise(p.house.ID, n, domain.PremiseParking, nil)
	}
	p.mkPremise(0, "К-1", domain.PremiseNonresidential, nil)
	for i, n := range []int{1, 2, 3, 4} {
		pr, err := p.r.Premises.Get(ctx, p.apt(p.house, n))
		p.must(err)
		pr.AreaTotal, pr.AreaLiving = ptr(int64(4550+i*100)), ptr(int64(3000))
		p.must(p.r.Premises.Update(ctx, &pr))
	}
	live := func(phone string, premise int64, mod ...func(*domain.User)) {
		u := p.mkUser(phone, append([]func(*domain.User){func(u *domain.User) { u.FirstName, u.LastName = secretName, "Secretenko" }}, mod...)...)
		p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: premise, StatusID: p.owner.ID}))
	}
	pending := func(u *domain.User) { u.Status = domain.StatusPendingApproval }
	live(secretPhone, p.apt(p.house, 1))
	live("+380509990002", p.apt(p.house, 2))
	live("+380509990003", p.apt(p.house, 2))
	live("+380509990004", p.apt(p.house, 3), pending)
	live("+380509990005", c.premise(p.house, "П-1"))
	live("+380509990006", p.apt(c.he, 1))
	live("+380509990007", p.apt(c.he, 7))
	live("+380509990008", p.apt(c.hs, 1))
	p.verified(1, ownerSecret, domain.Share{Num: 1, Den: 1}, "2020-01-01")
	p.verified(2, ownerSecret+" Jr", domain.Share{Num: 1, Den: 3}, "2020-01-01")
	p.verified(2, "Another Owner", domain.Share{Num: 2, Den: 3}, "2020-01-01")
	p.own(3, "Pending Owner", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	o, err := p.s.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: p.apt(c.he, 1), NewOwner: &domain.OwnerInput{Name: ptrOf("Half Owner")},
		Share: &domain.Share{Num: 1, Den: 2}, ValidFrom: ptrOf("2020-01-01")}, p.a)
	p.must(err)
	_, err = p.s.Upload(ctx, domain.UploadInput{PremiseID: p.apt(c.he, 1), Kind: domain.DocExtract, FileName: "e.pdf", Data: pdfBytes,
		OwnershipIDs: []int64{o.ID}}, p.a)
	p.must(err)
	_, err = p.s.VerifyOwnership(ctx, o.ID, p.a)
	p.must(err)
	return c
}

// premise is the id of premise number n of h.
func (c *commReport) premise(h domain.House, n string) int64 {
	c.t.Helper()
	ps, err := c.r.Premises.ByHouse(ctx, h.ID)
	c.must(err)
	for _, p := range ps {
		if p.Number == n {
			return p.ID
		}
	}
	c.t.Fatalf("no premise %s", n)
	return 0
}

func (c *commReport) build(kind domain.ReportKind, level domain.ReportLevel, lang string) domain.Report {
	c.t.Helper()
	r, err := c.svc.Build(ctx, kind, level, lang)
	c.must(err)
	return r
}

// noPeople fails when the report names anyone or shows a phone.
func noPeople(t *testing.T, r domain.Report) {
	t.Helper()
	b, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{secretName, "Secretenko", secretPhone, "509990", "Zakhariia", "Ownerenko", "Another Owner", "Half Owner", "Pending Owner"} {
		if strings.Contains(string(b), s) {
			t.Errorf("%s %s report shows %q", r.Kind, r.Level, s)
		}
	}
}

func commRows(r domain.Report) map[string][3]any {
	out := map[string][3]any{}
	if r.Ranking == nil {
		return out
	}
	for _, x := range r.Ranking.Rows {
		out[x.Section] = [3]any{x.Done, x.Of, x.Note}
	}
	return out
}

func TestRegisterReportOpen(t *testing.T) {
	c := newCommReport(t)
	r := c.build(domain.ReportRegister, domain.ReportOpen, "uk")
	noPeople(t, r)
	if r.Kind != domain.ReportRegister || r.Title != "Реєстр власності" || r.Subtitle != "Будинків: 3 · приміщень: 28" {
		t.Errorf("head = %q %q %q", r.Kind, r.Title, r.Subtitle)
	}
	if len(r.Grids) != 0 || r.Table != nil {
		t.Errorf("open level has a grid or a table: %d grids, table %v", len(r.Grids), r.Table != nil)
	}
	kpis := map[string]string{}
	for _, k := range r.KPIs {
		of := ""
		if k.Of != nil {
			of = "/" + domain.FormatAmount("uk", "", *k.Of)
		}
		kpis[k.Label] = domain.FormatAmount("uk", "", k.Value) + of
	}
	want := map[string]string{"Приміщення": "28", "Власність підтверджено": "3/28", "Чекають перевірки": "1", "Площа відома": "4/28"}
	if len(kpis) != len(want) {
		t.Errorf("KPIs = %v", kpis)
	}
	for k, v := range want {
		if kpis[k] != v {
			t.Errorf("KPI %q = %q, want %q", k, kpis[k], v)
		}
	}
	if r.Donut == nil || len(r.Donut.Parts) != 3 || r.Donut.Parts[0].Value != 3 || r.Donut.Parts[1].Value != 1 || r.Donut.Parts[2].Value != 24 {
		t.Errorf("donut = %+v", r.Donut)
	}
	rows := commRows(r)
	if r.Ranking.Title != "Власність підтверджено: за будинками й під'їздами" || len(rows) != 4 {
		t.Fatalf("ranking = %q %v", r.Ranking.Title, rows)
	}
	// House 1: 13 premises, 2 verified, 1 waiting; entrance 1 of Е: 6, 1 verified; S (2) and К-1 (1) fold into Others (3).
	for name, w := range map[string][3]any{"1": {2, 13, "чекають перевірки: 1"}, "Е, під'їзд 1": {1, 6, ""}, "Е, під'їзд 2": {0, 6, ""},
		"Інші": {0, 3, ""}} {
		if rows[name] != w {
			t.Errorf("row %q = %v, want %v", name, rows[name], w)
		}
	}
	if last := r.Ranking.Rows[len(r.Ranking.Rows)-1]; last.Section != "Інші" {
		t.Errorf("Others is not last: %+v", r.Ranking.Rows)
	}
	if len(r.Bars) != 1 || len(r.Bars[0].Rows) != 3 || r.Bars[0].Rows[0].Label != "Квартири" || r.Bars[0].Rows[0].Value != 24 ||
		r.Bars[0].Rows[1].Label != "Нежитлові" || r.Bars[0].Rows[1].Value != 1 || r.Bars[0].Rows[2].Value != 3 {
		t.Errorf("bars = %+v", r.Bars)
	}
	facts := map[string]string{}
	for _, f := range r.Facts.Rows {
		facts[f.Label] = f.Value
	}
	if facts["Загальна площа"] != "188 м²" || facts["Житлова площа"] != "120 м²" || facts["Площа відома для"] != "4 з 28" || facts["Площі немає"] != "24" {
		t.Errorf("facts = %v", facts)
	}
	notes := strings.Join(r.Notes, "\n")
	if !strings.Contains(notes, "лише у звіті для адміністраторів") || !strings.Contains(notes, "«Інших»") {
		t.Errorf("notes = %q", notes)
	}
}

func TestRegisterReportClosed(t *testing.T) {
	c := newCommReport(t)
	r := c.build(domain.ReportRegister, domain.ReportClosed, "en")
	noPeople(t, r)
	if r.Title != "Register of ownership" {
		t.Errorf("title = %q", r.Title)
	}
	rows := commRows(r)
	// The closed level shows every section on its own.
	if rows["S"] != [3]any{0, 2, ""} || rows["Community premises"] != [3]any{0, 1, ""} || rows["Others"] != [3]any{} {
		t.Errorf("closed ranking = %v", rows)
	}
	if len(r.Grids) != 4 || r.Grids[0].Title != "1" || r.Grids[3].Title != "Community premises" {
		t.Fatalf("grids = %d", len(r.Grids))
	}
	legend := map[domain.Tone]int{}
	for _, g := range r.Grids {
		for _, l := range g.Legend {
			legend[l.Tone] += l.Count
		}
	}
	if legend[domain.ToneDone] != 3 || legend[domain.TonePending] != 1 || legend[domain.ToneNone] != 24 {
		t.Errorf("legend = %v", legend)
	}
	// Houses in their order (by name: "1", "S", "Е"), the community premises last.
	if g := r.Grids[2]; g.Title != "Е" || len(g.Entrances) != 2 || g.Entrances[0].Name != "Entrance 1" || len(g.Entrances[0].Floors) != 3 {
		t.Errorf("Е grid = %+v", g)
	}
	tb := r.Table
	if tb == nil || len(tb.Rows) != 28 {
		t.Fatalf("table = %+v", tb)
	}
	cols := []string{}
	for _, col := range tb.Columns {
		cols = append(cols, col.Title)
	}
	if strings.Join(cols, "|") != "Premise|Area, m²|Ownership|Verified owners|Shares" {
		t.Errorf("columns = %v", cols)
	}
	byLabel := map[string][]domain.TableCell{}
	for _, row := range tb.Rows {
		byLabel[row[0].Text] = row
	}
	cell := func(c domain.TableCell) string {
		if c.Amount != nil {
			return domain.FormatAmount("en", "", *c.Amount)
		}
		return c.Text
	}
	for label, want := range map[string]string{
		"1, apt 1":    "45.5|Verified|1|1/1",
		"1, apt 2":    "46.5|Verified|2|1/1",
		"1, apt 3":    "47.5|Awaiting verification||—",
		"1, apt 5":    "|No records||—",
		"Е, apt 1":    "|Verified|1|1/2",
		"1, parking П-1": "|No records||—",
	} {
		row, ok := byLabel[label]
		if !ok {
			t.Errorf("no row %q in %v", label, keys(byLabel))
			continue
		}
		got := cell(row[1]) + "|" + cell(row[2]) + "|" + cell(row[3]) + "|" + cell(row[4])
		if got != want {
			t.Errorf("row %q = %q, want %q", label, got, want)
		}
	}
	if byLabel["Е, apt 1"][4].Tone != domain.TonePartial || byLabel["1, apt 2"][4].Tone != domain.ToneDone {
		t.Errorf("shares tones = %v %v", byLabel["Е, apt 1"][4].Tone, byLabel["1, apt 2"][4].Tone)
	}
	// Houses in their order, the community premise last, numbers naturally.
	if tb.Rows[0][0].Text != "1, apt 1" || tb.Rows[1][0].Text != "1, apt 2" || tb.Rows[9][0].Text != "1, apt 10" || tb.Rows[13][0].Text != "S, apt 1" || tb.Rows[27][0].Text != "Community premises, unit К-1" {
			t.Errorf("order: %q %q %q %q %q", tb.Rows[0][0].Text, tb.Rows[1][0].Text, tb.Rows[9][0].Text, tb.Rows[13][0].Text, tb.Rows[27][0].Text)
	}
	if !strings.Contains(strings.Join(r.Notes, "\n"), "Shares") {
		t.Errorf("notes = %v", r.Notes)
	}
}

func keys[V any](m map[string]V) []string {
	out := []string{}
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestCoverageReportOpen(t *testing.T) {
	c := newCommReport(t)
	r := c.build(domain.ReportCoverage, domain.ReportOpen, "uk")
	noPeople(t, r)
	if r.Title != "Хто в Homelander" || r.Subtitle != "Будинків: 3 · квартир: 24" {
		t.Errorf("head = %q %q", r.Title, r.Subtitle)
	}
	if len(r.Grids) != 0 || r.Table != nil {
		t.Errorf("open level has a grid or a table")
	}
	// Eight residents in all (the parking place's included).
	if len(r.KPIs) != 2 || r.KPIs[0].Label != "Квартири з мешканцями" || r.KPIs[0].Value.V != 6 || r.KPIs[0].Of.V != 24 ||
		r.KPIs[1].Label != "Мешканців зареєстровано" || r.KPIs[1].Value.V != 8 {
		t.Errorf("KPIs = %+v", r.KPIs)
	}
	// An application counts, as in house statistics; the open donut does not tell it apart.
	if r.Donut == nil || r.Donut.Center != "25%" || len(r.Donut.Parts) != 2 || r.Donut.Parts[0].Value != 6 || r.Donut.Parts[1].Value != 18 {
		t.Errorf("donut = %+v", r.Donut)
	}
	rows := commRows(r)
	// S has two apartments: folded, and Others of two is left out.
	if len(rows) != 3 || rows["1"] != [3]any{3, 10, ""} || rows["Е, під'їзд 1"] != [3]any{1, 6, ""} || rows["Е, під'їзд 2"] != [3]any{1, 6, ""} {
		t.Errorf("ranking = %v", rows)
	}
	if r.Ranking.Title != "Квартири з мешканцями: за будинками й під'їздами" {
		t.Errorf("ranking title = %q", r.Ranking.Title)
	}
	// Parking (three places) shows; the one non-residential premise would point at itself: left out.
	if r.Facts == nil || len(r.Facts.Rows) != 1 || r.Facts.Rows[0] != (domain.Fact{Label: "Машиномісця", Value: "1 з 3"}) {
		t.Errorf("facts = %+v", r.Facts)
	}
	notes := strings.Join(r.Notes, "\n")
	if !strings.Contains(notes, "лише у звіті для адміністраторів") || !strings.Contains(notes, "«Інших»") || !strings.Contains(notes, "статистиці будинку") {
		t.Errorf("notes = %q", notes)
	}
}

func TestCoverageReportClosed(t *testing.T) {
	c := newCommReport(t)
	r := c.build(domain.ReportCoverage, domain.ReportClosed, "en")
	noPeople(t, r)
	if len(r.KPIs) != 3 || r.KPIs[2].Label != "Applications waiting" || r.KPIs[2].Value.V != 1 {
		t.Errorf("KPIs = %+v", r.KPIs)
	}
	if r.Donut.Center != "25%" || len(r.Donut.Parts) != 3 || r.Donut.Parts[0].Value != 5 || r.Donut.Parts[1].Value != 1 || r.Donut.Parts[2].Value != 18 {
		t.Errorf("donut = %+v", r.Donut)
	}
	if rows := commRows(r); rows["S"] != [3]any{1, 2, ""} {
		t.Errorf("closed ranking = %v", rows)
	}
	if r.Facts == nil || len(r.Facts.Rows) != 2 || r.Facts.Rows[0].Label != "Non-residential" || r.Facts.Rows[0].Value != "0 of 1" {
		t.Errorf("facts = %+v", r.Facts)
	}
	// Apartments only: house 1's parking places are not in the grid or the table.
	if len(r.Grids) != 3 {
		t.Fatalf("grids = %d", len(r.Grids))
	}
	tones := map[domain.Tone]int{}
	for _, g := range r.Grids {
		for _, l := range g.Legend {
			tones[l.Tone] += l.Count
		}
	}
	if tones[domain.ToneDone] != 5 || tones[domain.TonePending] != 1 || tones[domain.ToneNone] != 18 {
		t.Errorf("grid tones = %v", tones)
	}
	if r.Table == nil || len(r.Table.Rows) != 24 || r.Table.Columns[1].Title != "Residents" || r.Table.Columns[2].Title != "Applications waiting" {
		t.Fatalf("table = %+v", r.Table)
	}
	row := func(label string) []domain.TableCell {
		for _, x := range r.Table.Rows {
			if x[0].Text == label {
				return x
			}
		}
		t.Fatalf("no row %q", label)
		return nil
	}
	if x := row("1, apt 2"); x[1].Amount.V != 2 || x[1].Tone != domain.ToneDone || x[2].Amount != nil {
		t.Errorf("apt 2 = %+v", x)
	}
	if x := row("1, apt 3"); x[1].Amount.V != 0 || x[2].Amount == nil || x[2].Amount.V != 1 || x[2].Tone != domain.TonePending {
		t.Errorf("apt 3 = %+v", x)
	}
}

func TestCommunityReportPropertyOff(t *testing.T) {
	c := newCommReport(t)
	if ks, err := c.svc.Kinds(ctx); err != nil || len(ks) != 2 {
		t.Fatalf("kinds on = %v %v", ks, err)
	}
	sum, err := c.svc.Summary(ctx)
	c.must(err)
	if sum.Coverage != (domain.CoverageCounts{Apartments: true, Premises: 24, Covered: 6}) || sum.Register == nil ||
		*sum.Register != (domain.RegisterCounts{Premises: 28, Verified: 3, Pending: 1, None: 24}) {
		t.Errorf("summary = %+v %+v", sum.Coverage, sum.Register)
	}
	_, err = c.mods.SetEnabled(ctx, domain.PropertyCode, false, c.a)
	c.must(err)
	if _, err := c.svc.Build(ctx, domain.ReportRegister, domain.ReportOpen, "uk"); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("register with Property off = %v", err)
	}
	if ks, _ := c.svc.Kinds(ctx); len(ks) != 1 || ks[0] != domain.ReportCoverage {
		t.Errorf("kinds off = %v", ks)
	}
	if sum, _ := c.svc.Summary(ctx); sum.Register != nil || sum.Coverage.Covered != 6 {
		t.Errorf("summary off = %+v", sum)
	}
	if r := c.build(domain.ReportCoverage, domain.ReportClosed, "uk"); r.Table == nil {
		t.Error("coverage needs no Property")
	}
	if _, err := c.svc.Build(ctx, "poll", domain.ReportOpen, "uk"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown kind = %v", err)
	}
}

func TestCommunityReportExported(t *testing.T) {
	c := newCommReport(t)
	c.must(c.svc.ReportExported(ctx, c.a, domain.ReportRegister, domain.ReportOpen, "pdf"))
	if n := c.auditCount(domain.ActReportExported); n != 0 {
		t.Errorf("open download audited: %d", n)
	}
	c.must(c.svc.ReportExported(ctx, c.a, domain.ReportCoverage, domain.ReportClosed, "csv"))
	if d := c.details(domain.ActReportExported); d["kind"] != "coverage" || d["level"] != "closed" || d["format"] != "csv" {
		t.Errorf("details = %v", d)
	}
}

// A community without apartments counts every premise.
func TestCoverageWithoutApartments(t *testing.T) {
	p := newProp(t)
	tr, _ := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	svc := &domain.CommunityReportService{R: p.r, Now: p.clock.Now, Modules: p.mods, I18n: tr}
	ps, err := p.r.Premises.ByHouse(ctx, p.house.ID)
	p.must(err)
	for _, x := range ps {
		x.Type = domain.PremiseParking
		p.must(p.r.Premises.Update(ctx, &x))
	}
	r, err := svc.Build(ctx, domain.ReportCoverage, domain.ReportOpen, "en")
	p.must(err)
	if r.KPIs[0].Label != "Premises with residents" || r.KPIs[0].Of.V != 10 || r.Facts != nil ||
		!strings.Contains(strings.Join(r.Notes, " "), "no apartments") {
		t.Errorf("report = %+v %+v %v", r.KPIs, r.Facts, r.Notes)
	}
}
