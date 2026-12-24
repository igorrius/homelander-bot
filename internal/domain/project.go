package domain

import (
	"context"
	"strconv"
	"time"
)

// ProjectStatus is where a project or a stage is (§4.1): the same five for both.
type ProjectStatus string

// Project and stage statuses.
const (
	ProjectIdea        ProjectStatus = "idea"
	ProjectPreparation ProjectStatus = "preparation"
	ProjectExecution   ProjectStatus = "execution"
	ProjectDone        ProjectStatus = "done"
	ProjectCancelled   ProjectStatus = "cancelled"
)

// ProjectStatuses are the statuses in their order.
var ProjectStatuses = []ProjectStatus{ProjectIdea, ProjectPreparation, ProjectExecution, ProjectDone, ProjectCancelled}

// Valid reports whether s is one of the five statuses.
func (s ProjectStatus) Valid() bool {
	for _, x := range ProjectStatuses {
		if s == x {
			return true
		}
	}
	return false
}

// Finished reports whether s is Done or Cancelled.
func (s ProjectStatus) Finished() bool { return s == ProjectDone || s == ProjectCancelled }

// ProjectScope says which premises count for a project (§4.2).
type ProjectScope string

// Project scopes.
const (
	ScopeCommunity ProjectScope = "community"
	ScopeHouses    ProjectScope = "houses"
	ScopeEntrances ProjectScope = "entrances"
)

// Valid reports whether s is a known scope.
func (s ProjectScope) Valid() bool {
	return s == ScopeCommunity || s == ScopeHouses || s == ScopeEntrances
}

// PayWayKind is a way to pay for a project (§5.1).
type PayWayKind string

// Ways to pay.
const (
	PayJar     PayWayKind = "jar"
	PayAccount PayWayKind = "account"
	PayCash    PayWayKind = "cash"
	PayOther   PayWayKind = "other"
)

// PayWay is one way to pay: a jar has a URL, an account a recipient, IBAN and purpose,
// cash and other a free text (for cash: to whom).
type PayWay struct {
	Kind      PayWayKind `json:"kind"`
	URL       string     `json:"url,omitempty"`
	Recipient string     `json:"recipient,omitempty"`
	IBAN      string     `json:"iban,omitempty"`
	Purpose   string     `json:"purpose,omitempty"`
	Text      string     `json:"text,omitempty"`
}

// SuggestMode is how a suggested amount per premise is worked out (§5.4, step 2).
type SuggestMode string

// Suggested amount modes.
const (
	SuggestNone  SuggestMode = "none"
	SuggestEqual SuggestMode = "equal"
	SuggestArea  SuggestMode = "area"
)

// Valid reports whether m is a known mode.
func (m SuggestMode) Valid() bool { return m == SuggestNone || m == SuggestEqual || m == SuggestArea }

