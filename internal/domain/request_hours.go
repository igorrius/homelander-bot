package domain

import (
	"context"
	"slices"
	"strconv"
	"time"
)

// WorkHours are the hours a community's team works, for deadlines that count only those (spec 2026-12-15 §7).
type WorkHours struct {
	// Days are Monday to Sunday; nil: a day off.
	Days [7]*WorkDay `json:"days"`
	// DaysOff are dates (YYYY-MM-DD) nobody works, such as public holidays.
	DaysOff []string `json:"days_off"`
}

// WorkDay is one weekday's hours, "HH:MM"; To may be "24:00".
type WorkDay struct {
	From string `json:"from"`
	To   string `json:"to"`
}

// MaxWorkDaysOff is how many dates off a community keeps.
const MaxWorkDaysOff = 200

// workHorizon is how many days ahead a deadline is looked for; past it the hours have too little work in them.
const workHorizon = 3 * 366

// DefaultWorkHours apply until someone saves the community's own.
func DefaultWorkHours() WorkHours {
	h := WorkHours{DaysOff: []string{}}
	for i := range 5 {
		h.Days[i] = &WorkDay{From: "09:00", To: "18:00"}
	}
	return h
}

// clockMinutes reads "HH:MM" as minutes since midnight; "24:00" is the day's end.
func clockMinutes(s string) (int, bool) {
	if len(s) != 5 || s[2] != ':' {
		return 0, false
	}
	h, err1 := strconv.Atoi(s[:2])
	m, err2 := strconv.Atoi(s[3:])
	if err1 != nil || err2 != nil || h < 0 || m < 0 || m > 59 || h > 24 || (h == 24 && m > 0) {
		return 0, false
	}
	return h*60 + m, true
}

func (h WorkHours) check() error {
	v := validation{}
	any := false
	for i, d := range h.Days {
		if d == nil {
			continue
		}
		from, ok1 := clockMinutes(d.From)
		to, ok2 := clockMinutes(d.To)
		if !ok1 || !ok2 || from >= to {
			v.add("days."+strconv.Itoa(i), "invalid")
		}
		any = true
	}
	if !any {
		v.add("days", "required")
	}
	if len(h.DaysOff) > MaxWorkDaysOff {
		v.add("daysOff", "too_many")
	}
	for _, d := range h.DaysOff {
		if _, err := time.Parse(time.DateOnly, d); err != nil {
			v.add("daysOff", "invalid")
		}
	}
	return v.err()
}

// span returns the working hours of the day that is n days after the day of t; ok is false on a day off.
func (h WorkHours) span(t time.Time, n int) (from, to time.Time, ok bool) {
	y, m, d := t.Date()
	day := time.Date(y, m, d+n, 12, 0, 0, 0, t.Location())
	w := h.Days[(int(day.Weekday())+6)%7]
	if w == nil || slices.Contains(h.DaysOff, day.Format(time.DateOnly)) {
		return
	}
	a, ok1 := clockMinutes(w.From)
	b, ok2 := clockMinutes(w.To)
	at := func(min int) time.Time { return time.Date(y, m, d+n, min/60, min%60, 0, 0, t.Location()) }
	return at(a), at(b), ok1 && ok2
}

// Between is how much working time passed from a to b.
func (h WorkHours) Between(a, b time.Time, loc *time.Location) time.Duration {
	a, b = a.In(loc), b.In(loc)
	var sum time.Duration
	for n := 0; ; n++ {
		y, m, d := a.Date()
		if !time.Date(y, m, d+n, 0, 0, 0, 0, loc).Before(b) {
			return sum
		}
		from, to, ok := h.span(a, n)
		if !ok {
			continue
		}
		if from.Before(a) {
			from = a
		}
		if to.After(b) {
			to = b
		}
		if to.After(from) {
			sum += to.Sub(from)
		}
	}
}

// Add is the moment when d of working time has passed since t; false when the hours never give that much.
func (h WorkHours) Add(t time.Time, d time.Duration, loc *time.Location) (time.Time, bool) {
	t = t.In(loc)
	if d <= 0 {
		return t, true
	}
	for n := range workHorizon {
		from, to, ok := h.span(t, n)
		if !ok {
			continue
		}
		if from.Before(t) {
			from = t
		}
		if !to.After(from) {
			continue
		}
		if have := to.Sub(from); have < d {
			d -= have
			continue
		}
		return from.Add(d), true
	}
	return time.Time{}, false
}

// WorkHours returns the community's working hours.
func (s *RequestService) WorkHours(ctx context.Context) (WorkHours, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return WorkHours{}, err
	}
	return s.R.Requests.WorkHours(ctx)
}

// SaveWorkHours sets the community's working hours; the caller holds requests.manage.
func (s *RequestService) SaveWorkHours(ctx context.Context, h WorkHours, a Actor) (WorkHours, error) {
	if err := s.Modules.Require(ctx, RequestsCode); err != nil {
		return h, err
	}
	if err := h.check(); err != nil {
		return h, err
	}
	h.DaysOff = slices.Clone(h.DaysOff)
	if h.DaysOff == nil {
		h.DaysOff = []string{}
	}
	slices.Sort(h.DaysOff)
	h.DaysOff = slices.Compact(h.DaysOff)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Requests.SaveWorkHours(ctx, h); err != nil {
			return err
		}
		return s.audit(ctx, a, ActRequestWorkHours, 0, map[string]any{"days": h.Days, "daysOff": len(h.DaysOff)})
	})
	return h, err
}
