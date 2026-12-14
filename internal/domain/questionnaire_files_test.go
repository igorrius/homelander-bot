package domain_test

import (
	"errors"
	"testing"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
)

// photoForm asks for up to three photos of the damage.
func photoForm() domain.QSchema {
	s := damageForm()
	s.Pages[2].Questions = append(s.Pages[2].Questions, domain.QQuestion{ID: "photos", Type: domain.QFiles, Title: "Photos", Max: ptr(3.0)})
	return s
}

func TestQuestionnaireFiles(t *testing.T) {
	t.Parallel()
	q := newQEnv(t)
	store := docstore.New(t.TempDir())
	added := 0
	q.qs.Store, q.qs.FileAdded = store, func() { added++ }
	u := q.resident("+380501000001", q.house, 5, q.owner)
	other := q.resident("+380501000002", q.houseB, 1, q.owner)
	x := q.publish(func(in *domain.QuestionnaireInput) { in.Schema = ptr(photoForm()) })
	flat := q.unit(q.house, 5)

	// Only for a files question of the user's own unit, and only a photo or a PDF.
	if _, err := q.qs.Upload(ctx, x.ID, u.ID, flat, "comment", domain.UploadFile{Name: "a.png", Data: pngBytes}); err == nil {
		t.Fatal("a file for a text question was taken")
	}
	if _, err := q.qs.Upload(ctx, x.ID, other.ID, flat, "photos", domain.UploadFile{Name: "a.png", Data: pngBytes}); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("someone else's flat: %v", err)
	}
	_, err := q.qs.Upload(ctx, x.ID, u.ID, flat, "photos", domain.UploadFile{Name: "a.txt", Data: []byte("just text")})
	qFieldErr(t, err, "file", "type")

	one, err := q.qs.Upload(ctx, x.ID, u.ID, flat, "photos", domain.UploadFile{Name: "window.png", Data: pngBytes})
	q.must(err)
	two, err := q.qs.Upload(ctx, x.ID, u.ID, flat, "photos", domain.UploadFile{Name: "door.png", Data: append(append([]byte{}, pngBytes...), 1)})
	q.must(err)
	if added != 2 || one.StoredName == "" || one.StoredName[0] != 'q' {
		t.Fatalf("added %d, name %q", added, one.StoredName)
	}

	// An answer may refer only to the unit's own files.
	base := map[string]domain.QAnswer{"phone": {Text: "+380501234567"}, "windows": {Choices: []string{"no"}}}
	with := func(files ...string) map[string]domain.QAnswer {
		a := map[string]domain.QAnswer{"photos": {Files: files}}
		for k, v := range base {
			a[k] = v
		}
		return a
	}
	_, err = q.qs.Respond(ctx, x.ID, u.ID, domain.ResponseInput{Unit: flat, Answers: with("q999-0000000000000000.png")})
	qFieldErr(t, err, "answers.photos", "invalid")
	_, err = q.qs.Respond(ctx, x.ID, u.ID, domain.ResponseInput{Unit: flat, Answers: with(one.StoredName, two.StoredName), Submit: true})
	q.must(err)

	// The owner and an admin open it; a resident of another house does not.
	if _, rc, err := q.qs.OpenFile(ctx, x.ID, one.StoredName, u, domain.Actor{UserID: &u.ID}); err != nil {
		t.Fatalf("owner: %v", err)
	} else {
		_ = rc.Close()
	}
	if n := q.auditCount(domain.ActQuestionnaireFileViewed); n != 0 {
		t.Fatalf("own file audited: %d", n)
	}
	admin, err := q.r.Users.Get(ctx, q.admin.ID)
	q.must(err)
	if _, rc, err := q.qs.OpenFile(ctx, x.ID, one.StoredName, admin, domain.Actor{UserID: &admin.ID}); err != nil {
		t.Fatalf("admin: %v", err)
	} else {
		_ = rc.Close()
	}
	if n := q.auditCount(domain.ActQuestionnaireFileViewed); n != 1 {
		t.Fatalf("admin's view audited %d times", n)
	}
	if _, _, err := q.qs.OpenFile(ctx, x.ID, one.StoredName, other, domain.Actor{UserID: &other.ID}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("stranger: %v", err)
	}

	// Dropping a photo from the answer deletes it.
	_, err = q.qs.Respond(ctx, x.ID, u.ID, domain.ResponseInput{Unit: flat, Answers: with(two.StoredName), Submit: true})
	q.must(err)
	if _, _, err := q.qs.OpenFile(ctx, x.ID, one.StoredName, u, domain.Actor{UserID: &u.ID}); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("dropped file still served: %v", err)
	}
	if _, err := store.Open(one.StoredName); err == nil {
		t.Fatal("dropped file still in the store")
	}

	// The cabinet's list shows the flat with its response and its file.
	mine, err := q.qs.Mine(ctx, u.ID, "open")
	q.must(err)
	if len(mine) != 1 || len(mine[0].Units) != 1 {
		t.Fatalf("mine = %+v", mine)
	}
	unit := mine[0].Units[0]
	if unit.Response == nil || unit.Response.State != domain.QRSubmitted || !unit.ByMe || len(unit.Files) != 1 || unit.Number == "" {
		t.Fatalf("unit = %+v", unit)
	}
	if fin, _ := q.qs.Mine(ctx, u.ID, "finished"); len(fin) != 0 {
		t.Fatalf("finished = %+v", fin)
	}
	if o, _ := q.qs.Mine(ctx, other.ID, "open"); len(o) != 1 {
		// The form is for every house, so the other resident answers too, with nothing yet.
		t.Fatalf("other = %+v", o)
	}
}
