package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/plate"
)

// Pets implements domain.PetRepo.
type Pets struct{ DB DB }

var _ domain.PetRepo = Pets{}

const petCols = `p.id, p.user_id, p.kind, p.about, p.photo_id, p.tag, p.qr_code, p.show_phone, p.household, p.created_at, p.updated_at`

func scanPet(s scanner, extra ...any) (domain.Pet, error) {
	var (
		p                domain.Pet
		photo            sql.NullInt64
		created, updated string
	)
	if err := s.Scan(append([]any{&p.ID, &p.UserID, &p.Kind, &p.About, &photo, &p.Tag, &p.QRCode, &p.ShowPhone, &p.Household, &created, &updated}, extra...)...); err != nil {
		return domain.Pet{}, mapErr(err)
	}
	p.PhotoID, p.CreatedAt, p.UpdatedAt = intPtr(photo), parseTime(created), parseTime(updated)
	return p, nil
}

// Create inserts a pet.
func (r Pets) Create(ctx context.Context, p *domain.Pet) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO pets (user_id, kind, about, photo_id, tag, show_phone, household, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, p.UserID, p.Kind, p.About, nullInt(p.PhotoID), p.Tag, p.ShowPhone, p.Household,
		fmtTime(p.CreatedAt), fmtTime(p.UpdatedAt))
	if err != nil {
		return mapErr(err)
	}
	p.ID, err = res.LastInsertId()
	return err
}

// Get returns a pet.
func (r Pets) Get(ctx context.Context, id int64) (domain.Pet, error) {
	return scanPet(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+petCols+` FROM pets p WHERE p.id = ?`, id))
}

// Update saves everything but the code.
func (r Pets) Update(ctx context.Context, p domain.Pet) error {
	return affectedOne(r.DB.Q(ctx).ExecContext(ctx, `UPDATE pets SET kind = ?, about = ?, photo_id = ?, tag = ?, show_phone = ?,
		household = ?, updated_at = ? WHERE id = ?`, p.Kind, p.About, nullInt(p.PhotoID), p.Tag, p.ShowPhone, p.Household, fmtTime(p.UpdatedAt), p.ID))
}

// Delete removes a pet.
func (r Pets) Delete(ctx context.Context, id int64) error {
	return affectedOne(r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM pets WHERE id = ?`, id))
}

func (r Pets) list(ctx context.Context, where string, args ...any) ([]domain.Pet, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+petCols+` FROM pets p WHERE `+where+` ORDER BY p.id`, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.Pet{}
	for rows.Next() {
		p, err := scanPet(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, mapErr(rows.Err())
}

// ByUser returns a person's pets, oldest first.
func (r Pets) ByUser(ctx context.Context, userID int64) ([]domain.Pet, error) {
	return r.list(ctx, `p.user_id = ?`, userID)
}

// Tagged returns every pet with another service's tag.
func (r Pets) Tagged(ctx context.Context) ([]domain.Pet, error) { return r.list(ctx, `p.tag <> ''`) }

// ByKind returns every pet of a kind.
func (r Pets) ByKind(ctx context.Context, kind string) ([]domain.Pet, error) {
	return r.list(ctx, `p.kind = ?`, kind)
}

// ByQRCode returns the pet a code of ours belongs to.
func (r Pets) ByQRCode(ctx context.Context, code string) (domain.Pet, error) {
	if code == "" {
		return domain.Pet{}, domain.ErrNotFound
	}
	return scanPet(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+petCols+` FROM pets p WHERE p.qr_code = ?`, code))
}

// SetQRCode gives a pet a code, or takes it away ("").
func (r Pets) SetQRCode(ctx context.Context, id int64, code string) error {
	return affectedOne(r.DB.Q(ctx).ExecContext(ctx, `UPDATE pets SET qr_code = ? WHERE id = ?`, code, id))
}

// ids reads one column of ids.
func (db DB) ids(ctx context.Context, q string, args ...any) ([]int64, error) {
	rows, err := db.Q(ctx).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	var out []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, mapErr(err)
		}
		out = append(out, id)
	}
	return out, mapErr(rows.Err())
}

// DeleteByUser deletes a person's pets, and their descriptions in the calls, and returns the photos they had.
func (r Pets) DeleteByUser(ctx context.Context, userID int64) ([]int64, error) {
	photos, err := r.DB.ids(ctx, `SELECT photo_id FROM pets WHERE user_id = ? AND photo_id IS NOT NULL`, userID)
	if err != nil {
		return nil, err
	}
	// The people they live with were called about the same pets: what those calls say of them goes too.
	if _, err := r.DB.Q(ctx).ExecContext(ctx, `UPDATE pet_call_targets SET about = ''
		WHERE user_id = ? OR pet_id IN (SELECT id FROM pets WHERE user_id = ?)`, userID, userID); err != nil {
		return nil, mapErr(err)
	}
	if _, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM pets WHERE user_id = ?`, userID); err != nil {
		return nil, mapErr(err)
	}
	return photos, nil
}

