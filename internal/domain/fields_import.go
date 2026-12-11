package domain

import (
	"context"
	"errors"
	"io"
	"strings"
)

// Importing the values of custom fields from a file (or cells pasted from a spreadsheet): one line per ownership
// record, found by its premise (and house, and owner's name when a premise has several owners); the other columns
// are fields, named by code or by name in any language. An empty cell leaves the value as it is.

// The outcomes of an import line.
const (
	FieldLineUpdate = "update" // values change
	FieldLineSame   = "same"   // every value is already so
	FieldLineError  = "error"
)

// FieldImportLine is a line that changes values or cannot be imported.
type FieldImportLine struct {
	Line    int
	Premise string // as typed
	Owner   string // the record's owner (as typed when the record was not found)
	Outcome string
	// Changes are the values the line changes (canonical texts).
	Changes []FieldChange
	// Errors: premise → unknown | ambiguous; owner → none | ambiguous | unknown; <field code> → a value's refusal
	// (invalid, pattern, too_long, out_of_range, unknown_option, taken, duplicate).
	Errors map[string]string
}

// FieldImport is what an import changes (or would change, in a dry run).
type FieldImport struct {
	// Fields are the codes of the fields the file has columns for, in column order.
	Fields []string
	// Ignored are the headers of the columns that are neither the record's nor a field's.
	Ignored                       []string
	Updated, Same, Errors, Values int
	// Lines are the lines that change values or have errors, in file order (at most maxImportLines).
	Lines []FieldImportLine
}

const maxImportLines = 1000

// Columns that find the record.
const (
	fieldColHouse   = "house"
	fieldColPremise = "premise"
	fieldColOwner   = "owner"
)

var fieldRecordHeaders = map[string]string{
	"house": fieldColHouse, "building": fieldColHouse, "будинок": fieldColHouse, "секція": fieldColHouse, "section": fieldColHouse,
	"premise": fieldColPremise, "apartment": fieldColPremise, "apt": fieldColPremise, "flat": fieldColPremise, "unit": fieldColPremise,
	"квартира": fieldColPremise, "кв": fieldColPremise, "кв.": fieldColPremise, "приміщення": fieldColPremise, "№ кв.": fieldColPremise,
	"номер квартири": fieldColPremise, "номер приміщення": fieldColPremise, "№ приміщення": fieldColPremise,
	"owner": fieldColOwner, "owner name": fieldColOwner, "власник": fieldColOwner, "піб": fieldColOwner, "піб власника": fieldColOwner,
	"name": fieldColOwner, "ім'я": fieldColOwner,
}

