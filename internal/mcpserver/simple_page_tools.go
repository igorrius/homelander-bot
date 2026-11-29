package mcpserver

import (
	"context"
	_ "embed"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// SimplePageGuide tells an agent how simple pages are written.
//
//go:embed simple_page_guide.md
var SimplePageGuide string

// SimplePageGuideURI is the MCP resource of the simple page guide.
const SimplePageGuideURI = "homelander://guide/simple-page"

type (
	spListItem struct {
		PageID      int64  `json:"page_id"`
		Slug        string `json:"slug"`
		Visibility  string `json:"visibility" jsonschema:"public, residents or admins"`
		Title       string `json:"title"`
		LiveEdition int    `json:"live_edition" jsonschema:"the published edition, 0 when nothing is published"`
		OpenDrafts  int    `json:"open_drafts"`
		AdminURL    string `json:"admin_url"`
	}
	spListOut struct {
		Pages []spListItem `json:"pages"`
	}
	spGetIn struct {
		Slug      string `json:"slug,omitempty" jsonschema:"the page; with edition for one edition, alone for the live one"`
		Edition   *int   `json:"edition,omitempty"`
		VersionID *int64 `json:"version_id,omitempty" jsonschema:"a version (draft or edition) instead of slug"`
	}
	spVersionOut struct {
		PageID     int64             `json:"page_id"`
		Slug       string            `json:"slug"`
		Visibility string            `json:"visibility"`
		VersionID  int64             `json:"version_id"`
		Status     string            `json:"status" jsonschema:"draft, published or archived"`
		Edition    *int              `json:"edition,omitempty"`
		Note       string            `json:"note"`
		CreatedVia string            `json:"created_via"`
		UpdatedAt  string            `json:"updated_at" jsonschema:"pass back to simple_page_update_draft"`
		Title      map[string]string `json:"title"`
		Body       map[string]string `json:"body" jsonschema:"Markdown per language"`
		Outline    []pagemd.Anchor   `json:"outline" jsonschema:"anchors of the default language's text"`
		Warnings   []pagemd.Warning  `json:"warnings"`
	}
	spSlugIn struct {
		Slug string `json:"slug"`
	}
	spVersionItem struct {
		VersionID   int64  `json:"version_id"`
		Status      string `json:"status"`
		Edition     *int   `json:"edition,omitempty"`
		Note        string `json:"note"`
		CreatedVia  string `json:"created_via"`
		UpdatedAt   string `json:"updated_at"`
		PublishedAt string `json:"published_at,omitempty"`
	}
	spVersionsOut struct {
		Versions []spVersionItem `json:"versions"`
	}
	spCreateIn struct {
		Slug       string            `json:"slug" jsonschema:"the address /p/<slug>: lowercase letters, digits and -"`
		Visibility string            `json:"visibility,omitempty" jsonschema:"public, residents (default) or admins"`
		Title      map[string]string `json:"title" jsonschema:"title per language, e.g. {\"uk\": \"Правила чату\"}"`
	}
	spDraftIn struct {
		Slug        string            `json:"slug"`
		FromEdition *int              `json:"from_edition,omitempty" jsonschema:"copy this edition; default the live one"`
		Note        string            `json:"note,omitempty" jsonschema:"what this draft changes, up to 200 characters"`
		Title       map[string]string `json:"title,omitempty" jsonschema:"languages to replace"`
		Body        map[string]string `json:"body,omitempty" jsonschema:"Markdown of the languages to replace"`
	}
	spUpdateIn struct {
		VersionID int64             `json:"version_id"`
		UpdatedAt string            `json:"updated_at" jsonschema:"the draft's updated_at you last saw"`
		Title     map[string]string `json:"title,omitempty" jsonschema:"languages to replace; an empty text removes a language"`
		Body      map[string]string `json:"body,omitempty" jsonschema:"Markdown of the languages to replace; an empty text removes a language"`
		Note      *string           `json:"note,omitempty"`
	}
	spDraftOut struct {
		PageID     int64            `json:"page_id"`
		Slug       string           `json:"slug"`
		Visibility string           `json:"visibility"`
		VersionID  int64            `json:"version_id"`
		UpdatedAt  string           `json:"updated_at"`
		AdminURL   string           `json:"admin_url" jsonschema:"where an admin previews and publishes the draft; give it to them"`
		Outline    []pagemd.Anchor  `json:"outline"`
		Warnings   []pagemd.Warning `json:"warnings"`
	}
)

func localized(m map[string]string) *domain.LocalizedText {
	if m == nil {
		return nil
	}
	t := domain.LocalizedText(m)
	return &t
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func (t tools) spAdminURL(pageID, versionID int64) string {
	u := strings.TrimRight(t.d.PublicURL, "/") + "/admin/modules/pages/" + strconv.FormatInt(pageID, 10)
	if versionID != 0 {
		u += "/versions/" + strconv.FormatInt(versionID, 10)
	}
	return u
}

// spRender renders the text of the default language (fallback order).
func (t tools) spRender(ctx context.Context, v domain.SimplePageVersion) pagemd.Result {
	body, _, _ := t.d.SimplePages.PickLocale(ctx, v.Body, "", v.PublishLocale)
	return pagemd.Render(body)
}

func (t tools) spDraft(ctx context.Context, p domain.SimplePage, v domain.SimplePageVersion) spDraftOut {
	r := t.spRender(ctx, v)
	return spDraftOut{PageID: p.ID, Slug: p.Slug, Visibility: string(p.Visibility), VersionID: v.ID, UpdatedAt: stamp(v.UpdatedAt),
		AdminURL: t.spAdminURL(p.ID, v.ID), Outline: r.Outline, Warnings: r.Warnings}
}

// spPage finds a page that is not deleted by slug.
func (t tools) spPage(ctx context.Context, slug string) (domain.SimplePage, []domain.SimplePageVersion, error) {
	list, err := t.d.SimplePages.Pages(ctx)
	if err != nil {
		return domain.SimplePage{}, nil, err
	}
	for _, s := range list {
		if s.Page.Slug == slug {
			return t.d.SimplePages.Page(ctx, s.Page.ID)
		}
	}
	return domain.SimplePage{}, nil, domain.ErrNotFound
}

// addSimplePages adds the simple page tools. There is deliberately no tool to
// publish, unpublish, roll back, delete or change a page's visibility.
func (t tools) addSimplePages(s *mcp.Server) {
	sp := t.d.SimplePages
	s.AddResource(&mcp.Resource{URI: SimplePageGuideURI, Name: "simple-page-guide", Title: "How to write Homelander simple pages", MIMEType: "text/markdown"},
		func(context.Context, *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
			return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{URI: SimplePageGuideURI, MIMEType: "text/markdown", Text: SimplePageGuide}}}, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "simple_page_guide", Description: "Read this before writing simple pages (house chat rules and other text pages at /p/<slug>): Markdown rules, how items are numbered and linked, languages, limits, drafts and editions."},
		func(context.Context, *mcp.CallToolRequest, noArgs) (*mcp.CallToolResult, any, error) {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: SimplePageGuide}}}, nil, nil
		})

	mcp.AddTool(s, &mcp.Tool{Name: "simple_page_list", Description: "List the simple pages: slug, who can read them, the live edition and open drafts."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (spListOut, error) {
			list, err := sp.Pages(ctx)
			out := spListOut{Pages: make([]spListItem, 0, len(list))}
			for _, x := range list {
				it := spListItem{PageID: x.Page.ID, Slug: x.Page.Slug, Visibility: string(x.Page.Visibility), Title: x.Title,
					OpenDrafts: x.Drafts, AdminURL: t.spAdminURL(x.Page.ID, 0)}
				if x.Live != nil {
					it.LiveEdition = *x.Live.Edition
				}
				out.Pages = append(out.Pages, it)
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "simple_page_get", Description: "Read a simple page's text in every language with its anchors: the live edition by slug, one edition by slug and edition, or any version (a draft too) by version_id."},
		handler(t, func(ctx context.Context, _ domain.Actor, in spGetIn) (spVersionOut, error) {
			if (in.Slug == "") == (in.VersionID == nil) {
				return spVersionOut{}, inputError("give exactly one of slug or version_id")
			}
			var v domain.SimplePageVersion
			var err error
			if in.VersionID != nil {
				v, err = sp.Version(ctx, *in.VersionID)
			} else {
				var vs []domain.SimplePageVersion
				if _, vs, err = t.spPage(ctx, in.Slug); err == nil {
					err = domain.ErrNotFound
					for _, x := range vs {
						if (in.Edition == nil && x.Status == domain.PagePublished) ||
							(in.Edition != nil && x.Edition != nil && *x.Edition == *in.Edition) {
							v, err = x, nil
							break
						}
					}
				}
			}
			if err != nil {
				return spVersionOut{}, err
			}
			p, _, err := sp.Page(ctx, v.PageID)
			if err != nil {
				return spVersionOut{}, err
			}
			r := t.spRender(ctx, v)
			return spVersionOut{PageID: p.ID, Slug: p.Slug, Visibility: string(p.Visibility), VersionID: v.ID, Status: string(v.Status),
				Edition: v.Edition, Note: v.Note, CreatedVia: v.CreatedVia, UpdatedAt: stamp(v.UpdatedAt), Title: v.Title, Body: v.Body,
				Outline: r.Outline, Warnings: r.Warnings}, nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "simple_page_list_versions", Description: "List a simple page's versions, newest first: drafts and editions with their status, number and note."},
		handler(t, func(ctx context.Context, _ domain.Actor, in spSlugIn) (spVersionsOut, error) {
			_, vs, err := t.spPage(ctx, in.Slug)
			out := spVersionsOut{Versions: make([]spVersionItem, 0, len(vs))}
			for _, v := range vs {
				it := spVersionItem{VersionID: v.ID, Status: string(v.Status), Edition: v.Edition, Note: v.Note, CreatedVia: v.CreatedVia, UpdatedAt: stamp(v.UpdatedAt)}
				if v.PublishedAt != nil {
					it.PublishedAt = stamp(*v.PublishedAt)
				}
				out.Versions = append(out.Versions, it)
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "simple_page_create", Description: "Create a simple page at /p/<slug> with an empty draft. Readers see nothing until an admin publishes; visibility (who may read it) defaults to residents."},
		handler(t, func(ctx context.Context, a domain.Actor, in spCreateIn) (spDraftOut, error) {
			vis := domain.VisResidents
			if in.Visibility != "" {
				vis = domain.Visibility(in.Visibility)
			}
			p, d, err := sp.CreatePage(ctx, domain.NewPageInput{Slug: in.Slug, Visibility: vis, Title: domain.LocalizedText(in.Title)}, a)
			if err != nil {
				return spDraftOut{}, err
			}
			return t.spDraft(ctx, p, d), nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "simple_page_create_draft", Description: "Start a new draft of a simple page, copied from its live edition (or from_edition), with the given languages replaced. Returns the admin_url where an admin publishes it; you cannot publish."},
		handler(t, func(ctx context.Context, a domain.Actor, in spDraftIn) (spDraftOut, error) {
			p, _, err := t.spPage(ctx, in.Slug)
			if err != nil {
				return spDraftOut{}, err
			}
			note := in.Note
			d, err := sp.CreateDraft(ctx, p.ID, in.FromEdition, domain.DraftInput{Title: localized(in.Title), Body: localized(in.Body), Note: &note}, a)
			if err != nil {
				return spDraftOut{}, err
			}
			return t.spDraft(ctx, p, d), nil
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "simple_page_update_draft", Description: "Change a draft of a simple page: replace languages of its title and body, or its note. Pass the updated_at you last saw; if someone changed the draft since, it is a conflict: read it again."},
		handler(t, func(ctx context.Context, a domain.Actor, in spUpdateIn) (spDraftOut, error) {
			at, err := time.Parse(time.RFC3339Nano, in.UpdatedAt)
			if err != nil {
				return spDraftOut{}, inputError("updated_at must be the RFC 3339 time you got back")
			}
			d, err := sp.UpdateDraft(ctx, in.VersionID, domain.DraftInput{Title: localized(in.Title), Body: localized(in.Body), Note: in.Note, UpdatedAt: &at}, a)
			if err != nil {
				return spDraftOut{}, err
			}
			p, _, err := sp.Page(ctx, d.PageID)
			if err != nil {
				return spDraftOut{}, err
			}
			return t.spDraft(ctx, p, d), nil
		}))
}
