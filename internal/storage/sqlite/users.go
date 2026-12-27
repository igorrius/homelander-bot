package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"
	"unicode"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Users implements domain.UserRepo.
type Users struct{ DB DB }

var _ domain.UserRepo = Users{}

const userColumns = `id, phone, first_name, last_name, locale, is_mcp, status, source,
	approved_by, approved_at, activated_at, created_at, updated_at, erase_requested_at, erased_at, moved_out_at, rejected_at, application_note,
	merged_into, merged_at, access_ended_at`

// userSelect is the select list of a user, the users row aliased u: its columns, then its roles and residency
// (userAccess).
var userSelect = prefixed("u.", userColumns) + ",\n\t" + userAccess

func searchText(u *domain.User) string {
	digits := strings.Map(func(r rune) rune {
		if unicode.IsDigit(r) {
			return r
		}
		return -1
	}, u.Phone)
	return strings.ToLower(u.FirstName + " " + u.LastName + " " + digits)
}

// Create inserts u with its roles (each found by ID, or by Key when ID is 0; an unknown one is
// domain.ErrNotFound), sets its ID and timestamps, and loads its roles, permissions and residency back.
func (r Users) Create(ctx context.Context, u *domain.User) error {
	return r.DB.InTx(ctx, func(ctx context.Context) error {
		t := now()
		res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO users (phone, first_name, last_name, locale,
			is_mcp, status, source, approved_by, approved_at, activated_at, created_at, updated_at, search_text,
			erase_requested_at, erased_at, moved_out_at, rejected_at, application_note, merged_into, merged_at, access_ended_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			u.Phone, u.FirstName, u.LastName, u.Locale, boolInt(u.IsMCP), u.Status, u.Source,
			nullInt(u.ApprovedBy), fmtTimePtr(u.ApprovedAt), fmtTimePtr(u.ActivatedAt), fmtTime(t), fmtTime(t), searchText(u),
			fmtTimePtr(u.EraseRequestedAt), fmtTimePtr(u.ErasedAt), fmtTimePtr(u.MovedOutAt),
			fmtTimePtr(u.RejectedAt), u.ApplicationNote, nullInt(u.MergedInto), fmtTimePtr(u.MergedAt),
			fmtTimePtr(u.AccessEndedAt))
		if err != nil {
			return mapErr(err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		if err := Roles(r).assignRefs(ctx, id, u.Roles); err != nil {
			return err
		}
		created := *u
		created.ID, created.CreatedAt, created.UpdatedAt = id, t, t
		if err := loadAccess(ctx, r.DB.Q(ctx), &created); err != nil {
			return err
		}
		*u = created
		return nil
	})
}

// Update writes every mutable field of u. Roles and residencies are not fields: it never changes them.
func (r Users) Update(ctx context.Context, u *domain.User) error {
	u.UpdatedAt = now()
	res, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE users SET phone = ?, first_name = ?, last_name = ?, locale = ?,
		is_mcp = ?, status = ?, source = ?, approved_by = ?, approved_at = ?, activated_at = ?,
		updated_at = ?, search_text = ?, erase_requested_at = ?, erased_at = ?, moved_out_at = ?,
		rejected_at = ?, application_note = ?, merged_into = ?, merged_at = ?, access_ended_at = ? WHERE id = ?`,
		u.Phone, u.FirstName, u.LastName, u.Locale, boolInt(u.IsMCP), u.Status, u.Source,
		nullInt(u.ApprovedBy), fmtTimePtr(u.ApprovedAt), fmtTimePtr(u.ActivatedAt), fmtTime(u.UpdatedAt), searchText(u),
		fmtTimePtr(u.EraseRequestedAt), fmtTimePtr(u.ErasedAt), fmtTimePtr(u.MovedOutAt),
		fmtTimePtr(u.RejectedAt), u.ApplicationNote, nullInt(u.MergedInto), fmtTimePtr(u.MergedAt),
		fmtTimePtr(u.AccessEndedAt), u.ID)
	if err != nil {
		return mapErr(err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

type scanner interface{ Scan(dest ...any) error }

// userRow scans userSelect into a domain.User.
type userRow struct {
	u                     *domain.User
	mcp                   int
	access                accessRow
	approvedBy            sql.NullInt64
	approvedAt, activated sql.NullString
	createdAt, updatedAt  string
	eraseAsked, erased    sql.NullString
	movedOut, rejected    sql.NullString
	mergedInto            sql.NullInt64
	mergedAt, accessEnded sql.NullString
}

func (r *userRow) dest() []any {
	u := r.u
	return append([]any{&u.ID, &u.Phone, &u.FirstName, &u.LastName, &u.Locale, &r.mcp, &u.Status, &u.Source,
		&r.approvedBy, &r.approvedAt, &r.activated, &r.createdAt, &r.updatedAt, &r.eraseAsked, &r.erased, &r.movedOut,
		&r.rejected, &u.ApplicationNote, &r.mergedInto, &r.mergedAt, &r.accessEnded}, r.access.dest()...)
}

func (r *userRow) finish() error {
	u := r.u
	u.IsMCP = r.mcp == 1
	u.ApprovedBy = intPtr(r.approvedBy)
	u.ApprovedAt, u.ActivatedAt = parseTimePtr(r.approvedAt), parseTimePtr(r.activated)
	u.CreatedAt, u.UpdatedAt = parseTime(r.createdAt), parseTime(r.updatedAt)
	u.EraseRequestedAt, u.ErasedAt = parseTimePtr(r.eraseAsked), parseTimePtr(r.erased)
	u.MovedOutAt, u.RejectedAt = parseTimePtr(r.movedOut), parseTimePtr(r.rejected)
	u.MergedInto, u.MergedAt = intPtr(r.mergedInto), parseTimePtr(r.mergedAt)
	u.AccessEndedAt = parseTimePtr(r.accessEnded)
	return r.access.fill(u)
}

func scanUser(s scanner) (domain.User, error) {
	var u domain.User
	row := &userRow{u: &u}
	if err := s.Scan(row.dest()...); err != nil {
		return domain.User{}, mapErr(err)
	}
	if err := row.finish(); err != nil {
		return domain.User{}, err
	}
	return u, nil
}

// prefixed qualifies a comma-separated column list with a table alias.
func prefixed(alias, columns string) string {
	parts := strings.Split(columns, ",")
	for i, p := range parts {
		parts[i] = alias + strings.TrimSpace(p)
	}
	return strings.Join(parts, ", ")
}

// Get returns the user with id, or domain.ErrNotFound.
func (r Users) Get(ctx context.Context, id int64) (domain.User, error) {
	return scanUser(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+userSelect+` FROM users u WHERE u.id = ?`, id))
}

// GetByPhone returns the user with an E.164 phone, or domain.ErrNotFound.
func (r Users) GetByPhone(ctx context.Context, phone string) (domain.User, error) {
	return scanUser(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+userSelect+` FROM users u WHERE u.phone = ?`, phone))
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// List returns one page of users matching f and the total number of matches.
func (r Users) List(ctx context.Context, f domain.UserFilter) ([]domain.User, int, error) {
	where := []string{"1 = 1"}
	var args []any
	// search_text is the name and the phone's digits (searchText); without contacts only the name part counts, and a
	// custom phone field is not searched.
	text, fieldUsers := `search_text`, ownerFieldUsers
	if f.NoContacts {
		text, fieldUsers = `rtrim(search_text, '0123456789 ')`, ownerFieldUsers+` AND f.type <> 'phone'`
	}
	for _, raw := range strings.Fields(f.Query) {
		tok := strings.ToLower(raw)
		// A word also matches the whole number of a premise the user lives in
		// ("512", "Н-3"); with a house chosen, a premise of that house.
		inHouse := ""
		args = append(args, "%"+likeEscape(tok)+"%", raw, strings.ToUpper(raw), tok)
		if f.HouseID != nil {
			inHouse = ` AND p.house_id = ?`
			args = append(args, *f.HouseID)
		}
		// ...and a searchable custom field of an ownership record of theirs (#382).
		args = append(args, "%"+likeEscape(normSearch(raw))+"%")
		// ...and, for a viewer with people.notes, the staff note about them.
		notes := ""
		if f.Notes {
			notes = ` OR id IN (SELECT n.user_id FROM person_notes n WHERE n.search LIKE ? ESCAPE '\')`
			args = append(args, "%"+likeEscape(normSearch(raw))+"%")
		}
		where = append(where, `(`+text+` LIKE ? ESCAPE '\' OR id IN (SELECT r.user_id FROM residencies r
			JOIN premises p ON p.id = r.premise_id WHERE p.number IN (?, ?, ?)`+inHouse+`) OR id IN (`+fieldUsers+`)`+notes+`)`)
	}
	if f.HouseID != nil {
		where = append(where, `id IN (SELECT r.user_id FROM residencies r JOIN premises p ON p.id = r.premise_id WHERE p.house_id = ?)`)
		args = append(args, *f.HouseID)
	}
	if f.Status != nil {
		where = append(where, `status = ?`)
		args = append(args, *f.Status)
	}
	switch f.RoleKey {
	case "":
	case domain.RoleKeyResident: // held by every resident, never stored
		where = append(where, isResident)
	default:
		where = append(where, holdsRole)
		args = append(args, f.RoleKey)
	}
	if f.HasRole {
		where = append(where, holdsAnyRole)
	}
	if f.Resident != nil {
		where = append(where, negated(`(`+isResident+`)`, *f.Resident))
	}
	if f.Permission != "" {
		granting := domain.PermissionsGranting(f.Permission)
		where = append(where, `EXISTS (SELECT 1 FROM active_user_roles ur JOIN role_permissions rp ON rp.role_id = ur.role_id
			WHERE ur.user_id = u.id AND rp.permission IN (?`+strings.Repeat(", ?", len(granting)-1)+`))`)
		for _, p := range granting {
			args = append(args, p)
		}
	}
	if f.EraseRequested {
		where = append(where, `erase_requested_at IS NOT NULL AND erased_at IS NULL`)
	}
	if f.AccessEndedBefore != nil {
		where = append(where, `access_ended_at <= ? AND status IN ('active', 'awaiting_activation') AND NOT `+holdsAnyRole+` AND NOT `+livesSomewhere+` AND NOT `+holdsPass)
		args = append(args, fmtTime(*f.AccessEndedBefore))
	}
	if f.Guests != nil {
		where = append(where, negated(`(`+onlyGuest+`)`, *f.Guests))
	}
	if f.Erased != nil {
		where = append(where, negated(`(erased_at IS NOT NULL OR merged_into IS NOT NULL)`, *f.Erased))
	}
	cond := strings.Join(where, " AND ")
	q := r.DB.Q(ctx)
	var total int
	if err := q.QueryRowContext(ctx, `SELECT count(*) FROM users u WHERE `+cond, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	limit := f.Limit
	if limit <= 0 {
		limit = -1
	}
	order := `last_name, first_name, id`
	if f.NewestFirst {
		order = `created_at DESC, id DESC`
	}
	rows, err := q.QueryContext(ctx, `SELECT `+userSelect+` FROM users u WHERE `+cond+
		` ORDER BY `+order+` LIMIT ? OFFSET ?`, append(args, limit, f.Offset)...)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, u)
	}
	return out, total, rows.Err()
}

