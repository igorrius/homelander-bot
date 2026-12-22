package domain

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/igorrius/homelander-bot/internal/domain/pageicons"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/modrt"
)

// Limits of pages: one person opening and pressing on a module's pages.
const (
	pageOpensPerMinute = 60
	pageCallsPerMinute = 20
	peopleMax          = 500
)

// ModulePageView is a page a person may open, for their menus.
type ModulePageView struct {
	Module     string            `json:"module"`
	ModuleName map[string]string `json:"moduleName"`
	Name       string            `json:"name"`
	Title      map[string]string `json:"title"`
	Icon       string            `json:"icon,omitempty"`
	// IconNodes is the drawing of Icon (SVG nodes), so a menu draws any icon of the set.
	IconNodes json.RawMessage `json:"iconNodes,omitempty"`
	// Parent is the page this one is a sub-page of: menus show it under the parent.
	Parent     string   `json:"parent,omitempty"`
	Surfaces   []string `json:"surfaces"`
	AdminGroup string   `json:"adminGroup"`
	Card       bool     `json:"card"`
	// Command is the page's own bot command, while the page is shown in the bot.
	Command string `json:"command,omitempty"`
	// Badge is the number the module set on the page's menu item (pages.badge); 0: none.
	Badge int `json:"badge,omitempty"`
	// ModuleVersion is the module's version, for staff only (so they can tell which module, at which version, made
	// a page); "" for residents.
	ModuleVersion string `json:"moduleVersion,omitempty"`
}

// pageBadgeMax is the largest number pages.badge takes.
const pageBadgeMax = 99999

// pagesBadge answers pages.badge(page, count): the number on one of the module's own pages' menu item, the same
// for everyone who may open the page. The module decides what it counts; 0 or null removes the number.
func (run *moduleRun) pagesBadge(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	var page string
	var count *float64
	if err := arg(args, 0, &page); err != nil {
		return nil, err
	}
	if err := arg(args, 1, &count); err != nil {
		return nil, err
	}
	if !slices.ContainsFunc(run.mod.Manifest.Pages, func(p ModulePage) bool { return p.Name == page }) {
		return nil, modrt.Refuse("not_found", "the manifest has no page %q", page)
	}
	n := 0
	if count != nil {
		if *count < 0 || *count > pageBadgeMax || *count != float64(int(*count)) {
			return nil, modrt.Refuse("invalid", "a badge is a whole number from 0 to %d", pageBadgeMax)
		}
		n = int(*count)
	}
	if err := run.rt.R.InstalledModules.SetPageBadge(ctx, run.mod.Code, page, n, run.rt.Now()); err != nil {
		return nil, err
	}
	return ok(map[string]any{"page": page, "badge": n})
}

// ModuleFormView is a form as a person opens it: its fields, the choices of its person fields, and the values a
// button prefilled.
type ModuleFormView struct {
	Module string               `json:"module"`
	Name   string               `json:"name"`
	Title  map[string]string    `json:"title"`
	Submit map[string]string    `json:"submit,omitempty"`
	Fields []ModuleSettingField `json:"fields"`
	// People are the choices of each person field, by the permission it names.
	People map[string][]PersonRef `json:"people"`
	// Files are the files the prefilled values of files fields name, by id (#499).
	Files map[string]FileRef `json:"files,omitempty"`
}

