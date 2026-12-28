package domain

import (
	"context"
	"errors"
	"strconv"
	"strings"
)

// The texts and messages of "call the owner": what owners get with their buttons, what the caller is told,
// and what the admins get when a call escalates.

const callButtonPrefix = "veh:"

// callButton is the data of an owner's button: veh:a:<call>:<answer letter>.
func callButton(id int64, letter string) string {
	return callButtonPrefix + "a:" + strconv.FormatInt(id, 10) + ":" + letter
}

var answerByLetter = map[string]string{"c": AnswerComing, "p": AnswerPhone, "n": AnswerCant, "s": AnswerSpam}

func parseCallButton(data string) (int64, string, bool) {
	rest, ok := strings.CutPrefix(data, callButtonPrefix+"a:")
	if !ok {
		return 0, "", false
	}
	raw, letter, ok := strings.Cut(rest, ":")
	id, err := strconv.ParseInt(raw, 10, 64)
	answer := answerByLetter[letter]
	return id, answer, ok && err == nil && answer != ""
}

// answerLetter is the button letter of an answer ("cant" and "coming" share a first letter).
func answerLetter(a string) string {
	if a == AnswerCant {
		return "n"
	}
	return a[:1]
}

func (s *VehicleService) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

// userLoc is the language a person reads the bot in.
func (s *VehicleService) userLoc(ctx context.Context, userID int64) string {
	if s.I18n == nil {
		return "uk"
	}
	u, err := s.R.Users.Get(ctx, userID)
	if err != nil {
		return s.I18n.Pick(s.locale(ctx))
	}
	return s.I18n.Pick(u.Locale, s.locale(ctx))
}

func (s *VehicleService) t(loc, key string, data map[string]any) string {
	return s.I18n.T(loc, "notify.vehicles."+key, data, nil)
}

// personName is a user's full name ("" when unknown).
func (s *VehicleService) personName(ctx context.Context, id int64) string {
	u, err := s.R.Users.Get(ctx, id)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(u.FirstName + " " + u.LastName)
}

// premisesText names a person's premises: "House 1, apt 17; House 2, apt 3".
func (s *VehicleService) premisesText(ctx context.Context, loc string, userID int64) (string, error) {
	rs, err := s.R.Residencies.ListByUser(ctx, userID)
	if err != nil {
		return "", err
	}
	var parts []string
	for _, r := range rs {
		house, err := houseName(ctx, s.R, s.I18n, loc, r.HouseID)
		if err != nil {
			return "", err
		}
		label := PremiseLabel(s.I18n, loc, r.PremiseType, r.Number)
		if house != "" {
			label = house + ", " + label
		}
		parts = append(parts, label)
	}
	return strings.Join(parts, "; "), nil
}

// showPhone is how a message shows a person's phone to its reader; nil leaves the phone out.
type showPhone func(phone string) string

// sharedPhone shows the phone as it is: to a caller the owner chose to send it to.
func sharedPhone(p string) string { return p }

// phoneFor shows phones as reader may see them (ContactsFor): whole with people.contacts, else masked.
func phoneFor(reader User) showPhone {
	return func(p string) string {
		p, _ = ContactsFor(reader, p, "")
		return p
	}
}

// whoText is a person as a call shows them: "Name, House 1, apt 17", and their phone through phone (nil: none).
func (s *VehicleService) whoText(ctx context.Context, loc string, userID int64, phone showPhone) (string, error) {
	name := s.personName(ctx, userID)
	prem, err := s.premisesText(ctx, loc, userID)
	if err != nil {
		return "", err
	}
	parts := []string{name}
	if prem != "" {
		parts = append(parts, prem)
	}
	if phone != nil {
		if u, err := s.R.Users.Get(ctx, userID); err == nil && u.Phone != "" {
			parts = append(parts, phone(u.Phone))
		}
	}
	return strings.Join(parts, ", "), nil
}

// callerText names who called: the person with their premises, or the module.
func (s *VehicleService) callerText(ctx context.Context, loc string, c VehicleCall, phone showPhone) (string, error) {
	if c.Outsider {
		p, err := s.outsiderPerson(ctx, c)
		if err != nil {
			return "", err
		}
		if p.Erased {
			return s.t(loc, "outsider.erased", nil), nil
		}
		// The owner always sees the phone: the person was told so before they shared it, and has no premises here.
		return s.t(loc, "outsider.caller", map[string]any{"Name": p.Name, "Phone": p.Phone}), nil
	}
	if c.CallerID == nil {
		if c.CallerModule != "" {
			return s.moduleCaller(ctx, c.CallerModule, loc), nil
		}
		return s.t(loc, "unknownCaller", nil), nil
	}
	return s.whoText(ctx, loc, *c.CallerID, phone)
}

// reasonText is the reason in loc, with the caller's note.
func (s *VehicleService) reasonText(loc string, c VehicleCall) string {
	r := s.t(loc, reasonKey(c.Reason), nil)
	if c.Note != "" {
		if c.Reason == "other" {
			return c.Note
		}
		r += " — " + c.Note
	}
	return r
}

