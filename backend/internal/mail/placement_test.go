package mail

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPostgresSharedArchive(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=true WHERE user_id=$1::uuid`, f.reader)
	at := time.Now().Add(-time.Hour)
	first := msg(at, "inbound")
	remote := f.addThread(first, msg(at.Add(time.Minute), "outbound"))
	f.addThread(msg(at, "inbound"))
	f.importAll(t)
	list, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 1)
	must(t, e)
	var id string
	must(t, f.s.db.QueryRow(ctx, `SELECT id::text FROM mail_threads WHERE remote_thread_id=$1`, remote).Scan(&id))
	in := PlacementInput{Folder: "archive", ThreadIDs: []string{id}}
	archived, e := f.s.Place(ctx, f.reader, f.src.InboxID, in)
	must(t, e)
	if archived.Threads[0].Folder != "archive" || archived.Threads[0].FolderVersion != "1" || !archived.Threads[0].HasUnread {
		t.Fatal("archive changed reading or did not move", archived)
	}
	again, e := f.s.Place(ctx, f.reader, f.src.InboxID, in)
	must(t, e)
	if again.ListRevision != archived.ListRevision || again.Threads[0].FolderVersion != "1" {
		t.Fatal("retry changed placement version")
	}
	var events int
	must(t, f.s.db.QueryRow(ctx, `SELECT count(*) FROM mail_folder_events WHERE thread_id=$1::uuid AND actor_id=$2::uuid AND reason='user_move'`, id, f.reader).Scan(&events))
	if events != 1 {
		t.Fatal("retry duplicated actor audit", events)
	}
	if _, e = f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", list.NextCursor, 1); !errors.Is(e, errStale) {
		t.Fatal("old continuation survived placement change", e)
	}
	for _, actor := range []string{f.admin, f.reader, f.other} {
		page, err := f.s.Threads(ctx, actor, f.src.InboxID, "archive", "", 10)
		must(t, err)
		if len(page.Items) != 1 || page.Items[0].ID != id || !page.Items[0].HasUnread {
			t.Fatal("archive was not shared", page)
		}
	}
	// Old history and duplicate ingestion preserve archive; genuinely new inbound reopens it.
	f.put(t, remote, first)
	f.put(t, remote, msg(at.Add(2*time.Minute), "inbound"))
	page, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "archive", "", 10)
	must(t, e)
	if len(page.Items) != 1 {
		t.Fatal("old history reopened archive")
	}
	f.put(t, remote, msg(time.Now().Add(time.Minute), "inbound"))
	page, e = f.s.Threads(ctx, f.reader, f.src.InboxID, "archive", "", 10)
	must(t, e)
	if len(page.Items) != 0 {
		t.Fatal("new inbound did not reopen archive")
	}
	_, e = f.s.Place(ctx, f.admin, f.src.InboxID, in)
	must(t, e)
	in.Folder = "inbox"
	_, e = f.s.Place(ctx, f.reader, f.src.InboxID, in)
	must(t, e)
	// The whole batch rolls back when any resource is outside the inbox.
	in.Folder, in.ThreadIDs = "archive", []string{id, newID()}
	if _, e = f.s.Place(ctx, f.reader, f.src.InboxID, in); !errors.Is(e, errNotFound) {
		t.Fatal("unknown conversation allowed", e)
	}
	var folder string
	must(t, f.s.db.QueryRow(ctx, `SELECT folder FROM mail_threads WHERE id=$1::uuid`, id).Scan(&folder))
	if folder != "inbox" {
		t.Fatal("partial batch committed")
	}
	all, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 10)
	must(t, e)
	ids := []string{all.Items[0].ID, all.Items[1].ID}
	batch, e := f.s.Place(ctx, f.reader, f.src.InboxID, PlacementInput{Folder: "archive", ThreadIDs: ids})
	must(t, e)
	if len(batch.Threads) != 2 || batch.Threads[0].Folder != "archive" || batch.Threads[1].Folder != "archive" {
		t.Fatal("batch failed", batch)
	}
	in.ThreadIDs = []string{id}
	for _, bad := range []PlacementInput{{Folder: "sent", ThreadIDs: []string{id}}, {Folder: "archive"}, {Folder: "archive", ThreadIDs: []string{id, id}}, {Folder: "archive", ThreadIDs: []string{"bad"}}} {
		if _, e = f.s.Place(ctx, f.reader, f.src.InboxID, bad); !errors.Is(e, errInvalid) {
			t.Fatal("invalid input accepted", e)
		}
	}
	if _, e = f.s.Place(ctx, f.other, f.src.InboxID, in); !errors.Is(e, errForbidden) {
		t.Fatal("read-only member archived", e)
	}
	otherInbox := newID()
	exec(t, f.s, `INSERT INTO inboxes(id,name) VALUES($1::uuid,'Other inbox')`, otherInbox)
	if _, e = f.s.Place(ctx, f.admin, otherInbox, in); !errors.Is(e, errNotFound) {
		t.Fatal("archive crossed inbox boundary", e)
	}
	exec(t, f.s, `UPDATE mail_threads SET folder='trash' WHERE id=$1::uuid`, id)
	if _, e = f.s.Place(ctx, f.reader, f.src.InboxID, in); !errors.Is(e, errConflict) {
		t.Fatal("archive rescued trash", e)
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.reader)
	if _, e = f.s.Place(ctx, f.reader, f.src.InboxID, in); !errors.Is(e, errNotFound) {
		t.Fatal("revoked member archived", e)
	}
	exec(t, f.s, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, f.src.InboxID)
	if _, e = f.s.Place(ctx, f.admin, f.src.InboxID, in); !errors.Is(e, errForbidden) {
		t.Fatal("inactive inbox archived", e)
	}
}
