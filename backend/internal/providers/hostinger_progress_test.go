package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailfiles"
)

type historyTransport func(*http.Request) (*http.Response, error)

func (f historyTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func finishHistory(t *testing.T, s *Service) {
	t.Helper()
	for n := 0; n < 100; n++ {
		runHostinger(t, s, "history")
		if countSQL(t, s, `SELECT count(*) FROM mail_sources WHERE history_status='complete'`) == 1 {
			return
		}
	}
	t.Fatal("history did not converge")
}
func TestHostingerPartialConvergenceAndIndependentContentRecovery(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	f.messages["ACone/INBOX"][1] = hostingerRaw(1)
	f.messages["ACone/INBOX"][2] = hostingerRaw(2) + "\x00"
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	finishHistory(t, s)
	summary, e := s.HostingerSummary(ctx, c.ID)
	if e != nil {
		t.Fatal(e)
	}
	p := summary.Mailboxes[0].Progress
	if p.Phase != "partial" || p.Coverage != "partial" || p.Stored != 1 || p.Exceptions != 1 {
		t.Fatal("partial result", p)
	}
	if countSQL(t, s, `SELECT attempts FROM hostinger_message_errors WHERE active`) != 1 {
		t.Fatal("full scans retried deterministic parse")
	}
	for n := 0; n < 10; n++ {
		runHostinger(t, s, "receiving")
	}
	summary, e = s.HostingerSummary(ctx, c.ID)
	if e != nil || summary.Mailboxes[0].Receiving != "ready" {
		t.Fatal("recent receiving mislabeled stale", summary, e)
	}
	if _, e = s.db.Exec(ctx, `UPDATE hostinger_message_errors SET retry_at=now()`); e != nil {
		t.Fatal(e)
	}
	runHostinger(t, s, "content")
	if countSQL(t, s, `SELECT attempts FROM hostinger_message_errors WHERE active`) != 2 {
		t.Fatal("independent retry missing")
	}
	if countSQL(t, s, `SELECT count(*) FROM hostinger_message_errors WHERE active AND retry_at>now()+interval '90 seconds'`) != 1 {
		t.Fatal("retry backoff missing")
	}
	f.messages["ACone/INBOX"][2] = hostingerRaw(2)
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_message_errors SET retry_at=now()`)
	runHostinger(t, s, "content")
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 2 || countSQL(t, s, `SELECT count(*) FROM hostinger_message_errors WHERE active`) != 0 {
		t.Fatal("item recovery failed")
	}
	finishHistory(t, s)
	status, e := mail.NewService(s.db, s.key).Status(ctx, admin, b.InboxID)
	if e != nil || status.Hostinger.Progress.Coverage != "complete" || status.Hostinger.Progress.Phase != "complete" {
		t.Fatal("recovered coverage", status, e)
	}
}

func TestHostingerHistoryRetryStatusAndUnchangedFastPath(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for n := int64(1); n <= 4; n++ {
		f.messages["ACone/INBOX"][n] = hostingerRaw(n)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	fail := true
	s.hostinger.HTTP.Transport = historyTransport(func(r *http.Request) (*http.Response, error) {
		if fail && strings.HasSuffix(r.URL.Path, "/source") {
			return &http.Response{StatusCode: 503, Header: http.Header{}, Body: io.NopCloser(strings.NewReader("private upstream error"))}, nil
		}
		return f.RoundTrip(r)
	})
	if worked, e := s.ProcessHostingerOne(ctx, "history", ""); !worked || e == nil {
		t.Fatal("expected transient failure", worked, e)
	}
	summary, e := s.HostingerSummary(ctx, c.ID)
	if e != nil {
		t.Fatal(e)
	}
	p := summary.Mailboxes[0].Progress
	if p.Phase != "retrying" || p.RetryAt == nil || p.HTTPStatus != 503 || p.LastError != "provider_response" {
		t.Fatal("retry facts", p)
	}
	fail = false
	runHostinger(t, s, "history")
	summary, e = s.HostingerSummary(ctx, c.ID)
	if e != nil {
		t.Fatal(e)
	}
	if summary.Mailboxes[0].History != "running" || summary.Mailboxes[0].Progress.Phase != "running" {
		t.Fatal("stale failed stage", summary)
	}
	status, e := mail.NewService(s.db, s.key).Status(ctx, admin, b.InboxID)
	if e != nil || status.History.State != "running" || status.History.ErrorCode != "" {
		t.Fatal("inbox projection disagrees", status, e)
	}
	for countSQL(t, s, `SELECT count(*) FROM mail_messages`) < 4 {
		runHostinger(t, s, "history")
	}
	var before time.Time
	if e = s.db.QueryRow(ctx, `SELECT max(updated_at) FROM mail_messages`).Scan(&before); e != nil {
		t.Fatal(e)
	}
	finishHistory(t, s)
	var after time.Time
	if e = s.db.QueryRow(ctx, `SELECT max(updated_at) FROM mail_messages`).Scan(&after); e != nil {
		t.Fatal(e)
	}
	if !before.Equal(after) {
		t.Fatal("identical raw content repeated canonical writes")
	}
	// Incomplete local content must bypass the cache and repair normally.
	_, _ = s.db.Exec(ctx, `UPDATE mail_messages SET content_state='unavailable',text_body=NULL`)
	for n := 0; n < 10; n++ {
		runHostinger(t, s, "receiving")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages WHERE content_state='available' AND text_body IS NOT NULL`) != 4 {
		t.Fatal("cache prevented body repair")
	}
}