// PersonRef is a person by id and name, as a module or a person picker sees them.
type PersonRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// PagesFor lists the pages a person may open now: of running modules, guarded by a module permission they hold. The
// admin surface is kept only for staff (people with a role); residents work in the cabinet.
func (r *ModuleRuntime) PagesFor(ctx context.Context, userID int64) ([]ModulePageView, error) {
	out := []ModulePageView{}
	u, err := r.presser(ctx, userID)
	if err != nil || u.Status != StatusActive {
		return out, err
	}
	mods, err := r.R.InstalledModules.List(ctx)
	if err != nil {
		return nil, err
	}
	badges, err := r.R.InstalledModules.PageBadges(ctx)
	if err != nil {
		return nil, err
	}
	for _, m := range mods {
		if !m.Running() {
			continue
		}
		version := ""
		if u.HasRole() {
			version = m.Version
		}
		for _, p := range m.Manifest.Pages {
			if !u.Can(ModulePermission(m.Code, p.Permission)) {
				continue
			}
			surfaces := slices.DeleteFunc(slices.Clone(p.Surfaces), func(s string) bool {
				return staffSurface(s) && !u.HasRole()
			})
			if len(surfaces) == 0 {
				continue
			}
			out = append(out, ModulePageView{Module: m.Code, ModuleName: m.Manifest.Name, Name: p.Name, Title: p.Title,
				Icon: p.Icon, IconNodes: pageicons.Nodes(p.Icon), Parent: p.Parent, Surfaces: surfaces, AdminGroup: p.Group(), Card: p.Card, Command: p.BotCommand(),
				Badge: badges[m.Code][p.Name], ModuleVersion: version})
		}
	}
	return out, nil
}

// pageTarget loads a running module and checks that the person may use the page (or the form) guarded by perm.
func (r *ModuleRuntime) pageTarget(ctx context.Context, code string, userID int64, guard func(ModuleManifest) (string, bool)) (InstalledModule, User, error) {
	m, err := r.R.InstalledModules.Get(ctx, code)
	if errors.Is(err, ErrNotFound) {
		return InstalledModule{}, User{}, ErrActionUnavailable
	}
	if err != nil {
		return InstalledModule{}, User{}, err
	}
	perm, ok := guard(m.Manifest)
	if !ok || !m.Running() {
		return InstalledModule{}, User{}, ErrActionUnavailable
	}
	u, err := r.presser(ctx, userID)
	if err != nil {
		return InstalledModule{}, User{}, err
	}
	if u.Status != StatusActive || !u.Can(ModulePermission(m.Code, perm)) {
		return InstalledModule{}, User{}, ErrActionForbidden
	}
	return m, u, nil
}

func pageGuard(name, surface string) func(ModuleManifest) (string, bool) {
	return func(man ModuleManifest) (string, bool) {
		p, ok := man.Page(name)
		if !ok || (surface != "" && !p.On(surface)) {
			return "", false
		}
		return p.Permission, true
	}
}

func formGuard(name string) func(ModuleManifest) (string, bool) {
	return func(man ModuleManifest) (string, bool) {
		f, ok := man.Form(name)
		return f.Permission, ok
	}
}

// pagePayload is what every page and form event carries about who and where. On a record surface it also carries
// the record ({"kind": surface, "id"}), which must exist; only staff draw record cards.
func (r *ModuleRuntime) pagePayload(ctx context.Context, m InstalledModule, u User, surface, locale string) (map[string]any, error) {
	perms, resident := rightsOf(m, u)
	payload := map[string]any{"user": u.ID, "surface": surface, "locale": locale, "permissions": perms,
		"resident": resident, "request": newRunID()}
	if surface == PageSurfaceOverview && !u.HasRole() {
		return nil, ErrActionForbidden
	}
	if IsRecordSurface(surface) {
		if !u.HasRole() {
			return nil, ErrActionForbidden
		}
		id := pageRecord(ctx)
		if id <= 0 || !r.recordExists(ctx, surface, id) {
			return nil, ErrActionUnavailable
		}
		payload["record"] = map[string]any{"kind": surface, "id": id}
	}
	if m.Manifest.Stock.Read {
		var err error
		if payload["premises"], err = r.callerPremises(ctx, u.ID); err != nil {
			return nil, err
		}
	}
	return payload, nil
}

// recordExists says whether the record a card section is drawn for is there.
func (r *ModuleRuntime) recordExists(ctx context.Context, kind string, id int64) bool {
	var err error
	switch kind {
	case PageSurfacePremise:
		_, err = r.R.Premises.Get(ctx, id)
	case PageSurfaceOwner:
		_, err = r.R.Property.Owner(ctx, id)
	case PageSurfacePerson:
		_, err = r.R.Users.Get(ctx, id)
	default:
		return false
	}
	return err == nil
}

func (r *ModuleRuntime) pageLimited(code, kind string, userID int64, per int) bool {
	return !r.actionRate().Allow("page:"+kind+":"+code+":"+strconv.FormatInt(userID, 10), per, time.Minute)
}

