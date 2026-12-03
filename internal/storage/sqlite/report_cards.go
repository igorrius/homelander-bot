package sqlite

import (
	"context"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// ReportCards implements domain.ReportCardRepo.
type ReportCards struct{ DB DB }

var _ domain.ReportCardRepo = ReportCards{}

const reportCardColumns = `id, origin, messenger, chat_id, thread_id, message_id, posted_at`

func scanReportCard(s scanner) (domain.ReportCard, error) {
	var (
		c      domain.ReportCard
		posted string
	)
	if err := s.Scan(&c.ID, &c.Origin, &c.Messenger, &c.To.ChatID, &c.To.ThreadID, &c.MessageID, &posted); err != nil {
		return c, mapErr(err)
	}
	c.PostedAt = parseTime(posted)
	return c, nil
}

// Card returns the card of a report in one place.
func (r ReportCards) Card(ctx context.Context, origin, messenger string, to domain.Destination) (domain.ReportCard, error) {
	return scanReportCard(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+reportCardColumns+` FROM report_cards
		WHERE origin = ? AND messenger = ? AND chat_id = ? AND thread_id = ?`, origin, messenger, to.ChatID, to.ThreadID))
}

// Cards returns the cards of a report, by id.
func (r ReportCards) Cards(ctx context.Context, origin string) ([]domain.ReportCard, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+reportCardColumns+` FROM report_cards WHERE origin = ? ORDER BY id`, origin)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.ReportCard{}
	for rows.Next() {
		c, err := scanReportCard(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SaveCard records the card of a report in a place, replacing the one recorded there, and sets its ID.
func (r ReportCards) SaveCard(ctx context.Context, c *domain.ReportCard) error {
	err := r.DB.Q(ctx).QueryRowContext(ctx, `INSERT INTO report_cards (origin, messenger, chat_id, thread_id, message_id, posted_at)
		VALUES (?, ?, ?, ?, ?, ?) ON CONFLICT (origin, messenger, chat_id, thread_id)
		DO UPDATE SET message_id = excluded.message_id, posted_at = excluded.posted_at RETURNING id`,
		c.Origin, c.Messenger, c.To.ChatID, c.To.ThreadID, c.MessageID, fmtTime(c.PostedAt)).Scan(&c.ID)
	return mapErr(err)
}
