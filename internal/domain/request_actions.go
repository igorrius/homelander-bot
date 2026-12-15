package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// What people do with a request: comment, take an edge of its process, move it by hand, assign, follow, make a
// team entry public, and attach files.

func checkEntryText(text string) (string, error) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) > MaxRequestText {
		return "", &ValidationError{Fields: map[string]string{"text": "too_long"}}
	}
	return text, nil
}

// Comment adds a comment. The team chooses public or team; a resident's comment is always public.
func (s *RequestService) Comment(ctx context.Context, u User, id int64, text string, public bool, fileIDs []int64, a Actor) (RequestEntry, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return RequestEntry{}, err
	}
	text, err := checkEntryText(text)
	if err != nil {
		return RequestEntry{}, err
	}
	if text == "" && len(fileIDs) == 0 {
		return RequestEntry{}, &ValidationError{Fields: map[string]string{"text": "required"}}
	}
	if len(fileIDs) > MaxRequestFilesPerAdd {
		return RequestEntry{}, &ValidationError{Fields: map[string]string{"files": "too_many"}}
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return RequestEntry{}, err
	}
	var (
		e    RequestEntry
		r    Request
		team bool
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.load(ctx, v, id); err != nil {
			return err
		}
		team = v.team(r)
		switch {
		case team:
		case v.own(r):
			public = true
		default:
			return ErrForbidden
		}
		if e, err = s.addEntry(ctx, u, r, RequestEntry{Kind: EntryComment, Public: public, Text: text}, fileIDs); err != nil {
			return err
		}
		r.UpdatedAt = s.Now()
		if err := s.R.Requests.Update(ctx, r); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestCommented, r.ID, map[string]any{"entry": e.ID, "public": public, "files": len(e.Files)})
	})
	if err != nil {
		return RequestEntry{}, err
	}
	s.afterCommit(ctx, func(ctx context.Context) {
		switch {
		case team && public:
			s.notifyResident(ctx, r, "comment", text, u.ID)
		case !team:
			s.notifyTeam(ctx, r, "residentComment", text, u.ID)
		}
	})
	return e, nil
}

// TransitionInput is what an edge's fields got: the assignees, texts and files by field key.
type TransitionInput struct {
	Assignees []int64
	Texts     map[string]string
	Files     map[string][]int64
}

// Transition takes an edge of the request's process.
func (s *RequestService) Transition(ctx context.Context, u User, id int64, edgeID string, in TransitionInput, a Actor) (Request, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return Request{}, err
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return Request{}, err
	}
	var (
		r       Request
		from    string
		publics []string
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.load(ctx, v, id); err != nil {
			return err
		}
		if r.DuplicateOf != nil {
			return ErrConflict // a duplicate moves with its main request
		}
		proc, ok := processByKey(r.Process)
		if !ok {
			return ErrConflict
		}
		var edge ProcessEdge
		found := false
		for _, e := range proc.Leaving(r.State) {
			if e.ID == edgeID {
				edge, found = e, true
			}
		}
		if !found {
			return ErrConflict // the request moved on, or the edge doesn't leave its state
		}
		if !v.mayTake(edge, r) {
			return ErrForbidden
		}
		val := validation{}
		for _, f := range edge.Require {
			switch f.Type {
			case PFieldAssignee:
				if f.Required && len(in.Assignees) == 0 {
					val.add(f.Key, "required")
				}
			case PFieldText:
				t, err := checkEntryText(in.Texts[f.Key])
				if err != nil {
					val.add(f.Key, "too_long")
				} else if f.Required && t == "" {
					val.add(f.Key, "required")
				}
			case PFieldFiles:
				if f.Required && len(in.Files[f.Key]) == 0 {
					val.add(f.Key, "required")
				}
				if len(in.Files[f.Key]) > MaxRequestFilesPerAdd {
					val.add(f.Key, "too_many")
				}
			}
		}
		if err := val.err(); err != nil {
			return err
		}
		from = r.State
		if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntryTransition, Public: true,
			Data: map[string]any{"from": from, "to": edge.To, "edge": edge.ID}}, nil); err != nil {
			return err
		}
		for _, f := range edge.Require {
			switch f.Type {
			case PFieldAssignee:
				if len(in.Assignees) > 0 {
					if err := s.assign(ctx, u, &r, in.Assignees, a); err != nil {
						return err
					}
				}
			case PFieldText, PFieldFiles:
				text := ""
				var files []int64
				if f.Type == PFieldText {
					text, _ = checkEntryText(in.Texts[f.Key])
				} else {
					files = in.Files[f.Key]
				}
				if text == "" && len(files) == 0 {
					continue
				}
				if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntryComment, Public: f.Public, Text: text,
					Data: map[string]any{"field": f.Key, "edge": edge.ID}}, files); err != nil {
					return err
				}
				if f.Public && text != "" {
					publics = append(publics, text)
				}
			}
		}
		r.State, r.UpdatedAt = edge.To, s.Now()
		if proc.Final(edge.To) {
			now := s.Now()
			r.ClosedAt = &now
		}
		if err := s.R.Requests.Update(ctx, r); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActRequestTransitioned, r.ID, map[string]any{"edge": edge.ID, "from": from, "to": edge.To}); err != nil {
			return err
		}
		s.event(ctx, RequestTransitionedTopic, r, map[string]any{"from_state": from, "edge": edge.ID})
		if proc.Final(edge.To) {
			s.event(ctx, RequestClosedTopic, r, nil)
		}
		return nil
	})
	if err != nil {
		return Request{}, err
	}
	s.afterCommit(ctx, func(ctx context.Context) { s.notifyResident(ctx, r, "state", strings.Join(publics, "\n\n"), u.ID) })
	return r, nil
}

