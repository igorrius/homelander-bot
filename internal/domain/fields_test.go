package domain_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type fieldsEnv struct {
	*propEnv
	f      *domain.FieldService
	events []map[string]any
}

func newFields(t *testing.T) *fieldsEnv {
	t.Helper()
	p := newProp(t)
	e := &fieldsEnv{propEnv: p}
	e.f = &domain.FieldService{R: p.r, Now: p.clock.Now, Region: "UA", Property: p.s,
		Events: func(_ context.Context, topic string, payload map[string]any) {
			if topic == domain.FieldsChangedTopic {
				e.events = append(e.events, payload)
			}
		}}
	return e
}

func (e *fieldsEnv) def(code string, typ domain.FieldType, rules domain.FieldRules, opts ...domain.FieldOption) domain.FieldDef {
	e.t.Helper()
	d, err := e.f.CreateDef(ctx, domain.FieldInput{Code: code, Entity: domain.FieldOnOwnership,
		Names: domain.LocalizedText{"en": strings.ToUpper(code), "uk": "Поле " + code}, Type: &typ, Rules: &rules,
		Options: &opts, Searchable: ptrOf(true), Export: ptrOf(true)}, e.a)
	e.must(err)
	return d
}

func (e *fieldsEnv) set(id int64, vals map[string]string) (domain.RecordValues, error) {
	raw := map[string]json.RawMessage{}
	for k, v := range vals {
		raw[k] = json.RawMessage(v)
	}
	return e.f.SetValues(ctx, domain.FieldOnOwnership, id, raw, e.a)
}

func valueErr(t *testing.T, err error, key, want string) {
	t.Helper()
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Fields[key] != want {
		t.Fatalf("err = %v, want %s: %s", err, key, want)
	}
}

func TestFieldDefinitions(t *testing.T) {
	t.Parallel()
	e := newFields(t)
	e.def("property_no", domain.FieldText, domain.FieldRules{Pattern: `\d{13}`, Unique: true})

	_, err := e.f.CreateDef(ctx, domain.FieldInput{Code: "property_no", Entity: domain.FieldOnOwnership,
		Names: domain.LocalizedText{"en": "x"}, Type: ptrOf(domain.FieldText)}, e.a)
	valueErr(t, err, "code", "taken")
	_, err = e.f.CreateDef(ctx, domain.FieldInput{Code: "Bad Code", Entity: domain.FieldOnOwnership,
		Names: domain.LocalizedText{"en": "x"}, Type: ptrOf(domain.FieldText)}, e.a)
	valueErr(t, err, "code", "invalid")
	_, err = e.f.CreateDef(ctx, domain.FieldInput{Code: "person_no", Entity: domain.FieldOnPerson,
		Names: domain.LocalizedText{"en": "x"}, Type: ptrOf(domain.FieldText)}, e.a)
	valueErr(t, err, "entity", "invalid")
	_, err = e.f.CreateDef(ctx, domain.FieldInput{Code: "kind", Entity: domain.FieldOnOwnership,
		Names: domain.LocalizedText{"en": "x"}, Type: ptrOf(domain.FieldSingle)}, e.a)
	valueErr(t, err, "options", "required")
	_, err = e.f.CreateDef(ctx, domain.FieldInput{Code: "bad_re", Entity: domain.FieldOnOwnership,
		Names: domain.LocalizedText{"en": "x"}, Type: ptrOf(domain.FieldText), Rules: &domain.FieldRules{Pattern: "("}}, e.a)
	valueErr(t, err, "rules.pattern", "invalid")
}

