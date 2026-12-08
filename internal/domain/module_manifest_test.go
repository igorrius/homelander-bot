package domain_test

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func powerManifest() domain.ModuleManifest {
	mn, mx := 1.0, 120.0
	return domain.ModuleManifest{
		Code: "power", Version: "1.0.0", API: domain.ModuleAPI,
		Name:        map[string]string{"uk": "Світло", "en": "Power"},
		Description: map[string]string{"en": "Outage log"},
		Events:      []string{"install", "upgrade", "settings.changed", "bus:grid.state", "data.changed:house.address", "schedule:*/5 * * * *", "webhook:meter"},
		Publishes:   []domain.ModuleTopic{{Topic: "power.state_changed", Schema: domain.ModuleSchema{"on": "bool", "since": "time", "volts": "number[]?"}}},
		Webhooks: []domain.ModuleWebhook{{Name: "meter", Schema: domain.ModuleSchema{"on": "bool"},
			Description: map[string]string{"en": "The meter's state"}, Example: json.RawMessage(`{"on": true}`)}},
		Data: domain.ModuleData{Own: []string{"power.*"}, Read: []string{"house.address", "feed.*"}},
		HTTP: []string{"api.example-grid.ua"},
		Settings: domain.ModuleSettingsSchema{Fields: []domain.ModuleSettingField{
			{Key: "min_minutes", Type: domain.SettingNumber, Label: map[string]string{"uk": "Хвилин"}, Min: &mn, Max: &mx, Default: raw(`5`)},
			{Key: "quiet", Type: domain.SettingTimeRange, Label: map[string]string{"uk": "Тихі години"}},
			{Key: "token", Type: domain.SettingSecret, Label: map[string]string{"uk": "Токен"}},
			{Key: "mode", Type: domain.SettingSelect, Label: map[string]string{"uk": "Режим"}, Required: true,
				Options: []domain.ModuleOption{{Value: "short", Label: map[string]string{"uk": "Коротко"}}, {Value: "full", Label: map[string]string{"uk": "Повно"}}}},
		}},
	}
}

func TestModuleManifestValidate(t *testing.T) {
	t.Parallel()
	builtin := []string{"feed", "polls"}
	m := powerManifest()
	if err := m.Validate(builtin); err != nil {
		t.Fatalf("a good manifest: %v", err)
	}
	cases := map[string]struct {
		edit  func(*domain.ModuleManifest)
		field string
	}{
		"builtin code":       {func(m *domain.ModuleManifest) { m.Code = "feed" }, "code"},
		"reserved code":      {func(m *domain.ModuleManifest) { m.Code = "premises" }, "code"},
		"bad code":           {func(m *domain.ModuleManifest) { m.Code = "Power" }, "code"},
		"bad version":        {func(m *domain.ModuleManifest) { m.Version = "1.0" }, "version"},
		"other api":          {func(m *domain.ModuleManifest) { m.API = "homelander/v2" }, "api"},
		"no name":            {func(m *domain.ModuleManifest) { m.Name = nil }, "name"},
		"own outside code":   {func(m *domain.ModuleManifest) { m.Data.Own = []string{"house.*"} }, "data.own.0"},
		"read everything":    {func(m *domain.ModuleManifest) { m.Data.Read = []string{"*"} }, "data.read.0"},
		"topic outside code": {func(m *domain.ModuleManifest) { m.Publishes[0].Topic = "grid.state" }, "publishes.0.topic"},
		"bad schema type":    {func(m *domain.ModuleManifest) { m.Publishes[0].Schema = domain.ModuleSchema{"on": "boolean"} }, "publishes.0.schema.on"},
		"unreadable change":  {func(m *domain.ModuleManifest) { m.Events = []string{"data.changed:site.name"} }, "events.0"},
		"unknown webhook":    {func(m *domain.ModuleManifest) { m.Events = []string{"webhook:inverter"} }, "events.0"},
		"example off schema": {func(m *domain.ModuleManifest) { m.Webhooks[0].Example = raw(`{"on": "yes"}`) }, "webhooks.0.example"},
		"bad hook text":      {func(m *domain.ModuleManifest) { m.Webhooks[0].Description = map[string]string{"english": "x"} }, "webhooks.0.description.english"},
		"bad cron":           {func(m *domain.ModuleManifest) { m.Events = []string{"schedule:61 * * * *"} }, "events.0"},
		"unknown event":      {func(m *domain.ModuleManifest) { m.Events = []string{"tick"} }, "events.0"},
		"duplicate event":    {func(m *domain.ModuleManifest) { m.Events = []string{"install", "install"} }, "events.1"},
		"bad host":           {func(m *domain.ModuleManifest) { m.HTTP = []string{"https://x.ua"} }, "http.0"},
		"personal data":      {func(m *domain.ModuleManifest) { m.PersonalData = []string{"power.residents"} }, "personal_data"},
		"bad default":        {func(m *domain.ModuleManifest) { m.Settings.Fields[0].Default = raw(`500`) }, "settings.fields.0.default"},
		"select no options":  {func(m *domain.ModuleManifest) { m.Settings.Fields[3].Options = nil }, "settings.fields.3.options"},
		"secret default":     {func(m *domain.ModuleManifest) { m.Settings.Fields[2].Default = raw(`"x"`) }, "settings.fields.2.default"},
		"bad setting type":   {func(m *domain.ModuleManifest) { m.Settings.Fields[1].Type = "colour" }, "settings.fields.1.type"},
	}
	for name, c := range cases {
		m := powerManifest()
		c.edit(&m)
		var ve *domain.ValidationError
		if err := m.Validate(builtin); !errors.As(err, &ve) || ve.Fields[c.field] == "" {
			t.Errorf("%s: want a problem with %s, got %v", name, c.field, err)
		}
	}
}

