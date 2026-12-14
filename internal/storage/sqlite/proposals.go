package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Proposals implements domain.ProposalRepo.
type Proposals struct{ DB DB }

var _ domain.ProposalRepo = Proposals{}

const proposalColumns = `id, kind, target, payload, preview, summary, note, status, user_id, grant_id, client, created_at,
	decided_at, decided_by, comment, result`

func scanProposal(s scanner) (domain.Proposal, error) {
	var p domain.Proposal
	var payload, preview, created, result string
	var decided sql.NullString
	var grant, decidedBy sql.NullInt64
	if err := s.Scan(&p.ID, &p.Kind, &p.Target, &payload, &preview, &p.Summary, &p.Note, &p.Status, &p.UserID, &grant, &p.Client,
		&created, &decided, &decidedBy, &p.Comment, &result); err != nil {
		return p, mapErr(err)
	}
	p.Payload, p.Preview, p.Result = json.RawMessage(payload), json.RawMessage(preview), json.RawMessage(result)
	p.GrantID = grant.Int64
	p.Created, p.Decided = parseTime(created), parseTimePtr(decided)
	if decidedBy.Valid {
		p.DecidedBy = &decidedBy.Int64
	}
	return p, nil
}

func nullID(id int64) any {
	if id == 0 {
		return nil
	}
	return id
}

func rawOr(r json.RawMessage, def string) string {
	if len(r) == 0 {
		return def
	}
	return string(r)
}

// Create inserts a proposal and sets its ID.
func (r Proposals) Create(ctx context.Context, p *domain.Proposal) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO proposals (kind, target, payload, preview, summary, note, status, user_id,
		grant_id, client, created_at, comment, result) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		p.Kind, p.Target, rawOr(p.Payload, "null"), rawOr(p.Preview, "null"), p.Summary, p.Note, string(p.Status), p.UserID,
		nullID(p.GrantID), p.Client, fmtTime(p.Created), p.Comment, rawOr(p.Result, "null"))
	if err != nil {
		return mapErr(err)
	}
	p.ID, err = res.LastInsertId()
	return err
}

// Get returns one proposal.
func (r Proposals) Get(ctx context.Context, id int64) (domain.Proposal, error) {
	return scanProposal(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+proposalColumns+` FROM proposals WHERE id = ?`, id))
}

// List returns proposals newest first, and how many match.
func (r Proposals) List(ctx context.Context, f domain.ProposalFilter) ([]domain.Proposal, int, error) {
	var where []string
	var args []any
	if f.Status != "" {
		where, args = append(where, "status = ?"), append(args, string(f.Status))
	}
	if f.UserID != 0 {
		where, args = append(where, "user_id = ?"), append(args, f.UserID)
	}
	if f.GrantID != 0 {
		where, args = append(where, "grant_id = ?"), append(args, f.GrantID)
	}
	if f.Kinds != nil {
		if len(f.Kinds) == 0 {
			where = append(where, "0 = 1")
		} else {
			where = append(where, "kind IN (?"+strings.Repeat(", ?", len(f.Kinds)-1)+")")
			for _, k := range f.Kinds {
				args = append(args, k)
			}
		}
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM proposals`+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+proposalColumns+` FROM proposals`+cond+` ORDER BY id DESC LIMIT ? OFFSET ?`,
		append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Proposal{}
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, p)
	}
	return out, total, rows.Err()
}

// Update writes what can change after a proposal is made.
func (r Proposals) Update(ctx context.Context, p domain.Proposal) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE proposals SET status = ?, preview = ?, summary = ?, decided_at = ?, decided_by = ?,
		comment = ?, result = ? WHERE id = ?`, string(p.Status), rawOr(p.Preview, "null"), p.Summary, fmtTimePtr(p.Decided),
		nullInt(p.DecidedBy), p.Comment, rawOr(p.Result, "null"), p.ID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// PendingFor returns the pending proposals of a kind and target.
func (r Proposals) PendingFor(ctx context.Context, kind, target string) ([]domain.Proposal, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+proposalColumns+` FROM proposals WHERE status = 'pending' AND kind = ? AND target = ?`,
		kind, target)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Proposal
	for rows.Next() {
		p, err := scanProposal(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// CountPendingPrefix counts the pending proposals of a kind whose target starts with prefix.
func (r Proposals) CountPendingPrefix(ctx context.Context, kind, prefix string) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM proposals WHERE status = 'pending' AND kind = ?
		AND substr(target, 1, length(?)) = ?`, kind, prefix, prefix).Scan(&n)
	return n, err
}

// ExpirePending marks pending proposals created before t as expired.
func (r Proposals) ExpirePending(ctx context.Context, before time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE proposals SET status = 'expired' WHERE status = 'pending' AND created_at < ?`,
		fmtTime(before))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// CountPending counts pending proposals created since t (older ones are expired).
func (r Proposals) CountPending(ctx context.Context, since time.Time) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT COUNT(*) FROM proposals WHERE status = 'pending' AND created_at >= ?`, fmtTime(since)).Scan(&n)
	return n, err
}
