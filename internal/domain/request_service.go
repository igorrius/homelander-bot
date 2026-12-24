package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/storage"
)

// RequestService is the requests module (spec 2026-12-15, stage 1): the catalog, filing, the timeline with a public
// and a team part, the Basic process, assignments, followers and files.
type RequestService struct {
	R       Repos
	Now     func() time.Time
	Modules *ModuleService
	Store   DocumentStore
	// Notifier and I18n send the residents' and the team's messages; nil sends none.
	Notifier      *Notifier
	I18n          Translator
	DefaultLocale func(ctx context.Context) string
	// Region reads callers' phone numbers written without a country code.
	Region string
	// PublicURL is the community's address, for links in messages ("" leaves them out).
	PublicURL string
	// Location is the community's time zone, for working hours; nil: the process's.
	Location *time.Location
	// Events hands the core events (bus:request.*) to the modules once the transaction is done; nil: none.
	Events func(ctx context.Context, topic string, payload map[string]any)
	// Topics lists what the installed modules publish, for rules; nil: none.
	Topics func(ctx context.Context) ([]PublishedTopic, error)
	// FileAdded is told when a file is stored, so the document backup runs soon; nil: nothing.
	FileAdded func()
	// LoginLink mints a one-time login link to a cabinet path for /request; nil answers without one.
	LoginLink func(ctx context.Context, userID int64, next string) (string, error)
	// Messengers answer the bot at once (a login link never waits in the outbox).
	Messengers Messengers

	dialogs dialogs
}

// Def is the requests module's registry entry: off by default.
func (s *RequestService) Def() ModuleDef {
	return ModuleDef{Code: RequestsCode, NameKey: "modules.requests.name", DescriptionKey: "modules.requests.description",
		Nav: []ModuleNav{{Key: "requests", Path: "/my/requests", LabelKey: "cabinet.nav.requests", Icon: "requests"}}}
}

func (s *RequestService) audit(ctx context.Context, a Actor, action string, id int64, details map[string]any) error {
	target := ""
	if id != 0 {
		target = RequestTarget(id)
	}
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: target, Details: a.AuditDetails(details), IP: a.IP})
}

func (s *RequestService) event(ctx context.Context, topic string, r Request, extra map[string]any) {
	if s.Events == nil {
		return
	}
	p := map[string]any{"id": r.ID, "number": r.Number, "category": r.CategoryID, "urgency": r.UrgencyID, "state": r.State,
		"scope": r.Scope, "source": r.Source, "at": s.Now().UTC().Format(time.RFC3339)}
	for _, k := range []struct {
		key string
		v   *int64
	}{{"premise", r.PremiseID}, {"entrance", r.EntranceID}, {"house", r.HouseID}} {
		if k.v != nil {
			p[k.key] = *k.v
		}
	}
	if r.AuthorModule != "" {
		p["module"] = r.AuthorModule
	}
	for k, v := range extra {
		p[k] = v
	}
	events, by := s.Events, actingOf(ctx)
	storage.AfterCommitCtx(ctx, func(ctx context.Context) { events(withActing(context.WithoutCancel(ctx), by), topic, p) })
}

// ---- the catalog ----

// Categories returns the categories, archived ones too when asked.
func (s *RequestService) Categories(ctx context.Context, withArchived bool) ([]RequestCategory, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return nil, err
	}
	return s.R.Requests.Categories(ctx, withArchived)
}

// Urgencies returns the urgencies, archived ones too when asked.
func (s *RequestService) Urgencies(ctx context.Context, withArchived bool) ([]RequestUrgency, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return nil, err
	}
	return s.R.Requests.Urgencies(ctx, withArchived)
}

func cleanName(v validation, field, s string) string {
	s = strings.Join(strings.Fields(s), " ")
	switch {
	case s == "":
		v.add(field, "required")
	case utf8.RuneCountInString(s) > MaxRequestNameLen:
		v.add(field, "too_long")
	}
	return s
}

