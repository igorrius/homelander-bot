package domain

import (
	"context"
	"io"
	"strings"
	"unicode/utf8"
)

// ImportOutcome is what an import does with one line of the file.
type ImportOutcome string

// Import outcomes.
const (
	ImportCreate    ImportOutcome = "create"
	ImportUpdate    ImportOutcome = "update"
	ImportUnchanged ImportOutcome = "unchanged"
	ImportError     ImportOutcome = "error" // skipped; Errors says why
)

// ImportLine is the plan (or the result) for one line of an import file.
type ImportLine struct {
	Line int
	// HouseID is the matched house (0: a community premise, or an unknown house when Errors has "house").
	HouseID   int64
	HouseName string
	Number    string
	Outcome   ImportOutcome
	// Errors: field → code (house: unknown; number: required, too_long, duplicate; type: required, invalid; …).
	Errors map[string]string
	// Before is the matched premise (update and unchanged lines).
	Before *Premise
	// After is what the premise becomes or is created as.
	After Premise
	// Changed lists the fields an update changes: floor, type, areaTotal, areaLiving, rooms, notes.
	Changed []string
}

// ImportResult is an import's plan (DryRun) or what it did.
type ImportResult struct {
	DryRun    bool
	Lines     []ImportLine
	Created   int
	Updated   int
	Unchanged int
	Skipped   int // lines with errors
}

type importKey struct {
	house  int64
	number string
}

// importer matches the lines of one file with the stock.
type importer struct {
	houses   map[string]House // by lower-cased name
	premises map[int64]map[string]Premise
	seen     map[importKey]bool
	s        *StockService
}

func (im *importer) premisesOf(ctx context.Context, house int64) (map[string]Premise, error) {
	if m, ok := im.premises[house]; ok {
		return m, nil
	}
	ps, err := im.s.R.Premises.ByHouse(ctx, house)
	if err != nil {
		return nil, err
	}
	m := make(map[string]Premise, len(ps))
	for _, p := range ps {
		m[p.Number] = p
	}
	im.premises[house] = m
	return m, nil
}

// plan works out what one row does; it changes nothing.
func (im *importer) plan(ctx context.Context, row ImportRow) (ImportLine, error) {
	l := ImportLine{Line: row.Line, HouseName: row.House, Errors: map[string]string{}}
	for k, v := range row.Errors {
		l.Errors[k] = v
	}
	var problem string
	if l.Number, problem = cleanNumber(row.Number); problem != "" {
		l.Errors[colNumber] = problem
	}
	houseKnown := true
	if row.House != "" {
		h, ok := im.houses[strings.ToLower(strings.TrimSpace(row.House))]
		if ok {
			l.HouseID, l.HouseName = h.ID, h.Name
		} else {
			l.Errors[colHouse], houseKnown = "unknown", false
		}
	}
	if row.Notes != nil && utf8.RuneCountInString(*row.Notes) > maxPremiseNotes {
		l.Errors[colNotes] = "too_long"
	}
	if houseKnown && problem == "" {
		key := importKey{l.HouseID, l.Number}
		if im.seen[key] {
			l.Errors[colNumber] = "duplicate"
		}
		im.seen[key] = true
	}
	var (
		existing Premise
		found    bool
	)
	if houseKnown && problem == "" {
		ps, err := im.premisesOf(ctx, l.HouseID)
		if err != nil {
			return l, err
		}
		existing, found = ps[l.Number]
	}
	after := Premise{HouseID: l.HouseID, Number: l.Number, Origin: OriginManual, SortKey: PremiseSortKey(l.Number)}
	if found {
		after = existing
		l.Before = &existing
	} else if row.Type == nil && l.Errors[colType] == "" {
		l.Errors[colType] = "required"
	}
	set := func(field string, changed bool) {
		if changed {
			l.Changed = append(l.Changed, field)
		}
	}
	if row.Floor != nil {
		set(colFloor, !equalIntPtr(after.Floor, row.Floor))
		after.Floor = ptrTo(*row.Floor)
	}
	if row.Type != nil {
		set(colType, after.Type != *row.Type)
		after.Type = *row.Type
	}
	if row.AreaTotal != nil {
		set(colAreaTotal, !equalPtr(after.AreaTotal, row.AreaTotal))
		after.AreaTotal = ptrTo(*row.AreaTotal)
	}
	if row.AreaLiving != nil {
		set(colAreaLiving, !equalPtr(after.AreaLiving, row.AreaLiving))
		after.AreaLiving = ptrTo(*row.AreaLiving)
	}
	if row.Rooms != nil {
		set(colRooms, !equalIntPtr(after.Rooms, row.Rooms))
		after.Rooms = ptrTo(*row.Rooms)
	}
	if row.Notes != nil {
		set(colNotes, after.Notes != *row.Notes)
		after.Notes = *row.Notes
	}
	// An empty cell (nil above) keeps what is stored: it never clears a field.
	checkAreas(validation(l.Errors), after)
	if found && after.Origin != OriginManual && (after.Type != existing.Type || !equalIntPtr(after.Floor, existing.Floor)) {
		after.Origin, after.RuleID = OriginManual, nil
	}
	l.After = after
	switch {
	case len(l.Errors) > 0:
		l.Outcome = ImportError
	case !found:
		l.Outcome = ImportCreate
	case len(l.Changed) == 0:
		l.Outcome = ImportUnchanged
	default:
		l.Outcome = ImportUpdate
	}
	return l, nil
}

