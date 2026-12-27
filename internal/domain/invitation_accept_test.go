package domain_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
)

// invEnv is an auth env whose bot accepts invitations, with an inviter ("boss") who holds people.manage and
// roles.assign but not people.contacts, linked to the bot so that the notices reach them.
type invEnv struct {
	*authEnv
	inv     *domain.InvitationService
	boss    domain.User
	manager domain.Role // boss's role
	helper  domain.Role // an ordinary role (feed.publish)
	invID   int64       // the last invitation invite made
	// rejectedID is an earlier account a case reuses or not
	rejectedID int64
	activated  []domain.User
	events     []string
}

const invPublicURL = "https://home.example"

func newInvEnv(t *testing.T) *invEnv {
	t.Helper()
	a := newAuthEnv(t)
	e := &invEnv{authEnv: a}
	en := func(ctxT) string { return "en" }
	n := &domain.Notifier{R: a.r, Now: a.clock.Now, I18n: a.auth.I18n, DefaultLocale: en}
	e.inv = &domain.InvitationService{R: a.r, Now: a.clock.Now, Secret: invitationSecret, Region: "UA",
		Limits: ratelimit.New(a.clock.Now), Notifier: n, Messengers: domain.Messengers{"telegram": a.msgr},
		I18n: a.auth.I18n, PublicURL: invPublicURL, DefaultLocale: en}
	a.auth.Invitations = e.inv
	a.auth.PublicURL, a.auth.TokenTTL = invPublicURL, time.Hour
	a.auth.OnActivated = func(_ context.Context, u domain.User) error {
		e.activated = append(e.activated, u)
		return nil
	}
	a.auth.Events = func(_ context.Context, topic string, _ map[string]any) { e.events = append(e.events, topic) }
	e.inv.Events = a.auth.Events
	e.manager = a.mkRole("manager", domain.PermPeopleManage, domain.PermRolesAssign, domain.PermFeedPublish, domain.PermPeopleErase)
	e.helper = a.mkRole("helper", domain.PermFeedPublish)
	e.boss = a.mkUser("+380500000900", holding("manager"), func(u *domain.User) {
		u.FirstName, u.LastName, u.Locale = "Boss", "One", "en"
	})
	a.link(e.boss, "900")
	return e
}

// invite makes an invitation by boss and returns its code.
func (e *invEnv) invite(in domain.NewInvitation) string {
	e.t.Helper()
	if in.FirstName == "" {
		in.FirstName, in.LastName = "Olena", "Koval"
	}
	inv, code, err := e.inv.Create(ctx, in, actor(e.boss))
	if err != nil {
		e.t.Fatal(err)
	}
	e.invID = inv.ID
	return code
}

// open is the person with the messenger account ext opening the invitation link with code.
func (e *invEnv) open(ext, code string) bool {
	e.t.Helper()
	taken, err := e.inv.OnStart(ctx, "telegram", ext, "chat-"+ext, domain.InvitationStartPrefix+code)
	if err != nil {
		e.t.Fatal(err)
	}
	return taken
}

// share is the person with the messenger account ext sharing their phone.
func (e *invEnv) share(ext, phone string) domain.Activation {
	e.t.Helper()
	got, err := e.auth.ActivateChannel(ctx, "telegram", ext, "chat-"+ext, "user"+ext, "", phone)
	if err != nil {
		e.t.Fatal(err)
	}
	return got
}

// notices are the texts queued for the inviter about the last invitation.
func (e *invEnv) notices() []string {
	e.t.Helper()
	var out []string
	for _, it := range outbox(e.t, e.env, domain.InvitationTarget(e.invID)) {
		if it.UserID == nil || *it.UserID != e.boss.ID {
			e.t.Errorf("an invitation notice went to %v, not the inviter", it.UserID)
		}
		out = append(out, it.Msg.Text)
	}
	return out
}

