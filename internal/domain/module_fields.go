package domain

import (
	"context"
	"encoding/json"
	"slices"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// What installed modules do with custom fields (#382): the manifest lists the field codes it reads and writes
// ("fields": {"read": [...], "write": [...]}; a written field is readable too). A module reads and writes the values
// of ownership records and premises, never of people, and never learns an owner's name: an ownership record is its
// premise, share and dates. Every write passes the field's rules and is audited as the module's.

// ModuleFields are the custom fields a module reads and writes, by code.
type ModuleFields struct {
	Read  []string `json:"read,omitempty"`
	Write []string `json:"write,omitempty"`
}

func (f ModuleFields) check(v validation) {
	if len(f.Read)+len(f.Write) > MaxFields {
		v.add("fields", "too_many")
	}
	for _, c := range append(slices.Clone(f.Read), f.Write...) {
		if len(c) > maxFieldCode || !fieldCodeRe.MatchString(c) {
			v.add("fields", "invalid")
		}
	}
}

// CanRead reports whether the module may read the field.
func (f ModuleFields) CanRead(code string) bool {
	return slices.Contains(f.Read, code) || slices.Contains(f.Write, code)
}

// CanWrite reports whether the module may write the field.
func (f ModuleFields) CanWrite(code string) bool { return slices.Contains(f.Write, code) }

// ModuleField is a field as a module sees it.
type ModuleField struct {
	Code     string        `json:"code"`
	Entity   string        `json:"entity"`
	Names    LocalizedText `json:"names"`
	Type     string        `json:"type"`
	Options  []FieldOption `json:"options"`
	Rules    FieldRules    `json:"rules"`
	Writable bool          `json:"writable"`
}

func (run *moduleRun) fieldsService() (*FieldService, error) {
	if run.rt.Fields == nil {
		return nil, modrt.Refuse("unsupported", "custom fields are not available here")
	}
	if len(run.mod.Manifest.Fields.Read)+len(run.mod.Manifest.Fields.Write) == 0 {
		return nil, modrt.Refuse("forbidden", "the manifest names no custom fields (fields.read, fields.write)")
	}
	return run.rt.Fields, nil
}

// fieldsList returns the fields the manifest names that exist and are not archived.
func (run *moduleRun) fieldsList(ctx context.Context) (json.RawMessage, error) {
	fs, err := run.fieldsService()
	if err != nil {
		return nil, err
	}
	defs, err := fs.Defs(ctx, "", false)
	if err != nil {
		return nil, err
	}
	out := []ModuleField{}
	m := run.mod.Manifest.Fields
	for _, d := range defs {
		if !m.CanRead(d.Code) || d.Entity == FieldOnPerson {
			continue
		}
		opts := d.Options
		if opts == nil {
			opts = []FieldOption{}
		}
		out = append(out, ModuleField{Code: d.Code, Entity: string(d.Entity), Names: d.Names, Type: string(d.Type), Options: opts,
			Rules: d.Rules, Writable: m.CanWrite(d.Code)})
	}
	return ok(out)
}

// moduleEntity reads the entity argument: ownership or premise (a module never sees people).
func moduleEntity(args []json.RawMessage) (FieldEntity, int64, error) {
	var (
		entity string
		id     int64
	)
	if err := arg(args, 0, &entity); err != nil {
		return "", 0, err
	}
	if err := arg(args, 1, &id); err != nil {
		return "", 0, err
	}
	switch FieldEntity(entity) {
	case FieldOnOwnership, FieldOnPremise:
	default:
		return "", 0, modrt.Refuse("invalid", "the entity is ownership or premise, not %q", entity)
	}
	if id <= 0 {
		return "", 0, modrt.Refuse("invalid", "the record id is missing")
	}
	return FieldEntity(entity), id, nil
}

// fieldsGet returns the readable values of one record: {"<code>": value}.
func (run *moduleRun) fieldsGet(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	fs, err := run.fieldsService()
	if err != nil {
		return nil, err
	}
	entity, id, err := moduleEntity(args)
	if err != nil {
		return nil, err
	}
	if err := fs.entityExists(ctx, entity, id); err != nil {
		return nil, refusal(string(entity), err)
	}
	vals, err := fs.Values(ctx, entity, []int64{id})
	if err != nil {
		return nil, err
	}
	out := RecordValues{}
	for code, v := range vals[id] {
		if run.mod.Manifest.Fields.CanRead(code) {
			out[code] = v
		}
	}
	return ok(out)
}

// fieldsSet changes values of one record: fields.set(entity, id, {"<code>": value or null}).
func (run *moduleRun) fieldsSet(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	fs, err := run.fieldsService()
	if err != nil {
		return nil, err
	}
	entity, id, err := moduleEntity(args)
	if err != nil {
		return nil, err
	}
	var vals map[string]json.RawMessage
	if err := arg(args, 2, &vals); err != nil {
		return nil, err
	}
	if len(vals) == 0 {
		return nil, modrt.Refuse("invalid", "no values given")
	}
	for code := range vals {
		if !run.mod.Manifest.Fields.CanWrite(code) {
			return nil, modrt.Refuse("forbidden", "the manifest does not let the module write the field %s", code)
		}
	}
	got, err := fs.SetValues(ctx, entity, id, vals, Actor{Service: run.mod.Code})
	if err != nil {
		return nil, refusal("fields", err)
	}
	out := RecordValues{}
	for code, v := range got {
		if run.mod.Manifest.Fields.CanRead(code) {
			out[code] = v
		}
	}
	return ok(out)
}

// fieldsFind returns the records whose field has the value: fields.find(code, value) → [{id, premise?}].
func (run *moduleRun) fieldsFind(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	fs, err := run.fieldsService()
	if err != nil {
		return nil, err
	}
	var code string
	if err := arg(args, 0, &code); err != nil {
		return nil, err
	}
	if !run.mod.Manifest.Fields.CanRead(code) {
		return nil, modrt.Refuse("forbidden", "the manifest does not let the module read the field %s", code)
	}
	if len(args) < 2 {
		return nil, modrt.Refuse("invalid", "the value is missing")
	}
	d, ids, err := fs.Find(ctx, code, args[1])
	if err == nil && d.Entity == FieldOnPerson {
		return nil, modrt.Refuse("forbidden", "modules do not see people")
	}
	if err != nil {
		return nil, refusal(code, err)
	}
	// An ownership record comes with its premise, so the module can act on it (msg.send_premise, stock.premise).
	out := make([]map[string]int64, 0, len(ids))
	for _, id := range ids {
		rec := map[string]int64{"id": id}
		if d.Entity == FieldOnOwnership {
			o, err := fs.R.Property.Ownership(ctx, id)
			if err != nil {
				return nil, err
			}
			rec["premise"] = o.PremiseID
		}
		out = append(out, rec)
	}
	return ok(out)
}
