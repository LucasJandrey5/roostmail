package mail

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"io/fs"
	"os"
	"roostmail/backend/db"
	"strings"
	"testing"
	"time"
)

func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func must(t *testing.T, e error) {
	t.Helper()
	if e != nil {
		t.Fatal(e)
	}
}
func exec(t *testing.T, s *Service, q string, args ...any) {
	t.Helper()
	_, e := s.db.Exec(context.Background(), q, args...)
	must(t, e)
}
func seedUser(t *testing.T, s *Service, role string) string {
	t.Helper()
	id := newID()
	exec(t, s, `INSERT INTO users(id,name,email,password_hash,role) VALUES($1::uuid,'Fixture',$2,'unused',$3)`, id, id+"@example.test", role)
	return id
}

type fixtureMessages struct {
	threads  []string
	messages map[string][]IncomingMessage
	folders  map[string]string
}
type fixture struct {
	s                         *Service
	f                         *fixtureMessages
	admin, reader, other, cid string
	src                       source
	goose                     *goose.Provider
}

func setup(t *testing.T) *fixture {
	t.Helper()
	url := os.Getenv("MAIL_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("MAIL_TEST_DATABASE_URL is required")
	}
	ctx := context.Background()
	root, e := pgxpool.New(ctx, url)
	must(t, e)
	schema := "mail_test_" + strings.ReplaceAll(newID(), "-", "")
	_, e = root.Exec(ctx, `CREATE SCHEMA `+schema)
	must(t, e)
	t.Cleanup(func() {
		_, e := root.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`)
		root.Close()
		if e != nil {
			t.Error(e)
		}
	})
	cfg, e := pgxpool.ParseConfig(url)
	must(t, e)
	cfg.ConnConfig.RuntimeParams["search_path"] = schema
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	must(t, e)
	t.Cleanup(pool.Close)
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	t.Cleanup(func() { _ = sqlDB.Close() })
	migrations, e := fs.Sub(db.Migrations, "migrations")
	must(t, e)
	migration, e := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations, goose.WithDisableGlobalRegistry(true))
	must(t, e)
	_, e = migration.Up(ctx)
	must(t, e)
	f := &fixture{s: NewService(pool, make([]byte, 32)), f: &fixtureMessages{messages: map[string][]IncomingMessage{}, folders: map[string]string{}}, goose: migration}
	f.admin = seedUser(t, f.s, "admin")
	f.reader = seedUser(t, f.s, "member")
	f.other = seedUser(t, f.s, "member")
	cid, inbox := newID(), newID()
	f.cid = cid
	exec(t, f.s, `INSERT INTO provider_connections(id,provider,name,credential,fingerprint) VALUES($1::uuid,'hostinger','Fixture',$2,'synthetic')`, cid, []byte("synthetic ciphertext"))
	exec(t, f.s, `INSERT INTO inboxes(id,name) VALUES($1::uuid,'Support')`, inbox)
	exec(t, f.s, `INSERT INTO inbox_addresses(inbox_id,address) VALUES($1::uuid,'support@example.test')`, inbox)
	exec(t, f.s, `INSERT INTO inbox_memberships(inbox_id,user_id) VALUES($1::uuid,$2::uuid),($1::uuid,$3::uuid)`, inbox, f.reader, f.other)
	f.src = source{ID: newID(), InboxID: inbox}
	exec(t, f.s, `INSERT INTO mail_sources(id,inbox_id,connection_id,provider,remote_inbox_id) VALUES($1::uuid,$2::uuid,$3::uuid,'hostinger','synthetic-mailbox')`, f.src.ID, inbox, cid)
	return f
}
func msg(at time.Time, direction string) IncomingMessage {
	return IncomingMessage{ID: newID(), Direction: direction, From: ptr("Sender <sender@example.test>"), To: []string{"support@example.test"}, Subject: ptr("Test conversation"), Text: ptr("Plain text preview"), HTML: ptr("<p>Test</p>"), ReceivedAt: at}
}
func (f *fixture) addThread(messages ...IncomingMessage) string {
	id := newID()
	f.f.threads = append(f.f.threads, id)
	f.f.folders[id] = "inbox"
	f.f.messages[id] = messages
	return id
}

func (f *fixture) put(t *testing.T, thread string, m IncomingMessage) {
	t.Helper()
	must(t, f.s.Ingest(context.Background(), f.src.ID, 1, 1, IncomingThread{ID: thread, Folder: "inbox"}, m))
}
func (f *fixture) importAll(t *testing.T) {
	t.Helper()
	for _, thread := range f.f.threads {
		for _, m := range f.f.messages[thread] {
			f.put(t, thread, m)
		}
	}
	exec(t, f.s, `UPDATE mail_sources SET history_state='complete',history_status='complete' WHERE id=$1::uuid`, f.src.ID)
}
func TestPostgresSharedReadIsolationAndPagination(t *testing.T) {
	f := setup(t)
	s := f.s
	ctx := context.Background()
	at := time.Now().Add(-time.Hour).Truncate(time.Microsecond)
	firstMessage := msg(at, "inbound")
	size := int64(128)
	attachmentID := newID()
	firstMessage.Attachments = []IncomingAttachment{{ID: attachmentID, Filename: ptr("receipt.pdf"), Size: &size}}
	remoteThread := f.addThread(firstMessage, msg(at.Add(time.Minute), "outbound"), msg(at.Add(2*time.Minute), "inbound"))
	f.addThread(msg(at, "outbound"))
	f.addThread(msg(at, "inbound"))
	f.importAll(t)
	status, e := s.Status(ctx, f.reader, f.src.InboxID)
	must(t, e)
	if status.HistoryState != "complete" || status.Receiving.State != "not_implemented" || status.Sending.State != "not_implemented" || status.UnreadThreads != 2 || status.Folders[1].TotalThreads != 2 {
		t.Fatalf("status: %+v", status)
	}
	if status.TotalMessages != 5 || status.UnreadMessages != 3 || status.ReceivedMessages != 3 || status.SentMessages != 2 {
		t.Fatalf("message counts: %+v", status)
	}
	threads, e := s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 1)
	must(t, e)
	if len(threads.Items) != 1 || threads.NextCursor == "" {
		t.Fatal("thread pagination")
	}
	thread := threads.Items[0].ID
	page, e := s.Messages(ctx, f.reader, f.src.InboxID, thread, "", 1)
	must(t, e)
	if page.ReadVersion != "0" || page.Items[0].IsRead || page.NextCursor == "" {
		t.Fatal("GET changed read state or lost pagination")
	}
	if !page.Thread.HasAttachments || len(page.Items[0].Attachments) != 1 || page.Items[0].Attachments[0].ID == attachmentID || !validID(page.Items[0].Attachments[0].ID) {
		t.Fatal("attachment metadata did not use scoped local IDs")
	}
	seen := true
	r, e := s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &seen, ExpectedVersion: "0", MessageIDs: []string{page.Items[0].ID}})
	must(t, e)
	if r.ReadVersion != "1" || r.Thread.UnreadMessageCount != 1 {
		t.Fatal("read result", r)
	}
	status, e = s.Status(ctx, f.reader, f.src.InboxID)
	must(t, e)
	if status.TotalMessages != 5 || status.UnreadMessages != 2 {
		t.Fatalf("shared unread message count: %+v", status)
	}
	otherStatus, e := s.Status(ctx, f.other, f.src.InboxID)
	must(t, e)
	if otherStatus.UnreadMessages != 2 {
		t.Fatal("unread message counts differ between readers")
	}
	_, e = s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &seen, ExpectedVersion: "0", MessageIDs: []string{page.Items[0].ID}})
	if !errors.Is(e, errConflict) {
		t.Fatal("stale write", e)
	}
	other, e := s.Messages(ctx, f.other, f.src.InboxID, thread, "", 1)
	must(t, e)
	if !other.Items[0].IsRead || other.ReadVersion != "1" {
		t.Fatal("shared read was not visible")
	}
	// Reading does not change list order or invalidate ordinary pagination.
	_, e = s.Threads(ctx, f.reader, f.src.InboxID, "inbox", threads.NextCursor, 1)
	must(t, e)
	_, e = s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &seen, ExpectedVersion: "1", MessageIDs: []string{page.Items[0].ID, newID()}})
	if !errors.Is(e, errNotFound) {
		t.Fatal("mixed IDs accepted", e)
	}
	// A late historical insert is outside the existing committed snapshot.
	f.put(t, remoteThread, msg(at.Add(-time.Minute), "inbound"))
	next, e := s.Messages(ctx, f.reader, f.src.InboxID, thread, page.NextCursor, 10)
	if !errors.Is(e, errCursor) {
		t.Fatal("limit scope", e)
	}
	next, e = s.Messages(ctx, f.reader, f.src.InboxID, thread, page.NextCursor, 1)
	must(t, e)
	if next.Items[0].Direction != "outbound" {
		t.Fatal("snapshot order")
	}
	_, e = s.Threads(ctx, f.reader, f.src.InboxID, "inbox", threads.NextCursor, 1)
	if !errors.Is(e, errStale) {
		t.Fatal("list revision", e)
	}
	r, e = s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &seen, ExpectedVersion: "1", SnapshotToken: page.SnapshotToken})
	must(t, e)
	if r.Thread.UnreadMessageCount != 1 {
		t.Fatal("snapshot read touched late arrival")
	}
	outsider := seedUser(t, s, "member")
	_, e = s.Messages(ctx, outsider, f.src.InboxID, thread, "", 1)
	if !errors.Is(e, errNotFound) {
		t.Fatal("foreign inbox exposed", e)
	}
	exec(t, s, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, f.src.InboxID)
	_, e = s.Status(ctx, f.reader, f.src.InboxID)
	if !errors.Is(e, errNotFound) {
		t.Fatal("inactive member access")
	}
	_, e = s.Messages(ctx, f.admin, f.src.InboxID, thread, "", 1)
	must(t, e)
	exec(t, s, `UPDATE inboxes SET active=true WHERE id=$1::uuid`, f.src.InboxID)
	exec(t, s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.reader)
	_, e = s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &seen, ExpectedVersion: "2", MessageIDs: []string{page.Items[0].ID}})
	if !errors.Is(e, errNotFound) {
		t.Fatal("revoked read", e)
	}
}
func TestMetadataContractBounds(t *testing.T) {
	valid := msg(time.Now(), "inbound")
	if _, _, _, e := prepare(valid); e != nil {
		t.Fatal(e)
	}
	cases := []IncomingMessage{valid, valid, valid, valid}
	cases[0].From = ptr(strings.Repeat("a", 2049))
	cases[1].MessageID = ptr(strings.Repeat("a", 2049))
	cases[2].To = []string{strings.Repeat("a", 2049)}
	huge := int64(9007199254740992)
	cases[3].Attachments = []IncomingAttachment{{ID: newID(), Size: &huge}}
	for _, m := range cases {
		if _, _, _, e := prepare(m); e == nil {
			t.Fatal("metadata exceeds the public contract")
		}
	}
}

func TestPostgresIngestDeduplicationAndGenerationFence(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	m := msg(time.Now(), "inbound")
	thread := IncomingThread{ID: "provider-thread", Folder: "inbox"}
	m.ID = "provider-message"
	start := make(chan struct{})
	results := make(chan error, 2)
	for range 2 {
		go func() { <-start; results <- f.s.Ingest(ctx, f.src.ID, 1, 1, thread, m) }()
	}
	close(start)
	for range 2 {
		must(t, <-results)
	}
	var count int
	must(t, f.s.db.QueryRow(ctx, `SELECT count(*) FROM mail_messages`).Scan(&count))
	if count != 1 {
		t.Fatal("history/event overlap duplicated content", count)
	}
	exec(t, f.s, `UPDATE mail_sources SET history_state='complete',history_status='complete',receiving_status='failed',receiving_error_code='receiver_unavailable',sending_status='not_implemented' WHERE id=$1::uuid`, f.src.ID)
	status, e := f.s.Status(ctx, f.reader, f.src.InboxID)
	must(t, e)
	if status.History.State != "complete" || status.Receiving.State != "failed" || status.Sending.State != "not_implemented" || status.Connection.State != "connected" {
		t.Fatal("status conflated lanes", status)
	}
	exec(t, f.s, `UPDATE provider_connections SET generation=generation+1,credential=NULL,fingerprint=NULL,status='disconnected' WHERE id=$1::uuid`, f.cid)
	if e = f.s.Ingest(ctx, f.src.ID, 1, 1, thread, msg(time.Now(), "inbound")); !errors.Is(e, errSource) {
		t.Fatal("stale worker persisted", e)
	}
	status, e = f.s.Status(ctx, f.admin, f.src.InboxID)
	must(t, e)
	if status.Connection.State != "disconnected" || status.HistoryState != "complete" || status.Receiving.State != "paused" || status.Sending.State != "not_implemented" {
		t.Fatal("disconnect lost history or claimed readiness", status)
	}
}
func TestPostgresMigrationBaselineRebuild(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	_, e := f.goose.DownTo(ctx, 0)
	must(t, e)
	_, e = f.goose.Up(ctx)
	must(t, e)
	_, e = f.goose.Up(ctx)
	must(t, e)
	var count int
	must(t, f.s.db.QueryRow(ctx, `SELECT count(*) FROM mail_sources`).Scan(&count))
	if count != 0 {
		t.Fatal("new baseline seeded imported data")
	}
}
func TestMIMEParsingIsProviderNeutralAndBounded(t *testing.T) {
	raw := []byte("From: Sender <sender@example.test>\r\nTo: support@example.test\r\nSubject: A message\r\nMessage-ID: <one@example.test>\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nHello")
	thread, message, e := ParseMIME(raw, time.Now(), "inbox")
	must(t, e)
	if message.Text == nil || *message.Text != "Hello" || message.Direction != "inbound" || thread.ID == "" {
		t.Fatal("lost MIME data")
	}
	if _, _, e = ParseMIME(make([]byte, maxOriginalBytes+1), time.Now(), "inbox"); e == nil {
		t.Fatal("unbounded original accepted")
	}
}
