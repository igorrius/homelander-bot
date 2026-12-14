package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// fileMessenger is the fake messenger that also reads the files people send the bot.
type fileMessenger struct {
	*fakeMessenger
	files    map[string][]byte
	fetchErr error
}

func (f *fileMessenger) FetchFile(_ context.Context, id string, limit int64) ([]byte, error) {
	if f.fetchErr != nil {
		return nil, f.fetchErr
	}
	data, ok := f.files[id]
	if !ok {
		return nil, errors.New("no such file")
	}
	if int64(len(data)) > limit {
		return nil, domain.ErrFileTooBig
	}
	return data, nil
}

// botEnv is expEnv (an open collection over house 1, expenses on, a team) with the bot: everyone linked.
type botEnv struct {
	*expEnv
	msgr  *fileMessenger
	links []string
	pid   string
}

func newBotEnv(t *testing.T) *botEnv {
	t.Helper()
	e := newExpEnv(t)
	b := &botEnv{expEnv: e, msgr: &fileMessenger{fakeMessenger: &fakeMessenger{}, files: map[string][]byte{}}, pid: itoa(e.pr.ID)}
	e.svc.Messengers = domain.Messengers{"telegram": b.msgr}
	e.svc.BotURL = func() string { return "https://t.me/test_bot" }
	e.svc.LoginLink = func(_ context.Context, _ int64, next string) (string, error) {
		b.links = append(b.links, next)
		return "https://example.com/login/link?t=secret", nil
	}
	e.link(e.lead, "9013")
	e.link(e.two, "9023")
	e.link(e.outsider, "9031")
	e.link(e.admin, "9001")
	ways := []domain.PayWay{{Kind: domain.PayJar, URL: "https://send.monobank.ua/jar/demo"},
		{Kind: domain.PayAccount, Recipient: "HOA Demo", IBAN: "UA213223130000026007233566001", Purpose: "Cameras"}, {Kind: domain.PayCash, Text: "to Olena"}}
	b.update(domain.ProjectInput{PayWays: &ways})
	return b
}

func (b *botEnv) update(in domain.ProjectInput) {
	b.t.Helper()
	_, err := b.svc.Update(ctx, b.pr.ID, in, b.admin, act(b.admin))
	b.must(err)
}

func (b *botEnv) press(chat, data string) domain.ButtonReply {
	b.t.Helper()
	r, err := b.svc.OnButton(ctx, "telegram", chat, "100", data)
	b.must(err)
	return normReply(r)
}

// nbsp makes FormatMoney's no-break spaces plain, so the tests read as the texts look.
func nbsp(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\u00a0", " "), "\u202f", " ")
}

func normReply(r domain.ButtonReply) domain.ButtonReply {
	r.Text, r.Toast = nbsp(r.Text), nbsp(r.Toast)
	r.Keyboard = normKeyboard(r.Keyboard)
	return r
}

func normKeyboard(kb [][]domain.LinkButton) [][]domain.LinkButton {
	out := make([][]domain.LinkButton, 0, len(kb))
	for _, row := range kb {
		var r []domain.LinkButton
		for _, x := range row {
			x.Text = nbsp(x.Text)
			r = append(r, x)
		}
		out = append(out, r)
	}
	return out
}

func (b *botEnv) text(chat, s string) bool {
	b.t.Helper()
	ok, err := b.svc.OnText(ctx, "telegram", chat, s)
	b.must(err)
	return ok
}

func (b *botEnv) file(chat string, f domain.IncomingFile) bool {
	b.t.Helper()
	ok, err := b.svc.OnFile(ctx, "telegram", chat, f)
	b.must(err)
	return ok
}

// last is the last message sent to chat.
func (b *botEnv) last(chat string) domain.OutMessage {
	b.t.Helper()
	sends := b.msgr.delivered()
	for i := len(sends) - 1; i >= 0; i-- {
		if sends[i].To.ChatID == chat {
			m := sends[i].Msg
			m.Text, m.Keyboard = nbsp(m.Text), normKeyboard(m.Keyboard)
			return m
		}
	}
	b.t.Fatalf("nothing sent to %s", chat)
	return domain.OutMessage{}
}

func (b *botEnv) card(chat string) domain.ButtonReply { return b.press(chat, "prj:o:"+b.pid) }

// btn finds the data of the button whose text contains s; "" when none.
func btn(kb [][]domain.LinkButton, s string) string {
	for _, row := range kb {
		for _, x := range row {
			if strings.Contains(x.Text, s) {
				return x.Data
			}
		}
	}
	return ""
}

func btnTexts(kb [][]domain.LinkButton) string {
	var out []string
	for _, row := range kb {
		var r []string
		for _, x := range row {
			r = append(r, "[ "+x.Text+" ]")
		}
		out = append(out, strings.Join(r, " "))
	}
	return strings.Join(out, "\n")
}

// rendered is a message as the person sees it: the text, then the buttons row by row.
func rendered(text string, kb [][]domain.LinkButton) string { return text + "\n" + btnTexts(kb) }

