package domain_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// botPollEnv is a poll env whose outbox worker records poll messages and a
// forum chat carrying the "residents" label.
type botPollEnv struct {
	*pollEnv
	w         *domain.OutboxWorker
	residents domain.Label
}

func newBotPollEnv(t *testing.T) *botPollEnv {
	t.Helper()
	p := newPollEnv(t)
	b := &botPollEnv{pollEnv: p, w: p.worker()}
	b.w.OnSent("poll:", p.polls.Sent)
	ch, _ := p.acceptedForum(superGroup, "9")
	b.residents = p.mkLabel("residents")
	p.bind(b.residents, domain.LabelTarget{Type: domain.TargetChat, ID: ch.ID})
	return b
}

// voter is a linked resident of a flat of the env's house.
func (b *botPollEnv) voter(phone, tg string, apt int, st domain.ResidencyStatus) domain.User {
	b.t.Helper()
	u := b.resident(phone, b.house, apt, st)
	b.link(u, tg)
	return u
}

// sendsTo returns what was sent to a chat id, in order.
func (b *botPollEnv) sendsTo(chat string) []domain.OutMessage {
	b.msgr.mu.Lock()
	defer b.msgr.mu.Unlock()
	var out []domain.OutMessage
	for _, s := range b.msgr.sends {
		if s.To.ChatID == chat {
			out = append(out, s.Msg)
		}
	}
	return out
}

// lastBallotID is the id of the last ballot message sent to a chat.
func (b *botPollEnv) lastBallotID(chat string) string {
	b.msgr.mu.Lock()
	defer b.msgr.mu.Unlock()
	id := ""
	for _, s := range b.msgr.sends {
		if s.To.ChatID == chat {
			id = s.ID
		}
	}
	return id
}

func (b *botPollEnv) press(tg, msgID, data string) domain.ButtonReply {
	b.t.Helper()
	r, err := b.polls.OnButton(ctx, "telegram", tg, msgID, data)
	b.must(err)
	return r
}

func button(m domain.ButtonReply, text string) string {
	for _, row := range m.Keyboard {
		for _, btn := range row {
			if strings.Contains(btn.Text, text) {
				return btn.Data
			}
		}
	}
	return ""
}

func TestPollPublishDeliversBallotsAndAnnouncement(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	b.voter("+380501000002", "2002", 6, b.tenant)
	b.resident("+380501000003", b.house, 7, b.owner) // not linked: nothing to send to
	o := b.open(func(in *domain.PollInput) {
		in.StatusIDs, in.LabelIDs = ptr([]int64{b.owner.ID}), ptr([]int64{b.residents.ID})
	})
	b.drain(b.w)
	if got := b.sendsTo("2001"); len(got) != 1 || !strings.Contains(got[0].Text, "Cameras in the yard?") || len(got[0].Keyboard) != 1 {
		t.Fatalf("owner ballot = %+v", got)
	}
	if got := b.sendsTo("2002"); len(got) != 0 {
		t.Fatalf("tenant got %+v", got)
	}
	ann := b.sendsTo(superGroup)
	if len(ann) != 1 || !ann[0].Pin || !strings.Contains(ann[0].Keyboard[0][0].URL, "start=poll_"+strconv.FormatInt(o.ID, 10)) {
		t.Fatalf("announcement = %+v", ann)
	}
	msgs, _ := b.r.Polls.Messages(ctx, o.ID, "")
	if len(msgs) != 2 || msgs[0].Kind != domain.PollMsgBallot || msgs[0].Unit == "" || msgs[1].Kind != domain.PollMsgAnnouncement {
		t.Fatalf("recorded = %+v", msgs)
	}
}

