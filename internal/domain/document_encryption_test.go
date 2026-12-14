package domain_test

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func TestDocumentEncryptionService(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := sqlite.NewRepos(sqlitetest.New(t))
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	admin := int64(1)
	a := domain.Actor{UserID: &admin}

	dir := t.TempDir()
	noKey := docstore.New(dir)
	svc := &domain.DocumentEncryptionService{R: r, Now: func() time.Time { return now }, Cipher: noKey}
	if err := noKey.Put("1-0123456789abcdef.pdf", []byte("%PDF one")); err != nil {
		t.Fatal(err)
	}
	if err := svc.SetEnabled(ctx, true, a); !field(err, "documentsKey", "missing") {
		t.Fatalf("on without a key = %v", err)
	}
	key, err := svc.GenerateKey(ctx, a)
	if err != nil || len(key) != 64 {
		t.Fatalf("key %q %v", key, err)
	}

	// With the key set (a restart), turning it on seals the file in the background and new files at once.
	k, err := docstore.ParseKey(key)
	if err != nil {
		t.Fatal(err)
	}
	store := docstore.New(dir)
	store.Crypt = docstore.NewCrypt(k, nil)
	svc = &domain.DocumentEncryptionService{R: r, Now: func() time.Time { return now }, Cipher: store}
	if err := svc.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	go svc.Run(ctx)
	if err := svc.SetEnabled(ctx, true, a); err != nil {
		t.Fatal(err)
	}
	st := waitPending(t, svc)
	if !st.Enabled || st.KeyID != k.ID() || st.Stats.Sealed != 1 || st.Problem() != "" {
		t.Fatalf("status = %+v", st)
	}
	if err := store.Put("2-0123456789abcdef.png", []byte("png")); err != nil {
		t.Fatal(err)
	}
	if st, _ := svc.Status(ctx); st.Stats.Sealed != 2 {
		t.Fatalf("new file not sealed: %+v", st)
	}

	// A restart without the key: the switch stays on and the problem shows.
	lost := &domain.DocumentEncryptionService{R: r, Now: func() time.Time { return now }, Cipher: docstore.New(dir)}
	if err := lost.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if st, _ := lost.Status(ctx); st.Problem() != "unknown_key" || st.Stats.UnknownKey != 2 {
		t.Fatalf("lost status = %+v", st)
	}

	// Off: the files become plain again.
	if err := svc.SetEnabled(ctx, false, a); err != nil {
		t.Fatal(err)
	}
	st = waitPending(t, svc)
	if st.Stats.Plain != 2 || st.Stats.Sealed != 0 {
		t.Fatalf("after off = %+v", st)
	}
	f, err := docstore.New(dir).Open("1-0123456789abcdef.pdf")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(f)
	if string(body) != "%PDF one" {
		t.Fatalf("body = %q", body)
	}
	entries, _, err := r.Audit.List(ctx, domain.AuditFilter{Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if e.Action == domain.ActDocumentsEncryption || e.Action == domain.ActDocumentsKeyGenerated {
			n++
		}
	}
	if n != 3 {
		t.Fatalf("audit entries = %d", n)
	}
}

func waitPending(t *testing.T, svc *domain.DocumentEncryptionService) domain.DocumentEncryptionStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, err := svc.Status(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if st.Pending() == 0 && !st.Converting {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("still pending: %+v", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
