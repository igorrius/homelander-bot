package domain

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const maxSendText = 1000

// PageSend is one "Send to chat" of a page: its time and the outbox rows, one
// per chat or topic it went to.
type PageSend struct {
	Origin string
	At     time.Time
	Items  []OutboxItem
}

func pageSendPrefix(pageID int64) string { return "pages:" + strconv.FormatInt(pageID, 10) + ":" }

// Send posts a link to a page's live edition to every chat and topic the
// labels reach, once each, optionally pinned. It returns the outbox row ids.
func (s *SimplePageService) Send(ctx context.Context, pageID int64, labelIDs []int64, text string, pin bool, a Actor) ([]int64, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return nil, err
	}
	var ids []int64
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.livePage(ctx, pageID)
		if err != nil {
			return err
		}
		if _, err := s.R.SimplePages.Live(ctx, pageID); errors.Is(err, ErrNotFound) {
			return ErrConflict
		} else if err != nil {
			return err
		}
		v := validation{}
		text = strings.TrimSpace(text)
		switch n := utf8.RuneCountInString(text); {
		case n == 0:
			v.add("text", "required")
		case n > maxSendText:
			v.add("text", "too_long")
		}
		if len(labelIDs) == 0 {
			v.add("labelIds", "required")
		}
		if err := v.err(); err != nil {
			return err
		}
		labels, err := checkLabelIDs(ctx, s.R, "labelIds", labelIDs)
		if err != nil {
			return err
		}
		m := OutMessage{Text: text, Pin: pin}
		// Telegram refuses buttons with other than https links.
		if u := s.PageURL(p.Slug, nil, ""); strings.HasPrefix(u, "https://") {
			m.Buttons = []LinkButton{{Text: s.I18n.T(s.defaultLocale(ctx), "pages.openRules", nil, nil), URL: u}}
		} else if u != "" {
			m.Text += "\n" + u
		}
		origin := pageSendPrefix(pageID) + strconv.FormatInt(s.Now().UnixNano(), 10)
		if ids, err = s.Notifier.SendToLabels(ctx, labels, m, origin); err != nil {
			return err
		}
		return s.audit(ctx, a, ActPagesSent, pageID, map[string]any{"labelIds": labels, "pin": pin, "destinations": len(ids)})
	})
	return ids, err
}

// Sends returns a page's earlier sends, newest first, while the outbox keeps their rows.
func (s *SimplePageService) Sends(ctx context.Context, pageID int64) ([]PageSend, error) {
	if err := s.Modules.Require(ctx, PagesCode); err != nil {
		return nil, err
	}
	rows, err := s.R.Outbox.ListByOriginPrefix(ctx, pageSendPrefix(pageID))
	if err != nil {
		return nil, err
	}
	by := map[string]*PageSend{}
	for _, r := range rows {
		ps, ok := by[r.Origin]
		if !ok {
			ps = &PageSend{Origin: r.Origin, At: r.CreatedAt}
			by[r.Origin] = ps
		}
		ps.Items = append(ps.Items, r)
	}
	out := make([]PageSend, 0, len(by))
	for _, ps := range by {
		out = append(out, *ps)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Origin > out[j].Origin })
	return out, nil
}
