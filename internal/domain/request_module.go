package domain

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// Requests and installed modules (spec 2026-12-15 §9.2): a module opens a request when, say, a lift stops, adds what it
// learns and takes the steps the process leaves to modules. It never learns who filed a request or who works it.

// ModuleRequests says what a module may do with the Requests module.
type ModuleRequests struct {
	// Categories are the ids of the categories it may open requests in, comment and move them along.
	Categories []int64 `json:"categories,omitempty"`
	// Read lets it read any request (requests.get: its public part, without people) and hear bus:request.*.
	Read bool `json:"read,omitempty"`
}

// RequestTopicPrefix starts the core events about requests.
const RequestTopicPrefix = "request."

// Limits of a module's requests.
const (
	moduleMaxRequestCats   = 50
	moduleRequestsPerDay   = 200
	moduleRequestNotes     = 20 // requests.comment and requests.transition calls in one run
	moduleRequestsComments = 50 // the latest public comments requests.get returns
)

var moduleRequestKeyRe = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,100}$`)

func (m ModuleRequests) check(add func(field, code string)) {
	if len(m.Categories) > moduleMaxRequestCats {
		add("requests.categories", "too_many")
	}
	for i, id := range m.Categories {
		if id <= 0 || slices.Contains(m.Categories[:i], id) {
			add("requests.categories", "invalid")
			return
		}
	}
}

// actingModule marks what a module's host call does, so timeline entries name the module and it does not hear the
// events it caused itself.
type actingModule struct {
	code string
	hops int
}

type actingKey struct{}

func withActing(ctx context.Context, m actingModule) context.Context {
	return context.WithValue(ctx, actingKey{}, m)
}

func actingOf(ctx context.Context) actingModule {
	m, _ := ctx.Value(actingKey{}).(actingModule)
	return m
}

// ---- the service's side ----

// ModuleRequestInput is what a module opens a request with.
type ModuleRequestInput struct {
	Category int64              `json:"category"`
	Urgency  int64              `json:"urgency"`
	Title    string             `json:"title"`
	Text     string             `json:"text"`
	Place    ModuleRequestPlace `json:"place"`
	// Key names what it is about ("lift:3"); while a request with it is open, that one is returned.
	Key string `json:"key"`
}

// ModuleRequestPlace is where: at most one id; none is the whole community.
type ModuleRequestPlace struct {
	Premise  int64  `json:"premise,omitempty"`
	Entrance int64  `json:"entrance,omitempty"`
	House    int64  `json:"house,omitempty"`
	Text     string `json:"text,omitempty"`
}

// FileFromModule opens a request as a module, or returns the open one with the same key (created false).
func (s *RequestService) FileFromModule(ctx context.Context, code string, in ModuleRequestInput) (r Request, created bool, err error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return r, false, err
	}
	if in.Key != "" {
		if !moduleRequestKeyRe.MatchString(in.Key) {
			return r, false, &ValidationError{Fields: map[string]string{"key": "invalid"}}
		}
		if r, err = s.R.Requests.OpenByModuleKey(ctx, code, in.Key); err == nil {
			return r, false, nil
		} else if !errors.Is(err, ErrNotFound) {
			return r, false, err
		}
	}
	n := NewRequest{CategoryID: in.Category, UrgencyID: in.Urgency, Title: in.Title, Text: in.Text, PlaceText: in.Place.Text,
		Scope: RequestScopeCommunity, Source: RequestSourceModule, PremiseID: in.Place.Premise, EntranceID: in.Place.Entrance,
		HouseID: in.Place.House}
	given := 0
	for _, p := range []struct {
		id    int64
		scope string
	}{{n.PremiseID, RequestScopePremise}, {n.EntranceID, RequestScopeEntrance}, {n.HouseID, RequestScopeHouse}} {
		if p.id != 0 {
			n.Scope = p.scope
			given++
		}
	}
	if given > 1 {
		return r, false, &ValidationError{Fields: map[string]string{"place": "both"}}
	}
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		day, err := s.R.Requests.CountModuleFiledSince(ctx, code, s.Now().Add(-24*time.Hour))
		if err != nil {
			return err
		}
		if day >= moduleRequestsPerDay {
			return ErrRateLimited
		}
		if r, err = s.file(ctx, requestFiler{module: code, staff: true}, n, requestAutoActor(code)); err != nil {
			return err
		}
		if in.Key == "" {
			return nil
		}
		return s.R.Requests.SetModuleKey(ctx, r.ID, in.Key)
	})
	return r, err == nil, err
}

// CommentFromModule adds a module's comment to an open or closed request; public ones reach the resident.
func (s *RequestService) CommentFromModule(ctx context.Context, code string, id int64, text string, public bool) (RequestEntry, error) {
	text, err := checkEntryText(text)
	if err != nil {
		return RequestEntry{}, err
	}
	if text == "" {
		return RequestEntry{}, &ValidationError{Fields: map[string]string{"text": "required"}}
	}
	var (
		r Request
		e RequestEntry
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.R.Requests.Get(ctx, id); err != nil {
			return err
		}
		if e, err = s.addEntry(ctx, User{}, r, RequestEntry{Kind: EntryComment, Public: public, Text: text}, nil); err != nil {
			return err
		}
		r.UpdatedAt = s.Now()
		if err := s.R.Requests.Update(ctx, r); err != nil {
			return err
		}
		return s.audit(ctx, requestAutoActor(code), ActRequestCommented, r.ID, map[string]any{"entry": e.ID, "public": public})
	})
	if err == nil && public {
		s.afterCommit(ctx, func(ctx context.Context) { s.notifyResident(ctx, r, "comment", text, 0) })
	}
	return e, err
}

// MoveFromModule takes an edge whose "who" names modules. An edge may ask for one text and nothing else.
func (s *RequestService) MoveFromModule(ctx context.Context, code string, id int64, edgeID, text string) (Request, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > MaxRequestText {
		return Request{}, &ValidationError{Fields: map[string]string{"text": "too_long"}}
	}
	var (
		r       Request
		publics []string
	)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if r, err = s.R.Requests.Get(ctx, id); err != nil {
			return err
		}
		if r.DuplicateOf != nil || r.ClosedAt != nil {
			return ErrConflict
		}
		proc := s.procOf(ctx, r)
		e, ok := autoEdge(proc, r.State, edgeID)
		if !ok || !e.Holds(r) {
			return ErrConflict
		}
		if !slices.Contains(e.Who, WhoModule) {
			return ErrForbidden
		}
		if f, code := autoFill(e, text); code != "" {
			return &ValidationError{Fields: map[string]string{f: code}}
		}
		in := TransitionInput{Texts: map[string]string{}}
		if f, asks := textField(e); asks {
			in.Texts[f.Key] = text
		} else if text != "" {
			return &ValidationError{Fields: map[string]string{"text": "not_asked"}}
		}
		publics, err = s.moveAlong(ctx, User{}, &r, proc, e, in, nil, nil, requestAutoActor(code))
		return err
	})
	if err == nil {
		s.afterCommit(ctx, func(ctx context.Context) { s.notifyResident(ctx, r, "state", strings.Join(publics, "\n\n"), 0) })
	}
	return r, err
}

// ---- the module's side ----

// ModuleRequest is a request as a module sees it: no names, phones or files.
type ModuleRequest struct {
	ID       int64              `json:"id"`
	Number   int64              `json:"number"`
	Title    string             `json:"title"`
	Category int64              `json:"category"`
	Urgency  int64              `json:"urgency"`
	Process  string             `json:"process"`
	State    string             `json:"state"`
	Open     bool               `json:"open"`
	Own      bool               `json:"own"` // this module opened it
	Place    ModuleRequestPlace `json:"place"`
	Created  time.Time          `json:"created_at"`
	Closed   *time.Time         `json:"closed_at"`
	// Comments are the latest public ones.
	Comments []ModuleRequestComment `json:"comments"`
}

// ModuleRequestComment is a public comment; By is "module" or "person".
type ModuleRequestComment struct {
	By   string    `json:"by"`
	Text string    `json:"text"`
	At   time.Time `json:"at"`
}

func (run *moduleRun) requestService(ctx context.Context, allowed bool) (*RequestService, context.Context, error) {
	if !allowed {
		return nil, ctx, modrt.Refuse("forbidden", "the manifest does not let the module do this (requests)")
	}
	s := run.rt.Requests
	if s == nil {
		return nil, ctx, modrt.Refuse("unavailable", "the Requests module is not available on this server")
	}
	if on, err := s.Modules.Enabled(ctx, RequestsCode); err != nil {
		return nil, ctx, err
	} else if !on {
		return nil, ctx, modrt.Refuse("module_disabled", "the Requests module is off")
	}
	return s, withActing(ctx, actingModule{code: run.mod.Code, hops: run.ev.Hops}), nil
}

// requestRefusal turns a requests error into what the module sees.
func requestRefusal(err error) error {
	switch {
	case errors.Is(err, ErrRateLimited):
		return modrt.Refuse("too_many", "a module opens at most %d requests a day", moduleRequestsPerDay)
	case errors.Is(err, ErrConflict):
		return modrt.Refuse("conflict", "the request can't take this step now")
	case errors.Is(err, ErrForbidden):
		return modrt.Refuse("forbidden", "the process does not leave this step to modules (its who has no \"module\")")
	}
	return refusal("request", err)
}

// requestsCreate is requests.create({category, urgency?, title, text?, place?, key?}): {id, number, created}.
func (run *moduleRun) requestsCreate(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	s, ctx, err := run.requestService(ctx, len(run.mod.Manifest.Requests.Categories) > 0)
	if err != nil {
		return nil, err
	}
	var in ModuleRequestInput
	if err := arg(args, 0, &in); err != nil {
		return nil, err
	}
	if !slices.Contains(run.mod.Manifest.Requests.Categories, in.Category) {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module open requests in category %d", in.Category)
	}
	if run.holdsBack() {
		run.log("info", "shadow mode: a request would have been opened", map[string]any{"category": in.Category, "title": in.Title})
		return ok(map[string]any{"id": nil, "number": nil, "created": false, "shadow": true})
	}
	r, created, err := s.FileFromModule(ctx, run.mod.Code, in)
	if err != nil {
		return nil, requestRefusal(err)
	}
	return ok(map[string]any{"id": r.ID, "number": r.Number, "created": created})
}

// moduleRequest loads a request the module may see (its own, or any with requests.read) or change (write: in one of its
// categories).
func (run *moduleRun) moduleRequest(ctx context.Context, s *RequestService, id int64, write bool) (Request, error) {
	r, err := s.R.Requests.Get(ctx, id)
	if err != nil {
		return r, requestRefusal(err)
	}
	m := run.mod.Manifest.Requests
	if write && !slices.Contains(m.Categories, r.CategoryID) {
		return r, modrt.Refuse("forbidden", "the request is in category %d, which the manifest does not name", r.CategoryID)
	}
	if !write && !m.Read && r.AuthorModule != run.mod.Code {
		return r, modrt.Refuse("forbidden", "reading requests other than its own needs requests.read")
	}
	return r, nil
}

// holdsBack: shadow mode only logs what would be done; a module test does it and rolls it back.
func (run *moduleRun) holdsBack() bool { return run.mod.Shadow && run.test == nil && !run.replay }

// requestNote counts a comment or a move and says whether shadow mode holds it back.
func (run *moduleRun) requestNote(what string, id int64) (shadow bool, err error) {
	if run.noted >= moduleRequestNotes {
		return false, modrt.Refuse("too_many", "at most %d comments and moves per event", moduleRequestNotes)
	}
	run.noted++
	if run.holdsBack() {
		run.log("info", "shadow mode: "+what, map[string]any{"request": id})
		return true, nil
	}
	return false, nil
}

// requestsComment is requests.comment(id, text, {public?}).
func (run *moduleRun) requestsComment(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	s, ctx, err := run.requestService(ctx, len(run.mod.Manifest.Requests.Categories) > 0)
	if err != nil {
		return nil, err
	}
	var (
		id   int64
		text string
		opts struct {
			Public bool `json:"public"`
		}
	)
	if err := errors.Join(arg(args, 0, &id), arg(args, 1, &text), arg(args, 2, &opts)); err != nil {
		return nil, modrt.Refuse("invalid", "requests.comment takes (id, text, {public?})")
	}
	if _, err := run.moduleRequest(ctx, s, id, true); err != nil {
		return nil, err
	}
	if held, err := run.requestNote("a comment would have been added", id); err != nil || held {
		return null, err
	}
	_, err = s.CommentFromModule(ctx, run.mod.Code, id, text, opts.Public)
	return null, requestRefusal(err)
}

// requestsTransition is requests.transition(id, edge, {text?}): {state, open}.
func (run *moduleRun) requestsTransition(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	s, ctx, err := run.requestService(ctx, len(run.mod.Manifest.Requests.Categories) > 0)
	if err != nil {
		return nil, err
	}
	var (
		id   int64
		edge string
		opts struct {
			Text string `json:"text"`
		}
	)
	if err := errors.Join(arg(args, 0, &id), arg(args, 1, &edge), arg(args, 2, &opts)); err != nil {
		return nil, modrt.Refuse("invalid", "requests.transition takes (id, edge, {text?})")
	}
	r, err := run.moduleRequest(ctx, s, id, true)
	if err != nil {
		return nil, err
	}
	held, err := run.requestNote("the step "+edge+" would have been taken", id)
	if err != nil {
		return nil, err
	}
	if !held {
		if r, err = s.MoveFromModule(ctx, run.mod.Code, id, edge, opts.Text); err != nil {
			return nil, requestRefusal(err)
		}
	}
	return ok(map[string]any{"state": r.State, "open": r.ClosedAt == nil})
}

// requestsGet is requests.get(id or key): the request, or null. A key finds the module's own open request.
func (run *moduleRun) requestsGet(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	m := run.mod.Manifest.Requests
	s, ctx, err := run.requestService(ctx, m.Read || len(m.Categories) > 0)
	if err != nil {
		return nil, err
	}
	var (
		id  int64
		key string
		r   Request
	)
	if len(args) > 0 && strings.HasPrefix(string(args[0]), `"`) {
		if err := arg(args, 0, &key); err != nil {
			return nil, err
		}
		r, err = s.R.Requests.OpenByModuleKey(ctx, run.mod.Code, key)
	} else {
		if err := arg(args, 0, &id); err != nil {
			return nil, err
		}
		if r, err = s.R.Requests.Get(ctx, id); err == nil {
			r, err = run.moduleRequest(ctx, s, id, false)
		}
	}
	if errors.Is(err, ErrNotFound) {
		return null, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := s.R.Requests.Entries(ctx, r.ID)
	if err != nil {
		return nil, err
	}
	out := ModuleRequest{ID: r.ID, Number: r.Number, Title: r.Title, Category: r.CategoryID, Urgency: r.UrgencyID, Process: r.Process,
		State: r.State, Open: r.ClosedAt == nil, Own: r.AuthorModule == run.mod.Code, Created: r.CreatedAt, Closed: r.ClosedAt,
		Place: ModuleRequestPlace{Text: r.PlaceText}, Comments: []ModuleRequestComment{}}
	for _, p := range []struct {
		from *int64
		to   *int64
	}{{r.PremiseID, &out.Place.Premise}, {r.EntranceID, &out.Place.Entrance}, {r.HouseID, &out.Place.House}} {
		if p.from != nil {
			*p.to = *p.from
		}
	}
	for _, e := range entries {
		if e.Kind != EntryComment || !e.Public || e.Text == "" || e.ErasedAt != nil {
			continue
		}
		by := "person"
		if e.AuthorModule != "" {
			by = "module"
		}
		out.Comments = append(out.Comments, ModuleRequestComment{By: by, Text: e.Text, At: e.CreatedAt})
	}
	if n := len(out.Comments); n > moduleRequestsComments {
		out.Comments = out.Comments[n-moduleRequestsComments:]
	}
	return ok(out)
}
