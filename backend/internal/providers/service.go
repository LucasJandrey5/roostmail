// Package providers owns connection credentials and local mailbox identities.
// Provider HTTP details live in integrations; Resend notice configuration is separate.
package providers

import (
	"context"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"
	host "roostmail/backend/internal/integrations/hostinger"
	remote "roostmail/backend/internal/integrations/resend"
	"roostmail/backend/internal/mail"
)

type connectionValidator interface {
	ValidateCredential(context.Context, string) error
}
type Service struct {
	rawLimit   int64
	files      mail.FileStore
	db         *pgxpool.Pool
	key        []byte
	validators map[Provider]connectionValidator
	// Used only by the preserved installation-owned sign-in sender.
	resendSender *remote.Client
	hostinger    *host.Client
}

func NewService(db *pgxpool.Pool, cache *redis.Client, key []byte) *Service {
	client := remote.New(rateGate{cache})
	h := host.New(hostingerGate{cache})
	return &Service{db: db, key: key, validators: map[Provider]connectionValidator{Resend: client, Hostinger: h}, resendSender: client, hostinger: h}
}
func (s *Service) WithFiles(files mail.FileStore) *Service { s.files = files; return s }
func (s *Service) WithRawLimit(limit int64) *Service       { s.rawLimit = limit; return s }
func (s *Service) rawMax() int64 {
	if s.rawLimit == 0 {
		return 64 << 20
	}
	return s.rawLimit
}

