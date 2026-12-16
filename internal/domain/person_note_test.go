package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/igorrius/homelander-bot/internal/domain"
)

func TestPersonNote(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	adm := e.mkUser("+380500000401", admin)
	u := e.mkUser("+380500000402")
	a := actor(adm)

	// No note yet: the zero note.
	if n, err := e.users.Note(ctx, u.ID); err != nil || n.Body != "" || n.UpdatedBy != nil || !n.UpdatedAt.IsZero() {
		t.Fatalf("empty note = %+v, %v", n, err)
	}
	if _, err := e.users.Note(ctx, 9999); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("unknown person: %v", err)
	}

	n, err := e.users.SetNote(ctx, u.ID, "  Вміє зварювати\r\nНе дзвонити після 21:00  ", a)
	if err != nil {
		t.Fatal(err)
	}
	if n.Body != "Вміє зварювати\nНе дзвонити після 21:00" || n.UpdatedBy == nil || *n.UpdatedBy != adm.ID || n.UpdatedAt.IsZero() {
		t.Errorf("set = %+v", n)
	}
	if got, _ := e.users.Note(ctx, u.ID); got.Body != n.Body {
		t.Errorf("read back = %+v", got)
	}
	// The audit says that it changed, never what it says; the same text again is no change.
	if _, err := e.users.SetNote(ctx, u.ID, n.Body, a); err != nil {
		t.Fatal(err)
	}
	if e.auditCount(domain.ActUserNoteChanged) != 1 {
		t.Errorf("audited %d times", e.auditCount(domain.ActUserNoteChanged))
	}
	var details string
	_ = e.db.QueryRow(`SELECT coalesce(details, '') FROM audit_log WHERE action = ?`, domain.ActUserNoteChanged).Scan(&details)
	if strings.Contains(details, "зварювати") {
		t.Errorf("audit carries the text: %s", details)
	}

	// Search finds the person by the note only for a viewer with people.notes, case-insensitively.
	find := func(notes bool) int {
		us, _, err := e.r.Users.List(ctx, domain.UserFilter{Query: "ЗВАРЮВАТИ", Notes: notes})
		if err != nil {
			t.Fatal(err)
		}
		return len(us)
	}
	if find(false) != 0 || find(true) != 1 {
		t.Errorf("search: without notes %d, with notes %d", find(false), find(true))
	}

	// Too long is refused.
	var v *domain.ValidationError
	if _, err := e.users.SetNote(ctx, u.ID, strings.Repeat("я", domain.MaxPersonNoteLen+1), a); !errors.As(err, &v) || v.Fields["body"] != "too_long" {
		t.Errorf("too long: %v", err)
	}

	// Clearing deletes it.
	if n, err := e.users.SetNote(ctx, u.ID, "  ", a); err != nil || n.Body != "" {
		t.Fatalf("clear = %+v, %v", n, err)
	}
	if _, err := e.r.PersonNotes.Get(ctx, u.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after clear: %v", err)
	}
	if find(true) != 0 {
		t.Error("a cleared note still found")
	}

	// Erasing the person deletes the note, and an erased person gets none.
	if _, err := e.users.SetNote(ctx, u.ID, "note", a); err != nil {
		t.Fatal(err)
	}
	if err := e.users.Erase(ctx, u.ID, a); err != nil {
		t.Fatal(err)
	}
	if _, err := e.r.PersonNotes.Get(ctx, u.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("after erase: %v", err)
	}
	if _, err := e.users.SetNote(ctx, u.ID, "note", a); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("note on an erased person: %v", err)
	}
}