// SaveCategory creates (ID 0) or changes a category; the caller holds requests.manage.
func (s *RequestService) SaveCategory(ctx context.Context, c RequestCategory, a Actor) (RequestCategory, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return c, err
	}
	v := validation{}
	c.Name = cleanName(v, "name", c.Name)
	if c.Icon == "" {
		c.Icon = "other"
	}
	if !slices.Contains(RequestCategoryIcons, c.Icon) {
		v.add("icon", "invalid")
	}
	if c.Process == "" { // not given: a change keeps the category's own, a new one starts on Basic
		c.Process = BasicProcess.ID
		if c.ID != 0 {
			if old, err := s.R.Requests.Category(ctx, c.ID); err == nil {
				c.Process = old.Process
			}
		}
	}
	if _, err := s.process(ctx, c.Process, 0); err != nil {
		v.add("process", "invalid") // unknown, or never published
	}
	if c.Distribution == "" { // not given: a change keeps the category's own, a new one starts with the dispatcher
		c.Distribution = RequestDistDispatcher
		if c.ID != 0 {
			if old, err := s.R.Requests.Category(ctx, c.ID); err == nil {
				c.Distribution = old.Distribution
			}
		}
	}
	if !slices.Contains([]string{RequestDistDispatcher, RequestDistTeam, RequestDistBoth}, c.Distribution) {
		v.add("distribution", "invalid")
	} else if c.TeamTakes() && len(c.TeamRoleIDs) == 0 {
		v.add("teamRoleIds", "required") // a team that takes its requests must exist
	}
	if err := v.err(); err != nil {
		return c, err
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if c.NotifyLabelID != nil {
			if _, err := s.R.Labels.Get(ctx, *c.NotifyLabelID); err != nil {
				return &ValidationError{Fields: map[string]string{"notifyLabelId": "invalid"}}
			}
		}
		if c.DefaultUrgencyID != nil {
			if u, err := s.R.Requests.Urgency(ctx, *c.DefaultUrgencyID); err != nil || u.Archived {
				return &ValidationError{Fields: map[string]string{"defaultUrgencyId": "invalid"}}
			}
		}
		team := []int64{}
		for _, id := range c.TeamRoleIDs {
			r, err := s.R.Roles.Get(ctx, id)
			if err != nil || r.Automatic() {
				return &ValidationError{Fields: map[string]string{"teamRoleIds": "invalid"}}
			}
			if !slices.Contains(team, id) {
				team = append(team, id)
			}
		}
		c.TeamRoleIDs = team
		if c.ID == 0 {
			have, err := s.R.Requests.Categories(ctx, true)
			if err != nil {
				return err
			}
			if len(have) >= MaxRequestCategories {
				return &ValidationError{Fields: map[string]string{"name": "too_many"}}
			}
			c.Position = len(have)
		} else if _, err := s.R.Requests.Category(ctx, c.ID); err != nil {
			return err
		}
		if err := s.R.Requests.SaveCategory(ctx, &c); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestCategorySaved, 0, map[string]any{"category": c.ID, "name": c.Name, "archived": c.Archived,
			"team": c.TeamRoleIDs, "distribution": c.Distribution, "notifyLabel": c.NotifyLabelID})
	})
	return c, err
}

// SaveUrgency creates (ID 0) or changes an urgency; the caller holds requests.manage.
func (s *RequestService) SaveUrgency(ctx context.Context, u RequestUrgency, a Actor) (RequestUrgency, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return u, err
	}
	v := validation{}
	u.Name = cleanName(v, "name", u.Name)
	if u.Color == "" {
		u.Color = "gray"
	}
	if !slices.Contains(RequestUrgencyColors, u.Color) {
		v.add("color", "invalid")
	}
	if err := v.err(); err != nil {
		return u, err
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if u.ID == 0 {
			have, err := s.R.Requests.Urgencies(ctx, true)
			if err != nil {
				return err
			}
			if len(have) >= MaxRequestUrgencies {
				return &ValidationError{Fields: map[string]string{"name": "too_many"}}
			}
			u.Position = len(have)
		} else if _, err := s.R.Requests.Urgency(ctx, u.ID); err != nil {
			return err
		}
		if err := s.R.Requests.SaveUrgency(ctx, &u); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestUrgencySaved, 0, map[string]any{"urgency": u.ID, "name": u.Name, "archived": u.Archived})
	})
	return u, err
}

// ---- who sees what ----

// requestViewer is what one person may do with requests, worked out once per call.
type requestViewer struct {
	user     User
	dispatch bool
	work     bool
	fileFor  bool
	// teamCats are the categories whose team the person is in (with requests.work).
	teamCats []int64
	premises []int64
	entrance []int64
	houses   []int64
}

func (s *RequestService) viewer(ctx context.Context, u User) (requestViewer, error) {
	v := requestViewer{user: u, dispatch: u.Can(PermRequestsDispatch), work: u.Can(PermRequestsWork), fileFor: u.Can(PermRequestsFileFor)}
	if u.Status != StatusActive {
		return v, ErrForbidden
	}
	if v.work && !v.dispatch {
		cats, err := s.R.Requests.Categories(ctx, true)
		if err != nil {
			return v, err
		}
		for _, c := range cats {
			for _, r := range u.Roles {
				if slices.Contains(c.TeamRoleIDs, r.ID) {
					v.teamCats = append(v.teamCats, c.ID)
					break
				}
			}
		}
	}
	if u.HasResidency {
		rs, err := s.R.Residencies.ListByUser(ctx, u.ID)
		if err != nil {
			return v, err
		}
		for _, r := range rs {
			v.premises = append(v.premises, r.PremiseID)
			if r.EntranceID != 0 && !slices.Contains(v.entrance, r.EntranceID) {
				v.entrance = append(v.entrance, r.EntranceID)
			}
			if r.HouseID != 0 && !slices.Contains(v.houses, r.HouseID) {
				v.houses = append(v.houses, r.HouseID)
			}
		}
	}
	return v, nil
}

