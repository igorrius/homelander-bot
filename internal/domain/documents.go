package domain

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// The Documents module: the community's own papers (charter, estimates, reports, contracts) in sections, each for
// everyone, residents or admins. A document is a file in the one file store or a link to another site. Its permanent
// link (/documents/<code>) stays the same when the file is replaced or the visibility changes; earlier editions stay
// for those who manage documents. Files are never served from the store (S3) directly, so access ends at once.

const (
	// DocumentsCode is the module's code.
	DocumentsCode = "documents"
	// DocumentsListKey holds the documents for everyone.
	DocumentsListKey = "documents.list"
	// DocumentsResidentsKey holds those for residents; it never repeats the first one, since a data item has one visibility.
	DocumentsResidentsKey = "documents.residents"
	// DocumentsPath starts a document's permanent link.
	DocumentsPath = "/documents/"

	// DocumentUploadTTL is how long a one-time upload link works.
	DocumentUploadTTL = 30 * time.Minute

	maxDocuments        = 2000
	maxDocumentSections = 50
	maxSectionName      = 80
	maxDocumentTitle    = 200
	maxDocumentNote     = 1000
	maxDocumentURL      = 2000
	maxUploadLinks      = 200
	documentKindLink    = "link"
)

// DocumentsOwner owns the module's data items.
var DocumentsOwner = ModuleOwner(DocumentsCode)

// Audit actions of the module.
const (
	ActLibraryCreated        = "library.created"
	ActLibraryUpdated        = "library.updated"
	ActLibraryDeleted        = "library.deleted"
	ActLibraryEdition        = "library.edition_added"
	ActLibraryEditionDeleted = "library.edition_deleted"
	ActLibrarySections       = "library.sections_saved"
)

// CommunityDocumentTarget is the audit target of a document.
func CommunityDocumentTarget(id int64) string {
	return "community_document:" + strconv.FormatInt(id, 10)
}

// DocumentSection groups documents; sections go in the order admins give them.
type DocumentSection struct {
	ID   int64
	Name string
}

// DocumentEdition is one file (or link) a document had.
type DocumentEdition struct {
	ID         int64
	DocumentID int64
	File       *StoredFile // nil: a link
	URL        string
	AddedAt    time.Time
	// PublishedAt is when it became the document's current edition; nil: an agent's, waiting for an admin.
	PublishedAt *time.Time
}

// Kind is pdf, image, word, excel or link.
func (e DocumentEdition) Kind() string {
	if e.File == nil {
		return documentKindLink
	}
	return e.File.Kind()
}

// CommunityDocument is a document of the community with its editions.
type CommunityDocument struct {
	ID          int64
	Code        string
	SectionID   *int64
	Title       string
	Description string
	Date        string // the paper's own date, YYYY-MM-DD; "": not given
	Visibility  Visibility
	CreatedAt   time.Time
	UpdatedAt   time.Time
	// Editions are the ones not deleted, newest first; the waiting ones before the published.
	Editions []DocumentEdition
}

// Current is the edition people open; false when nothing is published.
func (d CommunityDocument) Current() (DocumentEdition, bool) {
	for _, e := range d.Editions {
		if e.PublishedAt != nil {
			return e, true
		}
	}
	return DocumentEdition{}, false
}

func (d CommunityDocument) edition(id int64) (DocumentEdition, bool) {
	i := slices.IndexFunc(d.Editions, func(e DocumentEdition) bool { return e.ID == id })
	if i < 0 {
		return DocumentEdition{}, false
	}
	return d.Editions[i], true
}

// DocumentLibraryRepo stores sections, documents and their editions. Deleted documents are never returned.
type DocumentLibraryRepo interface {
	Sections(ctx context.Context) ([]DocumentSection, error)
	// SaveSections makes list the sections, in its order: an id of 0 is a new one, and one left out is removed (its
	// documents stay, without a section). It fills the new ids in.
	SaveSections(ctx context.Context, list []DocumentSection) error
	Documents(ctx context.Context) ([]CommunityDocument, error)
	Document(ctx context.Context, id int64) (CommunityDocument, error)
	DocumentByCode(ctx context.Context, code string) (CommunityDocument, error)
	CreateDocument(ctx context.Context, d *CommunityDocument) error
	UpdateDocument(ctx context.Context, d CommunityDocument) error
	DeleteDocument(ctx context.Context, id int64, at time.Time) error
	AddEdition(ctx context.Context, e *DocumentEdition) error
	PublishEdition(ctx context.Context, id int64, at time.Time) error
	DeleteEdition(ctx context.Context, id int64, at time.Time) error
}

