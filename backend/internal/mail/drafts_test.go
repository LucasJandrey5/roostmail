package mail

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

func draftInput(version, body string) DraftInput {
	return DraftInput{DraftContent: DraftContent{ToInput: "recipient@example.test", Subject: "Synthetic draft", Body: body}, Version: version, MutationID: newID()}
}
func TestPostgresDraftOwnershipReadinessAndReplyBoundary(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	inbox := f.src.InboxID
	id := newID()
	partial := draftInput("0", "")
	partial.ToInput = "incomplete address;"
	partial.Subject = ""
	d, e := f.s.SaveDraft(ctx, f.admin, inbox, id, partial)
	must(t, e)
	if d.Version != "1" || d.ToInput != partial.ToInput || d.OwnerID != f.admin || d.Outgoing != nil {
		t.Fatal("partial draft", d)
	}
	if _, e = f.s.Draft(ctx, f.reader, inbox, id); !errors.Is(e, errForbidden) {
		t.Fatal("read-only draft access", e)
	}
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=true WHERE inbox_id=$1::uuid`, inbox)
	if _, e = f.s.Draft(ctx, f.reader, inbox, id); !errors.Is(e, errNotFound) {
		t.Fatal("other member draft", e)
	}
	anotherAdmin := seedUser(t, f.s, "admin")
	if _, e = f.s.Draft(ctx, anotherAdmin, inbox, id); !errors.Is(e, errNotFound) {
		t.Fatal("other administrator draft", e)
	}
	p, e := f.s.Drafts(ctx, f.reader, inbox, "")
	must(t, e)
	if len(p.Items) != 0 {
		t.Fatal("private summary leaked")
	}
	if _, e = f.s.SaveDraft(ctx, f.reader, inbox, id, partial); !errors.Is(e, errNotFound) {
		t.Fatal("foreign UUID reused", e)
	}
	exec(t, f.s, `UPDATE provider_connections SET status='disconnected' WHERE id=$1::uuid`, f.cid)
	edited := draftInput("1", "Saved without a provider")
	edited.ToInput = ""
	d, e = f.s.SaveDraft(ctx, f.admin, inbox, id, edited)
	must(t, e)
	if d.Version != "2" {
		t.Fatal("offline save version")
	}
	status, e := f.s.Status(ctx, f.admin, inbox)
	must(t, e)
	if !status.Capabilities.Draft || status.Capabilities.Send {
		t.Fatal("draft/readiness independence", status.Capabilities)
	}
	// A reply may refer only to a local message in this same authorized inbox.
	exec(t, f.s, `UPDATE provider_connections SET status='connected' WHERE id=$1::uuid`, f.cid)
	m := msg(time.Now(), "inbound")
	thread := f.addThread(m)
	f.importAll(t)
	list, e := f.s.Threads(ctx, f.admin, inbox, "inbox", "", 10)
	must(t, e)
	reply := draftInput("0", "Reply body")
	reply.ReplyMessageID = list.Items[0].LatestMessageID
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, newID(), reply); e != nil {
		t.Fatal("authorized reply", thread, e)
	}
	reply.ReplyMessageID = newID()
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, newID(), reply); !errors.Is(e, errNotFound) {
		t.Fatal("foreign reply", e)
	}
	exec(t, f.s, `UPDATE inbox_memberships SET can_send=false WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, inbox, f.reader)
	if _, e = f.s.Drafts(ctx, f.reader, inbox, ""); !errors.Is(e, errForbidden) {
		t.Fatal("revoked send", e)
	}
	exec(t, f.s, `DELETE FROM inbox_memberships WHERE inbox_id=$1::uuid AND user_id=$2::uuid`, inbox, f.other)
	if _, e = f.s.SaveDraft(ctx, f.other, inbox, newID(), partial); !errors.Is(e, errNotFound) {
		t.Fatal("revoked assignment", e)
	}
	exec(t, f.s, `UPDATE inboxes SET active=false WHERE id=$1::uuid`, inbox)
	if _, e = f.s.Draft(ctx, f.admin, inbox, id); !errors.Is(e, errForbidden) {
		t.Fatal("inactive inbox", e)
	}
}