// visibility is the query filter of what v sees; nil is everything.
func (v requestViewer) visibility() *RequestVisibility {
	if v.dispatch {
		return nil
	}
	return &RequestVisibility{UserID: v.user.ID, CategoryIDs: v.teamCats, PremiseIDs: v.premises, EntranceIDs: v.entrance,
		HouseIDs: v.houses, Community: len(v.premises) > 0}
}

// author: the person filed it or it was filed for them.
func (v requestViewer) author(r Request) bool {
	id := v.user.ID
	return (r.AuthorUserID != nil && *r.AuthorUserID == id) || (r.OnBehalfUserID != nil && *r.OnBehalfUserID == id)
}

// own: the request is the person's: theirs, or about one of their premises.
func (v requestViewer) own(r Request) bool {
	return v.author(r) || (r.Scope == RequestScopePremise && r.PremiseID != nil && slices.Contains(v.premises, *r.PremiseID))
}

// team: the person works the request and sees its closed part.
func (v requestViewer) team(r Request) bool {
	return v.dispatch || slices.Contains(r.Assignees, v.user.ID) || (v.work && slices.Contains(v.teamCats, r.CategoryID))
}

// neighbour: a resident who sees the public part of a request about a shared place they live by.
func (v requestViewer) neighbour(r Request) bool {
	switch r.Scope {
	case RequestScopeEntrance:
		return r.EntranceID != nil && slices.Contains(v.entrance, *r.EntranceID)
	case RequestScopeHouse:
		return r.HouseID != nil && slices.Contains(v.houses, *r.HouseID)
	case RequestScopeCommunity:
		return len(v.premises) > 0
	}
	return false
}

func (v requestViewer) sees(r Request) bool { return v.team(r) || v.own(r) || v.neighbour(r) }

// mayTake reports whether the person may take an edge of the request.
func (v requestViewer) mayTake(e ProcessEdge, r Request) bool {
	for _, w := range e.Who {
		switch {
		case w == WhoAuthor:
			if v.author(r) {
				return true
			}
		case w == WhoAssignee:
			if slices.Contains(r.Assignees, v.user.ID) {
				return true
			}
		case strings.HasPrefix(w, whoPerm):
			if v.user.Can(Permission(strings.TrimPrefix(w, whoPerm))) {
				return true
			}
		case strings.HasPrefix(w, whoRole):
			key := strings.TrimPrefix(w, whoRole)
			if slices.ContainsFunc(v.user.Roles, func(r RoleRef) bool { return r.Key == key }) {
				return true
			}
		}
	}
	return false
}

// load returns a request the person sees, else ErrNotFound (never "it exists but you can't").
func (s *RequestService) load(ctx context.Context, v requestViewer, id int64) (Request, error) {
	r, err := s.R.Requests.Get(ctx, id)
	if err != nil {
		return r, err
	}
	if !v.sees(r) {
		return Request{}, ErrNotFound
	}
	return r, nil
}

// ---- filing ----

// NewRequest is a request as someone files it. A resident names a place of theirs; a holder of requests.file_for
// names any place and may file for a resident (OnBehalfUserID) or a caller who is not in the system.
type NewRequest struct {
	CategoryID int64
	UrgencyID  int64 // 0: the category's default
	Title      string
	Text       string
	Scope      string
	PremiseID  int64
	EntranceID int64
	HouseID    int64
	PlaceText  string
	FileIDs    []int64
	// Staff only.
	OnBehalfUserID int64
	CallerName     string
	CallerPhone    string
	Source         string
}

// File files a new request.
func (s *RequestService) File(ctx context.Context, u User, in NewRequest, a Actor) (Request, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return Request{}, err
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return Request{}, err
	}
	staff := v.fileFor
	if !staff && !u.Resident() {
		return Request{}, ErrForbidden
	}
	return s.file(ctx, requestFiler{user: u, viewer: v, staff: staff}, in, a)
}

// requestFiler is who files a request: a person, or a module (which files as staff does, for any place).
type requestFiler struct {
	user   User
	viewer requestViewer
	staff  bool
	module string
}

