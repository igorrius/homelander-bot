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
)

// How a found animal reached its owner.
const (
	PetViaCode  = "code"  // our own code
	PetViaTag   = "tag"   // another service's tag
	PetViaPhoto = "photo" // no tag: a photo to everyone with a pet of that kind
)

const (
	// MaxPetNote is the longest note about where the animal is.
	MaxPetNote = 200
	// petOutsiderCalls is how many calls from outside one pet may get in a day.
	petOutsiderCalls = 10
	// PetLookupsPerHour is how many codes a person may try in an hour, registered or not.
	PetLookupsPerHour = 20
)

// PetCall tells the owner that their animal was found. The states and answers are those of a car's call: for a photo,
// "coming" says "it's mine" and "cant" "not mine".
type PetCall struct {
	ID         int64
	Via        string
	CallerID   *int64
	Outsider   bool
	OutsiderID *int64
	Kind       string
	Note       string
	PhotoID    *int64
	Lat, Lon   *float64
	State      string
	Answer     string
	AnsweredBy *int64
	AnsweredAt *time.Time
	WaitedAt   *time.Time // when the finder heard that nobody answered yet
	Announced  bool       // the photo went to the chats, so every resident may see it
	CreatedAt  time.Time
	ExpiresAt  time.Time
	Targets    []PetCallTarget
}

// PetCallTarget is an owner a call reached.
type PetCallTarget struct {
	CallID     int64
	UserID     int64
	PetID      *int64
	About      string
	Answer     string
	AnsweredAt *time.Time
}

// Target returns the call's target for a user.
func (c PetCall) Target(userID int64) (PetCallTarget, bool) {
	for _, t := range c.Targets {
		if t.UserID == userID {
			return t, true
		}
	}
	return PetCallTarget{}, false
}

// answersLeft are the answers an owner may still give, in the order of the buttons.
func (c PetCall) answersLeft(t PetCallTarget, now time.Time) []string {
	switch {
	case !now.Before(c.ExpiresAt) || c.State == CallDeclined || c.State == CallExpired:
		return []string{}
	case t.Answer == AnswerComing:
		return []string{AnswerPhone}
	case t.Answer != "":
		return []string{}
	case c.Via == PetViaPhoto:
		// Whoever says "mine" first may be wrong: the others may still say it too.
		return []string{AnswerComing, AnswerCant}
	case c.State == CallOpen:
		return []string{AnswerComing, AnswerPhone, AnswerCant, AnswerSpam}
	}
	return []string{}
}

// PetCallQuery filters calls.
type PetCallQuery struct {
	CallerID int64
	TargetID int64
	Since    time.Time
	Limit    int
	Offset   int
}

// PetCallRepo stores calls.
type PetCallRepo interface {
	Create(ctx context.Context, c *PetCall) error
	Get(ctx context.Context, id int64) (PetCall, error)
	// Update saves the state, the answer, the waiting and the end, not the targets.
	Update(ctx context.Context, c PetCall) error
	// SaveTarget adds an owner to a call, or saves their answer.
	SaveTarget(ctx context.Context, t PetCallTarget) error
	List(ctx context.Context, q PetCallQuery) ([]PetCall, int, error)
	// Found returns the live photo calls.
	Found(ctx context.Context, now time.Time) ([]PetCall, error)
	// CountBy counts the calls of a person (or of an outsider) since a time; SpamMarks the spam answers to them.
	CountBy(ctx context.Context, userID, outsiderID int64, since time.Time) (int, error)
	SpamMarks(ctx context.Context, userID, outsiderID int64, since time.Time) (int, error)
	// OutsiderCallsTo counts the calls from outside about a pet since a time.
	OutsiderCallsTo(ctx context.Context, petID int64, since time.Time) (int, error)
	// Due returns the open calls made before waitBefore whose finder was not told yet, and the calls past their end.
	Due(ctx context.Context, waitBefore, now time.Time) ([]PetCall, error)
	// DeleteBefore drops the calls made before t and returns their photos.
	DeleteBefore(ctx context.Context, t time.Time) (photos []int64, err error)
	EraseCaller(ctx context.Context, userID int64, now time.Time) (photos []int64, err error)
	AddMessage(ctx context.Context, m CallMessage) error
	Messages(ctx context.Context, callID int64) ([]CallMessage, error)
	Days(ctx context.Context, since time.Time) ([]CallDay, error)
}

