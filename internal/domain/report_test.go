package domain_test

import (
	"bytes"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func floor(n int) *int { return &n }

func TestBuildGrid(t *testing.T) {
	legend := []domain.Legend{
		{Tone: domain.ToneDone, Label: "done"}, {Tone: domain.TonePending, Label: "pending"},
		{Tone: domain.ToneNone, Label: "none"},
	}
	g := domain.BuildGrid("House 1", []domain.GridPremise{
		{Number: "10", Floor: floor(3), Entrance: 2, EntranceName: "E2", Tone: domain.ToneDone},
		{Number: "2", Floor: floor(1), Entrance: 1, EntranceName: "E1", Tone: domain.ToneNone},
		{Number: "1", Floor: floor(1), Entrance: 1, EntranceName: "E1", Tone: domain.ToneDone},
		{Number: "9", Floor: floor(3), Entrance: 2, EntranceName: "E2", Tone: domain.ToneNone},
		{Number: "П-1", Floor: floor(-1), Entrance: 0, Tone: domain.ToneNone},
		{Number: "К-2", Tone: domain.ToneDone},
		{Number: "К-10", Tone: domain.ToneNone},
	}, legend)
	if len(g.Entrances) != 3 || g.Entrances[0].Name != "E1" || g.Entrances[1].Name != "E2" || g.Entrances[2].Name != "" {
		t.Fatalf("entrances by number, none last: %+v", g.Entrances)
	}
	// Each entrance spans its own floors, top-down: E1 only floor 1, E2 only floor 3, the rest only -1.
	for i, want := range [][]int{{1}, {3}, {-1}} {
		var floors []int
		for _, f := range g.Entrances[i].Floors {
			floors = append(floors, f.Floor)
		}
		if !equal(floors, want) {
			t.Errorf("entrance %d floors %v, want %v", i, floors, want)
		}
	}
	if c := g.Entrances[0].Floors[0].Cells; len(c) != 2 || c[0].Number != "1" || c[1].Number != "2" {
		t.Errorf("floor 1 of E1: %+v", c)
	}
	if c := g.Entrances[1].Floors[0].Cells; len(c) != 2 || c[0].Number != "9" || c[1].Number != "10" {
		t.Errorf("natural order: %+v", c)
	}
	if len(g.NoFloor) != 2 || g.NoFloor[0].Number != "К-2" || g.NoFloor[1].Number != "К-10" {
		t.Errorf("no floor: %+v", g.NoFloor)
	}
	if g.Premises() != 7 {
		t.Errorf("premises %d", g.Premises())
	}
	// Pending has no cell: dropped; the others counted.
	if len(g.Legend) != 2 || g.Legend[0].Count != 3 || g.Legend[1].Count != 4 {
		t.Errorf("legend %+v", g.Legend)
	}
}

func TestBuildGridGroundFloor(t *testing.T) {
	g := domain.BuildGrid("H", []domain.GridPremise{
		{Number: "1", Floor: floor(0)}, {Number: "2", Floor: floor(2)},
	}, nil)
	var floors []int
	for _, f := range g.Entrances[0].Floors {
		floors = append(floors, f.Floor)
	}
	if want := []int{2, 1, 0}; !equal(floors, want) {
		t.Errorf("floors %v, want %v", floors, want)
	}
}

// Sections of one house differ in height: a low one gets no empty rows of the tall one, and
// a gap inside a section (a technical floor) stays as an empty row.
func TestBuildGridSectionHeights(t *testing.T) {
	g := domain.BuildGrid("H", []domain.GridPremise{
		{Number: "1", Floor: floor(1), Entrance: 1}, {Number: "2", Floor: floor(3), Entrance: 1},
		{Number: "3", Floor: floor(1), Entrance: 2}, {Number: "4", Floor: floor(5), Entrance: 2},
	}, nil)
	for i, want := range [][]int{{3, 2, 1}, {5, 4, 3, 2, 1}} {
		var floors []int
		for _, f := range g.Entrances[i].Floors {
			floors = append(floors, f.Floor)
		}
		if !equal(floors, want) {
			t.Errorf("entrance %d floors %v, want %v", i, floors, want)
		}
	}
}

func equal(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestSortRanking(t *testing.T) {
	rows := []domain.RankRow{
		{Section: "B", Done: 5, Of: 10}, {Section: "A", Done: 10, Of: 20}, {Section: "C", Done: 9, Of: 10},
		{Section: "D", Done: 0, Of: 0}, {Section: "E", Done: 1, Of: 10},
	}
	domain.SortRanking(rows)
	got := ""
	for _, r := range rows {
		got += r.Section
	}
	// Share first (C 90%), then the larger count at the same share (A 10 of 20 before B 5 of 10).
	if got != "CABED" {
		t.Errorf("order %s, want CABED", got)
	}
}

func TestFormatAmount(t *testing.T) {
	for _, c := range []struct {
		lang string
		a    domain.Amount
		want string
	}{
		{"uk", domain.Count(12500), "12\u00a0500"},
		{"en", domain.Count(12500), "12,500"},
		{"uk", domain.Count(-1234), "-1\u00a0234"},
		{"uk", domain.Money(1250050), "12\u00a0500,50\u00a0₴"},
		{"en", domain.Money(1250000), "12,500\u00a0₴"},
		{"uk", domain.Amount{V: 4550, Unit: domain.UnitArea}, "45,5"},
		{"en", domain.Amount{V: 4550, Unit: domain.UnitArea}, "45.5"},
	} {
		if got := domain.FormatAmount(c.lang, "UAH", c.a); got != c.want {
			t.Errorf("%s %+v: %q, want %q", c.lang, c.a, got, c.want)
		}
	}
}

func TestWriteReportCSV(t *testing.T) {
	r := domain.Report{Lang: "uk", Table: &domain.Table{
		Columns: []domain.Column{{Title: "Приміщення"}, {Title: "Внесок", Unit: domain.UnitMoney}, {Title: "Мешканців"}, {Title: "Площа"}},
		Rows: [][]domain.TableCell{
			{domain.TextCell("кв. 1"), domain.AmountCell(domain.Money(250050)), domain.AmountCell(domain.Count(2)),
				domain.AmountCell(domain.Amount{V: 4550, Unit: domain.UnitArea})},
			{{Text: "=cmd", Tone: domain.ToneDone}, domain.AmountCell(domain.Money(-100)), domain.AmountCell(domain.Count(0)), domain.TextCell("")},
		},
	}}
	var b bytes.Buffer
	if err := domain.WriteReportCSV(&b, r); err != nil {
		t.Fatal(err)
	}
	want := "\ufeffПриміщення;Внесок;Мешканців;Площа\r\nкв. 1;2500,50;2;45,50\r\n'=cmd;-1,00;0;\r\n"
	if b.String() != want {
		t.Errorf("uk:\n%q\nwant\n%q", b.String(), want)
	}
	r.Lang = "en"
	b.Reset()
	if err := domain.WriteReportCSV(&b, r); err != nil {
		t.Fatal(err)
	}
	want = "\ufeffПриміщення,Внесок,Мешканців,Площа\r\nкв. 1,2500.50,2,45.50\r\n'=cmd,-1.00,0,\r\n"
	if b.String() != want {
		t.Errorf("en:\n%q\nwant\n%q", b.String(), want)
	}
	// No table: the BOM only.
	b.Reset()
	if err := domain.WriteReportCSV(&b, domain.Report{Lang: "uk"}); err != nil || b.String() != "\ufeff" {
		t.Errorf("empty: %q %v", b.String(), err)
	}
}

func TestToneOption(t *testing.T) {
	if domain.ToneOption(1) != "option-1" || domain.ToneOption(8) != "option-8" || domain.ToneOption(9) != "option-1" || domain.ToneOption(0) != "option-1" {
		t.Error("option tones")
	}
}
