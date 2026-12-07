package mail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

// Drafts are private to their owner, including when another reader is an admin.
// Draft content is deliberately allowed to be incomplete or not yet sendable.
type DraftContent struct {
	ToInput        string          `json:"to_input"`
	CCInput        string          `json:"cc_input"`
	BCCInput       string          `json:"bcc_input"`
	Subject        string          `json:"subject"`
	Body           string          `json:"body"`
	BodyDocument   json.RawMessage `json:"body_document"`
	AttachmentIDs  []string        `json:"attachment_ids"`
	ReplyMessageID string          `json:"reply_message_id"`
}
type DraftInput struct {
	DraftContent
	Version    string `json:"version"`
	MutationID string `json:"mutation_id"`
}
type DraftVersion struct {
	Version string `json:"version"`
}
type Draft struct {
	DraftContent
	ID          string              `json:"id"`
	InboxID     string              `json:"inbox_id"`
	OwnerID     string              `json:"owner_id"`
	Version     string              `json:"version"`
	State       string              `json:"state"`
	Outgoing    *Outgoing           `json:"outgoing"`
	Attachments []ComposeAttachment `json:"attachments"`
	CreatedAt   time.Time           `json:"created_at"`
	UpdatedAt   time.Time           `json:"updated_at"`
	mutationID  string
}
type DraftSummary struct {
	ID        string    `json:"id"`
	Subject   string    `json:"subject"`
	ToInput   string    `json:"to_input"`
	State     string    `json:"state"`
	UpdatedAt time.Time `json:"updated_at"`
}
type DraftPage struct {
	InboxID    string         `json:"inbox_id"`
	OwnerID    string         `json:"owner_id"`
	Items      []DraftSummary `json:"items"`
	NextCursor *string        `json:"next_cursor"`
}

func draftVersion(value string, zero bool) (int64, error) {
	n, e := strconv.ParseInt(value, 10, 64)
	if e != nil || n < 0 || (!zero && n == 0) || strconv.FormatInt(n, 10) != value {
		return 0, errInvalid
	}
	return n, nil
}
func validDraft(in DraftInput) bool {
	if !validAttachmentIDs(in.AttachmentIDs) || !validID(in.MutationID) || len(in.ToInput) > 10000 || len(in.CCInput) > 10000 || len(in.BCCInput) > 10000 || len(in.Subject) > 998 || len(in.Body) > 48<<10 || (in.ReplyMessageID != "" && !validID(in.ReplyMessageID)) {
		return false
	}
	for _, v := range []string{in.ToInput, in.CCInput, in.BCCInput, in.Subject, in.Body} {
		if strings.ContainsRune(v, 0) {
			return false
		}
	}
	return true
}

const draftColumns = `d.id::text,d.inbox_id::text,d.owner_id::text,d.version::text,d.to_input,d.cc_input,d.bcc_input,d.subject,d.body,d.body_document,d.attachment_ids::text[],COALESCE(d.reply_message_id::text,''),d.state,d.created_at,d.updated_at,d.mutation_id::text`

