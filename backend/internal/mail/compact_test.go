package mail

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestPostgresCompactHeadersAndLazyBodies(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	remote := newID()
	at := time.Now().UTC().Add(-3 * time.Hour)
	for i := 0; i < 105; i++ {
		m := msg(at.Add(time.Duration(i)*time.Minute), "inbound")
		if i == 0 {
			m.Text = ptr(strings.Repeat("Private body ", 100000))
		}
		f.put(t, remote, m)
	}
	threads, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 10)
	must(t, e)
	thread := threads.Items[0].ID
	first, e := f.s.Headers(ctx, f.reader, f.src.InboxID, thread, "", "", 0)
	must(t, e)
	if len(first.Items) != 50 || first.Total != 105 || first.Offset != 0 || first.FocusID != first.Items[0].ID || first.ReadVersion != "0" {
		t.Fatal("opening range", first.Total, first.Offset, len(first.Items), first.FocusID)
	}
	encoded, e := json.Marshal(first)
	must(t, e)
	var header map[string]json.RawMessage
	must(t, json.Unmarshal(encoded, &header))
	var items []map[string]json.RawMessage
	must(t, json.Unmarshal(header["items"], &items))
	for _, field := range []string{"text", "html", "to", "cc", "bcc", "attachments", "content_state"} {
		if _, ok := items[0][field]; ok {
			t.Fatal("body metadata leaked", field)
		}
	}
	if len(encoded) > 50000 || len(*first.Items[0].Preview) > 240 {
		t.Fatal("unbounded header", len(encoded))
	}
	body, e := f.s.MessageBody(ctx, f.reader, f.src.InboxID, thread, first.FocusID, first.SnapshotToken)
	must(t, e)
	if body.Text == nil || len(*body.Text) < 100000 || body.IsRead {
		t.Fatal("lazy body changed or read")
	}
	later, e := f.s.Headers(ctx, f.reader, f.src.InboxID, thread, first.SnapshotToken, "", 100)
	must(t, e)
	if len(later.Items) != 5 || later.Offset != 100 || later.SnapshotToken != first.SnapshotToken {
		t.Fatal("range", later)
	}
	// Inserting before an existing range must not shift the frozen sequence.
	f.put(t, remote, msg(at.Add(-time.Minute), "inbound"))
	frozen, e := f.s.Headers(ctx, f.reader, f.src.InboxID, thread, first.SnapshotToken, "", 100)
	must(t, e)
	if frozen.Total != 105 || frozen.Items[0].ID != later.Items[0].ID {
		t.Fatal("snapshot shifted")
	}
	fresh, e := f.s.Headers(ctx, f.reader, f.src.InboxID, thread, "", "", 0)
	must(t, e)
	if _, e = f.s.MessageBody(ctx, f.reader, f.src.InboxID, thread, fresh.Items[0].ID, first.SnapshotToken); !errors.Is(e, errNotFound) {
		t.Fatal("late body entered snapshot", e)
	}
	// Personal first unread opens the relevant range without fetching earlier bodies.
	read := true
	ids := []string{}
	for _, h := range first.Items {
		ids = append(ids, h.ID)
	}
	ids = append(ids, fresh.Items[0].ID)
	_, e = f.s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &read, ExpectedVersion: "0", MessageIDs: ids})
	must(t, e)
	unread, e := f.s.Headers(ctx, f.reader, f.src.InboxID, thread, "", "", 0)
	must(t, e)
	if unread.Offset != 50 || unread.FocusID == first.FocusID || unread.Items[1].ID != unread.FocusID {
		t.Fatal("first unread range", unread.Offset, unread.FocusID)
	}
	// Explicit search anchors retain the same range and do not mutate reading.
	anchored, e := f.s.Headers(ctx, f.reader, f.src.InboxID, thread, "", later.Items[2].ID, 0)
	must(t, e)
	if anchored.Offset != 100 || anchored.FocusID != later.Items[2].ID || anchored.ReadVersion != "1" {
		t.Fatal("anchor", anchored.Offset, anchored.FocusID)
	}
	other, e := f.s.Headers(ctx, f.other, f.src.InboxID, thread, "", "", 0)
	must(t, e)
	if other.ReadVersion != "1" {
		t.Fatal("shared reading version differs")
	}
	_, e = f.s.Read(ctx, f.reader, f.src.InboxID, thread, ReadInput{IsRead: &read, ExpectedVersion: "1", SnapshotToken: fresh.SnapshotToken})
	must(t, e)
	latest, e := f.s.Headers(ctx, f.reader, f.src.InboxID, thread, "", "", 0)
	must(t, e)
	if latest.Offset != 100 || latest.FocusID != later.Items[4].ID || latest.ReadVersion != "2" {
		t.Fatal("all read latest", latest.Offset, latest.FocusID)
	}
	for _, offset := range []int{-50, 1, 150} {
		if _, e = f.s.Headers(ctx, f.reader, f.src.InboxID, thread, first.SnapshotToken, "", offset); !errors.Is(e, errInvalid) {
			t.Fatal("invalid range", offset, e)
		}
	}
	if _, e = f.s.Headers(ctx, f.reader, f.src.InboxID, thread, "", "", 50); !errors.Is(e, errInvalid) {
		t.Fatal("range without snapshot", e)
	}
	if _, e = f.s.Headers(ctx, f.other, f.src.InboxID, thread, first.SnapshotToken, "", 0); !errors.Is(e, errSnapshot) {
		t.Fatal("actor snapshot replay", e)
	}
	if _, e = f.s.MessageBody(ctx, f.other, f.src.InboxID, thread, first.FocusID, first.SnapshotToken); !errors.Is(e, errSnapshot) {
		t.Fatal("actor body replay", e)
	}
	if _, e = f.s.MessageBody(ctx, newID(), f.src.InboxID, thread, first.FocusID, first.SnapshotToken); e == nil {
		t.Fatal("unauthorized body")
	}
	if _, e = f.s.Headers(ctx, newID(), f.src.InboxID, thread, "", "", 0); e == nil {
		t.Fatal("unauthorized metadata")
	}
	if _, e = f.s.MessageBody(ctx, f.reader, f.src.InboxID, newID(), first.FocusID, first.SnapshotToken); e == nil {
		t.Fatal("foreign thread")
	}
	expired, e := f.s.parse(first.SnapshotToken, cursor{Kind: "snapshot", Actor: f.reader, Inbox: f.src.InboxID, Thread: thread})
	must(t, e)
	expired.Expires = f.s.now().Add(-time.Second).Unix()
	token, e := f.s.sign(expired)
	must(t, e)
	if _, e = f.s.MessageBody(ctx, f.reader, f.src.InboxID, thread, first.FocusID, token); !errors.Is(e, errSnapshot) {
		t.Fatal("expired body", e)
	}
	if _, e = f.s.Headers(ctx, f.reader, f.src.InboxID, thread, token, "", 0); !errors.Is(e, errSnapshot) {
		t.Fatal("expired metadata", e)
	}
}
