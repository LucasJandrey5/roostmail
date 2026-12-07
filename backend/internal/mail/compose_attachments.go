package mail

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"roostmail/backend/internal/auth"
	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mailfiles"
)

const ComposeFileLimit = 5 << 20
const ComposeTotalLimit = 10 << 20
const ComposeFileCount = 20

type ComposeAttachment struct {
	ID       string `json:"id"`
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
}
type composeFile struct {
	ComposeAttachment
	object mailfiles.Object
}

func validComposeName(name string) bool {
	return len(name) > 0 && len(name) <= 255 && utf8.ValidString(name) && strings.TrimSpace(name) != "" && !strings.ContainsAny(name, "/\\") && strings.IndexFunc(name, unicode.IsControl) < 0
}
func validAttachmentIDs(ids []string) bool {
	if len(ids) > ComposeFileCount {
		return false
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if !validID(id) || seen[strings.ToLower(id)] {
			return false
		}
		seen[strings.ToLower(id)] = true
	}
	return true
}
func composeFiles(ctx context.Context, tx pgx.Tx, actor string, ids []string) ([]composeFile, error) {
	files := []composeFile{}
	if !validAttachmentIDs(ids) {
		return nil, errInvalid
	}
	var total int64
	for _, id := range ids {
		var f composeFile
		e := tx.QueryRow(ctx, `SELECT id::text,filename,file_size,file_key,file_sha256 FROM mail_compose_files WHERE id=$1::uuid AND owner_id=$2::uuid`, id, actor).Scan(&f.ID, &f.Filename, &f.Size, &f.object.Key, &f.object.SHA256)
		if e != nil {
			return nil, rowError(e)
		}
		f.object.Size = f.Size
		total += f.Size
		files = append(files, f)
	}
	if total > ComposeTotalLimit {
		return nil, errLarge
	}
	return files, nil
}
func composeMetadata(files []composeFile) []ComposeAttachment {
	out := []ComposeAttachment{}
	for _, f := range files {
		out = append(out, f.ComposeAttachment)
	}
	return out
}

