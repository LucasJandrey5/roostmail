package auth

import (
	"context"
	"crypto/cipher"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"roostmail/backend/internal/platform/validation"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
)

type Options struct {
	Origin         string
	Secure         bool
	TrustedProxies []string
	Prefix         string
	TOTPKey        []byte
}
type Handler struct {
	store     store
	redis     *redis.Client
	options   Options
	passwords passwords
	dummyHash string
	prefix    string
	proxies   []*net.IPNet
	logger    *slog.Logger
	totp      cipher.AEAD
}

func New(ctx context.Context, db *pgxpool.Pool, cache *redis.Client, options Options, logger *slog.Logger) (*Handler, error) {
	if options.Prefix == "" {
		options.Prefix = "roostmail:auth:"
	}
	h := &Handler{store: store{db}, redis: cache, options: options, passwords: passwords{make(chan struct{}, 4)}, prefix: options.Prefix, logger: logger}
	var err error
	h.totp, err = totpCipher(options.TOTPKey)
	if err != nil {
		return nil, err
	}
	for _, entry := range options.TrustedProxies {
		_, network, err := net.ParseCIDR(entry)
		if err != nil {
			return nil, err
		}
		h.proxies = append(h.proxies, network)
	}
	hash, err := h.passwords.hash(ctx, newToken())
	if err != nil {
		return nil, err
	}
	h.dummyHash = hash
	return h, nil
}

func (h *Handler) Register(mux *http.ServeMux) {
	bind := func(pattern string, handler http.HandlerFunc) {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("X-Content-Type-Options", "nosniff")
			ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
			defer cancel()
			handler(w, r.WithContext(ctx))
		})
	}
	bind("GET /api/v1/auth/context", h.authContext)
	bind("GET /api/v1/setup/status", func(w http.ResponseWriter, r *http.Request) {
		initialized, err := h.store.initialized(r.Context())
		if err != nil {
			h.failure(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"initialized": initialized})
	})
	bind("POST /api/v1/setup/administrator", h.setup)
	bind("POST /api/v1/auth/login", h.login)
	bind("GET /api/v1/auth/me", h.protected(false, func(w http.ResponseWriter, r *http.Request, u User) { writeJSON(w, 200, map[string]any{"user": u}) }))
	bind("POST /api/v1/auth/logout", h.limited(h.logout))
	bind("GET /api/v1/auth/preferences", h.protected(false, h.preferences))
	bind("PUT /api/v1/auth/preferences", h.protected(false, h.preferences))
	bind("GET /api/v1/auth/mfa", h.limited(h.mfaStatus))
	bind("POST /api/v1/auth/mfa/enroll", h.limited(h.enrollTOTP))
	bind("POST /api/v1/auth/mfa/confirm", h.limited(h.confirmTOTP))
	bind("POST /api/v1/auth/mfa/verify", h.limited(h.verifyTOTP))
	bind("POST /api/v1/auth/mfa/disable", h.protected(false, h.disableTOTP))
	bind("POST /api/v1/auth/mfa/recovery-codes", h.protected(false, h.regenerateRecovery))
	bind("PUT /api/v1/admin/auth-policy", h.protected(true, h.updateMFAPolicy))
	bind("POST /api/v1/auth/change-password", h.protected(false, h.changePassword))
	bind("POST /api/v1/auth/invitation", h.inspectInvitation)
	bind("POST /api/v1/auth/accept-invitation", h.acceptInvitation)
	bind("POST /api/v1/auth/reset-password", h.resetPassword)
	bind("GET /api/v1/admin/users", h.protected(true, h.listUsers))
	bind("PATCH /api/v1/admin/users/{id}", h.protected(true, h.setActive))
	bind("GET /api/v1/admin/invitations", h.protected(true, h.listInvitations))
	bind("POST /api/v1/admin/invitations", h.protected(true, h.createInvitation))
	bind("DELETE /api/v1/admin/invitations/{id}", h.protected(true, h.revokeInvitation))
	bind("GET /api/v1/admin/login-attempts", h.protected(true, h.listAttempts))
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
func writeError(w http.ResponseWriter, status int, code, message string, fields validation.Fields) {
	body := map[string]any{"code": code, "message": message, "fields": fields.Legacy()}
	if len(fields) > 0 {
		body["field_errors"] = fields
	}
	writeJSON(w, status, body)
}
func (h *Handler) failure(w http.ResponseWriter, err error) {
	if errors.Is(err, errMFA) {
		writeError(w, 400, "invalid_mfa", "The code is invalid, expired, or already used. Try a new code.", nil)
		return
	}
	if errors.Is(err, errMFARequired) {
		writeError(w, 403, "mfa_enrollment_required", "Set up an authenticator before enabling this requirement.", nil)
		return
	}
	if errors.Is(err, errMFAPolicy) {
		writeError(w, 409, "mfa_policy_conflict", "This action is not available under the current authenticator settings.", nil)
		return
	}
	// Deliberately omit the underlying database/provider error: it can contain
	// a query parameter or a constraint's rejected secret value.
	if errors.Is(err, errClosed) {
		writeError(w, 409, "setup_completed", "Workspace setup is already complete. Sign in to continue.", nil)
		return
	}
	if errors.Is(err, errToken) {
		writeError(w, 410, "invalid_link", "This link has expired or is no longer available. Request a new link.", nil)
		return
	}
	if errors.Is(err, errCredentials) {
		writeError(w, 401, "invalid_credentials", "Email or password is incorrect.", nil)
		return
	}
	if errors.Is(err, errForbidden) {
		writeError(w, 403, "forbidden", "This action is not available for your account.", nil)
		return
	}
	var dbErr *pgconn.PgError
	if errors.Is(err, errConflict) || errors.As(err, &dbErr) && dbErr.Code == "23505" {
		writeError(w, 409, "account_exists", "An account already uses this email address.", nil)
		return
	}
	h.logger.Error("Authentication operation unavailable")
	writeError(w, 503, "service_unavailable", "The request could not be completed. Please try again.", nil)
}

