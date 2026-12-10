package sqlite

import (
	"context"
	"encoding/json"
	"errors"
	"regexp"
	"strconv"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Site implements domain.SiteRepo. Settings live as one JSON value under the
// "site" key of the settings table; fields no longer used (pictureAssetId)
// are ignored when read.
type Site struct{ DB DB }

var _ domain.SiteRepo = Site{}

type siteJSON struct {
	CommunityName domain.LocalizedText `json:"communityName"`
	WelcomeText   domain.LocalizedText `json:"welcomeText"`
	DefaultLocale string               `json:"defaultLocale"`
	Languages     []string             `json:"languages,omitempty"`
	HomeItems     []homeItemJSON       `json:"homeItems,omitempty"`
}

type homeItemJSON struct {
	Key   string               `json:"key"`
	Title domain.LocalizedText `json:"title"`
}

// Get returns the site settings, with empty maps when nothing was saved yet.
func (r Site) Get(ctx context.Context) (domain.SiteSettings, error) {
	var raw string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'site'`).Scan(&raw)
	var v siteJSON
	if err == nil {
		err = json.Unmarshal([]byte(raw), &v)
	} else if errors.Is(mapErr(err), domain.ErrNotFound) {
		err = nil
	}
	if v.CommunityName == nil {
		v.CommunityName = domain.LocalizedText{}
	}
	if v.WelcomeText == nil {
		v.WelcomeText = domain.LocalizedText{}
	}
	out := domain.SiteSettings{CommunityName: v.CommunityName, WelcomeText: v.WelcomeText, DefaultLocale: v.DefaultLocale, Languages: v.Languages, HomeItems: []domain.HomeItem{}}
	for _, it := range v.HomeItems {
		if it.Title == nil {
			it.Title = domain.LocalizedText{}
		}
		out.HomeItems = append(out.HomeItems, domain.HomeItem{Key: it.Key, Title: it.Title})
	}
	return out, err
}

// Save replaces the site settings.
func (r Site) Save(ctx context.Context, s domain.SiteSettings) error {
	v := siteJSON{CommunityName: s.CommunityName, WelcomeText: s.WelcomeText, DefaultLocale: s.DefaultLocale, Languages: s.Languages}
	for _, it := range s.HomeItems {
		v.HomeItems = append(v.HomeItems, homeItemJSON(it))
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('site', ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(raw), fmtTime(now()))
	return err
}

// PageSettings returns the saved values of the site's own settings.
func (r Site) PageSettings(ctx context.Context) (json.RawMessage, error) {
	var raw string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'site.page_settings'`).Scan(&raw)
	if errors.Is(mapErr(err), domain.ErrNotFound) {
		return json.RawMessage("{}"), nil
	}
	if err != nil {
		return nil, err
	}
	return json.RawMessage(raw), nil
}

// SavePageSettings replaces the saved values of the site's own settings.
func (r Site) SavePageSettings(ctx context.Context, values json.RawMessage) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('site.page_settings', ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(values), fmtTime(now()))
	return err
}

type siteMenuJSON struct {
	Center string   `json:"center,omitempty"`
	Order  []string `json:"order,omitempty"`
}

// Menu returns the phone bottom bar's layout from the "site.menu" setting.
func (r Site) Menu(ctx context.Context) (domain.MobileMenu, error) {
	var raw string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'site.menu'`).Scan(&raw)
	if errors.Is(mapErr(err), domain.ErrNotFound) {
		return domain.MobileMenu{}, nil
	}
	if err != nil {
		return domain.MobileMenu{}, err
	}
	var v siteMenuJSON
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return domain.MobileMenu{}, err
	}
	return domain.MobileMenu(v), nil
}

// SaveMenu stores the phone bottom bar's layout.
func (r Site) SaveMenu(ctx context.Context, m domain.MobileMenu) error {
	raw, err := json.Marshal(siteMenuJSON(m))
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('site.menu', ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(raw), fmtTime(now()))
	return err
}

type siteIconJSON struct {
	AssetID int64  `json:"assetId"`
	Version string `json:"version"`
}

// Icon returns the community's icon from the "site.icon" setting.
func (r Site) Icon(ctx context.Context) (domain.SiteIcon, error) {
	var raw string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT value FROM settings WHERE key = 'site.icon'`).Scan(&raw)
	if errors.Is(mapErr(err), domain.ErrNotFound) {
		return domain.SiteIcon{}, nil
	}
	if err != nil {
		return domain.SiteIcon{}, err
	}
	var v siteIconJSON
	if err := json.Unmarshal([]byte(raw), &v); err != nil {
		return domain.SiteIcon{}, err
	}
	return domain.SiteIcon(v), nil
}

