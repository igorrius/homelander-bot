package domain

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"log/slog"
	"sync"
	"time"
)

// DocumentCryptStats counts the stored files by how they are kept on the volume.
type DocumentCryptStats struct {
	Plain  int
	Sealed int
	// OldKey: sealed with DOCUMENTS_KEY_PREVIOUS, still readable; they move to the current key.
	OldKey int
	// UnknownKey: sealed with a key the server does not have: unreadable until the key is set back or the
	// documents are restored from a backup.
	UnknownKey int
}

// DocumentCipher is the documents folder's encryption (docstore.Dir).
type DocumentCipher interface {
	// KeyID is the current documents key's id; "" without a key.
	KeyID() string
	// SetEncrypt turns sealing of new files on or off.
	SetEncrypt(on bool)
	EncryptionStats(ctx context.Context) (DocumentCryptStats, error)
	// Convert brings every readable file to the wanted state; done is called after each file changed.
	Convert(ctx context.Context, encrypt bool, done func()) error
}

// DocumentEncryptionSettings is the admin's switch. Whether a file is sealed, and with which key, is told by the file
// itself, never by the database.
type DocumentEncryptionSettings struct {
	Enabled bool
}

// Documents' encryption audit actions.
const (
	ActDocumentsEncryption   = "documents.encryption_updated"
	ActDocumentsKeyGenerated = "documents.key_generated"
)

// NewDocumentsKey returns a new random documents key: 64 hex digits.
func NewDocumentsKey() string {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err) // crypto/rand never fails on supported systems
	}
	return hex.EncodeToString(b[:])
}

// DocumentEncryptionStatus is what the Backups page shows.
type DocumentEncryptionStatus struct {
	Enabled bool
	// KeyID names the DOCUMENTS_KEY the server has ("" none), so an admin can tell it is the one in their safe.
	KeyID string
	Stats DocumentCryptStats
	// Converting: files are being encrypted or decrypted in the background now.
	Converting bool
	// LastError is the last background conversion's failure, "" when it went through.
	LastError string
}

// Problem says what needs an admin: "unknown_key" (some files cannot be read), "no_key" (the switch is on, the
// server has no key) or "".
func (s DocumentEncryptionStatus) Problem() string {
	switch {
	case s.Stats.UnknownKey > 0:
		return "unknown_key"
	case s.Enabled && s.KeyID == "":
		return "no_key"
	}
	return ""
}

// Pending is how many readable files are not yet as the switch wants them.
func (s DocumentEncryptionStatus) Pending() int {
	if s.Enabled && s.KeyID != "" {
		return s.Stats.Plain + s.Stats.OldKey
	}
	if !s.Enabled {
		return s.Stats.Sealed + s.Stats.OldKey
	}
	return 0
}

// DocumentEncryptionService keeps the stored files encrypted, or not, as the admin's switch says: new files at once,
// existing ones by a background conversion that a restart resumes.
type DocumentEncryptionService struct {
	R      Repos
	Now    func() time.Time
	Cipher DocumentCipher
	Log    *slog.Logger

	once    sync.Once
	kick    chan struct{}
	mu      sync.Mutex
	running bool
	lastErr string
}

func (s *DocumentEncryptionService) init() { s.once.Do(func() { s.kick = make(chan struct{}, 1) }) }

func (s *DocumentEncryptionService) log() *slog.Logger {
	if s.Log == nil {
		return slog.Default()
	}
	return s.Log
}

// Apply reads the switch and sets the encryption of new files; Run then converts the existing ones. Called on start.
func (s *DocumentEncryptionService) Apply(ctx context.Context) error {
	if s.Cipher == nil {
		return nil
	}
	set, err := s.R.Backups.DocumentEncryption(ctx)
	if err != nil {
		return err
	}
	s.Cipher.SetEncrypt(set.Enabled)
	if set.Enabled && s.Cipher.KeyID() == "" {
		s.log().Error("documents encryption is on, but DOCUMENTS_KEY is not set: new documents are stored unencrypted " +
			"and encrypted ones cannot be read; set the key from your safe")
	}
	s.Kick()
	return nil
}

