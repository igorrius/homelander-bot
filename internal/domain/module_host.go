package domain

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/igorrius/homelander-bot/internal/bus"
	"github.com/igorrius/homelander-bot/internal/modrt"
	"github.com/igorrius/homelander-bot/internal/obs"
	"github.com/igorrius/homelander-bot/internal/storage"
)

// Host API v1 guards.
const (
	moduleKVMaxKeys     = 10000
	moduleKVMaxValue    = 64 << 10
	moduleKVMaxTTL      = 365 * 24 * 60 * 60
	moduleKVListMax     = 500
	moduleKVListDefault = 100
	moduleRowsDefault   = 100
	moduleMetricNames   = 20
	moduleMetricSeries  = 50
	moduleMetricLabels  = 5
)

var (
	moduleKVKeyRe  = regexp.MustCompile(`^[A-Za-z0-9_.:-]{1,200}$`)
	moduleMetricRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
)

// host serves a module's host API call; the run comes from ctx.
func (r *ModuleRuntime) host(ctx context.Context, name string, raw json.RawMessage) (json.RawMessage, error) {
	run, _ := ctx.Value(runKey{}).(*moduleRun)
	if run == nil {
		return nil, modrt.Refuse("not_in_event", "host calls work only while handling an event")
	}
	if err := run.broke(); err != nil {
		return nil, err
	}
	run.calls++
	var args []json.RawMessage
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, modrt.Refuse("invalid", "bad arguments")
	}
	out, err := run.call(ctx, name, args)
	if err == nil {
		run.noteDid(name, args)
	}
	if err == nil && run.test != nil {
		err = run.test.record(name, args, out)
	}
	result := "ok"
	var refusal *modrt.Refusal
	switch {
	case errors.As(err, &refusal):
		result = "refused"
		if name != "log" {
			run.add("warn", "refused "+name+": "+refusal.Message, map[string]any{"call": name, "code": refusal.Code})
		}
	case err != nil:
		result = "error"
		r.Log.Warn("module host call failed", "module", run.mod.Code, "call", name, "err", err)
	}
	r.m.call(ctx, run.mod.Code, name, result)
	return out, err
}

// arg decodes argument i into v; a missing argument leaves v as it is.
func arg(args []json.RawMessage, i int, v any) error {
	if i >= len(args) || string(args[i]) == "null" {
		return nil
	}
	if err := json.Unmarshal(args[i], v); err != nil {
		return modrt.Refuse("invalid", "argument %d has the wrong type", i+1)
	}
	return nil
}

var null = json.RawMessage("null")

func ok(v any) (json.RawMessage, error) {
	if v == nil {
		return json.RawMessage("null"), nil
	}
	return json.Marshal(v)
}

// refusal turns a domain error of a data call into what the module sees.
func refusal(key string, err error) error {
	var ve *ValidationError
	switch {
	case err == nil:
		return nil
	case errors.As(err, &ve):
		parts := make([]string, 0, len(ve.Fields))
		for f, reason := range ve.Fields {
			parts = append(parts, f+": "+reason)
		}
		return modrt.Refuse("invalid", "%s: %s", key, strings.Join(parts, ", "))
	case errors.Is(err, ErrOwned):
		return modrt.Refuse("forbidden", "%s belongs to someone else", key)
	case errors.Is(err, ErrNotFound):
		return modrt.Refuse("not_found", "%s does not exist", key)
	}
	return err
}

func (run *moduleRun) canRead(key string) error {
	if !validPattern(key) || strings.HasSuffix(key, ".*") {
		return modrt.Refuse("invalid", "%q is not a data key", key)
	}
	if !run.mod.Manifest.CanRead(key) {
		return modrt.Refuse("forbidden", "the manifest does not let the module read %s", key)
	}
	return nil
}

func (run *moduleRun) canWrite(key string) error {
	if !validPattern(key) || strings.HasSuffix(key, ".*") {
		return modrt.Refuse("invalid", "%q is not a data key", key)
	}
	if !run.mod.Manifest.CanWrite(key) {
		return modrt.Refuse("forbidden", "the manifest does not let the module write %s", key)
	}
	return nil
}

