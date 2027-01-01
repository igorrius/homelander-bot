package domain

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/big"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// ActivationResult is what happened when someone shared their phone in the bot.
type ActivationResult string

// Activation results.
const (
	Activated        ActivationResult = "activated"
	AlreadyConnected ActivationResult = "already_connected"
	PendingApproval  ActivationResult = "pending_approval"
	NotRegistered    ActivationResult = "not_registered"
	BootstrapAdmin   ActivationResult = "bootstrap_admin"
	ApplyLink        ActivationResult = "apply_link"     // unknown or rejected phone: a registration link was issued
	PendingLinked    ActivationResult = "pending_linked" // pending application: the account was linked to it
	// InvitationAccepted: an active account accepted an invitation and got its roles or premises (no consent step,
	// no user.activated). A new, awaiting or rejected account an invitation made active is Activated.
	InvitationAccepted ActivationResult = "invitation_accepted"
	// InvitationRefused: the account opened an invitation that can't be accepted; the neutral answer, never the
	// registration form.
	InvitationRefused ActivationResult = "invitation_refused"
	// GuestPassGranted: a new guest accepted a pass (no consent step, no user.activated: a guest is nobody's
	// resident); Then says what they got. GuestPassRefused: the pass they opened can't be accepted.
	GuestPassGranted ActivationResult = "guest_pass_accepted" //nolint:gosec // G101: a result, not a credential
	GuestPassRefused ActivationResult = "guest_pass_refused"  //nolint:gosec // G101: a result, not a credential
	// OutsiderKnown: someone from outside who opened a car's QR code proved their phone; Then asks what happened.
	// OutsiderRefused: the code can't be used any more, or not by them.
	OutsiderKnown   ActivationResult = "outsider_known"
	OutsiderRefused ActivationResult = "outsider_refused"
	// DoorPhoneTaken and DoorRefused are the same for someone who opened a door's code.
	// PetRefused: a pet's code can't be used any more, or not by them.
	PetRefused     ActivationResult = "pet_refused"
	DoorPhoneTaken ActivationResult = "door_phone_taken"
	DoorRefused    ActivationResult = "door_refused"
)

// InvitationAcceptor accepts the invitation a messenger account opened (InvitationService). ok false: the account
// has no live claim, and the ordinary activation goes on.
type InvitationAcceptor interface {
	AcceptClaim(ctx context.Context, typ, externalID, chatID, username, phone string) (a Activation, ok bool, err error)
}

// AuthService activates messenger channels, sends login codes and manages sessions.
type AuthService struct {
	R              Repos
	Now            Clock
	Limits         *ratelimit.Limiter
	Secret         []byte
	Region         string
	Messenger      Messenger
	I18n           Translator
	BootstrapPhone string
	CodeTTL        time.Duration
	MaxAttempts    int
	IdleTTL        time.Duration
	MaxTTL         time.Duration
	Rand           io.Reader // nil means crypto/rand.Reader
	// Deliver runs code delivery; nil runs it in a new goroutine so the
	// answer to the caller does not depend on whether a code was sent.
	Deliver func(func())
	Log     *slog.Logger
	// AutoApprove approves a pending application right after its phone was proved, inside that transaction, when the
	// resident list covers it (UserService.AutoApproveLinked); may be nil.
	AutoApprove func(ctx context.Context, u User) (User, bool, error)
	// OnActivated runs after an account an admin added was activated (to ask for consent); may be nil.
	OnActivated func(ctx context.Context, u User) error
	// Events hands core events (user.activated) to the modules; may be nil.
	Events func(ctx context.Context, topic string, payload map[string]any)
	// PublicURL and TokenTTL shape the registration links the bot hands out.
	PublicURL string
	TokenTTL  time.Duration
	// DefaultLocale returns the community's default language (names the Administrator role's label); may be nil.
	DefaultLocale func(ctx context.Context) string
	// Invitations accepts the invitation an account opened before it shared its phone; nil: none.
	Invitations InvitationAcceptor
	// Guests accepts the guest pass an account opened before it shared its phone; nil: none.
	Guests *GuestPassService
	// Vehicles takes the phone of someone from outside who opened a car's QR code; nil: none.
	Vehicles *VehicleService
	// Doors does the same for a door's code; nil: none.
	Doors *DoorService
	// Pets does the same for a pet's code; nil: none.
	Pets *PetService
}

