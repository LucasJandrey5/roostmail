package providers

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailfiles"
	"strings"
	"testing"
	"time"
)

func TestHostingerRawCaptureConvertsAfterRestartWithoutProvider(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	rawDir := t.TempDir()
	store, e := mailfiles.Open(rawDir, 2<<30, 0)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { store.Close() })
	s.files = store
	raw := "From: Sender <sender@example.test>\r\nTo: support@example.test\r\nSubject: Large original\r\nMessage-ID: <large@example.test>\r\nContent-Type: multipart/mixed; boundary=fixture\r\n\r\n--fixture\r\nContent-Type: text/plain\r\n\r\nReadable body\r\n--fixture\r\nContent-Type: application/octet-stream\r\nContent-Disposition: attachment; filename=large.bin\r\nContent-Transfer-Encoding: base64\r\n\r\n" + strings.Repeat("A", 26<<20) + "\r\n--fixture--\r\n"
	f.messages["ACone/INBOX"][1] = raw
	hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	if _, err := s.ProcessHostingerOne(ctx, "history", ""); err != nil {
		t.Fatal(err)
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_raw_sources WHERE state='pending' AND file_size>26214400`) != 1 || countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 0 {
		t.Fatal("capture and conversion were not independent")
	}
	// Simulate retained bytes rejected by an older parser, then lose all remote access.
	if _, err := s.db.Exec(ctx, `UPDATE mail_raw_sources SET state='failed',parser_version=1,error_code='mime_parts'`); err != nil {
		t.Fatal(err)
	}
	f.revoked = true
	restarted := *s
	runHostinger(t, &restarted, "content")
	if countSQL(t, s, `SELECT count(*) FROM mail_messages WHERE content_state='available' AND text_body LIKE '%Readable body%'`) != 1 || countSQL(t, s, `SELECT count(*) FROM mail_raw_sources WHERE state='complete' AND message_id IS NOT NULL`) != 1 {
		t.Fatal("saved original did not recover locally")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_attachments WHERE file_key IS NOT NULL`) != 1 || countSQL(t, s, `SELECT count(*) FROM mail_capture_items WHERE message_id IS NULL`) != 0 {
		t.Fatal("original files or atomic link missing")
	}

	var rawObject, attachment mailfiles.Object
	if err := s.db.QueryRow(ctx, `SELECT file_key,digest,file_size FROM mail_raw_sources`).Scan(&rawObject.Key, &rawObject.SHA256, &rawObject.Size); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(filepath.Join(rawDir, rawObject.Key+".blob"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := mail.NewService(s.db, s.key).WithFiles(s.files).CleanupFiles(ctx); err != nil {
		t.Fatal(err)
	}
	if !s.files.Exists(rawObject) {
		t.Fatal("cleanup removed retained original")
	}
	// Restore the private object into a clean volume and verify the saved reference.
	restored := t.TempDir()
	src, err := os.Open(filepath.Join(rawDir, rawObject.Key+".blob"))
	if err != nil {
		t.Fatal(err)
	}
	dst, err := os.Create(filepath.Join(restored, rawObject.Key+".blob"))
	if err != nil {
		src.Close()
		t.Fatal(err)
	}
	_, err = io.Copy(dst, src)
	src.Close()
	dst.Close()
	if err != nil {
		t.Fatal(err)
	}
	restoredStore, err := mailfiles.Open(restored, 2<<30, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer restoredStore.Close()
	verified, err := restoredStore.ReadLimit(ctx, rawObject, mailfiles.MaxRawBytes)
	if err != nil {
		t.Fatal("restored raw invalid", err)
	}
	verified.Close()
	if err = s.db.QueryRow(ctx, `SELECT file_key,file_sha256,file_size FROM mail_attachments`).Scan(&attachment.Key, &attachment.SHA256, &attachment.Size); err != nil {
		t.Fatal(err)
	}
	if err = s.files.Delete(attachment.Key); err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(ctx, `INSERT INTO mail_attachment_preview_jobs(message_id) SELECT id FROM mail_messages ON CONFLICT(message_id) DO UPDATE SET attempts=0,due_at=now()`); err != nil {
		t.Fatal(err)
	}
	if worked, err := restarted.ProcessAttachmentPreview(ctx); !worked || err != nil {
		t.Fatal("large attachment recovery failed without provider", worked, err)
	}
	if err = s.db.QueryRow(ctx, `SELECT file_key,file_sha256,file_size FROM mail_attachments`).Scan(&attachment.Key, &attachment.SHA256, &attachment.Size); err != nil || !s.files.Exists(attachment) {
		t.Fatal("saved raw did not restore attachment", err)
	}

}

func TestHostingerRawCapAndInvalidMIMERemainVisible(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	s.rawLimit = 25 << 20
	f.messages["ACone/INBOX"][1] = strings.Repeat("x", (25<<20)+1)
	f.messages["ACone/INBOX"][2] = hostingerRaw(2) + "\x00"
	hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	finishHistory(t, s)
	if countSQL(t, s, `SELECT count(*) FROM mail_capture_items WHERE message_id IS NULL AND state='unavailable'`) != 2 {
		t.Fatal("raw or MIME failure hidden")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_raw_sources WHERE state='failed'`) != 1 {
		t.Fatal("invalid MIME original not retained")
	}
	var key string
	if err := s.db.QueryRow(ctx, `SELECT file_key FROM mail_raw_sources`).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if key == "" {
		t.Fatal("no retained raw object")
	}
}

func TestHostingerLargeBodyRetainsCanonicalEnvelopeAndOriginal(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	f.messages["ACone/INBOX"][1] = hostingerRaw(1) + strings.Repeat("x", 9<<20)
	hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	finishHistory(t, s)
	if countSQL(t, s, `SELECT count(*) FROM mail_messages WHERE content_state='unavailable' AND content_error_code='mail_content_too_large' AND metadata->>'subject'='Message 1'`) != 1 {
		t.Fatal("large rendered body hid the envelope")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_raw_sources WHERE file_size>8388608 AND message_id IS NOT NULL`) != 1 || countSQL(t, s, `SELECT count(*) FROM mail_capture_items WHERE message_id IS NULL`) != 0 {
		t.Fatal("raw retention or canonical link missing")
	}
}

func TestHostingerRawRedownloadRepairsSameSizeCorruption(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	dir := t.TempDir()
	store, err := mailfiles.Open(dir, 2<<30, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s.files = store
	f.messages["ACone/INBOX"][1] = hostingerRaw(1)
	hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	finishHistory(t, s)
	var original mailfiles.Object
	if err = s.db.QueryRow(ctx, `SELECT file_key,digest,file_size FROM mail_raw_sources`).Scan(&original.Key, &original.SHA256, &original.Size); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, original.Key+".blob"), []byte(strings.Repeat("x", int(original.Size))), 0600); err != nil {
		t.Fatal(err)
	}
	for n := 0; n < 5; n++ {
		runHostinger(t, s, "receiving")
	}
	var repaired mailfiles.Object
	if err = s.db.QueryRow(ctx, `SELECT file_key,digest,file_size FROM mail_raw_sources`).Scan(&repaired.Key, &repaired.SHA256, &repaired.Size); err != nil {
		t.Fatal(err)
	}
	if repaired.Key == original.Key || repaired.SHA256 != original.SHA256 || countSQL(t, s, `SELECT count(*) FROM mail_raw_sources`) != 1 || countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 1 {
		t.Fatal("corruption repair changed identity or retained a bad reference")
	}
	verified, err := store.ReadLimit(ctx, repaired, mailfiles.MaxRawBytes)
	if err != nil {
		t.Fatal(err)
	}
	verified.Close()
}
