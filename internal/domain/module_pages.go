package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/domain/pageicons"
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

// Record surfaces: a page drawn as a section of a record's card in the admin panel (staff only). The event carries
// the record ({"kind", "id"}) and nothing else of it: the module reads what its manifest allows (stock.premise,
// property.records, fields.get), never people's details from the card.
const (
	PageSurfacePremise = "premise"
	PageSurfaceOwner   = "owner"
	PageSurfacePerson  = "person"
)

// PageSurfaceOverview is a page drawn as a card on the panel's Overview (staff only), with no record.
const PageSurfaceOverview = "overview"

// RecordSurfaces are the cards a module page can add a section to.
var RecordSurfaces = []string{PageSurfacePremise, PageSurfaceOwner, PageSurfacePerson}

// IsRecordSurface says whether a surface is a record's card.
func IsRecordSurface(s string) bool { return slices.Contains(RecordSurfaces, s) }

// staffSurface says whether a surface is in the admin panel, for people with a role only.
func staffSurface(s string) bool {
	return s == PageSurfaceAdmin || s == PageSurfaceOverview || IsRecordSurface(s)
}

type pageRecordKey struct{}

// WithPageRecord tells a page event on a record surface which record's card it is drawn on.
func WithPageRecord(ctx context.Context, id int64) context.Context {
	return context.WithValue(ctx, pageRecordKey{}, id)
}

func pageRecord(ctx context.Context) int64 {
	id, _ := ctx.Value(pageRecordKey{}).(int64)
	return id
}

// Admin menu groups a module page may join (no new groups).
var pageAdminGroups = []string{"residents", "buildings", "communication", "affairs"}

// ValidPageIcon says whether a page, a menu item or a block may name the icon: any outline icon of Tabler Icons by its
// name (gavel, file-text, bulb, …), or one of the short names of the first catalog (vote, file, chart, …).
func ValidPageIcon(name string) bool { return pageicons.Name(name) != "" }

// Limits of pages, forms and what a module answers.
const (
	moduleMaxPages     = 10
	moduleMaxForms     = 20
	moduleMaxFormField = 30
	pageMaxBlocks      = 60
	pageMaxNodes       = 400
	pageMaxDepth       = 6
	pageMaxRows        = 200
	pageMaxBytes       = 256 << 10
	pageMaxDocument    = 100000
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
	SettingHouse, SettingEntrance, SettingDate, SettingColor, SettingPeriod, SettingList, SettingDatetime, SettingPerson,
	SettingFiles}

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
	// Parent makes the page a sub-page of another of the module's pages: menus show it under the parent, and its
	// crumbs start there.
	Parent string `json:"parent,omitempty"`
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
var ReservedBotCommands = []string{"start", "cabinet", "rules", "penalties", "polls", "privacy", "projects", "car", "pet", "request",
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
		if p.Icon != "" && !ValidPageIcon(p.Icon) {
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
			if (s != PageSurfaceCabinet && s != PageSurfaceBot && !staffSurface(s)) || slices.Index(p.Surfaces, s) != j {
				v.add(f+".surfaces", "invalid")
			}
		}
		if p.Parent != "" {
			if p.Parent == p.Name {
				v.add(f+".parent", "invalid")
			} else if pp, ok := m.Page(p.Parent); !ok {
				v.add(f+".parent", "unknown")
			} else if pp.Parent != "" {
				v.add(f+".parent", "nested") // one level of sub-pages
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

// PageLink opens one of the module's pages with an arg, or a link (https://… or a path of this site).
type PageLink struct {
	Page string `json:"page,omitempty"`
	Arg  string `json:"arg,omitempty"`
	URL  string `json:"url,omitempty"`
}

// PageImage is a picture of the community's data space by its asset id; the core checks the module may read it and
// fills Src with an address the viewer can load. Text is an avatar's letters when there is no picture.
type PageImage struct {
	Asset int64 `json:"asset,omitempty"`
	// File is a photo among the module's own files (#499), instead of an asset.
	File int64  `json:"file,omitempty"`
	Src  string `json:"src,omitempty"`
	Text string `json:"text,omitempty"`
}

// PageCrumb is one step of a page's crumbs: a label, and the page it opens (none for the page itself).
type PageCrumb struct {
	Label string  `json:"label"`
	Page  string  `json:"page,omitempty"`
	Arg   *string `json:"arg,omitempty"`
}

// PageSelect lets people tick a table's rows; its buttons run with the ticked rows' ids (comma-separated) as arg.
type PageSelect struct {
	Actions []PageButton `json:"actions"`
}

// PageItem is one entry of a stats, fields, cards, timeline, list, gallery or tabs block.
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
	// Open opens a page or a link when the entry is pressed (list).
	Open *PageLink `json:"open,omitempty"`
	Icon string    `json:"icon,omitempty"`
	// Avatar is a list entry's picture or letters; Image is a gallery's picture.
	Avatar *PageImage `json:"avatar,omitempty"`
	Image  *PageImage `json:"image,omitempty"`
	// File is a file of the module, an entry of a files block (#499); FileInfo is filled by the core: its name, kind,
	// size and a link for the viewer (none when it is not the module's file any more).
	File     int64    `json:"file,omitempty"`
	FileInfo *FileRef `json:"fileInfo,omitempty"`
	// Count is a tab's number; Children the tab's own blocks (tabs switched without asking the module).
	Count    *int        `json:"count,omitempty"`
	Children []PageBlock `json:"children,omitempty"`
}

// PageColumn is a table's column.
type PageColumn struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	// Align is left (default), right or center.
	Align string `json:"align,omitempty"`
	// Width is xs, sm, md, lg or xl (none: shares what is left).
	Width string `json:"width,omitempty"`
	// Main is the column a row is titled by on a phone (default the first).
	Main bool `json:"main,omitempty"`
	// Hide "phone" leaves the column out on a phone.
	Hide string `json:"hide,omitempty"`
}

// PageCell is a table's cell: a text, or {text, sub?, tone?, badge?, icon?, weight?, avatar?}.
type PageCell struct {
	Text   FlexText   `json:"text"`
	Sub    string     `json:"sub,omitempty"`
	Tone   string     `json:"tone,omitempty"`
	Badge  bool       `json:"badge,omitempty"`
	Icon   string     `json:"icon,omitempty"`
	Weight string     `json:"weight,omitempty"`
	Avatar *PageImage `json:"avatar,omitempty"`
}

// UnmarshalJSON takes a text, a number, a boolean or the object.
func (c *PageCell) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '{' {
		type cell PageCell
		var v cell
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&v); err != nil {
			return err
		}
		*c = PageCell(v)
		return nil
	}
	*c = PageCell{}
	return c.Text.UnmarshalJSON(b)
}