// DocumentInput changes a document; nil fields stay. A new one needs a title and a file or a link.
type DocumentInput struct {
	Title       *string
	Section     *string // by name; a new name makes a section, "" is none
	Description *string
	Date        *string
	Visibility  *Visibility
	FileID      int64  // an upload (UploadFile) that nothing took yet
	URL         string // or a link to another site
}

func (in DocumentInput) hasSource() bool { return in.FileID != 0 || in.URL != "" }

// DocumentGroup is a section with the documents a reader may open.
type DocumentGroup struct {
	Section   DocumentSection // zero: the documents without a section
	Documents []CommunityDocument
}

// DocumentShelf is the list as a reader gets it.
type DocumentShelf struct {
	Groups []DocumentGroup
	// SignIn: there are more for residents, and the reader is not signed in.
	SignIn bool
}

type uploadLink struct {
	userID  int64
	expires time.Time
}

// DocumentLibrary is the Documents module.
type DocumentLibrary struct {
	R         Repos
	Now       Clock
	Modules   *ModuleService
	Data      *DataService
	Files     *FileService
	PublicURL string

	// One-time upload links by token. They live half an hour, so a restart may forget them.
	mu    sync.Mutex
	links map[string]uploadLink
}

// Def is the module's registry entry: off by default.
func (s *DocumentLibrary) Def() ModuleDef {
	return ModuleDef{Code: DocumentsCode, NameKey: "modules.documents.name", DescriptionKey: "modules.documents.description",
		Nav:    []ModuleNav{{Key: "documents", Path: "/my/documents", LabelKey: "cabinet.nav.documents", Icon: "documents"}},
		Ensure: s.ensure}
}

// Link is a document's permanent link.
func (s *DocumentLibrary) Link(d CommunityDocument) string {
	return strings.TrimRight(s.PublicURL, "/") + DocumentsPath + d.Code
}

func (s *DocumentLibrary) audit(ctx context.Context, a Actor, action, target string, details map[string]any) error {
	return s.R.Audit.Add(ctx, AuditEntry{At: s.Now(), ActorUserID: a.UserID, ActorService: a.Service, Action: action,
		Target: target, Details: a.AuditDetails(details), IP: a.IP})
}

// All returns every section and document, newest documents first, for those who manage them.
func (s *DocumentLibrary) All(ctx context.Context) ([]DocumentSection, []CommunityDocument, error) {
	if err := s.Modules.Require(ctx, DocumentsCode); err != nil {
		return nil, nil, err
	}
	return s.all(ctx)
}

func (s *DocumentLibrary) all(ctx context.Context) ([]DocumentSection, []CommunityDocument, error) {
	secs, err := s.R.Library.Sections(ctx)
	if err != nil {
		return nil, nil, err
	}
	docs, err := s.R.Library.Documents(ctx)
	if err != nil {
		return nil, nil, err
	}
	slices.SortStableFunc(docs, func(a, b CommunityDocument) int {
		return cmp.Or(strings.Compare(b.Date, a.Date), cmp.Compare(b.ID, a.ID))
	})
	return secs, docs, nil
}

// Get returns a document with its editions, for those who manage documents.
func (s *DocumentLibrary) Get(ctx context.Context, id int64) (CommunityDocument, error) {
	if err := s.Modules.Require(ctx, DocumentsCode); err != nil {
		return CommunityDocument{}, err
	}
	return s.R.Library.Document(ctx, id)
}

// Shelf is what a reader sees: everyone's documents, and residents' for a resident. The admins' ones are only in the
// panel.
func (s *DocumentLibrary) Shelf(ctx context.Context, v Viewer) (DocumentShelf, error) {
	secs, docs, err := s.All(ctx)
	if err != nil {
		return DocumentShelf{}, err
	}
	resident := v.User != nil && CanReadResidents(*v.User)
	var out DocumentShelf
	for _, sec := range append(secs, DocumentSection{}) {
		g := DocumentGroup{Section: sec}
		for _, d := range docs {
			if _, ok := d.Current(); !ok || derefID(d.SectionID) != sec.ID {
				continue
			}
			switch {
			case d.Visibility == VisPublic, d.Visibility == VisResidents && resident:
				g.Documents = append(g.Documents, d)
			case d.Visibility == VisResidents && v.User == nil:
				out.SignIn = true
			}
		}
		if len(g.Documents) > 0 {
			out.Groups = append(out.Groups, g)
		}
	}
	return out, nil
}

