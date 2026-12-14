package httpapi_test

import (
	"encoding/json"
	"strconv"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestAdminProposals(t *testing.T) {
	e, tok := adminEnv(t)
	agentAdmin := e.mkUser("+380500000097", admin)
	vis := domain.VisAdmins
	text := domain.DataText
	if _, err := e.api.Data.Create(ctx, domain.DataInput{Key: "board", Kind: domain.DataValue, Visibility: &vis, ValueType: &text,
		Value: json.RawMessage(`"x"`)}, domain.Actor{UserID: &agentAdmin.ID}); err != nil {
		t.Fatal(err)
	}
	agent := domain.Actor{UserID: &agentAdmin.ID, Via: domain.ViaMCP, Client: "Claude"}
	pr, err := e.api.Proposals.Propose(ctx, domain.ProposalDataVisibility, "data:board",
		domain.DataVisibilityPayload{Key: "board", Visibility: domain.VisPublic}, "home page", agent)
	if err != nil {
		t.Fatal(err)
	}
	id := strconv.FormatInt(pr.ID, 10)

	if v := e.do("GET", "/api/v1/admin/summary", nil, tok, "").json(); v["pendingProposals"] != float64(1) {
		t.Errorf("summary = %v", v)
	}
	list, total := items(t, e.do("GET", "/api/v1/admin/proposals?status=pending", nil, tok, ""))
	if total != 1 || list[0].(map[string]any)["agent"] != "Claude" {
		t.Fatalf("list = %v", list)
	}
	got := e.do("GET", "/api/v1/admin/proposals/"+id, nil, tok, "").json()["proposal"].(map[string]any)
	if got["status"] != "pending" || got["note"] != "home page" || got["preview"].(map[string]any)["to"] != "public" ||
		got["user"].(map[string]any)["id"] != float64(agentAdmin.ID) {
		t.Fatalf("detail = %v", got)
	}
	hash := got["previewHash"].(string)

	// The item changed meanwhile: 409 with the new preview, nothing applied.
	res := domain.VisResidents
	if _, err := e.api.Data.Patch(ctx, "board", domain.DataInput{Visibility: &res}, domain.Actor{UserID: &agentAdmin.ID}); err != nil {
		t.Fatal(err)
	}
	r := e.do("POST", "/api/v1/admin/proposals/"+id+"/apply", map[string]any{"previewHash": hash}, tok, "")
	if r.Code != 409 || r.errCode() != "proposal_changed" {
		t.Fatalf("stale apply = %d %s", r.Code, r.Body)
	}
	fresh := r.json()["proposal"].(map[string]any)
	if fresh["preview"].(map[string]any)["from"] != "residents" {
		t.Errorf("fresh preview = %v", fresh)
	}
	r = e.do("POST", "/api/v1/admin/proposals/"+id+"/apply", map[string]any{"previewHash": fresh["previewHash"]}, tok, "")
	if r.Code != 200 || r.json()["proposal"].(map[string]any)["status"] != "applied" {
		t.Fatalf("apply = %d %s", r.Code, r.Body)
	}
	if v, _ := e.api.Data.Get(ctx, "board"); v.Item.Visibility != domain.VisPublic {
		t.Errorf("visibility = %s", v.Item.Visibility)
	}
	// Decided: rejecting is a conflict that still shows the proposal.
	r = e.do("POST", "/api/v1/admin/proposals/"+id+"/reject", map[string]any{"comment": "no"}, tok, "")
	if r.Code != 409 || r.errCode() != "proposal_applied" {
		t.Errorf("reject applied = %d %s", r.Code, r.Body)
	}

	// Reject with a comment.
	del, err := e.api.Proposals.Propose(ctx, domain.ProposalDataDelete, "data:board", domain.DataDeletePayload{Key: "board"}, "", agent)
	if err != nil {
		t.Fatal(err)
	}
	r = e.do("POST", "/api/v1/admin/proposals/"+strconv.FormatInt(del.ID, 10)+"/reject", map[string]any{"comment": "keep it"}, tok, "")
	if p := r.json()["proposal"].(map[string]any); r.Code != 200 || p["status"] != "rejected" || p["comment"] != "keep it" {
		t.Errorf("reject = %d %s", r.Code, r.Body)
	}
	if r := e.do("GET", "/api/v1/admin/proposals/999", nil, tok, ""); r.Code != 404 {
		t.Errorf("missing = %d", r.Code)
	}
}

// TestProposalsByKind: proposals are seen, applied and rejected by whoever holds their kind's permission (R11); the
// routes are open to every role, the service decides per kind.
func TestProposalsByKind(t *testing.T) {
	e, adminTok := adminEnv(t)
	agentAdmin := e.mkUser("+380500000097", admin)
	agent := domain.Actor{UserID: &agentAdmin.ID, Via: domain.ViaMCP, Client: "Claude"}
	vis, text := domain.VisAdmins, domain.DataText
	if _, err := e.api.Data.Create(ctx, domain.DataInput{Key: "board", Kind: domain.DataValue, Visibility: &vis, ValueType: &text,
		Value: json.RawMessage(`"x"`)}, domain.Actor{UserID: &agentAdmin.ID}); err != nil {
		t.Fatal(err)
	}
	dataP, err := e.api.Proposals.Propose(ctx, domain.ProposalDataVisibility, "data:board",
		domain.DataVisibilityPayload{Key: "board", Visibility: domain.VisPublic}, "", agent)
	if err != nil {
		t.Fatal(err)
	}
	premise := e.apt(e.house, 9)
	stockP, err := e.api.Proposals.Propose(ctx, domain.ProposalStockPremiseDelete, "premise:9",
		domain.StockPremiseDeletePayload{PremiseID: premise}, "", agent)
	if err != nil {
		t.Fatal(err)
	}
	// Kinds whose services this env does not plug in are stored as they are: the check comes before the kind runs.
	raw := func(kind string) domain.Proposal {
		p := domain.Proposal{Kind: kind, Target: kind, Payload: json.RawMessage(`{}`), Preview: json.RawMessage(`{}`),
			Status: domain.ProposalPending, UserID: agentAdmin.ID, Client: "Claude", Created: e.now}
		if err := e.r.Proposals.Create(ctx, &p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	moduleP, questP := raw(domain.ProposalModuleDisable), raw(domain.ProposalQuestionnairePublish)
	path := func(p domain.Proposal, action string) string {
		s := "/api/v1/admin/proposals/" + strconv.FormatInt(p.ID, 10)
		if action != "" {
			s += "/" + action
		}
		return s
	}
	kinds := func(tok string) []string {
		t.Helper()
		list, total := items(t, e.do("GET", "/api/v1/admin/proposals", nil, tok, ""))
		out := []string{}
		for _, x := range list {
			out = append(out, x.(map[string]any)["kind"].(string))
		}
		if int(total) != len(out) {
			t.Errorf("total %v, items %v", total, out)
		}
		return out
	}
	hash := func(p domain.Proposal, tok string) string {
		t.Helper()
		r := e.do("GET", path(p, ""), nil, tok, "")
		if r.Code != 200 {
			t.Fatalf("get %s = %d %s", p.Kind, r.Code, r.Body)
		}
		return r.json()["proposal"].(map[string]any)["previewHash"].(string)
	}
	// A proposal of a kind the person may not decide is not found, as GET answers: its existence is not told.
	hidden := func(who string, r resp) {
		t.Helper()
		if r.Code != 404 || r.errCode() != "not_found" {
			t.Errorf("%s = %d %s, want 404 not_found", who, r.Code, r.Body)
		}
	}
	pending := func(tok string) float64 {
		t.Helper()
		r := e.do("GET", "/api/v1/admin/summary", nil, tok, "")
		if r.Code != 200 {
			t.Fatalf("summary = %d %s", r.Code, r.Body)
		}
		return r.json()["pendingProposals"].(float64)
	}

	_, modsTok := e.holder("+380500000002", e.withRole("modules", domain.PermModulesManage))
	_, stockTok := e.holder("+380500000003", e.withRole("stock", domain.PermStockManage))

	// The summary counts only the kinds each person decides.
	if m, s, a := pending(modsTok), pending(stockTok), pending(adminTok); m != 1 || s != 1 || a != 4 {
		t.Errorf("pending proposals: modules %v, stock %v, administrator %v", m, s, a)
	}

	// A modules-only role: sees and decides module proposals only.
	if got := kinds(modsTok); len(got) != 1 || got[0] != domain.ProposalModuleDisable {
		t.Errorf("modules list = %v", got)
	}
	for _, p := range []domain.Proposal{stockP, dataP, questP} {
		if r := e.do("GET", path(p, ""), nil, modsTok, ""); r.Code != 404 {
			t.Errorf("modules get %s = %d", p.Kind, r.Code)
		}
		hidden("modules apply "+p.Kind, e.do("POST", path(p, "apply"), map[string]any{"previewHash": domain.PreviewHash(p.Preview)}, modsTok, ""))
		hidden("modules reject "+p.Kind, e.do("POST", path(p, "reject"), map[string]any{"comment": "no"}, modsTok, ""))
	}
	if r := e.do("GET", path(moduleP, ""), nil, modsTok, ""); r.Code != 200 {
		t.Errorf("modules get module = %d %s", r.Code, r.Body)
	}

	// A stock-only role: sees stock proposals, applies them, and may not touch a module one.
	if got := kinds(stockTok); len(got) != 1 || got[0] != domain.ProposalStockPremiseDelete {
		t.Errorf("stock list = %v", got)
	}
	if r := e.do("GET", path(moduleP, ""), nil, stockTok, ""); r.Code != 404 {
		t.Errorf("stock get module = %d", r.Code)
	}
	hidden("stock apply module", e.do("POST", path(moduleP, "apply"), map[string]any{"previewHash": domain.PreviewHash(moduleP.Preview)}, stockTok, ""))
	hidden("stock reject module", e.do("POST", path(moduleP, "reject"), map[string]any{}, stockTok, ""))
	r := e.do("POST", path(stockP, "apply"), map[string]any{"previewHash": hash(stockP, stockTok)}, stockTok, "")
	if r.Code != 200 || r.json()["proposal"].(map[string]any)["status"] != "applied" {
		t.Fatalf("stock apply = %d %s", r.Code, r.Body)
	}
	if _, err := e.r.Premises.Get(ctx, premise); err == nil {
		t.Error("premise still there")
	}
	// Decided proposals of other kinds stay hidden: not found, not the 409 that shows the proposal.
	hidden("modules reject applied stock", e.do("POST", path(stockP, "reject"), map[string]any{}, modsTok, ""))

	// The Administrator sees and decides every kind.
	if got := kinds(adminTok); len(got) != 4 {
		t.Errorf("administrator list = %v", got)
	}
	r = e.do("POST", path(dataP, "apply"), map[string]any{"previewHash": hash(dataP, adminTok)}, adminTok, "")
	if r.Code != 200 {
		t.Errorf("administrator apply data = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", path(questP, "reject"), map[string]any{"comment": "later"}, adminTok, "")
	if r.Code != 200 || r.json()["proposal"].(map[string]any)["status"] != "rejected" {
		t.Errorf("administrator reject questionnaire = %d %s", r.Code, r.Body)
	}
}
