package domain_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func nm(s string) map[string]string { return map[string]string{"en": s} }

// costProcess is Basic with a cost step: a cost over 5000 waits for two approvals by the board, a smaller one goes
// straight on.
func costProcess() domain.Process {
	p := clone(domain.BasicProcess)
	p.Nodes = append(p.Nodes, domain.ProcessNode{ID: "approval", Name: nm("Cost approval")})
	p.Edges = append(p.Edges,
		domain.ProcessEdge{ID: "estimate", From: "in_work", To: "approval", Who: []string{"assignee"}, Label: nm("Ask for approval"),
			Require: []domain.ProcessField{{Key: "cost", Type: domain.PFieldNumber, Required: true}},
			When:    []domain.ProcessCondition{{Field: "cost", Op: domain.CondUnset}}},
		domain.ProcessEdge{ID: "approve", From: "approval", To: "in_work", Label: nm("Approve"),
			Approvals: &domain.ProcessApprovals{Who: []string{"role:board"}, Count: 2}},
		domain.ProcessEdge{ID: "big", From: "in_work", To: "done", Who: []string{"assignee"}, Label: nm("Done (big)"),
			When: []domain.ProcessCondition{{Field: "cost", Op: domain.CondGt, Value: "5000"}}},
	)
	return p
}

func clone(p domain.Process) domain.Process {
	b, _ := json.Marshal(p)
	var out domain.Process
	_ = json.Unmarshal(b, &out)
	return out
}

func problemCodes(ps []domain.ProcessProblem) []string {
	out := []string{}
	for _, p := range ps {
		out = append(out, p.Node+p.Edge+"/"+p.Field+":"+p.Code)
	}
	return out
}

func TestProcessProblems(t *testing.T) {
	if err := domain.BasicProcess.Validate(); err != nil {
		t.Fatalf("basic: %v", err)
	}
	if err := costProcess().Validate(); err != nil {
		t.Fatalf("cost: %v", err)
	}
	cases := map[string]struct {
		edit func(p *domain.Process)
		want string
	}{
		"no start":           {func(p *domain.Process) { p.Nodes[0].Kind = "" }, "/:one_start"},
		"risky":              {func(p *domain.Process) { p.Edges[0].Who = []string{"permission:requests.manage"} }, "accept/:risky_permission"},
		"unknown permission": {func(p *domain.Process) { p.Edges[0].Who = []string{"permission:nope"} }, "accept/:unknown_permission"},
		"select without options": {func(p *domain.Process) {
			p.Edges[1].Require = []domain.ProcessField{{Key: "kind", Type: domain.PFieldSelect}}
		}, "start/kind:bad_options"},
		"condition on nothing": {func(p *domain.Process) {
			p.Edges[1].When = []domain.ProcessCondition{{Field: "ghost", Op: domain.CondSet}}
		}, "start/ghost:unknown_condition_field"},
		"vote with who": {func(p *domain.Process) {
			p.Edges[1].Approvals = &domain.ProcessApprovals{Who: []string{"assignee"}, Count: 1}
		}, "start/:approvals_alone"},
		"dead end": {func(p *domain.Process) {
			p.Nodes = append(p.Nodes, domain.ProcessNode{ID: "limbo", Name: nm("Limbo")})
			p.Edges = append(p.Edges, domain.ProcessEdge{ID: "lost", From: "done", To: "limbo", Who: []string{"assignee"}, Label: nm("Lose")})
			p.Edges[4].From = "accepted" // "*" would give limbo a way out
		}, "limbo/:no_way_out"},
	}
	for name, c := range cases {
		p := clone(domain.BasicProcess)
		c.edit(&p)
		var pe *domain.ProcessError
		if err := p.Validate(); !errors.As(err, &pe) || !slices.Contains(problemCodes(pe.Problems), c.want) {
			t.Errorf("%s: %v, want %s", name, err, c.want)
		}
	}
}

