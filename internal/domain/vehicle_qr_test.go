package domain_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

const outsiderPhone = "+380671112233"

type qrEnv struct {
	*callEnv
	auth *domain.AuthService
	car  domain.Vehicle // a's car, with a code
}

// newQREnv: calls by QR codes are on and a's car has a code; b registered the same plate and has none.
func newQREnv(t *testing.T) *qrEnv {
	t.Helper()
	q := &qrEnv{callEnv: newCallEnv(t)}
	q.svc.PublicURL, q.svc.Secret = "https://example.org/", []byte("0123456789abcdef0123456789abcdef")
	q.auth = &domain.AuthService{R: q.r, Now: q.clock.Now, Limits: ratelimit.New(q.clock.Now), Secret: q.svc.Secret, Region: "UA",
		Messenger: q.msgr, I18n: q.svc.I18n, CodeTTL: 5 * time.Minute, MaxAttempts: 5, Vehicles: q.svc, Deliver: func(f func()) { f() }}
	q.set(func(s *domain.VehicleSettings) { s.QRCalls = true })
	mine, err := q.svc.Mine(ctx, q.a.ID)
	q.must(err)
	q.car, err = q.svc.CreateQR(ctx, q.a.ID, mine[0].ID, false, actor(q.a))
	q.must(err)
	return q
}

func (q *qrEnv) set(change func(*domain.VehicleSettings)) {
	q.t.Helper()
	s, err := q.svc.Settings(ctx)
	q.must(err)
	change(&s)
	_, err = q.svc.SaveSettings(ctx, s, actor(q.boss))
	q.must(err)
}

func (q *qrEnv) last() domain.OutMessage {
	q.t.Helper()
	q.msgr.mu.Lock()
	defer q.msgr.mu.Unlock()
	if len(q.msgr.sends) == 0 {
		q.t.Fatal("the bot said nothing")
	}
	return q.msgr.sends[len(q.msgr.sends)-1].Msg
}

func (q *qrEnv) scan(ext string) domain.OutMessage {
	q.t.Helper()
	done, err := q.svc.OnStart(ctx, "telegram", ext, "chat"+ext, domain.VehicleQRStartPrefix+q.car.QRCode)
	if err != nil || !done {
		q.t.Fatalf("scan = %v, %v", done, err)
	}
	return q.last()
}

func (q *qrEnv) share(ext, phone string) domain.Activation {
	q.t.Helper()
	act, err := q.auth.ActivateChannel(ctx, "telegram", ext, "chat"+ext, "", "Taras <b>", phone)
	q.must(err)
	return act
}

func (q *qrEnv) press(ext, data string) string {
	q.t.Helper()
	r, err := q.svc.OnButton(ctx, "telegram", ext, "1", data)
	q.must(err)
	return r.Text
}

func (q *qrEnv) calls() []domain.VehicleCall {
	q.t.Helper()
	cs, _, err := q.r.VehicleCalls.List(ctx, domain.CallQuery{Limit: 50})
	q.must(err)
	return cs
}