// MarshalJSON writes a plain cell as its text.
func (c PageCell) MarshalJSON() ([]byte, error) {
	if c.Sub == "" && c.Tone == "" && !c.Badge && c.Icon == "" && c.Weight == "" && c.Avatar == nil {
		return json.Marshal(string(c.Text))
	}
	type cell PageCell
	return json.Marshal(cell(c))
}

// PageRow is a table's row: its cells by column key, and buttons for it.
type PageRow struct {
	// ID is what a ticked row gives a select button.
	ID      string              `json:"id,omitempty"`
	Cells   map[string]PageCell `json:"cells"`
	Buttons []PageButton        `json:"buttons,omitempty"`
	Tone    string              `json:"tone,omitempty"`
	// Open opens a page or a link when the row is pressed.
	Open *PageLink `json:"open,omitempty"`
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

	// Containers (section, card, grid, row, split; tabs through its items) hold other blocks.
	Children []PageBlock `json:"children,omitempty"`
	// Aside is a split's side column.
	Aside       []PageBlock  `json:"aside,omitempty"`
	Description string       `json:"description,omitempty"`
	Subtitle    string       `json:"subtitle,omitempty"`
	Badge       *PageBadge   `json:"badge,omitempty"`
	Icon        string       `json:"icon,omitempty"`
	Actions     []PageButton `json:"actions,omitempty"`
	Open        *PageLink    `json:"open,omitempty"`
	Collapsible bool         `json:"collapsible,omitempty"`
	Collapsed   bool         `json:"collapsed,omitempty"`
	// Tokens: the only styling a module has.
	Variant string `json:"variant,omitempty"`
	Cols    int    `json:"cols,omitempty"`
	Gap     string `json:"gap,omitempty"`
	Size    string `json:"size,omitempty"`
	Weight  string `json:"weight,omitempty"`
	Align   string `json:"align,omitempty"`
	Level   int    `json:"level,omitempty"`
	// Table: a search field over its rows, ticking rows, and how it looks on a phone (cards or scroll).
	Search FlexText    `json:"search,omitempty"`
	Select *PageSelect `json:"select,omitempty"`
	Phone  string      `json:"phone,omitempty"`
	// Image: a picture of the data space, its caption and fit (cover or contain).
	Image   *PageImage `json:"image,omitempty"`
	Caption string     `json:"caption,omitempty"`
	Fit     string     `json:"fit,omitempty"`
}

