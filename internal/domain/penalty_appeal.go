package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// AppealWindow is how long after it was given any penalty can be appealed;
// a penalty still in force can be appealed at any time.
const AppealWindow = 14 * 24 * time.Hour

// AppealWait is how long the bot takes the person's text after they pressed «Оскаржити».
const AppealWait = 30 * time.Minute

const (
	maxAppealText     = 1000
	appealNoticeRunes = 500 // of the appeal text in the admins' notice
)

// PenaltyAppealOrigin is the outbox origin of the bot's texts to the person about their appeal.
func PenaltyAppealOrigin(penaltyID int64) string {
	return "penalty-appeal:" + strconv.FormatInt(penaltyID, 10)
}

// PenaltyAppealAdminsOrigin is the outbox origin of the notices about a new appeal.
func PenaltyAppealAdminsOrigin(penaltyID int64) string {
	return "penalty-appeal-admins:" + strconv.FormatInt(penaltyID, 10)
}

// Appealable reports whether the person may appeal the penalty at now, and
// until when: until is nil while it is in force (appealable as long as it lasts).
// A waiting appeal (the bot waits for the text) does not stop it.
func (s *PenaltyService) Appealable(ctx context.Context, v PenaltyView, now time.Time) (bool, *time.Time, error) {
	if !TookEffect(v.Penalty, v.Rows) || v.AnnulledAt != nil {
		return false, nil, nil
	}
	ap, err := s.R.PenaltyAppeals.Of(ctx, v.ID)
	switch {
	case err == nil && ap.State != AppealWaiting:
		return false, nil, nil
	case err != nil && !errors.Is(err, ErrNotFound):
		return false, nil, err
	}
	if v.State() == PenaltyActive {
		return true, nil, nil // in force: appealable for as long as it lasts
	}
	if end := v.CreatedAt.Add(AppealWindow); now.Before(end) {
		return true, &end, nil
	}
	return false, nil, nil
}

// appealText checks and trims a text the person wrote.
func appealText(field, text string, required bool) (string, error) {
	text = strings.TrimSpace(text)
	switch {
	case required && text == "":
		return "", &ValidationError{Fields: map[string]string{field: "required"}}
	case utf8.RuneCountInString(text) > maxAppealText:
		return "", &ValidationError{Fields: map[string]string{field: "too_long"}}
	}
	return text, nil
}

// owns reports whether the penalty is on one of the user's linked accounts.
func (s *PenaltyService) owns(ctx context.Context, userID int64, p Penalty) (bool, error) {
	chans, err := s.R.Channels.ListByUser(ctx, userID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(chans, func(c Channel) bool {
		return c.Type == p.Messenger && c.ExternalID == p.ExternalUserID
	}), nil
}

// AppealFromCabinet is the person appealing their penalty in the cabinet.
// ErrNotFound unless the penalty is on one of the user's accounts.
func (s *PenaltyService) AppealFromCabinet(ctx context.Context, userID, penaltyID int64, text string) (PenaltyAppeal, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return PenaltyAppeal{}, err
	}
	text, err := appealText("text", text, true)
	if err != nil {
		return PenaltyAppeal{}, err
	}
	var ap PenaltyAppeal
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Penalties.Get(ctx, penaltyID)
		if err != nil {
			return err
		}
		if mine, err := s.owns(ctx, userID, p); err != nil {
			return err
		} else if !mine {
			return ErrNotFound
		}
		v, err := s.view(ctx, p)
		if err != nil {
			return err
		}
		if ok, _, err := s.Appealable(ctx, v, s.Now()); err != nil {
			return err
		} else if !ok {
			return ErrNotAppealable
		}
		if ap, err = s.R.PenaltyAppeals.Of(ctx, p.ID); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		return s.openAppeal(ctx, v, &ap, ViaCabinet, text)
	})
	return ap, err
}

