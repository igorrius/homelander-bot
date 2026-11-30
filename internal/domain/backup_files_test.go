package domain_test

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestTelegramDue(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 28, 15, 0, 0, 0, time.UTC) // a Saturday
	at := func(s string) *time.Time { v, _ := time.Parse(time.RFC3339, s); return &v }
	cases := []struct {
		every string
		last  *time.Time
		want  bool
	}{
		{domain.BackupEveryDay, nil, true},
		{domain.BackupEveryDay, at("2026-11-28T03:00:00Z"), false},
		{domain.BackupEveryDay, at("2026-11-27T21:00:00Z"), true},
		{domain.BackupEveryWeek, at("2026-11-23T03:00:00Z"), false}, // Monday of the same ISO week
		{domain.BackupEveryWeek, at("2026-11-22T21:00:00Z"), true},  // Sunday before
		{domain.BackupEveryBackup, at("2026-11-28T14:59:00Z"), true},
	}
	for _, c := range cases {
		s := domain.DefaultBackupSettings()
		s.TelegramLabelID, s.TelegramEvery = 1, c.every
		if got := s.TelegramDue(c.last, now); got != c.want {
			t.Errorf("%s after %v = %v, want %v", c.every, c.last, got, c.want)
		}
	}
	if s := domain.DefaultBackupSettings(); s.TelegramDue(nil, now) {
		t.Error("due without a label")
	}
}

func opener(body string) func() (io.ReadCloser, error) {
	return func() (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(body)), nil }
}

func TestBackupFilesSendToLabel(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	files := &domain.BackupFiles{N: c.notifier(), Messengers: domain.Messengers{"telegram": c.msgr}, RetryWait: time.Second}
	ch, topic := c.acceptedForum(superGroup, "9")
	backups := c.mkLabel("backups")
	c.bind(backups, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID}, domain.LabelTarget{Type: domain.TargetTopic, ID: topic.ID})

	if n, err := files.Places(ctx, backups.ID); err != nil || n != 2 {
		t.Fatalf("places = %d, %v", n, err)
	}
	n, err := files.Send(ctx, backups.ID, "homelander-20261128T030000Z.db.age", 3<<20, opener("ciphertext"))
	if err != nil || n != 2 {
		t.Fatalf("send = %d, %v", n, err)
	}
	got := c.msgr.sentFiles()
	if len(got) != 2 || string(got[1].Data) != "ciphertext" || got[1].To.ThreadID != "9" || got[0].Name != "homelander-20261128T030000Z.db.age" {
		t.Fatalf("files = %+v", got)
	}
	if !strings.Contains(got[0].Caption, "homelander-20261128T030000Z.db.age") || !strings.Contains(got[0].Caption, "3.0 MB") {
		t.Errorf("caption = %q", got[0].Caption)
	}
	if len(c.pending()) != 0 {
		t.Error("a backup file went through the outbox")
	}

	// One place fails for good, one asks to wait briefly and then works.
	c.msgr.sendErrs = []error{&domain.SendError{Kind: domain.SendChatGone, Err: errors.New("kicked")},
		&domain.SendError{Kind: domain.SendRetry, RetryAfter: time.Millisecond, Err: errors.New("slow down")}}
	n, err = files.Send(ctx, backups.ID, "f.db.age", 1, opener("x"))
	if n != 1 || err == nil || !strings.Contains(err.Error(), "1 of 2 places") {
		t.Errorf("partial send = %d, %v", n, err)
	}

	empty := c.mkLabel("nobody")
	if _, err := files.Send(ctx, empty.ID, "f.db.age", 1, opener("x")); err == nil {
		t.Error("a label without places was accepted")
	}
}

func TestBackupSettingsTelegramValidation(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	svc := &domain.BackupService{R: c.r, Now: c.clock.Now, Files: &domain.BackupFiles{N: c.notifier(), Messengers: domain.Messengers{"telegram": c.msgr}}}
	a := domain.Actor{UserID: &c.admin.ID}
	s := domain.DefaultBackupSettings()
	s.TelegramLabelID, s.TelegramEvery = 999, "hourly"
	var ve *domain.ValidationError
	if err := svc.SaveSettings(ctx, s, a); !errors.As(err, &ve) || ve.Fields["telegramLabelId"] != "not_found" || ve.Fields["telegramEvery"] != "invalid" {
		t.Fatalf("err = %v", err)
	}
	l := c.mkLabel("backups")
	ch, _ := c.acceptedForum(superGroup, "9")
	c.bind(l, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID})
	s.TelegramLabelID, s.TelegramEvery = l.ID, domain.BackupEveryWeek
	if err := svc.SaveSettings(ctx, s, a); err != nil {
		t.Fatal(err)
	}
	st, err := svc.Status(ctx)
	if err != nil || st.TelegramLabel == nil || st.TelegramLabel.Name != "backups" || st.TelegramPlaces != 1 {
		t.Fatalf("status = %+v, %v", st, err)
	}
	c.must(c.r.Labels.Delete(ctx, l.ID))
	if st, _ := svc.Status(ctx); st.TelegramLabel != nil {
		t.Errorf("deleted label still shown: %+v", st.TelegramLabel)
	}
}
