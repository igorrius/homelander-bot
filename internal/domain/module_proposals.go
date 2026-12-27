package domain

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// ProposalModuleDisable is an agent asking to turn a module off.
const ProposalModuleDisable = "module.disable"

// ModuleDisablePayload asks to turn a module off.
type ModuleDisablePayload struct {
	Code string `json:"code"`
}

// ModuleProposalPreview is what turning a module off would do.
type ModuleProposalPreview struct {
	Code    string `json:"code"`
	Enabled bool   `json:"enabled"`
}

// ModuleProposalKinds are the proposals of the modules.
func ModuleProposalKinds(m *ModuleService, tr *i18n.Bundle) map[string]ProposalKind {
	return map[string]ProposalKind{
		ProposalModuleDisable: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in ModuleDisablePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				v, err := m.Get(ctx, in.Code)
				if err != nil {
					return nil, "", err
				}
				if !v.Enabled {
					return nil, "", ErrConflict
				}
				summary := ProposalModuleDisable
				if tr != nil {
					summary = tr.T(lang, "proposal.summary.module_disable", map[string]any{"module": tr.T(lang, "proposal.module."+in.Code, nil, nil)}, nil)
				}
				return ModuleProposalPreview{Code: in.Code, Enabled: true}, summary, nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in ModuleDisablePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				v, err := m.SetEnabled(ctx, in.Code, false, a)
				return map[string]any{"code": in.Code, "enabled": v.Enabled}, err
			},
		},
	}
}

// ProposalModuleInstall is an agent asking to install a module it built, or a
// new version of one: the draft as it was tested.
const ProposalModuleInstall = "module.install"

// ModuleInstallPayload asks to install the draft of a module as it is now.
type ModuleInstallPayload struct {
	Code string `json:"code"`
	Hash string `json:"hash"`
}

