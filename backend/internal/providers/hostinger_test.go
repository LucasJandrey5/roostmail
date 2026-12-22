package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailfiles"
	"roostmail/backend/internal/platform/secretbox"
)

type hostingerFixture struct {
	mu                          sync.Mutex
	boxes                       map[string][]host.Mailbox
	messages                    map[string]map[int64]string
	hooks                       map[string]host.Webhook
	revoked                     bool
	lastSend                    host.Send
	sendMode                    string
	sends, creates, regenerates int
}

func (f *hostingerFixture) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Host != "api.mail.hostinger.com" || r.Header.Get("Content-Type") != "application/json" {
		return nil, errors.New("unexpected transport")
	}
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	status := 200
	var value any
	path := strings.TrimPrefix(r.URL.Path, "/api/v1")
	if f.revoked {
		status = 401
	} else if path == "/me" {
		value = map[string]any{"data": host.Account{OrderID: "OR" + token, Mailboxes: f.boxes[token]}}
	} else {
		parts := strings.Split(strings.Trim(path, "/"), "/")
		if len(parts) < 3 {
			return nil, errors.New("unexpected route")
		}
		remote := parts[1]
		switch parts[2] {
		case "folders":
			if len(parts) == 3 {
				fs := []host.Folder{}
				keys := []string{}
				for k := range f.messages {
					if strings.HasPrefix(k, remote+"/") {
						keys = append(keys, strings.TrimPrefix(k, remote+"/"))
					}
				}
				sort.Strings(keys)
				for _, k := range keys {
					fs = append(fs, host.Folder{Path: k, MessageCount: int64(len(f.messages[remote+"/"+k]))})
				}
				value = host.Page[host.Folder]{Data: fs, Pagination: host.Pagination{Page: 1, TotalPages: 1}}
			} else if len(parts) == 5 || len(parts) == 6 && parts[5] == "search" {
				folder := parts[3]
				msgs := f.messages[remote+"/"+folder]
				ids := []int64{}
				low, high := int64(1), int64(1<<62)
				ascending := len(parts) == 6
				if ascending {
					var query map[string]string
					if r.Method != "POST" || r.URL.Query().Get("sort") != "uid" {
						return nil, errors.New("unexpected UID search")
					}
					if e := json.NewDecoder(r.Body).Decode(&query); e != nil {
						return nil, e
					}
					if _, e := fmt.Sscanf(query["uid"], "%d:%d", &low, &high); e != nil {
						return nil, e
					}
				}
				for uid := range msgs {
					if uid >= low && uid <= high {
						ids = append(ids, uid)
					}
				}
				sort.Slice(ids, func(i, j int) bool {
					if ascending {
						return ids[i] < ids[j]
					}
					return ids[i] > ids[j]
				})
				page, _ := strconv.Atoi(r.URL.Query().Get("page"))
				pageSize, _ := strconv.Atoi(r.URL.Query().Get("perPage"))
				if pageSize < 1 || pageSize > 100 {
					return nil, errors.New("invalid page size")
				}
				items := []host.Message{}
				for i := (page - 1) * pageSize; i < len(ids) && i < page*pageSize; i++ {
					items = append(items, host.Message{UID: ids[i], Path: folder, Date: time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)})
				}
				value = host.Page[host.Message]{Data: items, Pagination: host.Pagination{Page: page, PerPage: pageSize, Total: len(ids), TotalPages: (len(ids) + pageSize - 1) / pageSize}}
			} else if len(parts) == 7 && parts[6] == "source" {
				uid, _ := strconv.ParseInt(parts[5], 10, 64)
				raw, ok := f.messages[remote+"/"+parts[3]][uid]
				if !ok {
					status = 404
				} else {
					return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(raw))}, nil
				}
			} else {
				return nil, fmt.Errorf("unexpected folder route %s", path)
			}
		case "webhooks":
			if len(parts) == 3 && r.Method == "GET" {
				items := []host.Webhook{}
				for _, h := range f.hooks {
					if h.AccountID == remote {
						h.Secret = ""
						items = append(items, h)
					}
				}
				value = host.Page[host.Webhook]{Data: items, Pagination: host.Pagination{Page: 1, TotalPages: 1}}
			} else if len(parts) == 3 && r.Method == "POST" {
				var w host.Webhook
				_ = json.NewDecoder(r.Body).Decode(&w)
				w.ID = id()
				w.AccountID = remote
				w.Secret = "callback-" + w.ID
				f.hooks[w.ID] = w
				f.creates++
				status = 201
				value = map[string]any{"data": w}
			} else if len(parts) == 5 && parts[4] == "test" {
				value = map[string]any{"data": map[string]any{"success": true, "httpStatus": 204}}
			} else if len(parts) == 5 && parts[4] == "regenerate-secret" {
				w := f.hooks[parts[3]]
				w.Secret = "regenerated-" + id()
				f.hooks[w.ID] = w
				f.regenerates++
				value = map[string]any{"data": w}
			} else if len(parts) == 4 && r.Method == "DELETE" {
				delete(f.hooks, parts[3])
				status = 204
			} else if len(parts) == 4 && r.Method == "PATCH" {
				w := f.hooks[parts[3]]
				var patch struct {
					Status string `json:"status"`
					URL    string `json:"url"`
				}
				_ = json.NewDecoder(r.Body).Decode(&patch)
				w.Status = patch.Status
				if patch.URL != "" {
					w.URL = patch.URL
				}
				f.hooks[w.ID] = w
				value = map[string]any{"data": w}
			} else {
				return nil, fmt.Errorf("unexpected webhook route %s", path)
			}
		case "send":
			if e := json.NewDecoder(r.Body).Decode(&f.lastSend); e != nil {
				return nil, e
			}
			f.sends++
			status = 204
			switch f.sendMode {
			case "timeout":
				return nil, context.DeadlineExceeded
			case "server":
				status = 504
			case "forbidden":
				status = 403
			case "malformed":
				status = 200
			}
		default:
			return nil, fmt.Errorf("unexpected route %s", path)
		}
	}
	b, _ := json.Marshal(value)
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(string(b)))}, nil
}
func hostingerSetup(t *testing.T) (*Service, *hostingerFixture, string) {
	s, _, admin := fixture(t)
	f := &hostingerFixture{boxes: map[string][]host.Mailbox{"one": {{ResourceID: "ACone", Address: "support@example.test"}}, "two": {{ResourceID: "ACtwo", Address: "second@example.test"}}}, messages: map[string]map[int64]string{"ACone/INBOX": {}, "ACtwo/INBOX": {}}, hooks: map[string]host.Webhook{}}
	store, e := mailfiles.Open(t.TempDir(), 2<<30, 0)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { store.Close() })
	s.files = store
	s.hostinger = host.New(nil)
	s.hostinger.HTTP.Transport = f
	s.validators[Hostinger] = s.hostinger
	return s, f, admin
}
func hostingerRaw(uid int64) string {
	return fmt.Sprintf("From: Sender <sender@example.test>\r\nTo: support@example.test\r\nBcc: hidden@example.test\r\nDate: Fri, 04 Dec 2026 12:00:00 +0000\r\nMessage-ID: <message-%d@example.test>\r\nSubject: Message %d\r\nContent-Type: text/plain; charset=utf-8\r\n\r\nBody %d", uid, uid, uid)
}
func runHostinger(t *testing.T, s *Service, kind string) {
	t.Helper()
	ctx := context.Background()
	_, e := s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now() WHERE kind=$1`, kind)
	if e != nil {
		t.Fatal(e)
	}
	for n := countSQL(t, s, `SELECT count(*) FROM hostinger_jobs WHERE kind=$1`, kind); n > 0; n-- {
		_, e = s.ProcessHostingerOne(ctx, kind, "https://mail.example.com")
		if e != nil {
			t.Fatal(kind, e)
		}
	}
	if kind == "history" || kind == "receiving" {
		runHostinger(t, s, "content")
		runHostinger(t, s, "content")
	}
	if kind == "content" {
		for n := 0; n < 2 && countSQL(t, s, `SELECT count(*) FROM mail_raw_sources WHERE state='pending'`) > 0; n++ {
			_, e = s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now() WHERE kind='content'`)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = s.ProcessHostingerOne(ctx, "content", ""); e != nil {
				t.Fatal(e)
			}
		}
	}
}
func hostingerConnection(t *testing.T, s *Service, actor, token string) Connection {
	t.Helper()
	c, e := s.SaveConnection(context.Background(), actor, "", Hostinger, "", token)
	if e != nil {
		t.Fatal(e)
	}
	return c
}
func sourceFor(t *testing.T, s *Service, cid string) Binding {
	t.Helper()
	var b Binding
	e := s.db.QueryRow(context.Background(), `SELECT id::text,inbox_id::text FROM mail_sources WHERE connection_id=$1::uuid`, cid).Scan(&b.SourceID, &b.InboxID)
	if e != nil {
		t.Fatal(e)
	}
	return b
}
func countSQL(t *testing.T, s *Service, q string, args ...any) int {
	t.Helper()
	var n int
	if e := s.db.QueryRow(context.Background(), q, args...).Scan(&n); e != nil {
		t.Fatal(e)
	}
	return n
}