func (s *AuthService) defaultLocale(ctx context.Context) string {
	if s.DefaultLocale != nil {
		return s.DefaultLocale(ctx)
	}
	return ""
}

const (
	activateLimit  = 5
	activateWindow = time.Hour
	codePhoneLimit = 3
	codeIPLimit    = 10
	verifyIPLimit  = 20
	// verifyPhoneLimit caps guesses at one phone's codes from any number of
	// IPs: 30 a day keeps a year of guessing near 1% against one account.
	verifyPhoneLimit  = 30
	verifyPhoneWindow = 24 * time.Hour
	codeWindow        = 15 * time.Minute
	tokenBytes        = 32
	touchEvery        = time.Minute
)

// HashSecret returns HMAC-SHA256(secret, value).
func HashSecret(secret []byte, value string) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write([]byte(value))
	return m.Sum(nil)
}

func (s *AuthService) rand() io.Reader {
	if s.Rand != nil {
		return s.Rand
	}
	return rand.Reader
}

func (s *AuthService) audit(ctx context.Context, a Actor, action, target string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: action, Target: target, Details: details, IP: a.IP})
}

// Activation is the outcome of someone sharing their own phone in the bot.
type Activation struct {
	Result          ActivationResult
	User            User
	RegistrationURL string // set only for ApplyLink
	// AutoApproved: a pending application the resident list covers was approved by this activation (Result is
	// Activated); the approval already told the modules and recorded the consent given with the application.
	AutoApproved bool
	// Then is a message to send after the answer (GuestPassGranted).
	Then *OutMessage
	// Reason says, for the logs only, why a NotRegistered answer was neutral (the person hears the same text
	// whatever it is): invalid_phone, account_other_phone (this account is linked to someone with another phone),
	// phone_other_account (the phone belongs to someone linked to another account), reapply_refused,
	// account_status_<status> or status_<status>.
	Reason string
}

// OnlyGuest reports whether the person came with a guest pass and is nothing else here: they use the bot only and can't
// sign in to the site.
func (s *AuthService) OnlyGuest(ctx context.Context, u User) (bool, error) {
	if s.R.GuestPasses == nil || u.HasRole() || u.HasResidency {
		return false, nil
	}
	return s.R.GuestPasses.IsGuest(ctx, u.ID)
}

// ActivateChannel handles a phone the messenger verified as the sender's own:
// it activates, links a pending application, or hands out a registration
// link, following the decision order of the M2 design (5.5). The caller has
// already checked that the person shared their own contact. name is the
// messenger account's own, used only for a new guest.
func (s *AuthService) ActivateChannel(ctx context.Context, typ, externalID, chatID, username, name, verifiedPhone string) (Activation, error) {
	if !s.Limits.Allow("activate:"+typ+":"+externalID, activateLimit, activateWindow) {
		return Activation{}, ErrRateLimited
	}
	phone, err := NormalizePhone(verifiedPhone, s.Region)
	if err != nil {
		return Activation{Result: NotRegistered, Reason: "invalid_phone"}, nil
	}
	acct := account{typ: typ, externalID: externalID, chatID: chatID, username: username}
	var out Activation
	var activated map[string]any // the user.activated payload, read from the store in the transaction
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if out, err = s.activate(ctx, acct, name, phone); err != nil {
			return err
		}
		if out.Result == Activated && !out.AutoApproved && s.Events != nil {
			activated, err = userActivatedPayload(ctx, s.R.Users, out.User.ID)
		}
		return err
	})
	if err != nil {
		return Activation{}, err
	}
	if activated != nil {
		s.Events(ctx, UserActivatedTopic, activated)
	}
	if out.Result == Activated && !out.AutoApproved && s.OnActivated != nil {
		// The account was added by an admin: the person has not agreed to anything yet.
		if err := s.OnActivated(ctx, out.User); err != nil && s.Log != nil {
			s.Log.Warn("after activation", "user", out.User.ID, "err", err)
		}
	}
	return out, nil
}

