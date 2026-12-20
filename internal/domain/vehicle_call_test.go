package domain_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/locales"
)

type callEnv struct {
	*vehEnv
	caller, boss domain.User
	msgr         *fakeMessenger
}

// newCallEnv: a and b (flats 1 and 2) both registered AA1234BB; caller (flat 3) is a resident with no car; boss is an admin.
func newCallEnv(t *testing.T) *callEnv {
	t.Helper()
	v := newVehEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	v.svc.I18n = tr
	v.svc.DefaultLocale = func(context.Context) string { return "en" }
	v.svc.Notifier = &domain.Notifier{R: v.r, Now: v.clock.Now, I18n: tr}
	c := &callEnv{vehEnv: v, msgr: &fakeMessenger{}}
	v.svc.Messengers = domain.Messengers{"telegram": c.msgr}
	c.caller = v.mkResident("+380500000003", v.apt(v.house, 3), func(u *domain.User) { u.FirstName, u.LastName, u.Locale = "Ivan", "Bondar", "en" })
	c.boss = v.mkUser("+380500000004", admin, func(u *domain.User) { u.Locale = "en" })
	for i, u := range []domain.User{v.a, v.b, c.caller, c.boss} {
		v.link(u, string(rune('1'+i))+"00")
	}
	for _, u := range []domain.User{v.a, v.b} {
		x := v.get(u.ID)
		x.Locale = "en"
		v.must(v.r.Users.Update(ctx, &x))
	}
	v.add(v.a, "Skoda", "AA 1234 BB")
	v.add(v.b, "", "aa1234bb")
	return c
}

func (c *callEnv) call(in domain.CallInput) (domain.VehicleCall, error) {
	return c.svc.Call(ctx, c.caller.ID, in, actor(c.caller))
}

func (c *callEnv) sent(origin string) []domain.OutboxItem {
	c.t.Helper()
	items, err := c.r.Outbox.ListByOrigin(ctx, origin)
	c.must(err)
	return items
}

func callOrigin(prefix string, id int64) string { return prefix + ":" + itoa(id) }

func TestVehicleCallReachesEveryOwner(t *testing.T) {
	c := newCallEnv(t)
	if _, err := c.call(domain.CallInput{Plate: "ZZ999", Reason: "blocking"}); !field(err, "plate", domain.CallNotRegistered) {
		t.Fatalf("unknown plate = %v", err)
	}
	if _, err := c.svc.Call(ctx, c.a.ID, domain.CallInput{Plate: "AA1234BB", Reason: "blocking"}, actor(c.a)); !field(err, "plate", domain.CallOwnCar) {
		t.Fatalf("own car = %v", err)
	}
	if _, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "other"}); !field(err, "note", "required") {
		t.Fatalf("other without note = %v", err)
	}
	stranger := c.mkUser("+380500000009")
	if _, err := c.svc.Call(ctx, stranger.ID, domain.CallInput{Plate: "AA1234BB", Reason: "blocking"}, actor(stranger)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("non-resident = %v", err)
	}

	call, err := c.call(domain.CallInput{Plate: "аа-1234-вв", Reason: "blocking"})
	if err != nil {
		t.Fatal(err)
	}
	if call.PlateNorm != "AA1234BB" || call.State != domain.CallOpen || len(call.Targets) != 2 {
		t.Fatalf("call = %+v", call)
	}
	owners := c.sent(callOrigin("vcall", call.ID))
	if len(owners) != 2 {
		t.Fatalf("owners got %d messages", len(owners))
	}
	for _, it := range owners {
		// Nobody is anonymous: the owner sees who calls, but not the caller's phone.
		if !strings.Contains(it.Msg.Text, "Ivan Bondar") || strings.Contains(it.Msg.Text, c.caller.Phone) ||
			len(it.Msg.Keyboard) != 2 || len(it.Msg.Keyboard[0]) != 2 {
			t.Fatalf("owner message = %+v", it.Msg)
		}
	}
	if c.auditCount(domain.ActVehicleCalled) != 1 {
		t.Fatal("call not audited")
	}

	// The cabinet shows the call to both sides.
	outs, _, err := c.svc.MyCallViews(ctx, c.caller.ID)
	if err != nil || len(outs) != 1 || outs[0].Owners != 2 || !outs[0].Live || outs[0].AnsweredBy != nil {
		t.Fatalf("caller's view = %+v, %v", outs, err)
	}
	_, ins, err := c.svc.MyCallViews(ctx, c.b.ID)
	if err != nil || len(ins) != 1 || ins[0].Caller == nil || ins[0].Caller.Name != "Ivan Bondar" || ins[0].Caller.Phone != "" ||
		len(ins[0].Answers) != 4 || ins[0].Target.CarPlate != "AA1234BB" {
		t.Fatalf("owner's view = %+v, %v", ins, err)
	}
}

