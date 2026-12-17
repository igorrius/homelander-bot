package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Fields implements domain.FieldRepo.
type Fields struct{ DB DB }

var _ domain.FieldRepo = Fields{}

const fieldColumns = `id, code, entity, names, hint, type, options, rules, visibility, searchable, list_column, export, sort_order,
	archived, created_by, created_at, updated_at, sensitive`

func scanField(s scanner) (domain.FieldDef, error) {
	var (
		d                                    domain.FieldDef
		names, hint, options, rules          string
		searchable, listColumn, export, arch int
		sensitive                            int
		creator                              sql.NullInt64
		created, updated                     string
	)
	if err := s.Scan(&d.ID, &d.Code, &d.Entity, &names, &hint, &d.Type, &options, &rules, &d.Visibility, &searchable, &listColumn,
		&export, &d.SortOrder, &arch, &creator, &created, &updated, &sensitive); err != nil {
		return d, mapErr(err)
	}
	for _, x := range []struct {
		raw string
		to  any
	}{{names, &d.Names}, {hint, &d.Hint}, {options, &d.Options}, {rules, &d.Rules}} {
		if err := json.Unmarshal([]byte(x.raw), x.to); err != nil {
			return d, err
		}
	}
	d.Searchable, d.ListColumn, d.Export, d.Archived, d.Sensitive = searchable == 1, listColumn == 1, export == 1, arch == 1, sensitive == 1
	d.CreatedBy, d.CreatedAt, d.UpdatedAt = intPtr(creator), parseTime(created), parseTime(updated)
	return d, nil
}

func fieldJSON(d *domain.FieldDef) (names, hint, options, rules string, err error) {
	enc := func(v any, empty string) string {
		if err != nil {
			return ""
		}
		var b []byte
		b, err = json.Marshal(v)
		if string(b) == "null" {
			return empty
		}
		return string(b)
	}
	names, hint, options, rules = enc(d.Names, "{}"), enc(d.Hint, "{}"), enc(d.Options, "[]"), enc(d.Rules, "{}")
	return
}

// Defs returns the fields of an entity ("" = all), in display order.
func (r Fields) Defs(ctx context.Context, entity domain.FieldEntity, archived bool) ([]domain.FieldDef, error) {
	q, args := `SELECT `+fieldColumns+` FROM custom_fields WHERE 1 = 1`, []any{}
	if entity != "" {
		q += ` AND entity = ?`
		args = append(args, entity)
	}
	if !archived {
		q += ` AND archived = 0`
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q+` ORDER BY archived, sort_order, id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.FieldDef{}
	for rows.Next() {
		d, err := scanField(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// Def returns one field.
func (r Fields) Def(ctx context.Context, id int64) (domain.FieldDef, error) {
	return scanField(r.DB.Q(ctx).QueryRowContext(ctx, `SELECT `+fieldColumns+` FROM custom_fields WHERE id = ?`, id))
}

// CreateDef stores a new field and sets its id.
func (r Fields) CreateDef(ctx context.Context, d *domain.FieldDef) error {
	names, hint, options, rules, err := fieldJSON(d)
	if err != nil {
		return err
	}
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO custom_fields (code, entity, names, hint, type, options, rules, visibility,
		searchable, list_column, export, sort_order, archived, created_by, created_at, updated_at, sensitive)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, d.Code, d.Entity, names, hint, d.Type, options, rules, d.Visibility,
		boolInt(d.Searchable), boolInt(d.ListColumn), boolInt(d.Export), d.SortOrder, boolInt(d.Archived), nullInt(d.CreatedBy),
		fmtTime(d.CreatedAt), fmtTime(d.UpdatedAt), boolInt(d.Sensitive))
	if err != nil {
		return mapErr(err)
	}
	d.ID, err = res.LastInsertId()
	return err
}

// UpdateDef stores a field's settings (code and entity stay).
func (r Fields) UpdateDef(ctx context.Context, d *domain.FieldDef) error {
	names, hint, options, rules, err := fieldJSON(d)
	if err != nil {
		return err
	}
	return affected(r.DB.Q(ctx).ExecContext(ctx, `UPDATE custom_fields SET names = ?, hint = ?, type = ?, options = ?, rules = ?,
		visibility = ?, searchable = ?, list_column = ?, export = ?, sort_order = ?, archived = ?, updated_at = ?, sensitive = ? WHERE id = ?`,
		names, hint, d.Type, options, rules, d.Visibility, boolInt(d.Searchable), boolInt(d.ListColumn), boolInt(d.Export), d.SortOrder,
		boolInt(d.Archived), fmtTime(d.UpdatedAt), boolInt(d.Sensitive), d.ID))
}

// Values returns the values of the records with these ids (nil: every record) for these fields.
func (r Fields) Values(ctx context.Context, fieldIDs, entityIDs []int64) ([]domain.FieldValue, error) {
	out := []domain.FieldValue{}
	if len(fieldIDs) == 0 || entityIDs != nil && len(entityIDs) == 0 {
		return out, nil
	}
	q, args := `SELECT field_id, entity_id, value, search, updated_by, updated_at, sealed FROM custom_field_values
		WHERE field_id IN (`+placeholders(len(fieldIDs))+`)`, int64Args(fieldIDs)
	if entityIDs != nil {
		q += ` AND entity_id IN (` + placeholders(len(entityIDs)) + `)`
		args = append(args, int64Args(entityIDs)...)
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q+` ORDER BY entity_id, field_id`, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var (
			v  domain.FieldValue
			by sql.NullInt64
			at string
		)
		if err := rows.Scan(&v.FieldID, &v.EntityID, &v.Value, &v.Search, &by, &at, &v.Sealed); err != nil {
			return nil, err
		}
		v.UpdatedBy, v.UpdatedAt = intPtr(by), parseTime(at)
		out = append(out, v)
	}
	return out, rows.Err()
}

// SetValue stores a value, replacing the record's old one.
func (r Fields) SetValue(ctx context.Context, v domain.FieldValue) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO custom_field_values (field_id, entity_id, value, search, updated_by, updated_at, sealed)
		VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT (field_id, entity_id) DO UPDATE SET value = excluded.value, search = excluded.search,
		updated_by = excluded.updated_by, updated_at = excluded.updated_at, sealed = excluded.sealed`, v.FieldID, v.EntityID, v.Value,
		v.Search, nullInt(v.UpdatedBy), fmtTime(v.UpdatedAt), v.Sealed)
	return mapErr(err)
}