// account is a messenger account that proved a phone.
type account struct{ typ, externalID, chatID, username string }

func (s *AuthService) activate(ctx context.Context, acct account, name, phone string) (Activation, error) {
	// 0. The account opened an invitation link: the invitation decides, whatever it says.
	if s.Invitations != nil {
		out, ok, err := s.Invitations.AcceptClaim(ctx, acct.typ, acct.externalID, acct.chatID, acct.username, phone)
		if err != nil || ok {
			return out, err
		}
	}
	if s.Guests != nil {
		out, ok, err := s.Guests.AcceptClaim(ctx, acct, name, phone)
		if err != nil || ok {
			return out, err
		}
	}
	if s.Vehicles != nil {
		out, ok, err := s.Vehicles.takePhone(ctx, acct, name, phone)
		if err != nil || ok {
			return out, err
		}
	}
	if s.Doors != nil {
		out, ok, err := s.Doors.takePhone(ctx, acct, name, phone)
		if err != nil || ok {
			return out, err
		}
	}
	if s.Pets != nil {
		out, ok, err := s.Pets.takePhone(ctx, acct, name, phone)
		if err != nil || ok {
			return out, err
		}
	}
	neutral := func(reason string) Activation { return Activation{Result: NotRegistered, Reason: reason} }
	// 1. The account is already linked to someone.
	held, err := s.R.Channels.GetByExternal(ctx, acct.typ, acct.externalID)
	switch {
	case err == nil:
		u, err := s.R.Users.Get(ctx, held.UserID)
		if err != nil {
			return Activation{}, err
		}
		if u.Phone == phone {
			if u.MayReapply() {
				return s.issueLink(ctx, acct, phone)
			}
			switch u.Status {
			case StatusActive:
				return Activation{Result: AlreadyConnected, User: u}, nil
			case StatusPendingApproval:
				return Activation{Result: PendingApproval, User: u}, nil
			}
			return neutral("account_status_" + string(u.Status)), nil
		}
		if !u.FreesAccount() {
			return neutral("account_other_phone"), nil
		}
		// Held by a rejected or erased person with another phone: the account is free.
	case !errors.Is(err, ErrNotFound):
		return Activation{}, err
	}
	accountFree := err != nil // not linked at all (bootstrap needs a free account)

	if accountFree {
		if ok, err := s.bootstrapApplies(ctx, phone); err != nil {
			return Activation{}, err
		} else if ok {
			u, err := s.bootstrap(ctx, phone)
			if err != nil {
				return Activation{}, err
			}
			return Activation{Result: BootstrapAdmin, User: u}, s.link(ctx, u, acct.typ, acct.externalID, acct.chatID, acct.username)
		}
	}

	// 2. Look the phone up.
	u, err := s.R.Users.GetByPhone(ctx, phone)
	if errors.Is(err, ErrNotFound) {
		return s.issueLink(ctx, acct, phone)
	} else if err != nil {
		return Activation{}, err
	}
	linked, err := hasChannel(ctx, s.R, u.ID, acct.typ)
	if err != nil {
		return Activation{}, err
	}
	switch u.Status {
	case StatusRejected, StatusDisabled:
		if linked {
			return neutral("phone_other_account"), nil
		}
		if !u.MayReapply() {
			return neutral("reapply_refused"), nil
		}
		return s.issueLink(ctx, acct, phone)
	case StatusPendingApproval:
		if linked {
			return neutral("phone_other_account"), nil
		}
		if err := linkAccount(ctx, s.R, s.Now, u, acct); err != nil {
			return Activation{}, err
		}
		if s.AutoApprove != nil {
			got, ok, err := s.AutoApprove(ctx, u)
			if err != nil {
				return Activation{}, err
			}
			if ok {
				return Activation{Result: Activated, User: got, AutoApproved: true}, nil
			}
		}
		return Activation{Result: PendingLinked, User: u}, nil
	case StatusActive:
		// Activated by an admin without a messenger: the proven phone links it.
		if linked {
			return neutral("phone_other_account"), nil
		}
		if err := linkAccount(ctx, s.R, s.Now, u, acct); err != nil {
			return Activation{}, err
		}
		return Activation{Result: Activated, User: u}, nil
	case StatusAwaitingActivation:
		if linked {
			return neutral("phone_other_account"), nil
		}
		now := s.Now()
		u.Status, u.ActivatedAt = StatusActive, &now
		if err := s.R.Users.Update(ctx, &u); err != nil {
			return Activation{}, err
		}
		if len(u.Roles) > 0 { // their role labels hang on active holders only
			if err := SyncRoleLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), Actor{UserID: &u.ID}); err != nil {
				return Activation{}, err
			}
		}
		return Activation{Result: Activated, User: u}, linkAccount(ctx, s.R, s.Now, u, acct)
	}
	return neutral("status_" + string(u.Status)), nil
}