// ImportValues reads a file of ownership records' values; a dry run only says what it would change.
func (s *FieldService) ImportValues(ctx context.Context, data []byte, dryRun bool, a Actor) (FieldImport, error) {
	if s.Property != nil {
		if err := s.Property.require(ctx); err != nil {
			return FieldImport{}, err
		}
	}
	r := readCSV(data)
	var recs [][]string
	var lines []int
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return FieldImport{}, fileError("invalid")
		}
		line, _ := r.FieldPos(0)
		recs, lines = append(recs, rec), append(lines, line)
	}
	if len(recs) < 2 {
		return FieldImport{}, fileError("empty")
	}
	if len(recs)-1 > MaxImportRows {
		return FieldImport{}, fileError("too_many_rows")
	}
	defs, err := s.R.Fields.Defs(ctx, FieldOnOwnership, false)
	if err != nil {
		return FieldImport{}, err
	}
	out := FieldImport{Fields: []string{}, Ignored: []string{}, Lines: []FieldImportLine{}}
	recCols := map[string]int{}
	fieldCols := map[int]FieldDef{}
	byCode := map[string]FieldDef{}
	for _, d := range defs {
		byCode[d.Code] = d
	}
	for i, h := range recs[0] {
		key := normHeader(h)
		if col, ok := fieldRecordHeaders[key]; ok {
			if _, dup := recCols[col]; !dup {
				recCols[col] = i
			}
			continue
		}
		if d, ok := matchFieldHeader(defs, h); ok && !containsCode(out.Fields, d.Code) {
			fieldCols[i] = d
			out.Fields = append(out.Fields, d.Code)
			continue
		}
		if strings.TrimSpace(h) != "" {
			out.Ignored = append(out.Ignored, strings.TrimSpace(h))
		}
	}
	if _, ok := recCols[fieldColPremise]; !ok {
		return FieldImport{}, fileError("no_premise")
	}
	if len(fieldCols) == 0 {
		return FieldImport{}, fileError("no_fields")
	}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		ix, err := newPremiseIndex(ctx, s.R)
		if err != nil {
			return err
		}
		today := Day(s.Now())
		if s.Property != nil {
			today = s.Property.Today()
		}
		type seenKey struct {
			field int64
			value string
		}
		seen := map[seenKey]int64{}
		for i := 1; i < len(recs); i++ {
			rec := recs[i]
			cell := func(j int) string {
				if j < len(rec) {
					return strings.TrimSpace(rec[j])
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
			l := FieldImportLine{Line: lines[i], Premise: cell(recCols[fieldColPremise]), Errors: map[string]string{}}
			owner := ""
			if j, ok := recCols[fieldColOwner]; ok {
				owner = cell(j)
			}
			house := ""
			if j, ok := recCols[fieldColHouse]; ok {
				house = cell(j)
			}
			l.Owner = owner
			id, ownerName, reasonField, reason, err := s.findOwnership(ctx, ix, l.Premise, house, owner, today)
			if err != nil {
				return err
			}
			if reason != "" {
				l.Errors[reasonField] = reason
			} else {
				l.Owner = ownerName
			}
			texts := map[string]string{}
			for j, d := range fieldCols {
				raw := cell(j)
				if raw == "" {
					continue
				}
				t, why := d.NormalizeText(raw, s.Region)
				if why != "" {
					l.Errors[d.Code] = why
					continue
				}
				if d.Rules.Unique {
					k := seenKey{d.ID, t}
					if other, dup := seen[k]; dup && other != id {
						l.Errors[d.Code] = "duplicate"
						continue
					}
					seen[k] = id
				}
				texts[d.Code] = t
			}
			if len(l.Errors) == 0 {
				changes, err := s.apply(ctx, FieldOnOwnership, id, byCode, texts, a, map[string]any{"import": true})
				var ve *ValidationError
				switch {
				case errors.As(err, &ve):
					for k, why := range ve.Fields {
						l.Errors[strings.TrimPrefix(k, "fields.")] = why
					}
				case err != nil:
					return err
				default:
					l.Changes = changes
				}
			}
			switch {
			case len(l.Errors) > 0:
				l.Outcome = FieldLineError
				out.Errors++
			case len(l.Changes) > 0:
				l.Outcome = FieldLineUpdate
				out.Updated++
				out.Values += len(l.Changes)
			default:
				out.Same++
				continue
			}
			if len(l.Errors) == 0 {
				l.Errors = nil
			}
			if len(out.Lines) < maxImportLines {
				out.Lines = append(out.Lines, l)
			}
		}
		if dryRun {
			return errDryRun
		}
		if out.Updated == 0 {
			return nil
		}
		return s.audit(ctx, a, ActFieldsImported, "fields", map[string]any{"entity": FieldOnOwnership, "fields": out.Fields,
			"updated": out.Updated, "values": out.Values, "errors": out.Errors})
	})
	if errors.Is(err, errDryRun) {
		err = nil
	}
	return out, err
}

func containsCode(codes []string, code string) bool {
	for _, c := range codes {
		if c == code {
			return true
		}
	}
	return false
}

// matchFieldHeader finds the field a column header names: its code or a name in any language.
func matchFieldHeader(defs []FieldDef, h string) (FieldDef, bool) {
	t := normHeader(h)
	if t == "" {
		return FieldDef{}, false
	}
	for _, d := range defs {
		if normHeader(d.Code) == t {
			return d, true
		}
	}
	for _, d := range defs {
		for _, n := range d.Names {
			if normHeader(n) == t {
				return d, true
			}
		}
	}
	return FieldDef{}, false
}

// findOwnership finds the current (not rejected, held today or later) ownership record a line is about. A reason
// names what is wrong: premise unknown | ambiguous; owner none | ambiguous | unknown.
func (s *FieldService) findOwnership(ctx context.Context, ix *premiseIndex, number, house, owner, today string) (int64, string, string, string, error) {
	if strings.TrimSpace(number) == "" {
		return 0, "", "premise", "required", nil
	}
	p, why := ix.find(number, house)
	if why != "" {
		return 0, "", "premise", why, nil
	}
	os, err := s.R.Property.OwnershipsByPremise(ctx, p.ID)
	if err != nil {
		return 0, "", "", "", err
	}
	var cur []Ownership
	for _, o := range os {
		if o.State != StateRejected && (o.ValidTo == nil || *o.ValidTo > today) {
			cur = append(cur, o)
		}
	}
	if len(cur) == 0 {
		return 0, "", "owner", "none", nil
	}
	ids := make([]int64, 0, len(cur))
	for _, o := range cur {
		ids = append(ids, o.OwnerID)
	}
	owners, err := s.R.Property.OwnersByID(ctx, ids)
	if err != nil {
		return 0, "", "", "", err
	}
	if owner != "" {
		want := normText(owner)
		var match []Ownership
		for _, o := range cur {
			if normText(owners[o.OwnerID].Name) == want {
				match = append(match, o)
			}
		}
		switch len(match) {
		case 0:
			return 0, "", "owner", "unknown", nil
		case 1:
			return match[0].ID, owners[match[0].OwnerID].Name, "", "", nil
		}
		return 0, "", "owner", "ambiguous", nil
	}
	if len(cur) > 1 {
		return 0, "", "owner", "ambiguous", nil
	}
	return cur[0].ID, owners[cur[0].OwnerID].Name, "", "", nil
}
