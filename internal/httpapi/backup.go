package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerBackup adds the admin routes for database backups.
func registerBackup(h handlerCtx, routes map[string]adminRoute) {
	routes["GET /api/v1/admin/backup"] = adminRoute{domain.PermBackupsManage, h.getBackup}
	routes["PUT /api/v1/admin/backup/settings"] = adminRoute{domain.PermBackupsManage, h.putBackupSettings}
	routes["POST /api/v1/admin/backup/run"] = adminRoute{domain.PermBackupsManage, h.runBackup}
	routes["POST /api/v1/admin/backup/s3/test"] = adminRoute{domain.PermBackupsManage, h.testBackupS3}
	routes["PUT /api/v1/admin/backup/documents-encryption"] = adminRoute{domain.PermBackupsManage, h.putDocumentEncryption}
	routes["POST /api/v1/admin/backup/documents-key"] = adminRoute{domain.PermBackupsManage, h.newDocumentsKey}
}

type backupSettingsDTO struct {
	Enabled     bool   `json:"enabled"`
	EveryHours  int    `json:"everyHours"`
	AtHour      int    `json:"atHour"`
	KeepDaily   int    `json:"keepDaily"`
	KeepWeekly  int    `json:"keepWeekly"`
	KeepMonthly int    `json:"keepMonthly"`
	PublicKey   string `json:"publicKey"`
	S3Enabled   bool   `json:"s3Enabled"`
	// TelegramLabelID: 0 sends nothing to Telegram.
	TelegramLabelID int64  `json:"telegramLabelId"`
	TelegramEvery   string `json:"telegramEvery"`
}

// backupTelegramDTO is the label backup files go to and how many places it reaches.
type backupTelegramDTO struct {
	LabelID   int64  `json:"labelId"`
	LabelName string `json:"labelName"`
	Places    int    `json:"places"`
	// Kept: the label is kept for a role or a residency status, so files do not go there (#426).
	Kept bool `json:"kept"`
}

// backupS3DTO is the S3 storage set up in the environment; the keys are never
// sent, only that they are set (they must be, for S3 to be set up).
type backupS3DTO struct {
	Endpoint string `json:"endpoint"`
	Region   string `json:"region"`
	Bucket   string `json:"bucket"`
	Prefix   string `json:"prefix"`
	KeysSet  bool   `json:"keysSet"`
}

