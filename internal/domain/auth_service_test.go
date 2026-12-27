package domain_test

import (
	"bytes"
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/locales"
)

type authEnv struct {
	*env
	auth *domain.AuthService
	msgr *fakeMessenger
}

func newAuthEnv(t *testing.T) *authEnv {
	e := newEnv(t)
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	if err != nil {
		t.Fatal(err)
	}
	m := &fakeMessenger{}
	a := &domain.AuthService{
		R: e.r, Now: e.clock.Now, Limits: ratelimit.New(e.clock.Now), Secret: []byte("0123456789abcdef0123456789abcdef"),
		Region: "UA", Messenger: m, I18n: tr, CodeTTL: 5 * time.Minute, MaxAttempts: 5,
		IdleTTL: 12 * time.Hour, MaxTTL: 168 * time.Hour,
		Deliver: func(f func()) { f() }, // synchronous, so tests see the message at once
	}
	return &authEnv{env: e, auth: a, msgr: m}
}

var sixDigits = regexp.MustCompile(`\b\d{6}\b`)

// requestCode asks for a code and returns the one the messenger received.
func (a *authEnv) requestCode(phone string) string {
	a.t.Helper()
	before := len(a.msgr.messages())
	if err := a.auth.RequestCode(ctx, phone, public); err != nil {
		a.t.Fatal(err)
	}
	msgs := a.msgr.messages()
	if len(msgs) != before+1 {
		a.t.Fatalf("messages %d → %d", before, len(msgs))
	}
	code := sixDigits.FindString(msgs[len(msgs)-1].Text)
	if code == "" {
		a.t.Fatalf("no code in %q", msgs[len(msgs)-1].Text)
	}
	return code
}

func activate(a *authEnv, external, phone string) (domain.ActivationResult, domain.User, error) {
	res, err := a.auth.ActivateChannel(ctx, "telegram", external, "chat-"+external, "user"+external, "", phone)
	return res.Result, res.User, err
}

