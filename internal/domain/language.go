package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"
	"text/template"
	"time"
	"unicode/utf8"

	"golang.org/x/text/feature/plural"
	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// A LanguagePack is an interface language added without a release (#214):
// the site's and the bot's texts translated, usually by an admin's agent.
// Bot and Web are flat, key → text; a plural form of the bot is
// "<key>.<form>" ("bot.polls.voters.few").
type LanguagePack struct {
	Code      string
	Name      string // the language's own name
	Bot       map[string]string
	Web       map[string]string
	UpdatedBy *int64
	UpdatedAt time.Time
}

// LanguagePackRepo stores language packs.
type LanguagePackRepo interface {
	List(ctx context.Context) ([]LanguagePack, error)
	Get(ctx context.Context, code string) (LanguagePack, error)
	Save(ctx context.Context, p LanguagePack) error
	Delete(ctx context.Context, code string) error
}

// The parts of a language: the bot and backend texts, and the site's.
const (
	PartBot = "bot"
	PartWeb = "web"
)

// Audit actions of languages (in the site's area).
const (
	ActLanguageAdded   = "site.language_added"
	ActLanguageUpdated = "site.language_updated"
	ActLanguageDeleted = "site.language_deleted"
)

// LanguageTarget is the audit target of a language.
func LanguageTarget(code string) string { return "language:" + code }

// Limits of language packs.
const (
	maxLanguageName  = 40
	maxLanguageText  = 4000
	languagePageSize = 200
	maxLanguagePage  = 500
)

var (
	languageCode   = regexp.MustCompile(`^[a-z]{2,3}$`)
	botPlaceholder = regexp.MustCompile(`\.([A-Za-z_][A-Za-z0-9_]*)`)
	botAction      = regexp.MustCompile(`{{[^}]*}}`)
	webPlaceholder = regexp.MustCompile(`{{\s*([A-Za-z_][A-Za-z0-9_.]*)\s*}}`)
	pluralForms    = []string{"zero", "one", "two", "few", "many", "other"}
)

// LanguageSources are the texts the system ships, flat per part and locale.
type LanguageSources struct {
	bot, web map[string]map[string]string // locale → key → text
	units    map[string][]sourceUnit      // part → the units to translate, sorted by key
}

// sourceUnit is one thing to translate: a text, or a bot plural group.
type sourceUnit struct {
	Key    string
	Plural bool
}

// LoadLanguageSources reads <locale>.json of every locale from bot (the
// backend's nested go-i18n files) and web (the site's nested i18next files).
// The units to translate are those of reference (English).
func LoadLanguageSources(bot, web fs.FS, locales []string, reference string) (*LanguageSources, error) {
	s := &LanguageSources{bot: map[string]map[string]string{}, web: map[string]map[string]string{}, units: map[string][]sourceUnit{}}
	for _, l := range locales {
		for part, fsys := range map[string]fs.FS{PartBot: bot, PartWeb: web} {
			raw, err := fs.ReadFile(fsys, l+".json")
			if err != nil {
				return nil, fmt.Errorf("%s texts %s: %w", part, l, err)
			}
			var tree map[string]any
			if err := json.Unmarshal(raw, &tree); err != nil {
				return nil, fmt.Errorf("%s texts %s: %w", part, l, err)
			}
			flat := map[string]string{}
			flatten(tree, "", flat)
			if part == PartBot {
				s.bot[l] = flat
			} else {
				s.web[l] = flat
			}
		}
	}
	if _, ok := s.bot[reference]; !ok {
		return nil, fmt.Errorf("reference locale %q not loaded", reference)
	}
	for part, flat := range map[string]map[string]string{PartBot: s.bot[reference], PartWeb: s.web[reference]} {
		seen := map[string]bool{}
		var units []sourceUnit
		for k := range flat {
			u := sourceUnit{Key: k}
			if part == PartBot {
				if base, ok := pluralBase(k, flat); ok {
					u = sourceUnit{Key: base, Plural: true}
				}
			}
			if !seen[u.Key] {
				seen[u.Key] = true
				units = append(units, u)
			}
		}
		sort.Slice(units, func(i, j int) bool { return units[i].Key < units[j].Key })
		s.units[part] = units
	}
	return s, nil
}

// flatten turns a nested JSON object into "a.b.c" → text.
func flatten(tree map[string]any, prefix string, out map[string]string) {
	for k, v := range tree {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}
		switch v := v.(type) {
		case map[string]any:
			flatten(v, key, out)
		case string:
			out[key] = v
		}
	}
}

