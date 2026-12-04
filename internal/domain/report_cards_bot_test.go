package domain_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func (c *cardEnv) pressReport(tg, data string) domain.ButtonReply {
	c.t.Helper()
	r, err := c.cards.OnButton(ctx, "telegram", tg, "100", data)
	c.must(err)
	return r
}

// filesTo are the files sent to a private chat.
func (c *cardEnv) filesTo(tg string) []sentFile {
	var out []sentFile
	for _, f := range c.msgr.sentFiles() {
		if f.To.ChatID == tg {
			out = append(out, f)
		}
	}
	return out
}

func TestReportBotPDF(t *testing.T) {
	c := newCardEnv(t)
	p := c.poll()
	pollID, projID := strconv.FormatInt(p.ID, 10), strconv.FormatInt(c.pr.ID, 10)
	outsider := c.mkUser("+380500000099", func(u *domain.User) { u.IsResident = false })
	c.link(outsider, "9099")
	cases := []struct {
		who, tg, data string
		level         domain.ReportLevel // "" = refused
	}{
		{"poll: resident in scope", "9021", "rep:f:poll:" + pollID, domain.ReportOpen},
		{"poll: admin", adminTG, "rep:f:poll:" + pollID, domain.ReportClosed},
		{"poll: outsider", "9099", "rep:f:poll:" + pollID, ""},
		{"project: resident", "9021", "rep:f:project:" + projID, domain.ReportOpen},
		{"project: Money tick", "9011", "rep:f:project:" + projID, domain.ReportClosed},
		{"project: Project tick", "9013", "rep:f:project:" + projID, domain.ReportClosed},
		{"project: admin", adminTG, "rep:f:project:" + projID, domain.ReportClosed},
		{"project: outsider", "9099", "rep:f:project:" + projID, ""},
		{"someone the bot does not know", "5555", "rep:f:poll:" + pollID, ""},
	}
	for _, tc := range cases {
		before := len(c.filesTo(tc.tg))
		r := c.pressReport(tc.tg, tc.data)
		files := c.filesTo(tc.tg)
		if tc.level == "" {
			if len(files) != before || !r.Keep || r.Toast != "This report is not available to you." {
				t.Errorf("%s: reply %+v, files %d", tc.who, r, len(files))
			}
			continue
		}
		if len(files) != before+1 || !r.Keep || r.Toast != "The report is sent as a separate message." {
			t.Errorf("%s: reply %+v, files %d", tc.who, r, len(files))
			continue
		}
		f := files[len(files)-1]
		kind, id, _ := strings.Cut(strings.TrimPrefix(tc.data, "rep:f:"), ":")
		if f.Name != kind+"-"+id+"-report-"+string(tc.level)+".pdf" || !strings.HasPrefix(string(f.Data), "PDF "+kind+" "+string(tc.level)) {
			t.Errorf("%s: file %s %q", tc.who, f.Name, f.Data)
		}
		if closed := strings.Contains(f.Caption, "not for chats"); closed != (tc.level == domain.ReportClosed) {
			t.Errorf("%s: caption %q", tc.who, f.Caption)
		}
	}
	if n := c.auditOn(domain.ActReportExported, domain.PollTarget(p.ID)); n != 1 {
		t.Errorf("closed poll PDFs audited = %d", n)
	}
	if n := c.auditOn(domain.ActReportExported, domain.ProjectTarget(c.pr.ID)); n != 3 {
		t.Errorf("closed project PDFs audited = %d", n)
	}
	// The renderer is busy: said in words, nothing sent.
	c.draw.busy = true
	before := len(c.filesTo("9021"))
	if r := c.pressReport("9021", "rep:f:poll:"+pollID); !r.Keep || !strings.Contains(r.Toast, "Try again in a minute") ||
		len(c.filesTo("9021")) != before {
		t.Errorf("busy = %+v", r)
	}
	if got := c.cards.BusyText(ctx, "telegram", "9021", "rep:f:poll:"+pollID); got != "📊 Drawing the report…" {
		t.Errorf("busy text = %q", got)
	}
}

