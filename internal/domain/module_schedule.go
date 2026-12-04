package domain

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// moduleCatchUp is how far back a schedule minute missed while the server
// was down (or busy) is still fired, once.
const moduleCatchUp = time.Hour

// ModuleEventScheduleSetting starts a schedule event whose time an admin
// chooses: "schedule:$<key>" names a setting of type schedule (cron) or time
// ("HH:MM", every day).
const ModuleEventScheduleSetting = ModuleEventSchedule + "$"

// scheduleExpr returns the cron expression of a schedule event of m, ""
// when it has none now (a setting not set).
func scheduleExpr(m InstalledModule, event string) string {
	key, ok := strings.CutPrefix(event, ModuleEventScheduleSetting)
	if !ok {
		return strings.TrimPrefix(event, ModuleEventSchedule)
	}
	norm, err := m.Manifest.Settings.Normalize(m.Settings)
	if err != nil {
		return ""
	}
	var s map[string]json.RawMessage
	_ = json.Unmarshal(norm, &s)
	var v string
	if json.Unmarshal(s[key], &v) != nil || v == "" {
		return ""
	}
	for _, f := range m.Manifest.Settings.Fields {
		if f.Key != key {
			continue
		}
		if f.Type == SettingTime {
			t, err := time.Parse("15:04", v)
			if err != nil {
				return ""
			}
			return fmt.Sprintf("%d %d * * *", t.Minute(), t.Hour())
		}
		return v
	}
	return ""
}

// location is where schedules are read: the server's time zone (TZ).
func (r *ModuleRuntime) location() *time.Location {
	if r.Location != nil {
		return r.Location
	}
	return time.Local
}

// Schedule queues the schedule events that are due: each matching minute
// once, the latest one within the last hour when minutes were missed. Run
// calls it every tick; it does nothing until the minute changes.
func (r *ModuleRuntime) Schedule(ctx context.Context) (int, error) {
	now := r.Now().In(r.location()).Truncate(time.Minute)
	if last := r.scheduled.Load(); last == now.Unix() {
		return 0, nil
	}
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return 0, err
	}
	seen, err := r.R.InstalledModules.ScheduleList(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, m := range mods {
		if !m.Running() {
			continue
		}
		for _, e := range m.Manifest.Events {
			if !strings.HasPrefix(e, ModuleEventSchedule) {
				continue
			}
			fired, err := r.scheduleOne(ctx, m, e, now, seen[[2]string{m.Code, e}])
			if err != nil {
				return n, err
			}
			if fired {
				n++
			}
		}
	}
	r.scheduled.Store(now.Unix())
	return n, nil
}

func (r *ModuleRuntime) scheduleOne(ctx context.Context, m InstalledModule, event string, now, last time.Time) (bool, error) {
	from := now.Add(-moduleCatchUp)
	if last.IsZero() {
		from = now // a new schedule starts now, it does not catch up
	} else if l := last.In(now.Location()).Add(time.Minute); l.After(from) {
		from = l
	}
	if from.After(now) {
		return false, nil
	}
	var due time.Time
	if c, err := parseCron(scheduleExpr(m, event)); err == nil {
		for t := now; !t.Before(from); t = t.Add(-time.Minute) {
			if c.match(t) {
				due = t
				break
			}
		}
	}
	fired := false
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if !due.IsZero() {
			fired = true
			if err := r.enqueue(ctx, m.Code, event, map[string]any{"at": due.UTC().Format(time.RFC3339),
				"schedule": scheduleExpr(m, event)}, 0); err != nil {
				return err
			}
		}
		return r.R.InstalledModules.ScheduleSave(ctx, m.Code, event, now)
	})
	return fired, err
}
