package domain

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"time"
)

// Prepared exports (design §10.5): an export larger than ExportStreamLimit is built in the background into a
// file on the volume and downloaded from the admin panel for a day.
const (
	// ExportKeep is how long a prepared export is kept.
	ExportKeep = 24 * time.Hour
	// MaxKeptExports is how many prepared exports may be kept at once (builder's call).
	MaxKeptExports   = 3
	exportSweepEvery = time.Hour
)

// ExportStatus is where a prepared export is.
type ExportStatus string

// Prepared export states.
const (
	ExportBuilding ExportStatus = "building"
	ExportReady    ExportStatus = "ready"
	ExportFailed   ExportStatus = "failed"
)

// RegisterExport is an export prepared in the background. Token is the unguessable part of its download link.
type RegisterExport struct {
	ID         int64
	Token      string
	Scope      ExportScope
	HouseID    *int64
	Day        string
	Lang       string
	Status     ExportStatus
	Size       int64
	Error      string
	Counts     ExportCounts
	CreatedBy  *int64
	CreatedAt  time.Time
	FinishedAt *time.Time
	ExpiresAt  time.Time
}

// Request is the export's request.
func (e RegisterExport) Request() ExportRequest {
	req := ExportRequest{Day: e.Day, Lang: e.Lang}
	switch e.Scope {
	case ExportCommon:
		req.HouseID = new(int64)
	case ExportHouse:
		req.HouseID = e.HouseID
	}
	return req
}

// ExportFile is a prepared export being written: Commit makes it the export's file, Abort throws it away.
type ExportFile interface {
	io.Writer
	Commit() (size int64, err error)
	Abort()
}

// ExportReader is a prepared export's file.
type ExportReader interface {
	io.ReadSeekCloser
	ModTime() time.Time
}

// ExportFiles keeps prepared exports' files on the volume, outside anything served.
type ExportFiles interface {
	Create(id int64) (ExportFile, error)
	// Open opens a committed file; a missing one is ErrNotFound.
	Open(id int64) (ExportReader, error)
	// Remove deletes an export's file, committed or not; a missing one is not an error.
	Remove(id int64) error
	// Clean removes every export file, committed or not, whose id is not kept.
	Clean(keep map[int64]bool) error
}

var exportToken = regexp.MustCompile(`^[0-9a-f]{64}$`)

func newExportToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// StartExport starts preparing an export in the background. One is built at a time (export: busy) and at most
// MaxKeptExports are kept (export: too_many); the export is audited when it is ready.
func (s *PropertyService) StartExport(ctx context.Context, req ExportRequest, a Actor) (RegisterExport, error) {
	if err := s.require(ctx); err != nil {
		return RegisterExport{}, err
	}
	if s.Exports == nil {
		return RegisterExport{}, errors.New("no folder for exports")
	}
	if err := s.checkExport(ctx, &req); err != nil {
		return RegisterExport{}, err
	}
	s.exportMu.Lock()
	defer s.exportMu.Unlock()
	list, err := s.R.Property.ListExports(ctx)
	if err != nil {
		return RegisterExport{}, err
	}
	kept := 0
	for _, e := range list {
		if e.Status == ExportBuilding {
			return RegisterExport{}, &ValidationError{Fields: map[string]string{"export": "busy"}}
		}
		if e.Status == ExportReady && s.Now().Before(e.ExpiresAt) {
			kept++
		}
	}
	if kept >= MaxKeptExports {
		return RegisterExport{}, &ValidationError{Fields: map[string]string{"export": "too_many"}}
	}
	token, err := newExportToken()
	if err != nil {
		return RegisterExport{}, err
	}
	now := s.Now()
	e := RegisterExport{Token: token, Scope: req.Scope(), Day: req.Day, Lang: req.Lang, Status: ExportBuilding, CreatedBy: a.UserID,
		CreatedAt: now, ExpiresAt: now.Add(ExportKeep)}
	if e.Scope == ExportHouse {
		e.HouseID = req.HouseID
	}
	if err := s.R.Property.CreateExport(ctx, &e); err != nil {
		return RegisterExport{}, err
	}
	s.exportWG.Add(1)
	go func() {
		defer s.exportWG.Done()
		s.buildExport(context.WithoutCancel(ctx), e, req, a)
	}()
	return e, nil
}

// WaitExports waits for the exports being built (tests, shutdown).
func (s *PropertyService) WaitExports() { s.exportWG.Wait() }

func (s *PropertyService) buildExport(ctx context.Context, e RegisterExport, req ExportRequest, a Actor) {
	counts, size, err := s.writeExportFile(ctx, e.ID, req)
	now := s.Now()
	e.FinishedAt, e.ExpiresAt = &now, now.Add(ExportKeep)
	if err != nil {
		e.Status, e.Error = ExportFailed, err.Error()
		if uerr := s.R.Property.UpdateExport(ctx, &e); uerr != nil && s.Log != nil {
			s.Log.Error("register export: record failure", "id", e.ID, "err", uerr)
		}
		if s.Log != nil {
			s.Log.Error("register export failed", "id", e.ID, "err", err)
		}
		return
	}
	e.Status, e.Size, e.Counts = ExportReady, size, counts
	err = s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Property.UpdateExport(ctx, &e); err != nil {
			return err
		}
		return s.auditExport(ctx, a, req, counts, "background", size)
	})
	if err != nil {
		_ = s.Exports.Remove(e.ID)
		if s.Log != nil {
			s.Log.Error("register export: record result", "id", e.ID, "err", err)
		}
	}
}

