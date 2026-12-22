package domain

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Module pages in the bot (module pages, spec §8): /services lists the person's pages above the actions; a page is one
// message, its blocks as text and its buttons as keys. What a key does is kept on the server (PageKeyRepo) and the key
// carries only "mp:<id>", so a module's args are not bound by Telegram's 64 bytes. A form opens as a Telegram Mini App
// (/tg/form/<id>). Nothing in a key is trusted: every press checks the person and the page again.

// PageButtonPrefix starts the data of page keys: "mp:o:<module>:<page>" (open from the menu), "mp:<id>" (a kept key)
// and "mp:y:<id>" (a kept key, confirmed).
const PageButtonPrefix = "mp:"

// PageKeyTTL is how long a kept key works.
const PageKeyTTL = 30 * 24 * time.Hour

// Telegram's limits a page message keeps within.
const (
	botPageMaxText = 3900
	botPageMaxKeys = 90
)

// PageKeyRepo keeps what the keys under page messages do.
type PageKeyRepo interface {
	Put(ctx context.Context, userID int64, target string) (int64, error)
	Get(ctx context.Context, id int64) (userID int64, target string, err error)
	Prune(ctx context.Context, before time.Time) (int, error)
}

// PageKey is a kept key's target.
type PageKey struct {
	Module string `json:"m"`
	// Page is the page the key is on (or opens, for Kind page).
	Page string `json:"p"`
	// Kind is page, call or form.
	Kind    string          `json:"k"`
	Name    string          `json:"n,omitempty"`
	Arg     string          `json:"a,omitempty"`
	Values  json.RawMessage `json:"v,omitempty"`
	Confirm string          `json:"c,omitempty"`
	// From is the page's arg when the key was shown: a call or a form returns there.
	From string `json:"f,omitempty"`
}

// ModulePagesBot answers the keys of module pages in the bot.
type ModulePagesBot struct {
	*ModuleActionsBot
}

// Pages returns the bot's handler of page keys.
func (b *ModuleActionsBot) Pages() *ModulePagesBot { return &ModulePagesBot{b} }

