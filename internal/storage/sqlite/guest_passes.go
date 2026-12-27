package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// GuestPasses implements domain.GuestPassRepo.
type GuestPasses struct{ DB DB }

var _ domain.GuestPassRepo = GuestPasses{}

//nolint:gosec // G101: SQL, not a credential
const guestPassTypeSelect = `SELECT t.id, t.name, t.description, t.enabled, t.by_residents, t.max_active, t.max_hours,
	t.created_at, t.updated_at,
	(SELECT json_group_array(p.permission ORDER BY p.permission) FROM guest_pass_type_permissions p WHERE p.type_id = t.id),
	(SELECT json_group_array(x.role_id ORDER BY x.role_id) FROM guest_pass_type_roles x WHERE x.type_id = t.id),
	(SELECT json_group_array(x.status_id ORDER BY x.status_id) FROM guest_pass_type_statuses x WHERE x.type_id = t.id)
	FROM guest_pass_types t`

func scanGuestPassType(s scanner) (domain.GuestPassType, error) {
	var (
		t                      domain.GuestPassType
		created, updated       string
		perms, roles, statuses string
	)
	if err := s.Scan(&t.ID, &t.Name, &t.Description, &t.Enabled, &t.Issuers.Residents, &t.MaxActive, &t.MaxHours,
		&created, &updated, &perms, &roles, &statuses); err != nil {
		return domain.GuestPassType{}, mapErr(err)
	}
	t.CreatedAt, t.UpdatedAt = parseTime(created), parseTime(updated)
	if err := json.Unmarshal([]byte(perms), &t.Permissions); err != nil {
		return domain.GuestPassType{}, err
	}
	if err := json.Unmarshal([]byte(roles), &t.Issuers.RoleIDs); err != nil {
		return domain.GuestPassType{}, err
	}
	return t, json.Unmarshal([]byte(statuses), &t.Issuers.StatusIDs)
}

// Types returns every pass type by name.
func (r GuestPasses) Types(ctx context.Context) ([]domain.GuestPassType, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, guestPassTypeSelect+` ORDER BY t.name COLLATE NOCASE, t.id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.GuestPassType
	for rows.Next() {
		t, err := scanGuestPassType(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// Type returns the pass type with id, or domain.ErrNotFound.
func (r GuestPasses) Type(ctx context.Context, id int64) (domain.GuestPassType, error) {
	return scanGuestPassType(r.DB.Q(ctx).QueryRowContext(ctx, guestPassTypeSelect+` WHERE t.id = ?`, id))
}

// SaveType inserts the type (ID 0) or replaces everything it says.
func (r GuestPasses) SaveType(ctx context.Context, t *domain.GuestPassType) error {
	return r.DB.InTx(ctx, func(ctx context.Context) error {
		q := r.DB.Q(ctx)
		t.UpdatedAt = now()
		if t.ID == 0 {
			t.CreatedAt = t.UpdatedAt
			res, err := q.ExecContext(ctx, `INSERT INTO guest_pass_types (name, description, enabled, by_residents, max_active,
				max_hours, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, t.Name, t.Description, boolInt(t.Enabled),
				boolInt(t.Issuers.Residents), t.MaxActive, t.MaxHours, fmtTime(t.CreatedAt), fmtTime(t.UpdatedAt))
			if err != nil {
				return mapErr(err)
			}
			if t.ID, err = res.LastInsertId(); err != nil {
				return err
			}
		} else {
			res, err := q.ExecContext(ctx, `UPDATE guest_pass_types SET name = ?, description = ?, enabled = ?, by_residents = ?,
				max_active = ?, max_hours = ?, updated_at = ? WHERE id = ?`, t.Name, t.Description, boolInt(t.Enabled),
				boolInt(t.Issuers.Residents), t.MaxActive, t.MaxHours, fmtTime(t.UpdatedAt), t.ID)
			if err != nil {
				return mapErr(err)
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return domain.ErrNotFound
			}
			for _, table := range []string{"guest_pass_type_permissions", "guest_pass_type_roles", "guest_pass_type_statuses"} {
				if _, err := q.ExecContext(ctx, `DELETE FROM `+table+` WHERE type_id = ?`, t.ID); err != nil {
					return mapErr(err)
				}
			}
		}
		for _, p := range t.Permissions {
			if _, err := q.ExecContext(ctx, `INSERT INTO guest_pass_type_permissions (type_id, permission) VALUES (?, ?)`, t.ID, string(p)); err != nil {
				return mapErr(err)
			}
		}
		for _, id := range t.Issuers.RoleIDs {
			if _, err := q.ExecContext(ctx, `INSERT INTO guest_pass_type_roles (type_id, role_id) VALUES (?, ?)`, t.ID, id); err != nil {
				return mapErr(err)
			}
		}
		for _, id := range t.Issuers.StatusIDs {
			if _, err := q.ExecContext(ctx, `INSERT INTO guest_pass_type_statuses (type_id, status_id) VALUES (?, ?)`, t.ID, id); err != nil {
				return mapErr(err)
			}
		}
		return nil
	})
}

