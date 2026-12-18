package domain_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// roleLabel returns a label the system keeps for a role (#426), after the roles' labels are synced.
func (c *chatEnv) roleLabel() domain.Label {
	c.t.Helper()
	c.must(c.r.Tx.InTx(ctx, func(ctx context.Context) error {
		return domain.SyncRoleLabels(ctx, c.r, c.clock.Now, "uk", domain.Actor{})
	}))
	ls, err := c.r.Labels.List(ctx)
	c.must(err)
	for _, l := range ls {
		if l.RoleID != nil {
			return l
		}
	}
	c.t.Fatal("no role label")
	return domain.Label{}
}

func TestNoticesRefuseRoleAndStatusLabels(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	ls := c.labels()
	kept := c.roleLabel()
	ordinary := c.mkLabel("registrars")
	save := func(ids ...int64) error {
		return ls.SaveNotifications(ctx, domain.NotificationSettings{Routes: map[string]domain.NoticeRoute{
			domain.NoticeApplications: {To: domain.NoticeToLabels, LabelIDs: ids}}}, actor(c.admin))
	}
	fieldErr(t, save(kept.ID), "routes.applications", "kept_label")
	fieldErr(t, save(ordinary.ID, kept.ID), "routes.applications", "kept_label")
	c.must(save(ordinary.ID))
}

func TestNoticeSavedToRoleLabelGoesToAdmins(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	kept := c.roleLabel()
	// A route saved before #426: written straight to the store, as an old database holds it.
	c.must(c.r.Notifications.Save(ctx, domain.NotificationSettings{Routes: map[string]domain.NoticeRoute{
		domain.NoticeApplications: {To: domain.NoticeToLabels, LabelIDs: []int64{kept.ID}}}}))
	n := c.notifier()
	var to []int64
	err := n.Notice(ctx, domain.NoticeApplications, func(string) (domain.OutMessage, error) { return domain.OutMessage{Text: "new"}, nil },
		func(userID int64) string { to = append(to, userID); return "test" })
	c.must(err)
	if len(to) == 0 || to[0] != c.admin.ID {
		t.Fatalf("the notice went to %v, not to the admins", to)
	}
}

func TestBackupsRefuseRoleLabels(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	files := &domain.BackupFiles{N: c.notifier(), Messengers: domain.Messengers{"telegram": c.msgr}, RetryWait: time.Second}
	svc := &domain.BackupService{R: c.r, Now: c.clock.Now, Files: files}
	kept := c.roleLabel()
	s := domain.DefaultBackupSettings()
	s.TelegramLabelID = kept.ID
	var ve *domain.ValidationError
	if err := svc.SaveSettings(ctx, s, actor(c.admin)); !errors.As(err, &ve) || ve.Fields["telegramLabelId"] != "kept_label" {
		t.Fatalf("err = %v", err)
	}
	// Saved before #426: the label is still shown, reaches nobody, and no file goes there.
	c.must(c.r.Backups.SaveSettings(ctx, s))
	st, err := svc.Status(ctx)
	if err != nil || st.TelegramLabel == nil || !st.TelegramLabel.Managed() || st.TelegramPlaces != 0 {
		t.Fatalf("status = %+v, %v", st, err)
	}
	if _, err := files.Send(ctx, kept.ID, "f.db.age", 1, opener("x")); !errors.Is(err, domain.ErrBackupLabelManaged) {
		t.Fatalf("send = %v", err)
	}
	if got := c.msgr.sentFiles(); len(got) != 0 {
		t.Fatalf("files sent: %+v", got)
	}
}
