package domain

import (
	"context"
	"strconv"
	"time"
)

// RequestsCode is the requests module: residents, admins and a dispatcher file requests ("the pipe leaks in flat
// 478"), and a team moves each one through a process (spec 2026-12-15 requests and dispatch, epic #445).
const RequestsCode = "requests"

// Limits of the requests module.
const (
	MaxRequestTitle       = 120
	MaxRequestText        = 4000
	MaxRequestCategories  = 50
	MaxRequestUrgencies   = 10
	MaxRequestNameLen     = 60
	MaxRequestFilesPerAdd = 10
	// MaxResidentRequestsDay is how many requests one resident files in 24 hours.
	MaxResidentRequestsDay = 10
	// requestOrphanFileAge is how long an upload waits for an entry to take it before it is deleted.
	requestOrphanFileAge = 24 * time.Hour
)

// Where a request is: one premise, an entrance (a section), a house, or the whole community (a yard, a roof).
const (
	RequestScopePremise   = "premise"
	RequestScopeEntrance  = "entrance"
	RequestScopeHouse     = "house"
	RequestScopeCommunity = "community"
)

// How a request came in.
const (
	RequestSourceCabinet    = "cabinet"
	RequestSourceBot        = "bot"
	RequestSourcePanel      = "panel"
	RequestSourceDispatcher = "dispatcher"
	RequestSourceMCP        = "mcp"
)

// Kinds of timeline entries.
const (
	EntryComment    = "comment"
	EntryTransition = "transition"
	EntryAssignment = "assignment"
	EntrySystem     = "system"
	EntryFollow     = "follow"
	// EntryField: a step set a value (a number, a choice, a checkbox, a date, the urgency); Data names the field.
	EntryField = "field"
	// EntryApproval: a vote on an edge that needs approvals; Data {edge, vote: approve|reject}.
	EntryApproval = "approval"
)

// RequestUrgencyColors are the colours an urgency may take; the panel draws them.
var RequestUrgencyColors = []string{"gray", "blue", "green", "yellow", "orange", "red"}

// RequestCategoryIcons are the icons a category may take; the panel and the cabinet draw them.
var RequestCategoryIcons = []string{"wrench", "droplet", "bolt", "elevator", "flame", "trash", "broom", "key", "tree",
	"door", "camera", "wifi", "car", "building", "alert", "other"}

// RequestCategory is a kind of request ("Plumbing", "Lifts"): its process and the team whose holders see and work
// its requests.
type RequestCategory struct {
	ID               int64
	Name             string
	Icon             string
	DefaultUrgencyID *int64
	// ResidentsMayFile: residents choose the category themselves; otherwise only staff file it.
	ResidentsMayFile bool
	// Process is the key of the process its requests run on; new requests take its latest published version.
	Process string
	// TeamRoleIDs are the roles whose holders with requests.work see and work its requests.
	TeamRoleIDs []int64
	// Distribution is who hands out its new requests (RequestDist*): the dispatcher assigns, the team takes them
	// itself ("Take it"), or both.
	Distribution string
	// NotifyLabelID, when set, also posts its new requests to a label (a team's group chat and the people given
	// it); a label only routes the message, taking a request still needs the team's role.
	NotifyLabelID *int64
	Position      int
	Archived      bool
}

// How a category hands out its new requests.
const (
	// RequestDistDispatcher: the dispatchers hear of new requests and assign them.
	RequestDistDispatcher = "dispatcher"
	// RequestDistTeam: the category's team hears of new requests and one of them takes each.
	RequestDistTeam = "team"
	// RequestDistBoth: both hear; the team may take a request, the dispatcher may assign it.
	RequestDistBoth = "both"
)

// TeamTakes says whether the category's team may take its new requests themselves.
func (c RequestCategory) TeamTakes() bool {
	return c.Distribution == RequestDistTeam || c.Distribution == RequestDistBoth
}

// RequestUrgency is how urgent a request is ("Emergency", "Normal"); the community sets its own list.
type RequestUrgency struct {
	ID       int64
	Name     string
	Color    string
	Position int
	Archived bool
}

// Request is one request. Its state is the node of its process it stands on; the timeline (RequestEntry) is its
// whole history and the state is always the last transition's target.
type Request struct {
	ID         int64
	Number     int64
	Title      string
	CategoryID int64
	UrgencyID  int64
	// Scope says which of PremiseID, EntranceID and HouseID is set; the others are derived when read.
	Scope      string
	PremiseID  *int64
	EntranceID *int64
	HouseID    *int64
	// PlaceText is a spot in words ("roof", "near the barrier").
	PlaceText string
	// AuthorUserID filed it; nil for a module or a rule (AuthorModule).
	AuthorUserID *int64
	AuthorModule string
	// OnBehalfUserID is the resident a staff member filed it for; CallerName and CallerPhone describe a caller who
	// is not in the system. Only the team sees them.
	OnBehalfUserID *int64
	CallerName     string
	CallerPhone    string
	Source         string
	Process        string
	// ProcessVersion is the published version of the process the request runs on (spec §6.4).
	ProcessVersion int
	// Fields are the values set on its steps (a number, a choice, a checkbox), by field key; later steps' conditions
	// read them. Texts and files are in the timeline only.
	Fields    map[string]string
	State     string
	Assignees []int64
	CreatedAt time.Time
	UpdatedAt time.Time
	ClosedAt  *time.Time
	// DuplicateOf is the main request this one was merged into (spec: duplicates); while set, it is closed and its
	// people hear the main request's public news. Duplicates counts the requests merged into this one (read only).
	DuplicateOf *int64
	Duplicates  int
	// ProjectID is the project the request is done in (#459), ProjectStageID the stage of it, if one: the project
	// leads the request. A closed request keeps them as a record of where it was done.
	ProjectID      *int64
	ProjectStageID *int64
}