func TestVehicleCallAnswers(t *testing.T) {
	c := newCallEnv(t)
	call, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "lights"})
	c.must(err)
	// The bot posted both owners' messages: they are edited as the call goes on.
	for i, it := range c.sent(callOrigin("vcall", call.ID)) {
		c.must(c.svc.CallSent(ctx, it, domain.SentMessage{ID: itoa(int64(50 + i))}))
	}

	if _, err := c.svc.Answer(ctx, c.caller.ID, call.ID, domain.AnswerComing, actor(c.caller)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a stranger answered: %v", err)
	}
	if _, err := c.svc.Answer(ctx, c.a.ID, call.ID, domain.AnswerComing, actor(c.a)); err != nil {
		t.Fatal(err)
	}
	told := c.sent(callOrigin("vcallr", call.ID))
	if len(told) != 1 || !strings.Contains(told[0].Msg.Text, "is coming") {
		t.Fatalf("caller told %+v", told)
	}
	edits := 0
	for _, it := range c.sent(callOrigin("vcall", call.ID)) {
		if it.Msg.Edit != "" {
			edits++
		}
	}
	if edits != 2 {
		t.Fatalf("edits = %d, want both owners' messages", edits)
	}
	// Another owner can't answer an answered call...
	if _, err := c.svc.Answer(ctx, c.b.ID, call.ID, domain.AnswerComing, actor(c.b)); !errors.Is(err, domain.ErrCallClosed) {
		t.Fatalf("second owner = %v", err)
	}
	// ...but the one who is coming may still send their phone, and only then the caller sees it.
	outs, _, _ := c.svc.MyCallViews(ctx, c.caller.ID)
	if outs[0].AnsweredBy == nil || outs[0].AnsweredBy.Name != "Olena Koval" || outs[0].AnsweredBy.Phone != "" {
		t.Fatalf("before phone: %+v", outs[0].AnsweredBy)
	}
	if _, err := c.svc.Answer(ctx, c.a.ID, call.ID, domain.AnswerPhone, actor(c.a)); err != nil {
		t.Fatal(err)
	}
	outs, _, _ = c.svc.MyCallViews(ctx, c.caller.ID)
	if outs[0].AnsweredBy.Phone != c.a.Phone {
		t.Fatalf("after phone: %+v", outs[0].AnsweredBy)
	}
	told = c.sent(callOrigin("vcallr", call.ID))
	if len(told) != 2 || !strings.Contains(told[1].Msg.Text, c.a.Phone) {
		t.Fatalf("caller told %+v", told)
	}
	if _, err := c.svc.Answer(ctx, c.a.ID, call.ID, domain.AnswerPhone, actor(c.a)); !errors.Is(err, domain.ErrCallClosed) {
		t.Fatalf("phone twice = %v", err)
	}
	if c.auditCount(domain.ActVehiclePhoneShared) != 1 || c.auditCount(domain.ActVehicleCallAnswer) != 1 {
		t.Fatal("answers not audited")
	}
}

func TestVehicleCallCantEscalatesAtOnce(t *testing.T) {
	c := newCallEnv(t)
	call, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "touched"})
	c.must(err)
	if _, err := c.svc.Answer(ctx, c.a.ID, call.ID, domain.AnswerCant, actor(c.a)); err != nil {
		t.Fatal(err)
	}
	esc := c.sent(callOrigin("vcalle", call.ID))
	// Escalations carry phones, so they go to people privately: here the only admin.
	if len(esc) != 1 || esc[0].UserID == nil || *esc[0].UserID != c.boss.ID || !strings.Contains(esc[0].Msg.Text, c.caller.Phone) {
		t.Fatalf("escalation = %+v", esc)
	}
	// The other owner may still come.
	if _, err := c.svc.Answer(ctx, c.b.ID, call.ID, domain.AnswerComing, actor(c.b)); err != nil {
		t.Fatal(err)
	}
	// The timer does not escalate the call again.
	c.clock.Advance(15 * time.Minute)
	if _, err := c.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(c.sent(callOrigin("vcalle", call.ID))); n != 1 {
		t.Fatalf("escalations = %d", n)
	}
}

