package sqlite_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

func TestExportReadsByScope(t *testing.T) {
	c := newCatalog(t)
	a, b := c.house(t, "A", 1, 1), c.house(t, "B", 1, 1)
	common := c.premise(t, 0, "Т-1", domain.PremiseTechnical, nil)
	o := c.owner(t, "Ivan Sample")
	pa, pb := c.apt(t, a, 1).ID, c.apt(t, b, 1).ID
	c.ownership(t, pa, o.ID, domain.Share{Num: 1, Den: 1}, "2020-01-01", domain.StateVerified)
	c.ownership(t, pb, o.ID, domain.Share{Num: 1, Den: 1}, "2020-01-01", domain.StateRejected)
	poa := domain.PowerOfAttorney{PremiseID: pb, OwnerID: o.ID, RepName: "Rep Sample", Scope: "voting", ValidFrom: "2021-01-01"}
	poa.State = domain.StatePending
	if err := c.property().CreatePOA(ctx, &poa); err != nil {
		t.Fatal(err)
	}
	da, dc := c.document(t, pa), c.document(t, common.ID)
	if err := c.property().MarkDocumentDeleted(ctx, da.ID, nil, time.Now(), "wrong file"); err != nil {
		t.Fatal(err)
	}
	p := c.property()
	for _, tc := range []struct {
		name             string
		house            *int64
		owns, poas, docs int
	}{{"all", nil, 2, 1, 2}, {"A", &a.ID, 1, 0, 1}, {"B", &b.ID, 1, 1, 0}, {"common", new(int64), 0, 0, 1}} {
		os, err1 := p.ExportOwnerships(ctx, tc.house)
		ps, err2 := p.ExportPOAs(ctx, tc.house)
		ds, err3 := p.ExportDocuments(ctx, tc.house)
		if err := errors.Join(err1, err2, err3); err != nil || len(os) != tc.owns || len(ps) != tc.poas || len(ds) != tc.docs {
			t.Errorf("%s: %d ownerships, %d poas, %d documents, %v", tc.name, len(os), len(ps), len(ds), err)
		}
	}
	ds, _ := p.ExportDocuments(ctx, &a.ID)
	if !ds[0].Deleted() || ds[0].DeleteReason != "wrong file" {
		t.Errorf("deleted document = %+v", ds[0])
	}
	ds, _ = p.ExportDocuments(ctx, new(int64))
	if ds[0].ID != dc.ID {
		t.Errorf("common document = %+v", ds[0])
	}
}

func TestRegisterExportsRoundTrip(t *testing.T) {
	c := newCatalog(t)
	p := c.property()
	h := c.house(t, "A", 1, 1)
	at := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	e := domain.RegisterExport{Token: strings.Repeat("a", 64), Scope: domain.ExportHouse, HouseID: &h.ID, Day: "2026-12-02", Lang: "uk",
		Status: domain.ExportBuilding, CreatedAt: at, ExpiresAt: at.Add(24 * time.Hour)}
	if err := p.CreateExport(ctx, &e); err != nil {
		t.Fatal(err)
	}
	later := domain.RegisterExport{Token: strings.Repeat("b", 64), Scope: domain.ExportAll, Day: "2026-12-02", Lang: "en",
		Status: domain.ExportFailed, Error: "boom", CreatedAt: at.Add(time.Minute), ExpiresAt: at.Add(24 * time.Hour)}
	if err := p.CreateExport(ctx, &later); err != nil {
		t.Fatal(err)
	}
	fin := at.Add(time.Minute)
	e.Status, e.Size, e.FinishedAt, e.Counts = domain.ExportReady, 1234, &fin, domain.ExportCounts{Premises: 3, Documents: 2}
	if err := p.UpdateExport(ctx, &e); err != nil {
		t.Fatal(err)
	}
	got, err := p.ExportByToken(ctx, e.Token)
	if err != nil || got.ID != e.ID || got.Status != domain.ExportReady || got.Size != 1234 || *got.HouseID != h.ID ||
		got.Counts.Documents != 2 || !got.FinishedAt.Equal(fin) || got.Lang != "uk" {
		t.Fatalf("by token = %+v, %v", got, err)
	}
	list, err := p.ListExports(ctx)
	if err != nil || len(list) != 2 || list[0].ID != later.ID || list[0].Error != "boom" {
		t.Fatalf("list = %+v, %v", list, err)
	}
	if err := p.DeleteExport(ctx, e.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ExportByToken(ctx, e.Token); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after delete: %v", err)
	}
}

func TestAuditFilterActions(t *testing.T) {
	c := newCatalog(t)
	a := sqlite.Audit{DB: c.premises.DB}
	for _, act := range []string{"ownership.deleted", "poa.withdrawn", "ownership.created"} {
		if err := a.Add(ctx, domain.AuditEntry{At: time.Now(), Action: act, Target: "x", Details: map[string]any{}}); err != nil {
			t.Fatal(err)
		}
	}
	list, total, err := a.List(ctx, domain.AuditFilter{Actions: []string{"ownership.deleted", "poa.withdrawn"}})
	if err != nil || total != 2 || len(list) != 2 {
		t.Errorf("filtered = %d %v", total, err)
	}
}

func TestAuditFilterHideTargets(t *testing.T) {
	c := newCatalog(t)
	a := sqlite.Audit{DB: c.premises.DB}
	for _, target := range []string{"user:7", "label:3", "users:x", "chat:5"} {
		if err := a.Add(ctx, domain.AuditEntry{At: time.Now(), Action: "label.bound", Target: target, Details: map[string]any{}}); err != nil {
			t.Fatal(err)
		}
	}
	list, total, err := a.List(ctx, domain.AuditFilter{HideTargetPrefixes: []string{"user:"}})
	if err != nil || total != 3 || len(list) != 3 || slices.ContainsFunc(list, func(e domain.AuditEntry) bool { return e.Target == "user:7" }) {
		t.Errorf("hidden = %d %v %v", total, list, err)
	}
}