func derefID(p *int64) int64 {
	if p == nil {
		return 0
	}
	return *p
}

// Open finds a document by its permanent link for a reader. A guest gets ErrNeedsLogin for whatever is not for
// everyone; someone signed in ErrResidentsOnly or ErrNotFound.
func (s *DocumentLibrary) Open(ctx context.Context, code string, v Viewer) (CommunityDocument, DocumentEdition, error) {
	fail := func(err error) (CommunityDocument, DocumentEdition, error) {
		return CommunityDocument{}, DocumentEdition{}, err
	}
	if on, err := s.Modules.Enabled(ctx, DocumentsCode); err != nil || !on {
		return fail(errors.Join(ErrNotFound, err))
	}
	d, err := s.R.Library.DocumentByCode(ctx, code)
	if err != nil {
		return fail(err)
	}
	e, ok := d.Current()
	switch {
	case !ok:
		return fail(ErrNotFound)
	case d.Visibility == VisPublic:
	case v.User == nil:
		return fail(ErrNeedsLogin)
	case v.User.Can(PermDocumentsManage):
	case d.Visibility != VisResidents:
		return fail(ErrNotFound)
	case !CanReadResidents(*v.User):
		return fail(ErrResidentsOnly)
	}
	return d, e, nil
}

// Bytes opens the file of an edition Open returned.
func (s *DocumentLibrary) Bytes(ctx context.Context, e DocumentEdition) (StoredFile, io.ReadCloser, error) {
	if e.File == nil {
		return StoredFile{}, nil, ErrNotFound
	}
	f, err := s.Files.Live(ctx, FileOwnerDocuments, e.File.ID)
	if err != nil {
		return StoredFile{}, nil, err
	}
	rc, err := s.Files.Store.Open(f.StoredName)
	return f, rc, err
}

// UploadFile keeps a file until a document takes it; one nothing takes is deleted after a day.
func (s *DocumentLibrary) UploadFile(ctx context.Context, in UploadFile, a Actor) (StoredFile, error) {
	if err := s.Modules.Require(ctx, DocumentsCode); err != nil {
		return StoredFile{}, err
	}
	v := validation{}
	contentType, name := checkLibraryFile(v, in)
	if err := v.err(); err != nil {
		return StoredFile{}, err
	}
	return s.Files.keep(ctx, FileOwnerDocuments, derefID(a.UserID), name, contentType, in.Data, FileUsage{})
}