func TestHostingerDiscoveryIndependentPreservesSettingsAndConflicts(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	var inbox string
	if e := s.db.QueryRow(ctx, `INSERT INTO inboxes(name,active) VALUES('Existing name',false) RETURNING id::text`).Scan(&inbox); e != nil {
		t.Fatal(e)
	}
	member := seed(t, s, "member")
	for _, q := range []string{`INSERT INTO inbox_addresses(inbox_id,address) VALUES($1::uuid,'support@example.test')`, `INSERT INTO inbox_memberships(inbox_id,user_id,can_send) VALUES($1::uuid,$2::uuid,false)`} {
		var e error
		if strings.Contains(q, "memberships") {
			_, e = s.db.Exec(ctx, q, inbox, member)
		} else {
			_, e = s.db.Exec(ctx, q, inbox)
		}
		if e != nil {
			t.Fatal(e)
		}
	}
	one := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	runHostinger(t, s, "discovery")
	if one.Name != "Hostinger" || countSQL(t, s, `SELECT count(*) FROM mail_sources`) != 1 {
		t.Fatal("discovery duplicated")
	}
	if countSQL(t, s, `SELECT count(*) FROM inboxes WHERE id=$1::uuid AND name='Existing name' AND NOT active`, inbox) != 1 || countSQL(t, s, `SELECT count(*) FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid AND NOT can_send`, inbox, member) != 1 {
		t.Fatal("local settings changed")
	}
	// Same remote UID in an independent connection does not need Resend.
	two := hostingerConnection(t, s, admin, "two")
	runHostinger(t, s, "discovery")
	if sourceFor(t, s, two.ID).InboxID == inbox {
		t.Fatal("connections merged")
	}
	f.boxes["three"] = []host.Mailbox{{ResourceID: "ACconflict", Address: "support@example.test"}, {ResourceID: "ACthree", Address: "other@example.test"}}
	three := hostingerConnection(t, s, admin, "three")
	runHostinger(t, s, "discovery")
	summary, e := s.HostingerSummary(ctx, three.ID)
	if e != nil || len(summary.Issues) != 1 || len(summary.Mailboxes) != 1 {
		t.Fatal("conflict stopped discovery", summary, e)
	}
	if countSQL(t, s, `SELECT count(*) FROM provider_connections WHERE provider='resend'`) != 0 {
		t.Fatal("unexpected dependency")
	}
	if _, e = s.SaveConnection(ctx, admin, one.ID, Hostinger, "", "two"); safeCode(e) != "provider_rotation_mismatch" {
		t.Fatal("order replacement allowed", e)
	}
}
func TestHostingerHistoryReceivingRestartAndIdentity(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for i := int64(1); i <= 125; i++ {
		f.messages["ACone/INBOX"][i] = hostingerRaw(i)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	for i := 0; i < 7; i++ {
		runHostinger(t, s, "history")
	}
	f.messages["ACone/INBOX"][126] = hostingerRaw(126)
	for i := 0; i < 14; i++ {
		runHostinger(t, s, "receiving")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages WHERE metadata->>'subject'='Message 126'`) != 1 {
		t.Fatal("live mail blocked behind history")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_sources WHERE history_status='complete'`) != 0 {
		t.Fatal("premature completion")
	}
	// Simulate a process replacement and an expired unfinished claim.
	s = &Service{db: s.db, key: s.key, hostinger: s.hostinger, validators: s.validators, files: s.files, rawLimit: s.rawLimit}
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET lease_token=gen_random_uuid(),lease_until=now()-interval '1 second' WHERE kind='history'`)
	for i := 0; i < 500; i++ {
		runHostinger(t, s, "history")
		if countSQL(t, s, `SELECT count(*) FROM mail_sources WHERE history_status='complete'`) == 1 {
			break
		}
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 126 || countSQL(t, s, `SELECT count(*) FROM mail_sources WHERE history_state='complete'`) != 1 {
		t.Fatal("history lost or duplicated messages")
	}
	// Reused UID with changed raw content must retain both messages.
	f.messages["ACone/INBOX"][126] = hostingerRaw(999)
	// The independent range scan is still reading the first 100 older UIDs.
	// Make the next periodic probe due without sleeping or discarding the cursor.
	tag, err := s.db.Exec(ctx, `UPDATE hostinger_jobs SET cursor=jsonb_set(cursor,'{probed_at}',to_jsonb(now()-interval '61 seconds'))
 WHERE source_id=$1 AND kind='receiving' AND cursor->>'range'='true'`, b.SourceID)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatal("expected ongoing UID catch-up", err)
	}
	for i := 0; i < 14; i++ {
		runHostinger(t, s, "receiving")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 127 {
		t.Fatal("UID reuse overwrote message")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages WHERE jsonb_array_length(metadata->'bcc')>0`) != 0 {
		t.Fatal("inbound BCC exposed")
	}
	status, e := mail.NewService(s.db, s.key).Status(ctx, admin, b.InboxID)
	if e != nil || status.Hostinger == nil || status.Hostinger.PollSeconds != 60 {
		t.Fatal("mail status", e)
	}
}