// Move puts a request on any node of its process by hand, also backwards (spec §6.2a): a dispatcher's power, with a
// required comment that is public or the team's.
func (s *RequestService) Move(ctx context.Context, u User, id int64, to, text string, public bool, a Actor) (Request, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return Request{}, err
	}
	if !u.Can(PermRequestsDispatch) {
		return Request{}, ErrForbidden
	}
	text, err := checkEntryText(text)
	if err != nil {
		return Request{}, err
	}
	if text == "" {
		return Request{}, &ValidationError{Fields: map[string]string{"text": "required"}}
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return Request{}, err
	}
	var (
		r    Request
		from string
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.load(ctx, v, id); err != nil {
			return err
		}
		if r.DuplicateOf != nil {
			return ErrConflict // a duplicate moves with its main request
		}
		proc, _ := processByKey(r.Process)
		if _, ok := proc.Node(to); !ok || to == r.State {
			return &ValidationError{Fields: map[string]string{"to": "invalid"}}
		}
		from = r.State
		if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntryTransition, Public: public, Text: text,
			Data: map[string]any{"from": from, "to": to, "manual": true}}, nil); err != nil {
			return err
		}
		r.State, r.UpdatedAt = to, s.Now()
		r.ClosedAt = nil
		if proc.Final(to) {
			now := s.Now()
			r.ClosedAt = &now
		}
		if err := s.R.Requests.Update(ctx, r); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActRequestMoved, r.ID, map[string]any{"from": from, "to": to, "public": public}); err != nil {
			return err
		}
		s.event(ctx, RequestTransitionedTopic, r, map[string]any{"from_state": from, "manual": true})
		if proc.Final(to) {
			s.event(ctx, RequestClosedTopic, r, nil)
		}
		return nil
	})
	if err != nil {
		return Request{}, err
	}
	if public {
		s.afterCommit(ctx, func(ctx context.Context) { s.notifyResident(ctx, r, "state", text, u.ID) })
	}
	return r, nil
}

// Assign sets a request's assignees: a dispatcher's power.
func (s *RequestService) Assign(ctx context.Context, u User, id int64, assignees []int64, a Actor) (Request, error) {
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
		if r.DuplicateOf != nil {
			return ErrConflict // a duplicate moves with its main request
		}
		if err := s.assign(ctx, u, &r, assignees, a); err != nil {
			return err
		}
		r.UpdatedAt = s.Now()
		return s.R.Requests.Update(ctx, r)
	})
	return r, err
}

// assign checks and writes the assignees of r, with a team entry and the newcomers told privately.
func (s *RequestService) assign(ctx context.Context, by User, r *Request, ids []int64, a Actor) error {
	cat, err := s.R.Requests.Category(ctx, r.CategoryID)
	if err != nil {
		return err
	}
	clean := []int64{}
	for _, id := range ids {
		if slices.Contains(clean, id) {
			continue
		}
		p, err := s.R.Users.Get(ctx, id)
		if err != nil || !s.mayWork(p, cat) {
			return &ValidationError{Fields: map[string]string{"assignee": "invalid"}}
		}
		clean = append(clean, id)
	}
	if len(clean) > 10 {
		return &ValidationError{Fields: map[string]string{"assignee": "too_many"}}
	}
	added := []int64{}
	for _, id := range clean {
		if !slices.Contains(r.Assignees, id) {
			added = append(added, id)
		}
	}
	r.Assignees = clean
	if _, err := s.addEntry(ctx, by, *r, RequestEntry{Kind: EntryAssignment, Data: map[string]any{"assignees": clean}}, nil); err != nil {
		return err
	}
	if err := s.audit(ctx, a, ActRequestAssigned, r.ID, map[string]any{"assignees": clean}); err != nil {
		return err
	}
	s.event(ctx, RequestAssignedTopic, *r, nil)
	req := *r
	s.afterCommit(ctx, func(ctx context.Context) {
		for _, id := range added {
			if id != by.ID {
				s.notifyAssignee(ctx, req, id)
			}
		}
	})
	return nil
}

