package mail

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPostgresMessageStartUnreadOrLatest(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	remote := newID()
	at := time.Now().UTC().Add(-time.Hour)
	for i := 0; i < 15; i++ {
		direction := "inbound"
		if i == 14 {
			direction = "outbound"
		}
		f.put(t, remote, msg(at.Add(time.Duration(i)*time.Minute), direction))
	}
	threads, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 10)
	must(t, e)
	thread := threads.Items[0].ID
	all, e := f.s.Messages(ctx, f.reader, f.src.InboxID, thread, "", 50)
	must(t, e)
	if len(all.Items) != 15 {
		t.Fatal("fixture", len(all.Items))
	}
	ids := []string{}
	for _, item := range all.Items[:12] {
		ids = append(ids, item.ID)
	}
	read := true
	_, e = f.s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &read, ExpectedVersion: "0", MessageIDs: ids})
	must(t, e)
	selectStart := MessageSelection{Start: "unread_or_latest"}
	page, e := f.s.Messages(ctx, f.reader, f.src.InboxID, thread, "", 2, selectStart)
	must(t, e)
	if len(page.Items) != 2 || page.Items[0].ID != all.Items[12].ID || page.PreviousCursor == "" || page.NextCursor == "" || page.ReadVersion != "1" {
		t.Fatal("first unread beyond ten", page)
	}
	// Every reader starts at the shared first unread message.
	other, e := f.s.Messages(ctx, f.other, f.src.InboxID, thread, "", 2, selectStart)
	must(t, e)
	if other.Items[0].ID != all.Items[12].ID || other.PreviousCursor == "" {
		t.Fatal("shared selection", other)
	}
	// Late historical inserts cannot enter the earlier or later continuation.
	f.put(t, remote, msg(at.Add(12500*time.Millisecond), "inbound"))
	earlier, e := f.s.Messages(ctx, f.reader, f.src.InboxID, thread, page.PreviousCursor, 2)
	must(t, e)
	if len(earlier.Items) != 2 || earlier.Items[0].ID != all.Items[10].ID || earlier.SnapshotToken != page.SnapshotToken {
		t.Fatal("earlier snapshot", earlier)
	}
	later, e := f.s.Messages(ctx, f.reader, f.src.InboxID, thread, page.NextCursor, 2)
	must(t, e)
	if len(later.Items) != 1 || later.Items[0].ID != all.Items[14].ID || later.SnapshotToken != page.SnapshotToken {
		t.Fatal("later snapshot", later)
	}
	// Mark the remaining messages, including the late insert, read for the inbox.
	latestSnapshot, e := f.s.Messages(ctx, f.reader, f.src.InboxID, thread, "", 50)
	must(t, e)
	_, e = f.s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &read, ExpectedVersion: "1", SnapshotToken: latestSnapshot.SnapshotToken})
	must(t, e)
	latest, e := f.s.Messages(ctx, f.reader, f.src.InboxID, thread, "", 10, selectStart)
	must(t, e)
	if len(latest.Items) != 1 || latest.Items[0].ID != all.Items[14].ID || latest.NextCursor != "" || latest.PreviousCursor == "" {
		t.Fatal("latest", latest)
	}
	for _, selection := range []MessageSelection{{Start: "unknown"}, {Start: "unread_or_latest", Anchor: all.Items[0].ID}} {
		if _, e := f.s.Messages(ctx, f.reader, f.src.InboxID, thread, "", 2, selection); !errors.Is(e, errInvalid) {
			t.Fatal("invalid selection", e)
		}
	}
	if _, e := f.s.Messages(ctx, f.reader, f.src.InboxID, thread, page.NextCursor, 2, selectStart); !errors.Is(e, errInvalid) {
		t.Fatal("selector with cursor", e)
	}
	if _, e := f.s.Messages(ctx, newID(), f.src.InboxID, thread, "", 2, selectStart); e == nil {
		t.Fatal("unauthorized selection")
	}
}
