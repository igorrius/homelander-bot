package domain

import (
	"context"
	"errors"
	"time"
)

const outboxRetention = 30 * 24 * time.Hour

// ErrChatNotAccepted is returned when a test send finds nothing that may receive it.
var ErrChatNotAccepted = errors.New("chat_not_accepted")

// Notifier queues messages in the outbox. Call it inside the transaction of
// the event the message is about, so both are kept or lost together.
type Notifier struct {
	R             Repos
	Now           Clock
	I18n          Translator
	DefaultLocale func(ctx context.Context) string // site setting, else the configured default
	Wake          func()                           // tells the worker there is work; may be nil
}

type destination struct {
	messenger string
	to        Destination
	user      int64 // the user a private message goes to; 0 for chats and topics
}

// userChannel returns the messenger account a label's message reaches a user
// on: only an active user with a linked account receives anything.
func userChannel(ctx context.Context, r Repos, userID int64) (Channel, bool, error) {
	u, err := r.Users.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return Channel{}, false, nil
	}
	if err != nil || u.Status != StatusActive {
		return Channel{}, false, err
	}
	chans, err := r.Channels.ListByUser(ctx, userID)
	if err != nil || len(chans) == 0 {
		return Channel{}, false, err
	}
	return chans[0], true, nil
}

// resolve returns the accepted places and reachable users a label hangs on,
// without duplicates.
func (n *Notifier) resolve(ctx context.Context, labelID int64) ([]destination, error) {
	targets, err := n.R.Labels.Targets(ctx, labelID)
	if err != nil {
		return nil, err
	}
	var out []destination
	seen := map[destination]bool{}
	for _, t := range targets {
		d, ok, err := n.target(ctx, t)
		if err != nil {
			return nil, err
		}
		if ok && !seen[d] {
			seen[d] = true
			out = append(out, d)
		}
	}
	return out, nil
}

// target resolves one chat, topic or user; ok is false when it receives nothing.
func (n *Notifier) target(ctx context.Context, t LabelTarget) (destination, bool, error) {
	if t.Type == TargetUser {
		c, ok, err := userChannel(ctx, n.R, t.ID)
		if !ok {
			return destination{}, false, err
		}
		return destination{c.Type, Destination{ChatID: c.ChatID}, t.ID}, true, nil
	}
	var thread string
	chatID := t.ID
	if t.Type == TargetTopic {
		tp, err := n.R.Topics.Get(ctx, t.ID)
		if err != nil {
			return destination{}, false, err
		}
		if tp.Gone {
			return destination{}, false, nil
		}
		chatID, thread = tp.ChatID, tp.ExternalID
	}
	ch, err := n.R.Chats.Get(ctx, chatID)
	if err != nil {
		return destination{}, false, err
	}
	if ch.State != ChatAccepted || ch.Muted {
		return destination{}, false, nil
	}
	return destination{ch.Messenger, Destination{ChatID: ch.ExternalID, ThreadID: thread}, 0}, true, nil
}

func (n *Notifier) add(ctx context.Context, d destination, m OutMessage, origin string, labelID, userID *int64) (int64, error) {
	now := n.Now()
	it := OutboxItem{Messenger: d.messenger, To: d.to, Msg: m, Origin: origin, LabelID: labelID, UserID: userID,
		State: OutboxPending, NextAttemptAt: now, CreatedAt: now}
	if err := n.R.Outbox.Add(ctx, &it); err != nil {
		return 0, err
	}
	if n.Wake != nil {
		n.Wake()
	}
	return it.ID, nil
}

// SendToLabel queues m for every accepted place and reachable user carrying
// the label and returns how many rows it queued.
func (n *Notifier) SendToLabel(ctx context.Context, labelID int64, m OutMessage, origin string) (int, error) {
	ids, err := n.sendToLabel(ctx, labelID, m, origin)
	return len(ids), err
}

func (n *Notifier) sendToLabel(ctx context.Context, labelID int64, m OutMessage, origin string) ([]int64, error) {
	return n.SendToLabels(ctx, []int64{labelID}, m, origin)
}

