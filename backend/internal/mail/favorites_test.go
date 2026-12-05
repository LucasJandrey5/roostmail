package mail

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestPostgresSharedInboxFavorites(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=true WHERE user_id=ANY($1::uuid[])`, []string{f.reader, f.other})
	at := time.Now().Add(-time.Hour)
	old := msg(at, "inbound")
	old.Subject, old.Text = ptr("Favorite original"), ptr("originalneedle")
	newer := msg(at.Add(time.Minute), "outbound")
	newer.Subject, newer.Text = ptr("Latest reply"), ptr("replyneedle")
	remote := f.addThread(old, newer)
	f.addThread(msg(at.Add(time.Hour), "inbound"))
	f.importAll(t)
	drainSearch(t, f)
	list, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", "", 1)
	must(t, e)
	var thread string
	must(t, f.s.db.QueryRow(ctx, `SELECT id::text FROM mail_threads WHERE remote_thread_id=$1`, remote).Scan(&thread))
	page, e := f.s.Messages(ctx, f.reader, f.src.InboxID, thread, "", 10)
	must(t, e)
	first, last := page.Items[0].ID, page.Items[1].ID
	if page.Thread.LatestMessageID != last || page.Thread.FavoriteMessageID != nil || page.Items[0].IsFavorite {
		t.Fatal("unexpected initial favorite state")
	}
	yes, no := true, false
	set, e := f.s.Favorite(ctx, f.reader, f.src.InboxID, first, FavoriteInput{IsFavorite: &yes})
	must(t, e)
	if set.Thread.FavoriteMessageID == nil || *set.Thread.FavoriteMessageID != first || !set.Thread.HasUnread || set.Thread.Folder != "inbox" {
		t.Fatal("favorite lost placement, unread, or the selected message", set)
	}
	again, e := f.s.Favorite(ctx, f.other, f.src.InboxID, first, FavoriteInput{IsFavorite: &yes})
	must(t, e)
	if again.ListRevision != set.ListRevision {
		t.Fatal("idempotent favorite changed revision")
	}
	for _, user := range []string{f.reader, f.other, f.admin} {
		favorites, e := f.s.Threads(ctx, user, f.src.InboxID, "favorites", "", 10)
		must(t, e)
		if len(favorites.Items) != 1 || favorites.Items[0].ID != thread {
			t.Fatal("favorite is not shared within its inbox", favorites)
		}
		p, e := f.s.Messages(ctx, user, f.src.InboxID, thread, "", 10)
		must(t, e)
		if !p.Items[0].IsFavorite || p.Items[0].IsRead || p.ReadVersion != "0" || p.Items[1].IsFavorite {
			t.Fatal("favorite mutated reading or another message", p)
		}
	}
	if _, e = f.s.Threads(ctx, f.reader, f.src.InboxID, "inbox", list.NextCursor, 1); !errors.Is(e, errStale) {
		t.Fatal("favorite did not invalidate an old continuation", e)
	}
	for query, expected := range map[string]int{"originalneedle": 1, "replyneedle": 0} {
		p, e := f.s.Search(ctx, f.other, f.src.InboxID, SearchInput{Query: query, Folder: "favorites"}, "", 10)
		must(t, e)
		if len(p.Items) != expected {
			t.Fatalf("favorite search crossed messages for %s: %+v", query, p)
		}
	}
	// Provider refresh and a new reply preserve the local favorite.
	f.put(t, remote, old)
	f.put(t, remote, msg(at.Add(2*time.Minute), "inbound"))
	page, e = f.s.Messages(ctx, f.other, f.src.InboxID, thread, "", 10)
	must(t, e)
	if !page.Items[0].IsFavorite || page.Items[2].IsFavorite {
		t.Fatal("ingestion overwrote favorites")
	}
	_, e = f.s.Favorite(ctx, f.other, f.src.InboxID, last, FavoriteInput{IsFavorite: &yes})
	must(t, e)
	_, e = f.s.Favorite(ctx, f.reader, f.src.InboxID, first, FavoriteInput{IsFavorite: &no})
	must(t, e)
	favorites, e := f.s.Threads(ctx, f.reader, f.src.InboxID, "favorites", "", 10)
	must(t, e)
	if len(favorites.Items) != 1 || *favorites.Items[0].FavoriteMessageID != last {
		t.Fatal("removing one favorite removed the whole conversation")
	}
	exec(t, f.s, `UPDATE mail_threads SET folder='trash' WHERE id=$1::uuid`, thread)
	favorites, e = f.s.Threads(ctx, f.other, f.src.InboxID, "favorites", "", 10)
	must(t, e)
	if len(favorites.Items) != 1 || favorites.Items[0].Folder != "trash" {
		t.Fatal("favorite moved or excluded stored trash")
	}
	_, e = f.s.Favorite(ctx, f.other, f.src.InboxID, last, FavoriteInput{IsFavorite: &no})
	must(t, e)
	favorites, e = f.s.Threads(ctx, f.admin, f.src.InboxID, "favorites", "", 10)
	must(t, e)
	if len(favorites.Items) != 0 {
		t.Fatal("last favorite not removed")
	}
	// An explicit grant is required even if the local message ID is known.
	secondInbox := newID()
	exec(t, f.s, `INSERT INTO inboxes(id,name) VALUES($1::uuid,'Other inbox')`, secondInbox)
	exec(t, f.s, `INSERT INTO inbox_memberships(inbox_id,user_id,can_send) VALUES($1::uuid,$2::uuid,true)`, secondInbox, f.reader)
	if _, e = f.s.Favorite(ctx, f.reader, secondInbox, first, FavoriteInput{IsFavorite: &yes}); !errors.Is(e, errNotFound) {
		t.Fatal("favorite crossed two authorized inboxes", e)
	}
	status, e := f.s.Status(ctx, f.reader, f.src.InboxID)
	must(t, e)
	if !status.Capabilities.SharedState || status.Capabilities.Send {
		t.Fatal("shared organization depends on provider sending readiness", status.Capabilities)
	}
	stranger := seedUser(t, f.s, "member")
	for _, target := range []struct{ actor, inbox, message string }{
		{stranger, f.src.InboxID, first}, {f.reader, newID(), first}, {f.reader, f.src.InboxID, newID()},
	} {
		if _, e = f.s.Favorite(ctx, target.actor, target.inbox, target.message, FavoriteInput{IsFavorite: &yes}); !errors.Is(e, errNotFound) {
			t.Fatal("unauthorized favorite", e)
		}
	}
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=false WHERE user_id=$1::uuid`, f.reader)
	if _, e = f.s.Favorite(ctx, f.reader, f.src.InboxID, first, FavoriteInput{IsFavorite: &yes}); !errors.Is(e, errForbidden) {
		t.Fatal("read-only member changed shared favorite", e)
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE user_id=$1::uuid`, f.reader)
	if _, e = f.s.Favorite(ctx, f.reader, f.src.InboxID, first, FavoriteInput{IsFavorite: &yes}); !errors.Is(e, errNotFound) {
		t.Fatal("revoked reader changed favorite", e)
	}
	exec(t, f.s, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, f.src.InboxID)
	if _, e = f.s.Favorite(ctx, f.other, f.src.InboxID, first, FavoriteInput{IsFavorite: &yes}); !errors.Is(e, errNotFound) {
		t.Fatal("inactive inbox allowed member mutation", e)
	}
	_, e = f.s.Favorite(ctx, f.admin, f.src.InboxID, first, FavoriteInput{IsFavorite: &yes})
	if !errors.Is(e, errForbidden) {
		t.Fatal("inactive inbox allowed shared mutation", e)
	}
}
