package httpapi_test

import (
	"fmt"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/httpapi"
)

// The personal contacts of the fixtures: a nameless resident shown everywhere by their phone, with a messenger
// account (username and id); and a named applicant with a second phone.
const (
	leakyPhone    = "+380501234567"
	leakyPhone2   = "+380671234568"
	leakyUsername = "leaky_user"
	leakyExternal = "7770001234"
)

// leakNeedles are what must never show to staff without people.contacts.
var leakNeedles = []string{"501234567", "671234568", leakyUsername, leakyExternal}

// leakFixtures are the fixtures of every area, each carrying the leaky person: their ids for the routes' paths.
type leakFixtures struct {
	person, applicant domain.User
	adminTok          string
	penalty, owner    int64
	phoneOwner        int64 // an owner party named by a phone
	project, contrib  int64
	poll, quest       int64
}

// seedLeaks fills every area of the routes env with the leaky person: the user list and card (channels, audit),
// an application, a join request, the resident list, labels, data, chats added by them, a property owner and a
// power of attorney, a car with a call that escalated, a penalty with an appeal, a project team and contribution,
// a poll ballot and a questionnaire response with a phone answer, an invitation naming a phone.
func seedLeaks(t *testing.T, e *apiEnv) leakFixtures {
	t.Helper()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	adm := e.mkUser("+380500000099", admin)
	adminTok := e.login(adm)
	act := domain.Actor{UserID: &adm.ID}
	f := leakFixtures{adminTok: adminTok}

	// The nameless resident of flat 1 and their messenger account; a named applicant of flat 3.
	f.person = e.mkResident(leakyPhone, e.apt(e.house, 1), func(u *domain.User) { u.FirstName, u.LastName = "", "" })
	must(e.r.Channels.Create(ctx, &domain.Channel{UserID: f.person.ID, Type: "telegram", ExternalID: leakyExternal, ChatID: leakyExternal,
		Username: leakyUsername}))
	f.applicant = e.mkUser(leakyPhone2, func(u *domain.User) { u.FirstName, u.Status = "Leaky", domain.StatusPendingApproval })
	must(e.r.Residencies.Create(ctx, &domain.Residency{UserID: f.applicant.ID, PremiseID: e.apt(e.house, 3), StatusID: e.owner.ID}))

	// Audit: the person acted and was acted on; the details carry their messenger id under the keys the system writes
	// it with (chat.added's addedBy, here a number; penalty.lifted_in_telegram's by_external_id) and their phones
	// where names and field values hold them, nested too. The real producers' entries are seeded below.
	ext, err := strconv.ParseInt(leakyExternal, 10, 64)
	must(err)
	must(e.r.Audit.Add(ctx, domain.AuditEntry{At: e.now, ActorUserID: &f.person.ID, Action: domain.ActUserUpdated,
		Target: domain.UserTarget(f.person.ID), Details: map[string]any{"addedBy": ext, "by_external_id": leakyExternal,
			"ownerName": leakyPhone2, "repName": leakyPhone,
			"nested": map[string]any{"before": leakyPhone, "list": []any{leakyPhone2}}}}))

	// Chats: a group the person added the bot to, with a join request of theirs.
	info := domain.ChatInfo{Messenger: "telegram", ExternalID: "-1001000000222", Kind: domain.ChatKindSupergroup, Title: "Yard"}
	must(e.api.Chats.BotAdded(ctx, info, leakyExternal, domain.BotRights{Status: domain.BotAdministrator, CanSend: true, CanRestrict: true}))
	yard, err := e.r.Chats.GetByExternal(ctx, "telegram", info.ExternalID)
	must(err)
	if yard.State != domain.ChatAccepted {
		must(e.api.Chats.Accept(ctx, yard.ID, act))
	}
	now := e.now
	must(e.r.JoinRequests.Save(ctx, domain.JoinRequest{ChatID: yard.ID, UserExternalID: leakyExternal, Name: "", Username: leakyUsername,
		At: now, FormShownAt: &now}))

	// The resident list keeps only masked numbers; it gets the person's phone anyway.
	if r := uploadFile(e, adminTok, "/api/v1/admin/resident-list/import", "file", []byte("phone;premise\n"+leakyPhone+";1\n")); r.Code != 200 {
		t.Fatalf("resident list = %d %s", r.Code, r.Body)
	}

	// Labels and data: the person carries a label and last changed a data item.
	l, err := e.api.Labels.Create(ctx, "Leaky", "", act)
	must(err)
	must(e.api.Labels.SetLabels(ctx, domain.LabelTarget{Type: domain.TargetUser, ID: f.person.ID}, []int64{l.ID}, act))
	vis, typ := domain.VisAdmins, domain.DataText
	if _, err := e.api.Data.Create(ctx, domain.DataInput{Key: "house.leaky", Kind: domain.DataValue, Visibility: &vis, ValueType: &typ,
		Value: []byte(`"x"`)}, domain.Actor{UserID: &f.person.ID}); err != nil {
		t.Fatal(err)
	}

	// Property: an owner linked to the person (and one named by a phone), and a power of attorney they hold.
	share, from := domain.Share{Num: 1, Den: 1}, "2026-01-01"
	kind, name := domain.OwnerPerson, "Owner Leaky"
	o, err := e.api.Property.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: e.apt(e.house, 1), Share: &share, ValidFrom: &from,
		NewOwner: &domain.OwnerInput{Kind: &kind, Name: &name, UserID: &f.person.ID}}, act)
	must(err)
	f.owner = o.OwnerID
	phoneName := leakyPhone2
	po, err := e.api.Property.CreateOwnership(ctx, domain.OwnershipInput{PremiseID: e.apt(e.house, 4), Share: &share, ValidFrom: &from,
		NewOwner: &domain.OwnerInput{Kind: &kind, Name: &phoneName}}, act)
	must(err)
	f.phoneOwner = po.OwnerID
	// A custom phone field on the ownership: the owner's contact phone.
	if r := e.do("POST", "/api/v1/admin/fields", map[string]any{"code": "contact", "entity": "ownership", "names": map[string]string{"en": "Contact"},
		"type": "phone"}, adminTok, ""); r.Code != 201 {
		t.Fatalf("field = %d %s", r.Code, r.Body)
	}
	if r := e.do("PUT", fmt.Sprintf("/api/v1/admin/property/ownerships/%d/fields", o.ID), map[string]any{"fields": map[string]any{
		"contact": leakyPhone2}}, adminTok, ""); r.Code != 200 || !strings.Contains(r.Body.String(), "671234568") {
		t.Fatalf("field value = %d %s", r.Code, r.Body)
	}
	scope := "everything"
	if _, err := e.api.Property.CreatePOA(ctx, domain.POAInput{PremiseID: e.apt(e.house, 1), OwnerID: &f.owner, RepUserID: &f.person.ID,
		Scope: &scope, ValidFrom: &from}, act); err != nil {
		t.Fatal(err)
	}

	// Vehicles: the person owns a car; a neighbour calls them and they can't come, which escalates.
	if _, err := e.api.Modules.SetEnabled(ctx, domain.VehiclesCode, true, act); err != nil {
		t.Fatal(err)
	}
	caller := e.mkResident("+380500000055", e.apt(e.house, 5), func(u *domain.User) { u.FirstName = "Caller" })
	if _, err := e.api.Vehicles.Add(ctx, f.person.ID, domain.VehicleInput{Plate: "AA1234BB"}, domain.Actor{UserID: &f.person.ID}); err != nil {
		t.Fatal(err)
	}
	call, err := e.api.Vehicles.Call(ctx, caller.ID, domain.CallInput{Plate: "AA1234BB", Reason: "blocking"}, domain.Actor{UserID: &caller.ID})
	must(err)
	if _, err := e.api.Vehicles.Answer(ctx, f.person.ID, call.ID, domain.AnswerCant, domain.Actor{UserID: &f.person.ID}); err != nil {
		t.Fatal(err)
	}

	// Penalties: a warning to the person's messenger account, appealed from the cabinet.
	if _, err := e.api.Modules.SetEnabled(ctx, domain.PenaltiesCode, true, act); err != nil {
		t.Fatal(err)
	}
	pen, err := e.api.Penalties.Issue(ctx, domain.IssueRequest{Kind: domain.PenaltyWarning, Messenger: "telegram", ExternalUserID: leakyExternal,
		Username: leakyUsername, ChatIDs: []int64{yard.ID}, Via: domain.ViaPanel}, act)
	must(err)
	f.penalty = pen.ID
	if _, err := e.api.Penalties.AppealFromCabinet(ctx, f.person.ID, pen.ID, "unfair"); err != nil {
		t.Fatal(err)
	}

	// Projects: the person is on the team and made a contribution.
	r := e.do("POST", "/api/v1/admin/projects", map[string]any{"title": "Cameras"}, adminTok, "")
	if r.Code != 201 {
		t.Fatalf("project = %d %s", r.Code, r.Body)
	}
	f.project = int64(r.json()["id"].(float64))
	if r := e.do("PUT", fmt.Sprintf("/api/v1/admin/projects/%d/team", f.project), map[string]any{"members": []map[string]any{
		{"userId": f.person.ID, "money": true, "work": true, "manage": true}}}, adminTok, ""); r.Code != 200 {
		t.Fatalf("team = %d %s", r.Code, r.Body)
	}
	if r := e.do("POST", fmt.Sprintf("/api/v1/admin/projects/%d/publish", f.project), nil, adminTok, ""); r.Code != 200 {
		t.Fatalf("publish = %d %s", r.Code, r.Body)
	}
	p, err := e.r.Projects.Get(ctx, f.project)
	must(err)
	p.CollectionOn, p.ExpensesOn = true, true
	must(e.r.Projects.Update(ctx, &p))
	stage := domain.ProjectStage{ProjectID: p.ID, Title: "Poles", Status: domain.ProjectIdea}
	must(e.r.Projects.CreateStage(ctx, &stage))
	must(e.r.Expenses.Create(ctx, &domain.Expense{ProjectID: p.ID, StageID: stage.ID, What: "Cable", Amount: 50, Day: "2026-11-27",
		State: domain.ExpenseLive, CreatedBy: &f.person.ID, UpdatedBy: &f.person.ID, CreatedAt: e.now, UpdatedAt: e.now}))
	premise := e.apt(e.house, 1)
	c := domain.Contribution{ProjectID: p.ID, StageID: stage.ID, PremiseID: &premise, Amount: 100, Day: "2026-11-27",
		Way: domain.PayCash, State: domain.ContribPending, Origin: domain.OriginResident, CreatedBy: &f.person.ID, UpdatedBy: &f.person.ID,
		CreatedAt: e.now, UpdatedAt: e.now}
	must(e.r.Contributions.Create(ctx, &c))
	f.contrib = c.ID

	// Polls: the person voted (one person, one vote).
	poll := domain.Poll{Question: "Paint?", Options: []domain.PollOption{{Text: "Yes"}, {Text: "No"}}, Count: domain.CountPerson,
		State: domain.PollOpen, EndsAt: e.now.Add(24 * time.Hour), PublishedAt: &now, CreatedBy: &adm.ID, CreatedAt: e.now, UpdatedAt: e.now}
	must(e.r.Polls.Create(ctx, &poll))
	f.poll = poll.ID
	must(e.r.Polls.PutBallot(ctx, &domain.Ballot{PollID: poll.ID, Unit: domain.PollUnit{UserID: f.person.ID}, Mask: 1, CastBy: f.person.ID,
		Via: "cabinet", CastAt: e.now}, 0))

	ends := e.now.Add(24 * time.Hour)
	// Questionnaires: the person answered, with their phone in a phone question.
	q := domain.Questionnaire{Title: "Parking", Audience: domain.QByPerson, State: domain.QOpen, Schema: domain.QSchema{Pages: []domain.QPage{{ID: "p1",
		Questions: []domain.QQuestion{{ID: "q1", Type: domain.QPhone, Title: "Your phone"}}}}},
		PublishedAt: &now, EndsAt: &ends, CreatedBy: &adm.ID, CreatedAt: e.now, UpdatedAt: e.now}
	must(e.r.Questionnaires.Create(ctx, &q))
	f.quest = q.ID
	must(e.r.Questionnaires.SaveResponse(ctx, &domain.QResponse{QuestionnaireID: q.ID, Unit: domain.PollUnit{UserID: f.person.ID},
		Answers: map[string]domain.QAnswer{"q1": {Text: leakyPhone}}, State: domain.QRSubmitted, By: &f.person.ID, Via: "cabinet",
		CreatedAt: e.now, UpdatedAt: e.now, SubmittedAt: &now}))

	// Invitations: one names the applicant's phone, the number that alone may accept it.
	if _, _, err := e.api.Invitations.Create(ctx, domain.NewInvitation{FirstName: "Invited", Phone: leakyPhone2,
		Premises: []domain.InvitationPremise{{PremiseID: e.apt(e.house, 6), StatusID: e.owner.ID}}}, act); err != nil {
		t.Fatal(err)
	}

	// A mute lifted by hand in Telegram by the person (as a chat admin): PenaltyService.MemberChanged audits their
	// messenger id as by_external_id. Last, so the entry is on the audit log's first page.
	mute, err := e.api.Penalties.Issue(ctx, domain.IssueRequest{Kind: domain.PenaltyMute, Messenger: "telegram", ExternalUserID: leakyExternal,
		ChatIDs: []int64{yard.ID}, Via: domain.ViaPanel}, act)
	must(err)
	must(e.api.Penalties.MemberChanged(ctx, "telegram", yard.ExternalID, leakyExternal, leakyExternal,
		domain.Permissions{Messages: true, Media: true, Other: true, Previews: true, Polls: true}, false))
	if d, err := e.api.Penalties.Detail(ctx, mute.ID); err != nil || !slices.ContainsFunc(d.Audit, func(a domain.AuditEntry) bool {
		return a.Action == domain.ActPenaltyLiftedInTelegram && a.Details["by_external_id"] == leakyExternal
	}) {
		t.Fatalf("the lifted mute's audit = %+v, %v", d.Audit, err)
	}
	return f
}

