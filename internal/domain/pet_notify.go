package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// The messages about a found animal. A photo's text is its caption, which carries no markup, so none of them use any.

const (
	// PetButtonPrefix starts the data of this module's buttons.
	PetButtonPrefix = "pet:"
	// PetCallOrigin marks an owner's message in the outbox; its message is kept for edits.
	PetCallOrigin = "pcall:"
	// PetAnnounceOrigin marks an announcement in a chat; its message is kept for edits too.
	PetAnnounceOrigin = "pcalla:"
	// petFinderOrigin marks what the finder is told.
	petFinderOrigin = "pcallr:"
)

func petButton(id int64, letter string) string {
	return PetButtonPrefix + "a:" + strconv.FormatInt(id, 10) + ":" + letter
}

func (s *PetService) people() people {
	return people{R: s.R, I18n: s.I18n, DefaultLocale: s.DefaultLocale}
}

func (s *PetService) t(loc, key string, data map[string]any) string {
	return s.I18n.T(loc, "notify.pets."+key, data, nil)
}

// kindKey is the text key of a kind of animal: "other" alone is a plural form to the translator.
func kindKey(kind string) string {
	if kind == "other" {
		return "any"
	}
	return kind
}

func (s *PetService) muted() bool { return s.Notifier == nil || s.I18n == nil }

// answerKey is the text key of an answer: a photo's answers read differently.
func (c PetCall) answerKey(answer string) string {
	if c.Via == PetViaPhoto && (answer == AnswerComing || answer == AnswerCant) {
		return map[string]string{AnswerComing: "mine", AnswerCant: "notMine"}[answer]
	}
	return answer
}

// finderText names who found the animal, as its owner sees them.
func (s *PetService) finderText(ctx context.Context, loc string, c PetCall) (string, error) {
	p, err := s.finder(ctx, loc, c)
	if err != nil {
		return "", err
	}
	switch {
	case p == nil:
		return s.t(loc, "unknown", nil), nil
	case p.Erased:
		return s.t(loc, "outsider.erased", nil), nil
	case p.Outsider:
		return s.t(loc, "outsider.caller", map[string]any{"Name": p.Name, "Phone": p.Phone}), nil
	case p.Premises != "":
		return p.Name + ", " + p.Premises, nil
	}
	return p.Name, nil
}

// finder is who found the animal; nil when the account is gone.
func (s *PetService) finder(ctx context.Context, loc string, c PetCall) (*CallPerson, error) {
	if c.Outsider {
		gone := &CallPerson{Outsider: true, Erased: true}
		if c.OutsiderID == nil {
			return gone, nil
		}
		o, err := s.R.Outsiders.Get(ctx, *c.OutsiderID)
		if errors.Is(err, ErrNotFound) {
			return gone, nil
		}
		return &CallPerson{Outsider: true, Name: o.Name, Phone: o.Phone}, err
	}
	if c.CallerID == nil {
		return nil, nil
	}
	return s.people().callPerson(ctx, loc, *c.CallerID, false)
}

// knowsFinder says whether an owner may see who found the animal: of a photo, only once they said it is theirs.
func (c PetCall) knowsFinder(t PetCallTarget) bool {
	return c.Via != PetViaPhoto || t.Answer == AnswerComing || t.Answer == AnswerPhone
}

// PetMapLink opens the place a finder sent.
func (c PetCall) PetMapLink() string {
	if c.Lat == nil || c.Lon == nil {
		return ""
	}
	f := func(x float64) string { return strconv.FormatFloat(x, 'f', 6, 64) }
	return "https://maps.google.com/?q=" + f(*c.Lat) + "," + f(*c.Lon)
}

// ownerMessage is what an owner gets about a call, with what they may still press.
func (s *PetService) ownerMessage(ctx context.Context, loc string, c PetCall, t PetCallTarget) (OutMessage, error) {
	title := s.t(loc, "owner.title", map[string]any{"Pet": t.About})
	if c.Via == PetViaPhoto {
		title = s.t(loc, "owner.photo."+kindKey(c.Kind), nil)
	}
	lines := []string{title}
	if c.Note != "" {
		lines = append(lines, s.t(loc, "owner.place", map[string]any{"Place": c.Note}))
	}
	if l := c.PetMapLink(); l != "" {
		lines = append(lines, s.t(loc, "owner.map", map[string]any{"Link": l}))
	}
	if c.knowsFinder(t) {
		who, err := s.finderText(ctx, loc, c)
		if err != nil {
			return OutMessage{}, err
		}
		lines = append(lines, s.t(loc, "owner.finder", map[string]any{"Who": who}))
	}
	if st := s.ownerState(loc, c, t); st != "" {
		lines = append(lines, "", st)
	}
	m := OutMessage{Text: strings.Join(lines, "\n"), Keyboard: [][]LinkButton{}}
	left := c.answersLeft(t, s.Now())
	for i, a := range left {
		b := LinkButton{Text: s.t(loc, "button."+c.answerKey(a), nil), Data: petButton(c.ID, answerLetter(a))}
		if i%2 == 1 {
			m.Keyboard[len(m.Keyboard)-1] = append(m.Keyboard[len(m.Keyboard)-1], b)
			continue
		}
		m.Keyboard = append(m.Keyboard, []LinkButton{b})
	}
	if c.PhotoID != nil {
		m.StoredFileID = *c.PhotoID
	}
	return m, nil
}

