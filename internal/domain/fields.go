package domain

import (
	"context"
	"encoding/json"
	"net/mail"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/storage"
)

// Custom fields (#382): fields an admin defines for the community (a code, a type, rules) and attaches to one kind
// of record. The code knows nothing of any particular field: a community adds the registry numbers, account numbers
// or dates it needs. v1 offers them on ownership records (a registry number belongs to the record "who owns this
// premise and in what share", not to the person nor to the premise); person and premise are reserved for the same
// mechanism.

// FieldEntity is the kind of record a field is attached to.
type FieldEntity string

// Field entities.
const (
	FieldOnOwnership FieldEntity = "ownership"
	FieldOnPerson    FieldEntity = "person"
	FieldOnPremise   FieldEntity = "premise"
)

// FieldEntities are the entities fields can be attached to now.
var FieldEntities = []FieldEntity{FieldOnOwnership}

// Offered reports whether fields can be attached to the entity now.
func (e FieldEntity) Offered() bool { return slices.Contains(FieldEntities, e) }

// FieldType is what a field holds.
type FieldType string

// Field types.
const (
	FieldText     FieldType = "text"     // one line
	FieldNumber   FieldType = "number"   // a decimal number
	FieldDate     FieldType = "date"     // YYYY-MM-DD
	FieldYesNo    FieldType = "yes_no"   // true or false
	FieldSingle   FieldType = "single"   // one of the options
	FieldMultiple FieldType = "multiple" // several of the options
	FieldPhone    FieldType = "phone"    // a phone number, normalised to E.164
	FieldEmail    FieldType = "email"    // an e-mail address
	FieldURL      FieldType = "url"      // an http(s) link
)

// FieldTypes are the types in display order.
var FieldTypes = []FieldType{FieldText, FieldNumber, FieldDate, FieldYesNo, FieldSingle, FieldMultiple, FieldPhone, FieldEmail, FieldURL}

// Valid reports a known type.
func (t FieldType) Valid() bool { return slices.Contains(FieldTypes, t) }

func (t FieldType) hasOptions() bool { return t == FieldSingle || t == FieldMultiple }

// FieldVisibility says who sees a field's values besides admins.
type FieldVisibility string

// Field visibilities.
const (
	FieldForAdmins FieldVisibility = "admins" // only the panel (admins and operators)
	FieldForSelf   FieldVisibility = "self"   // also the person the record is about, in their cabinet
)

// FieldOption is a choice of a single or multiple field.
type FieldOption struct {
	ID    string        `json:"id"`
	Names LocalizedText `json:"names"`
}

// FieldRules are the checks a value passes before it is stored.
type FieldRules struct {
	// Required refuses clearing the value; records without one may still exist (until an import fills them).
	Required bool `json:"required,omitempty"`
	// Unique refuses a value another record of the field already has.
	Unique bool `json:"unique,omitempty"`
	// Pattern is a regular expression (RE2) a text value must match whole, such as `\d{13}`.
	Pattern string `json:"pattern,omitempty"`
	// Min and Max bound a number.
	Min *float64 `json:"min,omitempty"`
	Max *float64 `json:"max,omitempty"`
	// MaxLength bounds a text (characters); 0 = fieldTextMax.
	MaxLength int `json:"maxLength,omitempty"`
}

// FieldDef is a field an admin defined.
type FieldDef struct {
	ID     int64
	Code   string
	Entity FieldEntity
	Names  LocalizedText
	// Hint says how to fill it in (a format, where to find the number).
	Hint       LocalizedText
	Type       FieldType
	Options    []FieldOption
	Rules      FieldRules
	Visibility FieldVisibility
	// Searchable: the people and owners search finds records by the value.
	Searchable bool
	// ListColumn: shown with the record in lists.
	ListColumn bool
	// Export: a column in the exports (the register of ownership).
	Export bool
	// Sensitive: the value is sealed at rest and never leaves the server in lists, cards, exports, modules or MCP;
	// a holder of property.sensitive opens it one at a time (audited). It is not searchable and not shown to the
	// person in their cabinet.
	Sensitive bool
	SortOrder int
	Archived  bool
	CreatedBy *int64
	CreatedAt time.Time
	UpdatedAt time.Time
}

// FieldValue is a stored value: Value is the canonical text, Search its lower-cased form.
type FieldValue struct {
	FieldID  int64
	EntityID int64
	Value    string
	Search   string
	// Sealed is a sensitive field's value, encrypted; Value is then its keyed hash and Search is empty.
	Sealed    []byte
	UpdatedBy *int64
	UpdatedAt time.Time
}