func (s *PropertyService) writeExportFile(ctx context.Context, id int64, req ExportRequest) (ExportCounts, int64, error) {
	d, err := s.collectExport(ctx, req)
	if err != nil {
		return ExportCounts{}, 0, err
	}
	f, err := s.Exports.Create(id)
	if err != nil {
		return ExportCounts{}, 0, err
	}
	counts, err := s.writeZip(ctx, f, d)
	if err != nil {
		f.Abort()
		return ExportCounts{}, 0, err
	}
	size, err := f.Commit()
	if err != nil {
		f.Abort()
		return ExportCounts{}, 0, err
	}
	return counts, size, nil
}

// ListExports returns the prepared exports, newest first, without expired ones.
func (s *PropertyService) ListExports(ctx context.Context) ([]RegisterExport, error) {
	if err := s.require(ctx); err != nil {
		return nil, err
	}
	list, err := s.R.Property.ListExports(ctx)
	if err != nil {
		return nil, err
	}
	out := list[:0]
	for _, e := range list {
		if e.Status == ExportBuilding || s.Now().Before(e.ExpiresAt) {
			out = append(out, e)
		}
	}
	return out, nil
}

// exportByToken finds a prepared export by its token; a malformed token is ErrNotFound without a query.
func (s *PropertyService) exportByToken(ctx context.Context, token string) (RegisterExport, error) {
	if !exportToken.MatchString(token) {
		return RegisterExport{}, ErrNotFound
	}
	return s.R.Property.ExportByToken(ctx, token)
}

// OpenExport opens a ready export that has not expired; anything else is ErrNotFound. With a, the download is
// written to the audit log (nil: a resumed part of a download already written).
func (s *PropertyService) OpenExport(ctx context.Context, token string, a *Actor) (RegisterExport, ExportReader, error) {
	if err := s.require(ctx); err != nil {
		return RegisterExport{}, nil, err
	}
	e, err := s.exportByToken(ctx, token)
	if err != nil {
		return RegisterExport{}, nil, err
	}
	if e.Status != ExportReady || !s.Now().Before(e.ExpiresAt) || s.Exports == nil {
		return RegisterExport{}, nil, ErrNotFound
	}
	f, err := s.Exports.Open(e.ID)
	if err != nil || a == nil {
		return e, f, err
	}
	if err := s.audit(ctx, *a, ActRegisterDownloaded, RegisterTarget, map[string]any{"export": e.ID, "size": e.Size}); err != nil {
		_ = f.Close()
		return RegisterExport{}, nil, err
	}
	return e, f, nil
}

// ExportFileName names a prepared export's ZIP like a downloaded one.
func (s *PropertyService) ExportFileName(ctx context.Context, e RegisterExport) string {
	d := &exportData{req: e.Request(), houses: map[int64]House{}}
	if e.HouseID != nil {
		if h, err := s.R.Houses.Get(ctx, *e.HouseID); err == nil {
			d.houses[h.ID] = h
		}
	}
	return d.fileName()
}

// DeleteExport removes a prepared export and its file; one being built cannot be removed (export: building).
func (s *PropertyService) DeleteExport(ctx context.Context, token string) error {
	if err := s.require(ctx); err != nil {
		return err
	}
	s.exportMu.Lock()
	defer s.exportMu.Unlock()
	e, err := s.exportByToken(ctx, token)
	if err != nil {
		return err
	}
	if e.Status == ExportBuilding {
		return &ValidationError{Fields: map[string]string{"export": "building"}}
	}
	if err := s.R.Property.DeleteExport(ctx, e.ID); err != nil {
		return err
	}
	if s.Exports != nil {
		return s.Exports.Remove(e.ID)
	}
	return nil
}

// SweepExports removes expired exports with their files and any file no ready export owns. On startup an export
// still marked building was cut by the restart: it is marked failed and its partial file removed.
func (s *PropertyService) SweepExports(ctx context.Context, startup bool) error {
	if s.Exports == nil {
		return nil
	}
	s.exportMu.Lock()
	defer s.exportMu.Unlock()
	list, err := s.R.Property.ListExports(ctx)
	if err != nil {
		return err
	}
	keep := map[int64]bool{}
	for _, e := range list {
		switch {
		case e.Status == ExportBuilding && startup:
			now := s.Now()
			e.Status, e.Error, e.FinishedAt, e.ExpiresAt = ExportFailed, "stopped by a restart", &now, now.Add(ExportKeep)
			if err := s.R.Property.UpdateExport(ctx, &e); err != nil {
				return err
			}
		case e.Status == ExportBuilding:
			keep[e.ID] = true
		case !s.Now().Before(e.ExpiresAt):
			if err := s.R.Property.DeleteExport(ctx, e.ID); err != nil {
				return err
			}
		case e.Status == ExportReady:
			keep[e.ID] = true
		}
	}
	return s.Exports.Clean(keep)
}

// RunExportSweeper sweeps the prepared exports every hour until ctx ends.
func (s *PropertyService) RunExportSweeper(ctx context.Context, log *slog.Logger) {
	t := time.NewTicker(exportSweepEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.SweepExports(ctx, false); err != nil {
				log.Error("register exports sweep failed", "err", err)
			}
		}
	}
}
