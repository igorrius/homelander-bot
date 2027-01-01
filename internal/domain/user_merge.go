package domain

import (
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/storage"
)

// Merging duplicate accounts (#497): a person registered twice (two phones, two messenger accounts) and their
// premises, ownership records and roles are split between two accounts. An admin merges the duplicate into the
// primary one: what the person has or is moves to the primary, which keeps its one phone and one messenger account per
// kind; the duplicate is closed for good and points at the primary. Its phone is kept in the audit entry; its
// messenger account moves only where the primary has none of that kind, otherwise it is unlinked. Who did what
// (created_by and the like, the audit log) stays with the duplicate: recorded facts are not rewritten. The modules
// hear bus:user.merged {from, into} and move what they keep; the duplicate is not "deactivated", so a module that
// takes closed accounts out of the groups leaves the person in them. There is no undo; the preview is the same
// merge, rolled back.

// UserMergedTopic is the core event (bus:user.merged) of a duplicate account merged into another: payload
// {from, into}. Modules move what they keep about from to into.
const UserMergedTopic = "user.merged"

// ActUserMerged is the audit action of a merge; its target is the duplicate.
const ActUserMerged = "user.merged"

// MergeMoves counts what a merge moved to the primary account, and what stayed with the duplicate because the
// primary already had it (…Kept).
type MergeMoves struct {
	Residencies     int  `json:"residencies"`
	ResidenciesKept int  `json:"residenciesKept"`
	Roles           int  `json:"roles"`
	RolesKept       int  `json:"rolesKept"`
	Labels          int  `json:"labels"`
	Owners          int  `json:"owners"`
	POAs            int  `json:"poas"`
	Vehicles        int  `json:"vehicles"`
	VehiclesKept    int  `json:"vehiclesKept"`
	Pets            int  `json:"pets"`
	Requests        int  `json:"requests"`
	RequestFollows  int  `json:"requestFollows"`
	RequestAssigned int  `json:"requestAssigned"`
	ProjectTeam     int  `json:"projectTeam"`
	FieldValues     int  `json:"fieldValues"`
	FieldValuesKept int  `json:"fieldValuesKept"`
	SignIdentity    bool `json:"signIdentity"`
	// Ballots moved in open person polls; BallotsDropped were second ballots (the primary had voted too), taken out
	// with a poll change recording them. The same for the responses of open questionnaires.
	Ballots          int `json:"ballots"`
	BallotsDropped   int `json:"ballotsDropped"`
	Responses        int `json:"responses"`
	ResponsesDropped int `json:"responsesDropped"`
}

// UserMerger moves the person's records from one account to another, in the caller's transaction.
type UserMerger interface {
	MergeRecords(ctx context.Context, from, into int64) (MergeMoves, error)
}

// MergePerson is one side of a merge, as the preview shows it.
type MergePerson struct {
	ID     int64      `json:"id"`
	Name   string     `json:"name"`
	Phone  string     `json:"phone"`
	Status UserStatus `json:"status"`
}

// Channel outcomes of a merge, per messenger kind.
const (
	MergeChannelMoved    = "moved"
	MergeChannelUnlinked = "unlinked"
)

// MergeReport is what a merge did, or would do (the preview).
type MergeReport struct {
	From  MergePerson `json:"from"`
	Into  MergePerson `json:"into"`
	Moves MergeMoves  `json:"moves"`
	// Channels is what happened to each of the duplicate's messenger accounts, by kind: moved or unlinked.
	Channels map[string]string `json:"channels"`
	// Note: the duplicate's staff note was added to the primary's; NoteKept: it was too long to add and stayed.
	Note     bool `json:"note"`
	NoteKept bool `json:"noteKept"`
}

// MergePreview says what merging from into into would do, without doing it: the same merge, rolled back.
func (s *UserService) MergePreview(ctx context.Context, from, into int64, actor Actor) (MergeReport, error) {
	dry, ok := s.R.Tx.(storage.DryRunner)
	if !ok {
		return MergeReport{}, errors.New("merge preview: the store can't roll back")
	}
	var rep MergeReport
	err := dry.DryRun(ctx, func(ctx context.Context) error {
		var err error
		rep, err = s.merge(ctx, from, into, actor)
		return err
	})
	return rep, err
}