func TestVehicleCallTimer(t *testing.T) {
	c := newCallEnv(t)
	call, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "alarm"})
	c.must(err)
	c.clock.Advance(5 * time.Minute)
	if _, err := c.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(c.sent(callOrigin("vcalle", call.ID))); n != 0 {
		t.Fatal("escalated too early")
	}
	c.clock.Advance(6 * time.Minute)
	if _, err := c.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(c.sent(callOrigin("vcalle", call.ID))); n != 1 {
		t.Fatalf("escalations after 11 min = %d", n)
	}
	if _, err := c.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(c.sent(callOrigin("vcalle", call.ID))); n != 1 {
		t.Fatalf("escalated twice: %d", n)
	}
	c.clock.Advance(time.Hour)
	if _, err := c.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	got, err := c.r.VehicleCalls.Get(ctx, call.ID)
	if err != nil || got.State != domain.CallExpired {
		t.Fatalf("after the hour: %+v, %v", got, err)
	}
	if _, err := c.svc.Answer(ctx, c.a.ID, call.ID, domain.AnswerComing, actor(c.a)); !errors.Is(err, domain.ErrCallClosed) {
		t.Fatalf("answer after the end = %v", err)
	}
	last := c.sent(callOrigin("vcallr", call.ID))
	if len(last) == 0 || !strings.Contains(last[len(last)-1].Msg.Text, "answered") {
		t.Fatalf("caller not told it ended: %+v", last)
	}
	// After 90 days the log is gone.
	c.clock.Advance(domain.CallKeep)
	if _, err := c.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.r.VehicleCalls.Get(ctx, call.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("old call = %v", err)
	}
}

func TestVehicleCallLimits(t *testing.T) {
	c := newCallEnv(t)
	c.add(c.b, "", "BB1")
	_, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "blocking"})
	c.must(err)
	if _, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "blocking"}); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("same plate at once = %v", err)
	}
	// Another plate is fine; the same one again after 10 minutes too.
	if _, err := c.call(domain.CallInput{Plate: "BB1", Reason: "blocking"}); err != nil {
		t.Fatal(err)
	}
	c.clock.Advance(11 * time.Minute)
	spam, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "blocking"})
	c.must(err)
	// Two spam marks in a day stop the caller.
	_, err = c.svc.Answer(ctx, c.a.ID, spam.ID, domain.AnswerSpam, actor(c.a))
	c.must(err)
	_, err = c.svc.Answer(ctx, c.b.ID, spam.ID, domain.AnswerSpam, actor(c.b))
	c.must(err)
	if got, _ := c.r.VehicleCalls.Get(ctx, spam.ID); got.State != domain.CallDeclined {
		t.Fatalf("all owners declined: state %q", got.State)
	}
	if _, err := c.call(domain.CallInput{Plate: "BB1", Reason: "lights"}); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("after two spam marks = %v", err)
	}
	if c.auditCount(domain.ActVehicleCallSpam) != 2 {
		t.Fatal("spam not audited")
	}
}

func TestVehicleCallSettings(t *testing.T) {
	c := newCallEnv(t)
	set, err := c.svc.Settings(ctx)
	if err != nil || set != domain.DefaultVehicleSettings {
		t.Fatalf("defaults = %+v, %v", set, err)
	}
	bad := set
	bad.CallMinutes, bad.EscalateTo = 1, "chat"
	if _, err := c.svc.SaveSettings(ctx, bad, actor(c.boss)); !field(err, "callMinutes", "out_of_range") || !field(err, "escalateTo", "invalid") {
		t.Fatalf("bad settings = %v", err)
	}
	none := set
	none.EscalateTo, none.CallsPerHour = domain.EscalateToNone, 1
	if _, err := c.svc.SaveSettings(ctx, none, actor(c.boss)); err != nil {
		t.Fatal(err)
	}
	c.add(c.b, "", "BB1")
	call, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "blocking"})
	c.must(err)
	if _, err := c.call(domain.CallInput{Plate: "BB1", Reason: "blocking"}); !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("one call an hour = %v", err)
	}
	_, err = c.svc.Answer(ctx, c.a.ID, call.ID, domain.AnswerCant, actor(c.a))
	c.must(err)
	if n := len(c.sent(callOrigin("vcalle", call.ID))); n != 0 {
		t.Fatalf("escalated with escalation off: %d", n)
	}
}