// openAppeal makes ap (new, ID 0, or waiting) the penalty's open appeal,
// records it and tells the admins.
func (s *PenaltyService) openAppeal(ctx context.Context, v PenaltyView, ap *PenaltyAppeal, via, text string) error {
	now := s.Now()
	ap.State, ap.Via, ap.Text, ap.WaitingUntil = AppealOpen, via, text, nil
	if ap.ID == 0 {
		ap.PenaltyID, ap.CreatedAt = v.ID, now
		if err := s.R.PenaltyAppeals.Create(ctx, ap); err != nil {
			return err
		}
	} else {
		ap.CreatedAt = now // submitted when the text came, not when the button was pressed
		if err := s.R.PenaltyAppeals.Update(ctx, ap); err != nil {
			return err
		}
	}
	actor := penaltiesActor
	if v.UserID != nil {
		actor = Actor{UserID: v.UserID}
	}
	if err := s.audit(ctx, actor, ActPenaltyAppealed, v.Penalty, map[string]any{"via": via}); err != nil {
		return err
	}
	return s.tellAboutAppeal(ctx, v, *ap)
}

// tellAboutAppeal sends the notice about a new appeal to the places the
// settings name, or to every active admin.
func (s *PenaltyService) tellAboutAppeal(ctx context.Context, v PenaltyView, ap PenaltyAppeal) error {
	st, err := s.Settings(ctx)
	if err != nil {
		return err
	}
	origin := PenaltyAppealAdminsOrigin(v.ID)
	if st.AppealsTo == AppealsToLabels {
		m, err := s.appealNotice(ctx, s.siteLocale(ctx), v, ap)
		if err != nil {
			return err
		}
		ids, err := s.Notifier.SendToLabels(ctx, st.AppealLabelIDs, m, origin)
		if err != nil || len(ids) > 0 {
			return err
		}
		// The labels reach no place now (a muted or left chat): tell the admins instead.
	}
	active := StatusActive
	admins, _, err := s.R.Users.List(ctx, UserFilter{Permission: PermPenaltiesManage, Status: &active})
	if err != nil {
		return err
	}
	for _, u := range admins {
		m, err := s.appealNotice(ctx, s.adminLocale(ctx, u), v, ap)
		if err != nil {
			return err
		}
		if _, err := s.Notifier.SendToUser(ctx, u.ID, m, origin); err != nil {
			return err
		}
	}
	return nil
}

func (s *PenaltyService) siteLocale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return "uk"
}

// PenaltyPageURL is the absolute panel address of a penalty ("" without a public URL).
func (s *PenaltyService) PenaltyPageURL(id int64) string {
	if s.PublicURL == "" {
		return ""
	}
	return strings.TrimRight(s.PublicURL, "/") + "/admin/modules/penalties/" + strconv.FormatInt(id, 10)
}

func (s *PenaltyService) appealNotice(ctx context.Context, loc string, v PenaltyView, ap PenaltyAppeal) (OutMessage, error) {
	titles := make([]string, 0, len(v.Rows))
	for _, r := range v.Rows {
		ch, err := s.R.Chats.Get(ctx, r.ChatID)
		if err != nil {
			return OutMessage{}, err
		}
		titles = append(titles, ch.Title)
	}
	data := map[string]any{"Name": v.NameSnapshot, "Kind": s.I18n.T(loc, "bot.penalty.kind."+string(v.Kind), nil, nil),
		"Chats": strings.Join(titles, ", "), "Text": truncateRunes(ap.Text, appealNoticeRunes)}
	m := OutMessage{Text: s.I18n.T(loc, "bot.penalty.appeal.toAdmins", data, nil)}
	if u := s.PenaltyPageURL(v.ID); u != "" {
		m.Buttons = []LinkButton{{Text: s.I18n.T(loc, "bot.penalty.button.openPanel", nil, nil), URL: u}}
	}
	return m, nil
}

