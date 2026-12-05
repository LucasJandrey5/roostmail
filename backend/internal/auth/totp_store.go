package auth

import (
	"context"
	"encoding/hex"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func (s store) mfaState(ctx context.Context, user User, token string) (MFAState, error) {
	var state MFAState
	var verified bool
	var deadline time.Time
	err := s.db.QueryRow(ctx, `SELECT i.totp_required, EXISTS(SELECT 1 FROM user_totp WHERE user_id=u.id),
      s.mfa_verified_at IS NOT NULL,s.mfa_pending_until,(SELECT count(*) FROM totp_recovery_codes WHERE user_id=u.id)
      FROM sessions s JOIN users u ON u.id=s.user_id CROSS JOIN installation_state i
      WHERE s.token_hash=$1 AND u.id=$2::uuid AND u.active AND s.revoked_at IS NULL AND s.expires_at>CURRENT_TIMESTAMP
      AND s.last_seen_at>CURRENT_TIMESTAMP-INTERVAL '24 hours'`, tokenHash(token), user.ID).Scan(&state.Required, &state.Enrolled, &verified, &deadline, &state.RecoveryCodesRemaining)
	if err != nil {
		return state, err
	}
	state.State = "ready"
	if state.Enrolled && !verified {
		state.State = "verify"
	} else if state.Required && !state.Enrolled {
		state.State = "enroll"
	}
	if state.State != "ready" && !deadline.After(time.Now()) {
		return state, pgx.ErrNoRows
	}
	return state, nil
}

// All factor mutations lock the account and initiating session, then recheck
// the password snapshot, active state, and session after expensive verification.
func (h *Handler) factorTx(ctx context.Context, user User, session, expectedHash string) (pgx.Tx, error) {
	tx, err := h.store.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	var hash string
	err = tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1::uuid AND active FOR UPDATE`, user.ID).Scan(&hash)
	if err == nil && expectedHash != "" && hash != expectedHash {
		err = errCredentials
	}
	if err == nil {
		var ok bool
		err = tx.QueryRow(ctx, `SELECT true FROM sessions WHERE token_hash=$1 AND user_id=$2::uuid AND revoked_at IS NULL
          AND expires_at>CURRENT_TIMESTAMP AND last_seen_at>CURRENT_TIMESTAMP-INTERVAL '24 hours'
          AND (mfa_pending_until>CURRENT_TIMESTAMP OR mfa_verified_at IS NOT NULL OR
            (NOT EXISTS(SELECT 1 FROM user_totp WHERE user_id=$2::uuid) AND NOT (SELECT totp_required FROM installation_state WHERE singleton)))
          FOR UPDATE`, tokenHash(session), user.ID).Scan(&ok)
	}
	if err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}

func (h *Handler) beginEnrollment(ctx context.Context, user User, session, hash string, a Attempt) (string, string, error) {
	tx, err := h.factorTx(ctx, user, session, hash)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_totp WHERE user_id=$1::uuid)`, user.ID).Scan(&exists); err != nil {
		return "", "", err
	}
	if exists {
		return "", "", errMFAPolicy
	}
	secret, err := newTOTPSecret()
	if err != nil {
		return "", "", err
	}
	encrypted, err := h.sealSecret(user.ID, secret)
	if err != nil {
		return "", "", err
	}
	_, err = tx.Exec(ctx, `INSERT INTO totp_enrollments(user_id,session_hash,secret_encrypted) VALUES($1::uuid,$2,$3)
      ON CONFLICT(user_id) DO UPDATE SET session_hash=EXCLUDED.session_hash,secret_encrypted=EXCLUDED.secret_encrypted,expires_at=CURRENT_TIMESTAMP+INTERVAL '10 minutes'`, user.ID, tokenHash(session), encrypted)
	if err != nil {
		return "", "", err
	}
	a.UserID = &user.ID
	a.Email = &user.Email
	a.Outcome = "pending"
	a.Reason = "mfa_enrollment_started"
	if err = recordAttempt(ctx, tx, a); err != nil {
		return "", "", err
	}
	key, uri := enrollmentURI(user.Email, secret)
	return key, uri, tx.Commit(ctx)
}

