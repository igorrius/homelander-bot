package domain_test

import (
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestParseCommand(t *testing.T) {
	t.Parallel()
	day := 24 * time.Hour
	for _, tc := range []struct {
		text    string
		ok, bad bool
		name    string
		dur     time.Duration
		forever bool
		hours   int
		note    string
		rule    string
	}{
		{text: "/mute 24h rude words", ok: true, name: "mute", dur: 24 * time.Hour, note: "rude words"},
		{text: "/mute@HomeBot 1d", ok: true, name: "mute", dur: day},
		{text: "/MUTE@homebot 1d", ok: true, name: "mute", dur: day},
		{text: "/mute@OtherBot 1d"},
		{text: "/mute", ok: true, bad: true},
		{text: "/mute 3m", ok: true, bad: true},
		{text: "/mute forever", ok: true, name: "mute", forever: true},
		{text: "/media 2h links", ok: true, name: "media", dur: 2 * time.Hour, note: "links"},
		{text: "/ban", ok: true, name: "ban", forever: true},
		{text: "/ban 7d spam", ok: true, name: "ban", dur: 7 * day, note: "spam"},
		{text: "/ban spam again", ok: true, name: "ban", forever: true, note: "spam again"},
		{text: "/purge 6", ok: true, name: "purge", hours: 6},
		{text: "/purge 49", ok: true, bad: true},
		{text: "/purge", ok: true, bad: true},
		{text: "/warn", ok: true, name: "warn"},
		{text: "/warn  be polite ", ok: true, name: "warn", note: "be polite"},
		{text: "/del", ok: true, name: "del"},
		{text: "/kick flood", ok: true, name: "kick", note: "flood"},
		{text: "/lift", ok: true, name: "lift"},
		{text: "/mute 24h 3.1 rude", ok: true, name: "mute", dur: 24 * time.Hour, rule: "3.1", note: "rude"},
		{text: "/warn 2.4", ok: true, name: "warn", rule: "2.4"},
		{text: "/ban 3.1", ok: true, name: "ban", forever: true, rule: "3.1"},
		{text: "/ban 7d 5", ok: true, name: "ban", dur: 7 * day, rule: "5"},
		{text: "/purge 6 3.1", ok: true, name: "purge", hours: 6, rule: "3.1"},
		{text: "/del 3.1", ok: true, name: "del", rule: "3.1"},
		{text: "/kick 12.4.2 flood", ok: true, name: "kick", rule: "12.4.2", note: "flood"},
		{text: "/mute 1h 2.2,4.1 spam", ok: true, name: "mute", dur: time.Hour, rule: "2.2,4.1", note: "spam"},
		{text: "/lift 3.1", ok: true, name: "lift"},
		{text: "/mute 24h 3.1.", ok: true, name: "mute", dur: 24 * time.Hour, note: "3.1."},
		{text: "/start"},
		{text: "hello"},
		{text: ""},
	} {
		c, ok, err := domain.ParseCommand(tc.text, "HomeBot")
		if ok != tc.ok || (err != nil) != tc.bad {
			t.Errorf("%q: ok %v err %v", tc.text, ok, err)
			continue
		}
		if !ok || tc.bad {
			continue
		}
		var dur time.Duration
		if c.Duration != nil {
			dur = *c.Duration
		}
		if c.Name != tc.name || dur != tc.dur || c.Forever != tc.forever || c.Hours != tc.hours || c.Note != tc.note || c.Rule != tc.rule {
			t.Errorf("%q = %+v (dur %v)", tc.text, c, dur)
		}
	}
}

func TestCommandKind(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]domain.PenaltyKind{"warn": domain.PenaltyWarning, "mute": domain.PenaltyMute,
		"media": domain.PenaltyNoMedia, "del": domain.PenaltyDelete, "purge": domain.PenaltyDelete,
		"kick": domain.PenaltyKick, "ban": domain.PenaltyBan, "lift": ""} {
		if got := (domain.Command{Name: name}).Kind(); got != want {
			t.Errorf("%s → %q, want %q", name, got, want)
		}
	}
}
