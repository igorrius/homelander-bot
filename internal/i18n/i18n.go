// Package i18n renders backend and bot texts in the person's language.
package i18n

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	goi18n "github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

// Bundle holds the loaded messages of every supported locale.
type Bundle struct {
	fsys    fs.FS
	builtin []string
	def     string

	// The loaded texts: the shipped files and the language packs (SetPacks).
	mu        sync.RWMutex
	bundle    *goi18n.Bundle
	supported []string

	// The community's choice (SetEnabled): the languages people may get and
	// the one everybody else gets. Unset, every supported locale is on and the
	// default is the configured one.
	enabled []string
	site    string
}

// New loads <locale>.json for every supported locale from fsys.
func New(fsys fs.FS, defaultLocale string, supported []string) (*Bundle, error) {
	if !slices.Contains(supported, defaultLocale) {
		return nil, fmt.Errorf("default locale %q is not supported", defaultLocale)
	}
	b := &Bundle{fsys: fsys, builtin: slices.Clone(supported), def: defaultLocale}
	if err := b.SetPacks(nil); err != nil {
		return nil, err
	}
	return b, nil
}

// SetPacks loads the shipped texts again with the given language packs (code
// → a nested JSON file like the shipped ones). A pack for a shipped language
// is ignored. The community's languages are kept where they still exist.
func (b *Bundle) SetPacks(packs map[string][]byte) error {
	nb := goi18n.NewBundle(language.MustParse(b.def))
	nb.RegisterUnmarshalFunc("json", json.Unmarshal)
	for _, loc := range b.builtin {
		if _, err := nb.LoadMessageFileFS(b.fsys, loc+".json"); err != nil {
			return fmt.Errorf("load locale %s: %w", loc, err)
		}
	}
	supported := slices.Clone(b.builtin)
	codes := make([]string, 0, len(packs))
	for code := range packs {
		if !slices.Contains(b.builtin, code) {
			codes = append(codes, code)
		}
	}
	slices.Sort(codes)
	for _, code := range codes {
		if _, err := nb.ParseMessageFileBytes(packs[code], code+".json"); err != nil {
			return fmt.Errorf("load language pack %s: %w", code, err)
		}
		supported = append(supported, code)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.bundle, b.supported = nb, supported
	b.enabled = slices.DeleteFunc(b.enabled, func(l string) bool { return !slices.Contains(supported, l) })
	if !slices.Contains(b.enabled, b.site) {
		b.site = ""
	}
	return nil
}

// SetEnabled records the community's languages: Pick answers only with one
// of enabled, else with def. Locales not supported are ignored; an empty
// enabled list turns every supported locale back on.
func (b *Bundle) SetEnabled(enabled []string, def string) {
	var on []string
	for _, l := range b.Supported() {
		if slices.Contains(enabled, l) {
			on = append(on, l)
		}
	}
	if !slices.Contains(on, def) {
		def = ""
	}
	b.mu.Lock()
	b.enabled, b.site = on, def
	b.mu.Unlock()
}

// Supported returns every locale the bundle has texts for: the shipped ones,
// then the language packs.
func (b *Bundle) Supported() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return slices.Clone(b.supported)
}

// Enabled returns the locales people may get, in the supported order.
func (b *Bundle) Enabled() []string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if len(b.enabled) == 0 {
		return slices.Clone(b.supported)
	}
	return slices.Clone(b.enabled)
}

// Default returns the community's language, else the configured default.
func (b *Bundle) Default() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	if b.site != "" {
		return b.site
	}
	if len(b.enabled) > 0 && !slices.Contains(b.enabled, b.def) {
		return b.enabled[0]
	}
	return b.def
}

// Pick returns the first enabled locale among candidates ("en-GB" → "en"),
// else the default.
func (b *Bundle) Pick(candidates ...string) string {
	enabled := b.Enabled()
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		if c == "" {
			continue
		}
		tag, err := language.Parse(c)
		if err != nil {
			continue
		}
		base, _ := tag.Base()
		if slices.Contains(enabled, base.String()) {
			return base.String()
		}
	}
	return b.Default()
}

// T renders message id in locale. data fills {{.Name}} templates; a non-nil
// count selects the plural form. A message missing in locale falls back to the
// default locale; missing everywhere, T returns id.
func (b *Bundle) T(locale, id string, data map[string]any, count any) string {
	cfg := &goi18n.LocalizeConfig{MessageID: id, TemplateData: data, PluralCount: count}
	// go-i18n picks one language per localizer and does not fall back per
	// message, so the default locale is tried on its own.
	b.mu.RLock()
	bundle := b.bundle
	b.mu.RUnlock()
	for _, l := range []string{b.Pick(locale), b.Default(), b.def} {
		if s, err := goi18n.NewLocalizer(bundle, l).Localize(cfg); err == nil && s != "" {
			return s
		}
	}
	return id
}
