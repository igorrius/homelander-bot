package mcpserver

import (
	"context"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// moduleAbout says in a line what each built-in module does, for the model.
var moduleAbout = map[string]string{
	domain.FeedCode:      "Admins' announcements in the residents' cabinet; each post can also go to Telegram chats by label, and the site can show the latest posts.",
	domain.PenaltiesCode: "Warnings, mutes, bans and message deletion in house chats, given by admins replying to a message; penalties end on time.",
	domain.PagesCode:     "Simple text pages at /p/… (house chat rules, contacts, how-tos) in Markdown, with editions and history.",
	domain.PollsCode:     "Resident polls of two kinds: simple (one question, a one-tap vote in the bot and the cabinet, a flat can count as one vote, announcements and results in chats) and advanced (a form with pages of questions, built with the questionnaire_* tools).",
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
		IconURL       string               `json:"icon_url,omitempty" jsonschema:"the community's own icon (192×192 PNG); absent: the product's default icon"`
		MobileMenu    mobileMenuIO         `json:"mobile_menu"`
		MenuItems     []string             `json:"mobile_menu_items" jsonschema:"the items the bottom bar can show now: cabinet, site and the cabinet sections of the modules that are on"`
	}
	mobileMenuIO struct {
		Center string   `json:"center" jsonschema:"the item on the raised button in the middle of the residents' bottom bar on phones: cabinet (the default), site, a module's section (its code, e.g. feed) or a module's resident action as action:<module>:<action> (see module_get); a resident who may not use that action gets the cabinet there"`
		Order  []string `json:"order" jsonschema:"the order of the other items (cabinet, site, module codes); items not listed follow in the system's order; what does not fit the screen goes under More"`
	}
	siteSaveIn struct {
		CommunityName domain.LocalizedText `json:"community_name,omitempty" jsonschema:"replaces the name in the languages given; other languages stay"`
		WelcomeText   domain.LocalizedText `json:"welcome_text,omitempty" jsonschema:"replaces the welcome text in the languages given"`
		DefaultLocale *string              `json:"default_locale,omitempty" jsonschema:"one of the enabled languages"`
		HomeItems     *[]homeItemIO        `json:"home_items,omitempty" jsonschema:"the full new list of home page cards, in order"`
		MobileMenu    *mobileMenuIn        `json:"mobile_menu,omitempty" jsonschema:"the residents' bottom bar on phones: replaces both the middle item and the order"`
		IconAssetID   *int64               `json:"icon_asset_id,omitempty" jsonschema:"an image uploaded with asset_upload (PNG, JPEG, WebP or GIF, at least 64×64; square is best) becomes the site's icon: the browser tab, the logo in the site's and the admin panel's header, the home-screen icon. 0 goes back to the default icon."`
	}
	mobileMenuIn struct {
		Center string   `json:"center" jsonschema:"the item on the middle button: cabinet, site, a module code or action:<module>:<action>"`
		Order  []string `json:"order,omitempty" jsonschema:"the order of the other items; omitted: the system's order"`
	}
	statusOut struct {
		ID        int64                `json:"id"`
		Code      string               `json:"code" jsonschema:"a technical code: lower-case latin letters, digits and _"`
		Names     domain.LocalizedText `json:"names"`
		SortOrder int                  `json:"sort_order"`
		Archived  bool                 `json:"archived" jsonschema:"an archived status is not offered for new residencies"`
		AutoLabel bool                 `json:"auto_label" jsonschema:"the system keeps a label named after the status on every person with a residency of it (see label_list status_id)"`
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
		AutoLabel *bool                `json:"auto_label,omitempty" jsonschema:"keep a label for the status on its people (on by default); off leaves the label as an ordinary one with the people it has"`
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
	moduleSetOut struct {
		Module   *moduleOut   `json:"module,omitempty"`
		Proposal *proposalRef `json:"proposal,omitempty" jsonschema:"set when turning a module off: an admin applies it"`
	}
)

func (t tools) toSite(ctx context.Context, s domain.SiteSettings) (siteOut, error) {
	icon, err := t.d.Catalog.SiteIcon(ctx)
	if err != nil {
		return siteOut{}, err
	}
	menu, err := t.d.Catalog.SiteMenu(ctx)
	if err != nil {
		return siteOut{}, err
	}
	items, err := t.menuItems(ctx)
	if err != nil {
		return siteOut{}, err
	}
	center := menu.Center
	if center == "" {
		center = domain.MenuItemCabinet
	}
	o := siteOut{CommunityName: s.CommunityName, WelcomeText: s.WelcomeText, DefaultLocale: s.DefaultLocale, Languages: s.Languages,
		Locales: t.d.Catalog.AvailableLocales(), HomeItems: make([]homeItemIO, 0, len(s.HomeItems)),
		MobileMenu: mobileMenuIO{Center: center, Order: menu.Order}, MenuItems: items}
	if icon.Set() {
		o.IconURL = strings.TrimRight(t.d.PublicURL, "/") + "/site-icon/192.png?v=" + icon.Version
	}
	for _, h := range s.HomeItems {
		o.HomeItems = append(o.HomeItems, homeItemIO{h.Key, h.Title})
	}
	return o, nil
}

// menuItems are the bottom bar's items now: the cabinet, the sections of the modules that are on, the site.
func (t tools) menuItems(ctx context.Context) ([]string, error) {
	out := []string{domain.MenuItemCabinet}
	if t.d.Modules != nil {
		list, err := t.d.Modules.List(ctx)
		if err != nil {
			return nil, err
		}
		for _, m := range list {
			if m.Enabled && len(m.Nav) > 0 {
				out = append(out, m.Code)
			}
		}
	}
	return append(out, domain.MenuItemSite), nil
}

func toStatus(s domain.ResidencyStatus) statusOut {
	return statusOut{ID: s.ID, Code: s.Code, Names: s.Names, SortOrder: s.SortOrder, Archived: s.Archived, AutoLabel: s.AutoLabel}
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

// saveSiteIcon makes an uploaded image the site's icon (0: the default icon)
// and deletes the upload, which nothing else needs, unless something uses it.
func (t tools) saveSiteIcon(ctx context.Context, assetID int64, a domain.Actor) error {
	if assetID == 0 {
		return t.d.Catalog.ResetSiteIcon(ctx, a)
	}
	if _, err := t.d.Catalog.SetSiteIconFromAsset(ctx, assetID, a); err != nil {
		var ve *domain.ValidationError
		if errors.As(err, &ve) && ve.Fields["file"] != "" {
			return inputError("icon_asset_id: the image cannot be the icon (%s): use a PNG, JPEG, WebP or GIF of at least 64×64 pixels", ve.Fields["file"])
		}
		if errors.Is(err, domain.ErrNotFound) {
			return inputError("icon_asset_id: no such asset; upload the picture with asset_upload first")
		}
		return err
	}
	if err := t.d.Catalog.DeleteUnusedAsset(ctx, assetID, a); err != nil && !errors.Is(err, domain.ErrConflict) && !errors.Is(err, domain.ErrNotFound) {
		return err
	}
	return nil
}

func (t tools) addSettings(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "site_get", Description: "Read the site settings: the community's name and welcome text per language, the community's language, the cards of the built-in home page, the residents' bottom bar on phones and the community's own icon, if it has one."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (siteOut, error) {
			st, err := d.Catalog.Site(ctx)
			if err != nil {
				return siteOut{}, err
			}
			return t.toSite(ctx, st)
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "site_save", Description: "Change the site settings: only the fields given change (texts per language are merged). The community's name shows in the bot, the cabinet, the site and reports. mobile_menu sets the residents' bottom bar on phones: what sits on the raised middle button and the order of the rest. To change the site's icon, upload the picture with asset_upload and pass its id as icon_asset_id; the uploaded picture is deleted once it becomes the icon."},
		handler(t, func(ctx context.Context, a domain.Actor, in siteSaveIn) (siteOut, error) {
			if in.IconAssetID != nil {
				if err := t.saveSiteIcon(ctx, *in.IconAssetID, a); err != nil {
					return siteOut{}, err
				}
			}
			if in.MobileMenu != nil {
				if _, err := d.Catalog.SaveSiteMenu(ctx, domain.MobileMenu{Center: in.MobileMenu.Center, Order: in.MobileMenu.Order}, a); err != nil {
					return siteOut{}, err
				}
			}
			st, err := d.Catalog.Site(ctx)
			if err != nil {
				return siteOut{}, err
			}
			if in.CommunityName == nil && in.WelcomeText == nil && in.DefaultLocale == nil && in.HomeItems == nil {
				return t.toSite(ctx, st)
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
			if err != nil {
				return siteOut{}, err
			}
			return t.toSite(ctx, st)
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

	mcp.AddTool(s, &mcp.Tool{Name: "status_save", Description: "Create a residency status (omit id; code and the name in the community's language required) or change one: only the fields given change. Statuses are archived, never deleted. Each status has a label the system keeps on its people (auto_label, on by default)."},
		handler(t, func(ctx context.Context, a domain.Actor, in statusSaveIn) (statusOut, error) {
			st := domain.ResidencyStatus{AutoLabel: true}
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
			if in.AutoLabel != nil {
				st.AutoLabel = *in.AutoLabel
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