// FieldStat is how many records of a field's entity have a value.
type FieldStat struct {
	FieldID int64
	Filled  int
}

// FieldRepo stores the fields and their values.
type FieldRepo interface {
	// Defs returns the fields of an entity ("" = all), in display order; archived ones only when asked.
	Defs(ctx context.Context, entity FieldEntity, archived bool) ([]FieldDef, error)
	Def(ctx context.Context, id int64) (FieldDef, error)
	CreateDef(ctx context.Context, d *FieldDef) error
	UpdateDef(ctx context.Context, d *FieldDef) error
	// Values returns the values of the records with these ids for these fields.
	Values(ctx context.Context, fieldIDs, entityIDs []int64) ([]FieldValue, error)
	// SetValue stores a value (replacing the record's old one); DeleteValue removes it.
	SetValue(ctx context.Context, v FieldValue) error
	DeleteValue(ctx context.Context, fieldID, entityID int64) error
	// Find returns the records of a field whose value is exactly this canonical text.
	Find(ctx context.Context, fieldID int64, value string) ([]int64, error)
	// Holders returns the records that hold this canonical text for the Unique rule: every record but a rejected
	// ownership (a decision kept as a fact, which claims nothing).
	Holders(ctx context.Context, fieldID int64, value string) ([]int64, error)
	// Duplicated says whether two holders (see Holders) share a value of the field.
	Duplicated(ctx context.Context, fieldID int64) (bool, error)
	// Stats counts the values of every field.
	Stats(ctx context.Context) ([]FieldStat, error)
}

// Audit actions of the fields.
const (
	ActFieldCreated  = "field.created"
	ActFieldUpdated  = "field.updated"
	ActFieldArchived = "field.archived"
	ActFieldRestored = "field.restored"
	// ActFieldValues is a change of a record's values (target: the record, such as ownership:12).
	ActFieldValues = "field.values"
	// ActFieldsImported is a file import of values.
	ActFieldsImported = "field.imported"
)

// FieldsChangedTopic is the core event (bus:fields.changed) of a record whose values changed.
const FieldsChangedTopic = "fields.changed"

// FieldTopicPrefix starts the core events about fields.
const FieldTopicPrefix = "fields."

// Limits of a field.
const (
	maxFieldCode    = 40
	maxFieldName    = 100
	maxFieldHint    = 300
	maxFieldOptions = 50
	maxFieldPattern = 200
	fieldTextMax    = 500
	// MaxFields is how many fields a community may define (archived ones count).
	MaxFields = 100
)

var fieldCodeRe = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

var optionIDRe = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,39}$`)

// FieldService keeps the fields and their values.
type FieldService struct {
	R   Repos
	Now Clock
	// Region is the default region of phone numbers ("UA").
	Region string
	// Property keeps the ownership records; values on them need the property module on.
	Property *PropertyService
	// Events tells modules a record's values changed (bus:fields.changed); may be nil.
	Events func(ctx context.Context, topic string, payload map[string]any)
}

func (s *FieldService) audit(ctx context.Context, a Actor, action, target string, d map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: target, Details: a.AuditDetails(d), IP: a.IP})
}

// FieldTarget is the audit target of a field.
func FieldTarget(id int64) string { return "field:" + strconv.FormatInt(id, 10) }

// EntityTarget is the audit target of a record of an entity.
func EntityTarget(e FieldEntity, id int64) string {
	switch e {
	case FieldOnOwnership:
		return OwnershipTarget(id)
	case FieldOnPerson:
		return "user:" + strconv.FormatInt(id, 10)
	}
	return string(e) + ":" + strconv.FormatInt(id, 10)
}

// Defs returns the fields of an entity ("" = all), archived ones only when asked.
func (s *FieldService) Defs(ctx context.Context, entity FieldEntity, archived bool) ([]FieldDef, error) {
	return s.R.Fields.Defs(ctx, entity, archived)
}

// Def returns one field.
func (s *FieldService) Def(ctx context.Context, id int64) (FieldDef, error) {
	return s.R.Fields.Def(ctx, id)
}

// DefByCode returns the field with a code, archived or not.
func (s *FieldService) DefByCode(ctx context.Context, code string) (FieldDef, error) {
	all, err := s.R.Fields.Defs(ctx, "", true)
	if err != nil {
		return FieldDef{}, err
	}
	for _, d := range all {
		if d.Code == code {
			return d, nil
		}
	}
	return FieldDef{}, ErrNotFound
}

// FieldInput is a field's settings; nil ones stay on update. Code and Entity are set on create only.
type FieldInput struct {
	Code       string
	Entity     FieldEntity
	Names      LocalizedText
	Hint       *LocalizedText
	Type       *FieldType
	Options    *[]FieldOption
	Rules      *FieldRules
	Visibility *FieldVisibility
	Searchable *bool
	ListColumn *bool
	Export     *bool
	Sensitive  *bool
	SortOrder  *int
	Archived   *bool
}

func checkFieldText(v validation, field string, t LocalizedText, maxLen int, required bool) LocalizedText {
	out := LocalizedText{}
	for lang, text := range t {
		text = cleanText(text)
		if text == "" {
			continue
		}
		if !localeRe.MatchString(lang) {
			v.add(field, "invalid")
			continue
		}
		if utf8.RuneCountInString(text) > maxLen {
			v.add(field, "too_long")
		}
		out[lang] = text
	}
	if required && len(out) == 0 {
		v.add(field, "required")
	}
	return out
}

var localeRe = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})?$`)