func (run *moduleRun) call(ctx context.Context, name string, args []json.RawMessage) (json.RawMessage, error) {
	switch name {
	case "data.get":
		return run.dataGet(ctx, args)
	case "data.set":
		return run.dataSet(ctx, args)
	case "table.rows":
		return run.tableRows(ctx, args)
	case "table.upsert":
		return run.tableUpsert(ctx, args)
	case "table.delete":
		return run.tableDelete(ctx, args)
	case "kv.get":
		return run.kvGet(ctx, args)
	case "kv.set":
		return run.kvSet(ctx, args)
	case "kv.list":
		return run.kvList(ctx, args)
	case "settings.get":
		norm, err := run.mod.Manifest.Settings.Normalize(run.mod.Settings)
		if err != nil {
			return nil, refusal("settings", err)
		}
		return norm, nil
	case "bus.publish":
		return run.busPublish(ctx, args)
	case "modules.call":
		return run.modulesCall(ctx, args)
	case "msg.send":
		return run.msgSend(ctx, args)
	case "msg.delete":
		return run.msgDelete(ctx, args)
	case "msg.edit":
		return run.msgEdit(ctx, args)
	case "msg.pin":
		return run.msgPin(ctx, args, true)
	case "msg.unpin":
		return run.msgPin(ctx, args, false)
	case "msg.delete_group":
		return run.msgDeleteGroup(ctx, args)
	case "chat.approve":
		return run.chatDecide(ctx, args, true)
	case "chat.decline":
		return run.chatDecide(ctx, args, false)
	case "chat.invite":
		return run.chatInvite(ctx, args)
	case "chat.remove":
		return run.chatRemove(ctx, args)
	case "msg.tag_members":
		return run.msgTagMembers(ctx, args)
	case "msg.tag_user":
		return run.msgTagUser(ctx, args)
	case "msg.send_premise":
		return run.msgSendPremise(ctx, args)
	case "msg.reply":
		return run.msgReply(ctx, args)
	case "msg.dm":
		return run.msgDM(ctx, args)
	case "vehicles.normalize":
		return run.vehiclesNormalize(args)
	case "vehicles.lookup":
		return run.vehiclesLookup(ctx, args)
	case "vehicles.call":
		return run.vehiclesCall(ctx, args)
	case "requests.create":
		return run.requestsCreate(ctx, args)
	case "requests.comment":
		return run.requestsComment(ctx, args)
	case "requests.transition":
		return run.requestsTransition(ctx, args)
	case "requests.get":
		return run.requestsGet(ctx, args)
	case "fields.list":
		return run.fieldsList(ctx)
	case "fields.get":
		return run.fieldsGet(ctx, args)
	case "fields.set":
		return run.fieldsSet(ctx, args)
	case "fields.find":
		return run.fieldsFind(ctx, args)
	case "pages.badge":
		return run.pagesBadge(ctx, args)
	case "files.get":
		return run.filesGet(ctx, args)
	case "files.list":
		return run.filesList(ctx, args)
	case "files.delete":
		return run.filesDelete(ctx, args)
	case "people.with_permission":
		return run.peopleWithPermission(ctx, args)
	case "people.get":
		return run.peopleGet(ctx, args)
	case "stock.houses":
		return run.stockHouses(ctx)
	case "stock.premise":
		return run.stockPremise(ctx, args)
	case "stock.premises":
		return run.stockPremises(ctx, args)
	case "property.ownerships":
		return run.propertyOwnerships(ctx, args)
	case "http.fetch":
		return run.httpFetch(ctx, args)
	case "http.send":
		return run.httpSend(ctx, args)
	case "log":
		return run.logCall(args)
	case "metric":
		return run.metricCall(ctx, args)
	case "now":
		return ok(run.rt.Now().UTC().Format("2006-01-02T15:04:05.000Z07:00"))
	case "random":
		if run.rt.Random != nil {
			return ok(run.rt.Random())
		}
		return ok(rand.Float64()) //nolint:gosec // a module's random(), not a secret
	}
	return nil, modrt.Refuse("unknown", "there is no host function %s in %s", name, ModuleAPI)
}

