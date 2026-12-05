package domain_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

const siteManifest = `{"settings": {"fields": [
  {"key": "holiday", "type": "period", "label": {"en": "Holiday theme"},
   "default": {"mode": "dates", "from": "12-20", "to": "01-10", "yearly": true}},
  {"key": "banner", "type": "text", "label": {"en": "Banner"}},
  {"key": "accent", "type": "color", "label": {"en": "Accent"}, "default": "#1C7ED6"}
]}}`

func TestPeriodActive(t *testing.T) {
	t.Parallel()
	day := func(s string) time.Time {
		d, _ := time.Parse(time.DateOnly, s)
		return d.Add(13 * time.Hour)
	}
	wrap := domain.Period{Mode: domain.PeriodDates, From: "12-20", To: "01-10", Yearly: true}
	once := domain.Period{Mode: domain.PeriodDates, From: "2026-05-01", To: "2026-05-03"}
	for _, c := range []struct {
		p    domain.Period
		day  string
		want bool
	}{
		{wrap, "2026-12-19", false}, {wrap, "2026-12-20", true}, {wrap, "2027-01-01", true}, {wrap, "2027-01-10", true},
		{wrap, "2027-01-11", false}, {wrap, "2027-07-01", false},
		{once, "2026-05-01", true}, {once, "2026-05-03", true}, {once, "2027-05-02", false},
		{domain.Period{Mode: domain.PeriodOn}, "2026-01-01", true}, {domain.Period{Mode: domain.PeriodOff, From: "2026-01-01", To: "2026-12-31"}, "2026-06-01", false},
	} {
		if got := c.p.Active(day(c.day)); got != c.want {
			t.Errorf("%+v on %s = %v; want %v", c.p, c.day, got, c.want)
		}
	}
}

