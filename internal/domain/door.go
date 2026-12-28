package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// The doorbell: a visitor scans the code at a door, shares their phone with the bot, says which flat and who they are,
// and the flat's residents get a message with buttons. Nobody outside learns who lives there, and nobody in the panel
// learns who visited whom.

const (
	// DoorbellCode is the module's code.
	DoorbellCode = "doorbell"
	// DoorStartPrefix starts the bot deep-link payload of a door's code: t.me/<bot>?start=door_<code>.
	DoorStartPrefix = "door_"
	// DoorButtonPrefix starts the data of the doorbell's buttons.
	DoorButtonPrefix = "door:"
	// DoorCallWait is how long a ring may be answered.
	DoorCallWait = 3 * time.Minute
	// DoorPhoneWait is how long after "I'm coming" a resident may still send their number.
	DoorPhoneWait = 30 * time.Minute
	// DoorCallKeep is how long rings are kept.
	DoorCallKeep = 30 * 24 * time.Hour
	// DoorMute is how long one press silences a flat's rings for a person.
	DoorMute = 8 * time.Hour

	doorFlatPause   = 2 * time.Minute // between two rings of one flat by one person
	doorFlatPerHour = 3
	doorSpamMarks   = 3  // flats that marked a person as spam in a day stop them for the rest of it
	doorTriesPerDay = 60 // numbers one account may type in a day, found or not
)

// Audit actions of the doorbell. Rings are never in the action log.
const (
	ActSignSaved   = "doorbell.sign_saved"
	ActSignRemoved = "doorbell.sign_removed"
)

// DoorSettings are the module's settings.
type DoorSettings struct {
	// CallsPerDay is how many rings one person may make in a day.
	CallsPerDay int `json:"callsPerDay"`
}

// DefaultDoorSettings apply to whatever an admin never saved.
var DefaultDoorSettings = DoorSettings{CallsPerDay: 30}

// DoorService is the doorbell module.
type DoorService struct {
	R       Repos
	Now     func() time.Time
	Modules *ModuleService
	// Notifier and I18n send the rings' messages; Messengers answer the bot's dialog at once.
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	Messengers    Messengers
	Limits        *ratelimit.Limiter
	// PublicURL starts the links the codes carry; Secret keys the hashes of blocked visitors.
	PublicURL string
	Secret    []byte
	// OnScan is told of an account that opened a door's code, so that other dialogs waiting for its text end; nil: none.
	OnScan func(messenger, externalID string)

	// Runtime runs the modules' actions at the points; Guests accepts passes by phone there. nil: neither.
	Runtime *ModuleRuntime
	Guests  *GuestPassService

	dialogs doorDialogs
}

// Def is the module's registry entry: off by default.
func (s *DoorService) Def() ModuleDef {
	return ModuleDef{Code: DoorbellCode, NameKey: "modules.doorbell.name", DescriptionKey: "modules.doorbell.description",
		Nav: []ModuleNav{{Key: "doorbell", Path: "/my/doorbell", LabelKey: "cabinet.nav.doorbell", Icon: "bell"}}}
}

// Settings returns the module's settings, defaults filled in.
func (s *DoorService) Settings(ctx context.Context) (DoorSettings, error) {
	v, err := s.Modules.Get(ctx, DoorbellCode)
	if err != nil {
		return DoorSettings{}, err
	}
	st := DefaultDoorSettings
	_ = json.Unmarshal(v.Settings, &st)
	return st, nil
}

// SaveSettings changes the module's settings.
func (s *DoorService) SaveSettings(ctx context.Context, st DoorSettings, a Actor) (DoorSettings, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return DoorSettings{}, err
	}
	if st.CallsPerDay < 1 || st.CallsPerDay > 500 {
		return DoorSettings{}, &ValidationError{Fields: map[string]string{"callsPerDay": "out_of_range"}}
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return DoorSettings{}, err
	}
	return st, s.Modules.SaveSettings(ctx, DoorbellCode, raw, a)
}

func (s *DoorService) audit(ctx context.Context, a Actor, action, target string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: target, Details: a.AuditDetails(details), IP: a.IP})
}

func (s *DoorService) locale(ctx context.Context) string {
	loc := ""
	if s.DefaultLocale != nil {
		loc = s.DefaultLocale(ctx)
	}
	return s.I18n.Pick(loc)
}

func (s *DoorService) userLoc(ctx context.Context, u User) string {
	return s.I18n.Pick(u.Locale, s.locale(ctx))
}

func (s *DoorService) t(loc, key string, data map[string]any) string {
	return s.I18n.T(loc, "notify.doorbell."+key, data, nil)
}

// hasDoorbell says whether a premise of the type can be rung.
func hasDoorbell(t PremiseType) bool { return t == PremiseApartment || t == PremiseNonresidential }

// Why a person's rings of a flat come or don't.
const (
	RingOn     = "on"     // a resident of the flat
	RingTenant = "tenant" // off: the owner of a flat whose tenant is rung
	RingChosen = "chosen" // the person's own switch
	RingMuted  = "muted"  // on, but quiet for some hours
	RingNoBot  = "no_bot" // the bot can't write to them
)

// RingChoice is a person's own choice for one flat.
type RingChoice struct {
	UserID     int64
	PremiseID  int64
	Ring       *bool // nil: by the rule for owners and tenants
	MutedUntil *time.Time
}

// Ringer is a resident of a flat with whether they are rung.
type Ringer struct {
	User   User
	Rings  bool
	Reason string
	Choice RingChoice
}