// unflatten turns "a.b.c" → text back into a nested object.
func unflatten(flat map[string]string) map[string]any {
	out := map[string]any{}
	for _, k := range slices.Sorted(maps.Keys(flat)) {
		parts := strings.Split(k, ".")
		node := out
		ok := true
		for _, p := range parts[:len(parts)-1] {
			next, exists := node[p]
			if !exists {
				m := map[string]any{}
				node[p] = m
				node = m
				continue
			}
			m, isMap := next.(map[string]any)
			if !isMap {
				ok = false
				break
			}
			node = m
		}
		if ok {
			if _, isMap := node[parts[len(parts)-1]].(map[string]any); !isMap {
				node[parts[len(parts)-1]] = flat[k]
			}
		}
	}
	return out
}

// pluralBase says whether key is a plural form of a group in flat ("x.one"
// whose siblings are all plural forms, one of them "other").
func pluralBase(key string, flat map[string]string) (string, bool) {
	i := strings.LastIndexByte(key, '.')
	if i < 0 || !slices.Contains(pluralForms, key[i+1:]) {
		return "", false
	}
	base := key[:i]
	if _, ok := flat[base+".other"]; !ok {
		return "", false
	}
	for k := range flat {
		if strings.HasPrefix(k, base+".") && !slices.Contains(pluralForms, k[len(base)+1:]) {
			return "", false
		}
	}
	return base, true
}

// PluralForms are the plural forms a language needs for whole numbers, in
// the order of the CLDR ("one", "few", "many", "other" for Polish).
func PluralForms(code string) []string {
	tag, err := language.Parse(code)
	if err != nil {
		return []string{"other"}
	}
	names := map[plural.Form]string{plural.Zero: "zero", plural.One: "one", plural.Two: "two", plural.Few: "few", plural.Many: "many", plural.Other: "other"}
	seen := map[string]bool{"other": true}
	for i := 0; i <= 1000; i++ {
		seen[names[plural.Cardinal.MatchPlural(tag, i, 0, 0, 0, 0)]] = true
	}
	var out []string
	for _, f := range pluralForms {
		if seen[f] {
			out = append(out, f)
		}
	}
	return out
}

// LanguageName is a language's name in itself ("polski"), else its code.
func LanguageName(code string) string {
	tag, err := language.Parse(code)
	if err != nil {
		return code
	}
	if n := display.Self.Name(tag); n != "" {
		return n
	}
	return code
}

// LanguageService manages the languages added as packs.
type LanguageService struct {
	R       Repos
	Now     func() time.Time
	Sources *LanguageSources
	// Builtin are the languages the system ships; Reference the one the
	// units to translate come from (English).
	Builtin   []string
	Reference string
	// Changed runs after a pack changed (the bot's texts reload).
	Changed func(ctx context.Context) error
	// Enabled says which languages the community uses (a pack in use cannot be deleted).
	Enabled func(ctx context.Context) ([]string, error)
}

// LanguageCoverage counts the units of one part translated well.
type LanguageCoverage struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// LanguageInfo is one language the server speaks or has a pack for.
type LanguageInfo struct {
	Code    string
	Name    string
	Builtin bool
	Bot     LanguageCoverage
	Web     LanguageCoverage
	// Complete: every unit of both parts is translated well (a pack can be
	// turned on only then; built-in languages always are).
	Complete bool
}

// LanguageProblem is one text of a pack that is missing or wrong.
type LanguageProblem struct {
	Part   string `json:"part"`
	Key    string `json:"key"`
	Reason string `json:"reason"` // missing, placeholders, template, too_long, unknown, forms
}

// LanguageString is one unit to translate, with its source and what the pack has.
type LanguageString struct {
	Key    string
	Source string
	// SourceForms and Forms are set for a bot plural group: the source's
	// forms, and the forms the language needs.
	SourceForms  map[string]string
	Forms        []string
	Current      string
	CurrentForms map[string]string
}

// LanguageStringsQuery selects units to translate.
type LanguageStringsQuery struct {
	Code        string
	Part        string
	From        string // source language; default the reference
	Prefix      string
	MissingOnly bool
	Offset      int
	Limit       int
}