// issueLink hands out a one-time registration link for a proven phone; older
// unused links of the same account stop working.
func (s *AuthService) issueLink(ctx context.Context, acct account, phone string) (Activation, error) {
	raw := make([]byte, tokenBytes)
	if _, err := io.ReadFull(s.rand(), raw); err != nil {
		return Activation{}, err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	now := s.Now()
	if err := s.R.RegTokens.InvalidateFor(ctx, acct.typ, acct.externalID, now); err != nil {
		return Activation{}, err
	}
	t := RegistrationToken{TokenHash: HashSecret(s.Secret, token), ChannelType: acct.typ, ExternalID: acct.externalID,
		ChatID: acct.chatID, Username: acct.username, Phone: phone, ExpiresAt: now.Add(s.TokenTTL), CreatedAt: now}
	if err := s.R.RegTokens.Create(ctx, &t); err != nil {
		return Activation{}, err
	}
	return Activation{Result: ApplyLink, RegistrationURL: strings.TrimRight(s.PublicURL, "/") + "/register#t=" + token}, nil
}

// knownAccount finds the person a messenger account belongs to, for the group join flow. An erased person's
// account, kept a day only for the modules (#394), belongs to nobody: ErrNotFound, they are a stranger again.
func knownAccount(ctx context.Context, r Repos, typ, externalID string) (Channel, error) {
	c, err := r.Channels.GetByExternal(ctx, typ, externalID)
	if err != nil {
		return c, err
	}
	u, err := r.Users.Get(ctx, c.UserID)
	if err != nil {
		return Channel{}, err
	}
	if u.ErasedAt != nil {
		return Channel{}, ErrNotFound
	}
	return c, nil
}

func hasChannel(ctx context.Context, r Repos, userID int64, typ string) (bool, error) {
	chans, err := r.Channels.ListByUser(ctx, userID)
	if err != nil {
		return false, err
	}
	for _, c := range chans {
		if c.Type == typ {
			return true, nil
		}
	}
	return false, nil
}

// linkAccount links acct to u, first taking it away from a rejected or erased
// person who held it. The caller has checked that this is allowed.
func linkAccount(ctx context.Context, r Repos, now Clock, u User, acct account) error {
	held, err := r.Channels.GetByExternal(ctx, acct.typ, acct.externalID)
	switch {
	case err == nil:
		if err := r.Channels.Delete(ctx, held.ID); err != nil {
			return err
		}
		if err := r.Audit.Add(ctx, AuditEntry{At: now(), ActorUserID: &u.ID, Action: ActChannelUnlinked, Target: UserTarget(held.UserID),
			Details: map[string]any{"type": acct.typ, "reason": "taken_by_applicant"}}); err != nil {
			return err
		}
	case !errors.Is(err, ErrNotFound):
		return err
	}
	c := Channel{UserID: u.ID, Type: acct.typ, ExternalID: acct.externalID, ChatID: acct.chatID, Username: acct.username, LinkedAt: now()}
	if err := r.Channels.Create(ctx, &c); err != nil {
		return err
	}
	// The chat now shows u's menu (the earlier holder's is replaced in the same chat).
	if err := queueMenus(ctx, r, u.ID); err != nil {
		return err
	}
	return r.Audit.Add(ctx, AuditEntry{At: now(), ActorUserID: &u.ID, Action: ActChannelLinked, Target: UserTarget(u.ID),
		Details: map[string]any{"type": acct.typ}})
}

func (s *AuthService) link(ctx context.Context, u User, typ, externalID, chatID, username string) error {
	c := Channel{UserID: u.ID, Type: typ, ExternalID: externalID, ChatID: chatID, Username: username, LinkedAt: s.Now()}
	if err := s.R.Channels.Create(ctx, &c); err != nil {
		return err
	}
	if err := queueMenus(ctx, s.R, u.ID); err != nil {
		return err
	}
	return s.audit(ctx, Actor{UserID: &u.ID}, ActChannelLinked, UserTarget(u.ID), map[string]any{"type": typ})
}

func (s *AuthService) bootstrapApplies(ctx context.Context, phone string) (bool, error) {
	if s.BootstrapPhone == "" {
		return false, nil
	}
	want, err := NormalizePhone(s.BootstrapPhone, s.Region)
	if err != nil || want != phone {
		return false, nil
	}
	n, err := s.R.Users.CountActiveAdmins(ctx)
	return n == 0, err
}

// bootstrap makes the first admin from BootstrapPhone, reusing a row with that phone.
func (s *AuthService) bootstrap(ctx context.Context, phone string) (User, error) {
	now := s.Now()
	u, err := s.R.Users.GetByPhone(ctx, phone)
	switch {
	case err == nil:
		u.Status, u.Source, u.ActivatedAt = StatusActive, SourceBootstrap, &now
		err = s.R.Users.Update(ctx, &u)
	case errors.Is(err, ErrNotFound):
		u = User{Phone: phone, Status: StatusActive, Source: SourceBootstrap, ActivatedAt: &now}
		err = s.R.Users.Create(ctx, &u)
	}
	if err != nil {
		return User{}, err
	}
	// The system makes the first administrator: no actor to check, so straight through the store.
	role, err := s.R.Roles.GetByKey(ctx, RoleKeyAdmin)
	if err != nil {
		return User{}, err
	}
	if err := s.R.Roles.Assign(ctx, u.ID, role.ID, nil, nil); err != nil {
		return User{}, err
	}
	if u, err = s.R.Users.Get(ctx, u.ID); err != nil {
		return User{}, err
	}
	a := Actor{UserID: &u.ID}
	if err := s.audit(ctx, a, ActBootstrapAdmin, UserTarget(u.ID), nil); err != nil {
		return User{}, err
	}
	return u, SyncRoleLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), a)
}