// Kick asks the background conversion to run.
func (s *DocumentEncryptionService) Kick() {
	s.init()
	select {
	case s.kick <- struct{}{}:
	default:
	}
}

// docConvertRetry is how long a failed conversion waits before it is tried again.
const docConvertRetry = 10 * time.Minute

// Run converts the files whenever kicked, until ctx ends.
func (s *DocumentEncryptionService) Run(ctx context.Context) {
	if s.Cipher == nil {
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
		if err := s.convert(ctx); err != nil && ctx.Err() == nil {
			s.log().Warn("documents encryption: conversion stopped, will try again", "err", err)
			retry = time.After(docConvertRetry)
		}
	}
}

func (s *DocumentEncryptionService) convert(ctx context.Context) error {
	set, err := s.R.Backups.DocumentEncryption(ctx)
	if err != nil {
		return err
	}
	encrypt := set.Enabled
	if encrypt && s.Cipher.KeyID() == "" {
		return nil // nothing to encrypt with; Status shows it
	}
	s.mu.Lock()
	s.running = true
	s.mu.Unlock()
	n := 0
	err = s.Cipher.Convert(ctx, encrypt, func() { n++ })
	s.mu.Lock()
	s.running = false
	s.lastErr = ""
	if err != nil {
		s.lastErr = err.Error()
	}
	s.mu.Unlock()
	if n > 0 {
		s.log().Info("documents encryption: files converted", "encrypt", encrypt, "files", n)
	}
	return err
}

// Status returns the switch, the key's id and how the files are kept now.
func (s *DocumentEncryptionService) Status(ctx context.Context) (DocumentEncryptionStatus, error) {
	var st DocumentEncryptionStatus
	if s == nil || s.Cipher == nil {
		return st, nil
	}
	set, err := s.R.Backups.DocumentEncryption(ctx)
	if err != nil {
		return st, err
	}
	st.Enabled, st.KeyID = set.Enabled, s.Cipher.KeyID()
	if st.Stats, err = s.Cipher.EncryptionStats(ctx); err != nil {
		return st, err
	}
	s.mu.Lock()
	st.Converting, st.LastError = s.running, s.lastErr
	s.mu.Unlock()
	return st, nil
}

// SetEnabled turns the encryption of stored files on or off; the files follow in the background. Turning it on needs
// DOCUMENTS_KEY (documentsKey: missing).
func (s *DocumentEncryptionService) SetEnabled(ctx context.Context, on bool, a Actor) error {
	if s.Cipher == nil {
		return ErrNotFound
	}
	if on && s.Cipher.KeyID() == "" {
		return &ValidationError{Fields: map[string]string{"documentsKey": "missing"}}
	}
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.R.Backups.SaveDocumentEncryption(ctx, DocumentEncryptionSettings{Enabled: on}); err != nil {
			return err
		}
		return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: ActDocumentsEncryption,
			Target: BackupTarget, Details: a.AuditDetails(map[string]any{"enabled": on, "keyId": s.Cipher.KeyID()}), IP: a.IP})
	})
	if err != nil {
		return err
	}
	s.Cipher.SetEncrypt(on)
	s.Kick()
	return nil
}

// GenerateKey returns a new documents key for the admin to keep in their safe and set as DOCUMENTS_KEY. The server
// keeps no copy: it is shown once. The audit log records that one was made, never the key.
func (s *DocumentEncryptionService) GenerateKey(ctx context.Context, a Actor) (string, error) {
	key := NewDocumentsKey()
	err := s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, Action: ActDocumentsKeyGenerated,
		Target: BackupTarget, Details: a.AuditDetails(nil), IP: a.IP})
	return key, err
}