func TestProcessVersionsAndMigration(t *testing.T) {
	r := newReqEnv(t)
	r.mkRole("board", domain.PermRequestsApprove)
	sys := domain.Actor{}
	old := r.file(r.a, domain.NewRequest{})
	if old.Process != "basic" || old.ProcessVersion != 1 {
		t.Fatalf("old = %s v%d", old.Process, old.ProcessVersion)
	}
	// The draft names an unknown role: saved, with its problem; publishing it is refused.
	draft := costProcess()
	draft.Edges[len(draft.Edges)-2].Approvals.Who = []string{"role:ghosts"}
	_, problems, err := r.svc.SaveProcessDraft(ctx, "basic", nil, draft, sys)
	if err != nil || !slices.Contains(problemCodes(problems), "approve/:unknown_role") {
		t.Fatalf("draft = %v %v", problems, err)
	}
	if _, err := r.svc.PublishProcess(ctx, "basic", domain.ProcessPublishInput{}, sys); !errors.As(err, new(*domain.ProcessError)) {
		t.Fatalf("publish broken = %v", err)
	}
	if _, problems, err = r.svc.SaveProcessDraft(ctx, "basic", nil, costProcess(), sys); err != nil || len(problems) != 0 {
		t.Fatalf("draft = %v %v", problems, err)
	}
	// Without migrate, the open request finishes on version 1; new ones start on version 2.
	if p, err := r.svc.PublishProcess(ctx, "basic", domain.ProcessPublishInput{}, sys); err != nil || p.Version != 2 {
		t.Fatalf("publish = %v %v", p.Version, err)
	}
	if got := r.view(r.dispatcher, old.ID); got.ProcessVersion != 1 || got.Process.Version != 1 {
		t.Fatalf("old after publish = v%d", got.ProcessVersion)
	}
	fresh := r.file(r.a, domain.NewRequest{})
	if fresh.ProcessVersion != 2 {
		t.Fatalf("fresh = v%d", fresh.ProcessVersion)
	}
	// Version 3 drops "accepted": migrating needs a mapping for the requests standing on it.
	if _, err := r.svc.Transition(ctx, r.dispatcher, old.ID, "accept", domain.TransitionInput{Assignees: []int64{r.plumber.ID}}, actor(r.dispatcher)); err != nil {
		t.Fatal(err)
	}
	v3 := costProcess()
	v3.Nodes = slices.DeleteFunc(v3.Nodes, func(n domain.ProcessNode) bool { return n.ID == "accepted" })
	v3.Edges = slices.DeleteFunc(v3.Edges, func(e domain.ProcessEdge) bool { return e.ID == "start" })
	v3.Edges[0].To = "in_work"
	if _, problems, err = r.svc.SaveProcessDraft(ctx, "basic", nil, v3, sys); err != nil || len(problems) != 0 {
		t.Fatalf("v3 draft = %v %v", problems, err)
	}
	pv, err := r.svc.PublishPreview(ctx, "basic")
	if err != nil || pv.Version != 3 || !slices.ContainsFunc(pv.Open, func(o domain.ProcessOpenNode) bool {
		return o.State == "accepted" && o.Version == 1 && o.Missing
	}) {
		t.Fatalf("preview = %+v %v", pv, err)
	}
	var ve *domain.ValidationError
	if _, err := r.svc.PublishProcess(ctx, "basic", domain.ProcessPublishInput{Migrate: true}, sys); !errors.As(err, &ve) || ve.Fields["mapping.accepted"] != "required" {
		t.Fatalf("publish without mapping = %v", err)
	}
	if _, err := r.svc.PublishProcess(ctx, "basic", domain.ProcessPublishInput{Migrate: true,
		Mapping: map[string]string{"accepted": "in_work"}}, sys); err != nil {
		t.Fatal(err)
	}
	if got := r.view(r.dispatcher, old.ID); got.ProcessVersion != 3 || got.State != "in_work" {
		t.Fatalf("migrated = v%d %s", got.ProcessVersion, got.State)
	}
	if got := r.view(r.dispatcher, fresh.ID); got.ProcessVersion != 3 || got.State != "new" {
		t.Fatalf("fresh migrated = v%d %s", got.ProcessVersion, got.State)
	}
	// The resident never sees the migration entry.
	for _, e := range r.view(r.a, old.ID).Entries {
		if e.Kind == domain.EntrySystem && e.Data["process_version"] != nil {
			t.Fatal("resident sees the migration")
		}
	}
	// Basic can't be deleted; a new process can be, until it is used.
	if err := r.svc.DeleteProcess(ctx, "basic", sys); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("delete basic = %v", err)
	}
	info, _, err := r.svc.SaveProcessDraft(ctx, "", nm("Lifts"), costProcess(), sys)
	if err != nil || info.Key != "process-2" || info.Published != nil {
		t.Fatalf("new = %+v %v", info, err)
	}
	if _, err := r.svc.SaveCategory(ctx, domain.RequestCategory{ID: r.cat.ID, Name: r.cat.Name, Process: "process-2",
		TeamRoleIDs: r.cat.TeamRoleIDs, ResidentsMayFile: true}, sys); !errors.As(err, new(*domain.ValidationError)) {
		t.Fatalf("category on an unpublished process = %v", err)
	}
	if err := r.svc.DeleteProcess(ctx, "process-2", sys); err != nil {
		t.Fatal(err)
	}
}