func TestVehicleCallBot(t *testing.T) {
	c := newCallEnv(t)
	// The caller is linked as "300".
	if ok, err := c.svc.OnCommand(ctx, "telegram", "300", "300"); !ok || err != nil {
		t.Fatalf("/car = %v, %v", ok, err)
	}
	if ok, err := c.svc.OnText(ctx, "telegram", "300", "x"); !ok || err != nil {
		t.Fatalf("bad plate = %v, %v", ok, err)
	}
	if ok, err := c.svc.OnText(ctx, "telegram", "300", "aa 1234 bb"); !ok || err != nil {
		t.Fatalf("plate = %v, %v", ok, err)
	}
	r, err := c.svc.OnButton(ctx, "telegram", "300", "1", "veh:r:other")
	if err != nil || !strings.Contains(r.Text, "few words") {
		t.Fatalf("other = %+v, %v", r, err)
	}
	if ok, err := c.svc.OnText(ctx, "telegram", "300", "Your boot is open"); !ok || err != nil {
		t.Fatalf("note = %v, %v", ok, err)
	}
	calls, _, err := c.r.VehicleCalls.List(ctx, domain.CallQuery{CallerID: c.caller.ID})
	if err != nil || len(calls) != 1 || calls[0].Note != "Your boot is open" || calls[0].Reason != "other" {
		t.Fatalf("calls = %+v, %v", calls, err)
	}
	texts := []string{}
	for _, s := range c.msgr.sends {
		texts = append(texts, s.Msg.Text)
	}
	if len(texts) != 4 || !strings.Contains(texts[1], "does not look like a plate") || !strings.Contains(texts[3], "call is sent") {
		t.Fatalf("bot said %q", texts)
	}
	// After the dialog, texts are not the module's.
	if ok, _ := c.svc.OnText(ctx, "telegram", "300", "hello"); ok {
		t.Fatal("took a text outside the dialog")
	}

	// Owner "100" (a) presses "I'm coming" under the message.
	r, err = c.svc.OnButton(ctx, "telegram", "100", "50", "veh:a:"+itoa(calls[0].ID)+":c")
	if err != nil || !strings.Contains(r.Text, "You answered: coming") || len(r.Keyboard) != 1 {
		t.Fatalf("coming = %+v, %v", r, err)
	}
	// Owner "200" (b) is too late: a toast and the message without buttons.
	r, err = c.svc.OnButton(ctx, "telegram", "200", "51", "veh:a:"+itoa(calls[0].ID)+":c")
	if err != nil || r.Toast == "" || len(r.Keyboard) != 0 || !strings.Contains(r.Text, "Another owner") {
		t.Fatalf("late = %+v, %v", r, err)
	}
}

