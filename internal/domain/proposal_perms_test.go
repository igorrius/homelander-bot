package domain_test

import (
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// allProposalKinds is every kind a service plugs in, as main wires them.
func allProposalKinds() map[string]domain.ProposalKind {
	return domain.MergeKinds(domain.DataProposalKinds(nil, nil), domain.StockProposalKinds(nil, nil),
		domain.ModuleProposalKinds(nil, nil), domain.ChatProposalKinds(nil, nil, nil),
		domain.InstalledModuleProposalKinds(nil, nil), domain.LanguageProposalKinds(nil, nil),
		domain.QuestionnaireProposalKinds(nil, nil), domain.RoleProposalKinds(nil, nil),
		domain.PersonProposalKinds(nil, nil), domain.GuestPassProposalKinds(nil, nil),
		domain.QRPointProposalKinds(nil, nil), domain.DocumentProposalKinds(nil, nil))
}

// TestEveryProposalKindHasPermission: each kind of proposal names the catalog key that decides it (R11).
func TestEveryProposalKindHasPermission(t *testing.T) {
	want := map[string]domain.Permission{
		"stock.apply": domain.PermStockManage, "stock.premise_delete": domain.PermStockManage,
		"stock.entrance_delete": domain.PermStockManage,
		"data.visibility":       domain.PermDataManage, "data.delete": domain.PermDataManage,
		"language.delete":       domain.PermSiteManage,
		"questionnaire.publish": domain.PermQuestionnairesManage, "questionnaire.close": domain.PermQuestionnairesManage,
		"questionnaire.cancel": domain.PermQuestionnairesManage,
		"chat.leave":           domain.PermChatsManage, "label.delete": domain.PermLabelsManage,
		"module.disable": domain.PermModulesManage, "module.install": domain.PermModulesManage,
		"module.remove": domain.PermModulesManage,
		"role.save":     domain.PermRolesManage, "role.delete": domain.PermRolesManage,
		"role.assign":          domain.PermRolesAssign,
		"person.merge":         domain.PermPeopleErase,
		"guest_pass_type.save": domain.PermRolesManage, "guest_pass_type.delete": domain.PermRolesManage,
		"qr_point.remove":  domain.PermStockManage,
		"document.publish": domain.PermDocumentsManage, "document.delete": domain.PermDocumentsManage,
	}
	kinds := allProposalKinds()
	if len(kinds) != len(want) {
		t.Errorf("%d kinds plugged in, %d expected: update the table", len(kinds), len(want))
	}
	for k := range kinds {
		p, ok := domain.ProposalPermission(k)
		if !ok {
			t.Errorf("kind %q has no permission", k)
			continue
		}
		if p == domain.PermStaff || p == domain.PermAll || !domain.KnownPermission(p) {
			t.Errorf("kind %q needs %q, not a catalog key", k, p)
		}
		if p != want[k] {
			t.Errorf("kind %q needs %q, want %q", k, p, want[k])
		}
	}
	if _, ok := domain.ProposalPermission("nope.kind"); ok {
		t.Error("an unknown kind has a permission")
	}
}

func TestMayDecideProposal(t *testing.T) {
	holder := func(perms ...domain.Permission) domain.User {
		return domain.User{Status: domain.StatusActive, Roles: []domain.RoleRef{{Key: "r"}}, Perms: domain.EffectivePerms(perms)}
	}
	administrator := domain.User{Status: domain.StatusActive, Roles: []domain.RoleRef{{Key: domain.RoleKeyAdmin}},
		Perms: domain.PermSet{domain.PermAll: true}}
	mods, stock := holder(domain.PermModulesManage), holder(domain.PermStockManage)
	for _, c := range []struct {
		u    domain.User
		kind string
		want bool
	}{
		{mods, domain.ProposalModuleDisable, true}, {mods, domain.ProposalStockApply, false},
		{mods, domain.ProposalDataDelete, false}, {mods, domain.ProposalQuestionnairePublish, false},
		{stock, domain.ProposalStockEntranceDelete, true}, {stock, domain.ProposalModuleRemove, false},
		{administrator, domain.ProposalLanguageDelete, true}, {administrator, "nope.kind", true},
		{stock, "nope.kind", false},
	} {
		if got := domain.MayDecideProposal(c.u, c.kind); got != c.want {
			t.Errorf("%v on %s = %v, want %v", c.u.Perms, c.kind, got, c.want)
		}
	}
	disabled := stock
	disabled.Status = domain.StatusDisabled
	if domain.MayDecideProposal(disabled, domain.ProposalStockApply) {
		t.Error("a disabled holder decides")
	}
}
