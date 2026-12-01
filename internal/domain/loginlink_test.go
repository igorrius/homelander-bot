package domain_test

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// linkToken returns the raw token of a login link URL.
func linkToken(t *testing.T, link string) string {
	t.Helper()
	u, err := url.Parse(link)
	if err != nil || u.Path != "/login/link" || u.Query().Get("t") == "" {
		t.Fatalf("link = %q", link)
	}
	return u.Query().Get("t")
}

func newLinkEnv(t *testing.T) *authEnv {
	a := newAuthEnv(t)
	a.auth.PublicURL = "https://example.com/"
	return a
}

func TestLoginLinkSingleUse(t *testing.T) {
	t.Parallel()
	a := newLinkEnv(t)
	u := a.mkUser("+380500000001")
	link, err := a.auth.CreateLoginLink(ctx, u.ID, "/my/feed/3")
	if err != nil || !strings.HasPrefix(link, "https://example.com/login/link?t=") {
		t.Fatalf("CreateLoginLink = %q, %v", link, err)
	}
	tok := linkToken(t, link)
	got, session, next, err := a.auth.UseLoginLink(ctx, tok, "test-agent", public, false)
	if err != nil || got.ID != u.ID || session == "" || next != "/my/feed/3" {
		t.Fatalf("UseLoginLink = %+v %q %q %v", got, session, next, err)
	}
	if a.sessions(u) != 1 {
		t.Errorf("sessions = %d", a.sessions(u))
	}
	if _, _, err := a.auth.Authenticate(ctx, session); err != nil {
		t.Errorf("session does not authenticate: %v", err)
	}
	var details string
	_ = a.db.QueryRow(`SELECT details FROM audit_log WHERE action = 'auth.login'`).Scan(&details)
	if !strings.Contains(details, `"via":"bot_link"`) {
		t.Errorf("audit details = %q", details)
	}
	if _, _, _, err := a.auth.UseLoginLink(ctx, tok, "", public, false); !errors.Is(err, domain.ErrTokenInvalid) {
		t.Errorf("second use err = %v", err)
	}
	if _, _, _, err := a.auth.UseLoginLink(ctx, "nonsense", "", public, false); !errors.Is(err, domain.ErrTokenInvalid) {
		t.Errorf("unknown token err = %v", err)
	}
	if _, _, _, err := a.auth.UseLoginLink(ctx, "", "", public, false); !errors.Is(err, domain.ErrTokenInvalid) {
		t.Errorf("empty token err = %v", err)
	}
}

// A link opened in a browser signed in as someone else is left unspent until
// the person confirms the switch: a forwarded link must not quietly move the
// victim into the sender's account.
func TestLoginLinkOtherSignedInUser(t *testing.T) {
	t.Parallel()
	a := newLinkEnv(t)
	owner := a.mkUser("+380500000001")
	other := a.mkUser("+380500000002")
	tok := linkToken(t, must(a.auth.CreateLoginLink(ctx, owner.ID, "/my")))
	if _, _, _, err := a.auth.UseLoginLink(ctx, tok, "", actor(other), false); !errors.Is(err, domain.ErrLinkOtherUser) {
		t.Fatalf("other user without switch: err = %v", err)
	}
	if a.sessions(owner) != 0 || a.auditCount("auth.login") != 0 {
		t.Error("a session was opened without the switch")
	}
	got, _, _, err := a.auth.UseLoginLink(ctx, tok, "", actor(other), true)
	if err != nil || got.ID != owner.ID {
		t.Fatalf("switch = %+v, %v (link must still be unspent)", got, err)
	}
	// The link's own user, signed in already, goes straight through.
	tok = linkToken(t, must(a.auth.CreateLoginLink(ctx, owner.ID, "/my")))
	if _, _, _, err := a.auth.UseLoginLink(ctx, tok, "", actor(owner), false); err != nil {
		t.Errorf("same user: %v", err)
	}
}

