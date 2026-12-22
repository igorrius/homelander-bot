package docstore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

var _ domain.DocumentCipher = (*Dir)(nil)

// states tells how each file, in the folder and in S3, is kept. A file in both is told by the folder's copy, the one
// that is read. A file removed meanwhile is left out.
func (d *Dir) states(ctx context.Context) (map[string]fileState, error) {
	local, err := d.localNames()
	if err != nil {
		return nil, err
	}
	remote, err := d.remoteFiles(ctx)
	if err != nil {
		return nil, err
	}
	heads, err := d.remoteHeads(ctx, remote)
	if err != nil {
		return nil, err
	}
	out := make(map[string]fileState, len(local)+len(heads))
	for n, head := range heads {
		out[n] = d.Crypt.stateOf(head)
	}
	for _, n := range local {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		s, err := d.state(n)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[n] = s
	}
	return out, nil
}

// localNames lists the folder's document files.
func (d *Dir) localNames() ([]string, error) {
	entries, err := os.ReadDir(d.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if !e.IsDir() && validName.MatchString(e.Name()) {
			out = append(out, e.Name())
		}
	}
	return out, nil
}

// state tells how a file is kept by its first bytes.
func (d *Dir) state(name string) (fileState, error) {
	f, err := os.Open(filepath.Clean(filepath.Join(d.path, name)))
	if errors.Is(err, fs.ErrNotExist) && d.remote != nil {
		head, rerr := d.readRemoteHead(context.Background(), name)
		if rerr != nil {
			return 0, rerr
		}
		return d.Crypt.stateOf(head), nil
	}
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, headerLen)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return 0, err
	}
	return d.Crypt.stateOf(head[:n]), nil
}

// KeyID is the current documents key's id; "" without one.
func (d *Dir) KeyID() string { return d.Crypt.KeyID() }

// SetEncrypt turns sealing of new files on or off.
func (d *Dir) SetEncrypt(on bool) { d.Crypt.SetEncrypt(on) }

// EncryptionStats counts the files by state, reading only their first bytes.
func (d *Dir) EncryptionStats(ctx context.Context) (domain.DocumentCryptStats, error) {
	var st domain.DocumentCryptStats
	states, err := d.states(ctx)
	if err != nil {
		return st, err
	}
	for _, s := range states {
		switch s {
		case statePlain:
			st.Plain++
		case stateCurrent:
			st.Sealed++
		case statePrevious:
			st.OldKey++
		default:
			st.UnknownKey++
		}
	}
	return st, nil
}

// Convert brings every file to the wanted state: sealed with the current key (encrypt), or plain. A file sealed with
// the previous key is sealed again with the current one, or made plain. A file sealed with an unknown key is never
// touched. done is called after each file changed. It stops at the first error, or when ctx ends; run it again to
// go on.
func (d *Dir) Convert(ctx context.Context, encrypt bool, done func()) error {
	if encrypt && d.Crypt.KeyID() == "" {
		return errors.New("no documents key is set")
	}
	states, err := d.states(ctx)
	if err != nil {
		return err
	}
	for _, n := range slices.Sorted(maps.Keys(states)) {
		if err := ctx.Err(); err != nil {
			return err
		}
		s := states[n]
		if s == stateUnknown || (encrypt && s == stateCurrent) || (!encrypt && s == statePlain) {
			continue
		}
		if err := d.rewrite(n, encrypt); err != nil {
			return fmt.Errorf("document file %s: %w", n, err)
		}
		if done != nil {
			done()
		}
	}
	return nil
}

func (d *Dir) rewrite(name string, encrypt bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	_, inS3, err := d.raw(name)
	if err == nil {
		var data []byte
		if data, err = d.read(name); err == nil {
			if encrypt {
				data = d.Crypt.seal(name, data)
			}
			if inS3 {
				return d.remotePut(name, data)
			}
			return d.write(filepath.Join(d.path, name), data)
		}
	}
	if errors.Is(err, domain.ErrNotFound) || errors.Is(err, fs.ErrNotExist) {
		return nil // removed meanwhile
	}
	return err
}

// Readable says whether a file is there and opens with the keys set: plain, or sealed with a known key.
func (d *Dir) Readable(name string) bool {
	if _, err := d.file(name); err != nil {
		return false
	}
	s, err := d.state(name)
	return err == nil && s != stateUnknown
}

// Quarantine moves a file into the "quarantine" sub-folder, under its name and the time, so a restore can bring the
// document back while the unreadable file is kept, not deleted.
func (d *Dir) Quarantine(name string, now time.Time) error {
	path, err := d.file(name)
	if err != nil {
		return err
	}
	dir := filepath.Join(d.path, QuarantineDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	to := filepath.Join(dir, name+"."+strconv.FormatInt(now.Unix(), 10))
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) && d.remote != nil {
		// A file in S3 is kept in the quarantine folder on the server, then removed from S3.
		data, err := d.remoteRead(name)
		if err != nil {
			return err
		}
		if err := os.WriteFile(to, data, 0o600); err != nil {
			return err
		}
		return d.remoteRemove(name)
	}
	return os.Rename(path, to)
}