func TestReportBotPost(t *testing.T) {
	c := newCardEnv(t)
	c.drain(c.w)
	projID := strconv.FormatInt(c.pr.ID, 10)

	// The card: the Project tick gets both buttons, the Money tick only the report.
	card := func(tg string) [][]domain.LinkButton {
		t.Helper()
		r, err := c.projects.OnButton(ctx, "telegram", tg, "100", "prj:o:"+projID)
		c.must(err)
		return r.Keyboard
	}
	if kb := card("9013"); btn(kb, "📊 Report") != "rep:f:project:"+projID || btn(kb, "📣 Post report to chats") != "rep:p:project:"+projID {
		t.Fatalf("lead card:\n%s", btnTexts(kb))
	}
	if kb := card("9011"); btn(kb, "📊 Report") == "" || btn(kb, "📣") != "" {
		t.Fatalf("money card:\n%s", btnTexts(kb))
	}
	if kb := card("9021"); btn(kb, "📊 Report") == "" || btn(kb, "📣") != "" {
		t.Fatalf("resident card:\n%s", btnTexts(kb))
	}

	// 📣 asks first, in a new message.
	sent := len(c.msgr.delivered())
	if r := c.pressReport("9013", "rep:p:project:"+projID); !r.Keep || r.Toast != "" {
		t.Fatalf("ask reply = %+v", r)
	}
	ask := c.msgr.delivered()[sent]
	if ask.To.ChatID != "9013" || !strings.Contains(ask.Msg.Text, "<b>Cameras</b>") ||
		!strings.Contains(ask.Msg.Text, "Send the report card to:\n• yard\n\n") || btn(ask.Msg.Keyboard, "📌 Post and pin") == "" ||
		btn(ask.Msg.Keyboard, "Cancel") != "rep:x:project:"+projID {
		t.Fatalf("ask:\n%s", rendered(ask.Msg.Text, ask.Msg.Keyboard))
	}
	if r := c.pressReport("9013", btn(ask.Msg.Keyboard, "Cancel")); r.Text != "The report was not posted." || len(r.Keyboard) != 0 {
		t.Fatalf("cancel = %+v", r)
	}
	r := c.pressReport("9013", btn(ask.Msg.Keyboard, "📌 Post and pin"))
	if r.Text != "📣 The report card is sent to 1 place." || len(r.Keyboard) != 0 {
		t.Fatalf("posted = %+v", r)
	}
	c.clock.Advance(5 * time.Second)
	c.drain(c.w)
	ph := c.photos()
	if len(ph) != 1 || !ph[0].Msg.Pin || !strings.HasPrefix(ph[0].Msg.Text, "🏗 Cameras") {
		t.Fatalf("card = %+v", ph)
	}
	// Asking again says the card is there and will be replaced; posting replaces it.
	sent = len(c.msgr.delivered())
	c.pressReport("9013", "rep:p:project:"+projID)
	if ask := c.msgr.delivered()[sent]; !strings.Contains(ask.Msg.Text, "1 of them has this report&#39;s card already: it will be replaced.") {
		t.Fatalf("ask again:\n%s", ask.Msg.Text)
	}
	if r := c.pressReport("9013", "rep:a:project:"+projID+":ok"); !strings.Contains(r.Text, "In 1 of them it replaced the old card.") {
		t.Fatalf("reposted = %+v", r)
	}
	// The Money tick may not post, even with the button's data.
	if r := c.pressReport("9011", "rep:p:project:"+projID); r.Toast != "This report is not available to you." {
		t.Fatalf("money ask = %+v", r)
	}
	if r := c.pressReport("9011", "rep:a:project:"+projID+":ok"); r.Text != "This report is not available to you." {
		t.Fatalf("money post = %+v", r)
	}
	// A busy renderer keeps the confirm step.
	c.draw.busy = true
	if r := c.pressReport("9013", "rep:a:project:"+projID+":ok"); !r.Keep || !strings.Contains(r.Toast, "Try again in a minute") {
		t.Fatalf("busy post = %+v", r)
	}
	// No labels: the ask is refused in words.
	none := []int64{}
	_, err := c.projects.Update(ctx, c.pr.ID, domain.ProjectInput{LabelIDs: &none}, c.admin, act(c.admin))
	c.must(err)
	if r := c.pressReport(adminTG, "rep:p:project:"+projID); r.Toast != "Set the labels first, so the report has somewhere to go." {
		t.Fatalf("no labels = %+v", r)
	}
}