// OpenPage runs view:<page> for a person on a surface and returns the page's blocks. ErrActionForbidden and
// ErrActionUnavailable say why not; a module that fails, does not answer or answers outside the catalog gives a
// PageFailedError (and a line in its log). Opening too often gives ErrPageLimited.
func (r *ModuleRuntime) OpenPage(ctx context.Context, code, page, arg string, userID int64, surface, locale string) (ModulePageContent, error) {
	m, u, err := r.pageTarget(ctx, code, userID, pageGuard(page, surface))
	if err != nil {
		return ModulePageContent{}, err
	}
	if len(arg) > pageMaxArg {
		arg = arg[:pageMaxArg]
	}
	if r.pageLimited(code, "view", userID, pageOpensPerMinute) {
		return ModulePageContent{Blocks: []PageBlock{}}, ErrPageLimited
	}
	payload, err := r.pagePayload(ctx, m, u, surface, locale)
	if err != nil {
		return ModulePageContent{}, err
	}
	payload["page"], payload["arg"] = page, arg
	out, code2, err := r.runSync(ctx, m, ModuleEventView+page, payload, func(raw json.RawMessage) (json.RawMessage, error) {
		c, err := parsePageContent(raw, m.Manifest)
		if err != nil {
			return nil, err
		}
		return json.Marshal(c)
	})
	if err != nil {
		return ModulePageContent{}, err
	}
	if code2 != "" {
		return ModulePageContent{Blocks: []PageBlock{}}, &PageFailedError{Code: code2}
	}
	var c ModulePageContent
	if err := json.Unmarshal(out, &c); err != nil {
		return ModulePageContent{}, err
	}
	r.pictures(ctx, m, &c, userID)
	return c, nil
}

// pictures gives every picture of a page an address the viewer can load, when the module may read an item that
// refers to it (its own data or what its manifest reads, of a module that is on); any other picture is left out
// (no address) and shows as an empty frame.
func (r *ModuleRuntime) pictures(ctx context.Context, m InstalledModule, c *ModulePageContent, viewer int64) {
	r.pageFiles(ctx, m, c, viewer)
	if r.Data == nil {
		return
	}
	allowed := map[int64]bool{}
	for _, img := range PageImages(c) {
		if img.Asset == 0 {
			continue
		}
		ok, seen := allowed[img.Asset]
		if !seen {
			ok = r.pictureAllowed(ctx, m, img.Asset)
			allowed[img.Asset] = ok
		}
		if ok {
			img.Src = r.Data.SignedAssetURL(img.Asset)
		}
	}
}

func (r *ModuleRuntime) pictureAllowed(ctx context.Context, m InstalledModule, asset int64) bool {
	refs, err := r.R.Data.AssetRefs(ctx, asset)
	if err != nil || len(refs) == 0 {
		return false
	}
	off, err := r.Data.Modules.DisabledOwners(ctx)
	if err != nil {
		return false
	}
	for _, ref := range refs {
		if !off[ref.Owner] && m.Manifest.CanRead(ref.Key) {
			return true
		}
	}
	return false
}

// PageImages are the pictures a page names, wherever they sit.
func PageImages(c *ModulePageContent) []*PageImage {
	var out []*PageImage
	add := func(img *PageImage) {
		if img != nil && (img.Asset > 0 || img.File > 0) {
			out = append(out, img)
		}
	}
	var walk func(bs []PageBlock)
	walk = func(bs []PageBlock) {
		for i := range bs {
			b := &bs[i]
			add(b.Image)
			for j := range b.Items {
				add(b.Items[j].Avatar)
				add(b.Items[j].Image)
				walk(b.Items[j].Children)
			}
			for j := range b.Rows {
				for _, cell := range b.Rows[j].Cells {
					add(cell.Avatar)
				}
			}
			walk(b.Children)
			walk(b.Aside)
		}
	}
	walk(c.Blocks)
	return out
}

// ErrPageLimited refuses a page opened, a call pressed or a form sent too often.
var ErrPageLimited = errors.New("too many requests to the module's pages")

// PageFailedError says the module failed to answer a page (failed or timeout); its log says why.
type PageFailedError struct{ Code string }