// Follow marks a neighbour's "me too" on a request about a shared place; Unfollow takes it back.
func (s *RequestService) Follow(ctx context.Context, u User, id int64, on bool) error {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return err
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return err
	}
	r, err := s.load(ctx, v, id)
	if err != nil {
		return err
	}
	if !on {
		return s.R.Requests.Unfollow(ctx, r.ID, u.ID)
	}
	if v.own(r) || !v.neighbour(r) {
		return ErrForbidden
	}
	return s.R.Requests.Follow(ctx, r.ID, u.ID, s.Now())
}

// PublishEntry makes a team entry public, one way: its author or a dispatcher.
func (s *RequestService) PublishEntry(ctx context.Context, u User, requestID, entryID int64, a Actor) error {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return err
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return err
	}
	var (
		r Request
		e RequestEntry
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.load(ctx, v, requestID); err != nil {
			return err
		}
		if e, err = s.R.Requests.Entry(ctx, entryID); err != nil || e.RequestID != r.ID || !v.team(r) {
			return ErrNotFound
		}
		if e.Public {
			return nil
		}
		mine := e.AuthorUserID != nil && *e.AuthorUserID == u.ID
		if !mine && !v.dispatch {
			return ErrForbidden
		}
		if e.Kind != EntryComment {
			return ErrConflict
		}
		if err := s.R.Requests.SetEntryPublic(ctx, e.ID); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestEntryPublished, r.ID, map[string]any{"entry": e.ID})
	})
	if err == nil && !e.Public && e.Text != "" {
		s.afterCommit(ctx, func(ctx context.Context) { s.notifyResident(ctx, r, "comment", e.Text, u.ID) })
	}
	return err
}

// ---- files ----

// Upload stores a photo or PDF before an entry takes it. Anyone who may file or comment uploads; an upload nobody
// attaches within a day is deleted.
func (s *RequestService) Upload(ctx context.Context, u User, in UploadFile) (RequestFile, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return RequestFile{}, err
	}
	if s.Store == nil {
		return RequestFile{}, errors.New("requests: no file store")
	}
	if u.Status != StatusActive || (!u.Resident() && !u.Can(PermRequestsWork) && !u.Can(PermRequestsFileFor)) {
		return RequestFile{}, ErrForbidden
	}
	v := validation{}
	contentType, name := checkDocumentFile(v, "file", in.Data, in.Name)
	if err := v.err(); err != nil {
		return RequestFile{}, err
	}
	sum := sha256.Sum256(in.Data)
	f := RequestFile{FileName: name, ContentType: contentType, Size: int64(len(in.Data)), SHA256: hex.EncodeToString(sum[:]),
		UploadedBy: &u.ID, UploadedAt: s.Now()}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Requests.CreateFile(ctx, &f); err != nil {
			return err
		}
		f.StoredName = StoredRequestFileName(f)
		if err := s.R.Requests.SetFileStoredName(ctx, f.ID, f.StoredName); err != nil {
			return err
		}
		return s.Store.Put(f.StoredName, in.Data)
	})
	if err != nil {
		if f.StoredName != "" {
			_ = s.Store.Remove(f.StoredName)
		}
		return RequestFile{}, err
	}
	if s.FileAdded != nil {
		s.FileAdded()
	}
	return f, nil
}

// OpenFile opens a file of a request for a person who sees the entry it is on (or who uploaded it).
func (s *RequestService) OpenFile(ctx context.Context, u User, requestID int64, name string) (RequestFile, io.ReadCloser, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return RequestFile{}, nil, err
	}
	if s.Store == nil || !strings.HasPrefix(name, "r") {
		return RequestFile{}, nil, ErrNotFound
	}
	f, err := s.R.Requests.FileByName(ctx, name)
	if err != nil {
		return RequestFile{}, nil, err
	}
	mine := f.UploadedBy != nil && *f.UploadedBy == u.ID
	if f.RequestID == nil {
		if !mine || requestID != 0 {
			return RequestFile{}, nil, ErrNotFound
		}
	} else {
		if *f.RequestID != requestID {
			return RequestFile{}, nil, ErrNotFound
		}
		v, err := s.viewer(ctx, u)
		if err != nil {
			return RequestFile{}, nil, ErrNotFound
		}
		r, err := s.load(ctx, v, requestID)
		if err != nil {
			return RequestFile{}, nil, err
		}
		if !v.team(r) && f.EntryID != nil {
			e, err := s.R.Requests.Entry(ctx, *f.EntryID)
			if err != nil || !e.Public {
				return RequestFile{}, nil, ErrNotFound
			}
		}
	}
	rc, err := s.Store.Open(f.StoredName)
	return f, rc, err
}