func TestPollVoteFlowWithSecondPersonOfFlat(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	b.voter("+380501000002", "2002", 5, b.reg)
	o := b.open()
	b.drain(b.w)
	first := domain.ButtonReply{Keyboard: b.sendsTo("2001")[0].Keyboard}
	r := b.press("2001", b.lastBallotID("2001"), button(first, "For"))
	if !strings.Contains(r.Text, "For") || r.Toast == "" || button(r, "Change") == "" {
		t.Fatalf("accepted = %+v", r)
	}
	second := domain.ButtonReply{Keyboard: b.sendsTo("2002")[0].Keyboard}
	r = b.press("2002", b.lastBallotID("2002"), button(second, "Against"))
	if !strings.Contains(r.Text, "already voted") || !strings.Contains(r.Text, "Olena01") || button(r, "Yes") == "" {
		t.Fatalf("confirm = %+v", r)
	}
	yes := button(r, "Yes")
	// Meanwhile the first person changes the vote twice: B's Yes is stale.
	a1 := b.press("2001", b.lastBallotID("2001"), button(first, "For"))
	a2 := b.press("2001", b.lastBallotID("2001"), button(b.press("2001", b.lastBallotID("2001"), button(a1, "Change")), "Against"))
	if !strings.Contains(a2.Text, "Your vote: Against") {
		t.Fatalf("A changed = %+v", a2)
	}
	b.press("2001", b.lastBallotID("2001"), button(b.press("2001", b.lastBallotID("2001"), button(a2, "Change")), "For"))
	r = b.press("2002", b.lastBallotID("2002"), yes)
	if !strings.Contains(r.Text, "already voted") {
		t.Fatalf("stale yes = %+v", r)
	}
	r = b.press("2002", b.lastBallotID("2002"), button(r, "Yes"))
	if !strings.Contains(r.Text, "Your vote: Against") {
		t.Fatalf("changed = %+v", r)
	}
	bl, _ := b.r.Polls.Ballots(ctx, o.ID)
	if len(bl) != 1 || bl[0].Mask != 2 {
		t.Fatalf("ballots = %+v", bl)
	}
}

func TestPollPressOnSupersededBallot(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	o := b.open()
	b.drain(b.w)
	old := b.lastBallotID("2001")
	oldKb := domain.ButtonReply{Keyboard: b.sendsTo("2001")[0].Keyboard}
	ok, err := b.polls.OnStart(ctx, "telegram", "2001", "2001", "poll_"+strconv.FormatInt(o.ID, 10))
	if err != nil || !ok {
		t.Fatalf("OnStart = %v, %v", ok, err)
	}
	b.drain(b.w)
	if b.lastBallotID("2001") == old {
		t.Fatal("no fresh ballot")
	}
	r := b.press("2001", old, button(oldKb, "For"))
	if !strings.Contains(r.Text, "old message") || len(r.Keyboard) != 0 {
		t.Fatalf("stale = %+v", r)
	}
	if bl, _ := b.r.Polls.Ballots(ctx, o.ID); len(bl) != 0 {
		t.Fatal("stale press voted")
	}
}

func TestPollStartForTenantOnOwnersPoll(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000002", "2002", 6, b.tenant)
	o := b.open(func(in *domain.PollInput) { in.StatusIDs = ptr([]int64{b.owner.ID}) })
	ok, err := b.polls.OnStart(ctx, "telegram", "2002", "2002", "poll_"+strconv.FormatInt(o.ID, 10))
	b.drain(b.w)
	got := b.sendsTo("2002")
	if err != nil || !ok || len(got) != 1 || !strings.Contains(got[0].Text, "cannot vote") || len(got[0].Keyboard) != 0 {
		t.Fatalf("tenant start = %v %v %+v", ok, err, got)
	}
	if ok, _ := b.polls.OnStart(ctx, "telegram", "9999", "9999", "poll_1"); ok {
		t.Fatal("unknown person's start was taken")
	}
}

func TestPollsCommandListsVotable(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	b.open(func(in *domain.PollInput) { in.Question = ptr("Mine?") })
	b.open(func(in *domain.PollInput) {
		in.Question, in.StatusIDs = ptr("Tenants only?"), ptr([]int64{b.tenant.ID})
	})
	b.drain(b.w)
	before := len(b.sendsTo("2001"))
	ok, err := b.polls.OnCommand(ctx, "telegram", "2001", "2001")
	b.drain(b.w)
	got := b.sendsTo("2001")[before:]
	if err != nil || !ok || len(got) != 1 || len(got[0].Keyboard) != 1 || !strings.Contains(got[0].Keyboard[0][0].Text, "Mine?") {
		t.Fatalf("/polls = %v %v %+v", ok, err, got)
	}
	if !b.polls.InMenuFor(ctx, domain.User{Status: domain.StatusActive, HasResidency: true}) {
		t.Fatal("not in menu while on")
	}
}

