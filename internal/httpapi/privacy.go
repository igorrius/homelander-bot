package httpapi

import (
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
	"github.com/igorrius/homelander-bot/internal/privacy"
)

// registerPrivacyPublic adds what anyone may read about personal data: the consent text of the
// registration form. The policy itself is the simple page /p/privacy (see readSimplePage).
func registerPrivacyPublic(h handlerCtx) {
	if h.api.Privacy == nil {
		return
	}
	m := h.s.API()
	m.HandleFunc("GET /api/v1/privacy/registration", h.registrationConsent)
	m.Handle("GET /api/v1/me/consents", RequireUser(http.HandlerFunc(h.myConsents)))
	m.Handle("GET /api/v1/me/consents/{purpose}", RequireUser(http.HandlerFunc(h.myConsent)))
	m.Handle("POST /api/v1/me/consents", RequireUser(http.HandlerFunc(h.giveConsent)))
	m.Handle("DELETE /api/v1/me/consents/{purpose}", RequireUser(http.HandlerFunc(h.withdrawConsent)))
	m.Handle("GET /api/v1/me/attestations/{purpose}", RequireUser(http.HandlerFunc(h.attestationText)))
	m.Handle("GET /api/v1/me/export", RequireUser(http.HandlerFunc(h.myExport)))
	m.Handle("POST /api/v1/me/erase-request", RequireUser(http.HandlerFunc(h.requestErase)))
	m.Handle("DELETE /api/v1/me/erase-request", RequireUser(http.HandlerFunc(h.cancelErase)))
}

// myExport hands the person what the community keeps about them, as a JSON file.
func (h handlerCtx) myExport(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	out, err := h.api.Privacy.Export(r.Context(), u.ID, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Disposition", `attachment; filename="my-data-`+out.ExportedAt.Format("2006-01-02")+`.json"`)
	w.Header().Set("Cache-Control", "private, no-store")
	WriteJSON(w, http.StatusOK, out)
}

// attestationText is what a person confirms before entering someone else's data for a purpose;
// 404 when the rules have no such text.
func (h handlerCtx) attestationText(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	d, err := h.api.Privacy.Text(r.Context(), domain.DocAttestation, r.PathValue("purpose"), h.userLang(r, u))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"documentId": d.ID, "version": d.Version, "html": pagemd.Render(d.Body).HTML})
}

// registrationConsent returns the membership consent text the registration form shows, or
// needed=false when the rules ask no consent for membership.
func (h handlerCtx) registrationConsent(w http.ResponseWriter, r *http.Request) {
	p := h.api.Privacy
	rule, _, err := p.Rule(r.Context(), domain.PurposeAccount)
	if err != nil {
		h.fail(w, err)
		return
	}
	if !rule.NeedsConsent() {
		writeJSONCached(w, "public, max-age=30", map[string]any{"needed": false, "policyUrl": domain.PolicyPath})
		return
	}
	d, err := p.Text(r.Context(), domain.DocConsent, domain.PurposeAccount, r.URL.Query().Get("lang"))
	if err != nil {
		h.fail(w, err)
		return
	}
	writeJSONCached(w, "public, max-age=30", map[string]any{"needed": true, "documentId": d.ID, "version": d.Version,
		"lang": d.Locale, "html": pagemd.Render(d.Body).HTML, "minAge": rule.MinAge, "policyUrl": domain.PolicyPath})
}

// readPolicy answers /p/privacy with the personal data policy in force, shaped as a simple page.
func (h handlerCtx) readPolicy(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("v") != "" {
		h.fail(w, domain.ErrNotFound) // only the policy in force is served
		return
	}
	lang := r.URL.Query().Get("lang")
	d, err := h.api.Privacy.Text(r.Context(), domain.DocPolicy, "", lang)
	if err != nil {
		h.fail(w, err)
		return
	}
	// The page shows the title in its header, so a leading "# Title" becomes that title, not a
	// second heading in the text.
	title, body := splitTitle(d.Body)
	if title == "" {
		title = h.api.Privacy.I18n.T(d.Locale, "privacy.policyTitle", nil, nil)
	}
	res := pagemd.Render(body)
	writeJSONCached(w, "public, max-age=30", map[string]any{
		"slug": "privacy", "title": title, "edition": d.Version, "publishedAt": d.PublishedAt, "current": nil,
		"withdrawn": false, "lang": d.Locale, "fallback": lang != "" && lang != d.Locale, "visibility": string(domain.VisPublic),
		"html": res.HTML, "outline": res.Outline,
	})
}

