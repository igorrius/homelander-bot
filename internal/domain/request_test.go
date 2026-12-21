package domain_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

type reqEnv struct {
	*env
	mods     *domain.ModuleService
	svc      *domain.RequestService
	cat      domain.RequestCategory
	staffCat domain.RequestCategory
	normal   domain.RequestUrgency
	urgent   domain.RequestUrgency
	// a lives in flat 1, b in flat 2 of the same house; c lives in another house.
	a, b, c    domain.User
	dispatcher domain.User
	plumber    domain.User
	stranger   domain.User // works requests, but not of this category
}

func newReqEnv(t *testing.T) *reqEnv {
	t.Helper()
	e := newEnv(t)
	r := &reqEnv{env: e}
	r.mods = &domain.ModuleService{R: e.r, Now: e.clock.Now}
	r.svc = &domain.RequestService{R: e.r, Now: e.clock.Now, Modules: r.mods, Region: "UA", Store: docstore.New(t.TempDir())}
	r.mods.Defs = []domain.ModuleDef{on(r.svc.Def())}
	e.mkRole("dispatcher", domain.PermRequestsDispatch)
	plumbers := e.mkRole("plumbers", domain.PermRequestsWork)
	e.mkRole("electricians", domain.PermRequestsWork)
	r.a = e.mkResident("+380500000001", e.apt(e.house, 1))
	r.b = e.mkResident("+380500000002", e.apt(e.house, 2))
	other := e.mkHouse("2", 1, 4)
	r.c = e.mkResident("+380500000003", e.apt(other, 1))
	r.dispatcher = e.get(e.mkUser("+380500000010", holding("dispatcher")).ID)
	r.plumber = e.get(e.mkUser("+380500000011", holding("plumbers")).ID)
	r.stranger = e.get(e.mkUser("+380500000012", holding("electricians")).ID)
	var err error
	sys := domain.Actor{}
	if r.normal, err = r.svc.SaveUrgency(ctx, domain.RequestUrgency{Name: "Normal", Color: "blue"}, sys); err != nil {
		t.Fatal(err)
	}
	if r.urgent, err = r.svc.SaveUrgency(ctx, domain.RequestUrgency{Name: "Emergency", Color: "red"}, sys); err != nil {
		t.Fatal(err)
	}
	if r.cat, err = r.svc.SaveCategory(ctx, domain.RequestCategory{Name: " Plumbing ", Icon: "droplet", ResidentsMayFile: true,
		DefaultUrgencyID: &r.normal.ID, TeamRoleIDs: []int64{plumbers.ID}}, sys); err != nil {
		t.Fatal(err)
	}
	if r.staffCat, err = r.svc.SaveCategory(ctx, domain.RequestCategory{Name: "Inspection"}, sys); err != nil {
		t.Fatal(err)
	}
	return r
}

func (r *reqEnv) file(u domain.User, in domain.NewRequest) domain.Request {
	r.t.Helper()
	if in.CategoryID == 0 {
		in.CategoryID = r.cat.ID
	}
	if in.Title == "" {
		in.Title = "Water from the ceiling"
	}
	if in.Scope == "" {
		in.Scope, in.PremiseID = domain.RequestScopePremise, r.apt(r.house, 1)
	}
	out, err := r.svc.File(ctx, u, in, actor(u))
	if err != nil {
		r.t.Fatalf("file: %v", err)
	}
	return out
}

func (r *reqEnv) view(u domain.User, id int64) domain.RequestView {
	r.t.Helper()
	v, err := r.svc.Get(ctx, u, id)
	if err != nil {
		r.t.Fatalf("get as %d: %v", u.ID, err)
	}
	return v
}

func TestRequestsOffByDefault(t *testing.T) {
	r := newReqEnv(t)
	r.mods.Defs = []domain.ModuleDef{r.svc.Def()}
	if _, err := r.svc.File(ctx, r.a, domain.NewRequest{CategoryID: r.cat.ID, Title: "x", Scope: domain.RequestScopeCommunity},
		actor(r.a)); !errors.Is(err, domain.ErrModuleOff) {
		t.Fatalf("file while off = %v", err)
	}
}