func TestProjectBotList(t *testing.T) {
	b := newBotEnv(t)
	other := b.create("Benches")
	b.publish(other.ID)
	b.create("Secret draft")
	done := b.create("Old roof")
	b.publish(done.ID)
	_, err := b.svc.Update(ctx, done.ID, domain.ProjectInput{Status: ptr(domain.ProjectDone)}, b.admin, act(b.admin))
	b.must(err)
	list := func(chat string) domain.OutMessage {
		t.Helper()
		ok, err := b.svc.OnCommand(ctx, "telegram", chat, chat)
		if err != nil || !ok {
			t.Fatalf("/projects = %v %v", ok, err)
		}
		return b.last(chat)
	}
	m := list("9021")
	if all := btnTexts(m.Keyboard); !strings.Contains(all, "Cameras") || !strings.Contains(all, "Benches") ||
		strings.Contains(all, "Secret") || strings.Contains(all, "Old roof") {
		t.Errorf("resident list:\n%s", all)
	}
	if btn(m.Keyboard, "Cameras") != "prj:o:"+b.pid {
		t.Errorf("button = %q", btn(m.Keyboard, "Cameras"))
	}
	// A team member who is not a resident sees their team's projects only.
	if all := btnTexts(list("9011").Keyboard); !strings.Contains(all, "Cameras") || strings.Contains(all, "Benches") {
		t.Errorf("money member list:\n%s", all)
	}
	// Progress from the work: stages.
	_, err = b.svc.AddStage(ctx, other.ID, domain.StageInput{Title: ptr("Buy")}, b.admin, act(b.admin))
	b.must(err)
	if !strings.Contains(btnTexts(list("9021").Keyboard), "Benches · етапи 0 з 1 · Ідея") {
		t.Errorf("progress:\n%s", btnTexts(list("9021").Keyboard))
	}
	// The module off: the bot's help.
	_, err = b.modules.SetEnabled(ctx, domain.ProjectsCode, false, act(b.admin))
	b.must(err)
	if ok, err := b.svc.OnCommand(ctx, "telegram", "9021", "9021"); ok || err != nil || b.svc.InMenuFor(ctx, b.admin) {
		t.Errorf("off = %v %v", ok, err)
	}
}

func TestProjectBotCard(t *testing.T) {
	b := newBotEnv(t)
	r := b.card("9021")
	for _, want := range []string{"🏗 <b>Cameras</b>", "Зібрано 0 ₴ з 1 000 ₴", "Долучилися: 0 з 10", "<b>Як оплатити</b>",
		`<a href="https://send.monobank.ua/jar/demo">`, "<code>UA213223130000026007233566001</code>", "1, кв. 1: рекомендовано 100 ₴",
		"Витрачено 0 ₴"} {
		if !strings.Contains(r.Text, want) {
			t.Errorf("resident card lacks %q:\n%s", want, r.Text)
		}
	}
	if btn(r.Keyboard, "Я вніс") != "prj:d:c:"+b.pid || btn(r.Keyboard, "Відкрити в кабінеті") == "" || btn(r.Keyboard, "Записати") != "" ||
		btn(r.Keyboard, "Опублікувати") != "" {
		t.Errorf("resident buttons:\n%s", btnTexts(r.Keyboard))
	}
	// The team's rows by ticks; admins get all.
	rows := map[string][]string{
		"9011": {"Записати внесок", "Додати витрату"},
		"9012": {},
		"9013": {"Додати витрату", "Опублікувати статус", "Закрити збір"},
		"9001": {"Записати внесок", "Додати витрату", "Опублікувати статус", "Закрити збір"},
	}
	for chat, want := range rows {
		kb := b.card(chat).Keyboard
		for _, w := range want {
			if btn(kb, w) == "" {
				t.Errorf("%s lacks %q:\n%s", chat, w, btnTexts(kb))
			}
		}
		if len(want) == 0 && (btn(kb, "Записати") != "" || btn(kb, "Закрити") != "") {
			t.Errorf("%s has team buttons:\n%s", chat, btnTexts(kb))
		}
	}
	// Work: Close stage once there is a stage to close.
	_, err := b.svc.AddStage(ctx, b.pr.ID, domain.StageInput{Title: ptr("Wiring")}, b.admin, act(b.admin))
	b.must(err)
	if btn(b.card("9012").Keyboard, "Закрити етап") == "" || btn(b.card("9021").Keyboard, "Закрити етап") != "" {
		t.Error("close stage button")
	}
	// The money team sees what waits for confirmation; residents do not.
	_, err = b.submit(b.two, 30000)
	b.must(err)
	if !strings.Contains(b.card("9011").Text, "Чекають підтвердження: 1 · 300 ₴") || strings.Contains(b.card("9021").Text, "Чекають") {
		t.Error("pending line")
	}
	// The resident's own: the state and Withdraw.
	r = b.card("9023")
	if !strings.Contains(r.Text, "<b>Ваші внески</b>") || !strings.Contains(r.Text, "300 ₴ · 1, кв. 2") ||
		!strings.Contains(r.Text, "чекає підтвердження") || btn(r.Keyboard, "Відкликати 300 ₴") == "" {
		t.Errorf("own contributions:\n%s", rendered(r.Text, r.Keyboard))
	}
	// Collection off: no money anywhere (§4.3); expenses off: no spent.
	_, err = b.svc.Confirm(ctx, b.pr.ID, b.mustOnlyPending(), b.money, act(b.money))
	b.must(err)
	off := false
	b.update(domain.ProjectInput{CollectionOn: &off, ExpensesOn: &off})
	r = b.card("9023")
	for _, no := range []string{"Зібрано", "Долучилися", "Як оплатити", "Пропонована", "Ваші внески", "Витрачено", "₴"} {
		if strings.Contains(r.Text, no) {
			t.Errorf("collection off, card has %q:\n%s", no, r.Text)
		}
	}
	if btn(r.Keyboard, "Я вніс") != "" || btn(r.Keyboard, "Відкликати") != "" || btn(b.card("9011").Keyboard, "Записати") != "" ||
		btn(b.card("9001").Keyboard, "збір") != "" || btn(b.card("9001").Keyboard, "Додати витрату") != "" {
		t.Errorf("collection off buttons:\n%s", btnTexts(b.card("9001").Keyboard))
	}
	// Unknown, draft: one text.
	draft := b.create("Secret plan")
	for _, id := range []string{itoa(draft.ID), "99999"} {
		if r := b.press("9021", "prj:o:"+id); r.Text != "Цей проєкт недоступний." || len(r.Keyboard) != 0 {
			t.Errorf("project %s = %+v", id, r)
		}
	}
}

// mustOnlyPending is the id of the one pending contribution.
func (b *botEnv) mustOnlyPending() int64 {
	b.t.Helper()
	list, _, err := b.r.Contributions.List(ctx, domain.ContributionFilter{ProjectID: b.pr.ID, States: []domain.ContributionState{domain.ContribPending}, Limit: 5})
	b.must(err)
	if len(list) != 1 {
		b.t.Fatalf("pending = %d", len(list))
	}
	return list[0].ID
}

