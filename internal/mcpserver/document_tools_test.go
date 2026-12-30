package mcpserver_test

import (
	"encoding/base64"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMCPDocuments(t *testing.T) {
	e := newEnvWith(t, func(e *env) {
		e.deps.Modules.Defs = append(e.deps.Modules.Defs, e.deps.Documents.Def())
	})
	s := e.session(e.tokenWith(e.admin, "read data", nil))
	if res := call(t, s, "document_list", map[string]any{}); !res.IsError {
		t.Fatalf("off = %q", text(res))
	}
	if _, err := e.deps.Modules.SetEnabled(ctx, domain.DocumentsCode, true, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	pdf := base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\n%%EOF"))
	file := ok(t, s, "document_upload", map[string]any{"name": "statut.pdf", "data": pdf})["file_id"]
	d := ok(t, s, "document_save", map[string]any{"title": "Charter", "section": "Founding", "visibility": "public", "file_id": file})
	if d["visibility"] != "admins" || d["section"] != "Founding" || d["proposal"].(map[string]any)["admin_url"] == "" {
		t.Fatalf("a new document for everyone = %v", d)
	}
	d = ok(t, s, "document_save", map[string]any{"id": d["id"], "visibility": "residents"})
	if d["visibility"] != "residents" || d["proposal"] != nil {
		t.Fatalf("for residents = %v", d)
	}
	secs := ok(t, s, "document_sections_save", map[string]any{"sections": []map[string]any{{"name": "Money"}}})["sections"].([]any)
	if len(secs) != 1 {
		t.Fatalf("sections = %v", secs)
	}
	ok(t, s, "document_delete", map[string]any{"id": d["id"]})
	if n := len(ok(t, s, "document_list", map[string]any{})["documents"].([]any)); n != 1 {
		t.Fatal("document_delete deleted it before an admin applied it")
	}
	if u := ok(t, s, "document_upload_link", map[string]any{})["url"].(string); u == "" {
		t.Fatal("no upload link")
	}
}