func (s *RequestService) file(ctx context.Context, by requestFiler, in NewRequest, a Actor) (Request, error) {
	u, v, staff := by.user, by.viewer, by.staff
	val := validation{}
	in.Title = strings.Join(strings.Fields(in.Title), " ")
	in.Text = strings.TrimSpace(in.Text)
	in.PlaceText = strings.Join(strings.Fields(in.PlaceText), " ")
	if in.Title == "" {
		val.add("title", "required")
	} else if utf8.RuneCountInString(in.Title) > MaxRequestTitle {
		val.add("title", "too_long")
	}
	if utf8.RuneCountInString(in.Text) > MaxRequestText {
		val.add("text", "too_long")
	}
	if utf8.RuneCountInString(in.PlaceText) > MaxRequestTitle {
		val.add("placeText", "too_long")
	}
	if len(in.FileIDs) > MaxRequestFilesPerAdd {
		val.add("files", "too_many")
	}
	in.CallerName = strings.Join(strings.Fields(in.CallerName), " ")
	in.CallerPhone = strings.TrimSpace(in.CallerPhone)
	if !staff && (in.OnBehalfUserID != 0 || in.CallerName != "" || in.CallerPhone != "") {
		return Request{}, ErrForbidden
	}
	if utf8.RuneCountInString(in.CallerName) > MaxRequestNameLen {
		val.add("callerName", "too_long")
	}
	if in.CallerPhone != "" {
		if p, err := NormalizePhone(in.CallerPhone, s.Region); err == nil {
			in.CallerPhone = p
		} else {
			val.add("callerPhone", "invalid")
		}
	}
	if err := val.err(); err != nil {
		return Request{}, err
	}
	switch in.Source {
	case "":
		in.Source = RequestSourceCabinet
		if staff && !u.Resident() {
			in.Source = RequestSourcePanel
		}
	case RequestSourceCabinet, RequestSourceBot, RequestSourcePanel, RequestSourceDispatcher, RequestSourceMCP:
	case RequestSourceModule:
		if by.module == "" {
			return Request{}, &ValidationError{Fields: map[string]string{"source": "invalid"}}
		}
	default:
		return Request{}, &ValidationError{Fields: map[string]string{"source": "invalid"}}
	}
	var r Request
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		cat, err := s.R.Requests.Category(ctx, in.CategoryID)
		if err != nil || cat.Archived || (!staff && !cat.ResidentsMayFile) {
			return &ValidationError{Fields: map[string]string{"categoryId": "invalid"}}
		}
		urgency := in.UrgencyID
		if urgency == 0 || !staff { // residents get the category's default urgency
			if cat.DefaultUrgencyID != nil {
				urgency = *cat.DefaultUrgencyID
			} else if urgency == 0 || !staff {
				us, err := s.R.Requests.Urgencies(ctx, false)
				if err != nil {
					return err
				}
				if len(us) == 0 {
					return &ValidationError{Fields: map[string]string{"urgencyId": "required"}}
				}
				urgency = us[0].ID
			}
		}
		if ug, err := s.R.Requests.Urgency(ctx, urgency); err != nil || ug.Archived {
			return &ValidationError{Fields: map[string]string{"urgencyId": "invalid"}}
		}
		proc, err := s.process(ctx, cat.Process, 0)
		if err != nil {
			return errors.New("requests: process " + cat.Process + ": " + err.Error())
		}
		r = Request{Title: in.Title, CategoryID: cat.ID, UrgencyID: urgency, Scope: in.Scope, PlaceText: in.PlaceText,
			AuthorModule: by.module, Source: in.Source, Process: proc.ID, ProcessVersion: proc.Version, State: proc.Start(), Assignees: []int64{},
			CallerName: in.CallerName, CallerPhone: in.CallerPhone, CreatedAt: s.Now(), UpdatedAt: s.Now()}
		if by.module == "" {
			r.AuthorUserID = &u.ID
		}
		if err := s.place(ctx, v, staff, in, &r); err != nil {
			return err
		}
		if in.OnBehalfUserID != 0 {
			o, err := s.R.Users.Get(ctx, in.OnBehalfUserID)
			if err != nil || o.Status != StatusActive {
				return &ValidationError{Fields: map[string]string{"onBehalfUserId": "invalid"}}
			}
			r.OnBehalfUserID = &o.ID
			// The caller is that resident: their name and phone stay in their profile only (one source of truth);
			// the request keeps a caller's name or phone only where it differs (a relative calling, another number).
			if r.CallerName == strings.TrimSpace(o.FirstName+" "+o.LastName) {
				r.CallerName = ""
			}
			if r.CallerPhone == o.Phone {
				r.CallerPhone = ""
			}
		}
		if !staff {
			n, err := s.R.Requests.CountFiledSince(ctx, u.ID, s.Now().Add(-24*time.Hour))
			if err != nil {
				return err
			}
			if n >= MaxResidentRequestsDay {
				return ErrRateLimited
			}
		}
		if err := s.R.Requests.Create(ctx, &r); err != nil {
			return err
		}
		if in.Text != "" || len(in.FileIDs) > 0 {
			if _, err := s.addEntry(ctx, u, r, RequestEntry{Kind: EntryComment, Public: true, Text: in.Text}, in.FileIDs); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, a, ActRequestFiled, r.ID, map[string]any{"number": r.Number, "category": r.CategoryID,
			"source": r.Source, "onBehalf": r.OnBehalfUserID != nil, "caller": r.CallerName != ""}); err != nil {
			return err
		}
		s.event(ctx, RequestCreatedTopic, r, nil)
		return nil
	})
	if err != nil {
		return Request{}, err
	}
	s.afterCommit(ctx, func(ctx context.Context) { s.notifyNew(ctx, r) })
	return r, nil
}