func TestPostgresDraftRevisionRetryRaceAndDiscard(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	inbox := f.src.InboxID
	id := newID()
	initial := draftInput("0", "First body")
	d, e := f.s.SaveDraft(ctx, f.admin, inbox, id, initial)
	must(t, e)
	again, e := f.s.SaveDraft(ctx, f.admin, inbox, id, initial)
	must(t, e)
	if again.Version != d.Version {
		t.Fatal("lost create response duplicated revision")
	}
	changed := initial
	changed.Body = "Different immutable operation"
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, id, changed); !errors.Is(e, errConflict) {
		t.Fatal("mutation content changed", e)
	}
	update := draftInput("1", "Second body")
	d, e = f.s.SaveDraft(ctx, f.admin, inbox, id, update)
	must(t, e)
	again, e = f.s.SaveDraft(ctx, f.admin, inbox, id, update)
	must(t, e)
	if again.Version != "2" {
		t.Fatal("lost update response")
	}
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, id, initial); !errors.Is(e, errConflict) {
		t.Fatal("stale create overwrote edit", e)
	}
	var group sync.WaitGroup
	results := make(chan error, 2)
	for _, body := range []string{"Tab A", "Tab B"} {
		group.Add(1)
		go func(body string) {
			defer group.Done()
			_, e := f.s.SaveDraft(ctx, f.admin, inbox, id, draftInput("2", body))
			results <- e
		}(body)
	}
	group.Wait()
	close(results)
	success, conflicts := 0, 0
	for e := range results {
		if e == nil {
			success++
		} else if errors.Is(e, errConflict) {
			conflicts++
		} else {
			t.Fatal(e)
		}
	}
	if success != 1 || conflicts != 1 {
		t.Fatal("concurrent edit", success, conflicts)
	}
	if e = f.s.DiscardDraft(ctx, f.admin, inbox, id, "2"); !errors.Is(e, errConflict) {
		t.Fatal("stale discard", e)
	}
	must(t, f.s.DiscardDraft(ctx, f.admin, inbox, id, "3"))
	must(t, f.s.DiscardDraft(ctx, f.admin, inbox, id, "3"))
	if _, e = f.s.Draft(ctx, f.admin, inbox, id); !errors.Is(e, errNotFound) {
		t.Fatal("discarded body visible", e)
	}
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, id, initial); !errors.Is(e, errConflict) {
		t.Fatal("late save resurrected discard", e)
	}
	var body string
	must(t, f.s.db.QueryRow(ctx, `SELECT body FROM mail_drafts WHERE id=$1::uuid`, id).Scan(&body))
	if body != "" {
		t.Fatal("discard retained text")
	}
}

