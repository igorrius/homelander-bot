package domain

import (
	"context"
	"errors"
	"slices"
	"strconv"
)

// Duplicates: many people report one problem (a lift stops and twenty neighbours write). The dispatcher marks a
// request a duplicate of the main one. The duplicate closes, its people hear everything public that happens to the
// main request (on their own request, so a private main stays private), and the board shows only the main one.

// MergedState is the final node a duplicate rests in.
const MergedState = "closed"

// RequestRef names another request: its number, and its title for the team.
type RequestRef struct {
	ID     int64
	Number int64
	Title  string
	State  string
}

// Merge marks request id a duplicate of the request numbered mainNumber. A main that is itself a duplicate passes
// on to its own main; the duplicates of id move with it.
func (s *RequestService) Merge(ctx context.Context, u User, id, mainNumber int64, a Actor) (Request, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return Request{}, err
	}
	if !u.Can(PermRequestsDispatch) {
		return Request{}, ErrForbidden
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return Request{}, err
	}
	var r, main Request
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.load(ctx, v, id); err != nil {
			return err
		}
		if main, err = s.R.Requests.ByNumber(ctx, mainNumber); err != nil {
			if errors.Is(err, ErrNotFound) {
				return &ValidationError{Fields: map[string]string{"main": "not_found"}}
			}
			return err
		}
		if main.DuplicateOf != nil {
			if main, err = s.R.Requests.Get(ctx, *main.DuplicateOf); err != nil {
				return err
			}
		}
		proc, mproc := s.procOf(ctx, r), s.procOf(ctx, main)
		switch {
		case main.ID == r.ID:
			return &ValidationError{Fields: map[string]string{"main": "self"}}
		case mproc.Final(main.State):
			return &ValidationError{Fields: map[string]string{"main": "closed"}}
		case r.DuplicateOf != nil || proc.Final(r.State):
			return ErrConflict // already merged or closed
		}
		if _, ok := proc.Node(MergedState); !ok {
			return ErrConflict
		}
		now := s.Now()
		from := r.State
		if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntrySystem, Public: true,
			Data: map[string]any{"merged_into": main.Number, "from": from}}, nil); err != nil {
			return err
		}
		if _, err := s.addEntry(ctx, u, main, RequestEntry{Kind: EntrySystem,
			Data: map[string]any{"duplicate": r.Number}}, nil); err != nil {
			return err
		}
		r.DuplicateOf, r.State, r.ClosedAt, r.UpdatedAt = &main.ID, MergedState, &now, now
		// A duplicate follows its main request, in a project or not.
		r.ProjectID, r.ProjectStageID = nil, nil
		if err := s.R.Requests.Update(ctx, r); err != nil {
			return err
		}
		// The duplicates of r now belong to main.
		dups, _, err := s.R.Requests.List(ctx, RequestQuery{DuplicateOf: r.ID, Limit: 1000})
		if err != nil {
			return err
		}
		for _, d := range dups {
			d.DuplicateOf = &main.ID
			if err := s.R.Requests.Update(ctx, d); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, a, ActRequestMerged, r.ID, map[string]any{"main": main.ID, "from": from}); err != nil {
			return err
		}
		s.event(ctx, RequestTransitionedTopic, r, map[string]any{"from_state": from, "merged_into": main.ID})
		return nil
	})
	if err != nil {
		return Request{}, err
	}
	s.afterCommit(ctx, func(ctx context.Context) {
		for _, id := range s.residentsOf(ctx, r, u.ID, map[int64]bool{}) {
			s.send(ctx, id, func(loc string) OutMessage {
				return s.message(loc, "merged", r, "", false, "Main", strconv.FormatInt(main.Number, 10))
			}, r)
		}
	})
	return r, nil
}

// Unmerge undoes Merge: the request opens again in the state it had.
func (s *RequestService) Unmerge(ctx context.Context, u User, id int64, a Actor) (Request, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return Request{}, err
	}
	if !u.Can(PermRequestsDispatch) {
		return Request{}, ErrForbidden
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return Request{}, err
	}
	var r Request
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.load(ctx, v, id); err != nil {
			return err
		}
		if r.DuplicateOf == nil {
			return ErrConflict
		}
		main, err := s.R.Requests.Get(ctx, *r.DuplicateOf)
		if err != nil {
			return err
		}
		proc := s.procOf(ctx, r)
		to := proc.Start()
		entries, err := s.R.Requests.Entries(ctx, r.ID)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if f, ok := e.Data["from"].(string); ok && e.Kind == EntrySystem && e.Data["merged_into"] != nil {
				if _, ok := proc.Node(f); ok && !proc.Final(f) {
					to = f
				}
			}
		}
		if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntrySystem, Public: true,
			Data: map[string]any{"unmerged_from": main.Number, "to": to}}, nil); err != nil {
			return err
		}
		if _, err := s.addEntry(ctx, u, main, RequestEntry{Kind: EntrySystem,
			Data: map[string]any{"duplicate_removed": r.Number}}, nil); err != nil {
			return err
		}
		r.DuplicateOf, r.State, r.ClosedAt, r.UpdatedAt = nil, to, nil, s.Now()
		if err := s.R.Requests.Update(ctx, r); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestUnmerged, r.ID, map[string]any{"main": main.ID, "to": to})
	})
	if err != nil {
		return Request{}, err
	}
	s.afterCommit(ctx, func(ctx context.Context) { s.notifyResident(ctx, r, "state", "", u.ID) })
	return r, nil
}

// duplicatesOf lists the duplicates of a main request, oldest first, for the team.
func (s *RequestService) duplicatesOf(ctx context.Context, id int64) ([]RequestRef, error) {
	dups, _, err := s.R.Requests.List(ctx, RequestQuery{DuplicateOf: id, Limit: 1000})
	if err != nil {
		return nil, err
	}
	out := make([]RequestRef, 0, len(dups))
	for _, d := range slices.Backward(dups) {
		out = append(out, RequestRef{ID: d.ID, Number: d.Number, Title: d.Title, State: d.State})
	}
	return out, nil
}

// residentsOf are the people who hear a request's public news (author, person filed for, followers), except by and
// those already in seen; seen is updated.
func (s *RequestService) residentsOf(ctx context.Context, r Request, by int64, seen map[int64]bool) []int64 {
	ids := []int64{}
	add := func(id int64) {
		if id != by && !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	for _, p := range []*int64{r.AuthorUserID, r.OnBehalfUserID} {
		if p != nil {
			add(*p)
		}
	}
	followers, _ := s.R.Requests.Followers(ctx, r.ID)
	for _, f := range followers {
		add(f)
	}
	return ids
}
