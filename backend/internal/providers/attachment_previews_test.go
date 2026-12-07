package providers

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/png"
	"roostmail/backend/internal/mailfiles"
	"testing"
)

func TestHostingerAttachmentPreviewBackfill(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(map[bool]string{false: "matching original", true: "changed original"}[changed], func(t *testing.T) {
			s, f, admin := hostingerSetup(t)
			ctx := context.Background()
			store, err := mailfiles.Open(t.TempDir(), 100<<20, 0)
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			s.WithFiles(store)
			var encoded bytes.Buffer
			if err := png.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 40, 20))); err != nil {
				t.Fatal(err)
			}
			raw := "From: sender@example.test\r\nTo: support@example.test\r\nSubject: Image\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=preview\r\n\r\n--preview\r\nContent-Type: text/plain\r\n\r\nBody\r\n--preview\r\nContent-Type: image/png\r\nContent-Disposition: attachment; filename=sample.png\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(encoded.Bytes()) + "\r\n--preview--\r\n"
			f.messages["ACone/INBOX"][1] = raw
			connection := hostingerConnection(t, s, admin, "one")
			runHostinger(t, s, "discovery")
			runHostinger(t, s, "history")
			binding := sourceFor(t, s, connection.ID)
			var mid string
			if err := s.db.QueryRow(ctx, `SELECT id::text FROM mail_messages WHERE source_id=$1::uuid`, binding.SourceID).Scan(&mid); err != nil {
				t.Fatal(err)
			}
			if countSQL(t, s, `SELECT count(*) FROM mail_attachments WHERE message_id=$1::uuid AND preview_png IS NOT NULL`, mid) != 1 {
				t.Fatal("initial preview not persisted")
			}
			if countSQL(t, s, `SELECT count(*) FROM mail_attachments WHERE message_id=$1::uuid AND file_key IS NOT NULL`, mid) != 1 {
				t.Fatal("new original not stored")
			}
			if _, err := s.db.Exec(ctx, `UPDATE mail_attachments SET file_key=NULL,file_sha256=NULL,file_size=NULL,preview_checked=false,thumbnail_png=NULL,preview_png=NULL WHERE message_id=$1::uuid`, mid); err != nil {
				t.Fatal(err)
			}
			if _, err := s.db.Exec(ctx, `INSERT INTO mail_attachment_preview_jobs(message_id) VALUES($1::uuid)`, mid); err != nil {
				t.Fatal(err)
			}
			if changed {
				f.messages["ACone/INBOX"][1] = raw + "changed"
				// Force provider fallback: a retained verified raw can recover
				// the old attachment even after its provider copy changes.
				var key string
				if err = s.db.QueryRow(ctx, `SELECT file_key FROM mail_raw_sources WHERE source_id=$1::uuid`, binding.SourceID).Scan(&key); err != nil {
					t.Fatal(err)
				}
				if err = store.Delete(key); err != nil {
					t.Fatal(err)
				}
			}
			if !changed {
				if _, err := s.db.Exec(ctx, `INSERT INTO hostinger_occurrences(source_id,folder,uid,digest,message_key,observed_at) SELECT source_id,'MISSING',999,digest,message_key,now()+interval '1 minute' FROM hostinger_occurrences WHERE source_id=$1::uuid LIMIT 1`, binding.SourceID); err != nil {
					t.Fatal(err)
				}
			}
			worked, err := s.ProcessAttachmentPreview(ctx)
			if err != nil || !worked {
				t.Fatal(worked, err)
			}
			count := countSQL(t, s, `SELECT count(*) FROM mail_attachments WHERE message_id=$1::uuid AND preview_png IS NOT NULL`, mid)
			if (!changed && count != 1) || (changed && count != 0) {
				t.Fatal("backfill digest boundary", count)
			}
			files := countSQL(t, s, `SELECT count(*) FROM mail_attachments WHERE message_id=$1::uuid AND file_key IS NOT NULL`, mid)
			if (!changed && files != 1) || (changed && files != 0) {
				t.Fatal("original backfill digest boundary", files)
			}
			if changed && countSQL(t, s, `SELECT attempts FROM mail_attachment_preview_jobs WHERE message_id=$1::uuid`, mid) != 3 {
				t.Fatal("changed original not terminal")
			}
			if countSQL(t, s, `SELECT count(*) FROM mail_shared_reads WHERE message_id=$1::uuid`, mid) != 0 {
				t.Fatal("backfill changed reading")
			}
		})
	}
}
