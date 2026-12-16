package httpapi

import (
	"net/http"
	"strconv"
	"time"

	"github.com/igorrius/homelander-bot/internal/domain"
)

// Request processes in the panel (spec 2026-12-15 §6.4–6.5, stage 2): the editors (requests.manage) save a draft as
// often as they like, see its problems, and publish it as the next version, moving the open requests or not.

type requestProcessVersionDTO struct {
	Version     int        `json:"version"`
	PublishedAt *time.Time `json:"publishedAt"`
	PublishedBy *int64     `json:"publishedBy"`
}

type requestProcessOpenDTO struct {
	Version int    `json:"version"`
	State   string `json:"state"`
	Count   int    `json:"count"`
}

type requestProcessDTO struct {
	Key        string                     `json:"key"`
	Name       map[string]string          `json:"name"`
	Published  *domain.Process            `json:"published"`
	Draft      *domain.Process            `json:"draft"`
	Versions   []requestProcessVersionDTO `json:"versions"`
	Categories []int64                    `json:"categories"`
	Open       []requestProcessOpenDTO    `json:"open"`
	BuiltIn    bool                       `json:"builtIn"`
	UpdatedAt  *time.Time                 `json:"updatedAt"`
}

func toRequestProcess(p domain.ProcessInfo) requestProcessDTO {
	out := requestProcessDTO{Key: p.Key, Name: p.Name, Published: p.Published, Draft: p.Draft, Categories: p.Categories,
		BuiltIn: p.BuiltIn, Versions: []requestProcessVersionDTO{}, Open: []requestProcessOpenDTO{}}
	if out.Name == nil {
		out.Name = map[string]string{}
	}
	if !p.UpdatedAt.IsZero() {
		at := p.UpdatedAt
		out.UpdatedAt = &at
	}
	for _, v := range p.Versions {
		d := requestProcessVersionDTO{Version: v.Version, PublishedBy: v.PublishedBy}
		if !v.PublishedAt.IsZero() {
			at := v.PublishedAt
			d.PublishedAt = &at
		}
		out.Versions = append(out.Versions, d)
	}
	for _, o := range p.Open {
		out.Open = append(out.Open, requestProcessOpenDTO{Version: o.Version, State: o.State, Count: o.Count})
	}
	return out
}

func (h handlerCtx) listRequestProcesses(w http.ResponseWriter, r *http.Request) {
	ps, err := h.api.Requests.Processes(r.Context())
	if err != nil {
		h.fail(w, err)
		return
	}
	out := make([]requestProcessDTO, 0, len(ps))
	for _, p := range ps {
		out = append(out, toRequestProcess(p))
	}
	WriteJSON(w, http.StatusOK, map[string]any{"items": out})
}

func (h handlerCtx) getRequestProcess(w http.ResponseWriter, r *http.Request) {
	p, err := h.api.Requests.Process(r.Context(), r.PathValue("key"))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toRequestProcess(p))
}

type requestProcessSaveDTO struct {
	Key   string            `json:"key"`
	Name  map[string]string `json:"name"`
	Graph domain.Process    `json:"graph"`
}

// saveRequestProcess stores a draft (creating the process on POST) and answers with it and its problems.
func (h handlerCtx) saveRequestProcess(w http.ResponseWriter, r *http.Request) {
	var in requestProcessSaveDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	key := r.PathValue("key")
	if key == "" {
		key = in.Key
		if key != "" {
			if _, err := h.api.Requests.Process(r.Context(), key); err == nil {
				h.fail(w, &domain.ValidationError{Fields: map[string]string{"key": "taken"}})
				return
			}
		}
	}
	p, problems, err := h.api.Requests.SaveProcessDraft(r.Context(), key, in.Name, in.Graph, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"process": toRequestProcess(p), "problems": problems})
}

func (h handlerCtx) validateRequestProcess(w http.ResponseWriter, r *http.Request) {
	var in requestProcessSaveDTO
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	problems, err := h.api.Requests.ValidateProcess(r.Context(), in.Graph)
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"problems": problems})
}

func (h handlerCtx) deleteRequestProcess(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Requests.DeleteProcess(r.Context(), r.PathValue("key"), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) discardRequestProcess(w http.ResponseWriter, r *http.Request) {
	if err := h.api.Requests.DiscardProcessDraft(r.Context(), r.PathValue("key"), h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h handlerCtx) draftRequestProcessFrom(w http.ResponseWriter, r *http.Request) {
	v, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || v < 1 {
		h.fail(w, &domain.ValidationError{Fields: map[string]string{"version": "invalid"}})
		return
	}
	p, err := h.api.Requests.DraftFromVersion(r.Context(), r.PathValue("key"), v, h.actor(r))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, toRequestProcess(p))
}

func (h handlerCtx) previewRequestProcess(w http.ResponseWriter, r *http.Request) {
	p, err := h.api.Requests.PublishPreview(r.Context(), r.PathValue("key"))
	if err != nil {
		h.fail(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, p)
}

func (h handlerCtx) publishRequestProcess(w http.ResponseWriter, r *http.Request) {
	var in domain.ProcessPublishInput
	if err := decode(r, &in); err != nil {
		h.fail(w, err)
		return
	}
	if _, err := h.api.Requests.PublishProcess(r.Context(), r.PathValue("key"), in, h.actor(r)); err != nil {
		h.fail(w, err)
		return
	}
	h.getRequestProcess(w, r)
}
