package auth

import (
	"context"
	"net/http"
	"time"
)

// Protect exposes the same live-session, administrator and CSRF checks used by
// account endpoints to other application features. The caller never supplies
// the acting user's identity.
func (h *Handler) Protect(admin bool, next func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	protected := h.protected(admin, next)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		protected(w, r.WithContext(ctx))
	}
}

// ProtectStream performs the ordinary bounded GET session/MFA checks before
// handing off the original request lifetime. Stream handlers must revalidate
// with StreamUser before every event and on their bounded heartbeat.
func (h *Handler) ProtectStream(next func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		h.Protect(false, func(w http.ResponseWriter, _ *http.Request, u User) {
			next(w, r, u)
		})(w, r)
	}
}

// StreamUser includes current user/session activity, expiry, revocation and MFA
// policy. It does not treat the principal authenticated at stream open as live.
func (h *Handler) StreamUser(r *http.Request) (User, error) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	r = r.WithContext(ctx)
	u, err := h.current(r)
	if err != nil {
		return User{}, err
	}
	state, err := h.store.mfaState(ctx, u, cookieValue(r, h.sessionCookie()))
	if err != nil {
		return User{}, err
	}
	if state.State != "ready" {
		return User{}, errForbidden
	}
	return u, nil
}

// ConfirmPassword performs rate-limited reauthentication for sensitive settings.
// Call only inside Protect, after the normal session/CSRF/role checks.
func (h *Handler) ConfirmPassword(w http.ResponseWriter, r *http.Request, user User, password string) bool {
	if !h.rate(w, r, "provider-reauth", user.ID) {
		return false
	}
	if _, err := h.factorPassword(r, user, password); err != nil {
		writeError(w, 400, "invalid_password", "The current password is incorrect.", nil)
		return false
	}
	return true
}

// ProtectUpload opts one PUT route into multipart without weakening JSON-only
// account mutations. Session, MFA, Origin and session-bound CSRF remain shared.
func (h *Handler) ProtectUpload(next func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	protected := h.scopedMedia(false, false, "multipart/form-data", next)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.Method != http.MethodPut {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		protected(w, r.WithContext(ctx))
	}
}