func TestVehicleQRCode(t *testing.T) {
	q := newQREnv(t)
	code := q.car.QRCode
	if len(code) < 12 || strings.Contains(strings.ToUpper(code), "AA1234BB") || q.svc.QRLink(q.car) != "https://example.org/c/"+code {
		t.Fatalf("code = %q, link = %q", code, q.svc.QRLink(q.car))
	}
	same, err := q.svc.CreateQR(ctx, q.a.ID, q.car.ID, false, actor(q.a))
	if err != nil || same.QRCode != code {
		t.Fatalf("asked again = %q, %v", same.QRCode, err)
	}
	if _, err := q.svc.CreateQR(ctx, q.b.ID, q.car.ID, true, actor(q.b)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("another's car = %v", err)
	}
	link, err := q.svc.QRBotLink(ctx, "https://t.me/bot", code)
	if err != nil || link != "https://t.me/bot?start=car_"+code {
		t.Fatalf("bot link = %q, %v", link, err)
	}
	next, err := q.svc.CreateQR(ctx, q.a.ID, q.car.ID, true, actor(q.a))
	if err != nil || next.QRCode == code {
		t.Fatalf("replaced = %q, %v", next.QRCode, err)
	}
	if _, err := q.svc.QRBotLink(ctx, "https://t.me/bot", code); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("the old code = %v", err)
	}
	q.set(func(s *domain.VehicleSettings) { s.QRCalls = false })
	if _, err := q.svc.QRBotLink(ctx, "https://t.me/bot", next.QRCode); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("switched off = %v", err)
	}
	if _, err := q.svc.CreateQR(ctx, q.a.ID, q.car.ID, true, actor(q.a)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("new code while off = %v", err)
	}
	q.must(q.svc.RemoveQR(ctx, q.a.ID, q.car.ID, actor(q.a)))
	q.set(func(s *domain.VehicleSettings) { s.QRCalls = true })
	if _, err := q.svc.QRBotLink(ctx, "https://t.me/bot", next.QRCode); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("removed = %v", err)
	}
}

func TestVehicleQROutsiderCall(t *testing.T) {
	q := newQREnv(t)
	if m := q.scan("900"); m.AskPhone == "" || len(m.Keyboard) != 0 {
		t.Fatalf("first message = %+v", m)
	}
	// No phone, no call.
	q.press("900", "veh:q:blocking")
	if len(q.calls()) != 0 {
		t.Fatal("called without a phone")
	}
	act := q.share("900", outsiderPhone)
	if act.Result != domain.OutsiderKnown || act.Then == nil || len(act.Then.Keyboard) != len(domain.CallReasons)+1 {
		t.Fatalf("share = %+v", act)
	}
	if _, err := q.r.Users.GetByPhone(ctx, outsiderPhone); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("an outsider became a user: %v", err)
	}
	q.press("900", "veh:q:other")
	if taken, err := q.svc.OnText(ctx, "telegram", "900", "Window is open"); err != nil || !taken {
		t.Fatalf("text = %v, %v", taken, err)
	}
	cs := q.calls()
	if len(cs) != 1 || !cs[0].Outsider || cs[0].CallerID != nil || cs[0].Note != "Window is open" ||
		len(cs[0].Targets) != 1 || cs[0].Targets[0].UserID != q.a.ID {
		t.Fatalf("calls = %+v", cs)
	}
	id := cs[0].ID
	msgs := q.sent(callOrigin("vcall", id))
	if len(msgs) != 1 || !strings.Contains(msgs[0].Msg.Text, outsiderPhone) || !strings.Contains(msgs[0].Msg.Text, "Taras &lt;b&gt;") {
		t.Fatalf("owner got %+v", msgs)
	}

	// Nobody answers: neither the admins nor the chats hear of it, the caller does.
	q.clock.Advance(20 * time.Minute)
	if _, err := q.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	if n := len(q.sent(callOrigin("vcalle", id))); n != 0 {
		t.Fatalf("escalated: %d", n)
	}

	// The owner sends the number: the number alone.
	_, err := q.svc.Answer(ctx, q.a.ID, id, domain.AnswerPhone, actor(q.a))
	q.must(err)
	back := q.sent(callOrigin("vcallr", id))
	if len(back) != 1 || !strings.Contains(back[0].Msg.Text, q.a.Phone) || strings.Contains(back[0].Msg.Text, "Olena") {
		t.Fatalf("caller got %+v", back)
	}
}

