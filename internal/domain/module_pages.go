package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Module pages (docs/superpowers/specs/2026-12-14-module-pages-design.md): a module declares pages and forms in its
// manifest; each gives a menu item in the admin panel, the cabinet and the bot to the people whose roles hold its
// permission. The module fills a page with blocks from a fixed catalog and Homelander draws them on every surface; a
// module never brings HTML or scripts of its own.

// Events of pages and forms, answered at once outside the queue like actions. A module does not list them in events.
const (
	ModuleEventView = "view:" // + a page: someone opens it
	ModuleEventCall = "call:" // + a page: a call button on it was pressed
	ModuleEventForm = "form:" // + a form: someone submitted it
)

// Page surfaces: where a page is shown. SurfaceCard is the page's card on the cabinet home.
const (
	PageSurfaceAdmin   = "admin"
	PageSurfaceCabinet = "cabinet"
	PageSurfaceBot     = "bot"
	PageSurfaceCard    = "card"
)

// Admin menu groups a module page may join (no new groups).
var pageAdminGroups = []string{"residents", "buildings", "communication", "affairs"}

// PageIcons are the icon names a page may use; the panel maps each to its own icon.
var PageIcons = []string{"gavel", "vote", "file", "list", "calendar", "chart", "users", "user", "home", "building",
	"key", "car", "tool", "bolt", "droplet", "flame", "bell", "message", "clipboard", "check", "alert", "info",
	"settings", "star", "heart", "money", "box", "map", "clock", "shield"}

// Limits of pages, forms and what a module answers.
const (
	moduleMaxPages     = 10
	moduleMaxForms     = 20
	moduleMaxFormField = 30
	pageMaxBlocks      = 60
	pageMaxBytes       = 64 << 10
	pageMaxButtons     = 8
	pageMaxRowButtons  = 3
	pageMaxArg         = 200
	pageMaxText        = 4000
	pageMaxLine        = 300
)

var modPageNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,23}$`)

// formFieldTypes are what a form may ask: the settings types except those that only make sense for an admin wiring
// the module (secrets, chats, data keys, schedules).
var formFieldTypes = []string{SettingText, SettingTextarea, SettingLocalizedText, SettingNumber, SettingBool,
	SettingSelect, SettingMultiselect, SettingTime, SettingTimeRange, SettingTemplate, SettingLabel, SettingLabels,
	SettingHouse, SettingEntrance, SettingDate, SettingColor, SettingPeriod, SettingList, SettingDatetime, SettingPerson}

// ModulePage is a page a module offers.
type ModulePage struct {
	Name  string            `json:"name"`
	Title map[string]string `json:"title"`
	Icon  string            `json:"icon,omitempty"`
	// Permission is the short key of one of the module's own permissions: whoever holds it sees the page.
	Permission string   `json:"permission"`
	Surfaces   []string `json:"surfaces"`
	// AdminGroup is the admin menu group the page joins (default affairs).
	AdminGroup string `json:"admin_group,omitempty"`
	// Card shows the page's card (the page rendered for surface card) on the cabinet home.
	Card bool `json:"card,omitempty"`
	// Command is the page's own command in the bot's menu (without "/"), for a page shown in the bot; empty means
	// the page's name.
	Command string `json:"command,omitempty"`
}

// BotCommand is the page's command in the bot's menu, or "" when the page is not in the bot.
func (p ModulePage) BotCommand() string {
	if !slices.Contains(p.Surfaces, PageSurfaceBot) {
		return ""
	}
	if p.Command != "" {
		return p.Command
	}
	return p.Name
}

// ReservedBotCommands are the bot's own commands: a module page cannot take them.
var ReservedBotCommands = []string{"start", "cabinet", "rules", "penalties", "polls", "privacy", "projects", "car", "request",
	"services", "metrics", "help", "settings", "register", "menu", "stop", "cancel"}

// modPageCommandRe is a Telegram bot command a page may take.
var modPageCommandRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)

// On says whether the page is shown on a surface.
func (p ModulePage) On(surface string) bool {
	if surface == PageSurfaceCard {
		return p.Card && slices.Contains(p.Surfaces, PageSurfaceCabinet)
	}
	return slices.Contains(p.Surfaces, surface)
}

// Group is the admin menu group of the page.
func (p ModulePage) Group() string {
	if p.AdminGroup == "" {
		return "affairs"
	}
	return p.AdminGroup
}

// ModuleForm is a form a module asks people to fill.
type ModuleForm struct {
	Name       string               `json:"name"`
	Title      map[string]string    `json:"title"`
	Permission string               `json:"permission"`
	Submit     map[string]string    `json:"submit,omitempty"`
	Fields     []ModuleSettingField `json:"fields"`
}

// ModulePeople are the module's rights over people: read gives people.with_permission and people.get.
type ModulePeople struct {
	Read bool `json:"read,omitempty"`
}

// Page returns the manifest's page with that name.
func (m *ModuleManifest) Page(name string) (ModulePage, bool) {
	for _, p := range m.Pages {
		if p.Name == name {
			return p, true
		}
	}
	return ModulePage{}, false
}

// Form returns the manifest's form with that name.
func (m *ModuleManifest) Form(name string) (ModuleForm, bool) {
	for _, f := range m.Forms {
		if f.Name == name {
			return f, true
		}
	}
	return ModuleForm{}, false
}

func (m *ModuleManifest) hasPermission(key string) bool {
	return slices.ContainsFunc(m.Permissions, func(p ModuleRolePermission) bool { return p.Key == key })
}

// checkPages checks pages, forms and the person fields of settings and forms.
func checkPages(v validation, m *ModuleManifest) {
	if len(m.Pages) > moduleMaxPages {
		v.add("pages", "too_many")
	}
	seen, commands := map[string]bool{}, map[string]bool{}
	for i, p := range m.Pages {
		f := "pages." + strconv.Itoa(i)
		if !modPageNameRe.MatchString(p.Name) {
			v.add(f+".name", "invalid")
		} else if seen[p.Name] {
			v.add(f+".name", "duplicate")
		}
		seen[p.Name] = true
		checkLocalized(v, f+".title", p.Title, 60, true)
		if p.Icon != "" && !slices.Contains(PageIcons, p.Icon) {
			v.add(f+".icon", "invalid")
		}
		if p.Permission == "" {
			v.add(f+".permission", "required")
		} else if !m.hasPermission(p.Permission) {
			v.add(f+".permission", "unknown")
		}
		if len(p.Surfaces) == 0 {
			v.add(f+".surfaces", "required")
		}
		for j, s := range p.Surfaces {
			if (s != PageSurfaceAdmin && s != PageSurfaceCabinet && s != PageSurfaceBot) || slices.Index(p.Surfaces, s) != j {
				v.add(f+".surfaces", "invalid")
			}
		}
		if p.AdminGroup != "" && !slices.Contains(pageAdminGroups, p.AdminGroup) {
			v.add(f+".admin_group", "invalid")
		}
		if p.Card && !slices.Contains(p.Surfaces, PageSurfaceCabinet) {
			v.add(f+".card", "invalid")
		}
		switch cmd := p.BotCommand(); {
		case p.Command != "" && !slices.Contains(p.Surfaces, PageSurfaceBot):
			v.add(f+".command", "not_in_bot")
		case cmd == "":
		case !modPageCommandRe.MatchString(cmd):
			v.add(f+".command", "invalid")
		case slices.Contains(ReservedBotCommands, cmd):
			v.add(f+".command", "reserved")
		case commands[cmd]:
			v.add(f+".command", "duplicate")
		}
		if cmd := p.BotCommand(); cmd != "" {
			commands[cmd] = true
		}
	}
	if len(m.Forms) > moduleMaxForms {
		v.add("forms", "too_many")
	}
	seen = map[string]bool{}
	for i, fm := range m.Forms {
		f := "forms." + strconv.Itoa(i)
		if !modPageNameRe.MatchString(fm.Name) {
			v.add(f+".name", "invalid")
		} else if seen[fm.Name] {
			v.add(f+".name", "duplicate")
		}
		seen[fm.Name] = true
		checkLocalized(v, f+".title", fm.Title, 100, true)
		checkLocalized(v, f+".submit", fm.Submit, 40, false)
		if fm.Permission == "" {
			v.add(f+".permission", "required")
		} else if !m.hasPermission(fm.Permission) {
			v.add(f+".permission", "unknown")
		}
		if len(fm.Fields) == 0 {
			v.add(f+".fields", "required")
		}
		checkSettingFields(v, f+".fields", fm.Fields, formFieldTypes, moduleMaxFormField)
	}
	persons := func(at string, fields []ModuleSettingField) {
		personFields(fields, func(pf ModuleSettingField) {
			if !m.People.Read {
				v.add(at, "needs_people_read")
			}
			if !m.hasPermission(pf.Permission) {
				v.add(at, "unknown_permission")
			}
		})
	}
	persons("settings.fields", m.Settings.Fields)
	for i, fm := range m.Forms {
		persons("forms."+strconv.Itoa(i)+".fields", fm.Fields)
	}
}

// pageGuards are a manifest's pages as name, guard and surfaces, sorted: when they change, menus change (as actions).
func pageGuards(m ModuleManifest) []string {
	out := make([]string, 0, len(m.Pages))
	for _, p := range m.Pages {
		out = append(out, "page:"+p.Name+"\x00"+p.Permission+"\x00"+strings.Join(p.Surfaces, ",")+"\x00"+p.BotCommand())
	}
	slices.Sort(out)
	return out
}

// FlexText is a value a module gives as a string, a number or a boolean; the surfaces show it as text.
type FlexText string

// UnmarshalJSON takes a string, a number, a boolean or null.
func (t *FlexText) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) == 0 || string(b) == "null" {
		*t = ""
		return nil
	}
	if b[0] == '"' {
		var s string
		if err := json.Unmarshal(b, &s); err != nil {
			return err
		}
		*t = FlexText(s)
		return nil
	}
	var n json.Number
	if err := json.Unmarshal(b, &n); err == nil {
		*t = FlexText(n.String())
		return nil
	}
	var v bool
	if err := json.Unmarshal(b, &v); err != nil {
		return fmt.Errorf("a text, a number or a boolean")
	}
	*t = FlexText(strconv.FormatBool(v))
	return nil
}

// PageButton is a button on a page, in a card or row, or under an action's answer. It does exactly one thing: opens a
// page, calls the module, opens a form, or follows a link.
type PageButton struct {
	Label string `json:"label"`
	// Style is default, primary, danger or subtle.
	Style string `json:"style,omitempty"`
	// Confirm, when set, is the question asked before the press goes on.
	Confirm string          `json:"confirm,omitempty"`
	Page    string          `json:"page,omitempty"`
	Call    string          `json:"call,omitempty"`
	Form    string          `json:"form,omitempty"`
	URL     string          `json:"url,omitempty"`
	Arg     string          `json:"arg,omitempty"`
	Values  json.RawMessage `json:"values,omitempty"`
}

// PageBadge is a short marked word on a card.
type PageBadge struct {
	Text FlexText `json:"text"`
	Tone string   `json:"tone,omitempty"`
}

// PageItem is one entry of a stats, fields, cards, timeline or tabs block.
type PageItem struct {
	Label    FlexText     `json:"label,omitempty"`
	Value    FlexText     `json:"value,omitempty"`
	Hint     string       `json:"hint,omitempty"`
	Tone     string       `json:"tone,omitempty"`
	Title    FlexText     `json:"title,omitempty"`
	Subtitle string       `json:"subtitle,omitempty"`
	Text     string       `json:"text,omitempty"`
	Badge    *PageBadge   `json:"badge,omitempty"`
	Meta     string       `json:"meta,omitempty"`
	At       string       `json:"at,omitempty"`
	Arg      *string      `json:"arg,omitempty"`
	Buttons  []PageButton `json:"buttons,omitempty"`
}

// PageColumn is a table's column.
type PageColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Align is left (default), right or center.
	Align string `json:"align,omitempty"`
}

// PageRow is a table's row: its cells by column key, and buttons for it.
type PageRow struct {
	Cells   map[string]FlexText `json:"cells"`
	Buttons []PageButton        `json:"buttons,omitempty"`
	Tone    string              `json:"tone,omitempty"`
}

// PagePoint is a chart's point.
type PagePoint struct {
	Label FlexText `json:"label"`
	Value float64  `json:"value"`
}

// PageBlock is one block of a page. Which fields it uses depends on Type (spec §5).
type PageBlock struct {
	Type    string          `json:"type"`
	Text    string          `json:"text,omitempty"`
	Title   string          `json:"title,omitempty"`
	Tone    string          `json:"tone,omitempty"`
	Items   []PageItem      `json:"items,omitempty"`
	Columns []PageColumn    `json:"columns,omitempty"`
	Rows    []PageRow       `json:"rows,omitempty"`
	Empty   string          `json:"empty,omitempty"`
	Label   string          `json:"label,omitempty"`
	Value   *float64        `json:"value,omitempty"`
	Max     *float64        `json:"max,omitempty"`
	Kind    string          `json:"kind,omitempty"`
	Points  []PagePoint     `json:"points,omitempty"`
	Unit    string          `json:"unit,omitempty"`
	Active  *string         `json:"active,omitempty"`
	Prev    *string         `json:"prev,omitempty"`
	Next    *string         `json:"next,omitempty"`
	Buttons []PageButton    `json:"buttons,omitempty"`
	Form    string          `json:"form,omitempty"`
	Arg     string          `json:"arg,omitempty"`
	Values  json.RawMessage `json:"values,omitempty"`
}

// ModulePageContent is a page as the module filled it, checked.
type ModulePageContent struct {
	Title  string      `json:"title,omitempty"`
	Blocks []PageBlock `json:"blocks"`
}

// ModulePageGoto opens a page (the same one with a new arg, or another) after a call or a form.
type ModulePageGoto struct {
	Page string `json:"page,omitempty"`
	Arg  string `json:"arg"`
}

// ModulePageReply is what a call or a form answered.
type ModulePageReply struct {
	OK     bool              `json:"ok"`
	Text   string            `json:"text,omitempty"`
	Errors map[string]string `json:"errors,omitempty"`
	Goto   *ModulePageGoto   `json:"goto,omitempty"`
	// Error is the core's reason when the module did not answer: limited, timeout or failed.
	Error string `json:"error,omitempty"`
}

var (
	pageBlockTypes = []string{"heading", "text", "notice", "stats", "fields", "table", "cards", "progress", "timeline",
		"chart", "tabs", "buttons", "pager", "form", "divider"}
	pageTones       = []string{"", "default", "muted", "info", "success", "warning", "danger"}
	pageButtonStyle = []string{"", "default", "primary", "danger", "subtle"}
	pageTimeRe      = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2})(T([01][0-9]|2[0-3]):[0-5][0-9])?$`)
)