// Merge merges the duplicate account from into the primary into (see the top of this file).
func (s *UserService) Merge(ctx context.Context, from, into int64, actor Actor) (MergeReport, error) {
	var rep MergeReport
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		rep, err = s.merge(ctx, from, into, actor)
		return err
	})
	return rep, err
}

func mergePerson(u User) MergePerson {
	return MergePerson{ID: u.ID, Name: strings.TrimSpace(u.FirstName + " " + u.LastName), Phone: u.Phone, Status: u.Status}
}

// mergeable refuses a side that can't take part: gone (erased, merged) or the first admin.
func mergeable(u User, field string) error {
	switch {
	case u.ErasedAt != nil || u.MergedInto != nil:
		return &ValidationError{Fields: map[string]string{field: "closed"}}
	case u.Source == SourceBootstrap && field == "from":
		return ErrFirstAdmin
	}
	return nil
}

func (s *UserService) merge(ctx context.Context, from, into int64, actor Actor) (MergeReport, error) {
	if s.R.Merger == nil {
		return MergeReport{}, errors.New("merge: no store")
	}
	if from == into {
		return MergeReport{}, &ValidationError{Fields: map[string]string{"into": "same"}}
	}
	dup, err := s.R.Users.Get(ctx, from)
	if err != nil {
		return MergeReport{}, err
	}
	prim, err := s.R.Users.Get(ctx, into)
	if errors.Is(err, ErrNotFound) {
		return MergeReport{}, &ValidationError{Fields: map[string]string{"into": "not_found"}}
	}
	if err != nil {
		return MergeReport{}, err
	}
	if err := mergeable(dup, "from"); err != nil {
		return MergeReport{}, err
	}
	if err := mergeable(prim, "into"); err != nil {
		return MergeReport{}, err
	}
	for _, u := range []User{dup, prim} {
		if err := s.guardTarget(ctx, actor, u); err != nil {
			return MergeReport{}, err
		}
	}
	// The duplicate's roles go to the primary: that is giving roles (roles.assign). Administrator is never given by a
	// merge: give it to the primary first.
	if err := s.mayStripRoles(ctx, actor, dup); err != nil {
		return MergeReport{}, err
	}
	if dup.IsAdministrator() && !prim.IsAdministrator() {
		return MergeReport{}, &ValidationError{Fields: map[string]string{"from": "administrator"}}
	}
	if err := s.signConflict(ctx, from, into); err != nil {
		return MergeReport{}, err
	}
	rep := MergeReport{From: mergePerson(dup), Into: mergePerson(prim), Channels: map[string]string{}}
	// Menus are queued while the duplicate's messenger accounts are still there: the queue keeps the chat.
	if err := queueMenus(ctx, s.R, from, into); err != nil {
		return MergeReport{}, err
	}
	if rep.Moves, err = s.R.Merger.MergeRecords(ctx, from, into); err != nil {
		return MergeReport{}, err
	}
	if err := s.mergeChannels(ctx, from, into, rep.Channels); err != nil {
		return MergeReport{}, err
	}
	if rep.Note, rep.NoteKept, err = s.mergeNotes(ctx, from, into, actor); err != nil {
		return MergeReport{}, err
	}
	if rep.Moves.Residencies+rep.Moves.ResidenciesKept > 0 {
		if err := SyncStatusLabels(ctx, s.R, s.Now, s.defaultLocale(ctx), actor); err != nil {
			return MergeReport{}, err
		}
	}
	// Close the duplicate: blocked, its sessions and agents gone, its phone freed (kept in the audit entry).
	dup, err = s.R.Users.Get(ctx, from) // roles and residency as they are now
	if err != nil {
		return MergeReport{}, err
	}
	if err := s.closeAccount(ctx, &dup, actor, ActUserMerged); err != nil {
		return MergeReport{}, err
	}
	now := s.Now()
	dup.Phone, dup.IsMCP, dup.HasResidency = ErasedPhone(from), false, false
	dup.EraseRequestedAt, dup.MovedOutAt, dup.AccessEndedAt = nil, nil, nil
	dup.MergedInto, dup.MergedAt = &into, &now
	if err := s.R.Users.Update(ctx, &dup); err != nil {
		return MergeReport{}, err
	}
	details := map[string]any{"into": into, "phone": rep.From.Phone, "moves": rep.Moves, "channels": rep.Channels,
		"note": rep.Note}
	if err := s.audit(ctx, actor, ActUserMerged, UserTarget(from), details); err != nil {
		return MergeReport{}, err
	}
	if err := s.audit(ctx, actor, ActUserMerged, UserTarget(into), map[string]any{"from": from}); err != nil {
		return MergeReport{}, err
	}
	if s.Events != nil {
		events, payload := s.Events, map[string]any{"from": from, "into": into}
		storage.AfterCommitCtx(ctx, func(ctx context.Context) { events(context.WithoutCancel(ctx), UserMergedTopic, payload) })
	}
	return rep, nil
}

