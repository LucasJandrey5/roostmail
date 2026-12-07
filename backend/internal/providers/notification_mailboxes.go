package providers

import (
	"context"

	"github.com/jackc/pgx/v5"
	host "roostmail/backend/internal/integrations/hostinger"
	remote "roostmail/backend/internal/integrations/resend"
	"roostmail/backend/internal/notifications"
)

// NotificationMailbox is an existing provider-owned sending identity, never an
// arbitrary From address. The server verifies ownership again when saving.
type NotificationMailbox struct {
	SourceID string `json:"source_id"`
	Address  string `json:"address"`
}
type notificationMailbox struct {
	RemoteID, Address string
	Generation        int64
}
type noticeQuery interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}

const noticeMailboxFrom = ` FROM mail_sources m JOIN provider_connections c ON c.id=m.connection_id
    JOIN inboxes i ON i.id=m.inbox_id JOIN inbox_addresses a ON a.inbox_id=i.id
    JOIN hostinger_mailboxes h ON h.source_id=m.id
    WHERE m.connection_id=$1::uuid AND m.provider='hostinger' AND c.status='connected'
    AND c.credential IS NOT NULL AND i.active AND h.available AND m.sending_status IN ('pending','ready')`

func (s *Service) notificationMailbox(ctx context.Context, q noticeQuery, cid, sid string, lock bool) (notificationMailbox, error) {
	var b notificationMailbox
	query := `SELECT m.remote_inbox_id,a.address,m.generation` + noticeMailboxFrom + ` AND m.id=$2::uuid`
	if lock {
		query += ` FOR SHARE OF m,i,a,h`
	}
	err := q.QueryRow(ctx, query, cid, sid).Scan(&b.RemoteID, &b.Address, &b.Generation)
	if err == pgx.ErrNoRows {
		err = errCode("notification_sender_unavailable")
	}
	return b, err
}

func (s *Service) NotificationMailboxes(ctx context.Context, actor, cid, cursor string) (Page[NotificationMailbox], error) {
	out := Page[NotificationMailbox]{Items: []NotificationMailbox{}}
	if err := s.requireAdmin(ctx, actor); err != nil {
		return out, err
	}
	if !uuidPattern.MatchString(cid) || (cursor != "" && !uuidPattern.MatchString(cursor)) {
		return out, errCode("provider_invalid_input")
	}
	rows, err := s.db.Query(ctx, `SELECT m.id::text,a.address`+noticeMailboxFrom+` AND ($2='' OR m.id>NULLIF($2,'')::uuid) ORDER BY m.id LIMIT 101`, cid, cursor)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var b NotificationMailbox
		if err = rows.Scan(&b.SourceID, &b.Address); err != nil {
			return out, err
		}
		out.Items = append(out.Items, b)
	}
	if len(out.Items) > 100 {
		out.NextCursor = out.Items[99].SourceID
		out.Items = out.Items[:100]
	}
	return out, rows.Err()
}

// SendNotification dispatches exclusively through the acquired connection. New
// adapters can supply their own sender identities and delivery semantics here.
func (s *Service) SendNotification(ctx context.Context, d notifications.Delivery, key string, m remote.Email) (string, error) {
	switch Provider(d.Provider) {
	case Resend:
		return s.resendSender.SendEmail(ctx, d.Key, key, m)
	case Hostinger:
		if !d.NonIdempotent || d.MailboxID == "" {
			return "", errCode("notification_sender_unavailable")
		}
		err := s.hostinger.Send(ctx, d.Key, d.MailboxID, host.Send{To: m.To, Subject: m.Subject, Text: m.Text, HTML: m.HTML})
		return "", err
	default:
		return "", errCode("provider_not_implemented")
	}
}