// CountActiveAdmins counts the active holders of Administrator.
func (r Users) CountActiveAdmins(ctx context.Context) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM users u WHERE u.status = 'active' AND `+holdsRole,
		domain.RoleKeyAdmin).Scan(&n)
	return n, err
}

// ClearAccessEnded takes the mark of ended access off everyone who has a role, lives somewhere or has a guest pass again.
func (r Users) ClearAccessEnded(ctx context.Context) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE users AS u SET access_ended_at = NULL
		WHERE u.access_ended_at IS NOT NULL AND (`+holdsAnyRole+` OR `+livesSomewhere+` OR `+holdsPass+`)`)
	return err
}

// Conditions on the users row aliased u.
const (
	// holdsRole: the user holds the role whose key is the one argument.
	holdsRole = `EXISTS (SELECT 1 FROM active_user_roles ur JOIN roles ro ON ro.id = ur.role_id WHERE ur.user_id = u.id AND ro.key = ?)`
	// holdsAnyRole: the user holds a role.
	holdsAnyRole = `EXISTS (SELECT 1 FROM active_user_roles ur WHERE ur.user_id = u.id)`
	// livesSomewhere: the user has a residency.
	livesSomewhere = `EXISTS (SELECT 1 FROM residencies rs WHERE rs.user_id = u.id)`
	// isResident: the user is a resident, active with a residency (and so holds the Residents role).
	isResident = `u.status = 'active' AND ` + livesSomewhere
	// holdsPass: the user accepted a guest pass that has not ended (as stored: the sweep ends it within a minute).
	holdsPass = `EXISTS (SELECT 1 FROM guest_passes gp WHERE gp.accepted_user_id = u.id AND gp.status = 'accepted')`
	// onlyGuest: the user came with a guest pass, now or before, and is nothing else here.
	onlyGuest = `EXISTS (SELECT 1 FROM guest_passes gp WHERE gp.accepted_user_id = u.id)
		AND NOT ` + holdsAnyRole + ` AND NOT ` + livesSomewhere
)