// leakPath is the path of a GET route pattern with the fixtures' ids in it.
func (f leakFixtures) leakPath(pattern string) string {
	_, path, _ := strings.Cut(pattern, " ")
	id := func(n int64) string { return fmt.Sprint(n) }
	byPrefix := []struct{ prefix, id string }{
		{"/api/v1/admin/users/", id(f.person.ID)},
		{"/api/v1/admin/penalties/", id(f.penalty)},
		{"/api/v1/admin/property/owners/", id(f.owner)},
		{"/api/v1/admin/projects/", id(f.project)},
		{"/api/v1/admin/reports/project/", id(f.project)},
		{"/api/v1/admin/polls/", id(f.poll)},
		{"/api/v1/admin/reports/poll/", id(f.poll)},
		{"/api/v1/admin/questionnaires/", id(f.quest)},
		{"/api/v1/admin/reports/questionnaire/", id(f.quest)},
	}
	main := "1"
	for _, b := range byPrefix {
		if strings.HasPrefix(path, b.prefix) {
			main = b.id
		}
	}
	if path == "/api/v1/admin/property/owners/{id}/suggestions" {
		main = id(f.phoneOwner) // named by a phone: the people suggested have that phone
	}
	// Exports as CSV (text to search), reports as SVG.
	format := "svg"
	if strings.Contains(path, "/export/") {
		format = "csv"
	}
	r := strings.NewReplacer("{id}", main, "{cid}", id(f.contrib), "{eid}", "1", "{messenger}", "telegram", "{externalId}", leakyExternal,
		"{format}", format)
	path = r.Replace(path)
	switch path {
	case "/api/v1/admin/audit":
		// The walk's own sign-ins fill the log: the person's entries are asked for.
		path += "?userId=" + id(f.person.ID)
	case "/api/v1/admin/penalties/people":
		path += "?q=501234567" // finds the person by phone: their messenger account is the hit
	}
	return pathParam.ReplaceAllString(path, "1")
}