func scanDraft(row pgx.Row) (Draft, error) {
	var d Draft
	e := row.Scan(&d.ID, &d.InboxID, &d.OwnerID, &d.Version, &d.ToInput, &d.CCInput, &d.BCCInput, &d.Subject, &d.Body, &d.BodyDocument, &d.AttachmentIDs, &d.ReplyMessageID, &d.State, &d.CreatedAt, &d.UpdatedAt, &d.mutationID)
	if e == nil && len(d.BodyDocument) > 0 {
		// JSONB adds presentation whitespace. Do not let it consume the wire/canonical
		// document limit on reload, retry comparison or stored-revision rendering.
		var compact bytes.Buffer
		e = json.Compact(&compact, d.BodyDocument)
		d.BodyDocument = compact.Bytes()
	}
	return d, rowError(e)
}
func draftInTx(ctx context.Context, tx pgx.Tx, actor, inbox, id string, lock bool) (Draft, error) {
	if !validID(id) {
		return Draft{}, errNotFound
	}
	suffix := ""
	if lock {
		suffix = " FOR UPDATE OF d"
	}
	d, e := scanDraft(tx.QueryRow(ctx, `SELECT `+draftColumns+` FROM mail_drafts d WHERE d.id=$1::uuid AND d.inbox_id=$2::uuid AND d.owner_id=$3::uuid`+suffix, id, inbox, actor))
	if e != nil {
		return d, e
	}
	files, e := composeFiles(ctx, tx, actor, d.AttachmentIDs)
	if e != nil {
		return d, e
	}
	d.Attachments = composeMetadata(files)
	if d.State == "submitted" {
		o, e := scanOutgoing(tx.QueryRow(ctx, `SELECT `+outgoingColumns+` FROM mail_outgoing WHERE id=(SELECT outgoing_id FROM mail_drafts WHERE id=$1::uuid) AND actor_id=$2::uuid AND inbox_id=$3::uuid`, id, actor, inbox))
		if e != nil {
			return d, e
		}
		d.Outgoing = &o
	}
	return d, nil
}
func draftAuthority(a authority) error {
	if !a.active || !a.send {
		return errForbidden
	}
	return nil
}