func TestRequestFilingRules(t *testing.T) {
	r := newReqEnv(t)
	req := r.file(r.a, domain.NewRequest{Title: "  Water   from the ceiling ", Text: "Since the morning", UrgencyID: r.urgent.ID})
	if req.Number != 1 || req.Title != "Water from the ceiling" || req.State != "new" || req.Process != "basic" {
		t.Fatalf("request = %+v", req)
	}
	if req.UrgencyID != r.normal.ID {
		t.Fatalf("a resident chose the urgency: %d", req.UrgencyID)
	}
	// A resident files only for their own premise, only in open categories, never for someone else.
	bad := []domain.NewRequest{
		{CategoryID: r.cat.ID, Title: "x", Scope: domain.RequestScopePremise, PremiseID: r.apt(r.house, 2)},
		{CategoryID: r.staffCat.ID, Title: "x", Scope: domain.RequestScopeCommunity},
		{CategoryID: r.cat.ID, Title: "", Scope: domain.RequestScopeCommunity},
		{CategoryID: r.cat.ID, Title: "x", Scope: "street"},
	}
	for i, in := range bad {
		if _, err := r.svc.File(ctx, r.a, in, actor(r.a)); !errors.As(err, new(*domain.ValidationError)) {
			t.Errorf("bad %d: %v", i, err)
		}
	}
	if _, err := r.svc.File(ctx, r.a, domain.NewRequest{CategoryID: r.cat.ID, Title: "x", Scope: domain.RequestScopeCommunity,
		CallerName: "Ivan"}, actor(r.a)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("resident filing as dispatcher = %v", err)
	}
	// The dispatcher files any place, for a caller, with the urgency they choose; the phone is normalised.
	d := r.file(r.dispatcher, domain.NewRequest{CategoryID: r.staffCat.ID, Title: "Check the riser", UrgencyID: r.urgent.ID,
		Scope: domain.RequestScopePremise, PremiseID: r.apt(r.house, 2), CallerName: "Ivan", CallerPhone: "050 111 22 33",
		Source: domain.RequestSourceDispatcher})
	if d.UrgencyID != r.urgent.ID || d.CallerPhone != "+380501112233" || d.Number != 2 {
		t.Fatalf("dispatcher's request = %+v", d)
	}
	// Ten a day per resident.
	for i := 0; i < domain.MaxResidentRequestsDay-1; i++ {
		r.file(r.b, domain.NewRequest{Scope: domain.RequestScopeCommunity})
	}
	r.file(r.b, domain.NewRequest{Scope: domain.RequestScopeCommunity})
	if _, err := r.svc.File(ctx, r.b, domain.NewRequest{CategoryID: r.cat.ID, Title: "x", Scope: domain.RequestScopeCommunity},
		actor(r.b)); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("11th request = %v", err)
	}
}

func TestRequestWhoSeesWhat(t *testing.T) {
	r := newReqEnv(t)
	flat := r.file(r.a, domain.NewRequest{Text: "photo attached"})
	house := r.file(r.b, domain.NewRequest{Title: "Lift stopped", Scope: domain.RequestScopeHouse, HouseID: r.house.ID})
	// The flat's request: its resident, the dispatcher, the category team; not the neighbour, not another team.
	for _, u := range []domain.User{r.a, r.dispatcher, r.plumber} {
		r.view(u, flat.ID)
	}
	for _, u := range []domain.User{r.b, r.c, r.stranger} {
		if _, err := r.svc.Get(ctx, u, flat.ID); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("user %d sees the flat's request: %v", u.ID, err)
		}
	}
	// The house's request: every resident of the house sees its public part and may follow it.
	v := r.view(r.a, house.ID)
	if v.Own || v.Team || !v.CanFollow || v.CanComment || v.AuthorUserID != nil {
		t.Fatalf("neighbour's view = own %v team %v follow %v comment %v author %v", v.Own, v.Team, v.CanFollow, v.CanComment, v.AuthorUserID)
	}
	if _, err := r.svc.Get(ctx, r.c, house.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another house's resident: %v", err)
	}
	if err := r.svc.Follow(ctx, r.a, house.ID, true); err != nil {
		t.Fatal(err)
	}
	if v := r.view(r.a, house.ID); !v.Following || v.Followers != 1 {
		t.Fatalf("after me too: %+v", v.Following)
	}
	if err := r.svc.Follow(ctx, r.b, house.ID, true); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("the author follows their own: %v", err)
	}
	// Lists: the cabinet keeps what the person sees as a resident; the board everything the person may see.
	mine, _, err := r.svc.List(ctx, r.a, domain.RequestQuery{}, true)
	if err != nil || len(mine) != 2 {
		t.Fatalf("a's cabinet = %d, %v", len(mine), err)
	}
	board, _, err := r.svc.List(ctx, r.plumber, domain.RequestQuery{}, false)
	if err != nil || len(board) != 2 {
		t.Fatalf("plumber's board = %d, %v", len(board), err)
	}
	other, _, err := r.svc.List(ctx, r.stranger, domain.RequestQuery{}, false)
	if err != nil || len(other) != 0 {
		t.Fatalf("electrician's board = %d, %v", len(other), err)
	}
}

