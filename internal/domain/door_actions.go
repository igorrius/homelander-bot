package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Modules' actions at a QR point: a gate's module opens the gate for whoever scans the code there and may do it. A
// point only says which actions belong to the place. It gives nobody a right: that is still the module's permission,
// held through a role, or a guest pass, and it is looked up at every press.

const maxPointActions = 8

// ActPointChanged is the audit action of what a point's code does.
const ActPointChanged = "doorbell.point_changed"

// PointAction is a module's action at a point.
type PointAction struct {
	Module string `json:"module"`
	Action string `json:"action"`
	// Opens: it lets a visitor in. Residents get it as a button on a ring from this point.
	Opens bool `json:"opens"`
}

// key names the action in a button: codes and names together are too long for Telegram's 64 bytes, and a position could
// come to mean another action.
func (a PointAction) key() string { return PointActionKey(a.Module, a.Action) }

// PointActionKey names an action in a button.
func PointActionKey(module, action string) string {
	h := sha256.Sum256([]byte(module + "/" + action))
	return hex.EncodeToString(h[:6])
}

func (a PointAction) is(module, action string) bool { return a.Module == module && a.Action == action }

// PointUse is what a point's code does.
type PointUse struct {
	// Rings: a visitor may ring a flat. Always on at a flat's own point.
	Rings   bool
	Actions []PointAction
}

// PointActionView is an action of a point with its names; Available false: no running module offers it now.
type PointActionView struct {
	PointAction
	ModuleName map[string]string
	Label      map[string]string
	Available  bool
}

// ActionPoint is the place an action was called at, as its module gets it. The ids are those of the housing stock.
type ActionPoint struct {
	ID       int64  `json:"id"`
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	House    int64  `json:"house,omitempty"`
	Entrance int64  `json:"entrance,omitempty"`
	Premise  int64  `json:"premise,omitempty"`
}

// OfferedActions lists every action that running modules offer now.
func (r *ModuleRuntime) OfferedActions(ctx context.Context) ([]ModuleActionView, error) {
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	out := []ModuleActionView{}
	for _, m := range mods {
		if !m.Running() {
			continue
		}
		for _, a := range m.Manifest.Actions {
			if !m.ActionOff(a.Name) {
				out = append(out, ModuleActionView{Module: m.Code, ModuleName: m.Manifest.Name, Name: a.Name, Label: a.Label,
					Description: a.Description, Confirm: a.Confirm})
			}
		}
	}
	return out, nil
}

// OfferedActions lists the actions a point may get.
func (s *DoorService) OfferedActions(ctx context.Context) ([]ModuleActionView, error) {
	if s.Runtime == nil {
		return []ModuleActionView{}, nil
	}
	return s.Runtime.OfferedActions(ctx)
}

// ActionsOf names a point's actions out of the offered ones.
func (p QRPoint) ActionsOf(offered []ModuleActionView) []PointActionView {
	out := make([]PointActionView, 0, len(p.Actions))
	for _, a := range p.Actions {
		v := PointActionView{PointAction: a}
		if i := slices.IndexFunc(offered, func(o ModuleActionView) bool { return a.is(o.Module, o.Name) }); i >= 0 {
			v.ModuleName, v.Label, v.Available = offered[i].ModuleName, offered[i].Label, true
		}
		out = append(out, v)
	}
	return out
}

// ChangePoint renames a shared point (an empty name stays) and changes what its code does, both or neither.
func (s *DoorService) ChangePoint(ctx context.Context, id int64, name string, use func(PointUse) PointUse, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if name != "" {
			if _, err := s.RenamePoint(ctx, id, name, a); err != nil {
				return err
			}
		}
		p, err := s.R.QRPoints.Get(ctx, id)
		if err != nil {
			return err
		}
		next := use(p.PointUse)
		if next.Rings == p.Rings && slices.Equal(next.Actions, p.Actions) {
			return nil
		}
		_, err = s.SetPointUse(ctx, id, next, a)
		return err
	})
}