// negated returns cond, or NOT cond when yes is false.
func negated(cond string, yes bool) string {
	if yes {
		return cond
	}
	return `NOT ` + cond
}

// CountByStatus counts the users in status s whose account was not erased or merged away and who are not only guests:
// the admin list hides those by default.
func (r Users) CountByStatus(ctx context.Context, s domain.UserStatus) (int, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM users u WHERE status = ? AND erased_at IS NULL AND merged_into IS NULL
		AND NOT (`+onlyGuest+`)`, s).Scan(&n)
	return n, err
}

// Channels implements domain.ChannelRepo.
type Channels struct{ DB DB }

var _ domain.ChannelRepo = Channels{}

// Create links a channel; a taken (type, external id) or a second channel of
// the same type for the user is domain.ErrConflict.
func (r Channels) Create(ctx context.Context, c *domain.Channel) error {
	if c.LinkedAt.IsZero() {
		c.LinkedAt = now()
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO channels (user_id, type, external_id, chat_id, username, linked_at)
		VALUES (?, ?, ?, ?, ?, ?)`, c.UserID, c.Type, c.ExternalID, c.ChatID, c.Username, fmtTime(c.LinkedAt))
	if err != nil {
		return mapErr(err)
	}
	c.ID, err = res.LastInsertId()
	return err
}

