package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// ModuleSettingsSchema describes a module's settings: the panel draws the
// form from standard components, and the core checks what is saved.
type ModuleSettingsSchema struct {
	Fields []ModuleSettingField `json:"fields,omitempty"`
}

// ModuleSettingField is one setting.
type ModuleSettingField struct {
	Key      string            `json:"key"`
	Type     string            `json:"type"`
	Label    map[string]string `json:"label"`
	Help     map[string]string `json:"help,omitempty"`
	Required bool              `json:"required,omitempty"`
	Min      *float64          `json:"min,omitempty"` // number: bounds
	Max      *float64          `json:"max,omitempty"`
	Default  json.RawMessage   `json:"default,omitempty"`
	Options  []ModuleOption    `json:"options,omitempty"` // select, multiselect
	Vars     []string          `json:"vars,omitempty"`    // template: the variables it may use
	// Fields are a list's columns: each row of a list setting is an object of them (scalar types only).
	Fields []ModuleSettingField `json:"fields,omitempty"`
	// Permission names, for a person field, the module permission whose holders it offers.
	Permission string `json:"permission,omitempty"`
	// Accept narrows, for a files field, the kinds of files it takes: image, pdf (none: both).
	Accept []string `json:"accept,omitempty"`
}

// ModuleOption is a choice of a select or multiselect setting.
type ModuleOption struct {
	Value string            `json:"value"`
	Label map[string]string `json:"label"`
}

// Setting types. What the module gets: a string for the text kinds, time
// ("HH:MM"), schedule (cron), template, secret, destination
// ("chat:<id>" or "chat:<id>:<topic>") and data_key; {lang: text} for localized_text; a number, a boolean; the
// option value(s); {"from","to"} for time_range; an id for label, house and
// entrance; label ids for labels.
const (
	SettingText          = "text"
	SettingTextarea      = "textarea"
	SettingLocalizedText = "localized_text"
	SettingNumber        = "number"
	SettingBool          = "bool"
	SettingSelect        = "select"
	SettingMultiselect   = "multiselect"
	SettingTime          = "time"
	SettingTimeRange     = "time_range"
	SettingSchedule      = "schedule"
	SettingTemplate      = "template"
	SettingSecret        = "secret"
	SettingDestination   = "destination"
	// SettingDestinations is a list of destinations: where a message action's command works, and where msg.send may post.
	SettingDestinations = "destinations"
	SettingLabel        = "label"
	// SettingLabels is a list of label ids: msg.send may post to all of them at once.
	SettingLabels   = "labels"
	SettingDataKey  = "data_key"
	SettingHouse    = "house"
	SettingEntrance = "entrance"
	// SettingDate is a calendar date, "YYYY-MM-DD".
	SettingDate = "date"
	// SettingColor is a color, "#rrggbb".
	SettingColor = "color"
	// SettingPeriod turns something on by hand or for a period of dates:
	// {"mode": "off"|"on"|"dates", "from", "to", "yearly"}. Dates are
	// "YYYY-MM-DD", or "MM-DD" when yearly (a yearly period may wrap over
	// the new year: from "12-20" to "01-10").
	SettingPeriod = "period"
	// SettingList is repeated rows of sub-fields (Fields); the module gets an array of objects. Min and Max bound the
	// number of rows.
	SettingList = "list"
	// SettingDatetime is a date and a time of day, "YYYY-MM-DDTHH:MM".
	SettingDatetime = "datetime"
	// SettingPerson is one of the people who hold the module permission Permission; the module gets their user id. It
	// needs the manifest's people.read.
	SettingPerson = "person"
	// SettingFiles is photos and PDFs the person uploads (forms only, #499): the module gets the ids of its files in the
	// file store. Max caps how many (default and at most formMaxFiles); Accept narrows the kinds.
	SettingFiles = "files"
)

// formMaxFiles is the most files one files field takes.
const formMaxFiles = 10