func (e *PageFailedError) Error() string { return "the module did not answer: " + e.Code }

// CallPage runs call:<page> for a call button on a page. The core checks that the person may open the page; finer
// rights are the module's, from the permissions the event carries. Every call is in the audit log.
func (r *ModuleRuntime) CallPage(ctx context.Context, code, page, call, arg string, userID int64, surface, locale string) (ModulePageReply, error) {
	m, u, err := r.pageTarget(ctx, code, userID, pageGuard(page, ""))
	details := map[string]any{"page": page, "call": call, "surface": surface}
	if err != nil {
		if errors.Is(err, ErrActionForbidden) {
			details["result"] = ActionResultForbidden
			if aerr := r.auditPage(ctx, ActModuleCall, code, userID, details); aerr != nil {
				return ModulePageReply{}, aerr
			}
		}
		return ModulePageReply{}, err
	}
	if !modPageNameRe.MatchString(call) || len(arg) > pageMaxArg {
		return ModulePageReply{}, ErrActionUnavailable
	}
	if r.pageLimited(code, "call", userID, pageCallsPerMinute) {
		details["result"] = ActionResultLimited
		return ModulePageReply{OK: false, Error: "limited"}, r.auditPage(ctx, ActModuleCall, code, userID, details)
	}
	payload, err := r.pagePayload(ctx, m, u, surface, locale)
	if err != nil {
		return ModulePageReply{}, err
	}
	payload["page"], payload["call"], payload["arg"] = page, call, arg
	reply, err := r.runReply(ctx, m, ModuleEventCall+page, payload, nil)
	if err != nil {
		return ModulePageReply{}, err
	}
	details["result"] = replyResult(reply)
	return reply, r.auditPage(ctx, ActModuleCall, code, userID, details)
}

// FormFor opens a form for a person: its fields, the choices of its person fields and the values given.
func (r *ModuleRuntime) FormFor(ctx context.Context, code, form string, userID int64, values json.RawMessage) (ModuleFormView, json.RawMessage, error) {
	m, _, err := r.pageTarget(ctx, code, userID, formGuard(form))
	if err != nil {
		return ModuleFormView{}, nil, err
	}
	f, _ := m.Manifest.Form(form)
	people, err := r.PeopleFor(ctx, m.Code, f.Fields)
	if err != nil {
		return ModuleFormView{}, nil, err
	}
	view := ModuleFormView{Module: m.Code, Name: f.Name, Title: f.Title, Submit: f.Submit, Fields: f.Fields, People: people}
	prefill := json.RawMessage("{}")
	if len(values) > 0 && string(values) != "null" {
		if p, err := (ModuleSettingsSchema{Fields: f.Fields}).Prefill(values); err == nil {
			prefill = p
		}
	}
	view.Files = r.formFiles(ctx, m.Code, f.Fields, prefill, userID)
	return view, prefill, nil
}

// PeopleFor lists, for each permission a person field of fields names, the people who may be chosen: the holders of
// that module permission. A settings form and a module's form both offer only them.
func (r *ModuleRuntime) PeopleFor(ctx context.Context, code string, fields []ModuleSettingField) (map[string][]PersonRef, error) {
	out := map[string][]PersonRef{}
	var ferr error
	personFields(fields, func(pf ModuleSettingField) {
		if _, done := out[pf.Permission]; done || ferr != nil {
			return
		}
		out[pf.Permission], ferr = r.holders(ctx, code, pf.Permission)
	})
	return out, ferr
}

