package domain

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// MaxImportRows is how many data lines one import file may have.
const MaxImportRows = 5000

// ImportRow is one data line of an import file as read, before it is matched
// with the stock. A nil field is an empty cell (or a missing column).
type ImportRow struct {
	Line  int // line in the file; the header is line 1
	House string
	// Entrance is the entrance cell as typed: a number or a name ("" = keep).
	Entrance   string
	Number     string
	Floor      *int
	Type       *PremiseType
	AreaTotal  *int64 // hundredths of m²
	AreaLiving *int64
	Rooms      *int
	Notes      *string
	// Errors are the cells that could not be read: field → invalid | out_of_range.
	Errors map[string]string
}

// The import's columns, by the API's field names.
const (
	colHouse      = "house"
	colEntrance   = "entrance"
	colNumber     = "number"
	colFloor      = "floor"
	colType       = "type"
	colAreaTotal  = "areaTotal"
	colAreaLiving = "areaLiving"
	colRooms      = "rooms"
	colNotes      = "notes"
)

var importColumns = []string{colHouse, colEntrance, colNumber, colFloor, colType, colAreaTotal, colAreaLiving, colRooms, colNotes}

// columnHeaders are the header names the export writes, by language; any of
// them (and the aliases) is read back, in any case.
var columnHeaders = map[string]map[string]string{
	"en": {colHouse: "house", colEntrance: "entrance", colNumber: "number", colFloor: "floor", colType: "type", colAreaTotal: "area_total",
		colAreaLiving: "area_living", colRooms: "rooms", colNotes: "notes"},
	"uk": {colHouse: "будинок", colEntrance: "під'їзд", colNumber: "номер", colFloor: "поверх", colType: "тип", colAreaTotal: "загальна площа",
		colAreaLiving: "житлова площа", colRooms: "кімнати", colNotes: "примітки"},
}

var headerAliases = map[string]string{
	"area total": colAreaTotal, "total area": colAreaTotal, "area living": colAreaLiving, "living area": colAreaLiving,
	"секція": colHouse, "кількість кімнат": colRooms, "підїзд": colEntrance, "entrance number": colEntrance, "номер під'їзду": colEntrance, "загальна": colAreaTotal, "житлова": colAreaLiving,
}

// typeNames are the type names the export writes, by language.
var typeNames = map[string]map[PremiseType]string{
	"en": {PremiseApartment: "apartment", PremiseNonresidential: "nonresidential", PremiseTechnical: "technical",
		PremiseParking: "parking", PremiseStorage: "storage"},
	"uk": {PremiseApartment: "квартира", PremiseNonresidential: "нежитлове", PremiseTechnical: "технічне",
		PremiseParking: "паркомісце", PremiseStorage: "комора"},
}

var typeAliases = map[string]PremiseType{
	"non-residential": PremiseNonresidential, "commercial": PremiseNonresidential, "нежитлове приміщення": PremiseNonresidential,
	"технічне приміщення": PremiseTechnical, "паркувальне місце": PremiseParking, "машиномісце": PremiseParking,
	"кладова": PremiseStorage, "кв": PremiseApartment, "кв.": PremiseApartment,
}

// apostrophes are the ways people type the Ukrainian apostrophe ("під’їзд").
var apostrophes = strings.NewReplacer("’", "'", "ʼ", "'", "`", "'", "‘", "'", "′", "'")

func normHeader(s string) string {
	return normText(strings.ReplaceAll(s, "_", " "))
}

// normText lower-cases s, folds apostrophes and collapses spaces.
func normText(s string) string {
	return strings.Join(strings.Fields(apostrophes.Replace(strings.ToLower(strings.TrimSpace(s)))), " ")
}

func headerColumn(h string) (string, bool) {
	h = normHeader(h)
	for _, names := range columnHeaders {
		for col, name := range names {
			if normHeader(name) == h {
				return col, true
			}
		}
	}
	col, ok := headerAliases[h]
	return col, ok
}

func parseType(s string) (PremiseType, bool) {
	s = strings.ToLower(strings.TrimSpace(s))
	if t := PremiseType(s); t.Valid() {
		return t, true
	}
	for _, names := range typeNames {
		for t, name := range names {
			if name == s {
				return t, true
			}
		}
	}
	t, ok := typeAliases[s]
	return t, ok
}

var areaPattern = regexp.MustCompile(`^(\d+)(?:\.(\d{1,2}))?$`)

// parseArea reads "45,5", "45.50" or "1 234,5" as hundredths of m².
func parseArea(s string) (int64, string) {
	s = strings.Map(func(r rune) rune {
		switch r {
		case ' ', ' ', ' ':
			return -1
		case ',':
			return '.'
		}
		return r
	}, s)
	m := areaPattern.FindStringSubmatch(s)
	if m == nil || len(m[1]) > 9 {
		return 0, "invalid"
	}
	whole, _ := strconv.ParseInt(m[1], 10, 64)
	frac, _ := strconv.ParseInt((m[2] + "00")[:2], 10, 64)
	v := whole*100 + frac
	if v <= 0 || v > MaxPremiseArea {
		return v, "out_of_range"
	}
	return v, ""
}

// parseInt reads an integer, accepting the Unicode minus sign.
func parseInt(s string) (int, bool) {
	n, err := strconv.Atoi(strings.ReplaceAll(s, "−", "-"))
	return n, err == nil
}

