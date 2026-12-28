package domain

import (
	"context"
	"crypto/rand"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Calls by a car's QR code. A resident prints a code for their car; its link opens a page of the community's site and
// then the bot. A resident who scans it calls as with /car. Anyone else first shares their own phone (nobody is
// anonymous), then says what happened, and the car's owner gets an ordinary call with the same answers: one call and
// one answer, not a chat. An outsider is not a user: they are kept apart and erased OutsiderKeep after their last call.

const (
	// VehicleQRStartPrefix starts the bot deep-link payload of a car's code: t.me/<bot>?start=car_<code>.
	VehicleQRStartPrefix = "car_"
	// VehicleQRPath is the page on the community's site a code opens: /c/<code>.
	VehicleQRPath = "/c/"
	// OutsiderKeep is how long an outsider's name and phone are kept after their last call.
	OutsiderKeep = 30 * 24 * time.Hour
	// ScansPerHour is how many times an hour one account may open cars' codes.
	ScansPerHour = 20

	scanButtonPrefix = callButtonPrefix + "q:"
	maxOutsiderName  = 80
	qrCodeLen        = 12
	qrAlphabet       = "abcdefghijkmnpqrstuvwxyz23456789" // 32 characters, so a byte's low bits pick one evenly
)

// Audit actions of cars' codes.
const (
	ActVehicleQRCreated  = "vehicles.qr_created"
	ActVehicleQRReplaced = "vehicles.qr_replaced"
	ActVehicleQRRemoved  = "vehicles.qr_removed"
)

// Outsider is someone from outside the community who called by a car's code or rang at a door.
type Outsider struct {
	ID         int64
	Messenger  string
	ExternalID string
	ChatID     string
	Name       string // as in their messenger account
	Phone      string // proved by the messenger
	LastCallAt time.Time
}

// OutsiderRepo stores the people from outside, one register for cars and doors, and whom cars' owners blocked.
type OutsiderRepo interface {
	Get(ctx context.Context, id int64) (Outsider, error)
	ByAccount(ctx context.Context, messenger, externalID string) (Outsider, error)
	// Save stores a person by their account, or updates them, and sets their ID.
	Save(ctx context.Context, o *Outsider) error
	DeleteBefore(ctx context.Context, t time.Time) (int, error)
	// Block and Blocked take keyed hashes of the account and the phone, never the values.
	Block(ctx context.Context, vehicleID int64, who [][]byte, at time.Time) error
	Blocked(ctx context.Context, vehicleID int64, who [][]byte) (bool, error)
}

func newQRCode() (string, error) {
	b := make([]byte, qrCodeLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = qrAlphabet[int(b[i])%len(qrAlphabet)]
	}
	return string(b), nil
}

// QRLink is what a car's code carries; "" when the car has none.
func (s *VehicleService) QRLink(v Vehicle) string {
	if v.QRCode == "" {
		return ""
	}
	return strings.TrimRight(s.PublicURL, "/") + VehicleQRPath + v.QRCode
}

// QROn says whether residents may print codes and outsiders call by them.
func (s *VehicleService) QROn(ctx context.Context) (bool, error) {
	if on, err := s.Modules.Enabled(ctx, VehiclesCode); err != nil || !on {
		return false, err
	}
	set, err := s.Settings(ctx)
	return set.QRCalls, err
}

// CreateQR gives a person's own car a code. A car that has one keeps it, unless replace: then the printed one stops
// working.
func (s *VehicleService) CreateQR(ctx context.Context, userID, id int64, replace bool, a Actor) (Vehicle, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return Vehicle{}, err
	}
	if on, err := s.QROn(ctx); err != nil {
		return Vehicle{}, err
	} else if !on {
		return Vehicle{}, ErrForbidden
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return Vehicle{}, err
	}
	if !canCall(u) {
		return Vehicle{}, ErrForbidden
	}
	return s.setQR(ctx, userID, id, a, func(v Vehicle) (string, string, error) {
		if v.QRCode != "" && !replace {
			return v.QRCode, "", nil
		}
		code, err := newQRCode()
		if v.QRCode != "" {
			return code, ActVehicleQRReplaced, err
		}
		return code, ActVehicleQRCreated, err
	})
}