// PetCallAudit is the audit target of a call.
func PetCallAudit(id int64) string { return "pet_call:" + strconv.FormatInt(id, 10) }

// Call audit actions.
const (
	ActPetCalled      = "pets.called"
	ActPetCallAnswer  = "pets.call_answered"
	ActPetPhoneShared = "pets.phone_shared"
	ActPetCallSpam    = "pets.call_spam"
	ActPetAnnounced   = "pets.call_announced"
	ActPetCallClosed  = "pets.call_closed"
)

// Refusals of a code, as field errors.
const (
	PetNotRegistered = "not_registered"
	PetOwn           = "own_pet"
)

// FoundInput is what a finder in the cabinet says: a code, or the kind and a photo of an animal without one.
type FoundInput struct {
	Code    string
	Kind    string
	PhotoID int64
	Note    string
}

// petPlace is where a finder says the animal is.
type petPlace struct {
	note     string
	lat, lon *float64
}

// Found tells the owner of an animal someone here found: by its code, or by a photo.
func (s *PetService) Found(ctx context.Context, userID int64, in FoundInput, a Actor) (PetCall, error) {
	return s.found(ctx, userID, in, petPlace{}, a)
}

// found is Found with a place on the map, when the finder sent one.
func (s *PetService) found(ctx context.Context, userID int64, in FoundInput, at petPlace, a Actor) (PetCall, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return PetCall{}, err
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return PetCall{}, err
	}
	if !petPerson(u) {
		return PetCall{}, ErrForbidden
	}
	in.Note, in.Code = strings.TrimSpace(in.Note), strings.TrimSpace(in.Code)
	v := validation{}
	if utf8.RuneCountInString(in.Note) > MaxPetNote {
		v.add("note", "too_long")
	}
	var code petCode
	if in.Code != "" {
		var ok bool
		if code, ok = s.readPetCode(in.Code); !ok {
			v.add("code", "invalid")
		}
	} else {
		if !petKind(in.Kind) {
			v.add("kind", "invalid")
		}
		if in.PhotoID == 0 {
			v.add("photo", "required")
		}
	}
	if err := v.err(); err != nil {
		return PetCall{}, err
	}
	// Every code counts, registered or not, and before the lookup: codes can't be tried one after another.
	if in.Code != "" && !s.mayLookUp(userID) {
		return PetCall{}, ErrRateLimited
	}
	var out PetCall
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		c := PetCall{Kind: in.Kind, Note: in.Note, CallerID: &userID, Lat: at.lat, Lon: at.lon}
		if in.Code != "" {
			via, pets, err := s.othersPets(ctx, userID, code)
			if err != nil {
				return err
			}
			c.Via, c.Kind = via, pets[0].Kind
			if c.Targets, err = s.targets(ctx, pets, via); err != nil {
				return err
			}
		} else {
			pets, err := s.R.Pets.ByKind(ctx, in.Kind)
			if err != nil {
				return err
			}
			if pets, err = s.reachable(ctx, pets); err != nil {
				return err
			}
			ours, err := s.ours(ctx, userID)
			if err != nil {
				return err
			}
			pets = slices.DeleteFunc(pets, func(p Pet) bool { return slices.ContainsFunc(ours, func(o Pet) bool { return o.ID == p.ID }) })
			if c.PhotoID, err = s.takePhoto(ctx, userID, in.PhotoID); err != nil {
				return err
			}
			c.Via = PetViaPhoto
			if c.Targets, err = s.targets(ctx, pets, PetViaPhoto); err != nil {
				return err
			}
		}
		out, err = s.place(ctx, c, a)
		return err
	})
	return out, err
}

func (s *PetService) mayLookUp(userID int64) bool {
	return s.Limits == nil || s.Limits.Allow("pet-code:"+strconv.FormatInt(userID, 10), PetLookupsPerHour, time.Hour)
}

// checkCode says whether a typed code names someone else's pet, with the refusals of Found.
func (s *PetService) checkCode(ctx context.Context, userID int64, raw string) error {
	code, ok := s.readPetCode(raw)
	if !ok {
		return &ValidationError{Fields: map[string]string{"code": "invalid"}}
	}
	if !s.mayLookUp(userID) {
		return ErrRateLimited
	}
	_, _, err := s.othersPets(ctx, userID, code)
	return err
}