func TestHostingerExceptionsDisappearAndParserVersionInvalidatesFailure(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	f.messages["ACone/INBOX"][1] = hostingerRaw(1) + "\x00"
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	finishHistory(t, s)
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_message_errors SET parser_version=0,retry_at=now()+interval '1 day'`)
	runHostinger(t, s, "content")
	if countSQL(t, s, `SELECT count(*) FROM hostinger_message_errors WHERE active AND parser_version=$1 AND attempts=1`, hostingerParserVersion) != 1 {
		t.Fatal("parser upgrade not retried")
	}
	delete(f.messages["ACone/INBOX"], 1)
	finishHistory(t, s)
	summary, e := s.HostingerSummary(ctx, c.ID)
	if e != nil || summary.Mailboxes[0].Progress.Exceptions != 0 || summary.Mailboxes[0].Progress.Coverage != "complete" {
		t.Fatal("deleted remote exception remained active", summary, e)
	}
	// Historical rows from another generation must never count as current errors.
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_message_errors SET active=true,generation=generation+100`)
	summary, e = s.HostingerSummary(ctx, c.ID)
	if e != nil || summary.Mailboxes[0].Progress.Exceptions != 0 {
		t.Fatal("old generation error leaked", summary, e)
	}
}

func TestHostingerVerifiedCacheRepairsMissingOriginalFiles(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	store, e := mailfiles.Open(t.TempDir(), 100<<20, 0)
	if e != nil {
		t.Fatal(e)
	}
	defer store.Close()
	s.WithFiles(store)
	raw := "From: sender@example.test\r\nTo: support@example.test\r\nDate: Fri, 04 Dec 2026 12:00:00 +0000\r\nMessage-ID: <attachment@example.test>\r\nContent-Type: multipart/mixed; boundary=sample\r\n\r\n--sample\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nBody\r\n--sample\r\nContent-Type: text/csv\r\nContent-Disposition: attachment; filename=sample.csv\r\n\r\na,b\r\n1,2\r\n--sample--\r\n"
	f.messages["ACone/INBOX"][1] = raw
	hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	finishHistory(t, s)
	var object mailfiles.Object
	if e = s.db.QueryRow(ctx, `SELECT file_key,file_sha256,file_size FROM mail_attachments LIMIT 1`).Scan(&object.Key, &object.SHA256, &object.Size); e != nil {
		t.Fatal(e)
	}
	if !store.Exists(object) {
		t.Fatal("original missing after import")
	}
	if e = store.Delete(object.Key); e != nil {
		t.Fatal(e)
	}
	for n := 0; n < 8; n++ {
		runHostinger(t, s, "receiving")
	}
	previousHash := object.SHA256
	if e = s.db.QueryRow(ctx, `SELECT file_key,file_sha256,file_size FROM mail_attachments LIMIT 1`).Scan(&object.Key, &object.SHA256, &object.Size); e != nil {
		t.Fatal(e)
	}
	if !store.Exists(object) || object.SHA256 != previousHash {
		t.Fatal("verified-content cache prevented missing-original recovery")
	}
	// Metadata-only originals must also retain the original recovery path.
	_, _ = s.db.Exec(ctx, `UPDATE mail_attachments SET file_key=NULL,file_sha256=NULL,file_size=NULL,file_error='storage_unavailable'`)
	for n := 0; n < 8; n++ {
		runHostinger(t, s, "receiving")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_attachments WHERE file_key IS NOT NULL AND file_error=''`) != 1 {
		t.Fatal("metadata-only original not recovered")
	}
}

func TestHostingerContentRetryFencesChangedSourceGeneration(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	f.messages["ACone/INBOX"][1] = hostingerRaw(1) + "\x00"
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	finishHistory(t, s)
	b := sourceFor(t, s, c.ID)
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_message_errors SET retry_at=now()`)
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now() WHERE kind='content'`)
	s.hostinger.HTTP.Transport = historyTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/source") {
			_, err := s.db.Exec(ctx, `UPDATE mail_sources SET generation=generation+1 WHERE id=$1::uuid`, b.SourceID)
			if err != nil {
				return nil, err
			}
		}
		return f.RoundTrip(r)
	})
	_, err := s.ProcessHostingerOne(ctx, "content", "")
	if err == nil || safeCode(err) != "provider_connection_changed" {
		t.Fatal("stale content retry accepted", err)
	}
	if countSQL(t, s, `SELECT attempts FROM hostinger_message_errors`) != 1 || countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 0 {
		t.Fatal("stale retry mutated content or failure state")
	}
}

func TestHostingerWaitingAndPausedKeepAvailableMail(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for n := int64(1); n <= 4; n++ {
		f.messages["ACone/INBOX"][n] = hostingerRaw(n)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	runHostinger(t, s, "history")
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_mailboxes SET history_progress_at=now()-interval '4 minutes'`)
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET lease_until=NULL WHERE kind='history'`)
	summary, e := s.HostingerSummary(ctx, c.ID)
	if e != nil || summary.Mailboxes[0].Progress.Phase != "waiting" || summary.Mailboxes[0].Progress.Stored != 2 {
		t.Fatal("waiting work lost coverage", summary, e)
	}
	_, _ = s.db.Exec(ctx, `UPDATE provider_connections SET status='disconnected' WHERE id=$1::uuid`, c.ID)
	summary, e = s.HostingerSummary(ctx, c.ID)
	if e != nil || summary.Mailboxes[0].Progress.Phase != "paused" || summary.Mailboxes[0].Progress.Stored != 2 {
		t.Fatal("paused connection hid retained mail", summary, e)
	}
}
