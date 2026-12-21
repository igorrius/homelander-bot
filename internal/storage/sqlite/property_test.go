package sqlite_test

import (
	"slices"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

func (c catalog) property() sqlite.Property { return sqlite.Property{DB: c.premises.DB} }

func (c catalog) owner(t *testing.T, name string) domain.Owner {
	t.Helper()
	o := domain.Owner{Kind: domain.OwnerPerson, Name: name}
	if err := c.property().CreateOwner(ctx, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func (c catalog) ownership(t *testing.T, premise, owner int64, share domain.Share, from string, state domain.RecordState) domain.Ownership {
	t.Helper()
	o := domain.Ownership{PremiseID: premise, OwnerID: owner, Share: share, ValidFrom: from}
	o.State = state
	if err := c.property().CreateOwnership(ctx, &o); err != nil {
		t.Fatal(err)
	}
	return o
}

func (c catalog) document(t *testing.T, premise int64) domain.Document {
	t.Helper()
	f := domain.StoredFile{Owner: domain.FileOwnerProperty, FileName: "a.pdf", ContentType: "application/pdf", Size: 10,
		SHA256: "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", UploadedAt: time.Now()}
	f.AttachedAt = &f.UploadedAt
	files := sqlite.Files{DB: c.users.DB}
	if err := files.CreateFile(ctx, &f); err != nil {
		t.Fatal(err)
	}
	if err := files.SetFileStoredName(ctx, f.ID, domain.StoredFileName(f)); err != nil {
		t.Fatal(err)
	}
	d := domain.Document{PremiseID: premise, Kind: domain.DocExtract, FileID: f.ID}
	if err := c.property().CreateDocument(ctx, &d); err != nil {
		t.Fatal(err)
	}
	d, err := c.property().Document(ctx, d.ID)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestOwnerRoundTrip(t *testing.T) {
	c := newCatalog(t)
	u := mkUser(t, c.users, "+380500000001", "Olena", "Demo")
	o := domain.Owner{Kind: domain.OwnerOrganisation, Name: "Demo Market", UserID: &u.ID, Notes: "shop"}
	if err := c.property().CreateOwner(ctx, &o); err != nil {
		t.Fatal(err)
	}
	h := c.house(t, "A", 1, 2)
	c.ownership(t, c.apt(t, h, 1).ID, o.ID, domain.Share{Num: 1, Den: 1}, "2020-01-01", domain.StatePending)
	got, err := c.property().Owner(ctx, o.ID)
	if err != nil || got.Name != "Demo Market" || got.Kind != domain.OwnerOrganisation || *got.UserID != u.ID || got.Premises != 1 {
		t.Fatalf("Owner = %+v, %v", got, err)
	}
	c.owner(t, "Ivan Sample")
	list, total, err := c.property().Owners(ctx, domain.OwnerFilter{Query: "market", Limit: 10})
	if err != nil || total != 1 || list[0].ID != o.ID {
		t.Fatalf("Owners = %+v, %d, %v", list, total, err)
	}
	got.Name, got.UserID = "Demo Market LLC", nil
	if err := c.property().UpdateOwner(ctx, &got); err != nil {
		t.Fatal(err)
	}
	again, _ := c.property().Owner(ctx, o.ID)
	if again.Name != "Demo Market LLC" || again.UserID != nil {
		t.Errorf("after update = %+v", again)
	}
}

func TestOwnershipRoundTripWithDocuments(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 2)
	p := c.apt(t, h, 1)
	o := c.owner(t, "Ivan Sample")
	rec := c.ownership(t, p.ID, o.ID, domain.Share{Num: 1, Den: 3}, "2020-01-01", domain.StatePending)
	d1, d2 := c.document(t, p.ID), c.document(t, p.ID)
	for _, d := range []domain.Document{d1, d2, d1} {
		if err := c.property().Link(ctx, d.ID, &rec.ID, nil); err != nil {
			t.Fatal(err)
		}
	}
	got, err := c.property().Ownership(ctx, rec.ID)
	if err != nil || got.Share != (domain.Share{Num: 1, Den: 3}) || !slices.Equal(sorted(got.DocumentIDs), []int64{d1.ID, d2.ID}) {
		t.Fatalf("Ownership = %+v, %v", got, err)
	}
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	to := "2024-05-10"
	got.ValidTo, got.State, got.VerifiedAt, got.VerifiedBy = &to, domain.StateVerified, &at, nil
	if err := c.property().UpdateOwnership(ctx, &got); err != nil {
		t.Fatal(err)
	}
	again, _ := c.property().Ownership(ctx, rec.ID)
	if *again.ValidTo != to || again.State != domain.StateVerified || !again.VerifiedAt.Equal(at) {
		t.Errorf("after update = %+v", again)
	}
	if err := c.property().Unlink(ctx, d1.ID, &rec.ID, nil); err != nil {
		t.Fatal(err)
	}
	doc, _ := c.property().Document(ctx, d1.ID)
	if len(doc.OwnershipIDs) != 0 {
		t.Errorf("unlinked document = %+v", doc)
	}
	doc2, _ := c.property().Document(ctx, d2.ID)
	if !slices.Equal(doc2.OwnershipIDs, []int64{rec.ID}) {
		t.Errorf("linked document = %+v", doc2)
	}
	if err := c.property().DeleteOwnership(ctx, rec.ID); err != nil {
		t.Fatal(err)
	}
	doc2, _ = c.property().Document(ctx, d2.ID)
	if len(doc2.OwnershipIDs) != 0 {
		t.Errorf("links stay after the record went: %+v", doc2)
	}
}

func sorted(ids []int64) []int64 { s := slices.Clone(ids); slices.Sort(s); return s }

func TestQueueNewestFirstAndHouseFilter(t *testing.T) {
	c := newCatalog(t)
	h1, h2 := c.house(t, "A", 1, 2), c.house(t, "B", 3, 4)
	common := c.premise(t, 0, "K-1", domain.PremiseTechnical, nil)
	o := c.owner(t, "Ivan Sample")
	a := c.ownership(t, c.apt(t, h1, 1).ID, o.ID, domain.Share{Num: 1, Den: 1}, "2020-01-01", domain.StatePending)
	b := c.ownership(t, c.apt(t, h2, 3).ID, o.ID, domain.Share{Num: 1, Den: 1}, "2020-01-01", domain.StatePending)
	c.ownership(t, c.apt(t, h2, 4).ID, o.ID, domain.Share{Num: 1, Den: 1}, "2020-01-01", domain.StateVerified)
	poa := domain.PowerOfAttorney{PremiseID: common.ID, OwnerID: o.ID, RepName: "Petro Sample", Scope: "voting", ValidFrom: "2025-01-01"}
	poa.State = domain.StatePending
	poa.CreatedAt = time.Now().Add(time.Hour)
	if err := c.property().CreatePOA(ctx, &poa); err != nil {
		t.Fatal(err)
	}
	all, total, err := c.property().Queue(ctx, domain.QueueFilter{Limit: 10})
	if err != nil || total != 3 || all[0].POA == nil || all[0].POA.ID != poa.ID {
		t.Fatalf("Queue = %+v, %d, %v", all, total, err)
	}
	one, total, _ := c.property().Queue(ctx, domain.QueueFilter{HouseID: &h2.ID, Limit: 10})
	if total != 1 || one[0].Ownership.ID != b.ID {
		t.Errorf("house B = %+v", one)
	}
	zero := int64(0)
	com, total, _ := c.property().Queue(ctx, domain.QueueFilter{HouseID: &zero, Limit: 10})
	if total != 1 || com[0].POA == nil {
		t.Errorf("community = %+v", com)
	}
	page, total, _ := c.property().Queue(ctx, domain.QueueFilter{Limit: 1, Offset: 2})
	if total != 3 || len(page) != 1 || page[0].Ownership == nil || page[0].Ownership.ID != a.ID {
		t.Errorf("last page = %+v", page)
	}
	if n, _ := c.property().PendingCount(ctx); n != 3 {
		t.Errorf("PendingCount = %d", n)
	}
	e := domain.Entrance{HouseID: h1.ID, Number: 1}
	if err := c.entrances().Create(ctx, &e); err != nil {
		t.Fatal(err)
	}
	if _, total, _ := c.property().Queue(ctx, domain.QueueFilter{EntranceID: &e.ID, Limit: 10}); total != 0 {
		t.Errorf("entrance without premises = %d", total)
	}
}

func TestPremiseStates(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 5)
	o := c.owner(t, "Ivan Sample")
	c.ownership(t, c.apt(t, h, 1).ID, o.ID, domain.Share{Num: 1, Den: 1}, "2020-01-01", domain.StateVerified)
	c.ownership(t, c.apt(t, h, 2).ID, o.ID, domain.Share{Num: 1, Den: 2}, "2020-01-01", domain.StateVerified)
	c.ownership(t, c.apt(t, h, 2).ID, o.ID, domain.Share{Num: 1, Den: 2}, "2020-01-01", domain.StatePending)
	c.ownership(t, c.apt(t, h, 3).ID, o.ID, domain.Share{Num: 1, Den: 1}, "2020-01-01", domain.StateRejected)
	closed := c.ownership(t, c.apt(t, h, 4).ID, o.ID, domain.Share{Num: 1, Den: 1}, "2020-01-01", domain.StateVerified)
	to := "2024-01-01"
	closed.ValidTo = &to
	if err := c.property().UpdateOwnership(ctx, &closed); err != nil {
		t.Fatal(err)
	}
	got, err := c.property().PremiseStates(ctx, &h.ID, "2026-01-01")
	want := map[int]domain.OwnershipState{1: domain.OwnershipVerified, 2: domain.OwnershipPending, 3: domain.OwnershipNone,
		4: domain.OwnershipNone, 5: domain.OwnershipNone}
	if err != nil || len(got) != 5 {
		t.Fatalf("PremiseStates = %v, %v", got, err)
	}
	for n, s := range want {
		if got[c.apt(t, h, n).ID] != s {
			t.Errorf("premise %d = %s, want %s", n, got[c.apt(t, h, n).ID], s)
		}
	}
	if old, _ := c.property().PremiseStates(ctx, &h.ID, "2023-06-01"); old[c.apt(t, h, 4).ID] != domain.OwnershipVerified {
		t.Errorf("before the sale = %v", old)
	}
}

func TestPendingBackupsHonoursNextAt(t *testing.T) {
	c := newCatalog(t)
	h := c.house(t, "A", 1, 1)
	p := c.apt(t, h, 1)
	d1, d2, d3 := c.document(t, p.ID), c.document(t, p.ID), c.document(t, p.ID)
	at := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	r, files := c.property(), sqlite.Files{DB: c.users.DB}
	if err := files.BackupFailed(ctx, d1.FileID, "S3 upload: boom", at.Add(time.Hour), true); err != nil {
		t.Fatal(err)
	}
	if err := files.BackupDone(ctx, d2.FileID, "s3", "homelander-doc-x.age", at); err != nil {
		t.Fatal(err)
	}
	got, err := files.PendingBackups(ctx, at, 10)
	if err != nil || len(got) != 1 || got[0].ID != d3.FileID {
		t.Fatalf("PendingBackups now = %+v, %v", got, err)
	}
	later, _ := files.PendingBackups(ctx, at.Add(2*time.Hour), 10)
	if len(later) != 2 {
		t.Errorf("later = %+v", later)
	}
	if err := r.MarkDocumentDeleted(ctx, d3.ID, nil, at, "wrong file"); err != nil {
		t.Fatal(err)
	}
	if again, _ := files.PendingBackups(ctx, at.Add(2*time.Hour), 10); len(again) != 1 || again[0].ID != d1.FileID || again[0].BackupAttempts != 1 {
		t.Errorf("after delete = %+v", again)
	}
	s, err := files.BackupStats(ctx)
	if err != nil || s.Total != 2 || s.BackedUp != 1 || s.Waiting != 1 || s.LastError != "S3 upload: boom" {
		t.Errorf("BackupStats = %+v, %v", s, err)
	}
	all, _ := files.AllFiles(ctx)
	if len(all) != 2 {
		t.Errorf("AllFiles = %d", len(all))
	}
	if d, _ := r.Document(ctx, d3.ID); !d.Deleted() || d.DeleteReason != "wrong file" {
		t.Errorf("deleted document = %+v", d)
	}
}

func TestRecordSourceAndUserQueries(t *testing.T) {
	c := newCatalog(t)
	u := mkUser(t, c.users, "+380500000001", "Olena", "Demo")
	other := mkUser(t, c.users, "+380500000002", "Ivan", "Sample")
	h := c.house(t, "A", 1, 3)
	p1, p2 := c.apt(t, h, 1).ID, c.apt(t, h, 2).ID
	mine := domain.Owner{Kind: domain.OwnerPerson, Name: "Olena Demo", UserID: &u.ID}
	if err := c.property().CreateOwner(ctx, &mine); err != nil {
		t.Fatal(err)
	}
	stranger := c.owner(t, "Somebody Else")
	sub := domain.Ownership{PremiseID: p1, OwnerID: mine.ID, Share: domain.Share{Num: 1, Den: 2}, ValidFrom: "2020-01-01"}
	sub.State, sub.Source, sub.CreatedBy = domain.StatePending, domain.RecordFromCabinet, &u.ID
	if err := c.property().CreateOwnership(ctx, &sub); err != nil {
		t.Fatal(err)
	}
	adm := c.ownership(t, p1, stranger.ID, domain.Share{Num: 1, Den: 2}, "2020-01-01", domain.StatePending)
	poa := domain.PowerOfAttorney{PremiseID: p2, OwnerID: stranger.ID, RepUserID: &u.ID, Scope: "voting", ValidFrom: "2025-01-01"}
	poa.State, poa.Source, poa.CreatedBy = domain.StatePending, domain.RecordFromCabinet, &u.ID
	if err := c.property().CreatePOA(ctx, &poa); err != nil {
		t.Fatal(err)
	}
	got, err := c.property().Ownership(ctx, sub.ID)
	if err != nil || got.Source != domain.RecordFromCabinet {
		t.Fatalf("cabinet ownership = %+v, %v", got, err)
	}
	if got, _ := c.property().Ownership(ctx, adm.ID); got.Source != domain.RecordFromAdmin {
		t.Fatalf("admin ownership source = %q", got.Source)
	}
	if got, _ := c.property().POA(ctx, poa.ID); got.Source != domain.RecordFromCabinet || got.CreatedBy == nil || *got.CreatedBy != u.ID {
		t.Fatalf("poa = %+v", got)
	}
	if n, err := c.property().PendingBySubmitter(ctx, u.ID); err != nil || n != 2 {
		t.Fatalf("PendingBySubmitter = %d, %v", n, err)
	}
	if n, _ := c.property().PendingBySubmitter(ctx, other.ID); n != 0 {
		t.Fatalf("PendingBySubmitter(other) = %d", n)
	}
	owners, err := c.property().OwnersByUser(ctx, u.ID)
	if err != nil || len(owners) != 1 || owners[0].ID != mine.ID {
		t.Fatalf("OwnersByUser = %+v, %v", owners, err)
	}
	os, err := c.property().OwnershipsByUser(ctx, u.ID)
	if err != nil || len(os) != 1 || os[0].ID != sub.ID {
		t.Fatalf("OwnershipsByUser = %+v, %v", os, err)
	}
	ps, err := c.property().POAsByRep(ctx, u.ID)
	if err != nil || len(ps) != 1 || ps[0].ID != poa.ID {
		t.Fatalf("POAsByRep = %+v, %v", ps, err)
	}
	if ps, _ := c.property().POAsByRep(ctx, other.ID); len(ps) != 0 {
		t.Fatalf("POAsByRep(other) = %+v", ps)
	}
}