// UploadLink makes a link that takes one file for a person, for an agent whose tools cannot carry a big one.
func (s *DocumentLibrary) UploadLink(ctx context.Context, a Actor) (token string, expires time.Time, err error) {
	if err := s.Modules.Require(ctx, DocumentsCode); err != nil {
		return "", time.Time{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.links == nil {
		s.links = map[string]uploadLink{}
	}
	for t, l := range s.links {
		if !s.Now().Before(l.expires) {
			delete(s.links, t)
		}
	}
	if len(s.links) >= maxUploadLinks {
		return "", time.Time{}, ErrRateLimited
	}
	token, expires = rand.Text(), s.Now().Add(DocumentUploadTTL)
	s.links[token] = uploadLink{userID: derefID(a.UserID), expires: expires}
	return token, expires, nil
}

// UploadLinkOpen reports whether a token still takes a file, before the file is read.
func (s *DocumentLibrary) UploadLinkOpen(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.links[token]
	return ok && s.Now().Before(l.expires)
}

// UploadByLink keeps the file sent to an upload link. The link works once; a refused file does not use it up.
func (s *DocumentLibrary) UploadByLink(ctx context.Context, token string, in UploadFile, ip string) (StoredFile, error) {
	s.mu.Lock()
	l, ok := s.links[token]
	delete(s.links, token)
	s.mu.Unlock()
	if !ok || !s.Now().Before(l.expires) {
		return StoredFile{}, ErrNotFound
	}
	// The person may have lost the right since the link was made.
	u, err := s.R.Users.Get(ctx, l.userID)
	if err != nil {
		return StoredFile{}, err
	}
	if !u.Can(PermDocumentsManage) {
		return StoredFile{}, ErrNotFound
	}
	f, err := s.UploadFile(ctx, in, Actor{UserID: &l.userID, IP: ip})
	if err != nil {
		s.mu.Lock()
		s.links[token] = l
		s.mu.Unlock()
	}
	return f, err
}

func (in *DocumentInput) check(isNew bool) error {
	v := validation{}
	text := func(field string, p **string, limit int, required bool) {
		if *p == nil {
			if required && isNew {
				v.add(field, "required")
			}
			return
		}
		t := strings.TrimSpace(**p)
		*p = &t
		switch {
		case t == "" && required:
			v.add(field, "required")
		case utf8.RuneCountInString(t) > limit:
			v.add(field, "too_long")
		}
	}
	text("title", &in.Title, maxDocumentTitle, true)
	text("section", &in.Section, maxSectionName, false)
	text("description", &in.Description, maxDocumentNote, false)
	text("date", &in.Date, len(time.DateOnly), false)
	if in.Date != nil && *in.Date != "" {
		if _, err := time.Parse(time.DateOnly, *in.Date); err != nil {
			v.add("date", "invalid")
		}
	}
	if in.Visibility != nil && !in.Visibility.Valid() {
		v.add("visibility", "invalid")
	}
	in.URL = strings.TrimSpace(in.URL)
	if in.URL != "" {
		u, err := url.Parse(in.URL)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil || len(in.URL) > maxDocumentURL {
			v.add("url", "invalid")
		}
	}
	switch {
	case in.FileID != 0 && in.URL != "":
		v.add("file", "file_or_url")
	case isNew && !in.hasSource():
		v.add("file", "required")
	}
	return v.err()
}

// Save creates (id 0) or changes a document. A new one is for residents unless in says otherwise; a new file or link
// becomes the current edition at once.
func (s *DocumentLibrary) Save(ctx context.Context, id int64, in DocumentInput, a Actor) (CommunityDocument, error) {
	d, _, err := s.save(ctx, id, in, a, false)
	return d, err
}

// SaveByAgent is Save for an AI agent, which never shows everyone something new by itself: what it wants to publish
// comes back as a payload for a proposal (nil: nothing waits). Until an admin applies it, a new document is for admins
// only, one becoming public stays for whom it was, and a public one keeps its present file.
func (s *DocumentLibrary) SaveByAgent(ctx context.Context, id int64, in DocumentInput, a Actor) (CommunityDocument, *DocumentPublishPayload, error) {
	d, held, err := s.save(ctx, id, in, a, true)
	if err != nil || held == 0 {
		return d, nil, err
	}
	return d, &DocumentPublishPayload{DocumentID: d.ID, EditionID: held}, nil
}

// save returns the id of the edition an agent asks to show everyone, 0 when nothing waits.
func (s *DocumentLibrary) save(ctx context.Context, id int64, in DocumentInput, a Actor, agent bool) (CommunityDocument, int64, error) {
	if err := s.Modules.Require(ctx, DocumentsCode); err != nil {
		return CommunityDocument{}, 0, err
	}
	if err := in.check(id == 0); err != nil {
		return CommunityDocument{}, 0, err
	}
	var d CommunityDocument
	var held int64
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		now := s.Now()
		var err error
		if id != 0 {
			if d, err = s.R.Library.Document(ctx, id); err != nil {
				return err
			}
		} else {
			d = CommunityDocument{Code: strings.ToLower(rand.Text()[:16]), Visibility: VisResidents, CreatedAt: now}
		}
		was := d
		if in.Title != nil {
			d.Title = *in.Title
		}
		if in.Description != nil {
			d.Description = *in.Description
		}
		if in.Date != nil {
			d.Date = *in.Date
		}
		if in.Visibility != nil {
			d.Visibility = *in.Visibility
		}
		if in.Section != nil {
			if d.SectionID, err = s.sectionByName(ctx, *in.Section); err != nil {
				return err
			}
		}
		// wait: the agent asks for something everyone would see.
		opens := d.Visibility == VisPublic && (id == 0 || was.Visibility != VisPublic)
		wait := agent && d.Visibility == VisPublic && (opens || in.hasSource())
		publish := now
		waitEdition := wait && !opens // a public document gets another file: the present one stays
		if wait && opens {
			d.Visibility = was.Visibility
			if id == 0 {
				d.Visibility = VisAdmins
			}
		}
		d.UpdatedAt = now
		if id == 0 {
			docs, err := s.R.Library.Documents(ctx)
			if err != nil {
				return err
			}
			if len(docs) >= maxDocuments {
				return &ValidationError{Fields: map[string]string{"document": "too_many"}}
			}
			if err := s.R.Library.CreateDocument(ctx, &d); err != nil {
				return err
			}
			if err := s.audit(ctx, a, ActLibraryCreated, CommunityDocumentTarget(d.ID), map[string]any{"visibility": string(d.Visibility)}); err != nil {
				return err
			}
		} else {
			if err := s.R.Library.UpdateDocument(ctx, d); err != nil {
				return err
			}
			if changed := changedFields(was, d); len(changed) > 0 {
				if err := s.audit(ctx, a, ActLibraryUpdated, CommunityDocumentTarget(d.ID), changed); err != nil {
					return err
				}
			}
		}
		if in.hasSource() {
			e := DocumentEdition{DocumentID: d.ID, URL: in.URL, AddedAt: now, PublishedAt: &publish}
			if waitEdition {
				e.PublishedAt = nil
			}
			details := map[string]any{"url": in.URL}
			if in.FileID != 0 {
				f, err := s.Files.Live(ctx, FileOwnerDocuments, in.FileID)
				if errors.Is(err, ErrNotFound) || (err == nil && f.AttachedAt != nil) {
					return &ValidationError{Fields: map[string]string{"file": "not_found"}}
				} else if err != nil {
					return err
				}
				if err := s.R.Files.AttachFiles(ctx, []int64{f.ID}, now); err != nil {
					return err
				}
				e.File = &f
				details = map[string]any{"fileName": f.FileName, "size": f.Size}
			}
			if err := s.R.Library.AddEdition(ctx, &e); err != nil {
				return err
			}
			if waitEdition {
				details["waiting"] = true
			}
			if err := s.audit(ctx, a, ActLibraryEdition, CommunityDocumentTarget(d.ID), details); err != nil {
				return err
			}
			if wait {
				held = e.ID
			}
		}
		if d, err = s.R.Library.Document(ctx, d.ID); err != nil {
			return err
		}
		if wait && held == 0 {
			cur, ok := d.Current()
			if !ok {
				return ErrConflict
			}
			held = cur.ID
		}
		return s.refresh(ctx)
	})
	if err != nil {
		return CommunityDocument{}, 0, err
	}
	if in.FileID != 0 {
		s.Files.Attached()
	}
	return d, held, nil
}

