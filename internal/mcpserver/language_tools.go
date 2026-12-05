package mcpserver

import (
	"context"
	"slices"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type (
	coverageOut struct {
		Done  int `json:"done" jsonschema:"texts translated well"`
		Total int `json:"total"`
	}
	languageOut struct {
		Code    string `json:"code"`
		Name    string `json:"name" jsonschema:"the language's own name"`
		Enabled bool   `json:"enabled"`
		Default bool   `json:"default" jsonschema:"the community's language: people whose language is off get it"`
		// Pack languages only.
		Pack     bool         `json:"pack,omitempty" jsonschema:"added as a language pack (not shipped with the system): translated with language_strings_get and language_strings_save"`
		Bot      *coverageOut `json:"bot,omitempty" jsonschema:"the bot's and the server's texts"`
		Web      *coverageOut `json:"web,omitempty" jsonschema:"the site's, the cabinet's and the admin panel's texts"`
		Complete bool         `json:"complete" jsonschema:"every text translated well: only then can a pack be turned on"`
	}
	languageListOut struct {
		Languages []languageOut `json:"languages"`
	}
	languageIn struct {
		Code string `json:"code" jsonschema:"a language code from language_list, e.g. en"`
	}
	languageAddIn struct {
		Code string `json:"code" jsonschema:"the ISO 639 code of the language, 2 or 3 lower-case letters, e.g. pl, de, ro"`
		Name string `json:"name,omitempty" jsonschema:"the language's own name (e.g. polski); default: the standard one"`
	}
	languageStringsIn struct {
		Code        string `json:"code" jsonschema:"a language pack's code"`
		Part        string `json:"part" jsonschema:"bot (the bot's and the server's texts) or web (the site, the cabinet, the admin panel)"`
		From        string `json:"from,omitempty" jsonschema:"the shipped language to translate from (en or uk), default en"`
		Prefix      string `json:"prefix,omitempty" jsonschema:"only keys starting with this, e.g. admin.site."`
		MissingOnly *bool  `json:"missing_only,omitempty" jsonschema:"only texts not yet translated well (default true)"`
		Offset      int    `json:"offset,omitempty"`
		Limit       int    `json:"limit,omitempty" jsonschema:"up to 500, default 200"`
	}
	languageStringOut struct {
		Key          string            `json:"key"`
		Source       string            `json:"source,omitempty"`
		SourceForms  map[string]string `json:"source_forms,omitempty" jsonschema:"a plural text: the source's forms by plural category"`
		Forms        []string          `json:"forms,omitempty" jsonschema:"a plural text: the forms this language needs; save an object with exactly these"`
		Current      string            `json:"current,omitempty"`
		CurrentForms map[string]string `json:"current_forms,omitempty"`
	}
	languageStringsOut struct {
		Strings    []languageStringOut `json:"strings"`
		Total      int                 `json:"total" jsonschema:"texts the query selects"`
		NextOffset *int                `json:"next_offset,omitempty"`
	}
	languageSaveIn struct {
		Code    string         `json:"code"`
		Part    string         `json:"part" jsonschema:"bot or web"`
		Strings map[string]any `json:"strings" jsonschema:"key → translated text; for a plural text an object of its forms, e.g. {\"one\": ..., \"few\": ..., \"many\": ..., \"other\": ...}; an empty text removes a translation"`
	}
	problemOut struct {
		Part   string `json:"part"`
		Key    string `json:"key"`
		Reason string `json:"reason" jsonschema:"missing, placeholders (fills in other names than the source), template (broken {{ }}), too_long, unknown (no such key), forms (plural forms missing or wrong), not_plural, invalid"`
	}
	languageSaveOut struct {
		Saved    int          `json:"saved"`
		Removed  int          `json:"removed"`
		Problems []problemOut `json:"problems" jsonschema:"texts not saved and why; the rest are saved"`
		Language languageOut  `json:"language"`
	}
	languageValidateOut struct {
		Language languageOut  `json:"language"`
		Problems []problemOut `json:"problems" jsonschema:"up to 100 texts missing or wrong"`
	}
	languageDeleteIn struct {
		Code string `json:"code"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin (up to 500 characters)"`
	}
)

func toCoverage(c domain.LanguageCoverage) *coverageOut {
	return &coverageOut{Done: c.Done, Total: c.Total}
}

func toProblems(in []domain.LanguageProblem) []problemOut {
	out := make([]problemOut, 0, len(in))
	for _, p := range in {
		out = append(out, problemOut(p))
	}
	return out
}

// languageList lists every language the server speaks, with the
// community's choice and, for packs, how far they are translated.
func (t tools) languageList(ctx context.Context) (languageListOut, error) {
	d := t.d
	st, err := d.Catalog.Site(ctx)
	if err != nil {
		return languageListOut{}, err
	}
	out := languageListOut{Languages: []languageOut{}}
	if d.Languages == nil {
		for _, l := range d.Catalog.AvailableLocales() {
			out.Languages = append(out.Languages, languageOut{Code: l, Name: domain.LanguageName(l),
				Enabled: slices.Contains(st.Languages, l), Default: l == st.DefaultLocale, Complete: true})
		}
		return out, nil
	}
	list, err := d.Languages.Languages(ctx)
	if err != nil {
		return languageListOut{}, err
	}
	for _, l := range list {
		out.Languages = append(out.Languages, t.toLanguage(l, st))
	}
	return out, nil
}

func (t tools) toLanguage(l domain.LanguageInfo, st domain.SiteSettings) languageOut {
	o := languageOut{Code: l.Code, Name: l.Name, Enabled: slices.Contains(st.Languages, l.Code), Default: l.Code == st.DefaultLocale,
		Complete: l.Complete}
	if !l.Builtin {
		o.Pack, o.Bot, o.Web = true, toCoverage(l.Bot), toCoverage(l.Web)
	}
	return o
}

func (t tools) packOut(ctx context.Context, l domain.LanguageInfo) (languageOut, error) {
	st, err := t.d.Catalog.Site(ctx)
	return t.toLanguage(l, st), err
}

// setLanguage turns one language on or off and saves the site settings.
func (t tools) setLanguage(ctx context.Context, a domain.Actor, code string, on bool) (languageListOut, error) {
	d := t.d
	st, err := d.Catalog.Site(ctx)
	if err != nil {
		return languageListOut{}, err
	}
	if !slices.Contains(d.Catalog.AvailableLocales(), code) {
		return languageListOut{}, &domain.ValidationError{Fields: map[string]string{"code": "invalid"}}
	}
	langs := slices.DeleteFunc(slices.Clone(st.Languages), func(l string) bool { return l == code })
	if on {
		langs = append(langs, code)
	} else if code == st.DefaultLocale {
		return languageListOut{}, &domain.ValidationError{Fields: map[string]string{"code": "default"}}
	}
	st.Languages = langs
	if _, err := d.Catalog.SaveSite(ctx, st, a); err != nil {
		return languageListOut{}, err
	}
	return t.languageList(ctx)
}

func (t tools) addLanguages(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "language_list", Description: "List the languages this server speaks (shipped ones and language packs added later), which the community uses and which is its default. Write texts (pages, modules, data, names) only in the enabled ones; texts in a language turned off are kept. For a pack: how far it is translated."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (languageListOut, error) {
			return t.languageList(ctx)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "language_enable", Description: "Turn a language on: the site's language switcher, the admin panel's forms and the bot offer it, with every text written in it before. A language pack can be turned on only once it is complete (language_validate)."},
		handler(t, func(ctx context.Context, a domain.Actor, in languageIn) (languageListOut, error) {
			return t.setLanguage(ctx, a, in.Code, true)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "language_disable", Description: "Turn a language off: it leaves the site's language switcher (with one language left there is none), the admin panel's forms and the bot; people who chose it get the community's language. Texts in it are kept. The community's language cannot be turned off: change default_locale with site_save first."},
		handler(t, func(ctx context.Context, a domain.Actor, in languageIn) (languageListOut, error) {
			return t.setLanguage(ctx, a, in.Code, false)
		}))

	if d.Languages == nil {
		return
	}

	mcp.AddTool(s, &mcp.Tool{Name: "language_add", Description: "Add a language the system does not ship, as an empty language pack, then translate it: language_strings_get gives the texts in parts, language_strings_save stores your translations, language_validate checks the whole pack. The pack stays off until it is complete and someone turns it on (language_enable). Until a text is translated, people see it in the community's default language."},
		handler(t, func(ctx context.Context, a domain.Actor, in languageAddIn) (languageOut, error) {
			l, err := d.Languages.Add(ctx, in.Code, in.Name, a)
			if err != nil {
				return languageOut{}, err
			}
			return t.packOut(ctx, l)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "language_strings_get", Description: "Get texts of a language pack to translate, by key, in parts: part bot (the bot's messages and menus, e-mails of the server) or web (the site, the cabinet, the admin panel). Each has the source text and what the pack has. Keep every {{.Name}} (bot) or {{name}} (web) placeholder and every {{if …}}…{{end}} exactly as in the source; translate the words around them. A plural text has source_forms and the forms this language needs: save an object with exactly those forms. By default only texts not yet translated well come back; page with offset."},
		handler(t, func(ctx context.Context, _ domain.Actor, in languageStringsIn) (languageStringsOut, error) {
			q := domain.LanguageStringsQuery{Code: in.Code, Part: in.Part, From: in.From, Prefix: in.Prefix, MissingOnly: in.MissingOnly == nil || *in.MissingOnly,
				Offset: in.Offset, Limit: in.Limit}
			if q.Offset < 0 || q.Limit < 0 || q.Limit > 500 {
				return languageStringsOut{}, inputError("offset must be 0 or more and limit 1..500")
			}
			list, total, err := d.Languages.Strings(ctx, q)
			if err != nil {
				return languageStringsOut{}, err
			}
			out := languageStringsOut{Strings: make([]languageStringOut, 0, len(list)), Total: total}
			for _, ls := range list {
				out.Strings = append(out.Strings, languageStringOut{Key: ls.Key, Source: ls.Source, SourceForms: ls.SourceForms, Forms: ls.Forms,
					Current: ls.Current, CurrentForms: ls.CurrentForms})
			}
			if next := in.Offset + len(list); next < total {
				out.NextOffset = &next
			}
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "language_strings_save", Description: "Save translations into a language pack: key → text, or for a plural text an object of the forms language_strings_get asked for. Each text is checked against the source (same placeholders, valid {{ }}): wrong ones are not saved and come back as problems; the rest are saved and reach the bot at once and the site on the next page load. Send up to a few hundred texts per call."},
		handler(t, func(ctx context.Context, a domain.Actor, in languageSaveIn) (languageSaveOut, error) {
			if len(in.Strings) == 0 {
				return languageSaveOut{}, inputError("strings is empty")
			}
			if len(in.Strings) > 1000 {
				return languageSaveOut{}, inputError("at most 1000 texts per call")
			}
			res, err := d.Languages.SaveStrings(ctx, in.Code, in.Part, in.Strings, a)
			if err != nil {
				return languageSaveOut{}, err
			}
			l, err := t.packOut(ctx, res.Info)
			return languageSaveOut{Saved: res.Saved, Removed: res.Removed, Problems: toProblems(res.Problems), Language: l}, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "language_validate", Description: "Check a whole language pack: how many texts of each part are translated well, and up to 100 that are missing or wrong. A pack is complete, and can be turned on, when nothing is."},
		handler(t, func(ctx context.Context, _ domain.Actor, in languageIn) (languageValidateOut, error) {
			info, problems, err := d.Languages.Validate(ctx, in.Code)
			if err != nil {
				return languageValidateOut{}, err
			}
			l, err := t.packOut(ctx, info)
			return languageValidateOut{Language: l, Problems: toProblems(problems)}, err
		}))

	if d.Proposals != nil {
		mcp.AddTool(s, &mcp.Tool{Name: "language_delete", Description: "Ask an admin to delete a language pack and all its translations. Nothing changes yet: an admin applies it in the panel; give them the admin_url. A language the community uses must be turned off first (language_disable). Shipped languages cannot be deleted."},
			handler(t, func(ctx context.Context, a domain.Actor, in languageDeleteIn) (proposalRef, error) {
				return t.propose(ctx, domain.ProposalLanguageDelete, domain.LanguageTarget(in.Code), domain.LanguageDeletePayload{Code: in.Code}, in.Note, a)
			}))
	}
}
