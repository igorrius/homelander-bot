package mcpserver

import (
	"context"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Custom fields (#382): an agent defines the fields and sees how many records have a value. With the personal scope it
// also reads the ownership register (property_export) and imports owners and values (property_import).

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
		Sensitive  bool                   `json:"sensitive" jsonschema:"values sealed at rest; never listed, exported or given to modules and agents unmasked; a holder of property.sensitive opens them one at a time in the panel (audited)"`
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
		Sensitive  *bool                   `json:"sensitive,omitempty" jsonschema:"seal the values (taxpayer, passport or account numbers…); changes only while the field has no values; a sensitive field is never searchable nor shown in the cabinet"`
		Export     *bool                   `json:"export,omitempty"`
		SortOrder  *int                    `json:"sort_order,omitempty"`
		Archived   *bool                   `json:"archived,omitempty" jsonschema:"true archives it (hidden with its values), false restores it"`
	}
)

type (
	propertyExportIn struct {
		HouseID *int64 `json:"house_id,omitempty" jsonschema:"one house (stock_overview ids); 0 for the community premises outside houses; omit for all"`
		Day     string `json:"day,omitempty" jsonschema:"the day the register is taken on, YYYY-MM-DD; omit for today"`
		Lang    string `json:"lang,omitempty" jsonschema:"the language of the column names and words: uk or en (default: the community's first language)"`
	}
	propertyExportOut struct {
		CSV        string `json:"csv" jsonschema:"register.csv: a line per owner of each premise (a premise without one has a line with empty owner columns): house, entrance, number, type, area, owner, kind, the owner's taxpayer number (only when the admin who connected you holds property.sensitive), share, valid from, state, who verified and when, documents, then the exported fields"`
		Premises   int    `json:"premises"`
		Ownerships int    `json:"ownerships"`
	}
	propertyImportIn struct {
		CSV    string `json:"csv" jsonschema:"CSV text (comma, semicolon or tab separated; a header line first): premise column (Квартира, Номер, Premise), house column when there are several houses, then any of Власник/ПІБ/Owner, Частка/Share (1/2, 1), Дата реєстрації/Діє з/Registration date (15.03.1998 or 1998-03-15), Вид власника/Owner kind (особа, організація), ІПН/РНОКПП/Tax number (10 digits; needs the property.sensitive permission of the admin who connected you, else the file is refused with sensitive_forbidden) and custom field columns named by code or name. property_export's file is read as it is."`
		DryRun *bool  `json:"dry_run,omitempty" jsonschema:"true by default: say what each line would do and change nothing; false to apply"`
	}
	propertyImportLineOut struct {
		Line     int               `json:"line"`
		Premise  string            `json:"premise"`
		Owner    string            `json:"owner,omitempty"`
		Outcome  string            `json:"outcome" jsonschema:"create (a new record for checking), update (values change) or error"`
		NewOwner bool              `json:"new_owner,omitempty" jsonschema:"the new record's owner card is new too"`
		Share    string            `json:"share,omitempty"`
		Warning  string            `json:"warning,omitempty" jsonschema:"shares_over: the premise's current shares add up to more than 1 after the line"`
		TaxID    bool              `json:"tax_id,omitempty" jsonschema:"the line gives the owner card its taxpayer number (the number is never echoed)"`
		Changes  map[string]string `json:"changes,omitempty" jsonschema:"field code → its new value"`
		Errors   map[string]string `json:"errors,omitempty" jsonschema:"column → why: premise unknown|ambiguous|required; owner none (no record and no name to add one)|unknown|ambiguous|card_ambiguous (several owner cards with that name: add it in the panel); share, validFrom, kind required|invalid; taxId invalid|taken (another owner card has it)|differs (the card has another one)|other_owner (the number's card has another name); a field's code → invalid, pattern, taken (another record has this unique value), duplicate (twice in the file), …"`
	}
	propertyImportOut struct {
		DryRun    bool                    `json:"dry_run"`
		Fields    []string                `json:"fields" jsonschema:"the custom fields the file has columns for"`
		Ignored   []string                `json:"ignored" jsonschema:"columns that are neither the record's nor a field's"`
		Created   int                     `json:"created"`
		NewOwners int                     `json:"new_owners"`
		TaxIDs    int                     `json:"tax_ids" jsonschema:"owner cards that get a taxpayer number"`
		Updated   int                     `json:"updated"`
		Same      int                     `json:"same"`
		Errors    int                     `json:"errors"`
		Lines     []propertyImportLineOut `json:"lines" jsonschema:"the lines that add, change or fail, in file order (at most 1000)"`
	}
)