func scanChannel(s scanner) (domain.Channel, error) {
	var c domain.Channel
	var linked string
	if err := s.Scan(&c.ID, &c.UserID, &c.Type, &c.ExternalID, &c.ChatID, &c.Username, &linked); err != nil {
		return domain.Channel{}, mapErr(err)
	}
	c.LinkedAt = parseTime(linked)
	return c, nil
}

const channelColumns = `id, user_id, type, external_id, chat_id, username, linked_at`

// ListByUser returns the user's channels.
func (r Channels) ListByUser(ctx context.Context, userID int64) ([]domain.Channel, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+channelColumns+` FROM channels WHERE user_id = ? ORDER BY id`, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Channel
	for rows.Next() {
		c, err := scanChannel(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// GetByExternal finds a channel by messenger type and external id.
func (r Channels) GetByExternal(ctx context.Context, typ, externalID string) (domain.Channel, error) {
	return scanChannel(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+channelColumns+` FROM channels WHERE type = ? AND external_id = ?`, typ, externalID))
}

// DeleteOfErasedBefore removes the messenger accounts of the people erased before t (#394): they were kept for a
// while so modules could still take the person out of groups. It returns how many went.
func (r Channels) DeleteOfErasedBefore(ctx context.Context, t time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM channels WHERE user_id IN
		(SELECT id FROM users WHERE erased_at IS NOT NULL AND erased_at < ?)`, fmtTime(t))
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// Delete removes a channel.
func (r Channels) Delete(ctx context.Context, id int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM channels WHERE id = ?`, id)
	return err
}

// ownerFieldUsers selects the users linked to an owner whose ownership record has a searchable custom field value
// LIKE the one argument.
const ownerFieldUsers = `SELECT po.user_id FROM custom_field_values v
	JOIN custom_fields f ON f.id = v.field_id AND f.entity = 'ownership' AND f.searchable = 1 AND f.archived = 0
	JOIN ownerships o ON o.id = v.entity_id JOIN property_owners po ON po.id = o.owner_id
	WHERE po.user_id IS NOT NULL AND v.search LIKE ? ESCAPE '\'`

// normSearch is a search word as custom field values are kept for search: lower-cased, apostrophes folded.
func normSearch(s string) string { return domain.NormSearch(s) }