func TestRequestTeamPartStaysClosed(t *testing.T) {
	r := newReqEnv(t)
	req := r.file(r.a, domain.NewRequest{})
	if _, err := r.svc.Comment(ctx, r.plumber, req.ID, "riser valve, need a part", false, nil, actor(r.plumber)); err != nil {
		t.Fatal(err)
	}
	pub, err := r.svc.Comment(ctx, r.plumber, req.ID, "coming at 15:00", true, nil, actor(r.plumber))
	if err != nil {
		t.Fatal(err)
	}
	// A resident's comment is always public, whatever they ask.
	if e, err := r.svc.Comment(ctx, r.a, req.ID, "thanks", false, nil, actor(r.a)); err != nil || !e.Public {
		t.Fatalf("resident's comment = %+v, %v", e, err)
	}
	texts := func(v domain.RequestView) []string {
		out := []string{}
		for _, e := range v.Entries {
			if e.Kind == domain.EntryComment {
				out = append(out, e.Text)
			}
		}
		return out
	}
	if got := texts(r.view(r.a, req.ID)); len(got) != 2 || got[0] != "coming at 15:00" || got[1] != "thanks" {
		t.Fatalf("resident reads %q", got)
	}
	if got := texts(r.view(r.plumber, req.ID)); len(got) != 3 {
		t.Fatalf("team reads %q", got)
	}
	// The resident never learns the team's names.
	v := r.view(r.a, req.ID)
	if n := v.Names[r.plumber.ID]; n != "" {
		t.Fatalf("resident sees the plumber's name %q", n)
	}
	_ = pub
	// A team note made public reaches the resident; only its author or a dispatcher may do it.
	team := r.view(r.plumber, req.ID).Entries
	var note int64
	for _, e := range team {
		if e.Text == "riser valve, need a part" {
			note = e.ID
		}
	}
	if err := r.svc.PublishEntry(ctx, r.a, req.ID, note, actor(r.a)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("resident publishes = %v", err)
	}
	if err := r.svc.PublishEntry(ctx, r.dispatcher, req.ID, note, actor(r.dispatcher)); err != nil {
		t.Fatal(err)
	}
	if got := texts(r.view(r.a, req.ID)); len(got) != 3 {
		t.Fatalf("after publishing the resident reads %q", got)
	}
}

