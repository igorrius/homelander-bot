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
		out.Telegram = &backupTelegramDTO{LabelID: st.TelegramLabel.ID, LabelName: st.TelegramLabel.Name, Places: st.TelegramPlaces}
	}
	if st.LastOK != nil {
		out.LastSuccessAt = &st.LastOK.StartedAt
	}
	WriteJSON(w, http.StatusOK, out)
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