func must(s string, err error) string {
	if err != nil {
		panic(err)
	}
	return s
}

func TestLoginLinkExpires(t *testing.T) {
	t.Parallel()
	a := newLinkEnv(t)
	u := a.mkUser("+380500000001")
	early, _ := a.auth.CreateLoginLink(ctx, u.ID, "/my")
	late, _ := a.auth.CreateLoginLink(ctx, u.ID, "/my")
	a.clock.Advance(domain.LoginLinkTTL - time.Second)
	if _, _, _, err := a.auth.UseLoginLink(ctx, linkToken(t, early), "", public, false); err != nil {
		t.Fatalf("link a second before expiry: %v", err)
	}
	a.clock.Advance(time.Second)
	if _, _, _, err := a.auth.UseLoginLink(ctx, linkToken(t, late), "", public, false); !errors.Is(err, domain.ErrTokenInvalid) {
		t.Errorf("expired link err = %v", err)
	}
	if n, err := a.auth.CleanLoginLinks(ctx); err != nil || n != 0 {
		t.Errorf("clean at expiry = %d, %v", n, err)
	}
	a.clock.Advance(time.Second)
	if n, err := a.auth.CleanLoginLinks(ctx); err != nil || n != 2 {
		t.Errorf("clean after expiry = %d, %v", n, err)
	}
}

func TestLoginLinkNextValidation(t *testing.T) {
	t.Parallel()
	a := newLinkEnv(t)
	u := a.mkUser("+380500000001")
	for _, next := range []string{"/my", "/my/", "/my/feed/3", "/my/feed/42?x=1", "/my?tab=1", "/my#top", "/my/a.b", "/my/feed/..x"} {
		if _, err := a.auth.CreateLoginLink(ctx, u.ID, next); err != nil {
			t.Errorf("%q refused: %v", next, err)
		}
	}
	for _, next := range []string{"", "/", "/admin", "/myfoo", "/my//evil.example", "//evil.example/my", "/my\\x", "/my/a b",
		"https://evil.example/my", "my", "/my/\nx",
		// Dot segments and percent-encoding could climb out of /my once resolved or decoded.
		"/my/..", "/my/../admin", "/my/./x", "/my/feed/../../admin", "/my/.", "/my/%2e%2e/admin", "/my/feed/%2F",
		"/my?x=%2F", "/my/feed\\..\\admin"} {
		_, err := a.auth.CreateLoginLink(ctx, u.ID, next)
		var ve *domain.ValidationError
		if !errors.As(err, &ve) || ve.Fields["next"] != "invalid" {
			t.Errorf("%q: err = %v", next, err)
		}
	}
}

func TestLoginLinkUserDisabledAfterMint(t *testing.T) {
	t.Parallel()
	a := newLinkEnv(t)
	u := a.mkUser("+380500000001")
	link, _ := a.auth.CreateLoginLink(ctx, u.ID, "/my")
	u.Status = domain.StatusDisabled
	if err := a.r.Users.Update(ctx, &u); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := a.auth.UseLoginLink(ctx, linkToken(t, link), "", public, false); !errors.Is(err, domain.ErrTokenInvalid) {
		t.Errorf("disabled user err = %v", err)
	}
	if a.sessions(u) != 0 {
		t.Error("session opened for a disabled user")
	}
	if _, err := a.auth.CreateLoginLink(ctx, u.ID, "/my"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("link minted for a disabled user: %v", err)
	}
}

func TestLoginLinkRateLimitedPerUser(t *testing.T) {
	t.Parallel()
	a := newLinkEnv(t)
	u := a.mkUser("+380500000001")
	other := a.mkUser("+380500000002")
	for i := range 10 {
		if _, err := a.auth.CreateLoginLink(ctx, u.ID, "/my"); err != nil {
			t.Fatalf("link %d: %v", i, err)
		}
	}
	if _, err := a.auth.CreateLoginLink(ctx, u.ID, "/my"); !errors.Is(err, domain.ErrRateLimited) {
		t.Errorf("11th link err = %v", err)
	}
	if _, err := a.auth.CreateLoginLink(ctx, other.ID, "/my"); err != nil {
		t.Errorf("another user limited: %v", err)
	}
}