func (e *invEnv) claims() int {
	e.t.Helper()
	var n int
	if err := e.db.QueryRow(`SELECT count(*) FROM invitation_claims`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *invEnv) userByPhone(phone string) domain.User {
	e.t.Helper()
	u, err := e.r.Users.GetByPhone(ctx, phone)
	if err != nil {
		e.t.Fatalf("user %s: %v", phone, err)
	}
	return u
}

func (e *invEnv) premisesOf(id int64) []int64 {
	e.t.Helper()
	rs, err := e.r.Residencies.ListByUser(ctx, id)
	if err != nil {
		e.t.Fatal(err)
	}
	out := make([]int64, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.PremiseID)
	}
	return out
}

func (e *invEnv) linkedTo(ext string) int64 {
	c, err := e.r.Channels.GetByExternal(ctx, "telegram", ext)
	if err != nil {
		return 0
	}
	return c.UserID
}

// noticeIs reports whether the only notice is the inviter's text key about Name.
func (e *invEnv) noticeIs(t *testing.T, key, name string) {
	t.Helper()
	want := e.auth.I18n.T("en", key, map[string]any{"Name": name}, nil)
	if got := e.notices(); len(got) != 1 || got[0] != want {
		t.Errorf("notices = %q, want one %q", got, want)
	}
}

// stillOpen checks that a refused invitation stays open and was not audited as accepted.
func (e *invEnv) stillOpen(t *testing.T) {
	t.Helper()
	if inv := e.invitation(e.invID); inv.Status != domain.InvitationOpen || inv.AcceptedUserID != nil {
		t.Errorf("refused invitation = %+v", inv)
	}
	if n := e.auditCount(domain.ActInvitationAccepted); n != 0 {
		t.Errorf("invitation.accepted audited %d times", n)
	}
}

