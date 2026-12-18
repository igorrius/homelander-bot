package domain

import (
	"context"
	"errors"
	"slices"
)

// Requests done in a project (#459, owner's decision of 2026-12-16): many residents report one problem that is solved
// as a piece of common work, so a dispatcher moves their requests into a project (optionally one of its stages) and
// the project leads them. The request stands on its process's project step; the project's updates and status changes
// reach the requests' people on their own requests; the project's (or the stage's) Done closes them with the
// project's outcome, its Cancelled hands them back to the dispatcher. A duplicate follows its main request. While the
// project is a draft its residents learn only that work is planned, never its title.

// Audit actions and bus events of the link.
const (
	ActRequestLinkedToProject     = "requests.linked_to_project"
	ActRequestUnlinkedFromProject = "requests.unlinked_from_project"
	ActProjectFromRequests        = "requests.project_created"

	RequestLinkedTopic   = "request.linked_to_project"
	RequestUnlinkedTopic = "request.unlinked_from_project"
)

// MaxLinkRequests is how many requests one call moves into a project.
const MaxLinkRequests = 200

// RequestProjectRef is the project a request is done in, as one viewer may see it: a resident gets the id and title
// only once the project is published.
type RequestProjectRef struct {
	ID         int64
	Title      string
	StageID    *int64
	StageTitle string
	Published  bool
}

// ProjectOption is a project requests may move into: not finished; drafts too.
type ProjectOption struct {
	ID        int64
	Title     string
	Status    ProjectStatus
	Published bool
	Stages    []ProjectStageOption
}

// ProjectStageOption is a visible stage of a ProjectOption.
type ProjectStageOption struct {
	ID     int64
	Title  string
	Status ProjectStatus
}

// LinkedRequest is a request done in a project, as its page lists it for the team.
type LinkedRequest struct {
	Request
	Place RequestPlace
}

// ProjectRequests is a project's side of the link: everyone may see how many requests (with their duplicates) it
// leads; Items is set only for people who work requests.
type ProjectRequests struct {
	Count int
	Items []LinkedRequest
}

// projectsOn reports whether both modules are on: the link needs them both.
func (s *RequestService) projectsOn(ctx context.Context) error {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return err
	}
	return s.Modules.Require(ctx, ProjectsCode)
}

// projectRef is the project r is done in as a viewer sees it; nil when it is in none (or the project is gone).
func (s *RequestService) projectRef(ctx context.Context, r Request, team bool) *RequestProjectRef {
	if r.ProjectID == nil {
		return nil
	}
	p, err := s.R.Projects.Get(ctx, *r.ProjectID)
	if err != nil {
		return nil
	}
	ref := &RequestProjectRef{Published: p.Published()}
	if team || p.Published() {
		ref.ID, ref.Title = p.ID, p.Title
	}
	if team && r.ProjectStageID != nil {
		ref.StageID = r.ProjectStageID
		if stages, err := s.R.Projects.Stages(ctx, p.ID); err == nil {
			ref.StageTitle = stageTitle(stages, *r.ProjectStageID)
		}
	}
	return ref
}

// projectEntries gives the project entries of a timeline the project's title, where the viewer may read it: the
// entries keep only the project's id, so a draft's title never reaches a resident and a renamed project reads anew.
func (s *RequestService) projectEntries(ctx context.Context, entries []RequestEntry, team bool) {
	titles := map[int64]string{}
	for i, e := range entries {
		id, ok := entryProject(e)
		if !ok {
			continue
		}
		t, seen := titles[id]
		if !seen {
			if p, err := s.R.Projects.Get(ctx, id); err == nil && (team || p.Published()) {
				t = p.Title
			}
			titles[id] = t
		}
		if t == "" {
			continue
		}
		d := make(map[string]any, len(e.Data)+1)
		for k, v := range e.Data {
			d[k] = v
		}
		d["project_title"] = t
		entries[i].Data = d
	}
}

// entryProject is the project an entry is about.
func entryProject(e RequestEntry) (int64, bool) {
	switch v := e.Data["project"].(type) {
	case float64:
		return int64(v), true
	case int64:
		return v, true
	case int:
		return int64(v), true
	}
	return 0, false
}

