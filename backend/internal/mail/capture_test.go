package mail

import (
	"context"
	"errors"
	"testing"
)

func TestCaptureAuthorityAndIndependentPagination(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, f.src.InboxID, f.other)
	exec(t, f.s, `INSERT INTO mail_capture_items(source_id,inbox_id,generation,source_generation,folder,uid,destination,metadata,occurred_at) SELECT $1::uuid,$2::uuid,1,1,'INBOX',n,'inbox','{"subject":"Pending mail","from":"sender@example.test"}',now()-n*interval '1 minute' FROM generate_series(1,3)n`, f.src.ID, f.src.InboxID)
	p, e := f.s.Capture(ctx, f.reader, f.src.InboxID, "inbox", "", 2)
	must(t, e)
	if p.Total != 3 || len(p.Items) != 2 || p.NextCursor == "" {
		t.Fatal(p)
	}
	next, e := f.s.Capture(ctx, f.reader, f.src.InboxID, "inbox", p.NextCursor, 2)
	must(t, e)
	if len(next.Items) != 1 || next.Items[0].ID == p.Items[0].ID {
		t.Fatal("capture continuation", next)
	}
	if _, e = f.s.Capture(ctx, f.other, f.src.InboxID, "inbox", "", 2); !errors.Is(e, errNotFound) {
		t.Fatal("foreign member", e)
	}
	if _, e = f.s.Capture(ctx, f.admin, f.src.InboxID, "inbox", p.NextCursor, 2); !errors.Is(e, errCursor) {
		t.Fatal("foreign actor cursor", e)
	}
	if _, e = f.s.Capture(ctx, f.reader, f.src.InboxID, "spam", p.NextCursor, 2); !errors.Is(e, errCursor) {
		t.Fatal("foreign folder cursor", e)
	}
	exec(t, f.s, `UPDATE mail_inbox_state SET capture_revision=capture_revision+1 WHERE inbox_id=$1::uuid`, f.src.InboxID)
	if _, e = f.s.Capture(ctx, f.reader, f.src.InboxID, "inbox", p.NextCursor, 2); !errors.Is(e, errStale) {
		t.Fatal("stale capture", e)
	}
	exec(t, f.s, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, f.src.InboxID)
	if _, e = f.s.Capture(ctx, f.reader, f.src.InboxID, "inbox", "", 2); !errors.Is(e, errNotFound) {
		t.Fatal("inactive member", e)
	}
	if _, e = f.s.Capture(ctx, f.admin, f.src.InboxID, "inbox", "", 2); e != nil {
		t.Fatal("administrator retained observation", e)
	}
}
