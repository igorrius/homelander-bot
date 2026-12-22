package domain

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// Modules' files (#499): a form's files field takes photos and PDFs the person uploads into the core's file store, as
// files of the module ("module:<code>"); the module gets their ids, shows them on its pages (image and gallery take
// {file: id}, the files block lists them), sends them in its messages (files of msg.send, msg.dm, msg.send_premise and
// msg.reply), reads what they are (files.get, files.list) and deletes them (files.delete). The core only ever
// shows a module its own files; a link to a file is signed for the person a page was drawn for.

// Guards of a module's files.
const (
	// moduleFilesMax and moduleFilesBytes cap what one module keeps.
	moduleFilesMax   = 2000
	moduleFilesBytes = 1 << 30
	// moduleMsgMaxFiles is the most files one message takes.
	moduleMsgMaxFiles = 10
	// moduleCaptionMax is the longest text a message with one file carries as its caption; a longer one goes as a
	// message of its own after the file.
	moduleCaptionMax = 1024
	// moduleFilesPage is the most files files.list returns at once.
	moduleFilesPage = 100
)

// moduleFilesQuota is what one module may keep.
var moduleFilesQuota = FileUsage{Files: moduleFilesMax, Bytes: moduleFilesBytes}

// FileRef is a file as a form or a page shows it: name, kind, size and a link signed for the viewer.
type FileRef struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	ContentType string `json:"type"`
	Size        int64  `json:"size"`
	URL         string `json:"url,omitempty"`
}

func (r *ModuleRuntime) fileRef(f StoredFile, viewer int64) FileRef {
	return FileRef{ID: f.ID, Name: f.FileName, Kind: f.Kind(), ContentType: f.ContentType, Size: f.Size,
		URL: r.Files.FileURL(f.ID, viewer)}
}

// moduleFile is a live file of the module; ErrNotFound for any other.
func (r *ModuleRuntime) moduleFile(ctx context.Context, code string, id int64) (StoredFile, error) {
	if r.Files == nil {
		return StoredFile{}, ErrNotFound
	}
	return r.Files.Live(ctx, ModuleFileOwner(code), id)
}

// UploadFormFile stores a photo or PDF a person uploads into a files field of a module's form, before the form is
// sent. The person must be allowed to open the form; the field's kinds and the module's quota apply.
func (r *ModuleRuntime) UploadFormFile(ctx context.Context, code, form, field string, userID int64, in UploadFile) (FileRef, error) {
	m, _, err := r.pageTarget(ctx, code, userID, formGuard(form))
	if err != nil {
		return FileRef{}, err
	}
	if r.Files == nil {
		return FileRef{}, ErrActionUnavailable
	}
	f, _ := m.Manifest.Form(form)
	i := slices.IndexFunc(f.Fields, func(x ModuleSettingField) bool { return x.Key == field && x.Type == SettingFiles })
	if i < 0 {
		return FileRef{}, &ValidationError{Fields: map[string]string{"field": "invalid"}}
	}
	if r.pageLimited(code, "upload", userID, pageCallsPerMinute) {
		return FileRef{}, ErrPageLimited
	}
	sf, err := r.Files.Upload(ctx, ModuleFileOwner(m.Code), userID, in, f.Fields[i].Accept, moduleFilesQuota)
	if err != nil {
		return FileRef{}, err
	}
	return r.fileRef(sf, userID), nil
}

// formFiles are the files a form's prefilled values name, for the form to show: the module's own live files only.
func (r *ModuleRuntime) formFiles(ctx context.Context, code string, fields []ModuleSettingField, values json.RawMessage, viewer int64) map[string]FileRef {
	out := map[string]FileRef{}
	vals := map[string]json.RawMessage{}
	if r.Files == nil || json.Unmarshal(values, &vals) != nil {
		return out
	}
	fileFields(fields, func(f ModuleSettingField) {
		var ids []int64
		_ = json.Unmarshal(vals[f.Key], &ids)
		for _, id := range ids {
			if sf, err := r.moduleFile(ctx, code, id); err == nil {
				out[strconv.FormatInt(id, 10)] = r.fileRef(sf, viewer)
			}
		}
	})
	return out
}

