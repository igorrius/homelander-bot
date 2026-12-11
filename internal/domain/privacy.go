package domain

import (
	"context"
	"time"

	"github.com/igorrius/homelander-bot/internal/privacy"
)

// Purpose is a reason a module processes personal data. The module declares it in its ModuleDef
// and calls PrivacyService.Require where the data is first needed; what the community's rules say
// about the purpose's category decides whether people are asked.
type Purpose struct {
	Code     string // "<module>.<name>", e.g. "projects.contributions"
	Category string // one of privacy.Categories
	// Backend translation keys of the purpose's title, its description and each kind of data.
	TitleKey, DescriptionKey string
	DataKeys                 []string
	// Optional: the module works without it (a resident may say no and lose nothing else).
	Optional bool
	// ThirdParty: people enter other people's data for it, so they confirm they may (an attestation).
	ThirdParty bool
	// OnWithdraw handles the purpose's data once consent was withdrawn (or expired) and the rule's
	// retention passed, in the rule's mode (privacy.WithdrawDelete, privacy.WithdrawAnonymize; never
	// called for privacy.WithdrawKeep). It must be safe to run again. May be nil.
	OnWithdraw func(ctx context.Context, userID int64, mode string) error
}

// Ruleset states.
const (
	PrivacyDraft      = "draft"
	PrivacyPublished  = "published"
	PrivacySuperseded = "superseded"
)

// Ruleset is one version of a community's privacy rules and its controller details.
type Ruleset struct {
	ID          int64
	Version     int
	SourcePack  string // the pack it was filled from; "" when filled by hand
	PackVersion string
	Controller  privacy.Controller
	Rules       privacy.Rules
	State       string
	CreatedBy   *int64
	CreatedAt   time.Time
	// PublishedBy is nil for the built-in default the system published by itself.
	PublishedBy *int64
	PublishedAt *time.Time
}

// Kinds of privacy documents.
const (
	DocConsent     = "consent"     // what a person agrees to for one purpose
	DocAttestation = "attestation" // what a person confirms when entering someone else's data
	DocPolicy      = "policy"      // the personal data policy
	DocNotice      = "notice"      // a short notice, e.g. in the bot before sharing a phone
)

// NoticeBotStart is the purpose field of the bot's /start notice.
const NoticeBotStart = "bot.start"

// PrivacyDocument is one version of a text people see. A published version never changes.
type PrivacyDocument struct {
	ID        int64
	RulesetID int64
	Kind      string
	Purpose   string // "" for the policy
	Locale    string
	Version   int
	Body      string // Markdown, exactly as shown
	SHA256    string
	Material  bool // people must agree again
	State     string
	// CreatedBy is the admin who wrote the text by hand; nil when it was rendered from a pack.
	CreatedBy   *int64
	CreatedAt   time.Time
	PublishedAt *time.Time
}

// Consent event actions.
const (
	ConsentGiven     = "given"
	ConsentWithdrawn = "withdrawn"
	ConsentExpired   = "expired"
	ConsentAttested  = "attested"
)

// How consent was given.
const (
	ViaWeb    = "web"
	ViaBot    = "bot"
	ViaPaper  = "paper"
	ViaImport = "import"
)

// ConsentEvent is one entry of the consent log: who, what purpose, which text, under which rule.
type ConsentEvent struct {
	ID         int64
	UserID     *int64
	SubjectRef string // an application before it is a user
	Purpose    string
	Action     string
	DocumentID *int64
	Rule       privacy.Rule // the rule as it was when the event happened
	RulesetID  int64
	Target     string // what an attestation is about, e.g. "poa:12"
	Via        string
	ByUser     *int64 // the admin who recorded a paper consent, or attested for the person
	Evidence   map[string]any
	At         time.Time
}

// PrivacyRepo stores rulesets, documents and the consent log.
type PrivacyRepo interface {
	// PublishedRuleset returns the ruleset in force; ErrNotFound before the first one.
	PublishedRuleset(ctx context.Context) (Ruleset, error)
	// CreateRuleset inserts r with the next version; a published one supersedes the previous.
	CreateRuleset(ctx context.Context, r *Ruleset) error
	// DraftRuleset returns the draft an admin edits; ErrNotFound when there is none.
	DraftRuleset(ctx context.Context) (Ruleset, error)
	// UpdateDraftRuleset saves the draft's source pack, controller and rules.
	UpdateDraftRuleset(ctx context.Context, r Ruleset) error
	// PublishRuleset puts the draft in force with the next version, superseding the previous.
	PublishRuleset(ctx context.Context, id int64, by *int64, at time.Time) error
	// DeleteDraft deletes the draft ruleset and every draft document.
	DeleteDraft(ctx context.Context) error
	// Documents returns every document in a state.
	Documents(ctx context.Context, state string) ([]PrivacyDocument, error)
	// UpdateDraftDocument saves a draft document's body, hash and author.
	UpdateDraftDocument(ctx context.Context, d PrivacyDocument) error
	DeleteDraftDocument(ctx context.Context, id int64) error
	// PublishDocument publishes a draft document with the next version, superseding the previous.
	PublishDocument(ctx context.Context, id int64, material bool, at time.Time) error
	// CreateDocument inserts d with the next version of its kind, purpose and locale; a published
	// one supersedes the previous published version.
	CreateDocument(ctx context.Context, d *PrivacyDocument) error
	Document(ctx context.Context, id int64) (PrivacyDocument, error)
	// CurrentDocument returns the published version; ErrNotFound when there is none.
	CurrentDocument(ctx context.Context, kind, purpose, locale string) (PrivacyDocument, error)
	// NewerVersion reports whether a version of the kind and purpose (any locale) was published
	// after since; materialOnly counts only versions marked material.
	NewerVersion(ctx context.Context, kind, purpose string, since time.Time, materialOnly bool) (bool, error)
	AddEvent(ctx context.Context, e *ConsentEvent) error
	// LastEvent returns a user's latest given / withdrawn / expired event for a purpose; ErrNotFound when none.
	LastEvent(ctx context.Context, userID int64, purpose string) (ConsentEvent, error)
	// LastEvents returns each user's latest given / withdrawn / expired event for a purpose.
	LastEvents(ctx context.Context, purpose string) ([]ConsentEvent, error)
	// Unhandled returns withdrawn and expired events still in force (each user's latest for the
	// purpose) whose data was not handled yet, oldest first.
	Unhandled(ctx context.Context) ([]ConsentEvent, error)
	// MarkHandled records that a withdrawn or expired consent's data was handled in mode.
	MarkHandled(ctx context.Context, eventID int64, mode string, at time.Time) error
	// Events returns a user's consent log, oldest first.
	Events(ctx context.Context, userID int64) ([]ConsentEvent, error)
}
