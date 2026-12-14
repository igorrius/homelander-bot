package config

import (
	"bytes"
	"fmt"
	"log/slog"
	"maps"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"
)

const (
	testSecret  = "0123456789abcdef0123456789abcdef-secret"
	testToken   = "123456:test-bot-token-value"
	testWebhook = "webhook-secret-value"
)

func env(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func required(extra map[string]string) map[string]string {
	m := map[string]string{
		"APP_SECRET":         testSecret,
		"PUBLIC_URL":         "https://example.com",
		"TELEGRAM_BOT_TOKEN": testToken,
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

func mustLoad(t *testing.T, kv map[string]string) Config {
	t.Helper()
	cfg, err := Load(env(kv))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return cfg
}

func mustFail(t *testing.T, kv map[string]string, wants ...string) {
	t.Helper()
	_, err := Load(env(kv))
	if err == nil {
		t.Fatalf("Load succeeded, want error mentioning %v", wants)
	}
	for _, w := range wants {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q does not mention %q", err, w)
		}
	}
}

func TestLoadDefaults(t *testing.T) {
	cfg := mustLoad(t, required(nil))
	if cfg.HTTPAddr != ":8080" {
		t.Errorf("HTTPAddr = %q", cfg.HTTPAddr)
	}
	if cfg.DatabasePath != "./data/homelander.db" {
		t.Errorf("DatabasePath = %q", cfg.DatabasePath)
	}
	if cfg.TelegramUpdates != UpdatesPolling {
		t.Errorf("TelegramUpdates = %q", cfg.TelegramUpdates)
	}
	if cfg.DefaultLocale != "uk" {
		t.Errorf("DefaultLocale = %q", cfg.DefaultLocale)
	}
	if cfg.DefaultPhoneRegion != "UA" {
		t.Errorf("DefaultPhoneRegion = %q", cfg.DefaultPhoneRegion)
	}
	if cfg.SessionIdleTTL != 168*time.Hour {
		t.Errorf("SessionIdleTTL = %v", cfg.SessionIdleTTL)
	}
	if cfg.SessionMaxTTL != 168*time.Hour {
		t.Errorf("SessionMaxTTL = %v", cfg.SessionMaxTTL)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("LogLevel = %v", cfg.LogLevel)
	}
	if string(cfg.AppSecret) != testSecret || cfg.TelegramBotToken != testToken {
		t.Errorf("secrets not loaded")
	}
	if cfg.PublicURL.String() != "https://example.com" {
		t.Errorf("PublicURL = %v", cfg.PublicURL)
	}
}

func TestLoadUsesPort(t *testing.T) {
	cfg := mustLoad(t, required(map[string]string{"PORT": "9000"}))
	if cfg.HTTPAddr != ":9000" {
		t.Errorf("HTTPAddr = %q, want :9000", cfg.HTTPAddr)
	}
	cfg = mustLoad(t, required(map[string]string{"PORT": "9000", "HTTP_ADDR": ":7000"}))
	if cfg.HTTPAddr != ":7000" {
		t.Errorf("HTTPAddr = %q, want :7000", cfg.HTTPAddr)
	}
}

func TestLoadReportsAllMissing(t *testing.T) {
	mustFail(t, map[string]string{}, "APP_SECRET", "PUBLIC_URL", "TELEGRAM_BOT_TOKEN")
}

func TestLoadRejectsShortSecret(t *testing.T) {
	mustFail(t, required(map[string]string{"APP_SECRET": strings.Repeat("x", 31)}), "APP_SECRET")
	mustLoad(t, required(map[string]string{"APP_SECRET": strings.Repeat("x", 32)}))
}

// The example value in the public .env.example must not start a server; the
// check follows the file if the example changes.
func TestLoadRejectsExampleSecret(t *testing.T) {
	raw, err := os.ReadFile("../../.env.example")
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?m)^APP_SECRET=(.*)$`).FindSubmatch(raw)
	if m == nil || string(m[1]) != exampleSecret {
		t.Fatalf(".env.example APP_SECRET = %q, want %q", m, exampleSecret)
	}
	mustFail(t, required(map[string]string{"APP_SECRET": exampleSecret}), "APP_SECRET")
}

func TestLoadPublicURL(t *testing.T) {
	mustFail(t, required(map[string]string{"PUBLIC_URL": "http://example.com"}), "PUBLIC_URL")
	mustFail(t, required(map[string]string{"PUBLIC_URL": "example.com"}), "PUBLIC_URL")
	mustLoad(t, required(map[string]string{"PUBLIC_URL": "http://localhost:8080"}))
	mustLoad(t, required(map[string]string{"PUBLIC_URL": "http://127.0.0.1:8080"}))
	mustLoad(t, required(map[string]string{"PUBLIC_URL": "https://example.com"}))
}

func TestLoadWebhookNeedsSecret(t *testing.T) {
	mustFail(t, required(map[string]string{"TELEGRAM_UPDATES": "webhook"}), "TELEGRAM_WEBHOOK_SECRET")
	mustFail(t, required(map[string]string{"TELEGRAM_UPDATES": "push"}), "TELEGRAM_UPDATES")
	cfg := mustLoad(t, required(map[string]string{"TELEGRAM_UPDATES": "webhook", "TELEGRAM_WEBHOOK_SECRET": testWebhook}))
	if cfg.TelegramUpdates != UpdatesWebhook {
		t.Errorf("TelegramUpdates = %q", cfg.TelegramUpdates)
	}
}

func TestLoadRejectsUnsupportedLocale(t *testing.T) {
	mustFail(t, required(map[string]string{"DEFAULT_LOCALE": "de"}), "DEFAULT_LOCALE")
	cfg := mustLoad(t, required(map[string]string{"DEFAULT_LOCALE": "en"}))
	if cfg.DefaultLocale != "en" {
		t.Errorf("DefaultLocale = %q", cfg.DefaultLocale)
	}
}

func TestIdleDefaultFollowsShorterMax(t *testing.T) {
	cfg := mustLoad(t, required(map[string]string{"SESSION_MAX_TTL": "72h"}))
	if cfg.SessionIdleTTL != 72*time.Hour {
		t.Errorf("SessionIdleTTL = %v, want 72h", cfg.SessionIdleTTL)
	}
}

func TestLoadRejectsMaxBelowIdle(t *testing.T) {
	mustFail(t, required(map[string]string{"SESSION_IDLE_TTL": "2h", "SESSION_MAX_TTL": "1h"}), "SESSION_MAX_TTL")
	mustFail(t, required(map[string]string{"SESSION_IDLE_TTL": "soon"}), "SESSION_IDLE_TTL")
}

func TestLoadRejectsBadLogLevel(t *testing.T) {
	mustFail(t, required(map[string]string{"LOG_LEVEL": "loud"}), "LOG_LEVEL")
	cfg := mustLoad(t, required(map[string]string{"LOG_LEVEL": "debug"}))
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("LogLevel = %v", cfg.LogLevel)
	}
}

func TestConfigLogValueRedactsSecrets(t *testing.T) {
	cfg := mustLoad(t, required(map[string]string{"TELEGRAM_UPDATES": "webhook", "TELEGRAM_WEBHOOK_SECRET": testWebhook}))
	var buf bytes.Buffer
	slog.New(slog.NewJSONHandler(&buf, nil)).Info("starting", "config", cfg)
	out := buf.String()
	for _, secret := range []string{testSecret, testToken, testWebhook} {
		if strings.Contains(out, secret) {
			t.Errorf("log contains secret %q: %s", secret, out)
		}
	}
	if !strings.Contains(out, "[redacted]") {
		t.Errorf("log has no [redacted] marker: %s", out)
	}
	if !strings.Contains(out, "PublicURL") {
		t.Errorf("log has no PublicURL: %s", out)
	}
}

func TestLoadTrustProxy(t *testing.T) {
	if mustLoad(t, required(nil)).TrustProxy {
		t.Error("TrustProxy defaults to true")
	}
	if !mustLoad(t, required(map[string]string{"TRUST_PROXY": "true"})).TrustProxy {
		t.Error("TRUST_PROXY=true ignored")
	}
	mustFail(t, required(map[string]string{"TRUST_PROXY": "maybe"}), "TRUST_PROXY")
}

func TestLoadWebhookSecretCharset(t *testing.T) {
	webhook := func(secret string) map[string]string {
		return required(map[string]string{"TELEGRAM_UPDATES": "webhook", "TELEGRAM_WEBHOOK_SECRET": secret})
	}
	mustFail(t, webhook("abc+/def=="), "TELEGRAM_WEBHOOK_SECRET") // base64 output: Telegram refuses it
	mustFail(t, webhook(strings.Repeat("a", 257)), "TELEGRAM_WEBHOOK_SECRET")
	mustLoad(t, webhook("Abc_123-xyz"))
}

func TestConfigMCPRedirects(t *testing.T) {
	cfg := mustLoad(t, required(nil))
	want := []string{"https://claude.ai/api/mcp/auth_callback", "https://claude.com/api/mcp/auth_callback",
		"https://chatgpt.com/connector_platform_oauth_redirect", "http://localhost:*", "http://127.0.0.1:*"}
	if strings.Join(cfg.MCPRedirectURIs, " ") != strings.Join(want, " ") {
		t.Errorf("default MCPRedirectURIs = %v", cfg.MCPRedirectURIs)
	}
	cfg = mustLoad(t, required(map[string]string{"MCP_REDIRECT_URIS": " https://cursor.example/cb , http://localhost:* ,"}))
	if strings.Join(cfg.MCPRedirectURIs, " ") != "https://cursor.example/cb http://localhost:*" {
		t.Errorf("override = %v", cfg.MCPRedirectURIs)
	}
	mustFail(t, required(map[string]string{"MCP_REDIRECT_URIS": "not a url"}), "MCP_REDIRECT_URIS")
}

func TestLoadBackup(t *testing.T) {
	cfg := mustLoad(t, required(map[string]string{"DATABASE_PATH": "/data/homelander.db"}))
	if cfg.BackupDir != "/data/backups" || cfg.BackupDisabled {
		t.Errorf("defaults: BackupDir = %q, BackupDisabled = %v", cfg.BackupDir, cfg.BackupDisabled)
	}
	cfg = mustLoad(t, required(map[string]string{"BACKUP_DIR": "/mnt/usb/homelander", "BACKUP_DISABLED": "true"}))
	if cfg.BackupDir != "/mnt/usb/homelander" || !cfg.BackupDisabled {
		t.Errorf("override: BackupDir = %q, BackupDisabled = %v", cfg.BackupDir, cfg.BackupDisabled)
	}
	mustFail(t, required(map[string]string{"BACKUP_DISABLED": "sometimes"}), "BACKUP_DISABLED")
}

func TestDocumentsDirDefault(t *testing.T) {
	cfg := mustLoad(t, required(map[string]string{"DATABASE_PATH": "/data/homelander.db"}))
	if cfg.DocumentsDir != "/data/documents" {
		t.Errorf("default = %q", cfg.DocumentsDir)
	}
	cfg = mustLoad(t, required(map[string]string{"DOCUMENTS_DIR": "/mnt/scans"}))
	if cfg.DocumentsDir != "/mnt/scans" {
		t.Errorf("override = %q", cfg.DocumentsDir)
	}
}

func TestDocumentsKeys(t *testing.T) {
	k1, k2 := strings.Repeat("ab", 32), strings.Repeat("CD", 32)
	cfg := mustLoad(t, required(map[string]string{"DOCUMENTS_KEY": k2, "DOCUMENTS_KEY_PREVIOUS": k1}))
	if cfg.DocumentsKey != strings.ToLower(k2) || cfg.DocumentsKeyPrevious != k1 {
		t.Errorf("keys = %q %q", cfg.DocumentsKey, cfg.DocumentsKeyPrevious)
	}
	if cfg := mustLoad(t, required(nil)); cfg.DocumentsKey != "" {
		t.Errorf("default key = %q", cfg.DocumentsKey)
	}
	mustFail(t, required(map[string]string{"DOCUMENTS_KEY": "short"}), "DOCUMENTS_KEY")
	mustFail(t, required(map[string]string{"DOCUMENTS_KEY_PREVIOUS": k1}), "DOCUMENTS_KEY_PREVIOUS")
	mustFail(t, required(map[string]string{"DOCUMENTS_KEY": k1, "DOCUMENTS_KEY_PREVIOUS": k1}), "DOCUMENTS_KEY_PREVIOUS")
}

func TestLoadBackupS3(t *testing.T) {
	cfg := mustLoad(t, required(nil))
	if cfg.BackupS3.Configured() {
		t.Errorf("S3 set up without variables: %+v", cfg.BackupS3)
	}
	s3 := map[string]string{
		"BACKUP_S3_ENDPOINT": "s3.example.com", "BACKUP_S3_BUCKET": "test-bucket", "BACKUP_S3_PREFIX": "/community",
		"BACKUP_S3_ACCESS_KEY_ID": "test-key-id", "BACKUP_S3_SECRET_ACCESS_KEY": "test-secret",
	}
	cfg = mustLoad(t, required(s3))
	got := cfg.BackupS3
	if !got.Configured() || got.Endpoint != "https://s3.example.com" || got.Prefix != "community/" || got.PathStyle != "auto" {
		t.Errorf("BackupS3 = %+v", got)
	}
	if v := fmt.Sprint(cfg.LogValue()); strings.Contains(v, "test-secret") || strings.Contains(v, "test-key-id") {
		t.Errorf("keys in the log: %s", v)
	}
	mustFail(t, required(map[string]string{"BACKUP_S3_BUCKET": "test-bucket"}), "BACKUP_S3_SECRET_ACCESS_KEY")
	bad := maps.Clone(s3)
	bad["BACKUP_S3_ENDPOINT"] = "https://s3.example.com/test-bucket"
	mustFail(t, required(bad), "BACKUP_S3_ENDPOINT")
	bad = maps.Clone(s3)
	bad["BACKUP_S3_PATH_STYLE"] = "sideways"
	mustFail(t, required(bad), "BACKUP_S3_PATH_STYLE")
}

func TestPublicURLLocal(t *testing.T) {
	for url, want := range map[string]bool{
		"http://localhost:8080":       true,
		"http://127.0.0.1:8080":       true,
		"https://localhost:8443":      true,
		"https://homes.example.com":   false,
		"https://box.tail1234.ts.net": false,
	} {
		if got := mustLoad(t, required(map[string]string{"PUBLIC_URL": url})).PublicURLLocal(); got != want {
			t.Errorf("%s: PublicURLLocal = %v, want %v", url, got, want)
		}
	}
	if (Config{}).PublicURLLocal() {
		t.Error("no PUBLIC_URL counts as local")
	}
}

func TestMetricsAddr(t *testing.T) {
	if cfg := mustLoad(t, required(nil)); cfg.MetricsAddr != "" {
		t.Errorf("metrics on by default: %q", cfg.MetricsAddr)
	}
	if cfg := mustLoad(t, required(map[string]string{"METRICS_ADDR": "[::]:9090"})); cfg.MetricsAddr != "[::]:9090" {
		t.Errorf("MetricsAddr = %q", cfg.MetricsAddr)
	}
	mustFail(t, required(map[string]string{"METRICS_ADDR": "9090"}), "METRICS_ADDR must be an address")
	mustFail(t, required(map[string]string{"METRICS_ADDR": ":8080"}), "another port than HTTP_ADDR")
	mustFail(t, required(map[string]string{"PORT": "9000", "METRICS_ADDR": "10.0.0.5:9000"}), "another port than HTTP_ADDR")
}
