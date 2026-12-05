package mail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"github.com/redis/go-redis/v9"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/http/httptest"
	"os"
	"roostmail/backend/internal/auth"
	"roostmail/backend/internal/mailfiles"
	"strings"
	"testing"
	"time"
)

func originalFixture() []byte {
	return []byte("From: sender@example.test\r\nTo: support@example.test\r\nSubject: Originals\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=outer\r\n\r\n" +
		"--outer\r\nContent-Type: text/plain\r\n\r\nBody\r\n" +
		"--outer\r\nContent-Type: multipart/mixed; boundary=inner\r\n\r\n" +
		"--inner\r\nContent-Type: text/csv; charset=iso-8859-1\r\nContent-Disposition: attachment; filename=duplicate.csv\r\nContent-Transfer-Encoding: quoted-printable\r\n\r\ncaf=E9\r\n" +
		"--inner\r\nContent-Type: application/pdf\r\nContent-Disposition: attachment; filename=duplicate.csv\r\nContent-Transfer-Encoding: base64\r\n\r\nAAH/AA==\r\n--inner--\r\n" +
		"--outer\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename=empty\r\n\r\n\r\n--outer--\r\n")
}
func TestAttachmentOriginalsPreserveBytes(t *testing.T) {
	_, m, err := ParseMIME(originalFixture(), time.Now(), "inbox")
	must(t, err)
	expected := [][]byte{{'c', 'a', 'f', 0xe9}, {0, 1, 255, 0}, {}}
	if len(m.Attachments) != len(expected) {
		t.Fatal(len(m.Attachments))
	}
	for i, a := range m.Attachments {
		if a.Original == nil || a.Original.Error != "" || !bytes.Equal(a.Original.Data, expected[i]) {
			t.Fatal("original changed", i)
		}
	}
	if *m.Attachments[0].Size == int64(len(expected[0])) {
		t.Fatal("fixture no longer exercises legacy charset conversion")
	}
	if safeDownloadName("../../ação.pdf\r\n") != "ação.pdf" || safeDownloadName("C:\\tmp\\pitch.pptx") != "pitch.pptx" {
		t.Fatal("unsafe filename")
	}
	if _, err = originalParts(bytes.Repeat([]byte("x"), maxOriginalBytes+1)); !errors.Is(err, errLarge) {
		t.Fatal("source bound", err)
	}
}