func (run *moduleRun) dataGet(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var key string
	if err := arg(args, 0, &key); err != nil {
		return nil, err
	}
	if err := run.canRead(key); err != nil {
		return nil, err
	}
	it, err := run.rt.R.Data.GetByKey(ctx, key)
	if errors.Is(err, ErrNotFound) {
		return ok(nil)
	}
	if err != nil {
		return nil, err
	}
	if it.Owner != "" && run.rt.Data != nil {
		off, err := run.rt.Data.Modules.DisabledOwners(ctx)
		if err != nil {
			return nil, err
		}
		if off[it.Owner] {
			return ok(nil)
		}
	}
	out := map[string]any{"key": it.Key, "kind": it.Kind, "description": it.Description,
		"updated_at": it.UpdatedAt.UTC().Format(time.RFC3339Nano)}
	if it.Kind == DataValue {
		out["type"], out["value"] = it.ValueType, it.Value
	} else {
		out["columns"], out["row_count"] = it.Columns, it.RowCount
	}
	return ok(out)
}

// valueType guesses a new value item's type from its JSON.
func valueType(raw json.RawMessage) DataType {
	switch t := bytes.TrimSpace(raw); {
	case len(t) == 0, string(t) == "null":
		return ""
	case t[0] == '"':
		return DataText
	case t[0] == 't', t[0] == 'f':
		return DataBool
	case t[0] == '{', t[0] == '[':
		return DataJSON
	}
	return DataNumber
}

func (run *moduleRun) dataSet(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var (
		key  string
		opts struct {
			Type        DataType `json:"type"`
			Description *string  `json:"description"`
		}
	)
	if err := arg(args, 0, &key); err != nil {
		return nil, err
	}
	if err := arg(args, 2, &opts); err != nil {
		return nil, err
	}
	if err := run.canWrite(key); err != nil {
		return nil, err
	}
	value := json.RawMessage("null")
	if len(args) > 1 {
		value = args[1]
	}
	t := opts.Type
	if t == "" {
		if _, err := run.rt.R.Data.GetByKey(ctx, key); errors.Is(err, ErrNotFound) {
			if t = valueType(value); t == "" {
				return nil, modrt.Refuse("invalid", "%s: give the type of a new item in options.type", key)
			}
		}
	}
	owner := ModuleOwner(run.mod.Code)
	_, err := run.rt.Data.SetOwnedValue(ctx, owner, key, t, opts.Description, value, ModuleActor(run.mod.Code))
	return null, refusal(key, err)
}

type moduleRow struct {
	ID    *int64                     `json:"id,omitempty"`
	Cells map[string]json.RawMessage `json:"cells"`
}

func (run *moduleRun) tableRows(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var (
		key    string
		filter map[string]json.RawMessage
		limit  = moduleRowsDefault
	)
	if err := arg(args, 0, &key); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &filter); err != nil {
		return nil, err
	}
	if err := arg(args, 2, &limit); err != nil {
		return nil, err
	}
	if limit < 1 || limit > maxDataRows {
		return nil, modrt.Refuse("invalid", "limit must be 1 to %d", maxDataRows)
	}
	if err := run.canRead(key); err != nil {
		return nil, err
	}
	it, err := run.rt.R.Data.GetByKey(ctx, key)
	if errors.Is(err, ErrNotFound) {
		return ok([]moduleRow{})
	}
	if err != nil {
		return nil, err
	}
	if it.Kind != DataTable {
		return nil, modrt.Refuse("invalid", "%s is not a table", key)
	}
	want := map[string]string{}
	for col, v := range filter {
		var buf bytes.Buffer
		if json.Compact(&buf, v) != nil {
			return nil, modrt.Refuse("invalid", "bad filter")
		}
		want[col] = buf.String()
	}
	rows, err := run.rt.R.Data.Rows(ctx, it.ID)
	if err != nil {
		return nil, err
	}
	out := []moduleRow{}
	for _, row := range rows {
		match := true
		for col, v := range want {
			var buf bytes.Buffer
			c, has := row.Cells[col]
			if !has {
				c = json.RawMessage("null")
			}
			_ = json.Compact(&buf, c)
			if buf.String() != v {
				match = false
				break
			}
		}
		if !match {
			continue
		}
		id := row.ID
		out = append(out, moduleRow{ID: &id, Cells: row.Cells})
		if len(out) == limit {
			break
		}
	}
	return ok(out)
}