// checkFormFiles checks the files fields of a form's normalized values: each id is a live file of the module of a
// kind the field takes, and either already attached (a form prefilled with what the module keeps) or an upload of
// this person. It returns the uploads the form takes, to attach once the module accepts the form.
func (r *ModuleRuntime) checkFormFiles(ctx context.Context, code string, fields []ModuleSettingField, norm json.RawMessage, userID int64) ([]int64, error) {
	vals := map[string]json.RawMessage{}
	if json.Unmarshal(norm, &vals) != nil {
		return nil, nil
	}
	v := validation{}
	var take []int64
	var ferr error
	fileFields(fields, func(f ModuleSettingField) {
		var ids []int64
		if ferr != nil || json.Unmarshal(vals[f.Key], &ids) != nil {
			return
		}
		for _, id := range ids {
			sf, err := r.moduleFile(ctx, code, id)
			if errors.Is(err, ErrNotFound) {
				v.add(f.Key, "file_not_found")
				return
			} else if err != nil {
				ferr = err
				return
			}
			if sf.AttachedAt == nil {
				if sf.UploadedBy == nil || *sf.UploadedBy != userID {
					v.add(f.Key, "file_not_found")
					return
				}
				take = append(take, sf.ID)
			}
			if !fileAccepts(f.Accept, sf.ContentType) {
				v.add(f.Key, "type")
				return
			}
		}
	})
	if ferr != nil {
		return nil, ferr
	}
	return take, v.err()
}

// ---- host calls ----

// fileInfo is a file as the module sees it.
func fileInfo(f StoredFile) map[string]any {
	out := map[string]any{"id": f.ID, "name": f.FileName, "kind": f.Kind(), "type": f.ContentType, "size": f.Size,
		"uploadedAt": f.UploadedAt.UTC().Format(time.RFC3339)}
	if f.UploadedBy != nil {
		out["uploadedBy"] = *f.UploadedBy
	}
	return out
}

// filesGet is files.get(id): what a file of the module is ({id, name, kind, type, size, uploadedBy?, uploadedAt}),
// or null when it is not one (any more).
func (run *moduleRun) filesGet(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var id int64
	if err := arg(args, 0, &id); err != nil {
		return nil, err
	}
	if run.test != nil {
		if f, found := run.test.files[id]; found {
			return ok(fileInfo(f))
		}
		return ok(nil)
	}
	f, err := run.rt.moduleFile(ctx, run.mod.Code, id)
	if errors.Is(err, ErrNotFound) {
		return ok(nil)
	}
	if err != nil {
		return nil, err
	}
	return ok(fileInfo(f))
}

// filesList is files.list({offset?, limit?}): the module's files, newest first, {items, total}. Uploads no form took
// are not among them.
func (run *moduleRun) filesList(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var opts struct {
		Offset int `json:"offset"`
		Limit  int `json:"limit"`
	}
	if err := arg(args, 0, &opts); err != nil {
		return nil, err
	}
	if opts.Offset < 0 || opts.Limit < 0 || opts.Limit > moduleFilesPage {
		return nil, modrt.Refuse("invalid", "offset is 0 or more, limit 1 to %d", moduleFilesPage)
	}
	if opts.Limit == 0 {
		opts.Limit = moduleFilesPage
	}
	items := []map[string]any{}
	if run.test != nil {
		ids := make([]int64, 0, len(run.test.files))
		for id := range run.test.files {
			ids = append(ids, id)
		}
		slices.SortFunc(ids, func(a, b int64) int { return int(b - a) })
		for i, id := range ids {
			if i >= opts.Offset && len(items) < opts.Limit {
				items = append(items, fileInfo(run.test.files[id]))
			}
		}
		return ok(map[string]any{"items": items, "total": len(ids)})
	}
	if run.rt.Files == nil {
		return ok(map[string]any{"items": items, "total": 0})
	}
	fs, total, err := run.rt.R.Files.OwnerFiles(ctx, ModuleFileOwner(run.mod.Code), opts.Limit, opts.Offset)
	if err != nil {
		return nil, err
	}
	for _, f := range fs {
		items = append(items, fileInfo(f))
	}
	return ok(map[string]any{"items": items, "total": total})
}

// filesDelete is files.delete(id): deletes a file of the module (its bytes and backup copy go; the journal keeps that
// it was). Returns {deleted}: false when it was not one.
func (run *moduleRun) filesDelete(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var id int64
	if err := arg(args, 0, &id); err != nil {
		return nil, err
	}
	if run.test != nil {
		_, had := run.test.files[id]
		delete(run.test.files, id)
		return ok(map[string]any{"deleted": had, "test": true})
	}
	if run.rt.Files == nil {
		return ok(map[string]any{"deleted": false})
	}
	err := run.rt.Files.Delete(ctx, ModuleFileOwner(run.mod.Code), id, AuditEntry{ActorService: run.mod.Code})
	if errors.Is(err, ErrNotFound) {
		return ok(map[string]any{"deleted": false})
	}
	if err != nil {
		return nil, err
	}
	return ok(map[string]any{"deleted": true})
}

// ---- messages with files ----