// place checks and sets where a request is.
func (s *RequestService) place(ctx context.Context, v requestViewer, staff bool, in NewRequest, r *Request) error {
	bad := func(f string) error { return &ValidationError{Fields: map[string]string{f: "invalid"}} }
	switch in.Scope {
	case RequestScopePremise:
		p, err := s.R.Premises.Get(ctx, in.PremiseID)
		if err != nil || (!staff && !slices.Contains(v.premises, p.ID)) {
			return bad("premiseId")
		}
		r.PremiseID = &p.ID
	case RequestScopeEntrance:
		e, err := s.R.Entrances.Get(ctx, in.EntranceID)
		if err != nil || (!staff && !slices.Contains(v.entrance, e.ID)) {
			return bad("entranceId")
		}
		r.EntranceID = &e.ID
	case RequestScopeHouse:
		h, err := s.R.Houses.Get(ctx, in.HouseID)
		if err != nil || (!staff && !slices.Contains(v.houses, h.ID)) {
			return bad("houseId")
		}
		r.HouseID = &h.ID
	case RequestScopeCommunity:
	default:
		return bad("scope")
	}
	return nil
}

// afterCommit runs f once the surrounding transaction (if any) is done.
func (s *RequestService) afterCommit(ctx context.Context, f func(ctx context.Context)) {
	storage.AfterCommitCtx(ctx, func(ctx context.Context) { f(context.WithoutCancel(ctx)) })
}

// addEntry saves a timeline entry for u and attaches u's uploads to it.
func (s *RequestService) addEntry(ctx context.Context, u User, r Request, e RequestEntry, fileIDs []int64) (RequestEntry, error) {
	e.RequestID, e.CreatedAt = r.ID, s.Now()
	if u.ID != 0 {
		e.AuthorUserID = &u.ID
	} else if e.AuthorModule == "" {
		e.AuthorModule = actingOf(ctx).code
	}
	if err := s.R.Requests.AddEntry(ctx, &e); err != nil {
		return e, err
	}
	seen := map[int64]bool{}
	for _, id := range fileIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		f, err := s.R.Requests.File(ctx, id)
		if err != nil || f.RequestID != nil || f.DeletedAt != nil || f.UploadedBy == nil || *f.UploadedBy != u.ID {
			return e, &ValidationError{Fields: map[string]string{"files": "invalid"}}
		}
		if err := s.R.Requests.AttachFile(ctx, id, r.ID, e.ID, s.Now()); err != nil {
			return e, err
		}
		e.Files = append(e.Files, f)
	}
	if len(e.Files) > 0 && s.FileAdded != nil {
		wake := s.FileAdded
		s.afterCommit(ctx, func(context.Context) { wake() })
	}
	return e, nil
}

// ---- reading ----

// RequestPlace is where a request is, in words the panel and the cabinet show.
type RequestPlace struct {
	Scope          string
	HouseID        int64
	HouseName      string
	EntranceID     int64
	EntranceNumber int
	EntranceName   string
	PremiseID      int64
	PremiseNumber  string
	Floor          *int
	Text           string
}

// RequestEdgeView is an edge the viewer may take now.
type RequestEdgeView struct {
	ID      string
	To      string
	Label   map[string]string
	Require []ProcessField
}

// RequestView is a request as one person sees it.
type RequestView struct {
	Request
	Category RequestCategory
	Urgency  RequestUrgency
	Place    RequestPlace
	// Names of the people in it, by user id (the author, the person filed for, the assignees, the entries' authors).
	Names map[int64]string
	// OnBehalfPhone is the phone of the person filed for, for the team (masked without people.contacts).
	OnBehalfPhone string
	// Team: the viewer sees the closed part, the caller and the assignees.
	Team      bool
	Own       bool
	Following bool
	Followers int
	Entries   []RequestEntry
	Edges     []RequestEdgeView
	// Approvals are the votes the request waits on (the team only).
	Approvals  []RequestApprovalView
	CanMove    bool
	CanAssign  bool
	CanComment bool
	CanFollow  bool
	// CanTake: the viewer may take it themselves (their team takes the category's requests and it is still new).
	CanTake bool
	// CanMerge: a dispatcher may mark it a duplicate; CanUnmerge: undo that.
	CanMerge   bool
	CanUnmerge bool
	// Main is the request this one was merged into: its number for everyone, the rest only if the viewer sees it.
	Main        *RequestRef
	MainVisible bool
	// DuplicateList: the requests merged into this one, for the team.
	DuplicateList []RequestRef
	Process       Process
	// Project is the project the request is done in, as the viewer may see it; nil: none.
	Project *RequestProjectRef
	// CanLinkProject: a dispatcher may move it into a project, or take it out (the Projects module on).
	CanLinkProject bool
	// Dues are its deadlines, the nearest first, for the team.
	Dues []RequestDue
}

// Get returns a request as the person sees it.
func (s *RequestService) Get(ctx context.Context, u User, id int64) (RequestView, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return RequestView{}, err
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return RequestView{}, err
	}
	r, err := s.load(ctx, v, id)
	if err != nil {
		return RequestView{}, err
	}
	return s.view(ctx, v, r)
}

