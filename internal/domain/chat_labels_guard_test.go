package domain_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestChatLabelsGuard: a chat or a forum topic is no way round the guarded labels either. chats.manage alone does not
// let a person put the backup label or a notice-route label on a group they sit in, or take it off; the guard is the
// same one people go through.
func TestChatLabelsGuard(t *testing.T) {
	t.Parallel()
	c := newChatEnv(t)
	ls := c.labels()
	mgr := c.mkUser("+380500000030", holding(c.mkRole("chatmgr", domain.PermChatsManage).Key))
	backer := c.mkUser("+380500000031", holding(c.mkRole("chatbacker", domain.PermChatsManage, domain.PermBackupsManage).Key))
	router := c.mkUser("+380500000032", holding(c.mkRole("chatrouter", domain.PermChatsManage, domain.PermNotificationsManage).Key))
	chat, topic := c.acceptedForum("-100777", "5")
	plain, backup, notice := c.mkLabel("plain"), c.mkLabel("backups"), c.mkLabel("applications")
	st, err := c.r.Backups.Settings(ctx)
	c.must(err)
	st.TelegramLabelID = backup.ID
	c.must(c.r.Backups.SaveSettings(ctx, st))
	c.must(c.r.Notifications.Save(ctx, domain.NotificationSettings{Routes: map[string]domain.NoticeRoute{
		domain.NoticeApplications: {To: domain.NoticeToLabels, LabelIDs: []int64{notice.ID}}}}))

	for _, tg := range []domain.LabelTarget{
		{Type: domain.TargetChat, ID: chat.ID},
		{Type: domain.TargetTopic, ID: topic.ID},
	} {
		labelsOf := func() []int64 {
			got, _ := c.r.Labels.LabelsOf(ctx, tg)
			return got
		}
		refused := func(name string, ids []int64, by domain.User) {
			t.Helper()
			before := labelsOf()
			if err := ls.SetLabels(ctx, tg, ids, actor(by)); !errors.Is(err, domain.ErrForbidden) {
				t.Errorf("%s %s = %v; want ErrForbidden", tg.Type, name, err)
			}
			if after := labelsOf(); !reflect.DeepEqual(after, before) {
				t.Errorf("%s %s stored labels %v (had %v)", tg.Type, name, after, before)
			}
		}
		allowed := func(name string, ids []int64, by domain.Actor) {
			t.Helper()
			if err := ls.SetLabels(ctx, tg, ids, by); err != nil {
				t.Errorf("%s %s = %v", tg.Type, name, err)
			}
		}

		allowed("a plain label", []int64{plain.ID}, actor(mgr))
		refused("the backup label without backups.manage", []int64{plain.ID, backup.ID}, mgr)
		allowed("the backup label with backups.manage", []int64{plain.ID, backup.ID}, actor(backer))
		refused("taking the backup label without backups.manage", []int64{plain.ID}, mgr)
		allowed("keeping the backup label as it is", []int64{backup.ID}, actor(mgr))
		refused("a notice label without notifications.manage", []int64{backup.ID, notice.ID}, mgr)
		allowed("a notice label with notifications.manage", []int64{backup.ID, notice.ID}, actor(router))
		allowed("the system", []int64{plain.ID}, domain.Actor{})
	}
}