// pageCheck checks what a module answered against its manifest and the catalog; the first problem is kept, as a
// path and a reason a model can act on.
type pageCheck struct {
	man ModuleManifest
	// noCall refuses call buttons: an action's answer has no page to call.
	noCall  bool
	problem string
}

func (c *pageCheck) bad(at, format string, a ...any) {
	if c.problem == "" {
		c.problem = at + ": " + fmt.Sprintf(format, a...)
	}
}

func (c *pageCheck) text(at, s string, max int, required bool) {
	if required && strings.TrimSpace(s) == "" {
		c.bad(at, "is required")
	}
	if utf8.RuneCountInString(s) > max {
		c.bad(at, "is longer than %d characters", max)
	}
}

func (c *pageCheck) tone(at, t string) {
	if !slices.Contains(pageTones, t) {
		c.bad(at, "tone is one of default, muted, info, success, warning, danger")
	}
}

func (c *pageCheck) arg(at, a string) {
	if len(a) > pageMaxArg {
		c.bad(at, "an arg is at most %d bytes", pageMaxArg)
	}
}

func (c *pageCheck) buttons(at string, bs []PageButton, max int) {
	if len(bs) > max {
		c.bad(at, "at most %d buttons", max)
	}
	for i, b := range bs {
		p := at + "." + strconv.Itoa(i)
		c.text(p+".label", b.Label, 40, true)
		c.text(p+".confirm", b.Confirm, 200, false)
		c.arg(p+".arg", b.Arg)
		if !slices.Contains(pageButtonStyle, b.Style) {
			c.bad(p+".style", "is one of default, primary, danger, subtle")
		}
		n := 0
		for _, s := range []string{b.Page, b.Call, b.Form, b.URL} {
			if s != "" {
				n++
			}
		}
		if n != 1 {
			c.bad(p, "a button has exactly one of page, call, form, url")
			continue
		}
		switch {
		case b.Page != "":
			if _, ok := c.man.Page(b.Page); !ok {
				c.bad(p+".page", "the manifest has no page %q", b.Page)
			}
		case b.Call != "":
			if c.noCall {
				c.bad(p+".call", "a call button needs a page: here use page, form or url")
			}
			if !modPageNameRe.MatchString(b.Call) {
				c.bad(p+".call", "a call's name is like a page's: a-z, 0-9, _, at most 24")
			}
		case b.Form != "":
			if _, ok := c.man.Form(b.Form); !ok {
				c.bad(p+".form", "the manifest has no form %q", b.Form)
			}
		case b.URL != "":
			if !strings.HasPrefix(b.URL, "https://") && (!strings.HasPrefix(b.URL, "/") || strings.HasPrefix(b.URL, "//")) || len(b.URL) > 2000 {
				c.bad(p+".url", "a link is https://… or a path of this site (/…)")
			}
		}
		if len(b.Values) > 0 && b.Form == "" {
			c.bad(p+".values", "values prefill a form: only with form")
		}
		if len(b.Values) > 0 {
			if fm, ok := c.man.Form(b.Form); ok {
				if _, err := (ModuleSettingsSchema{Fields: fm.Fields}).Prefill(b.Values); err != nil {
					c.bad(p+".values", "%v", err)
				}
			}
		}
	}
}

