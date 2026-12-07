package mail

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSharedReadingSelectionAndAllPages(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for i := range 55 {
		f.addThread(msg(time.Now().Add(time.Duration(i)*time.Second), "inbound"), msg(time.Now(), "inbound"), msg(time.Now(), "outbound"))
	}
	f.importAll(t)
	inbox := f.src.InboxID
	page, e := f.s.Threads(ctx, f.reader, inbox, "inbox", "", 50)
	must(t, e)
	if page.NextCursor == "" {
		t.Fatal("fixture must cover multiple pages")
	}
	ids := []string{page.Items[0].ID, page.Items[1].ID}
	read, unread := true, false
	result, e := f.s.BulkRead(ctx, f.reader, inbox, BulkReadInput{IsRead: &read, ThreadIDs: ids})
	must(t, e)
	if result.ChangedMessages != 4 || len(result.Threads) != 2 {
		t.Fatal("selected result", result)
	}
	other, e := f.s.Status(ctx, f.other, inbox)
	must(t, e)
	if other.UnreadMessages != 106 {
		t.Fatal("not shared", other.UnreadMessages)
	}
	for _, thread := range result.Threads {
		if thread.HasUnread || thread.ReadVersion != "1" {
			t.Fatal("selected summary", thread)
		}
	}
	// A duplicate request has no extra read rows and still establishes intent.
	again, e := f.s.BulkRead(ctx, f.other, inbox, BulkReadInput{IsRead: &read, ThreadIDs: ids})
	must(t, e)
	if again.ChangedMessages != 0 || again.Threads[0].ReadVersion != "2" {
		t.Fatal("repeat", again)
	}
	_, e = f.s.BulkRead(ctx, f.reader, inbox, BulkReadInput{IsRead: &unread, ThreadIDs: ids})
	must(t, e)
	stale, e := f.s.Messages(ctx, f.other, inbox, ids[0], "", 10)
	must(t, e)
	if !stale.Thread.HasUnread || stale.ReadVersion != "3" {
		t.Fatal("unread did not reach another reader")
	}
	_, e = f.s.Read(ctx, f.other, inbox, ids[0], ReadInput{IsRead: &read, ExpectedVersion: "2", MessageIDs: []string{stale.Items[0].ID}})
	if !errors.Is(e, errConflict) {
		t.Fatal("old display reversed unread", e)
	}
	// Validate the complete selection before writing anything.
	_, e = f.s.BulkRead(ctx, f.reader, inbox, BulkReadInput{IsRead: &read, ThreadIDs: []string{ids[0], newID()}})
	if !errors.Is(e, errNotFound) {
		t.Fatal("mixed selection", e)
	}
	unchanged, e := f.s.Status(ctx, f.reader, inbox)
	must(t, e)
	if unchanged.UnreadMessages != 110 {
		t.Fatal("partial write")
	}
	foreignInbox, foreignSource := newID(), newID()
	exec(t, f.s, `INSERT INTO inboxes(id,name) VALUES($1::uuid,'Foreign')`, foreignInbox)
	exec(t, f.s, `INSERT INTO mail_sources(id,inbox_id,connection_id,provider,remote_inbox_id) VALUES($1::uuid,$2::uuid,$3::uuid,'hostinger','foreign')`, foreignSource, foreignInbox, f.cid)
	must(t, f.s.Ingest(ctx, foreignSource, 1, 1, IncomingThread{ID: newID(), Folder: "inbox"}, msg(time.Now(), "inbound")))
	foreign, e := f.s.Threads(ctx, f.admin, foreignInbox, "inbox", "", 10)
	must(t, e)
	if _, e = f.s.BulkRead(ctx, f.admin, inbox, BulkReadInput{IsRead: &read, ThreadIDs: []string{ids[0], foreign.Items[0].ID}}); !errors.Is(e, errNotFound) {
		t.Fatal("cross-inbox target accepted", e)
	}
	folder := "inbox"
	all, e := f.s.BulkRead(ctx, f.reader, inbox, BulkReadInput{IsRead: &read, Folder: &folder})
	must(t, e)
	if all.ChangedMessages != 110 || len(all.Threads) != 0 {
		t.Fatal("all-page operation", all)
	}
	other, e = f.s.Status(ctx, f.other, inbox)
	must(t, e)
	if other.UnreadMessages != 0 {
		t.Fatal("off-page mail remained unread")
	}
	// Later arrivals remain unread, and another member sees them immediately.
	f.put(t, f.f.threads[0], msg(time.Now().Add(time.Hour), "inbound"))
	other, e = f.s.Status(ctx, f.other, inbox)
	must(t, e)
	if other.UnreadMessages != 1 {
		t.Fatal("new arrival consumed by old operation")
	}
	for _, input := range []BulkReadInput{
		{IsRead: &read}, {IsRead: &read, ThreadIDs: []string{}},
		{IsRead: &read, ThreadIDs: []string{ids[0], ids[0]}},
		{IsRead: &unread, Folder: &folder},
		{IsRead: &read, Folder: &folder, ThreadIDs: ids},
	} {
		if _, e := f.s.BulkRead(ctx, f.reader, inbox, input); !errors.Is(e, errInvalid) {
			t.Fatal("invalid target", input, e)
		}
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.reader)
	if _, e := f.s.BulkRead(ctx, f.reader, inbox, BulkReadInput{IsRead: &read, Folder: &folder}); !errors.Is(e, errNotFound) {
		t.Fatal("revoked write", e)
	}
}

