package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strconv"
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

// TransitionInput is what an edge's fields got: the assignees, texts and files by field key, the values of number,
// select, checkbox and date fields, and the urgency.
type TransitionInput struct {
	Assignees []int64
	Texts     map[string]string
	Files     map[string][]int64
	Values    map[string]string
	UrgencyID int64
}

// MaxRequestFieldValue is how long a kept field value may be.
const MaxRequestFieldValue = 200

// checkFields checks what an edge asks for and returns the clean values of its value fields.
func (s *RequestService) checkFields(ctx context.Context, edge ProcessEdge, in TransitionInput) (map[string]string, error) {
	val := validation{}
	values := map[string]string{}
	for _, f := range edge.Require {
		switch f.Type {
		case PFieldAssignee:
			if f.Required && len(in.Assignees) == 0 {
				val.add(f.Key, "required")
			}
		case PFieldText, PFieldTextarea:
			t, err := checkEntryText(in.Texts[f.Key])
			switch {
			case err != nil:
				val.add(f.Key, "too_long")
			case f.Required && t == "":
				val.add(f.Key, "required")
			case f.Type == PFieldText && strings.ContainsAny(t, "\n\r"):
				val.add(f.Key, "invalid")
			}
		case PFieldFiles:
			if f.Required && len(in.Files[f.Key]) == 0 {
				val.add(f.Key, "required")
			}
			if len(in.Files[f.Key]) > MaxRequestFilesPerAdd {
				val.add(f.Key, "too_many")
			}
		case PFieldUrgency:
			if in.UrgencyID == 0 {
				if f.Required {
					val.add(f.Key, "required")
				}
				continue
			}
			if u, err := s.R.Requests.Urgency(ctx, in.UrgencyID); err != nil || u.Archived {
				val.add(f.Key, "invalid")
			}
		default: // the value fields
			v := strings.TrimSpace(in.Values[f.Key])
			if v == "" || (f.Type == PFieldCheckbox && v == "false") {
				if f.Required {
					val.add(f.Key, "required")
				} else if f.Type == PFieldCheckbox {
					values[f.Key] = "false"
				}
				continue
			}
			ok := utf8.RuneCountInString(v) <= MaxRequestFieldValue
			switch f.Type {
			case PFieldNumber:
				_, err := strconv.ParseFloat(v, 64)
				ok = ok && err == nil
			case PFieldSelect:
				ok = ok && slices.ContainsFunc(f.Options, func(o ProcessOption) bool { return o.Value == v })
			case PFieldCheckbox:
				ok = v == "true"
			case PFieldDate:
				_, err := time.Parse(time.DateOnly, v)
				ok = err == nil
			}
			if !ok {
				val.add(f.Key, "invalid")
				continue
			}
			values[f.Key] = v
		}
	}
	return values, val.err()
}

// fieldText is how a kept value reads in the timeline: a select's option label, "yes"/"no" left to the reader.
func fieldText(f ProcessField, v string) map[string]any {
	d := map[string]any{"field": f.Key, "type": f.Type, "value": v}
	if len(f.Label) > 0 {
		d["label"] = f.Label
	}
	if f.Type == PFieldSelect {
		for _, o := range f.Options {
			if o.Value == v {
				d["option"] = o.Label
			}
		}
	}
	return d
}