// The card's To confirm: the pending contributions one by one with step 2's Confirm / Reject, for the Money tick and
// admins; a decision there is the same as under the notification.
func TestProjectBotToConfirm(t *testing.T) {
	b := newBotEnv(t)
	c1, err := b.submit(b.two, 30000)
	b.must(err)
	c2, err := b.submit(b.resident, 50000)
	b.must(err)
	// Who sees the button: the Money tick and admins; not the Project tick (sees the line only) nor residents.
	if btn(b.card("9011").Keyboard, "Підтвердити (2)") != "prj:q:"+b.pid || btn(b.card("9001").Keyboard, "Підтвердити (2)") == "" {
		t.Fatalf("money/admin card:\n%s", btnTexts(b.card("9011").Keyboard))
	}
	if !strings.Contains(b.card("9013").Text, "Чекають підтвердження: 2") || btn(b.card("9013").Keyboard, "Підтвердити (") != "" ||
		btn(b.card("9023").Keyboard, "Підтвердити (") != "" {
		t.Error("lead / resident got the button")
	}
	// The oldest first, with step 2's buttons.
	r := b.press("9011", "prj:q:"+b.pid)
	if !strings.Contains(r.Text, "1, кв. 2: 300 ₴") || !strings.Contains(r.Text, "Чекають підтвердження в цьому проєкті: 2") ||
		btn(r.Keyboard, "Підтвердити") != "prc:c:"+itoa(c1.ID) || btn(r.Keyboard, "Відхилити") != "prc:r:"+itoa(c1.ID) {
		t.Fatalf("queue:\n%s", rendered(r.Text, r.Keyboard))
	}
	r = b.press("9011", btn(r.Keyboard, "Підтвердити"))
	if !strings.Contains(r.Text, "Підтвердив") || btn(r.Keyboard, "Наступний (1)") != "prj:q:"+b.pid {
		t.Fatalf("confirmed:\n%s", rendered(r.Text, r.Keyboard))
	}
	if got, _ := b.r.Contributions.Get(ctx, c1.ID); got.State != domain.ContribConfirmed || *got.ConfirmedBy != b.money.ID {
		t.Errorf("c1 = %+v", got)
	}
	// The resident got the result, as from the notification.
	if res := b.outboxTo("9023"); len(res) != 1 || !strings.Contains(res[0].Msg.Text, "підтверджено") {
		t.Errorf("resident result = %+v", res)
	}
	// The next one: Reject asks for the reason; the text rejects it and the message shows the outcome.
	r = b.press("9011", btn(r.Keyboard, "Наступний"))
	r = b.press("9011", btn(r.Keyboard, "Відхилити"))
	if !strings.Contains(r.Text, "причину") {
		t.Fatalf("reject:\n%s", r.Text)
	}
	if !b.text("9011", "No such payment") {
		t.Fatal("reason not taken")
	}
	if got, _ := b.r.Contributions.Get(ctx, c2.ID); got.State != domain.ContribRejected || got.Reason != "No such payment" {
		t.Errorf("c2 = %+v", got)
	}
	// The message the reason was asked under becomes the outcome; the "Rejected" answer offers the way on.
	var edited, answered bool
	for _, it := range b.outboxTo("9011") {
		edited = edited || (it.Msg.Edit == "100" && strings.Contains(it.Msg.Text, "Відхилив") && len(it.Msg.Keyboard) == 0)
		answered = answered || (strings.HasPrefix(it.Msg.Text, "Відхилено.") && btn(it.Msg.Keyboard, "До проєкту") != "")
	}
	if !edited || !answered {
		t.Errorf("edited %v, answered %v: %+v", edited, answered, b.outboxTo("9011"))
	}
	if res := b.outboxTo("9021"); len(res) != 1 || !strings.Contains(res[0].Msg.Text, "No such payment") {
		t.Errorf("resident result = %+v", res)
	}
	// Nothing left: the card without the button, a late press says so.
	if btn(b.card("9011").Keyboard, "Підтвердити (") != "" {
		t.Error("button with nothing pending")
	}
	if r := b.press("9011", "prj:q:"+b.pid); r.Toast != "Нічого не чекає підтвердження." {
		t.Errorf("empty queue = %+v", r)
	}
	// Decided by someone else in the meantime: a press shows the outcome, nothing changes.
	c3, err := b.submit(b.two, 10000)
	b.must(err)
	r = b.press("9011", "prj:q:"+b.pid)
	_, err = b.svc.Confirm(ctx, b.pr.ID, c3.ID, b.admin, act(b.admin))
	b.must(err)
	if r := b.press("9011", btn(r.Keyboard, "Відхилити")); !strings.Contains(r.Text, "Підтвердив(ла) Admin") ||
		btn(r.Keyboard, "Відхилити") != "" {
		t.Errorf("stale:\n%s", rendered(r.Text, r.Keyboard))
	}
	if got, _ := b.r.Contributions.Get(ctx, c3.ID); got.State != domain.ContribConfirmed {
		t.Errorf("c3 = %s", got.State)
	}
	// The permission goes: the queue and a kept Confirm button are refused.
	c4, err := b.submit(b.two, 10000)
	b.must(err)
	r = b.press("9011", "prj:q:"+b.pid)
	b.team(b.pr.ID, domain.TeamMember{UserID: b.work.ID, Perms: domain.ProjectPerms{Work: true}})
	if r := b.press("9011", btn(r.Keyboard, "Підтвердити")); r.Toast != "У вас більше немає доступу до цього." {
		t.Errorf("lost, confirm = %+v", r)
	}
	if r := b.press("9011", "prj:q:"+b.pid); r.Toast != "У вас більше немає доступу до цього." {
		t.Errorf("lost, queue = %+v", r)
	}
	if got, _ := b.r.Contributions.Get(ctx, c4.ID); got.State != domain.ContribPending {
		t.Errorf("c4 = %s", got.State)
	}
}

