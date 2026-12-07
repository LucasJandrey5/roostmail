package mail

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"mime"
	"net/http"
	"os"
	"roostmail/backend/internal/auth"
	"roostmail/backend/internal/mailfiles"
	"strings"
	"time"
	"unicode"
)

type FileStore interface {
	Put(context.Context, []byte) (mailfiles.Object, error)
	Exists(mailfiles.Object) bool
	Read(context.Context, mailfiles.Object) (*os.File, error)
	Delete(string) error
	Sweep(context.Context, func(string) (bool, error)) error
}

func (s *Service) WithFiles(files FileStore) *Service { s.files = files; return s }

// StageFiles performs filesystem work before the short ingestion/finalization
// transaction. Unreferenced staged files are reclaimed after a 24-hour grace.
func (s *Service) StageFiles(ctx context.Context, source string, message *IncomingMessage) {
	if s.files == nil {
		return
	}
	remaining := mailfiles.MaxBytes
	for i := range message.Attachments {
		a := &message.Attachments[i]
		if a.Original == nil || a.Original.Error != "" {
			continue
		}
		if len(a.Original.Data) > remaining {
			a.Original.Error = "original_unavailable"
			continue
		}
		remaining -= len(a.Original.Data)
		var object mailfiles.Object
		err := s.db.QueryRow(ctx, `SELECT a.file_key,a.file_sha256,a.file_size FROM mail_attachments a JOIN mail_messages m ON m.id=a.message_id
   WHERE m.source_id=$1::uuid AND m.remote_message_id=$2 AND a.remote_attachment_id=$3 AND a.file_key IS NOT NULL`, source, message.ID, a.ID).Scan(&object.Key, &object.SHA256, &object.Size)
		if err == nil && s.files.Exists(object) {
			a.Original.Object = object
			continue
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			a.Original.Error = "storage_unavailable"
			continue
		}
		object, err = s.files.Put(ctx, a.Original.Data)
		if err != nil {
			a.Original.Error = "storage_unavailable"
			continue
		}
		a.Original.Object = object
	}
}