func (s *AuthService) newCode() (string, error) {
	n, err := rand.Int(s.rand(), big.NewInt(1_000_000))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%06d", n.Int64()), nil
}

// RequestCode sends a login code to an active user's messenger. It answers
// nil whether or not a code was sent, so callers cannot learn who has access.
func (s *AuthService) RequestCode(ctx context.Context, rawPhone string, actor Actor) error {
	phone, err := NormalizePhone(rawPhone, s.Region)
	if err != nil {
		return &ValidationError{Fields: map[string]string{"phone": "invalid"}}
	}
	if !s.Limits.Allow("codeip:"+actor.IP, codeIPLimit, codeWindow) || !s.Limits.Allow("code:"+phone, codePhoneLimit, codeWindow) {
		return ErrRateLimited
	}
	u, err := s.R.Users.GetByPhone(ctx, phone)
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if u.Status != StatusActive {
		return nil
	}
	if guest, err := s.OnlyGuest(ctx, u); err != nil || guest {
		return err
	}
	chans, err := s.R.Channels.ListByUser(ctx, u.ID)
	if err != nil {
		return err
	}
	var ch *Channel
	for i := range chans {
		if chans[i].Type == s.Messenger.Type() {
			ch = &chans[i]
		}
	}
	if ch == nil {
		return nil
	}
	chatID, user := ch.ChatID, u
	deliver := s.Deliver
	if deliver == nil {
		deliver = func(f func()) { go f() }
	}
	// The code is created and sent apart from the answer: a registered phone
	// must not answer slower, or fail when the messenger does.
	deliver(func() {
		if err := s.sendCode(context.WithoutCancel(ctx), user, chatID, actor); err != nil && s.Log != nil {
			s.Log.Warn("login code not delivered", "user", user.ID, "err", err)
		}
	})
	return nil
}

