package domain

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// PenaltySettings are the penalties module's settings.
type PenaltySettings struct {
	// NotifyPerson: the punished person gets a private notice.
	NotifyPerson bool `json:"notifyPerson"`
	// QuickDurations are offered as one-click choices in the panel.
	QuickDurations []string `json:"quickDurations"`
	// AppealsTo is who hears about new appeals: AppealsToAdmins or AppealsToLabels.
	AppealsTo string `json:"appealsTo"`
	// AppealLabelIDs are the labels whose places hear about appeals (AppealsToLabels).
	AppealLabelIDs []int64 `json:"appealLabelIds"`
}

// Where notices about new appeals go.
const (
	AppealsToAdmins = "admins" // privately to every active admin
	AppealsToLabels = "labels" // to the places carrying the chosen labels
)

// DefaultPenaltySettings apply to whatever an admin never saved.
var DefaultPenaltySettings = PenaltySettings{NotifyPerson: true, QuickDurations: []string{"1h", "1d", "7d"},
	AppealsTo: AppealsToAdmins, AppealLabelIDs: []int64{}}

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
		AppealsTo      string   `json:"appealsTo"`
		AppealLabelIDs []int64  `json:"appealLabelIds"`
	}
	_ = json.Unmarshal(v.Settings, &raw)
	st := DefaultPenaltySettings
	st.QuickDurations = append([]string(nil), st.QuickDurations...)
	st.AppealLabelIDs = []int64{}
	if raw.NotifyPerson != nil {
		st.NotifyPerson = *raw.NotifyPerson
	}
	if raw.QuickDurations != nil {
		st.QuickDurations = raw.QuickDurations
	}
	if raw.AppealsTo == AppealsToLabels {
		st.AppealsTo = AppealsToLabels
	}
	// Labels deleted since are dropped; with none left, appeals go to the admins.
	for _, id := range raw.AppealLabelIDs {
		if _, err := s.R.Labels.Get(ctx, id); err == nil {
			st.AppealLabelIDs = append(st.AppealLabelIDs, id)
		} else if !errors.Is(err, ErrNotFound) {
			return PenaltySettings{}, err
		}
	}
	if len(st.AppealLabelIDs) == 0 {
		st.AppealsTo = AppealsToAdmins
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
	switch st.AppealsTo {
	case "":
		st.AppealsTo = AppealsToAdmins
	case AppealsToAdmins, AppealsToLabels:
	default:
		return PenaltySettings{}, &ValidationError{Fields: map[string]string{"appealsTo": "invalid"}}
	}
	ids, err := checkLabelIDs(ctx, s.R, "appealLabelIds", st.AppealLabelIDs)
	if err != nil {
		return PenaltySettings{}, err
	}
	if st.AppealsTo == AppealsToLabels && len(ids) == 0 {
		return PenaltySettings{}, &ValidationError{Fields: map[string]string{"appealLabelIds": "required"}}
	}
	st.AppealLabelIDs = ids
	raw, err := json.Marshal(st)
	if err != nil {
		return PenaltySettings{}, err
	}
	return st, s.Modules.SaveSettings(ctx, PenaltiesCode, raw, a)
}
