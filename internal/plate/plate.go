// Package plate brings a vehicle registration plate to one form, the same for
// every way a person may type it, in any country.
//
// The form is not a country's format: it only removes what differs between
// two people typing the same plate. Unicode NFKC, then upper case; every
// separator (space, dash, dot, middle dot) is dropped; Cyrillic and Greek
// letters that look like Latin ones become Latin, as plates in Cyrillic and
// Greek countries use only those. Every other letter stays as it is: Ü, Š and
// other scripts are part of real plates, so diacritics are not stripped, and
// O and 0 are never merged.
package plate

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Limits of a normalised plate, in letters and digits.
const (
	MinLen = 2
	MaxLen = 16
)

// lookalikes maps upper-case Cyrillic and Greek letters to the Latin letter they look like.
var lookalikes = map[rune]rune{
	// Cyrillic
	'А': 'A', 'В': 'B', 'Е': 'E', 'І': 'I', 'К': 'K', 'М': 'M', 'Н': 'H', 'О': 'O', 'Р': 'P',
	'С': 'C', 'Т': 'T', 'У': 'Y', 'Х': 'X', 'Ј': 'J', 'Ѕ': 'S',
	// Greek
	'Α': 'A', 'Β': 'B', 'Ε': 'E', 'Ζ': 'Z', 'Η': 'H', 'Ι': 'I', 'Κ': 'K', 'Μ': 'M', 'Ν': 'N',
	'Ο': 'O', 'Ρ': 'P', 'Τ': 'T', 'Υ': 'Y', 'Χ': 'X',
}

// Display returns the plate as people see it: the way it was typed, in upper case (Unicode NFKC first),
// with runs of spaces made one. Separators and the script stay, so "ка 1609-тв" shows as "КА 1609-ТВ".
func Display(s string) string {
	return strings.Join(strings.Fields(strings.ToUpper(norm.NFKC.String(s))), " ")
}

// Normalize returns the plate's one form: only letters and digits, upper case,
// look-alike letters in Latin. It may be empty.
func Normalize(s string) string {
	s = strings.ToUpper(norm.NFKC.String(s))
	var b strings.Builder
	for _, r := range s {
		switch {
		case unicode.IsLetter(r):
			if l, ok := lookalikes[r]; ok {
				r = l
			}
			b.WriteRune(r)
		case unicode.IsDigit(r):
			b.WriteRune(r)
		case unicode.Is(unicode.Mn, r):
			// A combining mark NFKC could not join to its letter stays with it.
			b.WriteRune(r)
		}
	}
	return norm.NFC.String(b.String())
}

// Valid reports whether a normalised plate has a sensible length and at least one digit or letter.
func Valid(n string) bool {
	c := utf8.RuneCountInString(n)
	return c >= MinLen && c <= MaxLen
}
