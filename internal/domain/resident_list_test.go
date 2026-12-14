package domain_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestMaskPhone(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"+380501234567": "+380 50 ••• ••67",
		"+16502530000":  "+1 65•-•••-••00",
		"+442071838750": "+44 20 •••• ••50",
	} {
		if got := domain.MaskPhone(in); got != want {
			t.Errorf("MaskPhone(%s) = %q, want %q", in, got, want)
		}
	}
}

func listFile(lines ...string) []byte { return []byte(strings.Join(lines, "\n")) }

func (r *regEnv) importList(data []byte, dry bool) domain.ResidentListImport {
	r.t.Helper()
	res, err := r.users.ImportResidentList(ctx, data, dry, domain.Actor{UserID: &r.admin.ID})
	if err != nil {
		r.t.Fatal(err)
	}
	return res
}

func TestResidentListImport(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	file := listFile(
		"Телефон;Квартира;Статус;Примітка",
		"050 111 22 33;3;owner;перший",
		"12;4;;",                 // not a phone
		"+380501112244;999;;",    // no such premise
		"0501112233;кв. 3;;",     // the same phone and premise again
		"+380501112255;5;хтось;", // unknown status
		"+380501112266;;;",       // any premise
	)
	dry := r.importList(file, true)
	if dry.Added != 2 || dry.Errors != 3 || dry.Duplicates != 1 || len(dry.Lines) != 4 {
		t.Fatalf("dry = %+v", dry)
	}
	if rows, _ := r.r.ResidentList.All(ctx); len(rows) != 0 {
		t.Fatalf("a dry run stored %d rows", len(rows))
	}
	want := map[int]string{3: "phone", 4: "premise", 6: "status"}
	for _, l := range dry.Lines {
		if f, ok := want[l.Line]; ok && l.Errors[f] == "" {
			t.Errorf("line %d errors = %v, want %s", l.Line, l.Errors, f)
		}
	}
	res := r.importList(file, false)
	if res.Added != 2 {
		t.Fatalf("res = %+v", res)
	}
	rows, _ := r.r.ResidentList.All(ctx)
	if len(rows) != 2 || rows[0].PhoneMasked != "+380 50 ••• ••33" || rows[0].PremiseID == nil || *rows[0].PremiseID != r.apt(r.house, 3) ||
		rows[0].StatusID == nil || *rows[0].StatusID != r.owner.ID || rows[0].Note != "перший" || rows[1].PremiseID != nil {
		t.Fatalf("rows = %+v", rows)
	}
	for _, row := range rows {
		if strings.Contains(row.PhoneHash, "501112233") || strings.Contains(row.PhoneMasked, "11122") {
			t.Errorf("row keeps the number: %+v", row)
		}
	}
	// The same file again adds nothing.
	if again := r.importList(file, false); again.Added != 0 || again.Existing != 2 {
		t.Errorf("again = %+v", again)
	}
	if r.auditCount(domain.ActResidentListAdded) != 1 {
		t.Error("no audit entry")
	}
}

func TestResidentListPastedWithoutHeader(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	res := r.importList(listFile("+380501112233\t3", "+380501112244\t4\t\tсусід"), false)
	if res.Added != 2 || res.Errors != 0 {
		t.Fatalf("res = %+v", res)
	}
	if _, err := r.users.ImportResidentList(ctx, listFile("name;flat", "Ivan;3"), false, domain.Actor{}); err == nil {
		t.Error("a file without phones must be refused")
	}
}

// applyInBot shares the phone in the bot and sends the form with the link it gives, for premise n.
func (r *regEnv) applyInBot(external, phone string, n int) domain.User {
	r.t.Helper()
	tok := tokenOf(r.t, r.share(external, phone))
	a := r.application("")
	a.Token, a.PremiseID = tok, r.apt(r.house, n)
	if err := r.users.Apply(ctx, a, public); err != nil {
		r.t.Fatal(err)
	}
	u, err := r.r.Users.GetByPhone(ctx, phone)
	if err != nil {
		r.t.Fatal(err)
	}
	return u
}

