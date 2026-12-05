package domain_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestModuleRemove: a removed module stops and leaves nothing but its data,
// which stays hidden and reserved for the grace period, comes back when the
// module is installed again, is kept as the admin's own on request, and is
// deleted when the time comes.
func TestModuleRemove(t *testing.T) {
	t.Parallel()
	e, rt := moduleEnv(t)
	e.data.Modules.InstalledOff = rt.DisabledOwners
	e.data.Modules.Installed = rt.Reserved
	m := manifest("power", []string{"install", "upgrade"}, []string{"power.*"}, nil)
	src := `export function on_event() { homelander.data.set("power.state", "on", {type: "text"}); homelander.kv.set("k", 1); }`
	install(t, rt, m, src)
	drain(t, rt)
	pub := domain.VisPublic
	if _, err := e.data.Patch(ctx, "power.state", domain.DataInput{Visibility: &pub}, domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	served := func() bool {
		_, err := e.data.PublicOne(ctx, "power.state", "10.0.0.1")
		return err == nil
	}

	rec, err := rt.Remove(ctx, "power", domain.Actor{})
	if err != nil || rec == nil || rec.Version != m.Version || !rec.DeleteAt.Equal(e.clock.Now().Add(domain.ModuleDataGrace)) {
		t.Fatalf("remove = %+v, %v", rec, err)
	}
	if _, err := rt.Get(ctx, "power"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("the module is still there: %v", err)
	}
	if vs, _ := rt.Versions(ctx, "power"); len(vs) != 0 {
		t.Errorf("versions left: %+v", vs)
	}
	if _, err := rt.Remove(ctx, "power", domain.Actor{}); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("removed twice: %v", err)
	}
	if served() {
		t.Error("a removed module's data is served")
	}
	if !rt.Reserved("power.other") {
		t.Error("a removed module's prefix is free while its data waits")
	}
	if list, _ := rt.Removals(ctx); len(list) != 1 || list[0].Code != "power" {
		t.Fatalf("removals = %+v", list)
	}

	// Installed again: the data is its own again, the record is gone.
	install(t, rt, m, src)
	if list, _ := rt.Removals(ctx); len(list) != 0 {
		t.Errorf("removals after a new install = %+v", list)
	}
	if !served() {
		t.Error("the data did not come back")
	}

	// Removed and kept: the items belong to no module and are served.
	if _, err := rt.Remove(ctx, "power", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	keys, err := rt.KeepData(ctx, "power", domain.Actor{})
	if err != nil || !slices.Equal(keys, []string{"power.state"}) {
		t.Fatalf("keep = %v, %v", keys, err)
	}
	if it, err := e.data.Get(ctx, "power.state"); err != nil || it.Item.Owner != "" {
		t.Errorf("kept item = %+v, %v", it.Item, err)
	}
	if !served() || rt.Reserved("power.other") {
		t.Error("kept data is hidden or still reserved")
	}
	var ve *domain.ValidationError
	if _, err := rt.Install(ctx, m, src, domain.Actor{}); !errors.As(err, &ve) || ve.Fields["code"] != "prefix_taken" {
		t.Errorf("installed over kept data: %v", err)
	}
	if err := e.data.Delete(ctx, "power.state", domain.Actor{}); err != nil {
		t.Fatalf("an admin cannot delete kept data: %v", err)
	}

	// Removed and left: the data goes when the grace period is over.
	install(t, rt, m, src)
	drain(t, rt)
	if _, err := rt.Remove(ctx, "power", domain.Actor{}); err != nil {
		t.Fatal(err)
	}
	e.clock.Advance(domain.ModuleDataGrace - 1)
	if err := rt.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.data.Get(ctx, "power.state"); err != nil {
		t.Fatalf("deleted before its time: %v", err)
	}
	e.clock.Advance(1)
	if err := rt.Prune(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := e.data.Get(ctx, "power.state"); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("not deleted: %v", err)
	}
	if list, _ := rt.Removals(ctx); len(list) != 0 || rt.Reserved("power.other") {
		t.Errorf("removals after deletion = %+v", list)
	}
	entries, _, _ := e.r.Audit.List(ctx, domain.AuditFilter{Actions: []string{domain.ActModuleRemoved, domain.ActModuleDataKept, domain.ActModuleDataDeleted}})
	if len(entries) != 5 {
		t.Errorf("audit = %d entries", len(entries))
	}

	// A module without data leaves no record.
	install(t, rt, manifest("quiet", []string{"install"}, []string{"quiet.*"}, nil), `export function on_event() {}`)
	if rec, err := rt.Remove(ctx, "quiet", domain.Actor{}); err != nil || rec != nil {
		t.Errorf("remove quiet = %+v, %v", rec, err)
	}
}