// othersPets finds the pets a code names; a refusal when it names none or the finder's own.
func (s *PetService) othersPets(ctx context.Context, userID int64, code petCode) (string, []Pet, error) {
	via, pets, err := s.lookup(ctx, code)
	if err != nil {
		return "", nil, err
	}
	ours, err := s.ours(ctx, userID)
	switch {
	case err != nil:
		return "", nil, err
	case len(pets) == 0:
		return "", nil, &ValidationError{Fields: map[string]string{"code": PetNotRegistered}}
	case slices.ContainsFunc(pets, func(p Pet) bool {
		return slices.ContainsFunc(ours, func(o Pet) bool { return o.ID == p.ID })
	}):
		return "", nil, &ValidationError{Fields: map[string]string{"code": PetOwn}}
	}
	return via, pets, nil
}

// lookup finds the pets a code names.
func (s *PetService) lookup(ctx context.Context, c petCode) (string, []Pet, error) {
	if c.own != "" {
		p, _, err := s.byCode(ctx, c.own)
		if err == nil {
			return PetViaCode, []Pet{p}, nil
		} else if !errors.Is(err, ErrNotFound) {
			return "", nil, err
		}
	}
	if c.tag == "" {
		return "", nil, nil
	}
	all, err := s.R.Pets.Tagged(ctx)
	if err != nil {
		return "", nil, err
	}
	key := tagKey(c.tag)
	all = slices.DeleteFunc(all, func(p Pet) bool { return tagKey(p.Tag) != key })
	// A code read exactly beats one that only looks alike.
	if slices.ContainsFunc(all, func(p Pet) bool { return p.Tag == c.tag }) {
		all = slices.DeleteFunc(all, func(p Pet) bool { return p.Tag != c.tag })
	}
	all, err = s.reachable(ctx, all)
	return PetViaTag, all, err
}

// reachable leaves the pets whose owners still live here.
func (s *PetService) reachable(ctx context.Context, pets []Pet) ([]Pet, error) {
	ok := map[int64]bool{}
	for _, p := range pets {
		if _, seen := ok[p.UserID]; seen {
			continue
		}
		u, err := s.R.Users.Get(ctx, p.UserID)
		if err != nil {
			return nil, err
		}
		ok[p.UserID] = petPerson(u)
	}
	return slices.DeleteFunc(pets, func(p Pet) bool { return !ok[p.UserID] }), nil
}

// petTargets are the owners of pets, each once. An owner of several of the kind hears of no particular one.
func petTargets(pets []Pet) []PetCallTarget {
	var out []PetCallTarget
	at := map[int64]int{}
	for _, p := range pets {
		if i, ok := at[p.UserID]; ok {
			out[i].PetID, out[i].About = nil, ""
			continue
		}
		at[p.UserID] = len(out)
		id := p.ID
		out = append(out, PetCallTarget{UserID: p.UserID, PetID: &id, About: p.About})
	}
	return out
}

// place checks the caller's limits, keeps the call and sends it. Call it in a transaction.
func (s *PetService) place(ctx context.Context, c PetCall, a Actor) (PetCall, error) {
	set, err := s.Settings(ctx)
	if err != nil {
		return c, err
	}
	now := s.Now()
	day := now.Add(-24 * time.Hour)
	var user, outsider int64
	if c.CallerID != nil {
		user = *c.CallerID
	}
	if c.OutsiderID != nil {
		outsider = *c.OutsiderID
	}
	if n, err := s.R.PetCalls.CountBy(ctx, user, outsider, day); err != nil {
		return c, err
	} else if n >= set.PersonPerDay {
		return c, ErrRateLimited
	}
	if n, err := s.R.PetCalls.SpamMarks(ctx, user, outsider, day); err != nil {
		return c, err
	} else if n >= SpamBlockMarks {
		return c, ErrRateLimited
	}
	c.State, c.CreatedAt, c.ExpiresAt = CallOpen, now, now.Add(time.Duration(set.CallHours)*time.Hour)
	if err := s.R.PetCalls.Create(ctx, &c); err != nil {
		return c, err
	}
	if err := s.audit(ctx, a, ActPetCalled, PetCallAudit(c.ID), map[string]any{"via": c.Via, "kind": c.Kind, "owners": len(c.Targets),
		"outsider": c.Outsider}); err != nil {
		return c, err
	}
	return c, s.notifyOwners(ctx, c)
}

