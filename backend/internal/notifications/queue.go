package notifications

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	remote "roostmail/backend/internal/integrations/resend"
)

type Sender interface {
	SendNotification(context.Context, Delivery, string, remote.Email) (string, error)
}

type Service struct {
	db     *pgxpool.Pool
	sender Sender
	source Source
	origin string
	logger *slog.Logger
}

func New(db *pgxpool.Pool, sender Sender, source Source, origin string, logger *slog.Logger) *Service {
	return &Service{db: db, sender: sender, source: source, origin: origin, logger: logger}
}

type job struct {
	id, lease                    string
	attempts                     int
	email                        remote.Email
	version, generation          int64
	recipient, locale, ip, agent string
	at                           time.Time
	dispatched                   bool
}

func (s *Service) claim(ctx context.Context) (*job, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// Stop before Resend's 24-hour idempotency window, even after a long outage.
	_, err = tx.Exec(ctx, `UPDATE login_notifications SET state='expired',error_code='notice_expired',lease_token=NULL,lease_until=NULL
        WHERE state IN ('queued','running') AND created_at <= CURRENT_TIMESTAMP-INTERVAL '23 hours'`)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `UPDATE login_notifications SET state='failed',error_code='attempts_exhausted',lease_token=NULL,lease_until=NULL
        WHERE state='running' AND lease_until<=CURRENT_TIMESTAMP AND attempts>=6`)
	if err != nil {
		return nil, err
	}
	var j job
	var payload []byte
	var active bool
	err = tx.QueryRow(ctx, `SELECT n.id::text,n.attempts,n.recipient,n.locale,n.payload,u.active,a.occurred_at,COALESCE(host(a.ip_address),''),a.user_agent,n.sender_version,COALESCE(n.source_generation,0),n.dispatch_started
        FROM login_notifications n JOIN users u ON u.id=n.user_id JOIN login_attempts a ON a.id=n.audit_id
        WHERE n.available_at<=CURRENT_TIMESTAMP AND n.attempts<6 AND
        (n.state='queued' OR (n.state='running' AND n.lease_until<=CURRENT_TIMESTAMP))
		ORDER BY n.available_at,n.created_at,n.id FOR UPDATE OF n SKIP LOCKED LIMIT 1`).Scan(&j.id, &j.attempts, &j.recipient, &j.locale, &payload, &active, &j.at, &j.ip, &j.agent, &j.version, &j.generation, &j.dispatched)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, tx.Commit(ctx)
	}
	if err != nil {
		return nil, err
	}
	if !active {
		_, err = tx.Exec(ctx, `UPDATE login_notifications SET state='cancelled',error_code='account_inactive',lease_token=NULL,lease_until=NULL WHERE id=$1::uuid`, j.id)
		if err != nil {
			return nil, err
		}
		return nil, tx.Commit(ctx)
	}
	if len(payload) != 0 {
		err = json.Unmarshal(payload, &j.email)
	}
	if err != nil {
		return nil, err
	}
	var raw [16]byte
	if _, err = rand.Read(raw[:]); err != nil {
		return nil, err
	}
	j.lease = hex.EncodeToString(raw[:])
	j.attempts++
	_, err = tx.Exec(ctx, `UPDATE login_notifications SET state='running',attempts=$2,lease_token=$3::uuid,lease_until=CURRENT_TIMESTAMP+INTERVAL '90 seconds' WHERE id=$1::uuid`, j.id, j.attempts, j.lease)
	if err != nil {
		return nil, err
	}
	return &j, tx.Commit(ctx)
}

// ProcessOne never contacts a provider inside a database transaction. The
// snapshot and stable idempotency key survive retries, restarts, and stale leases.
func (s *Service) ProcessOne(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	j, err := s.claim(ctx)
	if err != nil || j == nil {
		return false, err
	}
	delivery, sourceErr := s.source.AcquireNotification(ctx, j.version, j.generation)
	if sourceErr != nil {
		state, code, retry := "queued", "notification_source_unavailable", true
		var e *SourceError
		if errors.As(sourceErr, &e) {
			code = e.Code
			retry = e.Retry
		}
		if !retry {
			state = "cancelled"
		}
		return true, s.finish(ctx, j, state, code, "", 30*time.Second, retry)
	}
	defer func() {
		releaseCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer stop()
		_ = s.source.ReleaseNotification(releaseCtx, delivery)
	}()
	if j.email.From == "" {
		j.email = render(delivery.From, s.origin, j.recipient, j.locale, j.ip, j.agent, j.at)
		payload, err := json.Marshal(j.email)
		if err != nil {
			return true, err
		}
		tag, err := s.db.Exec(ctx, `UPDATE login_notifications SET payload=$3::jsonb,source_generation=$4 WHERE id=$1::uuid AND lease_token=$2::uuid AND state='running' AND lease_until>now()`, j.id, j.lease, payload, delivery.Generation)
		if err != nil || tag.RowsAffected() != 1 {
			return true, err
		}
	}
	if delivery.NonIdempotent {
		if j.dispatched {
			return true, s.finish(ctx, j, "failed", "notification_send_uncertain", "", 0, false)
		}
		tag, err := s.db.Exec(ctx, `UPDATE login_notifications SET dispatch_started=true WHERE id=$1::uuid AND lease_token=$2::uuid AND state='running' AND lease_until>now() AND NOT dispatch_started`, j.id, j.lease)
		if err != nil || tag.RowsAffected() != 1 {
			return true, err
		}
	}
	providerID, sendErr := s.sender.SendNotification(ctx, delivery, "login-notice/"+j.id, j.email)
	state, code := "sent", ""
	delay := time.Duration(0)
	if sendErr != nil {
		state, code = "failed", "notification_unavailable"
		var providerErr *remote.Error
		retry := true
		if errors.As(sendErr, &providerErr) {
			code = providerErr.Code
			retry = providerErr.Transient()
			delay = providerErr.RetryAfter
		}
		if delivery.NonIdempotent {
			code = "notification_send_uncertain"
			retry = false
		}
		if retry && j.attempts < 6 {
			state = "queued"
			delay = max(delay, 30*time.Second*time.Duration(1<<(j.attempts-1)))
		}
	}
	return true, s.finish(ctx, j, state, code, providerID, delay, false)
}

func (s *Service) finish(ctx context.Context, j *job, state, code, providerID string, delay time.Duration, undoAttempt bool) error {
	// A cancelled request must not prevent recording an uncertain result. If
	// this write fails the lease can be reclaimed using the same email/key.
	saveCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	tag, err := s.db.Exec(saveCtx, `UPDATE login_notifications SET state=$3,error_code=NULLIF($4,''),provider_id=NULLIF($5,''),
        sent_at=CASE WHEN $3='sent' THEN CURRENT_TIMESTAMP END,available_at=CURRENT_TIMESTAMP+make_interval(secs=>$6),lease_token=NULL,lease_until=NULL
		,attempts=attempts-CASE WHEN $7 THEN 1 ELSE 0 END
		WHERE id=$1::uuid AND lease_token=$2::uuid AND state='running' AND lease_until>CURRENT_TIMESTAMP`, j.id, j.lease, state, code, providerID, delay.Seconds(), undoAttempt)
	if err == nil && tag.RowsAffected() == 1 && state == "failed" {
		s.logger.Warn("Sign-in notification failed", "notification_id", j.id, "code", code)
	}
	return err
}