// ownerText is an owner's message about a call, with the state line for that owner.
func (s *VehicleService) ownerText(ctx context.Context, loc string, c VehicleCall, t CallTarget) (string, error) {
	who, err := s.callerText(ctx, loc, c, nil)
	if err != nil {
		return "", err
	}
	car := "<b>" + esc(t.CarPlate) + "</b>"
	if t.CarName != "" {
		car += " (" + esc(t.CarName) + ")"
	}
	lines := []string{
		s.t(loc, "owner.title", map[string]any{"Car": car}),
		s.t(loc, "owner.reason", map[string]any{"Reason": esc(s.reasonText(loc, c))}),
		s.t(loc, "owner.caller", map[string]any{"Who": esc(who)}),
	}
	if st := s.ownerState(loc, c, t); st != "" {
		lines = append(lines, "", st)
	}
	return strings.Join(lines, "\n"), nil
}

// ownerState is what an owner's message says under the call once something happened.
func (s *VehicleService) ownerState(loc string, c VehicleCall, t CallTarget) string {
	switch {
	case t.Answer == AnswerSpam && c.Outsider:
		return s.t(loc, "outsider.spam", nil)
	case t.Answer != "":
		return s.t(loc, "owner.state."+t.Answer, nil)
	case c.State == CallAnswered:
		return s.t(loc, "owner.state.taken", nil)
	case c.State == CallExpired || !c.Live(s.Now()):
		return s.t(loc, "owner.state.expired", nil)
	}
	return ""
}

// ownerKeyboard is what an owner may still press: all four answers before answering, and "send my phone"
// after "I'm coming".
func (s *VehicleService) ownerKeyboard(loc string, c VehicleCall, t CallTarget) [][]LinkButton {
	btn := func(a string) LinkButton {
		return LinkButton{Text: s.t(loc, "button."+a, nil), Data: callButton(c.ID, answerLetter(a))}
	}
	left := answersLeft(c, t, s.Now())
	if len(left) == 4 {
		return [][]LinkButton{{btn(left[0]), btn(left[1])}, {btn(left[2]), btn(left[3])}}
	}
	rows := [][]LinkButton{}
	for _, a := range left {
		rows = append(rows, []LinkButton{btn(a)})
	}
	return rows
}

// notifyOwners sends each owner the call with the answer buttons.
func (s *VehicleService) notifyOwners(ctx context.Context, c VehicleCall) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	for _, t := range c.Targets {
		loc := s.userLoc(ctx, t.UserID)
		text, err := s.ownerText(ctx, loc, c, t)
		if err != nil {
			return err
		}
		if _, err := s.Notifier.SendToUser(ctx, t.UserID, OutMessage{Text: text, HTML: true, Keyboard: s.ownerKeyboard(loc, c, t)},
			callOrigin(c.ID)); err != nil {
			return err
		}
	}
	return nil
}

// CallSent records an owner's message the outbox sent, so that an answer elsewhere can edit it.
func (s *VehicleService) CallSent(ctx context.Context, it OutboxItem, sent SentMessage) error {
	raw, ok := strings.CutPrefix(it.Origin, "vcall:")
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil || it.Msg.Edit != "" {
		return nil
	}
	return s.R.VehicleCalls.AddMessage(ctx, CallMessage{CallID: id, UserID: it.UserID, Messenger: it.Messenger, To: it.To,
		MessageID: sent.ID, CreatedAt: s.Now()})
}

// refreshOwnerMessages edits every owner's message to the call's current state.
func (s *VehicleService) refreshOwnerMessages(ctx context.Context, c VehicleCall) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	msgs, err := s.R.VehicleCalls.Messages(ctx, c.ID)
	if err != nil {
		return err
	}
	for _, m := range msgs {
		if m.UserID == nil {
			continue
		}
		t, ok := c.Target(*m.UserID)
		if !ok {
			continue
		}
		loc := s.userLoc(ctx, t.UserID)
		text, err := s.ownerText(ctx, loc, c, t)
		if err != nil {
			return err
		}
		if err := s.Notifier.Edit(ctx, m.Messenger, m.To, m.MessageID, OutMessage{Text: text, HTML: true,
			Keyboard: s.ownerKeyboard(loc, c, t)}, callOrigin(c.ID)); err != nil {
			return err
		}
	}
	return nil
}

// tellCaller tells the caller what an owner answered, or that nobody did (an empty target).
func (s *VehicleService) tellCaller(ctx context.Context, c VehicleCall, t CallTarget) error {
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	if c.Outsider {
		return s.tellOutsider(ctx, c, t)
	}
	if c.CallerID == nil {
		return nil
	}
	loc := s.userLoc(ctx, *c.CallerID)
	data := map[string]any{"Plate": "<b>" + esc(c.Plate) + "</b>"}
	key := "caller." + t.Answer
	switch t.Answer {
	case "":
		key = "caller.expired"
	case AnswerPhone:
		who, err := s.whoText(ctx, loc, t.UserID, sharedPhone)
		if err != nil {
			return err
		}
		data["Who"] = esc(who)
	}
	_, err := s.Notifier.SendToUser(ctx, *c.CallerID, OutMessage{Text: s.t(loc, key, data), HTML: true}, callerOrigin(c.ID))
	return err
}

