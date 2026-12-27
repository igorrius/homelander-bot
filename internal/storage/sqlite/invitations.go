package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Invitations implements domain.InvitationRepo.
type Invitations struct{ DB DB }

var _ domain.InvitationRepo = Invitations{}

// invitationSelect reads an invitation with its roles (a JSON array of ids) and premises (a JSON array of
// {"p": premise, "s": status}), both in id order.
const invitationSelect = `SELECT i.id, i.code_hash, i.first_name, i.last_name, coalesce(i.phone, ''), i.created_by,
	i.created_at, i.expires_at, i.status, i.closed_at, i.accepted_user_id, i.access_until,
	(SELECT json_group_array(ir.role_id ORDER BY ir.role_id) FROM invitation_roles ir WHERE ir.invitation_id = i.id),
	(SELECT json_group_array(json_object('p', ip.premise_id, 's', ip.status_id) ORDER BY ip.premise_id)
		FROM invitation_premises ip WHERE ip.invitation_id = i.id)
	FROM invitations i`

type invitationPremiseJSON struct {
	P int64 `json:"p"`
	S int64 `json:"s"`
}

func scanInvitation(s scanner) (domain.Invitation, error) {
	var (
		inv                      domain.Invitation
		created, expires, status string
		closed, until            sql.NullString
		accepted                 sql.NullInt64
		rolesJSON, premisesJSON  string
		premises                 []invitationPremiseJSON
	)
	if err := s.Scan(&inv.ID, &inv.CodeHash, &inv.FirstName, &inv.LastName, &inv.Phone, &inv.CreatedBy, &created,
		&expires, &status, &closed, &accepted, &until, &rolesJSON, &premisesJSON); err != nil {
		return domain.Invitation{}, mapErr(err)
	}
	inv.CreatedAt, inv.ExpiresAt, inv.ClosedAt = parseTime(created), parseTime(expires), parseTimePtr(closed)
	inv.AccessUntil = parseTimePtr(until)
	inv.Status, inv.AcceptedUserID = domain.InvitationStatus(status), intPtr(accepted)
	if err := json.Unmarshal([]byte(rolesJSON), &inv.RoleIDs); err != nil {
		return domain.Invitation{}, err
	}
	if err := json.Unmarshal([]byte(premisesJSON), &premises); err != nil {
		return domain.Invitation{}, err
	}
	for _, p := range premises {
		inv.Premises = append(inv.Premises, domain.InvitationPremise{PremiseID: p.P, StatusID: p.S})
	}
	return inv, nil
}

func (r Invitations) query(ctx context.Context, where string, args ...any) ([]domain.Invitation, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, invitationSelect+` `+where, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Invitation
	for rows.Next() {
		inv, err := scanInvitation(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, inv)
	}
	return out, rows.Err()
}

