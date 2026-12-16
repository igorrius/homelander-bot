// Package config loads the process configuration from environment variables.
// Every secret and every per-deployment value comes from here; nothing about a
// particular deployment is kept in the repository.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// UpdatesMode selects how the bot receives Telegram updates.
type UpdatesMode string

// Supported update modes.
const (
	UpdatesPolling UpdatesMode = "polling"
	UpdatesWebhook UpdatesMode = "webhook"
)

// SupportedLocales lists the languages the system ships texts for.
var SupportedLocales = []string{"uk", "en"}

const minSecretLen = 32

// exampleSecret is APP_SECRET in .env.example. The file is public, so a
// server that kept it would sign links anyone can forge: it does not start.
const exampleSecret = "change-me-to-32-random-bytes-or-more" //nolint:gosec // G101: the public placeholder, refused below

// DefaultMCPRedirectURIs covers Claude (web, Desktop, mobile), ChatGPT (its
// stable callback, used because we support RFC 9207) and loopback redirects
// of local clients such as Claude Code.
var DefaultMCPRedirectURIs = []string{
	"https://claude.ai/api/mcp/auth_callback",
	"https://claude.com/api/mcp/auth_callback",
	"https://chatgpt.com/connector_platform_oauth_redirect",
	"http://localhost:*",
	"http://127.0.0.1:*",
}

// webhookSecret is the character set Telegram accepts for secret_token.
var webhookSecret = regexp.MustCompile(`^[A-Za-z0-9_-]{1,256}$`)

// Config is the validated process configuration.
type Config struct {
	AppSecret []byte
	PublicURL *url.URL
	HTTPAddr  string
	// MetricsAddr serves /metrics on a listener of its own (empty: off). It
	// is for the internal network only and never shares the public port.
	MetricsAddr           string
	DatabasePath          string
	TelegramBotToken      string
	TelegramUpdates       UpdatesMode
	TelegramWebhookSecret string
	BootstrapAdminPhone   string
	DefaultLocale         string
	DefaultPhoneRegion    string
	// KEPTrustListURL is where the signatures module fetches the trusted list of qualified providers ("" = the
	// Central Certification Authority's).
	KEPTrustListURL string
	SessionIdleTTL        time.Duration
	SessionMaxTTL         time.Duration
	LogLevel              slog.Level
	// MCPRedirectURIs are the redirect URIs MCP agents may register (exact,
	// or http://localhost:* / http://127.0.0.1:* for any loopback port).
	MCPRedirectURIs []string
	// TrustProxy takes the client IP from the rightmost X-Forwarded-For entry
	// (set it behind Railway's proxy).
	TrustProxy bool
	// BackupDir is the local folder for database backups; by default
	// "backups" next to the database file. The schedule and everything else
	// are set in the admin panel.
	BackupDir string
	// DocumentsDir is the folder of the property module's scanned documents; by default "documents" next to the
	// database file (the same volume). Each file is backed up once on its own, not in the database backup.
	DocumentsDir string
	// DocumentsKey (DOCUMENTS_KEY) encrypts the stored documents when an admin turns that on: 64 hex digits. ""
	// means none. DocumentsKeyPrevious (DOCUMENTS_KEY_PREVIOUS) is the key before a change: files sealed with it stay
	// readable and move to the new key.
	DocumentsKey         string
	DocumentsKeyPrevious string
	// BackupDisabled stops scheduled backups whatever the panel says (for a
	// staging copy of production data).
	BackupDisabled bool
	// UpdateCheckDisabled stops the daily check for a newer release.
	UpdateCheckDisabled bool
	// BackupS3 is the S3-compatible storage backups are copied to; zero when
	// not set up.
	BackupS3 BackupS3
}

// BackupS3 is where backups are copied off the server. All of it comes from
// the environment, not the panel: a restore on a new host needs it before any
// database exists, and an admin session should not pick where data goes.
type BackupS3 struct {
	// Endpoint is the storage's URL, such as https://s3.example.com.
	Endpoint string
	// Region; "" lets the client ask the storage.
	Region string
	Bucket string
	// Prefix is put before every object name; "" or ending with "/".
	Prefix string
	// PathStyle: "auto", "path" or "virtual" (bucket in the host name).
	PathStyle       string
	AccessKeyID     string
	SecretAccessKey string
}

// Configured says whether S3 is set up.
func (s BackupS3) Configured() bool { return s.Bucket != "" }