// pagesFor lists a person's bot pages.
func (b *ModuleActionsBot) pagesFor(ctx context.Context, u User) ([]ModulePageView, error) {
	all, err := b.RT.PagesFor(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	out := all[:0]
	for _, p := range all {
		for _, s := range p.Surfaces {
			if s == PageSurfaceBot {
				out = append(out, p)
				break
			}
		}
	}
	return out, nil
}

// BusyText shows nothing: opening a page is quick, and a call says what it did when it is done.
func (b *ModulePagesBot) BusyText(context.Context, string, string, string) string { return "" }

// OnButton answers a press of a page key.
func (b *ModulePagesBot) OnButton(ctx context.Context, messenger, fromExternalID, _, data string) (ButtonReply, error) {
	rest, ok := strings.CutPrefix(data, PageButtonPrefix)
	if !ok || b.RT.I18n == nil {
		return ButtonReply{}, ErrNotFound
	}
	u, err := b.user(ctx, messenger, fromExternalID)
	if err != nil {
		return ButtonReply{Keep: true}, nil
	}
	loc := b.loc(ctx, u)
	t := func(key string, data map[string]any) string { return b.RT.I18n.T(loc, "bot.pages."+key, data, nil) }
	if open, found := strings.CutPrefix(rest, "o:"); found {
		code, page, ok := strings.Cut(open, ":")
		if !ok {
			return ButtonReply{}, ErrNotFound
		}
		return b.page(ctx, u, loc, code, page, "", "")
	}
	confirmed := false
	if id, found := strings.CutPrefix(rest, "y:"); found {
		rest, confirmed = id, true
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if err != nil {
		return ButtonReply{}, ErrNotFound
	}
	k, err := b.key(ctx, u, id)
	if errors.Is(err, ErrNotFound) {
		return b.menuWith(ctx, u, loc, t("expired", nil))
	} else if err != nil {
		return ButtonReply{Keep: true}, err
	}
	if k.Confirm != "" && !confirmed {
		return ButtonReply{Text: html.EscapeString(k.Confirm), HTML: true, Keyboard: [][]LinkButton{{
			{Text: b.RT.I18n.T(loc, "bot.actions.yes", nil, nil), Data: PageButtonPrefix + "y:" + rest},
			{Text: b.RT.I18n.T(loc, "bot.actions.no", nil, nil), Data: b.openKey(ctx, u, k.Module, k.Page, k.From)},
		}}}, nil
	}
	switch k.Kind {
	case "page":
		return b.page(ctx, u, loc, k.Module, k.Page, k.Arg, "")
	case "call":
		rep, err := b.RT.CallPage(ctx, k.Module, k.Page, k.Name, k.Arg, u.ID, PageSurfaceBot, loc)
		if err != nil {
			return b.pageErr(ctx, u, loc, err)
		}
		page, arg := k.Page, k.From
		if rep.Goto != nil {
			if rep.Goto.Page != "" {
				page = rep.Goto.Page
			}
			arg = rep.Goto.Arg
		}
		return b.page(ctx, u, loc, k.Module, page, arg, replyLine(t, rep))
	}
	return ButtonReply{}, ErrNotFound
}

// key loads a kept key of this person.
func (b *ModuleActionsBot) key(ctx context.Context, u User, id int64) (PageKey, error) {
	if b.RT.R.PageKeys == nil {
		return PageKey{}, ErrNotFound
	}
	owner, raw, err := b.RT.R.PageKeys.Get(ctx, id)
	if err != nil {
		return PageKey{}, err
	}
	var k PageKey
	if owner != u.ID || json.Unmarshal([]byte(raw), &k) != nil {
		return PageKey{}, ErrNotFound
	}
	return k, nil
}

// FormKey is the form a Mini App was opened for by key id: the person must be the one it was shown to.
func (b *ModuleActionsBot) FormKey(ctx context.Context, messenger, externalID string, id int64) (User, PageKey, error) {
	u, err := b.user(ctx, messenger, externalID)
	if err != nil {
		return User{}, PageKey{}, ErrNotFound
	}
	k, err := b.key(ctx, u, id)
	if err != nil || k.Kind != "form" {
		return User{}, PageKey{}, ErrNotFound
	}
	return u, k, nil
}

// AfterForm sends the person the page their form returns to, with the form's answer on top: the Mini App closes and
// the chat shows what came of it.
func (b *ModuleActionsBot) AfterForm(ctx context.Context, messenger, chatID string, u User, k PageKey, rep ModulePageReply) error {
	if b.RT.I18n == nil {
		return nil
	}
	loc := b.loc(ctx, u)
	t := func(key string, data map[string]any) string { return b.RT.I18n.T(loc, "bot.pages."+key, data, nil) }
	page, arg := k.Page, k.From
	if rep.Goto != nil {
		if rep.Goto.Page != "" {
			page = rep.Goto.Page
		}
		arg = rep.Goto.Arg
	}
	line := replyLine(t, rep)
	var reply ButtonReply
	var err error
	if page == "" { // the form was opened from a message, not a page
		reply = ButtonReply{Text: cmp.Or(line, "✅"), HTML: true}
	} else if reply, err = b.page(ctx, u, loc, k.Module, page, arg, line); err != nil {
		return err
	}
	ms, err := b.Messengers.Get(messenger)
	if err != nil {
		return err
	}
	_, err = ms.Send(ctx, Destination{ChatID: chatID}, OutMessage{Text: reply.Text, HTML: reply.HTML, Keyboard: reply.Keyboard})
	return err
}

// replyLine is what the person reads of a call's or a form's answer.
func replyLine(t func(string, map[string]any) string, rep ModulePageReply) string {
	switch rep.Error {
	case "":
	case "limited":
		return t("limited", nil)
	default:
		return t("failed", nil)
	}
	if rep.Text == "" {
		if rep.OK {
			return "✅"
		}
		return ""
	}
	if rep.OK {
		return "✅ " + html.EscapeString(rep.Text)
	}
	return "⚠️ " + html.EscapeString(rep.Text)
}

func (b *ModulePagesBot) pageErr(ctx context.Context, u User, loc string, err error) (ButtonReply, error) {
	t := func(key string) string { return b.RT.I18n.T(loc, "bot.pages."+key, nil, nil) }
	switch {
	case errors.Is(err, ErrActionForbidden):
		return b.menuWith(ctx, u, loc, t("noAccess"))
	case errors.Is(err, ErrActionUnavailable):
		return b.menuWith(ctx, u, loc, t("gone"))
	}
	return ButtonReply{Keep: true}, err
}

func (b *ModuleActionsBot) menuWith(ctx context.Context, u User, loc, line string) (ButtonReply, error) {
	text, kb, err := b.menu(ctx, u, loc)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	return ButtonReply{Text: html.EscapeString(line) + "\n\n" + html.EscapeString(text), HTML: true, Keyboard: kb}, nil
}

// page renders a page for the person, with line (already HTML) on top.
func (b *ModuleActionsBot) page(ctx context.Context, u User, loc, code, name, arg, line string) (ButtonReply, error) {
	t := func(key string, data map[string]any) string { return b.RT.I18n.T(loc, "bot.pages."+key, data, nil) }
	c, err := b.RT.OpenPage(ctx, code, name, arg, u.ID, PageSurfaceBot, loc)
	var failed *PageFailedError
	switch {
	case errors.Is(err, ErrActionForbidden):
		return b.menuWith(ctx, u, loc, t("noAccess", nil))
	case errors.Is(err, ErrActionUnavailable):
		return b.menuWith(ctx, u, loc, t("gone", nil))
	case errors.Is(err, ErrPageLimited):
		return b.menuWith(ctx, u, loc, t("limited", nil))
	case errors.As(err, &failed):
		return b.menuWith(ctx, u, loc, t("failed", nil))
	case err != nil:
		return ButtonReply{Keep: true}, err
	}
	m, err := b.RT.R.InstalledModules.Get(ctx, code)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	mp, _ := m.Manifest.Page(name)
	title := c.Title
	if title == "" {
		title = moduleName(mp.Title, loc, name)
	}
	if c.Crumbs == nil && mp.Parent != "" {
		// A sub-page without crumbs of its own leads back to its parent.
		if pp, ok := m.Manifest.Page(mp.Parent); ok {
			c.Crumbs = []PageCrumb{{Label: moduleName(m.Manifest.Name, loc, code)}, {Label: moduleName(pp.Title, loc, pp.Name), Page: pp.Name}}
		}
	}
	r := botPage{b: b, ctx: ctx, u: u, code: code, page: name, arg: arg}
	text, kb := r.render(title, c)
	if line != "" {
		text = line + "\n\n" + text
	}
	clipped := clipHTML(text, botPageMaxText)
	var nav []LinkButton
	for i := len(c.Crumbs) - 1; i >= 0; i-- {
		if cr := c.Crumbs[i]; cr.Page != "" {
			back := PageButton{Label: "◀ " + cr.Label, Page: cr.Page}
			if cr.Arg != nil {
				back.Arg = *cr.Arg
			}
			if lb, ok := r.button(back, ""); ok {
				nav = append(nav, lb)
			}
			break
		}
	}
	if r.rich || clipped != text {
		// What the chat leaves out, the page shows in full as a Mini App.
		if data := r.keep(PageKey{Module: code, Page: name, Kind: "app", Arg: arg}); data != "" {
			if app := b.siteURL("/tg/page/" + strings.TrimPrefix(data, PageButtonPrefix)); strings.HasPrefix(app, "https://") {
				kb = append(kb, []LinkButton{{Text: t("full", nil), WebApp: app}})
			}
		}
	}
	if r.err != nil {
		return ButtonReply{Keep: true}, r.err
	}
	kb = append(kb, append(nav,
		LinkButton{Text: t("refresh", nil), Data: r.keep(PageKey{Module: code, Page: name, Kind: "page", Arg: arg})},
		LinkButton{Text: t("menu", nil), Data: ActionButtonPrefix},
	))
	return ButtonReply{Text: clipped, HTML: true, Keyboard: kb}, nil
}

// PageAppKey is the page a Mini App was opened for by key id: the person must be the one it was shown to. The key
// names the module and where to start; every page, call and form the Mini App then asks for is checked again.
func (b *ModuleActionsBot) PageAppKey(ctx context.Context, messenger, externalID string, id int64) (User, PageKey, error) {
	u, err := b.user(ctx, messenger, externalID)
	if err != nil {
		return User{}, PageKey{}, ErrNotFound
	}
	k, err := b.key(ctx, u, id)
	if err != nil || k.Kind != "app" {
		return User{}, PageKey{}, ErrNotFound
	}
	return u, k, nil
}

// openKey is a key that opens a page again at arg.
func (b *ModuleActionsBot) openKey(ctx context.Context, u User, code, page, arg string) string {
	r := botPage{b: b, ctx: ctx, u: u, code: code, page: page}
	data := r.keep(PageKey{Module: code, Page: page, Kind: "page", Arg: arg})
	if r.err != nil {
		return PageButtonPrefix + "o:" + code + ":" + page
	}
	return data
}

// botPage renders one page into a message and keeps its keys.
type botPage struct {
	b         *ModuleActionsBot
	ctx       context.Context
	u         User
	code      string
	page, arg string
	keys      int
	err       error
	// lines and kb are the message so far; n numbers the rows and entries across the page; rich says the chat
	// leaves out something the page shows in full.
	lines []string
	kb    [][]LinkButton
	n     int
	rich  bool
}

// keep stores a key and returns its data; once the message has too many keys, or storing failed, "".
func (r *botPage) keep(k PageKey) string {
	if r.err != nil || r.b.RT.R.PageKeys == nil {
		return ""
	}
	raw, err := json.Marshal(k)
	if err != nil {
		r.err = err
		return ""
	}
	id, err := r.b.RT.R.PageKeys.Put(r.ctx, r.u.ID, string(raw))
	if err != nil {
		r.err = err
		return ""
	}
	return PageButtonPrefix + strconv.FormatInt(id, 10)
}

// button turns a page button into a key; prefix numbers it after its row or card.
func (r *botPage) button(btn PageButton, prefix string) (LinkButton, bool) {
	if r.keys >= botPageMaxKeys {
		return LinkButton{}, false
	}
	label := prefix + btn.Label
	k := PageKey{Module: r.code, Page: r.page, Arg: btn.Arg, Confirm: btn.Confirm, From: r.arg}
	switch {
	case btn.URL != "":
		u := btn.URL
		if strings.HasPrefix(u, "/") {
			u = r.b.siteURL(u)
		}
		if u == "" {
			return LinkButton{}, false
		}
		r.keys++
		return LinkButton{Text: label, URL: u}, true
	case btn.Page != "":
		k.Kind, k.Page = "page", btn.Page
	case btn.Call != "":
		k.Kind, k.Name = "call", btn.Call
	case btn.Form != "":
		k.Kind, k.Name, k.Values, k.Confirm = "form", btn.Form, btn.Values, ""
		data := r.keep(k)
		if data == "" {
			return LinkButton{}, false
		}
		id := strings.TrimPrefix(data, PageButtonPrefix)
		r.keys++
		if app := r.b.siteURL("/tg/form/" + id); strings.HasPrefix(app, "https://") {
			return LinkButton{Text: "📝 " + label, WebApp: app}, true
		}
		// No https address: the form opens in the cabinet instead.
		if u := r.b.siteURL("/my/m/" + r.code + "/" + r.page); u != "" {
			return LinkButton{Text: "📝 " + label, URL: u}, true
		}
		return LinkButton{}, false
	default:
		return LinkButton{}, false
	}
	data := r.keep(k)
	if data == "" {
		return LinkButton{}, false
	}
	r.keys++
	return LinkButton{Text: label, Data: data}, true
}

func (r *botPage) row(btns []PageButton, prefix string) []LinkButton {
	var out []LinkButton
	for _, btn := range btns {
		if lb, ok := r.button(btn, prefix); ok {
			out = append(out, lb)
		}
	}
	return out
}

// render is the message of a page: its head and blocks as text (HTML) and its buttons as keys, two to a row.
// Containers become bold headers over their blocks, tabs that hold blocks show every tab one after another, a table
// becomes a numbered list, pictures become link keys; what a chat can't hold (ticking rows) marks the page rich, and
// the page gets a key that opens it in full as a Mini App.
func (r *botPage) render(title string, c ModulePageContent) (string, [][]LinkButton) {
	esc := html.EscapeString
	var crumbs []string
	for _, cr := range c.Crumbs {
		crumbs = append(crumbs, esc(cr.Label))
	}
	if len(crumbs) > 0 {
		r.lines = append(r.lines, "<i>"+strings.Join(crumbs, " › ")+"</i>")
	}
	if title != "" {
		head := "<b>" + esc(title) + "</b>"
		if c.Badge != nil {
			head += " " + badgeText(*c.Badge)
		}
		r.lines = append(r.lines, head)
	}
	if c.Subtitle != "" {
		r.lines = append(r.lines, "<i>"+esc(c.Subtitle)+"</i>")
	}
	r.lines = append(r.lines, "")
	r.add(r.row(c.Actions, ""))
	r.walk(c.Blocks, 0)
	r.add(r.row(c.Menu, ""))
	return strings.TrimSpace(strings.Join(r.lines, "\n")), r.kb
}

// add puts keys two to a row.
func (r *botPage) add(btns []LinkButton) {
	for i := 0; i < len(btns); i += 2 {
		r.kb = append(r.kb, btns[i:min(i+2, len(btns))])
	}
}

func badgeText(b PageBadge) string {
	return toneMark(b.Tone) + "<code>" + html.EscapeString(string(b.Text)) + "</code>"
}

// cellText is a cell as chat text.
func cellText(c PageCell) string {
	v := html.EscapeString(string(c.Text))
	if v == "" {
		return ""
	}
	if c.Badge {
		v = toneMark(c.Tone) + "<code>" + v + "</code>"
	} else if c.Weight == "bold" {
		v = "<b>" + v + "</b>"
	}
	if c.Sub != "" {
		v += " <i>(" + html.EscapeString(c.Sub) + ")</i>"
	}
	return v
}

// openButton is a button that follows a link of a node.
func openButton(l *PageLink, label string) PageButton {
	return PageButton{Label: label, Page: l.Page, Arg: l.Arg, URL: l.URL}
}

// picture is a link key to a picture the core let the page show.
func (r *botPage) picture(img *PageImage, label string) {
	if img == nil || img.Src == "" {
		return
	}
	r.rich = true
	if u := r.b.siteURL(img.Src); u != "" && r.keys < botPageMaxKeys {
		r.keys++
		r.add([]LinkButton{{Text: "🖼 " + label, URL: u}})
	}
}

func (r *botPage) walk(blocks []PageBlock, depth int) {
	esc := html.EscapeString
	for i := range blocks {
		bl := &blocks[i]
		switch bl.Type {
		case "heading":
			r.lines = append(r.lines, "", "<b>"+esc(bl.Text)+"</b>")
		case "text":
			s := miniMarkdown(bl.Text)
			if bl.Tone == "muted" {
				s = "<i>" + s + "</i>"
			} else if bl.Weight == "bold" {
				s = "<b>" + s + "</b>"
			}
			r.lines = append(r.lines, s)
		case "notice":
			s := toneIcon(bl.Tone) + " "
			if bl.Title != "" {
				s += "<b>" + esc(bl.Title) + "</b>\n"
			}
			r.lines = append(r.lines, s+miniMarkdown(bl.Text))
		case "stats", "fields":
			for _, it := range bl.Items {
				v := "<b>" + esc(string(it.Value)) + "</b>"
				if it.Badge != nil {
					v = badgeText(*it.Badge)
				}
				s := esc(string(it.Label)) + ": " + v
				if it.Hint != "" {
					s += " <i>(" + esc(it.Hint) + ")</i>"
				}
				r.lines = append(r.lines, s)
			}
		case "table":
			if len(bl.Rows) == 0 && bl.Empty != "" {
				r.lines = append(r.lines, "<i>"+esc(bl.Empty)+"</i>")
			}
			if bl.Select != nil {
				r.rich = true
			}
			for _, row := range bl.Rows {
				r.n++
				num := strconv.Itoa(r.n)
				var cells []string
				for _, col := range bl.Columns {
					if v := cellText(row.Cells[col.Key]); v != "" {
						cells = append(cells, v)
					}
				}
				r.lines = append(r.lines, num+". "+toneMark(row.Tone)+strings.Join(cells, " · "))
				btns := row.Buttons
				if row.Open != nil {
					btns = append([]PageButton{openButton(row.Open, "›")}, btns...)
				}
				r.add(r.row(btns, num+" "))
			}
		case "cards":
			for _, it := range bl.Items {
				r.n++
				s := strconv.Itoa(r.n) + ". <b>" + esc(string(it.Title)) + "</b>"
				if it.Badge != nil {
					s += " " + badgeText(*it.Badge)
				}
				if it.Subtitle != "" {
					s += "\n" + esc(it.Subtitle)
				}
				if it.Text != "" {
					s += "\n" + miniMarkdown(it.Text)
				}
				if it.Meta != "" {
					s += "\n<i>" + esc(it.Meta) + "</i>"
				}
				r.lines = append(r.lines, s, "")
				r.add(r.row(it.Buttons, strconv.Itoa(r.n)+" · "))
			}
		case "list":
			for _, it := range bl.Items {
				r.n++
				num := strconv.Itoa(r.n)
				s := num + ". <b>" + esc(string(it.Title)) + "</b>"
				if it.Badge != nil {
					s += " " + badgeText(*it.Badge)
				}
				if it.Subtitle != "" {
					s += " — " + esc(it.Subtitle)
				}
				if it.Meta != "" {
					s += " <i>" + esc(it.Meta) + "</i>"
				}
				r.lines = append(r.lines, s)
				btns := it.Buttons
				if it.Open != nil {
					btns = append([]PageButton{openButton(it.Open, "›")}, btns...)
				}
				r.add(r.row(btns, num+" "))
			}
		case "progress":
			v, mx := *bl.Value, *bl.Max
			s := esc(bl.Label) + ": <b>" + fmtNum(v) + "/" + fmtNum(mx) + "</b>\n" + pageBar(v/mx, 10)
			if bl.Text != "" {
				s += " " + esc(bl.Text)
			}
			r.lines = append(r.lines, s)
		case "timeline":
			for _, it := range bl.Items {
				s := "<code>" + esc(strings.Replace(it.At, "T", " ", 1)) + "</code> " + toneMark(it.Tone) + esc(string(it.Title))
				if it.Text != "" {
					s += "\n" + miniMarkdown(it.Text)
				}
				r.lines = append(r.lines, s)
			}
		case "chart":
			if bl.Title != "" {
				r.lines = append(r.lines, "<b>"+esc(bl.Title)+"</b>")
			}
			mx := 0.0
			for _, p := range bl.Points {
				mx = math.Max(mx, math.Abs(p.Value))
			}
			var rows []string
			for _, p := range bl.Points {
				f := 0.0
				if mx > 0 {
					f = math.Abs(p.Value) / mx
				}
				rows = append(rows, esc(string(p.Label))+" "+pageBar(f, 8)+" "+fmtNum(p.Value)+esc(bl.Unit))
			}
			r.lines = append(r.lines, strings.Join(rows, "\n"))
		case "tabs":
			if slices.ContainsFunc(bl.Items, func(it PageItem) bool { return it.Children != nil }) {
				// Tabs that hold blocks: every tab in turn, under its name.
				for _, it := range bl.Items {
					h := "<b>" + esc(string(it.Label)) + "</b>"
					if it.Count != nil {
						h += " (" + strconv.Itoa(*it.Count) + ")"
					}
					r.lines = append(r.lines, "", h)
					r.walk(it.Children, depth+1)
				}
				break
			}
			var btns []PageButton
			for _, it := range bl.Items {
				label := string(it.Label)
				if bl.Active != nil && *bl.Active == *it.Arg {
					label = "• " + label + " •"
				}
				btns = append(btns, PageButton{Label: label, Page: r.page, Arg: *it.Arg})
			}
			r.add(r.row(btns, ""))
		case "buttons":
			r.add(r.row(bl.Buttons, ""))
		case "pager":
			var btns []PageButton
			if bl.Prev != nil {
				btns = append(btns, PageButton{Label: "◀", Page: r.page, Arg: *bl.Prev})
			}
			if bl.Next != nil {
				btns = append(btns, PageButton{Label: "▶", Page: r.page, Arg: *bl.Next})
			}
			if bl.Text != "" {
				r.lines = append(r.lines, "<i>"+esc(bl.Text)+"</i>")
			}
			r.kb = append(r.kb, r.row(btns, ""))
		case "form":
			label := r.b.RT.I18n.T(r.b.loc(r.ctx, r.u), "bot.pages.openForm", nil, nil)
			if m, err := r.b.RT.R.InstalledModules.Get(r.ctx, r.code); err == nil {
				if f, ok := m.Manifest.Form(bl.Form); ok {
					label = moduleName(f.Title, r.b.loc(r.ctx, r.u), f.Name)
				}
			}
			r.add(r.row([]PageButton{{Label: label, Form: bl.Form, Arg: bl.Arg, Values: bl.Values}}, ""))
		case "divider":
			r.lines = append(r.lines, "")
		case "section", "card":
			h := "<b>" + esc(bl.Title) + "</b>"
			if depth > 0 || bl.Type == "card" {
				h = "▫️ " + h
			}
			if bl.Badge != nil {
				h += " " + badgeText(*bl.Badge)
			}
			if bl.Title != "" {
				r.lines = append(r.lines, "", h)
			}
			if bl.Subtitle != "" {
				r.lines = append(r.lines, "<i>"+esc(bl.Subtitle)+"</i>")
			}
			if bl.Description != "" {
				r.lines = append(r.lines, "<i>"+esc(bl.Description)+"</i>")
			}
			r.picture(bl.Image, bl.Title)
			r.walk(bl.Children, depth+1)
			btns := bl.Actions
			if bl.Open != nil {
				btns = append([]PageButton{openButton(bl.Open, "› "+bl.Title)}, btns...)
			}
			r.add(r.row(btns, ""))
		case "grid", "row", "split":
			r.walk(bl.Children, depth)
			r.walk(bl.Aside, depth)
		case "badge":
			r.lines = append(r.lines, badgeText(PageBadge{Text: FlexText(bl.Text), Tone: bl.Tone}))
		case "document":
			if bl.Title != "" {
				r.lines = append(r.lines, "", "<b>"+esc(bl.Title)+"</b>")
			}
			r.lines = append(r.lines, esc(bl.Text))
			if utf8.RuneCountInString(bl.Text) > botPageMaxText/2 {
				r.rich = true
			}
		case "files":
			if bl.Title != "" {
				r.lines = append(r.lines, "", "<b>"+esc(bl.Title)+"</b>")
			}
			for _, it := range bl.Items {
				if it.FileInfo == nil {
					continue
				}
				label := it.Text
				if label == "" {
					label = it.FileInfo.Name
				}
				r.lines = append(r.lines, "📎 "+esc(label))
				if u := r.b.siteURL(it.FileInfo.URL); u != "" && r.keys < botPageMaxKeys {
					r.keys++
					r.rich = true
					r.add([]LinkButton{{Text: "📎 " + truncateRunes(label, 40), URL: u}})
				}
			}
		case "empty":
			s := "<i>" + esc(bl.Text) + "</i>"
			if bl.Title != "" {
				s = "<b>" + esc(bl.Title) + "</b>\n" + s
			}
			r.lines = append(r.lines, s)
			r.add(r.row(bl.Buttons, ""))
		case "image":
			if bl.Caption != "" {
				r.lines = append(r.lines, "<i>"+esc(bl.Caption)+"</i>")
			}
			label := bl.Caption
			if label == "" {
				label = r.b.RT.I18n.T(r.b.loc(r.ctx, r.u), "bot.pages.picture", map[string]any{"n": 1}, nil)
			}
			r.picture(bl.Image, label)
		case "gallery":
			var btns []LinkButton
			for j, it := range bl.Items {
				if it.Image == nil || it.Image.Src == "" || r.keys >= botPageMaxKeys {
					continue
				}
				u := r.b.siteURL(it.Image.Src)
				if u == "" {
					continue
				}
				r.rich = true
				r.keys++
				btns = append(btns, LinkButton{Text: "🖼 " + strconv.Itoa(j+1), URL: u})
			}
			for j := 0; j < len(btns); j += 4 {
				r.kb = append(r.kb, btns[j:min(j+4, len(btns))])
			}
		}
	}
}

func toneIcon(tone string) string {
	switch tone {
	case "success":
		return "✅"
	case "warning":
		return "⚠️"
	case "danger":
		return "⛔"
	}
	return "ℹ️"
}

func toneMark(tone string) string {
	switch tone {
	case "success":
		return "✅ "
	case "warning":
		return "⚠️ "
	case "danger":
		return "⛔ "
	}
	return ""
}

func pageBar(f float64, width int) string {
	f = math.Max(0, math.Min(1, f))
	full := int(math.Round(f * float64(width)))
	return strings.Repeat("▓", full) + strings.Repeat("░", width-full)
}

func fmtNum(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e15 {
		return strconv.FormatInt(int64(v), 10)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

var (
	mdLinkRe   = regexp.MustCompile(`\[([^\]\n]+)\]\((https://[^)\s]+|/[^)\s]*)\)`)
	mdBoldRe   = regexp.MustCompile(`\*\*([^*\n]+)\*\*`)
	mdItalicRe = regexp.MustCompile(`(^|[\s(])_([^_\n]+)_`)
)

// miniMarkdown turns the small Markdown subset of text blocks into Telegram HTML: **bold**, _italic_, [link](url).
// Site paths stay text (a bot message has no site to resolve them against).
func miniMarkdown(s string) string {
	s = html.EscapeString(s)
	s = mdLinkRe.ReplaceAllStringFunc(s, func(m string) string {
		p := mdLinkRe.FindStringSubmatch(m)
		if strings.HasPrefix(p[2], "https://") {
			return `<a href="` + p[2] + `">` + p[1] + `</a>`
		}
		return p[1]
	})
	s = mdBoldRe.ReplaceAllString(s, "<b>$1</b>")
	s = mdItalicRe.ReplaceAllString(s, "$1<i>$2</i>")
	return s
}

// clipHTML keeps a message within n characters, cutting at a line break so no tag is left open.
func clipHTML(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	cut := string([]rune(s)[:n])
	if i := strings.LastIndex(cut, "\n"); i > 0 {
		cut = cut[:i]
	}
	return cut + "\n…"
}

// siteURL is a path of this site as a full address, "" when the server's address is not known.
func (b *ModuleActionsBot) siteURL(path string) string {
	if b.PublicURL == "" {
		return ""
	}
	return strings.TrimRight(b.PublicURL, "/") + path
}

// pagesMenu adds the person's bot pages to their /services menu: lines and one key per page.
func (b *ModuleActionsBot) pagesMenu(ctx context.Context, u User, loc string) ([]string, [][]LinkButton, error) {
	pages, err := b.pagesFor(ctx, u)
	if err != nil || len(pages) == 0 {
		return nil, nil, err
	}
	lines := []string{b.RT.I18n.T(loc, "bot.pages.title", nil, nil)}
	var kb [][]LinkButton
	for _, p := range pages {
		label := "📄 " + moduleName(p.Title, loc, p.Name)
		data := PageButtonPrefix + "o:" + p.Module + ":" + p.Name
		if len(data) > 64 {
			continue
		}
		if len(kb) == 0 || len(kb[len(kb)-1]) == 2 {
			kb = append(kb, []LinkButton{})
		}
		kb[len(kb)-1] = append(kb[len(kb)-1], LinkButton{Text: label, Data: data})
	}
	return lines, kb, nil
}

// PrunePageKeys deletes keys older than PageKeyTTL; call it now and then.
func (r *ModuleRuntime) PrunePageKeys(ctx context.Context) error {
	if r.R.PageKeys == nil {
		return nil
	}
	n, err := r.R.PageKeys.Prune(ctx, r.Now().Add(-PageKeyTTL))
	if err == nil && n > 0 && r.Log != nil {
		r.Log.Info("module page keys pruned", "count", n)
	}
	if err != nil {
		return fmt.Errorf("prune page keys: %w", err)
	}
	return nil
}

// botMaxPageCommands keeps the page commands within Telegram's 100 commands a menu, with room for the bot's own.
const botMaxPageCommands = 80

// MenuCommands are the person's module pages in the bot, one command each (module pages: own menu items).
func (b *ModuleActionsBot) MenuCommands(ctx context.Context, u User) []MenuCommand {
	if b.RT.I18n == nil || u.Status != StatusActive {
		return nil
	}
	pages, err := b.pagesFor(ctx, u)
	if err != nil {
		return nil
	}
	loc := b.loc(ctx, u)
	out := []MenuCommand{}
	for _, p := range pages {
		if p.Command == "" || len(out) == botMaxPageCommands {
			continue
		}
		out = append(out, MenuCommand{Name: p.Command, Description: moduleName(p.Title, loc, p.Name)})
	}
	return out
}

// OnDynamicCommand opens the page whose command is name, for a person who may open it in the bot.
func (b *ModuleActionsBot) OnDynamicCommand(ctx context.Context, messenger, fromExternalID, chatID, name string) (bool, error) {
	if b.RT.I18n == nil {
		return false, nil
	}
	u, err := b.user(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	pages, err := b.pagesFor(ctx, u)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(pages, func(p ModulePageView) bool { return p.Command == name })
	if i < 0 {
		return false, nil
	}
	rep, err := b.page(ctx, u, b.loc(ctx, u), pages[i].Module, pages[i].Name, "", "")
	if err != nil {
		return false, err
	}
	ms, err := b.Messengers.Get(messenger)
	if err != nil {
		return false, err
	}
	_, err = ms.Send(ctx, Destination{ChatID: chatID}, OutMessage{Text: rep.Text, HTML: rep.HTML, Keyboard: rep.Keyboard})
	return err == nil, err
}
