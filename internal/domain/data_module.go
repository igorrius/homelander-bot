package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
)

// moduleHopsKey carries, in a module run's context, how many module runs led
// to the writes made in it.
type moduleHopsKey struct{}

func withModuleHops(ctx context.Context, n int) context.Context {
	return context.WithValue(ctx, moduleHopsKey{}, n)
}

func moduleHops(ctx context.Context) int {
	n, _ := ctx.Value(moduleHopsKey{}).(int)
	return n
}

// SetOwnedValue writes a module's value item, creating it when missing with
// type t, visible to admins only until an admin widens it. The value is
// checked like an admin's. Writing the same value again changes nothing and
// publishes nothing.
func (s *DataService) SetOwnedValue(ctx context.Context, owner, key string, t DataType, description *string, raw json.RawMessage, a Actor) (DataItem, error) {
	var it DataItem
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		it, err = s.R.Data.GetByKey(ctx, key)
		switch {
		case errors.Is(err, ErrNotFound):
			now := s.Now()
			it = DataItem{Key: key, Kind: DataValue, ValueType: t, Value: raw, Visibility: VisAdmins, Owner: owner,
				CreatedAt: now, UpdatedAt: now}
			if description != nil {
				it.Description = strings.TrimSpace(*description)
			}
			if err := s.check(ctx, &it); err != nil {
				return err
			}
			if err := s.R.Data.Create(ctx, &it); err != nil {
				return err
			}
			if err := s.R.Data.SetAssetRefs(ctx, it.ID, imageRefs(it, nil)); err != nil {
				return err
			}
			s.changed(ctx, it, DataCreated)
			return s.audit(ctx, a, ActDataCreated, key, map[string]any{"kind": string(DataValue), "visibility": string(VisAdmins), "owner": owner})
		case err != nil:
			return err
		case it.Owner != owner || it.Kind != DataValue:
			return ErrOwned
		case t != "" && t != it.ValueType:
			return &ValidationError{Fields: map[string]string{"valueType": "invalid"}}
		}
		norm, reason := s.checkValue(ctx, it.ValueType, raw)
		if reason != "" {
			return &ValidationError{Fields: map[string]string{"value": reason}}
		}
		desc := it.Description
		if description != nil {
			desc = strings.TrimSpace(*description)
		}
		if bytes.Equal(norm, it.Value) && desc == it.Description {
			return nil
		}
		if err := s.check(ctx, &DataItem{Kind: DataValue, ValueType: it.ValueType, Value: norm, Description: desc}); err != nil {
			return err
		}
		it.Value, it.Description, it.UpdatedBy, it.UpdatedAt = norm, desc, nil, s.Now()
		if err := s.R.Data.Update(ctx, &it); err != nil {
			return err
		}
		if err := s.R.Data.SetAssetRefs(ctx, it.ID, imageRefs(it, nil)); err != nil {
			return err
		}
		s.changed(ctx, it, DataUpdated)
		return nil
	})
	return it, err
}

// UpsertOwnedRows changes rows of a module's table: a patch with an ID
// merges its cells into that row, one without adds a row. A missing table is
// created with cols (required then), visible to admins only; given cols on
// an existing table replace its columns. It returns the IDs of the patched
// rows in order.
func (s *DataService) UpsertOwnedRows(ctx context.Context, owner, key string, cols []DataColumn, description *string, patches []RowPatch, a Actor) ([]int64, error) {
	var ids []int64
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		it, err := s.R.Data.GetByKey(ctx, key)
		switch {
		case errors.Is(err, ErrNotFound):
			if cols == nil {
				return &ValidationError{Fields: map[string]string{"columns": "required"}}
			}
			now := s.Now()
			it = DataItem{Key: key, Kind: DataTable, Columns: cols, Visibility: VisAdmins, Owner: owner, CreatedAt: now, UpdatedAt: now}
			if description != nil {
				it.Description = strings.TrimSpace(*description)
			}
			if err := s.check(ctx, &it); err != nil {
				return err
			}
			if err := s.R.Data.Create(ctx, &it); err != nil {
				return err
			}
			s.changed(ctx, it, DataCreated)
			if err := s.audit(ctx, a, ActDataCreated, key, map[string]any{"kind": string(DataTable), "visibility": string(VisAdmins), "owner": owner}); err != nil {
				return err
			}
		case err != nil:
			return err
		case it.Owner != owner || it.Kind != DataTable:
			return ErrOwned
		default:
			if cols != nil && !slices.Equal(cols, it.Columns) {
				if !validColumns(cols) {
					return &ValidationError{Fields: map[string]string{"columns": "invalid"}}
				}
				old := it.Columns
				it.Columns = cols
				if err := s.applyColumns(ctx, it, old); err != nil {
					return err
				}
			}
			if description != nil {
				it.Description = strings.TrimSpace(*description)
			}
		}
		if len(patches) == 0 {
			it.UpdatedAt = s.Now()
			return s.R.Data.Update(ctx, &it)
		}
		current, err := s.R.Data.Rows(ctx, it.ID)
		if err != nil {
			return err
		}
		byID := make(map[int64]DataRow, len(current))
		next := 0
		for _, r := range current {
			byID[r.ID] = r
			next = max(next, r.Position+1)
		}
		rows := make([]DataRow, 0, len(patches))
		for _, p := range patches {
			row := DataRow{Cells: map[string]json.RawMessage{}}
			if p.ID != nil {
				old, ok := byID[*p.ID]
				if !ok {
					return &ValidationError{Fields: map[string]string{"rows": "unknown_id"}, Details: map[string]string{"id": strconv.FormatInt(*p.ID, 10)}}
				}
				row.ID, row.Position = old.ID, old.Position
				for k, c := range old.Cells {
					row.Cells[k] = c
				}
			} else {
				row.Position = next
				next++
			}
			for k, c := range p.Cells {
				row.Cells[k] = c
			}
			rows = append(rows, row)
		}
		if err := s.checkRows(ctx, it, rows); err != nil {
			return err
		}
		if err := s.R.Data.PutRows(ctx, it.ID, rows); err != nil {
			return err
		}
		for _, r := range rows {
			ids = append(ids, r.ID)
		}
		it.UpdatedBy, it.UpdatedAt = nil, s.Now()
		if err := s.R.Data.Update(ctx, &it); err != nil {
			return err
		}
		if err := s.refreshRefs(ctx, it); err != nil {
			return err
		}
		s.changed(ctx, it, DataRowsChanged)
		return nil
	})
	return ids, err
}

