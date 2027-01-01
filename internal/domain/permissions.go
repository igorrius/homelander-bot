package domain

// The permission catalog (roles and access, spec §4). The core owns it: a role is a set of these keys, and every
// admin route names exactly one. A released key is never renamed.

// Permission is one key of the catalog, such as "people.view".
type Permission string

// The catalog keys, grouped as the role editor shows them: people, communication, community work and system.
const (
	PermPeopleView         Permission = "people.view"
	PermPeopleContacts     Permission = "people.contacts"
	PermPeopleManage       Permission = "people.manage"
	PermPeopleNotes        Permission = "people.notes"
	PermApplicationsReview Permission = "applications.review"
	PermPropertyManage     Permission = "property.manage"
	PermPeopleErase        Permission = "people.erase"
	PermRolesAssign        Permission = "roles.assign"

	PermFeedPublish          Permission = "feed.publish"
	PermPollsManage          Permission = "polls.manage"
	PermPollsResultsView     Permission = "polls.results.view"
	PermQuestionnairesManage Permission = "questionnaires.manage"
	PermChatsManage          Permission = "chats.manage"
	PermPagesManage          Permission = "pages.manage"
	PermInviteSend           Permission = "invite.send"

	PermPenaltiesManage Permission = "penalties.manage"
	PermProjectsManage  Permission = "projects.manage"
	PermVehiclesManage  Permission = "vehicles.manage"
	PermPetsManage      Permission = "pets.manage"
	PermReportsView     Permission = "reports.view"
	PermSignsManage     Permission = "signs.manage" // designs of the printed signs
	PermDocumentsManage Permission = "documents.manage"

	PermRequestsFileFor  Permission = "requests.file_for"
	PermRequestsDispatch Permission = "requests.dispatch"
	PermRequestsWork     Permission = "requests.work"
	PermRequestsApprove  Permission = "requests.approve"
	PermRequestsManage   Permission = "requests.manage"

	PermSignaturesManage Permission = "signatures.manage"
	PermMeetingsManage   Permission = "meetings.manage"
	PermMeetingsVotes    Permission = "meetings.votes" // enter votes and see how each person voted

	PermRolesManage         Permission = "roles.manage"
	PermStockManage         Permission = "stock.manage"
	PermLabelsManage        Permission = "labels.manage"
	PermSiteManage          Permission = "site.manage"
	PermModulesManage       Permission = "modules.manage"
	PermDataManage          Permission = "data.manage"
	PermNotificationsManage Permission = "notifications.manage"
	PermPrivacyManage       Permission = "privacy.manage"
	PermBackupsManage       Permission = "backups.manage"
	PermAuditView           Permission = "audit.view"
	PermIntegrationsManage  Permission = "integrations.manage"
)

// PermStaff is the pseudo-permission "holds any role". It guards the dictionaries every staff role reads and is
// never shown in the role editor.
const PermStaff Permission = "staff"

// PermAll is the sentinel the Administrator role holds: it grants every permission, now and later, and is never
// expanded.
const PermAll Permission = "*"

// PermissionDef describes one catalog key: its editor group (people, communication, work or system), whether it is
// risky (shown apart with a warning, and adding it to a role alerts the administrators), and the permissions it
// implies.
type PermissionDef struct {
	Key     Permission
	Group   string
	Risk    bool
	Implies []Permission
}

