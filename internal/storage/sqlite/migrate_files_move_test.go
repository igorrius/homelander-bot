package sqlite

import (
	"context"
	"testing"
)

// Migration 90 moves the five older kinds of private files into the one file store (#499): every row keeps its id,
// its links and what points at it; its file keeps its stored name and backup copy, so nothing is copied or backed
// up again; an upload no request entry took yet stays unattached for the file store to clean.
func TestMigrationMovesFilesIntoTheStore(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := Migrate(ctx, db, upTo(t, 89)); err != nil {
		t.Fatal(err)
	}
	const at = "2026-12-01T10:00:00Z"
	for _, q := range []string{
		`INSERT INTO users (id, phone, status, source, created_at, updated_at) VALUES (1, '+380500000001', 'active', 'admin', '` + at + `', '` + at + `')`,
		`INSERT INTO premises (id, number, type, sort_key, origin, created_at, updated_at) VALUES (1, '1', 'apartment', '1', 'manual', '` + at + `', '` + at + `')`,
		`INSERT INTO property_owners (id, kind, name, created_at, updated_at) VALUES (1, 'person', 'Ivan Sample', '` + at + `', '` + at + `')`,
		`INSERT INTO ownerships (id, premise_id, owner_id, share_num, share_den, valid_from, created_at, updated_at)
			VALUES (1, 1, 1, 1, 1, '2020-01-01', '` + at + `', '` + at + `')`,
		`INSERT INTO property_documents (id, premise_id, kind, file_name, content_type, size, sha256, stored_name, uploaded_by,
			uploaded_at, backup_name, backup_dest, backed_up_at) VALUES
			(7, 1, 'extract', 'deed.pdf', 'application/pdf', 10, 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa',
			 '7-aaaaaaaaaaaaaaaa.pdf', 1, '` + at + `', 'homelander-doc-7-aaaaaaaaaaaaaaaa.pdf.age', 's3', '` + at + `')`,
		`INSERT INTO property_documents (id, premise_id, kind, file_name, content_type, size, sha256, stored_name, uploaded_at,
			deleted_by, deleted_at, delete_reason) VALUES
			(8, 1, 'other', 'x.png', 'image/png', 5, 'bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb', '8-bbbbbbbbbbbbbbbb.png',
			 '` + at + `', 1, '` + at + `', 'wrong file')`,
		`INSERT INTO property_document_links (document_id, ownership_id) VALUES (7, 1)`,
		`INSERT INTO projects (id, title, created_at, updated_at) VALUES (1, 'Cameras', '` + at + `', '` + at + `')`,
		`INSERT INTO project_stages (id, project_id, position, hidden, created_at, updated_at) VALUES (1, 1, 0, 1, '` + at + `', '` + at + `')`,
		`INSERT INTO project_files (id, project_id, stage_id, file_name, content_type, size, sha256, stored_name, uploaded_at)
			VALUES (3, 1, 1, 'act.pdf', 'application/pdf', 4, 'cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc',
			'p3-cccccccccccccccc.pdf', '` + at + `')`,
		`INSERT INTO questionnaires (id, title, audience, state, created_at, updated_at) VALUES (1, 'Windows', 'premise', 'open', '` + at + `', '` + at + `')`,
		`INSERT INTO questionnaire_files (id, questionnaire_id, unit, file_name, content_type, size, sha256, stored_name, uploaded_at)
			VALUES (4, 1, 'p1', 'w.png', 'image/png', 3, 'dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd',
			'q4-dddddddddddddddd.png', '` + at + `')`,
		`INSERT INTO request_files (id, file_name, content_type, size, sha256, stored_name, uploaded_by, uploaded_at)
			VALUES (5, 'leak.png', 'image/png', 2, 'eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee',
			'r5-eeeeeeeeeeeeeeee.png', 1, '` + at + `')`,
		`INSERT INTO sign_documents (id, title, sha256, created_at) VALUES (1, 'Act', 'ffff', '` + at + `')`,
		`INSERT INTO sign_signers (id, document_id, user_id, name, added_at) VALUES (1, 1, 1, 'Ivan', '` + at + `')`,
		`INSERT INTO sign_files (id, document_id, kind, file_name, content_type, size, sha256, stored_name, uploaded_at) VALUES
			(6, 1, 'document', 'act.pdf', 'application/pdf', 9, 'ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff', 's6-ffffffffffffffff.pdf', '` + at + `'),
			(9, 1, 'signature', 'act.p7s', 'application/pkcs7-signature', 9, '1111111111111111111111111111111111111111111111111111111111111111', 's9-1111111111111111.p7s', '` + at + `')`,
		`INSERT INTO sign_signatures (id, document_id, signer_id, file_id, status, uploaded_at) VALUES (1, 1, 1, 9, 'valid', '` + at + `')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	if err := Migrate(ctx, db, Migrations); err != nil {
		t.Fatal(err)
	}
	if n := count(t, db, `SELECT count(*) FROM files`); n != 7 {
		t.Fatalf("files = %d, want 7", n)
	}
	type row struct {
		owner, stored, backup string
		attached, deleted     bool
	}
	file := func(q string, id int) row {
		t.Helper()
		var r row
		if err := db.QueryRow(`SELECT f.owner, f.stored_name, f.backup_name, f.attached_at IS NOT NULL, f.deleted_at IS NOT NULL
			FROM `+q+` k JOIN files f ON f.id = k.file_id WHERE k.id = ?`, id).Scan(&r.owner, &r.stored, &r.backup, &r.attached, &r.deleted); err != nil {
			t.Fatalf("%s %d: %v", q, id, err)
		}
		return r
	}
	if r := file("property_documents", 7); r != (row{"property", "7-aaaaaaaaaaaaaaaa.pdf", "homelander-doc-7-aaaaaaaaaaaaaaaa.pdf.age", true, false}) {
		t.Errorf("document 7 = %+v", r)
	}
	if r := file("property_documents", 8); r.owner != "property" || !r.deleted {
		t.Errorf("document 8 = %+v", r)
	}
	var reason string
	if err := db.QueryRow(`SELECT delete_reason FROM property_documents WHERE id = 8 AND deleted_by = 1`).Scan(&reason); err != nil || reason != "wrong file" {
		t.Errorf("delete reason = %q, %v", reason, err)
	}
	if r := file("project_files", 3); r != (row{"project", "p3-cccccccccccccccc.pdf", "", true, false}) {
		t.Errorf("project file = %+v", r)
	}
	if r := file("questionnaire_files", 4); r != (row{"questionnaire", "q4-dddddddddddddddd.png", "", true, false}) {
		t.Errorf("questionnaire file = %+v", r)
	}
	if r := file("request_files", 5); r != (row{"request", "r5-eeeeeeeeeeeeeeee.png", "", false, false}) {
		t.Errorf("request upload = %+v", r)
	}
	if r := file("sign_files", 9); r.owner != "sign" || r.stored != "s9-1111111111111111.p7s" {
		t.Errorf("signature file = %+v", r)
	}
	// What points at the rebuilt tables still does, and the foreign keys hold.
	if n := count(t, db, `SELECT count(*) FROM property_document_links l JOIN property_documents d ON d.id = l.document_id WHERE l.ownership_id = 1`); n != 1 {
		t.Errorf("links = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM sign_signatures g JOIN sign_files s ON s.id = g.file_id WHERE s.kind = 'signature'`); n != 1 {
		t.Errorf("signatures = %d", n)
	}
	if n := count(t, db, `SELECT count(*) FROM pragma_foreign_key_check`); n != 0 {
		t.Errorf("foreign key problems = %d", n)
	}
	if _, err := db.Exec(`INSERT INTO property_document_links (document_id, ownership_id) VALUES (999, 1)`); err == nil {
		t.Error("a link to a missing document was taken")
	}
	if n := count(t, db, `SELECT count(*) FROM pragma_table_info('files') WHERE name = 'legacy'`); n != 0 {
		t.Error("the move's helper column stayed")
	}
}
