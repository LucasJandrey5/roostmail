package inboxes

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"roostmail/backend/internal/auth"
	"roostmail/backend/internal/platform/validation"
)

type Handler struct {
	service *Service
	auth    *auth.Handler
	logger  *slog.Logger
}

func New(service *Service, authentication *auth.Handler, logger *slog.Logger) *Handler {
	return &Handler{service, authentication, logger}
}

func (h *Handler) Register(mux *http.ServeMux) {
	bind := func(pattern string, admin bool, fn func(http.ResponseWriter, *http.Request, auth.User)) {
		mux.HandleFunc(pattern, h.auth.Protect(admin, fn))
	}
	bind("GET /api/v1/inboxes", false, h.list)
	bind("PUT /api/v1/inboxes/navigation", false, h.navigation)
	bind("GET /api/v1/inboxes/{id}", false, h.get)
	bind("GET /api/v1/admin/inboxes", true, h.list)
	bind("POST /api/v1/admin/inboxes", true, h.create)
	bind("GET /api/v1/admin/inboxes/{id}", true, h.get)
	bind("PATCH /api/v1/admin/inboxes/{id}", true, h.update)
	bind("GET /api/v1/admin/inboxes/{id}/members", true, h.members)
	bind("PUT /api/v1/admin/inboxes/{id}/members/{user_id}", true, h.setMember)
	bind("DELETE /api/v1/admin/inboxes/{id}/members/{user_id}", true, h.removeMember)
}
func jsonResponse(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
func fail(w http.ResponseWriter, status int, code, message string, fields validation.Fields) {
	body := map[string]any{"code": code, "message": message, "fields": fields.Legacy()}
	if len(fields) > 0 {
		body["field_errors"] = fields
	}
	jsonResponse(w, status, body)
}
func (h *Handler) failure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrConnection):
		fail(w, 400, "inbox_connection", "Choose an available Hostinger or Resend connection.", validation.Fields{"connection_id": {Code: "inbox_connection", Message: "Choose an available Hostinger or Resend connection."}})
	case errors.Is(err, ErrBound):
		fail(w, 409, "provider_bound_address", "Unlink this inbox from its provider before changing its address.", nil)
	case errors.Is(err, ErrNotFound):
		fail(w, 404, "inbox_not_found", "This inbox is not available.", nil)
	case errors.Is(err, ErrForbidden):
		fail(w, 403, "forbidden", "This action is not available for your account.", nil)
	case errors.Is(err, ErrMember):
		fail(w, 400, "invalid_member", "Choose an active team member. Administrators already have full access.", nil)
	case errors.Is(err, ErrConflict):
		fail(w, 409, "address_in_use", "This email address already belongs to an inbox.", validation.Fields{"address": {Code: "address_in_use", Message: "Choose another email address, or reactivate the existing inbox."}})
	default:
		h.logger.Error("Inbox operation unavailable")
		fail(w, 503, "service_unavailable", "The request could not be completed. Please try again.", nil)
	}
}
func decode(w http.ResponseWriter, r *http.Request, target any) bool {
	return decodeBounded(w, r, target, 16384)
}
func decodeBounded(w http.ResponseWriter, r *http.Request, target any, limit int64) bool {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(target); err == nil {
		if d.Decode(new(any)) == io.EOF {
			return true
		}
	}
	fail(w, 400, "invalid_request", "Provide a valid JSON request.", nil)
	return false
}
func pageParams(w http.ResponseWriter, r *http.Request) (string, int, bool) {
	cursor := r.URL.Query().Get("cursor")
	limit := 50
	if cursor != "" && !validID(cursor) {
		fail(w, 400, "invalid_cursor", "The page cursor is invalid. Reload the list.", nil)
		return "", 0, false
	}
	if value := r.URL.Query().Get("limit"); value != "" {
		n, err := strconv.Atoi(value)
		if err != nil || n < 1 || n > 100 {
			fail(w, 400, "invalid_limit", "Use a page size between 1 and 100.", nil)
			return "", 0, false
		}
		limit = n
	}
	return cursor, limit, true
}
func pathID(w http.ResponseWriter, r *http.Request) bool {
	if validID(r.PathValue("id")) {
		return true
	}
	fail(w, 404, "inbox_not_found", "This inbox is not available.", nil)
	return false
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request, u auth.User) {
	cursor, limit, ok := pageParams(w, r)
	if !ok {
		return
	}
	page, err := h.service.List(r.Context(), u.ID, cursor, limit)
	if err != nil {
		h.failure(w, err)
		return
	}
	jsonResponse(w, 200, page)
}
func (h *Handler) get(w http.ResponseWriter, r *http.Request, u auth.User) {
	if !pathID(w, r) {
		return
	}
	in, err := h.service.Authorize(r.Context(), u.ID, r.PathValue("id"), Read)
	if err != nil {
		h.failure(w, err)
		return
	}
	jsonResponse(w, 200, in)
}
func input(w http.ResponseWriter, r *http.Request, create bool) (Input, bool) {
	var in Input
	if !decode(w, r, &in) {
		return in, false
	}
	if fields := in.validate(create); len(fields) > 0 {
		fail(w, 400, "validation_failed", "Check the highlighted fields.", fields)
		return in, false
	}
	return in, true
}
func (h *Handler) create(w http.ResponseWriter, r *http.Request, u auth.User) {
	in, ok := input(w, r, true)
	if !ok {
		return
	}
	result, err := h.service.Create(r.Context(), u.ID, in)
	if err != nil {
		h.failure(w, err)
		return
	}
	jsonResponse(w, 201, result)
}
func (h *Handler) update(w http.ResponseWriter, r *http.Request, u auth.User) {
	if !pathID(w, r) {
		return
	}
	in, ok := input(w, r, false)
	if !ok {
		return
	}
	result, err := h.service.Update(r.Context(), u.ID, r.PathValue("id"), in)
	if err != nil {
		h.failure(w, err)
		return
	}
	jsonResponse(w, 200, result)
}
func (h *Handler) members(w http.ResponseWriter, r *http.Request, u auth.User) {
	if !pathID(w, r) {
		return
	}
	cursor, limit, ok := pageParams(w, r)
	if !ok {
		return
	}
	page, err := h.service.Members(r.Context(), u.ID, r.PathValue("id"), cursor, limit)
	if err != nil {
		h.failure(w, err)
		return
	}
	jsonResponse(w, 200, page)
}
func (h *Handler) setMember(w http.ResponseWriter, r *http.Request, u auth.User) {
	if !pathID(w, r) {
		return
	}
	if !validID(r.PathValue("user_id")) {
		h.failure(w, ErrMember)
		return
	}
	var in struct {
		CanSend *bool `json:"can_send"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.CanSend == nil {
		fail(w, 400, "validation_failed", "Select a permission level.", nil)
		return
	}
	if err := h.service.SetMember(r.Context(), u.ID, r.PathValue("id"), r.PathValue("user_id"), in.CanSend); err != nil {
		h.failure(w, err)
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request, u auth.User) {
	if !pathID(w, r) {
		return
	}
	if !validID(r.PathValue("user_id")) {
		h.failure(w, ErrMember)
		return
	}
	if err := h.service.SetMember(r.Context(), u.ID, r.PathValue("id"), r.PathValue("user_id"), nil); err != nil {
		h.failure(w, err)
		return
	}
	w.WriteHeader(204)
}