func (s *RequestService) view(ctx context.Context, v requestViewer, r Request) (RequestView, error) {
	out := RequestView{Request: r, Team: v.team(r), Own: v.own(r), Names: map[int64]string{}}
	var err error
	if out.Category, err = s.R.Requests.Category(ctx, r.CategoryID); err != nil {
		return out, err
	}
	if out.Urgency, err = s.R.Requests.Urgency(ctx, r.UrgencyID); err != nil {
		return out, err
	}
	if out.Place, err = s.placeOf(ctx, r); err != nil {
		return out, err
	}
	proc := s.procOf(ctx, r)
	out.Process = proc
	entries, err := s.R.Requests.Entries(ctx, r.ID)
	if err != nil {
		return out, err
	}
	out.Entries = []RequestEntry{}
	for _, e := range entries {
		if e.Public || out.Team {
			out.Entries = append(out.Entries, e)
		}
	}
	followers, err := s.R.Requests.Followers(ctx, r.ID)
	if err != nil {
		return out, err
	}
	out.Followers, out.Following = len(followers), slices.Contains(followers, v.user.ID)
	if !out.Team {
		// A resident never learns the caller, the person filed for (unless it is them) or who works on it.
		out.CallerName, out.CallerPhone, out.Assignees = "", "", []int64{}
		if !v.author(r) {
			out.AuthorUserID, out.OnBehalfUserID = nil, nil
		}
	} else {
		if !v.user.Can(PermPeopleContacts) {
			out.CallerPhone = MaskPhone(out.CallerPhone)
		}
		if out.OnBehalfUserID != nil {
			if o, err := s.R.Users.Get(ctx, *out.OnBehalfUserID); err == nil {
				out.OnBehalfPhone, _ = ContactsFor(v.user, o.Phone, "")
			}
		}
	}
	ids := slices.Clone(out.Assignees)
	for _, p := range []*int64{out.AuthorUserID, out.OnBehalfUserID} {
		if p != nil {
			ids = append(ids, *p)
		}
	}
	for _, e := range out.Entries {
		if e.AuthorUserID != nil {
			ids = append(ids, *e.AuthorUserID)
		}
	}
	for _, id := range ids {
		if _, ok := out.Names[id]; !ok {
			out.Names[id] = s.personName(ctx, id)
		}
	}
	if !out.Team {
		// Residents see the team's names on public entries only as "the team" (spec §5); their own and the
		// author's names stay.
		for id := range out.Names {
			if id != v.user.ID && (out.AuthorUserID == nil || id != *out.AuthorUserID) {
				out.Names[id] = ""
			}
		}
	}
	out.Edges = []RequestEdgeView{}
	out.Approvals = []RequestApprovalView{}
	if out.Team {
		out.Approvals = s.approvalsView(v, proc, r, entries)
	}
	for _, e := range proc.Leaving(r.State) {
		if e.Approvals == nil && e.Holds(r) && v.mayTake(e, r) {
			out.Edges = append(out.Edges, RequestEdgeView{ID: e.ID, To: e.To, Label: e.Label, Require: e.Require})
		}
	}
	out.Dues = []RequestDue{}
	if out.Team {
		ds, err := s.deadlineSet(ctx)
		if err != nil {
			return out, err
		}
		out.Dues = ds.dues(r, proc, entries)
	}
	out.CanMove, out.CanAssign = v.dispatch && r.DuplicateOf == nil, v.dispatch && !proc.Final(r.State)
	out.CanTake = r.DuplicateOf == nil && s.mayTakeOn(ctx, v.user, out.Category, r)
	out.CanMerge = v.dispatch && r.DuplicateOf == nil && !proc.Final(r.State)
	out.CanUnmerge = v.dispatch && r.DuplicateOf != nil
	if r.DuplicateOf != nil {
		if m, err := s.R.Requests.Get(ctx, *r.DuplicateOf); err == nil {
			out.Main, out.MainVisible = &RequestRef{ID: m.ID, Number: m.Number}, v.sees(m)
			if out.MainVisible {
				out.Main.Title, out.Main.State = m.Title, m.State
			} else {
				out.Main.ID = 0
			}
		}
	}
	out.DuplicateList = []RequestRef{}
	if out.Team && r.Duplicates > 0 {
		if out.DuplicateList, err = s.duplicatesOf(ctx, r.ID); err != nil {
			return out, err
		}
	}
	out.CanComment = out.Team || out.Own
	out.CanFollow = !out.Own && !out.Team && v.neighbour(r)
	out.Project = s.projectRef(ctx, r, out.Team)
	s.projectEntries(ctx, out.Entries, out.Team)
	if v.dispatch && r.DuplicateOf == nil && !proc.Final(r.State) {
		out.CanLinkProject, _ = s.Modules.Enabled(ctx, ProjectsCode)
	}
	return out, nil
}

func (s *RequestService) personName(ctx context.Context, id int64) string {
	u, err := s.R.Users.Get(ctx, id)
	if err != nil || u.ErasedAt != nil {
		return ""
	}
	return strings.TrimSpace(u.FirstName + " " + u.LastName)
}

