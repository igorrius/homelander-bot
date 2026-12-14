package httpapi_test

import (
	"fmt"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// deliver sends everything queued, as the outbox worker would.
func (e *apiEnv) deliver() {
	e.t.Helper()
	w := domain.NewOutboxWorker(e.r, func() time.Time { return e.now }, domain.Messengers{"telegram": e.msgr}, e.api.Chats,
		slog.New(slog.NewTextHandler(io.Discard, nil)))
	for range 5 {
		if _, err := w.RunOnce(ctx); err != nil {
			e.t.Fatal(err)
		}
		e.now = e.now.Add(5 * time.Second)
	}
}

func TestFeedAPIImportantPostLifecycle(t *testing.T) {
	e, tok := adminEnv(t)
	l1, _ := feedChat(t, e, tok)
	until := e.now.Add(time.Hour).Format(time.RFC3339)
	r := e.do("POST", "/api/v1/admin/feed/posts", map[string]any{"body": "Water is off", "important": true, "relevantUntil": until,
		"labelIds": []int64{l1}}, tok, "")
	if r.Code != 201 || r.json()["important"] != true || r.json()["relevantUntil"] != until || r.json()["pinned"] != false {
		t.Fatalf("create = %d %s", r.Code, r.Body)
	}
	id := int64(r.json()["id"].(float64))
	path := fmt.Sprintf("/api/v1/admin/feed/posts/%d", id)
	if r := e.do("PATCH", path, map[string]any{"body": "Water is off", "imageAssetId": nil}, tok, ""); r.Code != 200 || r.json()["relevantUntil"] != until {
		t.Fatalf("patch without key = %d %s", r.Code, r.Body)
	}
	if r := e.do("PATCH", path, map[string]any{"body": "Water is off", "imageAssetId": nil, "relevantUntil": nil}, tok, ""); r.Code != 200 || r.json()["relevantUntil"] != nil {
		t.Fatalf("patch null = %d %s", r.Code, r.Body)
	}
	r = e.do("POST", path+"/publish", map[string]any{"labelIds": []int64{l1}}, tok, "")
	if r.Code != 200 || r.json()["pinned"] != true {
		t.Fatalf("publish = %d %s", r.Code, r.Body)
	}
	e.deliver()
	r = e.do("GET", path, nil, tok, "")
	pins, _ := r.json()["pins"].([]any)
	if len(pins) != 1 || pins[0].(map[string]any)["chatTitle"] != "Our yard" || pins[0].(map[string]any)["unpinnedAt"] != nil {
		t.Fatalf("pins = %s", r.Body)
	}
	r = e.do("POST", path+"/unpin", nil, tok, "")
	if r.Code != 200 || r.json()["pinned"] != false || r.json()["unpinnedAt"] == nil {
		t.Fatalf("unpin = %d %s", r.Code, r.Body)
	}
	e.deliver()
	r = e.do("GET", path, nil, tok, "")
	ds := r.json()["deliveries"].([]any)
	pins = r.json()["pins"].([]any)
	if len(ds) != 1 || len(pins) != 1 || pins[0].(map[string]any)["unpinnedAt"] == nil {
		t.Fatalf("after unpin = %s", r.Body)
	}
}

func TestFeedAPIRelevantUntilInvalid(t *testing.T) {
	e, tok := adminEnv(t)
	r := e.do("POST", "/api/v1/admin/feed/posts", map[string]any{"body": "x", "important": true, "relevantUntil": "tomorrow"}, tok, "")
	if r.Code != 422 || r.json()["error"].(map[string]any)["fields"].(map[string]any)["relevantUntil"] != "invalid" {
		t.Fatalf("bad date = %d %s", r.Code, r.Body)
	}
}

func TestFeedAPICabinetPinned(t *testing.T) {
	e, tok := adminEnv(t)
	resident := e.login(e.mkResident("+380500000001", e.apt(e.house, 1)))
	mk := func(body string, important bool) int64 {
		r := e.do("POST", "/api/v1/admin/feed/posts", map[string]any{"body": body, "important": important}, tok, "")
		id := int64(r.json()["id"].(float64))
		if r := e.do("POST", fmt.Sprintf("/api/v1/admin/feed/posts/%d/publish", id), map[string]any{"labelIds": []int64{}}, tok, ""); r.Code != 200 {
			t.Fatalf("publish = %d %s", r.Code, r.Body)
		}
		return id
	}
	pinned := mk("Meeting", true)
	mk("News", false)
	r := e.do("GET", "/api/v1/feed/posts?pinned=1", nil, resident, "")
	got := r.json()["items"].([]any)
	if r.Code != 200 || len(got) != 1 || r.json()["nextCursor"] != nil {
		t.Fatalf("pinned = %d %s", r.Code, r.Body)
	}
	p := got[0].(map[string]any)
	if p["id"] != float64(pinned) || p["important"] != true || p["pinned"] != true {
		t.Fatalf("post = %v", p)
	}
	r = e.do("GET", "/api/v1/feed/posts", nil, resident, "")
	if all := r.json()["items"].([]any); len(all) != 2 || all[0].(map[string]any)["important"] != false {
		t.Fatalf("all = %s", r.Body)
	}
}

func TestFeedAPIUnpinNeedsAdmin(t *testing.T) {
	e, tok := adminEnv(t)
	resident := e.login(e.mkResident("+380500000001", e.apt(e.house, 1)))
	r := e.do("POST", "/api/v1/admin/feed/posts", map[string]any{"body": "x", "important": true}, tok, "")
	id := int64(r.json()["id"].(float64))
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/feed/posts/%d/unpin", id), nil, resident, ""); r.Code != 403 {
		t.Fatalf("resident unpin = %d", r.Code)
	}
}
