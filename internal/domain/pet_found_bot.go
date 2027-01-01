package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"
)

// "I found an animal" in the bot: /pet asks for a photo or the code on the tag, then, for a photo, the kind, then where
// the animal is; the call goes out like one from the cabinet.

type petStep int

const (
	petStepWhat petStep = iota + 1 // a photo, or the code on the tag
	petStepKind
	petStepPlace
)

// petFound is the part of a dialog that /pet fills in.
type petFound struct {
	step    petStep
	code    string
	kind    string
	photoID int64
}

const petScanPath = "/my/pets?found=1"

var petKindIcons = map[string]string{"dog": "🐕 ", "cat": "🐈 ", "other": "🐾 "}

// InMenuFor says whether /pet is in the person's menu: while the module is on, for a resident or a holder of pets.manage.
func (s *PetService) InMenuFor(ctx context.Context, u User) bool {
	if !petPerson(u) {
		return false
	}
	on, err := s.Modules.Enabled(ctx, PetsCode)
	return err == nil && on
}

// OnCommand answers /pet: it asks for a photo of the animal or the code on its tag.
func (s *PetService) OnCommand(ctx context.Context, messenger, fromExternalID, chatID string) (bool, error) {
	if on, err := s.Modules.Enabled(ctx, PetsCode); err != nil || !on || s.I18n == nil {
		return false, err
	}
	u, known, err := s.botUser(ctx, messenger, fromExternalID)
	if err != nil || !known {
		return false, err
	}
	loc := s.dialogLoc(ctx, u.ID)
	if !petPerson(u) {
		return true, s.say(ctx, messenger, chatID, OutMessage{Text: s.t(loc, "bot.noAccess", nil)})
	}
	// The command given last is the one meant: a project's dialog would take the photo otherwise.
	if s.OnDialog != nil {
		s.OnDialog(messenger, fromExternalID)
	}
	if err := s.R.Projects.DropDialog(ctx, messenger, fromExternalID); err != nil {
		return true, err
	}
	s.dialogs.set(dialogKey(messenger, fromExternalID), petDialog{chatID: chatID, userID: u.ID, found: &petFound{step: petStepWhat}}, s.Now())
	m, err := s.askFound(ctx, loc, petFound{step: petStepWhat})
	if err != nil {
		return true, err
	}
	return true, s.say(ctx, messenger, chatID, m)
}

// askFound is the question of a step.
func (s *PetService) askFound(ctx context.Context, loc string, f petFound) (OutMessage, error) {
	cancel := []LinkButton{{Text: s.t(loc, "bot.cancel", nil), Data: PetButtonPrefix + "x"}}
	switch f.step {
	case petStepKind:
		var kinds []LinkButton
		for _, k := range PetKinds {
			kinds = append(kinds, LinkButton{Text: petKindIcons[k] + s.t(loc, "kind."+kindKey(k), nil), Data: PetButtonPrefix + "k:" + k})
		}
		return OutMessage{Text: s.t(loc, "bot.askKind", nil), Keyboard: [][]LinkButton{kinds, cancel}}, nil
	case petStepPlace:
		return OutMessage{Text: s.t(loc, "bot.askPlace", nil), Keyboard: [][]LinkButton{
			{{Text: s.t(loc, "bot.skip", nil), Data: PetButtonPrefix + "f"}}, cancel}}, nil
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return OutMessage{}, err
	}
	kb := [][]LinkButton{cancel}
	if s.LoginLink != nil {
		kb = [][]LinkButton{{{Text: s.t(loc, "bot.scan", nil), Data: PetButtonPrefix + "s"}}, cancel}
	}
	return OutMessage{Text: s.t(loc, "bot.askFound", map[string]any{"Chat": set.AnnounceLabelID != 0}), Keyboard: kb}, nil
}

// again repeats the question of the dialog's step under another text; "" keeps its own.
func (s *PetService) again(ctx context.Context, messenger, loc string, d petDialog, key string) (bool, error) {
	m, err := s.askFound(ctx, loc, *d.found)
	if err != nil {
		return true, err
	}
	if key != "" {
		m.Text = s.t(loc, key, nil)
	}
	return true, s.say(ctx, messenger, d.chatID, m)
}