// leaks returns the needles found in the body of a route. The penalties area keeps the messenger id (spec §5.4,
// the exception; every route of it needs penalties.manage): there the id is no leak, the username still is.
func leaks(pattern, body string) []string {
	var out []string
	for _, n := range leakNeedles {
		if n == leakyExternal && penaltiesRoute(pattern) {
			continue
		}
		if strings.Contains(body, n) {
			out = append(out, n)
		}
	}
	return out
}

// penaltiesRoute: the route is of the penalties area.
func penaltiesRoute(pattern string) bool {
	return strings.Contains(pattern, "/api/v1/admin/penalties") || strings.HasSuffix(pattern, "/users/{id}/penalties")
}

// walkGETs signs in (people and roles numbered by walk), for each admin GET route, a holder of the route's permission (a feed publisher for staff
// routes) plus extra, and returns the needles each route's body shows. Routes whose permission already implies
// people.contacts are left out (exports under privacy.manage).
func walkGETs(t *testing.T, e *apiEnv, f leakFixtures, walk int, extra ...domain.Permission) (shown map[string][]string, skipped []string) {
	t.Helper()
	routes := httpapi.AdminRoutePermissions(e.api)
	tokens := map[domain.Permission]string{}
	n := 0
	shown = map[string][]string{}
	for _, pattern := range sortedRoutes(e) {
		if !strings.HasPrefix(pattern, "GET ") {
			continue
		}
		p := routes[pattern]
		if p == domain.PermStaff {
			p = domain.PermFeedPublish
		}
		if domain.EffectivePerms([]domain.Permission{p}).Has(domain.PermPeopleContacts) {
			skipped = append(skipped, pattern)
			continue
		}
		tok, ok := tokens[p]
		if !ok {
			n++
			_, tok = e.holder(fmt.Sprintf("+38050000%d1%02d", walk, n), e.withRole(fmt.Sprintf("viewer%d.%d", walk, n), append([]domain.Permission{p}, extra...)...))
			tokens[p] = tok
		}
		path := f.leakPath(pattern)
		r := e.do("GET", path, nil, tok, "")
		if r.Code == 401 || denied(r) {
			t.Fatalf("%s (%s) = %d %s", pattern, path, r.Code, r.Body)
		}
		if found := leaks(pattern, r.Body.String()); len(found) > 0 {
			shown[pattern] = found
		}
	}
	return shown, skipped
}

