package domain_test

import (
	"bytes"
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// taxID makes a valid РНОКПП from nine digits by adding the checksum.
func taxID(nine string) string {
	w := []int{-1, 5, 7, 9, 4, 6, 10, 5, 7}
	sum := 0
	for i, r := range nine {
		sum += w[i] * int(r-'0')
	}
	return nine + strconv.Itoa(((sum%11)+11)%11%10)
}

func TestNormTaxID(t *testing.T) {
	good := taxID("123456789")
	if v, ok := domain.NormTaxID(" " + good[:4] + " " + good[4:] + " "); !ok || v != good {
		t.Fatalf("spaces: %q %v", v, ok)
	}
	bad := good[:9] + strconv.Itoa((int(good[9]-'0')+1)%10)
	for _, s := range []string{bad, "12345678", "12345678901", "12345abc90", ""} {
		if _, ok := domain.NormTaxID(s); ok {
			t.Errorf("%q accepted", s)
		}
	}
}

func TestOwnerTaxID(t *testing.T) {
	p := newProp(t)
	o1 := p.own(1, "Ножко Петро", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	o2 := p.own(2, "Гуз Олена", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	id1, id2 := taxID("123456789"), taxID("987654321")

	if err := p.s.SetOwnerTaxID(ctx, o1.OwnerID, "1234", p.a); !field(err, "taxId", "invalid") {
		t.Fatalf("invalid: %v", err)
	}
	p.must(p.s.SetOwnerTaxID(ctx, o1.OwnerID, id1, p.a))
	if d := p.details(domain.ActOwnerTaxIDChanged); d["set"] != true {
		t.Errorf("audit details %v", d)
	}
	if raw := p.lastAuditDetails(domain.ActOwnerTaxIDChanged); bytes.Contains([]byte(raw), []byte(id1)) {
		t.Fatalf("audit holds the number: %s", raw)
	}
	// Sealed at rest: the stored bytes don't hold the number.
	stored, err := p.r.OwnerTaxIDs.Get(ctx, o1.OwnerID)
	p.must(err)
	if bytes.Contains(stored.Sealed, []byte(id1)) || stored.Hash == id1 {
		t.Fatal("number stored in the clear")
	}
	// The card says one is set, never what.
	if o, err := p.r.Property.Owner(ctx, o1.OwnerID); err != nil || !o.HasTaxID {
		t.Fatalf("HasTaxID: %+v %v", o, err)
	}
	// One card per number.
	if err := p.s.SetOwnerTaxID(ctx, o2.OwnerID, id1, p.a); !field(err, "taxId", "taken") {
		t.Fatalf("taken: %v", err)
	}
	// Reveal is audited.
	before := p.auditCount(domain.ActOwnerTaxIDViewed)
	v, err := p.s.RevealOwnerTaxID(ctx, o1.OwnerID, p.a)
	if err != nil || v != id1 {
		t.Fatalf("reveal %q %v", v, err)
	}
	if p.auditCount(domain.ActOwnerTaxIDViewed) != before+1 {
		t.Error("view not audited")
	}
	if id, err := p.s.OwnerByTaxID(ctx, id1); err != nil || id != o1.OwnerID {
		t.Fatalf("by tax id %d %v", id, err)
	}
	// A sealed value moved to another card does not open.
	p.must(p.r.OwnerTaxIDs.Set(ctx, domain.OwnerTaxID{OwnerID: o2.OwnerID, Sealed: stored.Sealed, Hash: "x", UpdatedAt: p.clock.Now()}))
	if _, err := p.s.RevealOwnerTaxID(ctx, o2.OwnerID, p.a); err == nil {
		t.Fatal("moved sealed value opened")
	}
	p.must(p.s.SetOwnerTaxID(ctx, o2.OwnerID, id2, p.a))
	// Clearing.
	p.must(p.s.SetOwnerTaxID(ctx, o1.OwnerID, "", p.a))
	if _, err := p.s.RevealOwnerTaxID(ctx, o1.OwnerID, p.a); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("after clearing: %v", err)
	}

	// Staff with property.manage only can do none of it.
	role, err := p.roles.Create(ctx, domain.RoleInput{Name: "Property", Permissions: []domain.Permission{domain.PermPropertyManage}}, p.a)
	p.must(err)
	clerk := p.mkUser("+380500000098")
	p.must(p.roles.Assign(ctx, clerk.ID, role.ID, nil, p.a))
	ca := actor(clerk)
	if err := p.s.SetOwnerTaxID(ctx, o1.OwnerID, id1, ca); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("set without property.sensitive: %v", err)
	}
	if _, err := p.s.RevealOwnerTaxID(ctx, o2.OwnerID, ca); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("reveal without property.sensitive: %v", err)
	}
}