// PersistFiles is also used by the leased recovery worker after generation checks.
func PersistFiles(ctx context.Context, tx pgx.Tx, mid string, message IncomingMessage) error {
	for _, a := range message.Attachments {
		if a.Original == nil {
			continue
		}
		f := a.Original
		var err error
		if f.Object.Key != "" {
			var matches bool
			err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_attachments WHERE message_id=$1::uuid AND remote_attachment_id=$2
    AND filename IS NOT DISTINCT FROM $3::text AND content_type IS NOT DISTINCT FROM $4::text AND content_id IS NOT DISTINCT FROM $5::text)`, mid, a.ID, a.Filename, a.ContentType, a.ContentID).Scan(&matches)
			if err != nil {
				return err
			}
			if !matches {
				f.Object = mailfiles.Object{}
				f.Error = "original_unavailable"
				continue
			}
			_, err = tx.Exec(ctx, `UPDATE mail_attachments SET file_key=$3,file_sha256=$4,file_size=$5,file_error=''
    WHERE message_id=$1::uuid AND remote_attachment_id=$2`, mid, a.ID, f.Object.Key, f.Object.SHA256, f.Object.Size)
		} else if f.Error != "" {
			_, err = tx.Exec(ctx, `UPDATE mail_attachments SET file_error=$3 WHERE message_id=$1::uuid AND remote_attachment_id=$2 AND file_key IS NULL`, mid, a.ID, f.Error)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

type AttachmentDownload struct {
	State  string `json:"state"`
	Reason string `json:"reason"`
}
type fileRecord struct {
	object          mailfiles.Object
	filename        string
	failure         string
	attempts        int
	pending, source bool
	updated         time.Time
}

const attachmentSourceReady = `EXISTS(SELECT 1 FROM mail_messages m JOIN mail_sources s ON s.id=m.source_id
 JOIN provider_connections c ON c.id=s.connection_id JOIN hostinger_mailboxes h ON h.source_id=s.id JOIN inboxes i ON i.id=s.inbox_id
 WHERE m.id=a.message_id AND s.provider='hostinger' AND c.status='connected' AND c.credential IS NOT NULL AND h.available AND i.active
 AND EXISTS(SELECT 1 FROM hostinger_occurrences o WHERE o.source_id=s.id AND o.message_key=m.remote_message_id))`

func downloadRecord(ctx context.Context, tx pgx.Tx, inbox, message, attachment string) (fileRecord, error) {
	var f fileRecord
	err := tx.QueryRow(ctx, `SELECT COALESCE(a.file_key,''),COALESCE(a.file_sha256,''),COALESCE(a.file_size,0),COALESCE(a.filename,'attachment'),
 COALESCE(NULLIF(j.error_code,''),a.file_error),COALESCE(j.attempts,0),j.message_id IS NOT NULL AND j.attempts<3,
 COALESCE(j.updated_at,'epoch'::timestamptz),`+attachmentSourceReady+`
 FROM mail_attachments a LEFT JOIN mail_attachment_preview_jobs j ON j.message_id=a.message_id
 WHERE a.inbox_id=$1::uuid AND a.message_id=$2::uuid AND a.id=$3::uuid`, inbox, message, attachment).Scan(&f.object.Key, &f.object.SHA256, &f.object.Size, &f.filename, &f.failure, &f.attempts, &f.pending, &f.updated, &f.source)
	return f, rowError(err)
}
func (s *Service) downloadState(f fileRecord) AttachmentDownload {
	if s.files == nil {
		return AttachmentDownload{"unavailable", "storage_unconfigured"}
	}
	if f.object.Key != "" && s.files.Exists(f.object) {
		return AttachmentDownload{"ready", ""}
	}
	if !f.source {
		return AttachmentDownload{"unavailable", "source_unavailable"}
	}
	if f.failure == "original_unavailable" {
		return AttachmentDownload{"unavailable", f.failure}
	}
	if f.pending {
		return AttachmentDownload{"pending", ""}
	}
	if f.failure != "" || f.object.Key != "" || f.attempts >= 3 {
		return AttachmentDownload{"retryable", "retrieval_failed"}
	}
	return AttachmentDownload{"unprepared", ""}
}

func (s *Service) DownloadStatus(ctx context.Context, actor, inbox, message, attachment string, prepare bool) (AttachmentDownload, error) {
	if !validID(message) || !validID(attachment) {
		return AttachmentDownload{}, errNotFound
	}
	tx, _, err := s.begin(ctx, actor, inbox, prepare)
	if err != nil {
		return AttachmentDownload{}, err
	}
	defer tx.Rollback(ctx)
	f, err := downloadRecord(ctx, tx, inbox, message, attachment)
	if err != nil {
		return AttachmentDownload{}, err
	}
	state := s.downloadState(f)
	if prepare && (state.State == "unprepared" || state.State == "retryable" || state.State == "pending") {
		if state.State == "retryable" && time.Since(f.updated) < time.Minute {
			return state, tx.Commit(ctx)
		}
		_, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('roostmail/attachment-preview-queue',0))`)
		if err != nil {
			return state, err
		}
		// Existing work upgrades to interactive; only reset exhausted transient work.
		tag, err := tx.Exec(ctx, `UPDATE mail_attachment_preview_jobs SET interactive=true,
   attempts=CASE WHEN attempts>=3 THEN 0 ELSE attempts END,
   due_at=CASE WHEN attempts>=3 THEN now() ELSE due_at END,error_code='',updated_at=now() WHERE message_id=$1::uuid AND (attempts<3 OR (SELECT count(*) FROM mail_attachment_preview_jobs WHERE attempts<3)<200)`, message)
		if err != nil {
			return state, err
		}
		if tag.RowsAffected() == 0 {
			tag, err = tx.Exec(ctx, `INSERT INTO mail_attachment_preview_jobs(message_id,interactive)
    SELECT $1::uuid,true WHERE (SELECT count(*) FROM mail_attachment_preview_jobs WHERE attempts<3)<200 ON CONFLICT(message_id) DO NOTHING`, message)
		}
		if err != nil {
			return state, err
		}
		if tag.RowsAffected() == 0 {
			return AttachmentDownload{"retryable", "queue_full"}, tx.Commit(ctx)
		}
		state = AttachmentDownload{"pending", ""}
	}
	return state, tx.Commit(ctx)
}

func (h *Handler) attachmentDownloadStatus(w http.ResponseWriter, r *http.Request, u auth.User) {
	prepare := r.Method == http.MethodPost
	if prepare {
		var input struct{}
		if err := decode(w, r, &input); err != nil {
			h.failure(w, err)
			return
		}
	}
	if r.URL.RawQuery != "" {
		h.failure(w, errInvalid)
		return
	}
	state, err := h.service.DownloadStatus(r.Context(), u.ID, r.PathValue("id"), r.PathValue("message_id"), r.PathValue("attachment_id"), prepare)
	if err != nil {
		h.failure(w, err)
		return
	}
	status := http.StatusOK
	if state.State == "pending" {
		status = http.StatusAccepted
		w.Header().Set("Retry-After", "2")
	}
	respond(w, status, state)
}

