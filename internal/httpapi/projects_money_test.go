package httpapi_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// moneyRig is the project rig, published, with its stage collecting (target 1 000, equal suggestion) and
// two residents of flat 1 (resident, flatmate) and one of flat 2.
type moneyRig struct {
	*projectRig
	home, flatmate, two string
}

func newMoneyRig(t *testing.T) *moneyRig {
	rg := &moneyRig{projectRig: newProjectRig(t)}
	rg.publish()
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"collectionOn": true}, rg.lead, ""); r.Code != 200 {
		t.Fatalf("collection on = %d %s", r.Code, r.Body)
	}
	if r := rg.do("PATCH", rg.cab(fmt.Sprintf("/stages/%d", rg.stage)), map[string]any{"collectionOpen": true, "target": 100000, "suggest": "equal"},
		rg.lead, ""); r.Code != 200 {
		t.Fatalf("open collection = %d %s", r.Code, r.Body)
	}
	live := func(phone string, flat int) string {
		u := rg.mkUser(phone)
		if err := rg.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: rg.apt(rg.house, flat), StatusID: rg.owner.ID}); err != nil {
			t.Fatal(err)
		}
		return rg.login(u)
	}
	rg.home, rg.flatmate, rg.two = live("+380500000011", 1), live("+380500000012", 1), live("+380500000013", 2)
	return rg
}

func (rg *moneyRig) contrib(s string) string { return rg.cab("/contributions" + s) }

// adminContrib is the admin panel's route to the same contributions.
func (rg *moneyRig) adminContrib(s string) string { return rg.path("/contributions" + s) }