// check validates a whole definition.
func (d *FieldDef) check(v validation) {
	d.Names = checkFieldText(v, "names", d.Names, maxFieldName, true)
	d.Hint = checkFieldText(v, "hint", d.Hint, maxFieldHint, false)
	if !d.Type.Valid() {
		v.add("type", "invalid")
	}
	if d.Visibility == "" {
		d.Visibility = FieldForAdmins
	}
	if d.Visibility != FieldForAdmins && d.Visibility != FieldForSelf {
		v.add("visibility", "invalid")
	}
	if d.Sensitive {
		// Never in the cabinet and never matched by a partial search.
		if d.Visibility == FieldForSelf {
			v.add("visibility", "sensitive")
		}
		d.Searchable = false
	}
	if d.Type.hasOptions() {
		if len(d.Options) == 0 {
			v.add("options", "required")
		}
		if len(d.Options) > maxFieldOptions {
			v.add("options", "too_many")
		}
		seen := map[string]bool{}
		for i := range d.Options {
			o := &d.Options[i]
			o.ID = strings.TrimSpace(o.ID)
			if !optionIDRe.MatchString(o.ID) || seen[o.ID] {
				v.add("options", "invalid")
			}
			seen[o.ID] = true
			o.Names = checkFieldText(v, "options", o.Names, maxFieldName, true)
		}
	} else {
		d.Options = nil
	}
	r := &d.Rules
	r.Pattern = strings.TrimSpace(r.Pattern)
	if r.Pattern != "" {
		if d.Type != FieldText {
			v.add("rules.pattern", "invalid")
		} else if len(r.Pattern) > maxFieldPattern {
			v.add("rules.pattern", "too_long")
		} else if _, err := regexp.Compile(`^(?:` + r.Pattern + `)$`); err != nil {
			v.add("rules.pattern", "invalid")
		}
	}
	if (r.Min != nil || r.Max != nil) && d.Type != FieldNumber {
		v.add("rules.min", "invalid")
	}
	if r.Min != nil && r.Max != nil && *r.Min > *r.Max {
		v.add("rules.max", "out_of_range")
	}
	if r.MaxLength < 0 || r.MaxLength > fieldTextMax {
		v.add("rules.maxLength", "out_of_range")
	}
	if r.Unique && (d.Type == FieldYesNo || d.Type == FieldMultiple) {
		v.add("rules.unique", "invalid")
	}
}

func fieldDetails(d FieldDef) map[string]any {
	return map[string]any{"code": d.Code, "entity": d.Entity, "names": d.Names, "type": d.Type, "options": d.Options,
		"rules": d.Rules, "visibility": d.Visibility, "searchable": d.Searchable, "listColumn": d.ListColumn, "export": d.Export,
		"archived": d.Archived, "sensitive": d.Sensitive}
}

// CreateDef defines a field. The code stays for good: modules, exports and imports name the field by it.
func (s *FieldService) CreateDef(ctx context.Context, in FieldInput, a Actor) (FieldDef, error) {
	d := FieldDef{Code: strings.TrimSpace(in.Code), Entity: in.Entity, Names: in.Names, Searchable: true, Export: true,
		Visibility: FieldForAdmins, CreatedBy: a.UserID}
	applyFieldInput(&d, in)
	v := validation{}
	if len(d.Code) > maxFieldCode || !fieldCodeRe.MatchString(d.Code) {
		v.add("code", "invalid")
	}
	if !d.Entity.Offered() {
		v.add("entity", "invalid")
	}
	d.check(v)
	if err := v.err(); err != nil {
		return FieldDef{}, err
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		all, err := s.R.Fields.Defs(ctx, "", true)
		if err != nil {
			return err
		}
		if len(all) >= MaxFields {
			return &ValidationError{Fields: map[string]string{"code": "too_many"}}
		}
		for _, x := range all {
			if x.Code == d.Code {
				return &ValidationError{Fields: map[string]string{"code": "taken"}}
			}
		}
		if in.SortOrder == nil {
			d.SortOrder = len(all)
		}
		d.CreatedAt, d.UpdatedAt = s.Now(), s.Now()
		if err := s.R.Fields.CreateDef(ctx, &d); err != nil {
			return err
		}
		return s.audit(ctx, a, ActFieldCreated, FieldTarget(d.ID), fieldDetails(d))
	})
	return d, err
}