// checkUse checks what a point's code is to do: actions out of the offered ones, or those it has already.
func checkUse(use PointUse, had []PointAction, offered []ModuleActionView) error {
	v := validation{}
	if len(use.Actions) > maxPointActions {
		v.add("actions", "too_many")
	}
	if !use.Rings && len(use.Actions) == 0 {
		v.add("actions", "required")
	}
	for i, a := range use.Actions {
		same := func(b PointAction) bool { return b.is(a.Module, a.Action) }
		if slices.ContainsFunc(use.Actions[:i], same) {
			v.add("actions", "duplicate")
		}
		if !slices.ContainsFunc(had, same) && !slices.ContainsFunc(offered, func(o ModuleActionView) bool { return a.is(o.Module, o.Name) }) {
			v.add("actions", "unknown")
		}
	}
	return v.err()
}

// SetPointUse changes what a shared point's code does. What is printed keeps working.
func (s *DoorService) SetPointUse(ctx context.Context, id int64, use PointUse, a Actor) (QRPoint, error) {
	return s.changePoint(ctx, id, ActPointChanged, a, func(ctx context.Context, p *QRPoint) error {
		offered, err := s.OfferedActions(ctx)
		if err != nil {
			return err
		}
		if err := checkUse(use, p.Actions, offered); err != nil {
			return err
		}
		p.Rings, p.Actions = use.Rings, use.Actions
		return s.R.QRPoints.Update(ctx, *p)
	})
}

// SetFlatActions changes the actions of a resident's own flat's code: out of those they may use themselves.
func (s *DoorService) SetFlatActions(ctx context.Context, userID, premiseID int64, actions []PointAction, a Actor) error {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return err
	}
	if _, err := s.livesIn(ctx, userID, premiseID); err != nil {
		return err
	}
	offered, err := s.OwnActions(ctx, userID)
	if err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.QRPoints.ByPremise(ctx, premiseID)
		if err != nil {
			return err
		}
		if err := checkUse(PointUse{Rings: true, Actions: actions}, p.Actions, offered); err != nil {
			return err
		}
		p.Actions = actions
		if err := s.R.QRPoints.Update(ctx, p); err != nil {
			return err
		}
		return s.auditPoint(ctx, a, ActPointChanged, p)
	})
}

// OwnActions are the actions a person may use by their own rights, without guest passes.
func (s *DoorService) OwnActions(ctx context.Context, userID int64) ([]ModuleActionView, error) {
	if s.Runtime == nil {
		return []ModuleActionView{}, nil
	}
	return s.Runtime.ActionsFor(ctx, userID)
}

