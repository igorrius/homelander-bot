package sqlite

import (
	"database/sql/driver"
	"strings"

	sqlite "modernc.org/sqlite"
)

// fold(x) lowers a text in every script: SQLite's own lower() and LIKE only fold ASCII, so "ліфт" would not find
// "Ліфт". Searches compare fold(column) with a query lowered in Go.
func init() {
	sqlite.MustRegisterDeterministicScalarFunction("fold", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		switch v := args[0].(type) {
		case string:
			return strings.ToLower(v), nil
		case []byte:
			return strings.ToLower(string(v)), nil
		default:
			return v, nil
		}
	})
}
