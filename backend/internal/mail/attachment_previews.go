package mail

import (
	"context"
	"net/http"
	"roostmail/backend/internal/auth"
)

// Current inbox authority is checked before reading any preview or queuing work.
func (s *Service) attachmentImage(ctx context.Context, actor, inbox, message, attachment string, thumbnail bool) ([]byte, bool, error) {
	if !validID(message) || !validID(attachment) {
		return nil, false, errNotFound
	}
	tx, _, err := s.begin(ctx, actor, inbox, true)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback(ctx)
	var checked bool
	var data []byte
	var contentType *string
	column := "preview_png"
	if thumbnail {
		column = "thumbnail_png"
	}
	err = tx.QueryRow(ctx, `SELECT preview_checked,`+column+`,content_type FROM mail_attachments
 WHERE id=$1::uuid AND message_id=$2::uuid AND inbox_id=$3::uuid`, attachment, message, inbox).Scan(&checked, &data, &contentType)
	if err != nil {
		return nil, false, rowError(err)
	}
	if checked || !previewType(contentType) {
		return data, false, tx.Commit(ctx)
	}
	var ready bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_messages m JOIN mail_sources s ON s.id=m.source_id
 JOIN provider_connections c ON c.id=s.connection_id JOIN hostinger_mailboxes h ON h.source_id=s.id
 WHERE m.id=$1::uuid AND s.inbox_id=$2::uuid AND s.provider='hostinger' AND c.status='connected'
 AND c.credential IS NOT NULL AND h.available AND EXISTS(SELECT 1 FROM inboxes i WHERE i.id=s.inbox_id AND i.active)
 AND EXISTS(SELECT 1 FROM hostinger_occurrences o WHERE o.source_id=s.id AND o.message_key=m.remote_message_id))`, message, inbox).Scan(&ready)
	if err != nil {
		return nil, false, err
	}
	if !ready {
		return nil, false, tx.Commit(ctx)
	}
	// Bound queued work globally; concurrent requests for a message coalesce.
	_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('roostmail/attachment-preview-queue',0))`)
	if err != nil {
		return nil, false, err
	}
	_, err = tx.Exec(ctx, `INSERT INTO mail_attachment_preview_jobs(message_id)
 SELECT $1::uuid WHERE (SELECT count(*) FROM mail_attachment_preview_jobs WHERE attempts<3)<200
 ON CONFLICT(message_id) DO NOTHING`, message)
	if err != nil {
		return nil, false, err
	}
	attempts := 0
	err = tx.QueryRow(ctx, `SELECT COALESCE((SELECT attempts FROM mail_attachment_preview_jobs WHERE message_id=$1::uuid),3)`, message).Scan(&attempts)
	if err != nil {
		return nil, false, err
	}
	return nil, attempts < 3, tx.Commit(ctx)
}

func (h *Handler) attachmentPreview(w http.ResponseWriter, r *http.Request, u auth.User) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	q := r.URL.Query()
	if len(q) > 1 || len(q["size"]) > 1 || (r.URL.RawQuery != "" && (len(q) != 1 || q.Get("size") != "thumbnail")) {
		h.failure(w, errInvalid)
		return
	}
	data, pending, err := h.service.attachmentImage(r.Context(), u.ID, r.PathValue("id"), r.PathValue("message_id"), r.PathValue("attachment_id"), q.Get("size") == "thumbnail")
	if err != nil {
		h.failure(w, err)
		return
	}
	if pending {
		w.Header().Set("Retry-After", "2")
		w.WriteHeader(http.StatusAccepted)
		return
	}
	if len(data) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Disposition", `inline; filename="preview.png"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