// ProjectOptions lists the projects a dispatcher may move requests into: not finished, drafts too, with their
// visible stages that are not finished. The dispatcher needs no rights in Projects to pick one.
func (s *RequestService) ProjectOptions(ctx context.Context, u User) ([]ProjectOption, error) {
	if err := s.projectsOn(ctx); err != nil {
		return nil, err
	}
	if !u.Can(PermRequestsDispatch) || u.Status != StatusActive {
		return nil, ErrForbidden
	}
	list, _, err := s.R.Projects.List(ctx, ProjectFilter{Statuses: []ProjectStatus{ProjectIdea, ProjectPreparation, ProjectExecution}, Limit: 500})
	if err != nil {
		return nil, err
	}
	out := make([]ProjectOption, 0, len(list))
	for _, p := range list {
		o := ProjectOption{ID: p.ID, Title: p.Title, Status: p.Status, Published: p.Published(), Stages: []ProjectStageOption{}}
		stages, err := s.R.Projects.Stages(ctx, p.ID)
		if err != nil {
			return nil, err
		}
		for _, st := range stages {
			if !st.Hidden && !st.Status.Finished() {
				o.Stages = append(o.Stages, ProjectStageOption{ID: st.ID, Title: st.Title, Status: st.Status})
			}
		}
		out = append(out, o)
	}
	return out, nil
}

// linkTarget checks the project (and stage) requests move into: it exists and is not finished.
func (s *RequestService) linkTarget(ctx context.Context, projectID int64, stageID *int64) (Project, error) {
	p, err := s.R.Projects.Get(ctx, projectID)
	if errors.Is(err, ErrNotFound) {
		return p, &ValidationError{Fields: map[string]string{"projectId": "not_found"}}
	} else if err != nil {
		return p, err
	}
	if p.Status.Finished() {
		return p, &ValidationError{Fields: map[string]string{"projectId": "finished"}}
	}
	if stageID != nil {
		stages, err := s.R.Projects.Stages(ctx, p.ID)
		if err != nil {
			return p, err
		}
		i := slices.IndexFunc(stages, func(st ProjectStage) bool { return st.ID == *stageID && !st.Hidden })
		switch {
		case i < 0:
			return p, &ValidationError{Fields: map[string]string{"stageId": "not_found"}}
		case stages[i].Status.Finished():
			return p, &ValidationError{Fields: map[string]string{"stageId": "finished"}}
		}
	}
	return p, nil
}

