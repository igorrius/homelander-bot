package domain

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Module log guards.
const (
	moduleLogLines    = 200 // per run; more are counted, not kept
	moduleLogMessage  = 2000
	moduleLogAttrSize = 4 << 10
)

var moduleLogLevels = map[string]bool{"debug": true, "info": true, "warn": true, "error": true}

// log keeps a line the module wrote; it is masked and stored after the run.
func (run *moduleRun) log(level, msg string, attrs map[string]any) {
	if !moduleLogLevels[level] {
		level = "info"
	}
	if len(run.logs) >= moduleLogLines {
		run.dropped++
		return
	}
	run.add(level, msg, attrs)
}

// add keeps a line, the core's own lines included, masked.
func (run *moduleRun) add(level, msg string, attrs map[string]any) {
	secrets := run.mod.Manifest.Settings.Secrets(run.mod.Settings)
	msg = maskText(msg, secrets)
	if utf8.RuneCountInString(msg) > moduleLogMessage {
		msg = string([]rune(msg)[:moduleLogMessage]) + "…"
	}
	var raw json.RawMessage = []byte("{}")
	if len(attrs) > 0 {
		b, err := json.Marshal(maskValue(attrs, secrets))
		switch {
		case err != nil:
			raw = []byte(`{"attrs":"not JSON"}`)
		case len(b) > moduleLogAttrSize:
			raw = []byte(`{"attrs":"too large"}`)
		default:
			raw = b
		}
	}
	run.logs = append(run.logs, ModuleLogEntry{Module: run.mod.Code, At: run.rt.Now(), Level: level, RunID: run.id,
		Message: msg, Attrs: raw})
}

var (
	maskEmailRe  = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	maskPhoneRe  = regexp.MustCompile(`\+?\(?\d[\d ().-]{6,20}\d`)
	maskDateRe   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}`)
	maskBearerRe = regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]+`)
	maskJWTRe    = regexp.MustCompile(`\beyJ[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]*`)
	maskTokenRe  = regexp.MustCompile(`\b(hl_[a-z]+_[A-Za-z0-9_-]{8,}|[A-Za-z0-9_-]{32,})\b`)
	hasDigit     = regexp.MustCompile(`\d`)
	hasLetter    = regexp.MustCompile(`[A-Za-z]`)
)

// maskText hides what must not reach a module's log: the module's secret
// settings, e-mail addresses, phone numbers and tokens. It masks too much
// rather than too little (a 10-digit number reads as a phone).
func maskText(s string, secrets []string) string {
	for _, sec := range secrets {
		if len(sec) >= 4 {
			s = strings.ReplaceAll(s, sec, "[secret]")
		}
	}
	s = maskBearerRe.ReplaceAllString(s, "Bearer [token]")
	s = maskJWTRe.ReplaceAllString(s, "[token]")
	s = maskTokenRe.ReplaceAllStringFunc(s, func(t string) string {
		if strings.HasPrefix(t, "hl_") || (hasDigit.MatchString(t) && hasLetter.MatchString(t)) {
			return "[token]"
		}
		return t
	})
	s = maskEmailRe.ReplaceAllString(s, "[email]")
	s = maskPhoneRe.ReplaceAllStringFunc(s, func(p string) string {
		digits := 0
		for _, r := range p {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits < 10 || digits > 15 || maskDateRe.MatchString(p) {
			return p
		}
		return "[phone]"
	})
	return s
}

// maskValue masks every string in a decoded JSON value.
func maskValue(v any, secrets []string) any {
	switch t := v.(type) {
	case string:
		return maskText(t, secrets)
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, x := range t {
			out[maskText(k, secrets)] = maskValue(x, secrets)
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = maskValue(x, secrets)
		}
		return out
	}
	return v
}
