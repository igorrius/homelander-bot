package domain

import (
	"slices"
	"strconv"
	"strings"
)

// ModulePermissions are what a manifest lets a module do, in the words an
// admin reviews: an update lists those its old version did not have.
type ModulePermissions struct {
	Events    []string `json:"events"`
	Own       []string `json:"own"`
	Read      []string `json:"read"`
	Publishes []string `json:"publishes"`
	Webhooks  []string `json:"webhooks"`
	HTTP      []string `json:"http"`
	Settings  []string `json:"settings"`
	// Actions are the resident actions it offers, "name (permission: key)" (#236).
	Actions []string `json:"actions"`
	// RolePermissions are the module's own permissions roles may hold, "key" or "key (risk)" (spec §9).
	RolePermissions []string `json:"rolePermissions"`
	// Messages is "send" when the module may post to chats, "private" when it may write to people privately
	// (a premise's residents, whoever pressed its button), "delete" when
	// it may delete messages in groups, "tag" when it may tag members and
	// "admit" when it may let people into groups (members.admit), "remove" when it may take them out (members.remove), "vehicles_read" when it may look plates up and
	// hear the register's events, "vehicles_call" when it may call a car's owners and "stock_read" when it may read
	// the housing stock and learn the premises of who presses its buttons, "people_read" when it may read the names of
	// who holds its permissions.
	Messages []string `json:"messages"`
	// Fields are the custom fields it reads and writes, "code (read)" or "code (write)" (#382).
	Fields []string `json:"fields"`
	// Requests are the ids of the request categories it may open and move requests in, as text.
	Requests []string `json:"requests"`
	// Methods are what other modules may ask it to do, Calls the methods of others it calls ("code.method").
	Methods []string `json:"methods"`
	Calls   []string `json:"calls"`
}

func permissionsOf(m ModuleManifest) ModulePermissions {
	p := ModulePermissions{Events: orEmpty(m.Events), Own: orEmpty(m.Data.Own), Read: orEmpty(m.Data.Read), HTTP: orEmpty(m.HTTP),
		Publishes: []string{}, Webhooks: []string{}, Settings: []string{}, Messages: []string{}, Actions: []string{}, Fields: []string{},
		RolePermissions: []string{}, Requests: []string{}, Methods: []string{}, Calls: orEmpty(m.Calls)}
	for _, x := range m.Methods {
		p.Methods = append(p.Methods, x.Name)
	}
	for _, id := range m.Requests.Categories {
		p.Requests = append(p.Requests, strconv.FormatInt(id, 10))
	}
	if m.Requests.Read {
		p.Messages = append(p.Messages, "requests_read")
	}
	for _, c := range m.Fields.Read {
		p.Fields = append(p.Fields, c+" (read)")
	}
	for _, c := range m.Fields.Write {
		p.Fields = append(p.Fields, c+" (write)")
	}
	for _, a := range m.Actions {
		p.Actions = append(p.Actions, a.Name+" (permission: "+a.Permission+")")
	}
	for _, a := range m.MessageActions {
		line := "message " + a.Name + " (permission: " + a.Permission
		if a.Command != "" {
			line += "; command in the chats of " + a.Chats + ": /" + a.Command
		}
		p.Actions = append(p.Actions, line+")")
	}
	// Pages and forms are listed with the actions: each is what people may open, and who (module pages).
	for _, pg := range m.Pages {
		line := "page " + pg.Name + " (" + strings.Join(pg.Surfaces, ", ") + "; permission: " + pg.Permission
		if c := pg.BotCommand(); c != "" {
			line += "; bot command: /" + c
		}
		p.Actions = append(p.Actions, line+")")
	}
	for _, f := range m.Forms {
		p.Actions = append(p.Actions, "form "+f.Name+" (permission: "+f.Permission+")")
	}
	for _, rp := range m.Permissions {
		if rp.Risk {
			p.RolePermissions = append(p.RolePermissions, rp.Key+" (risk)")
		} else {
			p.RolePermissions = append(p.RolePermissions, rp.Key)
		}
	}
	if m.Messages.Send {
		p.Messages = append(p.Messages, "send")
	}
	if m.Messages.Private {
		p.Messages = append(p.Messages, "private")
	}
	if m.Messages.Delete {
		p.Messages = append(p.Messages, "delete")
	}
	if m.Members.Admit {
		p.Messages = append(p.Messages, "admit")
	}
	if m.Members.Remove {
		p.Messages = append(p.Messages, "remove")
	}
	if m.Messages.Tag {
		p.Messages = append(p.Messages, "tag")
	}
	if m.Vehicles.Read {
		p.Messages = append(p.Messages, "vehicles_read")
	}
	if m.Vehicles.Call {
		p.Messages = append(p.Messages, "vehicles_call")
	}
	if m.Stock.Read {
		p.Messages = append(p.Messages, "stock_read")
	}
	if m.Property.Read {
		p.Messages = append(p.Messages, "property_read")
	}
	if m.People.Read {
		p.Messages = append(p.Messages, "people_read")
	}
	for _, t := range m.Publishes {
		if t.Visibility != "" {
			p.Publishes = append(p.Publishes, t.Topic+" ("+t.Visibility+")")
		} else {
			p.Publishes = append(p.Publishes, t.Topic)
		}
	}
	for _, w := range m.Webhooks {
		p.Webhooks = append(p.Webhooks, w.Name)
	}
	for _, f := range m.Settings.Fields {
		p.Settings = append(p.Settings, f.Key+" ("+f.Type+")")
	}
	return p
}