func TestPollCloseFinishes(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	o := b.open(func(in *domain.PollInput) { in.LabelIDs = ptr([]int64{b.residents.ID}) })
	b.drain(b.w)
	b.press("2001", b.lastBallotID("2001"), button(domain.ButtonReply{Keyboard: b.sendsTo("2001")[0].Keyboard}, "For"))
	b.must(b.polls.Close(ctx, o.ID, b.a))
	b.drain(b.w)
	ann := b.sendsTo(superGroup)
	if len(ann) != 2 || !strings.Contains(ann[1].Text, "<pre>") || ann[1].Pin {
		t.Fatalf("results = %+v", ann)
	}
	if u := b.msgr.unpinnedMsgs(); len(u) != 1 {
		t.Fatalf("unpins = %+v", u)
	}
	edits := b.msgr.editsMade()
	sawAnn, sawBallot := false, false
	for _, e := range edits {
		if e.To.ChatID == superGroup && strings.Contains(e.Msg.Text, "ended") && len(e.Msg.Keyboard) == 0 {
			sawAnn = true
		}
		if e.To.ChatID == "2001" && strings.Contains(e.Msg.Text, "ended") {
			sawBallot = true
		}
	}
	if !sawAnn || !sawBallot {
		t.Fatalf("edits = %+v", edits)
	}
	r := b.press("2001", b.lastBallotID("2001"), "poll:v:"+strconv.FormatInt(o.ID, 10)+":"+b.unit(b.house, 5).Key()+":2:1")
	if !strings.Contains(r.Text, "ended") || len(r.Keyboard) != 0 {
		t.Fatalf("press after close = %+v", r)
	}
}

func TestPollAnnouncementWithoutPinRight(t *testing.T) {
	b := newBotPollEnv(t)
	o := b.open(func(in *domain.PollInput) { in.LabelIDs = ptr([]int64{b.residents.ID}) })
	b.msgr.sentWarnings = []error{&domain.SendError{Kind: domain.SendSentWarning, Err: errors.New("not enough rights")}}
	b.drain(b.w)
	if m, _ := b.r.Polls.Messages(ctx, o.ID, domain.PollMsgAnnouncement); len(m) != 1 {
		t.Fatalf("announcement not recorded: %+v", m)
	}
	b.must(b.polls.Close(ctx, o.ID, b.a))
	b.drain(b.w)
	if len(b.msgr.editsMade()) == 0 || len(b.sendsTo(superGroup)) != 2 {
		t.Fatal("no final edit or results without a pin")
	}
}

func TestPollButtonsWhileModuleOff(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	o := b.open()
	_, err := b.modules.SetEnabled(ctx, domain.PollsCode, false, b.a)
	b.must(err)
	r := b.press("2001", "1", "poll:v:"+strconv.FormatInt(o.ID, 10)+":"+b.unit(b.house, 5).Key()+":1:0")
	// The ballot keeps its buttons: they work again once the module is back on.
	if !r.Keep || !strings.Contains(r.Toast, "switched off") {
		t.Fatalf("off = %+v", r)
	}
	if _, err := b.polls.OnButton(context.Background(), "telegram", "2001", "1", "pen:ban:1"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("foreign data = %v", err)
	}
}

func TestPollSecondPersonSeesWhoVotedAndConfirms(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	b.voter("+380501000002", "2002", 5, b.reg)
	o := b.open()
	b.drain(b.w)
	b.press("2001", b.lastBallotID("2001"), button(domain.ButtonReply{Keyboard: b.sendsTo("2001")[0].Keyboard}, "For"))
	// B opens a fresh ballot after A voted: it says who voted, not "Your vote".
	ok, err := b.polls.OnStart(ctx, "telegram", "2002", "2002", "poll_"+strconv.FormatInt(o.ID, 10))
	if err != nil || !ok {
		t.Fatal(ok, err)
	}
	b.drain(b.w)
	got := b.sendsTo("2002")
	fresh := got[len(got)-1]
	if strings.Contains(fresh.Text, "Your vote") || !strings.Contains(fresh.Text, "Olena01") {
		t.Fatalf("B's ballot = %s", fresh.Text)
	}
	// Change → Against asks to confirm instead of overwriting A's vote.
	r := b.press("2002", b.lastBallotID("2002"), button(domain.ButtonReply{Keyboard: fresh.Keyboard}, "Change"))
	r = b.press("2002", b.lastBallotID("2002"), button(r, "Against"))
	if !strings.Contains(r.Text, "already voted") || button(r, "Yes") == "" {
		t.Fatalf("no confirmation: %+v", r)
	}
	if bl, _ := b.r.Polls.Ballots(ctx, o.ID); bl[0].Mask != 1 {
		t.Fatal("A's vote was overwritten without confirmation")
	}
}