// ModulePageContent is a page as the module filled it, checked.
type ModulePageContent struct {
	Title    string       `json:"title,omitempty"`
	Subtitle string       `json:"subtitle,omitempty"`
	Badge    *PageBadge   `json:"badge,omitempty"`
	Crumbs   []PageCrumb  `json:"crumbs,omitempty"`
	Actions  []PageButton `json:"actions,omitempty"`
	Menu     []PageButton `json:"menu,omitempty"`
	Blocks   []PageBlock  `json:"blocks"`
	// Icons are the drawings of the icons the page names (filled by the core).
	Icons map[string]json.RawMessage `json:"icons,omitempty"`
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
		"chart", "tabs", "buttons", "pager", "form", "divider",
		"section", "card", "grid", "row", "split", "list", "badge", "image", "gallery", "document", "empty", "files"}
	pageSizes = []string{"", "xs", "sm", "md", "lg", "xl"}
	// pageTokenTypes say which blocks take each style token.
	pageTokenTypes = map[string][]string{
		"size":   {"text", "badge", "image", "stats"},
		"gap":    {"section", "card", "grid", "row", "split", "list", "gallery"},
		"weight": {"text"},
		"align":  {"text", "heading", "row", "empty"},
	}
	pageAligns      = []string{"", "left", "center", "right"}
	pageWeights     = []string{"", "normal", "bold"}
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
	// nodes counts the blocks met; icons and images collect what the page names.
	nodes  int
	icons  map[string]bool
	images []*PageImage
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
			if !validPageURL(b.URL) {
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

func (c *pageCheck) oneOf(at, v string, allowed []string, what string) {
	if !slices.Contains(allowed, v) {
		c.bad(at, "is one of %s", what)
	}
}

func (c *pageCheck) icon(at, name string) {
	if name == "" {
		return
	}
	if pageicons.Name(name) == "" {
		c.bad(at, "unknown icon %q: use a Tabler Icons outline name (gavel, file-text, bulb, …)", name)
		return
	}
	if c.icons != nil {
		c.icons[name] = true // keyed as the page writes it, an alias included
	}
}

func (c *pageCheck) link(at string, l *PageLink) {
	if l == nil {
		return
	}
	switch {
	case (l.Page == "") == (l.URL == ""):
		c.bad(at, "opens exactly one of page or url")
	case l.Page != "":
		if _, ok := c.man.Page(l.Page); !ok {
			c.bad(at+".page", "the manifest has no page %q", l.Page)
		}
		c.arg(at+".arg", l.Arg)
	default:
		if !validPageURL(l.URL) {
			c.bad(at+".url", "a link is https://… or a path of this site (/…)")
		}
	}
}

func validPageURL(u string) bool {
	return (strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "/") && !strings.HasPrefix(u, "//")) && len(u) <= 2000
}

func (c *pageCheck) image(at string, img *PageImage, required bool) {
	if img == nil {
		if required {
			c.bad(at, "is required: {asset: <id of a picture in the data space>} or {file: <id of a photo of the module>}")
		}
		return
	}
	if img.Src != "" {
		c.bad(at+".src", "is filled by the core: give asset or file")
	}
	if img.File < 0 || img.File > 0 && img.Asset != 0 {
		c.bad(at+".file", "is the id of a photo among the module's files, instead of asset")
	}
	if img.Asset < 0 || img.Asset == 0 && img.File == 0 && required {
		c.bad(at+".asset", "is the id of a picture in the data space")
	}
	c.text(at+".text", img.Text, 3, false)
	if img.Asset > 0 || img.File > 0 {
		c.images = append(c.images, img)
	}
}

func (c *pageCheck) badge(at string, b *PageBadge) {
	if b != nil {
		c.text(at+".text", string(b.Text), 40, true)
		c.tone(at+".tone", b.Tone)
	}
}

// children checks a container's blocks one level deeper.
func (c *pageCheck) children(at string, bs []PageBlock, depth int, required bool) {
	if required && len(bs) == 0 {
		c.bad(at, "a container needs blocks")
	}
	for i := range bs {
		c.block(at+"."+strconv.Itoa(i), &bs[i], depth+1)
	}
}

