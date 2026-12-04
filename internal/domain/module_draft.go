package domain

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// ModuleHash identifies a manifest and source: a draft's test and its
// install proposal hold it, so what is installed is what was tested.
func ModuleHash(m ModuleManifest, source string) string {
	b, _ := json.Marshal(m)
	h := sha256.New()
	h.Write(b)
	h.Write([]byte{0})
	h.Write([]byte(source))
	return hex.EncodeToString(h.Sum(nil))[:32]
}

// versionNewer reports whether version a (x.y.z) is above b.
func versionNewer(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < 3 && i < len(pa) && i < len(pb); i++ {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		if x != y {
			return x > y
		}
	}
	return false
}

// Drafts returns every draft.
func (r *ModuleRuntime) Drafts(ctx context.Context) ([]ModuleDraft, error) {
	return r.R.InstalledModules.DraftList(ctx)
}

// Draft returns one draft.
func (r *ModuleRuntime) Draft(ctx context.Context, code string) (ModuleDraft, error) {
	return r.R.InstalledModules.DraftGet(ctx, code)
}

// SaveDraft checks a module (manifest, syntax, on_event) and keeps it as the
// draft of its code, replacing an older draft. For an installed module the
// draft must be a newer version. A changed draft loses its last test.
func (r *ModuleRuntime) SaveDraft(ctx context.Context, m ModuleManifest, source string, a Actor) (ModuleDraft, error) {
	if err := r.Check(ctx, m, source); err != nil {
		return ModuleDraft{}, err
	}
	var out ModuleDraft
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		inst, err := r.R.InstalledModules.Get(ctx, m.Code)
		switch {
		case err == nil && !versionNewer(m.Version, inst.Version):
			return &ValidationError{Fields: map[string]string{"version": "not_newer"}, Details: map[string]string{"installed": inst.Version}}
		case err != nil && !errors.Is(err, ErrNotFound):
			return err
		}
		now := r.Now()
		out = ModuleDraft{Code: m.Code, Version: m.Version, Manifest: m, Source: source, Hash: ModuleHash(m, source),
			UpdatedBy: a.UserID, CreatedAt: now, UpdatedAt: now}
		prev, err := r.R.InstalledModules.DraftGet(ctx, m.Code)
		switch {
		case err == nil:
			out.CreatedAt = prev.CreatedAt
			if prev.Hash == out.Hash {
				out.Test = prev.Test
			}
		case !errors.Is(err, ErrNotFound):
			return err
		}
		if err := r.R.InstalledModules.DraftSave(ctx, out); err != nil {
			return err
		}
		return r.audit(ctx, a, ActModuleDraft, m.Code, map[string]any{"version": m.Version, "hash": out.Hash})
	})
	return out, err
}

// installable is a draft that can be installed now: unchanged since the
// proposal (hash), tested green as it is, newer than the installed version
// and still passing Check. It also returns the installed module, if any.
func (r *ModuleRuntime) installable(ctx context.Context, code, hash string) (ModuleDraft, *InstalledModule, error) {
	d, err := r.R.InstalledModules.DraftGet(ctx, code)
	if errors.Is(err, ErrNotFound) {
		return ModuleDraft{}, nil, &ValidationError{Fields: map[string]string{"draft": "missing"}}
	}
	if err != nil {
		return ModuleDraft{}, nil, err
	}
	switch {
	case hash != "" && d.Hash != hash:
		return ModuleDraft{}, nil, &ValidationError{Fields: map[string]string{"draft": "changed"}}
	case d.Test == nil || d.Test.Hash != d.Hash:
		return ModuleDraft{}, nil, &ValidationError{Fields: map[string]string{"test": "missing"}}
	case !d.Test.Passed:
		return ModuleDraft{}, nil, &ValidationError{Fields: map[string]string{"test": "failed"}}
	}
	var prev *InstalledModule
	inst, err := r.R.InstalledModules.Get(ctx, code)
	switch {
	case err == nil:
		if !versionNewer(d.Version, inst.Version) {
			return ModuleDraft{}, nil, &ValidationError{Fields: map[string]string{"version": "not_newer"}, Details: map[string]string{"installed": inst.Version}}
		}
		prev = &inst
	case !errors.Is(err, ErrNotFound):
		return ModuleDraft{}, nil, err
	}
	if err := r.Check(ctx, d.Manifest, d.Source); err != nil {
		return ModuleDraft{}, nil, err
	}
	return d, prev, nil
}
