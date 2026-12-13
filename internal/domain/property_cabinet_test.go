package domain_test

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/i18n"
	"github.com/igorrius/homelander-bot/internal/ratelimit"
	"github.com/igorrius/homelander-bot/locales"
)

// resident makes an active user living in flats ns of the test house.
func (p *propEnv) resident(phone, first, last string, ns ...int) domain.User {
	p.t.Helper()
	u := p.mkUser(phone, func(u *domain.User) { u.FirstName, u.LastName = first, last })
	for _, n := range ns {
		p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: p.apt(p.house, n), StatusID: p.owner.ID}))
	}
	return p.get(u.ID) // loaded again: IsResident comes from the residencies
}

func files(data ...[]byte) []domain.SubmissionFile {
	out := make([]domain.SubmissionFile, len(data))
	for i, d := range data {
		out[i] = domain.SubmissionFile{Name: "scan-" + string(rune('a'+i)) + ".pdf", Data: d}
	}
	return out
}

func ownerSubmission(premise int64, share domain.Share, fs ...[]byte) domain.SubmissionInput {
	return domain.SubmissionInput{PremiseID: premise, Kind: domain.SubmitOwnership, Share: &share, ValidFrom: ptrOf("2021-04-05"),
		DocumentKind: domain.DocExtract, Files: files(fs...)}
}

func (p *propEnv) auditActor(action string) int64 {
	var id int64
	_ = p.db.QueryRow(`SELECT coalesce(actor_user_id, 0) FROM audit_log WHERE action = ? ORDER BY id DESC LIMIT 1`, action).Scan(&id)
	return id
}

func TestSubmitOwnership(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1)
	rec, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 2}, pdfBytes, pngBytes), actor(u))
	p.must(err)
	o := rec.Ownership
	if o == nil || o.State != domain.StatePending || o.Source != domain.RecordFromCabinet || *o.CreatedBy != u.ID || len(o.DocumentIDs) != 2 {
		t.Fatalf("record = %+v", rec)
	}
	owner, _, _, err := p.s.OwnerCard(ctx, o.OwnerID)
	if err != nil || owner.UserID == nil || *owner.UserID != u.ID || owner.Name != "Olena Demo" || owner.Kind != domain.OwnerPerson {
		t.Fatalf("owner = %+v, %v", owner, err)
	}
	for _, act := range []string{domain.ActOwnerCreated, domain.ActOwnershipCreated, domain.ActDocumentUploaded} {
		if p.auditActor(act) != u.ID {
			t.Errorf("%s not audited with the resident as actor", act)
		}
	}
	if p.auditCount(domain.ActDocumentUploaded) != 2 {
		t.Errorf("uploads audited = %d", p.auditCount(domain.ActDocumentUploaded))
	}
	q, _, err := p.s.Queue(ctx, domain.QueueFilter{Limit: 10})
	if err != nil || len(q) != 1 || q[0].Ownership.ID != o.ID || len(q[0].Documents) != 2 {
		t.Fatalf("queue = %+v, %v", q, err)
	}
}

func TestSubmitReusesParty(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1, 2)
	party, err := p.s.CreateOwner(ctx, domain.OwnerInput{Name: ptrOf("Olena P. Demo"), UserID: &u.ID}, p.a)
	p.must(err)
	rec, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 2), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(u))
	p.must(err)
	if rec.Ownership.OwnerID != party.ID || p.auditCount(domain.ActOwnerCreated) != 1 {
		t.Fatalf("owner = %d, want the linked party %d", rec.Ownership.OwnerID, party.ID)
	}
}

