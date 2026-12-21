package domain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/obs"
)

const (
	outboxBatch   = 50
	maxErrorRunes = 500
)

// OutboxWorker delivers queued messages, one at a time, retrying what can
// get better and giving up on what cannot.
type OutboxWorker struct {
	R          Repos
	Now        Clock
	Messengers Messengers
	Chats      *ChatService
	// Files loads the files of the file store messages carry (#499); nil: such a message fails.
	Files *FileService
	Log   *slog.Logger

	Tick       time.Duration // how often to look for due rows
	Spacing    time.Duration // minimum gap between two sends to one chat
	MaxAge     time.Duration // give up this long after a row was queued
	BackoffMin time.Duration
	BackoffMax time.Duration

	wake     chan struct{}
	lastSent map[string]time.Time
	onSent   []sentHook

	results metric.Int64Counter // nil until Instrument
	backlog atomic.Int64
	oldest  atomic.Int64 // unix seconds of the oldest pending row; 0: none
}

// Instrument makes the worker's instruments from m: messages by how they
// ended (sent, failed, retry) and the pending backlog, which the worker
// counts once a round. Call it before Run.
func (w *OutboxWorker) Instrument(m metric.Meter) {
	m = obs.Meter(m)
	w.results = obs.Must(m.Int64Counter("homelander.outbox.deliveries",
		metric.WithDescription("Outbox delivery attempts by result: sent, failed (given up) or retry.")))
	pending := obs.Must(m.Int64ObservableGauge("homelander.outbox.pending",
		metric.WithDescription("Messages waiting in the outbox.")))
	age := obs.Must(m.Float64ObservableGauge("homelander.outbox.oldest.age", metric.WithUnit("s"),
		metric.WithDescription("How long the oldest waiting message has waited; 0 when none waits.")))
	_, _ = m.RegisterCallback(func(_ context.Context, o metric.Observer) error {
		o.ObserveInt64(pending, w.backlog.Load())
		a := 0.0
		if at := w.oldest.Load(); at != 0 {
			a = max(0, w.Now().Sub(time.Unix(at, 0)).Seconds())
		}
		o.ObserveFloat64(age, a)
		return nil
	}, pending, age)
}

// countBacklog refreshes what the backlog gauges show.
func (w *OutboxWorker) countBacklog(ctx context.Context) {
	if w.results == nil {
		return
	}
	n, oldest, err := w.R.Outbox.Backlog(ctx)
	if err != nil {
		return
	}
	w.backlog.Store(int64(n))
	if oldest == nil {
		w.oldest.Store(0)
	} else {
		w.oldest.Store(oldest.Unix())
	}
}

type sentHook struct {
	prefix string
	fn     func(ctx context.Context, it OutboxItem, sent SentMessage) error
}

// OnSent makes fn hear about every message sent for an origin starting with
// prefix, with the id the messenger gave it, so a module can edit it later.
// An error is logged, not retried. Set it before Run.
func (w *OutboxWorker) OnSent(prefix string, fn func(ctx context.Context, it OutboxItem, sent SentMessage) error) {
	w.onSent = append(w.onSent, sentHook{prefix, fn})
}

// NewOutboxWorker returns a worker with the default timings.
func NewOutboxWorker(r Repos, now Clock, m Messengers, chats *ChatService, log *slog.Logger) *OutboxWorker {
	return &OutboxWorker{R: r, Now: now, Messengers: m, Chats: chats, Log: log,
		Tick: 5 * time.Second, Spacing: 3 * time.Second, MaxAge: 24 * time.Hour,
		BackoffMin: 10 * time.Second, BackoffMax: 30 * time.Minute,
		wake: make(chan struct{}, 1), lastSent: map[string]time.Time{}}
}

// Wake asks the worker to look for work now; it never blocks.
func (w *OutboxWorker) Wake() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