func (run *moduleRun) tableUpsert(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var (
		key  string
		rows []moduleRow
		opts struct {
			Columns     *[]DataColumn `json:"columns"`
			Description *string       `json:"description"`
		}
	)
	if err := arg(args, 0, &key); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &rows); err != nil {
		return nil, err
	}
	if err := arg(args, 2, &opts); err != nil {
		return nil, err
	}
	if err := run.canWrite(key); err != nil {
		return nil, err
	}
	if len(rows) > maxDataRows {
		return nil, modrt.Refuse("invalid", "at most %d rows at once", maxDataRows)
	}
	var cols []DataColumn
	if opts.Columns != nil {
		cols = *opts.Columns
		for i := range cols {
			if cols[i].Label == "" {
				cols[i].Label = cols[i].Name
			}
		}
	}
	patches := make([]RowPatch, len(rows))
	for i, row := range rows {
		patches[i] = RowPatch{ID: row.ID, Cells: row.Cells}
		if patches[i].Cells == nil {
			patches[i].Cells = map[string]json.RawMessage{}
		}
	}
	ids, err := run.rt.Data.UpsertOwnedRows(ctx, ModuleOwner(run.mod.Code), key, cols, opts.Description, patches, ModuleActor(run.mod.Code))
	if err != nil {
		return nil, refusal(key, err)
	}
	if ids == nil {
		ids = []int64{}
	}
	return ok(ids)
}

func (run *moduleRun) tableDelete(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var (
		key string
		ids []int64
	)
	if err := arg(args, 0, &key); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &ids); err != nil {
		return nil, err
	}
	if err := run.canWrite(key); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return ok(nil)
	}
	return null, refusal(key, run.rt.Data.DeleteOwnedRows(ctx, ModuleOwner(run.mod.Code), key, ids))
}

func (run *moduleRun) kvKey(args []json.RawMessage) (string, error) {
	var key string
	if err := arg(args, 0, &key); err != nil {
		return "", err
	}
	if !moduleKVKeyRe.MatchString(key) {
		return "", modrt.Refuse("invalid", "a key is 1–200 letters, digits and _ . : -")
	}
	return key, nil
}

func (run *moduleRun) kvGet(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	key, err := run.kvKey(args)
	if err != nil {
		return nil, err
	}
	if run.test != nil {
		return ok(run.test.kvGet(key, run.rt.Now()))
	}
	v, err := run.rt.R.InstalledModules.KVGet(ctx, run.mod.Code, key, run.rt.Now())
	if errors.Is(err, ErrNotFound) {
		return ok(nil)
	}
	return v, err
}

func (run *moduleRun) kvSet(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	key, err := run.kvKey(args)
	if err != nil {
		return nil, err
	}
	var ttl int
	if err := arg(args, 2, &ttl); err != nil {
		return nil, err
	}
	kv := run.rt.R.InstalledModules
	if len(args) < 2 || string(args[1]) == "null" {
		if run.test != nil {
			delete(run.test.kv, key)
			return null, nil
		}
		return null, kv.KVDelete(ctx, run.mod.Code, key)
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, args[1]); err != nil {
		return nil, modrt.Refuse("invalid", "the value is not JSON")
	}
	if buf.Len() > moduleKVMaxValue {
		return nil, modrt.Refuse("too_large", "a value is at most 64 KiB")
	}
	if ttl < 0 || ttl > moduleKVMaxTTL {
		return nil, modrt.Refuse("invalid", "ttl is 1 second to 1 year")
	}
	now := run.rt.Now()
	var exp *time.Time
	if ttl > 0 {
		t := now.Add(time.Duration(ttl) * time.Second)
		exp = &t
	}
	if run.test != nil {
		if run.test.kvGet(key, now) == nil && run.test.kvCount(now) >= moduleKVMaxKeys {
			return nil, modrt.Refuse("too_many", "a module keeps at most %d keys", moduleKVMaxKeys)
		}
		run.test.kv[key] = moduleTestKV{value: buf.Bytes(), expires: exp}
		run.kvWarn(key, buf.Len(), 0)
		return null, nil
	}
	if _, err := kv.KVGet(ctx, run.mod.Code, key, now); errors.Is(err, ErrNotFound) {
		n, err := kv.KVCount(ctx, run.mod.Code, now)
		if err != nil {
			return nil, err
		}
		if n >= moduleKVMaxKeys {
			return nil, modrt.Refuse("too_many", "a module keeps at most %d keys", moduleKVMaxKeys)
		}
		run.kvWarn("", 0, n+1)
	} else if err != nil {
		return nil, err
	}
	run.kvWarn(key, buf.Len(), 0)
	return null, kv.KVSet(ctx, run.mod.Code, key, buf.Bytes(), exp, now)
}

