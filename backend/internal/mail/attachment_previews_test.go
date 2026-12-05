package mail

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPostgresAttachmentPreviewAuthorityAndQueue(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	rt, m, err := ParseMIME(attachmentMIME(t), time.Now(), "inbox")
	must(t, err)
	must(t, f.s.Ingest(ctx, f.src.ID, 1, 1, rt, m))
	threads, err := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 10)
	must(t, err)
	page, err := f.s.Messages(ctx, f.reader, f.src.InboxID, threads.Items[0].ID, "", 10)
	must(t, err)
	item := page.Items[0]
	a := item.Attachments[0]
	if a.PreviewURL == nil {
		t.Fatal("missing authorized URL")
	}
	for _, thumbnail := range []bool{false, true} {
		data, pending, err := f.s.attachmentImage(ctx, f.reader, f.src.InboxID, item.ID, a.ID, thumbnail)
		must(t, err)
		if pending || len(data) == 0 {
			t.Fatal("stored preview missing")
		}
	}
	if _, _, err = f.s.attachmentImage(ctx, f.reader, f.src.InboxID, newID(), a.ID, false); !errors.Is(err, errNotFound) {
		t.Fatal("foreign message preview", err)
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, f.src.InboxID, f.reader)
	if _, _, err = f.s.attachmentImage(ctx, f.reader, f.src.InboxID, item.ID, a.ID, false); !errors.Is(err, errNotFound) {
		t.Fatal("revoked preview", err)
	}
	data, _, err := f.s.attachmentImage(ctx, f.admin, f.src.InboxID, item.ID, a.ID, false)
	must(t, err)
	if len(data) == 0 {
		t.Fatal("administrator retained access")
	}
	exec(t, f.s, `UPDATE mail_attachments SET preview_checked=false,thumbnail_png=NULL,preview_png=NULL WHERE id=$1::uuid`, a.ID)
	exec(t, f.s, `INSERT INTO hostinger_mailboxes(source_id) VALUES($1::uuid)`, f.src.ID)
	exec(t, f.s, `INSERT INTO hostinger_occurrences(source_id,folder,uid,digest,message_key) VALUES($1::uuid,'INBOX',1,'synthetic',$2)`, f.src.ID, m.ID)
	for range 2 {
		_, pending, err := f.s.attachmentImage(ctx, f.other, f.src.InboxID, item.ID, a.ID, true)
		must(t, err)
		if !pending {
			t.Fatal("old preview not queued")
		}
	}
	var count int
	must(t, f.s.db.QueryRow(ctx, `SELECT count(*) FROM mail_attachment_preview_jobs WHERE message_id=$1::uuid`, item.ID).Scan(&count))
	if count != 1 {
		t.Fatal("queue not coalesced")
	}
	exec(t, f.s, `UPDATE mail_attachment_preview_jobs SET attempts=3 WHERE message_id=$1::uuid`, item.ID)
	_, pending, err := f.s.attachmentImage(ctx, f.other, f.src.InboxID, item.ID, a.ID, true)
	must(t, err)
	if pending {
		t.Fatal("exhausted retrieval still pending")
	}
	page, err = f.s.Messages(ctx, f.other, f.src.InboxID, item.ThreadID, "", 10)
	must(t, err)
	if page.Items[0].IsRead || page.ReadVersion != "0" {
		t.Fatal("preview changed reading")
	}
}
