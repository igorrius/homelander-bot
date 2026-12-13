package domain

import (
	"context"
	"errors"
	"strings"
	"time"
)

// Pending join requests in the admin panel (#391): who asked to join an accepted group, how far they got with the
// registration form, and letting them in or declining from the panel.

// Errors of deciding a join request from the panel.
var (
	// ErrJoinRequestGone: the messenger has no such pending request any more (someone decided it, or the person
	// joined or withdrew it); the panel forgets it.
	ErrJoinRequestGone = errors.New("join_request_gone")
	// ErrNoInviteRights: the bot is not an admin of the group with the right to add members.
	ErrNoInviteRights = errors.New("bot_no_invite_rights")
)

// Audit actions of the panel's decisions.
const (
	ActJoinRequestApproved = "chat.join_approved"
	ActJoinRequestDeclined = "chat.join_declined"
	// ActJoinRequestExpired: the person did not send the registration form in time, the bot declined the request.
	ActJoinRequestExpired = "chat.join_expired"
)

// JoinStage is how far the person behind a join request got on the way into the community.
type JoinStage string

// Join stages, from the furthest back.
const (
	// JoinNoForm: the request came without the registration form (the form is off in the chat, or the bot is not
	// the group's guard).
	JoinNoForm JoinStage = "no_form"
	// JoinFormShown: the form was shown inside the request but never opened.
	JoinFormShown JoinStage = "form_shown"
	// JoinFormOpened: the form was opened, the phone not shared yet.
	JoinFormOpened JoinStage = "form_opened"
	// JoinPhoneShared: the phone is proven in the bot, the form not sent.
	JoinPhoneShared JoinStage = "phone_shared"
	// JoinRegistered: the messenger account belongs to a Homelander user; their status says the rest.
	JoinRegistered JoinStage = "registered"
)

// JoinRequestView is a pending join request as the panel shows it.
type JoinRequestView struct {
	JoinRequest
	ChatTitle string
	Stage     JoinStage
	// User is the Homelander user of the messenger account, when there is one.
	User *User
}

// JoinRequests lists the pending requests to join accepted chats of the last joinRequestTTL, newest first.
func (s *ChatService) JoinRequests(ctx context.Context) ([]JoinRequestView, error) {
	out := []JoinRequestView{}
	if s.R.JoinRequests == nil {
		return out, nil
	}
	reqs, err := s.R.JoinRequests.List(ctx, s.Now().Add(-joinRequestTTL))
	if err != nil {
		return nil, err
	}
	chats := map[int64]Chat{}
	for _, jr := range reqs {
		ch, ok := chats[jr.ChatID]
		if !ok {
			if ch, err = s.R.Chats.Get(ctx, jr.ChatID); err != nil && !errors.Is(err, ErrNotFound) {
				return nil, err
			}
			chats[jr.ChatID] = ch
		}
		if ch.ID == 0 || ch.State != ChatAccepted {
			continue
		}
		v := JoinRequestView{JoinRequest: jr, ChatTitle: ch.Title}
		if v.Stage, v.User, err = s.joinStage(ctx, ch.Messenger, jr); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func (s *ChatService) joinStage(ctx context.Context, messenger string, jr JoinRequest) (JoinStage, *User, error) {
	c, err := s.R.Channels.GetByExternal(ctx, messenger, jr.UserExternalID)
	switch {
	case err == nil:
		u, err := s.R.Users.Get(ctx, c.UserID)
		if err != nil {
			return "", nil, err
		}
		return JoinRegistered, &u, nil
	case !errors.Is(err, ErrNotFound):
		return "", nil, err
	}
	t, err := s.R.RegTokens.CurrentFor(ctx, messenger, jr.UserExternalID)
	if err == nil && s.Now().Before(t.ExpiresAt) {
		return JoinPhoneShared, nil, nil
	} else if err != nil && !errors.Is(err, ErrNotFound) {
		return "", nil, err
	}
	switch {
	case jr.FormOpenedAt != nil:
		return JoinFormOpened, nil, nil
	case jr.FormShownAt != nil:
		return JoinFormShown, nil, nil
	}
	return JoinNoForm, nil, nil
}

// DecideJoinRequest lets the person behind a pending join request into the chat, or declines the request, in the
// messenger; the request is forgotten either way.
func (s *ChatService) DecideJoinRequest(ctx context.Context, id int64, approve bool, a Actor) error {
	if s.R.JoinRequests == nil {
		return ErrNotFound
	}
	jr, err := s.R.JoinRequests.Get(ctx, id)
	if err != nil {
		return err
	}
	ch, err := s.R.Chats.Get(ctx, jr.ChatID)
	if err != nil {
		return err
	}
	adm := s.Admitters[ch.Messenger]
	if adm == nil {
		return ErrNotFound
	}
	if approve {
		err = adm.ApproveJoin(ctx, ch.ExternalID, jr.UserExternalID)
	} else {
		err = adm.DeclineJoin(ctx, ch.ExternalID, jr.UserExternalID)
	}
	if err != nil {
		var me *ModerationError
		if errors.As(err, &me) && me.Kind == ModNoRights {
			return ErrNoInviteRights
		}
		if isRequestMissing(err) {
			if derr := s.R.JoinRequests.Delete(ctx, jr.ChatID, jr.UserExternalID); derr != nil {
				return derr
			}
			return ErrJoinRequestGone
		}
		return err
	}
	action := ActJoinRequestDeclined
	if approve {
		action = ActJoinRequestApproved
	}
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.JoinRequests.Delete(ctx, jr.ChatID, jr.UserExternalID); err != nil {
			return err
		}
		details := map[string]any{"name": jr.Name}
		if c, err := s.R.Channels.GetByExternal(ctx, ch.Messenger, jr.UserExternalID); err == nil {
			details["user"] = c.UserID
		}
		return s.audit(ctx, a, action, ChatTarget(ch.ID), details)
	})
}