// TestNoPhoneLeaksWithoutContacts (spec §5.4): every admin GET route, read by a holder of its permission without
// people.contacts, shows no phone, messenger username or messenger id of a person, whole, anywhere in its body.
// The same walk with people.contacts finds them (the fixtures are there), and an Administrator sees them unchanged.
func TestNoPhoneLeaksWithoutContacts(t *testing.T) {
	e := routeEnv(t)
	f := seedLeaks(t, e)

	// The audit log as a whole (before the walks' sign-ins fill its first page): the real producers' entries (chat.added's addedBy, penalty.lifted_in_telegram's
	// by_external_id) carry the person's messenger id, which an audit.view holder without people.contacts never sees.
	_, auditor := e.holder("+380500000201", e.withRole("auditor", domain.PermAuditView))
	_, trusted := e.holder("+380500000202", e.withRole("auditor.contacts", domain.PermAuditView, domain.PermPeopleContacts))
	full := e.do("GET", "/api/v1/admin/audit?pageSize=100", nil, trusted, "").Body.String()
	for _, key := range []string{`"addedBy":"` + leakyExternal + `"`, `"by_external_id":"` + leakyExternal + `"`} {
		if !strings.Contains(full, key) {
			t.Errorf("the audit log lacks %s to a holder of people.contacts (fixture missing?)", key)
		}
	}
	if r := e.do("GET", "/api/v1/admin/audit?pageSize=100", nil, auditor, ""); r.Code != 200 || len(leaks("", r.Body.String())) > 0 ||
		!strings.Contains(r.Body.String(), `"by_external_id":""`) || !strings.Contains(r.Body.String(), `"addedBy":""`) {
		t.Errorf("audit log without people.contacts = %d %s", r.Code, r.Body)
	}

	shown, skipped := walkGETs(t, e, f, 1)
	for pattern, found := range shown {
		t.Errorf("%s shows %v without people.contacts", pattern, found)
	}
	t.Logf("left out (their permission implies people.contacts): %v", skipped)

	// Positive control: with people.contacts the same routes show the leaky data, so the walk above was not empty.
	withContacts, _ := walkGETs(t, e, f, 2, domain.PermPeopleContacts)
	var got []string
	for pattern := range withContacts {
		got = append(got, pattern)
	}
	slices.Sort(got)
	t.Logf("routes with leaky data present (%d): %v", len(got), got)
	for _, pattern := range leakyRoutes {
		if _, ok := withContacts[pattern]; !ok {
			t.Errorf("%s: the fixtures show no contact to a holder of people.contacts (fixture missing?)", pattern)
		}
	}

	if len(leakyRoutes) != 29 {
		t.Errorf("leaky routes = %d, want 29", len(leakyRoutes))
	}

	// The Administrator sees the person's card unchanged.
	r := e.do("GET", "/api/v1/admin/users/"+itoa(f.person.ID), nil, f.adminTok, "")
	if body := r.Body.String(); !strings.Contains(body, `"phone":"`+leakyPhone+`"`) || !strings.Contains(body, leakyUsername) ||
		!strings.Contains(body, leakyExternal) {
		t.Errorf("administrator's card = %d %s", r.Code, body)
	}
}