// LoadBackupS3 reads the BACKUP_S3_* variables. All of the endpoint, bucket and
// both keys are needed once any of them is set. The backup and restore
// commands use it without loading the rest of the configuration.
func LoadBackupS3(getenv func(string) string) (BackupS3, error) {
	get := func(k string) string { return strings.TrimSpace(getenv(k)) }
	s := BackupS3{
		Endpoint:        get("BACKUP_S3_ENDPOINT"),
		Region:          get("BACKUP_S3_REGION"),
		Bucket:          get("BACKUP_S3_BUCKET"),
		Prefix:          strings.TrimLeft(get("BACKUP_S3_PREFIX"), "/"),
		PathStyle:       strings.ToLower(get("BACKUP_S3_PATH_STYLE")),
		AccessKeyID:     get("BACKUP_S3_ACCESS_KEY_ID"),
		SecretAccessKey: get("BACKUP_S3_SECRET_ACCESS_KEY"),
	}
	if s.Endpoint == "" && s.Bucket == "" && s.AccessKeyID == "" && s.SecretAccessKey == "" {
		return BackupS3{}, nil
	}
	var errs []error
	for _, kv := range [][2]string{{"BACKUP_S3_ENDPOINT", s.Endpoint}, {"BACKUP_S3_BUCKET", s.Bucket},
		{"BACKUP_S3_ACCESS_KEY_ID", s.AccessKeyID}, {"BACKUP_S3_SECRET_ACCESS_KEY", s.SecretAccessKey}} {
		if kv[1] == "" {
			errs = append(errs, fmt.Errorf("%s is required when S3 backups are set up", kv[0]))
		}
	}
	if s.Endpoint != "" {
		if !strings.Contains(s.Endpoint, "://") {
			s.Endpoint = "https://" + s.Endpoint
		}
		u, err := url.Parse(s.Endpoint)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || (u.Path != "" && u.Path != "/") {
			errs = append(errs, errors.New("BACKUP_S3_ENDPOINT must be the storage's address such as https://s3.example.com, without the bucket"))
		}
	}
	if s.Prefix != "" && !strings.HasSuffix(s.Prefix, "/") {
		s.Prefix += "/"
	}
	switch s.PathStyle {
	case "":
		s.PathStyle = "auto"
	case "auto", "path", "virtual":
	default:
		errs = append(errs, errors.New("BACKUP_S3_PATH_STYLE must be auto, path or virtual"))
	}
	if err := errors.Join(errs...); err != nil {
		return BackupS3{}, err
	}
	return s, nil
}

