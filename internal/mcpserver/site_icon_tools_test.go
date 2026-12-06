package mcpserver_test

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestMCPSiteIcon(t *testing.T) {
	e := newEnv(t)
	s := e.session(e.tokenWith(e.admin, "read settings data", nil))
	if site := ok(t, s, "site_get", nil); site["icon_url"] != nil {
		t.Fatalf("default icon_url = %v", site["icon_url"])
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, image.NewNRGBA(image.Rect(0, 0, 128, 128))); err != nil {
		t.Fatal(err)
	}
	up := ok(t, s, "asset_upload", map[string]any{"filename": "icon.png", "base64": base64.StdEncoding.EncodeToString(buf.Bytes())})
	site := ok(t, s, "site_save", map[string]any{"icon_asset_id": up["id"]})
	if u, _ := site["icon_url"].(string); !strings.Contains(u, "/site-icon/192.png?v=") {
		t.Fatalf("icon_url = %v", site["icon_url"])
	}
	// The upload is not kept: only the icon made from it is.
	if list := ok(t, s, "asset_list", nil)["assets"].([]any); len(list) != 1 || list[0].(map[string]any)["used"] != true {
		t.Fatalf("assets = %v", list)
	}
	// A picture that cannot be an icon is explained.
	var small bytes.Buffer
	_ = png.Encode(&small, image.NewNRGBA(image.Rect(0, 0, 16, 16)))
	tiny := ok(t, s, "asset_upload", map[string]any{"filename": "t.png", "base64": base64.StdEncoding.EncodeToString(small.Bytes())})
	if res := call(t, s, "site_save", map[string]any{"icon_asset_id": tiny["id"]}); !res.IsError || !strings.Contains(text(res), "too_small") {
		t.Fatalf("tiny = %q", text(res))
	}
	if res := call(t, s, "site_save", map[string]any{"icon_asset_id": 9999}); !res.IsError || !strings.Contains(text(res), "asset_upload") {
		t.Fatalf("missing = %q", text(res))
	}
	if site := ok(t, s, "site_save", map[string]any{"icon_asset_id": 0}); site["icon_url"] != nil {
		t.Fatalf("after reset icon_url = %v", site["icon_url"])
	}
}