func TestPostgresDraftSubmissionAtomicAndNoDuplicate(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	inbox := f.src.InboxID
	id := newID()
	exec(t, f.s, `INSERT INTO hostinger_mailboxes(source_id) VALUES($1::uuid)`, f.src.ID)
	initial := draftInput("0", "One synthetic submission")
	initial.CCInput = "cc@example.test"
	initial.BCCInput = "bcc@example.test"
	_, e := f.s.SaveDraft(ctx, f.admin, inbox, id, initial)
	must(t, e)
	if _, e = f.s.SendDraft(ctx, f.admin, inbox, id, "2"); !errors.Is(e, errConflict) {
		t.Fatal("unsaved revision submitted", e)
	}
	var group sync.WaitGroup
	results := make(chan Draft, 2)
	failures := make(chan error, 2)
	for range 2 {
		group.Add(1)
		go func() {
			defer group.Done()
			d, e := f.s.SendDraft(ctx, f.admin, inbox, id, "1")
			results <- d
			failures <- e
		}()
	}
	group.Wait()
	close(results)
	close(failures)
	for e := range failures {
		must(t, e)
	}
	outgoing := ""
	for d := range results {
		if d.State != "submitted" || d.Outgoing == nil || d.Version != "2" {
			t.Fatal("linked outcome", d)
		}
		if outgoing != "" && outgoing != d.Outgoing.ID {
			t.Fatal("two outgoing intents")
		}
		outgoing = d.Outgoing.ID
	}
	var count int
	must(t, f.s.db.QueryRow(ctx, `SELECT count(*) FROM mail_outgoing WHERE request_id=$1::uuid`, id).Scan(&count))
	if count != 1 {
		t.Fatal("duplicate submit", count)
	}
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, id, draftInput("2", "Changed after submission")); !errors.Is(e, errConflict) {
		t.Fatal("submitted content mutated", e)
	}
	exec(t, f.s, `UPDATE mail_outgoing SET state='uncertain' WHERE id=$1::uuid`, outgoing)
	d, e := f.s.SendDraft(ctx, f.admin, inbox, id, "1")
	must(t, e)
	if d.Outgoing.State != "uncertain" || d.Outgoing.ID != outgoing {
		t.Fatal("uncertain submission requeued")
	}
	p, e := f.s.Drafts(ctx, f.admin, inbox, "")
	must(t, e)
	if len(p.Items) != 1 {
		t.Fatal("unresolved outcome not recoverable")
	}
	if e = f.s.DiscardDraft(ctx, f.admin, inbox, id, "2"); !errors.Is(e, errConflict) {
		t.Fatal("unresolved send discarded", e)
	}
	exec(t, f.s, `UPDATE mail_outgoing SET state='accepted' WHERE id=$1::uuid`, outgoing)
	p, e = f.s.Drafts(ctx, f.admin, inbox, "")
	must(t, e)
	if len(p.Items) != 0 {
		t.Fatal("accepted submission still an editable draft")
	}
	d, e = f.s.Draft(ctx, f.admin, inbox, id)
	must(t, e)
	if d.Outgoing.State != "accepted" {
		t.Fatal("reload outcome")
	}
}

func TestPostgresDraftBoundsPaginationAndSubmissionRollback(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	inbox := f.src.InboxID
	for _, input := range []DraftInput{draftInput("-1", ""), draftInput("00", ""), draftInput("0", strings.Repeat("x", (48<<10)+1)), draftInput("0", "nul\x00")} {
		if _, e := f.s.SaveDraft(ctx, f.admin, inbox, newID(), input); !errors.Is(e, errInvalid) {
			t.Fatal("draft bounds", e)
		}
	}
	id := newID()
	initial := draftInput("0", "A draft without a ready source")
	_, e := f.s.SaveDraft(ctx, f.admin, inbox, id, initial)
	must(t, e)
	if _, e = f.s.SendDraft(ctx, f.admin, inbox, id, "1"); !errors.Is(e, errSource) {
		t.Fatal("unready send", e)
	}
	d, e := f.s.Draft(ctx, f.admin, inbox, id)
	must(t, e)
	if d.State != "active" || d.Version != "1" {
		t.Fatal("failed submission changed draft")
	}
	exec(t, f.s, `INSERT INTO mail_drafts(id,inbox_id,owner_id,mutation_id,subject) SELECT gen_random_uuid(),$1::uuid,$2::uuid,gen_random_uuid(),'Synthetic' FROM generate_series(1,99)`, inbox, f.admin)
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, newID(), initial); !errors.Is(e, errLarge) {
		t.Fatal("active draft limit", e)
	}
	// Quota must not prevent recovery of the original successful create.
	if _, e = f.s.SaveDraft(ctx, f.admin, inbox, id, initial); e != nil {
		t.Fatal("idempotent quota recovery", e)
	}
	p, e := f.s.Drafts(ctx, f.admin, inbox, "")
	must(t, e)
	if len(p.Items) != 50 || p.NextCursor == nil {
		t.Fatal("first page")
	}
	next, e := f.s.Drafts(ctx, f.admin, inbox, *p.NextCursor)
	must(t, e)
	if len(next.Items) != 50 || next.NextCursor != nil {
		t.Fatal("next page")
	}
	seen := map[string]bool{}
	for _, row := range append(p.Items, next.Items...) {
		if seen[row.ID] {
			t.Fatal("pagination duplicate")
		}
		seen[row.ID] = true
	}
	exec(t, f.s, `UPDATE users SET active=false WHERE id=$1::uuid`, f.admin)
	if _, e = f.s.Draft(ctx, f.admin, inbox, id); !errors.Is(e, errNotFound) {
		t.Fatal("inactive actor", e)
	}
}