// foundDialog is the account's open /pet dialog; false when it has none or the module is off.
func (s *PetService) foundDialog(ctx context.Context, messenger, externalID string) (petDialog, bool, error) {
	key := dialogKey(messenger, externalID)
	d, ok := s.dialogs.get(key, s.Now())
	if !ok || d.found == nil || s.I18n == nil {
		return petDialog{}, false, nil
	}
	if on, err := s.Modules.Enabled(ctx, PetsCode); err != nil || !on {
		s.dialogs.drop(key)
		return petDialog{}, false, err
	}
	return d, true, nil
}

// next moves a dialog on. The steps are copied: another goroutine may hold the old ones.
func (s *PetService) next(messenger, externalID string, d petDialog, f petFound) petDialog {
	d.found = &f
	s.dialogs.set(dialogKey(messenger, externalID), d, s.Now())
	return d
}

// OnFile takes the photo of a found animal.
func (s *PetService) OnFile(ctx context.Context, messenger, fromExternalID string, f IncomingFile) (bool, error) {
	d, ok, err := s.foundDialog(ctx, messenger, fromExternalID)
	if err != nil || !ok {
		return false, err
	}
	if d.found.step != petStepWhat {
		return true, nil // the rest of an album: the first photo is the one
	}
	loc := s.dialogLoc(ctx, d.userID)
	id, bad, err := s.botPhoto(ctx, messenger, d.userID, f)
	if err != nil {
		return true, err
	}
	if bad != "" {
		return s.again(ctx, messenger, loc, d, bad)
	}
	return s.again(ctx, messenger, loc, s.next(messenger, fromExternalID, d, petFound{step: petStepKind, photoID: id}), "")
}

// botPhoto keeps a photo sent to the bot; bad is the text key of why it can't.
func (s *PetService) botPhoto(ctx context.Context, messenger string, userID int64, f IncomingFile) (id int64, bad string, err error) {
	ms, err := s.Messengers.Get(messenger)
	if err != nil {
		return 0, "", err
	}
	fetch, ok := ms.(FileFetcher)
	if !ok {
		return 0, "bot.photoFailed", nil
	}
	if f.Size > MaxDocumentSize {
		return 0, "bot.photoBad", nil
	}
	data, err := fetch.FetchFile(ctx, f.ID, MaxDocumentSize)
	if errors.Is(err, ErrFileTooBig) {
		return 0, "bot.photoBad", nil
	} else if err != nil {
		return 0, "bot.photoFailed", nil
	}
	name := f.Name
	if name == "" {
		name = "photo.jpg"
	}
	kept, err := s.UploadPhoto(ctx, userID, UploadFile{Name: name, Data: data})
	var ve *ValidationError
	if errors.As(err, &ve) {
		return 0, "bot.photoBad", nil
	}
	return kept.ID, "", err
}

// foundText takes the code on the tag or the place, whichever the dialog waits for.
func (s *PetService) foundText(ctx context.Context, messenger, externalID string, d petDialog, text string) (bool, error) {
	loc := s.dialogLoc(ctx, d.userID)
	switch d.found.step {
	case petStepPlace:
		if utf8.RuneCountInString(text) > MaxPetNote {
			return s.again(ctx, messenger, loc, d, "bot.noteTooLong")
		}
		return s.foundPlace(ctx, messenger, externalID, petPlace{note: text})
	case petStepKind:
		return s.again(ctx, messenger, loc, d, "")
	}
	if err := s.checkCode(ctx, d.userID, text); err != nil {
		key, err := petRefusal(err)
		if err != nil {
			return true, err
		}
		return s.again(ctx, messenger, loc, d, key)
	}
	return s.again(ctx, messenger, loc, s.next(messenger, externalID, d, petFound{step: petStepPlace, code: text}), "")
}

// foundPlace ends a dialog with the place, and says how it went.
func (s *PetService) foundPlace(ctx context.Context, messenger, externalID string, at petPlace) (bool, error) {
	d, ok := s.dialogs.get(dialogKey(messenger, externalID), s.Now())
	if !ok {
		return false, nil
	}
	text, err := s.foundCall(ctx, messenger, externalID, at)
	if err != nil {
		return true, err
	}
	return true, s.say(ctx, messenger, d.chatID, OutMessage{Text: s.t(s.dialogLoc(ctx, d.userID), text, nil)})
}