// Run delivers until ctx is done.
func (w *OutboxWorker) Run(ctx context.Context) {
	t := time.NewTicker(w.Tick)
	defer t.Stop()
	for {
		if _, err := w.RunOnce(ctx); err != nil && ctx.Err() == nil {
			w.Log.Warn("outbox round failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-w.wake:
		}
	}
}

// RunOnce sends every due row it may send now and returns how many it attempted.
func (w *OutboxWorker) RunOnce(ctx context.Context) (int, error) {
	defer w.countBacklog(ctx)
	now := w.Now()
	due, err := w.R.Outbox.Due(ctx, now, outboxBatch)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, it := range due {
		if ctx.Err() != nil {
			return n, nil
		}
		key := it.Messenger + "/" + it.To.ChatID
		if last, ok := w.lastSent[key]; ok && now.Sub(last) < w.Spacing {
			continue
		}
		w.lastSent[key] = now
		n++
		if err := w.deliver(ctx, it, now); err != nil {
			return n, err
		}
	}
	return n, nil
}

// outboxMuted is the error of a row whose chat was muted before it was sent.
const outboxMuted = "chat muted"

func (w *OutboxWorker) deliver(ctx context.Context, it OutboxItem, now time.Time) error {
	if it.Msg.Unpin != "" {
		return w.deliverUnpin(ctx, it, now)
	}
	if it.Msg.Edit != "" {
		return w.deliverEdit(ctx, it, now)
	}
	if it.Msg.DeleteOf != 0 || it.Msg.DeleteMessage != "" {
		return w.deliverDelete(ctx, it, now)
	}
	if it.Msg.TagMember != "" {
		return w.deliverTag(ctx, it, now)
	}
	return w.deliverSend(ctx, it, now)
}

// deliverSend sends a row's message as a new one.
func (w *OutboxWorker) deliverSend(ctx context.Context, it OutboxItem, now time.Time) error {
	// A chat muted after the row was queued gets nothing. Private chats are
	// not in the chats table and pass.
	ch, err := w.R.Chats.GetByExternal(ctx, it.Messenger, it.To.ChatID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return err
	}
	if err == nil && ch.Muted {
		it.State, it.LastError = OutboxFailed, outboxMuted
		return w.finish(ctx, it, w.R.Outbox.Update(ctx, &it))
	}
	m, err := w.Messengers.Get(it.Messenger)
	if err == nil {
		err = w.loadImage(ctx, &it.Msg)
	}
	var sent SentMessage
	if err == nil {
		sent, err = m.Send(ctx, it.To, it.Msg)
	}
	// Only pinned messages are recorded: a pin Telegram refused is not, one
	// whose answer never came may have happened and is.
	var se *SendError
	if it.Msg.Pin && sent.ID != "" && (err == nil || (errors.As(err, &se) && se.Kind == SendSentWarning && se.MaybePinned)) {
		if err := w.recordPin(ctx, it, sent.ID, now); err != nil {
			return err
		}
	}
	if sent.ID != "" && (err == nil || (errors.As(err, &se) && se.Kind == SendSentWarning)) {
		it.MessageID = sent.ID
		w.sent(ctx, it, sent)
	}
	return w.settle(ctx, it, err, now)
}

func (w *OutboxWorker) recordPin(ctx context.Context, it OutboxItem, messageID string, now time.Time) error {
	p := PinnedMessage{Origin: it.Origin, Messenger: it.Messenger, To: it.To, MessageID: messageID, OutboxID: &it.ID,
		UserID: it.UserID, PinnedAt: now}
	return w.R.Pins.Add(ctx, &p)
}

// sent tells the OnSent hooks of the row's origin.
func (w *OutboxWorker) sent(ctx context.Context, it OutboxItem, sent SentMessage) {
	for _, h := range w.onSent {
		if strings.HasPrefix(it.Origin, h.prefix) {
			if herr := h.fn(ctx, it, sent); herr != nil {
				w.Log.Warn("outbox sent hook failed", "origin", it.Origin, "err", herr)
			}
		}
	}
}

// deliverDelete deletes the message an earlier row sent, or, with
// DeleteMessage, a message in the row's chat (such as a join notice a module
// cleans up). Rows of one chat go out in order, so that earlier row is done by
// now; when it sent nothing (it failed, or it is gone from the outbox) there
// is nothing to delete. Like an edit it is not skipped in a muted chat.
func (w *OutboxWorker) deliverDelete(ctx context.Context, it OutboxItem, now time.Time) error {
	of := OutboxItem{To: it.To, MessageID: it.Msg.DeleteMessage}
	if it.Msg.DeleteOf != 0 {
		var err error
		of, err = w.R.Outbox.Get(ctx, it.Msg.DeleteOf)
		if errors.Is(err, ErrNotFound) || (err == nil && of.MessageID == "") {
			return w.settle(ctx, it, nil, now)
		}
		if err != nil {
			return err
		}
	}
	m, err := w.Messengers.Get(it.Messenger)
	if err == nil {
		if d, ok := m.(SentDeleter); ok {
			err = d.DeleteSent(ctx, of.To, of.MessageID)
		} else {
			err = &SendError{Kind: SendPermanent, Err: errors.New("this messenger cannot delete messages")}
		}
	}
	return w.settle(ctx, it, err, now)
}

// deliverTag gives a group member a member tag unless they have one already
// (other than TagReplace).
// Like a deletion it is not skipped in a muted chat: it posts nothing.
func (w *OutboxWorker) deliverTag(ctx context.Context, it OutboxItem, now time.Time) error {
	m, err := w.Messengers.Get(it.Messenger)
	if err == nil {
		if t, ok := m.(MemberTagger); ok {
			_, err = t.TagMember(ctx, it.To, it.Msg.TagMember, it.Msg.Tag, it.Msg.TagReplace)
		} else {
			err = &SendError{Kind: SendPermanent, Err: errors.New("this messenger cannot tag members")}
		}
	}
	return w.settle(ctx, it, err, now)
}

// deliverEdit edits a message the bot sent. Like unpinning, it is not
// skipped in a muted chat: it changes what is there, it adds nothing. A row
// with a picture is a media edit; with Resend, an edit refused for good is
// sent as a new message instead. With Pin it also pins the message, unless
// this origin's pin is on it already; a row with Pin and no text only pins.
func (w *OutboxWorker) deliverEdit(ctx context.Context, it OutboxItem, now time.Time) error {
	if it.Msg.ImageAssetID != 0 || it.Msg.ImageFileID != 0 || it.Msg.StoredFileID != 0 {
		return w.deliverMediaEdit(ctx, it, now)
	}
	m, err := w.Messengers.Get(it.Messenger)
	if err != nil {
		return w.settle(ctx, it, err, now)
	}
	if it.Msg.Text != "" || !it.Msg.Pin {
		msg := it.Msg
		msg.Edit, msg.Pin = "", false
		err = m.Edit(ctx, it.To, it.Msg.Edit, msg)
	}
	// Pin: pin the message (after the edit, or alone when the row has no text).
	if err == nil && it.Msg.Pin {
		err = w.pinEdited(ctx, m, it, now)
	}
	return w.settle(ctx, it, err, now)
}

func (w *OutboxWorker) deliverMediaEdit(ctx context.Context, it OutboxItem, now time.Time) error {
	m, err := w.Messengers.Get(it.Messenger)
	if err != nil {
		return w.settle(ctx, it, err, now)
	}
	msg := it.Msg
	msg.Edit, msg.Pin = "", false
	if err = w.loadImage(ctx, &msg); err == nil {
		if me, ok := m.(MediaEditor); ok {
			err = me.EditMedia(ctx, it.To, it.Msg.Edit, msg)
		} else {
			err = &SendError{Kind: SendPermanent, Err: errors.New("this messenger cannot edit a picture")}
		}
	}
	var se *SendError
	if err != nil && it.Msg.Resend && errors.As(err, &se) && se.Kind == SendPermanent {
		// The card is gone or too old to edit: post it anew in the row's place.
		w.Log.Info("outbox media edit refused, sending anew", "id", it.ID, "origin", it.Origin, "err", err)
		fresh := it
		fresh.Msg.Edit, fresh.Msg.Resend = "", false
		return w.deliverSend(ctx, fresh, now)
	}
	if err == nil && it.Msg.Pin {
		err = w.pinEdited(ctx, m, it, now)
	}
	return w.settle(ctx, it, err, now)
}

// pinEdited pins a message a media edit changed, unless the origin's pin is
// on it already; a failed pin is a SendSentWarning, as after a send.
func (w *OutboxWorker) pinEdited(ctx context.Context, m Messenger, it OutboxItem, now time.Time) error {
	pins, err := w.R.Pins.ActiveAt(ctx, it.Origin, it.Messenger, it.To)
	if err != nil {
		return err
	}
	for _, p := range pins {
		if p.MessageID == it.Msg.Edit {
			return nil
		}
	}
	pn, ok := m.(Pinner)
	if !ok {
		return &SendError{Kind: SendSentWarning, Err: errors.New("this messenger cannot pin")}
	}
	if err := pn.Pin(ctx, it.To, it.Msg.Edit); err != nil {
		var se *SendError
		maybe := !errors.As(err, &se) || se.Kind == SendRetry
		if maybe {
			if err := w.recordPin(ctx, it, it.Msg.Edit, now); err != nil {
				return err
			}
		}
		return &SendError{Kind: SendSentWarning, MaybePinned: maybe, Err: fmt.Errorf("pin: %w", err)}
	}
	return w.recordPin(ctx, it, it.Msg.Edit, now)
}

// deliverUnpin unpins the pins the row's origin left in its place. A pin
// that cannot be unpinned for good keeps the error and counts as done.
func (w *OutboxWorker) deliverUnpin(ctx context.Context, it OutboxItem, now time.Time) error {
	pins, err := w.R.Pins.ActiveAt(ctx, it.Msg.Unpin, it.Messenger, it.To)
	if err != nil {
		return err
	}
	m, err := w.Messengers.Get(it.Messenger)
	left := pins
	for err == nil && len(left) > 0 {
		if err = m.Unpin(ctx, it.To, left[0].MessageID); err == nil {
			if err := w.R.Pins.MarkUnpinned(ctx, left[0].ID, now, ""); err != nil {
				return err
			}
			left = left[1:]
		}
	}
	// A pin is done for good when the error will not get better, or when the
	// row gives up retrying; anything else (also an error that is not a
	// SendError) is retried with the pins still waiting.
	var se *SendError
	final := err != nil && errors.As(err, &se) && se.Kind != SendRetry
	if err != nil && !final && now.Sub(it.CreatedAt) >= w.MaxAge {
		final = true
	}
	if final {
		msg := truncateRunes(err.Error(), maxErrorRunes)
		for _, p := range left {
			if err := w.R.Pins.MarkUnpinned(ctx, p.ID, now, msg); err != nil {
				return err
			}
		}
	}
	return w.settle(ctx, it, err, now)
}

// settle records how a send (or an unpin) went: sent, retried later, or failed.
func (w *OutboxWorker) settle(ctx context.Context, it OutboxItem, err error, now time.Time) error {
	it.Attempts++
	if err == nil {
		it.State, it.SentAt, it.LastError = OutboxSent, &now, ""
		return w.finish(ctx, it, w.R.Outbox.Update(ctx, &it))
	}
	it.LastError = truncateRunes(err.Error(), maxErrorRunes)
	var se *SendError
	if !errors.As(err, &se) {
		se = &SendError{Kind: SendRetry, Err: err}
	}
	switch se.Kind {
	case SendSentWarning:
		it.State, it.SentAt = OutboxSent, &now
	case SendChatMoved:
		if err := w.Chats.ChatMoved(ctx, it.Messenger, it.To.ChatID, se.NewChatID); err != nil {
			return err
		}
		it.To.ChatID, it.NextAttemptAt = se.NewChatID, now
	case SendChatGone:
		if err := w.Chats.MarkGone(ctx, it.Messenger, it.To.ChatID); err != nil {
			return err
		}
		it.State = OutboxFailed
	case SendThreadGone:
		if err := w.Chats.MarkTopicGone(ctx, it.Messenger, it.To.ChatID, it.To.ThreadID); err != nil {
			return err
		}
		it.State = OutboxFailed
	case SendRetry:
		if now.Sub(it.CreatedAt) >= w.MaxAge {
			it.State = OutboxFailed
			break
		}
		it.NextAttemptAt = now.Add(max(se.RetryAfter, w.backoff(it.Attempts)))
	default:
		it.State = OutboxFailed
	}
	if it.State == OutboxFailed {
		w.Log.Warn("outbox message failed", "id", it.ID, "origin", it.Origin, "err", err)
	}
	return w.finish(ctx, it, w.R.Outbox.Update(ctx, &it))
}

// finish drops the row's outbox file once the row is done and no other
// pending row needs it; err is the row's update, returned as it is.
func (w *OutboxWorker) finish(ctx context.Context, it OutboxItem, err error) error {
	if w.results != nil && err == nil {
		result := map[OutboxState]string{OutboxSent: "sent", OutboxFailed: "failed", OutboxPending: "retry"}[it.State]
		w.results.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
	}
	if err != nil || it.State == OutboxPending || it.Msg.ImageFileID == 0 {
		return err
	}
	_, err = w.R.Outbox.DropFileIfUnused(ctx, it.Msg.ImageFileID)
	return err
}

// loadImage reads the photo of a message from the asset store; a missing
// asset will not come back, so it is a permanent failure.
func (w *OutboxWorker) loadImage(ctx context.Context, m *OutMessage) error {
	if m.StoredFileID != 0 {
		return w.loadStoredFile(ctx, m)
	}
	if m.ImageFileID != 0 {
		f, err := w.R.Outbox.File(ctx, m.ImageFileID)
		if errors.Is(err, ErrNotFound) {
			return &SendError{Kind: SendPermanent, Err: fmt.Errorf("outbox file %d not found", m.ImageFileID)}
		} else if err != nil {
			return err
		}
		m.Image = &OutImage{Data: f.Data, ContentType: f.ContentType}
		return nil
	}
	if m.ImageAssetID == 0 {
		return nil
	}
	a, err := w.R.Site.GetAsset(ctx, m.ImageAssetID)
	if errors.Is(err, ErrNotFound) {
		return &SendError{Kind: SendPermanent, Err: fmt.Errorf("image asset %d not found", m.ImageAssetID)}
	} else if err != nil {
		return err
	}
	m.Image = &OutImage{Data: a.Data, ContentType: a.ContentType}
	return nil
}

// backoff is BackoffMin doubled per earlier attempt, capped at BackoffMax.
func (w *OutboxWorker) backoff(attempts int) time.Duration {
	d := w.BackoffMin
	for i := 1; i < attempts && d < w.BackoffMax; i++ {
		d *= 2
	}
	return min(d, w.BackoffMax)
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// loadStoredFile reads the file of the file store a message carries: a photo as its Image, a PDF as its Document.
// A file that is gone will not come back, so it is a permanent failure.
func (w *OutboxWorker) loadStoredFile(ctx context.Context, m *OutMessage) error {
	if w.Files == nil {
		return &SendError{Kind: SendPermanent, Err: errors.New("no file store")}
	}
	f, data, err := w.Files.Read(ctx, m.StoredFileID)
	if errors.Is(err, ErrNotFound) {
		return &SendError{Kind: SendPermanent, Err: fmt.Errorf("file %d not found", m.StoredFileID)}
	} else if err != nil {
		return err
	}
	if f.Kind() == FileKindPDF {
		m.Document = &OutDocument{Name: f.FileName, Data: data}
	} else {
		m.Image = &OutImage{Data: data, ContentType: f.ContentType}
	}
	return nil
}