// leakyRoutes are the routes whose fixtures carry a person's contacts: each must show them to a holder of
// people.contacts (the positive control of TestNoPhoneLeaksWithoutContacts). The other GET routes carry no person's
// contacts by design: the resident list keeps only masked numbers, the vehicle and call logs show names and premises,
// the CSV exports and reports of projects name people without a phone fallback.
var leakyRoutes = []string{
	"GET /api/v1/admin/audit",
	"GET /api/v1/admin/chats",
	"GET /api/v1/admin/chats/join-requests",
	"GET /api/v1/admin/data",
	"GET /api/v1/admin/invitations",
	"GET /api/v1/admin/labels",
	"GET /api/v1/admin/penalties",
	"GET /api/v1/admin/penalties/appeals",
	"GET /api/v1/admin/penalties/people",
	"GET /api/v1/admin/penalties/people/{messenger}/{externalId}",
	"GET /api/v1/admin/penalties/{id}",
	"GET /api/v1/admin/polls/{id}/ballots",
	"GET /api/v1/admin/polls/{id}/export.csv",
	"GET /api/v1/admin/premises/{id}/property",
	"GET /api/v1/admin/projects",
	"GET /api/v1/admin/projects/{id}",
	"GET /api/v1/admin/projects/{id}/contributions",
	"GET /api/v1/admin/projects/{id}/contributions/{cid}",
	"GET /api/v1/admin/projects/{id}/expenses",
	"GET /api/v1/admin/projects/{id}/expenses/{eid}",
	"GET /api/v1/admin/property/owners",
	"GET /api/v1/admin/property/owners/{id}",
	"GET /api/v1/admin/property/owners/{id}/suggestions",
	"GET /api/v1/admin/property/queue",
	"GET /api/v1/admin/questionnaires/{id}/export/{format}",
	"GET /api/v1/admin/questionnaires/{id}/results",
	"GET /api/v1/admin/users",
	"GET /api/v1/admin/users/{id}",
	"GET /api/v1/admin/users/{id}/penalties",
}