func TestModuleManifestPermissions(t *testing.T) {
	t.Parallel()
	m := powerManifest()
	for key, want := range map[string]bool{"power.state": true, "house.address": true, "feed.posts": true, "house.phone": false, "site.name": false} {
		if got := m.CanRead(key); got != want {
			t.Errorf("CanRead(%s) = %v", key, got)
		}
	}
	for key, want := range map[string]bool{"power.state": true, "power.log.x": true, "house.address": false, "powerx.y": false} {
		if got := m.CanWrite(key); got != want {
			t.Errorf("CanWrite(%s) = %v", key, got)
		}
	}
	m.Events = append(m.Events, "data.changed:feed.*")
	for kind, want := range map[string]bool{"install": true, "group.message": false, "bus:grid.state": true, "bus:grid.other": false,
		"data.changed:house.address": true, "data.changed:feed.posts": true, "data.changed:house.phone": false} {
		if got := m.Listens(kind); got != want {
			t.Errorf("Listens(%s) = %v", kind, got)
		}
	}
}

func TestModuleSchemaPayload(t *testing.T) {
	t.Parallel()
	s := domain.ModuleSchema{"on": "bool", "since": "time", "volts": "number[]?"}
	for payload, want := range map[string]bool{
		`{"on":true,"since":"2026-12-04T10:00:00Z"}`:                 true,
		`{"on":true,"since":"2026-12-04T10:00:00Z","volts":[228,0]}`: true,
		`{"on":"yes","since":"2026-12-04T10:00:00Z"}`:                false,
		`{"on":true}`:                     false,
		`{"on":true,"since":"yesterday"}`: false,
		`{"on":true,"since":"2026-12-04T10:00:00Z","volts":["a"]}`: false,
		`{"on":true,"since":"2026-12-04T10:00:00Z","extra":1}`:     false,
		`[1]`: false,
	} {
		if got := s.CheckPayload(raw(payload)) == ""; got != want {
			t.Errorf("%s: ok = %v, want %v (%s)", payload, got, want, s.CheckPayload(raw(payload)))
		}
	}
	if domain.ModuleSchema(nil).CheckPayload(raw(`{"any":1}`)) != "" {
		t.Error("an empty schema takes any object")
	}
}

func TestModuleSettingsNormalize(t *testing.T) {
	t.Parallel()
	s := powerManifest().Settings
	out, err := s.Normalize(raw(`{"mode":"full","quiet":{"from":"22:00","to":"07:00"},"token":"abcd1234"}`))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	_ = json.Unmarshal(out, &got)
	if got["min_minutes"] != 5.0 || got["mode"] != "full" || got["token"] != "abcd1234" {
		t.Fatalf("got %s", out)
	}
	if sec := s.Secrets(out); len(sec) != 1 || sec[0] != "abcd1234" {
		t.Errorf("secrets = %v", sec)
	}
	for in, field := range map[string]string{
		`{}`:                              "mode",
		`{"mode":"loud"}`:                 "mode",
		`{"mode":"full","min_minutes":0}`: "min_minutes",
		`{"mode":"full","quiet":{"from":"25:00","to":"07:00"}}`: "quiet",
		`{"mode":"full","colour":"red"}`:                        "colour",
	} {
		var ve *domain.ValidationError
		if _, err := s.Normalize(raw(in)); !errors.As(err, &ve) || ve.Fields[field] == "" {
			t.Errorf("%s: want a problem with %s, got %v", in, field, err)
		}
	}
}

func TestModuleCronEvents(t *testing.T) {
	t.Parallel()
	for expr, want := range map[string]bool{
		"*/1 * * * *": true, "0 8 * * 1-5": true, "0,30 6-22/2 1 1,6 0": true, "15 3 31 12 7": true,
		"* * * *": false, "60 * * * *": false, "* 24 * * *": false, "* * 0 * *": false, "5/2 * * * *": false, "a * * * *": false, "*/0 * * * *": false,
	} {
		m := powerManifest()
		m.Events = []string{"schedule:" + expr}
		if got := m.Validate(nil) == nil; got != want {
			t.Errorf("%q: valid = %v", expr, got)
		}
	}
}
