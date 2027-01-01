package sqlite

import (
	"context"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// MergeRecords moves what belongs to the person from the duplicate account onto the primary one (#497), in the
// caller's transaction. Only what the person has or is moves: where they live, their roles and labels, their owner
// cards and powers of attorney, cars, requests, project teams, values of fields about them, their signing identity
// and their ballots and responses in what is still open. Who did what (created_by, decided_by, the audit log...) stays
// with the duplicate: those are recorded facts, and the duplicate points at the primary. A record the primary already
// has (the same premise, role, car, ...) stays with the duplicate and is counted as kept.
func (r Users) MergeRecords(ctx context.Context, from, into int64) (domain.MergeMoves, error) {
	q := r.DB.Q(ctx)
	var m domain.MergeMoves
	exec := func(dst *int, query string, args ...any) error {
		res, err := q.ExecContext(ctx, query, args...)
		if err != nil {
			return mapErr(err)
		}
		n, err := res.RowsAffected()
		if dst != nil {
			*dst += int(n)
		}
		return err
	}
	count := func(dst *int, query string, args ...any) error {
		var n int
		if err := q.QueryRowContext(ctx, query, args...).Scan(&n); err != nil {
			return mapErr(err)
		}
		*dst += n
		return nil
	}
	// moveUnique moves the rows of table whose column is from, but not those the primary already has (a unique
	// key), and counts those left behind as kept; drop deletes them instead (a duplicate fact of current state).
	moveUnique := func(moved, kept *int, table, column, where string, drop bool) error {
		cond := column + ` = ?`
		if where != "" {
			cond += ` AND ` + where
		}
		if err := exec(moved, `UPDATE OR IGNORE `+table+` SET `+column+` = ? WHERE `+cond, into, from); err != nil {
			return err
		}
		if kept != nil {
			if err := count(kept, `SELECT count(*) FROM `+table+` WHERE `+cond, from); err != nil {
				return err
			}
		}
		if drop {
			return exec(nil, `DELETE FROM `+table+` WHERE `+cond, from)
		}
		return nil
	}
	steps := []func() error{
		// Where they live: the primary's own residency of a premise wins; the duplicate's is dropped.
		func() error {
			return moveUnique(&m.Residencies, &m.ResidenciesKept, `residencies`, `user_id`, ``, true)
		},
		// A role both hold is held until the later of the two ends (no end is the latest).
		func() error {
			if err := exec(nil, `UPDATE user_roles AS p SET expires_at = d.expires_at FROM user_roles d
				WHERE p.user_id = ? AND d.user_id = ? AND d.role_id = p.role_id AND p.expires_at IS NOT NULL
					AND (d.expires_at IS NULL OR d.expires_at > p.expires_at)`, into, from); err != nil {
				return err
			}
			return moveUnique(&m.Roles, &m.RolesKept, `user_roles`, `user_id`, ``, true)
		},
		func() error {
			return moveUnique(&m.Labels, nil, `label_bindings`, `target_id`, `target_type = 'user'`, true)
		},
		func() error {
			return exec(&m.Owners, `UPDATE property_owners SET user_id = ? WHERE user_id = ?`, into, from)
		},
		func() error {
			return exec(&m.POAs, `UPDATE powers_of_attorney SET rep_user_id = ? WHERE rep_user_id = ?`, into, from)
		},
		func() error { return moveUnique(&m.Vehicles, &m.VehiclesKept, `vehicles`, `user_id`, ``, false) },
		func() error { return exec(&m.Pets, `UPDATE pets SET user_id = ? WHERE user_id = ?`, into, from) },
		func() error {
			if err := exec(&m.Requests, `UPDATE requests SET author_user_id = ? WHERE author_user_id = ?`, into, from); err != nil {
				return err
			}
			return exec(&m.Requests, `UPDATE requests SET on_behalf_user_id = ? WHERE on_behalf_user_id = ?`, into, from)
		},
		func() error { return moveUnique(&m.RequestFollows, nil, `request_followers`, `user_id`, ``, true) },
		func() error { return moveUnique(&m.RequestAssigned, nil, `request_assignees`, `user_id`, ``, true) },
		func() error { return moveUnique(&m.ProjectTeam, nil, `project_team`, `user_id`, ``, true) },
		func() error { return moveUnique(nil, nil, `door_rings`, `user_id`, ``, true) },
		func() error { return moveUnique(nil, nil, `door_blocks`, `user_id`, ``, true) },
		// Guest passes that still live, issued or accepted; ended ones are history.
		func() error {
			if err := exec(nil, `UPDATE guest_passes SET issued_by = ? WHERE issued_by = ? AND status <> 'ended'`, into, from); err != nil {
				return err
			}
			return exec(nil, `UPDATE guest_passes SET accepted_user_id = ? WHERE accepted_user_id = ? AND status <> 'ended'`, into, from)
		},
		// Values of fields about the person: the primary's value of a field wins; the duplicate keeps its own.
		func() error {
			return moveUnique(&m.FieldValues, &m.FieldValuesKept, `custom_field_values`, `entity_id`,
				`field_id IN (SELECT id FROM custom_fields WHERE entity = 'person')`, false)
		},
		// The signing identity moves when the primary has none; two identities are two taxpayers, which the domain
		// refuses before it gets here (MergeConflicts).
		func() error {
			n := 0
			if err := exec(&n, `UPDATE OR IGNORE sign_identities SET user_id = ? WHERE user_id = ?`, into, from); err != nil {
				return err
			}
			m.SignIdentity = n > 0
			return nil
		},
		// Ballots and responses of the person in what is still open: the primary's own one wins; the duplicate's
		// second one is taken out (a poll change records it) so nobody votes twice. Closed ones stay as they were.
		func() error { return r.mergeBallots(ctx, from, into, &m) },
		func() error { return r.mergeResponses(ctx, from, into, &m) },
	}
	for _, s := range steps {
		if err := s(); err != nil {
			return domain.MergeMoves{}, err
		}
	}
	return m, nil
}

func unitKey(id int64) string { return "u" + strconv.FormatInt(id, 10) }

// mergeBallots moves the duplicate's person ballots of open polls onto the primary.
func (r Users) mergeBallots(ctx context.Context, from, into int64, m *domain.MergeMoves) error {
	q := r.DB.Q(ctx)
	uf, ui := unitKey(from), unitKey(into)
	open := `poll_id IN (SELECT id FROM polls WHERE state = 'open')`
	res, err := q.ExecContext(ctx, `UPDATE OR IGNORE poll_ballots SET unit = ? WHERE unit = ? AND `+open, ui, uf)
	if err != nil {
		return mapErr(err)
	}
	n, _ := res.RowsAffected()
	m.Ballots += int(n)
	// What is left are the second ballots: record their withdrawal, then take them out.
	res, err = q.ExecContext(ctx, `INSERT INTO poll_changes (poll_id, unit, from_mask, to_mask, by_user, via, at)
		SELECT poll_id, unit, mask, 0, NULL, 'merge', ? FROM poll_ballots WHERE unit = ? AND `+open, fmtTime(now()), uf)
	if err != nil {
		return mapErr(err)
	}
	n, _ = res.RowsAffected()
	m.BallotsDropped += int(n)
	_, err = q.ExecContext(ctx, `DELETE FROM poll_ballots WHERE unit = ? AND `+open, uf)
	return mapErr(err)
}

// mergeResponses moves the duplicate's person responses of open questionnaires onto the primary.
func (r Users) mergeResponses(ctx context.Context, from, into int64, m *domain.MergeMoves) error {
	q := r.DB.Q(ctx)
	uf, ui := unitKey(from), unitKey(into)
	open := `questionnaire_id IN (SELECT id FROM questionnaires WHERE state = 'open')`
	res, err := q.ExecContext(ctx, `UPDATE OR IGNORE questionnaire_responses SET unit = ? WHERE unit = ? AND `+open, ui, uf)
	if err != nil {
		return mapErr(err)
	}
	n, _ := res.RowsAffected()
	m.Responses += int(n)
	res, err = q.ExecContext(ctx, `DELETE FROM questionnaire_responses WHERE unit = ? AND `+open, uf)
	if err != nil {
		return mapErr(err)
	}
	n, _ = res.RowsAffected()
	m.ResponsesDropped += int(n)
	return nil
}