func applyFieldInput(d *FieldDef, in FieldInput) {
	if in.Names != nil {
		d.Names = in.Names
	}
	if in.Hint != nil {
		d.Hint = *in.Hint
	}
	if in.Type != nil {
		d.Type = *in.Type
	}
	if in.Options != nil {
		d.Options = slices.Clone(*in.Options)
	}
	if in.Rules != nil {
		d.Rules = *in.Rules
	}
	if in.Visibility != nil {
		d.Visibility = *in.Visibility
	}
	if in.Searchable != nil {
		d.Searchable = *in.Searchable
	}
	if in.ListColumn != nil {
		d.ListColumn = *in.ListColumn
	}
	if in.Export != nil {
		d.Export = *in.Export
	}
	if in.Sensitive != nil {
		d.Sensitive = *in.Sensitive
	}
	if in.SortOrder != nil {
		d.SortOrder = *in.SortOrder
	}
	if in.Archived != nil {
		d.Archived = *in.Archived
	}
}

// UpdateDef changes a field. The type changes only while no record has a value (stored values would no longer
// read); an option with values cannot be removed. Archiving hides the field and its values; nothing is deleted.
func (s *FieldService) UpdateDef(ctx context.Context, id int64, in FieldInput, a Actor) (FieldDef, error) {
	var out FieldDef
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		d, err := s.R.Fields.Def(ctx, id)
		if err != nil {
			return err
		}
		before := d
		applyFieldInput(&d, in)
		v := validation{}
		d.check(v)
		if err := v.err(); err != nil {
			return err
		}
		if d.Type != before.Type || d.Sensitive != before.Sensitive || d.Rules.Unique && !before.Rules.Unique ||
			len(optionsRemoved(before.Options, d.Options)) > 0 {
			vals, err := s.R.Fields.Values(ctx, []int64{id}, nil)
			if err != nil {
				return err
			}
			if d.Type != before.Type && len(vals) > 0 {
				return &ValidationError{Fields: map[string]string{"type": "has_values"}}
			}
			// Stored values are either sealed or plain: the flag changes only while there are none.
			if d.Sensitive != before.Sensitive && len(vals) > 0 {
				return &ValidationError{Fields: map[string]string{"sensitive": "has_values"}}
			}
			if removed := optionsRemoved(before.Options, d.Options); len(removed) > 0 {
				for _, x := range vals {
					for _, c := range valueChoices(d.Type, x.Value) {
						if slices.Contains(removed, c) {
							return &ValidationError{Fields: map[string]string{"options": "has_values"}}
						}
					}
				}
			}
			if d.Rules.Unique && !before.Rules.Unique {
				dup, err := s.R.Fields.Duplicated(ctx, id)
				if err != nil {
					return err
				}
				if dup {
					return &ValidationError{Fields: map[string]string{"rules.unique": "has_duplicates"}}
				}
			}
		}
		if fieldDetailsEqual(before, d) && before.SortOrder == d.SortOrder && before.Hint.equal(d.Hint) {
			out = d
			return nil
		}
		d.UpdatedAt = s.Now()
		if err := s.R.Fields.UpdateDef(ctx, &d); err != nil {
			return err
		}
		action := ActFieldUpdated
		switch {
		case d.Archived && !before.Archived:
			action = ActFieldArchived
		case !d.Archived && before.Archived:
			action = ActFieldRestored
		}
		out = d
		return s.audit(ctx, a, action, FieldTarget(id), map[string]any{"before": fieldDetails(before), "after": fieldDetails(d)})
	})
	return out, err
}

func (t LocalizedText) equal(o LocalizedText) bool {
	if len(t) != len(o) {
		return false
	}
	for k, v := range t {
		if o[k] != v {
			return false
		}
	}
	return true
}

func fieldDetailsEqual(a, b FieldDef) bool {
	x, _ := json.Marshal(fieldDetails(a))
	y, _ := json.Marshal(fieldDetails(b))
	return string(x) == string(y)
}

