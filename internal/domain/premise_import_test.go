package domain_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func parse(t *testing.T, s string) []domain.ImportRow {
	t.Helper()
	rows, err := domain.ParsePremiseCSV([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func val[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

func TestParseImportCommaPoint(t *testing.T) {
	rows := parse(t, "house,number,floor,type,area_total,area_living,rooms,notes\n"+
		"Section 1,12,3,apartment,45.5,30,2,\"facing the street, quiet\"\n\n"+
		"Section 1,П-1,-1,parking,13.25,,,\n")
	if len(rows) != 2 {
		t.Fatalf("rows = %+v", rows)
	}
	r := rows[0]
	if r.Line != 2 || r.House != "Section 1" || r.Number != "12" || val(r.Floor) != 3 || val(r.Type) != domain.PremiseApartment ||
		val(r.AreaTotal) != int64(4550) || val(r.AreaLiving) != int64(3000) || val(r.Rooms) != 2 || val(r.Notes) != "facing the street, quiet" || len(r.Errors) != 0 {
		t.Errorf("row 1 = %+v", r)
	}
	r = rows[1]
	if r.Line != 4 || val(r.Floor) != -1 || val(r.AreaTotal) != int64(1325) || r.AreaLiving != nil || r.Rooms != nil || r.Notes != nil {
		t.Errorf("row 2 = %+v", r)
	}
}

func TestParseImportSemicolonDecimalComma(t *testing.T) {
	rows := parse(t, "\ufeffhouse;number;area_total;area_living\nA;1;45,5;\"30,25\"\nA;2;1 234,5;\n")
	if val(rows[0].AreaTotal) != int64(4550) || val(rows[0].AreaLiving) != int64(3025) || val(rows[1].AreaTotal) != int64(123450) {
		t.Errorf("rows = %+v %+v", rows[0], rows[1])
	}
	if rows[0].Floor != nil || rows[0].Type != nil {
		t.Errorf("missing columns read as values: %+v", rows[0])
	}
}

func TestParseImportWindows1251Semicolon(t *testing.T) {
	text := "Будинок;Номер;Поверх;Тип;Загальна площа\nСекція 2;45;3;квартира;52,3\n"
	data, err := charmap.Windows1251.NewEncoder().Bytes([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	rows, err := domain.ParsePremiseCSV(data)
	if err != nil || len(rows) != 1 || rows[0].House != "Секція 2" || val(rows[0].Type) != domain.PremiseApartment || val(rows[0].AreaTotal) != int64(5230) {
		t.Fatalf("rows = %+v, %v", rows, err)
	}
}

func TestParseImportUkrainianHeaderAndTypes(t *testing.T) {
	rows := parse(t, "БУДИНОК;номер;тип;житлова площа;кімнати;примітки\nА;Н-1;Нежитлове;;;вітрина\nА;П-2;паркомісце;;;\nА;К-1;комора;;;\nА;Т-1;технічне;;;\n")
	want := []domain.PremiseType{domain.PremiseNonresidential, domain.PremiseParking, domain.PremiseStorage, domain.PremiseTechnical}
	for i, w := range want {
		if val(rows[i].Type) != w || len(rows[i].Errors) != 0 {
			t.Errorf("row %d = %+v", i, rows[i])
		}
	}
	if val(rows[0].Notes) != "вітрина" {
		t.Errorf("notes = %v", val(rows[0].Notes))
	}
}

func TestParseImportCellErrors(t *testing.T) {
	rows := parse(t, "number,floor,type,area_total,area_living,rooms\n1,-201,garage,abc,45.555,x\n2,201,apartment,0,,51\n3,−2,apartment,,,\n")
	want := map[string]string{"floor": "out_of_range", "type": "invalid", "areaTotal": "invalid", "areaLiving": "invalid", "rooms": "invalid"}
	for k, v := range want {
		if rows[0].Errors[k] != v {
			t.Errorf("row 1 %s = %q, want %q (%v)", k, rows[0].Errors[k], v, rows[0].Errors)
		}
	}
	for k, v := range map[string]string{"floor": "out_of_range", "areaTotal": "out_of_range", "rooms": "out_of_range"} {
		if rows[1].Errors[k] != v {
			t.Errorf("row 2 %s = %q, want %q", k, rows[1].Errors[k], v)
		}
	}
	if val(rows[2].Floor) != -2 || len(rows[2].Errors) != 0 {
		t.Errorf("unicode minus: %+v", rows[2])
	}
}

func TestParseImportFileErrors(t *testing.T) {
	many := "number\n" + strings.Repeat("1\n", 5001)
	for name, tc := range map[string]struct{ data, code string }{
		"empty":       {"", "empty"},
		"blank":       {"\n\n", "empty"},
		"header only": {"house,number\n", "empty"},
		"no number":   {"house,floor\nA,1\n", "columns"},
		"too many":    {many, "too_many_rows"},
	} {
		_, err := domain.ParsePremiseCSV([]byte(tc.data))
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields["file"] != tc.code {
			t.Errorf("%s: %v, want file: %s", name, err, tc.code)
		}
	}
}

func TestWriteParseRoundTrip(t *testing.T) {
	ps := []domain.Premise{
		{HouseID: 1, Number: "12", Floor: ptr(3), Type: domain.PremiseApartment, AreaTotal: ptr(int64(4550)), AreaLiving: ptr(int64(3025)),
			Rooms: ptr(2), Notes: "facing the street; quiet, sunny"},
		{Number: "К-1", Type: domain.PremiseTechnical},
		{HouseID: 2, Number: "П-1", Floor: ptr(-1), Type: domain.PremiseParking, AreaTotal: ptr(int64(123456))},
	}
	names := map[int64]string{1: "Секція 1", 2: "Section, two"}
	for _, lang := range []string{"uk", "en"} {
		var buf bytes.Buffer
		if err := domain.WritePremiseCSV(&buf, lang, ps, names); err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(buf.Bytes(), []byte("\ufeff")) {
			t.Errorf("%s: no BOM", lang)
		}
		if lang == "uk" && !strings.Contains(buf.String(), "45,5") {
			t.Errorf("uk: no decimal comma in %s", buf.String())
		}
		rows := parse(t, buf.String())
		if len(rows) != 3 {
			t.Fatalf("%s: rows = %+v", lang, rows)
		}
		for i, p := range ps {
			r := rows[i]
			notes := ""
			if r.Notes != nil {
				notes = *r.Notes
			}
			if r.House != names[p.HouseID] || r.Number != p.Number || val(r.Floor) != val(p.Floor) || val(r.Type) != p.Type ||
				val(r.AreaTotal) != val(p.AreaTotal) || val(r.AreaLiving) != val(p.AreaLiving) || val(r.Rooms) != val(p.Rooms) ||
				notes != p.Notes || len(r.Errors) != 0 {
				t.Errorf("%s row %d = %+v, want %+v", lang, i, r, p)
			}
		}
	}
}

func TestParseEntranceColumn(t *testing.T) {
	rows := parse(t, "Будинок;Під’їзд;Номер\nА;2;5\nА;;6\n")
	if len(rows) != 2 || rows[0].Entrance != "2" || rows[1].Entrance != "" {
		t.Errorf("rows = %+v", rows)
	}
}