// callByCode is a call from the bot by a code of ours: from a resident (o nil) or from outside.
func (s *PetService) callByCode(ctx context.Context, code string, userID int64, o *Outsider, at petPlace) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, _, err := s.byCode(ctx, code)
		if err != nil {
			return err
		}
		c := PetCall{Via: PetViaCode, Kind: p.Kind, Note: at.note, Lat: at.lat, Lon: at.lon}
		if c.Targets, err = s.targets(ctx, []Pet{p}, PetViaCode); err != nil {
			return err
		}
		if o == nil {
			c.CallerID = &userID
			_, err := s.place(ctx, c, Actor{UserID: &userID})
			return err
		}
		if u, err := s.R.Users.GetByPhone(ctx, o.Phone); err == nil && u.Status == StatusDisabled {
			return ErrForbidden
		} else if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if blocked, err := s.R.Pets.Blocked(ctx, p.ID, s.outsiderHashes(*o)); err != nil {
			return err
		} else if blocked {
			return ErrForbidden
		}
		if n, err := s.R.PetCalls.OutsiderCallsTo(ctx, p.ID, s.Now().Add(-24*time.Hour)); err != nil {
			return err
		} else if n >= petOutsiderCalls {
			return ErrRateLimited
		}
		// A refusal further on rolls the saved person back with the transaction.
		o.LastCallAt = s.Now()
		if err := s.R.Outsiders.Save(ctx, o); err != nil {
			return err
		}
		c.Outsider, c.OutsiderID = true, &o.ID
		_, err = s.place(ctx, c, Actor{})
		return err
	})
}

func (s *PetService) outsiderHashes(o Outsider) [][]byte {
	return [][]byte{HashSecret(s.Secret, "pet-block:account:"+o.Messenger+":"+o.ExternalID),
		HashSecret(s.Secret, "pet-block:phone:"+o.Phone)}
}

// Answer records an owner's answer, from the bot or the cabinet. A photo shown to everyone may be answered by any
// resident.
func (s *PetService) Answer(ctx context.Context, userID, callID int64, answer string, a Actor) (PetCall, error) {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return PetCall{}, err
	}
	var out PetCall
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		c, err := s.R.PetCalls.Get(ctx, callID)
		if err != nil {
			return err
		}
		t, ok := c.Target(userID)
		if !ok {
			if seen, err := s.maySee(ctx, userID, c); err != nil {
				return err
			} else if !seen {
				return ErrNotFound
			}
			t = PetCallTarget{CallID: c.ID, UserID: userID}
			c.Targets = append(c.Targets, t)
		}
		now := s.Now()
		if !slices.Contains(c.answersLeft(t, now), answer) {
			return ErrCallClosed
		}
		t.Answer, t.AnsweredAt = answer, &now
		if err := s.R.PetCalls.SaveTarget(ctx, t); err != nil {
			return err
		}
		left := false
		for i := range c.Targets {
			if c.Targets[i].UserID == userID {
				c.Targets[i] = t
			}
			left = left || c.Targets[i].Answer == ""
		}
		action := ActPetCallAnswer
		switch answer {
		case AnswerComing, AnswerPhone:
			c.State, c.Answer, c.AnsweredBy, c.AnsweredAt = CallAnswered, answer, &userID, &now
			if answer == AnswerPhone {
				action = ActPetPhoneShared
			}
		default:
			if answer == AnswerSpam {
				action = ActPetCallSpam
				if err := s.block(ctx, c, t); err != nil {
					return err
				}
			}
			// "Not mine" from everyone does not end a photo: someone without a pet on record may know it.
			if !left && c.Via != PetViaPhoto {
				c.State = CallDeclined
			}
		}
		if err := s.R.PetCalls.Update(ctx, c); err != nil {
			return err
		}
		out = c
		if err := s.audit(ctx, a, action, PetCallAudit(c.ID), map[string]any{"answer": answer}); err != nil {
			return err
		}
		if c.Via != PetViaPhoto || answer != AnswerCant { // "not mine" is no news to the finder
			if err := s.tellFinder(ctx, c, answer, userID); err != nil {
				return err
			}
		}
		return s.refresh(ctx, c)
	})
	return out, err
}

