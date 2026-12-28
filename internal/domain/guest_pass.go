package domain

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// Guest passes (temporary access, #412): a resident or an administrator lets someone use some modules' actions in the
// bot for a while. The rules:
//   - an administrator defines the types: which modules' ordinary permissions a pass gives, who may issue it, how many
//     live passes one issuer may have and how long one lasts (guest_pass_types.go);
//   - nobody passes on what they may not do themselves: on every use a permission counts only while the issuer still
//     holds it and may still issue the type;
//   - a pass is not a role: its rights reach only the bot's module actions (User.GuestPerms), so a guest is neither
//     staff nor a resident and can't sign in to the site;
//   - one link is for one person, with a phone the messenger proved; when the issuer typed a phone, only that one;
//   - the end is exact, checked on every press; Sweep only tidies up and tells the guest;
//   - while the module is off nobody issues or accepts passes and the accepted ones give nothing; those whose time is not
//     over work again once it is on;
//   - GuestDataKeep after the end the typed phone and note go, and so does a guest who has nothing else here.

// GuestPassStatus is where a pass is in its life.
type GuestPassStatus string

// Guest pass statuses: waiting for the guest, accepted, or ended (EndReason says why).
const (
	GuestPassOpen     GuestPassStatus = "open"
	GuestPassAccepted GuestPassStatus = "accepted"
	GuestPassEnded    GuestPassStatus = "ended"
)

// GuestPassEnd is why a pass ended.
type GuestPassEnd string

// Reasons of a pass's end.
const (
	GuestPassTimeOver    GuestPassEnd = "time"
	GuestPassRevoked     GuestPassEnd = "revoked"
	GuestPassIssuerGone  GuestPassEnd = "issuer" // the issuer may no longer issue such passes
	GuestPassTypeDeleted GuestPassEnd = "type"
	GuestPassGuestGone   GuestPassEnd = "guest" // the guest's account was closed
)

const (
	// GuestPassesCode is the module's code.
	GuestPassesCode = "guestpasses"
	// GuestPassStartPrefix starts the bot deep-link payload of a pass: t.me/<bot>?start=pass_<code>.
	GuestPassStartPrefix = "pass_"
	// GuestPassAhead is how far ahead a pass may start.
	GuestPassAhead = 30 * 24 * time.Hour
	// GuestDataKeep is how long the personal data of an ended pass is kept.
	GuestDataKeep = AccessEndedKeep

	maxGuestNote          = 100
	guestPassIssueLimit   = 30 // passes one person may issue in guestPassIssueWindow, ended ones too
	guestPassIssueWindow  = time.Hour
	guestPassStartLimit   = 10
	guestPassStartWindow  = time.Hour
	guestPassClaimTTL     = time.Hour
	guestPassStartGraceIn = 5 * time.Minute // a start this much in the past is "now": the form was open for a while
)

// Audit actions of guest passes and their types. No phone, note or code is in the details.
const (
	ActGuestPassIssued   = "guest_pass.issued"
	ActGuestPassAccepted = "guest_pass.accepted" //nolint:gosec // G101: an audit action, not a credential
	ActGuestPassExtended = "guest_pass.end_changed"
	ActGuestPassEnded    = "guest_pass.ended"

	ActGuestPassTypeCreated = "guest_pass_type.created"
	ActGuestPassTypeUpdated = "guest_pass_type.updated"
	ActGuestPassTypeDeleted = "guest_pass_type.deleted"
)

// GuestPassTarget is the audit target of a pass.
func GuestPassTarget(id int64) string { return "guest_pass:" + strconv.FormatInt(id, 10) }

// GuestPassTypeTarget is the audit target of a pass type.
func GuestPassTypeTarget(id int64) string { return "guest_pass_type:" + strconv.FormatInt(id, 10) }

// GuestPass is one pass as stored. CodeHash is HashSecret(secret, code); the code itself is never kept.
type GuestPass struct {
	ID int64
	// TypeID is 0 when the type was deleted; TypeName is its name when the pass was issued.
	TypeID   int64
	TypeName string
	IssuedBy int64
	// Note is the issuer's own words for whom the pass is; Phone, when typed, is the only one it works with.
	Note, Phone      string
	CodeHash         []byte
	Status           GuestPassStatus
	CreatedAt        time.Time
	StartsAt, EndsAt time.Time
	GuestID          *int64
	AcceptedAt       *time.Time
	// Begun: the pass started after it was accepted and the guest's menu was refreshed.
	Begun     bool
	EndedAt   *time.Time
	EndReason GuestPassEnd
}

