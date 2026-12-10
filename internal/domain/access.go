package domain

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
)

// Access to module functions (#235): an admin says "these residents may use this" with labels on people, the same
// labels that bring them messages. A module declares a settings field of type access; its value is the labels an
// admin chose, and the people carrying any of them may use what the field guards. Chats and topics carrying a label
// grant nothing (nobody knows who reads a chat), and only active people ever get access. A residency status's own
// label ("Owners") grants access to everyone with that status.

// SettingAccess is a settings field naming who may use something: a list of label ids, people only.
const SettingAccess = "access"

// AccessGrant is one access field of an installed module and the labels an admin chose for it.
type AccessGrant struct {
	Module     string            `json:"module"`
	ModuleName map[string]string `json:"moduleName"`
	Field      string            `json:"field"`
	FieldLabel map[string]string `json:"fieldLabel"`
	Labels     []int64           `json:"labels"`
}

// AccessGrants lists the access fields of the installed modules, in module and field order. A field with no labels
// chosen is listed with none: it grants nobody.
func AccessGrants(ctx context.Context, r Repos) ([]AccessGrant, error) {
	mods, err := r.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []AccessGrant
	for _, m := range mods {
		for _, f := range m.Manifest.Settings.Fields {
			if f.Type != SettingAccess {
				continue
			}
			out = append(out, AccessGrant{Module: m.Code, ModuleName: m.Manifest.Name, Field: f.Key, FieldLabel: f.Label,
				Labels: m.AccessLabels(f.Key)})
		}
	}
	return out, nil
}

// AccessLabels are the labels saved in the module's access field key ([] when none or no such field).
func (m InstalledModule) AccessLabels(key string) []int64 {
	out := []int64{}
	if !slices.ContainsFunc(m.Manifest.Settings.Fields, func(f ModuleSettingField) bool { return f.Key == key && f.Type == SettingAccess }) {
		return out
	}
	norm, err := m.Manifest.Settings.Normalize(m.Settings)
	if err != nil {
		return out
	}
	var s map[string]json.RawMessage
	_ = json.Unmarshal(norm, &s)
	_ = json.Unmarshal(s[key], &out)
	if out == nil {
		out = []int64{}
	}
	return out
}

// grantsOf are the grants that name label.
func grantsOf(all []AccessGrant, label int64) []AccessGrant {
	out := []AccessGrant{}
	for _, g := range all {
		if slices.Contains(g.Labels, label) {
			out = append(out, g)
		}
	}
	return out
}

// HasAccess says whether a user may use what labels guard: an active person carrying one of them. No labels: nobody.
func HasAccess(ctx context.Context, r Repos, userID int64, labels []int64) (bool, error) {
	if len(labels) == 0 {
		return false, nil
	}
	have, err := accessLabelsOf(ctx, r, userID)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(have, func(id int64) bool { return slices.Contains(labels, id) }), nil
}

// accessLabelsOf are the labels on a person that may grant access: none unless they are active.
func accessLabelsOf(ctx context.Context, r Repos, userID int64) ([]int64, error) {
	if userID <= 0 {
		return nil, nil
	}
	u, err := r.Users.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if u.Status != StatusActive {
		return nil, nil
	}
	return r.Labels.LabelsOf(ctx, LabelTarget{Type: TargetUser, ID: userID})
}

// UserGrants are the grants a user holds now: those naming a label they carry, while they are active.
func UserGrants(ctx context.Context, r Repos, userID int64) ([]AccessGrant, error) {
	out := []AccessGrant{}
	have, err := accessLabelsOf(ctx, r, userID)
	if err != nil || len(have) == 0 {
		return out, err
	}
	all, err := AccessGrants(ctx, r)
	if err != nil {
		return nil, err
	}
	for _, g := range all {
		if slices.ContainsFunc(have, func(id int64) bool { return slices.Contains(g.Labels, id) }) {
			out = append(out, g)
		}
	}
	return out, nil
}

// grantNames are "module.field" of grants, for the audit log.
func grantNames(gs []AccessGrant) []string {
	out := make([]string, 0, len(gs))
	for _, g := range gs {
		out = append(out, g.Module+"."+g.Field)
	}
	return out
}