// ringers decides who of a flat's residents is rung. A tenant who receives rings silences the flat's owners, unless an
// owner chose otherwise; a tenant's quiet hours don't wake the owner.
func (s *DoorService) ringers(ctx context.Context, premiseID int64) ([]Ringer, error) {
	res, err := s.R.Premises.Residents(ctx, premiseID)
	if err != nil {
		return nil, err
	}
	statuses, err := s.R.Statuses.List(ctx, true)
	if err != nil {
		return nil, err
	}
	codes := map[int64]string{}
	for _, st := range statuses {
		codes[st.ID] = st.Code
	}
	choices, err := s.R.DoorCalls.Choices(ctx, premiseID)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	out := []Ringer{}
	owner := map[int64]bool{}
	tenantRung := false
	for _, x := range res {
		if x.User.Status != StatusActive {
			continue
		}
		code := codes[x.Residency.StatusID]
		if i := slices.IndexFunc(out, func(r Ringer) bool { return r.User.ID == x.User.ID }); i >= 0 {
			owner[x.User.ID] = owner[x.User.ID] && code == "owner"
			continue
		}
		owner[x.User.ID] = code == "owner"
		r := Ringer{User: x.User, Rings: true, Reason: RingOn, Choice: RingChoice{UserID: x.User.ID, PremiseID: premiseID}}
		if c, ok := choices[x.User.ID]; ok {
			r.Choice = c
		}
		chans, err := s.R.Channels.ListByUser(ctx, x.User.ID)
		if err != nil {
			return nil, err
		}
		switch {
		case len(chans) == 0:
			r.Rings, r.Reason = false, RingNoBot
		case r.Choice.Ring != nil:
			r.Rings, r.Reason = *r.Choice.Ring, RingChosen
		}
		tenantRung = tenantRung || code == "tenant" && r.Rings
		out = append(out, r)
	}
	for i := range out {
		r := &out[i]
		if r.Reason == RingOn && owner[r.User.ID] && tenantRung {
			r.Rings, r.Reason = false, RingTenant
		}
		if r.Rings && r.Choice.MutedUntil != nil && now.Before(*r.Choice.MutedUntil) {
			r.Rings, r.Reason = false, RingMuted
		}
	}
	return out, nil
}

// MyDoor is one flat of a person with its doorbell.
type MyDoor struct {
	PremiseID  int64
	Title      string
	Rings      bool
	Reason     string
	Choice     *bool
	MutedUntil *time.Time
	Link       string // "": the flat has no code of its own
	Actions    []PointActionView
}

// MyDoors returns a person's flats with their doorbells.
func (s *DoorService) MyDoors(ctx context.Context, userID int64) ([]MyDoor, error) {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return nil, err
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := []MyDoor{}
	if !u.Resident() {
		return out, nil
	}
	offered, err := s.OfferedActions(ctx)
	if err != nil {
		return nil, err
	}
	rs, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, r := range rs {
		if !hasDoorbell(r.PremiseType) || slices.ContainsFunc(out, func(d MyDoor) bool { return d.PremiseID == r.PremiseID }) {
			continue
		}
		d := MyDoor{PremiseID: r.PremiseID}
		if d.Title, err = s.premiseTitle(ctx, s.userLoc(ctx, u), r.PremiseID); err != nil {
			return nil, err
		}
		ringers, err := s.ringers(ctx, r.PremiseID)
		if err != nil {
			return nil, err
		}
		for _, x := range ringers {
			if x.User.ID == userID {
				d.Rings, d.Reason, d.Choice = x.Rings, x.Reason, x.Choice.Ring
				if x.Reason == RingMuted {
					d.MutedUntil = x.Choice.MutedUntil
				}
			}
		}
		p, err := s.R.QRPoints.ByPremise(ctx, r.PremiseID)
		if err == nil {
			d.Link, d.Actions = s.QRLink(p), p.ActionsOf(offered)
		} else if !errors.Is(err, ErrNotFound) {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// SetRing saves a person's own switch for a flat of theirs; nil goes back to the rule. Any change ends the quiet hours.
func (s *DoorService) SetRing(ctx context.Context, userID, premiseID int64, ring *bool) error {
	return s.choose(ctx, userID, premiseID, func(c *RingChoice) { c.Ring, c.MutedUntil = ring, nil })
}

// Mute silences a flat's rings for a person for DoorMute; off ends it. Others in the flat are not affected.
func (s *DoorService) Mute(ctx context.Context, userID, premiseID int64, off bool) error {
	return s.choose(ctx, userID, premiseID, func(c *RingChoice) {
		until := s.Now().Add(DoorMute)
		if c.MutedUntil = &until; off {
			c.MutedUntil = nil
		}
	})
}

func (s *DoorService) choose(ctx context.Context, userID, premiseID int64, change func(*RingChoice)) error {
	if err := s.Modules.Require(ctx, DoorbellCode); err != nil {
		return err
	}
	if _, err := s.livesIn(ctx, userID, premiseID); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		cs, err := s.R.DoorCalls.Choices(ctx, premiseID)
		if err != nil {
			return err
		}
		c, ok := cs[userID]
		if !ok {
			c = RingChoice{UserID: userID, PremiseID: premiseID}
		}
		change(&c)
		return s.R.DoorCalls.SaveChoice(ctx, c)
	})
}

// visitorHashes name a visitor in the blocks.
func (s *DoorService) visitorHashes(o *Outsider, userID int64) [][]byte {
	if o == nil {
		return [][]byte{HashSecret(s.Secret, "door-block:user:"+strconv.FormatInt(userID, 10))}
	}
	return [][]byte{HashSecret(s.Secret, "door-block:account:"+o.Messenger+":"+o.ExternalID),
		HashSecret(s.Secret, "door-block:phone:"+o.Phone)}
}

// sameNumber compares flat numbers as people type them.
func sameNumber(a, b string) bool {
	clean := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), "")) }
	return clean(a) == clean(b)
}
