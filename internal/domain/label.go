package domain

import (
	"context"
	"time"
)

// Label is an admin-defined tag; whoever sends writes to a label, and the
// system delivers to every accepted place and active user carrying it.
type Label struct {
	ID                   int64
	Name, Description    string
	CreatedAt, UpdatedAt time.Time
	// StatusID is set on a label the system keeps for a residency status: it
	// hangs on exactly the people with a residency of that status, and its
	// name follows the status. Admins hang it on chats and topics freely.
	StatusID *int64
	// RoleID is set on a label the system keeps for a role: it hangs on exactly the role's active holders, and its
	// name follows the role (see SyncRoleLabels). It grants nothing.
	RoleID *int64
}

// Managed says whether the system keeps the label's people and name.
func (l Label) Managed() bool { return l.StatusID != nil || l.RoleID != nil }

// Label target types.
const (
	TargetChat  = "chat"
	TargetTopic = "chat_topic"
	TargetUser  = "user" // the user's own messenger account, see Notifier.target
)

// LabelTarget is something a label hangs on.
type LabelTarget struct {
	Type string
	ID   int64
}

// LabelRepo stores labels and where they hang.
type LabelRepo interface {
	// Create inserts l; ErrConflict when a label with the same case-folded name exists.
	Create(ctx context.Context, l *Label) error
	Update(ctx context.Context, l *Label) error
	Get(ctx context.Context, id int64) (Label, error)
	List(ctx context.Context) ([]Label, error)
	Delete(ctx context.Context, id int64) error
	Targets(ctx context.Context, labelID int64) ([]LabelTarget, error)
	LabelsOf(ctx context.Context, t LabelTarget) ([]int64, error)
	SetLabelsOf(ctx context.Context, t LabelTarget, labelIDs []int64) error
	// Retarget moves every binding of from to to, without duplicates.
	Retarget(ctx context.Context, from, to LabelTarget) error
	DeleteTarget(ctx context.Context, t LabelTarget) error
	// Bind hangs a label on a target (no-op when it hangs there); Unbind takes it off.
	Bind(ctx context.Context, labelID int64, t LabelTarget) error
	Unbind(ctx context.Context, labelID int64, t LabelTarget) error
}
