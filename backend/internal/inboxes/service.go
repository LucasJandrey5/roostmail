package inboxes

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Service struct{ db *pgxpool.Pool }

func NewService(db *pgxpool.Pool) *Service { return &Service{db: db} }

const columns = `i.id::text,i.name,a.address,i.active,
 (i.active AND (u.role='admin' OR COALESCE(m.can_send,false))),i.created_at,i.updated_at,COALESCE(i.connection_id::text,'')`
const inboxFrom = ` FROM inboxes i JOIN inbox_addresses a ON a.inbox_id=i.id
 JOIN users u ON u.id=$1::uuid AND u.active
 LEFT JOIN inbox_memberships m ON m.inbox_id=i.id AND m.user_id=u.id`
const inboxWhere = ` WHERE (u.role='admin' OR (i.active AND m.user_id IS NOT NULL))`
const accessible = inboxFrom + inboxWhere

func scanInbox(row pgx.Row) (Inbox, error) {
	var in Inbox
	err := row.Scan(&in.ID, &in.Name, &in.Address, &in.Active, &in.CanSend, &in.CreatedAt, &in.UpdatedAt, &in.ConnectionID)
	return in, err
}

func (s *Service) List(ctx context.Context, actor, cursor string, limit int) (Page[Inbox], error) {
	page := Page[Inbox]{Items: []Inbox{}}
	rows, err := s.db.Query(ctx, `SELECT `+columns+`,COALESCE(p.color,'neutral')`+inboxFrom+`
 LEFT JOIN inbox_navigation_preferences p ON p.user_id=u.id AND p.inbox_id=i.id`+inboxWhere+`
 AND ($2::uuid IS NULL OR (COALESCE(p.position,2147483647),i.id) >
 (COALESCE((SELECT position FROM inbox_navigation_preferences WHERE user_id=$1::uuid AND inbox_id=$2::uuid),2147483647),$2::uuid))
 ORDER BY COALESCE(p.position,2147483647),i.id LIMIT $3`, actor, nullable(cursor), limit+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	for rows.Next() {
		var in Inbox
		err := rows.Scan(&in.ID, &in.Name, &in.Address, &in.Active, &in.CanSend, &in.CreatedAt, &in.UpdatedAt, &in.ConnectionID, &in.Color)
		if err != nil {
			return page, err
		}
		page.Items = append(page.Items, in)
	}
	if err := rows.Err(); err != nil {
		return page, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		page.NextCursor = page.Items[limit-1].ID
	}
	return page, nil
}

// Authorize resolves current user and membership state on every call. Future
// message queries must also constrain the resource to this authorized inbox.
// Queued sends must call this again immediately before provider submission.
func (s *Service) Authorize(ctx context.Context, actor, id string, capability Capability) (Inbox, error) {
	if capability != Read && capability != Send {
		return Inbox{}, ErrForbidden
	}
	if !validID(actor) || !validID(id) {
		return Inbox{}, ErrNotFound
	}
	in, err := scanInbox(s.db.QueryRow(ctx, `SELECT `+columns+accessible+` AND i.id=$2::uuid`, actor, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Inbox{}, ErrNotFound
	}
	if err != nil {
		return Inbox{}, err
	}
	if capability == Send && !in.CanSend {
		return Inbox{}, ErrForbidden
	}
	return in, nil
}

func nullable(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func requireAdmin(ctx context.Context, tx pgx.Tx, actor string) error {
	var ok bool
	err := tx.QueryRow(ctx, `SELECT true FROM users WHERE id=$1::uuid AND active AND role='admin' FOR SHARE`, actor).Scan(&ok)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrForbidden
	}
	return err
}

func (s *Service) adminTx(ctx context.Context, actor string) (pgx.Tx, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	if err = requireAdmin(ctx, tx, actor); err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}

func addressError(err error) error {
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.ConstraintName == "provider_bound_address" {
		return ErrBound
	}
	if errors.As(err, &dbErr) && dbErr.Code == "23505" && dbErr.ConstraintName == "inbox_addresses_address_key" {
		return ErrConflict
	}
	return err
}

func (s *Service) Create(ctx context.Context, actor string, in Input) (Inbox, error) {
	tx, err := s.adminTx(ctx, actor)
	if err != nil {
		return Inbox{}, err
	}
	defer tx.Rollback(ctx)
	if in.ConnectionID == nil || !validID(*in.ConnectionID) {
		return Inbox{}, ErrConnection
	}
	var available bool
	err = tx.QueryRow(ctx, `SELECT true FROM provider_connections WHERE id=$1::uuid
 AND provider IN ('hostinger','resend') AND status='connected' AND credential IS NOT NULL FOR SHARE`, *in.ConnectionID).Scan(&available)
	if errors.Is(err, pgx.ErrNoRows) {
		return Inbox{}, ErrConnection
	}
	if err != nil {
		return Inbox{}, err
	}
	active := true
	if in.Active != nil {
		active = *in.Active
	}
	var result Inbox
	err = tx.QueryRow(ctx, `INSERT INTO inboxes(name,active,connection_id) VALUES($1,$2,$3::uuid) RETURNING id::text,name,active,created_at,updated_at`, *in.Name, active, *in.ConnectionID).Scan(&result.ID, &result.Name, &result.Active, &result.CreatedAt, &result.UpdatedAt)
	if err != nil {
		return Inbox{}, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO inbox_addresses(inbox_id,address) VALUES($1::uuid,$2)`, result.ID, *in.Address)
	if err != nil {
		return Inbox{}, addressError(err)
	}
	result.ConnectionID = *in.ConnectionID
	result.Address = *in.Address
	result.CanSend = active
	return result, tx.Commit(ctx)
}

func (s *Service) Update(ctx context.Context, actor, id string, in Input) (Inbox, error) {
	if in.ConnectionID != nil {
		return Inbox{}, ErrConnection
	}
	tx, err := s.adminTx(ctx, actor)
	if err != nil {
		return Inbox{}, err
	}
	defer tx.Rollback(ctx)
	var result Inbox
	err = tx.QueryRow(ctx, `UPDATE inboxes SET name=COALESCE($2,name),active=COALESCE($3,active),updated_at=CURRENT_TIMESTAMP WHERE id=$1::uuid RETURNING id::text,name,active,created_at,updated_at,COALESCE(connection_id::text,'')`, id, in.Name, in.Active).Scan(&result.ID, &result.Name, &result.Active, &result.CreatedAt, &result.UpdatedAt, &result.ConnectionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Inbox{}, ErrNotFound
	}
	if err != nil {
		return Inbox{}, err
	}
	err = tx.QueryRow(ctx, `UPDATE inbox_addresses SET address=COALESCE($2,address) WHERE inbox_id=$1::uuid RETURNING address`, id, in.Address).Scan(&result.Address)
	if err != nil {
		return Inbox{}, addressError(err)
	}
	result.CanSend = result.Active
	return result, tx.Commit(ctx)
}

func lockInbox(ctx context.Context, tx pgx.Tx, id string) error {
	var exists bool
	err := tx.QueryRow(ctx, `SELECT true FROM inboxes WHERE id=$1::uuid FOR UPDATE`, id).Scan(&exists)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *Service) Members(ctx context.Context, actor, id, cursor string, limit int) (Page[Member], error) {
	page := Page[Member]{Items: []Member{}}
	tx, err := s.adminTx(ctx, actor)
	if err != nil {
		return page, err
	}
	defer tx.Rollback(ctx)
	if err = lockInbox(ctx, tx, id); err != nil {
		return page, err
	}
	rows, err := tx.Query(ctx, `SELECT u.id::text,u.name,u.email,u.active,m.can_send FROM inbox_memberships m JOIN users u ON u.id=m.user_id WHERE m.inbox_id=$1::uuid AND ($2::uuid IS NULL OR u.id>$2::uuid) ORDER BY u.id LIMIT $3`, id, nullable(cursor), limit+1)
	if err != nil {
		return page, err
	}
	for rows.Next() {
		var m Member
		if err = rows.Scan(&m.UserID, &m.Name, &m.Email, &m.Active, &m.CanSend); err != nil {
			rows.Close()
			return page, err
		}
		page.Items = append(page.Items, m)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return page, err
	}
	if len(page.Items) > limit {
		page.Items = page.Items[:limit]
		page.NextCursor = page.Items[limit-1].UserID
	}
	return page, tx.Commit(ctx)
}

func level(canSend bool) string {
	if canSend {
		return "read_send"
	}
	return "read"
}

// SetMember serializes changes per inbox and commits the audit event with the
// assignment. Repeating an identical request is a no-op, including in the audit.
// A nil canSend removes the assignment; false grants read-only access.
func (s *Service) SetMember(ctx context.Context, actor, id, userID string, canSend *bool) error {
	tx, err := s.adminTx(ctx, actor)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = lockInbox(ctx, tx, id); err != nil {
		return err
	}
	if canSend != nil {
		var ok bool
		err = tx.QueryRow(ctx, `SELECT true FROM users WHERE id=$1::uuid AND active AND role='member' FOR SHARE`, userID).Scan(&ok)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrMember
		}
		if err != nil {
			return err
		}
	}
	var previous bool
	err = tx.QueryRow(ctx, `SELECT can_send FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, id, userID).Scan(&previous)
	exists := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if (!exists && canSend == nil) || (exists && canSend != nil && previous == *canSend) {
		return tx.Commit(ctx)
	}
	var oldLevel, newLevel *string
	if exists {
		v := level(previous)
		oldLevel = &v
	}
	if canSend == nil {
		_, err = tx.Exec(ctx, `DELETE FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, id, userID)
	} else {
		v := level(*canSend)
		newLevel = &v
		_, err = tx.Exec(ctx, `INSERT INTO inbox_memberships(inbox_id,user_id,can_send) VALUES($1::uuid,$2::uuid,$3) ON CONFLICT(inbox_id,user_id) DO UPDATE SET can_send=EXCLUDED.can_send,updated_at=CURRENT_TIMESTAMP`, id, userID, *canSend)
	}
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO inbox_access_events(inbox_id,user_id,actor_id,previous_level,new_level) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5)`, id, userID, actor, oldLevel, newLevel)
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
