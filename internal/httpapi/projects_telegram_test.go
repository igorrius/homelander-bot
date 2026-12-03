package httpapi_test

import (
	"strings"
	"testing"
)

// announceRig is the project rig with "Announce to" set to a label of an accepted chat.
func announceRig(t *testing.T) (*projectRig, int64) {
	rg := newProjectRig(t)
	rg.publish()
	label, _ := feedChat(t, rg.apiEnv, rg.admin)
	if r := rg.do("PATCH", rg.cab(""), map[string]any{"labelIds": []int64{label}}, rg.lead, ""); r.Code != 200 {
		t.Fatalf("labels = %d %s", r.Code, r.Body)
	}
	return rg, label
}

func TestProjectStatusEndpoints(t *testing.T) {
	rg, label := announceRig(t)
	// Who sees the switches: the Project tick and admins (the admin panel).
	r := rg.do("GET", rg.cab(""), nil, rg.lead, "")
	can := r.json()["can"].(map[string]any)
	if can["postStatus"] != true || can["postUpdate"] != true || len(r.json()["labelIds"].([]any)) != 1 || r.json()["feedOn"] != true {
		t.Fatalf("lead's project = %s", r.Body)
	}
	for name, tok := range map[string]string{"money": rg.money, "work": rg.work, "resident": rg.resident, "admin in the cabinet": rg.admin} {
		r := rg.do("GET", rg.cab(""), nil, tok, "")
		can := r.json()["can"].(map[string]any)
		if can["postStatus"] != false || can["postUpdate"] != false || len(r.json()["labelIds"].([]any)) != 0 {
			t.Errorf("%s's project = %v %v", name, can, r.json()["labelIds"])
		}
		if r := rg.do("GET", rg.cab("/status"), nil, tok, ""); r.Code != 403 {
			t.Errorf("%s status = %d", name, r.Code)
		}
		if r := rg.do("POST", rg.cab("/status"), map[string]any{"pin": true}, tok, ""); r.Code != 403 {
			t.Errorf("%s posts = %d", name, r.Code)
		}
		if r := rg.do("POST", rg.cab("/updates"), map[string]any{"body": "x"}, tok, ""); r.Code != 403 {
			t.Errorf("%s writes an update = %d", name, r.Code)
		}
	}
	if r := rg.do("GET", rg.cab("/status"), nil, rg.outsider, ""); r.Code != 403 {
		t.Errorf("outsider status = %d", r.Code)
	}
	// The preview: the exact text and buttons, nothing posted yet.
	r = rg.do("GET", rg.cab("/status"), nil, rg.lead, "")
	if r.Code != 200 || !strings.HasPrefix(r.json()["text"].(string), "🏗 <b>Cameras in the yard</b>") || r.json()["posted"] != nil {
		t.Fatalf("status = %d %s", r.Code, r.Body)
	}
	if b := r.json()["buttons"].([]any); len(b) != 1 || !strings.HasSuffix(b[0].(map[string]any)["url"].(string), "?start=project_"+itoa(rg.id)) {
		t.Errorf("buttons = %v", b)
	}
	// The lead posts in the cabinet, an admin outside the team in the admin panel.
	if r := rg.do("POST", rg.cab("/status"), map[string]any{"pin": true}, rg.lead, ""); r.Code != 200 || r.json()["chats"].(float64) != 1 {
		t.Fatalf("lead posts = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", rg.path("/status"), map[string]any{"pin": false}, rg.admin, ""); r.Code != 200 {
		t.Fatalf("admin posts = %d %s", r.Code, r.Body)
	}
	rg.deliver()
	r = rg.do("GET", rg.path("/status"), nil, rg.admin, "")
	posted, _ := r.json()["posted"].(map[string]any)
	if posted == nil || posted["chats"].(float64) != 1 || posted["pin"] != false || posted["final"] != false || posted["by"] == "" {
		t.Fatalf("posted = %s", r.Body)
	}
	_ = label
	// A finished project: no posting, also for an admin.
	if r := rg.do("PATCH", rg.path(""), map[string]any{"status": "done"}, rg.admin, ""); r.Code != 200 || r.json()["can"].(map[string]any)["postStatus"] != false {
		t.Fatalf("done = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", rg.path("/status"), map[string]any{}, rg.admin, ""); r.Code != 409 || !strings.Contains(r.Body.String(), "project_finished") {
		t.Errorf("finished = %d %s", r.Code, r.Body)
	}
}

func TestProjectUpdateEndpoints(t *testing.T) {
	rg, label := announceRig(t)
	r := rg.do("POST", rg.cab("/updates"), map[string]any{"body": "Poles are in.", "labelIds": []int64{label}, "important": false}, rg.lead, "")
	if r.Code != 201 || r.json()["body"] != "Poles are in." {
		t.Fatalf("lead's update = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", rg.path("/updates"), map[string]any{"body": "Cameras ordered."}, rg.admin, ""); r.Code != 201 {
		t.Fatalf("admin's update = %d %s", r.Code, r.Body)
	}
	var ve map[string]any
	if r := rg.do("POST", rg.cab("/updates"), map[string]any{"body": " "}, rg.lead, ""); r.Code != 422 {
		t.Errorf("empty update = %d %s", r.Code, r.Body)
	} else {
		ve = r.json()["error"].(map[string]any)["fields"].(map[string]any)
		if ve["body"] != "required" {
			t.Errorf("fields = %v", ve)
		}
	}
	// Everyone who sees the project reads them, newest first; the Feed links them to the project.
	for name, tok := range map[string]string{"resident": rg.resident, "money": rg.money, "admin in the cabinet": rg.admin} {
		r := rg.do("GET", rg.cab("/updates"), nil, tok, "")
		items := r.json()["items"].([]any)
		if r.Code != 200 || len(items) != 2 || items[0].(map[string]any)["body"] != "Cameras ordered." {
			t.Errorf("%s reads = %d %s", name, r.Code, r.Body)
		}
	}
	r = rg.do("GET", "/api/v1/feed/posts", nil, rg.resident, "")
	first := r.json()["items"].([]any)[0].(map[string]any)
	if p, _ := first["project"].(map[string]any); p == nil || p["title"] != "Cameras in the yard" {
		t.Errorf("feed item = %v", first)
	}
	// The Feed off: no button, no list, no writing.
	if r := rg.do("PUT", "/api/v1/admin/modules/feed", map[string]any{"enabled": false}, rg.admin, ""); r.Code != 200 {
		t.Fatalf("feed off = %d %s", r.Code, r.Body)
	}
	if r := rg.do("GET", rg.cab(""), nil, rg.lead, ""); r.json()["feedOn"] != false || r.json()["can"].(map[string]any)["postUpdate"] != false {
		t.Errorf("feed off project = %s", r.Body)
	}
	if r := rg.do("GET", rg.cab("/updates"), nil, rg.resident, ""); r.Code != 200 || len(r.json()["items"].([]any)) != 0 {
		t.Errorf("feed off list = %d %s", r.Code, r.Body)
	}
	if r := rg.do("POST", rg.cab("/updates"), map[string]any{"body": "x"}, rg.lead, ""); r.Code != 404 {
		t.Errorf("feed off write = %d %s", r.Code, r.Body)
	}
}