// TestMaskedOwnerNameKept: an owner party named by a phone shows masked to a property manager without
// people.contacts; their edit form sends the masked name back with the notes, and the stored name stays.
func TestMaskedOwnerNameKept(t *testing.T) {
	e := routeEnv(t)
	f := seedLeaks(t, e)
	_, tok := e.holder("+380500000111", e.withRole("property", domain.PermPropertyManage))
	path := "/api/v1/admin/property/owners/" + itoa(f.phoneOwner)
	r := e.do("GET", path, nil, tok, "")
	shown, _ := r.json()["owner"].(map[string]any)["name"].(string)
	if r.Code != 200 || shown != domain.MaskPhone(leakyPhone2) {
		t.Fatalf("owner = %d %s", r.Code, r.Body)
	}
	if r := e.do("PATCH", path, map[string]any{"kind": "person", "name": shown, "notes": "called"}, tok, ""); r.Code != 200 {
		t.Fatalf("edit = %d %s", r.Code, r.Body)
	}
	o, _, _, err := e.api.Property.OwnerCard(ctx, f.phoneOwner)
	if err != nil || o.Name != leakyPhone2 || o.Notes != "called" {
		t.Errorf("stored owner = %+v, %v", o, err)
	}
	// A real new name is taken.
	if r := e.do("PATCH", path, map[string]any{"name": "Olena Koval"}, tok, ""); r.Code != 200 {
		t.Fatalf("rename = %d %s", r.Code, r.Body)
	}
	if o, _, _, _ := e.api.Property.OwnerCard(ctx, f.phoneOwner); o.Name != "Olena Koval" {
		t.Errorf("renamed owner = %+v", o)
	}
}

