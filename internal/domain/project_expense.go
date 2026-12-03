package domain

import (
	"context"
	"fmt"
	"strconv"
	"time"
)

// ExpenseState is whether an expense counts: live, or deleted with a reason (kept for history).
type ExpenseState string

// Expense states.
const (
	ExpenseLive    ExpenseState = "live"
	ExpenseDeleted ExpenseState = "deleted"
)

// Expense is money a project spent (§7): what, how much, when, on which stage (the hidden stage of a project
// without stages). Amount is in minor units; Day is "YYYY-MM-DD".
type Expense struct {
	ID        int64
	ProjectID int64
	StageID   int64
	What      string
	Amount    int64
	Day       string
	State     ExpenseState
	Reason    string // why it was deleted
	CreatedBy *int64
	UpdatedBy *int64
	DeletedBy *int64
	CreatedAt time.Time
	UpdatedAt time.Time
	DeletedAt *time.Time
	// Files are its receipts (filled by the service, not stored on the row): live ones, oldest first.
	Files []ProjectFile
}

// ExpenseSnapshot is an expense's fields as one version of its history keeps them.
type ExpenseSnapshot struct {
	StageID int64        `json:"stageId"`
	What    string       `json:"what"`
	Amount  int64        `json:"amount"`
	Day     string       `json:"day"`
	State   ExpenseState `json:"state"`
	FileIDs []int64      `json:"fileIds"`
}

// Snapshot returns the expense's fields for its history.
func (e Expense) Snapshot() ExpenseSnapshot {
	ids := []int64{}
	for _, f := range e.Files {
		ids = append(ids, f.ID)
	}
	return ExpenseSnapshot{StageID: e.StageID, What: e.What, Amount: e.Amount, Day: e.Day, State: e.State, FileIDs: ids}
}

// ExpenseEvent is one version of an expense: what happened, who did it, when and why.
type ExpenseEvent struct {
	ID        int64
	ExpenseID int64
	At        time.Time
	By        *int64
	Action    string // the audit action without its "expense." prefix
	Snapshot  ExpenseSnapshot
	Reason    string
}

// ProjectFile is a file of the projects module: a receipt of an expense or a photo / act of a stage's closing
// (exactly one of ExpenseID and StageID). Its bytes are in the document store; it is backed up once, encrypted,
// like Property's documents (design §7).
type ProjectFile struct {
	ID           int64
	ProjectID    int64
	ExpenseID    *int64
	StageID      *int64
	FileName     string
	ContentType  string
	Size         int64
	SHA256       string
	StoredName   string
	UploadedBy   *int64
	UploadedAt   time.Time
	DeletedBy    *int64
	DeletedAt    *time.Time
	DeleteReason string
	BackupName   string
	BackupDest   string
	BackedUpAt   *time.Time
}

// Deleted reports whether the file was deleted.
func (f ProjectFile) Deleted() bool { return f.DeletedAt != nil }

// Ext is the file extension of the file's type.
func (f ProjectFile) Ext() string { return documentExt[f.ContentType] }

// Document is the file as the document backup and restore see it.
func (f ProjectFile) Document() Document {
	return Document{ID: f.ID, FileName: f.FileName, ContentType: f.ContentType, Size: f.Size, SHA256: f.SHA256, StoredName: f.StoredName,
		BackupName: f.BackupName, BackupDest: f.BackupDest, BackedUpAt: f.BackedUpAt}
}

// StoredProjectFileName is a project file's name in the document store: "p<id>-<sha256[:16]>.<ext>".
func StoredProjectFileName(f ProjectFile) string {
	return "p" + strconv.FormatInt(f.ID, 10) + "-" + f.SHA256[:16] + "." + f.Ext()
}

// ProjectFileBackupName is the name of a project file's encrypted copy: "homelander-pfile-<id>-<sha256[:16]>.<ext>.age".
func ProjectFileBackupName(d Document) string {
	return "homelander-pfile-" + strconv.FormatInt(d.ID, 10) + "-" + d.SHA256[:16] + "." + d.Ext() + ".age"
}

// FileBackupQueue is a kind of stored file that is backed up once, encrypted: Property's documents and the
// projects' files. The backup sees each file as a Document.
type FileBackupQueue interface {
	// PendingBackups returns live files without a backup whose next try is due, oldest first.
	PendingBackups(ctx context.Context, now time.Time, limit int) ([]Document, error)
	BackupDone(ctx context.Context, id int64, dest, name string, at time.Time) error
	// BackupFailed records why a file is not backed up yet and when to try again; counts adds an attempt.
	BackupFailed(ctx context.Context, id int64, msg string, next time.Time, counts bool) error
	BackupStats(ctx context.Context) (DocumentBackupStats, error)
}

// ExpenseRepo stores expenses, their history and the projects module's files.
type ExpenseRepo interface {
	// Create inserts e and sets its ID.
	Create(ctx context.Context, e *Expense) error
	Update(ctx context.Context, e *Expense) error
	Get(ctx context.Context, id int64) (Expense, error)
	// List returns a project's expenses, latest day first; deleted ones only when asked.
	List(ctx context.Context, projectID int64, withDeleted bool) ([]Expense, error)
	AddEvent(ctx context.Context, e *ExpenseEvent) error
	// Events returns an expense's history, oldest first.
	Events(ctx context.Context, expenseID int64) ([]ExpenseEvent, error)
	// Spent returns the live expenses' total of each stage of a project, by stage id.
	Spent(ctx context.Context, projectID int64) (map[int64]int64, error)
	// StageInUse reports whether a stage has live expenses.
	StageInUse(ctx context.Context, stageID int64) (bool, error)

	// CreateFile inserts f and sets its ID.
	CreateFile(ctx context.Context, f *ProjectFile) error
	SetFileStoredName(ctx context.Context, id int64, name string) error
	File(ctx context.Context, id int64) (ProjectFile, error)
	// Files returns a project's live files, oldest first.
	Files(ctx context.Context, projectID int64) ([]ProjectFile, error)
	MarkFileDeleted(ctx context.Context, id int64, by *int64, at time.Time, reason string) error
	// AllFiles returns every live file of every project, as documents, for a restore.
	AllFiles(ctx context.Context) ([]Document, error)
	FileBackupQueue
}

// Expense, closing, file and export audit actions (§12).
const (
	ActExpenseCreated     = "expense.created"
	ActExpenseUpdated     = "expense.updated"
	ActExpenseDeleted     = "expense.deleted"
	ActStageClosed        = "stage.closed"
	ActProjectFileAdded   = "project.file_uploaded"
	ActProjectFileDeleted = "project.file_deleted"
	ActProjectExported    = "project.exported"
)

// ErrExpensesOff says the project does not keep expenses (§4.3): its expenses are hidden and unchanged.
var ErrExpensesOff = fmt.Errorf("expenses_off: %w", ErrConflict)

// ErrProjectHasExpenses says a project with live expenses is not deleted: cancel it instead.
var ErrProjectHasExpenses = fmt.Errorf("project_has_expenses: %w", ErrConflict)

// expensesOn returns ErrExpensesOff unless p keeps expenses.
func expensesOn(p Project) error {
	if !p.ExpensesOn {
		return ErrExpensesOff
	}
	return nil
}