// RemoveQR takes the code of a person's own car away: the printed one stops working.
func (s *VehicleService) RemoveQR(ctx context.Context, userID, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return err
	}
	_, err := s.setQR(ctx, userID, id, a, func(v Vehicle) (string, string, error) {
		if v.QRCode == "" {
			return "", "", nil
		}
		return "", ActVehicleQRRemoved, nil
	})
	return err
}

// setQR changes the code of a person's own car to what next says; an empty action changes nothing.
func (s *VehicleService) setQR(ctx context.Context, userID, id int64, a Actor,
	next func(Vehicle) (code, action string, err error)) (Vehicle, error) {
	var v Vehicle
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if v, err = s.R.Vehicles.Get(ctx, id); err != nil {
			return err
		}
		if v.UserID != userID {
			return ErrNotFound
		}
		code, action, err := next(v)
		if err != nil || action == "" {
			return err
		}
		if err := s.R.Vehicles.SetQRCode(ctx, id, code); err != nil {
			return err
		}
		v.QRCode = code
		return s.audit(ctx, a, action, id, map[string]any{"user_id": userID, "plate": v.PlateNorm})
	})
	return v, err
}

// carByCode is the car a code belongs to while the code may be used: the feature is on and its owner still lives here.
// ErrNotFound otherwise, whatever the reason.
func (s *VehicleService) carByCode(ctx context.Context, code string) (Vehicle, error) {
	if on, err := s.QROn(ctx); err != nil {
		return Vehicle{}, err
	} else if !on {
		return Vehicle{}, ErrNotFound
	}
	v, err := s.R.Vehicles.ByQRCode(ctx, code)
	if err != nil {
		return Vehicle{}, err
	}
	owner, err := s.R.Users.Get(ctx, v.UserID)
	if err != nil {
		return Vehicle{}, err
	}
	if !canCall(owner) {
		return Vehicle{}, ErrNotFound
	}
	return v, nil
}

// QRBotLink is the bot's link for a code that works; ErrNotFound for any other.
func (s *VehicleService) QRBotLink(ctx context.Context, botURL, code string) (string, error) {
	if _, err := s.carByCode(ctx, code); err != nil {
		return "", err
	}
	return strings.TrimRight(botURL, "/") + "?start=" + VehicleQRStartPrefix + code, nil
}

// scan is an outsider's dialog after they opened a code: first their phone, then the reason, then, for "other", a text.
// Nothing about them is stored before they call.
type scan struct {
	code    string
	chatID  string
	name    string
	phone   string // "" until they shared it
	reason  string // set while the bot waits for the text
	expires time.Time
}

type scans struct {
	mu sync.Mutex
	m  map[string]scan
}

func (d *scans) get(key string, now time.Time) (scan, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	v, ok := d.m[key]
	return v, ok && now.Before(v.expires)
}

// set keeps a dialog and drops the expired ones: anyone may start these, so they must not pile up.
func (d *scans) set(key string, v scan, now time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.m == nil {
		d.m = map[string]scan{}
	}
	for k, x := range d.m {
		if !now.Before(x.expires) {
			delete(d.m, k)
		}
	}
	d.m[key] = v
}

func (d *scans) drop(key string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.m, key)
}

