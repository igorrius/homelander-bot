package backup_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

type fakeFiles struct {
	sent []string
	err  error
}

func (f *fakeFiles) Send(_ context.Context, labelID int64, name string, size int64, open func() (io.ReadCloser, error)) (int, error) {
	if f.err != nil {
		return 0, f.err
	}
	r, err := open()
	if err != nil {
		return 0, err
	}
	defer func() { _ = r.Close() }()
	if b, _ := io.ReadAll(r); int64(len(b)) != size || labelID != 7 {
		return 0, errors.New("wrong file or label")
	}
	f.sent = append(f.sent, name)
	return 1, nil
}

func telegramEngine(t *testing.T, publicKey, every string) (*backup.Engine, *fakeFiles, *time.Time) {
	t.Helper()
	db := sqlitetest.New(t)
	r := sqlite.NewRepos(db)
	files := &fakeFiles{}
	clock := at
	e := &backup.Engine{DB: db.DB, R: r, Dir: t.TempDir(), Now: func() time.Time { return clock }, Log: silent(), Files: files}
	s := domain.DefaultBackupSettings()
	s.PublicKey, s.TelegramLabelID, s.TelegramEvery = publicKey, 7, every
	if err := r.Backups.SaveSettings(ctx, s); err != nil {
		t.Fatal(err)
	}
	return e, files, &clock
}

func TestEngineSendsToTelegramOncePerDay(t *testing.T) {
	pub, _, _ := backup.Keygen()
	e, files, clock := telegramEngine(t, pub, domain.BackupEveryDay)
	for _, h := range []int{3, 9, 15, 27} { // three runs on the 28th, one on the 29th
		*clock = at.Add(time.Duration(h-3) * time.Hour)
		run, err := e.RunOnce(ctx, domain.BackupBySchedule)
		if err != nil || run.Status != domain.BackupOK {
			t.Fatalf("run at +%dh: %+v %v", h, run, err)
		}
	}
	if len(files.sent) != 2 || files.sent[0] != "homelander-20261128T030000Z.db.age" || files.sent[1] != "homelander-20261129T030000Z.db.age" {
		t.Errorf("sent %v", files.sent)
	}
}

func TestEngineTelegramNeedsEncryption(t *testing.T) {
	e, files, _ := telegramEngine(t, "", domain.BackupEveryBackup)
	run, err := e.RunOnce(ctx, domain.BackupBySchedule)
	if err != nil || run.Status != domain.BackupPartial || !strings.Contains(run.Error, "telegram: not sent") || len(files.sent) != 0 {
		t.Fatalf("run = %+v, %v, sent %v", run, err, files.sent)
	}
}

func TestEngineTelegramFailureIsRetriedNextRun(t *testing.T) {
	pub, _, _ := backup.Keygen()
	e, files, clock := telegramEngine(t, pub, domain.BackupEveryDay)
	files.err = errors.New("1 of 1 places did not get the file")
	run, _ := e.RunOnce(ctx, domain.BackupBySchedule)
	if run.Status != domain.BackupPartial || len(run.Destinations) != 2 || run.Destinations[1].OK {
		t.Fatalf("run = %+v", run)
	}
	// The failed day has no file yet, so the next run of the day tries again.
	files.err = nil
	*clock = at.Add(6 * time.Hour)
	if run, _ := e.RunOnce(ctx, domain.BackupBySchedule); run.Status != domain.BackupOK || len(files.sent) != 1 {
		t.Errorf("retry = %+v, sent %v", run, files.sent)
	}
}
