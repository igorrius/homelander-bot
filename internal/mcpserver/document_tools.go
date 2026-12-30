package mcpserver

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/igorrius/homelander-bot/internal/domain"
)

type (
	documentEditionOut struct {
		ID       int64     `json:"id"`
		Kind     string    `json:"kind" jsonschema:"pdf, image, word, excel or link"`
		FileName string    `json:"file_name,omitempty"`
		Size     int64     `json:"size,omitempty" jsonschema:"bytes"`
		URL      string    `json:"url,omitempty" jsonschema:"of a link to another site"`
		AddedAt  time.Time `json:"added_at"`
		State    string    `json:"state" jsonschema:"current, earlier or waiting (for an admin to apply the proposal)"`
	}
	documentOut struct {
		ID          int64                `json:"id"`
		Title       string               `json:"title"`
		Section     string               `json:"section,omitempty"`
		Description string               `json:"description,omitempty"`
		Date        string               `json:"date,omitempty"`
		Visibility  string               `json:"visibility"`
		Link        string               `json:"link" jsonschema:"the permanent link: it stays the same when the file or the visibility changes"`
		Editions    []documentEditionOut `json:"editions"`
		Proposal    *proposalRef         `json:"proposal,omitempty" jsonschema:"what waits for an admin: give them its admin_url"`
	}
	documentSectionIO struct {
		ID   int64  `json:"id,omitempty" jsonschema:"omit for a new section"`
		Name string `json:"name"`
	}
	documentListOut struct {
		Sections  []documentSectionIO `json:"sections" jsonschema:"in the order people see them"`
		Documents []documentOut       `json:"documents"`
	}
	documentFileIn struct {
		Name string `json:"name" jsonschema:"the file's name, such as statut.pdf"`
		Data string `json:"data" jsonschema:"the file in base64"`
	}
	documentFileOut struct {
		FileID   int64  `json:"file_id" jsonschema:"for document_save, within a day"`
		FileName string `json:"file_name"`
		Size     int64  `json:"size"`
		Kind     string `json:"kind"`
	}
	documentLinkOut struct {
		URL       string    `json:"url"`
		ExpiresAt time.Time `json:"expires_at"`
		Command   string    `json:"command" jsonschema:"how to send the file; the answer has fileId for document_save"`
	}
	documentSaveIn struct {
		ID          int64   `json:"id,omitempty" jsonschema:"omit to add a document; with it, omitted fields stay"`
		Title       *string `json:"title,omitempty" jsonschema:"up to 200 characters; required for a new one"`
		Section     *string `json:"section,omitempty" jsonschema:"the section's name; a new name makes a new section at the end, an empty one takes the document out of its section"`
		Description *string `json:"description,omitempty" jsonschema:"a line or two under the title, up to 1000 characters"`
		Date        *string `json:"date,omitempty" jsonschema:"the paper's own date, YYYY-MM-DD"`
		Visibility  *string `json:"visibility,omitempty" jsonschema:"residents (the default), admins or public (everyone, with no sign-in: a proposal)"`
		FileID      int64   `json:"file_id,omitempty" jsonschema:"from document_upload or an upload link; with id, replaces the file and keeps the permanent link"`
		URL         string  `json:"url,omitempty" jsonschema:"instead of a file: the address of a paper kept on another site"`
		Note        string  `json:"note,omitempty" jsonschema:"why, for the admin who decides"`
	}
	documentSectionsIn struct {
		Sections []documentSectionIO `json:"sections" jsonschema:"every section, in the new order (document_list has their ids); one left out is removed and its documents stay without a section"`
	}
	documentSectionsOut struct {
		Sections []documentSectionIO `json:"sections"`
	}
	documentDeleteIn struct {
		ID   int64  `json:"id"`
		Note string `json:"note,omitempty" jsonschema:"why, for the admin"`
	}
)

func toDocumentSections(list []domain.DocumentSection) []documentSectionIO {
	out := make([]documentSectionIO, 0, len(list))
	for _, x := range list {
		out = append(out, documentSectionIO(x))
	}
	return out
}

func (t tools) documentOut(d domain.CommunityDocument, secs []domain.DocumentSection) documentOut {
	out := documentOut{ID: d.ID, Title: d.Title, Description: d.Description, Date: d.Date, Visibility: string(d.Visibility),
		Link: t.d.Documents.Link(d), Editions: []documentEditionOut{}}
	for _, x := range secs {
		if d.SectionID != nil && x.ID == *d.SectionID {
			out.Section = x.Name
		}
	}
	cur, _ := d.Current()
	for _, e := range d.Editions {
		x := documentEditionOut{ID: e.ID, Kind: e.Kind(), URL: e.URL, AddedAt: e.AddedAt, State: "earlier"}
		switch {
		case e.PublishedAt == nil:
			x.State = "waiting"
		case e.ID == cur.ID:
			x.State = "current"
		}
		if e.File != nil {
			x.FileName, x.Size = e.File.FileName, e.File.Size
		}
		out.Editions = append(out.Editions, x)
	}
	return out
}