func (s *LanguageService) audit(ctx context.Context, a Actor, action, code string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: LanguageTarget(code), Details: a.AuditDetails(details), IP: a.IP})
}

func (s *LanguageService) changed(ctx context.Context) error {
	if s.Changed == nil {
		return nil
	}
	return s.Changed(ctx)
}

func (s *LanguageService) flat(part string) map[string]map[string]string {
	if part == PartBot {
		return s.Sources.bot
	}
	return s.Sources.web
}

func checkPart(part string) error {
	if part != PartBot && part != PartWeb {
		return &ValidationError{Fields: map[string]string{"part": "invalid"}}
	}
	return nil
}

// Languages lists the built-in languages, then the packs, with coverage.
func (s *LanguageService) Languages(ctx context.Context) ([]LanguageInfo, error) {
	var out []LanguageInfo
	for _, l := range s.Builtin {
		b, w := len(s.Sources.units[PartBot]), len(s.Sources.units[PartWeb])
		out = append(out, LanguageInfo{Code: l, Name: LanguageName(l), Builtin: true, Complete: true,
			Bot: LanguageCoverage{b, b}, Web: LanguageCoverage{w, w}})
	}
	packs, err := s.R.LanguagePacks.List(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range packs {
		out = append(out, s.info(p))
	}
	return out, nil
}

// Codes returns every language the server can speak: built-in, then packs.
func (s *LanguageService) Codes(ctx context.Context) ([]string, error) {
	out := slices.Clone(s.Builtin)
	packs, err := s.R.LanguagePacks.List(ctx)
	for _, p := range packs {
		out = append(out, p.Code)
	}
	return out, err
}

func (s *LanguageService) info(p LanguagePack) LanguageInfo {
	bot, web, _ := s.check(p, 0)
	return LanguageInfo{Code: p.Code, Name: p.Name, Bot: bot, Web: web,
		Complete: bot.Done == bot.Total && web.Done == web.Total}
}

// check counts the good units of a pack and lists up to limit problems
// (limit 0: none, -1: all).
func (s *LanguageService) check(p LanguagePack, limit int) (bot, web LanguageCoverage, problems []LanguageProblem) {
	add := func(part, key, reason string) {
		if limit < 0 || len(problems) < limit {
			problems = append(problems, LanguageProblem{Part: part, Key: key, Reason: reason})
		}
	}
	forms := PluralForms(p.Code)
	for _, part := range []string{PartBot, PartWeb} {
		have := p.Bot
		if part == PartWeb {
			have = p.Web
		}
		cov := LanguageCoverage{Total: len(s.Sources.units[part])}
		known := map[string]bool{}
		for _, u := range s.Sources.units[part] {
			if u.Plural {
				for _, f := range pluralForms {
					known[u.Key+"."+f] = true
				}
				got := map[string]string{}
				for _, f := range forms {
					if v, ok := have[u.Key+"."+f]; ok {
						got[f] = v
					}
				}
				if len(got) == 0 {
					add(part, u.Key, "missing")
					continue
				}
				if len(got) < len(forms) {
					add(part, u.Key, "forms")
					continue
				}
				if r := s.checkForms(u.Key, got); r != "" {
					add(part, u.Key, r)
					continue
				}
				cov.Done++
				continue
			}
			known[u.Key] = true
			v, ok := have[u.Key]
			if !ok {
				add(part, u.Key, "missing")
				continue
			}
			if r := s.checkText(part, u.Key, v); r != "" {
				add(part, u.Key, r)
				continue
			}
			cov.Done++
		}
		for _, k := range slices.Sorted(maps.Keys(have)) {
			if !known[k] {
				add(part, k, "unknown")
			}
		}
		if part == PartBot {
			bot = cov
		} else {
			web = cov
		}
	}
	return bot, web, problems
}

// placeholders are the names a text fills in: {{.Name}} for the bot,
// {{name}} for the site.
func placeholders(part, text string) []string {
	var names []string
	if part == PartBot {
		for _, action := range botAction.FindAllString(text, -1) {
			for _, m := range botPlaceholder.FindAllStringSubmatch(action, -1) {
				names = append(names, m[1])
			}
		}
	} else {
		for _, m := range webPlaceholder.FindAllStringSubmatch(text, -1) {
			names = append(names, m[1])
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// checkText checks one translated text against the reference source: ""
// when it is good, else the reason.
func (s *LanguageService) checkText(part, key, text string) string {
	src := s.flat(part)[s.Reference][key]
	switch {
	case strings.TrimSpace(text) == "":
		return "missing"
	case utf8.RuneCountInString(text) > maxLanguageText:
		return "too_long"
	case !slices.Equal(placeholders(part, text), placeholders(part, src)):
		return "placeholders"
	case part == PartBot && !parses(text):
		return "template"
	}
	return ""
}

// checkForms checks the forms of a bot plural group: each parses and fills in
// only names the source's forms know.
func (s *LanguageService) checkForms(key string, forms map[string]string) string {
	allowed := map[string]bool{}
	for _, f := range pluralForms {
		if src, ok := s.Sources.bot[s.Reference][key+"."+f]; ok {
			for _, n := range placeholders(PartBot, src) {
				allowed[n] = true
			}
		}
	}
	for _, text := range forms {
		switch {
		case strings.TrimSpace(text) == "":
			return "missing"
		case utf8.RuneCountInString(text) > maxLanguageText:
			return "too_long"
		case !parses(text):
			return "template"
		}
		for _, n := range placeholders(PartBot, text) {
			if !allowed[n] {
				return "placeholders"
			}
		}
	}
	return ""
}

func parses(text string) bool {
	_, err := template.New("t").Option("missingkey=zero").Parse(text)
	return err == nil
}

// Add creates an empty pack for a language the system does not ship; it is
// off until an admin or an agent turns it on.
func (s *LanguageService) Add(ctx context.Context, code, name string, a Actor) (LanguageInfo, error) {
	code, name = strings.ToLower(strings.TrimSpace(code)), strings.TrimSpace(name)
	v := validation{}
	if _, err := language.ParseBase(code); err != nil || !languageCode.MatchString(code) {
		v.add("code", "invalid")
	} else if slices.Contains(s.Builtin, code) {
		v.add("code", "taken")
	}
	if name == "" {
		name = LanguageName(code)
	}
	if utf8.RuneCountInString(name) > maxLanguageName {
		v.add("name", "too_long")
	}
	if err := v.err(); err != nil {
		return LanguageInfo{}, err
	}
	p := LanguagePack{Code: code, Name: name, Bot: map[string]string{}, Web: map[string]string{}, UpdatedBy: a.UserID, UpdatedAt: s.Now()}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := s.R.LanguagePacks.Get(ctx, code); err == nil {
			return &ValidationError{Fields: map[string]string{"code": "taken"}}
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.R.LanguagePacks.Save(ctx, p); err != nil {
			return err
		}
		return s.audit(ctx, a, ActLanguageAdded, code, map[string]any{"name": name})
	})
	if err != nil {
		return LanguageInfo{}, err
	}
	return s.info(p), s.changed(ctx)
}

func (s *LanguageService) pack(ctx context.Context, code string) (LanguagePack, error) {
	if slices.Contains(s.Builtin, code) {
		return LanguagePack{}, &ValidationError{Fields: map[string]string{"code": "builtin"}}
	}
	return s.R.LanguagePacks.Get(ctx, code)
}

// Strings lists the units to translate of one part of a pack, with the
// source text in q.From and what the pack has, by key; total counts every
// unit the query selects.
func (s *LanguageService) Strings(ctx context.Context, q LanguageStringsQuery) ([]LanguageString, int, error) {
	if err := checkPart(q.Part); err != nil {
		return nil, 0, err
	}
	p, err := s.pack(ctx, q.Code)
	if err != nil {
		return nil, 0, err
	}
	from := q.From
	if from == "" {
		from = s.Reference
	}
	if !slices.Contains(s.Builtin, from) {
		return nil, 0, &ValidationError{Fields: map[string]string{"from": "invalid"}}
	}
	if q.Limit <= 0 {
		q.Limit = languagePageSize
	}
	q.Limit = min(q.Limit, maxLanguagePage)
	have, src := p.Bot, s.flat(q.Part)[from]
	if q.Part == PartWeb {
		have = p.Web
	}
	forms := PluralForms(p.Code)
	var all []LanguageString
	for _, u := range s.Sources.units[q.Part] {
		if q.Prefix != "" && !strings.HasPrefix(u.Key, q.Prefix) {
			continue
		}
		ls := LanguageString{Key: u.Key}
		if u.Plural {
			ls.SourceForms, ls.Forms, ls.CurrentForms = map[string]string{}, forms, map[string]string{}
			for _, f := range pluralForms {
				if v, ok := src[u.Key+"."+f]; ok {
					ls.SourceForms[f] = v
				}
			}
			if len(ls.SourceForms) == 0 { // the source language lacks it: use the reference
				for _, f := range pluralForms {
					if v, ok := s.Sources.bot[s.Reference][u.Key+"."+f]; ok {
						ls.SourceForms[f] = v
					}
				}
			}
			for _, f := range forms {
				if v, ok := have[u.Key+"."+f]; ok {
					ls.CurrentForms[f] = v
				}
			}
			if q.MissingOnly && len(ls.CurrentForms) == len(forms) && s.checkForms(u.Key, ls.CurrentForms) == "" {
				continue
			}
		} else {
			ls.Source = src[u.Key]
			if ls.Source == "" {
				ls.Source = s.flat(q.Part)[s.Reference][u.Key]
			}
			ls.Current = have[u.Key]
			if q.MissingOnly && ls.Current != "" && s.checkText(q.Part, u.Key, ls.Current) == "" {
				continue
			}
		}
		all = append(all, ls)
	}
	total := len(all)
	if q.Offset >= total {
		return []LanguageString{}, total, nil
	}
	return all[q.Offset:min(total, q.Offset+q.Limit)], total, nil
}

// LanguageSaveResult is what saving translations did.
type LanguageSaveResult struct {
	Saved    int
	Removed  int
	Problems []LanguageProblem // texts not saved and why
	Info     LanguageInfo
}

// SaveStrings sets translations of one part of a pack: a text for a key, or
// the forms {"one": …, "few": …} for a bot plural group; an empty text
// removes one. Texts that are wrong are not saved and come back as problems;
// the rest are saved.
func (s *LanguageService) SaveStrings(ctx context.Context, code, part string, in map[string]any, a Actor) (LanguageSaveResult, error) {
	if err := checkPart(part); err != nil {
		return LanguageSaveResult{}, err
	}
	var res LanguageSaveResult
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.pack(ctx, code)
		if err != nil {
			return err
		}
		res = s.apply(&p, part, in)
		if res.Saved+res.Removed == 0 {
			return nil
		}
		p.UpdatedBy, p.UpdatedAt = a.UserID, s.Now()
		if err := s.R.LanguagePacks.Save(ctx, p); err != nil {
			return err
		}
		res.Info = s.info(p)
		return s.audit(ctx, a, ActLanguageUpdated, code, map[string]any{"part": part, "saved": res.Saved, "removed": res.Removed})
	})
	if err != nil {
		return res, err
	}
	if res.Saved+res.Removed == 0 {
		p, err := s.pack(ctx, code)
		if err != nil {
			return res, err
		}
		res.Info = s.info(p)
		return res, nil
	}
	return res, s.changed(ctx)
}

// apply puts the texts of in into the pack's part, checking each.
func (s *LanguageService) apply(p *LanguagePack, part string, in map[string]any) LanguageSaveResult {
	var res LanguageSaveResult
	have := p.Bot
	if part == PartWeb {
		have = p.Web
	}
	units := map[string]bool{} // key → plural
	for _, u := range s.Sources.units[part] {
		units[u.Key] = u.Plural
	}
	forms := PluralForms(p.Code)
	for _, key := range slices.Sorted(maps.Keys(in)) {
		pl, known := units[key]
		if !known {
			res.Problems = append(res.Problems, LanguageProblem{Part: part, Key: key, Reason: "unknown"})
			continue
		}
		switch v := in[key].(type) {
		case string:
			if pl {
				res.Problems = append(res.Problems, LanguageProblem{Part: part, Key: key, Reason: "forms"})
				continue
			}
			if v == "" {
				if _, ok := have[key]; ok {
					delete(have, key)
					res.Removed++
				}
				continue
			}
			if r := s.checkText(part, key, v); r != "" {
				res.Problems = append(res.Problems, LanguageProblem{Part: part, Key: key, Reason: r})
				continue
			}
			have[key] = v
			res.Saved++
		case map[string]any:
			if !pl {
				res.Problems = append(res.Problems, LanguageProblem{Part: part, Key: key, Reason: "not_plural"})
				continue
			}
			got := map[string]string{}
			bad := false
			for f, t := range v {
				text, ok := t.(string)
				if !ok || !slices.Contains(pluralForms, f) {
					bad = true
					break
				}
				if slices.Contains(forms, f) { // a form the language never uses for counts is dropped
					got[f] = text
				}
			}
			if bad {
				res.Problems = append(res.Problems, LanguageProblem{Part: part, Key: key, Reason: "forms"})
				continue
			}
			empty := true
			for _, t := range got {
				empty = empty && t == ""
			}
			if empty {
				removed := false
				for _, f := range pluralForms {
					if _, ok := have[key+"."+f]; ok {
						delete(have, key+"."+f)
						removed = true
					}
				}
				if removed {
					res.Removed++
				}
				continue
			}
			if len(got) != len(forms) {
				res.Problems = append(res.Problems, LanguageProblem{Part: part, Key: key, Reason: "forms"})
				continue
			}
			if r := s.checkForms(key, got); r != "" {
				res.Problems = append(res.Problems, LanguageProblem{Part: part, Key: key, Reason: r})
				continue
			}
			for _, f := range pluralForms {
				delete(have, key+"."+f)
			}
			for f, t := range got {
				have[key+"."+f] = t
			}
			res.Saved++
		default:
			res.Problems = append(res.Problems, LanguageProblem{Part: part, Key: key, Reason: "invalid"})
		}
	}
	return res
}

// Validate checks a whole pack: coverage and up to 100 problems.
func (s *LanguageService) Validate(ctx context.Context, code string) (LanguageInfo, []LanguageProblem, error) {
	p, err := s.pack(ctx, code)
	if err != nil {
		return LanguageInfo{}, nil, err
	}
	bot, web, problems := s.check(p, 100)
	return LanguageInfo{Code: p.Code, Name: p.Name, Bot: bot, Web: web, Complete: bot.Done == bot.Total && web.Done == web.Total},
		orEmptyProblems(problems), nil
}

func orEmptyProblems(p []LanguageProblem) []LanguageProblem {
	if p == nil {
		return []LanguageProblem{}
	}
	return p
}

// Ready says whether a language may be turned on: a built-in one always, a
// pack once it is complete.
func (s *LanguageService) Ready(ctx context.Context, code string) error {
	if slices.Contains(s.Builtin, code) {
		return nil
	}
	p, err := s.R.LanguagePacks.Get(ctx, code)
	if err != nil {
		return err
	}
	if !s.info(p).Complete {
		return &ValidationError{Fields: map[string]string{"languages": "incomplete"}}
	}
	return nil
}

// LanguageExport is a pack as a file: nested like the files the system ships.
type LanguageExport struct {
	Code string         `json:"code"`
	Name string         `json:"name"`
	Bot  map[string]any `json:"bot"`
	Web  map[string]any `json:"web"`
}

// Export returns a pack as a file.
func (s *LanguageService) Export(ctx context.Context, code string) (LanguageExport, error) {
	p, err := s.pack(ctx, code)
	if err != nil {
		return LanguageExport{}, err
	}
	return LanguageExport{Code: p.Code, Name: p.Name, Bot: unflatten(p.Bot), Web: unflatten(p.Web)}, nil
}

// Import replaces a pack's texts (and its name, when given) with a file; a
// pack that does not exist yet is created. Any wrong text refuses the whole
// file: the error is a ValidationError on "file", and the problems (at most
// 100) come back.
func (s *LanguageService) Import(ctx context.Context, code string, in LanguageExport, a Actor) (LanguageInfo, []LanguageProblem, error) {
	if _, err := s.pack(ctx, code); errors.Is(err, ErrNotFound) {
		if _, err := s.Add(ctx, code, in.Name, a); err != nil {
			return LanguageInfo{}, nil, err
		}
	} else if err != nil {
		return LanguageInfo{}, nil, err
	}
	var info LanguageInfo
	var problems []LanguageProblem
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.pack(ctx, code)
		if err != nil {
			return err
		}
		if n := strings.TrimSpace(in.Name); n != "" {
			if utf8.RuneCountInString(n) > maxLanguageName {
				return &ValidationError{Fields: map[string]string{"name": "too_long"}}
			}
			p.Name = n
		}
		p.Bot, p.Web = map[string]string{}, map[string]string{}
		for part, tree := range map[string]map[string]any{PartBot: in.Bot, PartWeb: in.Web} {
			flat := map[string]string{}
			flatten(tree, "", flat)
			units := map[string]any{}
			for k, v := range flat {
				if part == PartBot {
					if base, ok := pluralBase(k, flat); ok {
						m, _ := units[base].(map[string]any)
						if m == nil {
							m = map[string]any{}
							units[base] = m
						}
						m[k[len(base)+1:]] = v
						continue
					}
				}
				units[k] = v
			}
			res := s.apply(&p, part, units)
			problems = append(problems, res.Problems...)
		}
		if len(problems) > 0 {
			sort.Slice(problems, func(i, j int) bool { return problems[i].Part+problems[i].Key < problems[j].Part+problems[j].Key })
			problems = problems[:min(len(problems), 100)]
			return &ValidationError{Fields: map[string]string{"file": "texts"}}
		}
		p.UpdatedBy, p.UpdatedAt = a.UserID, s.Now()
		if err := s.R.LanguagePacks.Save(ctx, p); err != nil {
			return err
		}
		info = s.info(p)
		return s.audit(ctx, a, ActLanguageUpdated, code, map[string]any{"import": true})
	})
	if err != nil {
		return LanguageInfo{}, problems, err
	}
	return info, nil, s.changed(ctx)
}

