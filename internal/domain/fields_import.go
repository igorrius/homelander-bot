package domain

import (
	"context"
	"errors"
	"io"
	"math/big"
	"strconv"
	"strings"
	"time"
)

// Importing ownership records and the values of their custom fields from a file (or cells pasted from a spreadsheet):
// one line per ownership record, found by its premise (and house). A premise with several owners finds the record by
// the owner's name or, in a file without names (a copy of a register extract), by a unique field's value, then any
// field's value, then the share. A line whose record is not there, with the owner's name, share and start, adds the
// record for checking (and the owner's card when no card has that name); it never changes the owner, share or state
// of a record that is there. The other columns are fields, named by code or by name in any language. An empty cell
// leaves the value as it is.

// The outcomes of an import line.
const (
	FieldLineCreate = "create" // a new ownership record (for checking), with its values
	FieldLineUpdate = "update" // values change
	FieldLineSame   = "same"   // every value is already so
	FieldLineError  = "error"
)

// FieldWarnShares warns that after the line the current shares of its premise add up to more than one.
const FieldWarnShares = "shares_over"

// FieldImportLine is a line that changes values or cannot be imported.
type FieldImportLine struct {
	Line    int
	Premise string // as typed
	Owner   string // the record's owner (as typed when the record was not found)
	Outcome string
	// NewOwner: a created record's owner card is new too (no card had that name).
	NewOwner bool
	// Share is a created record's share.
	Share string
	// Warning is a problem the line leaves behind but does not stop it (FieldWarnShares).
	Warning string
	// TaxID: the line gives the record's owner card the taxpayer number it had none of (never the number itself).
	TaxID bool
	// Changes are the values the line changes (canonical texts).
	Changes []FieldChange
	// Errors: premise → unknown | ambiguous; owner → none | ambiguous | unknown | card_ambiguous; share, validFrom,
	// kind → required | invalid; taxId → invalid | taken (another card has it) | differs (the card has another one) |
	// other_owner (the number's card has another name); <field code> → a value's refusal (invalid, pattern, too_long, out_of_range,
	// unknown_option, taken, duplicate).
	Errors map[string]string
}

// FieldImport is what an import changes (or would change, in a dry run).
type FieldImport struct {
	// Fields are the codes of the fields the file has columns for, in column order.
	Fields []string
	// Ignored are the headers of the columns that are neither the record's nor a field's.
	Ignored                                           []string
	Created, NewOwners, Updated, Same, Errors, Values int
	// TaxIDs counts the owner cards that get a taxpayer number.
	TaxIDs int
	// Lines are the lines that change values or have errors, in file order (at most maxImportLines).
	Lines []FieldImportLine
}

const maxImportLines = 1000

// Columns that find the record, and the ones a new record takes.
const (
	fieldColHouse   = "house"
	fieldColPremise = "premise"
	fieldColOwner   = "owner"
	fieldColShare   = "share"
	fieldColFrom    = "from"
	fieldColKind    = "kind"
	fieldColTaxID   = "taxId"
)