func changedFields(was, d CommunityDocument) map[string]any {
	out := map[string]any{}
	if was.Title != d.Title {
		out["title"] = d.Title
	}
	if was.Description != d.Description {
		out["description"] = d.Description
	}
	if was.Date != d.Date {
		out["date"] = d.Date
	}
	if derefID(was.SectionID) != derefID(d.SectionID) {
		out["section"] = derefID(d.SectionID)
	}
	if was.Visibility != d.Visibility {
		out["visibility"], out["visibilityWas"] = string(d.Visibility), string(was.Visibility)
	}
	return out
}

func (s *DocumentLibrary) sectionByName(ctx context.Context, name string) (*int64, error) {
	if name == "" {
		return nil, nil
	}
	secs, err := s.R.Library.Sections(ctx)
	if err != nil {
		return nil, err
	}
	for _, x := range secs {
		if strings.EqualFold(x.Name, name) {
			return &x.ID, nil
		}
	}
	if len(secs) >= maxDocumentSections {
		return nil, &ValidationError{Fields: map[string]string{"section": "too_many"}}
	}
	secs = append(secs, DocumentSection{Name: name})
	if err := s.R.Library.SaveSections(ctx, secs); err != nil {
		return nil, err
	}
	return &secs[len(secs)-1].ID, nil
}