// added is what next has that prev lacks. A read pattern prev already
// covers (house.* covers house.address) is not new.
func (next ModulePermissions) added(prev ModulePermissions) ModulePermissions {
	diff := func(a, b []string) []string {
		out := []string{}
		for _, x := range a {
			if !slices.Contains(b, x) {
				out = append(out, x)
			}
		}
		return out
	}
	covered := func(a, b []string) []string {
		out := []string{}
		for _, x := range a {
			if !slices.ContainsFunc(b, func(y string) bool { return coversPattern(y, x) }) {
				out = append(out, x)
			}
		}
		return out
	}
	return ModulePermissions{Events: diff(next.Events, prev.Events), Own: covered(next.Own, prev.Own), Read: covered(next.Read, prev.Read),
		Publishes: diff(next.Publishes, prev.Publishes), Webhooks: diff(next.Webhooks, prev.Webhooks), HTTP: diff(next.HTTP, prev.HTTP),
		Settings: diff(next.Settings, prev.Settings), Messages: diff(next.Messages, prev.Messages), Actions: diff(next.Actions, prev.Actions),
		Fields: diff(next.Fields, prev.Fields), RolePermissions: diff(next.RolePermissions, prev.RolePermissions),
		Requests: diff(next.Requests, prev.Requests), Methods: diff(next.Methods, prev.Methods), Calls: diff(next.Calls, prev.Calls)}
}

// Empty reports whether no permission is listed.
func (p ModulePermissions) Empty() bool {
	return len(p.Events)+len(p.Own)+len(p.Read)+len(p.Publishes)+len(p.Webhooks)+len(p.HTTP)+len(p.Settings)+len(p.Messages)+len(p.Actions)+len(p.Fields)+
		len(p.RolePermissions)+len(p.Requests)+len(p.Methods)+len(p.Calls) == 0
}

// ModuleDiffLine is a line of a code change: Op is " " (kept), "+", "-", or
// "~" for Skipped unchanged lines left out.
type ModuleDiffLine struct {
	Op      string `json:"op"`
	Text    string `json:"text,omitempty"`
	Skipped int    `json:"skipped,omitempty"`
}

// Diff guards: past this many changed lines on both sides the whole old and
// new code are shown as removed and added.
const (
	moduleDiffCells   = 4 << 20
	moduleDiffContext = 3
)

// lineDiff compares two sources line by line (longest common subsequence),
// keeping a few unchanged lines around each change.
func lineDiff(a, b string) []ModuleDiffLine {
	x, y := strings.Split(a, "\n"), strings.Split(b, "\n")
	pre := 0
	for pre < len(x) && pre < len(y) && x[pre] == y[pre] {
		pre++
	}
	suf := 0
	for suf < len(x)-pre && suf < len(y)-pre && x[len(x)-1-suf] == y[len(y)-1-suf] {
		suf++
	}
	mx, my := x[pre:len(x)-suf], y[pre:len(y)-suf]
	var mid []ModuleDiffLine
	if (len(mx)+1)*(len(my)+1) > moduleDiffCells {
		for _, l := range mx {
			mid = append(mid, ModuleDiffLine{Op: "-", Text: l})
		}
		for _, l := range my {
			mid = append(mid, ModuleDiffLine{Op: "+", Text: l})
		}
	} else {
		mid = lcsDiff(mx, my)
	}
	all := make([]ModuleDiffLine, 0, len(x)+len(my))
	for _, l := range x[:pre] {
		all = append(all, ModuleDiffLine{Op: " ", Text: l})
	}
	all = append(all, mid...)
	for _, l := range x[len(x)-suf:] {
		all = append(all, ModuleDiffLine{Op: " ", Text: l})
	}
	return collapse(all)
}

func lcsDiff(x, y []string) []ModuleDiffLine {
	n, m := len(x), len(y)
	// t[i][j]: the longest common subsequence of x[i:] and y[j:].
	t := make([][]int32, n+1)
	for i := range t {
		t[i] = make([]int32, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if x[i] == y[j] {
				t[i][j] = t[i+1][j+1] + 1
			} else {
				t[i][j] = max(t[i+1][j], t[i][j+1])
			}
		}
	}
	var out []ModuleDiffLine
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case x[i] == y[j]:
			out = append(out, ModuleDiffLine{Op: " ", Text: x[i]})
			i, j = i+1, j+1
		case t[i+1][j] >= t[i][j+1]:
			out = append(out, ModuleDiffLine{Op: "-", Text: x[i]})
			i++
		default:
			out = append(out, ModuleDiffLine{Op: "+", Text: y[j]})
			j++
		}
	}
	for ; i < n; i++ {
		out = append(out, ModuleDiffLine{Op: "-", Text: x[i]})
	}
	for ; j < m; j++ {
		out = append(out, ModuleDiffLine{Op: "+", Text: y[j]})
	}
	return out
}

// collapse leaves out unchanged lines farther than moduleDiffContext from a change.
func collapse(lines []ModuleDiffLine) []ModuleDiffLine {
	near := make([]bool, len(lines))
	for i, l := range lines {
		if l.Op == " " {
			continue
		}
		for k := max(0, i-moduleDiffContext); k <= min(len(lines)-1, i+moduleDiffContext); k++ {
			near[k] = true
		}
	}
	out := []ModuleDiffLine{}
	skipped := 0
	for i, l := range lines {
		if near[i] {
			if skipped > 0 {
				out = append(out, ModuleDiffLine{Op: "~", Skipped: skipped})
				skipped = 0
			}
			out = append(out, l)
			continue
		}
		skipped++
	}
	if skipped > 0 {
		out = append(out, ModuleDiffLine{Op: "~", Skipped: skipped})
	}
	return out
}