// SubmitForm checks a form's values against its fields (and person fields against the permission's holders), then
// runs form:<form>. Invalid values come back as the reply's errors (reason codes) without running the module. Every
// submit that reaches the module is in the audit log.
func (r *ModuleRuntime) SubmitForm(ctx context.Context, code, form, arg string, values json.RawMessage, userID int64, surface, locale string) (ModulePageReply, error) {
	m, u, err := r.pageTarget(ctx, code, userID, formGuard(form))
	details := map[string]any{"form": form, "surface": surface}
	if err != nil {
		if errors.Is(err, ErrActionForbidden) {
			details["result"] = ActionResultForbidden
			if aerr := r.auditPage(ctx, ActModuleForm, code, userID, details); aerr != nil {
				return ModulePageReply{}, aerr
			}
		}
		return ModulePageReply{}, err
	}
	if len(arg) > pageMaxArg {
		return ModulePageReply{}, ErrActionUnavailable
	}
	f, _ := m.Manifest.Form(form)
	schema := ModuleSettingsSchema{Fields: f.Fields}
	norm, err := schema.Normalize(values)
	if err == nil {
		err = r.checkPeople(ctx, m, f.Fields, norm)
	}
	var take []int64
	if err == nil {
		take, err = r.checkFormFiles(ctx, m.Code, f.Fields, norm, userID)
	}
	var verr *ValidationError
	if errors.As(err, &verr) {
		return ModulePageReply{OK: false, Errors: verr.Fields}, nil
	} else if err != nil {
		return ModulePageReply{}, err
	}
	if r.pageLimited(code, "form", userID, pageCallsPerMinute) {
		details["result"] = ActionResultLimited
		return ModulePageReply{OK: false, Error: "limited"}, r.auditPage(ctx, ActModuleForm, code, userID, details)
	}
	payload, err := r.pagePayload(ctx, m, u, surface, locale)
	if err != nil {
		return ModulePageReply{}, err
	}
	payload["form"], payload["arg"], payload["values"] = form, arg, norm
	// The form's uploads are the module's files once the handler's run commits (see formClaim); its messages may send
	// them at once.
	claim := newFormClaim(take)
	reply, err := r.runReply(context.WithValue(ctx, formClaimKey{}, claim), m, ModuleEventForm+form, payload, f.Fields)
	if err != nil {
		return ModulePageReply{}, err
	}
	if reply.Error != "failed" && reply.Error != "timeout" && claim.attached > 0 {
		r.Files.Attached()
		details["files"] = claim.attached
	}
	details["result"] = replyResult(reply)
	return reply, r.auditPage(ctx, ActModuleForm, code, userID, details)
}

func (r *ModuleRuntime) runReply(ctx context.Context, m InstalledModule, kind string, payload map[string]any, fields []ModuleSettingField) (ModulePageReply, error) {
	out, code, err := r.runSync(ctx, m, kind, payload, func(raw json.RawMessage) (json.RawMessage, error) {
		rep, err := parsePageReply(raw, m.Manifest, fields)
		if err != nil {
			return nil, err
		}
		return json.Marshal(rep)
	})
	if err != nil {
		return ModulePageReply{}, err
	}
	if code != "" {
		return ModulePageReply{OK: false, Error: code}, nil
	}
	var rep ModulePageReply
	err = json.Unmarshal(out, &rep)
	return rep, err
}

func replyResult(rep ModulePageReply) string {
	switch {
	case rep.Error != "":
		return rep.Error
	case rep.OK:
		return "ok"
	}
	return "not_ok"
}

func (r *ModuleRuntime) auditPage(ctx context.Context, action, code string, userID int64, details map[string]any) error {
	var by *int64
	if userID > 0 {
		by = &userID
	}
	return r.R.Audit.Add(ctx, AuditEntry{At: r.Now(), ActorUserID: by, Action: action, Target: ModuleTarget(code), Details: details})
}

// holders are the active people whose roles list the module's permission key, by name. The Administrator's
// "everything" does not count, nor the automatic Residents role: a board is who the community put in its role.
func (r *ModuleRuntime) holders(ctx context.Context, code, key string) ([]PersonRef, error) {
	roles, err := r.R.Roles.List(ctx)
	if err != nil {
		return nil, err
	}
	perm := ModulePermission(code, key)
	seen := map[int64]bool{}
	out := []PersonRef{}
	active := StatusActive
	for _, role := range roles {
		if role.Automatic() || role.Key == RoleKeyAdmin || !slices.Contains(role.Permissions, perm) {
			continue
		}
		us, _, err := r.R.Users.List(ctx, UserFilter{RoleKey: role.Key, Status: &active, Limit: peopleMax})
		if err != nil {
			return nil, err
		}
		for _, u := range us {
			if !seen[u.ID] && len(out) < peopleMax {
				seen[u.ID] = true
				out = append(out, PersonRef{ID: u.ID, Name: moduleNameOf(u)})
			}
		}
	}
	slices.SortFunc(out, func(a, b PersonRef) int {
		if a.Name < b.Name {
			return -1
		}
		if a.Name > b.Name {
			return 1
		}
		return int(a.ID - b.ID)
	})
	return out, nil
}