// ReplacePhoto puts one photo in the place of another.
func (r Pets) ReplacePhoto(ctx context.Context, old, photo int64) error {
	for _, q := range []string{`UPDATE pets SET photo_id = ? WHERE photo_id = ?`, `UPDATE pet_calls SET photo_id = ? WHERE photo_id = ?`} {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, q, photo, old); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// List returns a page of pets with their owners, newest first, and the number of matches. Each word of q matches the
// description, the tag or the owner's name and phone; with NoContacts only the name.
func (r Pets) List(ctx context.Context, f domain.PetQuery) ([]domain.PetRow, int, error) {
	where, args := []string{"1 = 1"}, []any{}
	text := `u.search_text`
	if f.NoContacts {
		text = `rtrim(u.search_text, '0123456789 ')`
	}
	for _, w := range strings.Fields(f.Q) {
		// SQLite's LIKE ignores case for Latin letters only, so the word is tried as typed and with a capital too.
		low := strings.ToLower(w)
		title := low
		if first := []rune(low); len(first) > 0 {
			title = strings.ToUpper(string(first[0])) + string(first[1:])
		}
		cond := text + ` LIKE ? ESCAPE '\' OR p.about LIKE ? ESCAPE '\' OR p.about LIKE ? ESCAPE '\' OR p.about LIKE ? ESCAPE '\'`
		args = append(args, "%"+likeEscape(low)+"%", "%"+likeEscape(low)+"%", "%"+likeEscape(title)+"%", "%"+likeEscape(w)+"%")
		if n := plate.Normalize(w); n != "" {
			cond += ` OR p.tag LIKE ? ESCAPE '\'`
			args = append(args, "%"+likeEscape(n)+"%")
		}
		where = append(where, "("+cond+")")
	}
	if f.UserID != 0 {
		where, args = append(where, `p.user_id = ?`), append(args, f.UserID)
	}
	from := ` FROM pets p JOIN users u ON u.id = p.user_id WHERE ` + strings.Join(where, " AND ")
	var total int
	if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, mapErr(err)
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+petCols+`, u.first_name, u.last_name`+from+` ORDER BY p.id DESC LIMIT ? OFFSET ?`,
		append(args, f.Limit, f.Offset)...)
	if err != nil {
		return nil, 0, mapErr(err)
	}
	defer func() { _ = rows.Close() }()
	out := []domain.PetRow{}
	for rows.Next() {
		var row domain.PetRow
		if row.Pet, err = scanPet(rows, &row.FirstName, &row.LastName); err != nil {
			return nil, 0, err
		}
		out = append(out, row)
	}
	return out, total, mapErr(rows.Err())
}

// Counts counts the register.
func (r Pets) Counts(ctx context.Context) (domain.PetCounts, error) {
	var c domain.PetCounts
	var dogs, cats, others int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*), count(DISTINCT user_id), coalesce(sum(kind = 'dog'), 0), coalesce(sum(kind = 'cat'), 0),
		coalesce(sum(kind = 'other'), 0), coalesce(sum(qr_code <> ''), 0), coalesce(sum(tag <> ''), 0) FROM pets`).
		Scan(&c.Pets, &c.Owners, &dogs, &cats, &others, &c.Codes, &c.Tags)
	c.Kinds = map[string]int{"dog": dogs, "cat": cats, "other": others}
	return c, mapErr(err)
}

// Block stops whoever has one of the hashes from calling about a pet.
func (r Pets) Block(ctx context.Context, petID int64, who [][]byte, at time.Time) error {
	for _, h := range who {
		if _, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT OR IGNORE INTO pet_blocks (pet_id, who, created_at) VALUES (?, ?, ?)`, petID, h, fmtTime(at)); err != nil {
			return mapErr(err)
		}
	}
	return nil
}

// Blocked says whether one of the hashes is blocked for a pet.
func (r Pets) Blocked(ctx context.Context, petID int64, who [][]byte) (bool, error) {
	for _, h := range who {
		var n int
		if err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM pet_blocks WHERE pet_id = ? AND who = ?`, petID, h).Scan(&n); err != nil {
			return false, mapErr(err)
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}