func TestRequestBasicProcess(t *testing.T) {
	r := newReqEnv(t)
	req := r.file(r.a, domain.NewRequest{})
	edges := func(u domain.User) []string {
		out := []string{}
		for _, e := range r.view(u, req.ID).Edges {
			out = append(out, e.ID)
		}
		return out
	}
	if got := edges(r.a); len(got) != 1 || got[0] != "cancel" {
		t.Fatalf("author's edges = %v", got)
	}
	if got := edges(r.plumber); len(got) != 0 {
		t.Fatalf("plumber's edges on a new request = %v", got)
	}
	// Accepting needs an assignee from the category's team.
	if _, err := r.svc.Transition(ctx, r.dispatcher, req.ID, "accept", domain.TransitionInput{}, actor(r.dispatcher)); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("accept without assignee = %v", err)
	}
	if _, err := r.svc.Transition(ctx, r.dispatcher, req.ID, "accept", domain.TransitionInput{Assignees: []int64{r.stranger.ID}},
		actor(r.dispatcher)); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("assigning another team = %v", err)
	}
	if _, err := r.svc.Transition(ctx, r.plumber, req.ID, "accept", domain.TransitionInput{Assignees: []int64{r.plumber.ID}},
		actor(r.plumber)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("plumber accepts = %v", err)
	}
	if _, err := r.svc.Transition(ctx, r.dispatcher, req.ID, "accept", domain.TransitionInput{Assignees: []int64{r.plumber.ID}},
		actor(r.dispatcher)); err != nil {
		t.Fatal(err)
	}
	// An edge that does not leave the state is a conflict.
	if _, err := r.svc.Transition(ctx, r.plumber, req.ID, "finish", domain.TransitionInput{}, actor(r.plumber)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("finish from accepted = %v", err)
	}
	for _, step := range []string{"start", "finish"} {
		if _, err := r.svc.Transition(ctx, r.plumber, req.ID, step, domain.TransitionInput{Texts: map[string]string{"note": "valve replaced"}},
			actor(r.plumber)); err != nil {
			t.Fatalf("%s: %v", step, err)
		}
	}
	// Closing needs a public outcome; the plumber can't close, the dispatcher can.
	if _, err := r.svc.Transition(ctx, r.plumber, req.ID, "close", domain.TransitionInput{Texts: map[string]string{"outcome": "x"}},
		actor(r.plumber)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("plumber closes = %v", err)
	}
	if _, err := r.svc.Transition(ctx, r.dispatcher, req.ID, "close", domain.TransitionInput{}, actor(r.dispatcher)); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("close without outcome = %v", err)
	}
	closed, err := r.svc.Transition(ctx, r.dispatcher, req.ID, "close", domain.TransitionInput{Texts: map[string]string{"outcome": "Valve replaced, riser checked"}},
		actor(r.dispatcher))
	if err != nil || closed.State != "closed" || closed.ClosedAt == nil {
		t.Fatalf("closed = %+v, %v", closed, err)
	}
	v := r.view(r.a, req.ID)
	last := v.Entries[len(v.Entries)-1]
	if last.Text != "Valve replaced, riser checked" || !last.Public {
		t.Fatalf("resident's last entry = %+v", last)
	}
	// The dispatcher moves it back by hand, with a comment.
	if _, err := r.svc.Move(ctx, r.dispatcher, req.ID, "in_work", "", true, actor(r.dispatcher)); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("move without comment = %v", err)
	}
	if _, err := r.svc.Move(ctx, r.plumber, req.ID, "in_work", "x", true, actor(r.plumber)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("plumber moves = %v", err)
	}
	back, err := r.svc.Move(ctx, r.dispatcher, req.ID, "in_work", "Leaking again", true, actor(r.dispatcher))
	if err != nil || back.State != "in_work" || back.ClosedAt != nil {
		t.Fatalf("moved back = %+v, %v", back, err)
	}
	if r.auditCount(domain.ActRequestMoved) != 1 || r.auditCount(domain.ActRequestTransitioned) != 4 {
		t.Fatalf("audit moved %d transitioned %d", r.auditCount(domain.ActRequestMoved), r.auditCount(domain.ActRequestTransitioned))
	}
}

func TestRequestAuthorCancels(t *testing.T) {
	r := newReqEnv(t)
	req := r.file(r.a, domain.NewRequest{})
	if _, err := r.svc.Transition(ctx, r.b, req.ID, "cancel", domain.TransitionInput{}, actor(r.b)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("neighbour cancels = %v", err)
	}
	out, err := r.svc.Transition(ctx, r.a, req.ID, "cancel", domain.TransitionInput{}, actor(r.a))
	if err != nil || out.State != "cancelled" || out.ClosedAt == nil {
		t.Fatalf("cancelled = %+v, %v", out, err)
	}
}

func TestRequestFiles(t *testing.T) {
	r := newReqEnv(t)
	f, err := r.svc.Upload(ctx, r.a, domain.UploadFile{Name: "ceiling.png", Data: pngBytes})
	if err != nil {
		t.Fatal(err)
	}
	// Someone else's upload can't be attached.
	if _, err := r.svc.File(ctx, r.b, domain.NewRequest{CategoryID: r.cat.ID, Title: "x", Scope: domain.RequestScopeCommunity,
		FileIDs: []int64{f.ID}}, actor(r.b)); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("attaching another's upload = %v", err)
	}
	req := r.file(r.a, domain.NewRequest{FileIDs: []int64{f.ID}})
	team, err := r.svc.Upload(ctx, r.plumber, domain.UploadFile{Name: "receipt.png", Data: pngBytes})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Comment(ctx, r.plumber, req.ID, "receipt", false, []int64{team.ID}, actor(r.plumber)); err != nil {
		t.Fatal(err)
	}
	open := func(u domain.User, name string) error {
		_, rc, err := r.svc.OpenFile(ctx, u, req.ID, name)
		if err == nil {
			_, _ = io.ReadAll(rc)
			_ = rc.Close()
		}
		return err
	}
	if err := open(r.a, f.StoredName); err != nil {
		t.Fatalf("author opens the photo: %v", err)
	}
	if err := open(r.a, team.StoredName); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("resident opens the team's receipt: %v", err)
	}
	if err := open(r.plumber, team.StoredName); err != nil {
		t.Fatalf("team opens the receipt: %v", err)
	}
	if err := open(r.b, f.StoredName); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("neighbour opens the photo: %v", err)
	}
	// An upload nobody takes goes after a day: the file store cleans it like any other.
	stray, err := r.svc.Upload(ctx, r.b, domain.UploadFile{Name: "x.png", Data: pngBytes})
	if err != nil {
		t.Fatal(err)
	}
	r.clock.Advance(25 * 60 * 60 * 1e9)
	files := &domain.FileService{R: r.r, Now: r.clock.Now, Store: r.svc.Store}
	if n, err := files.CleanUploads(ctx); err != nil || n != 1 {
		t.Fatalf("cleaned %d, %v", n, err)
	}
	if _, err := r.r.Requests.FileByName(ctx, stray.StoredName); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("stray upload still there: %v", err)
	}
}