// ActiveAt reports whether the pass gives its guest rights at t.
func (g GuestPass) ActiveAt(t time.Time) bool {
	return g.Status == GuestPassAccepted && !t.Before(g.StartsAt) && t.Before(g.EndsAt)
}

// LiveAt reports whether the pass is waiting or accepted and its time is not over at t.
func (g GuestPass) LiveAt(t time.Time) bool { return g.Status != GuestPassEnded && t.Before(g.EndsAt) }

// GuestPassRepo stores passes, their types and the claims of the messenger accounts that opened a link.
type GuestPassRepo interface {
	Types(ctx context.Context) ([]GuestPassType, error)
	Type(ctx context.Context, id int64) (GuestPassType, error)
	// SaveType inserts the type (ID 0) or replaces everything it says.
	SaveType(ctx context.Context, t *GuestPassType) error
	// DeleteType deletes the type; its passes stay as history.
	DeleteType(ctx context.Context, id int64) error

	Create(ctx context.Context, g *GuestPass) error
	Update(ctx context.Context, g GuestPass) error
	Get(ctx context.Context, id int64) (GuestPass, error)
	GetByCodeHash(ctx context.Context, hash []byte) (GuestPass, error)
	// Live returns the passes stored as not ended, oldest first.
	Live(ctx context.Context) ([]GuestPass, error)
	// OfIssuer returns the passes the person issued, newest first.
	OfIssuer(ctx context.Context, userID int64) ([]GuestPass, error)
	// AcceptedBy returns the person's accepted passes stored as not ended.
	AcceptedBy(ctx context.Context, userID int64) ([]GuestPass, error)
	// List returns a page of passes, newest first: the ones not ended with live, else the ended ones, and the total.
	List(ctx context.Context, live bool, limit, offset int) ([]GuestPass, int, error)
	// ForgetEndedBefore clears the note and phone of passes that ended before t.
	ForgetEndedBefore(ctx context.Context, t time.Time) (int, error)
	// IsGuest reports whether the person accepted a pass and has neither a role nor a premise.
	IsGuest(ctx context.Context, userID int64) (bool, error)

	SetClaim(ctx context.Context, typ, externalID string, passID int64, at time.Time) error
	// TakeClaim deletes the account's claim and returns its pass; ErrNotFound when there is none or it is older than since.
	TakeClaim(ctx context.Context, typ, externalID string, since time.Time) (int64, error)
	CleanClaims(ctx context.Context, before time.Time) (int, error)
}

// GuestPassService defines the types of passes, issues, accepts and ends passes.
type GuestPassService struct {
	R      Repos
	Now    Clock
	Secret []byte
	// Region reads a phone given without a country code.
	Region        string
	Limits        *ratelimit.Limiter
	Notifier      *Notifier
	Messengers    Messengers
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	// BotURL is the bot's address (t.me/<bot>), which the links start with.
	BotURL func() string
	// Alerts tells the administrators of an agent's proposal to widen a type.
	Alerts *AccessAlerts
	Log    *slog.Logger
}

// GuestPassesDef is the module's registry entry: off by default. It has no Nav: the cabinet shows the section only to those who may
// issue a pass or have issued one.
func GuestPassesDef() ModuleDef {
	return ModuleDef{Code: GuestPassesCode, NameKey: "modules.guestpasses.name", DescriptionKey: "modules.guestpasses.description"}
}

// guestPassesOn reports whether the module is on. It reads the stored state itself, as the rights of guests are worked
// out from Repos alone; without a row the module has its default, off.
func guestPassesOn(ctx context.Context, r Repos) (bool, error) {
	st, err := r.Modules.Get(ctx, GuestPassesCode)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	}
	return st.Enabled, err
}

// require returns ErrModuleOff unless the module is on.
func (s *GuestPassService) require(ctx context.Context) error {
	on, err := guestPassesOn(ctx, s.R)
	if err == nil && !on {
		err = ErrModuleOff
	}
	return err
}