func TestInvitationAcceptance(t *testing.T) {
	t.Parallel()
	type acceptCase struct {
		name string
		// prepare makes the invitation and returns its code, the account that opens it and the phone it shares.
		prepare func(e *invEnv) (code, ext, phone string)
		// closed: the link itself is not valid, the bot answers at once and never asks for the phone.
		closed bool
		want   domain.ActivationResult
		check  func(t *testing.T, e *invEnv, got domain.Activation)
	}
	ordinary := func(e *invEnv) domain.NewInvitation {
		return domain.NewInvitation{RoleIDs: []int64{e.helper.ID},
			Premises: []domain.InvitationPremise{{PremiseID: e.apt(e.house, 2), StatusID: e.owner.ID}}}
	}
	cases := []acceptCase{
		{name: "unknown code", closed: true, prepare: func(e *invEnv) (string, string, string) {
			e.invite(ordinary(e))
			return strings.Repeat("A", 22), "11", ""
		}},
		{name: "used", closed: true, prepare: func(e *invEnv) (string, string, string) {
			code := e.invite(ordinary(e))
			someone := e.mkUser("+380500000101")
			if err := e.r.Invitations.Close(ctx, e.invID, domain.InvitationUsed, e.clock.t, &someone.ID); err != nil {
				e.t.Fatal(err)
			}
			return code, "11", ""
		}},
		{name: "revoked", closed: true, prepare: func(e *invEnv) (string, string, string) {
			code := e.invite(ordinary(e))
			if err := e.inv.Revoke(ctx, e.invID, actor(e.boss)); err != nil {
				e.t.Fatal(err)
			}
			return code, "11", ""
		}},
		{name: "expired", closed: true, prepare: func(e *invEnv) (string, string, string) {
			code := e.invite(ordinary(e))
			e.clock.Advance(7*24*time.Hour + time.Second) // still open in the store: the hourly sweep has not run
			return code, "11", ""
		}},
		{name: "wrong phone", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			in := ordinary(e)
			in.Phone = "+380500000201"
			return e.invite(in), "21", "+380500000202"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			e.stillOpen(t)
			e.noticeIs(t, "bot.invitation.wrongPhone", "Olena Koval")
			if _, err := e.r.Users.GetByPhone(ctx, "+380500000202"); err == nil {
				t.Error("a wrong phone got an account")
			}
		}},
		{name: "unknown phone", want: domain.Activated, prepare: func(e *invEnv) (string, string, string) {
			return e.invite(ordinary(e)), "31", "+380500000301"
		}, check: func(t *testing.T, e *invEnv, got domain.Activation) {
			u := e.userByPhone("+380500000301")
			if got.User.ID != u.ID || u.Status != domain.StatusActive || u.FirstName != "Olena" || u.LastName != "Koval" ||
				u.ActivatedAt == nil || !e.holds(u.ID, "helper") || !u.Resident() {
				t.Errorf("new account = %+v (activation %+v)", u, got.User)
			}
			if ps := e.premisesOf(u.ID); len(ps) != 1 || ps[0] != e.apt(e.house, 2) {
				t.Errorf("premises = %v", ps)
			}
			if e.linkedTo("31") != u.ID {
				t.Error("the Telegram account is not linked")
			}
			inv := e.invitation(e.invID)
			if inv.Status != domain.InvitationUsed || inv.AcceptedUserID == nil || *inv.AcceptedUserID != u.ID {
				t.Errorf("invitation = %+v", inv)
			}
			if n := e.auditCount(domain.ActInvitationAccepted); n != 1 {
				t.Errorf("invitation.accepted audited %d times", n)
			}
			// A new account goes through the consent step and the modules hear of it.
			if len(e.activated) != 1 || e.activated[0].ID != u.ID {
				t.Errorf("OnActivated = %+v", e.activated)
			}
			if len(e.events) != 1 || e.events[0] != domain.UserActivatedTopic {
				t.Errorf("events = %v", e.events)
			}
			notes := e.notices()
			url := invPublicURL + "/admin/users/" + strconv.FormatInt(u.ID, 10)
			if len(notes) != 1 || !strings.Contains(notes[0], domain.MaskPhone("+380500000301")) ||
				strings.Contains(notes[0], "+380500000301") || strings.Contains(notes[0], "user31") ||
				!strings.Contains(notes[0], url) || !strings.Contains(notes[0], "Olena Koval") {
				t.Errorf("accepted notice = %q", notes)
			}
		}},
		{name: "known active", want: domain.InvitationAccepted, prepare: func(e *invEnv) (string, string, string) {
			u := e.mkResident("+380500000401", e.apt(e.house, 3))
			e.link(u, "41")
			return e.invite(ordinary(e)), "41", "+380500000401"
		}, check: func(t *testing.T, e *invEnv, got domain.Activation) {
			u := e.userByPhone("+380500000401")
			if got.User.ID != u.ID || !e.holds(u.ID, "helper") || u.Status != domain.StatusActive {
				t.Errorf("account = %+v", u)
			}
			if ps := e.premisesOf(u.ID); len(ps) != 2 {
				t.Errorf("premises = %v, want the old one and the new one", ps)
			}
			if len(e.activated) != 0 {
				t.Errorf("OnActivated ran for an active account: %+v", e.activated)
			}
			if !slices.Contains(e.events, domain.UserPremisesChangedTopic) {
				t.Errorf("user.premises_changed not emitted: %v", e.events)
			}
			for _, ev := range e.events {
				if ev == domain.UserActivatedTopic {
					t.Errorf("user.activated for an active account: %v", e.events)
				}
			}
			if inv := e.invitation(e.invID); inv.Status != domain.InvitationUsed {
				t.Errorf("invitation = %+v", inv)
			}
		}},
		{name: "known awaiting activation", want: domain.Activated, prepare: func(e *invEnv) (string, string, string) {
			e.mkUser("+380500000501", func(u *domain.User) { u.Status = domain.StatusAwaitingActivation })
			return e.invite(ordinary(e)), "51", "+380500000501"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			u := e.userByPhone("+380500000501")
			if u.Status != domain.StatusActive || e.linkedTo("51") != u.ID || !e.holds(u.ID, "helper") {
				t.Errorf("account = %+v", u)
			}
		}},
		{name: "known disabled", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			e.mkUser("+380500000601", func(u *domain.User) { u.Status = domain.StatusDisabled })
			return e.invite(ordinary(e)), "61", "+380500000601"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			u := e.userByPhone("+380500000601")
			if u.Status != domain.StatusDisabled || len(u.Roles) != 0 || u.HasResidency || e.linkedTo("61") != 0 {
				t.Errorf("disabled account changed: %+v", u)
			}
			e.stillOpen(t)
			e.noticeIs(t, "bot.invitation.disabled", "Olena Koval")
		}},
		{name: "pending application", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			e.mkUser("+380500000701", func(u *domain.User) { u.Status = domain.StatusPendingApproval })
			return e.invite(ordinary(e)), "71", "+380500000701"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if u := e.userByPhone("+380500000701"); u.Status != domain.StatusPendingApproval || len(u.Roles) != 0 {
				t.Errorf("pending account changed: %+v", u)
			}
			e.stillOpen(t)
			e.noticeIs(t, "bot.invitation.pending", "Olena Koval")
		}},
		{name: "rejected", want: domain.Activated, prepare: func(e *invEnv) (string, string, string) {
			// Rejected with the premise they applied for: that residency was turned down and must not come back.
			u := e.mkResident("+380500000801", e.apt(e.house, 5), func(u *domain.User) {
				u.Status, u.RejectedAt, u.ApplicationNote = domain.StatusRejected, ptr(e.clock.t), "let me in"
			})
			e.rejectedID = u.ID
			return e.invite(ordinary(e)), "81", "+380500000801"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			u := e.userByPhone("+380500000801")
			if u.ID != e.rejectedID || u.Status != domain.StatusActive || u.RejectedAt != nil || u.ApplicationNote != "" ||
				!e.holds(u.ID, "helper") || e.linkedTo("81") != u.ID {
				t.Errorf("rejected account = %+v", u)
			}
			if ps := e.premisesOf(u.ID); len(ps) != 1 || ps[0] != e.apt(e.house, 2) {
				t.Errorf("premises = %v, want only the invitation's", ps)
			}
		}},
		{name: "erased", want: domain.Activated, prepare: func(e *invEnv) (string, string, string) {
			u := e.mkUser("+380500000901")
			u.Phone, u.Status, u.ErasedAt = "#"+strconv.FormatInt(u.ID, 10), domain.StatusDisabled, ptr(e.clock.t)
			if err := e.r.Users.Update(ctx, &u); err != nil {
				e.t.Fatal(err)
			}
			e.link(u, "91") // kept a day for the modules
			e.rejectedID = u.ID
			return e.invite(ordinary(e)), "91", "+380500000901"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			u := e.userByPhone("+380500000901")
			if u.ID == e.rejectedID || u.Status != domain.StatusActive || e.linkedTo("91") != u.ID {
				t.Errorf("account = %+v (erased %d)", u, e.rejectedID)
			}
		}},
		{name: "inviter lost roles.assign", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			code := e.invite(ordinary(e))
			e.manager.Permissions = []domain.Permission{domain.PermPeopleManage, domain.PermFeedPublish, domain.PermPeopleErase}
			if err := e.r.Roles.Update(ctx, &e.manager); err != nil {
				e.t.Fatal(err)
			}
			return code, "111", "+380500001101"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if _, err := e.r.Users.GetByPhone(ctx, "+380500001101"); err == nil {
				t.Error("an account was made")
			}
			e.stillOpen(t)
			e.noticeIs(t, "bot.invitation.rightsChanged", "Olena Koval")
		}},
		{name: "inviter disabled", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			code := e.invite(ordinary(e))
			e.boss.Status = domain.StatusDisabled
			if err := e.r.Users.Update(ctx, &e.boss); err != nil {
				e.t.Fatal(err)
			}
			return code, "121", "+380500001201"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if _, err := e.r.Users.GetByPhone(ctx, "+380500001201"); err == nil {
				t.Error("an account was made")
			}
			e.stillOpen(t)
			if n := e.notices(); len(n) != 0 {
				t.Errorf("a disabled inviter was told: %q", n)
			}
		}},
		{name: "role gained people.erase, no phone", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			code := e.invite(ordinary(e))
			e.helper.Permissions = []domain.Permission{domain.PermFeedPublish, domain.PermPeopleErase}
			if err := e.r.Roles.Update(ctx, &e.helper); err != nil {
				e.t.Fatal(err)
			}
			return code, "131", "+380500001301"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if _, err := e.r.Users.GetByPhone(ctx, "+380500001301"); err == nil {
				t.Error("an account was made")
			}
			e.stillOpen(t)
			e.noticeIs(t, "bot.invitation.rightsChanged", "Olena Koval")
		}},
		{name: "premises gone, no role", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			p := e.mkPremise(e.house.ID, "77", domain.PremiseApartment, nil)
			code := e.invite(domain.NewInvitation{Premises: []domain.InvitationPremise{{PremiseID: p.ID, StatusID: e.owner.ID}}})
			if _, err := e.db.Exec(`DELETE FROM premises WHERE id = ?`, p.ID); err != nil {
				e.t.Fatal(err)
			}
			return code, "141", "+380500001401"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if _, err := e.r.Users.GetByPhone(ctx, "+380500001401"); err == nil {
				t.Error("an account was made from an invitation that gives nothing")
			}
			e.stillOpen(t)
			e.noticeIs(t, "bot.invitation.rightsChanged", "Olena Koval")
		}},
		{name: "own link", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			return e.invite(ordinary(e)), "900", e.boss.Phone
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if e.holds(e.boss.ID, "helper") || e.get(e.boss.ID).HasResidency {
				t.Error("the inviter changed their own account")
			}
			e.stillOpen(t)
		}},
		{name: "own link, premises only", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			in := ordinary(e)
			in.RoleIDs = nil // nothing for the role checks to catch: a residency makes a resident
			return e.invite(in), "900", e.boss.Phone
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if e.get(e.boss.ID).HasResidency {
				t.Error("the inviter gave themselves a residency")
			}
			e.stillOpen(t)
		}},
		{name: "inviter disabled, premises only", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			in := ordinary(e)
			in.RoleIDs = nil
			code := e.invite(in)
			e.boss.Status = domain.StatusDisabled
			if err := e.r.Users.Update(ctx, &e.boss); err != nil {
				e.t.Fatal(err)
			}
			return code, "122", "+380500001221"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if _, err := e.r.Users.GetByPhone(ctx, "+380500001221"); err == nil {
				t.Error("an account was made")
			}
			e.stillOpen(t)
		}},
		{name: "person has more rights than the inviter", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			u := e.mkUser("+380500001601", admin)
			e.link(u, "161")
			in := ordinary(e)
			in.RoleIDs = nil // premises only: no role check runs, the person's rights still must be covered
			return e.invite(in), "161", "+380500001601"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if u := e.userByPhone("+380500001601"); e.holds(u.ID, "helper") || u.HasResidency {
				t.Error("a manager changed an Administrator's account")
			}
			e.stillOpen(t)
			e.noticeIs(t, "bot.invitation.rightsChanged", "Olena Koval")
		}},
		{name: "person uses another account", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			u := e.mkUser("+380500001701")
			e.link(u, "170")
			return e.invite(ordinary(e)), "171", "+380500001701"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if u := e.userByPhone("+380500001701"); e.holds(u.ID, "helper") || e.linkedTo("171") != 0 || e.linkedTo("170") != u.ID {
				t.Error("the account changed")
			}
			e.stillOpen(t)
		}},
		{name: "account linked to another person", want: domain.InvitationRefused, prepare: func(e *invEnv) (string, string, string) {
			other := e.mkUser("+380500001501")
			e.link(other, "151")
			return e.invite(ordinary(e)), "151", "+380500001502"
		}, check: func(t *testing.T, e *invEnv, _ domain.Activation) {
			if _, err := e.r.Users.GetByPhone(ctx, "+380500001502"); err == nil {
				t.Error("an account was made")
			}
			if e.holds(e.userByPhone("+380500001501").ID, "helper") {
				t.Error("the account's owner got the role")
			}
			e.stillOpen(t)
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := newInvEnv(t)
			code, ext, phone := c.prepare(e)
			sentBefore := len(e.msgr.messages())
			taken := e.open(ext, code)
			if c.closed {
				msgs := e.msgr.messages()[sentBefore:]
				want := e.auth.I18n.T("en", "bot.invitation.invalid", nil, nil)
				if !taken || len(msgs) != 1 || msgs[0].ChatID != "chat-"+ext || msgs[0].Text != want {
					t.Errorf("OnStart = %v, messages %+v", taken, msgs)
				}
				if n := e.claims(); n != 0 {
					t.Errorf("claims = %d", n)
				}
				return
			}
			if taken {
				t.Fatal("a valid invitation link was answered instead of asking for the phone")
			}
			if n := e.claims(); n != 1 {
				t.Fatalf("claims = %d", n)
			}
			got := e.share(ext, phone)
			if got.Result != c.want {
				t.Fatalf("result = %s (%+v), want %s", got.Result, got, c.want)
			}
			if got.Result == domain.ApplyLink || got.RegistrationURL != "" {
				t.Errorf("an invitation offered the registration form: %+v", got)
			}
			if c.check != nil {
				c.check(t, e, got)
			}
		})
	}

	t.Run("wrong phone twice", func(t *testing.T) {
		t.Parallel()
		e := newInvEnv(t)
		in := ordinary(e)
		in.Phone = "+380500002001"
		code := e.invite(in)
		for i := range 2 {
			if e.open("201", code) {
				t.Fatalf("try %d: link refused", i)
			}
			if got := e.share("201", "+380500002002"); got.Result != domain.InvitationRefused {
				t.Fatalf("try %d: %s", i, got.Result)
			}
		}
		e.stillOpen(t)
		e.noticeIs(t, "bot.invitation.wrongPhone", "Olena Koval") // one notice an hour
		// The right phone still accepts it.
		if e.open("202", code) {
			t.Fatal("link refused")
		}
		if got := e.share("202", "+380500002001"); got.Result != domain.Activated {
			t.Fatalf("right phone = %s", got.Result)
		}
	})

	t.Run("forwarded, second person", func(t *testing.T) {
		t.Parallel()
		e := newInvEnv(t)
		code := e.invite(ordinary(e))
		if e.open("B", code) || e.open("A", code) {
			t.Fatal("link refused")
		}
		if got := e.share("A", "+380500002101"); got.Result != domain.Activated {
			t.Fatalf("A = %s", got.Result)
		}
		got := e.share("B", "+380500002102")
		if got.Result != domain.InvitationRefused {
			t.Fatalf("B = %+v", got)
		}
		if _, err := e.r.Users.GetByPhone(ctx, "+380500002102"); err == nil || e.linkedTo("B") != 0 {
			t.Error("B got an account")
		}
		if inv := e.invitation(e.invID); inv.AcceptedUserID == nil || *inv.AcceptedUserID != e.userByPhone("+380500002101").ID {
			t.Errorf("invitation = %+v", inv)
		}
	})

	t.Run("no claim", func(t *testing.T) {
		t.Parallel()
		e := newInvEnv(t)
		e.invite(ordinary(e))
		if _, ok, err := e.inv.AcceptClaim(ctx, "telegram", "301", "chat-301", "user301", "+380500003001"); ok || err != nil {
			t.Fatalf("AcceptClaim without a claim = %v, %v", ok, err)
		}
		if got := e.share("301", "+380500003001"); got.Result != domain.ApplyLink {
			t.Errorf("ordinary activation = %s", got.Result)
		}
		if inv := e.invitation(e.invID); inv.Status != domain.InvitationOpen {
			t.Errorf("invitation = %+v", inv)
		}
	})

	t.Run("claim older than an hour", func(t *testing.T) {
		t.Parallel()
		e := newInvEnv(t)
		code := e.invite(ordinary(e))
		if e.open("311", code) {
			t.Fatal("link refused")
		}
		e.clock.Advance(domain.InvitationClaimTTL + time.Second)
		if got := e.share("311", "+380500003101"); got.Result != domain.ApplyLink {
			t.Errorf("stale claim = %s", got.Result)
		}
	})

	t.Run("start rate limit", func(t *testing.T) {
		t.Parallel()
		e := newInvEnv(t)
		code := e.invite(ordinary(e))
		for i := range 10 {
			if e.open("321", code) {
				t.Fatalf("open %d refused", i)
			}
		}
		if !e.open("321", code) {
			t.Error("the 11th open in an hour was let through")
		}
	})
}