// OnStart takes the deep link of a car's code ("car_<code>").
func (s *VehicleService) OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error) {
	code, ok := strings.CutPrefix(payload, VehicleQRStartPrefix)
	if !ok || s.I18n == nil {
		return false, nil
	}
	loc := s.I18n.Pick(s.locale(ctx))
	say := func(m OutMessage) (bool, error) { return true, s.say(ctx, messenger, chatID, m) }
	key := dialogKey(messenger, fromExternalID)
	if s.Limits != nil && !s.Limits.Allow("vehicle-scan:"+key, ScansPerHour, time.Hour) {
		return say(OutMessage{Text: s.t(loc, "bot.limited", nil)})
	}
	u, err := s.botUser(ctx, messenger, fromExternalID)
	known := err == nil
	if err != nil && !errors.Is(err, ErrNotFound) {
		return true, err
	}
	if known {
		loc = s.userLoc(ctx, u.ID)
	}
	invalid := OutMessage{Text: s.t(loc, "outsider.invalid", nil)}
	car, err := s.carByCode(ctx, code)
	if errors.Is(err, ErrNotFound) || known && u.Status == StatusDisabled {
		return say(invalid)
	} else if err != nil {
		return true, err
	}
	// The link opened last is the one meant.
	s.scans.drop(key)
	s.dialogs.drop(key)
	if s.OnDialog != nil {
		s.OnDialog(messenger, fromExternalID)
	}
	if err := dropClaims(ctx, s.R, messenger, fromExternalID); err != nil {
		return true, err
	}
	now := s.Now()
	if known && canCall(u) {
		cars, err := s.R.Vehicles.ByPlate(ctx, car.PlateNorm)
		if err != nil {
			return true, err
		}
		if slices.ContainsFunc(cars, func(v Vehicle) bool { return v.UserID == u.ID }) {
			return say(OutMessage{Text: s.t(loc, "bot.ownCar", nil)})
		}
		// One of our own: the /car dialog with the plate already typed.
		s.dialogs.set(key, dialog{chatID: chatID, plate: car.Plate, expires: now.Add(DialogWait)})
		return say(OutMessage{Text: s.t(loc, "bot.askReason", map[string]any{"Plate": car.Plate}), Keyboard: s.reasonKeyboard(loc)})
	}
	d := scan{code: code, chatID: chatID, expires: now.Add(DialogWait)}
	o, err := s.R.Outsiders.ByAccount(ctx, messenger, fromExternalID)
	switch {
	case err == nil: // they called before: the phone is known
		d.name, d.phone = o.Name, o.Phone
		s.scans.set(key, d, now)
		return say(s.askOutsider(loc, car))
	case !errors.Is(err, ErrNotFound):
		return true, err
	}
	s.scans.set(key, d, now)
	return say(OutMessage{Text: s.t(loc, "outsider.askPhone", map[string]any{"Plate": car.Plate, "Days": int(OutsiderKeep / (24 * time.Hour))}),
		AskPhone: s.I18n.T(loc, "bot.start.button", nil, nil)})
}