func (c *pageCheck) block(at string, b PageBlock) {
	if !slices.Contains(pageBlockTypes, b.Type) {
		c.bad(at+".type", "unknown block %q; blocks are %s", b.Type, strings.Join(pageBlockTypes, ", "))
		return
	}
	c.tone(at+".tone", b.Tone)
	switch b.Type {
	case "heading":
		c.text(at+".text", b.Text, pageMaxLine, true)
	case "text":
		c.text(at+".text", b.Text, pageMaxText, true)
	case "notice":
		c.text(at+".text", b.Text, pageMaxText, true)
		c.text(at+".title", b.Title, pageMaxLine, false)
	case "stats", "fields":
		max := 8
		if b.Type == "fields" {
			max = 30
		}
		if len(b.Items) == 0 || len(b.Items) > max {
			c.bad(at+".items", "1 to %d items", max)
		}
		for i, it := range b.Items {
			p := at + ".items." + strconv.Itoa(i)
			c.text(p+".label", string(it.Label), pageMaxLine, true)
			c.text(p+".value", string(it.Value), pageMaxLine, false)
			c.text(p+".hint", it.Hint, pageMaxLine, false)
			c.tone(p+".tone", it.Tone)
		}
	case "table":
		if len(b.Columns) == 0 || len(b.Columns) > 8 {
			c.bad(at+".columns", "1 to 8 columns")
		}
		keys := map[string]bool{}
		for i, col := range b.Columns {
			p := at + ".columns." + strconv.Itoa(i)
			if !moduleNameRe.MatchString(col.Key) || keys[col.Key] {
				c.bad(p+".key", "a unique key: a-z, 0-9, _")
			}
			keys[col.Key] = true
			c.text(p+".label", col.Label, 60, true)
			if !slices.Contains([]string{"", "left", "right", "center"}, col.Align) {
				c.bad(p+".align", "is left, right or center")
			}
		}
		if len(b.Rows) > 100 {
			c.bad(at+".rows", "at most 100 rows: page through the rest with a pager")
		}
		c.text(at+".empty", b.Empty, pageMaxLine, false)
		for i, r := range b.Rows {
			p := at + ".rows." + strconv.Itoa(i)
			for k, v := range r.Cells {
				if !keys[k] {
					c.bad(p+".cells."+k, "no column has this key")
				}
				c.text(p+".cells."+k, string(v), pageMaxLine, false)
			}
			c.tone(p+".tone", r.Tone)
			c.buttons(p+".buttons", r.Buttons, pageMaxRowButtons)
		}
	case "cards":
		if len(b.Items) == 0 || len(b.Items) > 50 {
			c.bad(at+".items", "1 to 50 cards")
		}
		for i, it := range b.Items {
			p := at + ".items." + strconv.Itoa(i)
			c.text(p+".title", string(it.Title), pageMaxLine, true)
			c.text(p+".subtitle", it.Subtitle, pageMaxLine, false)
			c.text(p+".text", it.Text, pageMaxText, false)
			c.text(p+".meta", it.Meta, pageMaxLine, false)
			if it.Badge != nil {
				c.text(p+".badge.text", string(it.Badge.Text), 40, true)
				c.tone(p+".badge.tone", it.Badge.Tone)
			}
			c.buttons(p+".buttons", it.Buttons, pageMaxRowButtons)
		}
	case "progress":
		c.text(at+".label", b.Label, pageMaxLine, true)
		c.text(at+".text", b.Text, pageMaxLine, false)
		if b.Value == nil || b.Max == nil || *b.Max <= 0 || *b.Value < 0 {
			c.bad(at, "progress needs value ≥ 0 and max > 0")
		}
	case "timeline":
		if len(b.Items) == 0 || len(b.Items) > 50 {
			c.bad(at+".items", "1 to 50 entries")
		}
		for i, it := range b.Items {
			p := at + ".items." + strconv.Itoa(i)
			if m := pageTimeRe.FindStringSubmatch(it.At); m == nil || !validDate(m[1]) {
				c.bad(p+".at", "is YYYY-MM-DD or YYYY-MM-DDTHH:MM")
			}
			c.text(p+".title", string(it.Title), pageMaxLine, true)
			c.text(p+".text", it.Text, pageMaxText, false)
			c.tone(p+".tone", it.Tone)
		}
	case "chart":
		if b.Kind != "bar" && b.Kind != "line" {
			c.bad(at+".kind", "is bar or line")
		}
		if len(b.Points) == 0 || len(b.Points) > 60 {
			c.bad(at+".points", "1 to 60 points")
		}
		c.text(at+".title", b.Title, pageMaxLine, false)
		c.text(at+".unit", b.Unit, 20, false)
		for i, pt := range b.Points {
			c.text(at+".points."+strconv.Itoa(i)+".label", string(pt.Label), 40, true)
		}
	case "tabs":
		if len(b.Items) < 2 || len(b.Items) > 8 {
			c.bad(at+".items", "2 to 8 tabs")
		}
		for i, it := range b.Items {
			p := at + ".items." + strconv.Itoa(i)
			c.text(p+".label", string(it.Label), 40, true)
			if it.Arg == nil {
				c.bad(p+".arg", "is required (the page's arg when the tab is open)")
			} else {
				c.arg(p+".arg", *it.Arg)
			}
		}
		if b.Active != nil {
			c.arg(at+".active", *b.Active)
		}
	case "buttons":
		if len(b.Buttons) == 0 {
			c.bad(at+".buttons", "is required")
		}
		c.buttons(at+".buttons", b.Buttons, pageMaxButtons)
	case "pager":
		c.text(at+".text", b.Text, 60, false)
		if b.Prev == nil && b.Next == nil {
			c.bad(at, "a pager needs prev or next (the args of those pages)")
		}
		for _, a := range []*string{b.Prev, b.Next} {
			if a != nil {
				c.arg(at, *a)
			}
		}
	case "form":
		fm, ok := c.man.Form(b.Form)
		if !ok {
			c.bad(at+".form", "the manifest has no form %q", b.Form)
			break
		}
		c.arg(at+".arg", b.Arg)
		if len(b.Values) > 0 {
			if _, err := (ModuleSettingsSchema{Fields: fm.Fields}).Prefill(b.Values); err != nil {
				c.bad(at+".values", "%v", err)
			}
		}
	}
}

