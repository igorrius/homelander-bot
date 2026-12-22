package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"
)

// Destination is a place backups are copied to after they are written to the
// local folder.
type Destination interface {
	// Name is the destination's short name in run results ("s3").
	Name() string
	// Put stores the local backup f under f.Name.
	Put(ctx context.Context, f File) error
	// List returns the backups stored there, newest first (Path is empty).
	List(ctx context.Context) ([]File, error)
	// Delete removes the backup with that name.
	Delete(ctx context.Context, name string) error
}

// S3Config is the connection to S3-compatible storage; see config.BackupS3.
type S3Config struct {
	Endpoint        string
	Region          string
	Bucket          string
	Prefix          string
	PathStyle       string // auto, path or virtual
	AccessKeyID     string
	SecretAccessKey string
}

// S3 is S3-compatible storage (AWS, Cloudflare R2, Backblaze B2, MinIO, …).
type S3 struct {
	c      *minio.Client
	bucket string
	prefix string
}

var _ Destination = (*S3)(nil)

// NewS3 connects to the storage lazily: nothing is sent until the first call.
// transport may be nil (the default HTTP transport).
func NewS3(cfg S3Config, transport http.RoundTripper) (*S3, error) {
	u, err := url.Parse(cfg.Endpoint)
	if err != nil || u.Host == "" {
		return nil, errors.New("S3 endpoint must be a URL such as https://s3.example.com")
	}
	lookup := minio.BucketLookupAuto
	switch cfg.PathStyle {
	case "path":
		lookup = minio.BucketLookupPath
	case "virtual":
		lookup = minio.BucketLookupDNS
	}
	c, err := minio.New(u.Host, &minio.Options{
		Creds:        credentials.NewStaticV4(cfg.AccessKeyID, cfg.SecretAccessKey, ""),
		Secure:       u.Scheme == "https",
		Region:       cfg.Region,
		BucketLookup: lookup,
		Transport:    transport,
	})
	if err != nil {
		return nil, fmt.Errorf("S3: %w", err)
	}
	return &S3{c: c, bucket: cfg.Bucket, prefix: cfg.Prefix}, nil
}

// Name implements Destination.
func (s *S3) Name() string { return "s3" }

// Put implements Destination.
func (s *S3) Put(ctx context.Context, f File) error {
	_, err := s.c.FPutObject(ctx, s.bucket, s.prefix+f.Name, f.Path, minio.PutObjectOptions{ContentType: "application/octet-stream"})
	return s3Err("upload", err)
}

// List implements Destination. Only objects named like backups directly under
// the prefix count; anything else in the bucket is left alone.
func (s *S3) List(ctx context.Context) ([]File, error) {
	var out []File
	for o := range s.c.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: s.prefix}) {
		if o.Err != nil {
			return nil, s3Err("list", o.Err)
		}
		if f, ok := ParseName(strings.TrimPrefix(o.Key, s.prefix)); ok {
			out = append(out, f)
		}
	}
	sortNewestFirst(out)
	return out, nil
}

// Delete implements Destination.
func (s *S3) Delete(ctx context.Context, name string) error {
	return s3Err("delete", s.c.RemoveObject(ctx, s.bucket, s.prefix+name, minio.RemoveObjectOptions{}))
}

// Get downloads the backup with that name to dst, which must not exist.
func (s *S3) Get(ctx context.Context, name, dst string) error {
	obj, err := s.c.GetObject(ctx, s.bucket, s.prefix+name, minio.GetObjectOptions{})
	if err != nil {
		return s3Err("download", err)
	}
	defer func() { _ = obj.Close() }()
	out, err := os.OpenFile(filepath.Clean(dst), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(out, obj)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(dst)
		return s3Err("download", err)
	}
	return nil
}

// PutObject stores data under key (below the prefix), e.g. "documents/<name>".
func (s *S3) PutObject(ctx context.Context, key string, data []byte) error {
	_, err := s.c.PutObject(ctx, s.bucket, s.prefix+key, bytes.NewReader(data), int64(len(data)),
		minio.PutObjectOptions{ContentType: "application/octet-stream"})
	return s3Err("upload", err)
}

// GetObject downloads the object at key (below the prefix) to dst, which must not exist.
func (s *S3) GetObject(ctx context.Context, key, dst string) error { return s.Get(ctx, key, dst) }

