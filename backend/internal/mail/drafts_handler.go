package mail

import (
	"net/http"
	"roostmail/backend/internal/auth"
)

func (h *Handler) registerDrafts(mux *http.ServeMux) {
	h.registerComposeAttachments(mux)
	bind := func(pattern string, fn func(http.ResponseWriter, *http.Request, auth.User)) {
		mux.HandleFunc(pattern, h.auth.Protect(false, fn))
	}
	bind("GET /api/v1/inboxes/{id}/drafts", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		for name, values := range r.URL.Query() {
			if name != "cursor" || len(values) != 1 {
				h.failure(w, errInvalid)
				return
			}
		}
		p, e := h.service.Drafts(r.Context(), u.ID, r.PathValue("id"), r.URL.Query().Get("cursor"))
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, p)
	})
	bind("GET /api/v1/inboxes/{id}/drafts/{draft_id}", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		d, e := h.service.Draft(r.Context(), u.ID, r.PathValue("id"), r.PathValue("draft_id"))
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, d)
	})
	bind("PUT /api/v1/inboxes/{id}/drafts/{draft_id}", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in DraftInput
		if e := decodeLimit(w, r, &in, 512<<10); e != nil {
			h.failure(w, e)
			return
		}
		d, e := h.service.SaveDraft(r.Context(), u.ID, r.PathValue("id"), r.PathValue("draft_id"), in)
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, d)
	})
	bind("DELETE /api/v1/inboxes/{id}/drafts/{draft_id}", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in DraftVersion
		if e := decode(w, r, &in); e != nil {
			h.failure(w, e)
			return
		}
		if e := h.service.DiscardDraft(r.Context(), u.ID, r.PathValue("id"), r.PathValue("draft_id"), in.Version); e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 204, nil)
	})
	bind("POST /api/v1/inboxes/{id}/drafts/{draft_id}/send", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in DraftVersion
		if e := decode(w, r, &in); e != nil {
			h.failure(w, e)
			return
		}
		d, e := h.service.SendDraft(r.Context(), u.ID, r.PathValue("id"), r.PathValue("draft_id"), in.Version)
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 202, d)
	})
}