func TestRequestCatalogChecks(t *testing.T) {
	r := newReqEnv(t)
	for i, c := range []domain.RequestCategory{{Name: ""}, {Name: "x", Icon: "unicorn"}, {Name: "x", TeamRoleIDs: []int64{999}},
		{Name: "x", DefaultUrgencyID: new(int64)}} {
		if _, err := r.svc.SaveCategory(ctx, c, domain.Actor{}); !errors.As(err, new(*domain.ValidationError)) {
			t.Errorf("category %d: %v", i, err)
		}
	}
	if _, err := r.svc.SaveUrgency(ctx, domain.RequestUrgency{Name: "x", Color: "pink"}, domain.Actor{}); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("pink urgency = %v", err)
	}
	if err := domain.BasicProcess.Validate(); err != nil {
		t.Fatalf("Basic: %v", err)
	}
	// "limbo" has no way out: a "*" edge would rescue it, so this process has none.
	name := map[string]string{"en": "x"}
	broken := domain.Process{
		Nodes: []domain.ProcessNode{{ID: "new", Kind: domain.NodeStart, Name: name}, {ID: "limbo", Name: name}, {ID: "done", Kind: domain.NodeFinal, Name: name}},
		Edges: []domain.ProcessEdge{
			{ID: "go", From: "new", To: "limbo", Who: []string{"author"}, Label: name},
			{ID: "end", From: "new", To: "done", Who: []string{"author"}, Label: name},
		},
	}
	if err := broken.Validate(); err == nil {
		t.Fatal("a node that can't reach a final one passed")
	}
}

func TestRequestEraseAuthor(t *testing.T) {
	r := newReqEnv(t)
	req := r.file(r.a, domain.NewRequest{Text: "my phone is 050 111 22 33"})
	if err := r.svc.EraseAuthor(ctx, r.a.ID); err != nil {
		t.Fatal(err)
	}
	v := r.view(r.dispatcher, req.ID)
	for _, e := range v.Entries {
		if e.AuthorUserID != nil && *e.AuthorUserID == r.a.ID && (e.Text != "" || e.ErasedAt == nil) {
			t.Fatalf("erased author's entry = %+v", e)
		}
	}
}

func TestRequestIntakeForResident(t *testing.T) {
	r := newReqEnv(t)
	flat := r.apt(r.house, 1)
	// The dispatcher sees the flat's residents; without people.contacts their phones are masked.
	ps, err := r.svc.PremisePeople(ctx, r.dispatcher, flat)
	if err != nil || len(ps) != 1 || ps[0].ID != r.a.ID || ps[0].Phone == r.a.Phone || ps[0].Status.ID == 0 {
		t.Fatalf("people = %+v, %v", ps, err)
	}
	if _, err := r.svc.PremisePeople(ctx, r.a, flat); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("a resident listed a flat's people: %v", err)
	}
	// Filed for that resident with their own name and phone: the request keeps no copy of them.
	d := r.file(r.dispatcher, domain.NewRequest{Scope: domain.RequestScopePremise, PremiseID: flat, OnBehalfUserID: r.a.ID,
		CallerName: strings.TrimSpace(r.a.FirstName + " " + r.a.LastName), CallerPhone: r.a.Phone})
	if d.OnBehalfUserID == nil || *d.OnBehalfUserID != r.a.ID || d.CallerName != "" || d.CallerPhone != "" {
		t.Fatalf("request = %+v", d)
	}
	if v := r.view(r.dispatcher, d.ID); v.OnBehalfPhone == "" || v.OnBehalfPhone == r.a.Phone {
		t.Fatalf("the dispatcher sees the resident's phone as %q", v.OnBehalfPhone)
	}
	// A relative calling from another number: the number they called from is kept.
	d = r.file(r.dispatcher, domain.NewRequest{Scope: domain.RequestScopePremise, PremiseID: flat, OnBehalfUserID: r.a.ID,
		CallerPhone: "050 999 88 77"})
	if d.CallerPhone != "+380509998877" {
		t.Fatalf("caller phone = %q", d.CallerPhone)
	}
}