func TestProjectBotDeepLinkAndCabinet(t *testing.T) {
	b := newBotEnv(t)
	ok, err := b.svc.OnStart(ctx, "telegram", "9021", "9021", "project_"+b.pid)
	if err != nil || !ok || !strings.Contains(b.last("9021").Text, "<b>Cameras</b>") {
		t.Fatalf("deep link = %v %v", ok, err)
	}
	if ok, _ := b.svc.OnStart(ctx, "telegram", "777", "777", "project_"+b.pid); ok {
		t.Error("an unknown person answered")
	}
	// Open in cabinet: a fresh one-time link, sent at once.
	if r := b.press("9021", "prj:k:"+b.pid); !r.Keep || len(b.links) != 1 || b.links[0] != "/my/projects/"+b.pid {
		t.Fatalf("cabinet = %+v %v", r, b.links)
	}
	if m := b.last("9021"); !strings.Contains(m.Text, "«Cameras»") || len(m.Buttons) != 1 || !strings.HasPrefix(m.Buttons[0].URL, "https://") {
		t.Errorf("link message = %+v", m)
	}
	// The module off.
	_, err = b.modules.SetEnabled(ctx, domain.ProjectsCode, false, act(b.admin))
	b.must(err)
	if r := b.press("9021", "prj:o:"+b.pid); r.Toast != "Проєкти вимкнено." {
		t.Errorf("off = %+v", r)
	}
}

func TestProjectBotContribute(t *testing.T) {
	b := newBotEnv(t)
	r := b.press("9023", "prj:d:c:"+b.pid)
	// One counted home: the premise is not asked; the suggested amount is a button.
	if !strings.Contains(r.Text, "Яка сума?") || btn(r.Keyboard, "100 ₴") == "" || btn(r.Keyboard, "Скасувати") == "" {
		t.Fatalf("first step:\n%s", rendered(r.Text, r.Keyboard))
	}
	amountMsg := r
	// Invalid amounts repeat the step with the error, as a new message; the old one loses its buttons.
	for _, bad := range []string{"abc", "0", "-5", "1.2.3", "five"} {
		if !b.text("9023", bad) || !strings.Contains(b.last("9023").Text, "⚠️ Напишіть суму") {
			t.Errorf("%q:\n%s", bad, b.last("9023").Text)
		}
	}
	if eds := b.msgr.editsMade(); len(eds) == 0 || eds[0].MessageID != "100" || len(eds[0].Msg.Keyboard) != 0 {
		t.Errorf("old step kept its buttons: %+v", eds)
	}
	// A press on an older step does nothing.
	if r := b.press("9023", btn(amountMsg.Keyboard, "100 ₴")); r.Text != "Цей крок уже минув." {
		t.Errorf("stale = %+v", r)
	}
	b.text("9023", "1 250,50 грн")
	m := b.last("9023")
	if !strings.Contains(m.Text, "Як оплачено?") || btn(m.Keyboard, "Банка") == "" || btn(m.Keyboard, "Інше") != "" {
		t.Fatalf("way:\n%s", rendered(m.Text, m.Keyboard))
	}
	// Text where buttons are expected.
	b.text("9023", "jar")
	m = b.last("9023")
	if !strings.Contains(m.Text, "Виберіть, будь ласка, кнопкою") {
		t.Errorf("text at way:\n%s", m.Text)
	}
	r = b.press("9023", btn(m.Keyboard, "Банка"))
	if !strings.Contains(r.Text, "примітку") {
		t.Fatalf("note:\n%s", r.Text)
	}
	b.text("9023", strings.Repeat("я", 301))
	if !strings.Contains(b.last("9023").Text, "від 1 до 300") {
		t.Errorf("long note:\n%s", b.last("9023").Text)
	}
	b.text("9023", "From the jar on Monday")
	m = b.last("9023")
	for _, want := range []string{"<b>Приміщення</b>: 1, кв. 2", "<b>Сума</b>: 1 250,50 ₴", "<b>Спосіб</b>: банка", "<b>Примітка</b>: From the jar on Monday"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("summary lacks %q:\n%s", want, m.Text)
		}
	}
	r = b.press("9023", btn(m.Keyboard, "Надіслати"))
	if !strings.Contains(r.Text, "Надіслано: 1 250,50 ₴") || btn(r.Keyboard, "До проєкту") != "prj:o:"+b.pid {
		t.Fatalf("done:\n%s", rendered(r.Text, r.Keyboard))
	}
	list, _, err := b.r.Contributions.List(ctx, domain.ContributionFilter{ProjectID: b.pr.ID, CreatedBy: b.two.ID, Limit: 5})
	b.must(err)
	if len(list) != 1 || list[0].State != domain.ContribPending || list[0].Amount != 125050 || list[0].Way != domain.PayJar ||
		list[0].Note != "From the jar on Monday" {
		t.Fatalf("contribution = %+v", list)
	}
	// The team gets it with Confirm / Reject, as from the cabinet.
	if team := b.outboxTo("9011"); len(team) != 1 || btn(team[0].Msg.Keyboard, "Підтвердити") == "" {
		t.Errorf("team message = %+v", team)
	}
	// The dialog is over: a text is not taken.
	if b.text("9023", "500") {
		t.Error("text after the dialog taken")
	}
	// Withdraw asks first.
	r = b.press("9023", "prj:w:"+b.pid+":"+itoa(list[0].ID))
	if !strings.Contains(r.Text, "Відкликати ваш внесок 1 250,50 ₴ (1, кв. 2)?") {
		t.Fatalf("withdraw ask:\n%s", r.Text)
	}
	r = b.press("9023", btn(r.Keyboard, "Так"))
	if r.Toast != "Відкликано." || btn(r.Keyboard, "Відкликати") != "" {
		t.Errorf("withdrawn = %+v", r)
	}
	if got, _ := b.r.Contributions.Get(ctx, list[0].ID); got.State != domain.ContribWithdrawn {
		t.Errorf("state = %s", got.State)
	}
	// Someone else's contribution cannot be withdrawn from a crafted button.
	c, err := b.submit(b.resident, 1000)
	b.must(err)
	if r := b.press("9023", "prj:W:"+b.pid+":"+itoa(c.ID)); r.Toast != "Цього внеску вже немає." {
		t.Errorf("other's withdraw = %+v", r)
	}
}

