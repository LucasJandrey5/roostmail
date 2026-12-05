package auth

import (
	"errors"
	"net/http"
)

func (h *Handler) mfaStatus(w http.ResponseWriter, r *http.Request, user User) {
	state, err := h.store.mfaState(r.Context(), user, cookieValue(r, h.sessionCookie()))
	if err != nil {
		h.failure(w, err)
		return
	}
	writeJSON(w, 200, state)
}
func (h *Handler) factorAttempt(r *http.Request, user User) Attempt {
	a := h.attempt(r)
	a.UserID = &user.ID
	a.Email = &user.Email
	return a
}
func (h *Handler) mfaFailure(w http.ResponseWriter, r *http.Request, user User, err error) {
	a := h.factorAttempt(r, user)
	a.Reason = "mfa_rejected"
	status, code, message := 400, "invalid_mfa", "The code is invalid, expired, or already used. Try a new code."
	switch {
	case errors.Is(err, errForbidden):
		status = 403
		code = "forbidden"
		message = "The authenticator request was rejected. Reload and try again."
		a.Reason = "mfa_request_rejected"
	case errors.Is(err, errMFA):
	case errors.Is(err, errCredentials):
		status = 401
		code = "invalid_credentials"
		message = "Email or password is incorrect."
	case errors.Is(err, errMFARequired):
		status = 403
		code = "mfa_enrollment_required"
		message = "Set up an authenticator before enabling this requirement."
	case errors.Is(err, errMFAPolicy):
		status = 409
		code = "mfa_policy_conflict"
		message = "This action is not available under the current authenticator settings."
	default:
		a.Outcome = "error"
		a.Reason = "mfa_unavailable"
		status = 503
		code = "service_unavailable"
		message = "Authenticator verification is temporarily unavailable. Try again."
	}
	h.auditFailure(w, r, a, status, code, message)
}
func (h *Handler) mfaInvalidBody(w http.ResponseWriter, r *http.Request, user User) {
	a := h.factorAttempt(r, user)
	a.Reason = "mfa_invalid_request"
	h.auditFailure(w, r, a, 400, "invalid_request", "Check the form and try again.")
}
func (h *Handler) mfaRate(w http.ResponseWriter, r *http.Request, user User) bool {
	ok, err := h.allowed(r, "mfa", user.ID)
	if err != nil {
		h.mfaFailure(w, r, user, err)
		return false
	}
	if !ok {
		a := h.factorAttempt(r, user)
		a.Outcome = "throttled"
		a.Reason = "mfa_attempt_limit"
		h.auditFailure(w, r, a, 429, "throttled", "Too many attempts. Try again in 15 minutes.")
		return false
	}
	return true
}
func (h *Handler) factorPassword(r *http.Request, user User, password string) (string, error) {
	if len(password) == 0 || len(password) > 1024 {
		return "", errCredentials
	}
	current, hash, err := h.store.account(r.Context(), user.Email)
	if err != nil {
		return "", err
	}
	if !current.Active || !h.passwords.verify(r.Context(), password, hash) {
		return "", errCredentials
	}
	return hash, r.Context().Err()
}
func (h *Handler) enrollTOTP(w http.ResponseWriter, r *http.Request, user User) {
	if !h.mfaRate(w, r, user) {
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	if decode(w, r, &in) != nil {
		h.mfaInvalidBody(w, r, user)
		return
	}
	hash, err := h.factorPassword(r, user, in.Password)
	if err != nil {
		h.mfaFailure(w, r, user, err)
		return
	}
	secret, uri, err := h.beginEnrollment(r.Context(), user, cookieValue(r, h.sessionCookie()), hash, h.factorAttempt(r, user))
	if err != nil {
		h.mfaFailure(w, r, user, err)
		return
	}
	writeJSON(w, 200, map[string]string{"secret": secret, "uri": uri})
}
func (h *Handler) confirmTOTP(w http.ResponseWriter, r *http.Request, user User) {
	if !h.mfaRate(w, r, user) {
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if decode(w, r, &in) != nil {
		h.mfaInvalidBody(w, r, user)
		return
	}
	token := newToken()
	codes, err := h.confirmEnrollment(r.Context(), user, cookieValue(r, h.sessionCookie()), in.Code, token, h.factorAttempt(r, user))
	if err != nil {
		h.mfaFailure(w, r, user, err)
		return
	}
	h.setSession(w, token)
	writeJSON(w, 200, map[string]any{"recovery_codes": codes})
}
func (h *Handler) verifyTOTP(w http.ResponseWriter, r *http.Request, user User) {
	if !h.mfaRate(w, r, user) {
		return
	}
	var in struct {
		Code string `json:"code"`
	}
	if decode(w, r, &in) != nil {
		h.mfaInvalidBody(w, r, user)
		return
	}
	state, err := h.store.mfaState(r.Context(), user, cookieValue(r, h.sessionCookie()))
	if err == nil && state.State != "verify" {
		err = errMFA
	}
	token := newToken()
	if err == nil {
		err = h.verifyFactor(r.Context(), user, cookieValue(r, h.sessionCookie()), in.Code, token, h.factorAttempt(r, user))
	}
	if err != nil {
		h.mfaFailure(w, r, user, err)
		return
	}
	h.setSession(w, token)
	writeJSON(w, 200, map[string]any{"user": user})
}

type factorInput struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

func (h *Handler) disableTOTP(w http.ResponseWriter, r *http.Request, user User) {
	h.mutateTOTP(w, r, user, "disable")
}
func (h *Handler) regenerateRecovery(w http.ResponseWriter, r *http.Request, user User) {
	h.mutateTOTP(w, r, user, "regenerate")
}
func (h *Handler) mutateTOTP(w http.ResponseWriter, r *http.Request, user User, action string) {
	if !h.mfaRate(w, r, user) {
		return
	}
	var in factorInput
	if decode(w, r, &in) != nil {
		h.mfaInvalidBody(w, r, user)
		return
	}
	hash, err := h.factorPassword(r, user, in.Password)
	if err != nil {
		h.mfaFailure(w, r, user, err)
		return
	}
	token := newToken()
	codes, err := h.changeFactor(r.Context(), user, cookieValue(r, h.sessionCookie()), hash, in.Code, action, token, h.factorAttempt(r, user))
	if err != nil {
		h.mfaFailure(w, r, user, err)
		return
	}
	h.setSession(w, token)
	if action == "disable" {
		w.WriteHeader(204)
	} else {
		writeJSON(w, 200, map[string]any{"recovery_codes": codes})
	}
}
func (h *Handler) updateMFAPolicy(w http.ResponseWriter, r *http.Request, user User) {
	if !h.mfaRate(w, r, user) {
		return
	}
	var in struct {
		Required *bool  `json:"required"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if decode(w, r, &in) != nil || in.Required == nil {
		h.mfaInvalidBody(w, r, user)
		return
	}
	hash, err := h.factorPassword(r, user, in.Password)
	if err == nil {
		err = h.setMFAPolicy(r.Context(), user, cookieValue(r, h.sessionCookie()), hash, in.Code, *in.Required, h.factorAttempt(r, user))
	}
	if err != nil {
		h.mfaFailure(w, r, user, err)
		return
	}
	writeJSON(w, 200, map[string]bool{"required": *in.Required})
}