// messageFiles checks the files a message names (opts.files): at most moduleMsgMaxFiles live files of the module.
func (run *moduleRun) messageFiles(ctx context.Context, ids []int64) ([]StoredFile, error) {
	if len(ids) > moduleMsgMaxFiles {
		return nil, modrt.Refuse("invalid", "a message takes at most %d files", moduleMsgMaxFiles)
	}
	out := make([]StoredFile, 0, len(ids))
	for _, id := range ids {
		if run.test != nil {
			f, found := run.test.files[id]
			if !found {
				return nil, modrt.Refuse("not_found", "file %d is not a file of the module (give the test's files)", id)
			}
			out = append(out, f)
			continue
		}
		f, err := run.rt.moduleFile(ctx, run.mod.Code, id)
		if errors.Is(err, ErrNotFound) {
			return nil, modrt.Refuse("not_found", "file %d is not a file of the module", id)
		}
		if err != nil {
			return nil, err
		}
		if f.AttachedAt == nil && !run.claim.use(id) {
			return nil, modrt.Refuse("not_found", "file %d is an upload no form took yet", id)
		}
		out = append(out, f)
	}
	return out, nil
}

// withFiles turns a message and its files into the messages that carry them: one file and a short text go as one
// message (the file, the text as its caption, the buttons under it); otherwise each file goes on its own and the
// text with the buttons follows. Telegram puts no buttons under an album, so files are not sent as one.
func withFiles(m OutMessage, files []StoredFile) []OutMessage {
	if len(files) == 0 {
		return []OutMessage{m}
	}
	if len(files) == 1 && utf8.RuneCountInString(m.Text) <= moduleCaptionMax && !m.HTML {
		m.StoredFileID = files[0].ID
		return []OutMessage{m}
	}
	out := make([]OutMessage, 0, len(files)+1)
	for _, f := range files {
		out = append(out, OutMessage{StoredFileID: f.ID, Silent: m.Silent})
	}
	return append(out, m)
}

// filesNote is how a shadow-mode or a test message says which files it would have carried.
func filesNote(files []StoredFile) string {
	if len(files) == 0 {
		return ""
	}
	s := "\n\n📎"
	for i, f := range files {
		if i > 0 {
			s += ","
		}
		s += " " + f.FileName
	}
	return s
}

// sendWithFiles sends a message and its files to one person; it returns the outbox rows.
func (run *moduleRun) sendWithFiles(ctx context.Context, userID int64, m OutMessage, files []StoredFile) ([]int64, error) {
	var ids []int64
	for _, part := range withFiles(m, files) {
		id, err := run.rt.Notifier.SendToUserID(ctx, userID, part, ModuleOrigin(run.mod.Code))
		if err != nil {
			return nil, err
		}
		if id == 0 {
			return ids, nil // the person does not use the bot
		}
		ids = append(ids, id)
	}
	return ids, nil
}

// testFiles are a module test's files, by id.
func testFiles(fs []ModuleTestFile) (map[int64]StoredFile, error) {
	out := map[int64]StoredFile{}
	for i, f := range fs {
		if f.ID <= 0 || f.Name == "" || !slices.Contains(FileKinds, f.Kind) {
			return nil, fmt.Errorf("files.%d: give id (> 0), name and kind (image or pdf)", i)
		}
		ct := "image/jpeg"
		if f.Kind == FileKindPDF {
			ct = "application/pdf"
		}
		size := f.Size
		if size <= 0 {
			size = 100 << 10
		}
		at := time.Unix(0, 0).UTC()
		out[f.ID] = StoredFile{ID: f.ID, Owner: "test", FileName: f.Name, ContentType: ct, Size: size, UploadedAt: at, AttachedAt: &at}
	}
	return out, nil
}

// ModuleTestFile is a file a module test pretends the module keeps: what files.get, files.list and messages with
// files see.
type ModuleTestFile struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
	Size int64  `json:"size,omitempty"`
}

// pageFiles fills, on a page drawn for viewer, the files of files blocks (name, kind, size, link) and the addresses of
// pictures that are the module's photos. Anything that is not a live file of the module stays without: an empty frame,
// a "not available" entry.
func (r *ModuleRuntime) pageFiles(ctx context.Context, m InstalledModule, c *ModulePageContent, viewer int64) {
	if r.Files == nil {
		return
	}
	seen := map[int64]*StoredFile{}
	get := func(id int64) *StoredFile {
		if f, ok := seen[id]; ok {
			return f
		}
		var out *StoredFile
		if f, err := r.moduleFile(ctx, m.Code, id); err == nil && f.AttachedAt != nil {
			out = &f
		}
		seen[id] = out
		return out
	}
	for _, img := range PageImages(c) {
		if img.File > 0 {
			if f := get(img.File); f != nil && f.Kind() == FileKindImage {
				img.Src = r.Files.FileURL(f.ID, viewer)
			}
		}
	}
	var walk func(bs []PageBlock)
	walk = func(bs []PageBlock) {
		for i := range bs {
			b := &bs[i]
			for j := range b.Items {
				it := &b.Items[j]
				if b.Type == "files" && it.File > 0 {
					if f := get(it.File); f != nil {
						ref := r.fileRef(*f, viewer)
						it.FileInfo = &ref
					}
				}
				walk(it.Children)
			}
			walk(b.Children)
			walk(b.Aside)
		}
	}
	walk(c.Blocks)
}

