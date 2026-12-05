package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	errClosed      = errors.New("setup completed")
	errCredentials = errors.New("invalid credentials")
	errToken       = errors.New("invalid or expired link")
	errConflict    = errors.New("account conflict")
	errForbidden   = errors.New("not allowed")
)

type store struct{ db *pgxpool.Pool }
type executor interface {
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

func (s store) initialized(ctx context.Context) (bool, error) {
	var initialized bool
	err := s.db.QueryRow(ctx, "SELECT initialized_at IS NOT NULL FROM installation_state WHERE singleton").Scan(&initialized)
	return initialized, err
}

func scanUser(row pgx.Row) (User, error) {
	var user User
	err := row.Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.Active, &user.CreatedAt)
	return user, err
}

func (s store) account(ctx context.Context, email string) (User, string, error) {
	var user User
	var hash string
	err := s.db.QueryRow(ctx, `SELECT id::text,name,email,role,active,created_at,password_hash FROM users WHERE email=$1`, email).Scan(&user.ID, &user.Name, &user.Email, &user.Role, &user.Active, &user.CreatedAt, &hash)
	return user, hash, err
}

func (s store) session(ctx context.Context, token string) (User, error) {
	return scanUser(s.db.QueryRow(ctx, `UPDATE sessions s SET last_seen_at=CURRENT_TIMESTAMP FROM users u
		WHERE s.token_hash=$1 AND s.user_id=u.id AND u.active AND s.revoked_at IS NULL
		AND s.expires_at>CURRENT_TIMESTAMP AND s.last_seen_at>CURRENT_TIMESTAMP-INTERVAL '24 hours'
		RETURNING u.id::text,u.name,u.email,u.role,u.active,u.created_at`, tokenHash(token)))
}

func recordAttempt(ctx context.Context, db executor, a Attempt) error {
	_, err := db.Exec(ctx, `INSERT INTO login_attempts(attempted_email,user_id,ip_address,user_agent,outcome,reason_code,request_id)
		VALUES($1,$2::uuid,$3::inet,$4,$5,$6,$7::uuid)`, a.Email, a.UserID, a.IP, a.UserAgent, a.Outcome, a.Reason, a.RequestID)
	return err
}

func persistSession(ctx context.Context, tx pgx.Tx, user User, token string, a Attempt) error {
	var enrolled, required bool
	if err := tx.QueryRow(ctx, `SELECT totp_required,EXISTS(SELECT 1 FROM user_totp WHERE user_id=$1::uuid) FROM installation_state WHERE singleton`, user.ID).Scan(&required, &enrolled); err != nil {
		return err
	}
	verified := false
	switch a.Reason {
	case "mfa_enrolled", "mfa_verified", "mfa_recovery_used", "mfa_codes_regenerated", "password_changed":
		verified = enrolled
	}
	pending := enrolled && !verified || required && !enrolled
	a.loginAlert = a.loginAlert || a.Reason == "password_verified"
	if a.locale != "pt-BR" {
		a.locale = "en"
	}
	_, err := tx.Exec(ctx, `INSERT INTO sessions(token_hash,user_id,expires_at,mfa_verified_at,login_alert_pending,login_locale)
      VALUES($1,$2::uuid,CURRENT_TIMESTAMP+INTERVAL '7 days',CASE WHEN $3 THEN CURRENT_TIMESTAMP END,$4,$5)`, tokenHash(token), user.ID, verified, pending && a.loginAlert, a.locale)
	if err != nil {
		return err
	}
	a.UserID = &user.ID
	a.Email = &user.Email
	a.Outcome = "success"
	if pending {
		a.Outcome = "pending"
	}
	var auditID int64
	err = tx.QueryRow(ctx, `INSERT INTO login_attempts(attempted_email,user_id,ip_address,user_agent,outcome,reason_code,request_id)
      VALUES($1,$2::uuid,$3::inet,$4,$5,$6,$7::uuid) RETURNING id`, a.Email, a.UserID, a.IP, a.UserAgent, a.Outcome, a.Reason, a.RequestID).Scan(&auditID)
	if err == nil && a.loginAlert && !pending {
		_, err = tx.Exec(ctx, `INSERT INTO login_notifications(id,user_id,audit_id,recipient,locale,sender_version,state,error_code)
          SELECT $1::uuid,$2::uuid,$3,$4,$5,version,CASE WHEN enabled THEN 'queued' ELSE 'cancelled' END,
          CASE WHEN enabled THEN NULL ELSE 'notification_disabled' END FROM notification_sender_settings WHERE singleton`, newID(), user.ID, auditID, user.Email, a.locale)
	}
	return err
}