func (s *RequestService) placeOf(ctx context.Context, r Request) (RequestPlace, error) {
	p := RequestPlace{Scope: r.Scope, Text: r.PlaceText}
	if r.PremiseID != nil {
		pr, err := s.R.Premises.Get(ctx, *r.PremiseID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return p, err
		}
		p.PremiseID, p.PremiseNumber, p.Floor, p.HouseID = pr.ID, pr.Number, pr.Floor, pr.HouseID
		if pr.EntranceID != nil {
			p.EntranceID, p.EntranceNumber, p.EntranceName = *pr.EntranceID, pr.EntranceNumber, pr.EntranceName
		}
	}
	if r.EntranceID != nil {
		e, err := s.R.Entrances.Get(ctx, *r.EntranceID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return p, err
		}
		p.EntranceID, p.EntranceNumber, p.EntranceName, p.HouseID = e.ID, e.Number, e.Name, e.HouseID
	}
	if r.HouseID != nil {
		p.HouseID = *r.HouseID
	}
	if p.HouseID != 0 {
		h, err := s.R.Houses.Get(ctx, p.HouseID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return p, err
		}
		p.HouseName = h.Name
	}
	return p, nil
}

// RequestListItem is a request in a list, with what the list shows.
type RequestListItem struct {
	Request
	Place RequestPlace
	// Project is the project it is done in, as the viewer may see it; nil: none.
	Project *RequestProjectRef
	// Due is its nearest deadline, for the team; nil: none.
	Due       *RequestDue
	Team      bool
	Own       bool
	Following bool
}

// List returns a page of the requests the person sees, newest first, and how many match. mine keeps only what they
// see as a resident: theirs, their premises' and their shared places' (the cabinet's list).
func (s *RequestService) List(ctx context.Context, u User, q RequestQuery, mine bool) ([]RequestListItem, int, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return nil, 0, err
	}
	v, err := s.viewer(ctx, u)
	if err != nil {
		return nil, 0, err
	}
	q.Visible = v.visibility()
	if mine {
		q.Visible = &RequestVisibility{ResidentOnly: true, UserID: u.ID, PremiseIDs: v.premises, EntranceIDs: v.entrance,
			HouseIDs: v.houses, Community: len(v.premises) > 0}
	}
	if q.Limit <= 0 || q.Limit > 200 {
		q.Limit = 50
	}
	// The board shows a main request once, with a count of its duplicates; a search by number still finds them.
	q.HideDuplicates = !mine && q.Q == ""
	var dues map[int64]RequestDue
	if !mine {
		if dues, err = s.openDues(ctx); err != nil {
			return nil, 0, err
		}
	}
	if q.Overdue {
		q.IDs = overdueIDs(dues)
	}
	rs, total, err := s.R.Requests.List(ctx, q)
	if err != nil {
		return nil, 0, err
	}
	out := make([]RequestListItem, 0, len(rs))
	for _, r := range rs {
		if !v.sees(r) {
			continue
		}
		p, err := s.placeOf(ctx, r)
		if err != nil {
			return nil, 0, err
		}
		it := RequestListItem{Request: r, Place: p, Team: v.team(r), Own: v.own(r)}
		it.Project = s.projectRef(ctx, r, it.Team)
		if d, ok := dues[r.ID]; ok && it.Team {
			it.Due = &d
		}
		if !it.Team {
			it.CallerName, it.CallerPhone, it.Assignees = "", "", []int64{}
			if !v.author(r) {
				it.AuthorUserID, it.OnBehalfUserID = nil, nil
			}
		} else if !u.Can(PermPeopleContacts) {
			it.CallerPhone = MaskPhone(it.CallerPhone)
		}
		out = append(out, it)
	}
	return out, total, nil
}

// Stats counts requests for the panel and the agent.
func (s *RequestService) Stats(ctx context.Context) (RequestStats, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return RequestStats{}, err
	}
	st, err := s.R.Requests.Stats(ctx, s.Now().Add(-90*24*time.Hour))
	if err != nil {
		return st, err
	}
	st.Overdue, err = s.OverdueCount(ctx)
	return st, err
}

// TeamRoles returns the roles a category's team may be made of: every role but the automatic Residents.
func (s *RequestService) TeamRoles(ctx context.Context) ([]Role, error) {
	rs, err := s.R.Roles.List(ctx)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(rs, func(r Role) bool { return r.Automatic() }), nil
}