// A press on an ended poll shows a unit's vote only to someone of that unit,
// whatever unit the button data names.
func TestPollPressAfterCloseHidesOtherUnitsVote(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	b.voter("+380501000002", "2002", 6, b.owner)
	o := b.open()
	b.drain(b.w)
	b.press("2002", b.lastBallotID("2002"), button(domain.ButtonReply{Keyboard: b.sendsTo("2002")[0].Keyboard}, "Against"))
	b.must(b.polls.Close(ctx, o.ID, b.a))
	b.drain(b.w)
	unit := func(apt string) string {
		n, _ := strconv.Atoi(apt)
		return "poll:v:" + strconv.FormatInt(o.ID, 10) + ":" + b.unit(b.house, n).Key() + ":2:0"
	}
	r := b.press("2001", b.lastBallotID("2001"), unit("6"))
	if !strings.Contains(r.Text, "ended") || strings.Contains(r.Text, "Against") {
		t.Fatalf("flat 5 pressing for flat 6 = %+v", r)
	}
	r = b.press("2002", b.lastBallotID("2002"), unit("6"))
	if !strings.Contains(r.Text, "Against") {
		t.Fatalf("flat 6 pressing for itself = %+v", r)
	}
}

func TestPollPressAfterEndsAtBeforeTick(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	o := b.open()
	b.drain(b.w)
	kb := domain.ButtonReply{Keyboard: b.sendsTo("2001")[0].Keyboard}
	b.clock.Advance(73 * time.Hour)
	r := b.press("2001", b.lastBallotID("2001"), button(kb, "For"))
	if !strings.Contains(r.Text, "ended") || len(r.Keyboard) != 0 {
		t.Fatalf("late press = %+v", r)
	}
	if bl, _ := b.r.Polls.Ballots(ctx, o.ID); len(bl) != 0 {
		t.Fatal("a late press voted")
	}
}

func TestPollPressWhenNoLongerEligibleKeepsBallot(t *testing.T) {
	b := newBotPollEnv(t)
	u := b.voter("+380501000001", "2001", 5, b.owner)
	o := b.open()
	rs, _ := b.r.Residencies.ListByUser(ctx, u.ID)
	b.must(b.r.Residencies.Delete(ctx, rs[0].ID))
	r := b.press("2001", "1", "poll:v:"+strconv.FormatInt(o.ID, 10)+":"+b.unit(b.house, 5).Key()+":1:0")
	if !r.Keep || !strings.Contains(r.Toast, "cannot vote") {
		t.Fatalf("not eligible = %+v", r)
	}
}

func TestPollDeliveriesLeaveOutEditsAndUnpins(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	o := b.open(func(in *domain.PollInput) { in.LabelIDs = ptr([]int64{b.residents.ID}) })
	b.drain(b.w)
	b.must(b.polls.Close(ctx, o.ID, b.a))
	b.drain(b.w)
	rows, err := b.polls.Deliveries(ctx, o.ID)
	b.must(err)
	// The ballot, the announcement and the results: no edits, no unpin.
	if len(rows) != 3 {
		t.Fatalf("deliveries = %d", len(rows))
	}
	for _, r := range rows {
		if r.Msg.Edit != "" || r.Msg.Unpin != "" {
			t.Fatalf("counted %+v", r.Msg)
		}
	}
}

func TestPollChooserRemembersTheChosenFlat(t *testing.T) {
	b := newBotPollEnv(t)
	u := b.resident("+380501000001", b.house, 5, b.owner, b.houseB, 7, b.owner)
	b.link(u, "2001")
	o := b.open()
	b.drain(b.w)
	chooser := domain.ButtonReply{Keyboard: b.sendsTo("2001")[0].Keyboard}
	msg := b.lastBallotID("2001")
	r := b.press("2001", msg, button(chooser, "apt 5 · 1"))
	b.press("2001", msg, button(r, "For"))
	b.must(b.polls.Close(ctx, o.ID, b.a))
	b.drain(b.w)
	for _, e := range b.msgr.editsMade() {
		if e.To.ChatID == "2001" && e.MessageID == msg && strings.Contains(e.Msg.Text, "Your vote: For") {
			return
		}
	}
	t.Fatalf("closing edit of the chooser shows no answer: %+v", b.msgr.editsMade())
}

