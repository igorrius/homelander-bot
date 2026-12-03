package domain_test

import (
	"context"
	"html"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestProjectBotWalkthrough writes each role's path through the bot, as the person sees it (the texts without their
// HTML, the buttons row by row), to the file in HOMELANDER_WALKTHROUGH: the PR shows it, since the bot cannot be
// clicked on the demo. Without the variable it only checks that every step renders.
func TestProjectBotWalkthrough(t *testing.T) {
	var out strings.Builder
	for _, loc := range []string{"uk", "en"} {
		walkthrough(t, loc, &out)
	}
	if path := os.Getenv("HOMELANDER_WALKTHROUGH"); path != "" {
		if err := os.WriteFile(path, []byte(out.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

var tags = regexp.MustCompile(`<[^>]+>`)

func plain(text string) string { return html.UnescapeString(tags.ReplaceAllString(nbsp(text), "")) }

type walk struct {
	t   *testing.T
	out *strings.Builder
}

func (w walk) title(s string) { w.out.WriteString("\n### " + s + "\n\n") }

func (w walk) show(what, text string, kb [][]domain.LinkButton) {
	w.out.WriteString("_" + what + "_\n\n```\n" + plain(text))
	if b := btnTexts(normKeyboard(kb)); b != "" {
		w.out.WriteString("\n" + b)
	}
	w.out.WriteString("\n```\n\n")
}

// reply shows a press's answer: the toast Telegram pops up, then the message it becomes.
func (w walk) reply(what string, r domain.ButtonReply) {
	if r.Toast != "" {
		what += " → pop-up «" + r.Toast + "»"
	}
	if r.Keep || r.Text == "" {
		w.show(what+" (the message stays)", "", nil)
		return
	}
	w.show(what, r.Text, r.Keyboard)
}

// walkData is the story in one language: demo-like, nothing real.
type walkData struct {
	house, title, summary, recipient, purpose, cash, stage1, stage2, what, note, camTitle, camSummary string
	jar, skip, cash1, today, done, label, receipt                                                     string
	// names are the people's first names: resident of flat 1, of flat 2, Money, Work, Project.
	names [5]string
}

var walkTexts = map[string]walkData{
	"uk": {house: "Будинок 1", title: "Акумулятор та інвертор для світла в підʼїздах", summary: "Світло на сходах під час відключень",
		recipient: "ОСББ «Наш дім»", purpose: "Внесок на акумулятор", cash: "старості підʼїзду", stage1: "Акумулятор та інвертор",
		stage2: "Проводка в підʼїздах", what: "Акумулятор 100 Аг", note: "Встановили, перевірили 4 години",
		camTitle: "Камери над двором", camSummary: "Дві камери над вʼїздом у двір",
		jar: "Банка", skip: "Пропустити", cash1: "Готівка", today: "Сьогодні", done: "Готово", label: "мешканці", receipt: "чек-0412.pdf",
		names: [5]string{"Ірина", "Оксана", "Олена", "Петро", "Марія"}},
	"en": {house: "House 1", title: "Battery and inverter for the entrance lights", summary: "Lights on the stairs during power cuts",
		recipient: "HOA «Our Home»", purpose: "Contribution for the battery", cash: "to the entrance warden", stage1: "Battery and inverter",
		stage2: "Wiring in the entrances", what: "Battery 100 Ah", note: "Installed, tested for 4 hours",
		camTitle: "Cameras over the yard", camSummary: "Two cameras over the yard entrance",
		jar: "Jar", skip: "Skip", cash1: "Cash", today: "Today", done: "Done", label: "residents", receipt: "receipt-0412.pdf",
		names: [5]string{"Iryna", "Oksana", "Olena", "Petro", "Maria"}},
}

func walkthrough(t *testing.T, loc string, out *strings.Builder) {
	b := newBotEnv(t)
	b.svc.DefaultLocale = func(context.Context) string { return loc }
	w := walk{t, out}
	x := walkTexts[loc]
	out.WriteString("\n## " + map[string]string{"uk": "Українською", "en": "In English"}[loc] + "\n")
	h := b.house
	h.Name = x.house
	b.must(b.r.Houses.Update(ctx, &h))
	for i, u := range []domain.User{b.resident, b.two, b.money, b.work, b.lead} {
		u.FirstName, u.LastName = x.names[i], map[string]string{"uk": "К.", "en": "K."}[loc]
		b.must(b.r.Users.Update(ctx, &u))
	}
	ways := []domain.PayWay{{Kind: domain.PayJar, URL: "https://send.monobank.ua/jar/demo"},
		{Kind: domain.PayAccount, Recipient: x.recipient, IBAN: "UA213223130000026007233566001", Purpose: x.purpose},
		{Kind: domain.PayCash, Text: x.cash}}
	b.update(domain.ProjectInput{Title: &x.title, Summary: &x.summary, PayWays: &ways, Status: ptr(domain.ProjectExecution)})
	pid := b.pid
	press := func(chat, data, what string) domain.ButtonReply {
		t.Helper()
		if data == "" {
			t.Fatalf("%s: no such button", what)
		}
		r := b.press(chat, data)
		w.reply(what, r)
		return r
	}
	typed := func(chat, text string) domain.OutMessage {
		t.Helper()
		if !b.text(chat, text) {
			t.Fatalf("%q not taken", text)
		}
		m := b.last(chat)
		w.show("types «"+text+"»", m.Text, m.Keyboard)
		return m
	}
	sent := func(chat string, f domain.IncomingFile, what string) domain.OutMessage {
		t.Helper()
		if !b.file(chat, f) {
			t.Fatalf("%s not taken", what)
		}
		m := b.last(chat)
		w.show(what, m.Text, m.Keyboard)
		return m
	}
	b.msgr.files["receipt"], b.msgr.files["photo"] = pdfBytes, pngBytes

	// Resident (flat 2): /projects → card → I contributed → pending.
	w.title("Resident: /projects → the card → I contributed")
	if ok, err := b.svc.OnCommand(ctx, "telegram", "9023", "9023"); err != nil || !ok {
		t.Fatal(err)
	}
	m := b.last("9023")
	w.show("/projects", m.Text, m.Keyboard)
	r := press("9023", m.Keyboard[0][0].Data, "taps the project")
	r = press("9023", btn(r.Keyboard, "💰"), "taps 💰")
	typed("9023", "abc")
	m = typed("9023", "250")
	r = press("9023", btn(m.Keyboard, x.jar), "taps the jar")
	r = press("9023", btn(r.Keyboard, x.skip), "taps Skip")
	r = press("9023", btn(r.Keyboard, "✅"), "taps Send")
	press("9023", btn(r.Keyboard, "◀"), "taps Back to the project")

	// Money member: the card's To confirm, Record contribution with type-ahead, Add expense with a receipt.
	w.title("Money member: To confirm from the card")
	r = press("9011", "prj:o:"+pid, "opens the card")
	r = press("9011", btn(r.Keyboard, "⏳"), "taps ⏳ To confirm")
	r = press("9011", btn(r.Keyboard, "✅"), "taps ✅ Confirm")
	if res := b.outboxTo("9023"); len(res) > 0 {
		w.show("the resident gets", res[len(res)-1].Msg.Text, nil)
	}

	w.title("Money member: Record contribution")
	r = press("9011", btn(r.Keyboard, "◀"), "taps Back to the project")
	press("9011", btn(r.Keyboard, "➕"), "taps Record contribution")
	m = typed("9011", "1")
	press("9011", m.Keyboard[0][0].Data, "taps the first match")
	m = typed("9011", "300")
	r = press("9011", btn(m.Keyboard, x.cash1), "taps Cash")
	r = press("9011", btn(r.Keyboard, x.today), "taps Today")
	press("9011", btn(r.Keyboard, "✅"), "taps Save")

	w.title("Money member: Add expense with a receipt")
	r = press("9011", "prj:o:"+pid, "opens the card")
	press("9011", btn(r.Keyboard, "🧾"), "taps Add expense")
	m = sent("9011", domain.IncomingFile{ID: "receipt", Name: x.receipt, Size: int64(len(pdfBytes))}, "sends "+x.receipt)
	press("9011", btn(m.Keyboard, x.done), "taps Done")
	typed("9011", "4 800")
	typed("9011", x.what)
	press("9011", btn(b.last("9011").Keyboard, "✅"), "taps Save")

	// Two stages (the first takes over the project's own collection).
	for _, st := range []string{x.stage1, x.stage2} {
		_, err := b.svc.AddStage(ctx, b.pr.ID, domain.StageInput{Title: ptr(st), Status: ptr(domain.ProjectExecution)}, b.admin, act(b.admin))
		b.must(err)
	}
	w.title("Work member: Close stage with photos")
	r = press("9012", "prj:o:"+pid, "opens the card")
	r = press("9012", btn(r.Keyboard, "✅"), "taps Close stage")
	press("9012", btn(r.Keyboard, x.stage1), "taps the stage")
	sent("9012", domain.IncomingFile{ID: "photo", Photo: true}, "sends a photo")
	m = sent("9012", domain.IncomingFile{ID: "photo", Photo: true}, "sends another photo")
	press("9012", btn(m.Keyboard, x.done), "taps Done")
	m = typed("9012", x.note)
	press("9012", btn(m.Keyboard, "✅"), "taps Close the stage")

	w.title("Project member: Open / close collection")
	r = press("9013", "prj:o:"+pid, "opens the card")
	r = press("9013", btn(r.Keyboard, "🔒"), "taps Close collection")
	press("9013", btn(r.Keyboard, "🔒"), "taps Close")
	r = press("9013", "prj:o:"+pid, "opens the card")
	r = press("9013", btn(r.Keyboard, "🔓"), "taps Open collection")
	press("9013", btn(r.Keyboard, "🔓"), "taps Open (the only stage not done is not asked)")

	w.title("A resident pressing a stale team button (an old Record contribution)")
	press("9021", "prj:d:r:"+pid, "taps ➕ Record contribution")

	w.title("Resident: a card with the collection off")
	off := false
	b.update(domain.ProjectInput{CollectionOn: &off, ExpensesOn: &off})
	press("9023", "prj:o:"+pid, "opens the card")

	// Post status needs a chat behind a label: the status env.
	w.title("Project member: Post status")
	s := newStatusEnv(t)
	s.svc.DefaultLocale = func(context.Context) string { return loc }
	s.svc.Messengers = domain.Messengers{"telegram": &fileMessenger{fakeMessenger: s.msgr}}
	s.f().link(s.lead, "9013")
	l := s.label
	l.Name = x.label
	s.must(s.r.Labels.Update(ctx, &l))
	s.update(domain.ProjectInput{Title: &x.camTitle, Summary: &x.camSummary, Status: ptr(domain.ProjectExecution)})
	spress := func(data, what string) domain.ButtonReply {
		r, err := s.svc.OnButton(ctx, "telegram", "9013", "100", data)
		s.must(err)
		r = normReply(r)
		w.reply(what, r)
		return r
	}
	r = spress("prj:o:"+itoa(s.pr.ID), "opens the card")
	r = spress(btn(r.Keyboard, "📣"), "taps Post status")
	spress(btn(r.Keyboard, "📌"), "taps Post and pin")
	none := []int64{}
	s.update(domain.ProjectInput{LabelIDs: &none})
	r = spress("prj:o:"+itoa(s.pr.ID), "a project without Announce to: opens the card")
	spress(btn(r.Keyboard, "📣"), "taps Post status")
}