func optionsRemoved(before, after []FieldOption) []string {
	var out []string
	for _, o := range before {
		if !slices.ContainsFunc(after, func(x FieldOption) bool { return x.ID == o.ID }) {
			out = append(out, o.ID)
		}
	}
	return out
}

// valueChoices are the option ids of a stored single or multiple value.
func valueChoices(t FieldType, value string) []string {
	switch t {
	case FieldSingle:
		return []string{value}
	case FieldMultiple:
		var out []string
		_ = json.Unmarshal([]byte(value), &out)
		return out
	}
	return nil
}

// --- values

// Normalize reads a value given as JSON (a string, a number, true/false, a list of option ids; null or "" clears)
// and returns its canonical text ("" = clear) or the reason it is refused: invalid, too_long, pattern, out_of_range,
// unknown_option.
func (d FieldDef) Normalize(raw json.RawMessage, region string) (string, string) {
	t := strings.TrimSpace(string(raw))
	if t == "" || t == "null" {
		return "", ""
	}
	var x any
	if err := json.Unmarshal([]byte(t), &x); err != nil {
		return "", "invalid"
	}
	return d.normalize(x, region)
}

// NormalizeText reads a value typed as text (a cell of an import file): a number in either decimal notation, yes/no
// in English or Ukrainian, several options separated by commas or semicolons, options by id or name.
func (d FieldDef) NormalizeText(text, region string) (string, string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", ""
	}
	switch d.Type {
	case FieldNumber:
		n, err := strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(text, " ", ""), ",", "."), 64)
		if err != nil {
			return "", "invalid"
		}
		return d.normalize(n, region)
	case FieldYesNo:
		switch normText(text) {
		case "true", "yes", "y", "1", "так", "т", "+":
			return d.normalize(true, region)
		case "false", "no", "n", "0", "ні", "н", "-":
			return d.normalize(false, region)
		}
		return "", "invalid"
	case FieldSingle:
		return d.normalize(d.optionByText(text), region)
	case FieldMultiple:
		var ids []any
		for part := range strings.FieldsFuncSeq(text, func(r rune) bool { return r == ',' || r == ';' }) {
			if p := strings.TrimSpace(part); p != "" {
				ids = append(ids, d.optionByText(p))
			}
		}
		return d.normalize(ids, region)
	}
	return d.normalize(text, region)
}

func (d FieldDef) optionByText(text string) string {
	t := normText(text)
	for _, o := range d.Options {
		if o.ID == text {
			return o.ID
		}
		for _, n := range o.Names {
			if normText(n) == t {
				return o.ID
			}
		}
	}
	return text
}

func (d FieldDef) normalize(x any, region string) (string, string) {
	switch d.Type {
	case FieldNumber:
		n, ok := x.(float64)
		if !ok {
			s, isStr := x.(string)
			if !isStr {
				return "", "invalid"
			}
			var err error
			if n, err = strconv.ParseFloat(strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), ",", "."), 64); err != nil {
				return "", "invalid"
			}
		}
		if d.Rules.Min != nil && n < *d.Rules.Min || d.Rules.Max != nil && n > *d.Rules.Max {
			return "", "out_of_range"
		}
		return strconv.FormatFloat(n, 'f', -1, 64), ""
	case FieldYesNo:
		b, ok := x.(bool)
		if !ok {
			return "", "invalid"
		}
		return strconv.FormatBool(b), ""
	case FieldMultiple:
		list, ok := x.([]any)
		if !ok {
			return "", "invalid"
		}
		ids := []string{}
		for _, e := range list {
			id, ok := e.(string)
			if !ok {
				return "", "invalid"
			}
			if !slices.ContainsFunc(d.Options, func(o FieldOption) bool { return o.ID == id }) {
				return "", "unknown_option"
			}
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		if len(ids) == 0 {
			return "", ""
		}
		slices.SortFunc(ids, func(a, b string) int {
			return slices.IndexFunc(d.Options, func(o FieldOption) bool { return o.ID == a }) -
				slices.IndexFunc(d.Options, func(o FieldOption) bool { return o.ID == b })
		})
		out, _ := json.Marshal(ids)
		return string(out), ""
	}
	s, ok := x.(string)
	if !ok {
		if n, isNum := x.(float64); isNum && (d.Type == FieldText || d.Type == FieldPhone) {
			s = strconv.FormatFloat(n, 'f', -1, 64)
		} else {
			return "", "invalid"
		}
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return "", ""
	}
	switch d.Type {
	case FieldText:
		s = cleanText(s)
		limit := d.Rules.MaxLength
		if limit == 0 {
			limit = fieldTextMax
		}
		if utf8.RuneCountInString(s) > limit {
			return "", "too_long"
		}
		if d.Rules.Pattern != "" {
			if re, err := regexp.Compile(`^(?:` + d.Rules.Pattern + `)$`); err != nil || !re.MatchString(s) {
				return "", "pattern"
			}
		}
		return s, ""
	case FieldDate:
		if _, err := ParseDay(s); err != nil {
			return "", "invalid"
		}
		return s, ""
	case FieldSingle:
		if !slices.ContainsFunc(d.Options, func(o FieldOption) bool { return o.ID == s }) {
			return "", "unknown_option"
		}
		return s, ""
	case FieldPhone:
		p, err := NormalizePhone(s, region)
		if err != nil {
			return "", "invalid"
		}
		return p, ""
	case FieldEmail:
		addr, err := mail.ParseAddress(s)
		if err != nil || addr.Address != s || len(s) > 254 {
			return "", "invalid"
		}
		return s, ""
	case FieldURL:
		u, err := url.Parse(s)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || len(s) > 2000 {
			return "", "invalid"
		}
		return s, ""
	}
	return "", "invalid"
}