func TestVehicleCallAnnounce(t *testing.T) {
	c := newCallEnv(t)
	cars := domain.Label{Name: "cars", CreatedAt: c.clock.Now(), UpdatedAt: c.clock.Now()}
	c.must(c.r.Labels.Create(ctx, &cars))
	// The label reaches a neighbour privately here; in a community it sits on the group's "Cars" topic.
	c.must(c.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetUser, ID: c.caller.ID}, []int64{cars.ID}))
	set, err := c.svc.Settings(ctx)
	c.must(err)
	bad := set
	bad.AnnounceLabelID = 999
	if _, err := c.svc.SaveSettings(ctx, bad, actor(c.boss)); !field(err, "announceLabelId", "invalid") {
		t.Fatalf("missing label = %v", err)
	}
	// Admins hear nothing; only the group is told.
	set.EscalateTo, set.AnnounceLabelID = domain.EscalateToNone, cars.ID
	_, err = c.svc.SaveSettings(ctx, set, actor(c.boss))
	c.must(err)

	// "Can't come" stays private: no announcement.
	cant, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "lights"})
	c.must(err)
	_, err = c.svc.Answer(ctx, c.a.ID, cant.ID, domain.AnswerCant, actor(c.a))
	c.must(err)
	if n := len(c.sent(callOrigin("vcalla", cant.ID))); n != 0 {
		t.Fatalf("announced a 'can't': %d", n)
	}

	c.clock.Advance(11 * time.Minute)
	call, err := c.svc.Call(ctx, c.boss.ID, domain.CallInput{Plate: "AA1234BB", Reason: "blocking", Note: "flat 7 says hi"}, actor(c.boss))
	c.must(err)
	c.clock.Advance(11 * time.Minute)
	_, err = c.svc.RunCalls(ctx)
	c.must(err)
	ann := c.sent(callOrigin("vcalla", call.ID))
	if len(ann) != 1 {
		t.Fatalf("announcements = %d", len(ann))
	}
	text := ann[0].Msg.Text
	if !strings.Contains(text, "AA1234BB") || !strings.Contains(text, "blocks the way") {
		t.Fatalf("announcement = %q", text)
	}
	for _, private := range []string{"Olena", "Petro", "Koval", "flat 7", "+380"} {
		if strings.Contains(text, private) {
			t.Fatalf("announcement leaks %q: %q", private, text)
		}
	}
	if n := len(c.sent(callOrigin("vcalle", call.ID))); n != 0 {
		t.Fatalf("admins told with escalation off: %d", n)
	}
	// Once sent, an owner's answer edits it.
	c.must(c.svc.AnnounceSent(ctx, ann[0], domain.SentMessage{ID: "777"}))
	_, err = c.svc.Answer(ctx, c.b.ID, call.ID, domain.AnswerComing, actor(c.b))
	c.must(err)
	ann = c.sent(callOrigin("vcalla", call.ID))
	if len(ann) != 2 || ann[1].Msg.Edit != "777" || !strings.Contains(ann[1].Msg.Text, "answered") {
		t.Fatalf("after the answer = %+v", ann)
	}
}

// Escalations go to the people who manage vehicles (vehicles.manage), not to every role holder: someone who only
// publishes the feed is not told.
func TestEscalationsGoToVehicleManagers(t *testing.T) {
	c := newCallEnv(t)
	keeper := c.mkUser("+380500000041", holding(c.mkRole("keeper", domain.PermVehiclesManage).Key))
	c.link(keeper, "2000041")
	editor := c.mkUser("+380500000042", holding(c.mkRole("editor", domain.PermFeedPublish).Key))
	c.link(editor, "2000042")
	call, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "touched"})
	c.must(err)
	if _, err := c.svc.Answer(ctx, c.a.ID, call.ID, domain.AnswerCant, actor(c.a)); err != nil {
		t.Fatal(err)
	}
	to := map[int64]bool{}
	for _, it := range c.sent(callOrigin("vcalle", call.ID)) {
		if it.UserID != nil {
			to[*it.UserID] = true
		}
	}
	if !to[keeper.ID] || to[editor.ID] {
		t.Fatalf("escalation to %v (keeper %d, editor %d)", to, keeper.ID, editor.ID)
	}
}

// Plates a person tries count, found or not: past PlateLookupsPerHour every plate gets the same refusal, so trying
// plates one after another does not tell which cars are the community's.
func TestVehicleCallPlateLookups(t *testing.T) {
	c := newCallEnv(t)
	c.svc.Limits = ratelimit.New(c.clock.Now)
	for i := range domain.PlateLookupsPerHour {
		if _, err := c.call(domain.CallInput{Plate: "ZZ" + itoa(int64(1000+i)), Reason: "blocking"}); !field(err, "plate", domain.CallNotRegistered) {
			t.Fatalf("lookup %d = %v", i+1, err)
		}
	}
	for _, p := range []string{"ZZ9999", "AA1234BB"} {
		if _, err := c.call(domain.CallInput{Plate: p, Reason: "blocking"}); !errors.Is(err, domain.ErrRateLimited) {
			t.Fatalf("%s past the limit = %v", p, err)
		}
	}
	c.clock.Advance(time.Hour + time.Minute)
	if _, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "blocking"}); err != nil {
		t.Fatalf("an hour later = %v", err)
	}
}
