package plate

import "testing"

func TestNormalize(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		// Typed in Cyrillic, in Latin, with separators and in lower case: one plate.
		{"АА 1234 ВВ", "AA1234BB"},
		{"aa-1234-bb", "AA1234BB"},
		{"аа1234вв", "AA1234BB"},
		{"КА 0001 ХО", "KA0001XO"},
		{"ІР·5555·СТ", "IP5555CT"},
		// Greek look-alikes.
		{"ΙΚΧ-1234", "IKX1234"},
		// Letters that look like nothing Latin stay (other scripts are real plates).
		{"Б 123 Д", "Б123Д"},
		// Diacritics are part of real plates and are kept.
		{"MÜ-AB 123", "MÜAB123"},
		{"LÖ X 99", "LÖX99"},
		{"BG 123-AŠ", "BG123AŠ"},
		{"NS 55-ŽĐ", "NS55ŽĐ"},
		// A decomposed Ü becomes the composed one.
		{"MÜ 1", "MÜ1"},
		// Full-width forms.
		{"ＡＢ１２", "AB12"},
		// O and 0 differ.
		{"O0O0", "O0O0"},
		{"  ", ""},
		{"--..", ""},
	} {
		if got := Normalize(c.in); got != c.want {
			t.Errorf("Normalize(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestValid(t *testing.T) {
	for in, want := range map[string]bool{"": false, "A": false, "A1": true, "AA1234BB": true,
		"1234567890123456": true, "12345678901234567": false, "MÜ1": true} {
		if got := Valid(in); got != want {
			t.Errorf("Valid(%q) = %v", in, got)
		}
	}
}

func TestSpaced(t *testing.T) {
	for in, want := range map[string]string{"KA4805TB": "KA 4805 TB", "WWM2026XYZ": "WWM 2026 XYZ", "MÜ1": "MÜ 1",
		"1A2B34": "1A2B34", "TAXI": "TAXI", "": ""} {
		if got := Spaced(in); got != want {
			t.Errorf("Spaced(%q) = %q, want %q", in, got, want)
		}
	}
}