// Delete removes a pack the community does not use.
func (s *LanguageService) Delete(ctx context.Context, code string, a Actor) error {
	if _, err := s.pack(ctx, code); err != nil {
		return err
	}
	if s.Enabled != nil {
		on, err := s.Enabled(ctx)
		if err != nil {
			return err
		}
		if slices.Contains(on, code) {
			return &ValidationError{Fields: map[string]string{"code": "enabled"}}
		}
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.LanguagePacks.Delete(ctx, code); err != nil {
			return err
		}
		return s.audit(ctx, a, ActLanguageDeleted, code, nil)
	})
	if err != nil {
		return err
	}
	return s.changed(ctx)
}

// WebTexts returns a pack's site texts, nested, for the browser.
func (s *LanguageService) WebTexts(ctx context.Context, code string) (map[string]any, error) {
	p, err := s.pack(ctx, code)
	if err != nil {
		return nil, err
	}
	return unflatten(p.Web), nil
}

// BotFiles returns every pack's bot texts as files the backend's bundle loads
// (code → nested JSON).
func (s *LanguageService) BotFiles(ctx context.Context) (map[string][]byte, error) {
	packs, err := s.R.LanguagePacks.List(ctx)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	for _, p := range packs {
		raw, err := json.Marshal(unflatten(p.Bot))
		if err != nil {
			return nil, err
		}
		out[p.Code] = raw
	}
	return out, nil
}

