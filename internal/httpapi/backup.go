package httpapi

import (
	"net/http"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// registerBackup adds the admin routes for database backups.
func registerBackup(h handlerCtx, routes map[string]http.HandlerFunc) {
	routes["GET /api/v1/admin/backup"] = h.getBackup
	routes["PUT /api/v1/admin/backup/settings"] = h.putBackupSettings
	routes["POST /api/v1/admin/backup/run"] = h.runBackup
}

type backupSettingsDTO struct {
	Enabled     bool   `json:"enabled"`
	EveryHours  int    `json:"everyHours"`
	AtHour      int    `json:"atHour"`
	KeepDaily   int    `json:"keepDaily"`
	KeepWeekly  int    `json:"keepWeekly"`
	KeepMonthly int    `json:"keepMonthly"`
	PublicKey   string `json:"publicKey"`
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
	Settings      backupSettingsDTO `json:"settings"`
	Dir           string            `json:"dir"`
	DisabledByEnv bool              `json:"disabledByEnv"`
	Runs          []backupRunDTO    `json:"runs"`
	LastSuccessAt *time.Time        `json:"lastSuccessAt"`
	NextAt        *time.Time        `json:"nextAt"`
	Stale         bool              `json:"stale"`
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
		Runs: []backupRunDTO{}, NextAt: st.Next, Stale: st.Stale}
	for _, run := range st.Runs {
		out.Runs = append(out.Runs, toBackupRun(run))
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
