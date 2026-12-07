package mail

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	host "roostmail/backend/internal/integrations/hostinger"
)

type OutgoingInput struct {
	fileIDs []string
	// Only the server renderer may populate this field; JSON cannot supply HTML.
	html           string
	RequestID      string   `json:"request_id"`
	To             []string `json:"to"`
	CC             []string `json:"cc"`
	BCC            []string `json:"bcc"`
	Subject        string   `json:"subject"`
	Text           string   `json:"text"`
	ReplyMessageID string   `json:"reply_message_id,omitempty"`
}
type Outgoing struct {
	ID        string    `json:"id"`
	State     string    `json:"state"`
	ErrorCode string    `json:"error_code"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}
type Dispatch struct {
	AttachmentIDs []string
	Outgoing
	Token, CID, SID, Inbox, Actor, Remote, ReplyDigest string
	Generation, SourceGeneration                       int64
	Payload                                            host.Send
}

func validateOutgoing(in OutgoingInput) (host.Send, error) {
	p := host.Send{To: in.To, CC: in.CC, BCC: in.BCC, Subject: in.Subject, Text: in.Text, HTML: in.html}
	n := len(p.To) + len(p.CC) + len(p.BCC)
	if !validID(in.RequestID) || n < 1 || n > 100 || len(p.Text) > 48<<10 || len(p.Subject) > 998 || strings.IndexFunc(p.Subject, unicode.IsControl) >= 0 || (in.ReplyMessageID != "" && !validID(in.ReplyMessageID)) {
		return p, errInvalid
	}
	for _, list := range [][]string{p.To, p.CC, p.BCC} {
		for _, v := range list {
			a, e := mail.ParseAddress(v)
			if e != nil || a.Address != v || strings.IndexFunc(v, unicode.IsControl) >= 0 || len(v) > 254 {
				return p, errInvalid
			}
		}
	}
	return p, nil
}

const outgoingColumns = `id::text,state,error_code,created_at,updated_at`

func scanOutgoing(row pgx.Row) (Outgoing, error) {
	var o Outgoing
	e := row.Scan(&o.ID, &o.State, &o.ErrorCode, &o.CreatedAt, &o.UpdatedAt)
	return o, rowError(e)
}
func (s *Service) QueueOutgoing(ctx context.Context, actor, inbox string, in OutgoingInput) (Outgoing, error) {
	if _, e := validateOutgoing(in); e != nil {
		return Outgoing{}, e
	}
	tx, a, e := s.begin(ctx, actor, inbox, true)
	if e != nil {
		return Outgoing{}, e
	}
	defer tx.Rollback(ctx)
	if !a.active || !a.send {
		return Outgoing{}, errForbidden
	}
	o, e := s.queueOutgoingTx(ctx, tx, actor, inbox, in)
	if e != nil {
		return o, e
	}
	return o, tx.Commit(ctx)
}

// Draft submission uses the same immutable intent inside its own transaction.
func (s *Service) queueOutgoingTx(ctx context.Context, tx pgx.Tx, actor, inbox string, in OutgoingInput) (Outgoing, error) {
	p, e := validateOutgoing(in)
	if e != nil {
		return Outgoing{}, e
	}
	var cid, sid, remote string
	var gen, sgen int64
	e = tx.QueryRow(ctx, `SELECT c.id::text,s.id::text,s.remote_inbox_id,c.generation,s.generation FROM mail_sources s JOIN provider_connections c ON c.id=s.connection_id JOIN hostinger_mailboxes h ON h.source_id=s.id WHERE s.inbox_id=$1::uuid AND s.provider='hostinger' AND c.status='connected' AND h.available AND c.credential IS NOT NULL FOR SHARE OF c,s,h`, inbox).Scan(&cid, &sid, &remote, &gen, &sgen)
	if e != nil {
		return Outgoing{}, errSource
	}
	replyDigest := ""
	if in.ReplyMessageID != "" {
		var folder string
		var uid int64
		// Most recently observed authoritative occurrence, from the same source only.
		e = tx.QueryRow(ctx, `SELECT o.folder,o.uid,o.digest FROM hostinger_occurrences o JOIN mail_messages m ON m.source_id=o.source_id AND m.remote_message_id=o.message_key WHERE m.id=$1::uuid AND m.source_id=$2::uuid ORDER BY o.observed_at DESC LIMIT 1`, in.ReplyMessageID, sid).Scan(&folder, &uid, &replyDigest)
		if e != nil {
			return Outgoing{}, errSource
		}
		p.InReplyTo = &host.Ref{UID: uid, Folder: folder}
	}
	b, _ := json.Marshal(p)
	// The request key protects a user's repeated submissions. Reusing a key with
	// different immutable content is an error, never a second remote send.
	var o Outgoing
	e = tx.QueryRow(ctx, `INSERT INTO mail_outgoing(inbox_id,source_id,connection_id,actor_id,request_id,generation,source_generation,payload,reply_message_id,reply_digest,attachment_ids) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5::uuid,$6,$7,$8,$9::uuid,$10,$11::uuid[]) ON CONFLICT(actor_id,inbox_id,request_id) DO NOTHING RETURNING `+outgoingColumns, inbox, sid, cid, actor, in.RequestID, gen, sgen, b, nullableString(in.ReplyMessageID), nullableString(replyDigest), nonnilIDs(in.fileIDs)).Scan(&o.ID, &o.State, &o.ErrorCode, &o.CreatedAt, &o.UpdatedAt)
	if errors.Is(e, pgx.ErrNoRows) {
		e = tx.QueryRow(ctx, `SELECT `+outgoingColumns+` FROM mail_outgoing WHERE actor_id=$1::uuid AND inbox_id=$2::uuid AND request_id=$3::uuid AND payload=$4::jsonb AND reply_message_id IS NOT DISTINCT FROM $5::uuid AND attachment_ids=$6::uuid[]`, actor, inbox, in.RequestID, b, nullableString(in.ReplyMessageID), nonnilIDs(in.fileIDs)).Scan(&o.ID, &o.State, &o.ErrorCode, &o.CreatedAt, &o.UpdatedAt)
		if errors.Is(e, pgx.ErrNoRows) {
			return o, errConflict
		}
	}
	if e != nil {
		return o, e
	}
	return o, nil
}
func nullableString(v string) any {
	if v == "" {
		return nil
	}
	return v
}
func (s *Service) Outgoing(ctx context.Context, actor, inbox, id string) (Outgoing, error) {
	if !validID(id) {
		return Outgoing{}, errNotFound
	}
	tx, _, e := s.begin(ctx, actor, inbox, false)
	if e != nil {
		return Outgoing{}, e
	}
	defer tx.Rollback(ctx)
	o, e := scanOutgoing(tx.QueryRow(ctx, `SELECT `+outgoingColumns+` FROM mail_outgoing WHERE id=$1::uuid AND inbox_id=$2::uuid AND actor_id=$3::uuid`, id, inbox, actor))
	if e != nil {
		return o, e
	}
	return o, tx.Commit(ctx)
}

// ClaimOutgoing never requeues an expired dispatch. The remote side may have
// accepted it immediately before a process/network failure.
func (s *Service) ClaimOutgoing(ctx context.Context, token string) (Dispatch, bool, error) {
	var d Dispatch
	d.Token = token
	_, e := s.db.Exec(ctx, `UPDATE mail_outgoing SET state='uncertain',error_code='hostinger_send_uncertain',updated_at=now() WHERE state='dispatching' AND dispatch_until<now()`)
	if e != nil {
		return d, false, e
	}
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return d, false, e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('roostmail/hostinger/lane/sending',0))`); e != nil {
		return d, false, e
	}
	var dispatches int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM mail_outgoing WHERE state='dispatching' AND dispatch_until>now()`).Scan(&dispatches); e != nil {
		return d, false, e
	}
	if dispatches >= 2 {
		return d, false, nil
	}
	var raw []byte
	e = tx.QueryRow(ctx, `SELECT o.id::text,o.connection_id::text,o.source_id::text,o.inbox_id::text,o.actor_id::text,o.generation,o.source_generation,o.payload,o.attachment_ids::text[],COALESCE(o.reply_digest,''),s.remote_inbox_id FROM mail_outgoing o JOIN mail_sources s ON s.id=o.source_id JOIN provider_connections c ON c.id=o.connection_id WHERE o.state='queued' AND NOT COALESCE(c.mail_lease_until>now(),false) ORDER BY o.created_at,o.id FOR UPDATE OF o SKIP LOCKED LIMIT 1`).Scan(&d.ID, &d.CID, &d.SID, &d.Inbox, &d.Actor, &d.Generation, &d.SourceGeneration, &raw, &d.AttachmentIDs, &d.ReplyDigest, &d.Remote)
	if errors.Is(e, pgx.ErrNoRows) {
		return d, false, nil
	}
	if e != nil {
		return d, false, e
	}
	a, e := authorize(ctx, tx, d.Actor, d.Inbox, true)
	if e != nil && !errors.Is(e, errNotFound) {
		return d, false, e
	}
	rejected := e != nil || !a.active || !a.send
	var available, busy bool
	if !rejected {
		e = tx.QueryRow(ctx, `SELECT c.generation=$2 AND s.generation=$3 AND c.status='connected' AND c.credential IS NOT NULL AND h.available,COALESCE(c.mail_lease_until>now(),false) FROM provider_connections c JOIN mail_sources s ON s.connection_id=c.id JOIN hostinger_mailboxes h ON h.source_id=s.id WHERE s.id=$1::uuid FOR UPDATE OF c FOR SHARE OF s,h`, d.SID, d.Generation, d.SourceGeneration).Scan(&available, &busy)
		if e != nil {
			return d, false, e
		}
		if busy {
			return d, false, nil
		}
		rejected = !available
	}
	if rejected {
		_, e = tx.Exec(ctx, `UPDATE mail_outgoing SET state='rejected',error_code='mail_send_authority_changed',updated_at=now() WHERE id=$1::uuid`, d.ID)
		if e != nil {
			return d, false, e
		}
		return d, true, tx.Commit(ctx)
	}
	if e = json.Unmarshal(raw, &d.Payload); e != nil {
		return d, false, e
	}
	_, e = tx.Exec(ctx, `UPDATE provider_connections SET mail_lease_token=$2::uuid,mail_lease_until=now()+interval '45 seconds' WHERE id=$1::uuid`, d.CID, token)
	if e != nil {
		return d, false, e
	}
	_, e = tx.Exec(ctx, `UPDATE mail_outgoing SET state='dispatching',dispatch_token=$2::uuid,dispatch_until=now()+interval '45 seconds',updated_at=now() WHERE id=$1::uuid`, d.ID, token)
	if e != nil {
		return d, false, e
	}
	d.State = "dispatching"
	return d, true, tx.Commit(ctx)
}

// RecheckDispatch is the final permission/generation fence after any reply
// lookup and immediately before submission. It does not hold a network transaction.
func (s *Service) RecheckDispatch(ctx context.Context, d Dispatch) error {
	tx, a, e := s.begin(ctx, d.Actor, d.Inbox, true)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if !a.active || !a.send {
		return errForbidden
	}
	var valid bool
	e = tx.QueryRow(ctx, `SELECT c.generation=$2 AND s.generation=$3 AND c.status='connected' AND h.available AND c.mail_lease_token=$4::uuid AND c.mail_lease_until>now() AND o.state='dispatching' AND o.dispatch_token=$4::uuid AND o.dispatch_until>now() FROM mail_sources s JOIN provider_connections c ON c.id=s.connection_id JOIN hostinger_mailboxes h ON h.source_id=s.id JOIN mail_outgoing o ON o.source_id=s.id WHERE s.id=$1::uuid AND o.id=$5::uuid FOR SHARE OF c,s,h,o`, d.SID, d.Generation, d.SourceGeneration, d.Token, d.ID).Scan(&valid)
	if e != nil {
		return e
	}
	if !valid {
		return errSource
	}
	return tx.Commit(ctx)
}
func (s *Service) FinishOutgoing(ctx context.Context, d Dispatch, state, code string) error {
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	_, e = tx.Exec(ctx, `UPDATE mail_outgoing SET state=$3,error_code=$4,updated_at=now() WHERE id=$1::uuid AND dispatch_token=$2::uuid AND state IN ('dispatching','uncertain')`, d.ID, d.Token, state, code)
	if e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `UPDATE provider_connections SET mail_lease_token=NULL,mail_lease_until=NULL WHERE id=$1::uuid AND mail_lease_token=$2::uuid`, d.CID, d.Token)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
