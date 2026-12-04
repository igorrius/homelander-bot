package mcpserver

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type (
	feedPostOut struct {
		ID            int64      `json:"id"`
		State         string     `json:"state" jsonschema:"draft or published"`
		Body          string     `json:"body"`
		ImageAssetID  int64      `json:"image_asset_id,omitempty"`
		Important     bool       `json:"important" jsonschema:"starts with ⚠️ in Telegram and is pinned there"`
		RelevantUntil *time.Time `json:"relevant_until,omitempty" jsonschema:"an important post unpins itself then"`
		LabelIDs      []int64    `json:"label_ids" jsonschema:"labels (from label_list) whose chats and topics get the post when it is published"`
		ProjectID     int64      `json:"project_id,omitempty" jsonschema:"an update of this project"`
		CreatedAt     time.Time  `json:"created_at"`
		UpdatedAt     time.Time  `json:"updated_at"`
		PublishedAt   *time.Time `json:"published_at,omitempty"`
		AdminURL      string     `json:"admin_url" jsonschema:"where an admin reviews and publishes it: give it to the admin"`
	}
	feedListIn struct {
		Offset int `json:"offset,omitempty"`
		Limit  int `json:"limit,omitempty" jsonschema:"1..50, default 20"`
	}
	feedListOut struct {
		Posts []feedPostOut `json:"posts"`
		Total int           `json:"total"`
	}
	feedDraftIn struct {
		ID            int64    `json:"id,omitempty" jsonschema:"the draft to change (feed_update_draft)"`
		Body          *string  `json:"body,omitempty" jsonschema:"the text, up to 4000 characters (1000 with an image); Telegram formatting is not needed"`
		ImageAssetID  *int64   `json:"image_asset_id,omitempty" jsonschema:"an image uploaded with asset_upload; 0 removes it"`
		Important     *bool    `json:"important,omitempty"`
		RelevantUntil *string  `json:"relevant_until,omitempty" jsonschema:"RFC 3339 time an important post unpins itself; empty clears it"`
		LabelIDs      *[]int64 `json:"label_ids,omitempty" jsonschema:"labels whose chats and topics get the post when an admin publishes it"`
	}
)

func (t tools) feedAdminURL(id int64) string {
	return strings.TrimRight(t.d.PublicURL, "/") + "/admin/modules/feed/posts/" + strconv.FormatInt(id, 10)
}

func (t tools) toFeedPost(p domain.FeedPost) feedPostOut {
	o := feedPostOut{ID: p.ID, State: string(p.State), Body: p.Body, Important: p.Important, RelevantUntil: p.RelevantUntil,
		LabelIDs: nonNil(p.LabelIDs), CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt, PublishedAt: p.PublishedAt, AdminURL: t.feedAdminURL(p.ID)}
	if p.ImageAssetID != nil {
		o.ImageAssetID = *p.ImageAssetID
	}
	if p.ProjectID != nil {
		o.ProjectID = *p.ProjectID
	}
	return o
}

// postInput turns a draft's fields into the feed's input; unset fields keep cur.
func postInput(in feedDraftIn, cur domain.FeedPost) (domain.PostInput, error) {
	p := domain.PostInput{Body: cur.Body, ImageAssetID: cur.ImageAssetID, LabelIDs: in.LabelIDs, Important: in.Important}
	if in.Body != nil {
		p.Body = *in.Body
	}
	if in.ImageAssetID != nil {
		p.ImageAssetID = nil
		if *in.ImageAssetID != 0 {
			id := *in.ImageAssetID
			p.ImageAssetID = &id
		}
	}
	if in.RelevantUntil != nil {
		p.RelevantUntil = &domain.OptionalTime{}
		if *in.RelevantUntil != "" {
			at, err := time.Parse(time.RFC3339, *in.RelevantUntil)
			if err != nil {
				return p, inputError("relevant_until must be an RFC 3339 time, such as 2026-12-31T18:00:00+02:00")
			}
			p.RelevantUntil.At = &at
		}
	}
	return p, nil
}

func (t tools) addFeed(s *mcp.Server) {
	d := t.d
	mcp.AddTool(s, &mcp.Tool{Name: "feed_list", Description: "List the news feed's posts, drafts and published, newest first: text, flags, labels and the admin_url of each."},
		handler(t, func(ctx context.Context, _ domain.Actor, in feedListIn) (feedListOut, error) {
			if in.Limit == 0 {
				in.Limit = 20
			}
			if in.Limit < 1 || in.Limit > 50 || in.Offset < 0 {
				return feedListOut{}, inputError("limit must be 1..50 and offset at least 0")
			}
			list, total, err := d.Feed.List(ctx, in.Limit, in.Offset)
			out := feedListOut{Posts: make([]feedPostOut, 0, len(list)), Total: total}
			for _, p := range list {
				out.Posts = append(out.Posts, t.toFeedPost(p))
			}
			return out, err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "feed_create_draft", Description: "Write a draft news post. Nothing reaches residents or chats: an admin reviews and publishes it in the panel, choosing where it goes; give them the admin_url."},
		handler(t, func(ctx context.Context, a domain.Actor, in feedDraftIn) (feedPostOut, error) {
			if in.ID != 0 {
				return feedPostOut{}, inputError("id is for feed_update_draft")
			}
			pi, err := postInput(in, domain.FeedPost{})
			if err != nil {
				return feedPostOut{}, err
			}
			p, err := d.Feed.Create(ctx, pi, a)
			return t.toFeedPost(p), err
		}))

	mcp.AddTool(s, &mcp.Tool{Name: "feed_update_draft", Description: "Change a draft news post: only the fields given change. A published post cannot be changed here."},
		handler(t, func(ctx context.Context, a domain.Actor, in feedDraftIn) (feedPostOut, error) {
			cur, err := d.Feed.Get(ctx, in.ID)
			if err != nil {
				return feedPostOut{}, err
			}
			if cur.State != domain.PostDraft || cur.DeletedAt != nil {
				return feedPostOut{}, plainError("this post is published: only an admin changes it, in the panel")
			}
			pi, err := postInput(in, cur)
			if err != nil {
				return feedPostOut{}, err
			}
			p, err := d.Feed.Update(ctx, in.ID, pi, a)
			return t.toFeedPost(p), err
		}))
}