func toFieldOut(d domain.FieldDef, filled int) fieldOut {
	return fieldOut{ID: d.ID, Code: d.Code, Entity: d.Entity, Names: d.Names, Hint: d.Hint, Type: d.Type, Options: d.Options, Rules: d.Rules,
		Visibility: d.Visibility, Searchable: d.Searchable, ListColumn: d.ListColumn, Sensitive: d.Sensitive, Export: d.Export, SortOrder: d.SortOrder,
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
				Visibility: in.Visibility, Searchable: in.Searchable, ListColumn: in.ListColumn, Sensitive: in.Sensitive, Export: in.Export, SortOrder: in.SortOrder,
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
	if d.Fields.Property == nil {
		return
	}

	mcp.AddTool(s, &mcp.Tool{Name: "property_export", Description: "The ownership register as CSV text, the register.csv of " +
		"the panel's export (no scans): every premise with its current owners' names, kinds, shares, starts, check states and the " +
		"custom fields marked for export. It holds people's names: use it for the admin's task (a check, a move to another " +
		"system, filling numbers), never put it on a site page or in a public report. Each call is in the audit log. property_import " +
		"reads this file back."},
		handler(t, func(ctx context.Context, a domain.Actor, in propertyExportIn) (propertyExportOut, error) {
			b, c, err := d.Fields.Property.RegisterCSV(ctx, domain.ExportRequest{HouseID: in.HouseID, Day: in.Day, Lang: in.Lang}, a)
			if err != nil {
				return propertyExportOut{}, err
			}
			return propertyExportOut{CSV: strings.TrimPrefix(string(b), "\ufeff"), Premises: c.Premises, Ownerships: c.Ownerships}, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "property_import", Description: "Import ownership records and their custom field values from " +
		"CSV text (a register extract, an old table, or another instance's property_export), as the panel's Owners → Fill from a " +
		"file does. dry_run is true by default: it says what each line would do and changes nothing; call again with dry_run false " +
		"to apply, after showing the admin the preview. A line whose record is there fills its fields; a premise with several " +
		"owners finds it by the owner's name or, without a name, by a unique field's value (a record number), any field's value " +
		"(a property number) or the share. A line with the owner's name, share and start whose record is not there adds it, " +
		"pending a check, on the owner card with that name or a new one. It never changes the owner, share or state of a record " +
		"that is there and never deletes anything; a record is verified only with a scan, in the panel. Lines with errors are " +
		"skipped. At most 5000 lines."},
		handler(t, func(ctx context.Context, a domain.Actor, in propertyImportIn) (propertyImportOut, error) {
			dry := in.DryRun == nil || *in.DryRun
			r, err := d.Fields.ImportValues(ctx, []byte(in.CSV), dry, a)
			if err != nil {
				return propertyImportOut{}, err
			}
			out := propertyImportOut{DryRun: dry, Fields: r.Fields, Ignored: r.Ignored, Created: r.Created, NewOwners: r.NewOwners, TaxIDs: r.TaxIDs,
				Updated: r.Updated, Same: r.Same, Errors: r.Errors, Lines: make([]propertyImportLineOut, 0, len(r.Lines))}
			for _, l := range r.Lines {
				lo := propertyImportLineOut{Line: l.Line, Premise: l.Premise, Owner: l.Owner, Outcome: l.Outcome, NewOwner: l.NewOwner,
					Share: l.Share, Warning: l.Warning, TaxID: l.TaxID, Errors: l.Errors}
				if len(l.Changes) > 0 {
					lo.Changes = map[string]string{}
					for _, c := range l.Changes {
						lo.Changes[c.Code] = c.After
					}
				}
				out.Lines = append(out.Lines, lo)
			}
			return out, nil
		}))
}
