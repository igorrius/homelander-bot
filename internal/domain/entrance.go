package domain

import (
	"context"
	"strconv"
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