func TestSubmitPOAMatchesGrantor(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1)
	known := p.own(1, "Ivan Sample", domain.Share{Num: 1, Den: 1}, "2010-01-01")
	in := domain.SubmissionInput{PremiseID: p.apt(p.house, 1), Kind: domain.SubmitPOA, Grantor: "  ivan   SAMPLE ", Scope: "Voting at meetings",
		ValidFrom: ptrOf("2025-01-01"), ValidTo: ptrOf("2027-12-31"), Files: files(pdfBytes)}
	rec, err := p.s.Submit(ctx, u.ID, in, actor(u))
	p.must(err)
	poa := rec.POA
	if poa == nil || poa.OwnerID != known.OwnerID || poa.RepUserID == nil || *poa.RepUserID != u.ID || poa.Source != domain.RecordFromCabinet ||
		*poa.ValidTo != "2027-12-31" || rec.OwnerName != "Ivan Sample" {
		t.Fatalf("poa = %+v", rec)
	}
	d, err := p.r.Property.Document(ctx, poa.DocumentIDs[0])
	if err != nil || d.Kind != domain.DocPOA {
		t.Fatalf("document = %+v, %v", d, err)
	}
	// Nobody of that name on the premise: a new party, not linked to anyone; no ownership record needed.
	p.must(p.s.Withdraw(ctx, u.ID, domain.SubmitPOA, poa.ID, actor(u)))
	in.Grantor = "Nobody Known"
	rec, err = p.s.Submit(ctx, u.ID, in, actor(u))
	p.must(err)
	owner, _, _, _ := p.s.OwnerCard(ctx, rec.POA.OwnerID)
	if owner.ID == known.OwnerID || owner.Name != "Nobody Known" || owner.UserID != nil {
		t.Fatalf("new grantor = %+v", owner)
	}
	items, _, _ := p.s.Queue(ctx, domain.QueueFilter{Limit: 10})
	for _, it := range items {
		if it.POA != nil && it.POA.ID == rec.POA.ID && it.GrantorOwns {
			t.Error("a grantor without an ownership record is not flagged")
		}
	}
}

func TestSubmitChecks(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1, 2)
	a := actor(u)
	one := domain.Share{Num: 1, Den: 1}
	cases := []struct {
		name         string
		in           domain.SubmissionInput
		field, value string
	}{
		{"not their premise", ownerSubmission(p.apt(p.house, 5), one, pdfBytes), "premiseId", "not_yours"},
		{"no files", ownerSubmission(p.apt(p.house, 1), one), "files", "required"},
		{"six files", ownerSubmission(p.apt(p.house, 1), one, pdfBytes, pdfBytes, pdfBytes, pdfBytes, pdfBytes, pdfBytes), "files", "too_many"},
		{"text file", ownerSubmission(p.apt(p.house, 1), one, []byte("hello, world")), "files", "type"},
		{"too big", ownerSubmission(p.apt(p.house, 1), one, append(append([]byte{}, pdfBytes...), make([]byte, domain.MaxDocumentSize)...)), "files", "size"},
		{"bad share", ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 3, Den: 2}, pdfBytes), "share", "invalid"},
		{"no grantor", domain.SubmissionInput{PremiseID: p.apt(p.house, 1), Kind: domain.SubmitPOA, Scope: "x", ValidFrom: ptrOf("2025-01-01"),
			Files: files(pdfBytes)}, "grantor", "required"},
		{"bad kind", domain.SubmissionInput{PremiseID: p.apt(p.house, 1), Kind: "deed", Files: files(pdfBytes)}, "kind", "invalid"},
	}
	for _, c := range cases {
		if _, err := p.s.Submit(ctx, u.ID, c.in, a); !field(err, c.field, c.value) {
			t.Errorf("%s: %v, want %s: %s", c.name, err, c.field, c.value)
		}
	}
	if docs, _ := p.r.Property.DocumentsByPremise(ctx, p.apt(p.house, 1)); len(docs) != 0 {
		t.Fatalf("refused submissions left documents: %d", len(docs))
	}
	_, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), one, pdfBytes), a)
	p.must(err)
	if _, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), one, pdfBytes), a); !field(err, "submission", "already_pending") {
		t.Errorf("second pending = %v", err)
	}
	// An admin verified their ownership of flat 2: nothing to submit there.
	o := p.verified(2, "Olena Demo", one, "2015-01-01")
	_, err = p.s.UpdateOwner(ctx, o.OwnerID, domain.OwnerInput{UserID: &u.ID}, p.a)
	p.must(err)
	if _, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 2), one, pdfBytes), a); !field(err, "submission", "already_verified") {
		t.Errorf("over a verified ownership = %v", err)
	}
	blocked := p.resident("+380500000002", "Disabled", "User", 3)
	blocked.Status = domain.StatusDisabled
	p.must(p.r.Users.Update(ctx, &blocked))
	if _, err := p.s.Submit(ctx, blocked.ID, ownerSubmission(p.apt(p.house, 3), one, pdfBytes), actor(blocked)); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("disabled user = %v", err)
	}
}

