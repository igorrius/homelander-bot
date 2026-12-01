package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Entrance is an optional part of a house (a під'їзд): premises may belong to
// one, rules may number entrance by entrance. A house may have none.
type Entrance struct {
	ID      int64
	HouseID int64
	// Number orders the house's entrances and names one without a Name ("Entrance 2").
	Number    int
	Name      string
	SortOrder int
	// Premises is how many premises are in it (read-only, filled by reads).
	Premises int
}

// Limits of entrances.
const (
	MaxEntrance     = 50
	maxEntranceName = 40
)

// EntranceRepo stores the entrances of houses.
type EntranceRepo interface {
	// ByHouse returns a house's entrances by number, with premise counts.
	ByHouse(ctx context.Context, houseID int64) ([]Entrance, error)
	// All returns every entrance, by house order and number, with premise counts.
	All(ctx context.Context) ([]Entrance, error)
	Get(ctx context.Context, id int64) (Entrance, error)
	// Create inserts an entrance; a taken number in the house is ErrConflict.
	Create(ctx context.Context, e *Entrance) error
	// Update writes the name and order.
	Update(ctx context.Context, e *Entrance) error
	// Delete removes an entrance; one with premises is ErrConflict.
	Delete(ctx context.Context, id int64) error
}

// EntranceTarget is the audit target of an entrance.
func EntranceTarget(id int64) string { return "entrance:" + strconv.FormatInt(id, 10) }

// EntranceLabel is an entrance as people say it inside a longer label: its
// name, or "під'їзд 2" / "entrance 2".
func EntranceLabel(t Translator, loc string, number int, name string) string {
	if name != "" {
		return name
	}
	if t == nil {
		return strconv.Itoa(number)
	}
	return t.T(loc, "premise.entrance", map[string]any{"Number": number}, nil)
}

// The entrances' audit actions (Apply creates entrances within its own entry).
const (
	ActEntranceUpdated = "entrance.updated"
	ActEntranceDeleted = "entrance.deleted"
)

// EntranceStats counts one entrance's premises and its apartments (with residents).
type EntranceStats struct {
	Entrance   Entrance
	Premises   int
	Apartments TypeCount
}

// Entrances returns every entrance of every house, for filters and polls.
func (s *StockService) Entrances(ctx context.Context) ([]Entrance, error) {
	return s.R.Entrances.All(ctx)
}

// RenameEntrance sets an entrance's name; an empty one shows "Entrance N".
func (s *StockService) RenameEntrance(ctx context.Context, id int64, name string, a Actor) (Entrance, error) {
	var e Entrance
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		old, err := s.R.Entrances.Get(ctx, id)
		if err != nil {
			return err
		}
		e = old
		e.Name = strings.TrimSpace(name)
		if utf8.RuneCountInString(e.Name) > maxEntranceName {
			return &ValidationError{Fields: map[string]string{"name": "too_long"}}
		}
		if e.Name == old.Name {
			return nil
		}
		if err := s.R.Entrances.Update(ctx, &e); err != nil {
			return err
		}
		return s.audit(ctx, a, ActEntranceUpdated, EntranceTarget(id), map[string]any{"houseId": e.HouseID, "number": e.Number,
			"before": old.Name, "after": e.Name})
	})
	return e, err
}

// DeleteEntrance removes an entrance no premise is in ("entrance: in_use" otherwise).
func (s *StockService) DeleteEntrance(ctx context.Context, id int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		e, err := s.R.Entrances.Get(ctx, id)
		if err != nil {
			return err
		}
		if e.Premises > 0 {
			return &ValidationError{Fields: map[string]string{"entrance": "in_use"}}
		}
		if err := s.R.Entrances.Delete(ctx, id); errors.Is(err, ErrConflict) {
			return &ValidationError{Fields: map[string]string{"entrance": "in_use"}}
		} else if err != nil {
			return err
		}
		return s.audit(ctx, a, ActEntranceDeleted, EntranceTarget(id), map[string]any{"houseId": e.HouseID, "number": e.Number, "name": e.Name})
	})
}
