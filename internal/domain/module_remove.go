package domain

import (
	"context"
	"errors"

	"github.com/igorrius/homelander-bot/internal/storage"
)

// Remove removes an installed module: it stops at once, and its settings,
// private state, queued events, log and versions are deleted. Its own data
// stays hidden for ModuleDataGrace, then is deleted, unless an admin keeps it
// (KeepData) or installs the module again, which takes the data back. A
// module without data leaves no record, and roles lose its permissions; with
// data they keep them until the data is kept or deleted (D1). It returns the
// record, if any.
func (r *ModuleRuntime) Remove(ctx context.Context, code string, a Actor) (*ModuleRemoval, error) {
	var out *ModuleRemoval
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		m, err := r.R.InstalledModules.Get(ctx, code)
		if err != nil {
			return err
		}
		keys, err := r.Data.Owned(ctx, ModuleOwner(code))
		if err != nil {
			return err
		}
		if err := r.R.InstalledModules.Delete(ctx, code); err != nil {
			return err
		}
		details := map[string]any{"version": m.Version, "data": len(keys)}
		if len(keys) > 0 {
			now := r.Now()
			rec := ModuleRemoval{Code: code, Version: m.Version, Name: m.Manifest.Name, RemovedBy: a.UserID, RemovedAt: now,
				DeleteAt: now.Add(ModuleDataGrace)}
			if err := r.R.InstalledModules.RemovalSave(ctx, rec); err != nil {
				return err
			}
			details["deleteAt"] = rec.DeleteAt
			out = &rec
		} else if err := pruneModulePerms(ctx, r.R, r.Now, code, nil, a, StripModuleRemoved); err != nil {
			// Nothing of the module waits: its permissions leave the roles now. With data they stay (D1).
			return err
		}
		// Its actions leave everyone's services (D7).
		if err := r.menusFollowActions(ctx, actionGuards(m.Manifest), nil); err != nil {
			return err
		}
		if err := r.audit(ctx, a, ActModuleRemoved, code, details); err != nil {
			return err
		}
		storage.AfterCommit(ctx, func() { r.drop(code); r.refresh() })
		return nil
	})
	return out, err
}

// Removals returns the removed modules whose data waits.
func (r *ModuleRuntime) Removals(ctx context.Context) ([]ModuleRemoval, error) {
	return r.R.InstalledModules.RemovalList(ctx)
}

// KeepData makes a removed module's data an admin's own: it is shown again
// as its visibility says, and admins may change or delete it. The module's
// code then cannot be installed again until those items are gone. Roles
// lose the module's permissions.
func (r *ModuleRuntime) KeepData(ctx context.Context, code string, a Actor) ([]string, error) {
	var keys []string
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := r.R.InstalledModules.RemovalGet(ctx, code); err != nil {
			return err
		}
		var err error
		if keys, err = r.Data.ReleaseOwned(ctx, ModuleOwner(code), a); err != nil {
			return err
		}
		if err := r.R.InstalledModules.RemovalDelete(ctx, code); err != nil {
			return err
		}
		if err := pruneModulePerms(ctx, r.R, r.Now, code, nil, a, StripModuleRemoved); err != nil {
			return err
		}
		storage.AfterCommit(ctx, r.refresh)
		return r.audit(ctx, a, ActModuleDataKept, code, map[string]any{"keys": keys})
	})
	return keys, err
}

// DeleteData deletes a removed module's data now; roles lose the module's
// permissions.
func (r *ModuleRuntime) DeleteData(ctx context.Context, code string, a Actor) ([]string, error) {
	var keys []string
	err := r.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if _, err := r.R.InstalledModules.RemovalGet(ctx, code); err != nil {
			return err
		}
		var err error
		if keys, err = r.Data.DeleteOwned(ctx, ModuleOwner(code), a); err != nil {
			return err
		}
		if err := r.R.InstalledModules.RemovalDelete(ctx, code); err != nil {
			return err
		}
		if err := pruneModulePerms(ctx, r.R, r.Now, code, nil, a, StripModuleRemoved); err != nil {
			return err
		}
		storage.AfterCommit(ctx, r.refresh)
		return r.audit(ctx, a, ActModuleDataDeleted, code, map[string]any{"keys": keys})
	})
	return keys, err
}

// pruneRemoved deletes the data of removed modules whose time has come.
func (r *ModuleRuntime) pruneRemoved(ctx context.Context) error {
	list, err := r.R.InstalledModules.RemovalList(ctx)
	if err != nil {
		return err
	}
	now := r.Now()
	for _, m := range list {
		if m.DeleteAt.After(now) {
			continue
		}
		if _, err := r.DeleteData(ctx, m.Code, Actor{}); err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
	}
	return nil
}

// refresh is Refresh outside a request, logging a failure.
func (r *ModuleRuntime) refresh() {
	if err := r.Refresh(context.Background()); err != nil {
		r.Log.Warn("listing installed modules failed", "err", err)
	}
}
