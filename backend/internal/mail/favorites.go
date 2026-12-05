package mail

import "context"

type FavoriteInput struct {
	IsFavorite *bool `json:"is_favorite"`
}

type FavoriteResult struct {
	ListRevision string `json:"list_revision"`
	MessageID    string `json:"message_id"`
	InboxID      string `json:"inbox_id"`
	IsFavorite   bool   `json:"is_favorite"`
	Thread       Thread `json:"thread"`
}

// Favorite changes shared inbox state. Administrators and read-and-send members of active inboxes may
// set it explicitly; repeating a request is harmless, and the last write wins.
func (s *Service) Favorite(ctx context.Context, actor, inbox, message string, in FavoriteInput) (FavoriteResult, error) {
	var out FavoriteResult
	tx, authority, e := s.begin(ctx, actor, inbox, true)
	if e != nil {
		return out, e
	}
	defer tx.Rollback(ctx)
	if !authority.active || !authority.send {
		return out, errForbidden
	}
	if !validID(message) || in.IsFavorite == nil {
		return out, errInvalid
	}
	// Match ingestion's lock order before locking a message, avoiding a cycle
	// with a concurrent provider refresh of the same local message.
	if _, e = tx.Exec(ctx, `SELECT 1 FROM mail_inbox_state WHERE inbox_id=$1::uuid FOR UPDATE`, inbox); e != nil {
		return out, e
	}
	var thread string
	var previous bool
	e = tx.QueryRow(ctx, `SELECT thread_id::text,is_favorite FROM mail_messages WHERE inbox_id=$1::uuid AND id=$2::uuid FOR UPDATE`, inbox, message).Scan(&thread, &previous)
	if e != nil {
		return out, rowError(e)
	}
	if previous != *in.IsFavorite {
		if _, e = tx.Exec(ctx, `UPDATE mail_messages SET is_favorite=$3 WHERE inbox_id=$1::uuid AND id=$2::uuid`, inbox, message, *in.IsFavorite); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `UPDATE mail_inbox_state SET list_revision=list_revision+1,updated_at=now() WHERE inbox_id=$1::uuid`, inbox); e != nil {
			return out, e
		}
		if _, e = tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, inbox); e != nil {
			return out, e
		}
	}
	if e = tx.QueryRow(ctx, `SELECT list_revision::text FROM mail_inbox_state WHERE inbox_id=$1::uuid`, inbox).Scan(&out.ListRevision); e != nil {
		return out, e
	}
	out.MessageID, out.InboxID, out.IsFavorite = message, inbox, *in.IsFavorite
	if out.Thread, e = getThread(ctx, tx, actor, inbox, thread); e != nil {
		return out, e
	}
	return out, tx.Commit(ctx)
}
