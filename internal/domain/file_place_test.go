package domain_test

import (
	"context"
	"testing"
	"time"

	"github.com/igorrius/homelander-bot/internal/backup"
	"github.com/igorrius/homelander-bot/internal/backup/s3fake"
	"github.com/igorrius/homelander-bot/internal/docstore"
	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite"
	"github.com/igorrius/homelander-bot/internal/storage/sqlite/sqlitetest"
)

func waitFiles(t *testing.T, svc *domain.FilePlaceService) *domain.FilePlaceStatus {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		st, err := svc.Status(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if st.Pending() == 0 && !st.Moving {
			return st
		}
		if time.Now().After(deadline) {
			t.Fatalf("still pending: %+v", st)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestFilePlaceService(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := sqlite.NewRepos(sqlitetest.New(t))
	admin := int64(1)
	a := domain.Actor{UserID: &admin}

	srv := s3fake.New(t, "bucket")
	s3, err := backup.NewS3(backup.S3Config{Endpoint: srv.URL, Region: "us-east-1", Bucket: "bucket", PathStyle: "path",
		AccessKeyID: "id", SecretAccessKey: "secret"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	store := docstore.New(t.TempDir())
	if err := store.Put("1-0123456789abcdef.pdf", []byte("%PDF one")); err != nil {
		t.Fatal(err)
	}
	store.SetRemote(s3)

	// Without S3 in the environment there is nothing to show and files stay on the server.
	none := &domain.FilePlaceService{R: r, Placer: docstore.New(t.TempDir())}
	if err := none.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	if st, err := none.Status(ctx); st != nil || err != nil {
		t.Fatalf("status without S3 = %+v, %v", st, err)
	}

	// S3 is on by default: the existing file moves there in the background.
	place := &domain.FilePlaceService{R: r, Placer: store, HasS3: true}
	backups := &domain.BackupService{R: r, Now: time.Now, Place: place}
	if err := place.Apply(ctx); err != nil {
		t.Fatal(err)
	}
	go place.Run(ctx)
	if st := waitFiles(t, place); !st.InS3 || st.Stats != (domain.FilePlaceStats{S3: 1}) || st.LastError != "" {
		t.Fatalf("status = %+v", st)
	}
	if bs, err := backups.Status(ctx); err != nil || bs.Files == nil || !bs.Files.InS3 {
		t.Fatalf("backup status files = %+v, %v", bs.Files, err)
	}

	// Turning S3 off in the backup settings brings the files back to the server.
	set, err := r.Backups.Settings(ctx)
	if err != nil {
		t.Fatal(err)
	}
	set.S3Enabled = false
	if err := backups.SaveSettings(ctx, set, a); err != nil {
		t.Fatal(err)
	}
	if st := waitFiles(t, place); st.InS3 || st.Stats != (domain.FilePlaceStats{Server: 1}) {
		t.Fatalf("status after S3 off = %+v", st)
	}
	if len(srv.Keys()) != 0 {
		t.Fatalf("left in S3: %v", srv.Keys())
	}
}
