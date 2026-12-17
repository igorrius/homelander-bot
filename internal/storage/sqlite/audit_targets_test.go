package sqlite_test

import (
	"testing"

	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

// Every kind's query runs against the current schema: a target that does not exist comes back as deleted, not as an
// error (a dropped column once left a whole page of the log unnamed).
func TestAuditTargetKindsQueryTheSchema(t *testing.T) {
	db := sqlitetest.New(t)
	audit := sqlite.Audit{DB: db}
	for _, kind := range sqlite.AuditTargetKinds() {
		target := kind + ":999999"
		got, err := audit.Targets(ctx, []string{target})
		if err != nil {
			t.Fatalf("%s: %v", kind, err)
		}
		if kind == "module" {
			// A missing module with no kept name is left to the panel (built-in modules have no row).
			continue
		}
		if tg, ok := got[target]; !ok || !tg.Gone {
			t.Errorf("%s: %+v, %v; want a deleted target (did its query fail?)", kind, tg, ok)
		}
	}
}