// SaveIcon stores the community's icon; the zero value removes the setting.
func (r Site) SaveIcon(ctx context.Context, icon domain.SiteIcon) error {
	if !icon.Set() {
		_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM settings WHERE key = 'site.icon'`)
		return err
	}
	raw, err := json.Marshal(siteIconJSON(icon))
	if err != nil {
		return err
	}
	_, err = r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('site.icon', ?, ?)
		ON CONFLICT (key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`, string(raw), fmtTime(now()))
	return err
}

// PutAsset stores a file.
func (r Site) PutAsset(ctx context.Context, a *domain.Asset) error {
	res, err := r.DB.Q(ctx).ExecContext(ctx, `INSERT INTO assets (kind, content_type, data, sha256, uploaded_by, uploaded_at)
		VALUES (?, ?, ?, ?, ?, ?)`, a.Kind, a.ContentType, a.Data, a.SHA256, a.UploadedBy, fmtTime(a.UploadedAt))
	if err != nil {
		return mapErr(err)
	}
	a.ID, err = res.LastInsertId()
	return err
}

// GetAsset returns a stored file or domain.ErrNotFound.
func (r Site) GetAsset(ctx context.Context, id int64) (domain.Asset, error) {
	var a domain.Asset
	var at string
	err := r.DB.Q(ctx).QueryRowContext(ctx, `SELECT id, kind, content_type, data, sha256, uploaded_by, uploaded_at
		FROM assets WHERE id = ?`, id).Scan(&a.ID, &a.Kind, &a.ContentType, &a.Data, &a.SHA256, &a.UploadedBy, &at)
	if err != nil {
		return a, mapErr(err)
	}
	a.UploadedAt = parseTime(at)
	return a, nil
}

// DeleteAsset removes a stored file.
func (r Site) DeleteAsset(ctx context.Context, id int64) error {
	_, err := r.DB.Q(ctx).ExecContext(ctx, `DELETE FROM assets WHERE id = ?`, id)
	return err
}

// assetRef finds asset addresses in pages and simple pages.
var assetRef = regexp.MustCompile(`/api/v1/assets/(\d+)`)

// ListAssets returns every asset without its content, newest first. An asset
// is used when a data item, a news post, a project, a waiting message or the
// site's icon refers to it, or when a site page or a simple page has its address.
func (r Site) ListAssets(ctx context.Context) ([]domain.AssetInfo, error) {
	q := r.DB.Q(ctx)
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.kind, a.content_type, length(a.data), a.uploaded_at,
		EXISTS (SELECT 1 FROM data_asset_refs d WHERE d.asset_id = a.id)
		OR EXISTS (SELECT 1 FROM feed_posts f WHERE f.image_asset_id = a.id)
		OR EXISTS (SELECT 1 FROM projects p WHERE p.cover_asset_id = a.id)
		OR EXISTS (SELECT 1 FROM outbox o WHERE o.state = 'pending' AND json_extract(o.payload, '$.image') = a.id)
		OR EXISTS (SELECT 1 FROM settings s WHERE s.key = 'site.icon' AND json_extract(s.value, '$.assetId') = a.id)
		FROM assets a ORDER BY a.uploaded_at DESC, a.id DESC`)
	if err != nil {
		return nil, err
	}
	var out []domain.AssetInfo
	err = func() error {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var a domain.AssetInfo
			var at string
			if err := rows.Scan(&a.ID, &a.Kind, &a.ContentType, &a.Size, &at, &a.Used); err != nil {
				return err
			}
			a.UploadedAt = parseTime(at)
			out = append(out, a)
		}
		return rows.Err()
	}()
	if err != nil {
		return nil, err
	}
	refs := map[int64]bool{}
	texts, err := q.QueryContext(ctx, `SELECT CAST(data AS TEXT) FROM page_files WHERE content_type NOT LIKE 'image/%' AND content_type NOT LIKE 'font/%'
		UNION ALL SELECT body FROM simple_page_versions`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = texts.Close() }()
	for texts.Next() {
		var s string
		if err := texts.Scan(&s); err != nil {
			return nil, err
		}
		for _, m := range assetRef.FindAllStringSubmatch(s, -1) {
			if id, err := strconv.ParseInt(m[1], 10, 64); err == nil {
				refs[id] = true
			}
		}
	}
	if err := texts.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		out[i].Used = out[i].Used || refs[out[i].ID]
	}
	return out, nil
}
