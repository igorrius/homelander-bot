package docstore

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Remote is object storage the files can live in instead of the folder: the S3 storage set up for backups
// (BACKUP_S3_*), below its prefix. The files are under RemotePrefix; their backup copies are elsewhere in the same
// storage ("documents/", see backup.DocumentsPrefix).
type Remote interface {
	PutObject(ctx context.Context, key string, data []byte) error
	// ReadObject returns an object's bytes; a missing one is fs.ErrNotExist.
	ReadObject(ctx context.Context, key string) ([]byte, error)
	// RemoveObject deletes an object; a missing one is not an error.
	RemoveObject(ctx context.Context, key string) error
	ObjectExists(ctx context.Context, key string) (bool, error)
	// ListObjects returns the keys below prefix, without it.
	ListObjects(ctx context.Context, prefix string) ([]string, error)
}

// RemotePrefix is where the files are in S3, below the storage's prefix.
const RemotePrefix = "files/"

// remoteTimeout bounds one call to S3 (a file is at most a few megabytes).
const remoteTimeout = 2 * time.Minute

var _ domain.FilePlacer = (*Dir)(nil)

// SetRemote gives the store S3 to keep files in; UseRemote turns its use on.
func (d *Dir) SetRemote(r Remote) { d.remote = r }

// UseRemote says where new files go: S3 (on, when there is one) or the folder. It returns where they go now; Move
// takes the other place's files over.
func (d *Dir) UseRemote(on bool) bool {
	on = on && d.remote != nil
	d.useRemote.Store(on)
	return on
}

func (d *Dir) inRemote() bool { return d.remote != nil && d.useRemote.Load() }

func call[T any](f func(ctx context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(context.Background(), remoteTimeout)
	defer cancel()
	return f(ctx)
}

func (d *Dir) remotePut(name string, data []byte) error {
	_, err := call(func(ctx context.Context) (struct{}, error) {
		return struct{}{}, d.remote.PutObject(ctx, RemotePrefix+name, data)
	})
	if err != nil {
		return fmt.Errorf("write document: %w", err)
	}
	return nil
}

func (d *Dir) remoteRead(name string) ([]byte, error) {
	return call(func(ctx context.Context) ([]byte, error) { return d.remote.ReadObject(ctx, RemotePrefix+name) })
}

func (d *Dir) remoteRemove(name string) error {
	_, err := call(func(ctx context.Context) (struct{}, error) {
		return struct{}{}, d.remote.RemoveObject(ctx, RemotePrefix+name)
	})
	return err
}

func (d *Dir) remoteExists(name string) (bool, error) {
	return call(func(ctx context.Context) (bool, error) { return d.remote.ObjectExists(ctx, RemotePrefix+name) })
}

// remoteNames lists the files in S3; none without it.
func (d *Dir) remoteNames(ctx context.Context) ([]string, error) {
	if d.remote == nil {
		return nil, nil
	}
	keys, err := d.remote.ListObjects(ctx, RemotePrefix)
	if err != nil {
		return nil, err
	}
	out := keys[:0]
	for _, k := range keys {
		if validName.MatchString(k) {
			out = append(out, k)
		}
	}
	return out, nil
}

// PlaceStats counts the files in the folder and in S3.
func (d *Dir) PlaceStats(ctx context.Context) (domain.FilePlaceStats, error) {
	var st domain.FilePlaceStats
	local, err := d.localNames()
	if err != nil {
		return st, err
	}
	remote, err := d.remoteNames(ctx)
	if err != nil {
		return st, err
	}
	st.Server, st.S3 = len(local), len(remote)
	return st, nil
}

// Move takes the files that are not where new files go over to that place: each is copied as kept (sealed or not),
// read back and compared, and only then removed from where it was. done is called after each file moved. It stops at
// the first error, or when ctx ends; run it again to go on.
func (d *Dir) Move(ctx context.Context, done func()) error {
	toRemote := d.inRemote()
	var names []string
	var err error
	if toRemote {
		names, err = d.localNames()
	} else {
		names, err = d.remoteNames(ctx)
	}
	if err != nil {
		return err
	}
	for _, n := range names {
		if err := ctx.Err(); err != nil {
			return err
		}
		if d.inRemote() != toRemote {
			return nil // the place changed meanwhile; the next run moves the other way
		}
		if err := d.moveOne(ctx, n, toRemote); err != nil {
			return fmt.Errorf("document file %s: %w", n, err)
		}
		if done != nil {
			done()
		}
	}
	return nil
}

func (d *Dir) moveOne(ctx context.Context, name string, toRemote bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	path := filepath.Join(d.path, name)
	key := RemotePrefix + name
	if toRemote {
		data, err := os.ReadFile(filepath.Clean(path))
		if errors.Is(err, fs.ErrNotExist) {
			return nil // removed meanwhile
		}
		if err != nil {
			return err
		}
		if err := d.remote.PutObject(ctx, key, data); err != nil {
			return err
		}
		back, err := d.remote.ReadObject(ctx, key)
		if err != nil {
			return err
		}
		if !slices.Equal(back, data) {
			return errors.New("the copy in S3 differs from the file")
		}
		return os.Remove(path)
	}
	data, err := d.remote.ReadObject(ctx, key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := d.write(path, data); err != nil {
		return err
	}
	back, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return err
	}
	if !slices.Equal(back, data) {
		return errors.New("the copy on the server differs from the file in S3")
	}
	return d.remote.RemoveObject(ctx, key)
}
