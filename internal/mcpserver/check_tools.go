package mcpserver

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

type (
	pageValidateIn struct {
		ID     int64    `json:"id,omitempty" jsonschema:"a draft to check the change on (as page_update_draft); omit to check a new version (as page_create_draft)"`
		Files  []fileIn `json:"files,omitempty" jsonschema:"the files to put"`
		Delete []string `json:"delete,omitempty" jsonschema:"paths to remove from the draft"`
	}
	validateOut struct {
		OK      bool   `json:"ok" jsonschema:"true: saving this would be accepted"`
		Problem string `json:"problem,omitempty" jsonschema:"what saving would refuse, and where"`
	}
	spValidateIn struct {
		VersionID int64             `json:"version_id,omitempty" jsonschema:"a draft to check the change on; omit to check a new text"`
		Title     map[string]string `json:"title,omitempty"`
		Body      map[string]string `json:"body,omitempty" jsonschema:"Markdown per language"`
	}
	spValidateOut struct {
		OK       bool             `json:"ok" jsonschema:"true: saving this would be accepted"`
		Problem  string           `json:"problem,omitempty"`
		Missing  []string         `json:"missing_to_publish" jsonschema:"what an admin could not publish without (title or body in the community's language)"`
		Outline  []pagemd.Anchor  `json:"outline" jsonschema:"anchors of the default language's text"`
		Warnings []pagemd.Warning `json:"warnings" jsonschema:"fix these before asking an admin to publish"`
	}
	assetInfoOut struct {
		ID          int64     `json:"id"`
		ContentType string    `json:"content_type"`
		Size        int       `json:"size"`
		UploadedAt  time.Time `json:"uploaded_at"`
		Used        bool      `json:"used" jsonschema:"a data item, news post, project, waiting message, site page or simple page refers to it"`
		URL         string    `json:"url" jsonschema:"its address, as used in image values and pages"`
	}
	assetListOut struct {
		Assets []assetInfoOut `json:"assets"`
		Unused int            `json:"unused"`
	}
)

// asProblem turns a validation error into a validate answer; other errors stay errors.
func (t tools) asProblem(err error) (validateOut, error) {
	var ve *domain.ValidationError
	switch {
	case err == nil:
		return validateOut{OK: true}, nil
	case errors.As(err, &ve), errors.Is(err, domain.ErrConflict):
		return validateOut{Problem: t.toolError(err).Error()}, nil
	}
	return validateOut{}, err
}

func (t tools) addPageChecks(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "page_validate", Description: "Run every check of page_create_draft or page_update_draft (sizes, names, the credit link, no resources from other sites) without saving anything."},
		handler(t, func(ctx context.Context, _ domain.Actor, in pageValidateIn) (validateOut, error) {
			files, err := toFileInputs(in.Files)
			if err != nil {
				return validateOut{}, err
			}
			return t.asProblem(d.Pages.Validate(ctx, in.ID, files, in.Delete))
		}))

	if d.SimplePages == nil {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: "simple_page_validate", Description: "Check a simple page text without saving: limits, the anchors it gets, numbering warnings and what publishing still needs."},
		handler(t, func(ctx context.Context, _ domain.Actor, in spValidateIn) (spValidateOut, error) {
			v, missing, err := d.SimplePages.CheckDraft(ctx, in.VersionID, domain.DraftInput{Title: localized(in.Title), Body: localized(in.Body)})
			p, err := t.asProblem(err)
			if err != nil {
				return spValidateOut{}, err
			}
			out := spValidateOut{OK: p.OK, Problem: p.Problem, Missing: missing, Outline: []pagemd.Anchor{}, Warnings: []pagemd.Warning{}}
			if out.Missing == nil {
				out.Missing = []string{}
			}
			if p.OK {
				r := t.spRender(ctx, v)
				if r.Outline != nil {
					out.Outline = r.Outline
				}
				if r.Warnings != nil {
					out.Warnings = r.Warnings
				}
			}
			return out, nil
		}))
}

func (t tools) addAssets(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "asset_list", Description: "List uploaded images and files, newest first, and whether anything still uses each."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ noArgs) (assetListOut, error) {
			list, err := d.Catalog.Assets(ctx)
			out := assetListOut{Assets: make([]assetInfoOut, 0, len(list))}
			for _, a := range list {
				out.Assets = append(out.Assets, assetInfoOut{ID: a.ID, ContentType: a.ContentType, Size: a.Size, UploadedAt: a.UploadedAt,
					Used: a.Used, URL: "/api/v1/assets/" + strconv.FormatInt(a.ID, 10)})
				if !a.Used {
					out.Unused++
				}
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "asset_delete", Description: "Delete an uploaded file nothing uses (see asset_list); a used one is refused."},
		handler(t, func(ctx context.Context, a domain.Actor, in idIn) (validateOut, error) {
			if err := d.Catalog.DeleteUnusedAsset(ctx, in.ID, a); err != nil {
				if errors.Is(err, domain.ErrConflict) {
					return validateOut{}, plainError("in use: something still refers to this file; remove it there first")
				}
				return validateOut{}, err
			}
			return validateOut{OK: true}, nil
		}))
}
