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