// Assignable returns the people a request of a category may be assigned to: active holders of requests.work in the
// category's team, and the dispatchers.
func (s *RequestService) Assignable(ctx context.Context, categoryID int64) ([]PersonRef, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return nil, err
	}
	cat, err := s.R.Requests.Category(ctx, categoryID)
	if err != nil {
		return nil, err
	}
	active := StatusActive
	us, _, err := s.R.Users.List(ctx, UserFilter{Permission: PermRequestsWork, Status: &active, Limit: 500})
	if err != nil {
		return nil, err
	}
	out := []PersonRef{}
	for _, u := range us {
		if s.mayWork(u, cat) {
			out = append(out, PersonRef{ID: u.ID, Name: strings.TrimSpace(u.FirstName + " " + u.LastName)})
		}
	}
	slices.SortFunc(out, func(a, b PersonRef) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// mayWork: the person may be assigned requests of the category.
func (s *RequestService) mayWork(u User, cat RequestCategory) bool {
	if u.Status != StatusActive || !u.Can(PermRequestsWork) {
		return false
	}
	if u.Can(PermRequestsDispatch) {
		return true
	}
	return onTeam(u, cat)
}

// onTeam: u holds one of the category's team roles (a dispatcher works every category without being on its team).
func onTeam(u User, cat RequestCategory) bool {
	return slices.ContainsFunc(u.Roles, func(r RoleRef) bool { return slices.Contains(cat.TeamRoleIDs, r.ID) })
}

// Places lists where u may file as a resident: their premises, then their entrances and houses, then the
// community when they live here (the cabinet form's choice).
func (s *RequestService) Places(ctx context.Context, u User) ([]RequestPlace, error) {
	v, err := s.viewer(ctx, u)
	if err != nil {
		return nil, err
	}
	out := []RequestPlace{}
	add := func(r Request) error {
		p, err := s.placeOf(ctx, r)
		if err == nil {
			out = append(out, p)
		}
		return err
	}
	for _, id := range v.premises {
		if err := add(Request{Scope: RequestScopePremise, PremiseID: &id}); err != nil {
			return nil, err
		}
	}
	for _, id := range v.entrance {
		if err := add(Request{Scope: RequestScopeEntrance, EntranceID: &id}); err != nil {
			return nil, err
		}
	}
	for _, id := range v.houses {
		if err := add(Request{Scope: RequestScopeHouse, HouseID: &id}); err != nil {
			return nil, err
		}
	}
	if len(v.premises) > 0 {
		out = append(out, RequestPlace{Scope: RequestScopeCommunity})
	}
	return out, nil
}

// AllPlaces lists every house and entrance (staff filing for anyone; premises are searched by number).
func (s *RequestService) AllPlaces(ctx context.Context) ([]RequestPlace, error) {
	hs, err := s.R.Houses.List(ctx, false)
	if err != nil {
		return nil, err
	}
	es, err := s.R.Entrances.All(ctx)
	if err != nil {
		return nil, err
	}
	names := map[int64]string{}
	out := []RequestPlace{}
	for _, h := range hs {
		names[h.ID] = h.Name
		out = append(out, RequestPlace{Scope: RequestScopeHouse, HouseID: h.ID, HouseName: h.Name})
	}
	for _, e := range es {
		if n, ok := names[e.HouseID]; ok {
			out = append(out, RequestPlace{Scope: RequestScopeEntrance, HouseID: e.HouseID, HouseName: n, EntranceID: e.ID,
				EntranceNumber: e.Number, EntranceName: e.Name})
		}
	}
	return append(out, RequestPlace{Scope: RequestScopeCommunity}), nil
}

// WaitingCount is the panel's badge: for a dispatcher the requests still at the process's start (nobody took them),
// for a worker the open requests assigned to them; 0 while the module is off or for anyone else.
func (s *RequestService) WaitingCount(ctx context.Context, u User) (int, error) {
	if on, err := s.Modules.Enabled(ctx, RequestsCode); err != nil || !on {
		return 0, err
	}
	open := true
	q := RequestQuery{Open: &open, Limit: 1}
	var err error
	switch {
	case u.Can(PermRequestsDispatch):
		if q.States, err = s.startStates(ctx); err != nil {
			return 0, err
		}
	case u.Can(PermRequestsWork):
		q.AssigneeID = u.ID
	default:
		return 0, nil
	}
	_, total, err := s.R.Requests.List(ctx, q)
	return total, err
}

// RequestPerson is a resident of a premise as the person filing a request for them sees them: the phone is masked
// without people.contacts.
type RequestPerson struct {
	ID     int64
	Name   string
	Phone  string
	Status ResidencyStatus
}

// PremisePeople lists the active residents of a premise, for the dispatcher's intake: picking one files the request
// for them (OnBehalfUserID) and fills the caller's name and phone. The caller holds requests.file_for.
func (s *RequestService) PremisePeople(ctx context.Context, u User, premiseID int64) ([]RequestPerson, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return nil, err
	}
	if !u.Can(PermRequestsFileFor) {
		return nil, ErrForbidden
	}
	if _, err := s.R.Premises.Get(ctx, premiseID); err != nil {
		return nil, err
	}
	rs, err := s.R.Premises.Residents(ctx, premiseID)
	if err != nil {
		return nil, err
	}
	statuses := map[int64]ResidencyStatus{}
	out := []RequestPerson{}
	for _, r := range rs {
		if r.User.Status != StatusActive {
			continue
		}
		st, ok := statuses[r.Residency.StatusID]
		if !ok {
			if st, err = s.R.Statuses.Get(ctx, r.Residency.StatusID); err != nil {
				return nil, err
			}
			statuses[st.ID] = st
		}
		phone, _ := ContactsFor(u, r.User.Phone, "")
		out = append(out, RequestPerson{ID: r.User.ID, Name: DisplayName(u, r.User), Phone: phone, Status: st})
	}
	return out, nil
}