func TestCabinetLink(t *testing.T) {
	t.Parallel()
	a := newLinkEnv(t)
	u := a.mkUser("+380500000001")
	a.link(u, "111")
	pending := a.mkUser("+380500000002", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
	a.link(pending, "222")
	got, link, err := a.auth.CabinetLink(ctx, "telegram", "111")
	if err != nil || got.ID != u.ID {
		t.Fatalf("CabinetLink = %+v %q %v", got, link, err)
	}
	if _, _, next, err := a.auth.UseLoginLink(ctx, linkToken(t, link), "", public, false); err != nil || next != "/my" {
		t.Errorf("UseLoginLink next %q err %v", next, err)
	}
	for _, ext := range []string{"222", "333"} {
		if _, _, err := a.auth.CabinetLink(ctx, "telegram", ext); !errors.Is(err, domain.ErrNotFound) {
			t.Errorf("%s: err = %v", ext, err)
		}
	}
}

// The login code comes with a one-time login link: in Telegram's in-app
// browser the chat with the code is hidden, so one tap must be enough.
func TestCodeMessageCarriesLoginLink(t *testing.T) {
	t.Parallel()
	a := newLinkEnv(t)
	u := activeWithChannel(a, "+380500000001", "111")
	code := a.requestCode("+380500000001")
	sent := a.msgr.delivered()
	if len(sent) != 1 || sent[0].To.ChatID != "111" || len(sent[0].Msg.Buttons) != 1 {
		t.Fatalf("sent = %+v", sent)
	}
	msg := sent[0].Msg
	if !strings.Contains(msg.Text, code) || !strings.Contains(msg.Text, "кнопку") || msg.Buttons[0].Text != "🔑 Увійти без коду" {
		t.Errorf("message = %+v", msg)
	}
	got, _, next, err := a.auth.UseLoginLink(ctx, linkToken(t, msg.Buttons[0].URL), "", public, false)
	if err != nil || got.ID != u.ID || next != "/my" {
		t.Errorf("UseLoginLink = %+v %q %v", got, next, err)
	}
	// The code still works for another device.
	if _, _, err := a.auth.VerifyCode(ctx, "+380500000001", code, "", public); err != nil {
		t.Errorf("code after the link: %v", err)
	}
}

func TestCodeMessageWithoutLinkWhenLinksRunOut(t *testing.T) {
	t.Parallel()
	a := newLinkEnv(t)
	u := activeWithChannel(a, "+380500000001", "111")
	for range 10 {
		if _, err := a.auth.CreateLoginLink(ctx, u.ID, "/my"); err != nil {
			t.Fatal(err)
		}
	}
	code := a.requestCode("+380500000001")
	msg := a.msgr.delivered()[0].Msg
	if len(msg.Buttons) != 0 || !strings.Contains(msg.Text, code) || strings.Contains(msg.Text, "кнопку") {
		t.Errorf("message = %+v", msg)
	}
}

// Without https (a local run) Telegram refuses link buttons: the link goes into the text.
func TestCodeMessageLinkInTextWithoutHTTPS(t *testing.T) {
	t.Parallel()
	a := newAuthEnv(t)
	a.auth.PublicURL = "http://localhost:8080"
	activeWithChannel(a, "+380500000001", "111")
	a.requestCode("+380500000001")
	msg := a.msgr.delivered()[0].Msg
	if len(msg.Buttons) != 0 || !strings.Contains(msg.Text, "http://localhost:8080/login/link?t=") {
		t.Errorf("message = %+v", msg)
	}
}
