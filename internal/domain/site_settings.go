package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Site settings: a site version may describe its own settings in the file
// SiteManifestFile, in the same form as a module's settings. An admin (or an
// agent) fills them in; the pages read them as the public data item
// SiteSettingsKey. The values are kept apart from the versions, so a new
// version does not reset them.
const (
	SiteManifestFile  = "homelander.json"
	SiteSettingsOwner = "core:site"
	SiteSettingsKey   = "site.settings"
	// ActSiteSettingsSaved: an admin or an agent changed the site's settings.
	ActSiteSettingsSaved = "site.page_settings_saved"
)

const siteSettingsDescription = "The settings of the published site, as its homelander.json describes them. Kept by the site: change them in Site → Settings."

// siteSettingTypes are the setting types a site may use: the site is public,
// so no secrets, and nothing that only the bot or a module can use.
var siteSettingTypes = []string{SettingText, SettingTextarea, SettingLocalizedText, SettingNumber, SettingBool,
	SettingSelect, SettingMultiselect, SettingTime, SettingTimeRange, SettingDate, SettingColor, SettingPeriod}

// Site layouts: how the shell shows the site's pages.
const (
	// PageLayoutFramed: our header on top, the page in a frame below it (the default).
	PageLayoutFramed = "framed"
	// PageLayoutFull: the page takes the whole window, without our header; every
	// page carries the account widget (AccountWidgetTag) instead.
	PageLayoutFull = "full"
)

// SiteManifest is the content of SiteManifestFile.
type SiteManifest struct {
	// Layout is PageLayoutFramed or PageLayoutFull; empty is framed.
	Layout string `json:"layout,omitempty"`
	// Loading colours the screen visitors see while the site's page is
	// loading; nil: Homelander's own.
	Loading  *SiteLoading         `json:"loading,omitempty"`
	Settings ModuleSettingsSchema `json:"settings"`
}

// SiteLoading is how the loading screen in front of the site's pages looks:
// its background and the colour of its spinner, each "#rrggbb" or empty for
// Homelander's own. Only colours, so the screen can be drawn at the first
// paint, before any of the site's files arrive.
type SiteLoading struct {
	Background string `json:"background,omitempty"`
	Color      string `json:"color,omitempty"`
}

// PageLayout is the manifest's layout, PageLayoutFramed when none is set.
func (m SiteManifest) PageLayout() string {
	if m.Layout == PageLayoutFull {
		return PageLayoutFull
	}
	return PageLayoutFramed
}

// SiteManifestOf is the manifest among files; the zero manifest without one
// (or one that does not read, which the checks on upload rule out).
func SiteManifestOf(files []PageFile) SiteManifest {
	for _, f := range files {
		if f.Path != SiteManifestFile {
			continue
		}
		if m, err := ParseSiteManifest(f.Data); err == nil {
			return m
		}
	}
	return SiteManifest{}
}

// SiteLayout is the layout the files of a version ask for: the manifest's, or
// PageLayoutFramed without one (or one that does not read, which the checks on
// upload rule out).
func SiteLayout(files []PageFile) string {
	for _, f := range files {
		if f.Path != SiteManifestFile {
			continue
		}
		if m, err := ParseSiteManifest(f.Data); err == nil {
			return m.PageLayout()
		}
	}
	return PageLayoutFramed
}

// ParseSiteManifest reads and checks a SiteManifestFile.
func ParseSiteManifest(data []byte) (SiteManifest, error) {
	var m SiteManifest
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return m, &ValidationError{Fields: map[string]string{"manifest": "invalid"}, Details: map[string]string{"path": SiteManifestFile}}
	}
	v := validation{}
	if m.Layout != "" && m.Layout != PageLayoutFramed && m.Layout != PageLayoutFull {
		v.add("layout", "invalid")
	}
	if m.Loading != nil {
		for field, c := range map[string]*string{"background": &m.Loading.Background, "color": &m.Loading.Color} {
			*c = strings.ToLower(*c)
			if *c != "" && !settingColorRe.MatchString(*c) {
				v.add("loading."+field, "invalid")
			}
		}
	}
	m.Settings.check(v)
	for i, f := range m.Settings.Fields {
		if !slices.Contains(siteSettingTypes, f.Type) {
			v.add("settings.fields."+strconv.Itoa(i)+".type", "not_for_site")
		}
	}
	if err := v.err(); err != nil {
		var ve *ValidationError
		if errors.As(err, &ve) {
			if ve.Details == nil {
				ve.Details = map[string]string{}
			}
			ve.Details["path"] = SiteManifestFile
		}
		return m, err
	}
	return m, nil
}

// SiteSettingsService keeps the values of the published site's settings and
// the public data item the pages read them from.
type SiteSettingsService struct {
	R     Repos
	Now   Clock
	Pages *PageService
	Data  *DataService
	// Location is where the dates of a period are read; nil: the server's time zone.
	Location *time.Location

	mu   sync.Mutex
	last []byte // what Refresh wrote last
}

// SiteSettingsState is the published site's settings and their values.
type SiteSettingsState struct {
	Schema ModuleSettingsSchema
	// Values are the saved values of the fields the schema has, with the
	// defaults of the others filled in.
	Values json.RawMessage
	// Published is false when no site is published: there are no settings.
	Published bool
}

// schema reads the published version's manifest; an empty schema when there
// is none (or it no longer reads, which the checks on upload rule out).
func (s *SiteSettingsService) schema(ctx context.Context) (ModuleSettingsSchema, bool, error) {
	f, err := s.Pages.PublishedFile(ctx, SiteManifestFile)
	switch {
	case errors.Is(err, ErrNotFound):
		_, ok, err := s.Pages.Published(ctx)
		return ModuleSettingsSchema{}, ok, err
	case err != nil:
		return ModuleSettingsSchema{}, false, err
	}
	m, err := ParseSiteManifest(f.Data)
	if err != nil {
		return ModuleSettingsSchema{}, true, nil
	}
	return m.Settings, true, nil
}