func TestVehicleQROutsiderHearsNoAnswer(t *testing.T) {
	q := newQREnv(t)
	q.scan("900")
	q.share("900", outsiderPhone)
	q.press("900", "veh:q:lights")
	id := q.calls()[0].ID
	q.clock.Advance(61 * time.Minute)
	if _, err := q.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	if back := q.sent(callOrigin("vcallr", id)); len(back) != 1 || !strings.Contains(back[0].Msg.Text, "did not answer") {
		t.Fatalf("caller got %+v", back)
	}
	// Known now: no phone is asked, the reasons come at once.
	if m := q.scan("900"); m.AskPhone != "" || len(m.Keyboard) == 0 {
		t.Fatalf("second scan = %+v", m)
	}
	// The data goes after its time, the mark in the log stays, even with the module off.
	q.mods.Defs = []domain.ModuleDef{q.svc.Def()}
	q.clock.Advance(domain.OutsiderKeep)
	if _, err := q.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	if c := q.calls()[0]; !c.Outsider || c.OutsiderID != nil {
		t.Fatalf("after erasure = %+v", c)
	}
	if _, err := q.r.VehicleOutsiders.ByAccount(ctx, "telegram", "900"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("still kept: %v", err)
	}
}

func TestVehicleQRSpamBlocksForGood(t *testing.T) {
	q := newQREnv(t)
	q.scan("900")
	q.share("900", outsiderPhone)
	q.press("900", "veh:q:alarm")
	id := q.calls()[0].ID
	_, err := q.svc.Answer(ctx, q.a.ID, id, domain.AnswerSpam, actor(q.a))
	q.must(err)
	if n := len(q.sent(callOrigin("vcalle", id))); n != 0 {
		t.Fatalf("admins told: %d", n)
	}
	q.clock.Advance(domain.OutsiderKeep + time.Hour)
	if _, err := q.svc.RunCalls(ctx); err != nil {
		t.Fatal(err)
	}
	// Erased, and from another account: the phone is still blocked for this car.
	q.scan("901")
	q.share("901", outsiderPhone)
	if got := q.press("901", "veh:q:alarm"); !strings.Contains(got, "can't call this car") {
		t.Fatalf("blocked caller read %q", got)
	}
	if n := len(q.calls()); n != 1 {
		t.Fatalf("calls = %d", n)
	}
}

func TestVehicleQRLimits(t *testing.T) {
	q := newQREnv(t)
	q.set(func(s *domain.VehicleSettings) { s.QRCallerPerDay, s.QRCarPerDay, s.SamePlateMinutes = 2, 3, 0 })
	call := func(ext, phone string) {
		q.clock.Advance(time.Minute)
		q.scan(ext)
		q.share(ext, phone)
		q.press(ext, "veh:q:blocking")
	}
	for range 3 {
		call("900", outsiderPhone)
	}
	if n := len(q.calls()); n != 2 {
		t.Fatalf("one person made %d calls", n)
	}
	call("901", "+380671112244")
	call("902", "+380671112255")
	if n := len(q.calls()); n != 3 {
		t.Fatalf("the car got %d calls", n)
	}
	if _, err := q.r.VehicleOutsiders.ByAccount(ctx, "telegram", "902"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("a refused caller was kept: %v", err)
	}
	q.clock.Advance(25 * time.Hour)
	call("902", "+380671112255")
	if n := len(q.calls()); n != 4 {
		t.Fatalf("next day: %d calls", n)
	}
}

func TestVehicleQRResidentScans(t *testing.T) {
	q := newQREnv(t)
	// Our own resident gets the ordinary dialog, without sharing anything.
	if m := q.scan("300"); m.AskPhone != "" || len(m.Keyboard) == 0 {
		t.Fatalf("resident = %+v", m)
	}
	q.press("300", "veh:r:blocking")
	cs := q.calls()
	if len(cs) != 1 || cs[0].Outsider || cs[0].CallerID == nil || *cs[0].CallerID != q.caller.ID || len(cs[0].Targets) != 2 {
		t.Fatalf("calls = %+v", cs)
	}
	if m := q.scan("100"); len(m.Keyboard) != 0 {
		t.Fatalf("own car = %+v", m)
	}
	// A dead code says so and asks for nothing.
	q.car.QRCode = "nosuchcode"
	if m := q.scan("900"); m.AskPhone != "" || !strings.Contains(m.Text, "doesn't work") {
		t.Fatalf("dead code = %+v", m)
	}
}