// LinkToProject moves requests into a project (or one of its stages): a dispatcher's power. A duplicate counts as its
// main request; a request already in that place stays as it is, one in another project or stage moves over. It
// returns the requests as they are now.
func (s *RequestService) LinkToProject(ctx context.Context, u User, ids []int64, projectID int64, stageID *int64, a Actor) ([]Request, error) {
	if err := s.projectsOn(ctx); err != nil {
		return nil, err
	}
	if !u.Can(PermRequestsDispatch) {
		return nil, ErrForbidden
	}
	if len(ids) == 0 || len(ids) > MaxLinkRequests {
		return nil, &ValidationError{Fields: map[string]string{"requestIds": "invalid"}}
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return nil, err
	}
	var (
		out     []Request
		notices []requestNotice
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		p, err := s.linkTarget(ctx, projectID, stageID)
		if err != nil {
			return err
		}
		seen := map[int64]bool{}
		for _, id := range ids {
			r, err := s.load(ctx, v, id)
			if errors.Is(err, ErrNotFound) {
				return &ValidationError{Fields: map[string]string{"requestIds": "not_found"}}
			} else if err != nil {
				return err
			}
			if r.DuplicateOf != nil {
				if r, err = s.R.Requests.Get(ctx, *r.DuplicateOf); err != nil {
					return err
				}
			}
			if seen[r.ID] {
				continue
			}
			seen[r.ID] = true
			n, err := s.linkOne(ctx, u, &r, p, stageID, a)
			if err != nil {
				return err
			}
			if n != nil {
				notices = append(notices, *n)
			}
			out = append(out, r)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.afterCommit(ctx, func(ctx context.Context) { s.tellMany(ctx, notices, u.ID) })
	return out, nil
}

// linkOne moves one main request into p; the caller checked p and the person. It returns what the request's people
// are told (nil: nothing changed for them).
func (s *RequestService) linkOne(ctx context.Context, u User, r *Request, p Project, stageID *int64, a Actor) (*requestNotice, error) {
	proc := s.procOf(ctx, *r)
	if proc.Final(r.State) {
		return nil, &ValidationError{Fields: map[string]string{"requestIds": "closed"}}
	}
	sameProject := r.ProjectID != nil && *r.ProjectID == p.ID
	if sameProject && equalPtr(r.ProjectStageID, stageID) {
		return nil, nil
	}
	from := r.State
	data := map[string]any{"project_linked": true, "project": p.ID, "from": from}
	if stageID != nil {
		data["stage"] = *stageID
	}
	to := from
	if n, ok := proc.ProjectNode(); ok {
		to = n.ID
	}
	if r.ProjectID != nil && !sameProject {
		// Moving over from another project: the step to come back to is still the one before the first.
		if f, ok := s.linkedFrom(ctx, *r, proc); ok {
			data["from"] = f
		}
	} else if sameProject {
		data["from"] = s.firstFrom(ctx, *r, proc, from)
	}
	data["to"] = to
	if _, err := s.addEntry(ctx, u, *r, RequestEntry{Kind: EntrySystem, Public: true, Data: data}, nil); err != nil {
		return nil, err
	}
	r.ProjectID, r.ProjectStageID, r.State, r.UpdatedAt = &p.ID, stageID, to, s.Now()
	if err := s.R.Requests.Update(ctx, *r); err != nil {
		return nil, err
	}
	details := map[string]any{"project": p.ID, "from": from, "to": to}
	if stageID != nil {
		details["stage"] = *stageID
	}
	if err := s.audit(ctx, a, ActRequestLinkedToProject, r.ID, details); err != nil {
		return nil, err
	}
	extra := map[string]any{"project": p.ID}
	if stageID != nil {
		extra["stage"] = *stageID
	}
	if to != from {
		extra["from_state"] = from
	}
	s.event(ctx, RequestLinkedTopic, *r, extra)
	if sameProject {
		return nil, nil // another stage of the same project: nothing new for the resident
	}
	return &requestNotice{r: *r, build: s.linkedMessage(p)}, nil
}

// firstFrom is the step to come back to of a request already in a project; def when its timeline doesn't say.
func (s *RequestService) firstFrom(ctx context.Context, r Request, proc Process, def string) string {
	if f, ok := s.linkedFrom(ctx, r, proc); ok {
		return f
	}
	return def
}

// linkedFrom is the step a request stood on before it went into its project: the "from" of its latest link, when
// that step is still in its process and is neither final nor the project step.
func (s *RequestService) linkedFrom(ctx context.Context, r Request, proc Process) (string, bool) {
	entries, err := s.R.Requests.Entries(ctx, r.ID)
	if err != nil {
		return "", false
	}
	for _, e := range slices.Backward(entries) {
		if e.Kind != EntrySystem || e.Data["project_linked"] == nil {
			continue
		}
		f, _ := e.Data["from"].(string)
		if n, ok := proc.Node(f); ok && !n.Project && n.Kind != NodeFinal {
			return f, true
		}
		return "", false
	}
	return "", false
}

// backStep is where a request goes when it leaves its project unfinished, for the dispatcher to decide again: the
// process's "accepted" step, else the step it stood on before, else its start.
func (s *RequestService) backStep(ctx context.Context, r Request, proc Process) string {
	if n, ok := proc.Node("accepted"); ok && !n.Project && n.Kind != NodeFinal {
		return n.ID
	}
	if f, ok := s.linkedFrom(ctx, r, proc); ok {
		return f
	}
	return proc.Start()
}

// UnlinkFromProject takes a request out of its project: a dispatcher's power. It goes back to "Accepted" (see
// backStep), and its people are told.
func (s *RequestService) UnlinkFromProject(ctx context.Context, u User, id int64, a Actor) (Request, error) {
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
	var (
		r Request
		n *requestNotice
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if r, err = s.load(ctx, v, id); err != nil {
			return err
		}
		if r.ProjectID == nil || s.procOf(ctx, r).Final(r.State) {
			return ErrConflict
		}
		p, _ := s.R.Projects.Get(ctx, *r.ProjectID)
		n, err = s.unlink(ctx, u, &r, p, "unlinked", a)
		return err
	})
	if err != nil {
		return Request{}, err
	}
	s.afterCommit(ctx, func(ctx context.Context) { s.tellMany(ctx, []requestNotice{*n}, u.ID) })
	return r, nil
}

// unlink takes an open request out of project p, back to the step it stood on before; why is "unlinked" (a
// dispatcher took it out), "cancelled" or "removed" (the project was cancelled or deleted).
func (s *RequestService) unlink(ctx context.Context, u User, r *Request, p Project, why string, a Actor) (*requestNotice, error) {
	proc := s.procOf(ctx, *r)
	from := r.State
	to := from
	if n, ok := proc.Node(from); ok && n.Project {
		to = s.backStep(ctx, *r, proc)
	}
	projectID := *r.ProjectID
	if _, err := s.addEntry(ctx, u, *r, RequestEntry{Kind: EntrySystem, Public: true,
		Data: map[string]any{"project_unlinked": why, "project": projectID, "from": from, "to": to}}, nil); err != nil {
		return nil, err
	}
	r.ProjectID, r.ProjectStageID, r.State, r.UpdatedAt = nil, nil, to, s.Now()
	if err := s.R.Requests.Update(ctx, *r); err != nil {
		return nil, err
	}
	if err := s.audit(ctx, a, ActRequestUnlinkedFromProject, r.ID, map[string]any{"project": projectID, "from": from, "to": to,
		"why": why}); err != nil {
		return nil, err
	}
	extra := map[string]any{"project": projectID, "why": why}
	if to != from {
		extra["from_state"] = from
	}
	s.event(ctx, RequestUnlinkedTopic, *r, extra)
	key := "project.unlinked"
	if why != "unlinked" {
		key = "project." + why
	}
	title := ""
	if p.ID != 0 && p.Published() {
		title = p.Title
	}
	return &requestNotice{r: *r, build: func(loc string, about Request) OutMessage {
		return s.message(loc, key, about, "", false, "Project", title)
	}}, nil
}

// linkedMessage tells a request's people it is now done in p: with the project's title once it is published.
func (s *RequestService) linkedMessage(p Project) func(loc string, about Request) OutMessage {
	return func(loc string, about Request) OutMessage {
		if !p.Published() {
			return s.message(loc, "project.planned", about, "", false)
		}
		return s.message(loc, "project.linked", about, "", false, "Project", p.Title)
	}
}

// ---- the project's side ----

// ProjectRequests returns a project's side of the link: how many requests it leads (with their duplicates) for
// everyone, the list for people who work requests (each request they may see).
func (s *RequestService) ProjectRequests(ctx context.Context, projectID int64, u User) (ProjectRequests, error) {
	out := ProjectRequests{}
	if on, err := s.Modules.Enabled(ctx, RequestsCode); err != nil || !on {
		return out, err
	}
	list, _, err := s.R.Requests.List(ctx, RequestQuery{ProjectID: projectID, HideDuplicates: true, Limit: 1000})
	if err != nil {
		return out, err
	}
	for _, r := range list {
		out.Count += 1 + r.Duplicates
	}
	if !u.Can(PermRequestsWork) || u.Status != StatusActive {
		return out, nil
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return out, nil
	}
	out.Items = []LinkedRequest{}
	for _, r := range slices.Backward(list) {
		if !v.sees(r) {
			continue
		}
		p, err := s.placeOf(ctx, r)
		if err != nil {
			return out, err
		}
		out.Items = append(out.Items, LinkedRequest{Request: r, Place: p})
	}
	return out, nil
}

// requestNotice is a message to a request's people (and its duplicates'), built per language.
type requestNotice struct {
	r     Request
	build func(loc string, about Request) OutMessage
	// reply puts "Reply" under it (the request stays open).
	reply bool
}

// tellMany sends notices to the requests' people (author, the person filed for, followers, and their duplicates'
// people), each person once however many of the requests are theirs; by and skip hear nothing.
func (s *RequestService) tellMany(ctx context.Context, ns []requestNotice, by int64, skip ...int64) {
	seen := map[int64]bool{}
	for _, id := range skip {
		seen[id] = true
	}
	for _, n := range ns {
		tell := func(about Request) {
			for _, id := range s.residentsOf(ctx, about, by, seen) {
				s.send(ctx, id, func(loc string) OutMessage {
					m := n.build(loc, about)
					if n.reply || !s.procOf(ctx, about).Final(n.r.State) {
						m.Keyboard = s.replyKeyboard(loc, about.ID)
					}
					return m
				}, about)
			}
		}
		tell(n.r)
		if n.r.Duplicates == 0 {
			continue
		}
		dups, _, err := s.R.Requests.List(ctx, RequestQuery{DuplicateOf: n.r.ID, Limit: 1000})
		if err != nil {
			continue
		}
		for _, d := range dups {
			tell(d)
		}
	}
}

// openLinked lists the open main requests a project (or, with a stage, that stage) leads.
func (s *RequestService) openLinked(ctx context.Context, projectID int64, stageID *int64) ([]Request, error) {
	open := true
	q := RequestQuery{ProjectID: projectID, Open: &open, HideDuplicates: true, Limit: 1000}
	if stageID != nil {
		q.ProjectStageID = *stageID
	}
	list, _, err := s.R.Requests.List(ctx, q)
	return list, err
}

// closeNode is the final step a request done in a project closes on: "closed" if its process has it, else its
// first final step that is not a rejection or a cancellation.
func closeNode(proc Process) (string, bool) {
	if proc.Final("closed") {
		return "closed", true
	}
	for _, n := range proc.Nodes {
		if n.Kind == NodeFinal && n.ID != "rejected" && n.ID != "cancelled" {
			return n.ID, true
		}
	}
	return "", false
}

// ProjectChange is what happened to a project that its requests hear of: a status change of the project or of a
// stage (Stage set), with the outcome of a Done.
type ProjectChange struct {
	Project Project
	Stage   *ProjectStage
	From    ProjectStatus
	To      ProjectStatus
	// Outcome is the closing note of a Done: the stage's, or the project's own; "" says the work is done.
	Outcome string
	Deleted bool
}

// ProjectChanged runs in the project's transaction: Done closes the requests it (or the stage) leads with the
// outcome, Cancelled and a deletion hand them back to the dispatcher, any other status is an entry on each request.
// Their people are told once the transaction is done, each person once.
func (s *RequestService) ProjectChanged(ctx context.Context, ch ProjectChange, u User, a Actor) error {
	if on, err := s.Modules.Enabled(ctx, RequestsCode); err != nil || !on {
		return err
	}
	var stageID *int64
	if ch.Stage != nil {
		stageID = &ch.Stage.ID
	}
	list, err := s.openLinked(ctx, ch.Project.ID, stageID)
	if err != nil || len(list) == 0 {
		return err
	}
	p := ch.Project
	var notices []requestNotice
	for _, r := range list {
		var n *requestNotice
		switch {
		case ch.Deleted:
			n, err = s.unlink(ctx, u, &r, p, "removed", a)
		case ch.To == ProjectCancelled:
			n, err = s.unlink(ctx, u, &r, p, "cancelled", a)
		case ch.To == ProjectDone:
			n, err = s.closeDone(ctx, u, &r, ch, a)
		default:
			n, err = s.statusEntry(ctx, u, r, ch)
		}
		if err != nil {
			return err
		}
		if n != nil {
			notices = append(notices, *n)
		}
	}
	s.afterCommit(ctx, func(ctx context.Context) { s.tellMany(ctx, notices, u.ID) })
	return nil
}

// closeDone closes a request whose project (or stage) is done, with the outcome as its public text.
func (s *RequestService) closeDone(ctx context.Context, u User, r *Request, ch ProjectChange, a Actor) (*requestNotice, error) {
	proc := s.procOf(ctx, *r)
	to, ok := closeNode(proc)
	if !ok {
		return s.statusEntry(ctx, u, *r, ch) // a process with no way to close: the team closes it by hand
	}
	outcome := ch.Outcome
	from := r.State
	data := map[string]any{"from": from, "to": to, "project_done": true, "project": ch.Project.ID}
	if ch.Stage != nil {
		data["stage"] = ch.Stage.ID
	}
	if _, err := s.addEntry(ctx, u, *r, RequestEntry{Kind: EntryTransition, Public: true, Text: outcome, Data: data}, nil); err != nil {
		return nil, err
	}
	now := s.Now()
	r.State, r.UpdatedAt, r.ClosedAt = to, now, &now
	if err := s.R.Requests.Update(ctx, *r); err != nil {
		return nil, err
	}
	if err := s.audit(ctx, a, ActRequestTransitioned, r.ID, map[string]any{"from": from, "to": to, "project": ch.Project.ID}); err != nil {
		return nil, err
	}
	s.event(ctx, RequestTransitionedTopic, *r, map[string]any{"from_state": from, "project": ch.Project.ID})
	s.event(ctx, RequestClosedTopic, *r, nil)
	node, _ := proc.Node(to)
	p := ch.Project
	return &requestNotice{r: *r, build: func(loc string, about Request) OutMessage {
		text := outcome
		if text == "" {
			title := ""
			if p.Published() {
				title = p.Title
			}
			text = s.t(loc, "project.done", map[string]any{"Project": title})
		}
		return s.message(loc, "state", about, text, false, "State", nodeName(node, true, loc))
	}}, nil
}

// statusEntry records a project's (or stage's) new status on a request and tells its people.
func (s *RequestService) statusEntry(ctx context.Context, u User, r Request, ch ProjectChange) (*requestNotice, error) {
	data := map[string]any{"project_status": string(ch.To), "project": ch.Project.ID}
	stage := ""
	if ch.Stage != nil {
		data["stage"], data["stage_title"] = ch.Stage.ID, ch.Stage.Title
		stage = ch.Stage.Title
	}
	if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntrySystem, Public: true, Data: data}, nil); err != nil {
		return nil, err
	}
	p := ch.Project
	if !p.Published() {
		return nil, nil // a draft's moves are the team's business
	}
	return &requestNotice{r: r, build: func(loc string, about Request) OutMessage {
		word := s.I18n.T(loc, "notify.projects.status.state."+string(ch.To), nil, nil)
		if stage != "" {
			return s.message(loc, "project.stageStatus", about, "", false, "Project", p.Title, "Stage", stage, "Status", word)
		}
		return s.message(loc, "project.status", about, "", false, "Project", p.Title, "Status", word)
	}}, nil
}

