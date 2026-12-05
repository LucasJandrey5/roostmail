package mail

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPostgresConcurrentReadAndCommittedSnapshot(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	s := f.s
	at := time.Now().Add(-time.Hour)
	rt := f.addThread(msg(at, "inbound"), msg(at.Add(time.Minute), "inbound"))
	f.importAll(t)
	list, e := s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 10)
	must(t, e)
	thread := list.Items[0].ID
	page, e := s.Messages(ctx, f.reader, f.src.InboxID, thread, "", 1)
	must(t, e)
	ready := make(chan struct{})
	results := make(chan error, 2)
	seen := true
	for _, actor := range []string{f.reader, f.other} {
		go func() {
			<-ready
			_, e := s.Read(ctx, actor, f.src.InboxID, thread, ReadInput{IsRead: &seen, ExpectedVersion: "0", MessageIDs: []string{page.Items[0].ID}})
			results <- e
		}()
	}
	close(ready)
	success, conflict := 0, 0
	for range 2 {
		e := <-results
		if e == nil {
			success++
		} else if errors.Is(e, errConflict) {
			conflict++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflict != 1 {
		t.Fatal("CAS did not serialize", success, conflict)
	}
	// A pending insertion owns the inbox sequence until commit. A fresh reader sees
	// only committed sequence/content, including after the insert commits.
	tx, e := s.db.Begin(ctx)
	must(t, e)
	defer tx.Rollback(ctx)
	must(t, s.ingest(ctx, tx, f.src, IncomingThread{ID: rt, Folder: "inbox"}, msg(at.Add(-time.Hour), "inbound")))
	frozen, e := s.Messages(ctx, f.reader, f.src.InboxID, thread, "", 1)
	must(t, e)
	must(t, tx.Commit(ctx))
	continuation, e := s.Messages(ctx, f.reader, f.src.InboxID, thread, frozen.NextCursor, 1)
	must(t, e)
	if len(continuation.Items) != 1 || continuation.NextCursor != "" {
		t.Fatal("uncommitted sequence entered frozen snapshot")
	}
	read, e := s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &seen, ExpectedVersion: "1", SnapshotToken: frozen.SnapshotToken})
	must(t, e)
	if read.Thread.UnreadMessageCount != 1 {
		t.Fatal("snapshot consumed uncommitted arrival")
	}
	// Grant revocation holds the same authority row used by a write.
	revoke, e := s.db.Begin(ctx)
	must(t, e)
	defer revoke.Rollback(ctx)
	_, e = revoke.Exec(ctx, `SELECT id FROM inboxes WHERE id=$1::uuid FOR UPDATE`, f.src.InboxID)
	must(t, e)
	_, e = revoke.Exec(ctx, `DELETE FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, f.src.InboxID, f.reader)
	must(t, e)
	began := make(chan struct{})
	result := make(chan error, 1)
	go func() {
		close(began)
		_, e := s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &seen, ExpectedVersion: "2", MessageIDs: []string{page.Items[0].ID}})
		result <- e
	}()
	<-began
	must(t, revoke.Commit(ctx))
	if e = <-result; !errors.Is(e, errNotFound) {
		t.Fatal("revocation bypassed", e)
	}
}
