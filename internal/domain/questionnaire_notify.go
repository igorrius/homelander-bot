package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/storage"
)

// Questionnaires in the messenger (#289): an announcement to the questionnaire's labels and a private invitation
// to everyone who answers when it opens, reminders to those whose unit hasn't answered, a notice when it ends, and
// events modules can listen to.

// Questionnaire events on the module bus ("bus:<topic>" in a manifest).
const (
	QEventPublished = "questionnaire.published"
	QEventResponse  = "questionnaire.response"
	QEventClosed    = "questionnaire.closed"
)

// qRemindGap is the shortest time between two reminders of one questionnaire.
const qRemindGap = 12 * time.Hour

// qAutoRemindAhead is how long before the end the automatic reminder goes, when the questionnaire runs long enough.
const qAutoRemindAhead = 24 * time.Hour

// QuestionnaireOrigin is the outbox origin of a questionnaire's messages.
func QuestionnaireOrigin(id int64) string { return "questionnaire:" + strconv.FormatInt(id, 10) }

func (s *QuestionnaireService) locale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

func (s *QuestionnaireService) userLocale(ctx context.Context, u User) string {
	if u.Locale != "" {
		return u.Locale
	}
	return s.locale(ctx)
}

// fillURL is where the "Fill in" button leads: the bot's deep link, which answers with a one-time login link to the
// questionnaire in the cabinet; without a bot, the cabinet page itself.
func (s *QuestionnaireService) fillURL(id int64) string {
	if s.BotURL != nil {
		if b := s.BotURL(); b != "" {
			return b + "?start=q_" + strconv.FormatInt(id, 10)
		}
	}
	return strings.TrimRight(s.PublicURL, "/") + "/my/questionnaires/" + strconv.FormatInt(id, 10)
}

func (s *QuestionnaireService) until(q Questionnaire) string {
	if q.EndsAt == nil {
		return ""
	}
	loc := s.Location
	if loc == nil {
		loc = time.Local
	}
	return q.EndsAt.In(loc).Format("02.01.2006 15:04")
}

// message is a questionnaire's text under key with a "Fill in" button.
func (s *QuestionnaireService) message(loc, key string, q Questionnaire, extra map[string]any) OutMessage {
	data := map[string]any{"Title": q.Title, "Until": s.until(q)}
	for k, v := range extra {
		data[k] = v
	}
	text := tr(s.I18n, loc, key, data)
	if desc := strings.TrimSpace(q.Description); desc != "" && key == "questionnaires.announce" {
		text += "\n\n" + cut(desc, 600)
	}
	if q.EndsAt != nil && (key == "questionnaires.announce" || key == "questionnaires.invite") {
		text += "\n" + tr(s.I18n, loc, "questionnaires.until", data)
	}
	return OutMessage{Text: text, Buttons: []LinkButton{{Text: tr(s.I18n, loc, "questionnaires.fill", nil), URL: s.fillURL(q.ID)}}}
}

// waiting maps each person who answers q to their units that haven't sent a response (all units: every unit).
func (s *QuestionnaireService) waiting(ctx context.Context, q Questionnaire, all bool) (map[int64][]PollUnit, error) {
	f := UserFilter{Status: ptrTo(StatusActive), Guests: ptrTo(false)}
	if q.Audience != QByLabels {
		f.Resident = ptrTo(true)
	}
	users, _, err := s.R.Users.List(ctx, f)
	if err != nil {
		return nil, err
	}
	sent := map[PollUnit]bool{}
	if !all {
		rs, err := s.R.Questionnaires.Responses(ctx, q.ID)
		if err != nil {
			return nil, err
		}
		for _, r := range rs {
			sent[r.Unit] = r.State == QRSubmitted
		}
	}
	out := map[int64][]PollUnit{}
	for _, u := range users {
		units, err := s.Units(ctx, q, u.ID)
		if err != nil {
			return nil, err
		}
		for _, e := range units {
			if !sent[e.Unit] {
				out[u.ID] = append(out[u.ID], e.Unit)
			}
		}
	}
	return out, nil
}

