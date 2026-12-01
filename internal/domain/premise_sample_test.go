package domain_test

import (
	"os"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The sample files in the docs read without errors.
func TestDocsSampleFiles(t *testing.T) {
	for _, f := range []string{"../../docs/public/samples/premises-sample-en.csv", "../../docs/public/samples/premises-sample-uk.csv"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		rows, err := domain.ParsePremiseCSV(b)
		if err != nil || len(rows) != 6 {
			t.Fatalf("%s: %d rows, %v", f, len(rows), err)
		}
		for _, r := range rows {
			if len(r.Errors) > 0 || r.AreaTotal == nil {
				t.Errorf("%s line %d: %+v", f, r.Line, r)
			}
		}
	}
}