func (s *GuestPassService) audit(ctx context.Context, a Actor, action, target string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: target, Details: a.AuditDetails(details), IP: a.IP})
}

func (s *GuestPassService) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return ""
}

func (s *GuestPassService) roleService() *RoleService {
	return &RoleService{R: s.R, Now: s.Now, DefaultLocale: s.DefaultLocale}
}

// localTime is a pass's time as the bot writes it, in the community's time zone.
func localTime(t time.Time) string { return t.In(time.Local).Format("02.01.2006 15:04") }

// passable is what a type gives now: its permissions that an installed module still declares as ordinary ones.
func passable(t GuestPassType, modules, risk PermSet) []Permission {
	out := []Permission{}
	for _, p := range t.Permissions {
		if modules[p] && !risk[p] {
			out = append(out, p)
		}
	}
	return out
}

// mayIssueType reports whether u may issue passes of the type: a holder of people.manage any, others as the type says.
// It does not look at the rights the pass gives.
func mayIssueType(ctx context.Context, r Repos, u User, t GuestPassType) (bool, error) {
	if !t.Enabled || u.Status != StatusActive {
		return false, nil
	}
	if u.Can(PermPeopleManage) || (t.Issuers.Residents && u.Resident()) {
		return true, nil
	}
	if slices.ContainsFunc(u.Roles, func(ref RoleRef) bool { return slices.Contains(t.Issuers.RoleIDs, ref.ID) }) {
		return true, nil
	}
	if len(t.Issuers.StatusIDs) == 0 || !u.Resident() {
		return false, nil
	}
	rs, err := r.Residencies.ListByUser(ctx, u.ID)
	return slices.ContainsFunc(rs, func(x Residency) bool { return slices.Contains(t.Issuers.StatusIDs, x.StatusID) }), err
}

// guestPerms are the permissions the person's passes give at now: of each pass active now, what its type gives that its
// issuer may do and pass on now.
func guestPerms(ctx context.Context, r Repos, userID int64, now time.Time) (PermSet, error) {
	return guestPermsFrom(ctx, r, userID, now, nil)
}

// guestPermsFrom is guestPerms of the passes whose issuer from accepts; nil: any.
func guestPermsFrom(ctx context.Context, r Repos, userID int64, now time.Time, from func(issuer int64) (bool, error)) (PermSet, error) {
	if r.GuestPasses == nil || userID <= 0 {
		return nil, nil
	}
	if on, err := guestPassesOn(ctx, r); err != nil || !on {
		return nil, err
	}
	passes, err := r.GuestPasses.AcceptedBy(ctx, userID)
	if err != nil {
		return nil, err
	}
	passes = slices.DeleteFunc(passes, func(g GuestPass) bool { return !g.ActiveAt(now) })
	if len(passes) == 0 {
		return nil, nil
	}
	catalog, err := ModulePermissionCatalog(ctx, r)
	if err != nil {
		return nil, err
	}
	modules, risk := modulePermSet(catalog), riskOf(catalog)
	out := PermSet{}
	for _, g := range passes {
		if from != nil {
			if ok, err := from(g.IssuedBy); err != nil {
				return nil, err
			} else if !ok {
				continue
			}
		}
		t, issuer, ok, err := passSource(ctx, r, g)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		for _, p := range passable(t, modules, risk) {
			if issuer.Can(p) {
				out[p] = true
			}
		}
	}
	return out, nil
}

// passSource loads a pass's type and issuer; ok is false when the issuer may no longer issue it.
func passSource(ctx context.Context, r Repos, g GuestPass) (t GuestPassType, issuer User, ok bool, err error) {
	if t, err = r.GuestPasses.Type(ctx, g.TypeID); errors.Is(err, ErrNotFound) {
		return t, issuer, false, nil
	} else if err != nil {
		return t, issuer, false, err
	}
	if issuer, err = r.Users.Get(ctx, g.IssuedBy); err != nil {
		return t, issuer, false, err
	}
	ok, err = mayIssueType(ctx, r, issuer, t)
	return t, issuer, ok, err
}

// IssuableType is a type of pass as its possible issuer sees it.
type IssuableType struct {
	GuestPassType
	// Left is how many more live passes of the type they may have now; nil: no limit.
	Left *int
}