// kvListOptions are kv.list's options.
type kvListOptions struct {
	Prefix string `json:"prefix"`
	After  string `json:"after"`
	Limit  int    `json:"limit"`
}

// kvListAnswer is a page of the module's own keys: next is the key to pass as
// after for the next page, null on the last one.
type kvListAnswer struct {
	Keys []ModuleKVEntry `json:"keys"`
	Next *string         `json:"next"`
}

// kvList lists the module's own keys that have not expired, without values,
// in key order, so it can find and clean up what it kept.
func (run *moduleRun) kvList(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var o kvListOptions
	if err := arg(args, 0, &o); err != nil {
		return nil, err
	}
	if o.Limit == 0 {
		o.Limit = moduleKVListDefault
	}
	if o.Limit < 1 || o.Limit > moduleKVListMax {
		return nil, modrt.Refuse("invalid", "limit is 1–%d", moduleKVListMax)
	}
	if len(o.Prefix) > 200 || len(o.After) > 200 {
		return nil, modrt.Refuse("invalid", "prefix and after are at most 200 characters")
	}
	now := run.rt.Now()
	var items []ModuleKVEntry
	if run.test != nil {
		items = run.test.kvList(o.Prefix, o.After, o.Limit+1, now)
	} else {
		var err error
		if items, err = run.rt.R.InstalledModules.KVList(ctx, run.mod.Code, o.Prefix, o.After, o.Limit+1, now); err != nil {
			return nil, err
		}
	}
	out := kvListAnswer{Keys: items}
	if len(items) > o.Limit {
		out.Keys = items[:o.Limit]
		next := out.Keys[o.Limit-1].Key
		out.Next = &next
	}
	if out.Keys == nil {
		out.Keys = []ModuleKVEntry{}
	}
	return ok(out)
}

// kvWarn writes a warning to the module's log when a kv value or the key
// count comes near its limit, before the limit refuses a write.
func (run *moduleRun) kvWarn(key string, n, keys int) {
	if msg := kvNearLimit(key, n, keys, moduleWarnShare); msg != "" {
		run.add("warn", msg, nil)
	}
}

func (run *moduleRun) busPublish(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var topic string
	if err := arg(args, 0, &topic); err != nil {
		return nil, err
	}
	t, found := run.mod.Manifest.Topic(topic)
	if !found {
		return nil, modrt.Refuse("forbidden", "the manifest does not publish %s", topic)
	}
	payload := json.RawMessage("{}")
	if len(args) > 1 && string(args[1]) != "null" {
		payload = args[1]
	}
	if problem := t.Schema.CheckPayload(payload); problem != "" {
		return nil, modrt.Refuse("invalid", "%s: %s", topic, problem)
	}
	hops := run.ev.Hops + 1
	if hops > ModuleMaxHops {
		return nil, modrt.Refuse("loop", "the event passed %d modules already", ModuleMaxHops)
	}
	if run.test != nil {
		n, err := run.rt.listeners(ctx, ModuleEventBus+topic, "")
		if err != nil {
			return nil, err
		}
		return ok(map[string]any{"delivered": n, "test": true})
	}
	n, err := run.rt.deliver(ctx, ModuleEventBus+topic, map[string]any{"topic": topic, "payload": payload, "publisher": run.mod.Code}, hops, "")
	if err != nil {
		return nil, err
	}
	run.rt.published(ctx, topic, payload, hops)
	if t.Visibility == TopicResidents && run.rt.Bus != nil {
		e := ModuleTopicEvent{Topic: topic, Module: run.mod.Code, Payload: payload, At: run.rt.Now().UTC()}
		b := run.rt.Bus
		storage.AfterCommit(ctx, func() { bus.Publish(b, e) })
	}
	return ok(map[string]int{"delivered": n})
}