func (s store) setup(ctx context.Context, name, email, hash, token string, a Attempt) (User, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)
	var initialized bool
	if err = tx.QueryRow(ctx, `SELECT initialized_at IS NOT NULL FROM installation_state WHERE singleton FOR UPDATE`).Scan(&initialized); err != nil {
		return User{}, err
	}
	if initialized {
		return User{}, errClosed
	}
	user, err := scanUser(tx.QueryRow(ctx, `INSERT INTO users(id,name,email,password_hash,role) VALUES($1::uuid,$2,$3,$4,'admin') RETURNING id::text,name,email,role,active,created_at`, newID(), name, email, hash))
	if err != nil {
		return User{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE installation_state SET initialized_at=CURRENT_TIMESTAMP WHERE singleton`); err != nil {
		return User{}, err
	}
	a.Reason = "setup_completed"
	if err = persistSession(ctx, tx, user, token, a); err != nil {
		return User{}, err
	}
	return user, tx.Commit(ctx)
}

func (s store) login(ctx context.Context, user User, expectedHash, token string, a Attempt) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var currentHash string
	err = tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1::uuid AND active FOR UPDATE`, user.ID).Scan(&currentHash)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && currentHash != expectedHash {
		return errCredentials
	}
	if err != nil {
		return err
	}
	a.Reason = "password_verified"
	if err = persistSession(ctx, tx, user, token, a); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func requireAdmin(ctx context.Context, tx pgx.Tx, id string) error {
	var role string
	err := tx.QueryRow(ctx, `SELECT role FROM users WHERE id=$1::uuid AND active FOR UPDATE`, id).Scan(&role)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && role != "admin" {
		return errForbidden
	}
	return err
}

func (s store) invite(ctx context.Context, actor User, email, token string) (Invitation, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Invitation{}, err
	}
	defer tx.Rollback(ctx)
	if err = requireAdmin(ctx, tx, actor.ID); err != nil {
		return Invitation{}, err
	}
	var exists bool
	if err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE email=$1)`, email).Scan(&exists); err != nil {
		return Invitation{}, err
	}
	if exists {
		return Invitation{}, errConflict
	}
	if _, err = tx.Exec(ctx, `UPDATE user_invitations SET revoked_at=CURRENT_TIMESTAMP WHERE email=$1 AND accepted_at IS NULL AND revoked_at IS NULL`, email); err != nil {
		return Invitation{}, err
	}
	var invite Invitation
	err = tx.QueryRow(ctx, `INSERT INTO user_invitations(email,token_hash,created_by,expires_at) VALUES($1,$2,$3::uuid,CURRENT_TIMESTAMP+INTERVAL '72 hours') RETURNING id,email,created_at,expires_at,accepted_at,revoked_at`, email, tokenHash(token), actor.ID).Scan(&invite.ID, &invite.Email, &invite.CreatedAt, &invite.ExpiresAt, &invite.AcceptedAt, &invite.RevokedAt)
	if err != nil {
		return Invitation{}, err
	}
	return invite, tx.Commit(ctx)
}

func (s store) invitation(ctx context.Context, token string) (Invitation, error) {
	var invite Invitation
	err := s.db.QueryRow(ctx, `SELECT id,email,created_at,expires_at,accepted_at,revoked_at FROM user_invitations WHERE token_hash=$1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP`, tokenHash(token)).Scan(&invite.ID, &invite.Email, &invite.CreatedAt, &invite.ExpiresAt, &invite.AcceptedAt, &invite.RevokedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return invite, errToken
	}
	return invite, err
}

func (s store) accept(ctx context.Context, name, hash, link, token string, a Attempt) (User, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)
	var email string
	var id int64
	err = tx.QueryRow(ctx, `SELECT id,email FROM user_invitations WHERE token_hash=$1 AND accepted_at IS NULL AND revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP FOR UPDATE`, tokenHash(link)).Scan(&id, &email)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errToken
	}
	if err != nil {
		return User{}, err
	}
	user, err := scanUser(tx.QueryRow(ctx, `INSERT INTO users(id,name,email,password_hash,role) VALUES($1::uuid,$2,$3,$4,'member') RETURNING id::text,name,email,role,active,created_at`, newID(), name, email, hash))
	if err != nil {
		return User{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE user_invitations SET accepted_at=CURRENT_TIMESTAMP WHERE id=$1`, id); err != nil {
		return User{}, err
	}
	a.Reason = "invitation_accepted"
	if err = persistSession(ctx, tx, user, token, a); err != nil {
		return User{}, err
	}
	return user, tx.Commit(ctx)
}

