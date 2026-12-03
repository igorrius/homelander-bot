package sqlite_test

import (
	"errors"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
)

func TestProjectDialogs(t *testing.T) {
	c := newCatalog(t)
	r := sqlite.Projects{DB: c.premises.DB}
	u := mkUser(t, c.users, "+380500000102", "Money", "One")
	p := domain.Project{Title: "Cameras", Status: domain.ProjectIdea, Scope: domain.ScopeCommunity, CreatedAt: t0, UpdatedAt: t0}
	if err := r.Create(ctx, &p); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Dialog(ctx, "telegram", "42"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("none = %v", err)
	}
	d := domain.ProjectDialog{Messenger: "telegram", ExternalID: "42", UserID: u.ID, ProjectID: p.ID, Kind: domain.DialogRecord, Step: "amount",
		Data: `{"premise":3}`, ChatID: "42", MessageID: "7", MessageText: "🏗 <b>Cameras</b>", Seq: 1764765432123, Until: t0.Add(15 * time.Minute)}
	if err := r.SaveDialog(ctx, d); err != nil {
		t.Fatal(err)
	}
	if got, err := r.Dialog(ctx, "telegram", "42"); err != nil || got != d {
		t.Fatalf("Dialog = %+v, %v", got, err)
	}
	// One per person: a new one replaces it.
	d.Kind, d.Step, d.Seq = domain.DialogExpense, "files", d.Seq+1
	if err := r.SaveDialog(ctx, d); err != nil {
		t.Fatal(err)
	}
	if got, _ := r.Dialog(ctx, "telegram", "42"); got.Kind != domain.DialogExpense || got.Seq != d.Seq {
		t.Fatalf("replaced = %+v", got)
	}
	// It goes with its project.
	if err := r.Delete(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Dialog(ctx, "telegram", "42"); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("after the project's delete = %v", err)
	}
	if err := r.DropDialog(ctx, "telegram", "42"); err != nil {
		t.Fatal(err)
	}
}
