package domain

import (
	"context"
	"encoding/json"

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