// knownLocales are the languages a service accepts texts in: the current list
// when it has one (shipped languages and packs), else its fixed list.
func knownLocales(fixed []string, current func() []string) []string {
	if current != nil {
		return current()
	}
	return fixed
}

// ProposalLanguageDelete is an agent asking to delete a language pack.
const ProposalLanguageDelete = "language.delete"

// LanguageDeletePayload asks to delete a language pack.
type LanguageDeletePayload struct {
	Code string `json:"code"`
}

// LanguageDeletePreview is what deleting a pack would remove.
type LanguageDeletePreview struct {
	Code string           `json:"code"`
	Name string           `json:"name"`
	Bot  LanguageCoverage `json:"bot"`
	Web  LanguageCoverage `json:"web"`
}

// LanguageProposalKinds are the proposals of languages.
func LanguageProposalKinds(l *LanguageService, tr *i18n.Bundle) map[string]ProposalKind {
	return map[string]ProposalKind{
		ProposalLanguageDelete: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in LanguageDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				p, err := l.pack(ctx, in.Code)
				if err != nil {
					return nil, "", err
				}
				if l.Enabled != nil {
					on, err := l.Enabled(ctx)
					if err != nil {
						return nil, "", err
					}
					if slices.Contains(on, in.Code) {
						return nil, "", &ValidationError{Fields: map[string]string{"code": "enabled"}}
					}
				}
				info := l.info(p)
				summary := ProposalLanguageDelete + " " + p.Code
				if tr != nil {
					summary = tr.T(lang, "proposal.summary.language_delete", map[string]any{"language": p.Name, "code": p.Code}, nil)
				}
				return LanguageDeletePreview{Code: p.Code, Name: p.Name, Bot: info.Bot, Web: info.Web}, summary, nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in LanguageDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				return map[string]any{"code": in.Code, "deleted": true}, l.Delete(ctx, in.Code, a)
			},
		},
	}
}
