package privacy

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"text/template"
)

//go:embed packs
var embedded embed.FS

// Template names of a pack's texts, per locale.
const (
	TemplatePolicy      = "policy"
	TemplateAttestation = "attestation"
	TemplateBotStart    = "bot-start"
)

// ConsentTemplate is the name of the consent text template of a category.
func ConsentTemplate(category string) string { return "consent-" + category }

// EmptyPack is the code of the pack a community starts from when no country pack fits.
const EmptyPack = "empty"

// Link is a titled URL.
type Link struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Pack pre-fills a community's rules and texts for a country. It only fills: nothing in it
// applies until a community publishes it as its own.
type Pack struct {
	Code       string            `json:"code"`
	Names      map[string]string `json:"names"`   // by locale
	Version    string            `json:"version"` // bumped when the rules or texts change
	ReviewedAt string            `json:"reviewedAt,omitempty"`
	Law        []Link            `json:"law,omitempty"`
	Authority  *Link             `json:"authority,omitempty"`
	Locales    []string          `json:"locales"`
	Rules      Rules             `json:"rules"`

	templates map[string]*template.Template // "<locale>/<name>"
}

// Name returns the pack's name in locale, or in its first locale.
func (p *Pack) Name(locale string) string {
	if n, ok := p.Names[locale]; ok {
		return n
	}
	for _, l := range p.Locales {
		if n, ok := p.Names[l]; ok {
			return n
		}
	}
	return p.Code
}

// HasTemplate reports whether the pack has template name in locale.
func (p *Pack) HasTemplate(locale, name string) bool {
	_, ok := p.templates[locale+"/"+name]
	return ok
}

// Controller kinds. A controller is a natural or a legal person: a community that is not registered
// as a legal person (neighbours without an HOA) cannot be one, so its admins are.
const (
	ControllerOrganization = "organization" // an HOA, a managing company or another legal person
	ControllerPerson       = "person"       // one or more natural persons, usually the site's admins
)

// Controller is who decides why and how the personal data is processed and answers for it: the
// legal or natural person(s) running this Homelander, not the community as such.
type Controller struct {
	Kind        string `json:"kind,omitempty"` // ControllerOrganization or ControllerPerson; "" until an admin chose
	Name        string `json:"name"`
	Code        string `json:"code,omitempty"` // a registration number, when there is one
	Address     string `json:"address,omitempty"`
	Contact     string `json:"contact"` // where people send requests about their data
	Responsible string `json:"responsible,omitempty"`
	// Processors process the data on the controller's behalf: hosting, backup storage, AI assistants.
	Processors []Processor `json:"processors,omitempty"`
}

// Processor is someone the controller has process the data on its behalf.
type Processor struct {
	Name    string `json:"name"`
	Purpose string `json:"purpose,omitempty"` // what it does with the data
	Country string `json:"country,omitempty"` // where it processes the data
}

// ValidControllerKind reports whether k is a controller kind ("" means not chosen yet).
func ValidControllerKind(k string) bool {
	return k == "" || k == ControllerOrganization || k == ControllerPerson
}

// PurposeText is a purpose as the texts show it.
type PurposeText struct {
	Code        string
	Category    string
	Title       string
	Description string
	Data        []string // what is processed, in words
	Optional    bool
	Rule        Rule
}

// TemplateData fills a pack's templates.
type TemplateData struct {
	Controller Controller
	Community  string // the community's name, for the texts that need it
	PolicyURL  string
	Purpose    PurposeText   // the one a consent or attestation text is about
	Purposes   []PurposeText // every purpose, for the policy
	Rules      Rules
	Law        []Link
	Authority  *Link
}

// Render fills template name in locale; it fails on a missing template or an unknown field.
func (p *Pack) Render(locale, name string, d TemplateData) (string, error) {
	t, ok := p.templates[locale+"/"+name]
	if !ok {
		return "", fmt.Errorf("pack %s has no template %s/%s", p.Code, locale, name)
	}
	if d.Law == nil {
		d.Law = p.Law
	}
	if d.Authority == nil {
		d.Authority = p.Authority
	}
	var b bytes.Buffer
	if err := t.Execute(&b, d); err != nil {
		return "", fmt.Errorf("pack %s template %s/%s: %w", p.Code, locale, name, err)
	}
	return b.String(), nil
}

// Packs are the packs shipped in the binary, by code.
type Packs map[string]*Pack

