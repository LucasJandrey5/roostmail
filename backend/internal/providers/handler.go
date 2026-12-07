package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"time"

	"roostmail/backend/internal/auth"
)

type Handler struct {
	service *Service
	auth    *auth.Handler
	logger  *slog.Logger
}

func New(s *Service, a *auth.Handler, l *slog.Logger) *Handler { return &Handler{s, a, l} }

const base = "/api/v1/admin/connections"

func (h *Handler) Register(m *http.ServeMux) {
	m.HandleFunc("POST /api/v1/webhooks/hostinger/{sid}/{owner}", h.hostingerCallback)
	bind := func(pattern string, fn func(http.ResponseWriter, *http.Request, auth.User)) {
		m.HandleFunc(pattern, h.auth.Protect(true, func(w http.ResponseWriter, r *http.Request, u auth.User) {
			for _, name := range []string{"cid"} {
				if v := r.PathValue(name); v != "" && !uuidPattern.MatchString(v) {
					h.fail(w, errCode("provider_not_found"))
					return
				}
			}
			if c := r.URL.Query().Get("cursor"); c != "" && !uuidPattern.MatchString(c) {
				h.fail(w, errCode("invalid_cursor"))
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
			defer cancel()
			fn(w, r.WithContext(ctx), u)
		}))
	}
	bind("GET "+base, h.connections)
	bind("GET "+base+"/{cid}/hostinger", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		v, e := h.service.HostingerSummary(r.Context(), r.PathValue("cid"))
		h.result(w, v, e)
	})
	bind("GET /api/v1/admin/notification-sender", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		v, e := h.service.NotificationSettings(r.Context())
		h.result(w, v, e)
	})
	bind("PUT /api/v1/admin/notification-sender", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		var in struct {
			Enabled      *bool  `json:"enabled"`
			ConnectionID string `json:"connection_id"`
			DomainID     string `json:"domain_id"`
			SourceID     string `json:"source_id"`
			LocalPart    string `json:"local_part"`
			Version      int64  `json:"version"`
			Password     string `json:"password"`
		}
		if !h.decode(w, r, &in) {
			return
		}
		if in.Enabled == nil {
			h.fail(w, errCode("invalid_request"))
			return
		}
		if !h.auth.ConfirmPassword(w, r, u, in.Password) {
			return
		}
		v, e := h.service.SaveNotificationSettings(r.Context(), u.ID, NotificationSettingsInput{Enabled: *in.Enabled, ConnectionID: in.ConnectionID, DomainID: in.DomainID, SourceID: in.SourceID, LocalPart: in.LocalPart, Version: in.Version})
		h.result(w, v, e)
	})
	bind("GET "+base+"/{cid}/notification-mailboxes", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		v, e := h.service.NotificationMailboxes(r.Context(), u.ID, r.PathValue("cid"), r.URL.Query().Get("cursor"))
		h.result(w, v, e)
	})
	bind("POST "+base, h.save)
	bind("PATCH "+base+"/{cid}", h.save)
	bind("POST "+base+"/{cid}/check", h.check)
	bind("POST "+base+"/{cid}/disconnect", h.disconnect)
	bind("GET "+base+"/{cid}/sender-domains", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		v, e := h.service.SenderDomains(r.Context(), u.ID, r.PathValue("cid"))
		h.result(w, v, e)
	})
	bind("GET /api/v1/admin/providers", func(w http.ResponseWriter, r *http.Request, u auth.User) {
		respond(w, 200, map[string]any{"items": Definitions()})
	})
}
func respond(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func (h *Handler) fail(w http.ResponseWriter, err error) {
	code := safeCode(err)
	status := 400
	switch code {
	case "forbidden":
		status = 403
	case "provider_not_found":
		status = 404
	case "notification_sender_unavailable", "provider_not_implemented", "notification_settings_changed", "provider_conflict", "provider_connection_changed", "provider_busy", "provider_rotation_mismatch":
		status = 409
	case "provider_throttled":
		status = 429
	case "provider_list_rejected":
		status = 502
	case "provider_unavailable", "provider_response", "provider_response_too_large", "provider_key_missing", "provider_key_unreadable":
		status = 503
	}
	var known errCode
	if !errors.As(err, &known) && code == "provider_unavailable" {
		h.logger.Warn("Provider operation unavailable")
	}
	respond(w, status, map[string]any{"code": code, "message": "The provider operation could not be completed. Review the connection and try again.", "fields": map[string]string{}})
}
func (h *Handler) decode(w http.ResponseWriter, r *http.Request, v any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if d.Decode(v) == nil && d.Decode(new(any)) == io.EOF {
		return true
	}
	h.fail(w, errCode("invalid_request"))
	return false
}
func (h *Handler) result(w http.ResponseWriter, v any, err error) {
	if err != nil {
		h.fail(w, err)
		return
	}
	respond(w, 200, v)
}
func (h *Handler) connections(w http.ResponseWriter, r *http.Request, u auth.User) {
	p, e := h.service.Connections(r.Context(), r.URL.Query().Get("cursor"))
	if e != nil {
		h.fail(w, e)
		return
	}
	respond(w, 200, struct {
		Page[Connection]
		Configured bool `json:"configured"`
	}{p, len(h.service.key) == 32})
}
func (h *Handler) save(w http.ResponseWriter, r *http.Request, u auth.User) {
	var in struct {
		Provider Provider `json:"provider"`
		Name     string   `json:"name"`
		APIKey   string   `json:"api_key"`
		Password string   `json:"password"`
	}
	if !h.decode(w, r, &in) {
		return
	}
	if r.PathValue("cid") != "" && in.APIKey != "" && !h.auth.ConfirmPassword(w, r, u, in.Password) {
		return
	}
	c, e := h.service.SaveConnection(r.Context(), u.ID, r.PathValue("cid"), in.Provider, in.Name, in.APIKey)
	h.result(w, c, e)
}
func (h *Handler) check(w http.ResponseWriter, r *http.Request, u auth.User) {
	if e := h.service.Check(r.Context(), u.ID, r.PathValue("cid")); e != nil {
		h.fail(w, e)
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) disconnect(w http.ResponseWriter, r *http.Request, u auth.User) {
	var in struct {
		Password string `json:"password"`
	}
	if !h.decode(w, r, &in) || !h.auth.ConfirmPassword(w, r, u, in.Password) {
		return
	}
	if e := h.service.Disconnect(r.Context(), u.ID, r.PathValue("cid")); e != nil {
		h.fail(w, e)
		return
	}
	w.WriteHeader(204)
}