// RequestEntry is one line of a request's timeline: a comment, a transition, an assignment or a system note. Public
// entries reach the resident; the others are the team's closed part.
type RequestEntry struct {
	ID           int64
	RequestID    int64
	Kind         string
	Public       bool
	AuthorUserID *int64
	AuthorModule string
	Text         string
	// Data holds the kind's details: {from, to, edge, manual} for a transition, {assignees} for an assignment.
	Data      map[string]any
	Files     []RequestFile
	CreatedAt time.Time
	// ErasedAt: the author's data was erased; the text and files are gone, the line stays.
	ErasedAt *time.Time
}

// RequestFile is a photo or PDF on a request's timeline. It is uploaded first (RequestID nil) and attached when the
// entry that names it is saved; an upload nobody attaches within a day is deleted. Its bytes are in the document
// store as r<id>-<sha256[:16]>.<ext>, backed up once, encrypted, like the other documents.
type RequestFile struct {
	ID          int64
	RequestID   *int64
	EntryID     *int64
	FileName    string
	ContentType string
	Size        int64
	SHA256      string
	StoredName  string
	UploadedBy  *int64
	UploadedAt  time.Time
	DeletedAt   *time.Time
	BackupName  string
	BackupDest  string
	BackedUpAt  *time.Time
}

// Ext is the file extension of the file's type.
func (f RequestFile) Ext() string { return documentExt[f.ContentType] }

// Document is the file as the document backup and restore see it.
func (f RequestFile) Document() Document {
	return Document{ID: f.ID, FileName: f.FileName, ContentType: f.ContentType, Size: f.Size, SHA256: f.SHA256,
		StoredName: f.StoredName, BackupName: f.BackupName, BackupDest: f.BackupDest, BackedUpAt: f.BackedUpAt}
}

// StoredRequestFileName is a request file's name in the document store: "r<id>-<sha256[:16]>.<ext>".
func StoredRequestFileName(f RequestFile) string {
	return "r" + strconv.FormatInt(f.ID, 10) + "-" + f.SHA256[:16] + "." + f.Ext()
}

// RequestFileBackupName is the name of a request file's encrypted copy: "homelander-rfile-<id>-<sha256[:16]>.<ext>.age".
func RequestFileBackupName(d Document) string {
	return "homelander-rfile-" + strconv.FormatInt(d.ID, 10) + "-" + d.SHA256[:16] + "." + d.Ext() + ".age"
}

// RequestQuery filters requests. Visible narrows to what one person may see; nil is everything (a dispatcher).
type RequestQuery struct {
	Visible *RequestVisibility
	Open    *bool // true: not closed; false: closed
	State   string
	// States keeps requests standing on any of these nodes.
	States     []string
	CategoryID int64
	UrgencyID  int64
	AssigneeID int64
	// EntranceID keeps requests of that entrance and of premises in it.
	EntranceID int64
	// HideDuplicates leaves out requests merged into another (the board shows the main one); DuplicateOf keeps only
	// those merged into that request.
	HideDuplicates bool
	DuplicateOf    int64
	// Process keeps the requests of that process.
	Process string
	// ProjectID keeps the requests done in that project; ProjectStageID those linked to that stage of it.
	ProjectID      int64
	ProjectStageID int64
	// Q matches the number or the title.
	Q      string
	Limit  int
	Offset int
}

// RequestVisibility is "any of": the requests a person filed or was filed for, is assigned to, works by category,
// or that are about their premises, entrances, houses or the whole community.
type RequestVisibility struct {
	// ResidentOnly leaves out what the person sees as staff (assigned, by category): the cabinet's list.
	ResidentOnly bool
	UserID       int64
	CategoryIDs  []int64
	PremiseIDs   []int64
	EntranceIDs  []int64
	HouseIDs     []int64
	Community    bool
}

// RequestStats counts requests for the panel and the agent: no people, no texts.
type RequestStats struct {
	Open       int
	Closed     int
	ByState    map[string]int
	ByCategory map[int64]int
	ByUrgency  map[int64]int
	// MedianCloseHours is the median time from filing to closing of the requests closed in the last 90 days.
	MedianCloseHours float64
}

