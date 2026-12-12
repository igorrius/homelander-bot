package httpapi

import "strings"

// Operators run the day-to-day work; the system stays with admins. A route is
// an operator's only when listed here, so every new admin route is admin-only
// until it is added on purpose.

// operatorAreas are the admin API areas operators work in, every method.
var operatorAreas = []string{
	"/users", "/residencies", "/chats", "/topics", "/feed/posts", "/penalties", "/polls", "/questionnaires",
	"/projects", "/property/owners", "/property/ownerships", "/property/poas", "/property/documents",
	"/property/queue", "/property/states", "/vehicles", "/vehicle-calls", "/simple-pages", "/reports",
	"/invite", "/outbox",
}

// operatorReads are areas operators may read but not change: the overview and
// what the day-to-day pages show and pick from (houses, statuses, premises,
// labels, settings of their own sections, which modules are on).
var operatorReads = []string{
	"/summary", "/community", "/houses", "/statuses", "/entrances", "/premises", "/stock", "/labels", "/assets",
	"/feed/settings", "/modules", "/applications/settings", "/fields",
}

// adminOnly are routes inside operator areas that stay with admins: MCP access,
// erasing a person's data, deleting a project, section settings and bulk exports of personal data.
var adminOnly = []string{
	"/users/{id}/mcp-grants",
	"/users/{id}/erase", // erasing a person's data (#394), and turning their request down
	"PUT /api/v1/admin/penalties/settings",
	"PUT /api/v1/admin/projects/settings",
	"PUT /api/v1/admin/vehicles/settings",
	"PUT /api/v1/admin/simple-pages/settings",
	"POST /api/v1/admin/projects/{id}/delete",
	"/vehicles/export.csv",
	"/premises/export.csv",
}

// operatorWrites are single changes operators make outside their areas.
var operatorWrites = []string{
	"POST /api/v1/admin/premises/{id}/documents", // a resident's ownership document
	"POST /api/v1/admin/applications/approve",    // approving several applications at once
}

const adminPrefix = "/api/v1/admin"

// OperatorRoute reports whether an admin route pattern ("METHOD /path") is open
// to operators too.
func OperatorRoute(pattern string) bool {
	method, path, _ := strings.Cut(pattern, " ")
	rest, ok := strings.CutPrefix(path, adminPrefix)
	if !ok {
		return false
	}
	for _, a := range adminOnly {
		if a == pattern || (strings.HasPrefix(a, "/") && strings.HasPrefix(rest, a)) {
			return false
		}
	}
	if contains(operatorWrites, pattern) {
		return true
	}
	if inArea(operatorAreas, rest) {
		return true
	}
	return method == "GET" && inArea(operatorReads, rest)
}

func inArea(areas []string, rest string) bool {
	for _, a := range areas {
		if rest == a || strings.HasPrefix(rest, a+"/") {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