func TestPollBusyTextOnlyForVotesInTheUsersLanguage(t *testing.T) {
	b := newBotPollEnv(t)
	u := b.voter("+380501000001", "2001", 5, b.owner)
	u.Locale = "uk"
	b.must(b.r.Users.Update(ctx, &u))
	if got := b.polls.BusyText(ctx, "telegram", "2001", "poll:v:1:h1a5:1:0"); got != "⏳ Приймаю голос…" {
		t.Fatalf("vote busy = %q", got)
	}
	for _, d := range []string{"poll:t:1:h1a5:3:0", "poll:s:1:h1a5:0:0", "poll:u:1::0:0", "poll:e:1:h1a5:0:1", "poll:n:1:h1a5:0:1"} {
		if got := b.polls.BusyText(ctx, "telegram", "2001", d); got != "" {
			t.Fatalf("%s busy = %q", d, got)
		}
	}
}

// countingMessages counts reads of a poll's whole message list.
type countingMessages struct {
	domain.PollRepo
	n *int
}

func (c countingMessages) Messages(ctx context.Context, pollID int64, kind string) ([]domain.PollMessage, error) {
	*c.n++
	return c.PollRepo.Messages(ctx, pollID, kind)
}

func TestPollPressReadsOnlyItsOwnMessage(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	b.open()
	b.drain(b.w)
	n := 0
	b.polls.R.Polls = countingMessages{PollRepo: b.r.Polls, n: &n}
	b.press("2001", b.lastBallotID("2001"), button(domain.ButtonReply{Keyboard: b.sendsTo("2001")[0].Keyboard}, "For"))
	if n != 0 {
		t.Fatalf("a press listed the poll's messages %d times", n)
	}
}

func TestPollButtonLegacyUnitKey(t *testing.T) {
	b := newBotPollEnv(t)
	b.voter("+380501000001", "2001", 5, b.owner)
	o := b.open()
	b.drain(b.w)
	// What the upgrade stores for a message sent before it.
	old := "h" + strconv.FormatInt(b.house.ID, 10) + "a5"
	_, err := b.db.Exec(`INSERT INTO premise_legacy_units (unit, premise_id) VALUES (?, ?)`, old, b.apt(b.house, 5))
	b.must(err)
	b.press("2001", b.lastBallotID("2001"), "poll:v:"+strconv.FormatInt(o.ID, 10)+":"+old+":1:0")
	ballot, err := b.r.Polls.Ballot(ctx, o.ID, b.unit(b.house, 5).Key())
	if err != nil || ballot.Mask != 1 {
		t.Fatalf("ballot = %+v, %v", ballot, err)
	}
	// An old key the upgrade did not know is refused, not an error (press fails the test on an error).
	r := b.press("2001", b.lastBallotID("2001"), "poll:v:"+strconv.FormatInt(o.ID, 10)+":h99a1:2:0")
	if r.Toast == "" {
		t.Errorf("unknown old key = %+v", r)
	}
}

func TestPollAnnouncementReachesPeopleOfTheLabel(t *testing.T) {
	b := newBotPollEnv(t)
	lead := b.voter("+380501000009", "2009", 9, b.tenant) // not a voter of this poll, but carries the label
	b.bind(b.residents, domain.LabelTarget{Type: domain.TargetUser, ID: lead.ID})
	o := b.open(func(in *domain.PollInput) {
		in.StatusIDs, in.LabelIDs = ptr([]int64{b.owner.ID}), ptr([]int64{b.residents.ID})
	})
	b.drain(b.w)
	got := b.sendsTo("2009")
	if len(got) != 1 || got[0].Pin || !strings.Contains(got[0].Keyboard[0][0].URL, "start=poll_"+strconv.FormatInt(o.ID, 10)) {
		t.Fatalf("person's announcement = %+v, want one, unpinned", got)
	}
	if ann := b.sendsTo(superGroup); len(ann) != 1 || !ann[0].Pin {
		t.Fatalf("chat announcement = %+v", ann)
	}
	msgs, _ := b.r.Polls.Messages(ctx, o.ID, domain.PollMsgAnnouncement)
	if len(msgs) != 2 {
		t.Fatalf("announcements = %+v, want the chat's and the person's", msgs)
	}
	for _, m := range msgs {
		if m.UserID != nil {
			t.Fatalf("announcement recorded as a ballot: %+v", m)
		}
	}
	b.must(b.polls.Close(ctx, o.ID, b.a))
	b.drain(b.w)
	if got := b.sendsTo("2009"); len(got) != 2 || !strings.Contains(got[1].Text, "<pre>") {
		t.Fatalf("person's results = %+v", got)
	}
}