func TestProcessFieldsConditionsApprovals(t *testing.T) {
	r := newReqEnv(t)
	r.mkRole("board", domain.PermRequestsApprove)
	board1 := r.get(r.mkUser("+380500000021", holding("board", "plumbers")).ID)
	board2 := r.get(r.mkUser("+380500000022", holding("board", "plumbers")).ID)
	sys := domain.Actor{}
	if _, _, err := r.svc.SaveProcessDraft(ctx, "basic", nil, costProcess(), sys); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.PublishProcess(ctx, "basic", domain.ProcessPublishInput{}, sys); err != nil {
		t.Fatal(err)
	}
	req := r.file(r.a, domain.NewRequest{})
	take := func(u domain.User, edge string, in domain.TransitionInput) error {
		_, err := r.svc.Transition(ctx, u, req.ID, edge, in, actor(u))
		return err
	}
	if err := take(r.dispatcher, "accept", domain.TransitionInput{Assignees: []int64{r.plumber.ID}}); err != nil {
		t.Fatal(err)
	}
	if err := take(r.plumber, "start", domain.TransitionInput{}); err != nil {
		t.Fatal(err)
	}
	// "big" needs a cost over 5000: not offered yet, and refused.
	edges := func(u domain.User) []string {
		out := []string{}
		for _, e := range r.view(u, req.ID).Edges {
			out = append(out, e.ID)
		}
		return out
	}
	if got := edges(r.plumber); slices.Contains(got, "big") || !slices.Contains(got, "estimate") {
		t.Fatalf("edges = %v", got)
	}
	if err := take(r.plumber, "big", domain.TransitionInput{}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("big early = %v", err)
	}
	var ve *domain.ValidationError
	if err := take(r.plumber, "estimate", domain.TransitionInput{Values: map[string]string{"cost": "lots"}}); !errors.As(err, &ve) || ve.Fields["cost"] != "invalid" {
		t.Fatalf("bad cost = %v", err)
	}
	if err := take(r.plumber, "estimate", domain.TransitionInput{Values: map[string]string{"cost": "8000"}}); err != nil {
		t.Fatal(err)
	}
	v := r.view(r.dispatcher, req.ID)
	if v.State != "approval" || v.Fields["cost"] != "8000" || len(v.Approvals) != 1 || v.Approvals[0].Need != 2 {
		t.Fatalf("view = %s %v %+v", v.State, v.Fields, v.Approvals)
	}
	// The vote is not an edge anyone presses; the requester and the dispatcher don't vote; a resident doesn't see it.
	if err := take(r.dispatcher, "approve", domain.TransitionInput{}); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("approve as an edge = %v", err)
	}
	if _, err := r.svc.Vote(ctx, r.dispatcher, req.ID, "approve", true, "", actor(r.dispatcher)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("dispatcher votes = %v", err)
	}
	if len(r.view(r.a, req.ID).Approvals) != 0 {
		t.Fatal("resident sees the vote")
	}
	// A manual move can't skip the vote.
	if _, err := r.svc.Move(ctx, r.dispatcher, req.ID, "in_work", "skip", false, actor(r.dispatcher)); !errors.As(err, &ve) {
		t.Fatalf("skip = %v", err)
	}
	// One rejection sends it back where it came from; the next round starts empty.
	if _, err := r.svc.Vote(ctx, board1, req.ID, "approve", false, "", actor(board1)); !errors.As(err, &ve) {
		t.Fatalf("reject without a reason = %v", err)
	}
	if _, err := r.svc.Vote(ctx, board1, req.ID, "approve", false, "Too much", actor(board1)); err != nil {
		t.Fatal(err)
	}
	if v := r.view(r.dispatcher, req.ID); v.State != "in_work" {
		t.Fatalf("after reject = %s", v.State)
	}
	// With a cost set, "estimate" is gone (cost unset) and "big" is offered.
	if got := edges(r.plumber); slices.Contains(got, "estimate") || !slices.Contains(got, "big") {
		t.Fatalf("edges after cost = %v", got)
	}
	if _, err := r.svc.Move(ctx, r.dispatcher, req.ID, "approval", "again", false, actor(r.dispatcher)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Vote(ctx, board1, req.ID, "approve", true, "", actor(board1)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Vote(ctx, board1, req.ID, "approve", true, "", actor(board1)); !errors.Is(err, domain.ErrConflict) {
		t.Fatalf("second vote = %v", err)
	}
	if v := r.view(board2, req.ID); v.State != "approval" || len(v.Approvals[0].Approved) != 1 || !v.Approvals[0].CanVote {
		t.Fatalf("after one = %s %+v", v.State, v.Approvals)
	}
	if _, err := r.svc.Vote(ctx, board2, req.ID, "approve", true, "OK", actor(board2)); err != nil {
		t.Fatal(err)
	}
	if v := r.view(r.dispatcher, req.ID); v.State != "in_work" {
		t.Fatalf("after two = %s", v.State)
	}
}

// A graph given to be saved often shares its lists with the built-in process, which every request reads.
func TestSaveProcessDraftLeavesTheGivenGraph(t *testing.T) {
	r := newReqEnv(t)
	g := clone(domain.BasicProcess)
	g.Nodes[0].ID = " " + g.Nodes[0].ID
	g.Edges[0].ID += " "
	want := clone(g)
	if _, _, err := r.svc.SaveProcessDraft(ctx, "basic", nil, g, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(g, want) {
		t.Errorf("the given graph was changed: %+v", g)
	}
}