func (s *AuthService) sendCode(ctx context.Context, u User, chatID string, actor Actor) error {
	code, err := s.newCode()
	if err != nil {
		return err
	}
	now := s.Now()
	lc := LoginCode{UserID: u.ID, CodeHash: HashSecret(s.Secret, code), ExpiresAt: now.Add(s.CodeTTL), IP: actor.IP}
	if err := s.R.Codes.Replace(ctx, &lc); err != nil {
		return err
	}
	if _, err := s.Messenger.Send(ctx, Destination{ChatID: chatID}, s.codeMessage(ctx, u, code, now)); err != nil {
		return fmt.Errorf("send login code: %w", err)
	}
	return s.audit(ctx, actor, ActAuthCodeSent, UserTarget(u.ID), nil)
}

// codeMessage is the login code with a one-time login link beside it: in
// Telegram a link opens in the in-app browser, which hides the chat, so
// typing the code there means leaving the page and losing it. The link logs
// in on the device that opens it; the code stays for another device. When no
// link can be made (rate limit), the code comes alone.
func (s *AuthService) codeMessage(ctx context.Context, u User, code string, now time.Time) OutMessage {
	loc := s.I18n.Pick(u.Locale)
	data := map[string]any{"Code": code, "Time": now.UTC().Format("15:04") + " UTC"}
	link, err := s.CreateLoginLink(ctx, u.ID, "/my")
	if err != nil {
		if s.Log != nil {
			s.Log.Warn("login link not made for the code message", "user", u.ID, "err", err)
		}
		return OutMessage{Text: s.I18n.T(loc, "bot.login.code", data, nil)}
	}
	return linkMessage(s.I18n.T(loc, "bot.login.codeWithLink", data, nil), s.I18n.T(loc, "bot.login.button", nil, nil), link)
}

// VerifyCode checks a login code and opens a session; it returns the raw session token.
func (s *AuthService) VerifyCode(ctx context.Context, rawPhone, code, userAgent string, actor Actor) (User, string, error) {
	if !s.Limits.Allow("verifyip:"+actor.IP, verifyIPLimit, codeWindow) {
		return User{}, "", ErrRateLimited
	}
	phone, err := NormalizePhone(rawPhone, s.Region)
	if err != nil {
		return User{}, "", ErrInvalidCode
	}
	if !s.Limits.Allow("verifyphone:"+phone, verifyPhoneLimit, verifyPhoneWindow) {
		return User{}, "", ErrRateLimited
	}
	u, err := s.R.Users.GetByPhone(ctx, phone)
	if errors.Is(err, ErrNotFound) || (err == nil && u.Status != StatusActive) {
		return User{}, "", ErrInvalidCode
	} else if err != nil {
		return User{}, "", err
	}
	now := s.Now()
	lc, err := s.R.Codes.Active(ctx, u.ID, now)
	if errors.Is(err, ErrNotFound) {
		return User{}, "", ErrInvalidCode
	} else if err != nil {
		return User{}, "", err
	}
	if !hmac.Equal(lc.CodeHash, HashSecret(s.Secret, strings.TrimSpace(code))) {
		n, err := s.R.Codes.IncAttempts(ctx, lc.ID)
		if err != nil {
			return User{}, "", err
		}
		if n >= s.MaxAttempts {
			if _, err := s.R.Codes.MarkUsed(ctx, lc.ID, now); err != nil {
				return User{}, "", err
			}
		}
		if err := s.audit(ctx, actor, ActAuthLoginFailed, UserTarget(u.ID), map[string]any{"attempts": n}); err != nil {
			return User{}, "", err
		}
		return User{}, "", ErrInvalidCode
	}
	if ok, err := s.R.Codes.MarkUsed(ctx, lc.ID, now); err != nil {
		return User{}, "", err
	} else if !ok {
		return User{}, "", ErrInvalidCode
	}
	token, err := s.openSession(ctx, u, userAgent, actor, nil)
	if err != nil {
		return User{}, "", err
	}
	return u, token, nil
}

