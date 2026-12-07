package mail

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPostgresInboxUnreadMessageCount(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	at := time.Now().Add(-time.Hour)
	remote := f.addThread(msg(at, "inbound"), msg(at, "inbound"), msg(at, "inbound"), msg(at, "outbound"))
	f.addThread(msg(at, "outbound"))
	for _, folder := range []string{"archive", "spam", "trash"} {
		outside := f.addThread(msg(at, "inbound"))
		f.f.folders[outside] = folder
	}
	f.importAll(t)
	for remote, folder := range f.f.folders {
		exec(t, f.s, `UPDATE mail_threads SET folder=$1 WHERE remote_thread_id=$2`, folder, remote)
	}
	// Stars do not pull unread mail from other placements into the Inbox badge.
	exec(t, f.s, `UPDATE mail_messages SET is_favorite=true WHERE inbox_id=$1::uuid`, f.src.InboxID)
	var thread, message string
	must(t, f.s.db.QueryRow(ctx, `SELECT thread_id::text,id::text FROM mail_messages WHERE remote_message_id=$1`, f.f.messages[remote][0].ID).Scan(&thread, &message))
	read := true
	_, err := f.s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &read, ExpectedVersion: "0", MessageIDs: []string{message}})
	must(t, err)
	assertCount := func(want int64) {
		t.Helper()
		for _, actor := range []string{f.reader, f.other} {
			status, err := f.s.Status(ctx, actor, f.src.InboxID)
			must(t, err)
			if status.UnreadMessages != want || status.TotalMessages != 8 || status.ReceivedMessages != 6 || status.SentMessages != 2 {
				t.Fatalf("Inbox unread count = %d, want %d; status: %+v", status.UnreadMessages, want, status)
			}
			for _, folder := range status.Folders {
				if folder.Folder != "inbox" && folder.Folder != "sent" && folder.UnreadThreads < 1 {
					t.Fatalf("excluded folder lost its unread state: %+v", folder)
				}
			}
		}
	}
	assertCount(2)
	for _, placement := range []struct {
		folder string
		want   int64
	}{{"archive", 0}, {"inbox", 2}} {
		_, err = f.s.Place(ctx, f.admin, f.src.InboxID, PlacementInput{Folder: placement.folder, ThreadIDs: []string{thread}})
		must(t, err)
		assertCount(placement.want)
	}
	folder := "inbox"
	_, err = f.s.BulkRead(ctx, f.other, f.src.InboxID, BulkReadInput{IsRead: &read, Folder: &folder})
	must(t, err)
	assertCount(0)
}

func TestPostgresFolderMessageCounts(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	empty, err := f.s.Status(ctx, f.reader, f.src.InboxID)
	must(t, err)
	for _, folder := range empty.Folders {
		if folder.TotalMessages != 0 {
			t.Fatal("nonzero empty folder", folder)
		}
	}
	if empty.FavoriteMessages != 0 {
		t.Fatal("nonzero empty favorites")
	}
	at := time.Now().Add(-time.Hour)
	mixed := f.addThread(msg(at, "inbound"), msg(at.Add(time.Minute), "outbound"), msg(at.Add(2*time.Minute), "outbound"))
	f.addThread(msg(at, "inbound"))
	archive := f.addThread(msg(at, "inbound"), msg(at.Add(time.Minute), "outbound"))
	spam := f.addThread(msg(at, "outbound"))
	trash := f.addThread(msg(at, "inbound"), msg(at.Add(time.Minute), "outbound"))
	f.importAll(t)
	for folder, remote := range map[string]string{"archive": archive, "spam": spam, "trash": trash} {
		exec(t, f.s, `UPDATE mail_threads SET folder=$1 WHERE remote_thread_id=$2`, folder, remote)
	}
	// Multiple favorites in one conversation must count individually, including trash.
	exec(t, f.s, `UPDATE mail_messages SET is_favorite=true WHERE thread_id IN (SELECT id FROM mail_threads WHERE remote_thread_id=ANY($1::text[]))`, []string{mixed, trash})
	// Reingesting the same canonical message must not increase any count.
	f.put(t, mixed, f.f.messages[mixed][0])
	status, err := f.s.Status(ctx, f.reader, f.src.InboxID)
	must(t, err)
	expected := map[string]int64{"inbox": 4, "sent": 3, "archive": 2, "spam": 1, "trash": 2}
	for _, folder := range status.Folders {
		if folder.TotalMessages != expected[folder.Folder] {
			t.Fatalf("%s: got %d want %d", folder.Folder, folder.TotalMessages, expected[folder.Folder])
		}
	}
	if status.FavoriteMessages != 5 || status.Folders[0].TotalThreads != 2 || status.Folders[1].TotalThreads != 2 {
		t.Fatal("message and conversation units confused", status)
	}
	// Shared reading changes unread counts for everyone, never message totals.
	exec(t, f.s, `INSERT INTO mail_shared_reads(message_id,inbox_id,thread_id) SELECT id,inbox_id,thread_id FROM mail_messages WHERE inbox_id=$1::uuid`, f.src.InboxID)
	read, err := f.s.Status(ctx, f.reader, f.src.InboxID)
	must(t, err)
	other, err := f.s.Status(ctx, f.other, f.src.InboxID)
	must(t, err)
	if read.UnreadMessages != 0 || other.UnreadMessages != 0 || read.FavoriteMessages != other.FavoriteMessages {
		t.Fatal("reading affected totals")
	}
	for i := range status.Folders {
		if read.Folders[i].TotalMessages != status.Folders[i].TotalMessages || other.Folders[i].TotalMessages != status.Folders[i].TotalMessages {
			t.Fatal("shared folder totals")
		}
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.reader)
	if _, err := f.s.Status(ctx, f.reader, f.src.InboxID); !errors.Is(err, errNotFound) {
		t.Fatal("revoked status access", err)
	}
}