// SaveSections sets the sections and their order. One left out is removed; its documents stay, without a section.
func (s *DocumentLibrary) SaveSections(ctx context.Context, list []DocumentSection, a Actor) ([]DocumentSection, error) {
	if err := s.Modules.Require(ctx, DocumentsCode); err != nil {
		return nil, err
	}
	list = slices.Clone(list)
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		have, err := s.R.Library.Sections(ctx)
		if err != nil {
			return err
		}
		v := validation{}
		if len(list) > maxDocumentSections {
			v.add("sections", "too_many")
		}
		names, ids := map[string]bool{}, map[int64]bool{}
		for i := range list {
			x := &list[i]
			x.Name = strings.TrimSpace(x.Name)
			field, key := "sections."+strconv.Itoa(i), strings.ToLower(x.Name)
			switch {
			case x.Name == "":
				v.add(field, "required")
			case utf8.RuneCountInString(x.Name) > maxSectionName:
				v.add(field, "too_long")
			case names[key]:
				v.add(field, "taken")
			case x.ID != 0 && (ids[x.ID] || !slices.ContainsFunc(have, func(h DocumentSection) bool { return h.ID == x.ID })):
				v.add(field, "not_found")
			}
			names[key], ids[x.ID] = true, true
		}
		if err := v.err(); err != nil {
			return err
		}
		if err := s.R.Library.SaveSections(ctx, list); err != nil {
			return err
		}
		all := make([]string, 0, len(list))
		for _, x := range list {
			all = append(all, x.Name)
		}
		if err := s.audit(ctx, a, ActLibrarySections, ModuleTarget(DocumentsCode), map[string]any{"sections": all}); err != nil {
			return err
		}
		return s.refresh(ctx)
	})
	if err != nil {
		return nil, err
	}
	return list, nil
}

// Delete takes a document away: its link stops working and its files are deleted; the record stays in the log.
func (s *DocumentLibrary) Delete(ctx context.Context, id int64, a Actor) error {
	if err := s.Modules.Require(ctx, DocumentsCode); err != nil {
		return err
	}
	var d CommunityDocument
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		if d, err = s.R.Library.Document(ctx, id); err != nil {
			return err
		}
		// Logged first, while the document still has its name.
		if err := s.audit(ctx, a, ActLibraryDeleted, CommunityDocumentTarget(id), map[string]any{"title": d.Title,
			"visibility": string(d.Visibility), "editions": len(d.Editions)}); err != nil {
			return err
		}
		if err := s.R.Library.DeleteDocument(ctx, id, s.Now()); err != nil {
			return err
		}
		return s.refresh(ctx)
	})
	if err != nil {
		return err
	}
	for _, e := range d.Editions {
		if err := s.dropFile(ctx, e, a); err != nil {
			return err
		}
	}
	return nil
}

// DeleteEdition removes an earlier or a waiting edition with its file (one uploaded by mistake, say); the current one
// is replaced, not deleted.
func (s *DocumentLibrary) DeleteEdition(ctx context.Context, id, editionID int64, a Actor) error {
	if err := s.Modules.Require(ctx, DocumentsCode); err != nil {
		return err
	}
	var e DocumentEdition
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		d, err := s.R.Library.Document(ctx, id)
		if err != nil {
			return err
		}
		var ok bool
		if e, ok = d.edition(editionID); !ok {
			return ErrNotFound
		}
		if cur, ok := d.Current(); ok && cur.ID == e.ID {
			return &ValidationError{Fields: map[string]string{"edition": "current"}}
		}
		if err := s.R.Library.DeleteEdition(ctx, e.ID, s.Now()); err != nil {
			return err
		}
		return s.audit(ctx, a, ActLibraryEditionDeleted, CommunityDocumentTarget(id), map[string]any{"edition": e.ID, "url": e.URL})
	})
	if err != nil {
		return err
	}
	return s.dropFile(ctx, e, a)
}

