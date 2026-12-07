package mail

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"roostmail/backend/internal/mailfiles"
)

func TestPostgresComposeAttachmentLifecycleAndDispatch(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	store, e := mailfiles.Open(t.TempDir(), 100<<20, 0)
	must(t, e)
	defer store.Close()
	f.s.WithFiles(store)
	id := newID()
	input := draftInput("0", "Attachment message")
	_, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, input)
	must(t, e)
	fileID := newID()
	data := []byte("private\x00bytes\nLF\r\nCRLF\xff")
	file, e := f.s.UploadComposeFile(ctx, f.admin, f.src.InboxID, id, fileID, "café.txt", data)
	must(t, e)
	again, e := f.s.UploadComposeFile(ctx, f.admin, f.src.InboxID, id, fileID, "café.txt", data)
	must(t, e)
	if again != file {
		t.Fatal("upload replay changed metadata")
	}
	if _, e = f.s.UploadComposeFile(ctx, f.admin, f.src.InboxID, id, fileID, "café.txt", []byte("changed")); !errors.Is(e, errConflict) {
		t.Fatal("immutable upload changed", e)
	}
	input.Version = "1"
	input.MutationID = newID()
	input.AttachmentIDs = []string{strings.ToUpper(fileID)}
	saved, e := f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, input)
	must(t, e)
	loaded, e := f.s.Draft(ctx, f.admin, f.src.InboxID, id)
	must(t, e)
	if len(loaded.Attachments) != 1 || loaded.Attachments[0] != file {
		t.Fatal("reload metadata")
	}
	if _, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, input); e != nil {
		t.Fatal("lost membership response", e)
	}
	old := input
	old.AttachmentIDs = nil
	old.Version = saved.Version
	old.MutationID = newID()
	if _, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, old); !errors.Is(e, errConflict) {
		t.Fatal("old client erased attachments", e)
	}
	// Copies retain immutable private file references; removing the original does not erase the copy.
	copyID := newID()
	copyInput := input
	copyInput.Version = "0"
	copyInput.MutationID = newID()
	copied, e := f.s.SaveDraft(ctx, f.admin, f.src.InboxID, copyID, copyInput)
	must(t, e)
	input.Version = saved.Version
	input.MutationID = newID()
	input.AttachmentIDs = []string{}
	removed, e := f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, input)
	must(t, e)
	if len(removed.Attachments) != 0 {
		t.Fatal("remove failed")
	}
	exec(t, f.s, `UPDATE mail_compose_files SET created_at=now()-interval '25 hours'`)
	must(t, f.s.CleanupFiles(ctx))
	if _, e = f.s.Draft(ctx, f.admin, f.src.InboxID, copyID); e != nil {
		t.Fatal("cleanup erased retained copy", e)
	}
	exec(t, f.s, `INSERT INTO hostinger_mailboxes(source_id) VALUES($1::uuid)`, f.src.ID)
	sent, e := f.s.SendDraft(ctx, f.admin, f.src.InboxID, copyID, copied.Version)
	must(t, e)
	replay, e := f.s.SendDraft(ctx, f.admin, f.src.InboxID, copyID, copied.Version)
	must(t, e)
	if replay.Outgoing.ID != sent.Outgoing.ID {
		t.Fatal("duplicate attachment send")
	}
	dispatch, worked, e := f.s.ClaimOutgoing(ctx, newID())
	must(t, e)
	if !worked || dispatch.ID != sent.Outgoing.ID {
		t.Fatal("claim")
	}
	must(t, f.s.PrepareOutgoingAttachments(ctx, &dispatch))
	if len(dispatch.Payload.Attachments) != 1 || !bytes.Equal(dispatch.Payload.Attachments[0].Content, data) || dispatch.Payload.Attachments[0].ContentType != "application/octet-stream" {
		t.Fatal("attachment bytes or MIME changed")
	}
	must(t, f.s.RecheckDispatch(ctx, dispatch))
	must(t, f.s.FinishOutgoing(ctx, dispatch, "uncertain", "hostinger_send_uncertain"))
	must(t, f.s.CleanupFiles(ctx))
	if _, e = f.s.SendDraft(ctx, f.admin, f.src.InboxID, copyID, copied.Version); e != nil {
		t.Fatal("uncertain recovery", e)
	}
	// Removing the only active reference allows bounded staging GC, while outgoing refs survive.
	emptyID := newID()
	_, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, emptyID, draftInput("0", "Temporary"))
	must(t, e)
	empty, e := f.s.UploadComposeFile(ctx, f.admin, f.src.InboxID, emptyID, newID(), "empty.bin", []byte{})
	must(t, e)
	if empty.Size != 0 {
		t.Fatal("empty file")
	}
	exec(t, f.s, `UPDATE mail_compose_files SET created_at=now()-interval '25 hours' WHERE id=$1::uuid`, empty.ID)
	must(t, f.s.CleanupFiles(ctx))
	var count int
	must(t, f.s.db.QueryRow(ctx, `SELECT count(*) FROM mail_compose_files`).Scan(&count))
	if count != 1 {
		t.Fatal("staging GC or outgoing retention", count)
	}
}
func TestPostgresComposeAttachmentAuthorityBoundsAndCorruption(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	store, e := mailfiles.Open(t.TempDir(), 100<<20, 0)
	must(t, e)
	defer store.Close()
	f.s.WithFiles(store)
	id := newID()
	input := draftInput("0", "Bounds")
	_, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, input)
	must(t, e)
	if _, e = f.s.UploadComposeFile(ctx, f.reader, f.src.InboxID, id, newID(), "a.bin", []byte("private")); !errors.Is(e, errForbidden) {
		t.Fatal("read-only upload", e)
	}
	another := seedUser(t, f.s, "admin")
	if _, e = f.s.UploadComposeFile(ctx, another, f.src.InboxID, id, newID(), "a.bin", nil); !errors.Is(e, errNotFound) {
		t.Fatal("other admin draft upload", e)
	}
	for _, name := range []string{"", "../a.txt", "a\\b", "nul\x00.txt", strings.Repeat("é", 128)} {
		if _, e = f.s.UploadComposeFile(ctx, f.admin, f.src.InboxID, id, newID(), name, nil); !errors.Is(e, errInvalid) {
			t.Fatal("filename accepted", e)
		}
	}
	if _, e = f.s.UploadComposeFile(ctx, f.admin, f.src.InboxID, id, newID(), "large.bin", make([]byte, ComposeFileLimit+1)); !errors.Is(e, errLarge) {
		t.Fatal("file bound", e)
	}
	file, e := f.s.UploadComposeFile(ctx, f.admin, f.src.InboxID, id, newID(), "a.bin", []byte("original"))
	must(t, e)
	foreign := draftInput("0", "Foreign")
	foreign.AttachmentIDs = []string{file.ID}
	if _, e = f.s.SaveDraft(ctx, another, f.src.InboxID, newID(), foreign); !errors.Is(e, errInvalid) {
		t.Fatal("foreign attachment adoption", e)
	}
	input.Version = "1"
	input.MutationID = newID()
	input.AttachmentIDs = []string{file.ID, strings.ToUpper(file.ID)}
	if _, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, input); !errors.Is(e, errInvalid) {
		t.Fatal("duplicate IDs", e)
	}
	input.AttachmentIDs = make([]string, 21)
	for i := range input.AttachmentIDs {
		input.AttachmentIDs[i] = newID()
	}
	if _, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, input); !errors.Is(e, errInvalid) {
		t.Fatal("count bound", e)
	}
	big1, e := f.s.UploadComposeFile(ctx, f.admin, f.src.InboxID, id, newID(), "big1", make([]byte, ComposeFileLimit))
	must(t, e)
	big2, e := f.s.UploadComposeFile(ctx, f.admin, f.src.InboxID, id, newID(), "big2", make([]byte, ComposeFileLimit))
	must(t, e)
	input.AttachmentIDs = []string{big1.ID, big2.ID, file.ID}
	if _, e = f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, input); !errors.Is(e, errLarge) {
		t.Fatal("aggregate bound", e)
	}
	input.AttachmentIDs = []string{file.ID}
	saved, e := f.s.SaveDraft(ctx, f.admin, f.src.InboxID, id, input)
	must(t, e)
	exec(t, f.s, `INSERT INTO hostinger_mailboxes(source_id) VALUES($1::uuid)`, f.src.ID)
	_, e = f.s.SendDraft(ctx, f.admin, f.src.InboxID, id, saved.Version)
	must(t, e)
	dispatch, worked, e := f.s.ClaimOutgoing(ctx, newID())
	must(t, e)
	if !worked {
		t.Fatal("claim")
	}
	var key string
	must(t, f.s.db.QueryRow(ctx, `SELECT file_key FROM mail_compose_files WHERE id=$1::uuid`, file.ID).Scan(&key))
	must(t, store.Delete(key))
	if e = f.s.PrepareOutgoingAttachments(ctx, &dispatch); !errors.Is(e, errSource) {
		t.Fatal("missing file silently omitted", e)
	}
}