// ProjectUpdatePosted runs in the transaction that published an update of a project: the update goes on each open
// request the project leads, and their people get it in the bot, each once, except those who got the post already
// through its labels (skip).
func (s *RequestService) ProjectUpdatePosted(ctx context.Context, p Project, post FeedPost, u User, skip []int64) error {
	if on, err := s.Modules.Enabled(ctx, RequestsCode); err != nil || !on {
		return err
	}
	list, err := s.openLinked(ctx, p.ID, nil)
	if err != nil || len(list) == 0 {
		return err
	}
	var notices []requestNotice
	for _, r := range list {
		if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntrySystem, Public: true, Text: post.Body,
			Data: map[string]any{"project_update": post.ID, "project": p.ID}}, nil); err != nil {
			return err
		}
		notices = append(notices, requestNotice{r: r, reply: true, build: func(loc string, about Request) OutMessage {
			return s.message(loc, "project.update", about, post.Body, false, "Project", p.Title)
		}})
	}
	s.afterCommit(ctx, func(ctx context.Context) { s.tellMany(ctx, notices, u.ID, skip...) })
	return nil
}

// ProjectFromRequests makes a draft project of requests and moves them into it: its title and summary from the
// dispatcher, who it is for from the requests' places (one house or entrance each → those; anything else → the
// whole community). Needs requests.dispatch and projects.manage.
func (s *RequestService) ProjectFromRequests(ctx context.Context, projects *ProjectService, u User, title, summary string, ids []int64,
	a Actor) (Project, error) {
	if err := s.projectsOn(ctx); err != nil {
		return Project{}, err
	}
	if !u.Can(PermRequestsDispatch) || !u.Can(PermProjectsManage) {
		return Project{}, ErrForbidden
	}
	if len(ids) == 0 || len(ids) > MaxLinkRequests {
		return Project{}, &ValidationError{Fields: map[string]string{"requestIds": "invalid"}}
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return Project{}, err
	}
	var (
		p       Project
		notices []requestNotice
	)
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var rs []Request
		seen := map[int64]bool{}
		for _, id := range ids {
			r, err := s.load(ctx, v, id)
			if errors.Is(err, ErrNotFound) {
				return &ValidationError{Fields: map[string]string{"requestIds": "not_found"}}
			} else if err != nil {
				return err
			}
			if r.DuplicateOf != nil {
				if r, err = s.R.Requests.Get(ctx, *r.DuplicateOf); err != nil {
					return err
				}
			}
			if !seen[r.ID] {
				seen[r.ID] = true
				rs = append(rs, r)
			}
		}
		scope, houses, entrances, err := s.scopeOf(ctx, rs)
		if err != nil {
			return err
		}
		if p, err = projects.Create(ctx, ProjectInput{Title: &title, Summary: &summary, Scope: &scope, HouseIDs: &houses,
			EntranceIDs: &entrances}, u, a); err != nil {
			return err
		}
		if err := s.audit(ctx, a, ActProjectFromRequests, 0, map[string]any{"project": p.ID, "requests": len(rs)}); err != nil {
			return err
		}
		for i := range rs {
			n, err := s.linkOne(ctx, u, &rs[i], p, nil, a)
			if err != nil {
				return err
			}
			if n != nil {
				notices = append(notices, *n)
			}
		}
		return nil
	})
	if err != nil {
		return Project{}, err
	}
	s.afterCommit(ctx, func(ctx context.Context) { s.tellMany(ctx, notices, u.ID) })
	return p, nil
}