// Project is a piece of common work residents see in one place (§4).
type Project struct {
	ID           int64
	Title        string
	Summary      string
	Description  string
	CoverAssetID *int64
	Status       ProjectStatus
	Scope        ProjectScope
	HouseIDs     []int64 // scope "houses"
	EntranceIDs  []int64 // scope "entrances"
	PremiseTypes []PremiseType
	// PlannedStart, PlannedEnd and ActualEnd are days ("YYYY-MM-DD"); "" = not set.
	PlannedStart, PlannedEnd, ActualEnd string
	PayWays                             []PayWay
	// ShowContributors is the "open collection": residents see which premises contributed (§6).
	ShowContributors bool
	ShowExpenses     bool
	ShowOnSite       bool
	// ShowBalance: residents, the site and the chats see the balance (collected − spent). It takes effect only
	// while the module's settings allow it (ProjectSettings.BalanceAllowed) and both parts are on; see BalanceShown.
	ShowBalance bool
	// CollectionOn: the collection from residents is a part of the project (§4.3). While off no money is shown
	// anywhere; the contributions stay, hidden.
	CollectionOn bool
	// ExpensesOn: the project keeps expenses (§4.3, §7), independent of the collection.
	ExpensesOn bool
	// EstimateOn: the project keeps an estimate (#460); ShowEstimate: residents see its lines, plan and fact.
	EstimateOn   bool
	ShowEstimate bool
	// Progress is the team's percentage (0–100) for a project without stages; nil = not set.
	Progress *int
	// SitePage is a custom page an agent built for the project: a site path or an https address.
	SitePage string
	PollIDs  []int64
	// LabelIDs are "Announce to": the labels whose chats and topics get the status message (§9).
	LabelIDs    []int64
	PublishedAt *time.Time // nil = a draft
	CreatedBy   *int64
	UpdatedBy   *int64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// Published reports whether the project is no longer a draft.
func (p Project) Published() bool { return p.PublishedAt != nil }

// ProjectStage is a stage of a project; a project without stages has one Hidden stage.
// Target is in minor units (kopecks); nil = no target.
type ProjectStage struct {
	ID        int64
	ProjectID int64
	Position  int
	Hidden    bool
	Title     string
	Status    ProjectStatus
	Target    *int64
	// TargetFromEstimate: Target is the total of the stage's estimate, computed on every read, never typed.
	TargetFromEstimate bool
	CollectionOpen     bool
	Suggest            SuggestMode
	// The closing record (§7): set when the status becomes Done; kept when the stage is reopened.
	ClosedNote string
	ClosedBy   *int64
	ClosedAt   *time.Time
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// ProjectPerms are a team member's ticks (§8): Manage is the design's "Project" permission.
type ProjectPerms struct {
	Money  bool `json:"money"`
	Work   bool `json:"work"`
	Manage bool `json:"manage"`
}

// Any reports whether at least one tick is set.
func (p ProjectPerms) Any() bool { return p.Money || p.Work || p.Manage }

// TeamMember is a user in a project's team.
type TeamMember struct {
	ProjectID int64
	UserID    int64
	Perms     ProjectPerms
	AddedBy   *int64
	AddedAt   time.Time
}

// ProjectFilter narrows a project listing.
type ProjectFilter struct {
	Statuses []ProjectStatus // empty = any
	// Published: nil = drafts and published, true = published only, false = drafts only.
	Published *bool
	// IDs keeps only these projects when not nil.
	IDs    []int64
	Limit  int
	Offset int
}

// ProjectRepo stores projects, their links, team and stages.
type ProjectRepo interface {
	// Create inserts p with its houses, entrances and polls and sets its ID.
	Create(ctx context.Context, p *Project) error
	// Update writes p with its houses, entrances and polls.
	Update(ctx context.Context, p *Project) error
	Get(ctx context.Context, id int64) (Project, error)
	// Delete removes a project with its stages, team and links.
	Delete(ctx context.Context, id int64) error
	// List returns projects newest first and their number.
	List(ctx context.Context, f ProjectFilter) ([]Project, int, error)
	// Stages returns a project's stages by position.
	Stages(ctx context.Context, projectID int64) ([]ProjectStage, error)
	CreateStage(ctx context.Context, s *ProjectStage) error
	UpdateStage(ctx context.Context, s *ProjectStage) error
	DeleteStage(ctx context.Context, id int64) error
	// Team returns a project's members by user id.
	Team(ctx context.Context, projectID int64) ([]TeamMember, error)
	// SetTeam makes the team exactly these members.
	SetTeam(ctx context.Context, projectID int64, members []TeamMember) error
	// TeamOf returns the user's permissions by project id.
	TeamOf(ctx context.Context, userID int64) (map[int64]ProjectPerms, error)
	// StatusPost returns the project's current status posting; ErrNotFound when it was never posted.
	StatusPost(ctx context.Context, projectID int64) (StatusPost, error)
	// SaveStatusPost inserts or replaces the project's status posting.
	SaveStatusPost(ctx context.Context, sp StatusPost) error
	// LiveStatusPosts returns the postings that have not got their final state, by project id.
	LiveStatusPosts(ctx context.Context) ([]StatusPost, error)
	// AddMessage records a chat copy of a status message and sets its ID.
	AddMessage(ctx context.Context, m *ProjectMessage) error
	// Messages returns the project's chat copies in a state ("" = all), by id.
	Messages(ctx context.Context, projectID int64, state ProjectMessageState) ([]ProjectMessage, error)
	// UpdateMessage writes a copy's text, state and edit time.
	UpdateMessage(ctx context.Context, m ProjectMessage) error
	// CountPremises counts the premises of a scope whose type is one of types; premises of
	// archived houses do not count, community premises (no house) only in a community scope.
	CountPremises(ctx context.Context, scope ProjectScope, houseIDs, entranceIDs []int64, types []PremiseType) (int, error)
	// ProjectDialogRepo keeps the bot's dialogs (§9.1).
	ProjectDialogRepo
}

// ProjectTarget is the audit target of a project.
func ProjectTarget(id int64) string { return "project:" + strconv.FormatInt(id, 10) }

// Projects (module "projects") audit actions of step 1 (§12).
const (
	ActProjectCreated       = "project.created"
	ActProjectUpdated       = "project.updated"
	ActProjectPublished     = "project.published"
	ActProjectDeleted       = "project.deleted"
	ActProjectStatusChanged = "project.status_changed"
	ActProjectTeamChanged   = "project.team_changed"
	ActStageCreated         = "stage.created"
	ActStageUpdated         = "stage.updated"
	ActStageDeleted         = "stage.deleted"
	ActStageStatusChanged   = "stage.status_changed"
	ActProjectStatusPosted  = "project.status_posted"
)