func writeRecoveryCodes(ctx context.Context, tx pgx.Tx, user string, codes []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM totp_recovery_codes WHERE user_id=$1::uuid`, user); err != nil {
		return err
	}
	for _, code := range codes {
		if _, err := tx.Exec(ctx, `INSERT INTO totp_recovery_codes(user_id,code_hash) VALUES($1::uuid,$2)`, user, tokenHash(recoveryValue(code))); err != nil {
			return err
		}
	}
	return nil
}
func factorSession(ctx context.Context, tx pgx.Tx, user User, token string, a Attempt) error {
	if _, err := tx.Exec(ctx, `UPDATE sessions SET revoked_at=CURRENT_TIMESTAMP WHERE user_id=$1::uuid AND revoked_at IS NULL`, user.ID); err != nil {
		return err
	}
	return persistSession(ctx, tx, user, token, a)
}

func (h *Handler) confirmEnrollment(ctx context.Context, user User, session, code, token string, a Attempt) ([]string, error) {
	tx, err := h.factorTx(ctx, user, session, "")
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	var encrypted []byte
	if err = tx.QueryRow(ctx, `SELECT login_alert_pending,login_locale FROM sessions WHERE token_hash=$1`, tokenHash(session)).Scan(&a.loginAlert, &a.locale); err != nil {
		return nil, err
	}
	err = tx.QueryRow(ctx, `SELECT secret_encrypted FROM totp_enrollments WHERE user_id=$1::uuid AND session_hash=$2 AND expires_at>CURRENT_TIMESTAMP FOR UPDATE`, user.ID, tokenHash(session)).Scan(&encrypted)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, errMFA
	}
	if err != nil {
		return nil, err
	}
	secret, err := h.openSecret(user.ID, encrypted)
	if err != nil {
		return nil, err
	}
	counter, ok := matchTOTP(secret, code, time.Now(), -1)
	if !ok {
		return nil, errMFA
	}
	if _, err = tx.Exec(ctx, `INSERT INTO user_totp(user_id,secret_encrypted,last_counter) VALUES($1::uuid,$2,$3)`, user.ID, encrypted, counter); err != nil {
		return nil, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM totp_enrollments WHERE user_id=$1::uuid`, user.ID); err != nil {
		return nil, err
	}
	codes, err := newRecoveryCodes()
	if err != nil {
		return nil, err
	}
	if err = writeRecoveryCodes(ctx, tx, user.ID, codes); err != nil {
		return nil, err
	}
	a.Reason = "mfa_enrolled"
	if err = factorSession(ctx, tx, user, token, a); err != nil {
		return nil, err
	}
	return codes, tx.Commit(ctx)
}

func (h *Handler) consumeFactor(ctx context.Context, tx pgx.Tx, user User, code string) (bool, error) {
	var encrypted []byte
	var previous int64
	err := tx.QueryRow(ctx, `SELECT secret_encrypted,last_counter FROM user_totp WHERE user_id=$1::uuid FOR UPDATE`, user.ID).Scan(&encrypted, &previous)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, errMFA
	}
	if err != nil {
		return false, err
	}
	raw := recoveryValue(code)
	if len(raw) == 32 {
		if _, err = hex.DecodeString(raw); err != nil {
			return false, errMFA
		}
		result, err := tx.Exec(ctx, `DELETE FROM totp_recovery_codes WHERE user_id=$1::uuid AND code_hash=$2`, user.ID, tokenHash(raw))
		if err != nil {
			return false, err
		}
		if result.RowsAffected() != 1 {
			return false, errMFA
		}
		return true, nil
	}
	secret, err := h.openSecret(user.ID, encrypted)
	if err != nil {
		return false, err
	}
	counter, ok := matchTOTP(secret, code, time.Now(), previous)
	if !ok {
		return false, errMFA
	}
	_, err = tx.Exec(ctx, `UPDATE user_totp SET last_counter=$2 WHERE user_id=$1::uuid`, user.ID, counter)
	return false, err
}