// moveAlong moves r along edge as u: the transition entry, then what the edge's fields got, then the request itself.
// It returns the public texts the resident is told. Its caller checked the edge, the person and the fields.
func (s *RequestService) moveAlong(ctx context.Context, u User, r *Request, proc Process, edge ProcessEdge, in TransitionInput,
	values map[string]string, extra map[string]any, a Actor) ([]string, error) {
	from := r.State
	data := map[string]any{"from": from, "to": edge.To, "edge": edge.ID}
	for k, v := range extra {
		data[k] = v
	}
	if _, err := s.addEntry(ctx, u, *r, RequestEntry{Kind: EntryTransition, Public: true, Data: data}, nil); err != nil {
		return nil, err
	}
	var publics []string
	for _, f := range edge.Require {
		switch f.Type {
		case PFieldAssignee:
			if len(in.Assignees) > 0 {
				if err := s.assign(ctx, u, r, in.Assignees, a); err != nil {
					return nil, err
				}
			}
		case PFieldUrgency:
			if in.UrgencyID != 0 && in.UrgencyID != r.UrgencyID {
				r.UrgencyID = in.UrgencyID
				if _, err := s.addEntry(ctx, u, *r, RequestEntry{Kind: EntryField, Public: f.Public,
					Data: map[string]any{"field": f.Key, "type": f.Type, "value": strconv.FormatInt(in.UrgencyID, 10),
						"label": f.Label, "edge": edge.ID}}, nil); err != nil {
					return nil, err
				}
			}
		case PFieldText, PFieldTextarea, PFieldFiles:
			text := ""
			var files []int64
			if f.Type == PFieldFiles {
				files = in.Files[f.Key]
			} else {
				text, _ = checkEntryText(in.Texts[f.Key])
			}
			if text == "" && len(files) == 0 {
				continue
			}
			if _, err := s.addEntry(ctx, u, *r, RequestEntry{Kind: EntryComment, Public: f.Public, Text: text,
				Data: map[string]any{"field": f.Key, "edge": edge.ID}}, files); err != nil {
				return nil, err
			}
			if f.Public && text != "" {
				publics = append(publics, text)
			}
		default:
			v, ok := values[f.Key]
			if !ok {
				continue
			}
			if r.Fields == nil {
				r.Fields = map[string]string{}
			}
			r.Fields[f.Key] = v
			d := fieldText(f, v)
			d["edge"] = edge.ID
			if _, err := s.addEntry(ctx, u, *r, RequestEntry{Kind: EntryField, Public: f.Public, Data: d}, nil); err != nil {
				return nil, err
			}
		}
	}
	r.State, r.UpdatedAt = edge.To, s.Now()
	if proc.Final(edge.To) {
		now := s.Now()
		r.ClosedAt = &now
	}
	if err := s.R.Requests.Update(ctx, *r); err != nil {
		return nil, err
	}
	details := map[string]any{"edge": edge.ID, "from": from, "to": edge.To}
	for k, v := range extra {
		details[k] = v
	}
	if err := s.audit(ctx, a, ActRequestTransitioned, r.ID, details); err != nil {
		return nil, err
	}
	s.event(ctx, RequestTransitionedTopic, *r, map[string]any{"from_state": from, "edge": edge.ID})
	if proc.Final(edge.To) {
		s.event(ctx, RequestClosedTopic, *r, nil)
	}
	return publics, nil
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
		publics []string
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.load(ctx, v, id); err != nil {
			return err
		}
		if r.DuplicateOf != nil {
			return ErrConflict // a duplicate moves with its main request
		}
		proc := s.procOf(ctx, r)
		var edge ProcessEdge
		found := false
		for _, e := range proc.Leaving(r.State) {
			if e.ID == edgeID {
				edge, found = e, true
			}
		}
		if !found || edge.Approvals != nil || !edge.Holds(r) {
			return ErrConflict // the request moved on, the edge doesn't leave its state, or it is a vote
		}
		if !v.mayTake(edge, r) {
			return ErrForbidden
		}
		values, err := s.checkFields(ctx, edge, in)
		if err != nil {
			return err
		}
		publics, err = s.moveAlong(ctx, u, &r, proc, edge, in, values, nil, a)
		return err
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
		proc := s.procOf(ctx, r)
		if _, ok := proc.Node(to); !ok || to == r.State {
			return &ValidationError{Fields: map[string]string{"to": "invalid"}}
		}
		if n, _ := proc.Node(r.State); !n.ManualSkip {
			for _, e := range proc.Leaving(r.State) {
				if e.Approvals != nil && e.To == to {
					return &ValidationError{Fields: map[string]string{"to": "needs_approval"}} // a vote isn't skipped by hand
				}
			}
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
func (s *RequestService) mayTakeOn(ctx context.Context, u User, cat RequestCategory, r Request) bool {
	proc := s.procOf(ctx, r)
	if !cat.TeamTakes() || !s.mayWork(u, cat) || !onTeam(u, cat) || r.State != proc.Start() || len(r.Assignees) > 0 {
		return false
	}
	_, ok := takeEdge(proc)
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
		if !s.mayTakeOn(ctx, u, cat, r) {
			return ErrConflict // taken by someone, or moved on
		}
		proc := s.procOf(ctx, r)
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

// ---- approvals ----

// round returns the votes cast on edge since the request last moved, and who moved it there (the requester).
func round(entries []RequestEntry, edgeID string) (approved []int64, voted map[int64]bool, requester *int64, cameFrom string) {
	voted = map[int64]bool{}
	start := 0
	for i, e := range entries {
		if e.Kind == EntryTransition {
			start, requester = i+1, e.AuthorUserID
			cameFrom, _ = e.Data["from"].(string)
		}
	}
	for _, e := range entries[start:] {
		if e.Kind != EntryApproval || e.AuthorUserID == nil || e.Data["edge"] != edgeID {
			continue
		}
		if !voted[*e.AuthorUserID] && e.Data["vote"] == "approve" {
			approved = append(approved, *e.AuthorUserID)
		}
		voted[*e.AuthorUserID] = true
	}
	return approved, voted, requester, cameFrom
}

// mayApprove reports whether the person may vote on an edge: named by its approvers, and not the one who asked
// unless the process allows it.
func (v requestViewer) mayApprove(e ProcessEdge, r Request, requester *int64) bool {
	if e.Approvals == nil {
		return false
	}
	if !e.Approvals.AllowRequester && requester != nil && *requester == v.user.ID {
		return false
	}
	return v.mayTake(ProcessEdge{Who: e.Approvals.Who}, r)
}

// RequestApprovalView is a vote the request waits on, as the team sees it.
type RequestApprovalView struct {
	Edge     ProcessEdge
	Approved []int64
	Need     int
	CanVote  bool
	Voted    bool
}

func (s *RequestService) approvalsView(v requestViewer, proc Process, r Request, entries []RequestEntry) []RequestApprovalView {
	out := []RequestApprovalView{}
	if r.DuplicateOf != nil || proc.Final(r.State) {
		return out
	}
	for _, e := range proc.Leaving(r.State) {
		if e.Approvals == nil || !e.Holds(r) {
			continue
		}
		approved, voted, requester, _ := round(entries, e.ID)
		if approved == nil {
			approved = []int64{}
		}
		out = append(out, RequestApprovalView{Edge: e, Approved: approved, Need: e.Approvals.Count,
			CanVote: v.mayApprove(e, r, requester) && !voted[v.user.ID], Voted: voted[v.user.ID]})
	}
	return out
}

// Vote approves or rejects a step that needs approvals (spec §6.2). When the last approval needed comes in, the request
// takes the edge; one rejection sends it to the edge's reject_to, or back where it came from. Every vote is a team
// entry with an optional comment.
func (s *RequestService) Vote(ctx context.Context, u User, id int64, edgeID string, approve bool, text string, a Actor) (Request, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return Request{}, err
	}
	text, err := checkEntryText(text)
	if err != nil {
		return Request{}, err
	}
	if !approve && text == "" {
		return Request{}, &ValidationError{Fields: map[string]string{"text": "required"}} // say why it goes back
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return Request{}, err
	}
	var (
		r     Request
		moved bool
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.load(ctx, v, id); err != nil {
			return err
		}
		if r.DuplicateOf != nil {
			return ErrConflict
		}
		proc := s.procOf(ctx, r)
		var edge ProcessEdge
		found := false
		for _, e := range proc.Leaving(r.State) {
			if e.ID == edgeID && e.Approvals != nil && e.Holds(r) {
				edge, found = e, true
			}
		}
		if !found {
			return ErrConflict
		}
		entries, err := s.R.Requests.Entries(ctx, r.ID)
		if err != nil {
			return err
		}
		approved, voted, requester, cameFrom := round(entries, edge.ID)
		if !v.mayApprove(edge, r, requester) {
			return ErrForbidden
		}
		if voted[u.ID] {
			return ErrConflict // one vote a person a round
		}
		vote := "reject"
		if approve {
			vote = "approve"
		}
		if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntryApproval, Text: text,
			Data: map[string]any{"edge": edge.ID, "vote": vote}}, nil); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActRequestVoted, r.ID, map[string]any{"edge": edge.ID, "vote": vote}); err != nil {
			return err
		}
		switch {
		case approve && len(approved)+1 >= edge.Approvals.Count:
			_, err = s.moveAlong(ctx, u, &r, proc, edge, TransitionInput{}, nil, map[string]any{"approved": true}, a)
			moved = err == nil
			return err
		case !approve:
			back := edge.Approvals.RejectTo
			if _, ok := proc.Node(back); !ok {
				back = cameFrom
			}
			if _, ok := proc.Node(back); !ok || back == r.State {
				back = proc.Start()
			}
			_, err = s.moveAlong(ctx, u, &r, proc, ProcessEdge{ID: edge.ID, From: r.State, To: back}, TransitionInput{}, nil,
				map[string]any{"rejected": true}, a)
			moved = err == nil
			return err
		}
		r.UpdatedAt = s.Now()
		return s.R.Requests.Update(ctx, r)
	})
	if err != nil {
		return Request{}, err
	}
	if moved {
		s.afterCommit(ctx, func(ctx context.Context) { s.notifyResident(ctx, r, "state", "", u.ID) })
	}
	return r, nil
}
