package domain

import (
	"context"
	"encoding/json"
	"strings"
)

// PenaltySettings are the penalties module's settings.
type PenaltySettings struct {
	// NotifyPerson: the punished person gets a private notice.
	NotifyPerson bool `json:"notifyPerson"`
	// QuickDurations are offered as one-click choices in the panel.
	QuickDurations []string `json:"quickDurations"`
}

// DefaultPenaltySettings apply to whatever an admin never saved.
var DefaultPenaltySettings = PenaltySettings{NotifyPerson: true, QuickDurations: []string{"1h", "1d", "7d"}}

const maxQuickDurations = 6

// Settings returns the module's settings, defaults filled in.
func (s *PenaltyService) Settings(ctx context.Context) (PenaltySettings, error) {
	v, err := s.Modules.Get(ctx, PenaltiesCode)
	if err != nil {
		return PenaltySettings{}, err
	}
	var raw struct {
		NotifyPerson   *bool    `json:"notifyPerson"`
		QuickDurations []string `json:"quickDurations"`
	}
	_ = json.Unmarshal(v.Settings, &raw)
	st := DefaultPenaltySettings
	st.QuickDurations = append([]string(nil), st.QuickDurations...)
	if raw.NotifyPerson != nil {
		st.NotifyPerson = *raw.NotifyPerson
	}
	if raw.QuickDurations != nil {
		st.QuickDurations = raw.QuickDurations
	}
	return st, nil
}

// SaveSettings changes the module's settings.
func (s *PenaltyService) SaveSettings(ctx context.Context, st PenaltySettings, a Actor) (PenaltySettings, error) {
	if err := s.Modules.Require(ctx, PenaltiesCode); err != nil {
		return PenaltySettings{}, err
	}
	ok := len(st.QuickDurations) > 0 && len(st.QuickDurations) <= maxQuickDurations
	for i, q := range st.QuickDurations {
		q = strings.ToLower(strings.TrimSpace(q))
		st.QuickDurations[i] = q
		if _, forever, err := ParseDuration(q); err != nil || forever {
			ok = false
		}
	}
	if !ok {
		return PenaltySettings{}, &ValidationError{Fields: map[string]string{"quickDurations": "invalid"}}
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return PenaltySettings{}, err
	}
	return st, s.Modules.SaveSettings(ctx, PenaltiesCode, raw, a)
}
