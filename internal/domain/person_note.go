package domain

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Staff notes: one free text per person ("don't call after 9 pm", "can weld") that only the holders of people.notes
// read and write. The note is kept apart from the person's record: no user listing, card, cabinet, module event,
// MCP tool or report carries it, and the audit says that it changed, never what it says. People search finds a
// person by it for a viewer with people.notes. Erasing the person deletes it.

// ActUserNoteChanged is the audit action of a changed (or cleared) staff note.
const ActUserNoteChanged = "user.note_changed"

// MaxPersonNoteLen bounds a note, in characters.
const MaxPersonNoteLen = 4000

// PersonNote is the staff note about a person. A person without one has the zero note (empty Body, no UpdatedAt).
type PersonNote struct {
	UserID    int64
	Body      string
	UpdatedBy *int64
	UpdatedAt time.Time
}

// PersonNoteRepo stores staff notes.
type PersonNoteRepo interface {
	// Get returns the note about the person, or ErrNotFound when there is none.
	Get(ctx context.Context, userID int64) (PersonNote, error)
	// Set writes the note; search is what people search matches it by.
	Set(ctx context.Context, n PersonNote, search string) error
	// Delete removes the note about the person, if any.
	Delete(ctx context.Context, userID int64) error
}

// Note returns the staff note about the person (the zero note when there is none).
func (s *UserService) Note(ctx context.Context, userID int64) (PersonNote, error) {
	if _, err := s.R.Users.Get(ctx, userID); err != nil {
		return PersonNote{}, err
	}
	n, err := s.R.PersonNotes.Get(ctx, userID)
	if errors.Is(err, ErrNotFound) {
		return PersonNote{UserID: userID}, nil
	}
	return n, err
}

// SetNote replaces the staff note about the person; an empty text deletes it. An erased person gets no note.
func (s *UserService) SetNote(ctx context.Context, userID int64, body string, actor Actor) (PersonNote, error) {
	body = strings.TrimSpace(strings.ReplaceAll(body, "\r\n", "\n"))
	if utf8.RuneCountInString(body) > MaxPersonNoteLen {
		return PersonNote{}, &ValidationError{Fields: map[string]string{"body": "too_long"}}
	}
	var out PersonNote
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		u, err := s.R.Users.Get(ctx, userID)
		if err != nil {
			return err
		}
		if u.ErasedAt != nil {
			return ErrConflict
		}
		old, err := s.R.PersonNotes.Get(ctx, userID)
		if err != nil && !errors.Is(err, ErrNotFound) {
			return err
		}
		if old.Body == body {
			out = old
			if errors.Is(err, ErrNotFound) {
				out = PersonNote{UserID: userID}
			}
			return nil
		}
		if body == "" {
			if err := s.R.PersonNotes.Delete(ctx, userID); err != nil {
				return err
			}
			out = PersonNote{UserID: userID}
		} else {
			out = PersonNote{UserID: userID, Body: body, UpdatedBy: actor.UserID, UpdatedAt: s.Now()}
			if err := s.R.PersonNotes.Set(ctx, out, NormSearch(body)); err != nil {
				return err
			}
		}
		// Only that it changed: the audit is read by people without people.notes.
		return s.audit(ctx, actor, ActUserNoteChanged, UserTarget(userID), actor.AuditDetails(nil))
	})
	return out, err
}

// eraseNote deletes the staff note about an erased person.
func (s *UserService) eraseNote(ctx context.Context, userID int64) error {
	if s.R.PersonNotes == nil {
		return nil
	}
	return s.R.PersonNotes.Delete(ctx, userID)
}