// Create stores the invitation with its roles and premises and sets ID; a taken hash is domain.ErrConflict.
func (r Invitations) Create(ctx context.Context, inv *domain.Invitation) error {
	return r.DB.InTx(ctx, func(ctx context.Context) error {
		var phone any
		if inv.Phone != "" {
			phone = inv.Phone
		}
		res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO invitations (code_hash, first_name, last_name, phone,
			created_by, created_at, expires_at, status, closed_at, accepted_user_id, access_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			inv.CodeHash, inv.FirstName, inv.LastName, phone, inv.CreatedBy, fmtTime(inv.CreatedAt),
			fmtTime(inv.ExpiresAt), string(inv.Status), fmtTimePtr(inv.ClosedAt), nullInt(inv.AcceptedUserID),
			fmtTimePtr(inv.AccessUntil))
		if err != nil {
			return mapErr(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for _, roleID := range inv.RoleIDs {
			if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO invitation_roles (invitation_id, role_id) VALUES (?, ?)`,
				id, roleID); err != nil {
				return mapErr(err)
			}
		}
		for _, p := range inv.Premises {
			if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO invitation_premises (invitation_id, premise_id, status_id)
				VALUES (?, ?, ?)`, id, p.PremiseID, p.StatusID); err != nil {
				return mapErr(err)
			}
		}
		inv.ID = id
		return nil
	})
}

// Get returns the invitation with id, or domain.ErrNotFound.
func (r Invitations) Get(ctx context.Context, id int64) (domain.Invitation, error) {
	return scanInvitation(r.DB.Q(ctx).QueryRowContext(ctx, invitationSelect+` WHERE i.id = ?`, id))
}

// GetByCodeHash returns the invitation whose code has hash, or domain.ErrNotFound.
func (r Invitations) GetByCodeHash(ctx context.Context, hash []byte) (domain.Invitation, error) {
	return scanInvitation(r.DB.Q(ctx).QueryRowContext(ctx, invitationSelect+` WHERE i.code_hash = ?`, hash))
}

// List returns the invitations, newest first; status nil: any.
func (r Invitations) List(ctx context.Context, status *domain.InvitationStatus) ([]domain.Invitation, error) {
	if status == nil {
		return r.query(ctx, `ORDER BY i.created_at DESC, i.id DESC`)
	}
	return r.query(ctx, `WHERE i.status = ? ORDER BY i.created_at DESC, i.id DESC`, string(*status))
}

// Close moves an open invitation to st; domain.ErrConflict unless it is open, domain.ErrNotFound when missing.
func (r Invitations) Close(ctx context.Context, id int64, st domain.InvitationStatus, at time.Time, acceptedUserID *int64) error {
	return r.DB.InTx(ctx, func(ctx context.Context) error {
		res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE invitations SET status = ?, closed_at = ?, accepted_user_id = ?
			WHERE id = ? AND status = 'open'`, string(st), fmtTime(at), nullInt(acceptedUserID), id)
		if err != nil {
			return mapErr(err)
		}
		if n, _ := res.RowsAffected(); n == 1 {
			return nil
		}
		var one int
		if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT 1 FROM invitations WHERE id = ?`, id).Scan(&one); err != nil {
			return mapErr(err)
		}
		return domain.ErrConflict
	})
}

// OpenNamingRole returns the open invitations that give the role, oldest first.
func (r Invitations) OpenNamingRole(ctx context.Context, roleID int64) ([]domain.Invitation, error) {
	return r.query(ctx, `WHERE i.status = 'open' AND EXISTS (SELECT 1 FROM invitation_roles ir
		WHERE ir.invitation_id = i.id AND ir.role_id = ?) ORDER BY i.id`, roleID)
}

// OpenExpired returns the open invitations whose lifetime ended at or before now, oldest first.
func (r Invitations) OpenExpired(ctx context.Context, now time.Time) ([]domain.Invitation, error) {
	return r.query(ctx, `WHERE i.status = 'open' AND i.expires_at <= ? ORDER BY i.id`, fmtTime(now))
}

// SetClaim records that the account opened the invitation, replacing the account's earlier claim.
func (r Invitations) SetClaim(ctx context.Context, typ, externalID string, invitationID int64, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO invitation_claims (channel_type, external_id, invitation_id, created_at)
		VALUES (?, ?, ?, ?) ON CONFLICT (channel_type, external_id)
		DO UPDATE SET invitation_id = excluded.invitation_id, created_at = excluded.created_at`,
		typ, externalID, invitationID, fmtTime(at))
	return mapErr(err)
}

// TakeClaim deletes the account's claim and returns its invitation; domain.ErrNotFound when there is none or it
// was made before since (it is deleted all the same).
func (r Invitations) TakeClaim(ctx context.Context, typ, externalID string, since time.Time) (int64, error) {
	var (
		id      int64
		created string
	)
	err := r.DB.Q(ctx).QueryRowContext(ctx, `DELETE FROM invitation_claims WHERE channel_type = ? AND external_id = ?
		RETURNING invitation_id, created_at`, typ, externalID).Scan(&id, &created)
	if err != nil {
		return 0, mapErr(err)
	}
	if created < fmtTime(since) {
		return 0, domain.ErrNotFound
	}
	return id, nil
}

// CleanClaims deletes the claims made before before.
func (r Invitations) CleanClaims(ctx context.Context, before time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM invitation_claims WHERE created_at < ?`, fmtTime(before))
	if err != nil {
		return 0, mapErr(err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}