// dropClaims forgets the invitation and the guest pass the account opened before but did not accept.
func dropClaims(ctx context.Context, r Repos, messenger, externalID string) error {
	if r.GuestPasses != nil {
		if _, err := r.GuestPasses.TakeClaim(ctx, messenger, externalID, time.Time{}); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	if r.Invitations != nil {
		if _, err := r.Invitations.TakeClaim(ctx, messenger, externalID, time.Time{}); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

// askOutsider asks an outsider what happened, with the reasons as buttons.
func (s *VehicleService) askOutsider(loc string, car Vehicle) OutMessage {
	var rows [][]LinkButton
	for _, r := range CallReasons {
		rows = append(rows, []LinkButton{{Text: s.t(loc, reasonKey(r), nil), Data: scanButtonPrefix + r}})
	}
	return OutMessage{Text: s.t(loc, "bot.askReason", map[string]any{"Plate": car.Plate}), Keyboard: append(rows, s.scanCancel(loc)...)}
}

func (s *VehicleService) scanCancel(loc string) [][]LinkButton {
	return [][]LinkButton{{{Text: s.t(loc, "bot.cancel", nil), Data: scanButtonPrefix + "x"}}}
}

// takePhone takes the phone an account proved (normalized) after it opened a car's code; ok false: it opened none, or
// the phone is a resident's whose account is not connected yet, and the ordinary activation goes on.
func (s *VehicleService) takePhone(ctx context.Context, acct account, name, phone string) (Activation, bool, error) {
	key := dialogKey(acct.typ, acct.externalID)
	d, ok := s.scans.get(key, s.Now())
	if !ok || s.I18n == nil {
		return Activation{}, false, nil
	}
	u, err := s.R.Users.GetByPhone(ctx, phone)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return Activation{}, false, err
	}
	if err == nil {
		if u.Status == StatusAwaitingActivation || canCall(u) {
			s.scans.drop(key)
			return Activation{}, false, nil
		}
		if u.Status == StatusDisabled {
			s.scans.drop(key)
			return Activation{Result: OutsiderRefused}, true, nil
		}
	}
	car, err := s.carByCode(ctx, d.code)
	if errors.Is(err, ErrNotFound) {
		s.scans.drop(key)
		return Activation{Result: OutsiderRefused}, true, nil
	} else if err != nil {
		return Activation{}, false, err
	}
	d.name, d.phone, d.expires = truncateRunes(strings.Join(strings.Fields(name), " "), maxOutsiderName), phone, s.Now().Add(DialogWait)
	s.scans.set(key, d, s.Now())
	m := s.askOutsider(s.I18n.Pick(s.locale(ctx)), car)
	return Activation{Result: OutsiderKnown, Then: &m}, true, nil
}

// scanButton answers an outsider's reason buttons (data after scanButtonPrefix).
func (s *VehicleService) scanButton(ctx context.Context, messenger, key, data string) (ButtonReply, error) {
	loc := s.I18n.Pick(s.locale(ctx))
	done := func(text string) (ButtonReply, error) {
		return ButtonReply{Text: s.t(loc, text, nil), Keyboard: [][]LinkButton{}}, nil
	}
	if data == "x" {
		s.scans.drop(key)
		return done("bot.cancelled")
	}
	d, ok := s.scans.get(key, s.Now())
	if !ok || d.phone == "" || !slices.Contains(CallReasons, data) {
		return done("outsider.scanAgain")
	}
	if data == "other" {
		d.reason, d.expires = data, s.Now().Add(DialogWait)
		s.scans.set(key, d, s.Now())
		return ButtonReply{Text: s.t(loc, "bot.askNote", nil), Keyboard: s.scanCancel(loc)}, nil
	}
	text, err := s.scanCall(ctx, messenger, key, d, data, "")
	if err != nil {
		return ButtonReply{Keep: true}, err
	}
	return done(text)
}

// scanText takes the text of an outsider's "other"; false when the bot waits for none.
func (s *VehicleService) scanText(ctx context.Context, messenger, key, text string) (bool, error) {
	d, ok := s.scans.get(key, s.Now())
	if !ok || d.reason == "" || s.I18n == nil {
		return false, nil
	}
	loc := s.I18n.Pick(s.locale(ctx))
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > MaxCallNote {
		return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(loc, "bot.noteTooLong", nil), Keyboard: s.scanCancel(loc)})
	}
	answer, err := s.scanCall(ctx, messenger, key, d, d.reason, text)
	if err != nil {
		return true, err
	}
	return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(loc, answer, nil)})
}

// scanCall makes the call of a finished dialog and returns the text key of the answer.
func (s *VehicleService) scanCall(ctx context.Context, messenger, key string, d scan, reason, note string) (string, error) {
	s.scans.drop(key)
	o := Outsider{Messenger: messenger, ExternalID: strings.TrimPrefix(key, messenger+":"), ChatID: d.chatID, Name: d.name, Phone: d.phone}
	_, err := s.callByCode(ctx, d.code, o, reason, note)
	switch {
	case errors.Is(err, ErrRateLimited):
		return "bot.limited", nil
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrForbidden):
		return "outsider.invalid", nil
	case err != nil:
		return "", err
	}
	return "bot.sent", nil
}

// outsiderHashes name an outsider in the blocks: their account and their phone.
func (s *VehicleService) outsiderHashes(o Outsider) [][]byte {
	return [][]byte{HashSecret(s.Secret, "vehicle-block:account:"+o.Messenger+":"+o.ExternalID),
		HashSecret(s.Secret, "vehicle-block:phone:"+o.Phone)}
}

// blockOutsider stops the outsider behind a call from calling the car again.
func (s *VehicleService) blockOutsider(ctx context.Context, outsiderID int64, vehicleID *int64) error {
	if vehicleID == nil { // the car is gone, and its code with it
		return nil
	}
	o, err := s.R.Outsiders.Get(ctx, outsiderID)
	if err != nil {
		return err
	}
	return s.R.Outsiders.Block(ctx, *vehicleID, s.outsiderHashes(o), s.Now())
}