func decode(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 16384)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		return errors.New("expected a single JSON object")
	}
	return nil
}
func invalidBody(w http.ResponseWriter) {
	writeError(w, 400, "invalid_request", "Check the form and try again.", nil)
}
func (h *Handler) validMutation(w http.ResponseWriter, r *http.Request) bool {
	if err := h.mutation(r); err != nil {
		h.failure(w, err)
		return false
	}
	return true
}

func (h *Handler) current(r *http.Request) (User, error) {
	token := cookieValue(r, h.sessionCookie())
	if !validToken(token) {
		return User{}, pgx.ErrNoRows
	}
	return h.store.session(r.Context(), token)
}

func (h *Handler) protected(admin bool, handler func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return h.scoped(admin, false, handler)
}
func (h *Handler) limited(handler func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return h.scoped(false, true, handler)
}
func (h *Handler) scoped(admin, limited bool, handler func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return h.scopedMedia(admin, limited, "application/json", handler)
}
func (h *Handler) scopedMedia(admin, limited bool, media string, handler func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		user, err := h.current(r)
		var state MFAState
		if err == nil {
			state, err = h.store.mfaState(r.Context(), user, cookieValue(r, h.sessionCookie()))
		}
		if errors.Is(err, pgx.ErrNoRows) {
			h.clearSession(w)
			writeError(w, 401, "unauthenticated", "Sign in to continue.", nil)
			return
		}
		if err != nil {
			h.failure(w, err)
			return
		}
		if admin && user.Role != "admin" {
			h.failure(w, errForbidden)
			return
		}
		if !limited && state.State != "ready" {
			writeError(w, 403, "mfa_required", "Complete authenticator verification or enrollment to continue.", nil)
			return
		}
		if r.Method != "GET" {
			if err := h.mutationMedia(r, media); err != nil {
				if strings.HasPrefix(r.URL.Path, "/api/v1/auth/mfa/") || r.URL.Path == "/api/v1/admin/auth-policy" {
					h.mfaFailure(w, r, user, err)
				} else {
					h.failure(w, err)
				}
				return
			}
		}
		handler(w, r, user)
	}
}