// Issuable returns the types the person may issue now: allowed by the type, and giving only what they may do.
func (s *GuestPassService) Issuable(ctx context.Context, userID int64) ([]IssuableType, error) {
	out := []IssuableType{}
	if on, err := guestPassesOn(ctx, s.R); err != nil || !on {
		return out, err
	}
	types, err := s.R.GuestPasses.Types(ctx)
	if err != nil || len(types) == 0 {
		return out, err
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return nil, err
	}
	catalog, err := ModulePermissionCatalog(ctx, s.R)
	if err != nil {
		return nil, err
	}
	modules, risk := modulePermSet(catalog), riskOf(catalog)
	mine, err := s.R.GuestPasses.OfIssuer(ctx, userID)
	if err != nil {
		return nil, err
	}
	for _, t := range types {
		gives := passable(t, modules, risk)
		if len(gives) == 0 || slices.ContainsFunc(gives, func(p Permission) bool { return !u.Can(p) }) {
			continue
		}
		ok, err := mayIssueType(ctx, s.R, u, t)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		v := IssuableType{GuestPassType: t}
		if !u.Can(PermPeopleManage) {
			left := t.MaxActive
			for _, g := range mine {
				if g.TypeID == t.ID && g.LiveAt(s.Now()) {
					left--
				}
			}
			left = max(left, 0)
			v.Left = &left
		}
		out = append(out, v)
	}
	return out, nil
}

// NewGuestPass is what the issuer enters. StartsAt nil: now.
type NewGuestPass struct {
	TypeID      int64
	Note, Phone string
	StartsAt    *time.Time
	Hours       int
}

// Issue makes a pass and returns it with its one-time link, shown this once.
func (s *GuestPassService) Issue(ctx context.Context, in NewGuestPass, a Actor) (GuestPass, string, error) {
	// An agent never issues passes, as it invites nobody.
	if a.Via == ViaMCP || a.Service != "" || a.UserID == nil {
		return GuestPass{}, "", ErrForbidden
	}
	if err := s.require(ctx); err != nil {
		return GuestPass{}, "", err
	}
	if s.Limits != nil && !s.Limits.Allow("guestpass:"+strconv.FormatInt(*a.UserID, 10), guestPassIssueLimit, guestPassIssueWindow) {
		return GuestPass{}, "", ErrRateLimited
	}
	var (
		g    GuestPass
		code string
	)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		types, err := s.Issuable(ctx, *a.UserID)
		if err != nil {
			return err
		}
		i := slices.IndexFunc(types, func(t IssuableType) bool { return t.ID == in.TypeID })
		if i < 0 {
			return ErrForbidden
		}
		t, now := types[i], s.Now()
		v := validation{}
		g = GuestPass{TypeID: t.ID, TypeName: t.Name, IssuedBy: *a.UserID, Note: strings.TrimSpace(in.Note),
			Status: GuestPassOpen, CreatedAt: now, StartsAt: now}
		if t.Left != nil && *t.Left == 0 {
			v.add("typeId", "too_many")
		}
		if utf8.RuneCountInString(g.Note) > maxGuestNote {
			v.add("note", "too_long")
		}
		if strings.TrimSpace(in.Phone) != "" {
			if g.Phone, err = NormalizePhone(in.Phone, s.Region); err != nil {
				v.add("phone", "invalid")
			}
		}
		if in.StartsAt != nil && in.StartsAt.After(now) {
			g.StartsAt = in.StartsAt.UTC()
		} else if in.StartsAt != nil && in.StartsAt.Before(now.Add(-guestPassStartGraceIn)) {
			v.add("startsAt", "past")
		}
		if g.StartsAt.After(now.Add(GuestPassAhead)) {
			v.add("startsAt", "too_far")
		}
		switch {
		case in.Hours < 1:
			v.add("hours", "invalid")
		case in.Hours > t.MaxHours:
			v.add("hours", "too_long")
		}
		if err := v.err(); err != nil {
			return err
		}
		g.EndsAt = g.StartsAt.Add(time.Duration(in.Hours) * time.Hour)
		raw := make([]byte, InvitationCodeBytes)
		if _, err := io.ReadFull(rand.Reader, raw); err != nil {
			return err
		}
		code = base64.RawURLEncoding.EncodeToString(raw)
		g.CodeHash = HashSecret(s.Secret, code)
		if err := s.R.GuestPasses.Create(ctx, &g); err != nil {
			return err
		}
		return s.audit(ctx, a, ActGuestPassIssued, GuestPassTarget(g.ID), map[string]any{"type": t.Name,
			"from": untilDetail(&g.StartsAt), "until": untilDetail(&g.EndsAt)})
	})
	if err != nil {
		return GuestPass{}, "", err
	}
	return g, s.BotURL() + "?start=" + GuestPassStartPrefix + code, nil
}