func TestHostingerWebhookOwnershipAuthenticationRecoveryAndRotation(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	unrelated := host.Webhook{ID: id(), AccountID: "ACone", Name: "Other application", URL: "https://other.example.com/callback", Secret: "unrelated"}
	f.hooks[unrelated.ID] = unrelated
	runHostinger(t, s, "webhook")
	runHostinger(t, s, "webhook")
	if f.creates != 1 || f.hooks[unrelated.ID].Secret != "unrelated" {
		t.Fatal("subscription duplication or takeover")
	}
	var owner string
	var encrypted []byte
	if e := s.db.QueryRow(ctx, `SELECT ownership_id::text,webhook_secret FROM hostinger_mailboxes WHERE source_id=$1::uuid`, b.SourceID).Scan(&owner, &encrypted); e != nil {
		t.Fatal(e)
	}
	secret, e := secretbox.Open(s.key, callbackPurpose(b.SourceID), encrypted)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = secretbox.Open(s.key, callbackPurpose(id()), encrypted); e == nil {
		t.Fatal("secret not purpose-bound")
	}
	handler := New(s, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/webhooks/hostinger/{sid}/{owner}", handler.hostingerCallback)
	send := func(auth, body string) int {
		r := httptest.NewRequest("POST", "/api/v1/webhooks/hostinger/"+b.SourceID+"/"+owner, strings.NewReader(body))
		r.Header.Set("Authorization", auth)
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w.Code
	}
	if send("Bearer wrong", `{}`) != 401 || send("Bearer "+secret, `bad`) != 400 || send("Bearer "+secret, strings.Repeat(" ", 65<<10)) != 413 {
		t.Fatal("invalid callback accepted")
	}
	listener, err := s.db.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = listener.Conn().Close(context.Background()); listener.Release() }()
	if _, err = listener.Exec(ctx, "LISTEN roostmail_hostinger_wake"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if send("Bearer "+secret, `{"arbitrary":"opaque, no assumed schema"}`) != 204 {
			t.Fatal("callback failed")
		}
	}
	if countSQL(t, s, `SELECT requested FROM hostinger_jobs WHERE source_id=$1::uuid AND kind='receiving'`, b.SourceID) != 3 {
		t.Fatal("callback work not durable")
	}
	wakeCtx, stopWake := context.WithTimeout(ctx, time.Second)
	defer stopWake()
	if _, err = listener.Conn().WaitForNotification(wakeCtx); err != nil {
		t.Fatal("committed callback did not wake worker", err)
	}
	next := []byte(strings.Repeat("n", 32))
	n, e := RotateMasterKey(ctx, s.db, s.key, next)
	if e != nil || n != 2 {
		t.Fatal("rotation", n, e)
	}
	s.key = next
	if send("Bearer "+secret, `{}`) != 204 {
		t.Fatal("rotation broke callback")
	}
	// Crash after remote create/secret loss: recover the same owned registration.
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_mailboxes SET webhook_secret=NULL WHERE source_id=$1::uuid`, b.SourceID)
	runHostinger(t, s, "webhook")
	if f.regenerates != 1 || f.creates != 1 || f.hooks[unrelated.ID].Secret != "unrelated" {
		t.Fatal("lost secret recovery")
	}
	if send("Bearer "+secret, `{}`) != 401 {
		t.Fatal("old secret accepted")
	}
	f.revoked = true
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now() WHERE kind='receiving'`)
	if _, e = s.ProcessHostingerOne(ctx, "receiving", ""); safeCode(e) != "provider_credentials" {
		t.Fatal("revocation", e)
	}
	if countSQL(t, s, `SELECT count(*) FROM provider_connections WHERE status='restricted'`) != 1 {
		t.Fatal("revoked credential remained ready")
	}
}