// parsePageContent reads what a module answered to view:<page>: {title?, blocks} or a bare array of blocks.
func parsePageContent(raw json.RawMessage, man ModuleManifest) (ModulePageContent, error) {
	if len(raw) > pageMaxBytes {
		return ModulePageContent{}, fmt.Errorf("a page is at most %d KB", pageMaxBytes>>10)
	}
	var out ModulePageContent
	trim := bytes.TrimSpace(raw)
	if len(trim) > 0 && trim[0] == '[' {
		trim = append(append([]byte(`{"blocks":`), trim...), '}')
	}
	dec := json.NewDecoder(bytes.NewReader(trim))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		return ModulePageContent{}, fmt.Errorf("a page answers {title?, blocks: [...]} (or the array of blocks): %w", err)
	}
	c := pageCheck{man: man}
	c.text("title", out.Title, 100, false)
	if len(out.Blocks) > pageMaxBlocks {
		c.bad("blocks", "at most %d blocks", pageMaxBlocks)
	}
	for i, b := range out.Blocks {
		c.block("blocks."+strconv.Itoa(i), b)
	}
	if c.problem != "" {
		return ModulePageContent{}, fmt.Errorf("the page is refused: %s", c.problem)
	}
	if out.Blocks == nil {
		out.Blocks = []PageBlock{}
	}
	return out, nil
}