// DeleteType deletes the type; its passes stay as history, with the name they were issued under.
func (r GuestPasses) DeleteType(ctx context.Context, id int64) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM guest_pass_types WHERE id = ?`, id)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

//nolint:gosec // G101: SQL, not a credential
const guestPassSelect = `SELECT g.id, coalesce(g.type_id, 0), g.type_name, g.issued_by, g.note, g.phone, g.code_hash, g.status,
	g.created_at, g.starts_at, g.ends_at, g.accepted_user_id, g.accepted_at, g.begun, g.ended_at, g.end_reason FROM guest_passes g`

func scanGuestPass(s scanner) (domain.GuestPass, error) {
	var (
		g                     domain.GuestPass
		created, starts, ends string
		guest                 sql.NullInt64
		accepted, ended       sql.NullString
	)
	if err := s.Scan(&g.ID, &g.TypeID, &g.TypeName, &g.IssuedBy, &g.Note, &g.Phone, &g.CodeHash, &g.Status, &created, &starts,
		&ends, &guest, &accepted, &g.Begun, &ended, &g.EndReason); err != nil {
		return domain.GuestPass{}, mapErr(err)
	}
	g.CreatedAt, g.StartsAt, g.EndsAt = parseTime(created), parseTime(starts), parseTime(ends)
	g.GuestID, g.AcceptedAt, g.EndedAt = intPtr(guest), parseTimePtr(accepted), parseTimePtr(ended)
	return g, nil
}

func (r GuestPasses) query(ctx context.Context, where string, args ...any) ([]domain.GuestPass, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, guestPassSelect+` `+where, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.GuestPass
	for rows.Next() {
		g, err := scanGuestPass(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Create stores the pass and sets its ID.
func (r GuestPasses) Create(ctx context.Context, g *domain.GuestPass) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO guest_passes (type_id, type_name, issued_by, note, phone, code_hash,
		status, created_at, starts_at, ends_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, g.TypeID, g.TypeName, g.IssuedBy, g.Note,
		g.Phone, g.CodeHash, string(g.Status), fmtTime(g.CreatedAt), fmtTime(g.StartsAt), fmtTime(g.EndsAt))
	if err != nil {
		return mapErr(err)
	}
	g.ID, err = res.LastInsertId()
	return err
}

// Update writes what changes in a pass's life: its end, guest, status and the personal texts.
func (r GuestPasses) Update(ctx context.Context, g domain.GuestPass) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE guest_passes SET note = ?, phone = ?, status = ?, ends_at = ?,
		accepted_user_id = ?, accepted_at = ?, begun = ?, ended_at = ?, end_reason = ? WHERE id = ?`, g.Note, g.Phone,
		string(g.Status), fmtTime(g.EndsAt), nullInt(g.GuestID), fmtTimePtr(g.AcceptedAt), boolInt(g.Begun), fmtTimePtr(g.EndedAt),
		string(g.EndReason), g.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// Get returns the pass with id, or domain.ErrNotFound.
