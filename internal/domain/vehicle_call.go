package domain

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/plate"
)

// Call states: open until an owner says they are coming or shares a phone (answered), every owner said they
// can't or marked it spam (declined), or the time ran out (expired).
const (
	CallOpen     = "open"
	CallAnswered = "answered"
	CallDeclined = "declined"
	CallExpired  = "expired"
)

// What an owner answers to a call.
const (
	AnswerComing = "coming" // "I'm coming"
	AnswerPhone  = "phone"  // "Send my phone number": the caller gets it
	AnswerCant   = "cant"   // "Can't come soon": the caller is told and the call escalates now
	AnswerSpam   = "spam"   // the call is abuse: admins are told
)

// CallReasons are the reasons a caller picks; "other" needs a note.
var CallReasons = []string{"blocking", "touched", "lights", "alarm", "other"}

// MaxCallNote is the longest note a caller may add.
const MaxCallNote = 200

// CallKeep is how long calls stay in the log.
const CallKeep = 90 * 24 * time.Hour

// VehicleCall is one "call the owner".
type VehicleCall struct {
	ID           int64
	CallerID     *int64 // nil: a module called, or the caller was deleted
	CallerModule string // the module that called ("" for a person)
	// Outsider: someone from outside called by the car's QR code. OutsiderID is nil once their data was erased.
	Outsider    bool
	OutsiderID  *int64
	Plate       string // the same as PlateNorm
	PlateNorm   string
	Reason      string
	Note        string
	State       string
	Answer      string // AnswerComing or AnswerPhone once answered
	AnsweredBy  *int64
	AnsweredAt  *time.Time
	EscalatedAt *time.Time
	CreatedAt   time.Time
	ExpiresAt   time.Time
	Targets     []CallTarget
}

// CallTarget is an owner a call reached.
type CallTarget struct {
	CallID     int64
	UserID     int64
	VehicleID  *int64
	CarName    string
	CarPlate   string // the call's plate
	Answer     string
	AnsweredAt *time.Time
}

// Target returns the call's target for a user.
func (c VehicleCall) Target(userID int64) (CallTarget, bool) {
	for _, t := range c.Targets {
		if t.UserID == userID {
			return t, true
		}
	}
	return CallTarget{}, false
}

// Live says the call may still be answered at now.
func (c VehicleCall) Live(now time.Time) bool {
	return (c.State == CallOpen || c.State == CallAnswered && c.Answer == AnswerComing) && now.Before(c.ExpiresAt)
}

// CallMessage is a bot message an owner got about a call.
type CallMessage struct {
	CallID    int64
	UserID    *int64
	Messenger string
	To        Destination
	MessageID string
	CreatedAt time.Time
}

// CallQuery filters calls.
type CallQuery struct {
	CallerID int64 // 0: anyone
	TargetID int64 // 0: anyone
	Since    time.Time
	Limit    int
	Offset   int
}

// VehicleCallRepo stores calls.
type VehicleCallRepo interface {
	// Create stores a call with its targets.
	Create(ctx context.Context, c *VehicleCall) error
	Get(ctx context.Context, id int64) (VehicleCall, error)
	// Update saves the call's state, answer and escalation, not its targets.
	Update(ctx context.Context, c VehicleCall) error
	SetTargetAnswer(ctx context.Context, t CallTarget) error
	List(ctx context.Context, q CallQuery) ([]VehicleCall, int, error)
	// CountByCaller counts a person's or a module's calls since a time, of one plate when plateNorm is set.
	CountByCaller(ctx context.Context, by CallCaller, plateNorm string, since time.Time) (int, error)
	// SpamMarks counts the spam answers to a person's or a module's calls since a time.
	SpamMarks(ctx context.Context, by CallCaller, since time.Time) (int, error)
	// OutsiderCallsTo counts the calls from outside that reached a car since a time.
	OutsiderCallsTo(ctx context.Context, vehicleID int64, since time.Time) (int, error)
	// Due returns open calls from inside created before escalateBefore and not escalated, and live calls past their end.
	Due(ctx context.Context, escalateBefore, now time.Time) ([]VehicleCall, error)
	DeleteBefore(ctx context.Context, t time.Time) (int, error)
	AddMessage(ctx context.Context, m CallMessage) error
	// Days counts the calls since a time by day.
	Days(ctx context.Context, since time.Time) ([]CallDay, error)
	Messages(ctx context.Context, callID int64) ([]CallMessage, error)
}