// checkPeople checks that the person fields of normalized values (top level and in lists) name holders of their
// permissions.
func (r *ModuleRuntime) checkPeople(ctx context.Context, m InstalledModule, fields []ModuleSettingField, norm json.RawMessage) error {
	has := false
	personFields(fields, func(ModuleSettingField) { has = true })
	if !has {
		return nil
	}
	cache := map[string]map[int64]bool{}
	allowed := func(perm string, id int64) (bool, error) {
		set, ok := cache[perm]
		if !ok {
			hs, err := r.holders(ctx, m.Code, perm)
			if err != nil {
				return false, err
			}
			set = map[int64]bool{}
			for _, h := range hs {
				set[h.ID] = true
			}
			cache[perm] = set
		}
		return set[id], nil
	}
	v := validation{}
	var walk func(prefix string, fields []ModuleSettingField, raw json.RawMessage) error
	walk = func(prefix string, fields []ModuleSettingField, raw json.RawMessage) error {
		vals := map[string]json.RawMessage{}
		if json.Unmarshal(raw, &vals) != nil {
			return nil
		}
		for _, f := range fields {
			val, ok := vals[f.Key]
			if !ok {
				continue
			}
			switch f.Type {
			case SettingPerson:
				var id int64
				if json.Unmarshal(val, &id) != nil {
					continue
				}
				ok, err := allowed(f.Permission, id)
				if err != nil {
					return err
				}
				if !ok {
					v.add(prefix+f.Key, "not_a_holder")
				}
			case SettingList:
				var rows []json.RawMessage
				_ = json.Unmarshal(val, &rows)
				for i, row := range rows {
					if err := walk(prefix+f.Key+"."+strconv.Itoa(i)+".", f.Fields, row); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if err := walk("", fields, norm); err != nil {
		return err
	}
	return v.err()
}

// moduleNameOf is how a module and a person picker name someone: first and last name, or "#id" for someone without
// (never their phone).
func moduleNameOf(u User) string {
	if n := strings.TrimSpace(u.FirstName + " " + u.LastName); n != "" {
		return n
	}
	return "#" + strconv.FormatInt(u.ID, 10)
}

func (run *moduleRun) peopleAllowed() error {
	if !run.mod.Manifest.People.Read {
		return modrt.Refuse("forbidden", "reading people needs people.read in the manifest")
	}
	return nil
}

// peopleWithPermission answers people.with_permission(key): [{id, name}] of the active people whose roles list one of
// the module's own permissions.
func (run *moduleRun) peopleWithPermission(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if err := run.peopleAllowed(); err != nil {
		return nil, err
	}
	var key string
	if err := arg(args, 0, &key); err != nil {
		return nil, err
	}
	if !run.mod.Manifest.hasPermission(key) {
		return nil, modrt.Refuse("invalid", "%q is not one of the module's permissions", key)
	}
	hs, err := run.rt.holders(ctx, run.mod.Code, key)
	if err != nil {
		return nil, err
	}
	return ok(hs)
}

// peopleGet answers people.get(id): {id, name, permissions} of an active person (their keys among the module's own
// permissions), or null.
func (run *moduleRun) peopleGet(ctx context.Context, args []json.RawMessage) (json.RawMessage, error) {
	if err := run.peopleAllowed(); err != nil {
		return nil, err
	}
	var id int64
	if err := arg(args, 0, &id); err != nil {
		return nil, err
	}
	if id <= 0 {
		return null, nil
	}
	u, err := run.rt.R.Users.Get(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return null, nil
	}
	if err != nil {
		return nil, err
	}
	if u.Status != StatusActive {
		return null, nil
	}
	perms, _ := rightsOf(run.mod, u)
	return ok(map[string]any{"id": u.ID, "name": moduleNameOf(u), "permissions": perms})
}