// parsePageReply reads what a module answered to a call or a form: {ok?, text?, errors?, goto?} or a bare string.
func parsePageReply(raw json.RawMessage, man ModuleManifest, fields []ModuleSettingField) (ModulePageReply, error) {
	trim := bytes.TrimSpace(raw)
	if len(trim) == 0 || string(trim) == "null" {
		return ModulePageReply{OK: true}, nil
	}
	var s string
	if json.Unmarshal(trim, &s) == nil {
		return ModulePageReply{OK: true, Text: clip(s, moduleActionMaxText)}, nil
	}
	var in struct {
		OK     *bool             `json:"ok"`
		Text   string            `json:"text"`
		Errors map[string]string `json:"errors"`
		Goto   *ModulePageGoto   `json:"goto"`
	}
	dec := json.NewDecoder(bytes.NewReader(trim))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return ModulePageReply{}, fmt.Errorf("a call or a form answers {ok?, text?, errors?, goto?}: %w", err)
	}
	out := ModulePageReply{OK: in.OK == nil || *in.OK, Text: clip(in.Text, moduleActionMaxText)}
	if len(in.Errors) > 0 {
		out.OK = false
		out.Errors = map[string]string{}
		for k, msg := range in.Errors {
			if !slices.ContainsFunc(fields, func(f ModuleSettingField) bool { return f.Key == k }) && k != "" {
				return ModulePageReply{}, fmt.Errorf("errors.%s: the form has no such field", k)
			}
			out.Errors[k] = clip(msg, pageMaxLine)
		}
	}
	if in.Goto != nil {
		if in.Goto.Page != "" {
			if _, ok := man.Page(in.Goto.Page); !ok {
				return ModulePageReply{}, fmt.Errorf("goto.page: the manifest has no page %q", in.Goto.Page)
			}
		}
		if len(in.Goto.Arg) > pageMaxArg {
			return ModulePageReply{}, fmt.Errorf("goto.arg: at most %d bytes", pageMaxArg)
		}
		out.Goto = in.Goto
	}
	return out, nil
}