// SendToLabels queues m once for every accepted place or reachable user
// carrying any of the labels: a chat, topic or user with two of them gets one
// message (a user who is also in a labelled chat gets both). Each row records
// the first of the labels that reaches its place. It returns the queued ids.
func (n *Notifier) SendToLabels(ctx context.Context, labelIDs []int64, m OutMessage, origin string) ([]int64, error) {
	var ids []int64
	seen := map[destination]bool{}
	for _, labelID := range labelIDs {
		dests, err := n.resolve(ctx, labelID)
		if err != nil {
			return nil, err
		}
		for _, d := range dests {
			if seen[d] {
				continue
			}
			seen[d] = true
			var userID *int64
			if d.user != 0 {
				userID = &d.user
			}
			id, err := n.add(ctx, d, m, origin, &labelID, userID)
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// SendToLabelChats is SendToLabels for the chats and topics only: people
// carrying the labels get nothing.
func (n *Notifier) SendToLabelChats(ctx context.Context, labelIDs []int64, m OutMessage, origin string) ([]int64, error) {
	var ids []int64
	seen := map[destination]bool{}
	for _, labelID := range labelIDs {
		dests, err := n.resolve(ctx, labelID)
		if err != nil {
			return nil, err
		}
		for _, d := range dests {
			if d.user != 0 || seen[d] {
				continue
			}
			seen[d] = true
			id, err := n.add(ctx, d, m, origin, &labelID, nil)
			if err != nil {
				return nil, err
			}
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// ChatPlace is a chat, forum topic or person a label reaches. A chat or topic has its name as admins see it; a
// person (User set) has no title, since whoever posts may not see people's names.
type ChatPlace struct {
	Messenger string
	To        Destination
	LabelID   int64 // the first of the labels that reaches it
	Title     string
	User      int64 // the person a private message goes to; 0 for chats and topics
}

// LabelPlaces returns the accepted chats and topics and the reachable people carrying any of the labels, once
// each, in label order: the places SendToLabels queues for.
func (n *Notifier) LabelPlaces(ctx context.Context, labelIDs []int64) ([]ChatPlace, error) {
	var out []ChatPlace
	seen := map[destination]bool{}
	for _, labelID := range labelIDs {
		targets, err := n.R.Labels.Targets(ctx, labelID)
		if err != nil {
			return nil, err
		}
		for _, t := range targets {
			d, ok, err := n.target(ctx, t)
			if err != nil {
				return nil, err
			}
			if !ok || seen[d] {
				continue
			}
			seen[d] = true
			if d.user != 0 {
				out = append(out, ChatPlace{Messenger: d.messenger, To: d.to, LabelID: labelID, User: d.user})
				continue
			}
			title, err := n.placeTitle(ctx, t)
			if err != nil {
				return nil, err
			}
			out = append(out, ChatPlace{Messenger: d.messenger, To: d.to, LabelID: labelID, Title: title})
		}
	}
	return out, nil
}

// placeTitle names a chat ("Будинок 1") or a topic ("Будинок 1 › Оголошення").
func (n *Notifier) placeTitle(ctx context.Context, t LabelTarget) (string, error) {
	chatID, topic := t.ID, ""
	if t.Type == TargetTopic {
		tp, err := n.R.Topics.Get(ctx, t.ID)
		if err != nil {
			return "", err
		}
		chatID, topic = tp.ChatID, tp.Title
	}
	ch, err := n.R.Chats.Get(ctx, chatID)
	if err != nil {
		return "", err
	}
	if topic != "" {
		return ch.Title + " › " + topic, nil
	}
	return ch.Title, nil
}

// placeTarget is a chat, or a forum topic of it when topic is not 0.
func placeTarget(chat, topic int64) LabelTarget {
	if topic != 0 {
		return LabelTarget{TargetTopic, topic}
	}
	return LabelTarget{TargetChat, chat}
}

// placeOf names a chat or a topic of it; ErrChatNotAccepted when nothing can
// be sent there now (not accepted, muted, a topic that is gone or of another chat).
func (n *Notifier) placeOf(ctx context.Context, chat, topic int64) (string, error) {
	t := placeTarget(chat, topic)
	if topic != 0 {
		tp, err := n.R.Topics.Get(ctx, topic)
		if err != nil {
			return "", err
		}
		if tp.ChatID != chat {
			return "", ErrChatNotAccepted
		}
	}
	if _, ok, err := n.target(ctx, t); err != nil || !ok {
		if err == nil {
			err = ErrChatNotAccepted
		}
		return "", err
	}
	return n.placeTitle(ctx, t)
}

// SendToPlace queues m for a chat, or a forum topic of it (topic not 0).
func (n *Notifier) SendToPlace(ctx context.Context, chat, topic int64, m OutMessage, origin string) (int64, error) {
	d, ok, err := n.target(ctx, placeTarget(chat, topic))
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, ErrChatNotAccepted
	}
	return n.add(ctx, d, m, origin, nil, nil)
}

// QueueAt queues m for one place (from LabelPlaces) and returns the row's id.
func (n *Notifier) QueueAt(ctx context.Context, p ChatPlace, m OutMessage, origin string) (int64, error) {
	labelID := p.LabelID
	var userID *int64
	if p.User != 0 {
		userID = &p.User
	}
	return n.add(ctx, destination{p.Messenger, p.To, p.User}, m, origin, &labelID, userID)
}

// SendPrivate queues m for a person's private chat with the bot, also for
// people who are not registered (the chat id is their messenger id).
func (n *Notifier) SendPrivate(ctx context.Context, messenger, chatID string, m OutMessage, origin string) (int64, error) {
	return n.add(ctx, destination{messenger, Destination{ChatID: chatID}, 0}, m, origin, nil, nil)
}

// SendToUser queues m for the user's linked messenger account; false when there is none.
func (n *Notifier) SendToUser(ctx context.Context, userID int64, m OutMessage, origin string) (bool, error) {
	id, err := n.SendToUserID(ctx, userID, m, origin)
	return id != 0, err
}

// SendToUserID is SendToUser returning the queued row's id (0: none).
func (n *Notifier) SendToUserID(ctx context.Context, userID int64, m OutMessage, origin string) (int64, error) {
	chans, err := n.R.Channels.ListByUser(ctx, userID)
	if err != nil || len(chans) == 0 {
		return 0, err
	}
	c := chans[0]
	return n.add(ctx, destination{c.Type, Destination{ChatID: c.ChatID}, userID}, m, origin, nil, &userID)
}

// Edit queues an edit of a message the bot sent at to (its messenger id).
func (n *Notifier) Edit(ctx context.Context, messenger string, to Destination, messageID string, m OutMessage, origin string) error {
	m.Edit = messageID
	_, err := n.add(ctx, destination{messenger, to, 0}, m, origin, nil, nil)
	return err
}

func (n *Notifier) testMessage(ctx context.Context) OutMessage {
	return OutMessage{Text: n.I18n.T(n.DefaultLocale(ctx), "notify.test", nil, nil)}
}

func (n *Notifier) testTarget(ctx context.Context, t LabelTarget) ([]int64, error) {
	var ids []int64
	err := n.R.Tx.InTx(ctx, func(ctx context.Context) error {
		d, ok, err := n.target(ctx, t)
		if err != nil {
			return err
		}
		if !ok {
			return ErrChatNotAccepted
		}
		id, err := n.add(ctx, d, n.testMessage(ctx), "test", nil, nil)
		ids = []int64{id}
		return err
	})
	return ids, err
}

// TestChat queues a test message to a chat.
func (n *Notifier) TestChat(ctx context.Context, chatID int64) ([]int64, error) {
	return n.testTarget(ctx, LabelTarget{TargetChat, chatID})
}

// TestTopic queues a test message to a forum topic.
func (n *Notifier) TestTopic(ctx context.Context, topicID int64) ([]int64, error) {
	return n.testTarget(ctx, LabelTarget{TargetTopic, topicID})
}

// TestLabel queues a test message to every place carrying the label.
func (n *Notifier) TestLabel(ctx context.Context, labelID int64) ([]int64, error) {
	var ids []int64
	err := n.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := n.R.Labels.Get(ctx, labelID); err != nil {
			return err
		}
		var err error
		if ids, err = n.sendToLabel(ctx, labelID, n.testMessage(ctx), "test"); err != nil {
			return err
		}
		if len(ids) == 0 {
			return ErrChatNotAccepted
		}
		return nil
	})
	return ids, err
}

// Status returns one queued message (for showing a test send's outcome).
func (n *Notifier) Status(ctx context.Context, id int64) (OutboxItem, error) {
	return n.R.Outbox.Get(ctx, id)
}

// Clean deletes sent and failed rows older than 30 days, pins unpinned more
// than 30 days ago, and outbox pictures no pending row needs.
func (n *Notifier) Clean(ctx context.Context) (int, error) {
	before := n.Now().Add(-outboxRetention)
	rows, err := n.R.Outbox.DeleteFinishedBefore(ctx, before)
	if err != nil {
		return rows, err
	}
	pins, err := n.R.Pins.DeleteUnpinnedBefore(ctx, before)
	if err != nil {
		return rows + pins, err
	}
	// Pictures no pending row needs: normally gone when their last row is done; strays after a day.
	files, err := n.R.Outbox.DropUnusedFiles(ctx, n.Now().Add(-outboxFileRetention))
	return rows + pins + files, err
}

const outboxFileRetention = 24 * time.Hour

// Unpin queues one unpin row for every place the origin's messages may be
// pinned in: places with a recorded pin, and places whose pinned copy is
// still pending (the row runs after it, in the chat's order). It returns
// how many rows it queued.
func (n *Notifier) Unpin(ctx context.Context, origin string) (int, error) {
	type place struct {
		messenger string
		to        Destination
	}
	var places []place
	seen := map[place]bool{}
	add := func(p place) {
		if !seen[p] {
			seen[p] = true
			places = append(places, p)
		}
	}
	pins, err := n.R.Pins.Active(ctx, origin)
	if err != nil {
		return 0, err
	}
	for _, p := range pins {
		add(place{p.Messenger, p.To})
	}
	rows, err := n.R.Outbox.ListByOrigin(ctx, origin)
	if err != nil {
		return 0, err
	}
	for _, r := range rows {
		if r.State == OutboxPending && r.Msg.Pin {
			add(place{r.Messenger, r.To})
		}
	}
	for _, p := range places {
		if _, err := n.add(ctx, destination{p.messenger, p.to, 0}, OutMessage{Unpin: origin}, origin, nil, nil); err != nil {
			return 0, err
		}
	}
	return len(places), nil
}
