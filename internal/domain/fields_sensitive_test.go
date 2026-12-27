package domain_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestSensitiveField(t *testing.T) {
	t.Parallel()
	e := newFields(t)
	typ := domain.FieldText
	d, err := e.f.CreateDef(ctx, domain.FieldInput{Code: "passport", Entity: domain.FieldOnOwnership,
		Names: domain.LocalizedText{"uk": "Паспорт", "en": "Passport"}, Type: &typ, Rules: &domain.FieldRules{Unique: true},
		Searchable: ptrOf(true), Export: ptrOf(true), ListColumn: ptrOf(true), Sensitive: ptrOf(true)}, e.a)
	e.must(err)
	if d.Searchable {
		t.Error("a sensitive field is searchable")
	}
	if _, err := e.f.CreateDef(ctx, domain.FieldInput{Code: "p2", Entity: domain.FieldOnOwnership, Names: domain.LocalizedText{"uk": "П"},
		Type: &typ, Visibility: ptrOf(domain.FieldForSelf), Sensitive: ptrOf(true)}, e.a); !field(err, "visibility", "sensitive") {
		t.Fatalf("self + sensitive: %v", err)
	}
	a := e.own(1, "Іван Зразковий", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	b := e.own(2, "Олена Нова", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	got, err := e.set(a.ID, map[string]string{"passport": `"АА123456"`})
	e.must(err)
	if got["passport"] != (domain.SensitiveValue{Sensitive: true}) {
		t.Fatalf("SetValues answered %v", got)
	}
	// Sealed at rest; the audit says only that it changed.
	raw, err := e.r.Fields.Values(ctx, []int64{d.ID}, []int64{a.ID})
	e.must(err)
	if len(raw) != 1 || strings.Contains(raw[0].Value, "123456") || raw[0].Search != "" || bytes.Contains(raw[0].Sealed, []byte("123456")) {
		t.Fatalf("stored %+v", raw)
	}
	if s := e.lastAuditDetails(domain.ActFieldValues); strings.Contains(s, "123456") {
		t.Fatalf("audit holds the value: %s", s)
	}
	// Lists and modules see only that it is filled.
	vals, err := e.f.Values(ctx, domain.FieldOnOwnership, []int64{a.ID})
	e.must(err)
	if vals[a.ID]["passport"] != (domain.SensitiveValue{Sensitive: true}) {
		t.Fatalf("Values = %v", vals)
	}
	// Unique and an exact find still work.
	_, err = e.set(b.ID, map[string]string{"passport": `"АА123456"`})
	valueErr(t, err, "fields.passport", "taken")
	if _, ids, err := e.f.Find(ctx, "passport", []byte(`"АА123456"`)); err != nil || len(ids) != 1 || ids[0] != a.ID {
		t.Fatalf("find %v %v", ids, err)
	}
	// Setting the same value again changes nothing.
	before := e.auditCount(domain.ActFieldValues)
	_, err = e.set(a.ID, map[string]string{"passport": `"АА123456"`})
	e.must(err)
	if e.auditCount(domain.ActFieldValues) != before {
		t.Error("same value written again")
	}
	// Reveal: audited.
	v, err := e.f.RevealValue(ctx, domain.FieldOnOwnership, a.ID, "passport", e.a)
	if err != nil || v != "АА123456" {
		t.Fatalf("reveal %v %v", v, err)
	}
	if e.auditCount(domain.ActFieldValueViewed) != 1 {
		t.Error("view not audited")
	}
	// The flag changes only while there are no values.
	if _, err := e.f.UpdateDef(ctx, d.ID, domain.FieldInput{Sensitive: ptrOf(false)}, e.a); !field(err, "sensitive", "has_values") {
		t.Fatalf("unflag with values: %v", err)
	}
	// Export: the value for a holder, "•••" for anyone else.
	x, _ := e.export(domain.ExportRequest{Lang: "uk"})
	if !strings.Contains(string(x.files["register.csv"]), "АА123456") {
		t.Fatal("holder's export lacks the value")
	}
	role, err := e.roles.Create(ctx, domain.RoleInput{Name: "Property", Permissions: []domain.Permission{domain.PermPropertyManage}}, e.a)
	e.must(err)
	clerk := e.mkUser("+380500000096")
	e.must(e.roles.Assign(ctx, clerk.ID, role.ID, nil, e.a))
	y, _ := e.exportAs(domain.ExportRequest{Lang: "uk"}, actor(clerk))
	reg := string(y.files["register.csv"])
	if strings.Contains(reg, "АА123456") || !strings.Contains(reg, domain.SensitiveMask) {
		t.Fatalf("clerk's export:\n%s", reg)
	}
	if _, err := e.f.RevealValue(ctx, domain.FieldOnOwnership, a.ID, "passport", actor(clerk)); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("clerk reveal: %v", err)
	}
	// Import: a holder imports (the preview masks the value); anyone else is refused.
	file := []byte("Кв;passport\n2;ВВ654321\n")
	res, err := e.f.ImportValues(ctx, file, true, e.a)
	e.must(err)
	if res.Updated != 1 || len(res.Lines) != 1 || res.Lines[0].Changes[0].After != domain.SensitiveMask {
		t.Fatalf("import = %+v", res)
	}
	if _, err := e.f.ImportValues(ctx, file, true, actor(clerk)); !field(err, "file", "sensitive_forbidden") {
		t.Fatalf("clerk import: %v", err)
	}
}
