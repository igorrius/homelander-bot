package domain

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strconv"
)

// HealthBot answers /metrics in a private chat: an admin gets a picture of
// Homelander's own metrics over the last minutes, with a link to the live
// dashboard in the panel. Anyone else gets no answer from it.
type HealthBot struct {
	R             Repos
	Now           Clock
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(context.Context) string
	// Draw writes the metrics dashboard as a PNG.
	Draw func(ctx context.Context, w io.Writer) error
	// DashboardURL is the live dashboard in the admin panel.
	DashboardURL string
}

// HealthOrigin is the outbox origin of the picture sent to an admin.
func HealthOrigin(userID int64) string { return "metrics:" + strconv.FormatInt(userID, 10) }

// OnCommand sends an admin the picture; false for anyone else.
func (h *HealthBot) OnCommand(ctx context.Context, messenger, fromExternalID, _ string) (bool, error) {
	ch, err := h.R.Channels.GetByExternal(ctx, messenger, fromExternalID)
	if errors.Is(err, ErrNotFound) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	u, err := h.R.Users.Get(ctx, ch.UserID)
	if err != nil {
		return false, err
	}
	if !u.Can(PermAuditView) {
		return false, nil
	}
	loc := u.Locale
	if loc == "" && h.DefaultLocale != nil {
		loc = h.DefaultLocale(ctx)
	}
	var png bytes.Buffer
	if err := h.Draw(ctx, &png); err != nil {
		return false, err
	}
	m := OutMessage{Text: h.I18n.T(loc, "bot.metrics.caption", map[string]any{"URL": h.DashboardURL}, nil)}
	err = h.R.Tx.InTx(ctx, func(ctx context.Context) error {
		f := OutboxFile{Data: png.Bytes(), ContentType: "image/png", CreatedAt: h.Now()}
		if err := h.R.Outbox.AddFile(ctx, &f); err != nil {
			return err
		}
		m.ImageFileID = f.ID
		_, err := h.Notifier.SendToUser(ctx, u.ID, m, HealthOrigin(u.ID))
		return err
	})
	return err == nil, err
}

// InMenuFor puts /metrics in the menu of the holders of audit.view, who may use it.
func (h *HealthBot) InMenuFor(_ context.Context, u User) bool { return u.Can(PermAuditView) }