// Import reads a premises file (see ParsePremiseCSV) and matches its lines with
// the stock by house name and number. A dry run only plans. Otherwise, in one
// transaction, new premises are created (hand-made), matched ones updated, lines
// with errors skipped, the public counts refreshed and one "premises.imported"
// audit entry written with the counts. Changing the floor or type of a
// rule-made or migrated premise makes it hand-made, as an edit does.
func (s *StockService) Import(ctx context.Context, data []byte, dryRun bool, a Actor) (ImportResult, error) {
	res := ImportResult{DryRun: dryRun}
	rows, err := ParsePremiseCSV(data)
	if err != nil {
		return res, err
	}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		houses, err := s.R.Houses.List(ctx, true)
		if err != nil {
			return err
		}
		im := &importer{houses: map[string]House{}, premises: map[int64]map[string]Premise{}, seen: map[importKey]bool{}, s: s}
		for _, h := range houses {
			im.houses[strings.ToLower(strings.TrimSpace(h.Name))] = h
		}
		res.Lines = make([]ImportLine, 0, len(rows))
		for _, row := range rows {
			l, err := im.plan(ctx, row)
			if err != nil {
				return err
			}
			switch l.Outcome {
			case ImportCreate:
				res.Created++
			case ImportUpdate:
				res.Updated++
			case ImportUnchanged:
				res.Unchanged++
			case ImportError:
				res.Skipped++
			}
			res.Lines = append(res.Lines, l)
		}
		if dryRun {
			return nil
		}
		now := s.Now()
		for i := range res.Lines {
			l := &res.Lines[i]
			switch l.Outcome {
			case ImportCreate:
				l.After.CreatedBy, l.After.UpdatedBy, l.After.CreatedAt, l.After.UpdatedAt = a.UserID, a.UserID, now, now
				if err := s.R.Premises.Create(ctx, &l.After); err != nil {
					return takenNumber(err)
				}
			case ImportUpdate:
				l.After.UpdatedBy, l.After.UpdatedAt = a.UserID, now
				if err := s.R.Premises.Update(ctx, &l.After); err != nil {
					return takenNumber(err)
				}
			}
		}
		if err := s.audit(ctx, a, ActPremisesImported, PremisesTarget, map[string]any{"created": res.Created,
			"updated": res.Updated, "unchanged": res.Unchanged, "skipped": res.Skipped}); err != nil {
			return err
		}
		return s.Refresh(ctx)
	})
	return res, err
}

// Export writes the stock (or one house's premises; a pointer to 0 = the
// community premises) as an import file in lang: the template to fill in.
func (s *StockService) Export(ctx context.Context, w io.Writer, lang string, houseID *int64) error {
	houses, err := s.R.Houses.List(ctx, true)
	if err != nil {
		return err
	}
	names := make(map[int64]string, len(houses))
	for _, h := range houses {
		names[h.ID] = h.Name
	}
	ps, _, err := s.R.Premises.List(ctx, PremiseFilter{HouseID: houseID})
	if err != nil {
		return err
	}
	return WritePremiseCSV(w, lang, ps, names)
}