func TestResidentListApprovesProvedApplication(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	r.importList(listFile("phone,premise", "+380501112233,3"), false)
	u := r.applyInBot("3001", "+380501112233", 3)
	if u.Status != domain.StatusActive {
		t.Fatalf("status = %s, want active", u.Status)
	}
	entries, _, _ := r.users.AuditLog(ctx, domain.AuditFilter{Actions: []string{domain.ActUserApproved}})
	if len(entries) != 1 || entries[0].Details["auto"] != domain.AutoApprovedByList || entries[0].ActorUserID != nil {
		t.Fatalf("audit = %+v", entries)
	}
	// Another premise than the list's waits for an admin.
	r.importList(listFile("phone,premise", "+380501112244,5"), false)
	v := r.applyInBot("3003", "+380501112244", 4)
	if v.Status != domain.StatusPendingApproval {
		t.Fatalf("status = %s, want pending", v.Status)
	}
	hints, err := r.users.ListHints(ctx, []domain.User{v})
	if err != nil || hints[v.ID] != domain.HintListDiffers {
		t.Errorf("hints = %v, %v", hints, err)
	}
}

func TestResidentListSiteApplicationWaitsForTelegram(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	r.importList(listFile("phone", "+380501112233"), false)
	if err := r.users.Apply(ctx, r.application("+380501112233"), public); err != nil {
		t.Fatal(err)
	}
	u, _ := r.r.Users.GetByPhone(ctx, "+380501112233")
	if u.Status != domain.StatusPendingApproval {
		t.Fatalf("a phone typed on the site must not be approved: %s", u.Status)
	}
	if hints, _ := r.users.ListHints(ctx, []domain.User{u}); hints[u.ID] != domain.HintListAuto {
		t.Errorf("hints = %v", hints)
	}
	// Without the hook the bot only links the application.
	if a := r.share("3001", "+380501112233"); a.Result != domain.PendingLinked {
		t.Fatalf("result = %s", a.Result)
	}
}

func TestResidentListApprovesWhenPhoneProvedInBot(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	r.auth.AutoApprove = r.users.AutoApproveLinked
	r.importList(listFile("phone", "+380501112233"), false)
	if err := r.users.Apply(ctx, r.application("+380501112233"), public); err != nil {
		t.Fatal(err)
	}
	a := r.share("3001", "+380501112233")
	if a.Result != domain.Activated || !a.AutoApproved || a.User.Status != domain.StatusActive {
		t.Fatalf("activation = %+v", a)
	}
}

func TestResidentListImportApprovesWaitingApplications(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	u := r.applyInBot("3001", "+380501112233", 3)
	if u.Status != domain.StatusPendingApproval {
		t.Fatalf("status = %s", u.Status)
	}
	file := listFile("phone;premise", "+380501112233;3")
	if dry := r.importList(file, true); dry.Approved != 1 {
		t.Fatalf("dry = %+v", dry)
	}
	if got, _ := r.r.Users.Get(ctx, u.ID); got.Status != domain.StatusPendingApproval {
		t.Fatal("a dry run approved")
	}
	if res := r.importList(file, false); res.Approved != 1 {
		t.Fatalf("res = %+v", res)
	}
	if got, _ := r.r.Users.Get(ctx, u.ID); got.Status != domain.StatusActive || got.ApprovedBy == nil || *got.ApprovedBy != r.admin.ID {
		t.Fatalf("user = %+v", got)
	}
}