// CallCaller is who made calls: a person (UserID), a module (Module) or someone from outside (Outsider).
type CallCaller struct {
	UserID   int64
	Module   string
	Outsider int64
}

// VehicleCallTarget is the audit target of a call.
func VehicleCallTarget(id int64) string { return "vehicle_call:" + strconv.FormatInt(id, 10) }

// Call audit actions.
const (
	ActVehicleCalled      = "vehicles.called"
	ActVehicleCallAnswer  = "vehicles.call_answered"
	ActVehiclePhoneShared = "vehicles.phone_shared"
	ActVehicleCallSpam    = "vehicles.call_spam"
	ActVehicleEscalated   = "vehicles.call_escalated"
	ActVehicleAnnounced   = "vehicles.call_announced"
)

// Call refusals: the caller sees them as field errors on the plate.
const (
	CallNotRegistered = "not_registered"
	CallOwnCar        = "own_car"
)

// CallInput is what a caller writes.
type CallInput struct {
	Plate  string
	Reason string
	Note   string
}

// callOrigin is the outbox origin of an owner's message about a call (its sends are recorded for edits).
func callOrigin(id int64) string { return "vcall:" + strconv.FormatInt(id, 10) }

// callerOrigin is the outbox origin of what the caller is told.
func callerOrigin(id int64) string { return "vcallr:" + strconv.FormatInt(id, 10) }

// escalationOrigin is the outbox origin of an escalation.
func escalationOrigin(id int64) string { return "vcalle:" + strconv.FormatInt(id, 10) }

// cleanCall checks a call's input.
func cleanCall(in CallInput) (CallInput, string, error) {
	in.Plate = strings.Join(strings.Fields(in.Plate), " ")
	in.Note = strings.TrimSpace(in.Note)
	v := validation{}
	norm := plate.Normalize(in.Plate)
	if in.Plate == "" {
		v.add("plate", "required")
	} else if !plate.Valid(norm) {
		v.add("plate", "invalid")
	}
	if !slices.Contains(CallReasons, in.Reason) {
		v.add("reason", "invalid")
	}
	if in.Reason == "other" && in.Note == "" {
		v.add("note", "required")
	}
	if utf8.RuneCountInString(in.Note) > MaxCallNote {
		v.add("note", "too_long")
	}
	return in, norm, v.err()
}

// canCall says whether a person may call: a resident, or an active holder of vehicles.manage.
func canCall(u User) bool { return u.Resident() || u.Can(PermVehiclesManage) }

// Call reaches everyone who registered the plate: a private message with buttons in the bot, and a card in
// the cabinet. It refuses a plate nobody registered, the caller's own car, and a caller over the limits.
func (s *VehicleService) Call(ctx context.Context, callerID int64, in CallInput, a Actor) (VehicleCall, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return VehicleCall{}, err
	}
	caller, err := s.R.Users.Get(ctx, callerID)
	if err != nil {
		return VehicleCall{}, err
	}
	if !canCall(caller) {
		return VehicleCall{}, ErrForbidden
	}
	return s.place(ctx, CallCaller{UserID: callerID}, in, a)
}

// CallFromModule is a call an installed module makes on its own behalf (vehicles.call), say, from a plate camera:
// the owners see the module's name, and the limits count the module's calls.
func (s *VehicleService) CallFromModule(ctx context.Context, module string, in CallInput) (VehicleCall, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return VehicleCall{}, err
	}
	return s.place(ctx, CallCaller{Module: module}, in, ModuleActor(module))
}