func TestActivateAwaitingUser(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	var events []map[string]any
	a.auth.Events = func(_ context.Context, topic string, p map[string]any) {
		if topic == domain.UserActivatedTopic {
			events = append(events, p)
		}
	}
	// Approved with a premise: once active in the bot they are a resident, and the modules hear so.
	u := a.mkResident("+380500000001", a.apt(a.house, 3), func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	res, got, err := activate(a, "111", "+380500000001")
	if err != nil || res != domain.Activated || got.ID != u.ID {
		t.Fatalf("activate = %s %+v %v", res, got, err)
	}
	if len(events) != 1 || events[0]["user"] != u.ID || events[0]["resident"] != true || len(events[0]) != 2 {
		t.Errorf("events = %v", events)
	}
	stored := a.get(u.ID)
	if stored.Status != domain.StatusActive || stored.ActivatedAt == nil {
		t.Errorf("user = %+v", stored)
	}
	ch, err := a.r.Channels.GetByExternal(ctx, "telegram", "111")
	if err != nil || ch.ChatID != "chat-111" || ch.Username != "user111" {
		t.Errorf("channel = %+v, %v", ch, err)
	}
	if a.auditCount(domain.ActChannelLinked) != 1 {
		t.Error("no channel.linked audit")
	}
}

func TestActivateStatuses(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	set := func(s domain.UserStatus) func(*domain.User) { return func(u *domain.User) { u.Status = s } }
	a.mkUser("+380500000001", set(domain.StatusPendingApproval))
	a.mkUser("+380500000002", set(domain.StatusRejected))
	a.mkUser("+380500000003", set(domain.StatusDisabled))
	act := a.mkUser("+380500000004")
	a.link(act, "444")
	cases := []struct {
		external, phone string
		want            domain.ActivationResult
	}{
		{"1", "+380500000001", domain.PendingLinked},
		{"2", "+380500000002", domain.ApplyLink},
		{"3", "+380500000003", domain.NotRegistered},
		{"5", "+380500000005", domain.ApplyLink},
		{"other", "+380500000004", domain.NotRegistered},
		{"444", "+380500000004", domain.AlreadyConnected},
	}
	for _, c := range cases {
		if res, _, err := activate(a, c.external, c.phone); err != nil || res != c.want {
			t.Errorf("%s/%s = %s, %v; want %s", c.external, c.phone, res, err, c.want)
		}
	}
}

func TestActivatePhoneWithoutPlus(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	a.mkUser("+380500000001", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	if res, _, err := activate(a, "111", "380500000001"); err != nil || res != domain.Activated {
		t.Errorf("activate = %s, %v", res, err)
	}
}

func TestActivateTelegramAccountAlreadyUsed(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	other := a.mkUser("+380500000002")
	a.link(other, "111")
	a.mkUser("+380500000001", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	if res, _, err := activate(a, "111", "+380500000001"); err != nil || res != domain.NotRegistered {
		t.Errorf("activate with someone else's Telegram account = %s, %v", res, err)
	}
}

func TestActivateRateLimited(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	for range 5 {
		_, _, _ = activate(a, "111", "+380500000001")
	}
	if _, _, err := activate(a, "111", "+380500000001"); !errors.Is(err, domain.ErrRateLimited) {
		t.Errorf("6th err = %v", err)
	}
}

func TestBootstrapOnlyWithoutAdmins(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	a.auth.BootstrapPhone = "+380500000001"
	a.auth.DefaultLocale = func(ctxT) string { return "uk" }
	res, u, err := activate(a, "111", "380500000001")
	if err != nil || res != domain.BootstrapAdmin || !u.IsAdministrator() || !u.Can(domain.PermPeopleErase) || u.Resident() ||
		u.Status != domain.StatusActive || u.Source != domain.SourceBootstrap {
		t.Fatalf("bootstrap = %s %+v %v", res, u, err)
	}
	if a.auditCount(domain.ActBootstrapAdmin) != 1 {
		t.Error("no bootstrap audit")
	}
	if l, users := a.roleLabel(a.role(domain.RoleKeyAdmin)); len(users) != 1 || users[0] != u.ID || l.Name != "Адміністратор" {
		t.Errorf("the Administrator label %q is on %v", l.Name, users)
	}
	// Once an admin exists the bootstrap phone gets the normal rules.
	a.auth.BootstrapPhone = "+380500000002"
	if res, _, _ := activate(a, "222", "+380500000002"); res != domain.ApplyLink {
		t.Errorf("second bootstrap = %s", res)
	}
}

func TestBootstrapReusesExistingRow(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	a.auth.BootstrapPhone = "+380500000001"
	u := a.mkUser("+380500000001", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	res, got, err := activate(a, "111", "+380500000001")
	if err != nil || res != domain.BootstrapAdmin || got.ID != u.ID || !got.IsAdministrator() {
		t.Errorf("bootstrap over a pending row = %s %+v %v", res, got, err)
	}
}

func TestRequestCodeSendsOnlyToActive(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	act := a.mkUser("+380500000001")
	a.link(act, "111")
	a.mkUser("+380500000002", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	dis := a.mkUser("+380500000003", func(u *domain.User) { u.Status = domain.StatusDisabled })
	a.link(dis, "333")
	a.mkUser("+380500000004") // active, but no channel
	for _, p := range []string{"+380500000001", "+380500000002", "+380500000003", "+380500000004", "+380500000005"} {
		if err := a.auth.RequestCode(ctx, p, domain.Actor{IP: p}); err != nil {
			t.Errorf("%s: %v", p, err)
		}
	}
	msgs := a.msgr.messages()
	if len(msgs) != 1 || msgs[0].ChatID != "111" {
		t.Errorf("messages = %+v", msgs)
	}
	err := a.auth.RequestCode(ctx, "12", public)
	wantFields(t, err, map[string]string{"phone": "invalid"})
}

func TestCodeMessageLocalized(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	u := a.mkUser("+380500000001", func(u *domain.User) { u.Locale = "en" })
	a.link(u, "111")
	code := a.requestCode("+380500000001")
	text := a.msgr.messages()[0].Text
	if !strings.Contains(text, code) || !strings.Contains(text, "12:00") || strings.ContainsAny(text, "абвгґдежзиіїйклмнопрстуфхцчшщьюя") {
		t.Errorf("English code message = %q", text)
	}
}

func activeWithChannel(a *authEnv, phone, external string) domain.User {
	u := a.mkUser(phone, admin)
	a.link(u, external)
	return u
}

func TestVerifyCodeWrongThenRight(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	u := activeWithChannel(a, "+380500000001", "111")
	code := a.requestCode("+380500000001")
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	if _, _, err := a.auth.VerifyCode(ctx, "+380500000001", wrong, "ua", public); !errors.Is(err, domain.ErrInvalidCode) {
		t.Errorf("wrong code err = %v", err)
	}
	got, token, err := a.auth.VerifyCode(ctx, "050 000 00 01", code, "ua", public)
	if err != nil || got.ID != u.ID || len(token) < 40 {
		t.Fatalf("verify = %+v %q %v", got, token, err)
	}
	au, s, err := a.auth.Authenticate(ctx, token)
	if err != nil || au.ID != u.ID || s.UserAgent != "ua" {
		t.Errorf("Authenticate = %+v %+v %v", au, s, err)
	}
	if a.auditCount(domain.ActAuthLogin) != 1 || a.auditCount(domain.ActAuthLoginFailed) != 1 {
		t.Error("login audit missing")
	}
}

func TestVerifyCodeExpires(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	code := a.requestCode("+380500000001")
	a.clock.Advance(5*time.Minute + time.Second)
	if _, _, err := a.auth.VerifyCode(ctx, "+380500000001", code, "", public); !errors.Is(err, domain.ErrInvalidCode) {
		t.Errorf("expired err = %v", err)
	}
}

func TestVerifyCodeAttemptsExhausted(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	code := a.requestCode("+380500000001")
	wrong := "000000"
	if code == wrong {
		wrong = "111111"
	}
	for range 5 {
		_, _, _ = a.auth.VerifyCode(ctx, "+380500000001", wrong, "", public)
	}
	if _, _, err := a.auth.VerifyCode(ctx, "+380500000001", code, "", public); !errors.Is(err, domain.ErrInvalidCode) {
		t.Errorf("right code after 5 wrong = %v", err)
	}
}

func TestVerifyCodeIsSingleUse(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	code := a.requestCode("+380500000001")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() { _, _, _ = a.auth.VerifyCode(ctx, "+380500000001", code, "", domain.Actor{IP: "x"}) })
	}
	wg.Wait()
	var n int
	_ = a.db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&n)
	if n != 1 {
		t.Errorf("sessions = %d, want 1", n)
	}
}

func TestNewCodeInvalidatesOld(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	a.auth.Rand = bytes.NewReader(append(bytes.Repeat([]byte{1}, 8), bytes.Repeat([]byte{2}, 8)...))
	first := a.requestCode("+380500000001")
	a.auth.Rand = nil
	second := a.requestCode("+380500000001")
	if first == second {
		t.Skip("codes collided")
	}
	if _, _, err := a.auth.VerifyCode(ctx, "+380500000001", first, "", public); !errors.Is(err, domain.ErrInvalidCode) {
		t.Errorf("old code err = %v", err)
	}
}

func TestAuthenticateIdleAndMax(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	_, token, err := a.auth.VerifyCode(ctx, "+380500000001", a.requestCode("+380500000001"), "", public)
	if err != nil {
		t.Fatal(err)
	}
	for range 13 { // 13 × 11h = 143h of activity, under the 168h maximum
		a.clock.Advance(11 * time.Hour)
		if _, _, err := a.auth.Authenticate(ctx, token); err != nil {
			t.Fatalf("active session refused: %v", err)
		}
	}
	a.clock.Advance(11 * time.Hour) // 154h
	_, _, _ = a.auth.Authenticate(ctx, token)
	a.clock.Advance(11 * time.Hour) // 165h
	_, _, _ = a.auth.Authenticate(ctx, token)
	a.clock.Advance(4 * time.Hour) // 169h: past the maximum
	if _, _, err := a.auth.Authenticate(ctx, token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("past max err = %v", err)
	}
	_, token2, _ := a.auth.VerifyCode(ctx, "+380500000001", a.requestCode("+380500000001"), "", domain.Actor{IP: "y"})
	a.clock.Advance(12*time.Hour + time.Second)
	if _, _, err := a.auth.Authenticate(ctx, token2); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("idle err = %v", err)
	}
}

func TestAuthenticateDisabledUser(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	u := activeWithChannel(a, "+380500000001", "111")
	_, token, _ := a.auth.VerifyCode(ctx, "+380500000001", a.requestCode("+380500000001"), "", public)
	u.Status = domain.StatusDisabled
	_ = a.r.Users.Update(ctx, &u)
	if _, _, err := a.auth.Authenticate(ctx, token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("disabled err = %v", err)
	}
	if _, _, err := a.auth.Authenticate(ctx, "garbage"); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("garbage err = %v", err)
	}
}