func TestProjectBotContributeSeveralHomesAndRefusals(t *testing.T) {
	b := newBotEnv(t)
	both := b.live("+380500000041", "Two flats", 3, 4)
	b.link(both, "9041")
	r := b.press("9041", "prj:d:c:"+b.pid)
	if !strings.Contains(r.Text, "За яке приміщення?") || btn(r.Keyboard, "1, кв. 3 · 100 ₴") == "" || btn(r.Keyboard, "1, кв. 4") == "" {
		t.Fatalf("premise step:\n%s", rendered(r.Text, r.Keyboard))
	}
	r = b.press("9041", btn(r.Keyboard, "кв. 4"))
	if !strings.Contains(r.Text, "Яка сума?") {
		t.Fatalf("amount:\n%s", r.Text)
	}
	// Cancel returns to the card.
	if r := b.press("9041", btn(r.Keyboard, "Скасувати")); r.Toast != "Скасовано." || !strings.Contains(r.Text, "<b>Cameras</b>") {
		t.Errorf("cancel = %+v", r)
	}
	// Cancel at the later steps too.
	for steps := 1; steps <= 4; steps++ {
		r := b.press("9041", "prj:d:c:"+b.pid)
		r = b.press("9041", btn(r.Keyboard, "кв. 3"))
		if steps > 1 {
			r = b.press("9041", btn(r.Keyboard, "100 ₴"))
		}
		if steps > 2 {
			r = b.press("9041", btn(r.Keyboard, "Готівка"))
		}
		if steps > 3 {
			r = b.press("9041", btn(r.Keyboard, "Пропустити"))
		}
		if r = b.press("9041", btn(r.Keyboard, "Скасувати")); r.Toast != "Скасовано." {
			t.Errorf("cancel after %d steps = %+v", steps, r)
		}
	}
	if list, _, _ := b.r.Contributions.List(ctx, domain.ContributionFilter{ProjectID: b.pr.ID, CreatedBy: both.ID, Limit: 5}); len(list) != 0 {
		t.Errorf("cancelled dialogs saved %+v", list)
	}
	// Timeout: a press shows the card, a text says so.
	r = b.press("9041", "prj:d:c:"+b.pid)
	r = b.press("9041", btn(r.Keyboard, "кв. 3"))
	b.clock.Advance(domain.ProjectDialogTime + time.Second)
	if r := b.press("9041", btn(r.Keyboard, "100 ₴")); r.Toast != "Час вийшов — почніть спочатку." {
		t.Errorf("timeout press = %+v", r)
	}
	r = b.press("9041", "prj:d:c:"+b.pid)
	b.clock.Advance(domain.ProjectDialogTime + time.Second)
	if !b.text("9041", "500") || !strings.Contains(b.last("9041").Text, "Час на цей діалог вийшов") {
		t.Errorf("timeout text = %q", b.last("9041").Text)
	}
	// The collection closes mid-dialog: the next answer says so and nothing is saved.
	r = b.press("9041", "prj:d:c:"+b.pid)
	r = b.press("9041", btn(r.Keyboard, "кв. 3"))
	closed := false
	b.update(domain.ProjectInput{Collection: &domain.StageInput{CollectionOpen: &closed}})
	if r := b.press("9041", btn(r.Keyboard, "100 ₴")); r.Text != "Збір зараз не відкритий." || btn(r.Keyboard, "До проєкту") == "" {
		t.Errorf("closed mid-dialog = %+v", r)
	}
	// A resident of no counted home, and the closed collection: no button, a crafted press is refused.
	if r := b.press("9031", "prj:d:c:"+b.pid); r.Toast == "" || strings.Contains(r.Text, "Яка сума") {
		t.Errorf("outsider = %+v", r)
	}
}