// place makes a call checked for its caller.
func (s *VehicleService) place(ctx context.Context, by CallCaller, in CallInput, a Actor) (VehicleCall, error) {
	in, norm, err := cleanCall(in)
	if err != nil {
		return VehicleCall{}, err
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return VehicleCall{}, err
	}
	// Every plate a person tries counts, found or not, and the count is checked before the lookup: past it, a
	// registered plate and an unknown one get the same refusal, so plates cannot be tried one after another to
	// learn which cars belong to the community. A module (a plate camera) is bounded by its call limits alone.
	if by.Module == "" && s.Limits != nil &&
		!s.Limits.Allow("vehicle-plate:"+strconv.FormatInt(by.UserID, 10), PlateLookupsPerHour, time.Hour) {
		return VehicleCall{}, ErrRateLimited
	}
	var out VehicleCall
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		cars, err := s.R.Vehicles.ByPlate(ctx, norm)
		if err != nil {
			return err
		}
		if len(cars) == 0 {
			return &ValidationError{Fields: map[string]string{"plate": CallNotRegistered}}
		}
		var targets []CallTarget
		for _, car := range cars {
			if by.Module == "" && car.UserID == by.UserID {
				return &ValidationError{Fields: map[string]string{"plate": CallOwnCar}}
			}
			id := car.ID
			targets = append(targets, CallTarget{UserID: car.UserID, VehicleID: &id, CarName: car.Name, CarPlate: car.Plate})
		}
		if err := s.checkLimits(ctx, by, norm, set); err != nil {
			return err
		}
		now := s.Now()
		out = VehicleCall{Plate: norm, PlateNorm: norm, Reason: in.Reason, Note: in.Note, State: CallOpen,
			CreatedAt: now, ExpiresAt: now.Add(time.Duration(set.CallMinutes) * time.Minute), Targets: targets}
		if by.Module != "" {
			out.CallerModule = by.Module
		} else {
			id := by.UserID
			out.CallerID = &id
		}
		if err := s.R.VehicleCalls.Create(ctx, &out); err != nil {
			return err
		}
		owners := make([]int64, 0, len(targets))
		for _, t := range targets {
			owners = append(owners, t.UserID)
		}
		if err := s.R.Audit.Add(ctx, AuditEntry{At: now, ActorUserID: a.UserID, ActorService: a.Service, Action: ActVehicleCalled,
			Target: VehicleCallTarget(out.ID), Details: a.AuditDetails(map[string]any{"plate": norm, "reason": in.Reason, "owners": owners}),
			IP: a.IP}); err != nil {
			return err
		}
		s.callEvent(ctx, out, "created", nil)
		return s.notifyOwners(ctx, out)
	})
	return out, err
}

// checkLimits refuses a caller over the hourly, daily or same-plate limit, or one whose calls were marked spam
// twice in a day.
func (s *VehicleService) checkLimits(ctx context.Context, by CallCaller, norm string, set VehicleSettings) error {
	now := s.Now()
	type limit struct {
		plate string
		since time.Time
		max   int
	}
	for _, l := range []limit{{"", now.Add(-time.Hour), set.CallsPerHour}, {"", now.Add(-24 * time.Hour), set.CallsPerDay},
		{norm, now.Add(-time.Duration(set.SamePlateMinutes) * time.Minute), 1}} {
		if l.max <= 0 {
			continue
		}
		n, err := s.R.VehicleCalls.CountByCaller(ctx, by, l.plate, l.since)
		if err != nil {
			return err
		}
		if n >= l.max {
			return ErrRateLimited
		}
	}
	marks, err := s.R.VehicleCalls.SpamMarks(ctx, by, now.Add(-24*time.Hour))
	if err != nil {
		return err
	}
	if marks >= SpamBlockMarks {
		return ErrRateLimited
	}
	return nil
}

