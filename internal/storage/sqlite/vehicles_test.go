package sqlite_test

import (
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

// TestVehicleSearchNoContacts (spec §5.4): without contacts the search matches the owner's name and the plate, never
// the owner's phone, so a result can't tell whose number it is.
func TestVehicleSearchNoContacts(t *testing.T) {
	db := sqlitetest.New(t)
	owner := mkUser(t, sqlite.Users{DB: db}, "+15550101234", "Olena", "Owner")
	cars := sqlite.Vehicles{DB: db}
	if err := cars.Create(ctx, &domain.Vehicle{UserID: owner.ID, Name: "Blue", PlateNorm: "AA1234BB"}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		q          string
		noContacts bool
		want       int
	}{
		{"5550101234", false, 1},
		{"5550101234", true, 0},
		{"Olena", false, 1},
		{"Olena", true, 1},
		{"AA1234", true, 1},
	} {
		rows, total, err := cars.List(ctx, domain.VehicleQuery{Q: tc.q, NoContacts: tc.noContacts, Limit: 10})
		if err != nil || total != tc.want || len(rows) != tc.want {
			t.Errorf("List(%q, NoContacts %v) = %d rows, total %d, %v; want %d", tc.q, tc.noContacts, len(rows), total, err, tc.want)
		}
	}
}
