package domain

import "testing"

// The proposal's summary names the module in the community's language: its
// name, not a language code.
func TestModuleName(t *testing.T) {
	names := map[string]string{"en": "Weather", "uk": "Погода"}
	for _, c := range []struct {
		names      map[string]string
		lang, want string
	}{
		{names, "uk", "Погода"},
		{names, "en", "Weather"},
		{names, "de", "Weather"},
		{map[string]string{"uk": "Погода"}, "en", "Погода"},
		{map[string]string{"en": " "}, "en", "weather"},
	} {
		if got := moduleName(c.names, c.lang, "weather"); got != c.want {
			t.Errorf("moduleName(%v, %q) = %q, want %q", c.names, c.lang, got, c.want)
		}
	}
}
