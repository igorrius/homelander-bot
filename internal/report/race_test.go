//go:build race

package report_test

// raceOn is set under -race, which makes drawing many times slower; the
// heaviest checks run without it.
const raceOn = true