func TestContributeFromTheCabinet(t *testing.T) {
	rg := newMoneyRig(t)
	r := rg.do("POST", rg.cab("/contribute"), map[string]any{"amount": 12345, "way": "jar", "note": "for the poles"}, rg.home, "")
	if r.Code != 201 {
		t.Fatalf("contribute = %d %s", r.Code, r.Body)
	}
	p := r.json()
	subs := p["mySubmissions"].([]any)
	mine := p["mine"].([]any)[0].(map[string]any)
	if len(subs) != 1 || subs[0].(map[string]any)["state"] != "pending" || mine["suggested"].(float64) != 10000 || mine["contributed"].(float64) != 0 {
		t.Fatalf("after contributing: subs %v mine %v", subs, mine)
	}
	if p["openCollection"].(map[string]any)["title"] != "Poles" || p["can"].(map[string]any)["contribute"] != true {
		t.Errorf("open collection = %v can %v", p["openCollection"], p["can"])
	}
	cid := int64(subs[0].(map[string]any)["id"].(float64))

	// A flatmate, another resident and a Work-only member see nothing of it.
	for name, tok := range map[string]string{"flatmate": rg.flatmate, "two": rg.two, "work": rg.work} {
		r := rg.do("GET", rg.cab(""), nil, tok, "")
		body := r.Body.String()
		if r.Code != 200 || strings.Contains(body, "12345") || strings.Contains(body, "for the poles") || strings.Contains(body, `"pending"`) {
			t.Errorf("%s sees the pending contribution: %s", name, body)
		}
	}
	// The team does.
	r = rg.do("GET", rg.cab(""), nil, rg.money, "")
	if tot := r.json()["totals"].(map[string]any); tot["pending"].(map[string]any)["amount"].(float64) != 12345 {
		t.Errorf("team totals = %v", tot)
	}
	// Only the resident withdraws.
	if r := rg.do("POST", rg.contrib(fmt.Sprintf("/%d/withdraw", cid)), nil, rg.flatmate, ""); r.Code != 404 {
		t.Errorf("flatmate withdraw = %d", r.Code)
	}
	if r := rg.do("POST", rg.contrib(fmt.Sprintf("/%d/withdraw", cid)), nil, rg.home, ""); r.Code != 200 || len(r.json()["mySubmissions"].([]any)) != 0 {
		t.Errorf("withdraw = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", rg.contrib(fmt.Sprintf("/%d/confirm", cid)), nil, rg.money, ""); r.Code != 409 || !strings.Contains(r.Body.String(), "contribution_not_pending") {
		t.Errorf("confirm withdrawn = %d %s", r.Code, r.Body)
	}
	// Someone else's flat; not a resident; validation.
	if r := rg.do("POST", rg.cab("/contribute"), map[string]any{"amount": 100, "way": "jar", "premiseId": rg.apt(rg.house, 2)}, rg.home, ""); r.Code != 422 {
		t.Errorf("someone else's flat = %d", r.Code)
	}
	if r := rg.do("POST", rg.cab("/contribute"), map[string]any{"amount": 100, "way": "jar"}, rg.resident, ""); r.Code != 422 {
		t.Errorf("a resident without a home = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", rg.cab("/contribute"), map[string]any{"amount": -1, "way": "card"}, rg.home, ""); r.Code != 422 {
		t.Errorf("bad input = %d", r.Code)
	}
}

func TestContributionEndpointsPermissions(t *testing.T) {
	rg := newMoneyRig(t)
	flat3 := rg.apt(rg.house, 3)
	r := rg.do("POST", rg.cab("/contribute"), map[string]any{"amount": 500, "way": "cash"}, rg.home, "")
	if r.Code != 201 {
		t.Fatal(r.Body)
	}
	pending := int64(r.json()["mySubmissions"].([]any)[0].(map[string]any)["id"].(float64))
	r = rg.do("POST", rg.adminContrib(""), map[string]any{"premiseId": flat3, "amount": 700, "way": "cash"}, rg.admin, "")
	if r.Code != 201 || r.json()["state"] != "confirmed" || r.json()["premise"].(map[string]any)["number"] != "3" {
		t.Fatalf("record = %d %s", r.Code, r.Body)
	}
	confirmed := int64(r.json()["id"].(float64))

	type call struct {
		name, method, path string
		body               any
	}
	read := []call{
		{"list", "GET", rg.contrib(""), nil},
		{"history", "GET", rg.contrib(fmt.Sprintf("/%d", confirmed)), nil},
	}
	write := []call{
		{"record", "POST", rg.contrib(""), map[string]any{"otherName": "Sponsor", "amount": 100, "way": "other"}},
		{"edit", "PATCH", rg.contrib(fmt.Sprintf("/%d", confirmed)), map[string]any{"premiseId": flat3, "amount": 701, "way": "cash", "reason": "typo"}},
		{"reject", "POST", rg.contrib(fmt.Sprintf("/%d/reject", pending)), map[string]any{"reason": "no"}},
	}
	for _, who := range []struct {
		name        string
		tok         string
		read, write int
	}{
		{"resident", rg.home, 403, 403},
		{"work", rg.work, 403, 403},
		{"other project's lead", rg.outsider, 403, 403},
		// In the cabinet an admin outside the team is a resident (owner, 2026-12-03).
		{"admin in the cabinet", rg.admin, 403, 403},
	} {
		for _, c := range append(read, write...) {
			want := who.write
			if c.method == "GET" {
				want = who.read
			}
			if r := rg.do(c.method, c.path, c.body, who.tok, ""); r.Code != want {
				t.Errorf("%s %s = %d, want %d", who.name, c.name, r.Code, want)
			}
		}
	}
	for _, who := range []struct{ name, tok string }{{"money", rg.money}, {"lead", rg.lead}} {
		for _, c := range read {
			if r := rg.do(c.method, c.path, c.body, who.tok, ""); r.Code != 200 {
				t.Errorf("%s %s = %d", who.name, c.name, r.Code)
			}
		}
	}
	// The admin panel's routes: admins only.
	for _, c := range read {
		path := strings.Replace(c.path, "/api/v1/projects/", "/api/v1/admin/projects/", 1)
		if r := rg.do(c.method, path, c.body, rg.admin, ""); r.Code != 200 {
			t.Errorf("admin %s = %d", c.name, r.Code)
		}
		if r := rg.do(c.method, path, c.body, rg.lead, ""); r.Code != 403 {
			t.Errorf("lead %s on the admin route = %d", c.name, r.Code)
		}
	}
	// The team's list names the premise, the amount and who recorded it.
	r = rg.do("GET", rg.contrib(""), nil, rg.money, "")
	if items := r.json()["items"].([]any); len(items) != 2 || items[0].(map[string]any)["createdBy"] == "" {
		t.Errorf("list = %s", r.Body)
	}
	// Money writes: record, edit with a reason, reject, cancel.
	for _, c := range write {
		if r := rg.do(c.method, c.path, c.body, rg.money, ""); r.Code/100 != 2 {
			t.Errorf("money %s = %d %s", c.name, r.Code, r.Body)
		}
	}
	r = rg.do("GET", rg.contrib(fmt.Sprintf("/%d", confirmed)), nil, rg.lead, "")
	if h := r.json()["history"].([]any); len(h) != 2 || h[1].(map[string]any)["reason"] != "typo" {
		t.Errorf("history = %s", r.Body)
	}
	if r := rg.do("POST", rg.contrib(fmt.Sprintf("/%d/cancel", confirmed)), map[string]any{"reason": ""}, rg.money, ""); r.Code != 422 {
		t.Errorf("cancel without a reason = %d", r.Code)
	}
	if r := rg.do("POST", rg.contrib(fmt.Sprintf("/%d/cancel", confirmed)), map[string]any{"reason": "returned"}, rg.money, ""); r.Code != 200 ||
		r.json()["state"] != "cancelled" {
		t.Errorf("cancel = %d %s", r.Code, r.Body)
	}
	// Deleting a project with confirmed money is refused (the sponsor is still confirmed).
	if r := rg.do("POST", rg.path("/delete"), map[string]any{"reason": "x"}, rg.admin, ""); r.Code != 409 ||
		!strings.Contains(r.Body.String(), "project_has_contributions") {
		t.Errorf("delete with money = %d %s", r.Code, r.Body)
	}
}

func TestContributionQueueAndSearch(t *testing.T) {
	rg := newMoneyRig(t)
	if r := rg.do("POST", rg.cab("/contribute"), map[string]any{"amount": 500, "way": "cash"}, rg.home, ""); r.Code != 201 {
		t.Fatal(r.Body)
	}
	queue := func(want map[string]int) {
		t.Helper()
		for tok, n := range want {
			r := rg.do("GET", "/api/v1/projects/queue", nil, tok, "")
			if r.Code != 200 || len(r.json()["items"].([]any)) != n {
				t.Errorf("queue = %d %s, want %d items", r.Code, r.Body, n)
			}
		}
	}
	adminQueue := func(n int) {
		t.Helper()
		r := rg.do("GET", "/api/v1/admin/projects/queue", nil, rg.admin, "")
		if r.Code != 200 || r.json()["canConfirm"] != true || len(r.json()["items"].([]any)) != n {
			t.Errorf("admin queue = %d %s, want %d items", r.Code, r.Body, n)
		}
		// The admin menu's badge counts the same queue.
		if v := rg.do("GET", "/api/v1/admin/summary", nil, rg.admin, "").json(); v["pendingContributions"] != float64(n) {
			t.Errorf("summary pendingContributions = %v, want %d", v["pendingContributions"], n)
		}
	}
	// The project has Money members: the queue is theirs; the admin sees it on the project's page only. The
	// cabinet has no To confirm for an admin outside the team.
	queue(map[string]int{rg.money: 1, rg.lead: 1, rg.admin: 0, rg.work: 0, rg.home: 0})
	adminQueue(0)
	if r := rg.do("GET", "/api/v1/projects/queue", nil, rg.admin, ""); r.json()["canConfirm"] != false {
		t.Errorf("admin canConfirm in the cabinet = %s", r.Body)
	}
	if r := rg.do("GET", "/api/v1/admin/projects/queue", nil, rg.lead, ""); r.Code != 403 {
		t.Errorf("admin queue for the lead = %d", r.Code)
	}
	r := rg.do("GET", "/api/v1/projects/queue", nil, rg.money, "")
	it := r.json()["items"].([]any)[0].(map[string]any)
	if it["project"].(map[string]any)["title"] != "Cameras in the yard" || it["stageTitle"] != "Poles" || it["amount"].(float64) != 500 {
		t.Errorf("queue item = %v", it)
	}
	if r := rg.do("GET", "/api/v1/projects/premises?q=1", nil, rg.money, ""); r.Code != 200 || len(r.json()["items"].([]any)) == 0 {
		t.Errorf("premise search = %d %s", r.Code, r.Body)
	}
	if r := rg.do("GET", "/api/v1/projects/premises?q=1", nil, rg.work, ""); r.Code != 403 {
		t.Errorf("premise search by work = %d", r.Code)
	}
	if r := rg.do("GET", "/api/v1/projects/premises?q=1", nil, rg.admin, ""); r.Code != 403 {
		t.Errorf("premise search by an admin in the cabinet = %d", r.Code)
	}
	if r := rg.do("GET", "/api/v1/admin/projects/premises?q=1", nil, rg.admin, ""); r.Code != 200 || len(r.json()["items"].([]any)) == 0 {
		t.Errorf("premise search in the admin panel = %d %s", r.Code, r.Body)
	}

	// Without a Money member the admins confirm: the project's pending ones join their queue.
	if r := rg.do("PUT", rg.path("/team"), map[string]any{"members": []map[string]any{{"userId": rg.workID, "work": true}}}, rg.admin, ""); r.Code != 200 {
		t.Fatalf("team = %d %s", r.Code, r.Body)
	}
	adminQueue(1)
	queue(map[string]int{rg.admin: 0, rg.money: 0, rg.work: 0})
	r = rg.do("GET", "/api/v1/admin/projects/queue", nil, rg.admin, "")
	cid := int64(r.json()["items"].([]any)[0].(map[string]any)["id"].(float64))
	if r := rg.do("POST", rg.adminContrib(fmt.Sprintf("/%d/confirm", cid)), nil, rg.admin, ""); r.Code != 200 || r.json()["state"] != "confirmed" {
		t.Errorf("admin confirm = %d %s", r.Code, r.Body)
	}
	adminQueue(0)
}

func TestContributionsStayOffTheSite(t *testing.T) {
	rg := newMoneyRig(t)
	flat1 := rg.apt(rg.house, 1)
	rg.do("POST", rg.contrib(""), map[string]any{"premiseId": flat1, "amount": 70000, "way": "cash", "note": "from Olena's flat"}, rg.money, "")
	rg.do("POST", rg.contrib(""), map[string]any{"otherName": "Corner shop", "amount": 30000, "way": "other"}, rg.money, "")
	rg.do("POST", rg.cab("/contribute"), map[string]any{"amount": 4321, "way": "jar"}, rg.two, "")
	r := rg.do("GET", "/api/v1/public/data/projects.list", nil, "", "")
	body := r.Body.String()
	if r.Code != 200 || !strings.Contains(body, `"collected":1000`) || !strings.Contains(body, `"other_sources":300`) || !strings.Contains(body, `"contributed":1`) {
		t.Fatalf("projects.list = %d %s", r.Code, body)
	}
	for _, private := range []string{"Corner shop", "Olena", "4321", "43.21", "pending"} {
		if strings.Contains(body, private) {
			t.Errorf("projects.list has %q: %s", private, body)
		}
	}
	// Residents see other sources by name and the totals, not who gave; with Open collection, which premises.
	r = rg.do("GET", rg.cab(""), nil, rg.two, "")
	body = r.Body.String()
	if !strings.Contains(body, "Corner shop") || strings.Contains(body, "contributors") || strings.Contains(body, "Olena's flat") {
		t.Errorf("resident view = %s", body)
	}
	rg.do("PATCH", rg.cab(""), map[string]any{"showContributors": true}, rg.lead, "")
	r = rg.do("GET", rg.cab(""), nil, rg.two, "")
	who := r.json()["contributors"].([]any)
	if len(who) != 1 || who[0].(map[string]any)["number"] != "1" || strings.Contains(r.Body.String(), "70000") {
		t.Errorf("open collection = %v", who)
	}
}
