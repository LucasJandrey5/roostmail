package mail

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPostgresSharedTrash(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=true WHERE user_id=$1::uuid`, f.reader)
	at := time.Now().Add(-time.Hour)
	remote := f.addThread(msg(at, "inbound"), msg(at.Add(time.Minute), "outbound"))
	f.addThread(msg(at, "inbound"))
	f.importAll(t)
	var id string
	must(t, f.s.db.QueryRow(ctx, `SELECT id::text FROM mail_threads WHERE remote_thread_id=$1`, remote).Scan(&id))
	original, e := f.s.Messages(ctx, f.reader, f.src.InboxID, id, "", 10)
	must(t, e)
	yes := true
	_, e = f.s.Favorite(ctx, f.reader, f.src.InboxID, original.Items[0].ID, FavoriteInput{IsFavorite: &yes})
	must(t, e)
	_, e = f.s.Place(ctx, f.reader, f.src.InboxID, PlacementInput{Folder: "archive", ThreadIDs: []string{id}})
	must(t, e)
	in := PlacementInput{Folder: "trash", ThreadIDs: []string{id}}
	deleted, e := f.s.Place(ctx, f.reader, f.src.InboxID, in)
	must(t, e)
	if deleted.Threads[0].Folder != "trash" || !deleted.Threads[0].HasUnread {
		t.Fatal("delete changed reading or did not move", deleted)
	}
	var cutoff *time.Time
	must(t, f.s.db.QueryRow(ctx, `SELECT archive_cutoff_at FROM mail_threads WHERE id=$1::uuid`, id).Scan(&cutoff))
	if cutoff != nil {
		t.Fatal("trash retained archive cutoff")
	}
	again, e := f.s.Place(ctx, f.reader, f.src.InboxID, in)
	must(t, e)
	if again.ListRevision != deleted.ListRevision || again.Threads[0].FolderVersion != deleted.Threads[0].FolderVersion {
		t.Fatal("repeated delete changed version")
	}
	for _, actor := range []string{f.reader, f.other, f.admin} {
		page, err := f.s.Threads(ctx, actor, f.src.InboxID, "trash", "", 10)
		must(t, err)
		if len(page.Items) != 1 || page.Items[0].ID != id {
			t.Fatal("trash was not shared", page)
		}
		body, err := f.s.Messages(ctx, actor, f.src.InboxID, id, "", 10)
		must(t, err)
		if len(body.Items) != 2 || !body.Items[0].IsFavorite || body.Items[0].IsRead || body.ReadVersion != original.ReadVersion || body.Items[0].Text == nil || *body.Items[0].Text != *original.Items[0].Text {
			t.Fatal("delete changed stored content, favorites or reading", body)
		}
		sent, err := f.s.Threads(ctx, actor, f.src.InboxID, "sent", "", 10)
		must(t, err)
		if len(sent.Items) != 0 {
			t.Fatal("trash stayed in Sent")
		}
	}
	status, e := f.s.Status(ctx, f.reader, f.src.InboxID)
	must(t, e)
	for _, folder := range status.Folders {
		if folder.Folder == "trash" && folder.TotalMessages != 2 {
			t.Fatal("trash count did not update", folder)
		}
	}
	f.put(t, remote, msg(time.Now().Add(time.Minute), "inbound"))
	trash, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "trash", "", 10)
	must(t, e)
	if len(trash.Items) != 1 || trash.Items[0].MessageCount != 3 {
		t.Fatal("new inbound escaped trash")
	}
	_, e = f.s.Place(ctx, f.reader, f.src.InboxID, PlacementInput{Folder: "inbox", ThreadIDs: []string{id}})
	must(t, e)
	in.ThreadIDs = []string{id, newID()}
	if _, e = f.s.Place(ctx, f.reader, f.src.InboxID, in); !errors.Is(e, errNotFound) {
		t.Fatal("invalid batch accepted", e)
	}
	var folder string
	must(t, f.s.db.QueryRow(ctx, `SELECT folder FROM mail_threads WHERE id=$1::uuid`, id).Scan(&folder))
	if folder != "inbox" {
		t.Fatal("partial delete committed")
	}
	exec(t, f.s, `UPDATE mail_threads SET folder='spam' WHERE id=$1::uuid`, id)
	in.ThreadIDs = []string{id}
	_, e = f.s.Place(ctx, f.reader, f.src.InboxID, in)
	must(t, e)
	if _, e = f.s.Place(ctx, f.other, f.src.InboxID, in); !errors.Is(e, errForbidden) {
		t.Fatal("read-only user deleted", e)
	}
	if _, e = f.s.Place(ctx, f.admin, newID(), in); !errors.Is(e, errNotFound) {
		t.Fatal("delete crossed inbox boundary", e)
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.reader)
	if _, e = f.s.Place(ctx, f.reader, f.src.InboxID, in); !errors.Is(e, errNotFound) {
		t.Fatal("revoked user deleted", e)
	}
	exec(t, f.s, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, f.src.InboxID)
	if _, e = f.s.Place(ctx, f.admin, f.src.InboxID, in); !errors.Is(e, errForbidden) {
		t.Fatal("inactive inbox deleted", e)
	}
}