var fieldRecordHeaders = map[string]string{
	"house": fieldColHouse, "building": fieldColHouse, "будинок": fieldColHouse, "секція": fieldColHouse, "section": fieldColHouse,
	"premise": fieldColPremise, "apartment": fieldColPremise, "apt": fieldColPremise, "flat": fieldColPremise, "unit": fieldColPremise,
	"квартира": fieldColPremise, "кв": fieldColPremise, "кв.": fieldColPremise, "приміщення": fieldColPremise, "№ кв.": fieldColPremise,
	"номер": fieldColPremise, "number": fieldColPremise, "номер квартири": fieldColPremise, "номер приміщення": fieldColPremise, "№ приміщення": fieldColPremise,
	"owner": fieldColOwner, "owner name": fieldColOwner, "власник": fieldColOwner, "піб": fieldColOwner, "піб власника": fieldColOwner,
	"name": fieldColOwner, "ім'я": fieldColOwner, "назва": fieldColOwner,
	"share": fieldColShare, "частка": fieldColShare, "доля": fieldColShare, "розмір частки": fieldColShare,
	"from": fieldColFrom, "valid from": fieldColFrom, "since": fieldColFrom, "date": fieldColFrom, "registered": fieldColFrom,
	"registration date": fieldColFrom, "дата": fieldColFrom, "дата реєстрації": fieldColFrom, "з": fieldColFrom,
	"власник з": fieldColFrom, "дата набуття": fieldColFrom, "діє з": fieldColFrom,
	// Not "type"/"тип": the register export's column of that name is the premise's type.
	"іпн": fieldColTaxID, "рнокпп": fieldColTaxID, "інн": fieldColTaxID, "ідентифікаційний код": fieldColTaxID,
	"ідентифікаційний номер": fieldColTaxID, "податковий номер": fieldColTaxID, "tax id": fieldColTaxID,
	"tax number": fieldColTaxID, "taxpayer number": fieldColTaxID, "rnokpp": fieldColTaxID, "ipn": fieldColTaxID,
	"kind": fieldColKind, "owner kind": fieldColKind, "тип власника": fieldColKind, "вид власника": fieldColKind, "вид": fieldColKind,
}

// ownerKinds are the words a kind cell may hold.
var ownerKinds = map[string]OwnerKind{
	"person": OwnerPerson, "individual": OwnerPerson, "особа": OwnerPerson, "фізична особа": OwnerPerson, "фо": OwnerPerson,
	"фіз": OwnerPerson, "фізособа": OwnerPerson,
	"organisation": OwnerOrganisation, "organization": OwnerOrganisation, "company": OwnerOrganisation,
	"організація": OwnerOrganisation, "юридична особа": OwnerOrganisation, "юо": OwnerOrganisation, "юр": OwnerOrganisation,
	"юрособа": OwnerOrganisation,
}