func (c *pageCheck) block(at string, b *PageBlock, depth int) {
	c.nodes++
	if c.nodes == pageMaxNodes+1 {
		c.bad(at, "a page has at most %d blocks in all", pageMaxNodes)
	}
	if depth > pageMaxDepth {
		c.bad(at, "blocks nest at most %d deep", pageMaxDepth)
		return
	}
	if !slices.Contains(pageBlockTypes, b.Type) {
		c.bad(at+".type", "unknown block %q; blocks are %s", b.Type, strings.Join(pageBlockTypes, ", "))
		return
	}
	c.tone(at+".tone", b.Tone)
	c.oneOf(at+".size", b.Size, pageSizes, "xs, sm, md, lg, xl")
	c.oneOf(at+".gap", b.Gap, pageSizes, "xs, sm, md, lg, xl")
	c.oneOf(at+".align", b.Align, pageAligns, "left, center, right")
	c.oneOf(at+".weight", b.Weight, pageWeights, "normal, bold")
	c.icon(at+".icon", b.Icon)
	c.badge(at+".badge", b.Badge)
	c.link(at+".open", b.Open)
	switch b.Type {
	case "section", "card", "grid", "row", "split":
	default:
		if len(b.Children) > 0 || len(b.Aside) > 0 {
			c.bad(at+".children", "only section, card, grid, row and split hold blocks")
		}
	}
	switch b.Type {
	case "heading":
		c.text(at+".text", b.Text, pageMaxLine, true)
		if b.Level < 0 || b.Level > 3 {
			c.bad(at+".level", "is 1, 2 or 3")
		}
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
		if b.Cols < 0 || b.Cols > 4 {
			c.bad(at+".cols", "is 1 to 4")
		}
		for i, it := range b.Items {
			p := at + ".items." + strconv.Itoa(i)
			c.text(p+".label", string(it.Label), pageMaxLine, true)
			c.text(p+".value", string(it.Value), pageMaxLine, false)
			c.text(p+".hint", it.Hint, pageMaxLine, false)
			c.tone(p+".tone", it.Tone)
			c.badge(p+".badge", it.Badge)
			c.icon(p+".icon", it.Icon)
		}
	case "table":
		c.table(at, b)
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
			c.badge(p+".badge", it.Badge)
			c.buttons(p+".buttons", it.Buttons, pageMaxRowButtons)
		}
	case "list":
		if len(b.Items) == 0 || len(b.Items) > 100 {
			c.bad(at+".items", "1 to 100 entries")
		}
		for i := range b.Items {
			it := &b.Items[i]
			p := at + ".items." + strconv.Itoa(i)
			c.text(p+".title", string(it.Title), pageMaxLine, true)
			c.text(p+".subtitle", it.Subtitle, pageMaxLine, false)
			c.text(p+".meta", it.Meta, pageMaxLine, false)
			c.badge(p+".badge", it.Badge)
			c.icon(p+".icon", it.Icon)
			c.image(p+".avatar", it.Avatar, false)
			c.link(p+".open", it.Open)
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
		local := slices.ContainsFunc(b.Items, func(it PageItem) bool { return it.Children != nil })
		for i := range b.Items {
			it := &b.Items[i]
			p := at + ".items." + strconv.Itoa(i)
			c.text(p+".label", string(it.Label), 40, true)
			c.icon(p+".icon", it.Icon)
			if it.Count != nil && *it.Count < 0 {
				c.bad(p+".count", "is 0 or more")
			}
			switch {
			case local && it.Arg != nil:
				c.bad(p, "a tab has either children (its own blocks) or arg (the page asks the module), and all tabs alike")
			case local:
				c.children(p+".children", it.Children, depth, false)
			case it.Arg == nil:
				c.bad(p+".arg", "is required (the page's arg when the tab is open), or give every tab children")
			default:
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
	case "section":
		c.text(at+".title", b.Title, pageMaxLine, false)
		c.text(at+".description", b.Description, pageMaxText, false)
		c.oneOf(at+".variant", b.Variant, []string{"", "card", "plain", "subtle"}, "card, plain, subtle")
		if b.Collapsible && b.Title == "" {
			c.bad(at+".title", "a section that folds needs a title")
		}
		c.buttons(at+".actions", b.Actions, 4)
		c.children(at+".children", b.Children, depth, true)
	case "card":
		c.text(at+".title", b.Title, pageMaxLine, true)
		c.text(at+".subtitle", b.Subtitle, pageMaxLine, false)
		c.image(at+".image", b.Image, false)
		c.buttons(at+".actions", b.Actions, 4)
		c.children(at+".children", b.Children, depth, false)
	case "grid":
		if b.Cols < 0 || b.Cols > 4 {
			c.bad(at+".cols", "is 1 to 4 (a phone shows one)")
		}
		c.children(at+".children", b.Children, depth, true)
	case "row":
		c.children(at+".children", b.Children, depth, true)
	case "split":
		c.children(at+".children", b.Children, depth, true)
		c.children(at+".aside", b.Aside, depth, true)
	case "badge":
		c.text(at+".text", b.Text, 40, true)
	case "image":
		c.image(at+".image", b.Image, true)
		c.text(at+".caption", b.Caption, pageMaxLine, false)
		c.oneOf(at+".fit", b.Fit, []string{"", "cover", "contain"}, "cover, contain")
	case "gallery":
		if len(b.Items) == 0 || len(b.Items) > 30 {
			c.bad(at+".items", "1 to 30 pictures")
		}
		for i := range b.Items {
			p := at + ".items." + strconv.Itoa(i)
			c.image(p+".image", b.Items[i].Image, true)
			c.text(p+".text", b.Items[i].Text, pageMaxLine, false)
		}
	case "document":
		c.text(at+".title", b.Title, pageMaxLine, false)
		c.text(at+".text", b.Text, pageMaxDocument, true)
	case "files":
		c.text(at+".title", b.Title, pageMaxLine, false)
		if len(b.Items) == 0 || len(b.Items) > 30 {
			c.bad(at+".items", "1 to 30 files: {file: <id of a file of the module>, text?}")
		}
		for i := range b.Items {
			p := at + ".items." + strconv.Itoa(i)
			if b.Items[i].File <= 0 {
				c.bad(p+".file", "is the id of a file of the module (a files field's value)")
			}
			if b.Items[i].FileInfo != nil {
				c.bad(p+".fileInfo", "is filled by the core: give file")
			}
			c.text(p+".text", b.Items[i].Text, pageMaxLine, false)
		}
	case "empty":
		c.text(at+".text", b.Text, pageMaxLine, true)
		c.text(at+".title", b.Title, pageMaxLine, false)
		c.buttons(at+".buttons", b.Buttons, 3)
	}
	for token, set := range map[string]bool{"size": b.Size != "", "gap": b.Gap != "", "weight": b.Weight != "",
		"align": b.Align != ""} {
		if set && !slices.Contains(pageTokenTypes[token], b.Type) {
			c.bad(at+"."+token, "%s takes no %s (only %s)", b.Type, token, strings.Join(pageTokenTypes[token], ", "))
		}
	}
}

func (c *pageCheck) table(at string, b *PageBlock) {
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
		c.oneOf(p+".align", col.Align, pageAligns, "left, right, center")
		c.oneOf(p+".width", col.Width, pageSizes, "xs, sm, md, lg, xl")
		c.oneOf(p+".hide", col.Hide, []string{"", "phone"}, "phone")
	}
	if len(b.Rows) > pageMaxRows {
		c.bad(at+".rows", "at most %d rows: page through the rest with a pager", pageMaxRows)
	}
	c.text(at+".empty", b.Empty, pageMaxLine, false)
	c.oneOf(at+".phone", b.Phone, []string{"", "cards", "scroll"}, "cards, scroll")
	c.text(at+".search", string(b.Search), 60, false)
	if b.Select != nil {
		if len(b.Select.Actions) == 0 {
			c.bad(at+".select.actions", "is required: the buttons for the ticked rows")
		}
		c.buttons(at+".select.actions", b.Select.Actions, 4)
		for i, a := range b.Select.Actions {
			if a.Call == "" {
				c.bad(at+".select.actions."+strconv.Itoa(i), "a select button is a call (it gets the ticked rows' ids)")
			}
			if a.Arg != "" {
				c.bad(at+".select.actions."+strconv.Itoa(i)+".arg", "the ticked rows' ids are its arg")
			}
		}
	}
	ids := map[string]bool{}
	for i := range b.Rows {
		r := &b.Rows[i]
		p := at + ".rows." + strconv.Itoa(i)
		for k := range r.Cells {
			cell := r.Cells[k]
			if !keys[k] {
				c.bad(p+".cells."+k, "no column has this key")
			}
			cp := p + ".cells." + k
			c.text(cp, string(cell.Text), pageMaxLine, false)
			c.text(cp+".sub", cell.Sub, pageMaxLine, false)
			c.tone(cp+".tone", cell.Tone)
			c.icon(cp+".icon", cell.Icon)
			c.oneOf(cp+".weight", cell.Weight, pageWeights, "normal, bold")
			if cell.Avatar != nil {
				c.image(cp+".avatar", cell.Avatar, false)
				r.Cells[k] = cell
			}
		}
		c.tone(p+".tone", r.Tone)
		c.link(p+".open", r.Open)
		c.buttons(p+".buttons", r.Buttons, pageMaxRowButtons)
		if b.Select != nil {
			if r.ID == "" || strings.Contains(r.ID, ",") || len(r.ID) > 40 {
				c.bad(p+".id", "a row of a table with select needs an id (at most 40 bytes, no commas)")
			} else if ids[r.ID] {
				c.bad(p+".id", "is used by another row")
			}
			ids[r.ID] = true
		}
	}
}

// pageContentIn is what a module may answer to view:<page> (no icons: the core adds those).
type pageContentIn struct {
	Title    string       `json:"title"`
	Subtitle string       `json:"subtitle"`
	Badge    *PageBadge   `json:"badge"`
	Crumbs   []PageCrumb  `json:"crumbs"`
	Actions  []PageButton `json:"actions"`
	Menu     []PageButton `json:"menu"`
	Blocks   []PageBlock  `json:"blocks"`
}

// parsePageContent reads what a module answered to view:<page>: {title?, subtitle?, badge?, crumbs?, actions?, menu?,
// blocks} or a bare array of blocks. It adds the drawings of the icons the page names; pictures keep their asset ids
// (OpenPage turns them into addresses).
func parsePageContent(raw json.RawMessage, man ModuleManifest) (ModulePageContent, error) {
	c, err := checkPageContent(raw, man)
	return c.content, err
}

// checkedPage is a page that passed the checks, with the pictures it names (pointers into content).
type checkedPage struct {
	content ModulePageContent
	images  []*PageImage
}

func checkPageContent(raw json.RawMessage, man ModuleManifest) (checkedPage, error) {
	if len(raw) > pageMaxBytes {
		return checkedPage{}, fmt.Errorf("a page is at most %d KB", pageMaxBytes>>10)
	}
	var in pageContentIn
	trim := bytes.TrimSpace(raw)
	if len(trim) > 0 && trim[0] == '[' {
		trim = append(append([]byte(`{"blocks":`), trim...), '}')
	}
	dec := json.NewDecoder(bytes.NewReader(trim))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return checkedPage{}, fmt.Errorf("a page answers {title?, subtitle?, badge?, crumbs?, actions?, menu?, blocks: [...]} (or the array of blocks): %w", err)
	}
	c := pageCheck{man: man, icons: map[string]bool{}}
	c.text("title", in.Title, 100, false)
	c.text("subtitle", in.Subtitle, pageMaxLine, false)
	c.badge("badge", in.Badge)
	if len(in.Crumbs) > 6 {
		c.bad("crumbs", "at most 6 crumbs")
	}
	for i, cr := range in.Crumbs {
		p := "crumbs." + strconv.Itoa(i)
		c.text(p+".label", cr.Label, 60, true)
		if cr.Page != "" {
			if _, ok := man.Page(cr.Page); !ok {
				c.bad(p+".page", "the manifest has no page %q", cr.Page)
			}
		}
		if cr.Arg != nil {
			if cr.Page == "" {
				c.bad(p+".arg", "an arg goes with a page")
			}
			c.arg(p+".arg", *cr.Arg)
		}
	}
	c.buttons("actions", in.Actions, 4)
	c.buttons("menu", in.Menu, 10)
	if len(in.Blocks) > pageMaxBlocks {
		c.bad("blocks", "at most %d blocks at the top: group them in sections", pageMaxBlocks)
	}
	for i := range in.Blocks {
		c.block("blocks."+strconv.Itoa(i), &in.Blocks[i], 1)
	}
	if c.problem != "" {
		return checkedPage{}, fmt.Errorf("the page is refused: %s", c.problem)
	}
	out := ModulePageContent{Title: in.Title, Subtitle: in.Subtitle, Badge: in.Badge, Crumbs: in.Crumbs,
		Actions: in.Actions, Menu: in.Menu, Blocks: in.Blocks}
	if out.Blocks == nil {
		out.Blocks = []PageBlock{}
	}
	if len(c.icons) > 0 {
		out.Icons = map[string]json.RawMessage{}
		for n := range c.icons {
			out.Icons[n] = pageicons.Nodes(n)
		}
	}
	return checkedPage{content: out, images: c.images}, nil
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