// residentOf says whether a person lives in a premise that can have a doorbell.
func (s *DoorService) residentOf(ctx context.Context, userID, premiseID int64) (bool, error) {
	_, err := s.livesIn(ctx, userID, premiseID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return err == nil, err
}

// pointActions are the actions of a point a person may use now, by their own rights and by guest passes. A flat's own
// code works for its residents and for the guests they gave a pass, whoever else holds the module's permission.
func (s *DoorService) pointActions(ctx context.Context, p QRPoint, userID int64) ([]ModuleActionView, error) {
	if s.Runtime == nil || len(p.Actions) == 0 || userID == 0 {
		return nil, nil
	}
	u, err := s.Runtime.presser(ctx, userID)
	if err != nil || u.Status != StatusActive {
		return nil, err
	}
	var from func(issuer int64) (bool, error)
	if p.PremiseID != nil {
		from = func(issuer int64) (bool, error) { return s.residentOf(ctx, issuer, *p.PremiseID) }
		lives, err := s.residentOf(ctx, userID, *p.PremiseID)
		if err != nil {
			return nil, err
		}
		if !lives {
			u = User{ID: u.ID, Status: u.Status}
		}
	}
	if u.GuestPerms, err = guestPermsFrom(ctx, s.R, userID, s.Now(), from); err != nil {
		return nil, err
	}
	all, err := s.Runtime.actionsFor(ctx, u)
	return atPoint(p, all, false), err
}

// atPoint keeps the views of a point's actions, in its order; opens: only those that let a visitor in.
func atPoint(p QRPoint, all []ModuleActionView, opens bool) []ModuleActionView {
	out := []ModuleActionView{}
	for _, a := range p.Actions {
		if i := slices.IndexFunc(all, func(v ModuleActionView) bool { return a.is(v.Module, v.Name) }); i >= 0 && (a.Opens || !opens) {
			out = append(out, all[i])
		}
	}
	return out
}

func viewByKey(views []ModuleActionView, key string) (ModuleActionView, bool) {
	i := slices.IndexFunc(views, func(v ModuleActionView) bool { return PointActionKey(v.Module, v.Name) == key })
	if i < 0 {
		return ModuleActionView{}, false
	}
	return views[i], true
}

// actionPoint tells a module where its action was called.
func (s *DoorService) actionPoint(ctx context.Context, p QRPoint) (*ActionPoint, error) {
	out := &ActionPoint{ID: p.ID, Kind: p.Kind}
	var err error
	if out.House, err = s.pointHouse(ctx, p); err != nil {
		return nil, err
	}
	if p.EntranceID != nil {
		out.Entrance = *p.EntranceID
	}
	if p.PremiseID != nil {
		out.Premise = *p.PremiseID
	}
	out.Title, err = s.pointTitle(ctx, s.locale(ctx), p, true)
	return out, err
}

func (s *DoorService) runAt(ctx context.Context, p QRPoint, v ModuleActionView, userID int64, surface string) (ModuleActionResult, error) {
	at, err := s.actionPoint(ctx, p)
	if err != nil {
		return ModuleActionResult{}, err
	}
	return s.Runtime.RunActionAt(ctx, v.Module, v.Name, userID, surface, at)
}

// expected accepts the guest passes that wait for exactly this phone and let its owner do something here, as if they
// had opened the passes' links. Nobody is told anything of a pass for another number.
func (s *DoorService) expected(ctx context.Context, p QRPoint, acct account, name, phone string) (*User, []GuestPass, error) {
	if s.Guests == nil || s.Runtime == nil || len(p.Actions) == 0 {
		return nil, nil, nil
	}
	offered, err := s.Runtime.OfferedActions(ctx)
	if err != nil {
		return nil, nil, err
	}
	needs, err := s.permissionsAt(ctx, p, offered)
	if err != nil {
		return nil, nil, err
	}
	return s.Guests.AcceptExpected(ctx, acct, name, phone, func(issuer User, gives []Permission) (bool, error) {
		if !slices.ContainsFunc(gives, func(x Permission) bool { return needs[x] }) {
			return false, nil
		}
		if p.PremiseID == nil {
			return true, nil
		}
		return s.residentOf(ctx, issuer.ID, *p.PremiseID)
	})
}

// permissionsAt are the permissions that guard a point's actions.
func (s *DoorService) permissionsAt(ctx context.Context, p QRPoint, offered []ModuleActionView) (PermSet, error) {
	out := PermSet{}
	for _, v := range atPoint(p, offered, false) {
		m, err := s.R.InstalledModules.Get(ctx, v.Module)
		if err != nil {
			return nil, err
		}
		if a, ok := m.Manifest.Action(v.Name); ok && a.Permission != "" {
			out[ModulePermission(m.Code, a.Permission)] = true
		}
	}
	return out, nil
}

// GuestPlaces names the places where a guest may just scan the code, by the type of pass a person may issue.
func (s *DoorService) GuestPlaces(ctx context.Context, issuer int64, types []IssuableType) (map[int64][]string, error) {
	out := map[int64][]string{}
	if on, err := s.Modules.Enabled(ctx, DoorbellCode); err != nil || !on || s.Runtime == nil || len(types) == 0 {
		return out, err
	}
	u, err := s.R.Users.Get(ctx, issuer)
	if err != nil {
		return nil, err
	}
	ps, err := s.R.QRPoints.Shared(ctx)
	if err != nil {
		return nil, err
	}
	doors, err := s.MyDoors(ctx, issuer)
	if err != nil {
		return nil, err
	}
	for _, d := range doors {
		p, err := s.R.QRPoints.ByPremise(ctx, d.PremiseID)
		if err == nil {
			ps = append(ps, p)
		} else if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
	}
	offered, err := s.Runtime.OfferedActions(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		needs, err := s.permissionsAt(ctx, p, offered)
		if err != nil {
			return nil, err
		}
		if len(needs) == 0 {
			continue
		}
		title, err := s.pointTitle(ctx, s.userLoc(ctx, u), p, false)
		if err != nil {
			return nil, err
		}
		for _, t := range types {
			if slices.ContainsFunc(t.Permissions, func(x Permission) bool { return needs[x] }) {
				out[t.ID] = append(out[t.ID], title)
			}
		}
	}
	return out, nil
}

// The menu of a point in the bot. Its buttons: "door:m:<point>" (the menu again), "door:m:<point>:<key>" (run, or ask
// first), "door:m:<point>:<key>:y" (run, confirmed) and "door:r" (go on to ring a flat).

func (s *DoorService) actionText(loc, key string, data map[string]any) string {
	return s.I18n.T(loc, "bot.actions."+key, data, nil)
}

func (s *DoorService) pointMenu(ctx context.Context, loc string, p QRPoint, views []ModuleActionView) (OutMessage, error) {
	place, err := s.pointTitle(ctx, loc, p, false)
	if err != nil {
		return OutMessage{}, err
	}
	id := DoorButtonPrefix + "m:" + strconv.FormatInt(p.ID, 10)
	kb := [][]LinkButton{}
	for _, v := range views {
		kb = append(kb, []LinkButton{{Text: moduleName(v.Label, loc, v.Name), Data: id + ":" + PointActionKey(v.Module, v.Name)}})
	}
	if p.Rings {
		kind := SignEntrance
		if p.Kind == PointPremise {
			kind = SignFlat
		}
		kb = append(kb, []LinkButton{{Text: "🔔 " + s.t(loc, "sign.call."+kind, nil), Data: DoorButtonPrefix + "r"}})
	}
	return OutMessage{Text: s.t(loc, "bot.menu", map[string]any{"Place": place}), Keyboard: kb}, nil
}

// arrive answers a scan once it is known who scanned: what they may do here, the ring's first question, or that there
// is nothing for them. passes are those just accepted.
func (s *DoorService) arrive(ctx context.Context, key string, d doorDialog, p QRPoint, userID int64, passes []GuestPass) (OutMessage, error) {
	views, err := s.pointActions(ctx, p, userID)
	if err != nil {
		return OutMessage{}, err
	}
	var m OutMessage
	switch {
	case len(views) > 0:
		d.menu = true
		s.dialogs.set(key, d, s.Now())
		m, err = s.pointMenu(ctx, d.loc, p, views)
	case p.Rings:
		m, err = s.next(ctx, key, d, p)
	case len(passes) == 0:
		m.Text = s.t(d.loc, "bot.nothing", nil)
	}
	if err != nil {
		return OutMessage{}, err
	}
	for _, g := range slices.Backward(passes) {
		m.Text = strings.TrimSpace(s.Guests.arrivalText(d.loc, g) + "\n\n" + m.Text)
	}
	return m, nil
}

// menuButton answers a press in a point's menu.
func (s *DoorService) menuButton(ctx context.Context, messenger, fromExternalID, arg string) (ButtonReply, error) {
	raw, key, _ := strings.Cut(arg, ":")
	key, yes, _ := strings.Cut(key, ":")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil {
		return ButtonReply{}, ErrNotFound
	}
	u, err := s.accountUser(ctx, messenger, fromExternalID)
	if err != nil || u == nil {
		return ButtonReply{Keep: true}, err
	}
	loc := s.userLoc(ctx, *u)
	p, err := s.R.QRPoints.Get(ctx, id)
	if err == nil {
		p, err = s.works(ctx, p)
	}
	if errors.Is(err, ErrNotFound) {
		return ButtonReply{Text: s.t(loc, "bot.invalid", nil), Keyboard: [][]LinkButton{}}, nil
	} else if err != nil {
		return ButtonReply{Keep: true}, err
	}
	views, err := s.pointActions(ctx, p, u.ID)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	withMenu := func(line string) (ButtonReply, error) {
		if len(views) == 0 {
			if line == "" {
				line = s.t(loc, "bot.nothing", nil)
			}
			return ButtonReply{Text: line, Keyboard: [][]LinkButton{}}, nil
		}
		m, err := s.pointMenu(ctx, loc, p, views)
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		return ButtonReply{Text: strings.TrimSpace(line + "\n\n" + m.Text), Keyboard: m.Keyboard}, nil
	}
	if key == "" {
		return withMenu("")
	}
	v, ok := viewByKey(views, key)
	if !ok {
		return withMenu(s.actionText(loc, "noAccess", nil))
	}
	if v.Confirm && yes != "y" {
		return s.askSure(loc, v, DoorButtonPrefix+"m:"+raw+":"+key+":y", DoorButtonPrefix+"m:"+raw), nil
	}
	res, err := s.runAt(ctx, p, v, u.ID, ActionSurfaceBot)
	if line, refused := s.refusal(loc, err); refused {
		return withMenu(line)
	} else if err != nil {
		return ButtonReply{Keep: true}, err
	}
	return withMenu(s.resultLine(loc, v, res))
}

func (s *DoorService) askSure(loc string, v ModuleActionView, yes, no string) ButtonReply {
	return ButtonReply{Text: s.actionText(loc, "confirm", map[string]any{"Action": moduleName(v.Label, loc, v.Name), "Module": moduleName(v.ModuleName, loc, v.Module)}),
		Keyboard: [][]LinkButton{{{Text: s.actionText(loc, "yes", nil), Data: yes}, {Text: s.actionText(loc, "no", nil), Data: no}}}}
}

// refusal is what the person reads when the core did not call the module.
func (s *DoorService) refusal(loc string, err error) (string, bool) {
	switch {
	case errors.Is(err, ErrActionForbidden):
		return s.actionText(loc, "noAccess", nil), true
	case errors.Is(err, ErrActionUnavailable):
		return s.actionText(loc, "gone", nil), true
	}
	return "", false
}

func (s *DoorService) resultLine(loc string, v ModuleActionView, res ModuleActionResult) string {
	return actionLine(func(k string, data map[string]any) string { return s.actionText(loc, k, data) }, moduleName(v.Label, loc, v.Name), res)
}

// accountUser is the user a messenger account belongs to; nil for nobody.
func (s *DoorService) accountUser(ctx context.Context, messenger, externalID string) (*User, error) {
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, externalID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	u, err := s.R.Users.Get(ctx, ch.UserID)
	return &u, err
}

// openers are the actions a resident may let the visitor of a ring in with now, by their own rights.
func (s *DoorService) openers(ctx context.Context, c DoorCall, userID int64) (QRPoint, []ModuleActionView, error) {
	if c.PointID == nil || s.Runtime == nil || len(c.answersFor(userID, s.Now())) == 0 {
		return QRPoint{}, nil, nil
	}
	p, err := s.R.QRPoints.Get(ctx, *c.PointID)
	if errors.Is(err, ErrNotFound) || err == nil && len(p.Actions) == 0 {
		return QRPoint{}, nil, nil
	} else if err != nil {
		return QRPoint{}, nil, err
	}
	all, err := s.OwnActions(ctx, userID)
	return p, atPoint(p, all, true), err
}

// OpenedDoor is how a resident's "open" on a ring went.
type OpenedDoor struct {
	Call   DoorCall
	Action ModuleActionView
	Result ModuleActionResult
}

// Open lets the visitor of a ring in: it runs the point's action for the resident and, when it worked, answers the
// ring. When the module says it did not work, the ring stays as it was.
func (s *DoorService) Open(ctx context.Context, userID, callID int64, key, surface string) (OpenedDoor, error) {
	var out OpenedDoor
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return out, err
	}
	var err error
	if out.Call, err = s.R.DoorCalls.Get(ctx, callID); err != nil {
		return out, err
	}
	if _, ok := out.Call.target(userID); !ok {
		return out, ErrNotFound
	}
	if len(out.Call.answersFor(userID, s.Now())) == 0 {
		return out, ErrCallClosed
	}
	p, views, err := s.openers(ctx, out.Call, userID)
	if err != nil {
		return out, err
	}
	v, ok := viewByKey(views, key)
	if !ok {
		return out, ErrActionForbidden
	}
	out.Action = v
	if out.Result, err = s.runAt(ctx, p, v, userID, surface); err != nil || !out.Result.OK || out.Result.Error != "" {
		return out, err
	}
	c, err := s.record(ctx, userID, callID, AnswerOpened)
	if errors.Is(err, ErrCallClosed) { // someone answered meanwhile; the door is open all the same
		c, err = s.R.DoorCalls.Get(ctx, callID)
	}
	out.Call = c
	return out, err
}

