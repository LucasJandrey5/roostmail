package mail

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"roostmail/backend/internal/auth"
)

type Handler struct {
	service *Service
	auth    *auth.Handler
	logger  *slog.Logger
	changes *Changes
	avatars avatarCache
}

func New(s *Service, a *auth.Handler, l *slog.Logger, changes ...*Changes) *Handler {
	h := &Handler{service: s, auth: a, logger: l}
	if len(changes) > 0 {
		h.changes = changes[0]
	}
	return h
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}
func (h *Handler) failure(w http.ResponseWriter, e error) {
	status := 503
	name := "service_unavailable"
	message := "The request could not be completed. Please try again."
	var c code
	if errors.As(e, &c) {
		name = string(c)
		switch c {
		case errNotFound:
			status = 404
			message = "This mail is not available."
		case errForbidden:
			status = 403
			message = "This action is not available for your account."
		case errInvalid, errCursor, errSnapshot:
			status = 400
			message = "Provide a valid request or reload this page."
		case errStale, errConflict, errSource:
			status = 409
			message = "The state changed. Refresh before trying again."
		case errRefreshLimit:
			status = http.StatusTooManyRequests
			w.Header().Set("Retry-After", "10")
			message = "Please wait before checking for mail again."
		case errLarge:
			status = 413
			message = "The request exceeds the supported size."
		default:
			name = "service_unavailable"
		}
	}
	if status == 503 {
		h.logger.Error("Mail operation unavailable")
	}
	respond(w, status, map[string]any{"code": name, "message": message, "fields": nil})
}
func decode(w http.ResponseWriter, r *http.Request, target any) error {
	return decodeLimit(w, r, target, 64<<10)
}
func decodeLimit(w http.ResponseWriter, r *http.Request, target any, limit int64) error {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(target); e != nil {
		var max *http.MaxBytesError
		if errors.As(e, &max) {
			return errLarge
		}
		return errInvalid
	}
	if e := d.Decode(new(any)); e != io.EOF {
		var max *http.MaxBytesError
		if errors.As(e, &max) {
			return errLarge
		}
		return errInvalid
	}
	return nil
}
func pageLimit(r *http.Request, defaultLimit int) int {
	v := r.URL.Query().Get("limit")
	if v == "" {
		return defaultLimit
	}
	n, e := strconv.Atoi(v)
	if e != nil {
		return 0
	}
	return n
}
func (h *Handler) Register(mux *http.ServeMux) {
	h.registerDrafts(mux)
	mux.HandleFunc("GET /api/v1/inboxes/{id}/mail-capture", h.auth.Protect(false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		q := r.URL.Query()
		for key, values := range q {
			if (key != "folder" && key != "cursor" && key != "limit") || len(values) != 1 {
				h.failure(w, errInvalid)
				return
			}
		}
		v, e := h.service.Capture(r.Context(), u.ID, r.PathValue("id"), q.Get("folder"), q.Get("cursor"), pageLimit(r, 25))
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	}))
	mux.HandleFunc("GET /api/v1/inboxes/{id}/mail-events", h.auth.ProtectStream(h.events))
	bind := func(pattern string, admin bool, fn func(http.ResponseWriter, *http.Request, auth.User)) {
		mux.HandleFunc(pattern, h.auth.Protect(admin, fn))
	}
	bind("GET /api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}/download", false, h.attachmentDownload)
	bind("GET /api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}/download-status", false, h.attachmentDownloadStatus)
	bind("POST /api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}/download-requests", false, h.attachmentDownloadStatus)
	bind("GET /api/v1/inboxes/{id}/messages/{message_id}/sender-avatar", false, h.senderAvatar)
	bind("GET /api/v1/inboxes/{id}/messages/{message_id}/attachments/{attachment_id}/preview", false, h.attachmentPreview)
	bind("POST /api/v1/inboxes/{id}/outgoing", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in OutgoingInput
		if e := decode(w, r, &in); e != nil {
			h.failure(w, e)
			return
		}
		v, e := h.service.QueueOutgoing(r.Context(), u.ID, r.PathValue("id"), in)
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 202, v)
	})
	bind("GET /api/v1/inboxes/{id}/outgoing/{outgoing_id}", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		v, e := h.service.Outgoing(r.Context(), u.ID, r.PathValue("id"), r.PathValue("outgoing_id"))
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("POST /api/v1/inboxes/{id}/mail-refresh", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		if r.ContentLength != 0 {
			var body struct{}
			if e := decode(w, r, &body); e != nil {
				h.failure(w, e)
				return
			}
		}
		v, e := h.service.RefreshInbox(r.Context(), u.ID, r.PathValue("id"))
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, http.StatusAccepted, v)
	})
	bind("GET /api/v1/inboxes/{id}/mail-status", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		v, e := h.service.Status(r.Context(), u.ID, r.PathValue("id"))
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("GET /api/v1/inboxes/{id}/mail-search", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		q := r.URL.Query()
		allowed := map[string]bool{"q": true, "from": true, "to": true, "folder": true, "after": true, "before": true, "unread": true, "attachments": true, "sort": true, "cursor": true, "limit": true}
		for key, values := range q {
			if !allowed[key] || len(values) != 1 {
				h.failure(w, errInvalid)
				return
			}
		}
		in := SearchInput{Query: q.Get("q"), From: q.Get("from"), To: q.Get("to"), Folder: q.Get("folder"), Sort: q.Get("sort")}
		for name, target := range map[string]**time.Time{"after": &in.After, "before": &in.Before} {
			if raw := q.Get(name); raw != "" {
				v, e := time.Parse(time.RFC3339, raw)
				if e != nil {
					h.failure(w, errInvalid)
					return
				}
				*target = &v
			}
		}
		for name, target := range map[string]*bool{"unread": &in.Unread, "attachments": &in.Attachments} {
			if raw := q.Get(name); raw != "" {
				if raw != "true" && raw != "false" {
					h.failure(w, errInvalid)
					return
				}
				*target = raw == "true"
			}
		}
		v, e := h.service.Search(r.Context(), u.ID, r.PathValue("id"), in, q.Get("cursor"), pageLimit(r, 20))
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("GET /api/v1/inboxes/{id}/threads", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		f := r.URL.Query().Get("folder")
		if f == "" {
			f = "inbox"
		}
		v, e := h.service.Threads(r.Context(), u.ID, r.PathValue("id"), f, r.URL.Query().Get("cursor"), pageLimit(r, 50))
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("GET /api/v1/inboxes/{id}/threads/{thread_id}/message-headers", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		q := r.URL.Query()
		allowed := map[string]bool{"snapshot_token": true, "anchor_message_id": true, "offset": true}
		for key, values := range q {
			if !allowed[key] || len(values) != 1 {
				h.failure(w, errInvalid)
				return
			}
		}
		offset := 0
		var e error
		if q.Has("offset") {
			offset, e = strconv.Atoi(q.Get("offset"))
		}
		if e != nil {
			h.failure(w, errInvalid)
			return
		}
		v, e := h.service.Headers(r.Context(), u.ID, r.PathValue("id"), r.PathValue("thread_id"), q.Get("snapshot_token"), q.Get("anchor_message_id"), offset)
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("GET /api/v1/inboxes/{id}/threads/{thread_id}/messages/{message_id}", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		for key, values := range r.URL.Query() {
			if key != "snapshot_token" || len(values) != 1 {
				h.failure(w, errInvalid)
				return
			}
		}
		v, e := h.service.MessageBody(r.Context(), u.ID, r.PathValue("id"), r.PathValue("thread_id"), r.PathValue("message_id"), r.URL.Query().Get("snapshot_token"))
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("GET /api/v1/inboxes/{id}/threads/{thread_id}/messages", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		v, e := h.service.Messages(r.Context(), u.ID, r.PathValue("id"), r.PathValue("thread_id"), r.URL.Query().Get("cursor"), pageLimit(r, 10), MessageSelection{Anchor: r.URL.Query().Get("anchor_message_id"), Start: r.URL.Query().Get("start")})
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("PATCH /api/v1/inboxes/{id}/messages/{message_id}/favorite", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in FavoriteInput
		if e := decode(w, r, &in); e != nil {
			h.failure(w, e)
			return
		}
		v, e := h.service.Favorite(r.Context(), u.ID, r.PathValue("id"), r.PathValue("message_id"), in)
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("PATCH /api/v1/inboxes/{id}/placement", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in PlacementInput
		if e := decode(w, r, &in); e != nil {
			h.failure(w, e)
			return
		}
		v, e := h.service.Place(r.Context(), u.ID, r.PathValue("id"), in)
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("PATCH /api/v1/inboxes/{id}/read-state", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in BulkReadInput
		if e := decode(w, r, &in); e != nil {
			h.failure(w, e)
			return
		}
		v, e := h.service.BulkRead(r.Context(), u.ID, r.PathValue("id"), in)
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
	bind("PATCH /api/v1/inboxes/{id}/threads/{thread_id}/read-state", false, func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in ReadInput
		if e := decode(w, r, &in); e != nil {
			h.failure(w, e)
			return
		}
		v, e := h.service.Read(r.Context(), u.ID, r.PathValue("id"), r.PathValue("thread_id"), in)
		if e != nil {
			h.failure(w, e)
			return
		}
		respond(w, 200, v)
	})
}