func safeDownloadName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return "attachment"
	}
	if len([]rune(name)) > 180 {
		name = string([]rune(name)[:180])
	}
	return name
}
func (h *Handler) attachmentDownload(w http.ResponseWriter, r *http.Request, u auth.User) {
	if r.URL.RawQuery != "" {
		h.failure(w, errInvalid)
		return
	}
	mid, aid := r.PathValue("message_id"), r.PathValue("attachment_id")
	if !validID(mid) || !validID(aid) {
		h.failure(w, errNotFound)
		return
	}
	tx, _, err := h.service.begin(r.Context(), u.ID, r.PathValue("id"), false)
	if err != nil {
		h.failure(w, err)
		return
	}
	defer tx.Rollback(r.Context())
	f, err := downloadRecord(r.Context(), tx, r.PathValue("id"), mid, aid)
	if err != nil {
		h.failure(w, err)
		return
	}
	if h.service.files == nil || f.object.Key == "" {
		h.failure(w, errSource)
		return
	}
	file, err := h.service.files.Read(r.Context(), f.object)
	if err != nil {
		// Cancellation or a transient I/O failure must not detach valid originals.
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, mailfiles.ErrIntegrity) {
			_, _ = h.service.db.Exec(r.Context(), `UPDATE mail_attachments SET file_key=NULL,file_sha256=NULL,file_size=NULL,file_error='storage_unavailable' WHERE id=$1::uuid AND file_key=$2`, aid, f.object.Key)
			h.failure(w, errSource)
		} else {
			h.failure(w, err)
		}
		return
	}
	defer file.Close()
	if err = tx.Commit(r.Context()); err != nil {
		h.failure(w, err)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeDownloadName(f.filename)}))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	http.ServeContent(downloadResponse{w}, r, "", time.Time{}, file)
}

// CleanupFiles processes durable deletion records and old uncommitted writes.
func (s *Service) CleanupFiles(ctx context.Context) error {
	if s.files == nil {
		return nil
	}
	// File references are bound under a shared lock; cleanup takes it exclusively
	// so an older staging record cannot disappear while another draft adopts it.
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err = tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended('roostmail/compose-files',0))`); err != nil {
		return err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM mail_compose_files f WHERE f.id IN (SELECT x.id FROM mail_compose_files x WHERE x.created_at<now()-interval '24 hours' AND NOT EXISTS(SELECT 1 FROM mail_drafts d WHERE x.id=ANY(d.attachment_ids)) AND NOT EXISTS(SELECT 1 FROM mail_outgoing o WHERE x.id=ANY(o.attachment_ids)) ORDER BY x.created_at LIMIT 100)`); err != nil {
		return err
	}
	if err = tx.Commit(ctx); err != nil {
		return err
	}
	referenced := func(key string) (bool, error) {
		var exists bool
		err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_attachments WHERE file_key=$1) OR EXISTS(SELECT 1 FROM mail_compose_files WHERE file_key=$1) OR EXISTS(SELECT 1 FROM mail_raw_sources WHERE file_key=$1)`, key).Scan(&exists)
		return exists, err
	}
	rows, err := s.db.Query(ctx, `SELECT file_key FROM mail_file_deletions WHERE due_at<now() ORDER BY due_at LIMIT 100`)
	if err != nil {
		return err
	}
	keys := []string{}
	for rows.Next() {
		var key string
		if err = rows.Scan(&key); err != nil {
			rows.Close()
			return err
		}
		keys = append(keys, key)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, key := range keys {
		keep, err := referenced(key)
		if err != nil {
			return err
		}
		if !keep {
			if err = s.files.Delete(key); err != nil {
				return err
			}
		}
		if _, err = s.db.Exec(ctx, `DELETE FROM mail_file_deletions WHERE file_key=$1`, key); err != nil {
			return err
		}
	}
	return s.files.Sweep(ctx, func(key string) (bool, error) {
		var keep bool
		err := s.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM mail_attachments WHERE file_key=$1) OR EXISTS(SELECT 1 FROM mail_compose_files WHERE file_key=$1) OR EXISTS(SELECT 1 FROM mail_raw_sources WHERE file_key=$1) OR EXISTS(SELECT 1 FROM mail_file_deletions WHERE file_key=$1 AND due_at>now())`, key).Scan(&keep)
		return keep, err
	})
}

// ServeContent removes cache headers on Range errors; private errors remain uncached.
type downloadResponse struct{ http.ResponseWriter }

func (w downloadResponse) WriteHeader(status int) {
	w.Header().Set("Cache-Control", "no-store")
	w.ResponseWriter.WriteHeader(status)
}