// scopeOf is who a project of these requests is for: their entrances if every request names one (directly or by
// its premise), else their houses if every one names a house, else the whole community.
func (s *RequestService) scopeOf(ctx context.Context, rs []Request) (ProjectScope, []int64, []int64, error) {
	var houses, entrances []int64
	allEntrances, allHouses := true, true
	for _, r := range rs {
		p, err := s.placeOf(ctx, r)
		if err != nil {
			return "", nil, nil, err
		}
		if p.EntranceID == 0 {
			allEntrances = false
		} else if !slices.Contains(entrances, p.EntranceID) {
			entrances = append(entrances, p.EntranceID)
		}
		if p.HouseID == 0 {
			allHouses = false
		} else if !slices.Contains(houses, p.HouseID) {
			houses = append(houses, p.HouseID)
		}
	}
	switch {
	case allEntrances && len(entrances) > 0:
		return ScopeEntrances, []int64{}, entrances, nil
	case allHouses && len(houses) > 0:
		return ScopeHouses, houses, []int64{}, nil
	}
	return ScopeCommunity, []int64{}, []int64{}, nil
}

// IDsOfNumbers turns request numbers (as people and agents name requests) into ids; an unknown number is a
// validation error on field.
func (s *RequestService) IDsOfNumbers(ctx context.Context, numbers []int64, field string) ([]int64, error) {
	out := make([]int64, 0, len(numbers))
	for _, n := range numbers {
		r, err := s.R.Requests.ByNumber(ctx, n)
		if errors.Is(err, ErrNotFound) {
			return nil, &ValidationError{Fields: map[string]string{field: "not_found"}}
		} else if err != nil {
			return nil, err
		}
		out = append(out, r.ID)
	}
	return out, nil
}