// RequestRepo stores the requests module's catalog, requests, timelines, followers and files.
type RequestRepo interface {
	FileBackupQueue
	Categories(ctx context.Context, withArchived bool) ([]RequestCategory, error)
	Category(ctx context.Context, id int64) (RequestCategory, error)
	// SaveCategory inserts (ID 0) or updates c with its team.
	SaveCategory(ctx context.Context, c *RequestCategory) error
	Urgencies(ctx context.Context, withArchived bool) ([]RequestUrgency, error)
	Urgency(ctx context.Context, id int64) (RequestUrgency, error)
	SaveUrgency(ctx context.Context, u *RequestUrgency) error

	// Create inserts r with the next number and sets its ID and Number.
	Create(ctx context.Context, r *Request) error
	Get(ctx context.Context, id int64) (Request, error)
	ByNumber(ctx context.Context, number int64) (Request, error)
	// Update writes the category, urgency, state, assignees, title and times.
	Update(ctx context.Context, r Request) error
	// List returns a page of requests, newest first, and how many match.
	List(ctx context.Context, q RequestQuery) ([]Request, int, error)
	// CountFiledSince counts the requests a person filed since t.
	CountFiledSince(ctx context.Context, userID int64, t time.Time) (int, error)
	Stats(ctx context.Context, since time.Time) (RequestStats, error)

	// AddEntry inserts e and sets its ID; files are attached separately.
	AddEntry(ctx context.Context, e *RequestEntry) error
	Entry(ctx context.Context, id int64) (RequestEntry, error)
	SetEntryPublic(ctx context.Context, id int64) error
	// Entries returns a request's timeline with its files, oldest first.
	Entries(ctx context.Context, requestID int64) ([]RequestEntry, error)
	// EraseAuthor blanks the texts of every entry a person wrote and returns their files' stored names.
	EraseAuthor(ctx context.Context, userID int64, at time.Time) ([]string, error)

	Follow(ctx context.Context, requestID, userID int64, at time.Time) error
	Unfollow(ctx context.Context, requestID, userID int64) error
	Followers(ctx context.Context, requestID int64) ([]int64, error)

	CreateFile(ctx context.Context, f *RequestFile) error
	SetFileStoredName(ctx context.Context, id int64, name string) error
	File(ctx context.Context, id int64) (RequestFile, error)
	// FileByName returns a live file by its stored name.
	FileByName(ctx context.Context, name string) (RequestFile, error)
	// AttachFile ties an upload to a request's entry.
	AttachFile(ctx context.Context, fileID, requestID, entryID int64) error
	// OrphanFiles returns the live uploads no entry took, uploaded before t.
	OrphanFiles(ctx context.Context, before time.Time) ([]RequestFile, error)
	MarkFileDeleted(ctx context.Context, id int64, at time.Time) error
	// AllFiles returns every live attached file, as documents.
	AllFiles(ctx context.Context) ([]Document, error)

	// ProcessRows returns the stored processes; ProcessRow one, ErrNotFound when it has no row.
	ProcessRows(ctx context.Context) ([]ProcessRow, error)
	ProcessRow(ctx context.Context, key string) (ProcessRow, error)
	// SaveProcessRow inserts or updates a process's name, draft and latest version.
	SaveProcessRow(ctx context.Context, row ProcessRow) error
	// DeleteProcessRow deletes a process with its versions.
	DeleteProcessRow(ctx context.Context, key string) error
	ProcessVersion(ctx context.Context, key string, version int) (Process, error)
	// ProcessVersions lists a process's published versions, oldest first.
	ProcessVersions(ctx context.Context, key string) ([]ProcessVersionInfo, error)
	AddProcessVersion(ctx context.Context, key string, version int, p Process, at time.Time, by *int64) error
	// OpenStates counts a process's open requests by version and node.
	OpenStates(ctx context.Context, key string) ([]ProcessStateCount, error)
}

// RequestTarget is the audit target of a request.
func RequestTarget(id int64) string { return "request:" + strconv.FormatInt(id, 10) }

// Requests audit actions.
const (
	ActRequestFiled          = "requests.filed"
	ActRequestCommented      = "requests.commented"
	ActRequestTransitioned   = "requests.transitioned"
	ActRequestMoved          = "requests.moved"
	ActRequestVoted          = "requests.voted"
	ActRequestAssigned       = "requests.assigned"
	ActRequestEntryPublished = "requests.entry_published"
	ActRequestCategorySaved  = "requests.category_saved"
	ActRequestUrgencySaved   = "requests.urgency_saved"
	ActRequestMerged         = "requests.merged"
	ActRequestUnmerged       = "requests.unmerged"
)

// The core events about requests, on the bus for modules: no names, phones, texts or files.
const (
	RequestCreatedTopic      = "request.created"
	RequestTransitionedTopic = "request.transitioned"
	RequestAssignedTopic     = "request.assigned"
	RequestClosedTopic       = "request.closed"
)