// Load reads and validates the configuration. All problems are reported
// together so a deployment can be fixed in one pass.
func Load(getenv func(string) string) (Config, error) {
	var errs []error
	get := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}
	need := func(key string) string {
		v := get(key, "")
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", key))
		}
		return v
	}
	duration := func(key, def string) time.Duration {
		d, err := time.ParseDuration(get(key, def))
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s must be a positive duration such as 12h", key))
		}
		return d
	}

	cfg := Config{
		DatabasePath:        DatabasePath(getenv),
		TelegramBotToken:    need("TELEGRAM_BOT_TOKEN"),
		BootstrapAdminPhone: get("BOOTSTRAP_ADMIN_PHONE", ""),
		DefaultLocale:       get("DEFAULT_LOCALE", "uk"),
		DefaultPhoneRegion:  strings.ToUpper(get("DEFAULT_PHONE_REGION", "UA")),
		KEPTrustListURL:     get("KEP_TRUST_LIST_URL", ""),
		SessionIdleTTL:      duration("SESSION_IDLE_TTL", "168h"),
		SessionMaxTTL:       duration("SESSION_MAX_TTL", "168h"),
	}
	// The idle default never exceeds a shorter maximum someone set: before 1.17 it was 12h, and an
	// install with, say, SESSION_MAX_TTL=72h must still start.
	if get("SESSION_IDLE_TTL", "") == "" && cfg.SessionMaxTTL > 0 && cfg.SessionMaxTTL < cfg.SessionIdleTTL {
		cfg.SessionIdleTTL = cfg.SessionMaxTTL
	}

	if s := need("APP_SECRET"); s != "" {
		switch {
		case len(s) < minSecretLen:
			errs = append(errs, fmt.Errorf("APP_SECRET must be at least %d bytes", minSecretLen))
		case s == exampleSecret:
			errs = append(errs, errors.New("APP_SECRET is the example from .env.example; set your own (openssl rand -hex 32)"))
		}
		cfg.AppSecret = []byte(s)
	}

	if raw := need("PUBLIC_URL"); raw != "" {
		u, err := parsePublicURL(raw)
		if err != nil {
			errs = append(errs, err)
		}
		cfg.PublicURL = u
	}

	cfg.HTTPAddr = get("HTTP_ADDR", "")
	if cfg.HTTPAddr == "" {
		cfg.HTTPAddr = ":8080"
		if p := get("PORT", ""); p != "" {
			cfg.HTTPAddr = ":" + p
		}
	}

	if cfg.MetricsAddr = get("METRICS_ADDR", ""); cfg.MetricsAddr != "" {
		_, port, err := net.SplitHostPort(cfg.MetricsAddr)
		_, httpPort, _ := net.SplitHostPort(cfg.HTTPAddr)
		switch {
		case err != nil || port == "":
			errs = append(errs, errors.New("METRICS_ADDR must be an address such as :9090 or 10.0.0.5:9090"))
		case port == httpPort:
			errs = append(errs, errors.New("METRICS_ADDR must use another port than HTTP_ADDR: metrics are never served on the public port"))
		}
	}

	switch mode := UpdatesMode(get("TELEGRAM_UPDATES", string(UpdatesPolling))); mode {
	case UpdatesPolling:
		cfg.TelegramUpdates = mode
	case UpdatesWebhook:
		cfg.TelegramUpdates = mode
		cfg.TelegramWebhookSecret = need("TELEGRAM_WEBHOOK_SECRET")
		if cfg.TelegramWebhookSecret != "" && !webhookSecret.MatchString(cfg.TelegramWebhookSecret) {
			errs = append(errs, errors.New("TELEGRAM_WEBHOOK_SECRET must be 1–256 characters of A-Z, a-z, 0-9, _ and - (Telegram's rule); e.g. `openssl rand -hex 32`"))
		}
	default:
		errs = append(errs, fmt.Errorf("TELEGRAM_UPDATES must be %q or %q", UpdatesPolling, UpdatesWebhook))
	}

	if !slices.Contains(SupportedLocales, cfg.DefaultLocale) {
		errs = append(errs, fmt.Errorf("DEFAULT_LOCALE must be one of %v", SupportedLocales))
	}

	if cfg.SessionIdleTTL > 0 && cfg.SessionMaxTTL > 0 && cfg.SessionMaxTTL < cfg.SessionIdleTTL {
		errs = append(errs, errors.New("SESSION_MAX_TTL must not be shorter than SESSION_IDLE_TTL"))
	}

	switch v := strings.ToLower(get("TRUST_PROXY", "false")); v {
	case "true", "1", "yes":
		cfg.TrustProxy = true
	case "false", "0", "no":
	default:
		errs = append(errs, errors.New("TRUST_PROXY must be true or false"))
	}

	cfg.MCPRedirectURIs = DefaultMCPRedirectURIs
	if raw := get("MCP_REDIRECT_URIS", ""); raw != "" {
		cfg.MCPRedirectURIs = nil
		for _, p := range strings.Split(raw, ",") {
			p = strings.TrimSpace(p)
			if p == "" {
				continue
			}
			u, err := url.Parse(strings.Replace(p, ":*", "", 1))
			if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
				errs = append(errs, fmt.Errorf("MCP_REDIRECT_URIS: %q is not an http(s) URL", p))
				continue
			}
			cfg.MCPRedirectURIs = append(cfg.MCPRedirectURIs, p)
		}
	}

	cfg.BackupDir = BackupDir(getenv, cfg.DatabasePath)
	cfg.DocumentsDir = DocumentsDir(getenv, cfg.DatabasePath)
	cfg.DocumentsKey = strings.ToLower(get("DOCUMENTS_KEY", ""))
	cfg.DocumentsKeyPrevious = strings.ToLower(get("DOCUMENTS_KEY_PREVIOUS", ""))
	for _, k := range []struct{ name, v string }{{"DOCUMENTS_KEY", cfg.DocumentsKey}, {"DOCUMENTS_KEY_PREVIOUS", cfg.DocumentsKeyPrevious}} {
		if k.v != "" && !documentsKey.MatchString(k.v) {
			errs = append(errs, fmt.Errorf("%s must be 64 hex digits (openssl rand -hex 32)", k.name))
		}
	}
	if cfg.DocumentsKeyPrevious != "" && cfg.DocumentsKey == "" {
		errs = append(errs, errors.New("DOCUMENTS_KEY_PREVIOUS is set without DOCUMENTS_KEY"))
	}
	if cfg.DocumentsKeyPrevious != "" && cfg.DocumentsKeyPrevious == cfg.DocumentsKey {
		errs = append(errs, errors.New("DOCUMENTS_KEY_PREVIOUS is the same as DOCUMENTS_KEY"))
	}
	switch v := strings.ToLower(get("BACKUP_DISABLED", "false")); v {
	case "true", "1", "yes":
		cfg.BackupDisabled = true
	case "false", "0", "no":
	default:
		errs = append(errs, errors.New("BACKUP_DISABLED must be true or false"))
	}
	switch v := strings.ToLower(get("UPDATE_CHECK_DISABLED", "false")); v {
	case "true", "1", "yes":
		cfg.UpdateCheckDisabled = true
	case "false", "0", "no":
	default:
		errs = append(errs, errors.New("UPDATE_CHECK_DISABLED must be true or false"))
	}
	if s3, err := LoadBackupS3(getenv); err != nil {
		errs = append(errs, err)
	} else {
		cfg.BackupS3 = s3
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(get("LOG_LEVEL", "info"))); err != nil {
		errs = append(errs, errors.New("LOG_LEVEL must be debug, info, warn or error"))
	}

	if err := errors.Join(errs...); err != nil {
		return Config{}, fmt.Errorf("configuration: %w", err)
	}
	return cfg, nil
}

