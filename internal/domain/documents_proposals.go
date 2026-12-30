package domain

import (
	"context"
	"encoding/json"

	"github.com/igorrius/homelander-bot/internal/i18n"
)

// Proposals of the Documents module.
const (
	// ProposalDocumentPublish is an agent asking to show a document, or a new file of a public one, to everyone.
	ProposalDocumentPublish = "document.publish"
	ProposalDocumentDelete  = "document.delete"
)

// DocumentPublishPayload names the document and the very edition everyone would see.
type DocumentPublishPayload struct {
	DocumentID int64 `json:"document_id"`
	EditionID  int64 `json:"edition_id"`
}

// DocumentDeletePayload names the document to delete.
type DocumentDeletePayload struct {
	DocumentID int64 `json:"document_id"`
}

// DocumentProposalPreview is the document a proposal is about.
type DocumentProposalPreview struct {
	DocumentID int64      `json:"documentId"`
	EditionID  int64      `json:"editionId"`
	Title      string     `json:"title"`
	From       Visibility `json:"from"`
	Kind       string     `json:"kind"`
	FileName   string     `json:"fileName,omitempty"`
	Size       int64      `json:"size,omitempty"`
	URL        string     `json:"url,omitempty"`
	// Replaces: the document is public already and gets another file.
	Replaces bool `json:"replaces,omitempty"`
}

func documentPreview(d CommunityDocument, e DocumentEdition) DocumentProposalPreview {
	p := DocumentProposalPreview{DocumentID: d.ID, EditionID: e.ID, Title: d.Title, From: d.Visibility, Kind: e.Kind(), URL: e.URL,
		Replaces: d.Visibility == VisPublic && e.PublishedAt == nil}
	if e.File != nil {
		p.FileName, p.Size = e.File.FileName, e.File.Size
	}
	return p
}

// DocumentProposalKinds are the proposals of the Documents module.
func DocumentProposalKinds(s *DocumentLibrary, tr *i18n.Bundle) map[string]ProposalKind {
	return map[string]ProposalKind{
		ProposalDocumentPublish: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in DocumentPublishPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				d, e, err := s.proposed(ctx, in)
				if err != nil {
					return nil, "", err
				}
				p := documentPreview(d, e)
				id := "document_publish"
				if p.Replaces {
					id = "document_replace"
				}
				return p, roleSummary(tr, lang, id, map[string]any{"title": d.Title}, ProposalDocumentPublish+" "+d.Title), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in DocumentPublishPayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				d, err := s.publish(ctx, in, a)
				if err != nil {
					return nil, err
				}
				return map[string]any{"document": d.ID, "visibility": string(d.Visibility), "link": s.Link(d)}, nil
			},
		},
		ProposalDocumentDelete: {
			Check: func(ctx context.Context, raw json.RawMessage, lang string) (any, string, error) {
				var in DocumentDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, "", err
				}
				d, err := s.Get(ctx, in.DocumentID)
				if err != nil {
					return nil, "", err
				}
				e, _ := d.Current()
				return documentPreview(d, e), roleSummary(tr, lang, "document_delete", map[string]any{"title": d.Title},
					ProposalDocumentDelete+" "+d.Title), nil
			},
			Apply: func(ctx context.Context, raw json.RawMessage, a Actor) (any, error) {
				var in DocumentDeletePayload
				if err := json.Unmarshal(raw, &in); err != nil {
					return nil, err
				}
				if err := s.Delete(ctx, in.DocumentID, a); err != nil {
					return nil, err
				}
				return map[string]any{"document": in.DocumentID, "deleted": true}, nil
			},
		},
	}
}