func TestSharedReadingFolderScopeAndMigration(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for range 3 {
		f.addThread(msg(time.Now(), "inbound"))
	}
	f.importAll(t)
	page, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 10)
	must(t, e)
	first, second, third := page.Items[0], page.Items[1], page.Items[2]
	exec(t, f.s, `UPDATE mail_threads SET folder='spam' WHERE id=$1::uuid`, third.ID)
	// Test the upgrade against actual personal records from two people.
	_, e = f.goose.DownTo(ctx, 18)
	must(t, e)
	for i, actor := range []string{f.reader, f.other} {
		message := []string{first.LatestMessageID, second.LatestMessageID}[i]
		exec(t, f.s, `INSERT INTO mail_message_reads(user_id,message_id,inbox_id,thread_id) SELECT $1::uuid,id,inbox_id,thread_id FROM mail_messages WHERE id=$2::uuid`, actor, message)
		exec(t, f.s, `INSERT INTO mail_thread_read_versions(user_id,inbox_id,thread_id,version) SELECT $1::uuid,inbox_id,thread_id,4 FROM mail_messages WHERE id=$2::uuid`, actor, message)
	}
	_, e = f.goose.Up(ctx)
	must(t, e)
	status, e := f.s.Status(ctx, f.other, f.src.InboxID)
	must(t, e)
	if status.UnreadMessages != 0 || status.Folders[3].UnreadThreads != 1 {
		t.Fatal("migration lost existing reads", status)
	}
	headers, e := f.s.Headers(ctx, f.reader, f.src.InboxID, first.ID, "", "", 0)
	must(t, e)
	if headers.ReadVersion != "5" || !headers.Items[0].IsRead {
		t.Fatal("migration version", headers)
	}
	read, unread := true, false
	_, e = f.s.BulkRead(ctx, f.reader, f.src.InboxID, BulkReadInput{IsRead: &unread, ThreadIDs: []string{first.ID, second.ID}})
	must(t, e)
	folder := "inbox"
	_, e = f.s.BulkRead(ctx, f.reader, f.src.InboxID, BulkReadInput{IsRead: &read, Folder: &folder})
	must(t, e)
	status, e = f.s.Status(ctx, f.other, f.src.InboxID)
	must(t, e)
	if status.UnreadMessages != 0 || status.Folders[3].UnreadThreads != 1 {
		t.Fatal("folder operation included spam")
	}
	for _, folder := range []string{"sent", "favorites", "trash"} {
		_, e = f.s.BulkRead(ctx, f.reader, f.src.InboxID, BulkReadInput{IsRead: &read, Folder: &folder})
		must(t, e)
	}
}

func TestSharedReadingFrequentWordSearch(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for range 4 {
		m := msg(time.Now(), "inbound")
		m.Text = ptr("contract")
		f.addThread(m)
	}
	f.importAll(t)
	drainSearch(t, f)
	// Select the frequent-word optimization without a large synthetic corpus.
	exec(t, f.s, `UPDATE mail_search_terms SET documents=1000 WHERE term='contract'`)
	in := SearchInput{Query: "contract", Unread: true}
	first, e := f.s.Search(ctx, f.reader, f.src.InboxID, in, "", 1)
	must(t, e)
	if first.TotalThreads != 4 || len(first.Items) != 1 || first.NextCursor == "" {
		t.Fatal("search fixture", first)
	}
	read := true
	_, e = f.s.BulkRead(ctx, f.other, f.src.InboxID, BulkReadInput{IsRead: &read, ThreadIDs: []string{first.Items[0].Thread.ID}})
	must(t, e)
	if _, e = f.s.Search(ctx, f.reader, f.src.InboxID, in, first.NextCursor, 1); !errors.Is(e, errStale) {
		t.Fatal("teammate reading did not stale search", e)
	}
	next, e := f.s.Search(ctx, f.reader, f.src.InboxID, in, "", 1)
	must(t, e)
	if next.TotalThreads != 3 || len(next.Items) != 1 || next.Items[0].Thread.ID == first.Items[0].Thread.ID {
		t.Fatal("frequent-word search ignored shared reading", next)
	}
}