func (s *PetService) block(ctx context.Context, c PetCall, t PetCallTarget) error {
	if c.OutsiderID == nil || t.PetID == nil {
		return nil
	}
	o, err := s.R.Outsiders.Get(ctx, *c.OutsiderID)
	if err != nil {
		return err
	}
	return s.R.Pets.Block(ctx, *t.PetID, s.outsiderHashes(o), s.Now())
}

// maySee says whether a person the call did not reach may see a found animal: once it was shown in the chats, or when
// they have added a pet of that kind since.
func (s *PetService) maySee(ctx context.Context, userID int64, c PetCall) (bool, error) {
	if c.Via != PetViaPhoto || c.CallerID != nil && *c.CallerID == userID {
		return false, nil
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil || !petPerson(u) {
		return false, err
	}
	if c.Announced {
		return true, nil
	}
	mine, err := s.ours(ctx, userID)
	return slices.ContainsFunc(mine, func(p Pet) bool { return p.Kind == c.Kind }), err
}

// Close ends a call its finder made: the animal is home, or gone.
func (s *PetService) Close(ctx context.Context, userID, callID int64, a Actor) error {
	if err := s.Modules.Require(ctx, PetsCode); err != nil {
		return err
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		c, err := s.R.PetCalls.Get(ctx, callID)
		if err != nil {
			return err
		}
		if c.CallerID == nil || *c.CallerID != userID {
			return ErrNotFound
		}
		if !s.Now().Before(c.ExpiresAt) {
			return ErrCallClosed
		}
		if err := s.end(ctx, c); err != nil {
			return err
		}
		return s.audit(ctx, a, ActPetCallClosed, PetCallAudit(c.ID), nil)
	})
}

// end stops a call taking answers.
func (s *PetService) end(ctx context.Context, c PetCall) error {
	if c.State == CallOpen {
		c.State = CallExpired
	}
	c.ExpiresAt = s.Now()
	if err := s.R.PetCalls.Update(ctx, c); err != nil {
		return err
	}
	return s.refresh(ctx, c)
}

// RunCalls tells finders nobody answered yet, shows unanswered photos in the chats, ends the calls whose time ran out
// and drops the old ones. It returns how many calls it touched.
func (s *PetService) RunCalls(ctx context.Context) (int, error) {
	now := s.Now()
	// Old calls and photos go on time even while the module is off.
	if err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		photos, err := s.R.PetCalls.DeleteBefore(ctx, now.Add(-CallKeep))
		if err == nil {
			s.dropPhotos(ctx, photos...)
		}
		return err
	}); err != nil {
		return 0, err
	}
	if on, err := s.Modules.Enabled(ctx, PetsCode); err != nil || !on {
		return 0, err
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return 0, err
	}
	due, err := s.R.PetCalls.Due(ctx, now.Add(-time.Duration(set.WaitMinutes)*time.Minute), now)
	if err != nil {
		return 0, err
	}
	var errs []error
	for _, c := range due {
		errs = append(errs, s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			if now.Before(c.ExpiresAt) {
				return s.waited(ctx, c, set)
			}
			if c.State == CallOpen {
				if err := s.tellFinder(ctx, c, "expired", 0); err != nil {
					return err
				}
			}
			return s.end(ctx, c)
		}))
	}
	return len(due), errors.Join(errs...)
}

// waited is what happens when nobody answered in time.
func (s *PetService) waited(ctx context.Context, c PetCall, set PetSettings) error {
	now := s.Now()
	c.WaitedAt = &now
	c.Announced = c.Via == PetViaPhoto && set.AnnounceLabelID != 0
	if err := s.R.PetCalls.Update(ctx, c); err != nil {
		return err
	}
	key := "waiting"
	if c.Announced {
		key = "announced"
		if err := s.announce(ctx, c, set.AnnounceLabelID); err != nil {
			return err
		}
	}
	if !c.Announced && len(c.Targets) == 0 {
		return nil // nobody has such a pet: the finder heard so at once, and there is no one to wait for
	}
	return s.tellFinder(ctx, c, key, 0)
}

// RunTimer moves calls on until ctx is done.
func (s *PetService) RunTimer(ctx context.Context, log *slog.Logger) {
	go s.shrinkOnce(ctx, log)
	tk := time.NewTicker(20 * time.Second)
	defer tk.Stop()
	for {
		if _, err := s.RunCalls(ctx); err != nil && ctx.Err() == nil {
			log.Warn("pet calls round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
	}
}