func (h *Handler) authContext(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" && origin != h.options.Origin {
		h.failure(w, errForbidden)
		return
	}
	initialized, err := h.store.initialized(r.Context())
	if err != nil {
		h.failure(w, err)
		return
	}
	user, err := h.current(r)
	var current *User
	var mfa *MFAState
	session := ""
	if err == nil {
		var state MFAState
		state, err = h.store.mfaState(r.Context(), user, cookieValue(r, h.sessionCookie()))
		if err == nil {
			mfa = &state
		}
	}
	if err == nil {
		current = &user
		session = cookieValue(r, h.sessionCookie())
	} else if errors.Is(err, pgx.ErrNoRows) {
		if cookieValue(r, h.sessionCookie()) != "" {
			h.clearSession(w)
		}
	} else {
		h.failure(w, err)
		return
	}
	csrf, err := h.csrf(r.Context(), w, r, session)
	if err != nil {
		h.failure(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"initialized": initialized, "user": current, "csrf_token": csrf, "mfa": mfa})
}

type accountInput struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func accountFields(name, email, password string) validation.Fields {
	fields := validation.Fields{}
	if !validName(name) {
		fields["name"] = validation.Field{Code: "invalid_length", Message: "Enter a name between 1 and 100 characters.", Params: map[string]int{"min": 1, "max": 100}}
	}
	if _, valid := normalizeEmail(email); !valid {
		fields["email"] = validation.Field{Code: "email", Message: "Enter a valid email address."}
	}
	if !validPassword(password) {
		fields["password"] = validation.Field{Code: "password_policy", Message: "Use 15–128 characters and avoid common or repeated passwords.", Params: map[string]int{"min": 15, "max": 128}}
	}
	return fields
}

func (h *Handler) rate(w http.ResponseWriter, r *http.Request, action, email string) bool {
	allowed, err := h.allowed(r, action, email)
	if err != nil {
		h.failure(w, err)
		return false
	}
	if !allowed {
		w.Header().Set("Retry-After", "900")
		writeError(w, 429, "throttled", "Too many attempts. Try again in 15 minutes.", nil)
		return false
	}
	return true
}