func (r GuestPasses) Get(ctx context.Context, id int64) (domain.GuestPass, error) {
	return scanGuestPass(r.DB.Q(ctx).QueryRowContext(ctx, guestPassSelect+` WHERE g.id = ?`, id))
}

// GetByCodeHash returns the pass whose code has hash, or domain.ErrNotFound.
func (r GuestPasses) GetByCodeHash(ctx context.Context, hash []byte) (domain.GuestPass, error) {
	return scanGuestPass(r.DB.Q(ctx).QueryRowContext(ctx, guestPassSelect+` WHERE g.code_hash = ?`, hash))
}

// Live returns the passes that have not ended (as stored), oldest first.
func (r GuestPasses) Live(ctx context.Context) ([]domain.GuestPass, error) {
	return r.query(ctx, `WHERE g.status <> 'ended' ORDER BY g.id`)
}

// OfIssuer returns the passes the person issued, newest first.
func (r GuestPasses) OfIssuer(ctx context.Context, userID int64) ([]domain.GuestPass, error) {
	return r.query(ctx, `WHERE g.issued_by = ? ORDER BY g.id DESC`, userID)
}

// AcceptedBy returns the accepted passes of the person that have not ended (as stored), oldest first.
func (r GuestPasses) AcceptedBy(ctx context.Context, userID int64) ([]domain.GuestPass, error) {
	return r.query(ctx, `WHERE g.accepted_user_id = ? AND g.status = 'accepted' ORDER BY g.id`, userID)
}

// List returns one page of passes, newest first, only the live ones with live, and how many there are.
func (r GuestPasses) List(ctx context.Context, live bool, limit, offset int) ([]domain.GuestPass, int, error) {
	where := `WHERE g.status = 'ended'`
	if live {
		where = `WHERE g.status <> 'ended'`
	}
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM guest_passes g `+where).Scan(&total); err != nil {
		return nil, 0, err
	}
	out, err := r.query(ctx, where+` ORDER BY g.id DESC LIMIT ? OFFSET ?`, limit, offset)
	return out, total, err
}

// ForgetEndedBefore clears the note and the typed phone of passes that ended before t.
func (r GuestPasses) ForgetEndedBefore(ctx context.Context, t time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE guest_passes SET note = '', phone = ''
		WHERE status = 'ended' AND ended_at < ? AND (note <> '' OR phone <> '')`, fmtTime(t))
	if err != nil {
		return 0, mapErr(err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// IsGuest reports whether the person is only a guest: they accepted a pass, and hold no role and live nowhere.
func (r GuestPasses) IsGuest(ctx context.Context, userID int64) (bool, error) {
	var yes bool
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM users u WHERE u.id = ? AND `+onlyGuest+`)`, userID).Scan(&yes)
	return yes, err
}

// SetClaim records that the account opened the pass link, replacing the account's earlier claim.
func (r GuestPasses) SetClaim(ctx context.Context, typ, externalID string, passID int64, at time.Time) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO guest_pass_claims (channel_type, external_id, pass_id, created_at)
		VALUES (?, ?, ?, ?) ON CONFLICT (channel_type, external_id)
		DO UPDATE SET pass_id = excluded.pass_id, created_at = excluded.created_at`, typ, externalID, passID, fmtTime(at))
	return mapErr(err)
}

// TakeClaim deletes the account's claim and returns its pass; domain.ErrNotFound when there is none or it was made
// before since (it is deleted all the same).
func (r GuestPasses) TakeClaim(ctx context.Context, typ, externalID string, since time.Time) (int64, error) {
	var (
		id      int64
		created string
	)
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `DELETE FROM guest_pass_claims WHERE channel_type = ? AND external_id = ?
		RETURNING pass_id, created_at`, typ, externalID).Scan(&id, &created); err != nil {
		return 0, mapErr(err)
	}
	if created < fmtTime(since) {
		return 0, domain.ErrNotFound
	}
	return id, nil
}

// CleanClaims deletes the claims made before before.
func (r GuestPasses) CleanClaims(ctx context.Context, before time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM guest_pass_claims WHERE created_at < ?`, fmtTime(before))
	if err != nil {
		return 0, mapErr(err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}