func TestProjectBotRecord(t *testing.T) {
	b := newBotEnv(t)
	r := b.press("9011", "prj:d:r:"+b.pid)
	if !strings.Contains(r.Text, "Від якого приміщення") || btn(r.Keyboard, "Інше джерело") == "" {
		t.Fatalf("source:\n%s", rendered(r.Text, r.Keyboard))
	}
	b.text("9011", "99")
	if !strings.Contains(b.last("9011").Text, "Немає приміщення з номером, що починається на «99»") {
		t.Errorf("no premise:\n%s", b.last("9011").Text)
	}
	b.text("9011", "1")
	m := b.last("9011")
	if btn(m.Keyboard, "1, кв. 1") == "" || btn(m.Keyboard, "1, кв. 10") == "" {
		t.Fatalf("type-ahead:\n%s", btnTexts(m.Keyboard))
	}
	r = b.press("9011", btn(m.Keyboard, "1, кв. 10"))
	if !strings.Contains(r.Text, "Яка сума?") {
		t.Fatalf("amount:\n%s", r.Text)
	}
	b.text("9011", "300")
	r = b.press("9011", btn(b.last("9011").Keyboard, "Готівка"))
	if !strings.Contains(r.Text, "Коли оплачено?") {
		t.Fatalf("day:\n%s", r.Text)
	}
	b.text("9011", "31.12.2030")
	if !strings.Contains(b.last("9011").Text, "не може бути в майбутньому") {
		t.Errorf("future:\n%s", b.last("9011").Text)
	}
	b.text("9011", "32.13")
	if !strings.Contains(b.last("9011").Text, "Напишіть дату") {
		t.Errorf("bad day:\n%s", b.last("9011").Text)
	}
	b.text("9011", "25.11")
	m = b.last("9011")
	for _, want := range []string{"<b>Джерело</b>: 1, кв. 10", "<b>Сума</b>: 300 ₴", "<b>Спосіб</b>: готівка", "<b>Дата</b>: 25.11.2026"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("summary lacks %q:\n%s", want, m.Text)
		}
	}
	r = b.press("9011", btn(m.Keyboard, "Зберегти"))
	if !strings.Contains(r.Text, "Записано: 1, кв. 10 — 300 ₴") || btn(r.Keyboard, "Записати ще") != "prj:d:r:"+b.pid {
		t.Fatalf("done:\n%s", rendered(r.Text, r.Keyboard))
	}
	list, _, err := b.r.Contributions.List(ctx, domain.ContributionFilter{ProjectID: b.pr.ID, Limit: 5})
	b.must(err)
	if len(list) != 1 || list[0].State != domain.ContribConfirmed || list[0].Day != "2026-11-25" || list[0].Origin != domain.OriginTeam {
		t.Fatalf("recorded = %+v", list)
	}
	if a := b.audits(domain.ActContribRecorded); len(a) != 1 || *a[0].ActorUserID != b.money.ID {
		t.Errorf("audit = %+v", a)
	}
	// Other source.
	r = b.press("9011", "prj:d:r:"+b.pid)
	r = b.press("9011", btn(r.Keyboard, "Інше джерело"))
	if !strings.Contains(r.Text, "назву джерела") {
		t.Fatalf("other:\n%s", r.Text)
	}
	b.text("9011", "  HOA   funds ")
	b.text("9011", "5000")
	r = b.press("9011", btn(b.last("9011").Keyboard, "Рахунок"))
	r = b.press("9011", btn(r.Keyboard, "Сьогодні"))
	if !strings.Contains(r.Text, "<b>Джерело</b>: HOA funds") {
		t.Errorf("other summary:\n%s", r.Text)
	}
	// The permission goes mid-dialog: the next press says so and nothing is saved.
	b.team(b.pr.ID, domain.TeamMember{UserID: b.work.ID, Perms: domain.ProjectPerms{Work: true}})
	if r := b.press("9011", btn(r.Keyboard, "Зберегти")); r.Text != "У вас більше немає доступу до цього." {
		t.Errorf("lost permission = %+v", r)
	}
	if list, _, _ := b.r.Contributions.List(ctx, domain.ContributionFilter{ProjectID: b.pr.ID, Limit: 5}); len(list) != 1 {
		t.Errorf("saved after losing access: %d", len(list))
	}
	// A stale team button, pressed by someone without the tick: refused, the card shows without it.
	if r := b.press("9021", "prj:d:r:"+b.pid); r.Toast != "У вас більше немає доступу до цього." || btn(r.Keyboard, "Записати") != "" {
		t.Errorf("resident's stale press = %+v", r)
	}
	if r := b.press("9011", "prj:d:r:"+b.pid); r.Toast != "У вас більше немає доступу до цього." {
		t.Errorf("former member = %+v", r)
	}
}

func TestProjectBotExpense(t *testing.T) {
	b := newBotEnv(t)
	b.msgr.files["pdf"], b.msgr.files["txt"], b.msgr.files["png"] = pdfBytes, []byte("just text"), pngBytes
	r := b.press("9013", "prj:d:e:"+b.pid)
	if !strings.Contains(r.Text, "Надішліть фото або PDF чека (до 5)") || btn(r.Keyboard, "Без файлу") == "" {
		t.Fatalf("receipts:\n%s", rendered(r.Text, r.Keyboard))
	}
	// Files go through the upload's checks.
	b.file("9013", domain.IncomingFile{ID: "txt", Name: "notes.txt"})
	if !strings.Contains(b.last("9013").Text, "лише файли PDF, JPEG, PNG або WebP") {
		t.Errorf("type:\n%s", b.last("9013").Text)
	}
	b.file("9013", domain.IncomingFile{ID: "pdf", Name: "big.pdf", Size: domain.MaxDocumentSize + 1})
	if !strings.Contains(b.last("9013").Text, "більший за 10 МБ") {
		t.Errorf("size:\n%s", b.last("9013").Text)
	}
	b.msgr.fetchErr = errors.New("network")
	b.file("9013", domain.IncomingFile{ID: "pdf", Name: "receipt.pdf"})
	if !strings.Contains(b.last("9013").Text, "Не вдалося отримати файл") {
		t.Errorf("fetch:\n%s", b.last("9013").Text)
	}
	b.msgr.fetchErr = nil
	b.file("9013", domain.IncomingFile{ID: "pdf", Name: "receipt.pdf"})
	b.file("9013", domain.IncomingFile{ID: "png", Photo: true})
	m := b.last("9013")
	if !strings.Contains(m.Text, "Файли: 2 з 5 — receipt.pdf, photo-2.jpg") || btn(m.Keyboard, "Готово") == "" {
		t.Fatalf("files:\n%s", rendered(m.Text, m.Keyboard))
	}
	for i := 0; i < 3; i++ {
		b.file("9013", domain.IncomingFile{ID: "pdf", Name: "more.pdf"})
	}
	b.file("9013", domain.IncomingFile{ID: "pdf", Name: "sixth.pdf"})
	if !strings.Contains(b.last("9013").Text, "Це найбільше, що можна (5)") {
		t.Errorf("too many:\n%s", b.last("9013").Text)
	}
	r = b.press("9013", btn(b.last("9013").Keyboard, "Готово"))
	if !strings.Contains(r.Text, "Яка сума?") {
		t.Fatalf("amount:\n%s", r.Text)
	}
	// A file where none is asked for.
	b.file("9013", domain.IncomingFile{ID: "pdf", Name: "late.pdf"})
	if !strings.Contains(b.last("9013").Text, "не чекаю файлів") {
		t.Errorf("late file:\n%s", b.last("9013").Text)
	}
	b.text("9013", "1250.50")
	b.text("9013", "Cable, 50 m")
	m = b.last("9013")
	for _, want := range []string{"<b>Що</b>: Cable, 50 m", "<b>Сума</b>: 1 250,50 ₴", "<b>Файли</b>: 5 — receipt.pdf, photo-2.jpg"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("summary lacks %q:\n%s", want, m.Text)
		}
	}
	r = b.press("9013", btn(m.Keyboard, "Зберегти"))
	if !strings.Contains(r.Text, "Витрату збережено: Cable, 50 m — 1 250,50 ₴. Файлів: 5.") || btn(r.Keyboard, "Додати ще") == "" {
		t.Fatalf("done:\n%s", rendered(r.Text, r.Keyboard))
	}
	ex, err := b.svc.Expenses(ctx, b.pr.ID, b.lead)
	b.must(err)
	if len(ex.Items) != 1 || len(ex.Items[0].Files) != 5 || ex.Items[0].Files[1].ContentType != "image/png" {
		t.Fatalf("expenses = %+v", ex.Items)
	}
	// No file; a project with stages asks which.
	for _, title := range []string{"Buy", "Install"} {
		_, err := b.svc.AddStage(ctx, b.pr.ID, domain.StageInput{Title: ptr(title)}, b.admin, act(b.admin))
		b.must(err)
	}
	closed := false
	stages, err := b.r.Projects.Stages(ctx, b.pr.ID)
	b.must(err)
	for _, st := range stages {
		_, err := b.svc.UpdateStage(ctx, b.pr.ID, st.ID, domain.StageInput{CollectionOpen: &closed}, b.admin, act(b.admin))
		b.must(err)
	}
	r = b.press("9011", "prj:d:e:"+b.pid)
	r = b.press("9011", btn(r.Keyboard, "Без файлу"))
	b.text("9011", "100")
	b.text("9011", "Screws")
	m = b.last("9011")
	if !strings.Contains(m.Text, "До якого етапу?") || btn(m.Keyboard, "Install") == "" {
		t.Fatalf("stage:\n%s", rendered(m.Text, m.Keyboard))
	}
	r = b.press("9011", btn(m.Keyboard, "Install"))
	if !strings.Contains(r.Text, "<b>Етап</b>: Install") || !strings.Contains(r.Text, "<b>Файли</b>: немає") {
		t.Errorf("summary:\n%s", r.Text)
	}
	b.press("9011", btn(r.Keyboard, "Зберегти"))
	// Expenses switched off: refused.
	off := false
	b.update(domain.ProjectInput{ExpensesOn: &off})
	if r := b.press("9011", "prj:d:e:"+b.pid); r.Toast != "У цьому проєкті витрати не ведуться." {
		t.Errorf("expenses off = %+v", r)
	}
	// A file with no dialog is not taken (the bot's help).
	if b.file("9021", domain.IncomingFile{ID: "pdf"}) {
		t.Error("file without a dialog taken")
	}
}