// splitTitle takes a leading level-one heading off a Markdown text: its title, and the rest.
func splitTitle(src string) (title, rest string) {
	trimmed := strings.TrimLeft(src, " \t\r\n")
	line, after, _ := strings.Cut(trimmed, "\n")
	if t, ok := strings.CutPrefix(strings.TrimRight(line, " \t\r"), "# "); ok && strings.TrimSpace(t) != "" {
		return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(t), "#")), after
	}
	return "", src
}

// registerPrivacyAdmin adds the admin's personal data section: the rules, their draft, the texts,
// and a resident's consents.
func registerPrivacyAdmin(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Privacy == nil {
		return
	}
	routes["GET /api/v1/admin/privacy"] = adminRoute{domain.PermPrivacyManage, h.privacyAdmin}
	routes["POST /api/v1/admin/privacy/fill"] = adminRoute{domain.PermPrivacyManage, h.privacyFill}
	routes["PUT /api/v1/admin/privacy/draft"] = adminRoute{domain.PermPrivacyManage, h.privacySaveDraft}
	routes["PUT /api/v1/admin/privacy/draft/texts"] = adminRoute{domain.PermPrivacyManage, h.privacySaveText}
	routes["POST /api/v1/admin/privacy/publish"] = adminRoute{domain.PermPrivacyManage, h.privacyPublish}
	routes["DELETE /api/v1/admin/privacy/draft"] = adminRoute{domain.PermPrivacyManage, h.privacyDiscard}
	routes["GET /api/v1/admin/privacy/renewals"] = adminRoute{domain.PermPrivacyManage, h.privacyRenewals}
	routes["GET /api/v1/admin/privacy/ended"] = adminRoute{domain.PermPrivacyManage, h.privacyEnded}
	routes["POST /api/v1/admin/privacy/renewals/remind"] = adminRoute{domain.PermPrivacyManage, h.privacyRemindRenewals}
	routes["GET /api/v1/admin/users/{id}/consents"] = adminRoute{domain.PermPrivacyManage, h.userConsents}
	routes["POST /api/v1/admin/users/{id}/consents/paper"] = adminRoute{domain.PermPrivacyManage, h.paperConsent}
}

// offsiteDTO is the S3 storage backups go to: the host and region, which say the country they are kept in.
type offsiteDTO struct {
	Host   string `json:"host"`
	Region string `json:"region"`
}

type rulesetDTO struct {
	Version     int                `json:"version"`
	SourcePack  string             `json:"sourcePack"`
	PackVersion string             `json:"packVersion"`
	Controller  privacy.Controller `json:"controller"`
	Rules       privacy.Rules      `json:"rules"`
	CreatedAt   time.Time          `json:"createdAt"`
	PublishedBy *userRef           `json:"publishedBy"`
	PublishedAt *time.Time         `json:"publishedAt"`
}

type privacyDocDTO struct {
	ID          int64      `json:"id"`
	Version     int        `json:"version"`
	Body        string     `json:"body"`
	Edited      bool       `json:"edited"` // written by hand, not rendered from the pack
	Material    bool       `json:"material"`
	PublishedAt *time.Time `json:"publishedAt"`
}

func toPrivacyDoc(d *domain.PrivacyDocument) *privacyDocDTO {
	if d == nil {
		return nil
	}
	return &privacyDocDTO{ID: d.ID, Version: d.Version, Body: d.Body, Edited: d.CreatedBy != nil, Material: d.Material,
		PublishedAt: d.PublishedAt}
}

type packDTO struct {
	Code       string         `json:"code"`
	Name       string         `json:"name"`
	Version    string         `json:"version"`
	ReviewedAt string         `json:"reviewedAt"`
	Law        []privacy.Link `json:"law"`
	Authority  *privacy.Link  `json:"authority"`
}

func (h handlerCtx) toRuleset(r *http.Request, n *namer, rs domain.Ruleset) rulesetDTO {
	if rs.Rules.Overrides == nil {
		rs.Rules.Overrides = map[string]privacy.Rule{}
	}
	return rulesetDTO{Version: rs.Version, SourcePack: rs.SourcePack, PackVersion: rs.PackVersion, Controller: rs.Controller,
		Rules: rs.Rules, CreatedAt: rs.CreatedAt, PublishedBy: h.userRef(r.Context(), n, rs.PublishedBy), PublishedAt: rs.PublishedAt}
}