func (h *Handler) setup(w http.ResponseWriter, r *http.Request) {
	if !h.validMutation(w, r) {
		return
	}
	var in accountInput
	if decode(w, r, &in) != nil {
		invalidBody(w)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	in.Email, _ = normalizeEmail(in.Email)
	if fields := accountFields(in.Name, in.Email, in.Password); len(fields) > 0 {
		writeError(w, 400, "validation_failed", "Check the highlighted fields.", fields)
		return
	}
	if !h.rate(w, r, "setup", in.Email) {
		return
	}
	initialized, err := h.store.initialized(r.Context())
	if err != nil {
		h.failure(w, err)
		return
	}
	if initialized {
		h.failure(w, errClosed)
		return
	}
	hash, err := h.passwords.hash(r.Context(), in.Password)
	if err != nil {
		h.failure(w, err)
		return
	}
	token := newToken()
	user, err := h.store.setup(r.Context(), in.Name, in.Email, hash, token, h.attempt(r))
	if err != nil {
		h.failure(w, err)
		return
	}
	h.setSession(w, token)
	writeJSON(w, 201, map[string]any{"user": user})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	a := h.attempt(r)
	if err := h.mutation(r); err != nil {
		a.Reason = "request_rejected"
		status := 403
		if !errors.Is(err, errForbidden) {
			status = 503
			a.Outcome = "error"
		}
		h.auditFailure(w, r, a, status, "request_rejected", "The sign-in request could not be accepted. Reload and try again.")
		return
	}
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if decode(w, r, &in) != nil {
		a.Reason = "invalid_request"
		h.auditFailure(w, r, a, 400, "invalid_request", "Check the form and try again.")
		return
	}
	email, valid := normalizeEmail(in.Email)
	if valid {
		a.Email = &email
	}
	allowed, err := h.allowed(r, "login", clean(email, 254))
	if err != nil {
		a.Reason = "limiter_unavailable"
		a.Outcome = "error"
		h.auditFailure(w, r, a, 503, "service_unavailable", "Sign-in is temporarily unavailable. Try again.")
		return
	}
	if !allowed {
		a.Outcome = "throttled"
		a.Reason = "attempt_limit"
		h.auditFailure(w, r, a, 429, "throttled", "Too many attempts. Try again in 15 minutes.")
		return
	}
	if !valid || len(in.Password) > 1024 || len(in.Password) == 0 {
		a.Reason = "invalid_credentials"
		h.auditFailure(w, r, a, 401, "invalid_credentials", "Email or password is incorrect.")
		return
	}
	user, hash, err := h.store.account(r.Context(), email)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		a.Outcome = "error"
		a.Reason = "account_unavailable"
		h.auditFailure(w, r, a, 503, "service_unavailable", "Sign-in is temporarily unavailable. Try again.")
		return
	}
	found := err == nil
	if !found {
		hash = h.dummyHash
	} else {
		a.UserID = &user.ID
	}
	verified := h.passwords.verify(r.Context(), in.Password, hash)
	if r.Context().Err() != nil {
		a.Outcome = "error"
		a.Reason = "verification_unavailable"
		h.auditFailure(w, r, a, 503, "service_unavailable", "Sign-in is temporarily unavailable. Try again.")
		return
	}
	if !found || !verified || !user.Active {
		a.Reason = "invalid_credentials"
		if found && !user.Active {
			a.Reason = "inactive_account"
		}
		h.auditFailure(w, r, a, 401, "invalid_credentials", "Email or password is incorrect.")
		return
	}
	token := newToken()
	if err = h.store.login(r.Context(), user, hash, token, a); err != nil {
		a.Outcome = "error"
		a.Reason = "session_unavailable"
		status := 503
		code := "service_unavailable"
		message := "Sign-in is temporarily unavailable. Try again."
		if errors.Is(err, errCredentials) {
			a.Outcome = "failure"
			a.Reason = "invalid_credentials"
			status = 401
			code = "invalid_credentials"
			message = "Email or password is incorrect."
		}
		h.auditFailure(w, r, a, status, code, message)
		return
	}
	h.setSession(w, token)
	writeJSON(w, 200, map[string]any{"user": user})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request, user User) {
	_, err := h.store.db.Exec(r.Context(), `UPDATE sessions SET revoked_at=CURRENT_TIMESTAMP WHERE token_hash=$1 AND user_id=$2::uuid`, tokenHash(cookieValue(r, h.sessionCookie())), user.ID)
	if err != nil {
		h.failure(w, err)
		return
	}
	h.clearSession(w)
	w.WriteHeader(204)
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request, user User) {
	var in struct {
		Current  string `json:"current_password"`
		Password string `json:"password"`
	}
	if decode(w, r, &in) != nil {
		invalidBody(w)
		return
	}
	if !validPassword(in.Password) {
		writeError(w, 400, "validation_failed", "Use 15–128 characters and avoid common or repeated passwords.", validation.Fields{"password": {Code: "password_policy", Message: "Choose a stronger password.", Params: map[string]int{"min": 15, "max": 128}}})
		return
	}
	if len(in.Current) > 1024 || !h.rate(w, r, "change-password", user.ID) {
		if len(in.Current) > 1024 {
			invalidBody(w)
		}
		return
	}
	_, hash, err := h.store.account(r.Context(), user.Email)
	if err != nil {
		h.failure(w, err)
		return
	}
	if !h.passwords.verify(r.Context(), in.Current, hash) {
		writeError(w, 400, "invalid_password", "The current password is incorrect.", validation.Fields{"current_password": {Code: "current_password", Message: "Check your current password."}})
		return
	}
	updated, err := h.passwords.hash(r.Context(), in.Password)
	if err != nil {
		h.failure(w, err)
		return
	}
	token := newToken()
	if err = h.store.changePassword(r.Context(), user, hash, updated, token, h.attempt(r)); err != nil {
		h.failure(w, err)
		return
	}
	h.setSession(w, token)
	writeJSON(w, 200, map[string]any{"user": user})
}