func (t tools) addDocuments(s *mcp.Server) {
	d := t.d.Documents
	mcp.AddTool(s, &mcp.Tool{Name: "document_list", Description: "The community's documents (the Documents module): sections in their order and every document " +
		"with who sees it, its permanent link and its editions. Site pages read the data items documents.list (for everyone) and documents.residents instead."},
		handler(t, func(ctx context.Context, _ domain.Actor, _ struct{}) (documentListOut, error) {
			secs, docs, err := d.All(ctx)
			out := documentListOut{Sections: toDocumentSections(secs), Documents: make([]documentOut, 0, len(docs))}
			for _, x := range docs {
				out.Documents = append(out.Documents, t.documentOut(x, secs))
			}
			return out, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "document_upload", Description: "Upload a file for a document: PDF, JPEG, PNG, WebP, .docx or .xlsx without macros. " +
		"Nobody sees it until document_save takes its file_id; one nothing takes is deleted after a day. For a file over a few MB use document_upload_link."},
		handler(t, func(ctx context.Context, a domain.Actor, in documentFileIn) (documentFileOut, error) {
			b, err := base64.StdEncoding.DecodeString(in.Data)
			if err != nil {
				return documentFileOut{}, inputError("data: not base64")
			}
			f, err := d.UploadFile(ctx, domain.UploadFile{Name: in.Name, Data: b}, a)
			return documentFileOut{FileID: f.ID, FileName: f.FileName, Size: f.Size, Kind: f.Kind()}, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "document_upload_link", Description: "A link that takes one file (up to 25 MB) by HTTP for half an hour, when you can run a command " +
		"such as curl: the file does not go through this conversation. Without a way to send it, ask the admin to upload the file in the panel."},
		handler(t, func(ctx context.Context, a domain.Actor, _ struct{}) (documentLinkOut, error) {
			token, exp, err := d.UploadLink(ctx, a)
			if err != nil {
				return documentLinkOut{}, err
			}
			u := strings.TrimRight(t.d.PublicURL, "/") + "/api/v1/document-uploads/" + token + "/"
			return documentLinkOut{URL: u, ExpiresAt: exp, Command: fmt.Sprintf("curl -T <file> '%s' (keep the slash at the end: curl adds the file's name)", u)}, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "document_save", Description: "Add a document or change one. For residents or admins it happens at once. Anything everyone would see " +
		"is a proposal: until an admin applies it, a new document is for admins only, one becoming public stays for whom it was, and a public document keeps its present file. " +
		"Agree with the admin who should see the paper, and look it through for surnames, phones, flat numbers and signatures before asking for public."},
		handler(t, func(ctx context.Context, a domain.Actor, in documentSaveIn) (documentOut, error) {
			x := domain.DocumentInput{Title: in.Title, Section: in.Section, Description: in.Description, Date: in.Date, FileID: in.FileID, URL: in.URL}
			if in.Visibility != nil {
				v := domain.Visibility(*in.Visibility)
				x.Visibility = &v
			}
			if t.d.Proposals == nil && x.Visibility != nil && *x.Visibility == domain.VisPublic {
				return documentOut{}, plainError("showing a document to everyone needs an admin's approval, and proposals are not available on this server; ask the admin to do it in the panel")
			}
			saved, ask, err := d.SaveByAgent(ctx, in.ID, x, a)
			if err != nil {
				return documentOut{}, err
			}
			secs, _, err := d.All(ctx)
			if err != nil {
				return documentOut{}, err
			}
			out := t.documentOut(saved, secs)
			if ask != nil {
				p, err := t.propose(ctx, domain.ProposalDocumentPublish, domain.CommunityDocumentTarget(saved.ID), ask, in.Note, a)
				if err != nil {
					return out, err
				}
				out.Proposal = &p
			}
			return out, nil
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "document_sections_save", Description: "Set the sections of the documents: rename, reorder, add, remove. Send the whole list."},
		handler(t, func(ctx context.Context, a domain.Actor, in documentSectionsIn) (documentSectionsOut, error) {
			list := make([]domain.DocumentSection, 0, len(in.Sections))
			for _, x := range in.Sections {
				list = append(list, domain.DocumentSection(x))
			}
			list, err := d.SaveSections(ctx, list, a)
			return documentSectionsOut{Sections: toDocumentSections(list)}, err
		}))
	mcp.AddTool(s, &mcp.Tool{Name: "document_delete", Description: "Ask to delete a document with its files: a proposal, give the admin the admin_url. Its link stops working for good. " +
		"To only hide it from people, set visibility to admins with document_save."},
		handler(t, func(ctx context.Context, a domain.Actor, in documentDeleteIn) (proposalRef, error) {
			return t.propose(ctx, domain.ProposalDocumentDelete, domain.CommunityDocumentTarget(in.ID), domain.DocumentDeletePayload{DocumentID: in.ID}, in.Note, a)
		}))
}