var (
	settingTypes = []string{SettingText, SettingTextarea, SettingLocalizedText, SettingNumber, SettingBool, SettingSelect,
		SettingMultiselect, SettingTime, SettingTimeRange, SettingSchedule, SettingTemplate, SettingSecret,
		SettingDestination, SettingDestinations, SettingLabel, SettingLabels, SettingDataKey, SettingHouse, SettingEntrance,
		SettingDate, SettingColor, SettingPeriod, SettingList, SettingDatetime, SettingPerson}
	// listColumnTypes are what a list's columns may be: one value each, no nested lists.
	listColumnTypes = []string{SettingText, SettingTextarea, SettingNumber, SettingBool, SettingSelect, SettingTime,
		SettingDate, SettingDatetime, SettingColor, SettingPerson, SettingLabel, SettingHouse, SettingEntrance}
	settingDatetimeRe = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2})T([01][0-9]|2[0-3]):[0-5][0-9]$`)
	settingTimeRe     = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	// A destination is a chat, or a forum topic of one: chat:<id>[:<topic>].
	settingDestRe  = regexp.MustCompile(`^chat:[1-9][0-9]{0,18}(:[1-9][0-9]{0,18})?$`)
	settingColorRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)
)

func (s ModuleSettingsSchema) check(v validation) {
	checkSettingFields(v, "settings.fields", s.Fields, settingTypes, 50)
}

// checkSettingFields checks a list of fields (a module's settings, a form's fields or a list's columns) under prefix p,
// allowing the given types and at most max fields.
func checkSettingFields(v validation, prefix string, fields []ModuleSettingField, types []string, max int) {
	if len(fields) > max {
		v.add(prefix, "too_many")
	}
	keys := map[string]bool{}
	for i, f := range fields {
		p := prefix + "." + strconv.Itoa(i)
		if !moduleNameRe.MatchString(f.Key) || len(f.Key) > 50 {
			v.add(p+".key", "invalid")
		} else if keys[f.Key] {
			v.add(p+".key", "duplicate")
		}
		keys[f.Key] = true
		if !slices.Contains(types, f.Type) {
			v.add(p+".type", "invalid")
			continue
		}
		checkLocalized(v, p+".label", f.Label, 200, true)
		checkLocalized(v, p+".help", f.Help, 1000, false)
		if f.Type == SettingFiles {
			if f.Min != nil || (f.Max != nil && (*f.Max < 1 || *f.Max > formMaxFiles || *f.Max != float64(int(*f.Max)))) {
				v.add(p+".max", "invalid")
			}
			for _, k := range f.Accept {
				if !slices.Contains(FileKinds, k) {
					v.add(p+".accept", "invalid")
				}
			}
			if len(f.Default) > 0 {
				v.add(p+".default", "invalid")
			}
		} else if len(f.Accept) > 0 {
			v.add(p+".accept", "invalid")
		}
		if (f.Min != nil || f.Max != nil) && f.Type != SettingNumber && f.Type != SettingList && f.Type != SettingFiles {
			v.add(p+".min", "invalid")
		}
		if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
			v.add(p+".max", "invalid")
		}
		if f.Type == SettingList && ((f.Min != nil && (*f.Min < 0 || *f.Min > listMaxRows)) || (f.Max != nil && (*f.Max < 1 || *f.Max > listMaxRows))) {
			v.add(p+".max", "invalid")
		}
		choice := f.Type == SettingSelect || f.Type == SettingMultiselect
		if choice != (len(f.Options) > 0) || len(f.Options) > 100 {
			v.add(p+".options", "invalid")
		}
		values := map[string]bool{}
		for j, o := range f.Options {
			if o.Value == "" || len(o.Value) > 100 || values[o.Value] {
				v.add(p+".options."+strconv.Itoa(j)+".value", "invalid")
			}
			values[o.Value] = true
			checkLocalized(v, p+".options."+strconv.Itoa(j)+".label", o.Label, 200, true)
		}
		if len(f.Vars) > 0 && f.Type != SettingTemplate {
			v.add(p+".vars", "invalid")
		}
		for _, name := range f.Vars {
			if !moduleNameRe.MatchString(name) {
				v.add(p+".vars", "invalid")
			}
		}
		if (f.Permission != "") != (f.Type == SettingPerson) {
			v.add(p+".permission", "invalid")
		}
		if f.Type == SettingList {
			if len(f.Fields) == 0 {
				v.add(p+".fields", "required")
			}
			checkSettingFields(v, p+".fields", f.Fields, listColumnTypes, 20)
		} else if len(f.Fields) > 0 {
			v.add(p+".fields", "invalid")
		}
		if f.Type == SettingSecret && len(f.Default) > 0 {
			v.add(p+".default", "invalid")
		}
		if len(f.Default) > 0 && string(f.Default) != "null" {
			if _, reason := f.value(f.Default); reason != "" {
				v.add(p+".default", reason)
			}
		}
	}
}

// listMaxRows is the most rows a list field holds.
const listMaxRows = 100

// personFields walks fields and the columns of their lists, calling fn for each person field.
func personFields(fields []ModuleSettingField, fn func(f ModuleSettingField)) {
	for _, f := range fields {
		if f.Type == SettingPerson {
			fn(f)
		}
		personFields(f.Fields, fn)
	}
}

// Normalize checks saved settings against the schema and returns them with
// the defaults of missing fields filled in. Unknown keys are refused.
func (s ModuleSettingsSchema) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	in := map[string]json.RawMessage{}
	if len(bytes.TrimSpace(raw)) > 0 && string(raw) != "null" {
		if err := json.Unmarshal(raw, &in); err != nil {
			return nil, &ValidationError{Fields: map[string]string{"settings": "invalid"}}
		}
	}
	v := validation{}
	out := map[string]json.RawMessage{}
	known := map[string]bool{}
	for _, f := range s.Fields {
		known[f.Key] = true
		val, ok := in[f.Key]
		if !ok || string(val) == "null" {
			val, ok = f.Default, len(f.Default) > 0 && string(f.Default) != "null"
		}
		if !ok {
			if f.Required {
				v.add(f.Key, "required")
			}
			continue
		}
		norm, reason := f.value(val)
		if reason != "" {
			v.add(f.Key, reason)
			continue
		}
		out[f.Key] = norm
	}
	for k := range in {
		if !known[k] {
			v.add(k, "unknown")
		}
	}
	if err := v.err(); err != nil {
		return nil, err
	}
	b, err := json.Marshal(out)
	return b, err
}

// Secrets returns the values of the secret settings in normalized settings,
// so the module log can mask them.
func (s ModuleSettingsSchema) Secrets(settings json.RawMessage) []string {
	var m map[string]json.RawMessage
	if json.Unmarshal(settings, &m) != nil {
		return nil
	}
	var out []string
	for _, f := range s.Fields {
		var str string
		if f.Type == SettingSecret && json.Unmarshal(m[f.Key], &str) == nil && str != "" {
			out = append(out, str)
		}
	}
	return out
}

// value checks one setting's value and returns it compacted.
func (f ModuleSettingField) value(raw json.RawMessage) (json.RawMessage, string) {
	var buf bytes.Buffer
	if err := json.Compact(&buf, raw); err != nil {
		return nil, "invalid"
	}
	norm := json.RawMessage(buf.Bytes())
	str := func(maxLen int) string {
		var s string
		if json.Unmarshal(norm, &s) != nil {
			return "invalid"
		}
		if utf8.RuneCountInString(s) > maxLen {
			return "too_long"
		}
		return ""
	}
	id := func() string {
		var n int64
		if json.Unmarshal(norm, &n) != nil || n <= 0 {
			return "invalid"
		}
		return ""
	}
	switch f.Type {
	case SettingText:
		return norm, str(500)
	case SettingTextarea, SettingTemplate:
		return norm, str(5000)
	case SettingSecret:
		return norm, str(1000)
	case SettingDestination:
		var d string
		if json.Unmarshal(norm, &d) != nil || !settingDestRe.MatchString(d) {
			return nil, "invalid"
		}
		return norm, ""
	case SettingLocalizedText:
		var m map[string]string
		if json.Unmarshal(norm, &m) != nil {
			return nil, "invalid"
		}
		for loc, s := range m {
			if !moduleLocaleRe.MatchString(loc) {
				return nil, "invalid"
			}
			if utf8.RuneCountInString(s) > 5000 {
				return nil, "too_long"
			}
		}
		return norm, ""
	case SettingNumber:
		var n float64
		if json.Unmarshal(norm, &n) != nil {
			return nil, "invalid"
		}
		if (f.Min != nil && n < *f.Min) || (f.Max != nil && n > *f.Max) {
			return nil, "out_of_range"
		}
		return norm, ""
	case SettingBool:
		var b bool
		if json.Unmarshal(norm, &b) != nil {
			return nil, "invalid"
		}
		return norm, ""
	case SettingSelect:
		var s string
		if json.Unmarshal(norm, &s) != nil || !f.hasOption(s) {
			return nil, "invalid"
		}
		return norm, ""
	case SettingMultiselect:
		var ss []string
		if json.Unmarshal(norm, &ss) != nil {
			return nil, "invalid"
		}
		for _, s := range ss {
			if !f.hasOption(s) {
				return nil, "invalid"
			}
		}
		return norm, ""
	case SettingTime:
		var s string
		if json.Unmarshal(norm, &s) != nil || !settingTimeRe.MatchString(s) {
			return nil, "invalid"
		}
		return norm, ""
	case SettingTimeRange:
		var r struct{ From, To string }
		if json.Unmarshal(norm, &r) != nil || !settingTimeRe.MatchString(r.From) || !settingTimeRe.MatchString(r.To) {
			return nil, "invalid"
		}
		b, _ := json.Marshal(map[string]string{"from": r.From, "to": r.To})
		return b, ""
	case SettingSchedule:
		var s string
		if json.Unmarshal(norm, &s) != nil || checkCron(s) != nil {
			return nil, "invalid"
		}
		return norm, ""
	case SettingDataKey:
		var s string
		if json.Unmarshal(norm, &s) != nil || len(s) > maxDataKey || !dataKeyRe.MatchString(s) {
			return nil, "invalid"
		}
		return norm, ""
	case SettingLabel, SettingHouse, SettingEntrance, SettingPerson:
		return norm, id()
	case SettingDatetime:
		var s string
		if json.Unmarshal(norm, &s) != nil {
			return nil, "invalid"
		}
		m := settingDatetimeRe.FindStringSubmatch(s)
		if m == nil || !validDate(m[1]) {
			return nil, "invalid"
		}
		return norm, ""
	case SettingList:
		return f.listValue(norm)
	case SettingDate:
		var s string
		if json.Unmarshal(norm, &s) != nil || !validDate(s) {
			return nil, "invalid"
		}
		return norm, ""
	case SettingColor:
		var s string
		if json.Unmarshal(norm, &s) != nil {
			return nil, "invalid"
		}
		s = strings.ToLower(s)
		if !settingColorRe.MatchString(s) {
			return nil, "invalid"
		}
		b, _ := json.Marshal(s)
		return b, ""
	case SettingPeriod:
		p, ok := parsePeriod(norm)
		if !ok {
			return nil, "invalid"
		}
		b, _ := json.Marshal(p)
		return b, ""
	case SettingFiles:
		return f.filesValue(norm)
	case SettingDestinations:
		var ds []string
		if json.Unmarshal(norm, &ds) != nil || len(ds) > 50 {
			return nil, "invalid"
		}
		out := []string{}
		for _, d := range ds {
			if !settingDestRe.MatchString(d) {
				return nil, "invalid"
			}
			if !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
		b, _ := json.Marshal(out)
		return b, ""
	case SettingLabels:
		var ids []int64
		if json.Unmarshal(norm, &ids) != nil || len(ids) > 50 {
			return nil, "invalid"
		}
		seen := map[int64]bool{}
		out := []int64{}
		for _, v := range ids {
			if v <= 0 {
				return nil, "invalid"
			}
			if !seen[v] {
				seen[v] = true
				out = append(out, v)
			}
		}
		b, _ := json.Marshal(out)
		return b, ""
	}
	return nil, "invalid"
}

// listValue checks a list's rows: an array of objects of its columns, each column as a field of its own (required,
// defaults, no unknown keys), within the list's bounds.
func (f ModuleSettingField) listValue(norm json.RawMessage) (json.RawMessage, string) {
	var rows []json.RawMessage
	if json.Unmarshal(norm, &rows) != nil {
		return nil, "invalid"
	}
	max := listMaxRows
	if f.Max != nil {
		max = int(*f.Max)
	}
	if len(rows) > max {
		return nil, "too_many_rows_list"
	}
	if f.Min != nil && len(rows) < int(*f.Min) {
		return nil, "too_few"
	}
	out := make([]json.RawMessage, 0, len(rows))
	for _, r := range rows {
		b, err := ModuleSettingsSchema{Fields: f.Fields}.Normalize(r)
		if err != nil {
			return nil, "invalid"
		}
		out = append(out, b)
	}
	b, _ := json.Marshal(out)
	return b, ""
}

func (f ModuleSettingField) hasOption(v string) bool {
	return slices.ContainsFunc(f.Options, func(o ModuleOption) bool { return o.Value == v })
}

// cronFields are the bounds of a five-field cron expression: minute, hour,
// day of month, month, day of week (0 or 7 is Sunday).
var cronFields = [5][2]int{{0, 59}, {0, 23}, {1, 31}, {1, 12}, {0, 7}}

var errCron = errors.New("invalid cron expression")

// checkCron accepts five fields, each "*" or a comma list of "a", "a-b",
// with an optional "/step" after "*" or a range.
func checkCron(expr string) error {
	_, err := parseCron(expr)
	return err
}

// cronSpec is a parsed cron expression: the allowed values of each field.
type cronSpec struct {
	sets [5]uint64
	// Day of month and day of week both restricted: either one matches.
	domAny, dowAny bool
}

func parseCron(expr string) (cronSpec, error) {
	var c cronSpec
	fields := strings.Fields(expr)
	if len(fields) != 5 {
		return c, errCron
	}
	for i, f := range fields {
		lo, hi := cronFields[i][0], cronFields[i][1]
		for _, part := range strings.Split(f, ",") {
			rng, stepS, hasStep := strings.Cut(part, "/")
			step := 1
			if hasStep {
				n, err := strconv.Atoi(stepS)
				if err != nil || n < 1 || n > hi {
					return c, errCron
				}
				step = n
			}
			from, to := lo, hi
			if rng != "*" {
				a, b, isRange := strings.Cut(rng, "-")
				if hasStep && !isRange {
					return c, errCron
				}
				x, err := strconv.Atoi(a)
				if err != nil || x < lo || x > hi {
					return c, errCron
				}
				from, to = x, x
				if isRange {
					y, err := strconv.Atoi(b)
					if err != nil || y < x || y > hi {
						return c, errCron
					}
					to = y
				}
			} else if i == 2 {
				c.domAny = !hasStep
			} else if i == 4 {
				c.dowAny = !hasStep
			}
			for v := from; v <= to; v += step {
				if i == 4 && v == 7 {
					c.sets[i] |= 1 // 7 is Sunday, as 0
					break
				}
				c.sets[i] |= 1 << v
			}
		}
	}
	return c, nil
}

// match reports whether the minute t (in its own location) is one of the expression's.
func (c cronSpec) match(t time.Time) bool {
	has := func(i, v int) bool { return c.sets[i]&(1<<v) != 0 }
	if !has(0, t.Minute()) || !has(1, t.Hour()) || !has(3, int(t.Month())) {
		return false
	}
	dom, dow := has(2, t.Day()), has(4, int(t.Weekday()))
	switch {
	case c.domAny && c.dowAny:
		return true
	case c.domAny:
		return dow
	case c.dowAny:
		return dom
	}
	return dom || dow
}

// Keep returns the saved settings prev limited to this schema: values of keys
// it knows that still pass its checks. A new version of a module keeps what
// an admin set and drops what it no longer understands.
func (s ModuleSettingsSchema) Keep(prev json.RawMessage) json.RawMessage {
	in := map[string]json.RawMessage{}
	_ = json.Unmarshal(prev, &in)
	out := map[string]json.RawMessage{}
	for _, f := range s.Fields {
		if val, ok := in[f.Key]; ok && string(val) != "null" {
			if norm, reason := f.value(val); reason == "" {
				out[f.Key] = norm
			}
		}
	}
	b, _ := json.Marshal(out)
	return b
}

// withSecrets fills the secret fields that raw leaves out with their saved
// values: a form never shows a secret back, so leaving it empty keeps it.
func (s ModuleSettingsSchema) withSecrets(raw, saved json.RawMessage) json.RawMessage {
	in := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &in) != nil {
		return raw
	}
	old := map[string]json.RawMessage{}
	_ = json.Unmarshal(saved, &old)
	changed := false
	for _, f := range s.Fields {
		if f.Type != SettingSecret {
			continue
		}
		if v, ok := in[f.Key]; ok && string(v) != "null" && string(v) != `""` {
			continue
		}
		if v, ok := old[f.Key]; ok {
			in[f.Key], changed = v, true
		}
	}
	if !changed {
		return raw
	}
	b, _ := json.Marshal(in)
	return b
}

// filesValue checks a files field's value: distinct file ids, at most Max of them.
func (f ModuleSettingField) filesValue(norm json.RawMessage) (json.RawMessage, string) {
	var ids []int64
	if json.Unmarshal(norm, &ids) != nil {
		return nil, "invalid"
	}
	limit := formMaxFiles
	if f.Max != nil {
		limit = int(*f.Max)
	}
	out := []int64{}
	for _, id := range ids {
		if id <= 0 {
			return nil, "invalid"
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	if len(out) > limit {
		return nil, "too_many"
	}
	if len(out) == 0 && f.Required {
		return nil, "required"
	}
	b, _ := json.Marshal(out)
	return b, ""
}

// fileFields walks fields (forms have no files in lists), calling fn for each files field.
func fileFields(fields []ModuleSettingField, fn func(f ModuleSettingField)) {
	for _, f := range fields {
		if f.Type == SettingFiles {
			fn(f)
		}
	}
}