// DecideAppeal accepts or rejects a penalty's open appeal and tells the
// person, even when notices are off (they asked). Accepting lifts the
// penalty where it is still in force and annuls it: it no longer counts.
func (s *PenaltyService) DecideAppeal(ctx context.Context, penaltyID int64, accept bool, answer string, a Actor) (PenaltyAppeal, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return PenaltyAppeal{}, err
	}
	u, err := s.admin(ctx, a.UserID)
	if err != nil {
		return PenaltyAppeal{}, err
	}
	if answer, err = appealText("answer", answer, !accept); err != nil {
		return PenaltyAppeal{}, err
	}
	var ap PenaltyAppeal
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Penalties.Get(ctx, penaltyID)
		if err != nil {
			return err
		}
		if ap, err = s.R.PenaltyAppeals.Of(ctx, p.ID); err != nil {
			return err
		}
		if ap.State != AppealOpen {
			return ErrConflict
		}
		now := s.Now()
		action, details := ActPenaltyAppealRejected, map[string]any{"via": ViaPanel, "answer": answer}
		ap.State = AppealRejected
		if accept {
			action, ap.State = ActPenaltyAppealAccepted, AppealAccepted
			if details["chats"], err = s.liftForAppeal(ctx, p, u, now); err != nil {
				return err
			}
			p.AnnulledAt = &now
			if err := s.R.Penalties.Update(ctx, &p); err != nil {
				return err
			}
		}
		ap.Answer, ap.DecidedBy, ap.DecidedAt = answer, &u.ID, &now
		if err := s.R.PenaltyAppeals.Update(ctx, &ap); err != nil {
			return err
		}
		if err := s.audit(ctx, a, action, p, details); err != nil {
			return err
		}
		if accept {
			if err := s.RefreshStats(ctx); err != nil {
				return err
			}
		}
		return s.tellDecision(ctx, p, ap)
	})
	if err == nil {
		s.wake()
	}
	return ap, err
}

// liftForAppeal ends the penalty in every chat where it is in force and
// returns those chats.
func (s *PenaltyService) liftForAppeal(ctx context.Context, p Penalty, u User, now time.Time) ([]int64, error) {
	rows, err := s.R.Penalties.Chats(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	lifted := []int64{}
	for _, r := range rows {
		if r.State != PenaltyActive {
			continue
		}
		r.State, r.LiftedBy, r.LiftedAt, r.LiftReason = PenaltyLifted, &u.ID, &now, "appeal"
		if err := s.R.Penalties.UpdateChat(ctx, &r); err != nil {
			return nil, err
		}
		if err := s.queue(ctx, r.ID, OpLift, nil); err != nil {
			return nil, err
		}
		lifted = append(lifted, r.ChatID)
	}
	return lifted, nil
}

// tellDecision sends the person the decision, never naming the admin.
func (s *PenaltyService) tellDecision(ctx context.Context, p Penalty, ap PenaltyAppeal) error {
	loc := s.siteLocale(ctx)
	key := "bot.penalty.appeal.rejected"
	if ap.State == AppealAccepted {
		key = "bot.penalty.appeal.accepted"
	}
	data := map[string]any{"Kind": s.I18n.T(loc, "bot.penalty.kind."+string(p.Kind), nil, nil), "Answer": ap.Answer}
	_, err := s.Notifier.SendPrivate(ctx, p.Messenger, p.ExternalUserID, OutMessage{Text: s.I18n.T(loc, key, data, nil)},
		PenaltyAppealOrigin(p.ID))
	return err
}

// StartAppeal answers a press of «Оскаржити» under the notice: the bot asks
// for the text and waits AppealWait for it. It returns the key of a short
// answer to show, or "" when the prompt went as its own message.
// ErrNotFound: the presser is not the punished account.
func (s *PenaltyService) StartAppeal(ctx context.Context, messenger, fromExternalID string, penaltyID int64) (string, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return "", err
	}
	var key string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.R.Penalties.Get(ctx, penaltyID)
		if err != nil {
			return err
		}
		if p.Messenger != messenger || p.ExternalUserID != fromExternalID {
			return ErrNotFound
		}
		ap, err := s.R.PenaltyAppeals.Of(ctx, p.ID)
		switch {
		case err == nil && ap.State != AppealWaiting:
			key = "bot.penalty.appeal.already"
			return nil
		case err != nil && !errors.Is(err, ErrNotFound):
			return err
		}
		v, err := s.view(ctx, p)
		if err != nil {
			return err
		}
		now := s.Now()
		if ok, _, err := s.Appealable(ctx, v, now); err != nil {
			return err
		} else if !ok {
			key = "bot.penalty.appeal.notAppealable"
			return nil
		}
		// Only the latest press waits: a later text must not become an appeal
		// against another penalty.
		for {
			other, err := s.R.PenaltyAppeals.Waiting(ctx, messenger, fromExternalID, now)
			if errors.Is(err, ErrNotFound) || (err == nil && other.ID == ap.ID) {
				break
			} else if err != nil {
				return err
			}
			other.State = AppealExpired
			if err := s.R.PenaltyAppeals.Update(ctx, &other); err != nil {
				return err
			}
		}
		until := now.Add(AppealWait) // a press again starts the wait anew
		if ap.ID == 0 {
			ap = PenaltyAppeal{PenaltyID: p.ID, Via: ViaTelegram, State: AppealWaiting, WaitingUntil: &until, CreatedAt: now}
			if err := s.R.PenaltyAppeals.Create(ctx, &ap); err != nil && !errors.Is(err, ErrConflict) {
				return err // a conflict: another press got there first, it waits already
			}
		} else {
			ap.WaitingUntil = &until
			if err := s.R.PenaltyAppeals.Update(ctx, &ap); err != nil {
				return err
			}
		}
		return s.tellPerson(ctx, p, "bot.penalty.appeal.prompt")
	})
	return key, err
}

