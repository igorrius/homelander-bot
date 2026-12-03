package httpapi_test

import (
	"fmt"
	"strings"
	"testing"
)

// moneyWords are what a response must not hold while a project has no collection: amounts, money keys and the
// ways to pay.
var moneyWords = []string{`"collected"`, `"target"`, `"contributed"`, `"otherSources"`, `"other_sources"`, `"pending"`,
	`"collectionOpen"`, `"suggest"`, `"counted":1`, "monobank", "12345", `"perPremise"`}

func noMoney(t *testing.T, who, body string) {
	t.Helper()
	for _, w := range moneyWords {
		if strings.Contains(body, w) {
			t.Errorf("%s: %s while the collection is off: %s", who, w, body)
		}
	}
}

func TestProjectsWithoutMoney(t *testing.T) {
	rg := newMoneyRig(t)
	// The team records money and sets ways to pay while the collection is on.
	if r := rg.do("POST", rg.contrib(""), map[string]any{"otherName": "Sponsor", "amount": 12345, "way": "cash"}, rg.money, ""); r.Code != 201 {
		t.Fatalf("record = %d %s", r.Code, r.Body)
	}
	rg.do("PATCH", rg.cab(""), map[string]any{"payWays": []map[string]any{{"kind": "jar", "url": "https://send.monobank.ua/jar/x"}}}, rg.lead, "")
	// A pending "I contributed" blocks switching off.
	r := rg.do("POST", rg.cab("/contribute"), map[string]any{"amount": 500, "way": "jar"}, rg.home, "")
	cid := int64(r.json()["mySubmissions"].([]any)[0].(map[string]any)["id"].(float64))
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"collectionOn": false}, rg.lead, ""); r.Code != 422 || !strings.Contains(r.Body.String(), `"collectionOn":"pending"`) {
		t.Fatalf("switch off with a pending one = %d %s", r.Code, r.Body)
	}
	rg.do("POST", rg.contrib(fmt.Sprintf("/%d/reject", cid)), map[string]any{"reason": "not seen"}, rg.money, "")

	// Only the Project tick and admins switch it.
	for name, tok := range map[string]string{"money": rg.money, "work": rg.work, "resident": rg.home} {
		if r := rg.do("PATCH", rg.cab(""), map[string]any{"collectionOn": false}, tok, ""); r.Code != 403 {
			t.Errorf("%s switches the collection = %d", name, r.Code)
		}
	}
	r = rg.do("PATCH", rg.cab(""), map[string]any{"collectionOn": false, "progressPercent": 40}, rg.lead, "")
	if r.Code != 422 || !strings.Contains(r.Body.String(), `"progressPercent":"from_stages"`) {
		t.Errorf("percentage with stages = %d %s", r.Code, r.Body)
	}
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"collectionOn": false}, rg.lead, ""); r.Code != 200 {
		t.Fatalf("switch off = %d %s", r.Code, r.Body)
	}

	// Nothing about money for anyone, anywhere.
	for name, tok := range map[string]string{"admin": rg.admin, "lead": rg.lead, "money": rg.money, "work": rg.work, "home": rg.home, "resident": rg.resident} {
		r := rg.do("GET", rg.cab(""), nil, tok, "")
		if r.Code != 200 {
			t.Fatalf("%s get = %d", name, r.Code)
		}
		noMoney(t, name, r.Body.String())
		p := r.json()
		if p["totals"] != nil || p["openCollection"] != nil || p["collectionOn"] != false || len(p["payWays"].([]any)) != 0 || p["can"].(map[string]any)["money"] != false ||
			p["can"].(map[string]any)["seeMoney"] != false || p["counted"] != nil {
			t.Errorf("%s view = %v", name, p)
		}
		noMoney(t, name+" list", rg.do("GET", "/api/v1/projects?tab=active", nil, tok, "").Body.String())
	}
	noMoney(t, "admin page", rg.do("GET", rg.path(""), nil, rg.admin, "").Body.String())
	noMoney(t, "admin list", rg.do("GET", "/api/v1/admin/projects?tab=active", nil, rg.admin, "").Body.String())
	pub := rg.do("GET", "/api/v1/public/data/projects.list", nil, "", "").Body.String()
	if !strings.Contains(pub, "Cameras in the yard") || strings.Contains(pub, "123.45") || strings.Contains(pub, "monobank") || !strings.Contains(pub, `"collection":false`) {
		t.Errorf("projects.list without money = %s", pub)
	}
	if r := rg.do("GET", rg.path("/contributions"), nil, rg.admin, ""); r.Code != 409 || !strings.Contains(r.Body.String(), "collection_off") {
		t.Errorf("contributions list while off = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", rg.cab("/contribute"), map[string]any{"amount": 500, "way": "jar"}, rg.home, ""); r.Code != 422 {
		t.Errorf("contribute while off = %d %s", r.Code, r.Body)
	}

	// Progress: the stage counts, also while none is done ("0 of 1", never "of 1").
	if pg, _ := rg.do("GET", rg.cab(""), nil, rg.resident, "").json()["progress"].(map[string]any); pg == nil || pg["done"] != 0.0 || pg["total"] != 1.0 {
		t.Errorf("progress before any stage is done = %v", pg)
	}
	rg.do("PATCH", rg.cab(fmt.Sprintf("/stages/%d", rg.stage)), map[string]any{"status": "done"}, rg.work, "")
	p := rg.do("GET", rg.cab(""), nil, rg.resident, "").json()
	if pg, _ := p["progress"].(map[string]any); pg == nil || pg["kind"] != "stages" || pg["done"] != 1.0 || pg["total"] != 1.0 || pg["percent"] != 100.0 {
		t.Errorf("progress = %v", p["progress"])
	}

	// Back on: the money is there again.
	r = rg.do("PATCH", rg.path(""), map[string]any{"collectionOn": true}, rg.admin, "")
	if b := r.Body.String(); r.Code != 200 || !strings.Contains(b, `"collected":12345`) || !strings.Contains(b, "monobank") {
		t.Errorf("switched on = %d %s", r.Code, b)
	}
}

func TestProjectsProgressPercent(t *testing.T) {
	rg := newProjectRig(t)
	rg.publish()
	if r := rg.do("DELETE", rg.cab(fmt.Sprintf("/stages/%d", rg.stage)), nil, rg.lead, ""); r.Code != 200 {
		t.Fatalf("delete stage = %d %s", r.Code, r.Body)
	}
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"progressPercent": 60}, rg.work, ""); r.Code != 403 {
		t.Errorf("work sets the percentage = %d", r.Code)
	}
	r := rg.do("PATCH", rg.cab(""), map[string]any{"progressPercent": 60}, rg.lead, "")
	if p := r.json(); r.Code != 200 || p["progressPercent"] != 60.0 || p["progress"].(map[string]any)["kind"] != "percent" {
		t.Fatalf("set = %d %s", r.Code, r.Body)
	}
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"progressPercent": 101}, rg.lead, ""); r.Code != 422 {
		t.Errorf("101 %% = %d", r.Code)
	}
	r = rg.do("PATCH", rg.cab(""), map[string]any{"progressPercent": nil}, rg.lead, "")
	if p := r.json(); r.Code != 200 || p["progressPercent"] != nil || p["progress"] != nil {
		t.Errorf("cleared = %d %s", r.Code, r.Body)
	}
	if !strings.Contains(rg.do("GET", "/api/v1/public/data/projects.list", nil, "", "").Body.String(), `"collection":false`) {
		t.Error("a new project collects")
	}
}