// PermissionCatalog lists every permission in the order of spec §4.
var PermissionCatalog = []PermissionDef{
	{Key: PermPeopleView, Group: "people"},
	{Key: PermPeopleContacts, Group: "people", Risk: true},
	{Key: PermPeopleManage, Group: "people", Implies: []Permission{PermPeopleView}},
	{Key: PermPeopleNotes, Group: "people", Risk: true, Implies: []Permission{PermPeopleView}},
	{Key: PermApplicationsReview, Group: "people", Implies: []Permission{PermPeopleView}},
	{Key: PermPropertyManage, Group: "people", Implies: []Permission{PermPeopleView}},
	{Key: PermPropertySensitive, Group: "people", Risk: true, Implies: []Permission{PermPropertyManage}},
	{Key: PermPeopleErase, Group: "people", Risk: true},
	{Key: PermRolesAssign, Group: "people", Risk: true, Implies: []Permission{PermPeopleView}},

	{Key: PermFeedPublish, Group: "communication"},
	{Key: PermPollsManage, Group: "communication", Implies: []Permission{PermPollsResultsView}},
	{Key: PermPollsResultsView, Group: "communication"},
	{Key: PermQuestionnairesManage, Group: "communication"},
	{Key: PermChatsManage, Group: "communication"},
	{Key: PermPagesManage, Group: "communication"},
	{Key: PermInviteSend, Group: "communication"},

	{Key: PermPenaltiesManage, Group: "work"},
	{Key: PermProjectsManage, Group: "work", Implies: []Permission{PermPeopleView}},
	{Key: PermVehiclesManage, Group: "work"},
	{Key: PermPetsManage, Group: "work"},
	{Key: PermReportsView, Group: "work"},
	{Key: PermSignsManage, Group: "work"},
	{Key: PermDocumentsManage, Group: "work"},
	{Key: PermRequestsFileFor, Group: "work"},
	{Key: PermRequestsDispatch, Group: "work", Implies: []Permission{PermRequestsWork, PermRequestsFileFor}},
	{Key: PermRequestsWork, Group: "work"},
	{Key: PermRequestsApprove, Group: "work", Implies: []Permission{PermRequestsWork}},
	{Key: PermRequestsManage, Group: "work", Risk: true},
	{Key: PermSignaturesManage, Group: "work", Risk: true, Implies: []Permission{PermPeopleView}},
	{Key: PermMeetingsManage, Group: "work", Risk: true, Implies: []Permission{PermPeopleView}},
	{Key: PermMeetingsVotes, Group: "work", Risk: true, Implies: []Permission{PermMeetingsManage}},

	{Key: PermRolesManage, Group: "system", Risk: true},
	{Key: PermStockManage, Group: "system"},
	{Key: PermLabelsManage, Group: "system"},
	{Key: PermSiteManage, Group: "system"},
	{Key: PermModulesManage, Group: "system", Risk: true},
	{Key: PermDataManage, Group: "system"},
	{Key: PermNotificationsManage, Group: "system"},
	{Key: PermPrivacyManage, Group: "system", Risk: true, Implies: []Permission{PermPeopleContacts}},
	{Key: PermBackupsManage, Group: "system"},
	{Key: PermAuditView, Group: "system"},
	{Key: PermIntegrationsManage, Group: "system", Risk: true},
}

// PermSet is a set of permissions, usually an effective one (granted plus implied).
type PermSet map[Permission]bool

// implied indexes PermissionCatalog's Implies by key; built once.
var implied = func() map[Permission][]Permission {
	m := make(map[Permission][]Permission, len(PermissionCatalog))
	for _, d := range PermissionCatalog {
		m[d.Key] = d.Implies
	}
	return m
}()

// EffectivePerms returns the granted permissions closed under Implies. PermAll stays a single sentinel.
func EffectivePerms(granted []Permission) PermSet {
	set := PermSet{}
	queue := append([]Permission(nil), granted...)
	for len(queue) > 0 {
		p := queue[0]
		queue = queue[1:]
		if set[p] {
			continue
		}
		set[p] = true
		queue = append(queue, implied[p]...)
	}
	return set
}

// PermissionsGranting returns the permissions whose grant gives p: p itself, PermAll and every catalog key that
// implies p. A person's effective set Has(p) exactly when they are granted one of them.
func PermissionsGranting(p Permission) []Permission {
	out := []Permission{PermAll, p}
	for _, d := range PermissionCatalog {
		if d.Key != p && EffectivePerms([]Permission{d.Key})[p] {
			out = append(out, d.Key)
		}
	}
	return out
}

// Has reports whether the set holds p, directly or through the PermAll sentinel.
func (s PermSet) Has(p Permission) bool {
	return s[PermAll] || s[p]
}

// Covers reports whether the set holds every permission of other.
func (s PermSet) Covers(other PermSet) bool {
	for p := range other {
		if !s.Has(p) {
			return false
		}
	}
	return true
}

// KnownPermission reports whether p is a catalog key, PermStaff or PermAll.
func KnownPermission(p Permission) bool {
	if p == PermStaff || p == PermAll {
		return true
	}
	for _, d := range PermissionCatalog {
		if d.Key == p {
			return true
		}
	}
	return false
}
