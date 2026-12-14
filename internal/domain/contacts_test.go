package domain_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// viewerWith is an active person whose roles hold exactly perms (and what they imply).
func viewerWith(perms ...domain.Permission) domain.User {
	return domain.User{ID: 7, Status: domain.StatusActive, Roles: []domain.RoleRef{{Key: "r"}}, Perms: domain.EffectivePerms(perms)}
}

func TestContactsFor(t *testing.T) {
	const phone, username = "+380501234567", "leaky_user"
	for _, tc := range []struct {
		name   string
		viewer domain.User
		masked bool
	}{
		{"people.contacts", viewerWith(domain.PermPeopleContacts), false},
		{"privacy.manage implies it", viewerWith(domain.PermPrivacyManage), false},
		{"administrator", viewerWith(domain.PermAll), false},
		{"people.view only", viewerWith(domain.PermPeopleView), true},
		{"people.manage only", viewerWith(domain.PermPeopleManage), true},
		{"no one", domain.User{}, true},
		{"disabled holder", func() domain.User {
			u := viewerWith(domain.PermPeopleContacts)
			u.Status = domain.StatusDisabled
			return u
		}(), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, u := domain.ContactsFor(tc.viewer, phone, username)
			if !tc.masked {
				if p != phone || u != username {
					t.Errorf("ContactsFor = %q, %q; want them unchanged", p, u)
				}
				if got := domain.ExternalIDFor(tc.viewer, "4242"); got != "4242" {
					t.Errorf("ExternalIDFor = %q", got)
				}
				return
			}
			if p != domain.MaskPhone(phone) || u != "" || strings.Contains(p, "501234567") {
				t.Errorf("ContactsFor = %q, %q; want %q and no username", p, u, domain.MaskPhone(phone))
			}
			if got := domain.ExternalIDFor(tc.viewer, "4242"); got != "" {
				t.Errorf("ExternalIDFor = %q, want empty", got)
			}
			if got := domain.MaskIfPhone(tc.viewer, phone); got != domain.MaskPhone(phone) {
				t.Errorf("MaskIfPhone(phone) = %q", got)
			}
			if got := domain.MaskIfPhone(tc.viewer, "Ivan Petrenko"); got != "Ivan Petrenko" {
				t.Errorf("MaskIfPhone(name) = %q", got)
			}
		})
	}
	if p, u := domain.ContactsFor(domain.User{}, "", ""); p != "" || u != "" {
		t.Errorf("empty contacts = %q, %q", p, u)
	}
}

func TestDisplayName(t *testing.T) {
	named := domain.User{ID: 12, Phone: "+380501234567", FirstName: " Ivan", LastName: "Petrenko "}
	nameless := domain.User{ID: 12, Phone: "+380501234567"}
	with, without := viewerWith(domain.PermPeopleContacts), viewerWith(domain.PermPeopleView)
	for _, tc := range []struct {
		viewer domain.User
		u      domain.User
		want   string
	}{
		{with, named, "Ivan Petrenko"},
		{without, named, "Ivan Petrenko"},
		{with, nameless, "+380501234567"},
		{without, nameless, "#12"},
		{with, domain.User{ID: 3}, "#3"},
	} {
		if got := domain.DisplayName(tc.viewer, tc.u); got != tc.want {
			t.Errorf("DisplayName(%v can contacts, %+v) = %q, want %q", tc.viewer.Can(domain.PermPeopleContacts), tc.u, got, tc.want)
		}
	}
}

// TestQResultsForViewer: the answers to phone questions (rows and the summary) are a person's phone: masked
// without people.contacts; other answers stay, and the results given are not changed.
func TestQResultsForViewer(t *testing.T) {
	const phone = "+380501234567"
	q := domain.Questionnaire{Schema: domain.QSchema{Pages: []domain.QPage{{ID: "p", Questions: []domain.QQuestion{
		{ID: "tel", Type: domain.QPhone}, {ID: "txt", Type: domain.QShortText}}}}}}
	resp := &domain.QResponse{Answers: map[string]domain.QAnswer{"tel": {Text: phone}, "txt": {Text: "hello"}}}
	res := domain.QResults{Questionnaire: q, Rows: []domain.QResultRow{{Response: resp}, {}},
		Summary: []domain.QQuestionSummary{{ID: "tel", Type: domain.QPhone, Texts: []string{phone}}, {ID: "txt", Type: domain.QShortText, Texts: []string{"hello"}}}}

	got := res.ForViewer(viewerWith(domain.PermQuestionnairesManage))
	if a := got.Rows[0].Response.Answers; a["tel"].Text != domain.MaskPhone(phone) || a["txt"].Text != "hello" {
		t.Errorf("answers = %+v", a)
	}
	if got.Summary[0].Texts[0] != domain.MaskPhone(phone) || got.Summary[1].Texts[0] != "hello" {
		t.Errorf("summary = %+v", got.Summary)
	}
	if res.Rows[0].Response.Answers["tel"].Text != phone || res.Summary[0].Texts[0] != phone {
		t.Error("the results given were changed")
	}
	full := res.ForViewer(viewerWith(domain.PermQuestionnairesManage, domain.PermPeopleContacts))
	if full.Rows[0].Response.Answers["tel"].Text != phone || full.Summary[0].Texts[0] != phone {
		t.Errorf("with people.contacts = %+v", full)
	}
}

