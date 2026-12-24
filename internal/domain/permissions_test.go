package domain

import "testing"

func TestCatalogKeysUniqueAndKnown(t *testing.T) {
	if len(PermissionCatalog) != 38 {
		t.Fatalf("catalog has %d keys, want 38", len(PermissionCatalog))
	}
	seen := map[Permission]bool{}
	for _, d := range PermissionCatalog {
		if seen[d.Key] {
			t.Errorf("duplicate key %q", d.Key)
		}
		seen[d.Key] = true
		if !KnownPermission(d.Key) {
			t.Errorf("%q not known", d.Key)
		}
		switch d.Group {
		case "people", "communication", "work", "system":
		default:
			t.Errorf("%q has bad group %q", d.Key, d.Group)
		}
	}
	if !KnownPermission(PermStaff) || !KnownPermission(PermAll) {
		t.Error("staff and * must be known")
	}
	if KnownPermission("nope") {
		t.Error(`"nope" must be unknown`)
	}
}

func TestRiskFlags(t *testing.T) {
	want := map[Permission]bool{
		PermPeopleContacts: true, PermPeopleErase: true, PermRolesAssign: true,
		PermRolesManage: true, PermPrivacyManage: true, PermIntegrationsManage: true,
		PermModulesManage:     true, // D1: a module runs code with the data it is given
		PermRequestsManage:    true, // a process names who may act on requests (spec 2026-12-15 §8)
		PermSignaturesManage:  true, // confirms whose certificate a person signs with; sees signatures carrying tax numbers
		PermMeetingsVotes:     true, // sees how each person voted and enters votes
		PermMeetingsManage:    true, // starts the formal vote; sees owners, shares and representatives
		PermPeopleNotes:       true, // staff's private judgements about a person
		PermPropertySensitive: true, // owners' taxpayer numbers
	}
	got := map[Permission]bool{}
	for _, d := range PermissionCatalog {
		if d.Risk {
			got[d.Key] = true
		}
	}
	if len(got) != len(want) {
		t.Fatalf("risky = %v, want %v", got, want)
	}
	for k := range want {
		if !got[k] {
			t.Errorf("%q should be risky", k)
		}
	}
}

func TestEffectiveImplies(t *testing.T) {
	if !EffectivePerms([]Permission{PermPollsManage}).Has(PermPollsResultsView) {
		t.Error("polls.manage should imply polls.results.view")
	}
	if !EffectivePerms([]Permission{PermPrivacyManage}).Has(PermPeopleContacts) {
		t.Error("privacy.manage should imply people.contacts")
	}
	for _, p := range []Permission{PermPeopleManage, PermApplicationsReview, PermRolesAssign, PermPropertyManage, PermProjectsManage} {
		if !EffectivePerms([]Permission{p}).Has(PermPeopleView) {
			t.Errorf("%q should imply people.view", p)
		}
	}
	if EffectivePerms([]Permission{PermFeedPublish}).Has(PermPeopleView) {
		t.Error("feed.publish must not imply people.view")
	}
}

func TestAllSentinel(t *testing.T) {
	all := PermSet{PermAll: true}
	if !all.Has(PermPeopleErase) {
		t.Error("* should have people.erase")
	}
	keys := make([]Permission, 0, len(PermissionCatalog))
	for _, d := range PermissionCatalog {
		keys = append(keys, d.Key)
	}
	if !all.Covers(EffectivePerms(keys)) {
		t.Error("* should cover every catalog key")
	}
	if EffectivePerms([]Permission{PermAll})[PermPeopleView] {
		t.Error("* must not be expanded")
	}
}

func TestImpliesAreCatalogKeys(t *testing.T) {
	keys := map[Permission]bool{}
	for _, d := range PermissionCatalog {
		keys[d.Key] = true
	}
	for _, d := range PermissionCatalog {
		for _, p := range d.Implies {
			if !keys[p] {
				t.Errorf("%q implies %q, which is not a catalog key", d.Key, p)
			}
		}
	}
}

func TestPermissionsGranting(t *testing.T) {
	// Whatever grants p is exactly what makes EffectivePerms hold it.
	probe := append([]Permission{PermAll, "module:x.y"}, catalogKeys()...)
	for _, p := range append(catalogKeys(), "module:x.y") {
		granting := map[Permission]bool{}
		for _, q := range PermissionsGranting(p) {
			granting[q] = true
		}
		for _, q := range probe {
			if want := EffectivePerms([]Permission{q}).Has(p); granting[q] != want {
				t.Errorf("PermissionsGranting(%q) has %q = %v, want %v", p, q, granting[q], want)
			}
		}
	}
}

func catalogKeys() []Permission {
	out := make([]Permission, len(PermissionCatalog))
	for i, d := range PermissionCatalog {
		out[i] = d.Key
	}
	return out
}
