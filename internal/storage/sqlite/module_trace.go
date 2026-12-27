package sqlite

import (
	"context"
	"encoding/json"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TraceSave writes a step, replacing what an earlier attempt of it wrote.
func (r InstalledModules) TraceSave(ctx context.Context, s domain.ModuleTraceStep) error {
	did := []byte("[]")
	if len(s.Did) > 0 {
		var err error
		if did, err = json.Marshal(s.Did); err != nil {
			return err
		}
	}
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO module_trace (trace, step, parent, module, kind, at, duration_ms, attempts, state, error, did)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (step) DO UPDATE SET duration_ms = excluded.duration_ms, attempts = excluded.attempts, state = excluded.state,
		error = excluded.error, did = excluded.did`,
		s.Trace, s.Step, s.Parent, s.Module, s.Kind, fmtTime(s.At), s.DurationMS, s.Attempts, s.State, s.Error, string(did))
	return mapErr(err)
}

// TraceHeads returns the first steps of the chains f picks, newest first.
func (r InstalledModules) TraceHeads(ctx context.Context, f domain.ModuleTraceFilter) ([]domain.ModuleTraceStep, error) {
	q := `SELECT h.id, h.trace FROM module_trace h
		WHERE NOT EXISTS (SELECT 1 FROM module_trace e WHERE e.trace = h.trace AND e.id < h.id)`
	var args []any
	if f.Before > 0 {
		q, args = q+` AND h.id < ?`, append(args, f.Before)
	}
	if f.Trace != "" {
		q, args = q+` AND h.trace = ?`, append(args, f.Trace)
	}
	if f.Module != "" {
		q, args = q+` AND EXISTS (SELECT 1 FROM module_trace m WHERE m.trace = h.trace AND m.module = ?)`, append(args, f.Module)
	}
	if f.Failed {
		q += ` AND EXISTS (SELECT 1 FROM module_trace x WHERE x.trace = h.trace AND x.state = 'failed')`
	}
	rows, err := r.DB.Q(ctx).QueryContext(ctx, q+` ORDER BY h.id DESC LIMIT ?`, append(args, f.Limit)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ModuleTraceStep
	for rows.Next() {
		var s domain.ModuleTraceStep
		if err := rows.Scan(&s.ID, &s.Trace); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// TraceSteps returns a chain's steps, first first.
func (r InstalledModules) TraceSteps(ctx context.Context, trace string, limit int) ([]domain.ModuleTraceStep, error) {
	rows, err := r.DB.Q(ctx).QueryContext(ctx, `SELECT id, trace, step, parent, module, kind, at, duration_ms, attempts, state, error, did
		FROM module_trace WHERE trace = ? ORDER BY id LIMIT ?`, trace, limit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []domain.ModuleTraceStep
	for rows.Next() {
		var (
			s       domain.ModuleTraceStep
			at, did string
		)
		if err := rows.Scan(&s.ID, &s.Trace, &s.Step, &s.Parent, &s.Module, &s.Kind, &at, &s.DurationMS, &s.Attempts, &s.State, &s.Error, &did); err != nil {
			return nil, err
		}
		s.At = parseTime(at)
		if err := json.Unmarshal([]byte(did), &s.Did); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// PruneTrace keeps each module's newest keep steps and drops steps older than t.
func (r InstalledModules) PruneTrace(ctx context.Context, keep int, before time.Time) (int, error) {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM module_trace WHERE at < ? OR id IN (
		SELECT id FROM (SELECT id, row_number() OVER (PARTITION BY module ORDER BY id DESC) AS n FROM module_trace) WHERE n > ?)`,
		fmtTime(before), keep)
	if err != nil {
		return 0, err
	}
	n, err := res.RowsAffected()
	return int(n), err
}