func TestImageOriginalBeyondPreviewLimit(t *testing.T) {
	data := bytes.Repeat([]byte{0xff}, 9<<20)
	raw := []byte("From: sender@example.test\r\nTo: support@example.test\r\nSubject: Large image\r\nContent-Type: multipart/mixed; boundary=image\r\n\r\n--image\r\nContent-Type: image/png\r\nContent-Disposition: attachment; filename=large.png\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(data) + "\r\n--image--\r\n")
	_, message, err := ParseMIME(raw, time.Now(), "inbox")
	must(t, err)
	if len(message.Attachments) != 1 || message.Attachments[0].Original == nil || !bytes.Equal(message.Attachments[0].Original.Data, data) {
		t.Fatal("large original was limited by preview eligibility")
	}
	if p := message.Attachments[0].Preview; p != nil && len(p.Image) != 0 {
		t.Fatal("oversized image preview unexpectedly generated")
	}
}

type unavailableFileStore struct{ FileStore }

func (s unavailableFileStore) Put(context.Context, []byte) (mailfiles.Object, error) {
	return mailfiles.Object{}, mailfiles.ErrCapacity
}

type interruptedFileStore struct{ FileStore }

func (s interruptedFileStore) Read(context.Context, mailfiles.Object) (*os.File, error) {
	return nil, context.Canceled
}

func TestPostgresAttachmentStorageFailureKeepsMail(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	store, err := mailfiles.Open(t.TempDir(), 100<<20, 0)
	must(t, err)
	defer store.Close()
	f.s.WithFiles(unavailableFileStore{store})
	rt, message, err := ParseMIME(originalFixture(), time.Now(), "inbox")
	must(t, err)
	must(t, f.s.Ingest(ctx, f.src.ID, 1, 1, rt, message))
	var content, state string
	must(t, f.s.db.QueryRow(ctx, `SELECT m.content_state,a.file_error FROM mail_messages m JOIN mail_attachments a ON a.message_id=m.id WHERE m.source_id=$1::uuid LIMIT 1`, f.src.ID).Scan(&content, &state))
	if content != "available" || state != "storage_unavailable" {
		t.Fatal("storage failure lost readable mail", content, state)
	}
}

func storedAttachment(t *testing.T) (*fixture, Message, Attachment, *mailfiles.Store) {
	t.Helper()
	f := setup(t)
	store, err := mailfiles.Open(t.TempDir(), 100<<20, 0)
	must(t, err)
	t.Cleanup(func() { store.Close() })
	f.s.WithFiles(store)
	rt, m, err := ParseMIME(originalFixture(), time.Now(), "inbox")
	must(t, err)
	must(t, f.s.Ingest(context.Background(), f.src.ID, 1, 1, rt, m))
	page, err := f.s.Messages(context.Background(), f.reader, f.src.InboxID, func() string {
		list, err := f.s.Threads(context.Background(), f.reader, f.src.InboxID, "inbox", "", 10)
		must(t, err)
		return list.Items[0].ID
	}(), "", 10)
	must(t, err)
	for _, attachment := range page.Items[0].Attachments {
		if attachment.ContentType != nil && *attachment.ContentType == "text/csv" {
			return f, page.Items[0], attachment, store
		}
	}
	t.Fatal("missing CSV attachment")
	return nil, Message{}, Attachment{}, nil
}

func TestPostgresAttachmentDownloadsAuthorityAndRecoveryState(t *testing.T) {
	f, m, a, store := storedAttachment(t)
	ctx := context.Background()
	state, err := f.s.DownloadStatus(ctx, f.reader, f.src.InboxID, m.ID, a.ID, false)
	must(t, err)
	if state.State != "ready" {
		t.Fatal(state)
	}
	exec(t, f.s, `UPDATE provider_connections SET status='disconnected' WHERE id=$1::uuid`, f.cid)
	state, err = f.s.DownloadStatus(ctx, f.reader, f.src.InboxID, m.ID, a.ID, true)
	must(t, err)
	if state.State != "ready" {
		t.Fatal("local bytes depended on provider", state)
	}
	exec(t, f.s, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, f.src.InboxID)
	if _, err = f.s.DownloadStatus(ctx, f.reader, f.src.InboxID, m.ID, a.ID, true); !errors.Is(err, errNotFound) {
		t.Fatal("inactive member", err)
	}
	state, err = f.s.DownloadStatus(ctx, f.admin, f.src.InboxID, m.ID, a.ID, false)
	must(t, err)
	if state.State != "ready" {
		t.Fatal("inactive admin", state)
	}
	exec(t, f.s, `UPDATE inboxes SET active=true WHERE id=$1::uuid`, f.src.InboxID)
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid AND inbox_id=$2::uuid`, f.reader, f.src.InboxID)
	if _, err = f.s.DownloadStatus(ctx, f.reader, f.src.InboxID, m.ID, a.ID, true); !errors.Is(err, errNotFound) {
		t.Fatal("revoked read", err)
	}
	if _, err = f.s.DownloadStatus(ctx, f.admin, f.src.InboxID, newID(), a.ID, true); !errors.Is(err, errNotFound) {
		t.Fatal("foreign message", err)
	}
	var object mailfiles.Object
	must(t, f.s.db.QueryRow(ctx, `SELECT file_key,file_sha256,file_size FROM mail_attachments WHERE id=$1::uuid`, a.ID).Scan(&object.Key, &object.SHA256, &object.Size))
	must(t, store.Delete(object.Key))
	state, err = f.s.DownloadStatus(ctx, f.admin, f.src.InboxID, m.ID, a.ID, true)
	must(t, err)
	if state.Reason != "source_unavailable" {
		t.Fatal(state)
	}
	exec(t, f.s, `UPDATE provider_connections SET status='connected' WHERE id=$1::uuid`, f.cid)
	exec(t, f.s, `INSERT INTO hostinger_mailboxes(source_id) VALUES($1::uuid)`, f.src.ID)
	var remote string
	must(t, f.s.db.QueryRow(ctx, `SELECT remote_message_id FROM mail_messages WHERE id=$1::uuid`, m.ID).Scan(&remote))
	exec(t, f.s, `INSERT INTO hostinger_occurrences(source_id,folder,uid,digest,message_key) VALUES($1::uuid,'INBOX',1,'fixture',$2)`, f.src.ID, remote)
	state, err = f.s.DownloadStatus(ctx, f.other, f.src.InboxID, m.ID, a.ID, false)
	must(t, err)
	if state.State != "retryable" {
		t.Fatal("missing restore not recoverable", state)
	}
	// Saturation must not invent pending work or exceed the installation bound.
	exec(t, f.s, `WITH added AS (
 INSERT INTO mail_messages(inbox_id,source_id,thread_id,remote_message_id,ingest_sequence,occurred_at,direction,metadata,content_state)
 SELECT inbox_id,source_id,thread_id,'queue-'||g,ingest_sequence+g,occurred_at,direction,metadata,content_state
 FROM mail_messages CROSS JOIN generate_series(1,200) g WHERE id=$1::uuid RETURNING id)
 INSERT INTO mail_attachment_preview_jobs(message_id) SELECT id FROM added`, m.ID)
	state, err = f.s.DownloadStatus(ctx, f.other, f.src.InboxID, m.ID, a.ID, true)
	must(t, err)
	if state.Reason != "queue_full" {
		t.Fatal("queue saturation concealed", state)
	}
	exec(t, f.s, `DELETE FROM mail_attachment_preview_jobs`)
	for range 2 {
		state, err = f.s.DownloadStatus(ctx, f.other, f.src.InboxID, m.ID, a.ID, true)
		must(t, err)
		if state.State != "pending" {
			t.Fatal(state)
		}
	}
	var count int
	must(t, f.s.db.QueryRow(ctx, `SELECT count(*) FROM mail_attachment_preview_jobs WHERE message_id=$1::uuid AND interactive`, m.ID).Scan(&count))
	if count != 1 {
		t.Fatal("not coalesced")
	}
	exec(t, f.s, `UPDATE mail_attachment_preview_jobs SET attempts=3,error_code='retrieval_failed',updated_at=now() WHERE message_id=$1::uuid`, m.ID)
	state, err = f.s.DownloadStatus(ctx, f.other, f.src.InboxID, m.ID, a.ID, true)
	must(t, err)
	if state.State != "retryable" {
		t.Fatal("cooldown ignored", state)
	}
	exec(t, f.s, `UPDATE mail_attachment_preview_jobs SET updated_at=now()-interval '2 minutes' WHERE message_id=$1::uuid`, m.ID)
	state, err = f.s.DownloadStatus(ctx, f.other, f.src.InboxID, m.ID, a.ID, true)
	must(t, err)
	if state.State != "pending" {
		t.Fatal("no explicit retry", state)
	}
	exec(t, f.s, `UPDATE mail_attachment_preview_jobs SET attempts=3,error_code='original_unavailable' WHERE message_id=$1::uuid`, m.ID)
	state, err = f.s.DownloadStatus(ctx, f.other, f.src.InboxID, m.ID, a.ID, true)
	must(t, err)
	if state.Reason != "original_unavailable" {
		t.Fatal("terminal failure retried", state)
	}
	exec(t, f.s, `DELETE FROM mail_attachments WHERE message_id=$1::uuid`, m.ID)
	exec(t, f.s, `DELETE FROM mail_messages WHERE id=$1::uuid`, m.ID)
	exec(t, f.s, `UPDATE mail_file_deletions SET due_at=now()-interval '1 minute'`)
	must(t, f.s.CleanupFiles(ctx))
}

func TestPostgresAttachmentDownloadHTTP(t *testing.T) {
	f, m, a, _ := storedAttachment(t)
	ctx := context.Background()
	options, err := redis.ParseURL(os.Getenv("MAIL_TEST_REDIS_URL"))
	must(t, err)
	cache := redis.NewClient(options)
	t.Cleanup(func() { cache.Close() })
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authentication, err := auth.New(ctx, f.s.db, cache, auth.Options{Origin: "http://workspace.test", Prefix: "download-test:" + newID() + ":", TOTPKey: make([]byte, 32)}, logger)
	must(t, err)
	mux := http.NewServeMux()
	authentication.Register(mux)
	New(f.s, authentication, logger).Register(mux)
	token := base64.RawURLEncoding.EncodeToString([]byte(strings.Repeat("d", 32)))
	hash := sha256.Sum256([]byte(token))
	exec(t, f.s, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2::uuid,now()+interval '1 hour')`, hash[:], f.reader)
	request := func(method, path string, csrf bool) *httptest.ResponseRecorder {
		initial := httptest.NewRequest("GET", "/api/v1/auth/context", nil)
		initial.AddCookie(&http.Cookie{Name: "ti_session", Value: token})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, initial)
		var context struct {
			CSRF string `json:"csrf_token"`
		}
		must(t, json.Unmarshal(response.Body.Bytes(), &context))
		r := httptest.NewRequest(method, path, strings.NewReader("{}"))
		r.AddCookie(&http.Cookie{Name: "ti_session", Value: token})
		for _, cookie := range response.Result().Cookies() {
			r.AddCookie(cookie)
		}
		if csrf {
			r.Header.Set("Origin", "http://workspace.test")
			r.Header.Set("X-CSRF-Token", context.CSRF)
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	if a.DownloadURL == nil {
		t.Fatal("missing scoped download URL")
	}
	base := strings.TrimSuffix(*a.DownloadURL, "/download")
	w := request("GET", *a.DownloadURL, false)
	if w.Code != 200 || !bytes.Equal(w.Body.Bytes(), []byte{'c', 'a', 'f', 0xe9}) {
		t.Fatal("original HTTP response", w.Code, w.Body.String())
	}
	disposition, params, err := mime.ParseMediaType(w.Header().Get("Content-Disposition"))
	must(t, err)
	if disposition != "attachment" || params["filename"] != "duplicate.csv" || w.Header().Get("Content-Type") != "application/octet-stream" || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal(w.Header())
	}
	if w = request("POST", base+"/download-requests", false); w.Code != 403 {
		t.Fatal("missing CSRF accepted", w.Code)
	}
	if w = request("POST", base+"/download-requests", true); w.Code != 200 {
		t.Fatal("prepare ready", w.Code, w.Body.String())
	}
	validStore := f.s.files
	f.s.WithFiles(interruptedFileStore{validStore})
	if w = request("GET", *a.DownloadURL, false); w.Code != 503 {
		t.Fatal("interrupted file read", w.Code)
	}
	f.s.WithFiles(validStore)
	state, err := f.s.DownloadStatus(ctx, f.reader, f.src.InboxID, m.ID, a.ID, false)
	must(t, err)
	if state.State != "ready" {
		t.Fatal("interrupted read detached valid original", state)
	}
	if w = request("GET", strings.Replace(*a.DownloadURL, m.ID, newID(), 1), false); w.Code != 404 {
		t.Fatal("foreign message", w.Code)
	}
	for _, input := range []struct {
		span   string
		status int
		body   []byte
	}{
		{"bytes=1-2", 206, []byte("af")}, {"bytes=99-100", 416, nil},
	} {
		r := httptest.NewRequest("GET", *a.DownloadURL, nil)
		r.AddCookie(&http.Cookie{Name: "ti_session", Value: token})
		r.Header.Set("Range", input.span)
		w = httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Code != input.status || w.Header().Get("Cache-Control") != "no-store" || (input.body != nil && !bytes.Equal(w.Body.Bytes(), input.body)) {
			t.Fatal("private Range response", w.Code, w.Header())
		}
	}
	exec(t, f.s, `UPDATE mail_attachments SET filename=$2 WHERE id=$1::uuid`, a.ID, "../../ação.csv\r\n")
	w = request("GET", *a.DownloadURL, false)
	_, params, err = mime.ParseMediaType(w.Header().Get("Content-Disposition"))
	must(t, err)
	if params["filename"] != "ação.csv" {
		t.Fatal("Unicode filename", w.Header())
	}
	r := httptest.NewRequest("GET", *a.DownloadURL, nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatal("anonymous download", w.Code)
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.reader)
	if w = request("GET", *a.DownloadURL, false); w.Code != 404 {
		t.Fatal("revoked download", w.Code)
	}
}