func TestFieldValuesOnOwnership(t *testing.T) {
	t.Parallel()
	e := newFields(t)
	prop := e.def("property_no", domain.FieldText, domain.FieldRules{Pattern: `\d{13}`, Unique: true})
	e.def("record_no", domain.FieldText, domain.FieldRules{Pattern: `\d{1,12}`})
	e.def("share_area", domain.FieldNumber, domain.FieldRules{Min: ptrOf(0.0)})
	e.def("doc", domain.FieldSingle, domain.FieldRules{},
		domain.FieldOption{ID: "extract", Names: domain.LocalizedText{"en": "Extract", "uk": "Витяг"}},
		domain.FieldOption{ID: "contract", Names: domain.LocalizedText{"en": "Contract", "uk": "Договір"}})
	o1 := e.own(1, "Іван Зразковий", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	o2 := e.own(2, "Олена Приклад", domain.Share{Num: 1, Den: 1}, "2020-01-01")

	// Leading zeros and all 13 digits stay as typed.
	got, err := e.set(o1.ID, map[string]string{"property_no": `"0892570380000"`, "record_no": `"54009687"`,
		"share_area": `"12,5"`, "doc": `"extract"`})
	e.must(err)
	if got["property_no"] != "0892570380000" || got["record_no"] != "54009687" || got["share_area"] != 12.5 || got["doc"] != "extract" {
		t.Fatalf("values = %v", got)
	}
	if len(e.events) != 1 || e.events[0]["id"] != o1.ID {
		t.Fatalf("events = %v", e.events)
	}

	_, err = e.set(o2.ID, map[string]string{"property_no": `"0892570380000"`})
	valueErr(t, err, "fields.property_no", "taken")
	_, err = e.set(o2.ID, map[string]string{"property_no": `"123"`})
	valueErr(t, err, "fields.property_no", "pattern")
	_, err = e.set(o2.ID, map[string]string{"doc": `"gift"`})
	valueErr(t, err, "fields.doc", "unknown_option")
	_, err = e.set(o2.ID, map[string]string{"share_area": `-1`})
	valueErr(t, err, "fields.share_area", "out_of_range")
	_, err = e.set(o2.ID, map[string]string{"nope": `"1"`})
	valueErr(t, err, "fields.nope", "unknown")

	// Find by value, then clear it.
	d, ids, err := e.f.Find(ctx, "property_no", json.RawMessage(`"0892570380000"`))
	e.must(err)
	if d.ID != prop.ID || !slices.Equal(ids, []int64{o1.ID}) {
		t.Fatalf("find = %v", ids)
	}
	_, err = e.set(o1.ID, map[string]string{"property_no": `null`})
	e.must(err)
	vals, err := e.f.Values(ctx, domain.FieldOnOwnership, []int64{o1.ID})
	e.must(err)
	if _, ok := vals[o1.ID]["property_no"]; ok {
		t.Fatalf("cleared value still there: %v", vals)
	}

	// A field with values keeps its type; a used option cannot be removed.
	_, err = e.f.UpdateDef(ctx, prop.ID, domain.FieldInput{Type: ptrOf(domain.FieldNumber), Rules: &domain.FieldRules{}}, e.a)
	e.must(err) // no values left
	docDef, err := e.f.DefByCode(ctx, "doc")
	e.must(err)
	_, err = e.f.UpdateDef(ctx, docDef.ID, domain.FieldInput{Options: &[]domain.FieldOption{docDef.Options[1]}}, e.a)
	valueErr(t, err, "options", "has_values")
	recDef, err := e.f.DefByCode(ctx, "record_no")
	e.must(err)
	_, err = e.f.UpdateDef(ctx, recDef.ID, domain.FieldInput{Type: ptrOf(domain.FieldNumber), Rules: &domain.FieldRules{}}, e.a)
	valueErr(t, err, "type", "has_values")
}

func TestFieldSearchAndFilter(t *testing.T) {
	t.Parallel()
	e := newFields(t)
	prop := e.def("property_no", domain.FieldText, domain.FieldRules{})
	o1 := e.own(1, "Іван Зразковий", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	e.own(2, "Олена Приклад", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err := e.set(o1.ID, map[string]string{"property_no": `"2892570380000"`})
	e.must(err)

	owners, _, err := e.s.Owners(ctx, domain.OwnerFilter{Query: "2892570380000"})
	e.must(err)
	if len(owners) != 1 || owners[0].ID != o1.OwnerID {
		t.Fatalf("search = %v", owners)
	}
	owners, _, err = e.s.Owners(ctx, domain.OwnerFilter{FieldID: prop.ID, FieldOp: domain.FieldMissing})
	e.must(err)
	if len(owners) != 1 || owners[0].Name != "Олена Приклад" {
		t.Fatalf("missing = %v", owners)
	}
	owners, _, err = e.s.Owners(ctx, domain.OwnerFilter{FieldID: prop.ID, FieldOp: domain.FieldFilled})
	e.must(err)
	if len(owners) != 1 || owners[0].ID != o1.OwnerID {
		t.Fatalf("filled = %v", owners)
	}

	// The register export gets a column per exported field.
	x, _ := e.export(domain.ExportRequest{Lang: "en"})
	if !slices.Contains(x.register[0], "PROPERTY_NO") {
		t.Fatalf("register header = %q", x.register[0])
	}
	if rows := rowsWith(x.register, "PROPERTY_NO", "2892570380000"); len(rows) != 1 {
		t.Fatalf("register rows = %v", x.register)
	}
}

func TestFieldImport(t *testing.T) {
	t.Parallel()
	e := newFields(t)
	e.def("property_no", domain.FieldText, domain.FieldRules{Pattern: `\d{13}`})
	e.def("record_no", domain.FieldText, domain.FieldRules{})
	o1 := e.own(1, "Іван Зразковий", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	e.own(3, "Перший Власник", domain.Share{Num: 1, Den: 2}, "2020-01-01")
	e.own(3, "Другий Власник", domain.Share{Num: 1, Den: 2}, "2020-01-01")

	file := "Квартира;Власник;Поле property_no;record_no;Примітка\n" +
		"1;;2892570380000;54009687;x\n" +
		"3;;2892570380001;1;\n" +
		"3;Другий Власник;2892570380002;2;\n" +
		"99;;2892570380003;3;\n" +
		"1;;bad;;\n"
	dry, err := e.f.ImportValues(ctx, []byte(file), true, e.a)
	e.must(err)
	if !slices.Equal(dry.Fields, []string{"property_no", "record_no"}) || !slices.Equal(dry.Ignored, []string{"Примітка"}) {
		t.Fatalf("columns = %v / %v", dry.Fields, dry.Ignored)
	}
	if dry.Updated != 2 || dry.Errors != 3 {
		t.Fatalf("dry = %+v", dry)
	}
	errs := map[int]map[string]string{}
	for _, l := range dry.Lines {
		if l.Outcome == domain.FieldLineError {
			errs[l.Line] = l.Errors
		}
	}
	if errs[3]["owner"] != "ambiguous" || errs[5]["premise"] != "unknown" || errs[6]["property_no"] != "pattern" {
		t.Fatalf("errors = %v", errs)
	}
	vals, err := e.f.Values(ctx, domain.FieldOnOwnership, []int64{o1.ID})
	e.must(err)
	if len(vals[o1.ID]) != 0 {
		t.Fatalf("dry run wrote %v", vals)
	}

	_, err = e.f.ImportValues(ctx, []byte(file), false, e.a)
	e.must(err)
	vals, err = e.f.Values(ctx, domain.FieldOnOwnership, []int64{o1.ID})
	e.must(err)
	if vals[o1.ID]["property_no"] != "2892570380000" || vals[o1.ID]["record_no"] != "54009687" {
		t.Fatalf("imported = %v", vals)
	}
	again, err := e.f.ImportValues(ctx, []byte(file), true, e.a)
	e.must(err)
	if again.Updated != 0 || again.Same != 2 {
		t.Fatalf("again = %+v", again)
	}
}

const fieldsSource = `
export function on_event(e) {
  const f = homelander.fields;
  if (e.type === "bus:fields.changed") { homelander.kv.set("changed", e.data.payload); return; }
  homelander.kv.set("list", f.list().map((x) => x.code + ":" + x.writable));
  homelander.kv.set("set", f.set("ownership", e.data.payload.id, {record_no: "54009687"}));
  homelander.kv.set("get", f.get("ownership", e.data.payload.id));
  homelander.kv.set("find", f.find("record_no", "54009687"));
  try { f.set("ownership", e.data.payload.id, {property_no: "1"}); } catch (err) { homelander.kv.set("ro", err.code); }
  try { f.set("person", 1, {record_no: "1"}); } catch (err) { homelander.kv.set("person", err.code); }
  try { f.set("ownership", e.data.payload.id, {record_no: "x"}); } catch (err) { homelander.kv.set("bad", err.code); }
}`

func TestModuleFields(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	p := &propEnv{env: e, dir: t.TempDir()}
	p.mods = rt.Modules
	p.s = &domain.PropertyService{R: e.r, Now: e.clock.Now, Modules: p.mods, Location: time.UTC,
		Secret: []byte("property-test-secret-0123456789abcdef")}
	p.mods.Defs = append(p.mods.Defs, on(p.s.Def()))
	p.must(e.r.Modules.Save(ctx, domain.ModuleState{Code: domain.PropertyCode, Enabled: true, Settings: []byte("{}"), UpdatedAt: e.clock.Now()}))
	p.adm = e.mkUser("+380500000099", admin)
	p.a = actor(p.adm)
	fe := &fieldsEnv{propEnv: p}
	fe.f = &domain.FieldService{R: e.r, Now: e.clock.Now, Region: "UA", Property: p.s, Events: rt.OnCoreEvent}
	rt.Fields = fe.f
	fe.def("property_no", domain.FieldText, domain.FieldRules{})
	fe.def("record_no", domain.FieldText, domain.FieldRules{Pattern: `\d+`})
	o := p.own(4, "Іван Зразковий", domain.Share{Num: 1, Den: 1}, "2020-01-01")

	m := manifest("reg", []string{"bus:reg.test", "bus:fields.changed"}, []string{"reg.*"}, nil)
	m.Fields = domain.ModuleFields{Read: []string{"property_no"}, Write: []string{"record_no"}}
	install(t, rt, m, fieldsSource)
	rt.OnCoreEvent(ctx, "reg.test", map[string]any{"id": o.ID})
	drain(t, rt)

	for k, want := range map[string]string{
		"list":   `["property_no:false","record_no:true"]`,
		"set":    `{"record_no":"54009687"}`,
		"get":    `{"record_no":"54009687"}`,
		"find":   `[{"id":` + itoa(o.ID) + `,"premise":` + itoa(p.apt(p.house, 4)) + `}]`,
		"ro":     `"forbidden"`,
		"person": `"invalid"`,
		"bad":    `"invalid"`,
	} {
		if got := kv(t, e, "reg", k); got != want {
			t.Errorf("%s = %s, want %s", k, got, want)
		}
	}
	// The module's own write tells it (and other modules) which fields changed, never the values.
	if got := kv(t, e, "reg", "changed"); !strings.Contains(got, `"fields":["record_no"]`) || strings.Contains(got, "54009687") {
		t.Errorf("changed = %s", got)
	}
}

// A rejected ownership record is a decision kept as a fact: it stays, but its unique values claim nothing, so the
// right record can take the number; bringing the rejected one back is refused while another holds it.
func TestUniqueIgnoresRejected(t *testing.T) {
	t.Parallel()
	e := newFields(t)
	rec := e.def("record_no", domain.FieldText, domain.FieldRules{Unique: true})
	dup := e.own(1, "Іван Зразковий", domain.Share{Num: 1, Den: 1}, "2011-11-28")
	_, err := e.set(dup.ID, map[string]string{"record_no": `"54009687"`})
	e.must(err)
	_, err = e.s.RejectOwnership(ctx, dup.ID, "duplicate", e.a)
	e.must(err)

	right := e.own(1, "Іван Зразковий", domain.Share{Num: 1, Den: 1}, "2011-11-28")
	_, err = e.set(right.ID, map[string]string{"record_no": `"54009687"`})
	e.must(err) // the rejected record does not hold the number

	// The rejected record keeps its value (a fact) and stays.
	vals, err := e.f.Values(ctx, domain.FieldOnOwnership, []int64{dup.ID})
	e.must(err)
	if vals[dup.ID]["record_no"] != "54009687" {
		t.Fatalf("rejected record lost its value: %v", vals)
	}

	// Checked again or edited, it would claim the number another record holds.
	e.upload(1, pdfBytes, dup.ID)
	_, err = e.s.VerifyOwnership(ctx, dup.ID, e.a)
	valueErr(t, err, "fields.record_no", "taken")
	_, err = e.s.UpdateOwnership(ctx, dup.ID, domain.OwnershipInput{ValidFrom: ptrOf("2011-11-29")}, e.a)
	valueErr(t, err, "fields.record_no", "taken")
	if o, _ := e.r.Property.Ownership(ctx, dup.ID); o.State != domain.StateRejected {
		t.Fatalf("state = %s, want rejected", o.State)
	}

	// Turning Unique on counts only the records that hold their values.
	_, err = e.f.UpdateDef(ctx, rec.ID, domain.FieldInput{Rules: &domain.FieldRules{}}, e.a)
	e.must(err)
	_, err = e.f.UpdateDef(ctx, rec.ID, domain.FieldInput{Rules: &domain.FieldRules{Unique: true}}, e.a)
	e.must(err)
	other := e.own(2, "Олена Приклад", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	_, err = e.f.UpdateDef(ctx, rec.ID, domain.FieldInput{Rules: &domain.FieldRules{}}, e.a)
	e.must(err)
	_, err = e.set(other.ID, map[string]string{"record_no": `"54009687"`})
	e.must(err)
	_, err = e.f.UpdateDef(ctx, rec.ID, domain.FieldInput{Rules: &domain.FieldRules{Unique: true}}, e.a)
	valueErr(t, err, "rules.unique", "has_duplicates")
}

func TestOwnershipImport(t *testing.T) {
	t.Parallel()
	e := newFields(t)
	e.def("property_no", domain.FieldText, domain.FieldRules{Pattern: `\d{13}`})
	e.def("record_no", domain.FieldText, domain.FieldRules{Unique: true})
	o1 := e.own(1, "Іван Зразковий", domain.Share{Num: 1, Den: 1}, "2020-01-01")
	first := e.own(3, "Перший Власник", domain.Share{Num: 1, Den: 2}, "2020-01-01")
	e.own(3, "Другий Власник", domain.Share{Num: 1, Den: 2}, "2020-01-01")
	_, err := e.set(first.ID, map[string]string{"record_no": `"A1"`})
	e.must(err)

	// A copy of a register extract with names: new records for checking, the owners' cards found or made.
	file := "Кв;ПІБ;Частка;Дата реєстрації;Вид власника;record_no;property_no\n" +
		"2;Нова Людина;1/2;15.03.1998;;111;2892570380010\n" +
		"2;ТОВ «Дах»;1/2;1998-03-15;юридична особа;112;\n" +
		"5;іван зразковий;1;01.02.2021;;113;\n" + // the card that has the name
		"1;Інша Людина;1/2;01.01.2022;;;\n" + // a second owner of a premise owned whole: shares over one
		"3;;;;;A1;2892570380020\n" + // no name: the record number finds the record
		"6;;1;2020-01-01;;114;\n" + // no name, no record: nothing to add
		"7;Хтось;;2020-01-01;;;\n" + // no share
		"8;Хтось;1;1890-01-01;;;\n" + // no such day for a record
		"9;Ще Хтось;1;2020-01-01;;A1;\n" // a record number another line gives a record
	dry, err := e.f.ImportValues(ctx, []byte(file), true, e.a)
	e.must(err)
	if dry.Created != 4 || dry.NewOwners != 3 || dry.Updated != 1 || dry.Errors != 4 {
		t.Fatalf("dry = %+v", dry)
	}
	byLine := map[int]domain.FieldImportLine{}
	for _, l := range dry.Lines {
		byLine[l.Line] = l
	}
	if l := byLine[2]; l.Outcome != domain.FieldLineCreate || !l.NewOwner || l.Share != "1/2" {
		t.Fatalf("line 2 = %+v", l)
	}
	if l := byLine[3]; l.Outcome != domain.FieldLineCreate || l.Warning != "" {
		t.Fatalf("line 3 = %+v", l)
	}
	if l := byLine[4]; l.Outcome != domain.FieldLineCreate || l.NewOwner || l.Owner != "іван зразковий" {
		t.Fatalf("line 4 = %+v", l)
	}
	if l := byLine[5]; l.Outcome != domain.FieldLineCreate || l.Warning != domain.FieldWarnShares {
		t.Fatalf("line 5 = %+v", l)
	}
	if l := byLine[6]; l.Outcome != domain.FieldLineUpdate || l.Owner != "Перший Власник" {
		t.Fatalf("line 6 = %+v", l)
	}
	for line, want := range map[int][2]string{7: {"owner", "none"}, 8: {"share", "required"}, 9: {"validFrom", "invalid"},
		10: {"record_no", "duplicate"}} {
		if got := byLine[line].Errors[want[0]]; got != want[1] {
			t.Errorf("line %d errors = %v, want %s: %s", line, byLine[line].Errors, want[0], want[1])
		}
	}
	two, err := e.r.Property.OwnershipsByPremise(ctx, e.apt(e.house, 2))
	e.must(err)
	if len(two) != 0 {
		t.Fatalf("a dry run added %v", two)
	}

	_, err = e.f.ImportValues(ctx, []byte(file), false, e.a)
	e.must(err)
	two, err = e.r.Property.OwnershipsByPremise(ctx, e.apt(e.house, 2))
	e.must(err)
	if len(two) != 2 || two[0].State != domain.StatePending || two[1].State != domain.StatePending {
		t.Fatalf("premise 2 = %+v", two)
	}
	owners, err := e.r.Property.OwnersByID(ctx, []int64{two[0].OwnerID, two[1].OwnerID})
	e.must(err)
	kinds := map[string]domain.OwnerKind{}
	for _, o := range owners {
		kinds[o.Name] = o.Kind
	}
	if kinds["ТОВ «Дах»"] != domain.OwnerOrganisation || kinds["Нова Людина"] != domain.OwnerPerson {
		t.Fatalf("owners = %v", kinds)
	}
	if e.details(domain.ActOwnershipCreated)["import"] != true {
		t.Fatalf("audit = %v", e.details(domain.ActOwnershipCreated))
	}
	five, err := e.r.Property.OwnershipsByPremise(ctx, e.apt(e.house, 5))
	e.must(err)
	if len(five) != 1 || five[0].OwnerID != o1.OwnerID || five[0].ValidFrom != "2021-02-01" {
		t.Fatalf("premise 5 = %+v", five)
	}
	vals, err := e.f.Values(ctx, domain.FieldOnOwnership, []int64{first.ID})
	e.must(err)
	if vals[first.ID]["property_no"] != "2892570380020" {
		t.Fatalf("values = %v", vals)
	}
	// The same file again finds every record it added: nothing new.
	again, err := e.f.ImportValues(ctx, []byte(file), true, e.a)
	e.must(err)
	if again.Created != 0 || again.Updated != 0 || again.Same != 5 {
		t.Fatalf("again = %+v", again)
	}
	// A unique value a record already holds keeps the new record out.
	taken, err := e.f.ImportValues(ctx, []byte("Кв;ПІБ;Частка;Дата;record_no\n10;Хтось Інший;1;2020-01-01;113\n"), false, e.a)
	e.must(err)
	if taken.Created != 0 || len(taken.Lines) != 1 || taken.Lines[0].Errors["record_no"] != "taken" {
		t.Fatalf("taken = %+v", taken)
	}
}

// The register export of one community is a file the import reads: moving to another instance keeps the owners,
// their shares, starts and exported fields, all for checking again there.
func TestOwnershipImportReadsTheExport(t *testing.T) {
	t.Parallel()
	from := newFields(t)
	from.def("record_no", domain.FieldText, domain.FieldRules{Unique: true})
	a := from.own(1, "Іван Зразковий", domain.Share{Num: 1, Den: 2}, "1998-03-15")
	from.own(1, "ТОВ «Дах»", domain.Share{Num: 1, Den: 2}, "2001-01-01")
	from.own(2, "Олена Нова", domain.Share{Num: 1, Den: 1}, "2020-05-01")
	_, err := from.set(a.ID, map[string]string{"record_no": `"54009687"`})
	from.must(err)
	x, _ := from.export(domain.ExportRequest{Lang: "uk"})

	to := newFields(t)
	to.def("record_no", domain.FieldText, domain.FieldRules{Unique: true})
	res, err := to.f.ImportValues(ctx, x.files["register.csv"], false, to.a)
	to.must(err)
	if res.Created != 3 || res.NewOwners != 3 || res.Errors != 0 {
		t.Fatalf("import = %+v", res)
	}
	one, err := to.r.Property.OwnershipsByPremise(ctx, to.apt(to.house, 1))
	to.must(err)
	i := slices.IndexFunc(one, func(o domain.Ownership) bool { return o.ValidFrom == "1998-03-15" })
	if len(one) != 2 || i < 0 || one[i].Share != (domain.Share{Num: 1, Den: 2}) || one[i].State != domain.StatePending {
		t.Fatalf("premise 1 = %+v", one)
	}
	vals, err := to.f.Values(ctx, domain.FieldOnOwnership, []int64{one[i].ID})
	to.must(err)
	if vals[one[i].ID]["record_no"] != "54009687" {
		t.Fatalf("values = %v", vals)
	}
}