func (h handlerCtx) privacyAdmin(w http.ResponseWriter, r *http.Request) {
	p := h.api.Privacy
	lang := r.URL.Query().Get("lang")
	v, err := p.Admin(r.Context(), lang)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	type purposeDTO struct {
		Code       string        `json:"code"`
		Category   string        `json:"category"`
		Title      string        `json:"title"`
		Optional   bool          `json:"optional"`
		ThirdParty bool          `json:"thirdParty"`
		Rule       privacy.Rule  `json:"rule"`
		DraftRule  *privacy.Rule `json:"draftRule"`
	}
	type textDTO struct {
		Kind    string         `json:"kind"`
		Purpose string         `json:"purpose"`
		Locale  string         `json:"locale"`
		Current *privacyDocDTO `json:"current"`
		Draft   *privacyDocDTO `json:"draft"`
	}
	out := struct {
		Configured  bool         `json:"configured"`
		Ruleset     rulesetDTO   `json:"ruleset"`
		Draft       *rulesetDTO  `json:"draft"`
		DefaultPack string       `json:"defaultPack"`
		Packs       []packDTO    `json:"packs"`
		Categories  []string     `json:"categories"`
		Purposes    []purposeDTO `json:"purposes"`
		Texts       []textDTO    `json:"texts"`
		PolicyURL   string       `json:"policyUrl"`
		// Offsite is where backups are copied off the server (nil: nowhere), for the transfer rules.
		Offsite *offsiteDTO `json:"offsite"`
	}{Configured: v.Configured, Ruleset: h.toRuleset(r, n, v.Ruleset), DefaultPack: p.DefaultPack,
		Categories: privacy.Categories, PolicyURL: domain.PolicyPath, Packs: []packDTO{}, Purposes: []purposeDTO{}, Texts: []textDTO{}}
	if h.api.Backups != nil && h.api.Backups.S3 != nil {
		o := offsiteDTO{Region: h.api.Backups.S3.Region}
		if u, err := url.Parse(h.api.Backups.S3.Endpoint); err == nil {
			o.Host = u.Hostname()
		}
		out.Offsite = &o
	}
	if v.Draft != nil {
		d := h.toRuleset(r, n, *v.Draft)
		out.Draft = &d
	}
	for _, code := range p.Packs.Codes() {
		pk, _ := p.Packs.Get(code)
		out.Packs = append(out.Packs, packDTO{Code: pk.Code, Name: pk.Name(lang), Version: pk.Version, ReviewedAt: pk.ReviewedAt,
			Law: pk.Law, Authority: pk.Authority})
	}
	for _, pv := range v.Purposes {
		out.Purposes = append(out.Purposes, purposeDTO{Code: pv.Purpose.Code, Category: pv.Purpose.Category, Title: pv.Title,
			Optional: pv.Purpose.Optional, ThirdParty: pv.Purpose.ThirdParty, Rule: pv.Rule, DraftRule: pv.DraftRule})
	}
	for _, t := range v.Texts {
		out.Texts = append(out.Texts, textDTO{Kind: t.Kind, Purpose: t.Purpose, Locale: t.Locale, Current: toPrivacyDoc(t.Current),
			Draft: toPrivacyDoc(t.Draft)})
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) privacyFill(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Pack string `json:"pack"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Privacy.Fill(r.Context(), in.Pack, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) privacySaveDraft(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Controller privacy.Controller `json:"controller"`
		Rules      privacy.Rules      `json:"rules"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if err := h.api.Privacy.SaveDraft(r.Context(), domain.PrivacyDraftInput{Controller: in.Controller, Rules: in.Rules},
		h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) privacySaveText(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind    string `json:"kind"`
		Purpose string `json:"purpose"`
		Locale  string `json:"locale"`
		Body    string `json:"body"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if len(in.Body) > maxRenderBody {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"body": "too_long"}})
		return
	}
	if err := h.api.Privacy.SaveDraftText(r.Context(), in.Kind, in.Purpose, in.Locale, in.Body, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) privacyPublish(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Material bool `json:"material"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	rs, err := h.api.Privacy.PublishDraft(r.Context(), in.Material, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"version": rs.Version})
}

// privacyRenewals is how many people must agree again to a consent text that changed, for the admin Overview.
func (h handlerCtx) privacyRenewals(w http.ResponseWriter, r *http.Request) {
	st, err := h.api.Privacy.Renewals(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"people": st.People, "reachable": st.Reachable,
		"lastReminded": st.LastReminded, "nextReminder": st.NextReminder})
}

