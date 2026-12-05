package mcpserver

import (
	"context"
	"slices"

	"golang.org/x/text/language"
	"golang.org/x/text/language/display"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// moduleAbout says in a line what each built-in module does, for the model.
var moduleAbout = map[string]string{
	domain.FeedCode:      "Admins' announcements in the residents' cabinet; each post can also go to Telegram chats by label, and the site can show the latest posts.",
	domain.PenaltiesCode: "Warnings, mutes, bans and message deletion in house chats, given by admins replying to a message; penalties end on time.",
	domain.PagesCode:     "Simple text pages at /p/… (house chat rules, contacts, how-tos) in Markdown, with editions and history.",
	domain.PollsCode:     "Residents vote in the bot and the cabinet; a flat can count as one vote; announcements and results in chats.",
	domain.PropertyCode:  "Owners of every premise with shares, powers of attorney and scanned documents, each checked by an admin.",
	domain.ProjectsCode:  "Common work (a clean-up day, cameras, repairs) with a team, stages, an optional collection and a public page.",
}

type (
	homeItemIO struct {
		Key   string               `json:"key" jsonschema:"a public data item shown as a card on the built-in home page"`
		Title domain.LocalizedText `json:"title,omitempty" jsonschema:"the card's title per language; empty: derived from the key"`
	}
	siteOut struct {
		CommunityName domain.LocalizedText `json:"community_name" jsonschema:"per language, e.g. {\"uk\": ..., \"en\": ...}"`
		WelcomeText   domain.LocalizedText `json:"welcome_text"`
		DefaultLocale string               `json:"default_locale" jsonschema:"the community's language"`
		Languages     []string             `json:"languages" jsonschema:"the languages the community uses: write texts (pages, modules, data) in these; language_enable and language_disable change them"`
		Locales       []string             `json:"locales" jsonschema:"every language this server speaks"`
		HomeItems     []homeItemIO         `json:"home_items"`
	}
	siteSaveIn struct {
		CommunityName domain.LocalizedText `json:"community_name,omitempty" jsonschema:"replaces the name in the languages given; other languages stay"`
		WelcomeText   domain.LocalizedText `json:"welcome_text,omitempty" jsonschema:"replaces the welcome text in the languages given"`
		DefaultLocale *string              `json:"default_locale,omitempty" jsonschema:"one of the enabled languages"`
		HomeItems     *[]homeItemIO        `json:"home_items,omitempty" jsonschema:"the full new list of home page cards, in order"`
	}
	statusOut struct {
		ID        int64                `json:"id"`
		Code      string               `json:"code" jsonschema:"a technical code: lower-case latin letters, digits and _"`
		Names     domain.LocalizedText `json:"names"`
		SortOrder int                  `json:"sort_order"`
		Archived  bool                 `json:"archived" jsonschema:"an archived status is not offered for new residencies"`
	}
	statusListOut struct {
		Statuses []statusOut `json:"statuses"`
	}
	statusSaveIn struct {
		ID        int64                `json:"id,omitempty" jsonschema:"omit to create a status"`
		Code      *string              `json:"code,omitempty" jsonschema:"required for a new status"`
		Names     domain.LocalizedText `json:"names,omitempty" jsonschema:"replaces the names in the languages given; the community's language is required"`
		SortOrder *int                 `json:"sort_order,omitempty"`
		Archived  *bool                `json:"archived,omitempty"`
	}
	moduleOut struct {
		Code    string `json:"code"`
		Enabled bool   `json:"enabled"`
		About   string `json:"about"`
	}
	moduleListOut struct {
		Modules   []moduleOut      `json:"modules" jsonschema:"the built-in modules"`
		Installed []installedOut   `json:"installed,omitempty" jsonschema:"modules built with a model and installed by an admin"`
		Drafts    []moduleDraftOut `json:"drafts,omitempty" jsonschema:"modules being built: not installed (module_get shows one)"`
	}
	moduleIn struct {
		Code string `json:"code"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin, when turning off becomes a proposal (up to 500 characters)"`
	}
	languageOut struct {
		Code    string `json:"code"`
		Name    string `json:"name" jsonschema:"the language's own name"`
		Enabled bool   `json:"enabled"`
		Default bool   `json:"default" jsonschema:"the community's language: people whose language is off get it"`
	}
	languageListOut struct {
		Languages []languageOut `json:"languages"`
	}
	languageIn struct {
		Code string `json:"code" jsonschema:"a language code from language_list, e.g. en"`
	}
	moduleSetOut struct {
		Module   *moduleOut   `json:"module,omitempty"`
		Proposal *proposalRef `json:"proposal,omitempty" jsonschema:"set when turning a module off: an admin applies it"`
	}
)

func toSite(s domain.SiteSettings, locales []string) siteOut {
	o := siteOut{CommunityName: s.CommunityName, WelcomeText: s.WelcomeText, DefaultLocale: s.DefaultLocale, Languages: s.Languages, Locales: locales,
		HomeItems: make([]homeItemIO, 0, len(s.HomeItems))}
	for _, h := range s.HomeItems {
		o.HomeItems = append(o.HomeItems, homeItemIO{h.Key, h.Title})
	}
	return o
}

func toLanguages(st domain.SiteSettings, locales []string) languageListOut {
	out := languageListOut{Languages: make([]languageOut, 0, len(locales))}
	for _, l := range locales {
		out.Languages = append(out.Languages, languageOut{Code: l, Name: languageName(l),
			Enabled: slices.Contains(st.Languages, l), Default: l == st.DefaultLocale})
	}
	return out
}

// languageName is a language's name in itself ("українська", "English").
func languageName(code string) string {
	tag, err := language.Parse(code)
	if err != nil {
		return code
	}
	if n := display.Self.Name(tag); n != "" {
		return n
	}
	return code
}

// setLanguage turns one language on or off and saves the site settings.
func setLanguage(ctx context.Context, d Deps, a domain.Actor, code string, on bool) (languageListOut, error) {
	st, err := d.Catalog.Site(ctx)
	if err != nil {
		return languageListOut{}, err
	}
	if !slices.Contains(d.Catalog.Locales, code) {
		return languageListOut{}, &domain.ValidationError{Fields: map[string]string{"code": "invalid"}}
	}
	langs := slices.DeleteFunc(slices.Clone(st.Languages), func(l string) bool { return l == code })
	if on {
		langs = append(langs, code)
	} else if code == st.DefaultLocale {
		return languageListOut{}, &domain.ValidationError{Fields: map[string]string{"code": "default"}}
	}
	st.Languages = langs
	st, err = d.Catalog.SaveSite(ctx, st, a)
	return toLanguages(st, d.Catalog.Locales), err
}

func toStatus(s domain.ResidencyStatus) statusOut {
	return statusOut{ID: s.ID, Code: s.Code, Names: s.Names, SortOrder: s.SortOrder, Archived: s.Archived}
}

func toModule(v domain.ModuleView) moduleOut {
	return moduleOut{Code: v.Code, Enabled: v.Enabled, About: moduleAbout[v.Code]}
}

// merge copies the non-empty texts of in over base.
func merge(base, in domain.LocalizedText) domain.LocalizedText {
	out := domain.LocalizedText{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (t tools) addSettings(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "site_get", Description: "Read the site settings: the community's name and welcome text per language, the community's language, and the cards of the built-in home page."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (siteOut, error) {
			st, err := d.Catalog.Site(ctx)
			return toSite(st, d.Catalog.Locales), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "site_save", Description: "Change the site settings: only the fields given change (texts per language are merged). The community's name shows in the bot, the cabinet, the site and reports."},
		handler(t, func(ctx context.Context, a domain.Actor, in siteSaveIn) (siteOut, error) {
			st, err := d.Catalog.Site(ctx)
			if err != nil {
				return siteOut{}, err
			}
			st.CommunityName, st.WelcomeText = merge(st.CommunityName, in.CommunityName), merge(st.WelcomeText, in.WelcomeText)
			if in.DefaultLocale != nil {
				st.DefaultLocale = *in.DefaultLocale
			}
			if in.HomeItems != nil {
				st.HomeItems = make([]domain.HomeItem, 0, len(*in.HomeItems))
				for _, h := range *in.HomeItems {
					st.HomeItems = append(st.HomeItems, domain.HomeItem{Key: h.Key, Title: h.Title})
				}
			}
			st, err = d.Catalog.SaveSite(ctx, st, a)
			return toSite(st, d.Catalog.Locales), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "language_list", Description: "List the languages this server speaks and which the community uses. Write texts (pages, modules, data, names) only in the enabled ones; texts in a language turned off are kept."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (languageListOut, error) {
			st, err := d.Catalog.Site(ctx)
			return toLanguages(st, d.Catalog.Locales), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "language_enable", Description: "Turn a language on: the site's language switcher, the admin panel's forms and the bot offer it again, with every text written in it before."},
		handler(t, func(ctx context.Context, a domain.Actor, in languageIn) (languageListOut, error) {
			return setLanguage(ctx, d, a, in.Code, true)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "language_disable", Description: "Turn a language off: it leaves the site's language switcher (with one language left there is none), the admin panel's forms and the bot; people who chose it get the community's language. Texts in it are kept. The community's language cannot be turned off: change default_locale with site_save first."},
		handler(t, func(ctx context.Context, a domain.Actor, in languageIn) (languageListOut, error) {
			return setLanguage(ctx, d, a, in.Code, false)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "status_list", Description: "List residency statuses (owner, tenant, …), archived ones too. A resident picks one when registering in a premise."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (statusListOut, error) {
			list, err := d.Catalog.Statuses(ctx, true)
			out := statusListOut{Statuses: make([]statusOut, 0, len(list))}
			for _, st := range list {
				out.Statuses = append(out.Statuses, toStatus(st))
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "status_save", Description: "Create a residency status (omit id; code and the name in the community's language required) or change one: only the fields given change. Statuses are archived, never deleted."},
		handler(t, func(ctx context.Context, a domain.Actor, in statusSaveIn) (statusOut, error) {
			var st domain.ResidencyStatus
			if in.ID != 0 {
				list, err := d.Catalog.Statuses(ctx, true)
				if err != nil {
					return statusOut{}, err
				}
				found := false
				for _, x := range list {
					if x.ID == in.ID {
						st, found = x, true
					}
				}
				if !found {
					return statusOut{}, domain.ErrNotFound
				}
			}
			if in.Code != nil {
				st.Code = *in.Code
			}
			st.Names = merge(st.Names, in.Names)
			if in.SortOrder != nil {
				st.SortOrder = *in.SortOrder
			}
			if in.Archived != nil {
				st.Archived = *in.Archived
			}
			var err error
			if in.ID == 0 {
				st, err = d.Catalog.CreateStatus(ctx, st, a)
			} else {
				st, err = d.Catalog.UpdateStatus(ctx, st, a)
			}
			return toStatus(st), err
		}))

	if d.Modules == nil {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: "module_list", Description: "List the built-in modules (feed, polls, projects, …), whether each is on, and what it does; and the modules built with a model: installed ones with their state, and drafts with their last test."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (moduleListOut, error) {
			list, err := d.Modules.List(ctx)
			if err != nil {
				return moduleListOut{}, err
			}
			out := moduleListOut{Modules: make([]moduleOut, 0, len(list))}
			for _, v := range list {
				out.Modules = append(out.Modules, toModule(v))
			}
			if d.Runtime == nil {
				return out, nil
			}
			installed, err := d.Runtime.List(ctx)
			if err != nil {
				return out, err
			}
			for _, m := range installed {
				out.Installed = append(out.Installed, toInstalled(m))
			}
			drafts, err := d.Runtime.Drafts(ctx)
			for _, dr := range drafts {
				out.Drafts = append(out.Drafts, toDraft(dr))
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_enable", Description: "Turn a module on: it takes effect at once (its data items are created, its menu entries appear)."},
		handler(t, func(ctx context.Context, a domain.Actor, in moduleIn) (moduleSetOut, error) {
			v, err := d.Modules.SetEnabled(ctx, in.Code, true, a)
			if err != nil {
				return moduleSetOut{}, err
			}
			m := toModule(v)
			return moduleSetOut{Module: &m}, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "module_disable", Description: "Ask to turn a module off. Nothing changes yet: residents would lose what it offers, so it is a proposal an admin applies in the panel; give them the admin_url."},
		handler(t, func(ctx context.Context, a domain.Actor, in moduleIn) (moduleSetOut, error) {
			p, err := t.propose(ctx, domain.ProposalModuleDisable, domain.ModuleTarget(in.Code), domain.ModuleDisablePayload{Code: in.Code}, in.Note, a)
			return moduleSetOut{Proposal: &p}, err
		}))
}
