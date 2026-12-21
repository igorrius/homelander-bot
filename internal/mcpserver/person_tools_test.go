package mcpserver_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestMCPPersonMerge: with the personal scope an agent proposes a merge by two phones; the answer never names the
// people, the agent can't read the preview, and applying in the panel merges.
func TestMCPPersonMerge(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read personal", nil))
	prim := e.mkPerson("+380501234511")
	dup := e.mkUser("+380501234522", func(u *domain.User) { u.FirstName, u.LastName = "Petro", "Dubl" })

	if res := call(t, s, "person_merge", map[string]any{"from_phone": "nope", "into_phone": prim.Phone}); !res.IsError {
		t.Errorf("bad phone = %s", text(res))
	}
	res := call(t, s, "person_merge", map[string]any{"from_phone": dup.Phone, "into_phone": prim.Phone})
	if res.IsError {
		t.Fatalf("person_merge = %s", text(res))
	}
	body := text(res)
	if leaks(body, prim) != nil || strings.Contains(body, "Petro") || strings.Contains(body, "1234522") {
		t.Errorf("the answer names people: %s", body)
	}
	var out struct {
		Proposal struct {
			ID int64 `json:"id"`
		} `json:"proposal"`
	}
	if err := json.Unmarshal([]byte(body), &out); err != nil || out.Proposal.ID == 0 {
		t.Fatalf("answer = %s", body)
	}
	got := text(call(t, s, "proposal_get", map[string]any{"id": out.Proposal.ID}))
	if strings.Contains(got, "Petro") || strings.Contains(got, "\"report\"") {
		t.Errorf("proposal_get shows the preview: %s", got)
	}
	e.applyProposal(out.Proposal.ID)
	if u, _ := e.r.Users.Get(ctx, dup.ID); u.MergedInto == nil || *u.MergedInto != prim.ID {
		t.Errorf("not merged: %+v", u)
	}
	// Without the personal scope the tool is not offered.
	if names := e.toolNames(e.tokenWith(e.admin, "read", nil)); strings.Contains(strings.Join(names, ","), "person_merge") {
		t.Error("person_merge offered without personal")
	}
}