// Upload IDs are immutable. A lost response can retry bytes under the same ID.
// Durable file creation precedes the short final authorization transaction.
func (s *Service) UploadComposeFile(ctx context.Context, actor, inbox, draftID, id, name string, data []byte) (ComposeAttachment, error) {
	if !validID(id) || !validComposeName(name) {
		return ComposeAttachment{}, errInvalid
	}
	if len(data) > ComposeFileLimit {
		return ComposeAttachment{}, errLarge
	}
	if s.files == nil {
		return ComposeAttachment{}, errSource
	}
	digest := sha256.Sum256(data)
	hash := hex.EncodeToString(digest[:])
	// Authorize before filesystem work, including retries and empty files.
	draft, e := s.Draft(ctx, actor, inbox, draftID)
	if e != nil {
		return ComposeAttachment{}, e
	}
	if draft.State != "active" {
		return ComposeAttachment{}, errConflict
	}
	var old composeFile
	e = s.db.QueryRow(ctx, `SELECT id::text,filename,file_size,file_key,file_sha256 FROM mail_compose_files WHERE id=$1::uuid AND owner_id=$2::uuid AND inbox_id=$3::uuid AND draft_id=$4::uuid`, id, actor, inbox, draftID).Scan(&old.ID, &old.Filename, &old.Size, &old.object.Key, &old.object.SHA256)
	if e == nil {
		if old.Filename != name || old.Size != int64(len(data)) || old.object.SHA256 != hash {
			return ComposeAttachment{}, errConflict
		}
		old.object.Size = old.Size
		if !s.files.Exists(old.object) {
			return ComposeAttachment{}, errSource
		}
		return old.ComposeAttachment, nil
	}
	if !errors.Is(e, pgx.ErrNoRows) {
		return ComposeAttachment{}, e
	}
	object, e := s.files.Put(ctx, data)
	if e != nil {
		return ComposeAttachment{}, errSource
	}
	tx, a, e := s.begin(ctx, actor, inbox, true)
	if e != nil {
		return ComposeAttachment{}, e
	}
	defer tx.Rollback(ctx)
	if e = draftAuthority(a); e != nil {
		return ComposeAttachment{}, e
	}
	d, e := draftInTx(ctx, tx, actor, inbox, draftID, true)
	if e != nil {
		return ComposeAttachment{}, e
	}
	if d.State != "active" {
		return ComposeAttachment{}, errConflict
	}
	var f ComposeAttachment
	e = tx.QueryRow(ctx, `INSERT INTO mail_compose_files(id,owner_id,inbox_id,draft_id,filename,file_key,file_sha256,file_size) VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,$5,$6,$7,$8) ON CONFLICT(id) DO NOTHING RETURNING id::text,filename,file_size`, id, actor, inbox, draftID, name, object.Key, object.SHA256, object.Size).Scan(&f.ID, &f.Filename, &f.Size)
	if errors.Is(e, pgx.ErrNoRows) {
		e = tx.QueryRow(ctx, `SELECT id::text,filename,file_size FROM mail_compose_files WHERE id=$1::uuid AND owner_id=$2::uuid AND inbox_id=$3::uuid AND draft_id=$4::uuid AND filename=$5 AND file_sha256=$6 AND file_size=$7`, id, actor, inbox, draftID, name, hash, len(data)).Scan(&f.ID, &f.Filename, &f.Size)
		if errors.Is(e, pgx.ErrNoRows) {
			return f, errConflict
		}
	}
	if e != nil {
		return f, e
	}
	return f, tx.Commit(ctx)
}
func (s *Service) PrepareOutgoingAttachments(ctx context.Context, d *Dispatch) error {
	if len(d.AttachmentIDs) == 0 {
		return nil
	}
	if s.files == nil {
		return errSource
	}
	tx, e := s.db.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	files, e := composeFiles(ctx, tx, d.Actor, d.AttachmentIDs)
	if e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	d.Payload.Attachments = nil
	for _, f := range files {
		file, e := s.files.Read(ctx, f.object)
		if e != nil {
			return errSource
		}
		data, e := io.ReadAll(io.LimitReader(file, ComposeFileLimit+1))
		file.Close()
		if e != nil || int64(len(data)) != f.Size {
			return errSource
		}
		// Binary MIME avoids the text/* charset/line-ending path observed in stage 1.
		// Provider-side byte preservation still requires a separately authorized test.
		d.Payload.Attachments = append(d.Payload.Attachments, host.Attachment{Filename: f.Filename, Content: data, ContentType: "application/octet-stream"})
	}
	return nil
}
func (h *Handler) registerComposeAttachments(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/v1/inboxes/{id}/drafts/{draft_id}/attachments/{attachment_id}", h.auth.ProtectUpload(h.uploadComposeAttachment))
	h.authRoute(mux, "GET /api/v1/inboxes/{id}/drafts/{draft_id}/attachments/{attachment_id}", h.downloadComposeAttachment)
}
func (h *Handler) authRoute(mux *http.ServeMux, path string, fn func(http.ResponseWriter, *http.Request, auth.User)) {
	mux.HandleFunc(path, h.auth.Protect(false, fn))
}
func (h *Handler) uploadComposeAttachment(w http.ResponseWriter, r *http.Request, u auth.User) {
	if r.URL.RawQuery != "" {
		h.failure(w, errInvalid)
		return
	}
	// Check current authority before consuming a potentially large request.
	d, e := h.service.Draft(r.Context(), u.ID, r.PathValue("id"), r.PathValue("draft_id"))
	if e != nil {
		h.failure(w, e)
		return
	}
	if d.State != "active" {
		h.failure(w, errConflict)
		return
	}
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(time.Minute))
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	r.Body = http.MaxBytesReader(w, r.Body, ComposeFileLimit+(64<<10))
	reader, e := r.MultipartReader()
	if e != nil {
		h.failure(w, errInvalid)
		return
	}
	part, e := reader.NextPart()
	if e != nil || part.FormName() != "file" {
		h.composeUploadFailure(w, e)
		return
	}
	_, params, e := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
	if e != nil || !validComposeName(params["filename"]) {
		h.composeUploadFailure(w, e)
		return
	}
	data, e := io.ReadAll(io.LimitReader(part, ComposeFileLimit+1))
	if len(data) > ComposeFileLimit {
		h.failure(w, errLarge)
		return
	}
	if e != nil {
		h.composeUploadFailure(w, e)
		return
	}
	if _, e = reader.NextPart(); e != io.EOF {
		h.composeUploadFailure(w, e)
		return
	}
	f, e := h.service.UploadComposeFile(r.Context(), u.ID, r.PathValue("id"), r.PathValue("draft_id"), r.PathValue("attachment_id"), params["filename"], data)
	if e != nil {
		h.failure(w, e)
		return
	}
	respond(w, 200, f)
}
func (h *Handler) downloadComposeAttachment(w http.ResponseWriter, r *http.Request, u auth.User) {
	if r.URL.RawQuery != "" {
		h.failure(w, errInvalid)
		return
	}
	d, e := h.service.Draft(r.Context(), u.ID, r.PathValue("id"), r.PathValue("draft_id"))
	if e != nil {
		h.failure(w, e)
		return
	}
	found := false
	for _, id := range d.AttachmentIDs {
		if id == r.PathValue("attachment_id") {
			found = true
		}
	}
	if !found {
		h.failure(w, errNotFound)
		return
	}
	tx, a, e := h.service.begin(r.Context(), u.ID, r.PathValue("id"), false)
	if e != nil {
		h.failure(w, e)
		return
	}
	defer tx.Rollback(r.Context())
	if e = draftAuthority(a); e != nil {
		h.failure(w, e)
		return
	}
	files, e := composeFiles(r.Context(), tx, u.ID, []string{r.PathValue("attachment_id")})
	if e != nil {
		h.failure(w, e)
		return
	}
	if h.service.files == nil {
		h.failure(w, errSource)
		return
	}
	file, e := h.service.files.Read(r.Context(), files[0].object)
	if e != nil {
		h.failure(w, errSource)
		return
	}
	defer file.Close()
	if e = tx.Commit(r.Context()); e != nil {
		h.failure(w, e)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(2 * time.Minute))
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": safeDownloadName(files[0].Filename)}))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	http.ServeContent(downloadResponse{w}, r, "", time.Time{}, file)
}

func (h *Handler) composeUploadFailure(w http.ResponseWriter, err error) {
	var large *http.MaxBytesError
	if errors.As(err, &large) {
		h.failure(w, errLarge)
	} else {
		h.failure(w, errInvalid)
	}
}