func (s *Service) adminTx(ctx context.Context, actor string) (pgx.Tx, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	var ok bool
	err = tx.QueryRow(ctx, `SELECT true FROM users WHERE id=$1::uuid AND role='admin' AND active FOR SHARE`, actor).Scan(&ok)
	if err != nil {
		_ = tx.Rollback(ctx)
		if errors.Is(err, pgx.ErrNoRows) {
			err = errCode("forbidden")
		}
		return nil, err
	}
	return tx, nil
}
func (s *Service) requireAdmin(ctx context.Context, actor string) error {
	if !uuidPattern.MatchString(actor) {
		return errCode("forbidden")
	}
	var ok bool
	if err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1::uuid AND role='admin' AND active)`, actor).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return errCode("forbidden")
	}
	return nil
}
func dbError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return errCode("provider_not_found")
	}
	var p *pgconn.PgError
	if errors.As(err, &p) && p.Code == "23505" {
		return errCode("provider_conflict")
	}
	return err
}
func audit(ctx context.Context, tx pgx.Tx, actor, cid, action, outcome string) error {
	_, err := tx.Exec(ctx, `INSERT INTO provider_audit_events(actor_id,connection_id,action,outcome) VALUES($1::uuid,$2::uuid,$3,$4)`, actor, cid, action, outcome)
	return err
}

const connectionColumns = `id::text,provider,name,COALESCE(left(fingerprint,12),''),generation,status,last_checked_at,error_code,created_at`

func scanConnection(row pgx.Row) (Connection, error) {
	var c Connection
	err := row.Scan(&c.ID, &c.Provider, &c.Name, &c.Fingerprint, &c.Generation, &c.Status, &c.LastCheckedAt, &c.ErrorCode, &c.CreatedAt)
	return c, dbError(err)
}
func (s *Service) Connections(ctx context.Context, cursor string) (Page[Connection], error) {
	p := Page[Connection]{Items: []Connection{}}
	rows, err := s.db.Query(ctx, `SELECT `+connectionColumns+` FROM provider_connections WHERE ($1::uuid IS NULL OR id>$1::uuid) ORDER BY id LIMIT 51`, nullable(cursor))
	if err != nil {
		return p, err
	}
	defer rows.Close()
	for rows.Next() {
		c, e := scanConnection(rows)
		if e != nil {
			return p, e
		}
		p.Items = append(p.Items, c)
	}
	if len(p.Items) > 50 {
		p.Items = p.Items[:50]
		p.NextCursor = p.Items[49].ID
	}
	return p, rows.Err()
}
func (s *Service) credential(ctx context.Context, cid string) (string, int64, error) {
	var ciphertext []byte
	var generation int64
	err := s.db.QueryRow(ctx, `SELECT credential,generation FROM provider_connections WHERE id=$1::uuid`, cid).Scan(&ciphertext, &generation)
	if err != nil {
		return "", 0, dbError(err)
	}
	if len(ciphertext) == 0 {
		return "", generation, errCode("provider_disconnected")
	}
	key, err := unseal(s.key, cid, ciphertext)
	return key, generation, err
}
func (s *Service) SaveConnection(ctx context.Context, actor, cid string, provider Provider, name, key string) (Connection, error) {
	name = strings.TrimSpace(name)
	if name == "" && provider == Hostinger {
		name = "Hostinger"
	}
	key = strings.TrimSpace(key)
	if !validName(name, 100) {
		return Connection{}, errCode("provider_connection_name_invalid")
	}
	if err := s.requireAdmin(ctx, actor); err != nil {
		return Connection{}, err
	}
	if len(s.key) != 32 {
		return Connection{}, errCode("provider_key_missing")
	}
	generation := int64(0)
	if cid != "" {
		var saved Provider
		if err := s.db.QueryRow(ctx, `SELECT provider,generation FROM provider_connections WHERE id=$1::uuid`, cid).Scan(&saved, &generation); err != nil {
			return Connection{}, dbError(err)
		}
		if provider != saved {
			return Connection{}, errCode("provider_invalid_input")
		}
	}
	if provider != Resend && provider != Hostinger {
		return Connection{}, errCode("provider_invalid_input")
	}
	validator := s.validators[provider]
	if validator == nil {
		return Connection{}, errCode("provider_not_implemented")
	}
	if key == "" && cid == "" {
		return Connection{}, errCode("provider_credentials")
	}
	if key != "" {
		if err := validator.ValidateCredential(ctx, key); err != nil {
			return Connection{}, err
		}
	}
	if cid != "" && key != "" && provider == Hostinger {
		a, e := s.hostinger.Account(ctx, key)
		if e != nil {
			return Connection{}, e
		}
		var order string
		if e = s.db.QueryRow(ctx, `SELECT order_id FROM hostinger_connections WHERE connection_id=$1::uuid`, cid).Scan(&order); e != nil {
			return Connection{}, e
		}
		if order != "" && order != a.OrderID {
			return Connection{}, errCode("provider_rotation_mismatch")
		}
	}
	// Replacement must still cover the configured sign-in domain; no cross-key fallback.
	var senderVersion int64
	if cid != "" && key != "" {
		var remoteID, domainName string
		err := s.db.QueryRow(ctx, `SELECT n.version,d.provider_id,d.name FROM notification_sender_settings n JOIN resend_sender_domains d ON d.id=n.domain_id WHERE n.enabled AND n.connection_id=$1::uuid`, cid).Scan(&senderVersion, &remoteID, &domainName)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return Connection{}, err
		}
		if err == nil {
			d, e := s.resendSender.Domain(ctx, key, remoteID)
			if e != nil {
				return Connection{}, e
			}
			if d.ID != remoteID || d.Name != domainName || !sendingReady(d) {
				return Connection{}, errCode("provider_rotation_mismatch")
			}
		}
	}
	tx, err := s.adminTx(ctx, actor)
	if err != nil {
		return Connection{}, err
	}
	defer tx.Rollback(ctx)
	action := "connection_created"
	if cid == "" {
		cid = id()
		encrypted, e := seal(s.key, cid, key)
		if e != nil {
			return Connection{}, e
		}
		_, err = tx.Exec(ctx, `INSERT INTO provider_connections(id,provider,name,credential,fingerprint,last_checked_at) VALUES($1::uuid,$2,$3,$4,$5,now())`, cid, provider, name, encrypted, fingerprint(key))
	} else {
		action = "connection_updated"
		// Match notification dispatch/settings lock order: sender settings, then connection.
		if key != "" {
			var current int64
			if err = tx.QueryRow(ctx, `SELECT CASE WHEN enabled AND connection_id=$1::uuid THEN version ELSE 0 END FROM notification_sender_settings WHERE singleton FOR SHARE`, cid).Scan(&current); err != nil {
				return Connection{}, err
			}
			if current != senderVersion {
				return Connection{}, errCode("provider_connection_changed")
			}
		}
		if err = s.lockConnection(ctx, tx, cid, generation); err != nil {
			return Connection{}, err
		}
		if key == "" {
			_, err = tx.Exec(ctx, `UPDATE provider_connections SET name=$2 WHERE id=$1::uuid`, cid, name)
		} else {
			encrypted, e := seal(s.key, cid, key)
			if e != nil {
				return Connection{}, e
			}
			_, err = tx.Exec(ctx, `UPDATE provider_connections SET name=$2,credential=$3,fingerprint=$4,generation=generation+1,status='connected',last_checked_at=now(),error_code='' WHERE id=$1::uuid`, cid, name, encrypted, fingerprint(key))
		}
	}
	if err != nil {
		return Connection{}, dbError(err)
	}
	if err = audit(ctx, tx, actor, cid, action, "succeeded"); err != nil {
		return Connection{}, err
	}
	c, err := scanConnection(tx.QueryRow(ctx, `SELECT `+connectionColumns+` FROM provider_connections WHERE id=$1::uuid`, cid))
	if err != nil {
		return c, err
	}
	if provider == Hostinger {
		_, err = tx.Exec(ctx, `INSERT INTO hostinger_connections(connection_id,enabled_by) VALUES($1::uuid,$2::uuid) ON CONFLICT(connection_id) DO UPDATE SET enabled_by=EXCLUDED.enabled_by,next_discovery_at=now()`, cid, actor)
		if err != nil {
			return c, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO hostinger_jobs(connection_id,kind,generation) VALUES($1::uuid,'discovery',$2) ON CONFLICT(connection_id) WHERE source_id IS NULL DO UPDATE SET generation=EXCLUDED.generation,due_at=now(),requested=hostinger_jobs.requested+1`, cid, c.Generation)
		if err != nil {
			return c, err
		}
	}
	return c, tx.Commit(ctx)
}
func (s *Service) lockConnection(ctx context.Context, tx pgx.Tx, cid string, generation int64) error {
	var current int64
	var busy bool
	err := tx.QueryRow(ctx, `SELECT generation,COALESCE(mail_lease_until>now(),false) FROM provider_connections WHERE id=$1::uuid FOR UPDATE`, cid).Scan(&current, &busy)
	if err != nil {
		return dbError(err)
	}
	if generation != 0 && current != generation {
		return errCode("provider_connection_changed")
	}
	if busy {
		return errCode("provider_busy")
	}
	return nil
}
func (s *Service) Disconnect(ctx context.Context, actor, cid string) error {
	tx, err := s.adminTx(ctx, actor)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = s.lockConnection(ctx, tx, cid, 0); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE provider_connections SET credential=NULL,fingerprint=NULL,generation=generation+1,status='disconnected',error_code='' WHERE id=$1::uuid`, cid)
	if err == nil {
		err = audit(ctx, tx, actor, cid, "connection_disconnected", "succeeded")
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}
func (s *Service) Check(ctx context.Context, actor, cid string) error {
	if err := s.requireAdmin(ctx, actor); err != nil {
		return err
	}
	c, err := scanConnection(s.db.QueryRow(ctx, `SELECT `+connectionColumns+` FROM provider_connections WHERE id=$1::uuid`, cid))
	if err != nil {
		return err
	}
	validator := s.validators[c.Provider]
	if validator == nil {
		return errCode("provider_not_implemented")
	}
	key, generation, err := s.credential(ctx, cid)
	if err != nil {
		return err
	}
	err = validator.ValidateCredential(ctx, key)
	status, code := "connected", ""
	if err != nil {
		status = "unavailable"
		code = safeCode(err)
		if code == "provider_credentials" || code == "provider_restricted" {
			status = "restricted"
		}
	}
	tx, e := s.adminTx(ctx, actor)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	tag, e := tx.Exec(ctx, `UPDATE provider_connections SET status=$3,error_code=$4,last_checked_at=CASE WHEN $4='' THEN now() ELSE last_checked_at END WHERE id=$1::uuid AND generation=$2`, cid, generation, status, code)
	if e != nil {
		return e
	}
	if tag.RowsAffected() != 1 {
		return errCode("provider_connection_changed")
	}
	if err == nil && c.Provider == Hostinger {
		_, e = tx.Exec(ctx, `INSERT INTO hostinger_jobs(connection_id,kind,generation) VALUES($1::uuid,'discovery',$2)
 ON CONFLICT(connection_id) WHERE source_id IS NULL DO UPDATE SET generation=EXCLUDED.generation,due_at=now(),requested=hostinger_jobs.requested+1,error_code=''`, cid, generation)
		if e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `SELECT pg_notify('roostmail_hostinger_wake','')`); e != nil {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	return err
}
func safeCode(err error) string {
	var e errCode
	if errors.As(err, &e) {
		return string(e)
	}
	var h *host.Error
	if errors.As(err, &h) {
		return host.Code(err)
	}
	return remote.Code(err)
}