func TestResidentListPage(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	r.importList(listFile("phone;premise;note", "+380501112233;3;a", "+380501112244;4;b", "+380501112255;;c"), false)
	r.applyInBot("3001", "+380501112233", 3) // approved
	r.applyInBot("3002", "+380501112244", 5) // differs: review
	p, err := r.users.ResidentList(ctx, domain.ResidentListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	if p.Total != 3 || p.Counts[domain.ListRegistered] != 1 || p.Counts[domain.ListReview] != 1 || p.Counts[domain.ListWaiting] != 1 {
		t.Fatalf("page = %+v", p)
	}
	if p.Entries[0].Row.Note != "c" || p.Entries[2].User == nil || p.Entries[2].Premise == nil {
		t.Errorf("entries = %+v", p.Entries)
	}
	byPhone, _ := r.users.ResidentList(ctx, domain.ResidentListFilter{Query: "050 111 22 44"})
	if byPhone.Total != 1 || byPhone.Entries[0].Row.Note != "b" {
		t.Errorf("by phone = %+v", byPhone)
	}
	waiting, _ := r.users.ResidentList(ctx, domain.ResidentListFilter{State: domain.ListWaiting})
	if waiting.Total != 1 {
		t.Errorf("waiting = %+v", waiting)
	}
	n, err := r.users.DeleteResidentList(ctx, []int64{p.Entries[0].Row.ID}, false, domain.Actor{UserID: &r.admin.ID})
	if err != nil || n != 1 {
		t.Fatalf("delete = %d, %v", n, err)
	}
	if n, _ := r.users.DeleteResidentList(ctx, nil, true, domain.Actor{UserID: &r.admin.ID}); n != 2 {
		t.Errorf("clear = %d", n)
	}
}

func TestApplicationSettingsCap(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	if st, _ := r.users.ApplicationSettings(ctx); st.PendingCap != 200 {
		t.Fatalf("default cap = %d", st.PendingCap)
	}
	if _, err := r.users.SaveApplicationSettings(ctx, domain.ApplicationSettings{PendingCap: 5}, domain.Actor{}); err == nil {
		t.Fatal("a cap under the minimum must be refused")
	}
	if _, err := r.users.SaveApplicationSettings(ctx, domain.ApplicationSettings{PendingCap: 10}, domain.Actor{UserID: &r.admin.ID}); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		phone := "+38050100000" + string(rune('0'+i))
		if err := r.users.Apply(ctx, r.application(phone), domain.Actor{IP: phone}); err != nil {
			t.Fatal(err)
		}
	}
	if err := r.users.Apply(ctx, r.application("+380502000000"), domain.Actor{IP: "x"}); !errors.Is(err, domain.ErrTryLater) {
		t.Fatalf("over the cap err = %v", err)
	}
	// A phone on the list that Telegram proved is let through, and approved.
	r.importList(listFile("phone", "+380502000001"), false)
	if u := r.applyInBot("3001", "+380502000001", 3); u.Status != domain.StatusActive {
		t.Errorf("listed status = %s", u.Status)
	}
}

func TestApproveMany(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	var ids []int64
	for _, phone := range []string{"+380501112233", "+380501112244"} {
		if err := r.users.Apply(ctx, r.application(phone), domain.Actor{IP: phone}); err != nil {
			t.Fatal(err)
		}
		u, _ := r.r.Users.GetByPhone(ctx, phone)
		ids = append(ids, u.ID)
	}
	n, failed, err := r.users.ApproveMany(ctx, append(ids, r.admin.ID), domain.Actor{UserID: &r.admin.ID})
	if err != nil || n != 2 || len(failed) != 1 || failed[0] != r.admin.ID {
		t.Fatalf("approved %d, failed %v, err %v", n, failed, err)
	}
}

// activatedEvents records the user.activated events the user service hands to the modules, as "<user> <resident>".
func (r *regEnv) activatedEvents() *[]string {
	var events []string
	r.users.Events = func(_ context.Context, topic string, p map[string]any) {
		if topic == domain.UserActivatedTopic {
			events = append(events, fmt.Sprintf("%v %v", p["user"], p["resident"]))
		}
	}
	return &events
}

// An application the resident list approves in the bot makes an active resident: a live module that invites
// residents to the house group hears resident: true, read from the stored person with the premises just written.
func TestResidentListApprovalTellsModulesResident(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	events := r.activatedEvents()
	r.importList(listFile("phone,premise", "+380501112233,3"), false)
	u := r.applyInBot("3001", "+380501112233", 3)
	if !u.Resident() {
		t.Fatalf("user = %+v, want an active resident", u)
	}
	if want := fmt.Sprintf("%d true", u.ID); len(*events) != 1 || (*events)[0] != want {
		t.Errorf("events = %v, want [%s]", *events, want)
	}
}

// Someone who moved out applies again in the bot and the resident list approves them: resident: true, though the
// account was read before its new premises were written.
func TestResidentListReapplyTellsModulesResident(t *testing.T) {
	t.Parallel()
	r := newRegEnv(t)
	r.importList(listFile("phone,premise", "+380501112233,3"), false)
	u := r.applyInBot("3001", "+380501112233", 3)
	r.must(r.users.MoveOut(ctx, u.ID, domain.MoveOutInput{}, actor(r.admin)))
	if got := r.get(u.ID); got.HasResidency || !got.MayReapply() {
		t.Fatalf("moved out = %+v", got)
	}
	events := r.activatedEvents()
	again := r.applyInBot("3001", "+380501112233", 3)
	if again.ID != u.ID || !again.Resident() {
		t.Fatalf("applied again = %+v, want the same account, an active resident", again)
	}
	if want := fmt.Sprintf("%d true", u.ID); len(*events) != 1 || (*events)[0] != want {
		t.Errorf("events = %v, want [%s]", *events, want)
	}
}