// own loads a pass the actor may change: their own, or any for a holder of people.manage. Someone else's is ErrNotFound.
func (s *GuestPassService) own(ctx context.Context, id int64, a Actor) (GuestPass, error) {
	if a.Via == ViaMCP || a.Service != "" || a.UserID == nil {
		return GuestPass{}, ErrForbidden
	}
	if err := s.require(ctx); err != nil {
		return GuestPass{}, err
	}
	by, err := actingUser(ctx, s.R, a)
	if err != nil {
		return GuestPass{}, err
	}
	g, err := s.R.GuestPasses.Get(ctx, id)
	if err != nil {
		return GuestPass{}, err
	}
	if by.Status != StatusActive || (g.IssuedBy != by.ID && !by.Can(PermPeopleManage)) {
		return GuestPass{}, ErrNotFound
	}
	return g, nil
}

// LongestEnd is the latest a pass may end: its type's length counted from its start. A pass whose type is gone can't move.
func (s *GuestPassService) LongestEnd(ctx context.Context, g GuestPass) (time.Time, error) {
	t, err := s.R.GuestPasses.Type(ctx, g.TypeID)
	if errors.Is(err, ErrNotFound) {
		return g.EndsAt, nil
	} else if err != nil {
		return time.Time{}, err
	}
	if end := g.StartsAt.Add(time.Duration(t.MaxHours) * time.Hour); end.After(g.EndsAt) {
		return end, nil
	}
	return g.EndsAt, nil
}

// SetEnd moves the end of a pass that still lives, never beyond LongestEnd.
func (s *GuestPassService) SetEnd(ctx context.Context, id int64, end time.Time, a Actor) (GuestPass, error) {
	var g GuestPass
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if g, err = s.own(ctx, id, a); err != nil {
			return err
		}
		if !g.LiveAt(s.Now()) {
			return ErrConflict
		}
		longest, err := s.LongestEnd(ctx, g)
		if err != nil {
			return err
		}
		v := validation{}
		switch {
		case !end.After(s.Now()) || !end.After(g.StartsAt):
			v.add("endsAt", "past")
		case end.After(longest):
			v.add("endsAt", "too_long")
		}
		if err := v.err(); err != nil {
			return err
		}
		if end.Equal(g.EndsAt) {
			return nil
		}
		was := g.EndsAt
		g.EndsAt = end.UTC()
		if err := s.R.GuestPasses.Update(ctx, g); err != nil {
			return err
		}
		return s.audit(ctx, a, ActGuestPassExtended, GuestPassTarget(g.ID), map[string]any{"until": untilDetail(&g.EndsAt), "was": untilDetail(&was)})
	})
	return g, err
}

// Revoke ends a pass at once.
func (s *GuestPassService) Revoke(ctx context.Context, id int64, a Actor) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		g, err := s.own(ctx, id, a)
		if err != nil {
			return err
		}
		if g.Status == GuestPassEnded {
			return ErrConflict
		}
		return s.end(ctx, g, GuestPassRevoked, a)
	})
}

