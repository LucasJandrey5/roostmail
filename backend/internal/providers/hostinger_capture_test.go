package providers

import (
	"context"
	"encoding/json"
	"net/http"
	host "roostmail/backend/internal/integrations/hostinger"
	"strings"
	"testing"
	"time"

	"roostmail/backend/internal/mail"
)

func TestHostingerCaptureRetainsInvalidAndDisappearedSources(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	f.messages["ACone/INBOX"][1] = hostingerRaw(1)
	f.messages["ACone/INBOX"][2] = hostingerRaw(2) + "\x00"
	f.messages["ACone/INBOX"][3] = hostingerRaw(3)
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	s.hostinger.HTTP.Transport = historyTransport(func(r *http.Request) (*http.Response, error) {
		if strings.HasSuffix(r.URL.Path, "/3/source") {
			if countSQL(t, s, `SELECT count(*) FROM mail_capture_items`) != 3 {
				t.Error("source fetched before observations committed")
			}
			f.mu.Lock()
			delete(f.messages["ACone/INBOX"], 3)
			f.mu.Unlock()
		}
		return f.RoundTrip(r)
	})
	finishHistory(t, s)
	m := mail.NewService(s.db, s.key)
	p, err := m.Capture(context.Background(), admin, b.InboxID, "inbox", "", 25)
	if err != nil || p.Total != 2 || len(p.Items) != 2 {
		t.Fatal("missing failed observations", p, err)
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_capture_items WHERE error_code='source_disappeared' AND message_id IS NULL`) != 1 {
		t.Fatal("404 evidence disappeared")
	}
	if countSQL(t, s, `SELECT count(*) FROM mail_capture_items WHERE message_id IS NOT NULL`) != 1 || countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 1 {
		t.Fatal("verified content not linked exactly once")
	}
	f.mu.Lock()
	f.messages["ACone/INBOX"][2] = hostingerRaw(2)
	f.mu.Unlock()
	_, err = s.db.Exec(context.Background(), `UPDATE hostinger_message_errors SET retry_at=now()`)
	if err != nil {
		t.Fatal(err)
	}
	runHostinger(t, s, "content")
	p, err = m.Capture(context.Background(), admin, b.InboxID, "inbox", "", 25)
	if err != nil || p.Total != 1 || p.Items[0].Reason != "source_disappeared" {
		t.Fatal("recovery left a duplicate observation", p, err)
	}
}

func TestHostingerCaptureReusedUIDDoesNotHideInvalidReplacement(t *testing.T) {
	s, f, admin := hostingerSetup(t)
	ctx := context.Background()
	f.messages["ACone/INBOX"][1] = hostingerRaw(1)
	c := hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	b := sourceFor(t, s, c.ID)
	finishHistory(t, s)
	f.messages["ACone/INBOX"][1] = hostingerRaw(2) + "\x00"
	finishHistory(t, s)
	p, err := mail.NewService(s.db, s.key).Capture(ctx, admin, b.InboxID, "inbox", "", 25)
	if err != nil || p.Total != 1 || countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 1 {
		t.Fatal("reused UID hid failed replacement or erased original", p, err)
	}
	f.messages["ACone/INBOX"][1] = hostingerRaw(2)
	finishHistory(t, s)
	p, err = mail.NewService(s.db, s.key).Capture(ctx, admin, b.InboxID, "inbox", "", 25)
	if err != nil || p.Total != 0 || countSQL(t, s, `SELECT count(*) FROM mail_messages`) != 2 {
		t.Fatal("replacement recovery changed verified identity", p, err)
	}
}

func TestHostingerCaptureAccountsForLegacyPendingPageBefore404(t *testing.T) {
	s, _, admin := hostingerSetup(t)
	ctx := context.Background()
	hostingerConnection(t, s, admin, "one")
	runHostinger(t, s, "discovery")
	legacy := hostingerScan{Folders: []host.Folder{{Path: "INBOX", MessageCount: 1}}, Page: 1, PageSize: 10, LastPage: true, Items: []host.Message{{UID: 1, Path: "INBOX", Date: time.Now()}}}
	b, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.Exec(ctx, `UPDATE hostinger_jobs SET cursor=$1 WHERE kind='history'`, b); err != nil {
		t.Fatal(err)
	}
	runHostinger(t, s, "history")
	if countSQL(t, s, `SELECT count(*) FROM mail_capture_items WHERE error_code='source_disappeared' AND message_id IS NULL`) != 1 {
		t.Fatal("legacy pending page disappeared without an observation")
	}
}