// DeleteOwnedRows removes rows of a module's table.
func (s *DataService) DeleteOwnedRows(ctx context.Context, owner, key string, ids []int64) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		it, err := s.R.Data.GetByKey(ctx, key)
		if err != nil {
			return err
		}
		if it.Owner != owner || it.Kind != DataTable {
			return ErrOwned
		}
		if err := s.R.Data.DeleteRows(ctx, it.ID, ids); err != nil {
			return err
		}
		it.UpdatedBy, it.UpdatedAt = nil, s.Now()
		if err := s.R.Data.Update(ctx, &it); err != nil {
			return err
		}
		if err := s.refreshRefs(ctx, it); err != nil {
			return err
		}
		s.changed(ctx, it, DataRowsChanged)
		return nil
	})
}

// DeleteOwned deletes every item of an owner with its rows and returns their
// keys.
func (s *DataService) DeleteOwned(ctx context.Context, owner string, a Actor) ([]string, error) {
	var keys []string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		items, err := s.R.Data.List(ctx)
		if err != nil {
			return err
		}
		for _, it := range items {
			if it.Owner != owner {
				continue
			}
			if err := s.R.Data.Delete(ctx, it.ID); err != nil {
				return err
			}
			s.changed(ctx, it, DataDeleted)
			if err := s.audit(ctx, a, ActDataDeleted, it.Key, map[string]any{"kind": string(it.Kind), "owner": owner}); err != nil {
				return err
			}
			keys = append(keys, it.Key)
		}
		return nil
	})
	return keys, err
}

// ReleaseOwned makes every item of an owner an admin's own: it keeps its
// value, rows and visibility, and admins may change or delete it. It
// returns their keys.
func (s *DataService) ReleaseOwned(ctx context.Context, owner string, a Actor) ([]string, error) {
	var keys []string
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		items, err := s.R.Data.List(ctx)
		if err != nil {
			return err
		}
		for _, it := range items {
			if it.Owner != owner {
				continue
			}
			if err := s.R.Data.SetOwner(ctx, it.ID, ""); err != nil {
				return err
			}
			it.Owner = ""
			s.changed(ctx, it, DataUpdated)
			keys = append(keys, it.Key)
		}
		return nil
	})
	return keys, err
}

// Owned returns the keys of an owner's items.
func (s *DataService) Owned(ctx context.Context, owner string) ([]string, error) {
	items, err := s.R.Data.List(ctx)
	var keys []string
	for _, it := range items {
		if it.Owner == owner {
			keys = append(keys, it.Key)
		}
	}
	return keys, err
}

// EnsureOwnedValue creates an owned value item when it is missing, empty
// ("{}" for json, otherwise null) and with the given visibility; an existing
// one is left as it is (its visibility is the admins' choice).
func (s *DataService) EnsureOwnedValue(ctx context.Context, owner, key string, t DataType, description string, vis Visibility) error {
	return s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		it, err := s.R.Data.GetByKey(ctx, key)
		switch {
		case err == nil:
			if it.Owner != owner || it.Kind != DataValue {
				return ErrOwned
			}
			return nil
		case !errors.Is(err, ErrNotFound):
			return err
		}
		now := s.Now()
		value := json.RawMessage("null")
		if t == DataJSON {
			value = json.RawMessage("{}")
		}
		it = DataItem{Key: key, Kind: DataValue, ValueType: t, Value: value, Description: description, Visibility: vis, Owner: owner,
			CreatedAt: now, UpdatedAt: now}
		if err := s.R.Data.Create(ctx, &it); err != nil {
			return err
		}
		s.changed(ctx, it, DataCreated)
		return s.audit(ctx, systemActor, ActDataCreated, key, map[string]any{"kind": string(DataValue),
			"visibility": string(vis), "owner": owner})
	})
}
