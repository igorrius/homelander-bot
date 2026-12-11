package mcpserver

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Custom fields (#382): an agent defines the fields and sees how many records have a value; the values themselves
// (registry numbers of owners' records) stay in the panel.

type (
	fieldOut struct {
		ID         int64                  `json:"id"`
		Code       string                 `json:"code" jsonschema:"the field's key: modules, exports and imports name it by it; never changes"`
		Entity     domain.FieldEntity     `json:"entity" jsonschema:"the kind of record it is on: ownership (an owner's share of a premise)"`
		Names      domain.LocalizedText   `json:"names"`
		Hint       domain.LocalizedText   `json:"hint,omitempty" jsonschema:"how to fill it in, shown under the input"`
		Type       domain.FieldType       `json:"type"`
		Options    []domain.FieldOption   `json:"options,omitempty"`
		Rules      domain.FieldRules      `json:"rules"`
		Visibility domain.FieldVisibility `json:"visibility" jsonschema:"admins (only the panel) or self (also the owner, in the cabinet)"`
		Searchable bool                   `json:"searchable" jsonschema:"the people and owners search finds records by the value"`
		ListColumn bool                   `json:"list_column" jsonschema:"shown next to the record in lists"`
		Export     bool                   `json:"export" jsonschema:"a column of the ownership register export"`
		SortOrder  int                    `json:"sort_order"`
		Archived   bool                   `json:"archived" jsonschema:"hidden with its values; nothing is deleted"`
		Filled     int                    `json:"filled" jsonschema:"how many records have a value"`
	}
	fieldListOut struct {
		Fields []fieldOut           `json:"fields"`
		Types  []domain.FieldType   `json:"types" jsonschema:"text, number, date (YYYY-MM-DD), yes_no, single and multiple (options), phone, email, url"`
		On     []domain.FieldEntity `json:"entities" jsonschema:"the kinds of record a field can be on now"`
	}
	fieldSaveIn struct {
		ID         int64                   `json:"id,omitempty" jsonschema:"omit to create a field"`
		Code       string                  `json:"code,omitempty" jsonschema:"for a new field: lower-case latin letters, digits and _, starting with a letter, up to 40 characters; it never changes"`
		Entity     domain.FieldEntity      `json:"entity,omitempty" jsonschema:"for a new field: ownership"`
		Names      domain.LocalizedText    `json:"names,omitempty" jsonschema:"the name per language, in the community's languages; replaces the languages given"`
		Hint       *domain.LocalizedText   `json:"hint,omitempty" jsonschema:"how to fill it in, per language (replaces the whole hint)"`
		Type       *domain.FieldType       `json:"type,omitempty" jsonschema:"changes only while no record has a value"`
		Options    *[]domain.FieldOption   `json:"options,omitempty" jsonschema:"for single and multiple: the whole list, each {id, names}; ids are lower-case latin, digits, - and _; an option in use cannot be removed"`
		Rules      *domain.FieldRules      `json:"rules,omitempty" jsonschema:"the whole rules: required, unique, pattern (RE2 a text must match whole, e.g. \\d{13}), min/max (number), maxLength (text)"`
		Visibility *domain.FieldVisibility `json:"visibility,omitempty"`
		Searchable *bool                   `json:"searchable,omitempty"`
		ListColumn *bool                   `json:"list_column,omitempty"`
		Export     *bool                   `json:"export,omitempty"`
		SortOrder  *int                    `json:"sort_order,omitempty"`
		Archived   *bool                   `json:"archived,omitempty" jsonschema:"true archives it (hidden with its values), false restores it"`
	}
)

func toFieldOut(d domain.FieldDef, filled int) fieldOut {
	return fieldOut{ID: d.ID, Code: d.Code, Entity: d.Entity, Names: d.Names, Hint: d.Hint, Type: d.Type, Options: d.Options, Rules: d.Rules,
		Visibility: d.Visibility, Searchable: d.Searchable, ListColumn: d.ListColumn, Export: d.Export, SortOrder: d.SortOrder,
		Archived: d.Archived, Filled: filled}
}

func (t tools) addFields(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "fields_list", Description: "List the community's custom fields (archived ones too): " +
		"fields admins define for a kind of record, such as a property registry number or an ownership record number on owners' " +
		"ownership records, with their type, rules and how many records have a value. The values themselves are for admins in the " +
		"panel (Property → Fields, and each ownership record); admins fill them in there or import them from a file."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (fieldListOut, error) {
			defs, err := d.Fields.Defs(ctx, "", true)
			if err != nil {
				return fieldListOut{}, err
			}
			stats, err := d.Fields.Stats(ctx)
			if err != nil {
				return fieldListOut{}, err
			}
			out := fieldListOut{Fields: make([]fieldOut, 0, len(defs)), Types: domain.FieldTypes, On: domain.FieldEntities}
			for _, f := range defs {
				out.Fields = append(out.Fields, toFieldOut(f, stats[f.ID]))
			}
			return out, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "fields_save", Description: "Create a custom field (omit id; code, entity, names and type " +
		"required) or change one: only the fields given change. Write names in the community's languages (site_get). Fields are " +
		"archived, never deleted. Use a text type with a pattern for registry numbers (digits only keeps leading zeros)."},
		handler(t, func(ctx context.Context, a domain.Actor, in fieldSaveIn) (fieldOut, error) {
			fi := domain.FieldInput{Code: in.Code, Entity: in.Entity, Hint: in.Hint, Type: in.Type, Options: in.Options, Rules: in.Rules,
				Visibility: in.Visibility, Searchable: in.Searchable, ListColumn: in.ListColumn, Export: in.Export, SortOrder: in.SortOrder,
				Archived: in.Archived}
			if in.ID == 0 {
				fi.Names = in.Names
				f, err := d.Fields.CreateDef(ctx, fi, a)
				return toFieldOut(f, 0), err
			}
			cur, err := d.Fields.Def(ctx, in.ID)
			if err != nil {
				return fieldOut{}, err
			}
			if in.Names != nil {
				fi.Names = merge(cur.Names, in.Names)
			}
			f, err := d.Fields.UpdateDef(ctx, in.ID, fi, a)
			if err != nil {
				return fieldOut{}, err
			}
			stats, err := d.Fields.Stats(ctx)
			return toFieldOut(f, stats[f.ID]), err
		}))
}
