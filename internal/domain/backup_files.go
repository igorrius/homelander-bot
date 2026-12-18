package domain

import (
	"context"
	"errors"
	"fmt"
	"io"
	"time"
)

// OutFile is a document sent as is, such as a backup file.
type OutFile struct {
	Name    string
	Caption string
	Data    io.Reader
}

// FileSender is a Messenger that can send files.
type FileSender interface {
	SendFile(ctx context.Context, to Destination, f OutFile) error
}

// BackupFiles sends backup files to the places a label reaches. It does not
// use the outbox: files are not kept in the database, which would put each
// backup into the next one. A failed send is retried by the next backup.
type BackupFiles struct {
	N          *Notifier
	Messengers Messengers
	// RetryWait caps how long one send waits when the messenger asks to slow down.
	RetryWait time.Duration
}

// Places counts the chats, topics and people the label reaches.
func (b *BackupFiles) Places(ctx context.Context, labelID int64) (int, error) {
	d, err := b.N.resolve(ctx, labelID)
	return len(d), err
}

// Send sends the backup file to every place the label reaches; open is called
// once per place. It returns how many places got it; the error lists the
// places that did not.
func (b *BackupFiles) Send(ctx context.Context, labelID int64, name string, size int64, open func() (io.ReadCloser, error)) (int, error) {
	if err := b.mayGo(ctx, labelID); err != nil {
		return 0, err
	}
	dests, err := b.N.resolve(ctx, labelID)
	if err != nil {
		return 0, err
	}
	if len(dests) == 0 {
		return 0, errors.New("the label reaches no chat, topic or person")
	}
	caption := b.N.I18n.T(b.N.DefaultLocale(ctx), "backup.file_caption",
		map[string]any{"File": name, "Size": fmt.Sprintf("%.1f MB", float64(size)/(1<<20))}, nil)
	sent := 0
	var errs []error
	for _, d := range dests {
		if err := b.sendOne(ctx, d, name, caption, open); err != nil {
			errs = append(errs, fmt.Errorf("%s %s: %w", d.messenger, placeName(d), err))
			continue
		}
		sent++
	}
	if len(errs) > 0 {
		return sent, fmt.Errorf("%d of %d places did not get the file: %w", len(errs), len(dests), errors.Join(errs...))
	}
	return sent, nil
}

// ErrBackupLabelManaged says the backup label is one the system keeps for a role or a residency status, saved
// before #426. Files do not go there until an admin chooses an ordinary label.
var ErrBackupLabelManaged = errors.New("the backup label is kept for a role or a residency status; choose an ordinary label")

// mayGo refuses a label kept for a role or a residency status: whoever may give the role or change the residency
// would choose who gets the backups (#426).
func (b *BackupFiles) mayGo(ctx context.Context, labelID int64) error {
	l, err := b.N.R.Labels.Get(ctx, labelID)
	if err != nil {
		return err
	}
	if l.Managed() {
		return ErrBackupLabelManaged
	}
	return nil
}

func placeName(d destination) string {
	if d.user != 0 {
		return fmt.Sprintf("user %d", d.user)
	}
	if d.to.ThreadID != "" {
		return "chat " + d.to.ChatID + " topic " + d.to.ThreadID
	}
	return "chat " + d.to.ChatID
}

func (b *BackupFiles) sendOne(ctx context.Context, d destination, name, caption string, open func() (io.ReadCloser, error)) error {
	m, err := b.Messengers.Get(d.messenger)
	if err != nil {
		return err
	}
	fs, ok := m.(FileSender)
	if !ok {
		return errors.New("this messenger cannot send files")
	}
	for attempt := 0; ; attempt++ {
		r, err := open()
		if err != nil {
			return err
		}
		err = fs.SendFile(ctx, d.to, OutFile{Name: name, Caption: caption, Data: r})
		_ = r.Close()
		var se *SendError
		if err == nil || attempt > 0 || !errors.As(err, &se) || se.Kind != SendRetry || se.RetryAfter > b.RetryWait {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(se.RetryAfter):
		}
	}
}