func TestSubmitPendingCap(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	ns := []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	u := p.resident("+380500000001", "Olena", "Demo", ns...)
	extra := p.mkPremise(p.house.ID, "11", domain.PremiseApartment, nil)
	p.must(p.r.Residencies.Create(ctx, &domain.Residency{UserID: u.ID, PremiseID: extra.ID, StatusID: p.owner.ID}))
	for _, n := range ns {
		_, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, n), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(u))
		p.must(err)
	}
	if _, err := p.s.Submit(ctx, u.ID, ownerSubmission(extra.ID, domain.Share{Num: 1, Den: 1}, pdfBytes), actor(u)); !field(err, "submission", "too_many_pending") {
		t.Fatalf("11th pending = %v", err)
	}
}

func TestSubmitRollsBackFiles(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1)
	// The last file is fine by its bytes but the record is refused late (a bad date): nothing may stay.
	in := ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 1}, pdfBytes, pngBytes)
	in.ValidFrom = ptrOf("2021-02-30")
	if _, err := p.s.Submit(ctx, u.ID, in, actor(u)); !field(err, "validFrom", "invalid") {
		t.Fatalf("bad date = %v", err)
	}
	if docs, _ := p.r.Property.DocumentsByPremise(ctx, p.apt(p.house, 1)); len(docs) != 0 {
		t.Errorf("documents left: %d", len(docs))
	}
	if owners, _ := p.r.Property.OwnersByUser(ctx, u.ID); len(owners) != 0 {
		t.Errorf("owner party left: %+v", owners)
	}
	if left, _ := os.ReadDir(p.dir); len(left) != 0 {
		t.Errorf("files left in the store: %d", len(left))
	}
}

func TestSubmitRateLimit(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	p.s.Limits = ratelimit.New(p.clock.Now)
	ns := []int{1, 2, 3, 4, 5, 6}
	u := p.resident("+380500000001", "Olena", "Demo", ns...)
	for i, n := range ns {
		_, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, n), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(u))
		if i < 5 {
			p.must(err)
		} else if !errors.Is(err, domain.ErrRateLimited) {
			t.Fatalf("6th within an hour = %v", err)
		}
	}
	p.clock.Advance(61 * time.Minute)
	_, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 6), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(u))
	p.must(err)
}

func TestMineHidesOthers(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1, 2)
	neighbour := p.resident("+380500000002", "Ivan", "Sample", 1)
	half := domain.Share{Num: 1, Den: 2}
	mine := p.verified(1, "Olena Demo", half, "2015-01-01")
	_, err := p.s.UpdateOwner(ctx, mine.OwnerID, domain.OwnerInput{UserID: &u.ID}, p.a)
	p.must(err)
	p.own(1, "Other Person", half, "2015-01-01")
	rejected := p.own(1, "Third Person", half, "2015-01-01")
	_, err = p.s.RejectOwnership(ctx, rejected.ID, "not in the papers", p.a)
	p.must(err)
	got, err := p.s.Mine(ctx, u.ID)
	p.must(err)
	if len(got) != 2 || got[0].PremiseID != p.apt(p.house, 1) || !got[0].Resident || len(got[0].Records) != 1 || got[0].Records[0].Ownership.ID != mine.ID {
		t.Fatalf("mine = %+v", got)
	}
	if s := got[0].Summary; s == nil || s.Verified != 1 || s.Total != 2 {
		t.Fatalf("summary = %+v", s)
	}
	if got[1].PremiseID != p.apt(p.house, 2) || len(got[1].Records) != 0 || got[1].Summary != nil {
		t.Fatalf("flat 2 = %+v", got[1])
	}
	// The neighbour lives in flat 1 but owns nothing on record: no records, no summary.
	nb, err := p.s.Mine(ctx, neighbour.ID)
	p.must(err)
	if len(nb) != 1 || len(nb[0].Records) != 0 || nb[0].Summary != nil {
		t.Fatalf("neighbour = %+v", nb)
	}
	// A pending submission of their own does not open the summary either.
	_, err = p.s.Submit(ctx, neighbour.ID, ownerSubmission(p.apt(p.house, 1), half, pdfBytes), actor(neighbour))
	p.must(err)
	nb, _ = p.s.Mine(ctx, neighbour.ID)
	if len(nb[0].Records) != 1 || nb[0].Summary != nil || !nb[0].Records[0].Withdrawable {
		t.Fatalf("neighbour after submitting = %+v", nb)
	}
	for _, r := range nb[0].Records {
		if strings.Contains(r.OwnerName, "Olena") || strings.Contains(r.OwnerName, "Other") {
			t.Fatalf("another owner's name leaked: %+v", r)
		}
	}
}