// openButton answers "door:a:<call>:o.<key>[.y]" on a ring.
func (s *DoorService) openButton(ctx context.Context, u User, callID int64, key string) (ButtonReply, error) {
	key, yes, _ := strings.Cut(key, ".")
	loc := s.userLoc(ctx, u)
	c, err := s.R.DoorCalls.Get(ctx, callID)
	if errors.Is(err, ErrNotFound) {
		return ButtonReply{Keep: true}, nil
	} else if err != nil {
		return ButtonReply{Keep: true}, err
	}
	t, ok := c.target(u.ID)
	if !ok {
		return ButtonReply{Keep: true}, nil
	}
	back := func(c DoorCall, line string) (ButtonReply, error) {
		if x, ok := c.target(u.ID); ok {
			t = x
		}
		m, err := s.residentMessage(ctx, c, t)
		if err != nil {
			return ButtonReply{Keep: true}, err
		}
		if line != "" {
			m.Text += "\n\n" + esc(line)
		}
		return ButtonReply{Text: m.Text, HTML: true, Keyboard: m.Keyboard}, nil
	}
	if key == "" { // "no" to "are you sure?"
		return back(c, "")
	}
	_, views, err := s.openers(ctx, c, u.ID)
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	base := DoorButtonPrefix + "a:" + strconv.FormatInt(callID, 10) + ":o."
	if v, ok := viewByKey(views, key); ok && v.Confirm && yes != "y" {
		return s.askSure(loc, v, base+key+".y", base), nil
	}
	o, err := s.Open(ctx, u.ID, callID, key, ActionSurfaceBot)
	if line, refused := s.refusal(loc, err); refused {
		return back(c, line)
	} else if errors.Is(err, ErrCallClosed) {
		return back(c, s.t(loc, "bot.closed", nil))
	} else if err != nil {
		return ButtonReply{Keep: true}, err
	}
	return back(o.Call, s.resultLine(loc, o.Action, o.Result))
}

