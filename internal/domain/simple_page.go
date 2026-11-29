package domain

import (
	"context"
	"time"
)

// SimplePage is a page of the Pages module: Markdown in our own design at
// /p/<slug>. Slug and visibility belong to the page; title and body to its
// versions.
type SimplePage struct {
	ID         int64
	Slug       string
	Visibility Visibility
	CreatedBy  *int64
	CreatedAt  time.Time
	UpdatedAt  time.Time
	DeletedAt  *time.Time // soft delete; the slug stays taken
}

// SimplePageVersion is a draft or an edition of a simple page. Drafts have no
// edition; the first publication gives the next number, kept for good.
type SimplePageVersion struct {
	ID          int64
	PageID      int64
	Status      PageStatus
	Edition     *int
	Title, Body LocalizedText
	Note        string
	CreatedBy   *int64
	UpdatedBy   *int64
	PublishedBy *int64
	CreatedVia  string // the agent's client name when written through MCP
	CreatedAt   time.Time
	UpdatedAt   time.Time
	PublishedAt *time.Time // first publication: the date readers see
	// PublishLocale is the community default locale at first publication,
	// a fallback when the default changes later.
	PublishLocale string
}

// SimplePageRepo stores simple pages and their versions.
type SimplePageRepo interface {
	// CreatePage gives ErrConflict on a taken slug, a deleted page's included.
	CreatePage(ctx context.Context, p *SimplePage) error
	UpdatePage(ctx context.Context, p *SimplePage) error
	// GetPage and PageBySlug return deleted pages too.
	GetPage(ctx context.Context, id int64) (SimplePage, error)
	PageBySlug(ctx context.Context, slug string) (SimplePage, error)
	// ListPages returns pages that are not deleted, by slug.
	ListPages(ctx context.Context) ([]SimplePage, error)
	CreateVersion(ctx context.Context, v *SimplePageVersion) error
	// UpdateVersion gives ErrConflict on a second published version of a page.
	UpdateVersion(ctx context.Context, v *SimplePageVersion) error
	DeleteVersion(ctx context.Context, id int64) error
	GetVersion(ctx context.Context, id int64) (SimplePageVersion, error)
	// Versions returns a page's versions, newest first.
	Versions(ctx context.Context, pageID int64) ([]SimplePageVersion, error)
	// Live returns the published version; ErrNotFound when there is none.
	Live(ctx context.Context, pageID int64) (SimplePageVersion, error)
	ByEdition(ctx context.Context, pageID int64, edition int) (SimplePageVersion, error)
	// MaxEdition is the highest edition given so far, 0 when none.
	MaxEdition(ctx context.Context, pageID int64) (int, error)
}