// sendPersonal sends key to each person of people in their language; it returns how many were sent.
func (s *QuestionnaireService) sendPersonal(ctx context.Context, q Questionnaire, people map[int64][]PollUnit, key string) (int, error) {
	ids := make([]int64, 0, len(people))
	for id := range people {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	n := 0
	for _, id := range ids {
		u, err := s.R.Users.Get(ctx, id)
		if err != nil {
			return n, err
		}
		ok, err := s.Notifier.SendToUser(ctx, u.ID, s.message(s.userLocale(ctx, u), key, q, map[string]any{"Count": len(people[id])}), QuestionnaireOrigin(q.ID))
		if err != nil {
			return n, err
		}
		if ok {
			n++
		}
	}
	return n, nil
}

// opened announces q to its labels (their chats and, privately, their people) and invites everyone else who
// answers it: a person the announcement already reached privately gets no second invitation. Announced only, it
// invites nobody.
func (s *QuestionnaireService) opened(ctx context.Context, q Questionnaire) error {
	if s.Notifier != nil {
		people, err := s.waiting(ctx, q, true)
		if err != nil {
			return err
		}
		if len(q.LabelIDs) > 0 {
			places, err := s.Notifier.LabelPlaces(ctx, q.LabelIDs)
			if err != nil {
				return err
			}
			for _, p := range places {
				if p.User != 0 {
					delete(people, p.User)
				}
			}
			if _, err := s.Notifier.SendToLabels(ctx, q.LabelIDs, s.message(s.locale(ctx), "questionnaires.announce", q, nil), QuestionnaireOrigin(q.ID)); err != nil {
				return err
			}
		}
		if !q.AnnounceOnly {
			if _, err := s.sendPersonal(ctx, q, people, "questionnaires.invite"); err != nil {
				return err
			}
		}
	}
	s.emit(ctx, QEventPublished, map[string]any{"id": q.ID, "title": q.Title, "audience": string(q.Audience)})
	return nil
}

// ended tells q's labels it ended (and was cancelled, why) and lets modules know.
func (s *QuestionnaireService) ended(ctx context.Context, q Questionnaire) error {
	if s.Notifier != nil && len(q.LabelIDs) > 0 {
		loc := s.locale(ctx)
		var text string
		if q.State == QCancelled {
			text = tr(s.I18n, loc, "questionnaires.cancelled", map[string]any{"Title": q.Title, "Reason": q.CancelReason})
		} else {
			sub, _, err := s.R.Questionnaires.CountResponses(ctx, q.ID)
			if err != nil {
				return err
			}
			text = tr(s.I18n, loc, "questionnaires.closed", map[string]any{"Title": q.Title, "Count": sub})
			if q.ResultsVisible {
				text += "\n" + tr(s.I18n, loc, "questionnaires.results", map[string]any{
					"URL": strings.TrimRight(s.PublicURL, "/") + "/my/questionnaires/" + strconv.FormatInt(q.ID, 10)})
			}
		}
		if _, err := s.Notifier.SendToLabels(ctx, q.LabelIDs, OutMessage{Text: text}, QuestionnaireOrigin(q.ID)); err != nil {
			return err
		}
	}
	if q.State == QClosed {
		s.emit(ctx, QEventClosed, map[string]any{"id": q.ID, "title": q.Title})
	}
	return nil
}

// emit hands a questionnaire event to the modules once the transaction is done.
func (s *QuestionnaireService) emit(ctx context.Context, topic string, payload map[string]any) {
	if s.Events == nil {
		return
	}
	events := s.Events
	storage.AfterCommitCtx(ctx, func(ctx context.Context) { events(context.WithoutCancel(ctx), topic, payload) })
}

// Remind sends a fresh invitation to everyone whose unit hasn't sent a response yet (an admin's button); at most
// once in qRemindGap. It returns how many people it went to.
func (s *QuestionnaireService) Remind(ctx context.Context, id int64, a Actor) (int, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return 0, err
	}
	n := 0
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		q, err := s.R.Questionnaires.Get(ctx, id)
		if err != nil {
			return err
		}
		if q.State != QOpen {
			return ErrConflict
		}
		if q.RemindedAt != nil && s.Now().Sub(*q.RemindedAt) < qRemindGap {
			return &ValidationError{Fields: map[string]string{"remind": "too_soon"}}
		}
		if n, err = s.remind(ctx, q); err != nil {
			return err
		}
		return s.audit(ctx, a, ActQuestionnaireReminded, id, map[string]any{"people": n})
	})
	return n, err
}

// RemindCount says how many people a reminder for q would go to now: everyone whose unit hasn't sent a response.
func (s *QuestionnaireService) RemindCount(ctx context.Context, id int64) (int, error) {
	if err := s.Modules.Require(ctx, PollsCode); err != nil {
		return 0, err
	}
	q, err := s.R.Questionnaires.Get(ctx, id)
	if err != nil {
		return 0, err
	}
	if q.State != QOpen {
		return 0, ErrConflict
	}
	people, err := s.waiting(ctx, q, false)
	return len(people), err
}