// TestBotStaffNoticeMasked (spec §5.4): the bot's staff messages show a person's contacts as their reader may see
// them. An escalated car call lists the caller's and the owners' phones: whole to an Administrator and to a holder of
// people.contacts, masked to a holder of vehicles.manage alone. The application and appeal notices carry no phone,
// username or messenger id at all, whoever reads them.
func TestBotStaffNoticeMasked(t *testing.T) {
	t.Run("escalation", func(t *testing.T) {
		c := newCallEnv(t)
		keeper := c.mkUser("+380500000041", holding(c.mkRole("keeper", domain.PermVehiclesManage).Key))
		c.link(keeper, "2000041")
		trusted := c.mkUser("+380500000042", holding(c.mkRole("trusted", domain.PermVehiclesManage, domain.PermPeopleContacts).Key))
		c.link(trusted, "2000042")
		call, err := c.call(domain.CallInput{Plate: "AA1234BB", Reason: "touched"})
		c.must(err)
		if _, err := c.svc.Answer(ctx, c.a.ID, call.ID, domain.AnswerCant, actor(c.a)); err != nil {
			t.Fatal(err)
		}
		texts := map[int64]string{}
		for _, it := range c.sent(callOrigin("vcalle", call.ID)) {
			if it.UserID != nil {
				texts[*it.UserID] = it.Msg.Text
			}
		}
		phones := []string{c.caller.Phone, c.a.Phone, c.b.Phone}
		for _, who := range []domain.User{c.boss, trusted} {
			for _, p := range phones {
				if !strings.Contains(texts[who.ID], p) {
					t.Errorf("%s's escalation lacks %s: %q", who.Phone, p, texts[who.ID])
				}
			}
		}
		got := texts[keeper.ID]
		if got == "" {
			t.Fatal("the keeper got no escalation")
		}
		for _, p := range phones {
			if strings.Contains(got, p) || !strings.Contains(got, domain.MaskPhone(p)) {
				t.Errorf("keeper's escalation shows %s not masked: %q", p, got)
			}
		}
	})

	t.Run("application", func(t *testing.T) {
		// Read by a reviewer without people.contacts: the notice goes to a label they carry.
		r := newRegEnv(t)
		reviewer := r.mkUser("+380500000041", holding(r.mkRole("reviewer", domain.PermApplicationsReview).Key))
		r.link(reviewer, "2000041")
		if reviewer.Can(domain.PermPeopleContacts) {
			t.Fatal("the reviewer holds people.contacts")
		}
		l := domain.Label{Name: "reviewers", CreatedAt: r.clock.t, UpdatedAt: r.clock.t}
		r.must(r.r.Labels.Create(ctx, &l))
		r.must(r.r.Labels.SetLabelsOf(ctx, domain.LabelTarget{Type: domain.TargetUser, ID: reviewer.ID}, []int64{l.ID}))
		r.must(r.r.Notifications.Save(ctx, domain.NotificationSettings{Routes: map[string]domain.NoticeRoute{
			domain.NoticeApplications: {To: domain.NoticeToLabels, LabelIDs: []int64{l.ID}}}}))
		a := r.application("+380501234567")
		a.FirstName, a.LastName = "Ivan", "Petrenko"
		r.must(r.users.Apply(ctx, a, public))
		u, err := r.r.Users.GetByPhone(ctx, "+380501234567")
		r.must(err)
		n := r.userNotices(reviewer)
		if len(n) == 0 {
			t.Fatal("no application notice")
		}
		for _, it := range n {
			if strings.Contains(it.Msg.Text, "501234567") || strings.Contains(it.Msg.Text, domain.MaskPhone(u.Phone)) {
				t.Errorf("application notice carries a phone: %q", it.Msg.Text)
			}
		}
	})

	t.Run("module shadow tag", func(t *testing.T) {
		// A module in shadow mode tells its shadow labels whom it would tag: the member's @username only to a person
		// holding people.contacts, never to a chat or to a person without it.
		e, rt, ch, tp := messagesEnv(t)
		sts, err := e.r.Statuses.List(ctx, false)
		e.must(err)
		var owner int64 // the owner's template is short enough for a tag
		for _, s := range sts {
			if s.Code == "owner" {
				owner = s.ID
			}
		}
		member := e.mkUser("+380500000011", func(u *domain.User) { u.FirstName, u.LastName = "Olena", "Owner" })
		e.link(member, "601")
		e.must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: member.ID, PremiseID: e.apt(e.house, 2), StatusID: owner}))
		keeper := e.mkUser("+380500000041", holding(e.mkRole("keeper", domain.PermModulesManage).Key))
		e.link(keeper, "2000041")
		trusted := e.mkUser("+380500000042", holding(e.mkRole("trusted", domain.PermModulesManage, domain.PermPeopleContacts).Key))
		e.link(trusted, "2000042")
		l := domain.Label{Name: "shadow", CreatedAt: e.clock.t, UpdatedAt: e.clock.t}
		e.must(e.r.Labels.Create(ctx, &l))
		for _, tg := range []domain.LabelTarget{{Type: domain.TargetUser, ID: keeper.ID}, {Type: domain.TargetUser, ID: trusted.ID},
			{Type: domain.TargetTopic, ID: tp.ID}} {
			e.must(e.r.Labels.SetLabelsOf(ctx, tg, []int64{l.ID}))
		}
		m := manifest("tags", []string{"group.message"}, []string{"tags.*"}, nil)
		m.Messages.Tag = true
		install(t, rt, m, tagSource)
		if _, err := rt.SetShadowLabels(ctx, "tags", []int64{l.ID}, domain.Actor{}); err != nil {
			t.Fatal(err)
		}
		rt.OnGroupEvent(ctx, domain.GroupEvent{Messenger: "telegram", ChatID: ch.ExternalID, MessageID: "41", Kind: "text", Text: "hi",
			FromExternalID: "601", FromName: "TG 601", FromUsername: "leaky_user", At: e.clock.t})
		drain(t, rt)
		texts := map[string]string{}
		for _, it := range outbox(t, e, domain.ModuleOrigin("tags")) {
			texts[it.To.ChatID] = it.Msg.Text
		}
		if len(texts) != 3 {
			t.Fatalf("shadow messages = %v; r = %s\nlog:\n%s", texts, kv(t, e, "tags", "r"), logs(t, rt, "tags"))
		}
		for to, text := range texts {
			wantUsername := to == "2000042"
			if !strings.Contains(text, "Olena Owner") || strings.Contains(text, "leaky_user") != wantUsername {
				t.Errorf("shadow message to %s (username wanted: %v) = %q", to, wantUsername, text)
			}
		}
	})

	t.Run("appeal", func(t *testing.T) {
		e := newAppealEnv(t)
		keeper := e.mkUser("+380500000041", holding(e.mkRole("moderator", domain.PermPenaltiesManage).Key))
		e.link(keeper, "2000041")
		req := e.req(domain.PenaltyWarning, 0, e.yard)
		req.Username = "leaky_user"
		pen := e.issue(req)
		_, err := e.pen.AppealFromCabinet(ctx, e.person.ID, pen.ID, "unfair")
		e.must(err)
		var got string
		for _, it := range e.outbox(domain.PenaltyAppealAdminsOrigin(pen.ID)) {
			if it.UserID != nil && *it.UserID == keeper.ID {
				got = it.Msg.Text
			}
		}
		if got == "" {
			t.Fatal("the moderator got no appeal notice")
		}
		for _, leak := range []string{"leaky_user", targetTG, e.person.Phone, "500000030"} {
			if strings.Contains(got, leak) {
				t.Errorf("appeal notice carries %q: %q", leak, got)
			}
		}
	})
}

func TestMaskPhonesInText(t *testing.T) {
	staff, trusted := viewerWith(domain.PermModulesManage), viewerWith(domain.PermPeopleContacts)
	const text = "Call +1 555 010 1234 now"
	masked := "Call " + domain.MaskPhone("+15550101234") + " now"
	for _, tc := range []struct {
		name   string
		viewer *domain.User
		in     string
		want   string
	}{
		{"without contacts", &staff, text, masked},
		{"with contacts", &trusted, text, text},
		{"a chat or topic", nil, text, masked},
		{"no phone", &staff, "Flat 12, 3 cars", "Flat 12, 3 cars"},
		{"grouped", &staff, "Owner: +1 (555) 010-1234.", "Owner: " + domain.MaskPhone("+15550101234") + "."},
		{"two", &staff, "+15550101234, +15550109876", domain.MaskPhone("+15550101234") + ", " + domain.MaskPhone("+15550109876")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := domain.MaskPhonesInText(tc.viewer, tc.in); got != tc.want {
				t.Errorf("MaskPhonesInText(%q) = %q; want %q", tc.in, got, tc.want)
			}
		})
	}
}