func (s store) users(ctx context.Context) ([]User, error) {
	rows, err := s.db.Query(ctx, `SELECT id::text,name,email,role,active,created_at FROM users ORDER BY created_at,id LIMIT 500`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []User{}
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}

func (s store) invitations(ctx context.Context) ([]Invitation, error) {
	rows, err := s.db.Query(ctx, `SELECT id,email,created_at,expires_at,accepted_at,revoked_at FROM user_invitations ORDER BY id DESC LIMIT 100`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Invitation{}
	for rows.Next() {
		var i Invitation
		if err = rows.Scan(&i.ID, &i.Email, &i.CreatedAt, &i.ExpiresAt, &i.AcceptedAt, &i.RevokedAt); err != nil {
			return nil, err
		}
		list = append(list, i)
	}
	return list, rows.Err()
}

func (s store) revokeInvite(ctx context.Context, actor User, id int64) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = requireAdmin(ctx, tx, actor.ID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE user_invitations SET revoked_at=COALESCE(revoked_at,CURRENT_TIMESTAMP) WHERE id=$1 AND accepted_at IS NULL`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s store) setActive(ctx context.Context, actor User, id string, active bool) error {
	if actor.ID == id {
		return errForbidden
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = requireAdmin(ctx, tx, actor.ID); err != nil {
		return err
	}
	result, err := tx.Exec(ctx, `UPDATE users SET active=$2 WHERE id=$1::uuid AND role='member'`, id, active)
	if err != nil {
		return err
	}
	if result.RowsAffected() != 1 {
		return errForbidden
	}
	if !active {
		if _, err = tx.Exec(ctx, `UPDATE sessions SET revoked_at=CURRENT_TIMESTAMP WHERE user_id=$1::uuid AND revoked_at IS NULL`, id); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s store) attempts(ctx context.Context, before int64) ([]Attempt, error) {
	rows, err := s.db.Query(ctx, `SELECT id,occurred_at,attempted_email,user_id::text,host(ip_address),user_agent,outcome,reason_code,request_id::text FROM login_attempts WHERE ($1::bigint=0 OR id<$1) ORDER BY id DESC LIMIT 50`, before)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []Attempt{}
	for rows.Next() {
		var a Attempt
		if err = rows.Scan(&a.ID, &a.OccurredAt, &a.Email, &a.UserID, &a.IP, &a.UserAgent, &a.Outcome, &a.Reason, &a.RequestID); err != nil {
			return nil, err
		}
		list = append(list, a)
	}
	return list, rows.Err()
}

func (s store) changePassword(ctx context.Context, user User, expectedHash, hash, token string, a Attempt) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var currentHash string
	err = tx.QueryRow(ctx, `SELECT password_hash FROM users WHERE id=$1::uuid AND active FOR UPDATE`, user.ID).Scan(&currentHash)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && currentHash != expectedHash {
		return errCredentials
	}
	if err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE users SET password_hash=$2 WHERE id=$1::uuid`, user.ID, hash); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE sessions SET revoked_at=CURRENT_TIMESTAMP WHERE user_id=$1::uuid AND revoked_at IS NULL`, user.ID); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `UPDATE password_reset_tokens SET revoked_at=CURRENT_TIMESTAMP WHERE user_id=$1::uuid AND used_at IS NULL AND revoked_at IS NULL`, user.ID); err != nil {
		return err
	}
	a.Reason = "password_changed"
	if err = persistSession(ctx, tx, user, token, a); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// CreateRecovery is deliberately a local operator operation, not a public API.
func CreateRecovery(ctx context.Context, db *pgxpool.Pool, email string) (string, time.Time, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return "", time.Time{}, err
	}
	defer tx.Rollback(ctx)
	var id string
	if err = tx.QueryRow(ctx, `SELECT id::text FROM users WHERE email=$1 AND active FOR UPDATE`, email).Scan(&id); err != nil {
		return "", time.Time{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE password_reset_tokens SET revoked_at=CURRENT_TIMESTAMP WHERE user_id=$1::uuid AND used_at IS NULL AND revoked_at IS NULL`, id); err != nil {
		return "", time.Time{}, err
	}
	token := newToken()
	var expires time.Time
	if err = tx.QueryRow(ctx, `INSERT INTO password_reset_tokens(token_hash,user_id,expires_at) VALUES($1,$2::uuid,CURRENT_TIMESTAMP+INTERVAL '30 minutes') RETURNING expires_at`, tokenHash(token), id).Scan(&expires); err != nil {
		return "", time.Time{}, err
	}
	return token, expires, tx.Commit(ctx)
}

func (s store) reset(ctx context.Context, link, hash, token string, a Attempt) (User, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)
	var id string
	err = tx.QueryRow(ctx, `SELECT user_id::text FROM password_reset_tokens WHERE token_hash=$1 AND used_at IS NULL AND revoked_at IS NULL AND expires_at>CURRENT_TIMESTAMP FOR UPDATE`, tokenHash(link)).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errToken
	}
	if err != nil {
		return User{}, err
	}
	user, err := scanUser(tx.QueryRow(ctx, `UPDATE users SET password_hash=$2 WHERE id=$1::uuid AND active RETURNING id::text,name,email,role,active,created_at`, id, hash))
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, errToken
	}
	if err != nil {
		return User{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE sessions SET revoked_at=CURRENT_TIMESTAMP WHERE user_id=$1::uuid AND revoked_at IS NULL`, id); err != nil {
		return User{}, err
	}
	if _, err = tx.Exec(ctx, `UPDATE password_reset_tokens SET used_at=CASE WHEN token_hash=$2 THEN CURRENT_TIMESTAMP ELSE used_at END, revoked_at=CASE WHEN token_hash<>$2 THEN CURRENT_TIMESTAMP ELSE revoked_at END WHERE user_id=$1::uuid AND used_at IS NULL AND revoked_at IS NULL`, id, tokenHash(link)); err != nil {
		return User{}, err
	}
	a.Reason = "password_reset"
	if err = persistSession(ctx, tx, user, token, a); err != nil {
		return User{}, err
	}
	return user, tx.Commit(ctx)
}