// foundCall makes the call of a finished /pet dialog and returns the text key of the answer.
func (s *PetService) foundCall(ctx context.Context, messenger, externalID string, at petPlace) (string, error) {
	d, ok := s.dialogs.take(dialogKey(messenger, externalID), s.Now())
	if !ok || d.found == nil || d.found.step != petStepPlace {
		return "bot.again", nil
	}
	f := *d.found
	c, err := s.found(ctx, d.userID, FoundInput{Code: f.code, Kind: f.kind, PhotoID: f.photoID, Note: at.note}, at, Actor{UserID: &d.userID})
	switch {
	case err != nil:
		return petRefusal(err)
	case c.Via != PetViaPhoto:
		return "bot.sent", nil
	case len(c.Targets) > 0:
		return "bot.sentPhoto", nil
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return "", err
	}
	if set.AnnounceLabelID != 0 {
		return "bot.sentChat", nil
	}
	return "bot.sentNobody", nil
}

// petRefusal is the text key of why a call can't be made; any other error is returned.
func petRefusal(err error) (string, error) {
	var ve *ValidationError
	switch {
	case errors.Is(err, ErrRateLimited):
		return "bot.limited", nil
	case errors.Is(err, ErrForbidden), errors.Is(err, ErrNotFound):
		return "bot.noAccess", nil
	case !errors.As(err, &ve):
		return "", err
	}
	switch ve.Fields["code"] {
	case PetNotRegistered:
		return "bot.notRegistered", nil
	case PetOwn:
		return "bot.ownTag", nil
	case "invalid":
		return "bot.badCode", nil
	}
	return "bot.again", nil
}

// foundButton answers the buttons of a /pet dialog: f calls without the place, s opens the scanner, k:<kind>; ok false:
// another button.
func (s *PetService) foundButton(ctx context.Context, messenger, externalID, step string) (r ButtonReply, ok bool, err error) {
	kind, isKind := strings.CutPrefix(step, "k:")
	if step != "f" && step != "s" && !isKind {
		return ButtonReply{}, false, nil
	}
	done := func(loc, key string) (ButtonReply, bool, error) {
		return ButtonReply{Text: s.t(loc, key, nil), Keyboard: [][]LinkButton{}}, true, nil
	}
	keep := ButtonReply{Keep: true}
	u, known, err := s.botUser(ctx, messenger, externalID)
	if err != nil || !known {
		return keep, true, err
	}
	loc := s.dialogLoc(ctx, u.ID)
	d, open, err := s.foundDialog(ctx, messenger, externalID)
	if err != nil {
		return keep, true, err
	}
	want := map[bool]petStep{true: petStepKind, false: petStepPlace}[isKind]
	if step == "s" {
		want = petStepWhat
	}
	if !open || d.found.step != want {
		return done(loc, "bot.again")
	}
	switch {
	case step == "f":
		key, err := s.foundCall(ctx, messenger, externalID, petPlace{})
		if err != nil {
			return keep, true, err
		}
		return done(loc, key)
	case step == "s":
		link, err := s.LoginLink(ctx, u.ID, petScanPath)
		if errors.Is(err, ErrRateLimited) {
			return ButtonReply{Keep: true, Toast: s.t(loc, "bot.tooManyLinks", nil)}, true, nil
		} else if err != nil {
			return keep, true, err
		}
		s.Forget(messenger, externalID)
		m := linkMessage(s.t(loc, "bot.openScan", nil), s.t(loc, "bot.openScanButton", nil), link)
		r := ButtonReply{Text: m.Text, Keyboard: [][]LinkButton{}}
		if len(m.Buttons) > 0 {
			r.Keyboard = [][]LinkButton{m.Buttons}
		}
		return r, true, nil
	case !slices.Contains(PetKinds, kind):
		return keep, true, ErrNotFound
	}
	d = s.next(messenger, externalID, d, petFound{step: petStepPlace, kind: kind, photoID: d.found.photoID})
	m, err := s.askFound(ctx, loc, *d.found)
	if err != nil {
		return keep, true, err
	}
	return ButtonReply{Text: m.Text, Keyboard: m.Keyboard}, true, nil
}
