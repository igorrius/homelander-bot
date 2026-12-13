package httpapi

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// maxLanguageFile caps an uploaded language pack (every text of the site and the bot).
const maxLanguageFile = 4 << 20

// registerLanguages adds the language pack routes when packs are served.
func registerLanguages(h handlerCtx, routes map[string]adminRoute) {
	if h.api.Languages == nil {
		return
	}
	routes["GET /api/v1/admin/languages"] = adminRoute{domain.PermSiteManage, h.listLanguages}
	routes["POST /api/v1/admin/languages"] = adminRoute{domain.PermSiteManage, h.addLanguage}
	routes["GET /api/v1/admin/languages/{code}/file"] = adminRoute{domain.PermSiteManage, h.exportLanguage}
	routes["PUT /api/v1/admin/languages/{code}/file"] = adminRoute{domain.PermSiteManage, h.importLanguage}
	routes["DELETE /api/v1/admin/languages/{code}"] = adminRoute{domain.PermSiteManage, h.deleteLanguage}
}

type languageDTO struct {
	Code     string                  `json:"code"`
	Name     string                  `json:"name"`
	Builtin  bool                    `json:"builtin"`
	Bot      domain.LanguageCoverage `json:"bot"`
	Web      domain.LanguageCoverage `json:"web"`
	Complete bool                    `json:"complete"`
}

func toLanguageDTO(l domain.LanguageInfo) languageDTO {
	return languageDTO{Code: l.Code, Name: l.Name, Builtin: l.Builtin, Bot: l.Bot, Web: l.Web, Complete: l.Complete}
}

func (h handlerCtx) listLanguages(w http.ResponseWriter, r *http.Request) {
	list, err := h.api.Languages.Languages(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]languageDTO, 0, len(list))
	for _, l := range list {
		out = append(out, toLanguageDTO(l))
	}
	WriteJSON(w, http.StatusOK, out)
}

func (h handlerCtx) addLanguage(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Code string `json:"code"`
		Name string `json:"name"`
	}
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	l, err := h.api.Languages.Add(r.Context(), in.Code, in.Name, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, toLanguageDTO(l))
}

func (h handlerCtx) exportLanguage(w http.ResponseWriter, r *http.Request) {
	f, err := h.api.Languages.Export(r.Context(), r.PathValue("code"))
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="homelander-%s.json"`, f.Code))
	WriteJSON(w, http.StatusOK, f)
}

// importLanguage replaces a pack's texts with an uploaded file (JSON body);
// wrong texts refuse it, listed in details.problems.
func (h handlerCtx) importLanguage(w http.ResponseWriter, r *http.Request) {
	var in domain.LanguageExport
	if err := decodeLimit(r, &in, maxLanguageFile); err != nil {
		h.fail(w, err)
		return
	}
	l, problems, err := h.api.Languages.Import(r.Context(), r.PathValue("code"), in, h.actor(r))
	if err != nil {
		if len(problems) > 0 {
			lines := make([]string, 0, min(len(problems), 20))
			for _, p := range problems[:min(len(problems), 20)] {
				lines = append(lines, p.Part+" "+p.Key+": "+p.Reason)
			}
			err = &domain.ValidationError{Fields: map[string]string{"file": "texts"}, Details: map[string]string{"problems": strings.Join(lines, "\n")}}
		}
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toLanguageDTO(l))
}

func (h handlerCtx) deleteLanguage(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Languages.Delete(r.Context(), r.PathValue("code"), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// languageTexts serves a language pack's site texts to the browser.
func (h handlerCtx) languageTexts(w http.ResponseWriter, r *http.Request) {
	if h.api.Languages == nil {
		WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	texts, err := h.api.Languages.WebTexts(r.Context(), r.PathValue("code"))
	if err != nil {
		h.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-cache")
	WriteJSON(w, http.StatusOK, texts)
}