func (h *Handler) verifyFactor(ctx context.Context, user User, session, code, token string, a Attempt) error {
	tx, err := h.factorTx(ctx, user, session, "")
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// A challenge cannot outlive the password verification window, including
	// when the request raced the initial middleware check.
	var fresh bool
	if err = tx.QueryRow(ctx, `SELECT mfa_pending_until>CURRENT_TIMESTAMP,login_alert_pending,login_locale FROM sessions WHERE token_hash=$1`, tokenHash(session)).Scan(&fresh, &a.loginAlert, &a.locale); err != nil {
		return err
	}
	if !fresh {
		return errMFA
	}
	recovered, err := h.consumeFactor(ctx, tx, user, code)
	if err != nil {
		return err
	}
	a.Reason = "mfa_verified"
	if recovered {
		a.Reason = "mfa_recovery_used"
	}
	// Revoke only the limited challenge. Other independently verified devices
	// remain signed in; enrollment/replacement revokes every prior session.
	if _, err = tx.Exec(ctx, `UPDATE sessions SET revoked_at=CURRENT_TIMESTAMP WHERE token_hash=$1`, tokenHash(session)); err != nil {
		return err
	}
	if err = persistSession(ctx, tx, user, token, a); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (h *Handler) changeFactor(ctx context.Context, user User, session, hash, code, action, token string, a Attempt) ([]string, error) {
	tx, err := h.factorTx(ctx, user, session, hash)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	if action == "disable" {
		var required bool
		if err = tx.QueryRow(ctx, `SELECT totp_required FROM installation_state WHERE singleton FOR SHARE`).Scan(&required); err != nil {
			return nil, err
		}
		if required {
			return nil, errMFAPolicy
		}
	}
	if _, err = h.consumeFactor(ctx, tx, user, code); err != nil {
		return nil, err
	}
	var codes []string
	if action == "disable" {
		_, err = tx.Exec(ctx, `DELETE FROM user_totp WHERE user_id=$1::uuid`, user.ID)
		a.Reason = "mfa_disabled"
	} else {
		codes, err = newRecoveryCodes()
		if err == nil {
			err = writeRecoveryCodes(ctx, tx, user.ID, codes)
		}
		a.Reason = "mfa_codes_regenerated"
	}
	if err != nil {
		return nil, err
	}
	if err = factorSession(ctx, tx, user, token, a); err != nil {
		return nil, err
	}
	return codes, tx.Commit(ctx)
}

func (h *Handler) setMFAPolicy(ctx context.Context, user User, session, hash, code string, required bool, a Attempt) error {
	tx, err := h.factorTx(ctx, user, session, hash)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = requireAdmin(ctx, tx, user.ID); err != nil {
		return err
	}
	var enrolled bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM user_totp WHERE user_id=$1::uuid)`, user.ID).Scan(&enrolled); err != nil {
		return err
	}
	if required && !enrolled {
		return errMFARequired
	}
	if enrolled {
		if _, err = h.consumeFactor(ctx, tx, user, code); err != nil {
			return err
		}
	}
	if _, err = tx.Exec(ctx, `UPDATE installation_state SET totp_required=$1 WHERE singleton`, required); err != nil {
		return err
	}
	if required {
		if _, err = tx.Exec(ctx, `UPDATE sessions s SET mfa_pending_until=CURRENT_TIMESTAMP+INTERVAL '10 minutes'
          WHERE s.revoked_at IS NULL AND NOT EXISTS(SELECT 1 FROM user_totp t WHERE t.user_id=s.user_id)`); err != nil {
			return err
		}
	}
	a.UserID = &user.ID
	a.Email = &user.Email
	a.Outcome = "success"
	a.Reason = "mfa_policy_optional"
	if required {
		a.Reason = "mfa_policy_required"
	}
	if err = recordAttempt(ctx, tx, a); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// ResetTOTP is an installation-operator recovery action, never an HTTP route.
// Required policy remains in force: the next login must enroll a new factor.
func ResetTOTP(ctx context.Context, db *pgxpool.Pool, email string) error {
	tx, err := db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	user, err := scanUser(tx.QueryRow(ctx, `SELECT id::text,name,email,role,active,created_at FROM users WHERE email=$1 AND active FOR UPDATE`, email))
	if err != nil {
		return err
	}
	for _, query := range []string{`DELETE FROM user_totp WHERE user_id=$1::uuid`, `DELETE FROM totp_enrollments WHERE user_id=$1::uuid`, `UPDATE sessions SET revoked_at=CURRENT_TIMESTAMP WHERE user_id=$1::uuid AND revoked_at IS NULL`} {
		if _, err = tx.Exec(ctx, query, user.ID); err != nil {
			return err
		}
	}
	a := Attempt{UserID: &user.ID, Email: &user.Email, UserAgent: "installation-operator", Outcome: "success", Reason: "mfa_operator_reset", RequestID: newID()}
	if err = recordAttempt(ctx, tx, a); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
