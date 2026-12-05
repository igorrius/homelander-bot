package domain

import (
	"encoding/json"
	"time"
)

// Period modes of a SettingPeriod value.
const (
	PeriodOff   = "off"
	PeriodOn    = "on"
	PeriodDates = "dates"
)

// Period is the value of a SettingPeriod setting.
type Period struct {
	Mode   string `json:"mode"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Yearly bool   `json:"yearly,omitempty"`
}

// validDate reports whether s is a calendar date "YYYY-MM-DD".
func validDate(s string) bool {
	_, err := time.Parse(time.DateOnly, s)
	return err == nil
}

// validMonthDay reports whether s is a day of the year "MM-DD" (02-29 too).
func validMonthDay(s string) bool {
	_, err := time.Parse(time.DateOnly, "2000-"+s) // a leap year
	return len(s) == 5 && err == nil
}

// parsePeriod reads and checks a period. Off and on keep the dates (so the
// admin can switch back to them) but do not need them.
func parsePeriod(raw json.RawMessage) (Period, bool) {
	var p Period
	if json.Unmarshal(raw, &p) != nil {
		return p, false
	}
	valid := validDate
	if p.Yearly {
		valid = validMonthDay
	}
	switch p.Mode {
	case PeriodOff, PeriodOn:
		if (p.From != "" && !valid(p.From)) || (p.To != "" && !valid(p.To)) {
			return p, false
		}
	case PeriodDates:
		if !valid(p.From) || !valid(p.To) || (!p.Yearly && p.To < p.From) {
			return p, false
		}
	default:
		return p, false
	}
	return p, true
}

// Active reports whether the period is on at t, by t's calendar day: both
// ends count. A yearly period whose end comes before its start wraps over
// the new year.
func (p Period) Active(t time.Time) bool {
	switch p.Mode {
	case PeriodOn:
		return true
	case PeriodDates:
		if !p.Yearly {
			day := t.Format(time.DateOnly)
			return day >= p.From && day <= p.To
		}
		day := t.Format("01-02")
		if p.From <= p.To {
			return day >= p.From && day <= p.To
		}
		return day >= p.From || day <= p.To
	}
	return false
}
