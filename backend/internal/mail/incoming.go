package mail

import (
	"context"
	"strings"
	"time"
	"unicode"
)

type IncomingThread struct {
	ID         string    `json:"id"`
	Subject    *string   `json:"subject"`
	Folder     string    `json:"folder"`
	ReceivedAt time.Time `json:"received_at"`
}
type IncomingAttachment struct {
	Original    *OriginalAttachment `json:"-"`
	Preview     *AttachmentPreview  `json:"-"`
	ID          string              `json:"id"`
	Filename    *string             `json:"filename"`
	Size        *int64              `json:"size"`
	ContentType *string             `json:"content_type"`
	ContentID   *string             `json:"content_id"`
}
type IncomingMessage struct {
	CaptureClaimID    string               `json:"-"`
	CaptureClaimToken string               `json:"-"`
	ContentError      string               `json:"-"`
	CaptureRawID      string               `json:"-"`
	CaptureFolder     string               `json:"-"`
	CaptureUID        int64                `json:"-"`
	ID                string               `json:"id"`
	Direction         string               `json:"direction"`
	From              *string              `json:"from"`
	To                []string             `json:"to"`
	CC                []string             `json:"cc"`
	BCC               []string             `json:"bcc"`
	ReplyTo           []string             `json:"reply_to"`
	Subject           *string              `json:"subject"`
	MessageID         *string              `json:"message_id"`
	Text              *string              `json:"text"`
	HTML              *string              `json:"html"`
	Attachments       []IncomingAttachment `json:"attachments"`
	ReceivedAt        time.Time            `json:"received_at"`
}

type source struct{ ID, InboxID string }

func validRemoteID(v string) bool {
	return len(v) > 0 && len(v) <= 512 && strings.IndexFunc(v, unicode.IsControl) < 0
}

// Ingest is the common transactional boundary for future provider workers.
// Both generations fence stale work. History and event workers can call it
// independently; a short inbox lock serializes identity/sequence updates only.
func (s *Service) Ingest(ctx context.Context, sourceID string, sourceGeneration, connectionGeneration int64, thread IncomingThread, message IncomingMessage) error {
	if !validID(sourceID) || sourceGeneration < 1 || connectionGeneration < 1 {
		return errInvalid
	}
	if _, _, _, err := prepare(message); err != nil {
		return err
	}
	s.StageFiles(ctx, sourceID, &message)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	var cid string
	if err = tx.QueryRow(ctx, `SELECT connection_id::text FROM mail_sources WHERE id=$1::uuid`, sourceID).Scan(&cid); err != nil {
		return rowError(err)
	}
	var available bool
	if err = tx.QueryRow(ctx, `SELECT generation=$2 AND status='connected' AND credential IS NOT NULL FROM provider_connections WHERE id=$1::uuid FOR SHARE`, cid, connectionGeneration).Scan(&available); err != nil {
		return rowError(err)
	}
	if !available {
		return errSource
	}
	var src source
	if err = tx.QueryRow(ctx, `SELECT s.id::text,s.inbox_id::text,i.active AND s.generation=$2 FROM mail_sources s JOIN inboxes i ON i.id=s.inbox_id WHERE s.id=$1::uuid FOR UPDATE OF s FOR SHARE OF i`, sourceID, sourceGeneration).Scan(&src.ID, &src.InboxID, &available); err != nil {
		return rowError(err)
	}
	if !available {
		return errSource
	}
	if message.CaptureRawID != "" {
		var valid bool
		err = tx.QueryRow(ctx, `SELECT true FROM hostinger_jobs WHERE id=$1::uuid AND source_id=$2::uuid AND lease_token=$3::uuid AND lease_until>now() FOR SHARE`, message.CaptureClaimID, sourceID, message.CaptureClaimToken).Scan(&valid)
		if err != nil || !valid {
			return errSource
		}
	}
	if err = s.ingest(ctx, tx, src, thread, message); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
