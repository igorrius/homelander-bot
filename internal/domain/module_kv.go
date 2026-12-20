package domain

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// ModuleKVEntry is one key of a module's private state (kv), without its value.
type ModuleKVEntry struct {
	Key       string     `json:"key"`
	Size      int        `json:"size"` // bytes of its JSON
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	UpdatedAt *time.Time `json:"updated_at,omitempty"` // none for keys written before it was kept
}

// ModuleKVStats sums up a module's private state.
type ModuleKVStats struct {
	Keys       int    `json:"keys"`
	Bytes      int64  `json:"bytes"`
	Largest    int    `json:"largest"` // bytes of the largest value
	LargestKey string `json:"largest_key,omitempty"`
}

// ModuleKVLimits are the limits of a module's private state.
type ModuleKVLimits struct {
	MaxKeys       int `json:"max_keys"`
	MaxValue      int `json:"max_value"` // bytes
	MaxTTLSeconds int `json:"max_ttl_seconds"`
}

// ModuleKVPage is a page of a module's keys, with its totals and limits.
type ModuleKVPage struct {
	Items  []ModuleKVEntry `json:"items"`
	More   bool            `json:"more"`
	Stats  ModuleKVStats   `json:"stats"`
	Limits ModuleKVLimits  `json:"limits"`
}

// ModuleKVLimitsNow are the limits the core enforces on kv.
func ModuleKVLimitsNow() ModuleKVLimits {
	return ModuleKVLimits{MaxKeys: moduleKVMaxKeys, MaxValue: moduleKVMaxValue, MaxTTLSeconds: moduleKVMaxTTL}
}

// KVKeys lists an installed module's private state for the admins, so it is
// not a black box: the keys (from prefix, after after), their sizes and times,
// with the totals and the limits.
func (r *ModuleRuntime) KVKeys(ctx context.Context, code, prefix, after string, limit int) (ModuleKVPage, error) {
	if _, err := r.Get(ctx, code); err != nil {
		return ModuleKVPage{}, err
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	now := r.Now()
	items, err := r.R.InstalledModules.KVList(ctx, code, prefix, after, limit+1, now)
	if err != nil {
		return ModuleKVPage{}, err
	}
	page := ModuleKVPage{Items: items, Limits: ModuleKVLimitsNow()}
	if len(items) > limit {
		page.Items, page.More = items[:limit], true
	}
	if page.Items == nil {
		page.Items = []ModuleKVEntry{}
	}
	page.Stats, err = r.R.InstalledModules.KVStats(ctx, code, now)
	return page, err
}

// KVStats sums up an installed module's private state.
func (r *ModuleRuntime) KVStats(ctx context.Context, code string) (ModuleKVStats, error) {
	return r.R.InstalledModules.KVStats(ctx, code, r.Now())
}

// KVValue returns one key of an installed module's private state with its
// value, for the admins; ErrNotFound for a missing or expired key.
func (r *ModuleRuntime) KVValue(ctx context.Context, code, key string) (ModuleKVEntry, json.RawMessage, error) {
	if _, err := r.Get(ctx, code); err != nil {
		return ModuleKVEntry{}, nil, err
	}
	return r.R.InstalledModules.KVEntry(ctx, code, key, r.Now())
}

// KVValueMasked is KVValue with what the module's log hides hidden in every string of the value (and every key of
// its objects): its secret settings, e-mail addresses, phone numbers and tokens. It is for an agent without the
// personal scope: a module may keep residents' contacts in its state.
func (r *ModuleRuntime) KVValueMasked(ctx context.Context, code, key string) (ModuleKVEntry, json.RawMessage, error) {
	m, err := r.Get(ctx, code)
	if err != nil {
		return ModuleKVEntry{}, nil, err
	}
	e, raw, err := r.R.InstalledModules.KVEntry(ctx, code, key, r.Now())
	if err != nil || len(raw) == 0 {
		return e, raw, err
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return e, json.RawMessage(`"[not JSON]"`), nil //nolint:nilerr // an unreadable value is shown as such, not as is
	}
	out, err := json.Marshal(maskValue(v, m.Manifest.Settings.Secrets(m.Settings)))
	if err != nil {
		return ModuleKVEntry{}, nil, err
	}
	return e, out, nil
}

// kvNearLimit is the warning for a kv value or a key count at share or more of
// its limit; "" below it.
func kvNearLimit(key string, n, keys int, share float64) string {
	switch {
	case key != "" && float64(n) >= share*moduleKVMaxValue:
		return fmt.Sprintf("kv %q is %s of the %s a value may take: when it grows past that, kv.set is refused. Split it across keys (one per item or per bucket)",
			key, kib(n), size(moduleKVMaxValue))
	case keys > 0 && float64(keys) >= share*moduleKVMaxKeys:
		return fmt.Sprintf("the module keeps %d kv keys of %d: past that, new keys are refused. Give keys a TTL or reuse them", keys, moduleKVMaxKeys)
	}
	return ""
}

// kib writes bytes as KiB with one decimal.
func kib(n int) string { return fmt.Sprintf("%.1f KiB", float64(n)/1024) }