// ReadObject returns the bytes of the object at key (below the prefix); a missing object is fs.ErrNotExist.
func (s *S3) ReadObject(ctx context.Context, key string) ([]byte, error) {
	obj, err := s.c.GetObject(ctx, s.bucket, s.prefix+key, minio.GetObjectOptions{})
	if err != nil {
		return nil, s3ReadErr(err)
	}
	defer func() { _ = obj.Close() }()
	data, err := io.ReadAll(obj)
	if err != nil {
		return nil, s3ReadErr(err)
	}
	return data, nil
}

// ReadObjectStart returns at most the first n bytes of the object at key (below the prefix), without downloading the
// rest; a missing object is fs.ErrNotExist.
func (s *S3) ReadObjectStart(ctx context.Context, key string, n int) ([]byte, error) {
	var opts minio.GetObjectOptions
	if err := opts.SetRange(0, int64(n)-1); err != nil {
		return nil, err
	}
	obj, err := s.c.GetObject(ctx, s.bucket, s.prefix+key, opts)
	if err != nil {
		return nil, s3ReadErr(err)
	}
	defer func() { _ = obj.Close() }()
	// The limit is for a storage that ignores the range and sends the whole object.
	data, err := io.ReadAll(io.LimitReader(obj, int64(n)))
	if minio.ToErrorResponse(err).Code == "InvalidRange" {
		return nil, nil // an empty object has no first byte
	}
	if err != nil {
		return nil, s3ReadErr(err)
	}
	return data, nil
}

// ObjectExists says whether there is an object at key (below the prefix).
func (s *S3) ObjectExists(ctx context.Context, key string) (bool, error) {
	_, err := s.c.StatObject(ctx, s.bucket, s.prefix+key, minio.StatObjectOptions{})
	if err == nil {
		return true, nil
	}
	if errors.Is(s3ReadErr(err), fs.ErrNotExist) {
		return false, nil
	}
	return false, s3Err("check", err)
}

// ListObjects returns the keys below prefix (itself below the storage's prefix), without it, at any depth, each with
// its ETag, which changes when the object does.
func (s *S3) ListObjects(ctx context.Context, prefix string) (map[string]string, error) {
	full := s.prefix + prefix
	out := map[string]string{}
	for o := range s.c.ListObjects(ctx, s.bucket, minio.ListObjectsOptions{Prefix: full, Recursive: true}) {
		if o.Err != nil {
			return nil, s3Err("list", o.Err)
		}
		out[strings.TrimPrefix(o.Key, full)] = o.ETag
	}
	return out, nil
}

// s3ReadErr turns a missing object into fs.ErrNotExist.
func s3ReadErr(err error) error {
	if r := minio.ToErrorResponse(err); r.Code == "NoSuchKey" {
		return fmt.Errorf("S3 download: %w", fs.ErrNotExist)
	}
	return s3Err("download", err)
}

// RemoveObject deletes the object at key (below the prefix).
func (s *S3) RemoveObject(ctx context.Context, key string) error {
	return s3Err("delete", s.c.RemoveObject(ctx, s.bucket, s.prefix+key, minio.RemoveObjectOptions{}))
}

// Test writes, lists and deletes a tiny object, so every permission backups
// need is checked.
func (s *S3) Test(ctx context.Context, at time.Time) error {
	key := s.prefix + ".homelander-test-" + at.UTC().Format(timeLayout)
	body := []byte("Homelander connection test; safe to delete.\n")
	if _, err := s.c.PutObject(ctx, s.bucket, key, bytes.NewReader(body), int64(len(body)),
		minio.PutObjectOptions{ContentType: "text/plain"}); err != nil {
		return s3Err("upload", err)
	}
	if _, err := s.List(ctx); err != nil {
		_ = s.c.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{})
		return err
	}
	return s3Err("delete", s.c.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}))
}

// s3Err names the step and keeps the storage's own message (it carries no
// credentials).
func s3Err(step string, err error) error {
	if err == nil {
		return nil
	}
	if r := minio.ToErrorResponse(err); r.Code != "" {
		return fmt.Errorf("S3 %s: %s (%s)", step, r.Message, r.Code)
	}
	return fmt.Errorf("S3 %s: %w", step, err)
}

// PruneAt deletes the backups at d that Retain does not keep and returns how
// many it deleted.
func PruneAt(ctx context.Context, d Destination, daily, weekly, monthly int) (int, error) {
	files, err := d.List(ctx)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, f := range Retain(files, daily, weekly, monthly) {
		if err := d.Delete(ctx, f.Name); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}