func TestMineListsRecordsOutsideResidencies(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1)
	o := p.verified(7, "Olena Demo", domain.Share{Num: 1, Den: 1}, "2015-01-01")
	_, err := p.s.UpdateOwner(ctx, o.OwnerID, domain.OwnerInput{UserID: &u.ID}, p.a)
	p.must(err)
	got, err := p.s.Mine(ctx, u.ID)
	p.must(err)
	if len(got) != 2 || got[1].PremiseID != p.apt(p.house, 7) || got[1].Resident || got[1].Records[0].Withdrawable {
		t.Fatalf("mine = %+v", got)
	}
}

func TestWithdraw(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1)
	other := p.resident("+380500000002", "Ivan", "Sample", 1)
	rec, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 2}, pdfBytes), actor(u))
	p.must(err)
	id := rec.Ownership.ID
	if err := p.s.Withdraw(ctx, other.ID, domain.SubmitOwnership, id, actor(other)); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("someone else's = %v", err)
	}
	p.must(p.s.Withdraw(ctx, u.ID, domain.SubmitOwnership, id, actor(u)))
	if _, err := p.r.Property.Ownership(ctx, id); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("still there: %v", err)
	}
	if p.auditActor(domain.ActOwnershipWithdrawn) != u.ID {
		t.Error("withdrawal not audited with the resident")
	}
	docs, _ := p.r.Property.DocumentsByPremise(ctx, p.apt(p.house, 1))
	if len(docs) != 1 || docs[0].Deleted() || len(docs[0].OwnershipIDs) != 0 {
		t.Fatalf("document after withdrawal = %+v", docs)
	}
	// Checked records and records an admin entered cannot be withdrawn.
	rec, err = p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 2}, pdfBytes), actor(u))
	p.must(err)
	_, err = p.s.RejectOwnership(ctx, rec.Ownership.ID, "unreadable", p.a)
	p.must(err)
	if err := p.s.Withdraw(ctx, u.ID, domain.SubmitOwnership, rec.Ownership.ID, actor(u)); !field(err, "record", "not_pending") {
		t.Errorf("rejected = %v", err)
	}
	adm := p.own(1, "Olena Demo", domain.Share{Num: 1, Den: 2}, "2015-01-01")
	_, err = p.s.UpdateOwner(ctx, adm.OwnerID, domain.OwnerInput{UserID: &u.ID}, p.a)
	p.must(err)
	if err := p.s.Withdraw(ctx, u.ID, domain.SubmitOwnership, adm.ID, actor(u)); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("admin-entered = %v", err)
	}
}

func TestSubmitModuleOff(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1)
	_, err := p.mods.SetEnabled(ctx, domain.PropertyCode, false, p.a)
	p.must(err)
	if _, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(u)); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("Submit = %v", err)
	}
	if _, err := p.s.Mine(ctx, u.ID); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("Mine = %v", err)
	}
	if err := p.s.Withdraw(ctx, u.ID, domain.SubmitOwnership, 1, actor(u)); !errors.Is(err, domain.ErrModuleOff) {
		t.Errorf("Withdraw = %v", err)
	}
}

// failingStore fails the nth Put.
type failingStore struct {
	domain.DocumentStore
	puts, failOn int
}

func (f *failingStore) Put(name string, data []byte) error {
	f.puts++
	if f.puts == f.failOn {
		return errors.New("disk full")
	}
	return f.DocumentStore.Put(name, data)
}

func TestSubmitRollsBackHalfway(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	u := p.resident("+380500000001", "Olena", "Demo", 1)
	p.s.Store = &failingStore{DocumentStore: p.s.Store, failOn: 2}
	if _, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 1}, pdfBytes, pngBytes), actor(u)); err == nil {
		t.Fatal("no error")
	}
	if left, _ := os.ReadDir(p.dir); len(left) != 0 {
		t.Errorf("files left in the store: %d", len(left))
	}
	if docs, _ := p.r.Property.DocumentsByPremise(ctx, p.apt(p.house, 1)); len(docs) != 0 {
		t.Errorf("documents left: %d", len(docs))
	}
	if owners, _ := p.r.Property.OwnersByUser(ctx, u.ID); len(owners) != 0 {
		t.Errorf("owner party left: %+v", owners)
	}
	if n := p.auditCount(domain.ActOwnershipCreated); n != 0 {
		t.Errorf("audit kept %d ownership.created", n)
	}
}