// isRequestMissing: Telegram has no such pending request (HIDE_REQUESTER_MISSING), or the person is in the chat
// already (USER_ALREADY_PARTICIPANT).
func isRequestMissing(err error) bool {
	m := strings.ToUpper(err.Error())
	return strings.Contains(m, "HIDE_REQUESTER_MISSING") || strings.Contains(m, "USER_ALREADY_PARTICIPANT")
}

// JoinFormOpened records that a messenger account opened the registration form of its pending join requests.
func (s *ChatService) JoinFormOpened(ctx context.Context, messenger, userExternalID string) {
	if s.R.JoinRequests == nil || userExternalID == "" {
		return
	}
	if err := s.R.JoinRequests.MarkOpened(ctx, messenger, userExternalID, s.Now()); err != nil && s.Log != nil {
		s.Log.Warn("recording that a join request's form was opened failed", "err", err)
	}
}

// ExpireJoinForms declines the join requests whose person got the registration form but did not send it within the
// time the applications settings give (#391): the group's list of requests stays clean, and the person may ask
// again. Someone who sent the form (their account belongs to a user now) waits for the admins as before.
func (s *ChatService) ExpireJoinForms(ctx context.Context) (int, error) {
	if s.R.JoinRequests == nil || s.R.ResidentList == nil {
		return 0, nil
	}
	st, err := s.R.ResidentList.Settings(ctx)
	if err != nil {
		return 0, err
	}
	wait := st.JoinFormDeadline()
	if wait <= 0 {
		return 0, nil
	}
	now := s.Now()
	reqs, err := s.R.JoinRequests.List(ctx, now.Add(-joinRequestTTL))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, jr := range reqs {
		if jr.FormShownAt == nil || now.Before(jr.FormShownAt.Add(wait)) {
			continue
		}
		ch, err := s.R.Chats.Get(ctx, jr.ChatID)
		if err != nil || ch.State != ChatAccepted {
			continue
		}
		if _, err := s.R.Channels.GetByExternal(ctx, ch.Messenger, jr.UserExternalID); err == nil {
			continue // they applied
		} else if !errors.Is(err, ErrNotFound) {
			return n, err
		}
		adm := s.Admitters[ch.Messenger]
		if adm == nil {
			continue
		}
		if err := adm.DeclineJoin(ctx, ch.ExternalID, jr.UserExternalID); err != nil && !isRequestMissing(err) {
			if s.Log != nil {
				s.Log.Warn("declining an expired join request failed", "chat", ch.ID, "err", err)
			}
			continue
		}
		err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
			if err := s.R.JoinRequests.Delete(ctx, jr.ChatID, jr.UserExternalID); err != nil {
				return err
			}
			return s.audit(ctx, Actor{}, ActJoinRequestExpired, ChatTarget(ch.ID), map[string]any{"name": jr.Name, "hours": int(wait / time.Hour)})
		})
		if err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// DeclineJoinRequestsOf declines the pending requests of a user's messenger accounts to join the community's accepted
// chats (#407): the admins rejected their application, so the requests would only wait in the group for nothing.
// Each declined request is audited as chat.join_declined with reason "user_rejected". Failures are logged: the
// admins can still decline a request in the panel.
func (s *ChatService) DeclineJoinRequestsOf(ctx context.Context, userID int64, a Actor) {
	if s.R.JoinRequests == nil || userID <= 0 {
		return
	}
	warn := func(msg string, err error) {
		if s.Log != nil {
			s.Log.Warn(msg, "user", userID, "err", err)
		}
	}
	chans, err := s.R.Channels.ListByUser(ctx, userID)
	if err != nil {
		warn("looking up a rejected applicant's accounts failed", err)
		return
	}
	since := s.Now().Add(-joinRequestTTL)
	for _, c := range chans {
		reqs, err := s.R.JoinRequests.ListByUser(ctx, c.Type, c.ExternalID, since)
		if err != nil {
			warn("listing a rejected applicant's join requests failed", err)
			continue
		}
		for _, jr := range reqs {
			ch, err := s.R.Chats.Get(ctx, jr.ChatID)
			if err != nil || ch.State != ChatAccepted {
				continue
			}
			adm := s.Admitters[ch.Messenger]
			if adm == nil {
				continue
			}
			if err := adm.DeclineJoin(ctx, ch.ExternalID, jr.UserExternalID); err != nil && !isRequestMissing(err) {
				warn("declining a rejected applicant's join request failed", err)
				continue
			}
			err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
				if err := s.R.JoinRequests.Delete(ctx, jr.ChatID, jr.UserExternalID); err != nil {
					return err
				}
				return s.audit(ctx, a, ActJoinRequestDeclined, ChatTarget(ch.ID),
					map[string]any{"name": jr.Name, "user": userID, "reason": "user_rejected"})
			})
			if err != nil {
				warn("recording a declined join request failed", err)
			}
		}
	}
}