// BusyText shows "⏳ Open…" while a module works; the other presses show none.
func (s *DoorService) BusyText(ctx context.Context, messenger, fromExternalID, data string) string {
	parts := strings.Split(strings.TrimPrefix(data, DoorButtonPrefix), ":")
	var key string
	sure := false
	switch {
	case len(parts) >= 3 && parts[0] == "m":
		key, sure = parts[2], len(parts) == 4
	case len(parts) == 3 && parts[0] == "a" && strings.HasPrefix(parts[2], "o."):
		k, yes, _ := strings.Cut(strings.TrimPrefix(parts[2], "o."), ".")
		key, sure = k, yes == "y"
	}
	if key == "" {
		return ""
	}
	u, err := s.accountUser(ctx, messenger, fromExternalID)
	if err != nil || u == nil {
		return ""
	}
	offered, err := s.OfferedActions(ctx)
	if err != nil {
		return ""
	}
	v, ok := viewByKey(offered, key)
	if !ok || v.Confirm && !sure {
		return ""
	}
	loc := s.userLoc(ctx, *u)
	return s.actionText(loc, "busy", map[string]any{"Action": moduleName(v.Label, loc, v.Name)})
}

// arrivalText is guestMessage for someone who came by a door's code: what they may do is right below it.
func (s *GuestPassService) arrivalText(loc string, g GuestPass) string {
	key := "bot.guest.later"
	if g.ActiveAt(s.Now()) {
		key = "bot.guest.arrived"
	}
	return s.I18n.T(loc, key, map[string]any{"Type": g.TypeName, "From": localTime(g.StartsAt), "Until": localTime(g.EndsAt),
		"Days": int(GuestDataKeep / (24 * time.Hour))}, nil)
}