// ModuleFileEntry is a file of a module as staff see it (MCP module_files): what it is, who uploaded it and when, and
// a link signed for the viewer.
type ModuleFileEntry struct {
	FileRef
	UploadedBy *int64    `json:"uploadedBy,omitempty"`
	UploadedAt time.Time `json:"uploadedAt"`
}

// ModuleFilesPage is a page of a module's files with what it keeps in all and its quota.
type ModuleFilesPage struct {
	Items []ModuleFileEntry `json:"items"`
	Total int               `json:"total"`
	Usage FileUsage         `json:"usage"`
	Quota FileUsage         `json:"quota"`
}

// ModuleFiles lists an installed module's files, newest first, with links signed for viewer.
func (r *ModuleRuntime) ModuleFiles(ctx context.Context, code string, offset, limit int, viewer int64) (ModuleFilesPage, error) {
	out := ModuleFilesPage{Items: []ModuleFileEntry{}, Quota: moduleFilesQuota}
	if _, err := r.R.InstalledModules.Get(ctx, code); err != nil {
		return out, err
	}
	if r.Files == nil {
		return out, nil
	}
	owner := ModuleFileOwner(code)
	fs, total, err := r.R.Files.OwnerFiles(ctx, owner, limit, offset)
	if err != nil {
		return out, err
	}
	for _, f := range fs {
		out.Items = append(out.Items, ModuleFileEntry{FileRef: r.fileRef(f, viewer), UploadedBy: f.UploadedBy, UploadedAt: f.UploadedAt})
	}
	out.Total = total
	out.Usage, err = r.R.Files.OwnerUsage(ctx, owner)
	return out, err
}

// formClaimKey carries a submitted form's uploads into the run of its handler.
type formClaimKey struct{}

// formClaim is the uploads of a submitted form, or of a message handed over, while the handler runs. The handler may send them in its messages at
// once. When the run commits, in the same transaction, they become the module's files: all of them when the handler
// took the form (ok, no error), otherwise only those its messages sent, so nothing sent is ever cleaned away; the
// rest wait for the next try (a day).
type formClaim struct {
	ids  map[int64]bool
	used map[int64]bool
	// attached is how many the run attached; it counts only once the run commits.
	attached int
	// forms, for a handed message, are the module's forms: a file its answer prefills into one waits for that form.
	forms []ModuleForm
}

func newFormClaim(ids []int64) *formClaim {
	c := &formClaim{ids: map[int64]bool{}, used: map[int64]bool{}}
	for _, id := range ids {
		c.ids[id] = true
	}
	return c
}

// use says whether id is one of the form's uploads, and marks it sent.
func (c *formClaim) use(id int64) bool {
	if c == nil || !c.ids[id] {
		return false
	}
	c.used[id] = true
	return true
}

// taken is what the run claims, given the handler's reply.
func (c *formClaim) taken(reply json.RawMessage) []int64 {
	var rep struct {
		OK      bool         `json:"ok"`
		Error   string       `json:"error"`
		Buttons []PageButton `json:"buttons"`
	}
	all := json.Unmarshal(reply, &rep) == nil && rep.OK && rep.Error == ""
	later := c.prefilled(rep.Buttons)
	var out []int64
	for id := range c.ids {
		if (all && !later[id]) || c.used[id] {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// prefilled are the files the answer's form buttons carry.
func (c *formClaim) prefilled(btns []PageButton) map[int64]bool {
	out := map[int64]bool{}
	for _, b := range btns {
		i := slices.IndexFunc(c.forms, func(f ModuleForm) bool { return f.Name == b.Form })
		vals := map[string]json.RawMessage{}
		if i < 0 || json.Unmarshal(b.Values, &vals) != nil {
			continue
		}
		fileFields(c.forms[i].Fields, func(f ModuleSettingField) {
			var ids []int64
			_ = json.Unmarshal(vals[f.Key], &ids)
			for _, id := range ids {
				out[id] = true
			}
		})
	}
	return out
}

// commit attaches what the run claims, inside the run's transaction.
func (c *formClaim) commit(ctx context.Context, r *ModuleRuntime, reply json.RawMessage) error {
	if c == nil {
		return nil
	}
	ids := c.taken(reply)
	if len(ids) == 0 {
		return nil
	}
	if err := r.R.Files.AttachFiles(ctx, ids, r.Now()); err != nil {
		return err
	}
	c.attached = len(ids)
	return nil
}