func (s *Service) Draft(ctx context.Context, actor, inbox, id string) (Draft, error) {
	tx, a, e := s.begin(ctx, actor, inbox, false)
	if e != nil {
		return Draft{}, e
	}
	defer tx.Rollback(ctx)
	if e = draftAuthority(a); e != nil {
		return Draft{}, e
	}
	d, e := draftInTx(ctx, tx, actor, inbox, id, false)
	if e != nil {
		return d, e
	}
	if d.State == "discarded" {
		return Draft{}, errNotFound
	}
	return d, tx.Commit(ctx)
}
func (s *Service) Drafts(ctx context.Context, actor, inbox, cursor string) (DraftPage, error) {
	p := DraftPage{InboxID: inbox, OwnerID: actor, Items: []DraftSummary{}}
	if cursor != "" && !validID(cursor) {
		return p, errCursor
	}
	tx, a, e := s.begin(ctx, actor, inbox, false)
	if e != nil {
		return p, e
	}
	defer tx.Rollback(ctx)
	if e = draftAuthority(a); e != nil {
		return p, e
	}
	rows, e := tx.Query(ctx, `SELECT d.id::text,d.subject,left(d.to_input,240),d.state,d.updated_at FROM mail_drafts d LEFT JOIN mail_outgoing o ON o.id=d.outgoing_id
 WHERE d.inbox_id=$1::uuid AND d.owner_id=$2::uuid AND d.state<>'discarded' AND (o.id IS NULL OR o.state NOT IN ('accepted','sent','delivered'))
 AND ($3::uuid IS NULL OR (d.updated_at,d.id)<(SELECT x.updated_at,x.id FROM mail_drafts x WHERE x.id=$3::uuid AND x.inbox_id=$1::uuid AND x.owner_id=$2::uuid))
 ORDER BY d.updated_at DESC,d.id DESC LIMIT 51`, inbox, actor, nullableString(cursor))
	if e != nil {
		return p, e
	}
	defer rows.Close()
	for rows.Next() {
		var d DraftSummary
		if e = rows.Scan(&d.ID, &d.Subject, &d.ToInput, &d.State, &d.UpdatedAt); e != nil {
			return p, e
		}
		p.Items = append(p.Items, d)
	}
	if e = rows.Err(); e != nil {
		return p, e
	}
	if len(p.Items) > 50 {
		p.Items = p.Items[:50]
		p.NextCursor = ptr(p.Items[49].ID)
	}
	return p, tx.Commit(ctx)
}
func (s *Service) SaveDraft(ctx context.Context, actor, inbox, id string, in DraftInput) (Draft, error) {
	canonical, text, _, richErr := renderRichBody(in.BodyDocument)
	if richErr != nil || (canonical != nil && text != in.Body) {
		return Draft{}, errInvalid
	}
	in.BodyDocument = canonical
	if in.AttachmentIDs != nil {
		ids := make([]string, len(in.AttachmentIDs))
		for i, id := range in.AttachmentIDs {
			ids[i] = strings.ToLower(id)
		}
		in.AttachmentIDs = ids
	}
	version, e := draftVersion(in.Version, true)
	if e != nil || !validID(id) || !validDraft(in) {
		return Draft{}, errInvalid
	}
	tx, a, e := s.begin(ctx, actor, inbox, true)
	if e != nil {
		return Draft{}, e
	}
	defer tx.Rollback(ctx)
	if e = draftAuthority(a); e != nil {
		return Draft{}, e
	}
	if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended('roostmail/compose-files',0))`); e != nil {
		return Draft{}, e
	}
	if _, e = composeFiles(ctx, tx, actor, in.AttachmentIDs); e != nil {
		if errors.Is(e, errNotFound) {
			return Draft{}, errInvalid
		}
		return Draft{}, e
	}
	if in.ReplyMessageID != "" {
		var ok bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_messages WHERE id=$1::uuid AND inbox_id=$2::uuid)`, in.ReplyMessageID, inbox).Scan(&ok)
		if e != nil {
			return Draft{}, e
		}
		if !ok {
			return Draft{}, errNotFound
		}
	}
	if version == 0 {
		// Serialize the bounded create count, then let the primary key retain tombstones.
		if _, e = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "roostmail/drafts/"+actor+"/"+inbox); e != nil {
			return Draft{}, e
		}
		var count int
		e = tx.QueryRow(ctx, `SELECT count(*) FROM mail_drafts WHERE owner_id=$1::uuid AND inbox_id=$2::uuid AND state='active'`, actor, inbox).Scan(&count)
		if e != nil {
			return Draft{}, e
		}
		var exists bool
		e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_drafts WHERE id=$1::uuid)`, id).Scan(&exists)
		if e != nil {
			return Draft{}, e
		}
		if !exists && count >= 100 {
			return Draft{}, errLarge
		}
		_, e = tx.Exec(ctx, `INSERT INTO mail_drafts(id,inbox_id,owner_id,to_input,cc_input,bcc_input,subject,body,reply_message_id,mutation_id,body_document,attachment_ids) VALUES($1::uuid,$2::uuid,$3::uuid,$4,$5,$6,$7,$8,$9::uuid,$10::uuid,$11::jsonb,$12::uuid[]) ON CONFLICT(id) DO NOTHING`, id, inbox, actor, in.ToInput, in.CCInput, in.BCCInput, in.Subject, in.Body, nullableString(in.ReplyMessageID), in.MutationID, nullableRichBody(in.BodyDocument), nonnilIDs(in.AttachmentIDs))
		if e != nil {
			return Draft{}, e
		}
	}
	d, e := draftInTx(ctx, tx, actor, inbox, id, true)
	if e != nil {
		return d, e
	}
	if d.State != "active" || (d.BodyDocument != nil && in.BodyDocument == nil) || (len(d.AttachmentIDs) > 0 && in.AttachmentIDs == nil) {
		return Draft{}, errConflict
	}
	// Recover a lost response without changing the revision or accepting new data.
	if d.mutationID == in.MutationID {
		if !sameDraftContent(d.DraftContent, in.DraftContent) {
			return Draft{}, errConflict
		}
		return d, tx.Commit(ctx)
	}
	if d.Version != in.Version {
		return Draft{}, errConflict
	}
	_, e = tx.Exec(ctx, `UPDATE mail_drafts SET to_input=$2,cc_input=$3,bcc_input=$4,subject=$5,body=$6,reply_message_id=$7::uuid,mutation_id=$8::uuid,body_document=$9::jsonb,attachment_ids=$10::uuid[],version=version+1,updated_at=now() WHERE id=$1::uuid`, id, in.ToInput, in.CCInput, in.BCCInput, in.Subject, in.Body, nullableString(in.ReplyMessageID), in.MutationID, nullableRichBody(in.BodyDocument), nonnilIDs(in.AttachmentIDs))
	if e != nil {
		return Draft{}, e
	}
	d, e = draftInTx(ctx, tx, actor, inbox, id, false)
	if e != nil {
		return d, e
	}
	return d, tx.Commit(ctx)
}
func (s *Service) DiscardDraft(ctx context.Context, actor, inbox, id, version string) error {
	if _, e := draftVersion(version, false); e != nil {
		return e
	}
	tx, a, e := s.begin(ctx, actor, inbox, true)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	if e = draftAuthority(a); e != nil {
		return e
	}
	d, e := draftInTx(ctx, tx, actor, inbox, id, true)
	if e != nil {
		return e
	}
	if d.State == "discarded" {
		return tx.Commit(ctx)
	}
	if d.State != "active" || d.Version != version {
		return errConflict
	}
	// Remove private text, but retain identity so a late save cannot resurrect it.
	_, e = tx.Exec(ctx, `UPDATE mail_drafts SET state='discarded',to_input='',cc_input='',bcc_input='',subject='',body='',body_document=NULL,attachment_ids='{}',reply_message_id=NULL,version=version+1,updated_at=now() WHERE id=$1::uuid`, id)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func draftRecipients(v string) []string {
	out := []string{}
	for _, value := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		if value = strings.TrimSpace(value); value != "" {
			out = append(out, value)
		}
	}
	return out
}
func (s *Service) SendDraft(ctx context.Context, actor, inbox, id, version string) (Draft, error) {
	n, e := draftVersion(version, false)
	if e != nil {
		return Draft{}, e
	}
	tx, a, e := s.begin(ctx, actor, inbox, true)
	if e != nil {
		return Draft{}, e
	}
	defer tx.Rollback(ctx)
	if e = draftAuthority(a); e != nil {
		return Draft{}, e
	}
	d, e := draftInTx(ctx, tx, actor, inbox, id, true)
	if e != nil {
		return d, e
	}
	if d.State == "submitted" && d.Version == strconv.FormatInt(n+1, 10) {
		return d, tx.Commit(ctx)
	}
	if d.State != "active" || d.Version != version {
		return Draft{}, errConflict
	}
	_, text, markup, e := renderRichBody(d.BodyDocument)
	if e != nil || (d.BodyDocument != nil && (text != d.Body || strings.TrimSpace(text) == "")) {
		return Draft{}, errInvalid
	}
	o, e := s.queueOutgoingTx(ctx, tx, actor, inbox, OutgoingInput{fileIDs: d.AttachmentIDs, html: markup, RequestID: id, To: draftRecipients(d.ToInput), CC: draftRecipients(d.CCInput), BCC: draftRecipients(d.BCCInput), Subject: d.Subject, Text: d.Body, ReplyMessageID: d.ReplyMessageID})
	if e != nil {
		return Draft{}, e
	}
	_, e = tx.Exec(ctx, `UPDATE mail_drafts SET state='submitted',outgoing_id=$2::uuid,version=version+1,updated_at=now() WHERE id=$1::uuid`, id, o.ID)
	if e != nil {
		return Draft{}, e
	}
	d, e = draftInTx(ctx, tx, actor, inbox, id, false)
	if e != nil {
		return d, e
	}
	return d, tx.Commit(ctx)
}

func nullableRichBody(raw json.RawMessage) any {
	if len(raw) == 0 {
		return nil
	}
	return []byte(raw)
}

func nonnilIDs(ids []string) []string {
	if ids == nil {
		return []string{}
	}
	return ids
}