// callByCode is an outsider's call by a car's code. It reaches the person who printed the code and nobody else who
// registered the plate: anyone may register a plate, and the call carries the outsider's phone.
func (s *VehicleService) callByCode(ctx context.Context, code string, o Outsider, reason, note string) (VehicleCall, error) {
	var out VehicleCall
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		car, err := s.carByCode(ctx, code)
		if err != nil {
			return err
		}
		in, norm, err := cleanCall(CallInput{Plate: car.Plate, Reason: reason, Note: note})
		if err != nil {
			return err
		}
		if u, err := s.R.Users.GetByPhone(ctx, o.Phone); err == nil && u.Status == StatusDisabled {
			return ErrForbidden
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if blocked, err := s.R.Outsiders.Blocked(ctx, car.ID, s.outsiderHashes(o)); err != nil {
			return err
		} else if blocked {
			return ErrForbidden
		}
		set, err := s.Settings(ctx)
		if err != nil {
			return err
		}
		now := s.Now()
		day := now.Add(-24 * time.Hour)
		if n, err := s.R.VehicleCalls.OutsiderCallsTo(ctx, car.ID, day); err != nil {
			return err
		} else if n >= set.QRCarPerDay {
			return ErrRateLimited
		}
		o.LastCallAt = now
		if err := s.R.Outsiders.Save(ctx, &o); err != nil {
			return err
		}
		by := CallCaller{Outsider: o.ID}
		// The limits of a refused call roll the saved person back with the transaction.
		if err := s.checkLimits(ctx, by, norm, VehicleSettings{CallsPerDay: set.QRCallerPerDay, SamePlateMinutes: set.SamePlateMinutes}); err != nil {
			return err
		}
		carID := car.ID
		out = VehicleCall{Plate: norm, PlateNorm: norm, Reason: in.Reason, Note: in.Note, State: CallOpen, Outsider: true, OutsiderID: &o.ID,
			CreatedAt: now, ExpiresAt: now.Add(time.Duration(set.CallMinutes) * time.Minute),
			Targets: []CallTarget{{UserID: car.UserID, VehicleID: &carID, CarName: car.Name, CarPlate: car.Plate}}}
		if err := s.R.VehicleCalls.Create(ctx, &out); err != nil {
			return err
		}
		if err := s.R.Audit.Add(ctx, AuditEntry{At: now, Action: ActVehicleCalled, Target: VehicleCallTarget(out.ID),
			Details: map[string]any{"plate": norm, "reason": in.Reason, "owners": []int64{car.UserID}, "outsider": true}}); err != nil {
			return err
		}
		s.callEvent(ctx, out, "created", nil)
		return s.notifyOwners(ctx, out)
	})
	return out, err
}

// outsiderPerson is the outsider who made a call, as the owner and the staff see them.
func (s *VehicleService) outsiderPerson(ctx context.Context, c VehicleCall) (*CallPerson, error) {
	p := &CallPerson{Outsider: true, Erased: true}
	if c.OutsiderID == nil {
		return p, nil
	}
	o, err := s.R.Outsiders.Get(ctx, *c.OutsiderID)
	if errors.Is(err, ErrNotFound) {
		return p, nil
	} else if err != nil {
		return nil, err
	}
	return &CallPerson{Outsider: true, Name: o.Name, Phone: o.Phone}, nil
}

// tellOutsider tells an outsider what the owner answered, or that they did not (an empty target). An owner who sends
// their number sends the number alone: no name, no premises.
func (s *VehicleService) tellOutsider(ctx context.Context, c VehicleCall, t CallTarget) error {
	if c.OutsiderID == nil {
		return nil
	}
	o, err := s.R.Outsiders.Get(ctx, *c.OutsiderID)
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	data := map[string]any{"Plate": "<b>" + esc(c.Plate) + "</b>"}
	key := "caller." + t.Answer
	switch t.Answer {
	case "":
		key = "outsider.expired"
	case AnswerPhone:
		u, err := s.R.Users.Get(ctx, t.UserID)
		if err != nil {
			return err
		}
		data["Who"] = esc(u.Phone)
	}
	_, err = s.Notifier.SendPrivate(ctx, o.Messenger, o.ChatID, OutMessage{Text: s.t(s.I18n.Pick(s.locale(ctx)), key, data), HTML: true}, callerOrigin(c.ID))
	return err
}

// Forget ends an account's dialogs: it opened a code of something else.
func (s *VehicleService) Forget(messenger, externalID string) {
	key := dialogKey(messenger, externalID)
	s.scans.drop(key)
	s.dialogs.drop(key)
}