// privacyEnded is who withdrew (or let expire) a consent the community can't do without and still has an open
// account, for the admin Overview.
func (h handlerCtx) privacyEnded(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.Privacy.ConsentsEnded(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	lang := r.URL.Query().Get("lang")
	type person struct {
		ID       int64     `json:"id"`
		Name     string    `json:"name"`
		Purposes []string  `json:"purposes"`
		At       time.Time `json:"at"`
	}
	out := make([]person, 0, len(list))
	for _, c := range list {
		titles := make([]string, 0, len(c.Purposes))
		for _, code := range c.Purposes {
			if p, ok := h.api.Privacy.Purpose(code); ok {
				titles = append(titles, h.api.Privacy.I18n.T(lang, p.TitleKey, nil, nil))
			}
		}
		out = append(out, person{ID: c.UserID, Name: c.Name, Purposes: titles, At: c.At})
	}
	WriteJSON(w, http.StatusOK, map[string]any{"people": out})
}

// privacyRemindRenewals sends them the new texts in the bot again.
func (h handlerCtx) privacyRemindRenewals(w http.ResponseWriter, r *http.Request) {
	n, err := h.api.Privacy.RemindRenewals(r.Context(), h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"people": n})
}

func (h handlerCtx) privacyDiscard(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Privacy.DiscardDraft(r.Context(), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type consentEventDTO struct {
	ID         int64          `json:"id"`
	Purpose    string         `json:"purpose"`
	Action     string         `json:"action"`
	DocumentID *int64         `json:"documentId"`
	Target     string         `json:"target"`
	Via        string         `json:"via"`
	ByUser     *userRef       `json:"byUser"`
	Evidence   map[string]any `json:"evidence"`
	At         time.Time      `json:"at"`
}

func (h handlerCtx) toConsentEvent(r *http.Request, n *namer, e domain.ConsentEvent) consentEventDTO {
	return consentEventDTO{ID: e.ID, Purpose: e.Purpose, Action: e.Action, DocumentID: e.DocumentID, Target: e.Target,
		Via: e.Via, ByUser: h.userRef(r.Context(), n, e.ByUser), Evidence: e.Evidence, At: e.At}
}

type consentStateDTO struct {
	Purpose  string           `json:"purpose"`
	Category string           `json:"category"`
	Title    string           `json:"title"`
	Optional bool             `json:"optional"`
	Given    bool             `json:"given"`
	Renewal  bool             `json:"renewal"`
	Last     *consentEventDTO `json:"last"`
}

// consentStates is where a user stands with each purpose that asks consent, titles in lang.
func (h handlerCtx) consentStates(r *http.Request, n *namer, userID int64, lang string) ([]consentStateDTO, error) {
	st, err := h.api.Privacy.State(r.Context(), userID)
	if err != nil {
		return nil, err
	}
	out := make([]consentStateDTO, 0, len(st))
	for _, s := range st {
		d := consentStateDTO{Purpose: s.Purpose.Code, Category: s.Purpose.Category, Optional: s.Purpose.Optional,
			Title: h.api.Privacy.I18n.T(lang, s.Purpose.TitleKey, nil, nil), Given: s.Given, Renewal: s.Renewal}
		if s.Last != nil {
			e := h.toConsentEvent(r, n, *s.Last)
			d.Last = &e
		}
		out = append(out, d)
	}
	return out, nil
}

func (h handlerCtx) userConsents(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Users.R.Users.Get(r.Context(), id); err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	states, err := h.consentStates(r, n, id, r.URL.Query().Get("lang"))
	if err != nil {
		h.fail(w, err)
		return
	}
	events, err := h.api.Privacy.History(r.Context(), id)
	if err != nil {
		h.fail(w, err)
		return
	}
	history := make([]consentEventDTO, 0, len(events))
	for _, e := range events {
		history = append(history, h.toConsentEvent(r, n, e))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"states": states, "history": history})
}

// paperConsent records a consent the resident signed on paper, against the current text.
func (h handlerCtx) paperConsent(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r, "id")
	if err != nil {
		h.fail(w, err)
		return
	}
	var in struct {
		Purpose string `json:"purpose"`
		Locale  string `json:"locale"`
		Note    string `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Users.R.Users.Get(r.Context(), id); err != nil {
		h.fail(w, err)
		return
	}
	d, err := h.api.Privacy.Text(r.Context(), domain.DocConsent, in.Purpose, in.Locale)
	if err != nil {
		h.fail(w, err)
		return
	}
	ev := map[string]any{}
	if in.Note != "" {
		ev["note"] = in.Note
	}
	e, err := h.api.Privacy.Give(r.Context(), domain.GiveInput{Purpose: in.Purpose, UserID: &id, DocumentID: d.ID,
		Via: domain.ViaPaper, Evidence: ev}, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, h.toConsentEvent(r, n, e))
}

// myConsentDTO is where the person stands with one purpose, with the text to agree to.
type myConsentDTO struct {
	consentStateDTO
	Description string   `json:"description"`
	Data        []string `json:"data"`
	DocumentID  int64    `json:"documentId"`
	Version     int      `json:"version"`
	HTML        string   `json:"html"`
}

func (h handlerCtx) myConsentState(r *http.Request, n *namer, u domain.User, st domain.ConsentState, lang string) (myConsentDTO, error) {
	p := h.api.Privacy
	d := myConsentDTO{consentStateDTO: consentStateDTO{Purpose: st.Purpose.Code, Category: st.Purpose.Category,
		Optional: st.Purpose.Optional, Title: p.I18n.T(lang, st.Purpose.TitleKey, nil, nil), Given: st.Given, Renewal: st.Renewal},
		Data: []string{}}
	if st.Purpose.DescriptionKey != "" {
		d.Description = p.I18n.T(lang, st.Purpose.DescriptionKey, nil, nil)
	}
	for _, k := range st.Purpose.DataKeys {
		d.Data = append(d.Data, p.I18n.T(lang, k, nil, nil))
	}
	if st.Last != nil {
		e := h.toConsentEvent(r, n, *st.Last)
		d.Last = &e
	}
	doc, err := p.Text(r.Context(), domain.DocConsent, st.Purpose.Code, lang)
	if err != nil {
		return d, err
	}
	d.DocumentID, d.Version, d.HTML = doc.ID, doc.Version, pagemd.Render(doc.Body).HTML
	return d, nil
}

func (h handlerCtx) userLang(r *http.Request, u domain.User) string {
	if l := r.URL.Query().Get("lang"); l != "" {
		return l
	}
	return u.Locale
}

// myConsents lists the person's consents: every purpose the rules ask consent for, and the log.
func (h handlerCtx) myConsents(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	lang := h.userLang(r, u)
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.Privacy.State(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]myConsentDTO, 0, len(st))
	for _, s := range st {
		d, err := h.myConsentState(r, n, u, s, lang)
		if err != nil {
			h.fail(w, err)
			return
		}
		out = append(out, d)
	}
	events, err := h.api.Privacy.History(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	history := make([]consentEventDTO, 0, len(events))
	for _, e := range events {
		history = append(history, h.toConsentEvent(r, n, e))
	}
	me, err := h.api.Users.Get(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"consents": out, "history": history, "policyUrl": domain.PolicyPath,
		"eraseRequestedAt": me.EraseRequestedAt})
}

// myConsent is one purpose's state and text, for the dialog shown when an action needs consent.
func (h handlerCtx) myConsent(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	code := r.PathValue("purpose")
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	st, err := h.api.Privacy.State(r.Context(), u.ID)
	if err != nil {
		h.fail(w, err)
		return
	}
	for _, s := range st {
		if s.Purpose.Code == code {
			d, err := h.myConsentState(r, n, u, s, h.userLang(r, u))
			if err != nil {
				h.fail(w, err)
				return
			}
			WriteJSON(w, http.StatusOK, d)
			return
		}
	}
	h.fail(w, domain.ErrNotFound) // unknown, or the rules ask no consent for it
}

func (h handlerCtx) giveConsent(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	var in struct {
		Purpose    string `json:"purpose"`
		DocumentID int64  `json:"documentId"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if in.Purpose == "" {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"purpose": "required"}})
		return
	}
	a := h.actor(r)
	e, err := h.api.Privacy.Give(r.Context(), domain.GiveInput{Purpose: in.Purpose, UserID: &u.ID, DocumentID: in.DocumentID,
		Via: domain.ViaWeb, Evidence: map[string]any{"ip": a.IP, "userAgent": r.UserAgent()}}, a)
	if err != nil {
		h.fail(w, err)
		return
	}
	n, err := newNamer(r.Context(), h.api)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, h.toConsentEvent(r, n, e))
}

func (h handlerCtx) withdrawConsent(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	if _, err := h.api.Privacy.Withdraw(r.Context(), u.ID, r.PathValue("purpose"), domain.ViaWeb, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// requestErase records the person's own request to have their data erased (#394); the admins decide.
func (h handlerCtx) requestErase(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	if err := h.api.Users.RequestErase(r.Context(), u.ID, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// cancelErase takes the person's request back.
func (h handlerCtx) cancelErase(w http.ResponseWriter, r *http.Request) {
	u, _ := CurrentUser(r)
	if err := h.api.Users.CancelEraseRequest(r.Context(), u.ID, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