// DeleteValue removes a record's value.
func (r Fields) DeleteValue(ctx context.Context, fieldID, entityID int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM custom_field_values WHERE field_id = ? AND entity_id = ?`, fieldID, entityID)
	return err
}

// Find returns the records of a field whose value is exactly value.
func (r Fields) Find(ctx context.Context, fieldID int64, value string) ([]int64, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT entity_id FROM custom_field_values WHERE field_id = ? AND value = ? ORDER BY entity_id`,
		fieldID, value)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// holdsUnique keeps the values whose record holds them for the Unique rule: a rejected ownership record is a decision,
// kept as a fact, but its values claim nothing.
const holdsUnique = `NOT (cf.entity = 'ownership' AND EXISTS (SELECT 1 FROM ownerships o WHERE o.id = v.entity_id AND o.state = 'rejected'))`

// Holders returns the records that hold this canonical text of a field (see holdsUnique).
func (r Fields) Holders(ctx context.Context, fieldID int64, value string) ([]int64, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT v.entity_id FROM custom_field_values v JOIN custom_fields cf ON cf.id = v.field_id
		WHERE v.field_id = ? AND v.value = ? AND `+holdsUnique+` ORDER BY v.entity_id`, fieldID, value)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []int64{}
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// Duplicated says whether two records hold the same value of a field (see holdsUnique).
func (r Fields) Duplicated(ctx context.Context, fieldID int64) (bool, error) {
	var n int
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT count(*) FROM (SELECT 1 FROM custom_field_values v JOIN custom_fields cf
		ON cf.id = v.field_id WHERE v.field_id = ? AND `+holdsUnique+` GROUP BY v.value HAVING count(*) > 1)`, fieldID).Scan(&n)
	return n > 0, err
}

// Stats counts the values of every field.
func (r Fields) Stats(ctx context.Context) ([]domain.FieldStat, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT field_id, count(*) FROM custom_field_values GROUP BY field_id ORDER BY field_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []domain.FieldStat{}
	for rows.Next() {
		var s domain.FieldStat
		if err := rows.Scan(&s.FieldID, &s.Filled); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