// ImportValues reads a file of ownership records and their values; a dry run only says what it would change.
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
	_, hasOwner := recCols[fieldColOwner]
	_, hasShare := recCols[fieldColShare]
	creates := hasOwner && hasShare
	_, hasTax := recCols[fieldColTaxID]
	if len(fieldCols) == 0 && !creates && !hasTax {
		return FieldImport{}, fileError("no_fields")
	}
	// Taxpayer numbers and sensitive fields only from a holder of property.sensitive (the import tells taken from
	// free and matches records by them, which is a look).
	sensitive := hasTax
	for _, d := range fieldCols {
		sensitive = sensitive || d.Sensitive
	}
	if sensitive && (s.Property == nil || !s.Property.actorCan(ctx, a, PermPropertySensitive)) {
		return FieldImport{}, fileError("sensitive_forbidden")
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
		cards, err := s.ownerCards(ctx)
		if err != nil {
			return err
		}
		for i := 1; i < len(recs); i++ {
			rec := recs[i]
			cell := func(col string) string {
				j, ok := recCols[col]
				if ok && j < len(rec) {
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
			l := FieldImportLine{Line: lines[i], Premise: cell(fieldColPremise), Owner: cell(fieldColOwner), Errors: map[string]string{}}
			texts := map[string]string{}
			for j, d := range fieldCols {
				raw := ""
				if j < len(rec) {
					raw = strings.TrimSpace(rec[j])
				}
				if raw == "" {
					continue
				}
				t, why := d.NormalizeText(raw, s.Region)
				if why != "" {
					l.Errors[d.Code] = why
					continue
				}
				texts[d.Code] = t
			}
			taxID := ""
			var taxHolder int64
			if raw := cell(fieldColTaxID); raw != "" {
				v, ok := NormTaxID(raw)
				if !ok {
					l.Errors["taxId"] = "invalid"
				} else {
					taxID = v
					holder, err := s.Property.OwnerByTaxID(ctx, v)
					if err != nil && !errors.Is(err, ErrNotFound) {
						return err
					}
					taxHolder = holder
				}
			}
			if l.Owner == "" && cell(fieldColShare) == "" && len(texts) == 0 && len(l.Errors) == 0 && taxID == "" {
				continue // a premise with no owner (as the register export lists it): nothing to import
			}
			var share *Share
			if raw := cell(fieldColShare); raw != "" {
				if sh, ok := parseShareText(raw); ok {
					share = &sh
				} else {
					l.Errors["share"] = "invalid"
				}
			}
			m, err := s.findOwnership(ctx, ix, ownershipHint{number: l.Premise, house: cell(fieldColHouse), owner: l.Owner,
				values: texts, defs: byCode, share: share, today: today})
			if err != nil {
				return err
			}
			id := m.id
			switch {
			case m.reason == "":
				l.Owner = m.ownerName
			case creates && l.Owner != "" && m.premise != 0 && (m.reason == "none" || m.reason == "unknown"):
				// The record is not there: the line adds it, for checking, once its values are known to fit.
				if err := s.checkNewValues(ctx, byCode, texts, l.Errors); err != nil {
					return err
				}
				for code, t := range texts {
					if d := byCode[code]; d.Rules.Unique {
						if _, dup := seen[seenKey{d.ID, t}]; dup {
							l.Errors[code] = "duplicate"
						}
					}
				}
				if len(l.Errors) > 0 {
					break
				}
				created, err := s.createImported(ctx, cards, m.premise, l.Owner, share, cell(fieldColFrom), cell(fieldColKind),
					importTax{id: taxID, holder: taxHolder}, a, &l)
				if err != nil {
					return err
				}
				id = created
			default:
				l.Errors[m.field] = m.reason
			}
			for code, t := range texts {
				d := byCode[code]
				if !d.Rules.Unique || id == 0 {
					continue
				}
				k := seenKey{d.ID, t}
				if other, dup := seen[k]; dup && other != id {
					l.Errors[d.Code] = "duplicate"
					continue
				}
				seen[k] = id
			}
			if len(l.Errors) == 0 && len(texts) > 0 {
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
			if taxID != "" && id != 0 && len(l.Errors) == 0 {
				if err := s.importTaxID(ctx, id, taxID, taxHolder, a, &l); err != nil {
					return err
				}
			}
			if l.Outcome == FieldLineCreate {
				if len(l.Errors) > 0 {
					// A duplicate within the file only shows once the record is there: it would stand without the
					// line's values, so the import stops.
					return &ValidationError{Fields: map[string]string{"line": strconv.Itoa(l.Line)}}
				}
				over, err := s.sharesOver(ctx, m.premise, today)
				if err != nil {
					return err
				}
				if over {
					l.Warning = FieldWarnShares
				}
			}
			switch {
			case l.Outcome == FieldLineCreate:
				out.Created++
				if l.TaxID {
					out.TaxIDs++
				}
				if l.NewOwner {
					out.NewOwners++
				}
				out.Values += len(l.Changes)
			case len(l.Errors) > 0:
				l.Outcome = FieldLineError
				out.Errors++
			case len(l.Changes) > 0 || l.TaxID:
				l.Outcome = FieldLineUpdate
				out.Updated++
				out.Values += len(l.Changes)
				if l.TaxID {
					out.TaxIDs++
				}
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
		if out.Updated == 0 && out.Created == 0 {
			return nil
		}
		return s.audit(ctx, a, ActFieldsImported, "fields", map[string]any{"entity": FieldOnOwnership, "fields": out.Fields,
			"created": out.Created, "newOwners": out.NewOwners, "updated": out.Updated, "values": out.Values, "errors": out.Errors,
			"taxIds": out.TaxIDs})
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

// ownershipHint is what a line says about the record it is about.
type ownershipHint struct {
	number, house, owner string
	// values are the line's field values (canonical texts) by code; defs the fields by code.
	values map[string]string
	defs   map[string]FieldDef
	share  *Share
	today  string
}

// ownershipMatch is the record a line is about, or why there is none: field premise → required | unknown |
// ambiguous; owner → none (the premise has no current record) | unknown (no record of that owner) | ambiguous.
// Premise is the premise's id once it is found.
type ownershipMatch struct {
	id, premise   int64
	ownerName     string
	field, reason string
}

// findOwnership finds the current (not rejected, held today or later) ownership record a line is about: by the
// owner's name when the line has one, else the premise's only record, else the one a unique field's value, any
// field's value or the share picks out.
func (s *FieldService) findOwnership(ctx context.Context, ix *premiseIndex, h ownershipHint) (ownershipMatch, error) {
	if strings.TrimSpace(h.number) == "" {
		return ownershipMatch{field: "premise", reason: "required"}, nil
	}
	p, why := ix.find(h.number, h.house)
	if why != "" {
		return ownershipMatch{field: "premise", reason: why}, nil
	}
	m := ownershipMatch{premise: p.ID}
	os, err := s.R.Property.OwnershipsByPremise(ctx, p.ID)
	if err != nil {
		return m, err
	}
	var cur []Ownership
	for _, o := range os {
		if o.State != StateRejected && (o.ValidTo == nil || *o.ValidTo > h.today) {
			cur = append(cur, o)
		}
	}
	if len(cur) == 0 {
		m.field, m.reason = "owner", "none"
		return m, nil
	}
	ids := make([]int64, 0, len(cur))
	for _, o := range cur {
		ids = append(ids, o.OwnerID)
	}
	owners, err := s.R.Property.OwnersByID(ctx, ids)
	if err != nil {
		return m, err
	}
	pick := func(o Ownership) ownershipMatch {
		m.id, m.ownerName = o.ID, owners[o.OwnerID].Name
		return m
	}
	if h.owner != "" {
		want := normText(h.owner)
		var match []Ownership
		for _, o := range cur {
			if normText(owners[o.OwnerID].Name) == want {
				match = append(match, o)
			}
		}
		switch len(match) {
		case 0:
			m.field, m.reason = "owner", "unknown"
			return m, nil
		case 1:
			return pick(match[0]), nil
		}
		cur = match // namesakes on one premise: the values below tell them apart
	} else if len(cur) == 1 {
		return pick(cur[0]), nil
	}
	found, err := s.byValues(ctx, cur, h)
	if err != nil {
		return m, err
	}
	if found != nil {
		return pick(*found), nil
	}
	m.field, m.reason = "owner", "ambiguous"
	return m, nil
}

// byValues picks the one record among several that the line's values point to: a unique field's value first,
// then any field's value, then the share; nil when they point to none or to more than one.
func (s *FieldService) byValues(ctx context.Context, cur []Ownership, h ownershipHint) (*Ownership, error) {
	ids := make([]int64, 0, len(cur))
	for _, o := range cur {
		ids = append(ids, o.ID)
	}
	var fids []int64
	for code := range h.values {
		fids = append(fids, h.defs[code].ID)
	}
	have := map[int64]map[int64]string{} // record → field → value
	if len(fids) > 0 {
		vals, err := s.R.Fields.Values(ctx, fids, ids)
		if err != nil {
			return nil, err
		}
		for _, v := range vals {
			if have[v.EntityID] == nil {
				have[v.EntityID] = map[int64]string{}
			}
			have[v.EntityID][v.FieldID] = v.Value
		}
	}
	matches := func(o Ownership, unique bool) bool {
		hit := false
		for code, t := range h.values {
			d := h.defs[code]
			if unique && !d.Rules.Unique {
				continue
			}
			if got, ok := have[o.ID][d.ID]; ok {
				if got != s.storedKey(h.defs[code], t) {
					return false // a value the record has and the line contradicts
				}
				hit = true
			}
		}
		return hit
	}
	one := func(keep func(Ownership) bool, from []Ownership) []Ownership {
		var out []Ownership
		for _, o := range from {
			if keep(o) {
				out = append(out, o)
			}
		}
		return out
	}
	for _, unique := range []bool{true, false} {
		if got := one(func(o Ownership) bool { return matches(o, unique) }, cur); len(got) == 1 {
			return &got[0], nil
		}
	}
	if h.share != nil {
		// Among the records the line's values do not contradict, the one with its share.
		open := one(func(o Ownership) bool {
			for code, t := range h.values {
				if got, ok := have[o.ID][h.defs[code].ID]; ok && got != s.storedKey(h.defs[code], t) {
					return false
				}
			}
			return o.Share.Rat().Cmp(h.share.Rat()) == 0
		}, cur)
		if len(open) == 1 {
			return &open[0], nil
		}
	}
	return nil, nil
}

// parseShareText reads a share as people write it: 1/2, 1 / 3, 1 (whole), ½.
func parseShareText(s string) (Share, bool) {
	s = strings.TrimSpace(strings.NewReplacer("½", "1/2", "⅓", "1/3", "¼", "1/4", "⅔", "2/3", "¾", "3/4").Replace(s))
	num, den, ok := strings.Cut(s, "/")
	if !ok {
		den = "1"
	}
	n, err1 := strconv.Atoi(strings.TrimSpace(num))
	d, err2 := strconv.Atoi(strings.TrimSpace(den))
	sh := Share{Num: n, Den: d}
	return sh, err1 == nil && err2 == nil && sh.Valid()
}

// parseImportDay reads a date as 2024-03-15, 15.03.2024 or 15/03/2024 (registrations go back decades).
func parseImportDay(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) > 10 && s[4] == '-' { // 2024-03-15T00:00:00 from a spreadsheet
		s = s[:10]
	}
	if t, err := ParseDay(s); err == nil {
		return Day(t), t.Year() >= 1900 && t.Year() <= 2100
	}
	f := strings.FieldsFunc(s, func(r rune) bool { return r == '.' || r == '/' || r == '-' })
	if len(f) != 3 {
		return "", false
	}
	n := make([]int, 3)
	for i, x := range f {
		v, err := strconv.Atoi(x)
		if err != nil {
			return "", false
		}
		n[i] = v
	}
	t := time.Date(n[2], time.Month(n[1]), n[0], 0, 0, 0, 0, time.UTC)
	if t.Day() != n[0] || int(t.Month()) != n[1] || n[2] < 1900 || n[2] > 2100 {
		return "", false
	}
	return Day(t), true
}

// ownerCards are the owner cards by normalized name, for a line that adds a record to find its owner's card.
type ownerCards map[string][]Owner

func (s *FieldService) ownerCards(ctx context.Context) (ownerCards, error) {
	out := ownerCards{}
	if s.Property == nil {
		return out, nil
	}
	all, _, err := s.R.Property.Owners(ctx, OwnerFilter{Today: Day(s.Now()), Limit: 1 << 30})
	if err != nil {
		return nil, err
	}
	for _, o := range all {
		k := normText(o.Name)
		out[k] = append(out[k], o)
	}
	return out, nil
}

// checkNewValues refuses the values a new record cannot take: a unique one another record holds.
func (s *FieldService) checkNewValues(ctx context.Context, defs map[string]FieldDef, texts map[string]string, errs map[string]string) error {
	for code, t := range texts {
		d := defs[code]
		if !d.Rules.Unique {
			continue
		}
		ids, err := s.R.Fields.Holders(ctx, d.ID, s.storedKey(d, t))
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			errs[code] = "taken"
		}
	}
	return nil
}

// createImported adds a line's record for checking, with the owner's card the name finds (a new one when none
// has it); it fills the line's outcome. A line that cannot make a record gets errors and returns 0.
func (s *FieldService) createImported(ctx context.Context, cards ownerCards, premise int64, name string, share *Share, from, kind string,
	tax importTax, a Actor, l *FieldImportLine) (int64, error) {
	if s.Property == nil {
		l.Errors["owner"] = "none"
		return 0, nil
	}
	if share == nil {
		l.Errors["share"] = "required"
	}
	day := ""
	if from == "" {
		l.Errors["validFrom"] = "required"
	} else if d, ok := parseImportDay(from); ok {
		day = d
	} else {
		l.Errors["validFrom"] = "invalid"
	}
	k := OwnerPerson
	if kind != "" {
		got, ok := ownerKinds[normText(kind)]
		if !ok {
			l.Errors["kind"] = "invalid"
		}
		k = got
	}
	key := normText(name)
	same := cards[key]
	if tax.holder != 0 {
		// The number names the card: the line's name must be that card's.
		card, err := s.R.Property.Owner(ctx, tax.holder)
		if err != nil {
			return 0, err
		}
		if normText(card.Name) != key {
			l.Errors["taxId"] = "other_owner"
		}
		same = []Owner{card}
	} else if len(same) == 1 && same[0].HasTaxID && tax.id != "" {
		l.Errors["taxId"] = "differs"
	}
	if len(same) > 1 {
		l.Errors["owner"] = "card_ambiguous"
	}
	if len(l.Errors) > 0 {
		return 0, nil
	}
	in := OwnershipInput{PremiseID: premise, Share: share, ValidFrom: &day, Imported: true}
	if len(same) == 1 {
		in.OwnerID = &same[0].ID
	} else {
		in.NewOwner = &OwnerInput{Kind: &k, Name: &name}
	}
	o, err := s.Property.CreateOwnership(ctx, in, a)
	var ve *ValidationError
	if errors.As(err, &ve) {
		for f, why := range ve.Fields {
			l.Errors[f] = why
		}
		return 0, nil
	} else if err != nil {
		return 0, err
	}
	if len(same) == 0 {
		owner, err := s.R.Property.Owner(ctx, o.OwnerID)
		if err != nil {
			return 0, err
		}
		cards[key] = []Owner{owner} // a later line with the same name joins this card
		l.NewOwner = true
	}
	l.Outcome, l.Share, l.Owner = FieldLineCreate, share.String(), name
	return o.ID, nil
}

// sharesOver says whether the current records of a premise add up to more than the whole.
func (s *FieldService) sharesOver(ctx context.Context, premise int64, today string) (bool, error) {
	os, err := s.R.Property.OwnershipsByPremise(ctx, premise)
	if err != nil {
		return false, err
	}
	sum := new(big.Rat)
	for _, o := range os {
		if o.State != StateRejected && o.ValidFrom <= today && (o.ValidTo == nil || *o.ValidTo > today) {
			sum.Add(sum, o.Share.Rat())
		}
	}
	return sum.Cmp(big.NewRat(1, 1)) > 0, nil
}

// importTax is a line's taxpayer number and the card holding it (0: none).
type importTax struct {
	id     string
	holder int64
}

// importTaxID gives the owner card of a line's record the line's taxpayer number: a card without one gets it
// (audited per card), a card with that very number stays, a card with another number or a number another card
// holds is an error.
func (s *FieldService) importTaxID(ctx context.Context, recordID int64, taxID string, holder int64, a Actor, l *FieldImportLine) error {
	o, err := s.R.Property.Ownership(ctx, recordID)
	if err != nil {
		return err
	}
	switch {
	case holder == o.OwnerID:
		return nil
	case holder != 0:
		l.Errors["taxId"] = "taken"
		return nil
	}
	if _, err := s.R.OwnerTaxIDs.Get(ctx, o.OwnerID); err == nil {
		l.Errors["taxId"] = "differs"
		return nil
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	if _, err := s.Property.setTaxID(ctx, o.OwnerID, taxID, a); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			l.Errors["taxId"] = ve.Fields["taxId"]
			return nil
		}
		return err
	}
	l.TaxID = true
	return s.audit(ctx, a, ActOwnerTaxIDChanged, OwnerTarget(o.OwnerID), map[string]any{"set": true, "import": true})
}
