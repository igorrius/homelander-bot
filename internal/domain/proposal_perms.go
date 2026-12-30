package domain

import "sort"

// proposalPerms is the permission each kind of proposal needs: to see it in the panel, apply it or reject it
// (roles ruling R11). A proposal is decided by whoever may make the change it asks for, so a role that manages
// modules does not delete housing stock. Every kind a service plugs in must be listed here; a kind that is not is
// left to the Administrator alone.
var proposalPerms = map[string]Permission{
	ProposalStockApply:          PermStockManage,
	ProposalStockPremiseDelete:  PermStockManage,
	ProposalStockEntranceDelete: PermStockManage,

	ProposalDataVisibility: PermDataManage,
	ProposalDataDelete:     PermDataManage,

	ProposalLanguageDelete: PermSiteManage,

	ProposalQuestionnairePublish: PermQuestionnairesManage,
	ProposalQuestionnaireClose:   PermQuestionnairesManage,
	ProposalQuestionnaireCancel:  PermQuestionnairesManage,

	ProposalChatLeave:   PermChatsManage,
	ProposalLabelDelete: PermLabelsManage,

	ProposalModuleDisable: PermModulesManage,
	ProposalModuleInstall: PermModulesManage,
	ProposalModuleRemove:  PermModulesManage,

	ProposalRoleSave:   PermRolesManage,
	ProposalRoleDelete: PermRolesManage,
	ProposalRoleAssign: PermRolesAssign,

	ProposalGuestPassTypeSave:   PermRolesManage,
	ProposalGuestPassTypeDelete: PermRolesManage,

	ProposalRequestsProcessPublish: PermRequestsManage,

	ProposalPersonMerge: PermPeopleErase,

	ProposalQRPointRemove: PermStockManage,

	ProposalDocumentPublish: PermDocumentsManage,
	ProposalDocumentDelete:  PermDocumentsManage,
}

// ProposalPermission returns the permission a proposal of kind needs; ok is false for a kind the catalog does not
// know.
func ProposalPermission(kind string) (p Permission, ok bool) {
	p, ok = proposalPerms[kind]
	return p, ok
}

// MayDecideProposal reports whether u may see, apply and reject a proposal of kind: u.Can(the kind's permission).
// A kind without a permission needs PermAll, so only the Administrator decides it.
func MayDecideProposal(u User, kind string) bool {
	p, ok := proposalPerms[kind]
	if !ok {
		p = PermAll
	}
	return u.Can(p)
}

// proposalKindsFor returns the kinds u may decide, sorted, or nil for the Administrator (every kind, also ones the
// catalog does not know).
func proposalKindsFor(u User) []string {
	if u.IsAdministrator() {
		return nil
	}
	out := []string{}
	for k := range proposalPerms {
		if MayDecideProposal(u, k) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}