func TestSiteManifest(t *testing.T) {
	t.Parallel()
	if _, err := domain.ParseSiteManifest([]byte(siteManifest)); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"secret":       `{"settings": {"fields": [{"key": "k", "type": "secret", "label": {"en": "K"}}]}}`,
		"destination":  `{"settings": {"fields": [{"key": "k", "type": "destination", "label": {"en": "K"}}]}}`,
		"unknown key":  `{"settings": {"fields": []}, "theme": 1}`,
		"not json":     `{`,
		"bad period":   `{"settings": {"fields": [{"key": "k", "type": "period", "label": {"en": "K"}, "default": {"mode": "dates", "from": "13-01", "to": "01-01", "yearly": true}}]}}`,
		"once, upside": `{"settings": {"fields": [{"key": "k", "type": "period", "label": {"en": "K"}, "default": {"mode": "dates", "from": "2026-02-01", "to": "2026-01-01"}}]}}`,
		"bad color":    `{"settings": {"fields": [{"key": "k", "type": "color", "label": {"en": "K"}, "default": "red"}]}}`,
		"bad date":     `{"settings": {"fields": [{"key": "k", "type": "date", "label": {"en": "K"}, "default": "2026-02-30"}]}}`,
	} {
		if _, err := domain.ParseSiteManifest([]byte(body)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSiteManifestRefusedOnUpload(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := actor(e.mkUser("+380501110001", admin))
	_, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{index(), pin(domain.SiteManifestFile, `{"settings": {"fields": [{"key": "k", "type": "secret", "label": {"en": "K"}}]}}`)}, "", a)
	var ve *domain.ValidationError
	if !errors.As(err, &ve) || ve.Details["path"] != domain.SiteManifestFile {
		t.Fatalf("err = %v; want a validation error on %s", err, domain.SiteManifestFile)
	}
}

func publicSettings(t *testing.T, e *env) map[string]json.RawMessage {
	t.Helper()
	list, err := e.data.Public(ctx, "10.0.0.9")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range list {
		if v.Item.Key == domain.SiteSettingsKey {
			if v.Item.Owner != domain.SiteSettingsOwner {
				t.Fatalf("owner = %q", v.Item.Owner)
			}
			out := map[string]json.RawMessage{}
			if err := json.Unmarshal(v.Item.Value, &out); err != nil {
				t.Fatal(err)
			}
			return out
		}
	}
	t.Fatalf("%s is not public", domain.SiteSettingsKey)
	return nil
}

func TestSiteSettings(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.clock.t = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	s := &domain.SiteSettingsService{R: e.r, Now: e.clock.Now, Pages: e.pages, Data: e.data, Location: time.UTC}
	e.pages.OnPublished = s.Refresh
	a := actor(e.mkUser("+380501110001", admin))

	// Nothing published: no settings to save.
	if _, err := s.Save(ctx, json.RawMessage(`{"banner": "x"}`), false, a); err == nil {
		t.Fatal("saved without a published site")
	}
	v, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{index(), pin(domain.SiteManifestFile, siteManifest)}, "", a)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.pages.Publish(ctx, v.ID, a); err != nil {
		t.Fatal(err)
	}
	got := publicSettings(t, e)
	if string(got["accent"]) != `"#1c7ed6"` {
		t.Errorf("accent = %s; want the default, lower case", got["accent"])
	}
	var p struct {
		Mode   string `json:"mode"`
		Active bool   `json:"active"`
	}
	_ = json.Unmarshal(got["holiday"], &p)
	if p.Mode != "dates" || !p.Active {
		t.Errorf("holiday = %s; want the default period, active on 25 December", got["holiday"])
	}

	// An agent changes one setting; the others stay.
	if _, err := s.Save(ctx, json.RawMessage(`{"banner": "Hello"}`), false, a); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Save(ctx, json.RawMessage(`{"holiday": {"mode": "off"}}`), false, a); err != nil {
		t.Fatal(err)
	}
	got = publicSettings(t, e)
	_ = json.Unmarshal(got["holiday"], &p)
	if string(got["banner"]) != `"Hello"` || p.Mode != "off" || p.Active {
		t.Errorf("after saves: %v", got)
	}
	if e.auditCount(domain.ActSiteSettingsSaved) != 2 {
		t.Errorf("audit: %d entries", e.auditCount(domain.ActSiteSettingsSaved))
	}
	// Unknown and wrong values are refused.
	for _, bad := range []string{`{"nope": 1}`, `{"accent": "blue"}`, `{"holiday": {"mode": "dates"}}`} {
		if _, err := s.Save(ctx, json.RawMessage(bad), false, a); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	// The panel sends the whole form: what it leaves out gets its default.
	if _, err := s.Save(ctx, json.RawMessage(`{"banner": "Form"}`), true, a); err != nil {
		t.Fatal(err)
	}
	got = publicSettings(t, e)
	_ = json.Unmarshal(got["holiday"], &p)
	if string(got["banner"]) != `"Form"` || p.Mode != "dates" {
		t.Errorf("after the form: %v", got)
	}

	// A new version without the banner: its value is gone, the others are kept.
	if _, err := s.Save(ctx, json.RawMessage(`{"accent": "#000000"}`), false, a); err != nil {
		t.Fatal(err)
	}
	v2, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{index(), pin(domain.SiteManifestFile,
		`{"settings": {"fields": [{"key": "accent", "type": "color", "label": {"en": "Accent"}}]}}`)}, "", a)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.pages.Publish(ctx, v2.ID, a); err != nil {
		t.Fatal(err)
	}
	got = publicSettings(t, e)
	if len(got) != 1 || string(got["accent"]) != `"#000000"` {
		t.Errorf("after a new version: %v", got)
	}

	// A period turns off by itself when its dates end.
	v3, err := e.pages.CreateDraft(ctx, []domain.PageFileInput{index(), pin(domain.SiteManifestFile, siteManifest)}, "", a)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.pages.Publish(ctx, v3.ID, a); err != nil {
		t.Fatal(err)
	}
	e.clock.t = time.Date(2027, 1, 11, 0, 30, 0, 0, time.UTC)
	if err := s.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	_ = json.Unmarshal(publicSettings(t, e)["holiday"], &p)
	if p.Active {
		t.Error("holiday still active on 11 January")
	}

	// Unpublished: the pages read no settings.
	if err := e.pages.Unpublish(ctx, a); err != nil {
		t.Fatal(err)
	}
	if got := publicSettings(t, e); len(got) != 0 {
		t.Errorf("after unpublishing: %v", got)
	}
}
