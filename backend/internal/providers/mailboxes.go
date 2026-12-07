package providers

import (
	"context"
	"roostmail/backend/internal/inboxes"

	"github.com/jackc/pgx/v5"
)

// Mailbox is an authoritative adapter result. Call only after complete discovery
// with the exact connection credential; it is deliberately not a public API input.
type Mailbox struct{ RemoteID, Address, Name string }
type Binding struct {
	SourceID     string `json:"source_id"`
	InboxID      string `json:"inbox_id"`
	ConnectionID string `json:"connection_id"`
	RemoteID     string `json:"remote_id"`
	Address      string `json:"address"`
}

// LinkMailbox is the common idempotent mapping primitive for future adapters.
// It reuses a local address without changing memberships, or rejects an existing
// source owned by another connection. It never provisions a remote mailbox.
func (s *Service) LinkMailbox(ctx context.Context, actor, cid string, generation int64, box Mailbox) (Binding, error) {
	return s.linkMailbox(ctx, actor, cid, generation, box, false)
}

// linkMailbox permits only durable discovery on an administrator-enabled Hostinger
// connection. The enabling actor is provenance, never a forged live session.
func (s *Service) linkMailbox(ctx context.Context, actor, cid string, generation int64, box Mailbox, system bool) (Binding, error) {
	out := Binding{ConnectionID: cid, RemoteID: box.RemoteID}
	address, valid := inboxes.NormalizeAddress(box.Address)
	if !valid || !validName(box.RemoteID, 512) || !validName(box.Name, 100) || generation < 1 {
		return out, errCode("provider_invalid_input")
	}
	var tx pgx.Tx
	var err error
	if system {
		tx, err = s.db.Begin(ctx)
		if err == nil {
			err = tx.QueryRow(ctx, `SELECT h.enabled_by::text FROM hostinger_connections h JOIN provider_connections c ON c.id=h.connection_id WHERE c.id=$1::uuid AND c.provider='hostinger' AND c.generation=$2 AND c.status='connected' AND c.credential IS NOT NULL`, cid, generation).Scan(&actor)
			if err != nil {
				_ = tx.Rollback(ctx)
			}
		}
	} else {
		tx, err = s.adminTx(ctx, actor)
	}
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx)
	if err = s.lockConnection(ctx, tx, cid, generation); err != nil {
		return out, err
	}
	var provider Provider
	var available bool
	if err = tx.QueryRow(ctx, `SELECT provider,status='connected' AND credential IS NOT NULL FROM provider_connections WHERE id=$1::uuid`, cid).Scan(&provider, &available); err != nil {
		return out, dbError(err)
	}
	if !available {
		return out, errCode("provider_disconnected")
	}
	// Serializes discovery of the same address across independent connections.
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, address); err != nil {
		return out, err
	}
	var existingAddress string
	err = tx.QueryRow(ctx, `SELECT s.id::text,s.inbox_id::text,a.address FROM mail_sources s JOIN inbox_addresses a ON a.inbox_id=s.inbox_id WHERE s.connection_id=$1::uuid AND s.remote_inbox_id=$2`, cid, box.RemoteID).Scan(&out.SourceID, &out.InboxID, &existingAddress)
	if err == nil {
		if existingAddress != address {
			return out, errCode("provider_conflict")
		}
		out.Address = address
		return out, tx.Commit(ctx)
	}
	if err != pgx.ErrNoRows {
		return out, err
	}
	err = tx.QueryRow(ctx, `SELECT inbox_id::text FROM inbox_addresses WHERE address=$1`, address).Scan(&out.InboxID)
	if err == pgx.ErrNoRows {
		if err = tx.QueryRow(ctx, `INSERT INTO inboxes(name) VALUES($1) RETURNING id::text`, box.Name).Scan(&out.InboxID); err != nil {
			return out, err
		}
		if _, err = tx.Exec(ctx, `INSERT INTO inbox_addresses(inbox_id,address) VALUES($1::uuid,$2)`, out.InboxID, address); err != nil {
			return out, dbError(err)
		}
	} else if err != nil {
		return out, err
	}
	// A locally configured inbox reserves its connection before discovery.
	var owner string
	err = tx.QueryRow(ctx, `SELECT COALESCE(connection_id::text,'') FROM inboxes WHERE id=$1::uuid FOR UPDATE`, out.InboxID).Scan(&owner)
	if err != nil {
		return out, err
	}
	if owner != "" && owner != cid {
		return out, errCode("provider_conflict")
	}
	err = tx.QueryRow(ctx, `INSERT INTO mail_sources(inbox_id,connection_id,provider,remote_inbox_id) VALUES($1::uuid,$2::uuid,$3,$4) RETURNING id::text`, out.InboxID, cid, provider, box.RemoteID).Scan(&out.SourceID)
	if err != nil {
		return out, dbError(err)
	}
	if err = audit(ctx, tx, actor, cid, "mailbox_linked", "succeeded"); err != nil {
		return out, err
	}
	out.Address = address
	return out, tx.Commit(ctx)
}