func TestProjectBotCloseStage(t *testing.T) {
	b := newBotEnv(t)
	b.msgr.files["png"] = pngBytes
	var stages []domain.ProjectStage
	for _, title := range []string{"Battery", "Wiring"} {
		st, err := b.svc.AddStage(ctx, b.pr.ID, domain.StageInput{Title: ptr(title)}, b.admin, act(b.admin))
		b.must(err)
		stages = append(stages, st)
	}
	r := b.press("9012", "prj:d:s:"+b.pid)
	if !strings.Contains(r.Text, "Який етап завершено?") || btn(r.Keyboard, "Battery") == "" {
		t.Fatalf("stage:\n%s", rendered(r.Text, r.Keyboard))
	}
	r = b.press("9012", btn(r.Keyboard, "Battery"))
	if !strings.Contains(r.Text, "до 10") || btn(r.Keyboard, "Пропустити") == "" {
		t.Fatalf("photos:\n%s", rendered(r.Text, r.Keyboard))
	}
	b.text("9012", "here")
	if !strings.Contains(b.last("9012").Text, "Надішліть файли як фото") {
		t.Errorf("text at files:\n%s", b.last("9012").Text)
	}
	b.file("9012", domain.IncomingFile{ID: "png", Photo: true})
	b.file("9012", domain.IncomingFile{ID: "png", Photo: true})
	r = b.press("9012", btn(b.last("9012").Keyboard, "Готово"))
	if !strings.Contains(r.Text, "примітку до закриття") {
		t.Fatalf("note:\n%s", r.Text)
	}
	b.text("9012", "Installed and tested")
	m := b.last("9012")
	for _, want := range []string{"<b>Етап</b>: Battery", "<b>Статус</b>: Готово", "<b>Файли</b>: 2", "<b>Примітка</b>: Installed and tested"} {
		if !strings.Contains(m.Text, want) {
			t.Errorf("summary lacks %q:\n%s", want, m.Text)
		}
	}
	r = b.press("9012", btn(m.Keyboard, "Закрити етап"))
	if !strings.Contains(r.Text, "Етап «Battery» завершено.") {
		t.Fatalf("done:\n%s", r.Text)
	}
	got, err := b.r.Projects.Stages(ctx, b.pr.ID)
	b.must(err)
	if got[0].Status != domain.ProjectDone || got[0].ClosedNote != "Installed and tested" || *got[0].ClosedBy != b.work.ID {
		t.Errorf("stage = %+v", got[0])
	}
	d, err := b.svc.Get(ctx, b.pr.ID, b.work)
	b.must(err)
	if len(d.Closing[stages[0].ID]) != 2 {
		t.Errorf("closing files = %+v", d.Closing)
	}
	if a := b.audits(domain.ActStageClosed); len(a) != 1 {
		t.Errorf("audit = %+v", a)
	}
	// One stage left: it is not asked; Skip the files and the note.
	r = b.press("9012", "prj:d:s:"+b.pid)
	r = b.press("9012", btn(r.Keyboard, "Пропустити"))
	r = b.press("9012", btn(r.Keyboard, "Пропустити"))
	if !strings.Contains(r.Text, "<b>Етап</b>: Wiring") || !strings.Contains(r.Text, "<b>Файли</b>: немає") {
		t.Fatalf("summary:\n%s", r.Text)
	}
	b.press("9012", btn(r.Keyboard, "Закрити етап"))
	// Nothing left to close: no button, a press is refused.
	if r := b.card("9012"); btn(r.Keyboard, "Закрити етап") != "" {
		t.Errorf("close stage still offered:\n%s", btnTexts(r.Keyboard))
	}
	if r := b.press("9012", "prj:d:s:"+b.pid); r.Toast != "Зараз немає етапу для цього." {
		t.Errorf("no stages = %+v", r)
	}
}