// Typed returns a stored value as JSON gives it: a string, a number, true/false or a list of option ids.
func (d FieldDef) Typed(value string) any {
	switch d.Type {
	case FieldNumber:
		if n, err := strconv.ParseFloat(value, 64); err == nil {
			return n
		}
	case FieldYesNo:
		return value == "true"
	case FieldMultiple:
		return valueChoices(d.Type, value)
	}
	return value
}

// Display writes a stored value for people: options by their names in the language (else any name), yes/no as
// "так"/"yes" by the language's words given.
func (d FieldDef) Display(value, lang string, yes, no string) string {
	name := func(id string) string {
		for _, o := range d.Options {
			if o.ID == id {
				if n := o.Names[lang]; n != "" {
					return n
				}
				for _, n := range o.Names {
					return n
				}
			}
		}
		return id
	}
	switch d.Type {
	case FieldYesNo:
		if value == "true" {
			return yes
		}
		return no
	case FieldSingle:
		return name(value)
	case FieldMultiple:
		var parts []string
		for _, id := range valueChoices(d.Type, value) {
			parts = append(parts, name(id))
		}
		return strings.Join(parts, ", ")
	}
	return value
}

// Name is the field's name in the language, else any name, else its code.
func (d FieldDef) Name(lang string) string {
	if n := d.Names[lang]; n != "" {
		return n
	}
	for _, n := range d.Names {
		return n
	}
	return d.Code
}

// NormSearch is a search word as custom field values are kept for search: lower-cased, apostrophes folded, spaces
// collapsed.
func NormSearch(s string) string { return normText(s) }

// searchText is what search matches a value by.
func searchText(d FieldDef, value string) string {
	if d.Type == FieldMultiple {
		return normText(strings.Join(valueChoices(d.Type, value), " "))
	}
	return normText(value)
}

// RecordValues are the values of one record, by field code.
type RecordValues map[string]any

// Values returns the values of the records with these ids, by record and field code, typed (see Typed). Archived
// fields are left out.
func (s *FieldService) Values(ctx context.Context, entity FieldEntity, ids []int64) (map[int64]RecordValues, error) {
	out := map[int64]RecordValues{}
	if len(ids) == 0 {
		return out, nil
	}
	defs, err := s.R.Fields.Defs(ctx, entity, false)
	if err != nil || len(defs) == 0 {
		return out, err
	}
	byID := map[int64]FieldDef{}
	fids := make([]int64, 0, len(defs))
	for _, d := range defs {
		byID[d.ID] = d
		fids = append(fids, d.ID)
	}
	vals, err := s.R.Fields.Values(ctx, fids, ids)
	if err != nil {
		return nil, err
	}
	for _, v := range vals {
		d := byID[v.FieldID]
		if out[v.EntityID] == nil {
			out[v.EntityID] = RecordValues{}
		}
		if d.Sensitive {
			out[v.EntityID][d.Code] = SensitiveValue{Sensitive: true}
			continue
		}
		out[v.EntityID][d.Code] = d.Typed(v.Value)
	}
	return out, nil
}

// SelfValue is a value its owner may see in their cabinet (a field with visibility "self").
type SelfValue struct {
	Names   LocalizedText
	Type    FieldType
	Options []FieldOption
	Value   any
}