func TestReportBotPollCard(t *testing.T) {
	c := newCardEnv(t)
	p := c.poll()
	c.drain(c.w)
	pollID := strconv.FormatInt(p.ID, 10)
	// The resident's ballot carries 📊 Report, not 📣.
	ballot := c.sendsTo("9021")
	if len(ballot) != 1 || btn(ballot[0].Keyboard, "📊 Report") != "rep:f:poll:"+pollID || btn(ballot[0].Keyboard, "📣") != "" {
		t.Fatalf("ballot = %+v", ballot)
	}
	// A press keeps the row on what the ballot becomes.
	r, err := c.polls.OnButton(ctx, "telegram", "9021", c.lastBallotID("9021"), btn(ballot[0].Keyboard, "For"))
	c.must(err)
	if btn(r.Keyboard, "📊 Report") == "" {
		t.Fatalf("after a vote:\n%s", rendered(r.Text, r.Keyboard))
	}
	// The admin is no voter here: the deep link answers with the poll's card, 📊 and 📣.
	ok, err := c.polls.OnStart(ctx, "telegram", adminTG, adminTG, "poll_"+pollID)
	c.must(err)
	c.drain(c.w)
	got := c.sendsTo(adminTG)
	last := got[len(got)-1]
	if !ok || !strings.Contains(last.Text, "Cameras in the yard?") || !strings.Contains(last.Text, "1 of ") ||
		btn(last.Keyboard, "📣 Post report to chats") != "rep:p:poll:"+pollID {
		t.Fatalf("admin card:\n%s", rendered(last.Text, last.Keyboard))
	}
	// Once closed, the deep link gives the resident the card with the results and 📊 Report.
	c.must(c.polls.Close(ctx, p.ID, c.a))
	c.drain(c.w)
	_, err = c.polls.OnStart(ctx, "telegram", "9021", "9021", "poll_"+pollID)
	c.must(err)
	c.drain(c.w)
	got = c.sendsTo("9021")
	last = got[len(got)-1]
	if !strings.Contains(last.Text, "<pre>") || !strings.Contains(last.Text, "Voting has ended") || btn(last.Keyboard, "📊 Report") == "" ||
		btn(last.Keyboard, "📣") != "" {
		t.Fatalf("closed card:\n%s", rendered(last.Text, last.Keyboard))
	}
}

func TestReportBotHome(t *testing.T) {
	c := newCardEnv(t)
	ok, err := c.cards.OnStart(ctx, "telegram", "9021", "9021", "home")
	if err != nil || !ok || len(c.links) != 1 || c.links[0] != "/my" {
		t.Fatalf("home = %v %v %v", ok, err, c.links)
	}
	m := c.msgr.delivered()
	last := m[len(m)-1].Msg
	if !strings.Contains(last.Text, "My home in your cabinet") || len(last.Buttons) != 1 || last.Buttons[0].Text != "Open the cabinet" {
		t.Fatalf("home message = %+v", last)
	}
	if ok, err := c.cards.OnStart(ctx, "telegram", "5555", "5555", "home"); ok || err != nil {
		t.Fatalf("unknown person = %v %v", ok, err)
	}
	if ok, _ := c.cards.OnStart(ctx, "telegram", "9021", "9021", "homework"); ok {
		t.Fatal("another payload was taken")
	}
}

// The bot's confirm step counts the people a label reaches, without their names, and the card goes to them too.
func TestReportBotPostToPeople(t *testing.T) {
	c := newCardEnv(t)
	c.bind(c.residents, domain.LabelTarget{Type: domain.TargetUser, ID: c.res.ID})
	c.drain(c.w)
	projID := strconv.FormatInt(c.pr.ID, 10)

	sent := len(c.msgr.delivered())
	c.pressReport("9013", "rep:p:project:"+projID)
	ask := c.msgr.delivered()[sent]
	if !strings.Contains(ask.Msg.Text, "Send the report card to:\n• yard\n• 👤 1 person, privately in the bot\n") ||
		strings.Contains(ask.Msg.Text, c.res.FirstName) {
		t.Fatalf("ask:\n%s", ask.Msg.Text)
	}
	if r := c.pressReport("9013", btn(ask.Msg.Keyboard, "📣 Post")); r.Text != "📣 The report card is sent to 2 places." {
		t.Fatalf("posted = %+v", r)
	}
	c.clock.Advance(5 * time.Second)
	c.drain(c.w)
	var toRes int
	for _, s := range c.msgr.delivered() {
		if s.To.ChatID == "9021" && s.Msg.Image != nil && !s.Msg.Pin {
			toRes++
		}
	}
	if toRes != 1 || len(c.photos()) != 1 {
		t.Fatalf("cards to the resident = %d, to the chat = %d", toRes, len(c.photos()))
	}
}