func (h *Handler) inspectInvitation(w http.ResponseWriter, r *http.Request) {
	if !h.validMutation(w, r) {
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if decode(w, r, &in) != nil {
		invalidBody(w)
		return
	}
	if !h.rate(w, r, "inspect-invitation", "") {
		return
	}
	if !validToken(in.Token) {
		h.failure(w, errToken)
		return
	}
	invite, err := h.store.invitation(r.Context(), in.Token)
	if err != nil {
		h.failure(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"email": invite.Email, "expires_at": invite.ExpiresAt})
}

func (h *Handler) acceptInvitation(w http.ResponseWriter, r *http.Request) {
	if !h.validMutation(w, r) {
		return
	}
	var in struct {
		Name     string `json:"name"`
		Password string `json:"password"`
		Token    string `json:"token"`
	}
	if decode(w, r, &in) != nil {
		invalidBody(w)
		return
	}
	if !h.rate(w, r, "accept-invitation", "") {
		return
	}
	if !validToken(in.Token) {
		h.failure(w, errToken)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	fields := accountFields(in.Name, "placeholder@example.test", in.Password)
	if len(fields) > 0 {
		writeError(w, 400, "validation_failed", "Check the highlighted fields.", fields)
		return
	}
	// Validate the link before performing expensive password hashing.
	if _, err := h.store.invitation(r.Context(), in.Token); err != nil {
		h.failure(w, err)
		return
	}
	hash, err := h.passwords.hash(r.Context(), in.Password)
	if err != nil {
		h.failure(w, err)
		return
	}
	token := newToken()
	user, err := h.store.accept(r.Context(), in.Name, hash, in.Token, token, h.attempt(r))
	if err != nil {
		h.failure(w, err)
		return
	}
	h.setSession(w, token)
	writeJSON(w, 201, map[string]any{"user": user})
}

func (h *Handler) resetPassword(w http.ResponseWriter, r *http.Request) {
	if !h.validMutation(w, r) {
		return
	}
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if decode(w, r, &in) != nil {
		invalidBody(w)
		return
	}
	if !h.rate(w, r, "reset-password", "") {
		return
	}
	if !validToken(in.Token) {
		h.failure(w, errToken)
		return
	}
	if !validPassword(in.Password) {
		writeError(w, 400, "validation_failed", "Use 15–128 characters and avoid common or repeated passwords.", validation.Fields{"password": {Code: "password_policy", Message: "Choose a stronger password.", Params: map[string]int{"min": 15, "max": 128}}})
		return
	}
	hash, err := h.passwords.hash(r.Context(), in.Password)
	if err != nil {
		h.failure(w, err)
		return
	}
	token := newToken()
	user, err := h.store.reset(r.Context(), in.Token, hash, token, h.attempt(r))
	if err != nil {
		h.failure(w, err)
		return
	}
	h.setSession(w, token)
	writeJSON(w, 200, map[string]any{"user": user})
}

func (h *Handler) listUsers(w http.ResponseWriter, r *http.Request, _ User) {
	users, err := h.store.users(r.Context())
	if err != nil {
		h.failure(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"users": users})
}
func (h *Handler) listInvitations(w http.ResponseWriter, r *http.Request, _ User) {
	list, err := h.store.invitations(r.Context())
	if err != nil {
		h.failure(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"invitations": list})
}
func (h *Handler) createInvitation(w http.ResponseWriter, r *http.Request, user User) {
	var in struct {
		Email string `json:"email"`
	}
	if decode(w, r, &in) != nil {
		invalidBody(w)
		return
	}
	email, valid := normalizeEmail(in.Email)
	if !valid {
		writeError(w, 400, "validation_failed", "Enter a valid email address.", validation.Fields{"email": {Code: "email", Message: "Enter a valid email address."}})
		return
	}
	if !h.rate(w, r, "create-invitation", user.ID) {
		return
	}
	token := newToken()
	invite, err := h.store.invite(r.Context(), user, email, token)
	if err != nil {
		h.failure(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"invitation": invite, "token": token})
}
func (h *Handler) revokeInvitation(w http.ResponseWriter, r *http.Request, user User) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		invalidBody(w)
		return
	}
	if err = h.store.revokeInvite(r.Context(), user, id); err != nil {
		h.failure(w, err)
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) setActive(w http.ResponseWriter, r *http.Request, user User) {
	var in struct {
		Active *bool `json:"active"`
	}
	if decode(w, r, &in) != nil || in.Active == nil {
		invalidBody(w)
		return
	}
	id := r.PathValue("id")
	raw, err := hex.DecodeString(strings.ReplaceAll(id, "-", ""))
	if err != nil || len(raw) != 16 || len(id) != 36 {
		invalidBody(w)
		return
	}
	if err = h.store.setActive(r.Context(), user, id, *in.Active); err != nil {
		h.failure(w, err)
		return
	}
	w.WriteHeader(204)
}
func (h *Handler) listAttempts(w http.ResponseWriter, r *http.Request, _ User) {
	var before int64
	if value := r.URL.Query().Get("before"); value != "" {
		var err error
		before, err = strconv.ParseInt(value, 10, 64)
		if err != nil || before < 1 {
			invalidBody(w)
			return
		}
	}
	list, err := h.store.attempts(r.Context(), before)
	if err != nil {
		h.failure(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"attempts": list})
}
