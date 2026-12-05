package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// LanguagePacks implements domain.LanguagePackRepo.
type LanguagePacks struct{ DB DB }

var _ domain.LanguagePackRepo = LanguagePacks{}

const packCols = `code, name, bot, web, updated_by, updated_at`

func scanPack(sc interface{ Scan(...any) error }) (domain.LanguagePack, error) {
	var p domain.LanguagePack
	var bot, web, at string
	var by sql.NullInt64
	if err := sc.Scan(&p.Code, &p.Name, &bot, &web, &by, &at); err != nil {
		return p, mapErr(err)
	}
	p.Bot, p.Web = map[string]string{}, map[string]string{}
	if err := json.Unmarshal([]byte(bot), &p.Bot); err != nil {
		return p, err
	}
	if err := json.Unmarshal([]byte(web), &p.Web); err != nil {
		return p, err
	}
	if by.Valid {
		p.UpdatedBy = &by.Int64
	}
	p.UpdatedAt = parseTime(at)
	return p, nil
}

// List returns every pack by code.
func (r LanguagePacks) List(ctx context.Context) ([]domain.LanguagePack, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT `+packCols+` FROM language_packs ORDER BY code`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.LanguagePack
	for rows.Next() {
		p, err := scanPack(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// Get returns one pack or domain.ErrNotFound.
func (r LanguagePacks) Get(ctx context.Context, code string) (domain.LanguagePack, error) {
	return scanPack(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+packCols+` FROM language_packs WHERE code = ?`, code))
}

// Save creates or replaces a pack.
func (r LanguagePacks) Save(ctx context.Context, p domain.LanguagePack) error {
	bot, err := json.Marshal(orEmptyMap(p.Bot))
	if err != nil {
		return err
	}
	web, err := json.Marshal(orEmptyMap(p.Web))
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO language_packs (`+packCols+`) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (code) DO UPDATE SET name = excluded.name, bot = excluded.bot, web = excluded.web,
		updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		p.Code, p.Name, string(bot), string(web), nullInt(p.UpdatedBy), fmtTime(p.UpdatedAt))
	return mapErr(err)
}

// Delete removes a pack.
func (r LanguagePacks) Delete(ctx context.Context, code string) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM language_packs WHERE code = ?`, code)
	return err
}

func orEmptyMap(m map[string]string) map[string]string {
	if m == nil {
		return map[string]string{}
	}
	return m
}