// withNotifier gives the service a notifier and translations (site default uk).
func (p *propEnv) withNotifier() {
	p.t.Helper()
	tr, err := i18n.New(locales.FS, "uk", []string{"uk", "en"})
	p.must(err)
	p.s.I18n, p.s.PublicURL = tr, "https://example.com"
	p.s.DefaultLocale = func(context.Context) string { return "uk" }
	p.s.Notifier = &domain.Notifier{R: p.r, Now: p.clock.Now, I18n: tr, DefaultLocale: p.s.DefaultLocale}
}

// outbox returns the text of every queued message to the user's chat, oldest first.
func (p *propEnv) outbox(chat string) []string {
	p.t.Helper()
	rows, err := p.db.Query(`SELECT id FROM outbox ORDER BY id`)
	p.must(err)
	var ids []int64
	for rows.Next() {
		var id int64
		p.must(rows.Scan(&id))
		ids = append(ids, id)
	}
	p.must(rows.Close())
	var out []string
	for _, id := range ids {
		it, err := p.r.Outbox.Get(ctx, id)
		p.must(err)
		if it.To.ChatID == chat {
			out = append(out, it.Msg.Text)
		}
	}
	return out
}

func TestNotifyOnCheck(t *testing.T) {
	t.Parallel()
	p := newProp(t)
	p.withNotifier()
	u := p.resident("+380500000001", "Olena", "Demo", 1, 2)
	p.link(u, "7001")
	en := p.resident("+380500000002", "Ivan", "Sample", 3)
	en.Locale = "en"
	p.must(p.r.Users.Update(ctx, &en))
	p.link(en, "7002")
	quiet := p.resident("+380500000003", "No", "Messenger", 4)

	rec, err := p.s.Submit(ctx, u.ID, ownerSubmission(p.apt(p.house, 1), domain.Share{Num: 1, Den: 2}, pdfBytes), actor(u))
	p.must(err)
	_, err = p.s.VerifyOwnership(ctx, rec.Ownership.ID, p.a)
	p.must(err)
	rec, err = p.s.Submit(ctx, u.ID, domain.SubmissionInput{PremiseID: p.apt(p.house, 2), Kind: domain.SubmitPOA, Grantor: "Ivan Owner",
		Scope: "Голосування", ValidFrom: ptrOf("2025-01-01"), Files: files(pdfBytes)}, actor(u))
	p.must(err)
	_, err = p.s.RejectPOA(ctx, rec.POA.ID, "Скан нечитабельний", p.a)
	p.must(err)
	got := p.outbox("7001")
	if len(got) != 2 || !strings.Contains(got[0], "кв. 1") || !strings.Contains(got[0], "перевірено") ||
		!strings.Contains(got[1], "Скан нечитабельний") || !strings.Contains(got[1], "кв. 2") {
		t.Fatalf("messages = %q", got)
	}

	rec, err = p.s.Submit(ctx, en.ID, ownerSubmission(p.apt(p.house, 3), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(en))
	p.must(err)
	_, err = p.s.RejectOwnership(ctx, rec.Ownership.ID, "Wrong share", p.a)
	p.must(err)
	if got := p.outbox("7002"); len(got) != 1 || !strings.Contains(got[0], "Wrong share") || !strings.Contains(got[0], "apt 3") {
		t.Fatalf("english = %q", got)
	}

	// No messenger: the check goes through, nothing is queued.
	rec, err = p.s.Submit(ctx, quiet.ID, ownerSubmission(p.apt(p.house, 4), domain.Share{Num: 1, Den: 1}, pdfBytes), actor(quiet))
	p.must(err)
	_, err = p.s.VerifyOwnership(ctx, rec.Ownership.ID, p.a)
	p.must(err)

	// A record an admin entered: nobody is told.
	before := len(p.outbox("7001"))
	o := p.own(5, "Olena Demo", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err = p.s.RejectOwnership(ctx, o.ID, "no papers", p.a)
	p.must(err)
	if len(p.outbox("7001")) != before {
		t.Error("an admin-entered record notified someone")
	}
}
