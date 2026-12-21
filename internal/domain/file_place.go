package domain

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// Where the file store keeps its files (#441): in S3 when S3 storage is set up in the environment (BACKUP_S3_*) and
// on in the backup settings, on the server's volume otherwise. The files' encrypted backup copies go to the same S3,
// under another prefix: the Backups page says that files and copies are then in one place. Switching S3 on or off
// moves the files in the background; a restart resumes it.

// FilePlaceStats counts the stored files by where they are.
type FilePlaceStats struct {
	Server int
	S3     int
}

// FilePlacer is where the file store keeps its bytes (docstore.Dir).
type FilePlacer interface {
	// UseRemote says where new files go (S3 or the server) and returns where they go now.
	UseRemote(on bool) bool
	PlaceStats(ctx context.Context) (FilePlaceStats, error)
	// Move takes the files that are elsewhere over to where new files go; done is called after each file moved.
	Move(ctx context.Context, done func()) error
}

// FilePlaceStatus is what the Backups page shows.
type FilePlaceStatus struct {
	// InS3: new files go to S3, and the others move there.
	InS3  bool
	Stats FilePlaceStats
	// Moving: files are moving now.
	Moving bool
	// LastError is the last move's failure, "" when it went through.
	LastError string
}

// Pending is how many files are not yet where they should be.
func (s FilePlaceStatus) Pending() int {
	if s.InS3 {
		return s.Stats.Server
	}
	return s.Stats.S3
}

// FilePlaceService keeps the files where the settings say: new files at once, existing ones by a background move.
type FilePlaceService struct {
	R      Repos
	Placer FilePlacer
	// HasS3: S3 storage is set up in the environment.
	HasS3 bool
	Log   *slog.Logger

	once    sync.Once
	kick    chan struct{}
	mu      sync.Mutex
	running bool
	lastErr string
}

func (s *FilePlaceService) init() { s.once.Do(func() { s.kick = make(chan struct{}, 1) }) }

func (s *FilePlaceService) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

// Apply reads the settings, sets where new files go and asks Run to move the others. Called on start and after the
// backup settings are saved.
func (s *FilePlaceService) Apply(ctx context.Context) error {
	if s == nil || s.Placer == nil {
		return nil
	}
	set, err := s.R.Backups.Settings(ctx)
	if err != nil {
		return err
	}
	s.Placer.UseRemote(s.HasS3 && set.S3Enabled)
	s.init()
	select {
	case s.kick <- struct{}{}:
	default:
	}
	return nil
}

// filesMoveRetry is how long a failed move waits before it is tried again.
const filesMoveRetry = 10 * time.Minute

// Run moves the files whenever asked, until ctx ends.
func (s *FilePlaceService) Run(ctx context.Context) {
	if s == nil || s.Placer == nil {
		return
	}
	s.init()
	var retry <-chan time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.kick:
		case <-retry:
		}
		retry = nil
		if err := s.move(ctx); err != nil && ctx.Err() == nil {
			s.log().Warn("files: move stopped, will try again", "err", err)
			retry = time.After(filesMoveRetry)
		}
	}
}

func (s *FilePlaceService) move(ctx context.Context) error {
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	n := 0
	err := s.Placer.Move(ctx, func() { n++ })
	s.mu.Lock()
	s.running, s.lastErr = false, ""
	if err != nil {
		s.lastErr = err.Error()
	}
	s.mu.Unlock()
	if n > 0 {
		s.log().Info("files: moved", "files", n)
	}
	return err
}

// Status returns where the files go and where they are now.
func (s *FilePlaceService) Status(ctx context.Context) (*FilePlaceStatus, error) {
	if s == nil || s.Placer == nil || !s.HasS3 {
		return nil, nil
	}
	set, err := s.R.Backups.Settings(ctx)
	if err != nil {
		return nil, err
	}
	st := &FilePlaceStatus{InS3: set.S3Enabled}
	if st.Stats, err = s.Placer.PlaceStats(ctx); err != nil {
		s.mu.Lock()
		st.LastError = err.Error()
		s.mu.Unlock()
		return st, nil
	}
	s.mu.Lock()
	st.Moving, st.LastError = s.running, s.lastErr
	s.mu.Unlock()
	return st, nil
}