func TestProjectBotCollection(t *testing.T) {
	b := newBotEnv(t)
	// A project without stages: its own collection.
	r := b.press("9013", "prj:d:g:"+b.pid)
	if !strings.Contains(r.Text, "Закрити збір?") {
		t.Fatalf("close ask:\n%s", r.Text)
	}
	r = b.press("9013", btn(r.Keyboard, "Закрити"))
	if !strings.Contains(r.Text, "Збір закрито.") {
		t.Fatalf("closed:\n%s", r.Text)
	}
	if btn(b.card("9013").Keyboard, "Відкрити збір") == "" || btn(b.card("9021").Keyboard, "Я вніс") != "" {
		t.Error("after closing")
	}
	// With stages: pick the stage, the first not finished marked next.
	for _, title := range []string{"Battery", "Wiring"} {
		_, err := b.svc.AddStage(ctx, b.pr.ID, domain.StageInput{Title: ptr(title)}, b.admin, act(b.admin))
		b.must(err)
	}
	r = b.press("9013", "prj:d:g:"+b.pid)
	if !strings.Contains(r.Text, "На який етап збираємо?") || btn(r.Keyboard, "Battery · наступний") == "" {
		t.Fatalf("stage:\n%s", rendered(r.Text, r.Keyboard))
	}
	r = b.press("9013", btn(r.Keyboard, "Wiring"))
	if !strings.Contains(r.Text, "Відкрити збір на «Wiring»?") {
		t.Fatalf("open ask:\n%s", r.Text)
	}
	b.press("9013", btn(r.Keyboard, "Відкрити"))
	d, err := b.svc.Get(ctx, b.pr.ID, b.lead)
	b.must(err)
	if d.Money.Open == nil || d.Money.Open.Title != "Wiring" {
		t.Errorf("open = %+v", d.Money.Open)
	}
	if a := b.audits(domain.ActStageUpdated); len(a) == 0 || *a[0].ActorUserID != b.lead.ID {
		t.Errorf("audit = %+v", a)
	}
	// Money members cannot.
	if r := b.press("9011", "prj:d:g:"+b.pid); r.Toast != "У вас більше немає доступу до цього." {
		t.Errorf("money = %+v", r)
	}
}

func TestProjectBotPostStatus(t *testing.T) {
	s := newStatusEnv(t)
	s.svc.Messengers = domain.Messengers{"telegram": &fileMessenger{fakeMessenger: s.msgr}}
	s.f().link(s.lead, "9013")
	s.f().link(s.money, "9011")
	pid := itoa(s.pr.ID)
	press := func(chat, data string) domain.ButtonReply {
		t.Helper()
		r, err := s.svc.OnButton(ctx, "telegram", chat, "100", data)
		s.must(err)
		return normReply(r)
	}
	r := press("9013", "prj:d:p:"+pid)
	if !strings.Contains(r.Text, "Post the status to the chats labelled: residents?") || btn(r.Keyboard, "Post and pin") == "" {
		t.Fatalf("ask:\n%s", rendered(r.Text, r.Keyboard))
	}
	r = press("9013", btn(r.Keyboard, "📌"))
	if !strings.Contains(r.Text, "Posted to 1 chat.") {
		t.Fatalf("posted:\n%s", r.Text)
	}
	if sp, err := s.r.Projects.StatusPost(ctx, s.pr.ID); err != nil || !sp.Pin || *sp.PostedBy != s.lead.ID {
		t.Errorf("posting = %+v %v", sp, err)
	}
	if r := press("9011", "prj:d:p:"+pid); r.Toast != "You no longer have access to this." {
		t.Errorf("money member = %+v", r)
	}
	// No Announce to labels: answered in words.
	none := []int64{}
	s.update(domain.ProjectInput{LabelIDs: &none})
	if r := press("9013", "prj:d:p:"+pid); !strings.Contains(r.Toast, "No chats are chosen") {
		t.Errorf("no labels = %+v", r)
	}
}

func TestParseAmountAndDay(t *testing.T) {
	for in, want := range map[string]int64{"500": 50000, "250.50": 25050, "250,5": 25050, "1 500": 150000, "1,500": 150000,
		"1 250,50 грн": 125050, "1,250.50 ₴": 125050, "1.500": 150000, "0,99": 99} {
		if got, ok := domain.ParseAmountForTest(in); !ok || got != want {
			t.Errorf("%q = %d %v, want %d", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "abc", "0", "-5", "1.2.3", "12,3456", "1,50,0", "5 000 000 000 000", ".5"} {
		if got, ok := domain.ParseAmountForTest(bad); ok {
			t.Errorf("%q = %d, want refused", bad, got)
		}
	}
	today := time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)
	for in, want := range map[string]string{"3.12": "2026-12-03", "03.12.2026": "2026-12-03", "1/2/25": "2025-02-01", "2026-11-30": "2026-11-30"} {
		if got, ok := domain.ParseDayForTest(in, today); !ok || got != want {
			t.Errorf("%q = %q %v", in, got, ok)
		}
	}
	for _, bad := range []string{"31.02", "1.13.2026", "yesterday", "3"} {
		if _, ok := domain.ParseDayForTest(bad, today); ok {
			t.Errorf("%q accepted", bad)
		}
	}
}