// OnPrivateText takes a private text as the text of the appeal the bot waits
// for from this account; false when there is none or the text is a command.
func (s *PenaltyService) OnPrivateText(ctx context.Context, messenger, fromExternalID, text string) (bool, error) {
	if strings.HasPrefix(strings.TrimSpace(text), "/") {
		return false, nil
	}
	if on, err := s.Modules.Enabled(ctx, PenaltiesCode); err != nil || !on {
		return false, err
	}
	taken := false
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		ap, err := s.R.PenaltyAppeals.Waiting(ctx, messenger, fromExternalID, s.Now())
		if errors.Is(err, ErrNotFound) {
			return nil
		} else if err != nil {
			return err
		}
		taken = true
		p, err := s.R.Penalties.Get(ctx, ap.PenaltyID)
		if err != nil {
			return err
		}
		clean, err := appealText("text", text, true)
		if err != nil {
			return s.tellPerson(ctx, p, "bot.penalty.appeal.tooLong")
		}
		v, err := s.view(ctx, p)
		if err != nil {
			return err
		}
		if err := s.openAppeal(ctx, v, &ap, ViaTelegram, clean); err != nil {
			return err
		}
		return s.tellPerson(ctx, p, "bot.penalty.appeal.received")
	})
	return taken, err
}

// tellPerson sends the punished person a short text about their appeal.
func (s *PenaltyService) tellPerson(ctx context.Context, p Penalty, key string) error {
	_, err := s.Notifier.SendPrivate(ctx, p.Messenger, p.ExternalUserID,
		OutMessage{Text: s.I18n.T(s.siteLocale(ctx), key, nil, nil)}, PenaltyAppealOrigin(p.ID))
	return err
}

// AppealView is an appeal with its penalty.
type AppealView struct {
	PenaltyAppeal
	Penalty PenaltyView
}

