package domain

import (
	"context"
	"encoding/json"
	"time"
)

// SiteSettings is what the resident page shows, all entered in the admin panel.
type SiteSettings struct {
	CommunityName LocalizedText
	WelcomeText   LocalizedText
	DefaultLocale string
	// Languages are the languages the community uses, in the system's order;
	// the default locale is one of them. Texts in a language turned off are
	// kept, so turning it back on loses nothing.
	Languages []string
	// HomeItems are the public data items shown as cards on the built-in
	// page, in order. A key that is not (or no longer) public is skipped there.
	HomeItems []HomeItem
}

// HomeItem is one card of the built-in page: a data key and its card title
// (empty: the page derives one from the key).
type HomeItem struct {
	Key   string
	Title LocalizedText
}

// Asset is an uploaded file kept in the database.
type Asset struct {
	ID          int64
	Kind        string
	ContentType string
	Data        []byte
	SHA256      string
	UploadedBy  int64
	UploadedAt  time.Time
}

// AssetInfo is an asset without its content, and whether anything uses it.
type AssetInfo struct {
	ID          int64
	Kind        string
	ContentType string
	Size        int
	UploadedAt  time.Time
	// Used: a data item, a news post, a project, a message waiting to be sent,
	// a site page or a simple page refers to it.
	Used bool
}

// SiteRepo stores site settings and assets.
type SiteRepo interface {
	Get(ctx context.Context) (SiteSettings, error)
	Save(ctx context.Context, s SiteSettings) error
	PutAsset(ctx context.Context, a *Asset) error
	GetAsset(ctx context.Context, id int64) (Asset, error)
	DeleteAsset(ctx context.Context, id int64) error
	// ListAssets returns every asset, newest first, with Used set.
	ListAssets(ctx context.Context) ([]AssetInfo, error)
	// PageSettings returns the saved values of the site's own settings (see
	// SiteSettingsService); "{}" when none were saved.
	PageSettings(ctx context.Context) (json.RawMessage, error)
	SavePageSettings(ctx context.Context, values json.RawMessage) error
	// Icon returns the community's icon; the zero value when none was set.
	Icon(ctx context.Context) (SiteIcon, error)
	// SaveIcon stores the community's icon; the zero value goes back to the default one.
	SaveIcon(ctx context.Context, icon SiteIcon) error
	// Menu returns the phone bottom bar's layout; the zero value when none was saved.
	Menu(ctx context.Context) (MobileMenu, error)
	SaveMenu(ctx context.Context, m MobileMenu) error
}