// ModuleInstallPreview is what an admin reviews: what the module may do, its
// code and how its last test went.
type ModuleInstallPreview struct {
	Code        string            `json:"code"`
	Version     string            `json:"version"`
	Previous    string            `json:"previous,omitempty"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	Events      []string          `json:"events"`
	Publishes   []string          `json:"publishes"`
	Webhooks    []string          `json:"webhooks"`
	Own         []string          `json:"own"`
	Read        []string          `json:"read"`
	HTTP        []string          `json:"http"`
	Settings    []string          `json:"settings"`
	Messages    []string          `json:"messages"`
	Actions     []string          `json:"actions"`
	Fields      []string          `json:"fields"`
	Requests    []string          `json:"requests"`
	Methods     []string          `json:"methods"`
	Calls       []string          `json:"calls"`
	// CallsInfo warns about its calls and methods.
	CallsInfo ModuleCallsPreview `json:"callsInfo"`
	Source    string             `json:"source"`
	Lines     int                `json:"lines"`
	Test      *ModuleTestSummary `json:"test"`
	Hash      string             `json:"hash"`
	// Added are the permissions an update has that the installed version
	// lacks, and Diff its code change (both only for an update).
	Added *ModulePermissions `json:"added,omitempty"`
	Diff  []ModuleDiffLine   `json:"diff,omitempty"`
	// RolePermissions are the permissions the module declares for roles, each with how many roles hold it now
	// (a module installed again finds the roles that kept its keys, D1).
	RolePermissions []ModulePermissionPreview `json:"rolePermissions"`
}

// ModulePermissionPreview is a permission a module to install declares; Key is short, Roles counts the roles that
// hold its full key now.
type ModulePermissionPreview struct {
	Key         string            `json:"key"`
	Name        map[string]string `json:"name"`
	Description map[string]string `json:"description,omitempty"`
	Risk        bool              `json:"risk"`
	Roles       int               `json:"roles"`
}

func orEmpty(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// InstalledModuleProposalKinds are the proposals of modules a model builds.
func InstalledModuleProposalKinds(r *ModuleRuntime, tr *i18n.Bundle) map[string]ProposalKind {
	return map[string]ProposalKind{
		ProposalModuleInstall: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in ModuleInstallPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				d, prev, err := r.installable(ctx, in.Code, in.Hash)
				if err != nil {
					return nil, "", err
				}
				m := d.Manifest
				perm := permissionsOf(m)
				p := ModuleInstallPreview{Code: d.Code, Version: d.Version, Name: m.Name, Description: m.Description,
					Events: perm.Events, Publishes: perm.Publishes, Webhooks: perm.Webhooks, Own: perm.Own, Read: perm.Read,
					HTTP: perm.HTTP, Settings: perm.Settings, Messages: perm.Messages, Actions: perm.Actions, Fields: perm.Fields,
					Requests: perm.Requests, Methods: perm.Methods, Calls: perm.Calls, Source: d.Source,
					Lines: strings.Count(d.Source, "\n") + 1, Test: d.Test, Hash: d.Hash}
				if p.RolePermissions, err = modulePermissionPreview(ctx, r.R, m); err != nil {
					return nil, "", err
				}
				if p.CallsInfo, err = r.callsPreview(ctx, m); err != nil {
					return nil, "", err
				}
				if prev != nil {
					added := perm.added(permissionsOf(prev.Manifest))
					p.Added, p.Diff = &added, lineDiff(prev.Source, d.Source)
				}
				summary := ProposalModuleInstall + " " + d.Code
				name := moduleName(m.Name, lang, d.Code)
				if prev != nil {
					p.Previous = prev.Version
				}
				if tr != nil {
					data := map[string]any{"module": name, "version": d.Version, "previous": p.Previous}
					if prev != nil {
						summary = tr.T(lang, "proposal.summary.module_update", data, nil)
					} else {
						summary = tr.T(lang, "proposal.summary.module_install", data, nil)
					}
				}
				return p, summary, nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in ModuleInstallPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				d, _, err := r.installable(ctx, in.Code, in.Hash)
				if err != nil {
					return nil, err
				}
				m, err := r.Install(ctx, d.Manifest, d.Source, a)
				if err != nil {
					return nil, err
				}
				if err := r.R.InstalledModules.DraftDelete(ctx, d.Code); err != nil {
					return nil, err
				}
				return map[string]any{"code": m.Code, "version": m.Version, "enabled": m.Enabled}, nil
			},
		},
		ProposalModuleRemove: removeKind(r, tr),
	}
}

// ProposalModuleRemove is an agent asking to remove a module it built.
const ProposalModuleRemove = "module.remove"

// ModuleRemovePayload asks to remove an installed module.
type ModuleRemovePayload struct {
	Code string `json:"code"`
}

// ModuleRemovePreview is what removing a module would do: the data it
// leaves, hidden and deleted after GraceDays unless an admin keeps it.
type ModuleRemovePreview struct {
	Code      string            `json:"code"`
	Version   string            `json:"version"`
	Name      map[string]string `json:"name"`
	Data      []string          `json:"data"`
	GraceDays int               `json:"graceDays"`
}

func removeKind(r *ModuleRuntime, tr *i18n.Bundle) ProposalKind {
	return ProposalKind{
		Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
			var in ModuleRemovePayload
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, "", err
			}
			m, err := r.Get(ctx, in.Code)
			if err != nil {
				return nil, "", err
			}
			keys, err := r.Data.Owned(ctx, ModuleOwner(in.Code))
			if err != nil {
				return nil, "", err
			}
			name := moduleName(m.Manifest.Name, lang, m.Code)
			summary := ProposalModuleRemove + " " + m.Code
			if tr != nil {
				summary = tr.T(lang, "proposal.summary.module_remove", map[string]any{"module": name}, nil)
			}
			return ModuleRemovePreview{Code: m.Code, Version: m.Version, Name: m.Manifest.Name, Data: orEmpty(keys),
				GraceDays: int(ModuleDataGrace / (24 * time.Hour))}, summary, nil
		},
		Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
			var in ModuleRemovePayload
			if err := json.Unmarshal(raw, &in); err != nil {
				return nil, err
			}
			rec, err := r.Remove(ctx, in.Code, a)
			if err != nil {
				return nil, err
			}
			out := map[string]any{"code": in.Code, "removed": true}
			if rec != nil {
				out["dataDeleteAt"] = rec.DeleteAt
			}
			return out, nil
		},
	}
}

// moduleName is a module's name in lang, else in English, else in any
// language it has (in a fixed order), else its code.
func moduleName(names map[string]string, lang, code string) string {
	for _, l := range []string{lang, "en"} {
		if n := strings.TrimSpace(names[l]); n != "" {
			return n
		}
	}
	for _, l := range slices.Sorted(maps.Keys(names)) {
		if n := strings.TrimSpace(names[l]); n != "" {
			return n
		}
	}
	return code
}
