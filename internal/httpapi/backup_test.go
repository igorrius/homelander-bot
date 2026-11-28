package httpapi_test

import (
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestBackupRoutesNeedAdmin(t *testing.T) {
	e := newAPIEnv(t)
	resident := e.login(e.mkUser("+380501234567"))
	for _, rt := range [][2]string{{"GET", "/api/v1/admin/backup"}, {"PUT", "/api/v1/admin/backup/settings"}, {"POST", "/api/v1/admin/backup/run"}} {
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