// newToken returns a random URL-safe token.
func (s *AuthService) newToken() (string, error) {
	raw := make([]byte, tokenBytes)
	if _, err := io.ReadFull(s.rand(), raw); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(raw), nil
}

// openSession starts a session for u and records the login (details say how,
// nil for the phone and code); it returns the raw session token.
func (s *AuthService) openSession(ctx context.Context, u User, userAgent string, actor Actor, details map[string]any) (string, error) {
	if guest, err := s.OnlyGuest(ctx, u); err != nil {
		return "", err
	} else if guest {
		return "", ErrGuestOnly
	}
	token, err := s.newToken()
	if err != nil {
		return "", err
	}
	now := s.Now()
	sess := Session{UserID: u.ID, TokenHash: HashSecret(s.Secret, token), CreatedAt: now, LastSeenAt: now,
		ExpiresAt: now.Add(s.MaxTTL), IP: actor.IP, UserAgent: truncate(userAgent, 300)}
	if err := s.R.Sessions.Create(ctx, &sess); err != nil {
		return "", err
	}
	if err := s.audit(ctx, Actor{UserID: &u.ID, IP: actor.IP}, ActAuthLogin, UserTarget(u.ID), details); err != nil {
		return "", err
	}
	return token, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}

// Authenticate resolves a session token to its user. Expired, idle or
// orphaned sessions are deleted and give ErrUnauthorized.
func (s *AuthService) Authenticate(ctx context.Context, rawToken string) (User, Session, error) {
	if rawToken == "" {
		return User{}, Session{}, ErrUnauthorized
	}
	sess, err := s.R.Sessions.GetByHash(ctx, HashSecret(s.Secret, rawToken))
	if errors.Is(err, ErrNotFound) {
		return User{}, Session{}, ErrUnauthorized
	} else if err != nil {
		return User{}, Session{}, err
	}
	now := s.Now()
	u, err := s.R.Users.Get(ctx, sess.UserID)
	if err != nil && !errors.Is(err, ErrNotFound) {
		return User{}, Session{}, err
	}
	if err != nil || u.Status != StatusActive || !now.Before(sess.ExpiresAt) || now.Sub(sess.LastSeenAt) > s.IdleTTL {
		if derr := s.R.Sessions.Delete(ctx, sess.ID); derr != nil {
			return User{}, Session{}, derr
		}
		return User{}, Session{}, ErrUnauthorized
	}
	if now.Sub(sess.LastSeenAt) >= touchEvery {
		if err := s.R.Sessions.Touch(ctx, sess.ID, now); err != nil {
			return User{}, Session{}, err
		}
		sess.LastSeenAt = now
	}
	return u, sess, nil
}

// Logout ends the session of rawToken.
func (s *AuthService) Logout(ctx context.Context, rawToken string, actor Actor) error {
	sess, err := s.R.Sessions.GetByHash(ctx, HashSecret(s.Secret, rawToken))
	if errors.Is(err, ErrNotFound) {
		return nil
	} else if err != nil {
		return err
	}
	if err := s.R.Sessions.Delete(ctx, sess.ID); err != nil {
		return err
	}
	return s.audit(ctx, Actor{UserID: &sess.UserID, IP: actor.IP}, ActAuthLogout, UserTarget(sess.UserID), nil)
}

// CleanExpired deletes sessions past their maximum lifetime.
func (s *AuthService) CleanExpired(ctx context.Context) (int, error) {
	return s.R.Sessions.DeleteExpired(ctx, s.Now())
}