func (run *moduleRun) logCall(args []json.RawMessage) (json.RawMessage, error) {
	var (
		level, msg string
		attrs      map[string]any
	)
	if err := arg(args, 0, &level); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &msg); err != nil {
		return nil, err
	}
	_ = arg(args, 2, &attrs)
	run.log(level, msg, attrs)
	return ok(nil)
}

func (run *moduleRun) metricCall(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var (
		name   string
		value  float64
		labels map[string]string
	)
	if err := arg(args, 0, &name); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &value); err != nil {
		return nil, err
	}
	if err := arg(args, 2, &labels); err != nil {
		return nil, err
	}
	if !moduleMetricRe.MatchString(name) {
		return nil, modrt.Refuse("invalid", "a metric name is lower case letters, digits and _")
	}
	if len(labels) > moduleMetricLabels {
		return nil, modrt.Refuse("invalid", "at most %d labels", moduleMetricLabels)
	}
	attrs := make([]attribute.KeyValue, 0, len(labels))
	var series strings.Builder
	for _, k := range sortedKeys(labels) {
		v := labels[k]
		if !moduleMetricRe.MatchString(k) || utf8.RuneCountInString(v) > 100 || k == "module" {
			return nil, modrt.Refuse("invalid", "bad label %q", k)
		}
		attrs = append(attrs, attribute.String(k, v))
		fmt.Fprintf(&series, "%s=%s;", k, v)
	}
	counter := strings.HasSuffix(name, "_total")
	if counter && value < 0 {
		return nil, modrt.Refuse("invalid", "a counter (…_total) only grows")
	}
	if run.test != nil {
		return null, run.test.metric(name, counter, series.String(), value, labels)
	}
	mi := run.rt.m
	if mi == nil {
		return ok(nil)
	}
	cm, err := mi.metric(run.mod.Code, name, counter, series.String())
	if err != nil {
		return nil, err
	}
	if counter {
		cm.counter.Add(ctx, value, metric.WithAttributes(attrs...))
	} else {
		cm.gauge.Record(ctx, value, metric.WithAttributes(attrs...))
	}
	return ok(nil)
}

func sortedKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// metric returns a module's own instrument, making it on first use, within
// the caps on names and series. A name ending in _total is a counter
// (module_<code>_<name> in Prometheus), any other a gauge.
func (mi *moduleInstruments) metric(module, name string, counter bool, series string) (*customMetric, error) {
	mi.mu.Lock()
	defer mi.mu.Unlock()
	key := module + "/" + name
	cm := mi.custom[key]
	if cm == nil {
		n := 0
		for k := range mi.custom {
			if strings.HasPrefix(k, module+"/") {
				n++
			}
		}
		if n >= moduleMetricNames {
			return nil, modrt.Refuse("too_many", "a module has at most %d metrics", moduleMetricNames)
		}
		cm = &customMetric{series: map[string]bool{}}
		full := "module." + module + "." + strings.TrimSuffix(name, "_total")
		desc := metric.WithDescription("Reported by module " + module + ".")
		if counter {
			cm.counter = obs.Must(mi.meter.Float64Counter(full, desc))
		} else {
			cm.gauge = obs.Must(mi.meter.Float64Gauge(full, desc))
		}
		mi.custom[key] = cm
	}
	if (cm.counter != nil) != counter {
		return nil, modrt.Refuse("invalid", "%s was a %s", name, map[bool]string{true: "counter", false: "gauge"}[cm.counter != nil])
	}
	if !cm.series[series] {
		if len(cm.series) >= moduleMetricSeries {
			return nil, modrt.Refuse("too_many", "%s has at most %d label sets", name, moduleMetricSeries)
		}
		cm.series[series] = true
	}
	return cm, nil
}
