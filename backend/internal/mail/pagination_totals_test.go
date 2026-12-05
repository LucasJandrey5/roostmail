package mail

import (
	"context"
	"testing"
	"time"
)

func TestPaginationTotalsCountConversationsBeforeCursor(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	at := time.Now().UTC()
	for i := 0; i < 3; i++ {
		remote := newID()
		for j := 0; j < 2; j++ {
			m := msg(at.Add(time.Duration(i*2+j)*time.Minute), "inbound")
			m.Subject = ptr("Pagination needle")
			m.Text = ptr("A matching needle in this message")
			f.put(t, remote, m)
		}
	}
	// Six matching messages produce three conversation rows, including on page two.
	first, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 2)
	must(t, e)
	if first.TotalThreads != 3 || len(first.Items) != 2 || first.NextCursor == "" {
		t.Fatalf("unexpected first-page total: %+v", first)
	}
	next, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", first.NextCursor, 2)
	must(t, e)
	if next.TotalThreads != 3 || len(next.Items) != 1 || next.NextCursor != "" {
		t.Fatalf("continuation total was limited to remaining rows: %+v", next)
	}
	empty, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "trash", "", 2)
	must(t, e)
	if empty.TotalThreads != 0 || len(empty.Items) != 0 {
		t.Fatal(empty)
	}
	exec(t, f.s, `UPDATE mail_threads SET folder='archive' WHERE id=$1::uuid`, first.Items[0].ID)
	remaining, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 2)
	must(t, e)
	if remaining.TotalThreads != 2 {
		t.Fatal("folder total includes archive", remaining)
	}
	favorites, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "favorites", "", 2)
	must(t, e)
	if favorites.TotalThreads != 0 {
		t.Fatal(favorites)
	}
	drainSearch(t, f)
	for _, in := range []SearchInput{
		{Query: "needle"}, {Query: "needle", Sort: "newest"},
		{Query: "needle message"}, {Folder: "inbox"},
	} {
		expected := int64(3)
		if in.Folder == "inbox" {
			expected = 2
		}
		results, e := f.s.Search(ctx, f.reader, f.src.InboxID, in, "", 1)
		must(t, e)
		if results.TotalThreads != expected || results.NextCursor == "" {
			t.Fatalf("search total for %+v: %+v", in, results)
		}
		results, e = f.s.Search(ctx, f.reader, f.src.InboxID, in, results.NextCursor, 1)
		must(t, e)
		if results.TotalThreads != expected {
			t.Fatal("search continuation changed total", results)
		}
	}
	missing, e := f.s.Search(ctx, f.reader, f.src.InboxID, SearchInput{Query: "absentword"}, "", 1)
	must(t, e)
	if missing.TotalThreads != 0 || len(missing.Items) != 0 {
		t.Fatal(missing)
	}
}