// PlateLookupsPerHour is how many plates a person may try in an hour, whether anyone registered them or not.
const PlateLookupsPerHour = 20

// SpamBlockMarks is how many spam marks in a day stop a person calling for the rest of it.
const SpamBlockMarks = 2

// Answer records an owner's answer to a call, from the bot or the cabinet.
func (s *VehicleService) Answer(ctx context.Context, userID, callID int64, answer string, a Actor) (VehicleCall, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return VehicleCall{}, err
	}
	if !slices.Contains([]string{AnswerComing, AnswerPhone, AnswerCant, AnswerSpam}, answer) {
		return VehicleCall{}, &ValidationError{Fields: map[string]string{"answer": "invalid"}}
	}
	var out VehicleCall
	var after []func(context.Context) error
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		c, err := s.R.VehicleCalls.Get(ctx, callID)
		if err != nil {
			return err
		}
		t, ok := c.Target(userID)
		if !ok {
			return ErrNotFound
		}
		now := s.Now()
		switch {
		case !c.Live(now):
			return ErrCallClosed
		case c.State == CallAnswered && (c.AnsweredBy == nil || *c.AnsweredBy != userID):
			return ErrCallClosed // another owner answered
		case c.State == CallAnswered && (c.Answer != AnswerComing || answer != AnswerPhone):
			return ErrCallClosed // only "coming" may still share the phone
		case t.Answer != "" && c.State == CallOpen:
			return ErrCallClosed // this owner answered already
		}
		t.Answer, t.AnsweredAt = answer, &now
		if err := s.R.VehicleCalls.SetTargetAnswer(ctx, t); err != nil {
			return err
		}
		for i := range c.Targets {
			if c.Targets[i].UserID == userID {
				c.Targets[i] = t
			}
		}
		action := ActVehicleCallAnswer
		switch answer {
		case AnswerComing, AnswerPhone:
			c.State, c.Answer, c.AnsweredBy, c.AnsweredAt = CallAnswered, answer, &userID, &now
			if answer == AnswerPhone {
				action = ActVehiclePhoneShared
			}
		case AnswerCant, AnswerSpam:
			if answer == AnswerSpam {
				action = ActVehicleCallSpam
			}
			left := false
			for _, x := range c.Targets {
				left = left || x.Answer == ""
			}
			if !left {
				c.State = CallDeclined
			}
		}
		if err := s.R.VehicleCalls.Update(ctx, c); err != nil {
			return err
		}
		if err := s.R.Audit.Add(ctx, AuditEntry{At: now, ActorUserID: a.UserID, Action: action, Target: VehicleCallTarget(c.ID),
			Details: a.AuditDetails(map[string]any{"answer": answer, "plate": c.PlateNorm}), IP: a.IP}); err != nil {
			return err
		}
		if answer == AnswerSpam && c.OutsiderID != nil {
			if err := s.blockOutsider(ctx, *c.OutsiderID, t.VehicleID); err != nil {
				return err
			}
		}
		out = c
		s.callEvent(ctx, c, "answered", &t)
		after = append(after, func(ctx context.Context) error { return s.afterAnswer(ctx, c, t) })
		return nil
	})
	if err != nil {
		return VehicleCall{}, err
	}
	for _, f := range after {
		if err := f(ctx); err != nil {
			return out, err
		}
	}
	return out, nil
}

// ErrCallClosed means the call can't be answered any more (it ended, or another owner answered).
var ErrCallClosed = errors.New("call_closed")

// afterAnswer tells the caller, updates the owners' messages and escalates where the answer asks for it.
func (s *VehicleService) afterAnswer(ctx context.Context, c VehicleCall, t CallTarget) error {
	if err := s.tellCaller(ctx, c, t); err != nil {
		return err
	}
	if err := s.refreshOwnerMessages(ctx, c); err != nil {
		return err
	}
	if err := s.refreshAnnouncements(ctx, c); err != nil {
		return err
	}
	if t.Answer == AnswerCant || t.Answer == AnswerSpam {
		return s.escalate(ctx, c, t.Answer)
	}
	return nil
}

