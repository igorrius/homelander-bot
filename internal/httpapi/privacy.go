package httpapi

import (
	"net/http"

	"github.com/igorrius/homelander-bot/internal/domain"
	"github.com/igorrius/homelander-bot/internal/pagemd"
)

// registerPrivacyPublic adds what anyone may read about personal data: the consent text of the
// registration form. The policy itself is the simple page /p/privacy (see readSimplePage).
func registerPrivacyPublic(h handlerCtx) {
	if h.api.Privacy == nil {
		return
	}
	h.s.API().HandleFunc("GET /api/v1/privacy/registration", h.registrationConsent)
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
	res := pagemd.Render(d.Body)
	title := h.api.Privacy.I18n.T(d.Locale, "privacy.policyTitle", nil, nil)
	if len(res.Outline) > 0 && res.Outline[0].Level == 1 {
		title = res.Outline[0].Text
	}
	writeJSONCached(w, "public, max-age=30", map[string]any{
		"slug": "privacy", "title": title, "edition": d.Version, "publishedAt": d.PublishedAt, "current": nil,
		"withdrawn": false, "lang": d.Locale, "fallback": lang != "" && lang != d.Locale, "visibility": string(domain.VisPublic),
		"html": res.HTML, "outline": res.Outline,
	})
}
