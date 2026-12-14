package httpapi_test

import (
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// The cabinet menu shows modules to a resident and to a role holder without residency (owner Q6: they see the
// resident cabinet read-only); an active person with neither gets an empty list.
func TestMyModulesFiltered(t *testing.T) {
	e, _ := adminEnv(t)
	role := e.withRole("viewer", domain.PermStaff)
	resident := e.login(e.mkResident("+380500000001", e.apt(e.house, 1)))
	staff := e.login(e.mkUser("+380500000002", func(u *domain.User) {
		u.Roles = []domain.RoleRef{{ID: role.ID, Key: role.Key, Name: role.Name}}
	}))
	neither := e.login(e.mkUser("+380500000003"))

	for name, tok := range map[string]string{"resident": resident, "role holder without residency": staff} {
		r := e.do("GET", "/api/v1/modules", nil, tok, "")
		if r.Code != 200 || !strings.Contains(r.Body.String(), `"code":"feed"`) {
			t.Fatalf("%s = %d %s", name, r.Code, r.Body)
		}
	}
	if r := e.do("GET", "/api/v1/modules", nil, neither, ""); r.Code != 200 || r.Body.String() != "[]\n" {
		t.Fatalf("neither = %d %s", r.Code, r.Body)
	}
}