// CleanUploads deletes the uploads no entry took within a day; it returns how many went.
func (s *RequestService) CleanUploads(ctx context.Context) (int, error) {
	if s.Store == nil {
		return 0, nil
	}
	fs, err := s.R.Requests.OrphanFiles(ctx, s.Now().Add(-requestOrphanFileAge))
	if err != nil {
		return 0, err
	}
	for _, f := range fs {
		if err := s.R.Requests.MarkFileDeleted(ctx, f.ID, s.Now()); err != nil {
			return 0, err
		}
		_ = s.Store.Remove(f.StoredName)
	}
	return len(fs), nil
}

// EraseAuthor removes what an erased person wrote: their entries' texts and files go, the lines stay.
func (s *RequestService) EraseAuthor(ctx context.Context, userID int64) error {
	names, err := s.R.Requests.EraseAuthor(ctx, userID, s.Now())
	if err != nil || s.Store == nil {
		return err
	}
	store := s.Store
	s.afterCommit(ctx, func(context.Context) {
		for _, n := range names {
			_ = store.Remove(n)
		}
	})
	return nil
}

// RunRequestUploadsCleaner deletes, every hour until ctx ends, the uploads no request entry took.
func RunRequestUploadsCleaner(ctx context.Context, s *RequestService, log *slog.Logger) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if n, err := s.CleanUploads(ctx); err != nil {
			log.Warn("requests: uploads not cleaned", "err", err)
		} else if n > 0 {
			log.Info("requests: unused uploads deleted", "count", n)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// takeEdge is the edge a team member takes a new request by: the first leaving the start node that asks for an
// assignee (Basic: "accept").
func takeEdge(p Process) (ProcessEdge, bool) {
	for _, e := range p.Leaving(p.Start()) {
		for _, f := range e.Require {
			if f.Type == PFieldAssignee {
				return e, true
			}
		}
	}
	return ProcessEdge{}, false
}

// mayTakeOn says whether u may take r themselves now: its category lets the team take its requests, u is on that
// team (holds its role), and r is still new with no one on it.
func (s *RequestService) mayTakeOn(u User, cat RequestCategory, r Request) bool {
	proc, ok := processByKey(r.Process)
	if !ok || !cat.TeamTakes() || !s.mayWork(u, cat) || !onTeam(u, cat) || r.State != proc.Start() || len(r.Assignees) > 0 {
		return false
	}
	_, ok = takeEdge(proc)
	return ok
}

// Take lets a member of a category's team take a new request themselves ("Take it"): they become its assignee and it
// moves on as the dispatcher's accept would. The first one wins; anyone after gets ErrConflict (the request is
// taken), the dispatcher may still reassign it.
func (s *RequestService) Take(ctx context.Context, u User, id int64, a Actor) (Request, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return Request{}, err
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
		if r.DuplicateOf != nil {
			return ErrConflict // a duplicate moves with its main request
		}
		cat, err := s.R.Requests.Category(ctx, r.CategoryID)
		if err != nil {
			return err
		}
		if !cat.TeamTakes() || !s.mayWork(u, cat) || !onTeam(u, cat) {
			return ErrForbidden
		}
		if !s.mayTakeOn(u, cat, r) {
			return ErrConflict // taken by someone, or moved on
		}
		proc, _ := processByKey(r.Process)
		edge, _ := takeEdge(proc)
		from := r.State
		if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntryTransition, Public: true,
			Data: map[string]any{"from": from, "to": edge.To, "edge": edge.ID, "taken": true}}, nil); err != nil {
			return err
		}
		if err := s.assign(ctx, u, &r, []int64{u.ID}, a); err != nil {
			return err
		}
		r.State, r.UpdatedAt = edge.To, s.Now()
		if err := s.R.Requests.Update(ctx, r); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActRequestTransitioned, r.ID, map[string]any{"edge": edge.ID, "from": from, "to": edge.To,
			"taken": true}); err != nil {
			return err
		}
		s.event(ctx, RequestTransitionedTopic, r, map[string]any{"from_state": from, "edge": edge.ID})
		return nil
	})
	if err != nil {
		return Request{}, err
	}
	s.afterCommit(ctx, func(ctx context.Context) { s.notifyResident(ctx, r, "state", "", u.ID) })
	return r, nil
}