type backupDestDTO struct {
	Name  string `json:"name"`
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

type backupRunDTO struct {
	ID           int64           `json:"id"`
	StartedAt    time.Time       `json:"startedAt"`
	FinishedAt   *time.Time      `json:"finishedAt"`
	Trigger      string          `json:"trigger"`
	Status       string          `json:"status"`
	File         string          `json:"file"`
	Size         int64           `json:"size"`
	Encrypted    bool            `json:"encrypted"`
	Destinations []backupDestDTO `json:"destinations"`
	Error        string          `json:"error"`
}

type backupStatusDTO struct {
	Settings      backupSettingsDTO  `json:"settings"`
	Dir           string             `json:"dir"`
	S3            *backupS3DTO       `json:"s3"`
	Telegram      *backupTelegramDTO `json:"telegram"`
	DisabledByEnv bool               `json:"disabledByEnv"`
	Runs          []backupRunDTO     `json:"runs"`
	LastSuccessAt *time.Time         `json:"lastSuccessAt"`
	NextAt        *time.Time         `json:"nextAt"`
	Stale         bool               `json:"stale"`
	Partial       bool               `json:"partial"`
	// Documents counts the property documents and their own backups (each file once, S3 or Telegram).
	Documents documentBackupDTO `json:"documents"`
	// DocumentEncryption is how the stored files are kept on the volume; null when not available.
	DocumentEncryption *documentEncryptionDTO `json:"documentEncryption"`
	// Files is where the stored files are when S3 storage is set up; null otherwise.
	Files *filePlaceDTO `json:"files"`
}

// filePlaceDTO: with inS3 the files live in S3 next to their backup copies (one place of loss).
type filePlaceDTO struct {
	InS3      bool   `json:"inS3"`
	Server    int    `json:"server"`
	S3        int    `json:"s3"`
	Pending   int    `json:"pending"`
	Moving    bool   `json:"moving"`
	LastError string `json:"lastError"`
}

type documentEncryptionDTO struct {
	Enabled    bool   `json:"enabled"`
	KeyID      string `json:"keyId"`
	Plain      int    `json:"plain"`
	Sealed     int    `json:"sealed"`
	OldKey     int    `json:"oldKey"`
	UnknownKey int    `json:"unknownKey"`
	Pending    int    `json:"pending"`
	Converting bool   `json:"converting"`
	LastError  string `json:"lastError"`
	// Problem: "unknown_key", "no_key" or "".
	Problem string `json:"problem"`
}

type documentBackupDTO struct {
	Total     int    `json:"total"`
	BackedUp  int    `json:"backedUp"`
	Waiting   int    `json:"waiting"`
	LastError string `json:"lastError"`
}

func toBackupRun(r domain.BackupRun) backupRunDTO {
	d := backupRunDTO{ID: r.ID, StartedAt: r.StartedAt, FinishedAt: r.FinishedAt, Trigger: r.Trigger, Status: r.Status,
		File: r.File, Size: r.Size, Encrypted: r.Encrypted, Error: r.Error, Destinations: []backupDestDTO{}}
	for _, x := range r.Destinations {
		d.Destinations = append(d.Destinations, backupDestDTO(x))
	}
	return d
}

func (h handlerCtx) getBackup(w http.ResponseWriter, r *http.Request) {
	st, err := h.api.Backups.Status(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := backupStatusDTO{Settings: backupSettingsDTO(st.Settings), Dir: st.Dir, DisabledByEnv: st.DisabledByEnv,
		Runs: []backupRunDTO{}, NextAt: st.Next, Stale: st.Stale, Partial: st.Partial, Documents: documentBackupDTO(st.Documents)}
	for _, run := range st.Runs {
		out.Runs = append(out.Runs, toBackupRun(run))
	}
	if st.S3 != nil {
		out.S3 = &backupS3DTO{Endpoint: st.S3.Endpoint, Region: st.S3.Region, Bucket: st.S3.Bucket, Prefix: st.S3.Prefix, KeysSet: true}
	}
	if st.TelegramLabel != nil {
		out.Telegram = &backupTelegramDTO{LabelID: st.TelegramLabel.ID, LabelName: st.TelegramLabel.Name, Places: st.TelegramPlaces,
			Kept: st.TelegramLabel.Managed()}
	}
	if st.LastOK != nil {
		out.LastSuccessAt = &st.LastOK.StartedAt
	}
	if e := st.DocumentEncryption; e != nil {
		out.DocumentEncryption = &documentEncryptionDTO{Enabled: e.Enabled, KeyID: e.KeyID, Plain: e.Stats.Plain,
			Sealed: e.Stats.Sealed, OldKey: e.Stats.OldKey, UnknownKey: e.Stats.UnknownKey, Pending: e.Pending(),
			Converting: e.Converting, LastError: e.LastError, Problem: e.Problem()}
	}
	if f := st.Files; f != nil {
		out.Files = &filePlaceDTO{InS3: f.InS3, Server: f.Stats.Server, S3: f.Stats.S3, Pending: f.Pending(), Moving: f.Moving,
			LastError: f.LastError}
	}
	WriteJSON(w, http.StatusOK, out)
}

// putDocumentEncryption turns the encryption of the stored documents on or off; the files follow in the background.
func (h handlerCtx) putDocumentEncryption(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled bool `json:"enabled"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if h.api.Backups.Encryption == nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	if err := h.api.Backups.Encryption.SetEnabled(r.Context(), in.Enabled, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getBackup(w, r)
}

// newDocumentsKey makes a documents key for the admin to keep and set as DOCUMENTS_KEY; it is never stored.
func (h handlerCtx) newDocumentsKey(w http.ResponseWriter, r *http.Request) {
	if h.api.Backups.Encryption == nil {
		h.fail(w, domain.ErrNotFound)
		return
	}
	key, err := h.api.Backups.Encryption.GenerateKey(r.Context(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	WriteJSON(w, http.StatusOK, map[string]string{"key": key})
}

func (h handlerCtx) putBackupSettings(w http.ResponseWriter, r *http.Request) {
	var in backupSettingsDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Backups.SaveSettings(r.Context(), domain.BackupSettings(in), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getBackup(w, r)
}

func (h handlerCtx) runBackup(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Backups.RunNow(r.Context(), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

type backupTestDTO struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
}

// testBackupS3 answers 200 with the outcome: a failed test is a result for the
// admin to read, not a failed request.
func (h handlerCtx) testBackupS3(w http.ResponseWriter, r *http.Request) {
	err := h.api.Backups.TestS3(r.Context())
	if errors.Is(err, domain.ErrNotFound) {
		h.fail(w, err)
		return
	}
	out := backupTestDTO{OK: err == nil}
	if err != nil {
		out.Error = err.Error()
	}
	WriteJSON(w, http.StatusOK, out)
}