// MyCalls returns the calls a person made and the calls that reached them, newest first, from the last day.
func (s *VehicleService) MyCalls(ctx context.Context, userID int64) (outgoing, incoming []VehicleCall, err error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return nil, nil, err
	}
	since := s.Now().Add(-24 * time.Hour)
	outgoing, _, err = s.R.VehicleCalls.List(ctx, CallQuery{CallerID: userID, Since: since, Limit: 50})
	if err != nil {
		return nil, nil, err
	}
	incoming, _, err = s.R.VehicleCalls.List(ctx, CallQuery{TargetID: userID, Since: since, Limit: 50})
	return outgoing, incoming, err
}

// Calls returns a page of the call log for admins.
func (s *VehicleService) Calls(ctx context.Context, q CallQuery) ([]VehicleCall, int, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return nil, 0, err
	}
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	return s.R.VehicleCalls.List(ctx, q)
}

// RunCalls escalates the calls nobody answered in time, ends the calls whose time ran out and drops the log
// older than CallKeep. It returns how many calls it touched.
func (s *VehicleService) RunCalls(ctx context.Context) (int, error) {
	// Outsiders' data goes on time even while the module is off.
	if _, err := s.R.VehicleOutsiders.DeleteBefore(ctx, s.Now().Add(-OutsiderKeep)); err != nil {
		return 0, err
	}
	if on, err := s.Modules.Enabled(ctx, VehiclesCode); err != nil || !on {
		return 0, err
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return 0, err
	}
	now := s.Now()
	due, err := s.R.VehicleCalls.Due(ctx, now.Add(-time.Duration(set.EscalateAfterMinutes)*time.Minute), now)
	if err != nil {
		return 0, err
	}
	var errs []error
	for _, c := range due {
		if !now.Before(c.ExpiresAt) {
			errs = append(errs, s.expire(ctx, c))
			continue
		}
		errs = append(errs, s.escalate(ctx, c, ""))
	}
	if _, err := s.R.VehicleCalls.DeleteBefore(ctx, now.Add(-CallKeep)); err != nil {
		errs = append(errs, err)
	}
	return len(due), errors.Join(errs...)
}

// expire ends a live call: the owners' buttons go and an unanswered caller is told.
func (s *VehicleService) expire(ctx context.Context, c VehicleCall) error {
	if c.State == CallOpen {
		c.State = CallExpired
	}
	// An answered "coming" just stops offering the phone; it stays answered.
	c.ExpiresAt = s.Now()
	if err := s.R.VehicleCalls.Update(ctx, c); err != nil {
		return err
	}
	if c.State == CallExpired {
		s.callEvent(ctx, c, "expired", nil)
		if err := s.tellCaller(ctx, c, CallTarget{}); err != nil {
			return err
		}
	}
	if err := s.refreshOwnerMessages(ctx, c); err != nil {
		return err
	}
	return s.refreshAnnouncements(ctx, c)
}

// VehicleCallTimer escalates and ends calls on time.
type VehicleCallTimer struct {
	S    *VehicleService
	Log  *slog.Logger
	Tick time.Duration
}

// NewVehicleCallTimer returns a timer that looks every 20 seconds.
func NewVehicleCallTimer(s *VehicleService, log *slog.Logger) *VehicleCallTimer {
	return &VehicleCallTimer{S: s, Log: log, Tick: 20 * time.Second}
}

// Run works until ctx is done.
func (t *VehicleCallTimer) Run(ctx context.Context) {
	tk := time.NewTicker(t.Tick)
	defer tk.Stop()
	for {
		if _, err := t.S.RunCalls(ctx); err != nil && ctx.Err() == nil {
			t.Log.Warn("vehicle calls round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}