func (s *PetService) ownerState(loc string, c PetCall, t PetCallTarget) string {
	switch {
	case t.Answer != "":
		return s.t(loc, "owner.state."+c.answerKey(t.Answer), nil)
	case !s.Now().Before(c.ExpiresAt) || c.State == CallExpired:
		return s.t(loc, "owner.state.expired", nil)
	case c.State == CallAnswered && c.Via != PetViaPhoto:
		return s.t(loc, "owner.state.taken", nil)
	}
	return ""
}

func (s *PetService) notifyOwners(ctx context.Context, c PetCall) error {
	if s.muted() {
		return nil
	}
	for _, t := range c.Targets {
		m, err := s.ownerMessage(ctx, s.people().userLoc(ctx, t.UserID), c, t)
		if err != nil {
			return err
		}
		if _, err := s.Notifier.SendToUser(ctx, t.UserID, m, PetCallOrigin+strconv.FormatInt(c.ID, 10)); err != nil {
			return err
		}
	}
	return nil
}

// announce shows a photo nobody answered to the chats and people of a label: no names.
func (s *PetService) announce(ctx context.Context, c PetCall, labelID int64) error {
	if s.muted() {
		return nil
	}
	n, err := s.Notifier.SendToLabel(ctx, labelID, s.announcement(ctx, c), PetAnnounceOrigin+strconv.FormatInt(c.ID, 10))
	if err != nil {
		return err
	}
	return s.audit(ctx, Actor{}, ActPetAnnounced, PetCallAudit(c.ID), map[string]any{"label": labelID, "places": n})
}

func (s *PetService) announcement(ctx context.Context, c PetCall) OutMessage {
	loc := s.people().locale(ctx)
	lines := []string{s.t(loc, "announce."+kindKey(c.Kind), nil)}
	if c.Note != "" {
		lines = append(lines, s.t(loc, "owner.place", map[string]any{"Place": c.Note}))
	}
	m := OutMessage{}
	switch {
	case c.State == CallAnswered:
		lines = append(lines, "", s.t(loc, "announce.answered", nil))
	case !s.Now().Before(c.ExpiresAt):
		lines = append(lines, "", s.t(loc, "announce.ended", nil))
	default:
		lines = append(lines, "", s.t(loc, "announce.claim", nil))
		if s.PublicURL != "" {
			m.Keyboard = [][]LinkButton{{{Text: s.t(loc, "announce.button", nil), URL: strings.TrimRight(s.PublicURL, "/") + "/my/pets"}}}
		}
	}
	m.Text = strings.Join(lines, "\n")
	if c.PhotoID != nil {
		m.StoredFileID = *c.PhotoID
	}
	return m
}

// Sent keeps a message about a call the outbox sent, so that it can be edited later.
func (s *PetService) Sent(ctx context.Context, it OutboxItem, sent SentMessage) error {
	raw, toOwner := strings.CutPrefix(it.Origin, PetCallOrigin)
	if !toOwner {
		raw = strings.TrimPrefix(it.Origin, PetAnnounceOrigin)
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || it.Msg.Edit != "" {
		return nil
	}
	m := CallMessage{CallID: id, Messenger: it.Messenger, To: it.To, MessageID: sent.ID, CreatedAt: s.Now()}
	if toOwner {
		m.UserID = it.UserID
	}
	return s.R.PetCalls.AddMessage(ctx, m)
}

// refresh edits the messages about a call to its current state.
func (s *PetService) refresh(ctx context.Context, c PetCall) error {
	if s.muted() {
		return nil
	}
	msgs, err := s.R.PetCalls.Messages(ctx, c.ID)
	if err != nil {
		return err
	}
	for _, x := range msgs {
		var m OutMessage
		origin := PetAnnounceOrigin
		if x.UserID == nil {
			m = s.announcement(ctx, c)
		} else {
			t, ok := c.Target(*x.UserID)
			if !ok {
				continue
			}
			origin = PetCallOrigin
			if m, err = s.ownerMessage(ctx, s.people().userLoc(ctx, t.UserID), c, t); err != nil {
				return err
			}
		}
		if err := s.Notifier.Edit(ctx, x.Messenger, x.To, x.MessageID, m, origin+strconv.FormatInt(c.ID, 10)); err != nil {
			return err
		}
	}
	return nil
}

// tellFinder tells whoever found the animal what an owner answered, or how the call goes (expired, waiting, announced).
func (s *PetService) tellFinder(ctx context.Context, c PetCall, what string, ownerID int64) error {
	if s.muted() {
		return nil
	}
	origin := petFinderOrigin + strconv.FormatInt(c.ID, 10)
	key := "finder." + c.answerKey(what)
	if c.Outsider {
		if c.OutsiderID == nil {
			return nil
		}
		o, err := s.R.Outsiders.Get(ctx, *c.OutsiderID)
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		data := map[string]any{}
		if what == AnswerPhone { // the number alone: no name, no premises
			u, err := s.R.Users.Get(ctx, ownerID)
			if err != nil {
				return err
			}
			data["Who"] = u.Phone
		}
		_, err = s.Notifier.SendPrivate(ctx, o.Messenger, o.ChatID, OutMessage{Text: s.t(s.I18n.Pick(s.people().locale(ctx)), key, data)}, origin)
		return err
	}
	if c.CallerID == nil {
		return nil
	}
	loc := s.people().userLoc(ctx, *c.CallerID)
	data := map[string]any{}
	if what == AnswerPhone {
		who, err := s.people().whoText(ctx, loc, ownerID, sharedPhone)
		if err != nil {
			return err
		}
		data["Who"] = who
	}
	_, err := s.Notifier.SendToUser(ctx, *c.CallerID, OutMessage{Text: s.t(loc, key, data)}, origin)
	return err
}
