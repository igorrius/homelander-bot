package domain_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func TestBackupSlots(t *testing.T) {
	t.Parallel()
	d := func(day, h, m int) time.Time { return time.Date(2026, 11, day, h, m, 0, 0, time.UTC) }
	cases := []struct {
		every, at int
		now       time.Time
		last      time.Time
	}{
		{24, 3, d(28, 2, 0), d(27, 3, 0)},
		{24, 3, d(28, 3, 0), d(28, 3, 0)},
		{24, 3, d(28, 23, 59), d(28, 3, 0)},
		{6, 3, d(28, 2, 0), d(27, 21, 0)},
		{6, 3, d(28, 10, 0), d(28, 9, 0)},
		{12, 20, d(28, 9, 0), d(28, 8, 0)},
		{12, 20, d(28, 7, 0), d(27, 20, 0)},
	}
	for _, c := range cases {
		s := domain.BackupSettings{Enabled: true, EveryHours: c.every, AtHour: c.at}
		if got := s.LastSlot(c.now); !got.Equal(c.last) {
			t.Errorf("every %d at %d, now %v: last slot %v, want %v", c.every, c.at, c.now, got, c.last)
		}
		if got := s.NextSlot(c.now); !got.Equal(c.last.Add(time.Duration(c.every) * time.Hour)) {
			t.Errorf("every %d at %d, now %v: next slot %v", c.every, c.at, c.now, got)
		}
	}
}

func TestBackupDue(t *testing.T) {
	t.Parallel()
	s := domain.DefaultBackupSettings()
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	before := time.Date(2026, 11, 28, 2, 0, 0, 0, time.UTC)
	after := time.Date(2026, 11, 28, 3, 0, 5, 0, time.UTC)
	if !s.Due(nil, now) {
		t.Error("never backed up: want due")
	}
	if !s.Due(&before, now) {
		t.Error("last attempt before today's slot: want due (catch up)")
	}
	if s.Due(&after, now) {
		t.Error("attempted after the slot: want not due")
	}
	s.Enabled = false
	if s.Due(nil, now) {
		t.Error("disabled: want not due")
	}
}

type queued struct{ n int }

func (q *queued) Trigger() bool { q.n++; return q.n == 1 }

func TestBackupServiceSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	r := sqlite.NewRepos(sqlitetest.New(t))
	now := time.Date(2026, 11, 28, 10, 0, 0, 0, time.UTC)
	runner := &queued{}
	svc := &domain.BackupService{R: r, Now: func() time.Time { return now }, Runner: runner, Dir: "/data/backups"}
	admin := int64(1)
	a := domain.Actor{UserID: &admin, IP: "203.0.113.1"}

	st, err := svc.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if st.Settings != domain.DefaultBackupSettings() || !st.Stale || st.Next == nil || st.Dir != "/data/backups" {
		t.Fatalf("default status = %+v", st)
	}

	bad := domain.BackupSettings{EveryHours: 7, AtHour: 24, KeepDaily: 0, KeepWeekly: -1, KeepMonthly: 101, PublicKey: "age1nope"}
	var verr *domain.ValidationError
	if err := svc.SaveSettings(ctx, bad, a); !errors.As(err, &verr) || len(verr.Fields) != 6 {
		t.Fatalf("bad settings: %v", err)
	}

	good := domain.BackupSettings{Enabled: true, EveryHours: 12, AtHour: 1, KeepDaily: 3, KeepWeekly: 2, KeepMonthly: 1,
		PublicKey: " age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p "}
	if err := svc.SaveSettings(ctx, good, a); err != nil {
		t.Fatal(err)
	}
	got, _ := r.Backups.Settings(ctx)
	if got.EveryHours != 12 || got.PublicKey != "age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p" {
		t.Errorf("saved = %+v", got)
	}
	entries, _, _ := r.Audit.List(ctx, domain.AuditFilter{Limit: 5})
	if len(entries) != 1 || entries[0].Action != domain.ActBackupSettingsSaved || entries[0].Details["publicKey"] == nil {
		t.Fatalf("audit = %+v", entries)
	}

	// A recent success: not stale.
	id, _ := r.Backups.StartRun(ctx, domain.BackupRun{StartedAt: now.Add(-time.Hour), Trigger: domain.BackupBySchedule})
	fin := now
	_ = r.Backups.FinishRun(ctx, domain.BackupRun{ID: id, FinishedAt: &fin, Status: domain.BackupOK, File: "f.db"})
	if st, _ := svc.Status(ctx); st.Stale || st.Partial || st.LastOK == nil || len(st.Runs) != 1 {
		t.Errorf("after success = %+v", st)
	}

	// The local copy was written but S3 failed: still a backup, but partial.
	id, _ = r.Backups.StartRun(ctx, domain.BackupRun{StartedAt: now, Trigger: domain.BackupBySchedule})
	_ = r.Backups.FinishRun(ctx, domain.BackupRun{ID: id, FinishedAt: &fin, Status: domain.BackupPartial, File: "g.db"})
	if st, _ := svc.Status(ctx); st.Stale || !st.Partial || st.LastOK == nil || st.LastOK.File != "g.db" {
		t.Errorf("after partial = %+v", st)
	}

	if err := svc.RunNow(ctx, a); err != nil {
		t.Fatal(err)
	}
	if err := svc.RunNow(ctx, a); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("second run now: %v", err)
	}
}