// SelfValues returns the values of fields the owner sees, by ownership record, in the fields' order.
func (s *FieldService) SelfValues(ctx context.Context, ids []int64) (map[int64][]SelfValue, error) {
	out := map[int64][]SelfValue{}
	defs, err := s.R.Fields.Defs(ctx, FieldOnOwnership, false)
	if err != nil {
		return nil, err
	}
	shown := slices.DeleteFunc(defs, func(d FieldDef) bool { return d.Visibility != FieldForSelf || d.Sensitive })
	raw, err := s.RawValues(ctx, shown, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		for _, d := range shown {
			if v, ok := raw[id][d.ID]; ok {
				out[id] = append(out[id], SelfValue{Names: d.Names, Type: d.Type, Options: d.Options, Value: d.Typed(v)})
			}
		}
	}
	return out, nil
}

// RawValues returns the canonical values of the records with these ids, by record and field id, archived fields
// too. Sensitive values come opened: a caller shows them only to a holder of property.sensitive.
func (s *FieldService) RawValues(ctx context.Context, defs []FieldDef, ids []int64) (map[int64]map[int64]string, error) {
	out := map[int64]map[int64]string{}
	if len(defs) == 0 || len(ids) == 0 {
		return out, nil
	}
	fids := make([]int64, 0, len(defs))
	for _, d := range defs {
		fids = append(fids, d.ID)
	}
	vals, err := s.R.Fields.Values(ctx, fids, ids)
	if err != nil {
		return nil, err
	}
	for _, v := range vals {
		if out[v.EntityID] == nil {
			out[v.EntityID] = map[int64]string{}
		}
		if v.Sealed != nil {
			text, err := s.openValue(v)
			if err != nil {
				return nil, err
			}
			out[v.EntityID][v.FieldID] = text
			continue
		}
		out[v.EntityID][v.FieldID] = v.Value
	}
	return out, nil
}

// entityExists checks the record a value is for and that its module is on.
func (s *FieldService) entityExists(ctx context.Context, e FieldEntity, id int64) error {
	switch e {
	case FieldOnOwnership:
		if s.Property != nil {
			if err := s.Property.require(ctx); err != nil {
				return err
			}
		}
		_, err := s.R.Property.Ownership(ctx, id)
		return err
	case FieldOnPerson:
		_, err := s.R.Users.Get(ctx, id)
		return err
	case FieldOnPremise:
		_, err := s.R.Premises.Get(ctx, id)
		return err
	}
	return ErrNotFound
}

// FieldChange is one value's change: Before and After are canonical texts ("" = none).
type FieldChange struct {
	Code          string
	Before, After string
}

// SetValues changes the values of one record: vals maps a field code to its new value as JSON (null or "" clears
// it); fields not named stay. Every field must be of the record's entity and not archived. All values are checked
// first, so either every change is stored or none; refusals come as fields.<code>.
func (s *FieldService) SetValues(ctx context.Context, entity FieldEntity, id int64, vals map[string]json.RawMessage, a Actor) (RecordValues, error) {
	var out RecordValues
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.entityExists(ctx, entity, id); err != nil {
			return err
		}
		defs, err := s.R.Fields.Defs(ctx, entity, false)
		if err != nil {
			return err
		}
		texts := map[string]string{}
		v := validation{}
		byCode := map[string]FieldDef{}
		for _, d := range defs {
			byCode[d.Code] = d
		}
		for code, raw := range vals {
			d, ok := byCode[code]
			if !ok {
				v.add("fields."+code, "unknown")
				continue
			}
			t, reason := d.Normalize(raw, s.Region)
			if reason != "" {
				v.add("fields."+code, reason)
				continue
			}
			texts[code] = t
		}
		if err := v.err(); err != nil {
			return err
		}
		if _, err := s.apply(ctx, entity, id, byCode, texts, a, nil); err != nil {
			return err
		}
		got, err := s.Values(ctx, entity, []int64{id})
		out = got[id]
		if out == nil {
			out = RecordValues{}
		}
		return err
	})
	return out, err
}