// signConflict refuses to merge two accounts that both have a confirmed signing identity: they belong to two
// taxpayers, so they are two people.
func (s *UserService) signConflict(ctx context.Context, from, into int64) error {
	if s.R.Signatures == nil {
		return nil
	}
	a, err := s.R.Signatures.Identity(ctx, from)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	b, err := s.R.Signatures.Identity(ctx, into)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if a.TaxHash != b.TaxHash {
		return &ValidationError{Fields: map[string]string{"from": "two_signers"}}
	}
	return nil
}

// mergeChannels moves each of the duplicate's messenger accounts to the primary when it has none of that kind, and
// unlinks it otherwise; out records which.
func (s *UserService) mergeChannels(ctx context.Context, from, into int64, out map[string]string) error {
	mine, err := s.R.Channels.ListByUser(ctx, into)
	if err != nil {
		return err
	}
	theirs, err := s.R.Channels.ListByUser(ctx, from)
	if err != nil {
		return err
	}
	for _, c := range theirs {
		if err := s.R.Channels.Delete(ctx, c.ID); err != nil {
			return err
		}
		if slices.ContainsFunc(mine, func(m Channel) bool { return m.Type == c.Type }) {
			out[c.Type] = MergeChannelUnlinked
			continue
		}
		moved := Channel{UserID: into, Type: c.Type, ExternalID: c.ExternalID, ChatID: c.ChatID, Username: c.Username}
		if err := s.R.Channels.Create(ctx, &moved); err != nil {
			return err
		}
		out[c.Type] = MergeChannelMoved
	}
	return nil
}

// mergeNotes adds the duplicate's staff note to the primary's. When both would not fit in one note, the duplicate
// keeps its own (kept).
func (s *UserService) mergeNotes(ctx context.Context, from, into int64, actor Actor) (moved, kept bool, err error) {
	if s.R.PersonNotes == nil {
		return false, false, nil
	}
	theirs, err := s.R.PersonNotes.Get(ctx, from)
	if errors.Is(err, ErrNotFound) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	body := theirs.Body
	mine, err := s.R.PersonNotes.Get(ctx, into)
	switch {
	case err == nil:
		body = mine.Body + "\n\n" + theirs.Body
	case !errors.Is(err, ErrNotFound):
		return false, false, err
	}
	if utf8.RuneCountInString(body) > MaxPersonNoteLen {
		return false, true, nil
	}
	n := PersonNote{UserID: into, Body: body, UpdatedBy: actor.UserID, UpdatedAt: s.Now()}
	if err := s.R.PersonNotes.Set(ctx, n, NormSearch(body)); err != nil {
		return false, false, err
	}
	return true, false, s.R.PersonNotes.Delete(ctx, from)
}