// escalate tells the admins (or a label's people, privately) about a call: why "" is nobody answered in time,
// else the owner's answer (cant, spam). Nobody answering and "can't" escalate a call once.
func (s *VehicleService) escalate(ctx context.Context, c VehicleCall, why string) error {
	if c.Outsider {
		return nil // the car may stand anywhere in the city: nobody here could help
	}
	if why != AnswerSpam {
		if c.EscalatedAt != nil {
			return nil
		}
		now := s.Now()
		c.EscalatedAt = &now
		if err := s.R.VehicleCalls.Update(ctx, c); err != nil {
			return err
		}
		// Modules hear it even when nobody is told: one may handle such calls itself.
		s.callEvent(ctx, c, "escalated", nil)
	}
	set, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	if why == "" {
		// The group hears only of calls nobody answered: an owner's "can't" or "spam" stays private.
		if err := s.announce(ctx, c, set); err != nil {
			return err
		}
	}
	people, err := s.escalationPeople(ctx, set)
	if err != nil || len(people) == 0 {
		return err
	}
	if err := s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), Action: ActVehicleEscalated, Target: VehicleCallTarget(c.ID),
		Details: map[string]any{"why": why, "to": set.EscalateTo, "people": len(people)}}); err != nil {
		return err
	}
	if s.Notifier == nil || s.I18n == nil {
		return nil
	}
	for _, id := range people {
		loc := s.userLoc(ctx, id)
		reader, err := s.R.Users.Get(ctx, id)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		text, err := s.escalationText(ctx, loc, c, why, set, reader)
		if err != nil {
			return err
		}
		if _, err := s.Notifier.SendToUser(ctx, id, OutMessage{Text: text, HTML: true}, escalationOrigin(c.ID)); err != nil {
			return err
		}
	}
	if why != AnswerSpam && c.CallerID != nil {
		loc := s.userLoc(ctx, *c.CallerID)
		_, err := s.Notifier.SendToUser(ctx, *c.CallerID, OutMessage{Text: s.t(loc, "caller.escalated", nil)}, callerOrigin(c.ID))
		return err
	}
	return nil
}

// escalationPeople are the people an escalation goes to, privately.
func (s *VehicleService) escalationPeople(ctx context.Context, set VehicleSettings) ([]int64, error) {
	var out []int64
	switch set.EscalateTo {
	case EscalateToAdmins:
		active := StatusActive
		admins, _, err := s.R.Users.List(ctx, UserFilter{Permission: PermVehiclesManage, Status: &active, Limit: 1000})
		if err != nil {
			return nil, err
		}
		for _, u := range admins {
			out = append(out, u.ID)
		}
	case EscalateToLabel:
		ts, err := s.R.Labels.Targets(ctx, set.EscalateLabelID)
		if errors.Is(err, ErrNotFound) {
			return nil, nil
		} else if err != nil {
			return nil, err
		}
		for _, t := range ts {
			if t.Type == TargetUser {
				out = append(out, t.ID)
			}
		}
	}
	return out, nil
}

// escalationText is what reader (who manages vehicles, or has the escalation label) gets: why, the car, the reason,
// the caller and every owner with phones, as reader may see them.
func (s *VehicleService) escalationText(ctx context.Context, loc string, c VehicleCall, why string, set VehicleSettings, reader User) (string, error) {
	phone := phoneFor(reader)
	head := map[string]any{"Plate": "<b>" + esc(c.Plate) + "</b>", "Minutes": set.EscalateAfterMinutes}
	key := "escalate.noAnswer"
	if why != "" {
		key = "escalate." + why
	}
	who, err := s.callerText(ctx, loc, c, phone)
	if err != nil {
		return "", err
	}
	lines := []string{s.t(loc, key, head),
		s.t(loc, "owner.reason", map[string]any{"Reason": esc(s.reasonText(loc, c))}),
		s.t(loc, "escalate.caller", map[string]any{"Who": esc(who)}),
		s.t(loc, "escalate.owners", nil)}
	for _, t := range c.Targets {
		o, err := s.whoText(ctx, loc, t.UserID, phone)
		if err != nil {
			return "", err
		}
		line := "• " + esc(o)
		if t.Answer != "" {
			line += " — " + s.t(loc, "answer."+t.Answer, nil)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n"), nil
}

// reasonKey is the text key of a reason ("other" is a reserved plural key in the locales).
func reasonKey(r string) string {
	if r == "other" {
		return "reason.free"
	}
	return "reason." + r
}