// Appeals returns one page of open and decided appeals (open first), their
// total and how many are open.
func (s *PenaltyService) Appeals(ctx context.Context, limit, offset int) ([]AppealView, int, int, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return nil, 0, 0, err
	}
	aps, total, open, err := s.R.PenaltyAppeals.List(ctx, limit, offset)
	if err != nil {
		return nil, 0, 0, err
	}
	out := make([]AppealView, 0, len(aps))
	for _, ap := range aps {
		p, err := s.R.Penalties.Get(ctx, ap.PenaltyID)
		if err != nil {
			return nil, 0, 0, err
		}
		v, err := s.view(ctx, p)
		if err != nil {
			return nil, 0, 0, err
		}
		out = append(out, AppealView{PenaltyAppeal: ap, Penalty: v})
	}
	return out, total, open, nil
}

// appealOf returns the penalty's appeal as admins see it: nil when there is
// none or the bot still waits for the text; with how the decision was delivered.
func (s *PenaltyService) appealOf(ctx context.Context, id int64) (*PenaltyAppeal, OutboxState, error) {
	ap, err := s.R.PenaltyAppeals.Of(ctx, id)
	if errors.Is(err, ErrNotFound) || (err == nil && ap.State == AppealWaiting) {
		return nil, "", nil
	} else if err != nil {
		return nil, "", err
	}
	var delivery OutboxState
	if ap.DecidedAt != nil {
		items, err := s.R.Outbox.ListByOrigin(ctx, PenaltyAppealOrigin(id))
		if err != nil {
			return nil, "", err
		}
		for _, it := range items {
			if !it.CreatedAt.Before(*ap.DecidedAt) {
				delivery = it.State
			}
		}
	}
	return &ap, delivery, nil
}

// MyPenalty is a penalty as the punished person sees it in the cabinet.
type MyPenalty struct {
	PenaltyView
	// Rule is the cited rule; nil when none or the rules page is for admins only.
	Rule *Citation
	// Appeal is the person's appeal; nil when none (or the bot still waits for its text).
	Appeal      *PenaltyAppeal
	Appealable  bool
	AppealUntil *time.Time
}

// myPenaltiesShown is how many penalties the cabinet lists.
const myPenaltiesShown = 50

// Mine returns the latest penalties of the user's linked accounts, newest first.
func (s *PenaltyService) Mine(ctx context.Context, userID int64) ([]MyPenalty, error) {
	vs, _, err := s.ForUser(ctx, userID, myPenaltiesShown, 0)
	if err != nil {
		return nil, err
	}
	now := s.Now()
	out := make([]MyPenalty, 0, len(vs))
	for _, v := range vs {
		if !TookEffect(v.Penalty, v.Rows) {
			continue // a /ban waiting for the admin, cancelled, or refused everywhere: nothing happened
		}
		m := MyPenalty{PenaltyView: v}
		if m.Rule, err = s.Cite(ctx, v.Penalty); err != nil {
			return nil, err
		}
		if m.Rule != nil && m.Rule.Visibility == VisAdmins {
			m.Rule = nil
		}
		if m.Appeal, _, err = s.appealOf(ctx, v.ID); err != nil {
			return nil, err
		}
		if m.Appealable, m.AppealUntil, err = s.Appealable(ctx, v, now); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// MyPenalty returns one of the user's penalties; ErrNotFound when it is not theirs.
func (s *PenaltyService) MyPenalty(ctx context.Context, userID, penaltyID int64) (MyPenalty, error) {
	mine, err := s.Mine(ctx, userID)
	if err != nil {
		return MyPenalty{}, err
	}
	for _, m := range mine {
		if m.ID == penaltyID {
			return m, nil
		}
	}
	return MyPenalty{}, ErrNotFound
}

// OpenAppealCount counts the appeals that wait for a decision (0 while the module is off).
func (s *PenaltyService) OpenAppealCount(ctx context.Context) (int, error) {
	if s.Modules.Require(ctx, PenaltiesCode) != nil {
		return 0, nil
	}
	_, _, open, err := s.R.PenaltyAppeals.List(ctx, 1, 0)
	return open, err
}