func TestHostingerOutgoingPermissionIdempotencyAndUncertainNoRetry(t *testing.T) {
	for _, mode := range []string{"", "timeout", "server", "forbidden", "malformed"} {
		t.Run(mode, func(t *testing.T) {
			s, f, admin := hostingerSetup(t)
			ctx := context.Background()
			c := hostingerConnection(t, s, admin, "one")
			runHostinger(t, s, "discovery")
			b := sourceFor(t, s, c.ID)
			m := mail.NewService(s.db, s.key)
			reader := seed(t, s, "member")
			_, e := s.db.Exec(ctx, `INSERT INTO inbox_memberships(inbox_id,user_id,can_send) VALUES($1::uuid,$2::uuid,false)`, b.InboxID, reader)
			if e != nil {
				t.Fatal(e)
			}
			in := mail.OutgoingInput{RequestID: id(), To: []string{"recipient@example.test"}, Subject: "Test", Text: "Body"}
			if _, e = m.QueueOutgoing(ctx, reader, b.InboxID, in); e == nil {
				t.Fatal("read-only send accepted")
			}
			_, _ = s.db.Exec(ctx, `UPDATE inbox_memberships SET can_send=true WHERE user_id=$1::uuid`, reader)
			revoked, e := m.QueueOutgoing(ctx, reader, b.InboxID, in)
			if e != nil {
				t.Fatal(e)
			}
			_, _ = s.db.Exec(ctx, `UPDATE inbox_memberships SET can_send=false WHERE user_id=$1::uuid`, reader)
			if _, e = s.ProcessHostingerOutgoing(ctx); e != nil {
				t.Fatal(e)
			}
			out, e := m.Outgoing(ctx, reader, b.InboxID, revoked.ID)
			if e != nil || out.State != "rejected" || f.sends != 0 {
				t.Fatal("permission not rechecked", out, e)
			}
			in.RequestID = id()
			queued, e := m.QueueOutgoing(ctx, admin, b.InboxID, in)
			if e != nil {
				t.Fatal(e)
			}
			duplicate, e := m.QueueOutgoing(ctx, admin, b.InboxID, in)
			if e != nil || duplicate.ID != queued.ID {
				t.Fatal("duplicate intent", e)
			}
			changed := in
			changed.Text = "Different"
			if _, e = m.QueueOutgoing(ctx, admin, b.InboxID, changed); e == nil {
				t.Fatal("request key reused for changed message")
			}
			f.sendMode = mode
			if _, e = s.ProcessHostingerOutgoing(ctx); e != nil {
				t.Fatal(e)
			}
			for i := 0; i < 3; i++ {
				_, e = s.ProcessHostingerOutgoing(ctx)
				if e != nil {
					t.Fatal(e)
				}
			}
			out, e = m.Outgoing(ctx, admin, b.InboxID, queued.ID)
			want := "accepted"
			if mode == "forbidden" {
				want = "rejected"
			} else if mode != "" {
				want = "uncertain"
			}
			if e != nil || out.State != want || f.sends != 1 {
				t.Fatal("unsafe send outcome", out.State, want, f.sends, e)
			}
			// Crash after marking dispatching, before its outcome was saved: never retry.
			in.RequestID = id()
			crash, e := m.QueueOutgoing(ctx, admin, b.InboxID, in)
			if e != nil {
				t.Fatal(e)
			}
			d, ok, e := m.ClaimOutgoing(ctx, id())
			if e != nil || !ok || d.State != "dispatching" {
				t.Fatal(e)
			}
			_, _ = s.db.Exec(ctx, `UPDATE mail_outgoing SET dispatch_until=now()-interval '1 second' WHERE id=$1::uuid`, crash.ID)
			_, e = s.ProcessHostingerOutgoing(ctx)
			if e != nil {
				t.Fatal(e)
			}
			out, e = m.Outgoing(ctx, admin, b.InboxID, crash.ID)
			if e != nil || out.State != "uncertain" || f.sends != 1 {
				t.Fatal("expired dispatch retried", out, e)
			}
		})
	}
}