// Get returns a pack; ok is false for an unknown code.
func (ps Packs) Get(code string) (*Pack, bool) {
	p, ok := ps[code]
	return p, ok
}

// Codes lists the packs' codes, the empty pack last.
func (ps Packs) Codes() []string {
	out := make([]string, 0, len(ps))
	for c := range ps {
		if c != EmptyPack {
			out = append(out, c)
		}
	}
	sort.Strings(out)
	if _, ok := ps[EmptyPack]; ok {
		out = append(out, EmptyPack)
	}
	return out
}

// Builtin loads the packs shipped in the binary.
func Builtin() (Packs, error) {
	sub, err := fs.Sub(embedded, "packs")
	if err != nil {
		return nil, err
	}
	return Load(sub)
}

// Load reads every pack in fsys: a directory per pack with pack.json and templates/<locale>/*.md.
func Load(fsys fs.FS) (Packs, error) {
	dirs, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	out := Packs{}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		p, err := loadPack(fsys, d.Name())
		if err != nil {
			return nil, err
		}
		out[p.Code] = p
	}
	if _, ok := out[EmptyPack]; !ok {
		return nil, errors.New("privacy: the empty pack is missing")
	}
	return out, nil
}

var templateFuncs = template.FuncMap{
	"join": func(sep string, items []string) string {
		var b bytes.Buffer
		for i, s := range items {
			if i > 0 {
				b.WriteString(sep)
			}
			b.WriteString(s)
		}
		return b.String()
	},
}

func loadPack(fsys fs.FS, dir string) (*Pack, error) {
	raw, err := fs.ReadFile(fsys, path.Join(dir, "pack.json"))
	if err != nil {
		return nil, fmt.Errorf("privacy pack %s: %w", dir, err)
	}
	p := &Pack{}
	if err := json.Unmarshal(raw, p); err != nil {
		return nil, fmt.Errorf("privacy pack %s: %w", dir, err)
	}
	if p.Code != dir {
		return nil, fmt.Errorf("privacy pack %s: code %q differs from its directory", dir, p.Code)
	}
	if p.Version == "" || len(p.Locales) == 0 {
		return nil, fmt.Errorf("privacy pack %s: version and locales are required", dir)
	}
	if err := p.Rules.Validate(); err != nil {
		return nil, fmt.Errorf("privacy pack %s: %w", dir, err)
	}
	p.templates = map[string]*template.Template{}
	for _, loc := range p.Locales {
		files, err := fs.Glob(fsys, path.Join(dir, "templates", loc, "*.md"))
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			body, err := fs.ReadFile(fsys, f)
			if err != nil {
				return nil, err
			}
			name := path.Base(f)
			name = name[:len(name)-len(".md")]
			t, err := template.New(name).Funcs(templateFuncs).Option("missingkey=error").Parse(string(body))
			if err != nil {
				return nil, fmt.Errorf("privacy pack %s: %w", dir, err)
			}
			p.templates[loc+"/"+name] = t
		}
	}
	if err := p.check(); err != nil {
		return nil, fmt.Errorf("privacy pack %s: %w", dir, err)
	}
	return p, nil
}

// check makes sure every locale has the texts the rules need and that they render.
func (p *Pack) check() error {
	sample := TemplateData{
		Controller: Controller{Name: "N", Code: "C", Address: "A", Contact: "c", Responsible: "R"},
		PolicyURL:  "https://example.org/p/privacy",
		Rules:      p.Rules,
	}
	for _, c := range Categories {
		sample.Purposes = append(sample.Purposes, PurposeText{Code: "m." + c, Category: c, Title: "T", Description: "D",
			Data: []string{"x", "y"}, Rule: p.Rules.For("m."+c, c)})
	}
	for _, loc := range p.Locales {
		need := []string{TemplatePolicy, TemplateAttestation, TemplateBotStart}
		for _, c := range Categories {
			if r := p.Rules.Categories[c]; r.Basis == BasisConsent {
				need = append(need, ConsentTemplate(c))
			}
		}
		for _, name := range need {
			if !p.HasTemplate(loc, name) {
				return fmt.Errorf("locale %s has no %s.md", loc, name)
			}
		}
		for key := range p.templates {
			if path.Dir(key) != loc {
				continue
			}
			d := sample
			d.Purpose = sample.Purposes[slices.IndexFunc(sample.Purposes, func(pt PurposeText) bool { return pt.Category == CategoryAccount })]
			if _, err := p.Render(loc, path.Base(key), d); err != nil {
				return err
			}
		}
	}
	return nil
}