// end closes a live pass: the guest, if any, hears of it and loses its menu, and is marked when nothing is left.
func (s *GuestPassService) end(ctx context.Context, g GuestPass, why GuestPassEnd, a Actor) error {
	now, accepted := s.Now(), g.Status == GuestPassAccepted
	g.Status, g.EndedAt, g.EndReason = GuestPassEnded, &now, why
	if err := s.R.GuestPasses.Update(ctx, g); err != nil {
		return err
	}
	if err := s.audit(ctx, a, ActGuestPassEnded, GuestPassTarget(g.ID), map[string]any{"type": g.TypeName, "reason": string(why)}); err != nil {
		return err
	}
	if !accepted || g.GuestID == nil {
		return nil
	}
	nothingLeft, err := s.roleService().markAccessEnded(ctx, *g.GuestID)
	if err != nil {
		return err
	}
	if err := queueMenus(ctx, s.R, *g.GuestID); err != nil {
		return err
	}
	guest, err := s.R.Users.Get(ctx, *g.GuestID)
	if err != nil || guest.Status != StatusActive || s.Notifier == nil {
		return err
	}
	loc := s.I18n.Pick(guest.Locale, s.locale(ctx))
	text := s.I18n.T(loc, "bot.guest.endedNotice", map[string]any{"Type": g.TypeName}, nil)
	if nothingLeft {
		text += "\n" + s.I18n.T(loc, "notify.access.nothingLeft", map[string]any{"Days": int(GuestDataKeep / (24 * time.Hour))}, nil)
	}
	_, err = s.Notifier.SendToUserID(ctx, guest.ID, OutMessage{Text: text}, GuestPassTarget(g.ID))
	return err
}

// Sweep ends the passes whose time is over or whose issuer or guest is gone, tells the guests whose passes have
// started, and forgets the personal data of old ones. It returns how many passes ended. Rights never wait
// for it: guestPerms checks all of it on every use.
func (s *GuestPassService) Sweep(ctx context.Context) (int, error) {
	n := 0
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		n = 0
		now := s.Now()
		on, err := guestPassesOn(ctx, s.R)
		if err != nil {
			return err
		}
		live, err := s.R.GuestPasses.Live(ctx)
		if err != nil {
			return err
		}
		for _, g := range live {
			why, err := s.overdue(ctx, g, now)
			if err != nil {
				return err
			}
			switch {
			case why != "":
				if err := s.end(ctx, g, why, Actor{}); err != nil {
					return err
				}
				n++
			case on && g.ActiveAt(now) && !g.Begun:
				g.Begun = true
				if err := s.R.GuestPasses.Update(ctx, g); err != nil {
					return err
				}
				if err := queueMenus(ctx, s.R, *g.GuestID); err != nil {
					return err
				}
				if err := s.tellBegun(ctx, g); err != nil {
					return err
				}
			}
		}
		if _, err := s.R.GuestPasses.CleanClaims(ctx, now.Add(-guestPassClaimTTL)); err != nil {
			return err
		}
		_, err = s.R.GuestPasses.ForgetEndedBefore(ctx, now.Add(-GuestDataKeep))
		return err
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// overdue says why a live pass must end now; "" keeps it.
func (s *GuestPassService) overdue(ctx context.Context, g GuestPass, now time.Time) (GuestPassEnd, error) {
	if !g.LiveAt(now) {
		return GuestPassTimeOver, nil
	}
	if g.GuestID != nil {
		guest, err := s.R.Users.Get(ctx, *g.GuestID)
		if err != nil {
			return "", err
		}
		if guest.Status != StatusActive {
			return GuestPassGuestGone, nil
		}
	}
	_, _, ok, err := passSource(ctx, s.R, g)
	if err != nil || ok {
		return "", err
	}
	return GuestPassIssuerGone, nil
}

// List returns a page of everyone's passes, newest first: the live ones, or the ended ones, and how many there are.
func (s *GuestPassService) List(ctx context.Context, live bool, limit, offset int) ([]GuestPass, int, error) {
	if err := s.require(ctx); err != nil {
		return nil, 0, err
	}
	return s.R.GuestPasses.List(ctx, live, limit, offset)
}

// Mine returns the passes the person issued that still live or ended within GuestDataKeep, newest first;
// none while the module is off.
func (s *GuestPassService) Mine(ctx context.Context, userID int64) ([]GuestPass, error) {
	if on, err := guestPassesOn(ctx, s.R); err != nil || !on {
		return nil, err
	}
	all, err := s.R.GuestPasses.OfIssuer(ctx, userID)
	if err != nil {
		return nil, err
	}
	since := s.Now().Add(-GuestDataKeep)
	return slices.DeleteFunc(all, func(g GuestPass) bool { return g.EndedAt != nil && g.EndedAt.Before(since) }), nil
}
