package sqlite

import (
	"io/fs"
	"strings"
)

// RegisteredStatusSeed is the statement of migration 0017 that adds the
// "registered" status, so a test can run it a second time.
var RegisteredStatusSeed = func() string {
	b, err := fs.ReadFile(Migrations, "0017_polls.sql")
	if err != nil {
		panic(err)
	}
	s := string(b)
	start := strings.Index(s, "INSERT OR IGNORE INTO residency_statuses")
	return s[start : start+strings.Index(s[start:], ";")+1]
}()