func (s *DocumentLibrary) dropFile(ctx context.Context, e DocumentEdition, a Actor) error {
	if e.File == nil {
		return nil
	}
	err := s.Files.Delete(ctx, FileOwnerDocuments, e.File.ID, AuditEntry{ActorUserID: a.UserID, ActorService: a.Service, IP: a.IP})
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// publish shows an edition of a document to everyone: what an agent proposed and an admin applied.
func (s *DocumentLibrary) publish(ctx context.Context, p DocumentPublishPayload, a Actor) (CommunityDocument, error) {
	if err := s.Modules.Require(ctx, DocumentsCode); err != nil {
		return CommunityDocument{}, err
	}
	var d CommunityDocument
	err := s.R.Tx.InTx(ctx, func(ctx context.Context) error {
		var err error
		var e DocumentEdition
		if d, e, err = s.proposed(ctx, p); err != nil {
			return err
		}
		was := d
		if e.PublishedAt == nil {
			if err := s.R.Library.PublishEdition(ctx, e.ID, s.Now()); err != nil {
				return err
			}
		}
		d.Visibility, d.UpdatedAt = VisPublic, s.Now()
		if err := s.R.Library.UpdateDocument(ctx, d); err != nil {
			return err
		}
		details := changedFields(was, d)
		details["edition"] = e.ID
		if err := s.audit(ctx, a, ActLibraryUpdated, CommunityDocumentTarget(d.ID), details); err != nil {
			return err
		}
		if d, err = s.R.Library.Document(ctx, d.ID); err != nil {
			return err
		}
		return s.refresh(ctx)
	})
	return d, err
}

// proposed is the document and the edition a proposal names; ErrConflict when another file took its place since, so
// an admin never opens to everyone something else than they were shown.
func (s *DocumentLibrary) proposed(ctx context.Context, p DocumentPublishPayload) (CommunityDocument, DocumentEdition, error) {
	d, err := s.Get(ctx, p.DocumentID)
	if err != nil {
		return CommunityDocument{}, DocumentEdition{}, err
	}
	e, ok := d.edition(p.EditionID)
	if !ok {
		return CommunityDocument{}, DocumentEdition{}, ErrNotFound
	}
	if cur, ok := d.Current(); e.PublishedAt != nil && (!ok || cur.ID != e.ID) {
		return CommunityDocument{}, DocumentEdition{}, ErrConflict
	}
	return d, e, nil
}

var documentColumns = []DataColumn{
	{Name: "section", Label: "Section", Type: DataText},
	{Name: "title", Label: "Title", Type: DataText},
	{Name: "description", Label: "Description", Type: DataText},
	{Name: "date", Label: "Date", Type: DataText},
	{Name: "type", Label: "Type", Type: DataText},
	{Name: "size", Label: "Size, bytes", Type: DataNumber},
	{Name: "url", Label: "Link", Type: DataURL},
}

// ensure creates the module's two lists when they are missing and fills them.
func (s *DocumentLibrary) ensure(ctx context.Context) error {
	const rest = " date is YYYY-MM-DD or empty; type is pdf, image, word, excel or link. Kept by the module."
	for _, t := range []struct {
		key, description string
		vis              Visibility
	}{
		{DocumentsListKey, "The community's documents for everyone, in the order of their sections." + rest, VisPublic},
		{DocumentsResidentsKey, "The community's documents for residents only (those for everyone are in " + DocumentsListKey + ")." + rest, VisResidents},
	} {
		if _, err := s.Data.EnsureOwnedTable(ctx, DocumentsOwner, t.key, t.description, slices.Clone(documentColumns), t.vis); err != nil {
			return err
		}
	}
	return s.refresh(ctx)
}

// refresh rewrites the two lists; call it in the transaction of a change.
func (s *DocumentLibrary) refresh(ctx context.Context) error {
	secs, docs, err := s.all(ctx)
	if err != nil {
		return err
	}
	rows := map[Visibility][]DataRow{}
	for _, sec := range append(secs, DocumentSection{}) {
		for _, d := range docs {
			e, ok := d.Current()
			if !ok || derefID(d.SectionID) != sec.ID {
				continue
			}
			cells := map[string]json.RawMessage{"section": jsonString(sec.Name), "title": jsonString(d.Title),
				"description": jsonString(d.Description), "date": jsonString(d.Date), "type": jsonString(e.Kind()), "url": jsonString(s.Link(d))}
			if e.File != nil {
				cells["size"] = json.RawMessage(strconv.FormatInt(e.File.Size, 10))
			}
			rows[d.Visibility] = append(rows[d.Visibility], DataRow{Cells: cells})
		}
	}
	if err := s.Data.ReplaceOwnedRows(ctx, DocumentsOwner, DocumentsListKey, rows[VisPublic]); err != nil {
		return err
	}
	return s.Data.ReplaceOwnedRows(ctx, DocumentsOwner, DocumentsResidentsKey, rows[VisResidents])
}