// lenient fits saved values to a schema: values of fields it no longer has
// and values that no longer fit (a field changed its type) are left out, the
// defaults of the rest filled in.
func lenient(schema ModuleSettingsSchema, raw json.RawMessage) json.RawMessage {
	in := map[string]json.RawMessage{}
	_ = json.Unmarshal(raw, &in)
	out := map[string]json.RawMessage{}
	for _, f := range schema.Fields {
		val, ok := in[f.Key]
		if ok && string(val) != "null" {
			if norm, reason := f.value(val); reason == "" {
				out[f.Key] = norm
				continue
			}
		}
		if len(f.Default) > 0 && string(f.Default) != "null" {
			if norm, reason := f.value(f.Default); reason == "" {
				out[f.Key] = norm
			}
		}
	}
	b, _ := json.Marshal(out)
	return b
}

// Get returns the published site's settings and their values.
func (s *SiteSettingsService) Get(ctx context.Context) (SiteSettingsState, error) {
	schema, published, err := s.schema(ctx)
	if err != nil {
		return SiteSettingsState{}, err
	}
	raw, err := s.R.Site.PageSettings(ctx)
	if err != nil {
		return SiteSettingsState{}, err
	}
	return SiteSettingsState{Schema: schema, Values: lenient(schema, raw), Published: published}, nil
}

// Save checks values against the published site's settings and keeps them.
// With replace the values are the whole form (a field left out gets its
// default); without it a field left out keeps its saved value and null puts
// back the default.
func (s *SiteSettingsService) Save(ctx context.Context, values json.RawMessage, replace bool, a Actor) (SiteSettingsState, error) {
	var st SiteSettingsState
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		schema, published, err := s.schema(ctx)
		if err != nil {
			return err
		}
		if !published || len(schema.Fields) == 0 {
			return &ValidationError{Fields: map[string]string{"settings": "none"}}
		}
		in := map[string]json.RawMessage{}
		if err := json.Unmarshal(values, &in); err != nil {
			return &ValidationError{Fields: map[string]string{"settings": "invalid"}}
		}
		old, err := s.R.Site.PageSettings(ctx)
		if err != nil {
			return err
		}
		merged := map[string]json.RawMessage{}
		if !replace {
			_ = json.Unmarshal(lenient(schema, old), &merged)
		}
		var changed []string
		for k, v := range in {
			if string(v) == "null" {
				delete(merged, k)
			} else {
				merged[k] = v
			}
			changed = append(changed, k)
		}
		slices.Sort(changed)
		raw, _ := json.Marshal(merged)
		norm, err := schema.Normalize(raw)
		if err != nil {
			return err
		}
		if err := s.R.Site.SavePageSettings(ctx, norm); err != nil {
			return err
		}
		st = SiteSettingsState{Schema: schema, Values: norm, Published: true}
		return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: ActSiteSettingsSaved, Target: SiteTarget,
			Details: a.AuditDetails(map[string]any{"fields": changed}), IP: a.IP})
	})
	if err != nil {
		return SiteSettingsState{}, err
	}
	return st, s.Refresh(ctx)
}

// Effective is what the pages get: the values, and for each period whether
// it is on now ("active").
func (s *SiteSettingsService) Effective(schema ModuleSettingsSchema, values json.RawMessage) json.RawMessage {
	m := map[string]json.RawMessage{}
	_ = json.Unmarshal(values, &m)
	loc := s.Location
	if loc == nil {
		loc = time.Local
	}
	now := s.Now().In(loc)
	for _, f := range schema.Fields {
		if f.Type != SettingPeriod {
			continue
		}
		p, ok := parsePeriod(m[f.Key])
		if !ok {
			continue
		}
		b, _ := json.Marshal(struct {
			Period
			Active bool `json:"active"`
		}{p, p.Active(now)})
		m[f.Key] = b
	}
	b, _ := json.Marshal(m)
	return b
}

// Refresh writes the public data item the pages read. Run it when the
// published version or the values change, and every minute or so, for the
// periods that start or end. Writing the same value again does nothing.
func (s *SiteSettingsService) Refresh(ctx context.Context) error {
	if s.Data == nil {
		return nil
	}
	st, err := s.Get(ctx)
	if err != nil {
		return err
	}
	value := s.Effective(st.Schema, st.Values)
	s.mu.Lock()
	same := bytes.Equal(value, s.last)
	s.mu.Unlock()
	if same {
		return nil
	}
	desc := siteSettingsDescription
	if err := s.Data.EnsureOwnedValue(ctx, SiteSettingsOwner, SiteSettingsKey, DataJSON, desc, VisPublic); err != nil {
		return err
	}
	if _, err := s.Data.SetOwnedValue(ctx, SiteSettingsOwner, SiteSettingsKey, DataJSON, &desc, value, systemActor); err != nil {
		return err
	}
	s.mu.Lock()
	s.last = value
	s.mu.Unlock()
	return nil
}

// Run refreshes the item every minute until ctx ends.
func (s *SiteSettingsService) Run(ctx context.Context, onError func(error)) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.Refresh(ctx); err != nil && onError != nil && ctx.Err() == nil {
				onError(err)
			}
		}
	}
}

// IsHexColor reports whether s is a colour in the form "#rrggbb" (lower case).
func IsHexColor(s string) bool { return settingColorRe.MatchString(s) }