// apply stores canonical texts on a record (inside the caller's transaction): it checks Required and Unique, writes
// the audit entry and queues the module event. It returns the changes made.
func (s *FieldService) apply(ctx context.Context, entity FieldEntity, id int64, byCode map[string]FieldDef, texts map[string]string,
	a Actor, extra map[string]any) ([]FieldChange, error) {
	codes := make([]string, 0, len(texts))
	for c := range texts {
		codes = append(codes, c)
	}
	slices.Sort(codes)
	fids := make([]int64, 0, len(codes))
	for _, c := range codes {
		fids = append(fids, byCode[c].ID)
	}
	old, err := s.R.Fields.Values(ctx, fids, []int64{id})
	if err != nil {
		return nil, err
	}
	before := map[int64]string{}
	for _, x := range old {
		before[x.FieldID] = x.Value
	}
	v := validation{}
	var changes []FieldChange
	for _, c := range codes {
		d, t := byCode[c], texts[c]
		if before[d.ID] == s.storedKey(d, t) {
			continue
		}
		if t == "" && d.Rules.Required {
			v.add("fields."+c, "required")
			continue
		}
		if t != "" && d.Rules.Unique {
			ids, err := s.R.Fields.Holders(ctx, d.ID, s.storedKey(d, t))
			if err != nil {
				return nil, err
			}
			if slices.ContainsFunc(ids, func(x int64) bool { return x != id }) {
				v.add("fields."+c, "taken")
				continue
			}
		}
		changes = append(changes, FieldChange{Code: c, Before: before[d.ID], After: t})
		if d.Sensitive { // the change says only that a value was there and is now
			ch := &changes[len(changes)-1]
			ch.Before, ch.After = maskIfSet(ch.Before), maskIfSet(ch.After)
		}
	}
	if err := v.err(); err != nil {
		return nil, err
	}
	if len(changes) == 0 {
		return nil, nil
	}
	now := s.Now()
	details := map[string]any{}
	changed := make([]string, 0, len(changes))
	for _, ch := range changes {
		d := byCode[ch.Code]
		t := texts[ch.Code]
		if t == "" {
			if err := s.R.Fields.DeleteValue(ctx, d.ID, id); err != nil {
				return nil, err
			}
		} else {
			fv := FieldValue{FieldID: d.ID, EntityID: id, Value: t, Search: searchText(d, t), UpdatedBy: a.UserID, UpdatedAt: now}
			if d.Sensitive {
				sealed, err := s.sealValue(d, id, t)
				if err != nil {
					return nil, err
				}
				fv.Value, fv.Search, fv.Sealed = s.storedKey(d, t), "", sealed
			}
			if err := s.R.Fields.SetValue(ctx, fv); err != nil {
				return nil, err
			}
		}
		details[ch.Code] = map[string]any{"before": nilIfEmpty(ch.Before), "after": nilIfEmpty(ch.After)}
		changed = append(changed, ch.Code)
	}
	d := map[string]any{"entity": entity, "fields": details}
	for k, x := range extra {
		d[k] = x
	}
	if err := s.audit(ctx, a, ActFieldValues, EntityTarget(entity, id), d); err != nil {
		return nil, err
	}
	s.event(ctx, entity, id, changed, a)
	return changes, nil
}

// maskIfSet is SensitiveMask for a value that is there, "" for none.
func maskIfSet(s string) string {
	if s == "" {
		return ""
	}
	return SensitiveMask
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// event tells modules a record's values changed, once the transaction commits: which record and the codes of the
// fields that changed, never the values (a module reads those it may with fields.get). Changes on a person's record
// are not sent: modules do not see people.
func (s *FieldService) event(ctx context.Context, entity FieldEntity, id int64, codes []string, a Actor) {
	if s.Events == nil || entity == FieldOnPerson {
		return
	}
	payload := map[string]any{"entity": string(entity), "id": id, "fields": codes}
	if a.Service != "" {
		payload["by_module"] = a.Service
	}
	if entity == FieldOnOwnership {
		if o, err := s.R.Property.Ownership(ctx, id); err == nil {
			payload["premise"] = o.PremiseID
		}
	}
	events := s.Events
	storage.AfterCommitCtx(ctx, func(ctx context.Context) { events(context.WithoutCancel(ctx), FieldsChangedTopic, payload) })
}

// Find returns the records whose value of the field is the value given (as JSON or plain text).
func (s *FieldService) Find(ctx context.Context, code string, raw json.RawMessage) (FieldDef, []int64, error) {
	d, err := s.DefByCode(ctx, code)
	if err != nil {
		return FieldDef{}, nil, err
	}
	t, reason := d.Normalize(raw, s.Region)
	if reason != "" || t == "" {
		var text string
		if json.Unmarshal(raw, &text) == nil {
			t, reason = d.NormalizeText(text, s.Region)
		}
	}
	if reason != "" {
		return d, nil, &ValidationError{Fields: map[string]string{"value": reason}}
	}
	if t == "" {
		return d, []int64{}, nil
	}
	ids, err := s.R.Fields.Find(ctx, d.ID, s.storedKey(d, t))
	return d, ids, err
}

// Stats returns, per field id, how many records have a value.
func (s *FieldService) Stats(ctx context.Context) (map[int64]int, error) {
	list, err := s.R.Fields.Stats(ctx)
	out := map[int64]int{}
	for _, x := range list {
		out[x.FieldID] = x.Filled
	}
	return out, err
}