func TestActivateWithoutMessenger(t *testing.T) {
	t.Parallel()
	e := newInvEnv(t)
	apt := e.apt(e.house, 6)
	premise := []domain.InvitationPremise{{PremiseID: apt, StatusID: e.owner.ID}}

	pressing := e.mkUser("+380500004100", admin) // not the inviter
	e.invite(domain.NewInvitation{Phone: "+380500004001", Premises: premise})
	u, err := e.inv.ActivateWithoutMessenger(ctx, e.invID, actor(pressing))
	if err != nil {
		t.Fatal(err)
	}
	stored := e.get(u.ID)
	if stored.Phone != "+380500004001" || stored.Status != domain.StatusActive || !stored.Resident() || stored.FirstName != "Olena" {
		t.Errorf("account = %+v", stored)
	}
	if chans, _ := e.r.Channels.ListByUser(ctx, u.ID); len(chans) != 0 {
		t.Errorf("channels = %+v", chans)
	}
	if ps := e.premisesOf(u.ID); len(ps) != 1 || ps[0] != apt {
		t.Errorf("premises = %v", ps)
	}
	inv := e.invitation(e.invID)
	if inv.Status != domain.InvitationUsed || inv.AcceptedUserID == nil || *inv.AcceptedUserID != u.ID {
		t.Errorf("invitation = %+v", inv)
	}
	entries, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActInvitationAccepted}})
	if err != nil || len(entries) != 1 || len(entries[0].Details) != 1 || entries[0].Details["manual"] != true ||
		entries[0].ActorUserID == nil || *entries[0].ActorUserID != pressing.ID {
		t.Errorf("audit = %+v, %v", entries, err)
	}
	// The account and residency entries name the admin who pressed, not the inviter.
	for _, act := range []string{domain.ActUserCreated, domain.ActUserUpdated} {
		es, _, err := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{act}, Target: domain.UserTarget(u.ID)})
		if err != nil || len(es) == 0 {
			t.Fatalf("%s audit = %+v, %v", act, es, err)
		}
		for _, en := range es {
			if en.ActorUserID == nil || *en.ActorUserID != pressing.ID {
				t.Errorf("%s attributed to %v, want the pressing admin %d", act, en.ActorUserID, pressing.ID)
			}
		}
	}
	// Later the person shares that phone in the bot: the ordinary path links the account.
	if got := e.share("401", "+380500004001"); got.Result != domain.Activated || e.linkedTo("401") != u.ID {
		t.Errorf("bot later = %+v", got)
	}

	refusals := []struct {
		in    domain.NewInvitation
		field string
		want  string
	}{
		{domain.NewInvitation{Phone: "+380500004002", RoleIDs: []int64{e.helper.ID}, Premises: premise}, "roles", "needs_messenger"},
		{domain.NewInvitation{Premises: premise}, "phone", "required"},
		{domain.NewInvitation{Phone: "+380500004003", RoleIDs: []int64{e.helper.ID}}, "premises", "required"},
	}
	for _, r := range refusals {
		e.invite(r.in)
		if _, err := e.inv.ActivateWithoutMessenger(ctx, e.invID, actor(e.boss)); fieldReason(err, r.field) != r.want {
			t.Errorf("%+v: err = %v, want %s %s", r.in, err, r.field, r.want)
		}
		if inv := e.invitation(e.invID); inv.Status != domain.InvitationOpen {
			t.Errorf("refused invitation = %+v", inv)
		}
	}
	// Someone without people.manage activates nothing.
	e.invite(domain.NewInvitation{Phone: "+380500004004", Premises: premise})
	stranger := e.mkUser("+380500004005")
	if _, err := e.inv.ActivateWithoutMessenger(ctx, e.invID, actor(stranger)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("without people.manage = %v", err)
	}
}