// remind reminds the people of units without a sent response and records when.
func (s *QuestionnaireService) remind(ctx context.Context, q Questionnaire) (int, error) {
	if s.Notifier == nil {
		return 0, errors.New("questionnaires: no notifier")
	}
	people, err := s.waiting(ctx, q, false)
	if err != nil {
		return 0, err
	}
	key := "questionnaires.reminder"
	if q.Audience == QByPremise {
		key = "questionnaires.reminderPremise"
	}
	n, err := s.sendPersonal(ctx, q, people, key)
	if err != nil {
		return n, err
	}
	now := s.Now()
	q.RemindedAt = &now
	return n, s.R.Questionnaires.Update(ctx, &q)
}

// autoRemindDue says whether q's automatic reminder is due: a day before its end, when it runs at least three days,
// nobody reminded in the last day and it isn't announced only.
func (s *QuestionnaireService) autoRemindDue(q Questionnaire) bool {
	if q.State != QOpen || q.AnnounceOnly || q.EndsAt == nil || q.PublishedAt == nil || q.EndsAt.Sub(*q.PublishedAt) < 3*qAutoRemindAhead {
		return false
	}
	now := s.Now()
	if now.Before(q.EndsAt.Add(-qAutoRemindAhead)) || !now.Before(*q.EndsAt) {
		return false
	}
	return q.RemindedAt == nil || q.RemindedAt.Before(q.EndsAt.Add(-qAutoRemindAhead))
}

// RemindDue sends the automatic reminders that are due and returns how many questionnaires it reminded.
func (s *QuestionnaireService) RemindDue(ctx context.Context) (int, error) {
	if on, err := s.Modules.Enabled(ctx, PollsCode); err != nil || !on || s.Notifier == nil {
		return 0, err
	}
	open, _, err := s.R.Questionnaires.List(ctx, []QState{QOpen}, 500, 0)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, q := range open {
		if !s.autoRemindDue(q) {
			continue
		}
		err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			cur, err := s.R.Questionnaires.Get(ctx, q.ID)
			if err != nil || !s.autoRemindDue(cur) {
				return err
			}
			people, err := s.remind(ctx, cur)
			if err != nil {
				return err
			}
			n++
			return s.audit(ctx, Actor{Service: "timer"}, ActQuestionnaireReminded, q.ID, map[string]any{"people": people, "by": "time"})
		})
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// OnStart answers the deep link "q_<id>" of the "Fill in" button: a one-time login link to the questionnaire in
// the cabinet, sent at once (a login link never waits in the outbox).
func (s *QuestionnaireService) OnStart(ctx context.Context, messenger, fromExternalID, chatID, payload string) (bool, error) {
	raw, ok := strings.CutPrefix(payload, "q_")
	id, err := strconv.ParseInt(raw, 10, 64)
	if !ok || err != nil {
		return false, nil
	}
	ch, err := s.R.Channels.GetByExternal(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil // not registered: the bot answers /start as usual
	}
	if err != nil {
		return false, err
	}
	u, err := s.R.Users.Get(ctx, ch.UserID)
	if err != nil || u.Status != StatusActive {
		return false, err
	}
	if on, err := s.Modules.Enabled(ctx, PollsCode); err != nil || !on {
		return false, err
	}
	loc := s.userLocale(ctx, u)
	say := func(m OutMessage) (bool, error) {
		if s.Messengers == nil {
			return false, nil
		}
		ms, err := s.Messengers.Get(messenger)
		if err != nil {
			return false, err
		}
		_, err = ms.Send(ctx, Destination{ChatID: chatID}, m)
		return err == nil, err
	}
	q, err := s.R.Questionnaires.Get(ctx, id)
	if errors.Is(err, ErrNotFound) || (err == nil && (q.State == QDraft || q.State == QCancelled)) {
		return say(OutMessage{Text: tr(s.I18n, loc, "questionnaires.unavailable", nil)})
	}
	if err != nil {
		return false, err
	}
	units, err := s.Units(ctx, q, u.ID)
	if err != nil {
		return false, err
	}
	if len(units) == 0 {
		return say(OutMessage{Text: tr(s.I18n, loc, "questionnaires.notYours", map[string]any{"Title": q.Title})})
	}
	if s.LoginLink == nil {
		return false, nil
	}
	link, err := s.LoginLink(ctx, u.ID, "/my/questionnaires/"+strconv.FormatInt(q.ID, 10))
	if errors.Is(err, ErrRateLimited) {
		return say(OutMessage{Text: tr(s.I18n, loc, "questionnaires.tooMany", nil)})
	}
	if err != nil {
		return false, err
	}
	return say(linkMessage(tr(s.I18n, loc, "questionnaires.open", map[string]any{"Title": q.Title}), tr(s.I18n, loc, "questionnaires.fill", nil), link))
}