// DatabasePath is DATABASE_PATH or its default. The backup and restore
// commands use it without loading the rest of the configuration.
func DatabasePath(getenv func(string) string) string {
	if v := strings.TrimSpace(getenv("DATABASE_PATH")); v != "" {
		return v
	}
	return "./data/homelander.db"
}

// BackupDir is BACKUP_DIR, or "backups" next to the database file.
func BackupDir(getenv func(string) string, databasePath string) string {
	if v := strings.TrimSpace(getenv("BACKUP_DIR")); v != "" {
		return v
	}
	return filepath.Join(filepath.Dir(databasePath), "backups")
}

var documentsKey = regexp.MustCompile(`^[0-9a-f]{64}$`)

// DocumentsDir is DOCUMENTS_DIR, or "documents" next to the database file.
func DocumentsDir(getenv func(string) string, databasePath string) string {
	if v := strings.TrimSpace(getenv("DOCUMENTS_DIR")); v != "" {
		return v
	}
	return filepath.Join(filepath.Dir(databasePath), "documents")
}

func parsePublicURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, errors.New("PUBLIC_URL must be an absolute URL such as https://example.com")
	}
	if u.Scheme != "https" && (u.Scheme != "http" || !thisComputer(u)) {
		return nil, errors.New("PUBLIC_URL must use https (http is allowed only for localhost)")
	}
	return u, nil
}

// NoDomainDocsURL is the guide to getting a public address without a domain.
const NoDomainDocsURL = "https://igorrius.github.io/homelander-bot/no-domain"

// thisComputer reports whether u opens only on the machine itself.
func thisComputer(u *url.URL) bool {
	return u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1"
}

// PublicURLLocal reports whether PUBLIC_URL works only on this computer, so
// residents cannot open the links the bot hands out.
func (c Config) PublicURLLocal() bool { return c.PublicURL != nil && thisComputer(c.PublicURL) }

// LogValue keeps secrets out of logs.
func (c Config) LogValue() slog.Value {
	const redacted = "[redacted]"
	publicURL := ""
	if c.PublicURL != nil {
		publicURL = c.PublicURL.String()
	}
	secret := func(v string) string {
		if v == "" {
			return ""
		}
		return redacted
	}
	return slog.GroupValue(
		slog.String("AppSecret", secret(string(c.AppSecret))),
		slog.String("PublicURL", publicURL),
		slog.String("HTTPAddr", c.HTTPAddr),
		slog.String("MetricsAddr", c.MetricsAddr),
		slog.String("DatabasePath", c.DatabasePath),
		slog.String("TelegramBotToken", secret(c.TelegramBotToken)),
		slog.String("TelegramUpdates", string(c.TelegramUpdates)),
		slog.String("TelegramWebhookSecret", secret(c.TelegramWebhookSecret)),
		slog.Bool("BootstrapAdminPhoneSet", c.BootstrapAdminPhone != ""),
		slog.String("DefaultLocale", c.DefaultLocale),
		slog.String("DefaultPhoneRegion", c.DefaultPhoneRegion),
		slog.String("SessionIdleTTL", c.SessionIdleTTL.String()),
		slog.String("SessionMaxTTL", c.SessionMaxTTL.String()),
		slog.String("LogLevel", c.LogLevel.String()),
		slog.Bool("TrustProxy", c.TrustProxy),
		slog.String("BackupDir", c.BackupDir),
		slog.String("DocumentsDir", c.DocumentsDir),
		slog.Bool("DocumentsKeySet", c.DocumentsKey != ""),
		slog.Bool("DocumentsKeyPreviousSet", c.DocumentsKeyPrevious != ""),
		slog.Bool("BackupDisabled", c.BackupDisabled),
		slog.Bool("UpdateCheckDisabled", c.UpdateCheckDisabled),
		slog.String("BackupS3Endpoint", c.BackupS3.Endpoint),
		slog.String("BackupS3Bucket", c.BackupS3.Bucket),
		slog.String("BackupS3AccessKeyID", secret(c.BackupS3.AccessKeyID)),
		slog.String("BackupS3SecretAccessKey", secret(c.BackupS3.SecretAccessKey)),
	)
}
