package httpapi_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/backup/s3fake"
	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestBackupRoutesNeedAdmin(t *testing.T) {
	e := newAPIEnv(t)
	resident := e.login(e.mkUser("+380501234567"))
	for _, rt := range [][2]string{{"GET", "/api/v1/admin/backup"}, {"PUT", "/api/v1/admin/backup/settings"}, {"POST", "/api/v1/admin/backup/run"},
		{"POST", "/api/v1/admin/backup/s3/test"}, {"PUT", "/api/v1/admin/backup/documents-encryption"},
		{"POST", "/api/v1/admin/backup/documents-key"}} {
		if r := e.do(rt[0], rt[1], "{}", "", ""); r.Code != 401 {
			t.Errorf("%s %s anonymous = %d", rt[0], rt[1], r.Code)
		}
		if r := e.do(rt[0], rt[1], "{}", resident, ""); r.Code != 403 {
			t.Errorf("%s %s resident = %d", rt[0], rt[1], r.Code)
		}
	}
}

func TestBackupStatusAndSettings(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	r := e.do("GET", "/api/v1/admin/backup", nil, tok, "")
	if r.Code != 200 {
		t.Fatalf("get %d %s", r.Code, r.Body)
	}
	body := r.json()
	settings := body["settings"].(map[string]any)
	if settings["enabled"] != true || settings["everyHours"] != float64(24) || settings["publicKey"] != "" ||
		body["stale"] != true || body["lastSuccessAt"] != nil || body["dir"] != e.backupDir || len(body["runs"].([]any)) != 0 {
		t.Fatalf("defaults = %s", r.Body)
	}

	in := map[string]any{"enabled": true, "everyHours": 12, "atHour": 2, "keepDaily": 7, "keepWeekly": 4, "keepMonthly": 6,
		"publicKey": "not-a-key"}
	if r := e.do("PUT", "/api/v1/admin/backup/settings", in, tok, ""); r.Code != 422 {
		t.Fatalf("bad key %d %s", r.Code, r.Body)
	}
	in["publicKey"] = "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p"
	r = e.do("PUT", "/api/v1/admin/backup/settings", in, tok, "")
	if r.Code != 200 || r.json()["settings"].(map[string]any)["everyHours"] != float64(12) {
		t.Fatalf("put %d %s", r.Code, r.Body)
	}

	if _, err := e.backups.RunOnce(ctx, domain.BackupByAdmin); err != nil {
		t.Fatal(err)
	}
	body = e.do("GET", "/api/v1/admin/backup", nil, tok, "").json()
	runs := body["runs"].([]any)
	run := runs[0].(map[string]any)
	if len(runs) != 1 || run["status"] != "ok" || run["encrypted"] != true || body["stale"] != false || body["lastSuccessAt"] == nil {
		t.Fatalf("after run = %v", body)
	}
}

func TestDocumentEncryptionRoutes(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	enc := e.do("GET", "/api/v1/admin/backup", nil, tok, "").json()["documentEncryption"].(map[string]any)
	if enc["enabled"] != false || enc["keyId"] != "" || enc["problem"] != "" {
		t.Fatalf("status = %v", enc)
	}
	if r := e.do("PUT", "/api/v1/admin/backup/documents-encryption", map[string]any{"enabled": true}, tok, ""); r.Code != 422 ||
		!strings.Contains(r.Body.String(), "documentsKey") {
		t.Fatalf("on without a key %d %s", r.Code, r.Body)
	}
	r := e.do("POST", "/api/v1/admin/backup/documents-key", nil, tok, "")
	if key, _ := r.json()["key"].(string); r.Code != 200 || len(key) != 64 || r.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("key %d %s", r.Code, r.Body)
	}
}

func TestBackupRunNow(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	if r := e.do("POST", "/api/v1/admin/backup/run", nil, tok, ""); r.Code != 202 {
		t.Fatalf("run %d %s", r.Code, r.Body)
	}
	// The engine is not running here, so the first request is still queued.
	if r := e.do("POST", "/api/v1/admin/backup/run", nil, tok, ""); r.Code != 409 {
		t.Fatalf("second run %d %s", r.Code, r.Body)
	}
}

func TestBackupS3(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	body := e.do("GET", "/api/v1/admin/backup", nil, tok, "").json()
	if body["s3"] != nil || body["settings"].(map[string]any)["s3Enabled"] != true {
		t.Fatalf("without S3 = %v", body)
	}
	if r := e.do("POST", "/api/v1/admin/backup/s3/test", nil, tok, ""); r.Code != 404 {
		t.Fatalf("test without S3 = %d", r.Code)
	}

	srv := s3fake.New(t, "test-bucket")
	s3, err := backup.NewS3(backup.S3Config{Endpoint: srv.URL, Region: "us-east-1", Bucket: "test-bucket", PathStyle: "path",
		AccessKeyID: "test-key-id", SecretAccessKey: "test-secret"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	e.api.Backups.S3 = &domain.BackupS3Info{Endpoint: srv.URL, Bucket: "test-bucket"}
	e.api.Backups.S3Tester = s3
	r := e.do("GET", "/api/v1/admin/backup", nil, tok, "")
	if strings.Contains(r.Body.String(), "test-secret") || strings.Contains(r.Body.String(), "test-key-id") {
		t.Fatalf("keys in the answer: %s", r.Body)
	}
	got := r.json()["s3"].(map[string]any)
	if got["bucket"] != "test-bucket" || got["keysSet"] != true {
		t.Fatalf("s3 = %v", got)
	}
	if r := e.do("POST", "/api/v1/admin/backup/s3/test", nil, tok, "").json(); r["ok"] != true {
		t.Fatalf("test = %v", r)
	}
	srv.Deny(true)
	if r := e.do("POST", "/api/v1/admin/backup/s3/test", nil, tok, "").json(); r["ok"] != false || !strings.Contains(r["error"].(string), "AccessDenied") {
		t.Fatalf("denied test = %v", r)
	}
}

func TestBackupTelegramSettings(t *testing.T) {
	e := newAPIEnv(t)
	_, tok := e.adminToken()
	body := e.do("GET", "/api/v1/admin/backup", nil, tok, "").json()
	settings := body["settings"].(map[string]any)
	if settings["telegramLabelId"] != float64(0) || settings["telegramEvery"] != "day" || body["telegram"] != nil {
		t.Fatalf("defaults = %v", body)
	}
	in := map[string]any{"enabled": true, "everyHours": 24, "atHour": 3, "keepDaily": 7, "keepWeekly": 4, "keepMonthly": 6,
		"publicKey": "", "s3Enabled": true, "telegramLabelId": 999, "telegramEvery": "week"}
	if r := e.do("PUT", "/api/v1/admin/backup/settings", in, tok, ""); r.Code != 422 || !strings.Contains(r.Body.String(), "telegramLabelId") {
		t.Fatalf("unknown label %d %s", r.Code, r.Body)
	}
	label := domain.Label{Name: "backups"}
	if err := e.r.Labels.Create(ctx, &label); err != nil {
		t.Fatal(err)
	}
	in["telegramLabelId"] = label.ID
	r := e.do("PUT", "/api/v1/admin/backup/settings", in, tok, "")
	if r.Code != 200 {
		t.Fatalf("put %d %s", r.Code, r.Body)
	}
	tg := r.json()["telegram"].(map[string]any)
	if tg["labelName"] != "backups" || tg["places"] != float64(0) || r.json()["settings"].(map[string]any)["telegramEvery"] != "week" {
		t.Fatalf("telegram = %v", r.json())
	}
}
