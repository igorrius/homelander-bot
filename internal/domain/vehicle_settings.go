package domain

import (
	"context"
	"encoding/json"
	"errors"
)

// Where an escalated call goes.
const (
	EscalateToAdmins = "admins" // privately to every active admin
	EscalateToLabel  = "label"  // privately to the people with a label (never to its chats: the text has phones)
	EscalateToNone   = "none"
)

// VehicleSettings are the vehicles module's settings.
type VehicleSettings struct {
	// Limits per caller; 0 turns one off.
	CallsPerHour     int `json:"callsPerHour"`
	CallsPerDay      int `json:"callsPerDay"`
	SamePlateMinutes int `json:"samePlateMinutes"`
	// EscalateTo is who hears about a call nobody answered in EscalateAfterMinutes, or one an owner can't
	// come to or marked spam.
	EscalateTo           string `json:"escalateTo"`
	EscalateLabelID      int64  `json:"escalateLabelId"`
	EscalateAfterMinutes int    `json:"escalateAfterMinutes"`
	// AnnounceLabelID, when set, posts a call nobody answered in EscalateAfterMinutes to the label's chats and
	// forum topics (and its people) with a public text: the plate and the reason, no names or phones. It is
	// separate from EscalateTo: a community may tell only a group, only the admins, both or nobody.
	AnnounceLabelID int64 `json:"announceLabelId"`
	// CallMinutes is how long a call may be answered.
	CallMinutes int `json:"callMinutes"`
	// QRCalls lets residents print a QR code for their car, by which anyone who shares their phone with the bot may
	// call them. QRCallerPerDay is how many such calls one person may make in a day, QRCarPerDay how many may reach
	// one car; both always limit (0 when saving: the default).
	QRCalls        bool `json:"qrCalls"`
	QRCallerPerDay int  `json:"qrCallerPerDay"`
	QRCarPerDay    int  `json:"qrCarPerDay"`
}

// DefaultVehicleSettings apply to whatever an admin never saved.
var DefaultVehicleSettings = VehicleSettings{CallsPerHour: 5, CallsPerDay: 20, SamePlateMinutes: 10,
	EscalateTo: EscalateToAdmins, EscalateAfterMinutes: 10, CallMinutes: 60, QRCallerPerDay: 3, QRCarPerDay: 10}

// Settings returns the module's settings, defaults filled in. A deleted label sends escalations to the admins.
func (s *VehicleService) Settings(ctx context.Context) (VehicleSettings, error) {
	v, err := s.Modules.Get(ctx, VehiclesCode)
	if err != nil {
		return VehicleSettings{}, err
	}
	var raw struct {
		CallsPerHour, CallsPerDay, SamePlateMinutes *int
		EscalateTo                                  string
		EscalateLabelID                             int64
		AnnounceLabelID                             int64
		EscalateAfterMinutes, CallMinutes           *int
		QRCalls                                     bool
		QRCallerPerDay, QRCarPerDay                 *int
	}
	_ = json.Unmarshal(v.Settings, &raw)
	st := DefaultVehicleSettings
	st.QRCalls = raw.QRCalls
	for _, f := range []struct {
		src *int
		dst *int
	}{{raw.CallsPerHour, &st.CallsPerHour}, {raw.CallsPerDay, &st.CallsPerDay}, {raw.SamePlateMinutes, &st.SamePlateMinutes},
		{raw.EscalateAfterMinutes, &st.EscalateAfterMinutes}, {raw.CallMinutes, &st.CallMinutes},
		{raw.QRCallerPerDay, &st.QRCallerPerDay}, {raw.QRCarPerDay, &st.QRCarPerDay}} {
		if f.src != nil {
			*f.dst = *f.src
		}
	}
	switch raw.EscalateTo {
	case EscalateToNone:
		st.EscalateTo = EscalateToNone
	case EscalateToLabel:
		if _, err := s.R.Labels.Get(ctx, raw.EscalateLabelID); err == nil {
			st.EscalateTo, st.EscalateLabelID = EscalateToLabel, raw.EscalateLabelID
		} else if !errors.Is(err, ErrNotFound) {
			return VehicleSettings{}, err
		}
	}
	if raw.AnnounceLabelID != 0 {
		if _, err := s.R.Labels.Get(ctx, raw.AnnounceLabelID); err == nil {
			st.AnnounceLabelID = raw.AnnounceLabelID
		} else if !errors.Is(err, ErrNotFound) {
			return VehicleSettings{}, err
		}
	}
	return st, nil
}

// SaveSettings changes the module's settings.
func (s *VehicleService) SaveSettings(ctx context.Context, st VehicleSettings, a Actor) (VehicleSettings, error) {
	if err := s.Modules.Require(ctx, VehiclesCode); err != nil {
		return VehicleSettings{}, err
	}
	if st.QRCallerPerDay == 0 {
		st.QRCallerPerDay = DefaultVehicleSettings.QRCallerPerDay
	}
	if st.QRCarPerDay == 0 {
		st.QRCarPerDay = DefaultVehicleSettings.QRCarPerDay
	}
	v := validation{}
	for name, f := range map[string]struct{ n, lo, hi int }{
		"callsPerHour": {st.CallsPerHour, 0, 100}, "callsPerDay": {st.CallsPerDay, 0, 1000},
		"samePlateMinutes": {st.SamePlateMinutes, 0, 24 * 60}, "escalateAfterMinutes": {st.EscalateAfterMinutes, 1, 24 * 60},
		"callMinutes":    {st.CallMinutes, 5, 24 * 60},
		"qrCallerPerDay": {st.QRCallerPerDay, 1, 100}, "qrCarPerDay": {st.QRCarPerDay, 1, 1000},
	} {
		if f.n < f.lo || f.n > f.hi {
			v.add(name, "out_of_range")
		}
	}
	switch st.EscalateTo {
	case EscalateToAdmins, EscalateToNone:
		st.EscalateLabelID = 0
	case EscalateToLabel:
		if _, err := s.R.Labels.Get(ctx, st.EscalateLabelID); errors.Is(err, ErrNotFound) {
			v.add("escalateLabelId", "invalid")
		} else if err != nil {
			return VehicleSettings{}, err
		}
	default:
		v.add("escalateTo", "invalid")
	}
	if st.AnnounceLabelID != 0 {
		if _, err := s.R.Labels.Get(ctx, st.AnnounceLabelID); errors.Is(err, ErrNotFound) {
			v.add("announceLabelId", "invalid")
		} else if err != nil {
			return VehicleSettings{}, err
		}
	}
	if err := v.err(); err != nil {
		return VehicleSettings{}, err
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return VehicleSettings{}, err
	}
	if err := s.Modules.SaveSettings(ctx, VehiclesCode, raw, a); err != nil {
		return VehicleSettings{}, err
	}
	return s.Settings(ctx)
}