func TestHostingerFolderChangesMovesReplyReferencesAndDispatchFence(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	f.messages["ACone/INBOX"][1] = hostingerRaw(1)
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	for i := 0; i < 5; i++ {
		runHostinger(t, s, "receiving")
	}
	m := mail.NewService(s.db, s.key)
	threads, e := m.Threads(ctx, admin, b.InboxID, "inbox", "", 10)
	if e != nil || len(threads.Items) != 1 {
		t.Fatal("initial ingest", e)
	}
	messages, e := m.Messages(ctx, admin, b.InboxID, threads.Items[0].ID, "", 10)
	if e != nil {
		t.Fatal(e)
	}
	mid := messages.Items[0].ID
	_, _ = s.db.Exec(ctx, `INSERT INTO mail_shared_reads(message_id,inbox_id,thread_id) VALUES($1::uuid,$2::uuid,$3::uuid)`, mid, b.InboxID, threads.Items[0].ID)
	// A folder disappears during history, then the identical message is discovered
	// in a newly created folder. Shared reading remains on the same local message.
	runHostinger(t, s, "history")
	delete(f.messages, "ACone/INBOX")
	f.messages["ACone/INBOX.New"] = map[int64]string{9: hostingerRaw(1)}
	for i := 0; i < 30; i++ {
		runHostinger(t, s, "history")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 1 || countSQL(t, s, `SELECT count(*) FROM mail_shared_reads WHERE message_id=$1::uuid`, mid) != 1 {
		t.Fatal("move duplicated content or erased reading")
	}
	in := mail.OutgoingInput{RequestID: id(), To: []string{"recipient@example.test"}, Text: "Reply", ReplyMessageID: mid}
	queued, e := m.QueueOutgoing(ctx, admin, b.InboxID, in)
	if e != nil {
		t.Fatal(e)
	}
	var raw []byte
	if e = s.db.QueryRow(ctx, `SELECT payload FROM mail_outgoing WHERE id=$1::uuid`, queued.ID).Scan(&raw); e != nil {
		t.Fatal(e)
	}
	var payload host.Send
	_ = json.Unmarshal(raw, &payload)
	if payload.InReplyTo == nil || payload.InReplyTo.Folder != "INBOX.New" || payload.InReplyTo.UID != 9 {
		t.Fatal("reply reference contract", string(raw))
	}
	// Reused UID must not turn a queued reply into a reply to another message.
	f.messages["ACone/INBOX.New"][9] = hostingerRaw(2)
	_, e = s.ProcessHostingerOutgoing(ctx)
	if e != nil {
		t.Fatal(e)
	}
	out, e := m.Outgoing(ctx, admin, b.InboxID, queued.ID)
	if e != nil || out.State != "rejected" || out.ErrorCode != "hostinger_reply_unavailable" || f.sends != 0 {
		t.Fatal("reply sent to replacement", out, e)
	}
	// The final authority check also rejects revocation after the claim, before I/O.
	member := seed(t, s, "member")
	_, _ = s.db.Exec(ctx, `INSERT INTO inbox_memberships(inbox_id,user_id,can_send) VALUES($1::uuid,$2::uuid,true)`, b.InboxID, member)
	in.ReplyMessageID = ""
	in.RequestID = id()
	if _, e = m.QueueOutgoing(ctx, member, b.InboxID, in); e != nil {
		t.Fatal(e)
	}
	d, worked, e := m.ClaimOutgoing(ctx, id())
	if e != nil || !worked || d.State != "dispatching" {
		t.Fatal(e)
	}
	_, _ = s.db.Exec(ctx, `UPDATE inbox_memberships SET can_send=false WHERE user_id=$1::uuid`, member)
	if e = m.RecheckDispatch(ctx, d); e == nil {
		t.Fatal("dispatch accepted revoked permission")
	}
}

func TestHostingerCallbackDuringClaimAndBoundedLaneCapacity(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for i := int64(1); i <= 15; i++ {
		f.messages["ACone/INBOX"][i] = hostingerRaw(i)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	// Occupied history capacity does not consume receiving capacity.
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET lease_token=gen_random_uuid(),lease_until=now()+interval '90 seconds' WHERE kind='history'`)
	worked, e := s.ProcessHostingerOne(ctx, "history", "")
	if e != nil || worked {
		t.Fatal("history capacity exceeded", e)
	}
	runHostinger(t, s, "receiving")
	if countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 1 {
		t.Fatal("history lease blocked receiving")
	}
	// A callback coalesced during a claim must keep the next run due immediately.
	j := hostingerJob{}
	if e = s.db.QueryRow(ctx, `SELECT id::text,connection_id::text,source_id::text,generation,source_generation,cursor FROM hostinger_jobs WHERE source_id=$1::uuid AND kind='receiving'`, b.SourceID).Scan(&j.ID, &j.CID, &j.SID, &j.Generation, &j.SourceGeneration, &j.Cursor); e != nil {
		t.Fatal(e)
	}
	j.Token = id()
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET lease_token=$2::uuid,requested=requested+1 WHERE id=$1::uuid`, j.ID, j.Token)
	if e = s.saveHostingerCursor(ctx, j, hostingerScan{}); e != nil {
		t.Fatal(e)
	}
	if countSQL(t, s, `SELECT requested FROM hostinger_jobs WHERE id=$1::uuid`, j.ID) != 1 {
		t.Fatal("checkpoint erased callback")
	}
	// A stale generation must not publish its checkpoint after credential replacement.
	_, _ = s.db.Exec(ctx, `UPDATE provider_connections SET generation=generation+1 WHERE id=$1::uuid`, c.ID)
	if e = s.saveHostingerCursor(ctx, j, hostingerScan{}); e == nil {
		t.Fatal("stale checkpoint committed")
	}
}

func TestHostingerEventMidPassSchedulesFreshPassAndPollingFallback(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for i := int64(1); i <= 12; i++ {
		f.messages["ACone/INBOX"][i] = hostingerRaw(i)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	runHostinger(t, s, "receiving")
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET requested=requested+1 WHERE source_id=$1::uuid AND kind='receiving'`, b.SourceID)
	for i := 0; i < 20; i++ {
		runHostinger(t, s, "receiving")
		var raw []byte
		if e := s.db.QueryRow(ctx, `SELECT cursor FROM hostinger_jobs WHERE source_id=$1::uuid AND kind='receiving'`, b.SourceID).Scan(&raw); e != nil {
			t.Fatal(e)
		}
		var cursor hostingerScan
		_ = json.Unmarshal(raw, &cursor)
		if cursor.Folders == nil {
			break
		}
	}
	if countSQL(t, s, `SELECT count(*) FROM hostinger_jobs WHERE source_id=$1::uuid AND kind='receiving' AND due_at<now()+interval '1 second'`, b.SourceID) != 1 {
		t.Fatal("mid-pass event deferred until poll interval")
	}
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now() WHERE source_id=$1::uuid AND kind='webhook'`, b.SourceID)
	if _, e := s.ProcessHostingerOne(ctx, "webhook", "http://localhost:3100"); safeCode(e) != "hostinger_https_required" {
		t.Fatal("poll fallback", e)
	}
	if countSQL(t, s, `SELECT count(*) FROM hostinger_mailboxes WHERE source_id=$1::uuid AND receiving_mode='polling' AND callback_error='hostinger_https_required'`, b.SourceID) != 1 || f.creates != 0 {
		t.Fatal("invalid callback created")
	}
}

func TestHostingerOwnedDuplicateAndPublicOriginRecovery(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	runHostinger(t, s, "webhook")
	var original host.Webhook
	for _, w := range f.hooks {
		original = w
	}
	duplicate := original
	duplicate.ID = id()
	duplicate.Secret = "duplicate-secret"
	f.hooks[duplicate.ID] = duplicate
	runHostinger(t, s, "webhook")
	if len(f.hooks) != 1 || f.hooks[original.ID].ID != "" && f.hooks[original.ID].URL != original.URL {
		t.Fatal("owned duplicate recovery")
	}
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now() WHERE kind='webhook'`)
	if _, e := s.ProcessHostingerOne(ctx, "webhook", "https://new-mail.example.com"); e != nil {
		t.Fatal(e)
	}
	if len(f.hooks) != 1 || f.creates != 1 || f.hooks[original.ID].URL != "https://new-mail.example.com/api/v1/webhooks/hostinger/"+b.SourceID+"/"+strings.TrimPrefix(original.Name, "RoostMail ") {
		t.Fatal("origin created another subscription", f.hooks)
	}
}

type hostingerBlockTransport struct {
	next             http.RoundTripper
	once             sync.Once
	started, release chan struct{}
}

func (b *hostingerBlockTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if strings.HasSuffix(r.URL.Path, "/source") {
		wait := false
		b.once.Do(func() { wait = true; close(b.started) })
		if wait {
			select {
			case <-b.release:
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		}
	}
	return b.next.RoundTrip(r)
}
func TestHostingerBlockedHistoryDoesNotDelayConcurrentReceiving(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	for i := int64(1); i <= 15; i++ {
		f.messages["ACone/INBOX"][i] = hostingerRaw(i)
	}
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	block := &hostingerBlockTransport{next: f, started: make(chan struct{}), release: make(chan struct{})}
	s.hostinger.HTTP.Transport = block
	var release sync.Once
	defer release.Do(func() { close(block.release) })
	done := make(chan error, 1)
	go func() { _, e := s.ProcessHostingerOne(ctx, "history", ""); done <- e }()
	select {
	case <-block.started:
	case <-time.After(5 * time.Second):
		t.Fatal("history did not begin")
	}
	// The old body request is still blocked while a fresh body is listed, fetched
	// and committed by the receiving lane on the same connection.
	f.mu.Lock()
	f.messages["ACone/INBOX"][16] = hostingerRaw(16)
	f.mu.Unlock()
	if countSQL(t, s, `SELECT count(*) FROM provider_connections WHERE id=$1::uuid AND mail_lease_until>now()`, c.ID) != 0 {
		t.Fatal("history held send lease")
	}
	for i := 0; i < 14; i++ {
		runHostinger(t, s, "receiving")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_messages WHERE metadata->>'subject'='Message 16'`) != 1 {
		t.Fatal("fresh message blocked by history")
	}
	release.Do(func() { close(block.release) })
	select {
	case e := <-done:
		if e != nil {
			t.Fatal(e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("history did not resume")
	}
}

func TestHostingerAccessLossFencesSourceAndRestoresJobs(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET cursor='{"page":99}' WHERE source_id=$1::uuid`, b.SourceID)
	f.boxes["one"] = []host.Mailbox{}
	runHostinger(t, s, "discovery")
	runHostinger(t, s, "discovery")
	if countSQL(t, s, `SELECT generation FROM mail_sources WHERE id=$1::uuid`, b.SourceID) != 2 || countSQL(t, s, `SELECT count(*) FROM hostinger_mailboxes WHERE source_id=$1::uuid AND NOT available`, b.SourceID) != 1 {
		t.Fatal("source access loss not fenced")
	}
	thread, message, e := mail.ParseMIME([]byte(hostingerRaw(1)), time.Now(), "inbox")
	if e != nil {
		t.Fatal(e)
	}
	if e = mail.NewService(s.db, s.key).Ingest(ctx, b.SourceID, 1, c.Generation, thread, message); e == nil {
		t.Fatal("old source generation ingested after access loss")
	}
	f.boxes["one"] = []host.Mailbox{{ResourceID: "ACone", Address: "support@example.test"}}
	runHostinger(t, s, "discovery")
	if countSQL(t, s, `SELECT count(*) FROM hostinger_jobs WHERE source_id=$1::uuid AND source_generation=2 AND cursor='{}'::jsonb`, b.SourceID) != 4 || countSQL(t, s, `SELECT count(*) FROM mail_sources WHERE connection_id=$1::uuid`, c.ID) != 1 {
		t.Fatal("restore did not resume fenced jobs without duplication")
	}
}

func TestHostingerPrivateDraftAttachmentDispatch(t *testing.T) {
	for _, missing := range []bool{false, true} {
		t.Run(fmt.Sprint(missing), func(t *testing.T) {
			s, remote, admin := hostingerSetup(t)
			ctx := context.Background()
			c := hostingerConnection(t, s, admin, "one")
			runHostinger(t, s, "discovery")
			box := sourceFor(t, s, c.ID)
			store, e := mailfiles.Open(t.TempDir(), 100<<20, 0)
			if e != nil {
				t.Fatal(e)
			}
			defer store.Close()
			s.WithFiles(store)
			m := mail.NewService(s.db, s.key).WithFiles(store)
			draftID := id()
			input := mail.DraftInput{DraftContent: mail.DraftContent{ToInput: "recipient@example.test", Subject: "Private file", Body: "Synthetic attachment"}, Version: "0", MutationID: id()}
			if _, e = m.SaveDraft(ctx, admin, box.InboxID, draftID, input); e != nil {
				t.Fatal(e)
			}
			data := []byte("binary\x00text\n\xff")
			file, e := m.UploadComposeFile(ctx, admin, box.InboxID, draftID, id(), "fixture.txt", data)
			if e != nil {
				t.Fatal(e)
			}
			input.Version = "1"
			input.MutationID = id()
			input.AttachmentIDs = []string{file.ID}
			saved, e := m.SaveDraft(ctx, admin, box.InboxID, draftID, input)
			if e != nil {
				t.Fatal(e)
			}
			sent, e := m.SendDraft(ctx, admin, box.InboxID, draftID, saved.Version)
			if e != nil {
				t.Fatal(e)
			}
			if missing {
				var key string
				if e = s.db.QueryRow(ctx, `SELECT file_key FROM mail_compose_files WHERE id=$1::uuid`, file.ID).Scan(&key); e != nil {
					t.Fatal(e)
				}
				if e = store.Delete(key); e != nil {
					t.Fatal(e)
				}
			}
			if _, e = s.ProcessHostingerOutgoing(ctx); e != nil {
				t.Fatal(e)
			}
			outcome, e := m.Outgoing(ctx, admin, box.InboxID, sent.Outgoing.ID)
			if e != nil {
				t.Fatal(e)
			}
			if missing {
				if outcome.State != "rejected" || outcome.ErrorCode != "mail_attachment_unavailable" || remote.sends != 0 {
					t.Fatal("missing attachment was sent", outcome, remote.sends)
				}
			} else {
				if outcome.State != "accepted" || remote.sends != 1 || len(remote.lastSend.Attachments) != 1 || !bytes.Equal(remote.lastSend.Attachments[0].Content, data) || remote.lastSend.Attachments[0].ContentType != "application/octet-stream" {
					t.Fatal("incorrect attachment dispatch", outcome, remote.lastSend)
				}
			}
			if _, e = s.ProcessHostingerOutgoing(ctx); e != nil {
				t.Fatal(e)
			}
			if (!missing && remote.sends != 1) || (missing && remote.sends != 0) {
				t.Fatal("duplicate send")
			}
		})
	}
}