func TestOwnerTaxIDExportAndImport(t *testing.T) {
	t.Parallel()
	from := newFields(t)
	a := from.own(1, "Іван Зразковий", domain.Share{Num: 1, Den: 2}, "1998-03-15")
	from.own(2, "Олена Нова", domain.Share{Num: 1, Den: 1}, "2020-05-01")
	ivan := taxID("123456789")
	from.must(from.s.SetOwnerTaxID(ctx, a.OwnerID, ivan, from.a))
	x, _ := from.export(domain.ExportRequest{Lang: "uk"})
	reg := string(x.files["register.csv"])
	if !strings.Contains(reg, "ІПН") || !strings.Contains(reg, ivan) {
		t.Fatalf("register without the tax number:\n%s", reg)
	}
	if d := from.details(domain.ActRegisterExported); d["taxIds"] != float64(1) {
		t.Errorf("export audit %v", d)
	}

	// The export reads back: the new card gets its number.
	to := newFields(t)
	res, err := to.f.ImportValues(ctx, x.files["register.csv"], false, to.a)
	to.must(err)
	if res.Created != 2 || res.TaxIDs != 1 || res.Errors != 0 {
		t.Fatalf("import = %+v", res)
	}
	id, err := to.s.OwnerByTaxID(ctx, ivan)
	to.must(err)
	if v, err := to.s.RevealOwnerTaxID(ctx, id, to.a); err != nil || v != ivan {
		t.Fatalf("imported number %q %v", v, err)
	}
	// Again: nothing changes.
	res, err = to.f.ImportValues(ctx, x.files["register.csv"], false, to.a)
	to.must(err)
	if res.Created != 0 || res.TaxIDs != 0 || res.Errors != 0 {
		t.Fatalf("second import = %+v", res)
	}

	// Errors: a bad number, a number whose card has another name, another number for a card that has one.
	olena := taxID("555555555")
	file := "Кв;ПІБ;Частка;Дата реєстрації;ІПН\n" +
		"3;Петро Інший;1;2020-01-01;1234\n" +
		"3;Петро Інший;1;2020-01-01;" + ivan + "\n" +
		"1;Іван Зразковий;;;" + olena + "\n" +
		"2;Олена Нова;;;" + olena + "\n"
	res, err = to.f.ImportValues(ctx, []byte(file), true, to.a)
	to.must(err)
	want := map[int]string{2: "invalid", 3: "other_owner", 4: "differs"}
	for _, l := range res.Lines {
		if w, ok := want[l.Line]; ok && l.Errors["taxId"] != w {
			t.Errorf("line %d: %v, want %s", l.Line, l.Errors, w)
		}
		if l.Line == 5 && (!l.TaxID || l.Outcome != domain.FieldLineUpdate) {
			t.Errorf("line 5 = %+v", l)
		}
		if strings.Contains(l.Owner+l.Premise, olena) {
			t.Error("a line echoes the number")
		}
	}

	// Without property.sensitive the column refuses the file.
	role, err := to.roles.Create(ctx, domain.RoleInput{Name: "Property", Permissions: []domain.Permission{domain.PermPropertyManage}}, to.a)
	to.must(err)
	clerk := to.mkUser("+380500000097")
	to.must(to.roles.Assign(ctx, clerk.ID, role.ID, nil, to.a))
	if _, err := to.f.ImportValues(ctx, []byte(file), true, actor(clerk)); !field(err, "file", "sensitive_forbidden") {
		t.Fatalf("clerk import: %v", err)
	}
	// …and their export has no tax number column.
	y, _ := to.exportAs(domain.ExportRequest{Lang: "uk"}, actor(clerk))
	if strings.Contains(string(y.files["register.csv"]), "ІПН") {
		t.Fatal("clerk's export has tax numbers")
	}
}
