package httpapi_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// TestPersonNotes: only people.notes reads and writes the note, and only it finds people by the note.
func TestPersonNotes(t *testing.T) {
	e := newAPIEnv(t)
	u := e.mkUser("+380500000501", func(u *domain.User) { u.FirstName, u.LastName = "Петро", "Коваль" })
	_, viewer := e.holder("+380500000502", e.withRole("viewer", domain.PermPeopleView))
	writer, notes := e.holder("+380500000503", e.withRole("notes", domain.PermPeopleNotes))
	path := "/api/v1/admin/users/" + itoa(u.ID) + "/note"

	if r := e.do("GET", path, nil, viewer, ""); r.Code != http.StatusForbidden {
		t.Errorf("viewer GET = %d", r.Code)
	}
	if r := e.do("PUT", path, map[string]any{"body": "x"}, viewer, ""); r.Code != http.StatusForbidden {
		t.Errorf("viewer PUT = %d", r.Code)
	}
	r := e.do("GET", path, nil, notes, "")
	if r.Code != http.StatusOK || r.json()["body"] != "" || r.json()["updatedBy"] != nil || r.json()["updatedAt"] != nil {
		t.Fatalf("empty = %d %s", r.Code, r.Body)
	}
	r = e.do("PUT", path, map[string]any{"body": "Вміє зварювати"}, notes, "")
	if r.Code != http.StatusOK || r.json()["body"] != "Вміє зварювати" || r.json()["updatedAt"] == nil {
		t.Fatalf("put = %d %s", r.Code, r.Body)
	}
	if by, _ := r.json()["updatedBy"].(map[string]any); by == nil || int64(by["id"].(float64)) != writer.ID {
		t.Errorf("updatedBy = %v", r.json()["updatedBy"])
	}
	// The card carries no note.
	if c := e.do("GET", "/api/v1/admin/users/"+itoa(u.ID), nil, notes, ""); c.Code != http.StatusOK || strings.Contains(c.Body.String(), "зварювати") {
		t.Errorf("card = %d %s", c.Code, c.Body)
	}

	search := func(tok string) string {
		r := e.do("GET", "/api/v1/admin/users?q=%D0%B7%D0%B2%D0%B0%D1%80%D1%8E%D0%B2%D0%B0%D1%82%D0%B8", nil, tok, "")
		if r.Code != http.StatusOK {
			t.Fatalf("search = %d %s", r.Code, r.Body)
		}
		return r.Body.String()
	}
	if strings.Contains(search(viewer), "Петро") {
		t.Error("a viewer without people.notes finds people by the note")
	}
	if got := search(notes); !strings.Contains(got, "Петро") || strings.Contains(got, "зварювати") {
		t.Errorf("notes search = %s", got)
	}
}