// readCSV turns the bytes into text (UTF-8, falling back to windows-1251) and
// a reader with the separator the first line uses: a comma, a semicolon or a
// tab (cells copied from a spreadsheet).
func readCSV(data []byte) *csv.Reader {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	if !utf8.Valid(data) {
		if dec, err := charmap.Windows1251.NewDecoder().Bytes(data); err == nil {
			data = dec
		}
	}
	first, _, _ := bytes.Cut(data, []byte("\n"))
	r := csv.NewReader(bytes.NewReader(data))
	semi, comma, tab := bytes.Count(first, []byte(";")), bytes.Count(first, []byte(",")), bytes.Count(first, []byte("\t"))
	switch {
	case tab > semi && tab > comma: // cells copied from a spreadsheet
		r.Comma = '\t'
	case semi > comma:
		r.Comma = ';'
	}
	// Leading spaces are trimmed, but not with tabs: that would swallow the empty cells between them.
	r.LazyQuotes, r.FieldsPerRecord, r.TrimLeadingSpace = true, -1, r.Comma != '\t'
	return r
}

func fileError(code string) error { return &ValidationError{Fields: map[string]string{"file": code}} }

// ParsePremiseCSV reads an import file: comma or semicolon separated, decimal
// comma or point, UTF-8 (with or without a BOM) or windows-1251, header names
// in English or Ukrainian. A file without data lines is "file: empty", one
// without a number column "file: columns", one with more than MaxImportRows
// data lines "file: too_many_rows". Cells that cannot be read are reported on
// their row, not as a file error.
func ParsePremiseCSV(data []byte) ([]ImportRow, error) {
	r := readCSV(data)
	header, err := r.Read()
	if errors.Is(err, io.EOF) {
		return nil, fileError("empty")
	} else if err != nil {
		return nil, fileError("invalid")
	}
	cols := map[string]int{}
	for i, h := range header {
		if col, ok := headerColumn(h); ok {
			if _, dup := cols[col]; !dup {
				cols[col] = i
			}
		}
	}
	if _, ok := cols[colNumber]; !ok {
		return nil, fileError("columns")
	}
	var out []ImportRow
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return nil, fileError("invalid")
		}
		line, _ := r.FieldPos(0)
		cell := func(col string) string {
			if i, ok := cols[col]; ok && i < len(rec) {
				return strings.TrimSpace(rec[i])
			}
			return ""
		}
		blank := true
		for _, c := range rec {
			blank = blank && strings.TrimSpace(c) == ""
		}
		if blank {
			continue
		}
		if len(out) == MaxImportRows {
			return nil, fileError("too_many_rows")
		}
		out = append(out, parseRow(line, cell))
	}
	if len(out) == 0 {
		return nil, fileError("empty")
	}
	return out, nil
}

func parseRow(line int, cell func(string) string) ImportRow {
	row := ImportRow{Line: line, House: cell(colHouse), Entrance: cell(colEntrance), Number: cell(colNumber), Errors: map[string]string{}}
	if s := cell(colFloor); s != "" {
		f, ok := parseInt(s)
		switch {
		case !ok:
			row.Errors[colFloor] = "invalid"
		case !validFloor(&f):
			row.Errors[colFloor] = "out_of_range"
		default:
			row.Floor = &f
		}
	}
	if s := cell(colType); s != "" {
		if t, ok := parseType(s); ok {
			row.Type = &t
		} else {
			row.Errors[colType] = "invalid"
		}
	}
	for col, dst := range map[string]**int64{colAreaTotal: &row.AreaTotal, colAreaLiving: &row.AreaLiving} {
		if s := cell(col); s != "" {
			if v, problem := parseArea(s); problem != "" {
				row.Errors[col] = problem
			} else {
				*dst = &v
			}
		}
	}
	if s := cell(colRooms); s != "" {
		n, ok := parseInt(s)
		switch {
		case !ok:
			row.Errors[colRooms] = "invalid"
		case n < 0 || n > MaxPremiseRooms:
			row.Errors[colRooms] = "out_of_range"
		default:
			row.Rooms = &n
		}
	}
	if s := cell(colNotes); s != "" {
		row.Notes = &s
	}
	return row
}

// csvLang is "uk" or "en": the languages the export is written in.
func csvLang(lang string) string {
	if lang == "uk" {
		return lang
	}
	return "en"
}

// formatArea writes hundredths of m² with the language's decimal separator.
func formatArea(a *int64, lang string) string {
	if a == nil {
		return ""
	}
	s := SquareMetres(*a)
	if lang == "uk" {
		s = strings.Replace(s, ".", ",", 1)
	}
	return s
}

// WritePremiseCSV writes premises as an import file in lang: Ukrainian uses
// semicolons, a decimal comma and Ukrainian headers and type names (what Excel
// expects in a Ukrainian locale); any other language commas, a point and
// English names. UTF-8 with a BOM so Excel reads Cyrillic. Community premises
// have an empty house.
func WritePremiseCSV(w io.Writer, lang string, ps []Premise, houseNames map[int64]string) error {
	lang = csvLang(lang)
	cw, err := NewCSV(w, lang)
	if err != nil {
		return err
	}
	header := make([]string, len(importColumns))
	for i, c := range importColumns {
		header[i] = columnHeaders[lang][c]
	}
	if err := cw.Write(header); err != nil {
		return err
	}
	for _, p := range ps {
		floor, rooms := "", ""
		if p.Floor != nil {
			floor = strconv.Itoa(*p.Floor)
		}
		if p.Rooms != nil {
			rooms = strconv.Itoa(*p.Rooms)
		}
		entrance := ""
		if p.EntranceNumber != 0 {
			entrance = strconv.Itoa(p.EntranceNumber)
		}
		if err := cw.Write([]string{houseNames[p.HouseID], entrance, p.Number, floor, typeNames[lang][p.Type],
			formatArea(p.AreaTotal, lang), formatArea(p.AreaLiving, lang), rooms, p.Notes}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}