// TestPenaltiesKeepMessengerID (spec §5.4, the exception): penalties act on chat members by their messenger id, so a
// holder of penalties.manage alone sees it on the penalties list, a penalty, a person's page and the search hits; the
// username stays hidden. Issued from such a hit (no username sent), the penalty still keeps the account's username.
func TestPenaltiesKeepMessengerID(t *testing.T) {
	e := routeEnv(t)
	f := seedLeaks(t, e)
	if err := e.r.Penalties.SeeMember(ctx, domain.SeenMember{ChatID: 1, Messenger: "telegram", ExternalUserID: leakyExternal,
		Name: "Seen Leaky", Username: leakyUsername, LastSeenAt: e.now}); err != nil {
		t.Fatal(err)
	}
	_, tok := e.holder("+380500000301", e.withRole("moderator", domain.PermPenaltiesManage))
	for _, path := range []string{
		"/api/v1/admin/penalties",
		"/api/v1/admin/penalties/" + itoa(f.penalty),
		"/api/v1/admin/penalties/people/telegram/" + leakyExternal,
		"/api/v1/admin/users/" + itoa(f.person.ID) + "/penalties",
		"/api/v1/admin/penalties/appeals",
		"/api/v1/admin/penalties/people?q=" + url.QueryEscape("Seen Leaky"),
	} {
		r := e.do("GET", path, nil, tok, "")
		body := r.Body.String()
		if r.Code != 200 || !strings.Contains(body, `"externalId":"`+leakyExternal+`"`) || strings.Contains(body, leakyUsername) {
			t.Errorf("%s = %d %s", path, r.Code, body)
		}
	}

	// Issued from the search hit: the hit has no username, the stored penalty has the account's.
	r := e.do("POST", "/api/v1/admin/penalties", map[string]any{"kind": "warning", "messenger": "telegram", "externalId": leakyExternal,
		"name": "Seen Leaky", "username": "", "chatIds": []int64{1}}, tok, "")
	if r.Code != 201 || !strings.Contains(r.Body.String(), `"externalId":"`+leakyExternal+`"`) || strings.Contains(r.Body.String(), leakyUsername) {
		t.Fatalf("issue = %d %s", r.Code, r.Body)
	}
	d, err := e.api.Penalties.Detail(ctx, int64(r.json()["id"].(float64)))
	if err != nil || d.UsernameSnapshot != leakyUsername {
		t.Errorf("stored username = %q, %v; want %q", d.UsernameSnapshot, err, leakyUsername)
	}
}

// TestPeopleSearchByPhoneNeedsContacts (R17): the people list and the penalties' people search find a person by
// their phone only for a viewer with people.contacts, so a search cannot tell whose a number is; by name, anyone.
func TestPeopleSearchByPhoneNeedsContacts(t *testing.T) {
	e := routeEnv(t)
	f := seedLeaks(t, e)
	_, viewer := e.holder("+380500000401", e.withRole("viewer", domain.PermPeopleView, domain.PermPenaltiesManage))
	_, trusted := e.holder("+380500000402", e.withRole("trusted", domain.PermPeopleView, domain.PermPenaltiesManage, domain.PermPeopleContacts))
	ids := func(tok, path string) []int64 {
		t.Helper()
		r := e.do("GET", path, nil, tok, "")
		if r.Code != 200 {
			t.Fatalf("%s = %d %s", path, r.Code, r.Body)
		}
		var out []int64
		for _, it := range r.json()["items"].([]any) {
			if id, ok := it.(map[string]any)["id"].(float64); ok {
				out = append(out, int64(id))
			} else if id, ok := it.(map[string]any)["userId"].(float64); ok {
				out = append(out, int64(id))
			}
		}
		return out
	}
	for _, path := range []string{"/api/v1/admin/users?q=501234567", "/api/v1/admin/penalties/people?q=501234567"} {
		if got := ids(trusted, path); !slices.Contains(got, f.person.ID) {
			t.Errorf("%s with people.contacts = %v, want the person %d", path, got, f.person.ID)
		}
		if got := ids(viewer, path); len(got) != 0 {
			t.Errorf("%s without people.contacts = %v, want nothing", path, got)
		}
	}
	// By name: the applicant "Leaky", for both.
	for _, tok := range []string{viewer, trusted} {
		if got := ids(tok, "/api/v1/admin/users?q=leaky"); !slices.Contains(got, f.applicant.ID) {
			t.Errorf("by name = %v, want the applicant %d", got, f.applicant.ID)
		}
	}
}