func TestLogoutDeletesSession(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	_, token, _ := a.auth.VerifyCode(ctx, "+380500000001", a.requestCode("+380500000001"), "", public)
	if err := a.auth.Logout(ctx, token, public); err != nil {
		t.Fatal(err)
	}
	if _, _, err := a.auth.Authenticate(ctx, token); !errors.Is(err, domain.ErrUnauthorized) {
		t.Errorf("after logout err = %v", err)
	}
}

func TestRequestCodeRateLimited(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	for i := range 3 {
		if err := a.auth.RequestCode(ctx, "+380500000001", domain.Actor{IP: string(rune('a' + i))}); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.auth.RequestCode(ctx, "+380500000001", domain.Actor{IP: "z"}); !errors.Is(err, domain.ErrRateLimited) {
		t.Errorf("4th code for one phone err = %v", err)
	}
}

type failingMessenger struct{ fakeMessenger }

func (f *failingMessenger) Send(context.Context, domain.Destination, domain.OutMessage) (domain.SentMessage, error) {
	return domain.SentMessage{}, &domain.SendError{Kind: domain.SendChatGone, Err: errors.New("telegram: Forbidden: bot was blocked by the user")}
}

type blockingMessenger struct {
	fakeMessenger
	release chan struct{}
}

func (b *blockingMessenger) Send(ctx context.Context, to domain.Destination, m domain.OutMessage) (domain.SentMessage, error) {
	<-b.release
	return b.fakeMessenger.Send(ctx, to, m)
}

func TestRequestCodeHidesDeliveryFailure(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	a.auth.Messenger = &failingMessenger{}
	if err := a.auth.RequestCode(ctx, "+380500000001", public); err != nil {
		t.Errorf("RequestCode with a failing messenger = %v, want nil like for an unknown phone", err)
	}
}

func TestRequestCodeDoesNotWaitForDelivery(t *testing.T) {
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	m := &blockingMessenger{release: make(chan struct{})}
	a.auth.Messenger = m
	a.auth.Deliver = nil // the real, asynchronous delivery
	done := make(chan error, 1)
	go func() { done <- a.auth.RequestCode(ctx, "+380500000001", public) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("RequestCode waited for the messenger")
	}
	close(m.release)
	deadline := time.Now().Add(2 * time.Second)
	for len(m.messages()) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if len(m.messages()) != 1 {
		t.Error("code was never delivered")
	}
}

func TestVerifyCapPerPhone(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	activeWithChannel(a, "+380500000001", "111")
	// Many IPs and many fresh codes: the per-phone daily cap still stops guessing.
	for i := range 30 {
		_, _, _ = a.auth.VerifyCode(ctx, "+380500000001", "000000", "", domain.Actor{IP: "ip" + strconv.Itoa(i)})
		if i%5 == 4 {
			a.clock.Advance(16 * time.Minute)
			a.requestCode("+380500000001")
		}
	}
	code := a.requestCode("+380500000001")
	if _, _, err := a.auth.VerifyCode(ctx, "+380500000001", code, "", domain.Actor{IP: "fresh"}); !errors.Is(err, domain.ErrRateLimited) {
		t.Errorf("31st verify for one phone in a day = %v, want ErrRateLimited", err)
	}
	a.clock.Advance(24 * time.Hour)
	code = a.requestCode("+380500000001")
	if _, _, err := a.auth.VerifyCode(ctx, "+380500000001", code, "", domain.Actor{IP: "fresh2"}); err != nil {
		t.Errorf("next day = %v", err)
	}
}

func TestActivateLinksManuallyActivatedUser(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	at := a.clock.Now().Add(-time.Hour)
	u := a.mkUser("+447911000001", func(u *domain.User) { u.ActivatedAt = &at }) // active, no messenger
	res, got, err := activate(a, "111", "+447911000001")
	if err != nil || res != domain.Activated || got.ID != u.ID {
		t.Fatalf("activate = %s %+v %v", res, got, err)
	}
	if ch, err := a.r.Channels.GetByExternal(ctx, "telegram", "111"); err != nil || ch.UserID != u.ID {
		t.Fatalf("channel = %+v %v", ch, err)
	}
	if s := a.get(u.ID); s.Status != domain.StatusActive || s.ActivatedAt == nil || !s.ActivatedAt.Equal(at) {
		t.Errorf("user = %+v", s)
	}
	// Another Telegram account with the same phone does not take it over.
	if res, _, err := activate(a, "222", "+447911000001"); err != nil || res != domain.NotRegistered {
		t.Errorf("second account = %s %v", res, err)
	}
}

// TestActivateWithoutUsername: a Telegram account with no @username activates like any other (K7, 2026-12-15).
func TestActivateWithoutUsername(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	u := a.mkUser("+380500000001", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	got, err := a.auth.ActivateChannel(ctx, "telegram", "111", "111", "", "", "380500000001")
	if err != nil || got.Result != domain.Activated || got.User.ID != u.ID {
		t.Fatalf("activate = %+v, %v", got, err)
	}
	if ch, err := a.r.Channels.GetByExternal(ctx, "telegram", "111"); err != nil || ch.UserID != u.ID || ch.Username != "" {
		t.Errorf("channel = %+v, %v", ch, err)
	}
}

// TestActivateNeutralReasons: the person hears the same neutral text, the log says why.
func TestActivateNeutralReasons(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	other := a.mkUser("+380500000002")
	a.link(other, "111")
	a.mkUser("+380500000001", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
	held := a.mkUser("+380500000003")
	a.link(held, "333")
	cases := []struct{ external, phone, want string }{
		{"111", "+380500000001", "account_other_phone"},
		{"444", "+380500000003", "phone_other_account"},
		{"555", "12", "invalid_phone"},
	}
	for _, c := range cases {
		got, err := a.auth.ActivateChannel(ctx, "telegram", c.external, c.external, "", "", c.phone)
		if err != nil || got.Result != domain.NotRegistered || got.Reason != c.want {
			t.Errorf("%s/%s = %+v, %v; want reason %s", c.external, c.phone, got, err, c.want)
		}
	}
}
