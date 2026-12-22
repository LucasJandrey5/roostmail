package mail

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"roostmail/backend/internal/mailfiles"
	"strings"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	"roostmail/backend/internal/auth"
)

type avatarStub struct {
	data  []byte
	calls int
}

func (s *avatarStub) Get(context.Context, string) ([]byte, bool, error) {
	s.calls++
	return s.data, false, nil
}

func TestPostgresHTTPAuthorityCSRFAndRemovedRoutes(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	url := os.Getenv("MAIL_TEST_REDIS_URL")
	if url == "" {
		t.Fatal("MAIL_TEST_REDIS_URL required")
	}
	options, e := redis.ParseURL(url)
	must(t, e)
	cache := redis.NewClient(options)
	t.Cleanup(func() { _ = cache.Close() })
	prefix := "mail-http:" + newID() + ":"
	t.Cleanup(func() {
		keys, _ := cache.Keys(ctx, prefix+"*").Result()
		if len(keys) > 0 {
			cache.Del(ctx, keys...)
		}
	})
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	authentication, e := auth.New(ctx, f.s.db, cache, auth.Options{Origin: "http://workspace.test", Prefix: prefix, TOTPKey: make([]byte, 32)}, logger)
	must(t, e)
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { respond(w, 404, map[string]string{"code": "not_found"}) })
	authentication.Register(mux)
	avatarCache := &avatarStub{}
	New(f.s, authentication, logger).WithAvatars(avatarCache).Register(mux)
	f.addThread(msg(time.Now(), "inbound"))
	f.importAll(t)
	list, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 10)
	must(t, e)
	request := func(user, method, path, body string, csrf bool, contentType ...string) *httptest.ResponseRecorder {
		t.Helper()
		rawToken := sha256.Sum256([]byte("mail-fixture-" + user))
		token := base64.RawURLEncoding.EncodeToString(rawToken[:])
		hash := sha256.Sum256([]byte(token))
		if user != "" {
			exec(t, f.s, `INSERT INTO sessions(token_hash,user_id,expires_at) VALUES($1,$2::uuid,now()+INTERVAL '1 hour') ON CONFLICT DO NOTHING`, hash[:], user)
		}
		initial := httptest.NewRequest("GET", "/api/v1/auth/context", nil)
		initial.AddCookie(&http.Cookie{Name: "ti_session", Value: token})
		response := httptest.NewRecorder()
		mux.ServeHTTP(response, initial)
		var v struct {
			CSRF string `json:"csrf_token"`
		}
		_ = json.Unmarshal(response.Body.Bytes(), &v)
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if len(contentType) > 0 {
			r.Header.Set("Content-Type", contentType[0])
		}
		r.AddCookie(&http.Cookie{Name: "ti_session", Value: token})
		for _, cookie := range response.Result().Cookies() {
			r.AddCookie(cookie)
		}
		if csrf {
			r.Header.Set("Origin", "http://workspace.test")
			r.Header.Set("X-CSRF-Token", v.CSRF)
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		if w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("private response cached")
		}
		return w
	}
	base := "/api/v1/inboxes/" + f.src.InboxID
	// Drafts have their own owner boundary and use the existing session/CSRF gate.
	draftID := newID()
	draftPath := base + "/drafts/" + draftID
	input := draftInput("0", "Synthetic HTTP draft")
	encoded, _ := json.Marshal(input)
	if w := request(f.admin, "PUT", draftPath, string(encoded), false); w.Code != 403 {
		t.Fatal("draft missing CSRF", w.Code)
	}
	if w := request(f.admin, "PUT", draftPath, string(encoded), true); w.Code != 200 {
		t.Fatal("draft authorized create", w.Code, w.Body.String())
	}
	if w := request(f.admin, "PUT", draftPath, strings.TrimSuffix(string(encoded), "}")+`,"owner_id":"`+f.reader+`"}`, true); w.Code != 400 {
		t.Fatal("client-supplied owner accepted", w.Code)
	}
	if w := request(f.reader, "GET", draftPath, "", false); w.Code != 403 {
		t.Fatal("read-only draft GET", w.Code)
	}
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=true WHERE inbox_id=$1::uuid`, f.src.InboxID)
	if w := request(f.reader, "GET", draftPath, "", false); w.Code != 404 {
		t.Fatal("foreign draft GET", w.Code)
	}
	if w := request(f.admin, "POST", draftPath+"/send", `{"version":"1"}`, true); w.Code != 409 {
		t.Fatal("unready draft send", w.Code)
	}
	if w := request(f.admin, "GET", base+"/drafts?unknown=true", "", false); w.Code != 400 {
		t.Fatal("draft unknown query", w.Code)
	}
	if w := request(f.admin, "DELETE", draftPath, `{"version":"1"}`, false); w.Code != 403 {
		t.Fatal("discard without CSRF", w.Code)
	}
	if w := request(f.admin, "DELETE", draftPath, `{"version":"1"}`, true); w.Code != 204 {
		t.Fatal("authorized discard", w.Code)
	}
	if w := request(f.admin, "GET", draftPath, "", false); w.Code != 404 {
		t.Fatal("discarded draft body", w.Code)
	}
	// Multipart uploads retain the existing session/MFA/CSRF/owner boundary.
	store, e := mailfiles.Open(t.TempDir(), 100<<20, 0)
	must(t, e)
	defer store.Close()
	f.s.WithFiles(store)
	uploadDraft := newID()
	_, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, uploadDraft, draftInput("0", "Upload body"))
	must(t, e)
	var multipartBody bytes.Buffer
	writer := multipart.NewWriter(&multipartBody)
	part, e := writer.CreateFormFile("file", "notes.txt")
	must(t, e)
	_, e = part.Write([]byte("one\ntwo\x00"))
	must(t, e)
	must(t, writer.Close())
	uploadID := newID()
	uploadPath := base + "/drafts/" + uploadDraft + "/attachments/" + uploadID
	if w := request(f.admin, "PUT", uploadPath, multipartBody.String(), false, writer.FormDataContentType()); w.Code != 403 {
		t.Fatal("upload without CSRF", w.Code)
	}
	if w := request(f.reader, "PUT", uploadPath, multipartBody.String(), true, writer.FormDataContentType()); w.Code != 404 {
		t.Fatal("foreign upload", w.Code)
	}
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=false WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, f.src.InboxID, f.other)
	if w := request(f.other, "PUT", uploadPath, multipartBody.String(), true, writer.FormDataContentType()); w.Code != 403 {
		t.Fatal("read-only multipart upload", w.Code)
	}
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=true WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, f.src.InboxID, f.other)
	if w := request(f.admin, "PUT", uploadPath, `{}`, true); w.Code != 403 {
		t.Fatal("JSON upload accepted", w.Code)
	}
	if w := request(f.admin, "PUT", "/api/v1/auth/preferences", multipartBody.String(), true, writer.FormDataContentType()); w.Code != 403 {
		t.Fatal("multipart allowed on JSON-only account route", w.Code)
	}
	if w := request(f.admin, "PUT", uploadPath, multipartBody.String(), true, writer.FormDataContentType()); w.Code != 200 {
		t.Fatal("multipart upload", w.Code, w.Body.String())
	}
	if w := request(f.admin, "GET", uploadPath, "", false); w.Code != 404 {
		t.Fatal("unattached download", w.Code)
	}
	attach := draftInput("1", "Upload body")
	attach.AttachmentIDs = []string{uploadID}
	_, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, uploadDraft, attach)
	must(t, e)
	if w := request(f.admin, "GET", uploadPath, "", false); w.Code != 200 || w.Body.String() != "one\ntwo\x00" || w.Header().Get("Content-Type") != "application/octet-stream" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("private upload download", w.Code, w.Header())
	}
	if w := request(f.reader, "GET", uploadPath, "", false); w.Code != 404 {
		t.Fatal("foreign private download", w.Code)
	}
	// Recipient/body limits are independent; the combined valid draft can exceed
	// the legacy outgoing endpoint's 64 KiB transport bound.
	large := draftInput("0", strings.Repeat("x", 48<<10))
	large.ToInput = strings.Repeat("t", 10000)
	large.CCInput = strings.Repeat("c", 10000)
	large.BCCInput = strings.Repeat("b", 10000)
	encoded, _ = json.Marshal(large)
	if w := request(f.admin, "PUT", base+"/drafts/"+newID(), string(encoded), true); w.Code != 200 {
		t.Fatal("bounded combined draft", w.Code)
	}
	thread := base + "/threads/" + list.Items[0].ID
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=true WHERE inbox_id=$1::uuid`, f.src.InboxID)
	favorite := base + "/messages/" + list.Items[0].LatestMessageID + "/favorite"
	avatar := base + "/messages/" + list.Items[0].LatestMessageID + "/sender-avatar"
	attachmentID := newID()
	previewBytes := attachmentPNG(t, 4, 2)
	exec(t, f.s, `INSERT INTO mail_attachments(id,message_id,inbox_id,thread_id,remote_attachment_id,filename,content_type,preview_checked,thumbnail_png,preview_png)
 VALUES($1::uuid,$2::uuid,$3::uuid,$4::uuid,'preview-part','sample.png','image/png',true,$5,$5)`, attachmentID, list.Items[0].LatestMessageID, f.src.InboxID, list.Items[0].ID, previewBytes)
	attachmentURL := base + "/messages/" + list.Items[0].LatestMessageID + "/attachments/" + attachmentID + "/preview"
	if w := request(f.reader, "GET", attachmentURL+"?size=thumbnail", "", false); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("authorized passive attachment preview", w.Code)
	}
	if w := request("", "GET", attachmentURL, "", false); w.Code != 401 {
		t.Fatal("anonymous preview", w.Code)
	}
	if w := request(f.reader, "GET", attachmentURL+"?url=https://example.test", "", false); w.Code != 400 {
		t.Fatal("preview accepted external input", w.Code)
	}
	exec(t, f.s, `UPDATE mail_messages SET metadata=jsonb_set(metadata,'{from}','"Sender <sender@example.org>"') WHERE id=$1::uuid`, list.Items[0].LatestMessageID)
	headers, e := f.s.Headers(ctx, f.reader, f.src.InboxID, list.Items[0].ID, "", "", 0)
	must(t, e)
	bodyPath := thread + "/messages/" + headers.FocusID + "?snapshot_token=" + headers.SnapshotToken
	cases := []struct {
		user, method, path, body string
		csrf                     bool
		status                   int
	}{

		{"", "PATCH", base + "/read-state", `{"is_read":true,"folder":"inbox"}`, true, 401},
		{f.reader, "PATCH", base + "/read-state", `{"is_read":true,"folder":"inbox"}`, false, 403},
		{f.reader, "PATCH", base + "/read-state", `{"is_read":true,"thread_ids":null,"folder":"inbox"}`, true, 400},
		{f.reader, "PATCH", base + "/read-state", `{"is_read":null,"folder":"inbox"}`, true, 400},
		{f.reader, "PATCH", base + "/read-state", `{"is_read":true,"thread_ids":[]}`, true, 400},
		{f.reader, "PATCH", base + "/read-state", `{"is_read":false,"folder":"inbox"}`, true, 400},
		{f.reader, "PATCH", base + "/read-state", `{"is_read":true,"folder":"inbox","user_id":"forged"}`, true, 400},
		{"", "GET", thread + "/message-headers", "", false, 401},
		{f.reader, "GET", thread + "/message-headers", "", false, 200},
		{f.reader, "GET", thread + "/message-headers?offset=bad", "", false, 400},
		{f.reader, "GET", thread + "/message-headers?offset=50", "", false, 400},
		{f.reader, "GET", thread + "/message-headers?snapshot_token=bad", "", false, 400},
		{"", "GET", bodyPath, "", false, 401},
		{f.reader, "GET", bodyPath, "", false, 200},
		{f.reader, "GET", bodyPath + "&snapshot_token=other", "", false, 400},
		{f.reader, "GET", thread + "/message-headers?offset=0&offset=50", "", false, 400},
		{f.reader, "GET", thread + "/message-headers?unexpected=true", "", false, 400},
		{f.other, "GET", bodyPath, "", false, 400},
		{f.reader, "GET", thread + "/messages/" + newID() + "?snapshot_token=" + headers.SnapshotToken, "", false, 404},
		{"", "GET", base + "/mail-search?q=test", "", false, 401},
		{f.reader, "GET", base + "/mail-search?q=test", "", false, 200},
		{f.reader, "GET", base + "/mail-search?q=test&limit=51", "", false, 400},
		{f.reader, "GET", base + "/mail-search?q=test&q=other", "", false, 400},
		{f.reader, "GET", base + "/mail-search?q=test&unread=maybe", "", false, 400},
		{f.reader, "GET", base + "/mail-search?q=test&after=bad", "", false, 400},
		{f.reader, "GET", base + "/mail-search?q=test&unexpected=true", "", false, 400},
		{f.reader, "GET", base + "/mail-search", "", false, 400},
		{"", "GET", base + "/threads", "", false, 401},
		{"", "GET", avatar, "", false, 401},
		{f.reader, "GET", avatar, "", false, 204},
		{f.reader, "GET", avatar + "?url=https://127.0.0.1", "", false, 400},
		{f.reader, "GET", base + "/messages/" + newID() + "/sender-avatar", "", false, 404},
		{"", "PATCH", favorite, `{"is_favorite":true}`, true, 401},
		{f.reader, "PATCH", favorite, `{"is_favorite":true}`, false, 403},
		{f.reader, "PATCH", favorite, `{}`, true, 400},
		{f.reader, "PATCH", favorite, `{"is_favorite":null}`, true, 400},
		{f.reader, "PATCH", favorite, `{"is_favorite":"true"}`, true, 400},
		{f.reader, "PATCH", favorite, `{"is_favorite":true,"user_id":"forged"}`, true, 400},
		{f.reader, "PATCH", favorite, `{"is_favorite":true}`, true, 200},
		{f.other, "PATCH", favorite, `{"is_favorite":false}`, true, 200},
		{f.reader, "GET", base + "/threads?folder=favorites", "", false, 200},
		{f.reader, "GET", base + "/mail-status", "", false, 200},
		{"", "POST", base + "/mail-refresh", `{}`, true, 401},
		{f.reader, "POST", base + "/mail-refresh", `{}`, false, 403},
		{f.reader, "POST", base + "/mail-refresh", `{"user_id":"forged"}`, true, 400},
		{f.reader, "POST", base + "/mail-refresh", `{}`, true, 409},
		{f.reader, "GET", thread + "/messages", "", false, 200},
		{f.reader, "GET", base + "/threads/" + newID() + "/messages", "", false, 404},
		{f.reader, "GET", base + "/threads?limit=101", "", false, 400},
		{f.reader, "GET", base + "/threads?folder=unknown", "", false, 400},
		{f.reader, "PATCH", thread + "/read-state", `{}`, false, 403},
		{f.reader, "PATCH", thread + "/read-state", `{"is_read":true,"expected_read_version":"0","user_id":"forged"}`, true, 400},
		{f.reader, "PATCH", thread + "/read-state", `{"is_read":true,"expected_read_version":"0","message_ids":[]}`, true, 400},
		{f.reader, "PATCH", thread + "/read-state", `{"is_read":true,"expected_read_version":"0","message_ids":null,"snapshot_token":"token"}`, true, 400},
		{f.reader, "PATCH", thread + "/read-state", `{"is_read":true,"expected_read_version":"0","message_ids":[],"snapshot_token":""}`, true, 400},
	}
	for _, tc := range cases {
		w := request(tc.user, tc.method, tc.path, tc.body, tc.csrf)
		if w.Code != tc.status {
			t.Fatalf("%s %s: %d want %d: %s", tc.method, tc.path, w.Code, tc.status, w.Body.String())
		}
		if strings.Contains(w.Body.String(), "synthetic-signing-secret") || strings.Contains(w.Body.String(), "whsec_") {
			t.Fatal("secret returned")
		}
	}
	placement := base + "/placement"
	archive := `{"folder":"archive","thread_ids":["` + list.Items[0].ID + `"]}`
	for _, tc := range []struct {
		user, body string
		csrf       bool
		status     int
	}{
		{"", archive, true, 401},
		{f.reader, archive, false, 403},
		{f.reader, `{}`, true, 400},
		{f.reader, `{"folder":"archive","thread_ids":null}`, true, 400},
		{f.reader, `{"folder":"archive","thread_ids":[]}`, true, 400},
		{f.reader, `{"folder":"archive","thread_ids":[],"user_id":"forged"}`, true, 400},
		{f.reader, archive, true, 200},
		{f.reader, archive, true, 200},
		{f.reader, `{"folder":"inbox","thread_ids":["` + list.Items[0].ID + `"]}`, true, 200},
		{f.reader, `{"folder":"trash","thread_ids":["` + list.Items[0].ID + `"]}`, false, 403},
		{f.reader, `{"folder":"trash","thread_ids":["` + list.Items[0].ID + `"]}`, true, 200},
		{f.reader, `{"folder":"trash","thread_ids":["` + list.Items[0].ID + `"]}`, true, 200},
		{f.reader, `{"folder":"inbox","thread_ids":["` + list.Items[0].ID + `"]}`, true, 200},
	} {
		w := request(tc.user, "PATCH", placement, tc.body, tc.csrf)
		if w.Code != tc.status {
			t.Fatalf("placement HTTP %d want %d: %s", w.Code, tc.status, w.Body.String())
		}
	}
	for _, path := range []string{"/api/v1/admin/integrations/resend/connections", "/api/v1/admin/inboxes/" + f.src.InboxID + "/history-imports", "/api/v1/admin/inboxes/" + f.src.InboxID + "/mail-sync", "/api/v1/webhooks/resend/mail/" + newID(), "/api/v1/admin/operations/" + newID()} {
		w := request(f.admin, "POST", path, `{}`, true)
		if w.Code != 404 {
			t.Fatal("retired route still registered", path, w.Code)
		}
	}
	w := request(f.reader, "PATCH", base+"/read-state", `{"is_read":true,"folder":"inbox"}`, true)
	if w.Code != 200 || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("shared HTTP reading", w.Code, w.Body.String())
	}
	shared, e := f.s.Status(ctx, f.other, f.src.InboxID)
	must(t, e)
	if shared.UnreadMessages != 0 {
		t.Fatal("HTTP reading not shared", shared.UnreadMessages)
	}
	w = request(f.other, "PATCH", base+"/read-state", `{"is_read":false,"thread_ids":["`+list.Items[0].ID+`"]}`, true)
	if w.Code != 200 {
		t.Fatal("shared HTTP unread", w.Code, w.Body.String())
	}
	w = request(f.reader, "PATCH", favorite, `{"is_favorite":true}`, true)
	if w.Code != 200 {
		t.Fatal("favorite setup", w.Code)
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.other)
	if w := request(f.other, "PATCH", base+"/read-state", `{"is_read":true,"folder":"inbox"}`, true); w.Code != 404 {
		t.Fatal("revoked bulk reading", w.Code)
	}
	w = request(f.other, "PATCH", favorite, `{"is_favorite":false}`, true)
	if w.Code != 404 {
		t.Fatal("revoked favorite write", w.Code)
	}
	// Required TOTP sessions cannot access mail, even when the inbox grant remains.
	// A warm image cache cannot bypass revoked inbox access.
	avatarCache.data = []byte("synthetic cached PNG")
	if w := request(f.reader, "GET", avatar, "", false); w.Code != 200 || w.Header().Get("Content-Type") != "image/png" {
		t.Fatal("cached avatar unavailable", w.Code)
	}
	before := avatarCache.calls
	if _, err := f.s.senderDomain(ctx, f.reader, f.src.InboxID, list.Items[0].LatestMessageID); err != nil {
		t.Fatal(err)
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, f.src.InboxID, f.reader)
	if w := request(f.reader, "GET", avatar, "", false); w.Code != 404 {
		t.Fatal("revoked avatar access", w.Code)
	}
	for _, path := range []string{thread + "/message-headers", bodyPath} {
		if w := request(f.reader, "GET", path, "", false); w.Code != 404 {
			t.Fatal("revoked compact read", path, w.Code)
		}
	}
	if avatarCache.calls != before {
		t.Fatal("revoked request reached cache")
	}
	if w := request(f.reader, "GET", attachmentURL, "", false); w.Code != 404 {
		t.Fatal("revoked attachment access", w.Code)
	}
	if w := request(f.admin, "GET", avatar, "", false); w.Code != 200 {
		t.Fatal("administrator avatar access", w.Code)
	}
	exec(t, f.s, `UPDATE installation_state SET totp_required=true WHERE singleton`)
	w = request(f.reader, "GET", base+"/threads", "", false)
	if w.Code != 403 {
		t.Fatal("restricted session accessed mail", w.Code, w.Body.String())
	}
	w = request(f.reader, "PATCH", favorite, `{"is_favorite":false}`, true)
	if w.Code != 403 {
		t.Fatal("restricted session changed favorite", w.Code)
	}
	w = request(f.reader, "PATCH", placement, archive, true)
	if w.Code != 403 {
		t.Fatal("restricted session changed placement", w.Code)
	}
}