// Prefill checks values a button or a form block gives a form: known keys whose values pass their checks (required
// fields may be missing). It returns them compacted.
func (s ModuleSettingsSchema) Prefill(raw json.RawMessage) (json.RawMessage, error) {
	in := map[string]json.RawMessage{}
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, fmt.Errorf("values are an object of the form's fields")
	}
	out := map[string]json.RawMessage{}
	for k, v := range in {
		i := slices.IndexFunc(s.Fields, func(f ModuleSettingField) bool { return f.Key == k })
		if i < 0 {
			return nil, fmt.Errorf("the form has no field %q", k)
		}
		if string(v) == "null" {
			continue
		}
		norm, reason := s.Fields[i].value(v)
		if reason != "" {
			return nil, fmt.Errorf("%s: %s", k, reason)
		}
		out[k] = norm
	}
	return json.Marshal(out)
}

// pageEvent splits a page or form event type: kind is view:, call: or form:, name the page or form.
func pageEvent(t string) (kind, name string, ok bool) {
	for _, k := range []string{ModuleEventView, ModuleEventCall, ModuleEventForm} {
		if n, found := strings.CutPrefix(t, k); found {
			return k, n, true
		}
	}
	return "", "", false
}

// parsePageAnswer checks what a module answered to a page or form event (for module_test).
func parsePageAnswer(kind, name string, raw json.RawMessage, man ModuleManifest) (json.RawMessage, error) {
	switch kind {
	case ModuleEventView:
		if _, ok := man.Page(name); !ok {
			return nil, fmt.Errorf("the manifest has no page %q", name)
		}
		c, err := parsePageContent(raw, man)
		if err != nil {
			return nil, err
		}
		return json.Marshal(c)
	case ModuleEventCall:
		if _, ok := man.Page(name); !ok {
			return nil, fmt.Errorf("the manifest has no page %q", name)
		}
		r, err := parsePageReply(raw, man, nil)
		if err != nil {
			return nil, err
		}
		return json.Marshal(r)
	default:
		fm, ok := man.Form(name)
		if !ok {
			return nil, fmt.Errorf("the manifest has no form %q", name)
		}
		r, err := parsePageReply(raw, man, fm.Fields)
		if err != nil {
			return nil, err
		}
		return json.Marshal(r)
	}
}
