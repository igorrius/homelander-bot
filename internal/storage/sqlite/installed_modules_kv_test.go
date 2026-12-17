package sqlite_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

// TestModuleKVList: the admins' view of a module's private state lists keys
// without values by prefix and page, leaves out the expired, and sums up.
func TestModuleKVList(t *testing.T) {
	db := sqlitetest.New(t)
	r := sqlite.InstalledModules{DB: db}
	if err := r.Save(ctx, domain.InstalledModule{Code: "m", Version: "1.0.0", Manifest: domain.ModuleManifest{Code: "m"}, Enabled: true,
		InstalledAt: t0, UpdatedAt: t0}); err != nil {
		t.Fatal(err)
	}
	past, later := t0.Add(-time.Minute), t0.Add(time.Hour)
	for _, kv := range []struct {
		key, value string
		exp        *time.Time
	}{{"svc:a", `{"x":"ще"}`, nil}, {"svc:b", `[1,2,3]`, &later}, {"svc:old", `1`, &past}, {"pmap", `{"1":["1",""]}`, nil}} {
		if err := r.KVSet(ctx, "m", kv.key, json.RawMessage(kv.value), kv.exp, t0); err != nil {
			t.Fatal(err)
		}
	}
	got, err := r.KVList(ctx, "m", "svc:", "", 10, t0)
	if err != nil || len(got) != 2 || got[0].Key != "svc:a" || got[0].Size != 12 || got[0].UpdatedAt == nil || !got[0].UpdatedAt.Equal(t0) ||
		got[1].Key != "svc:b" || got[1].ExpiresAt == nil {
		t.Fatalf("list = %+v, %v", got, err)
	}
	if got, _ := r.KVList(ctx, "m", "", "pmap", 1, t0); len(got) != 1 || got[0].Key != "svc:a" {
		t.Errorf("page after pmap = %+v", got)
	}
	e, v, err := r.KVEntry(ctx, "m", "svc:b", t0)
	if err != nil || string(v) != `[1,2,3]` || e.Size != 7 {
		t.Errorf("entry = %+v %s %v", e, v, err)
	}
	if _, _, err := r.KVEntry(ctx, "m", "svc:old", t0); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("expired entry: %v", err)
	}
	st, err := r.KVStats(ctx, "m", t0)
	if err != nil || st.Keys != 3 || st.Bytes != 12+7+14 || st.Largest != 14 || st.LargestKey != "pmap" {
		t.Errorf("stats = %+v, %v", st, err)
	}
	if st, err := r.KVStats(ctx, "none", t0); err != nil || st.Keys != 0 {
		t.Errorf("empty stats = %+v, %v", st, err)
	}
}
