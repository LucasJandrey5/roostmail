package providers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"time"

	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
)

func (s *Service) ProcessHostingerOutgoing(ctx context.Context) (bool, error) {
	m := mail.NewService(s.db, s.key).WithFiles(s.files)
	d, worked, e := m.ClaimOutgoing(ctx, id())
	if e != nil || !worked || d.State != "dispatching" {
		return worked, e
	}
	work, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	token, g, e := s.credential(work, d.CID)
	state, code := "rejected", "mail_send_authority_changed"
	if e == nil && g == d.Generation {
		if e = m.PrepareOutgoingAttachments(work, &d); e != nil {
			code = "mail_attachment_unavailable"
		}
		if e == nil && d.Payload.InReplyTo != nil {
			h := sha256.New()
			err := s.hostinger.SourceStream(work, token, d.Remote, d.Payload.InReplyTo.Folder, d.Payload.InReplyTo.UID, func(r io.Reader) error {
				n, e := io.Copy(h, io.LimitReader(r, s.rawMax()+1))
				if n > s.rawMax() {
					return errCode("hostinger_reply_unavailable")
				}
				return e
			})
			if err != nil || hex.EncodeToString(h.Sum(nil)) != d.ReplyDigest {
				e = errCode("hostinger_reply_unavailable")
				code = "hostinger_reply_unavailable"
			}
		}
		if e == nil && s.hostinger.Gate != nil {
			e = s.hostinger.Gate.Wait(work, token)
		}
		if e == nil {
			e = m.RecheckDispatch(work, d)
		}
		if e == nil {
			// The rate slot has already been acquired before the final authority check.
			single := *s.hostinger
			single.Gate = nil
			e = single.Send(work, token, d.Remote, d.Payload)
			state, code = "accepted", ""
			if e != nil {
				state, code = "uncertain", "hostinger_send_uncertain"
				// Only explicit non-acceptance is a rejection; network errors, redirects,
				// 5xx, malformed success and timeouts never trigger another remote attempt.
				status := host.Status(e)
				if status == 401 || status == 403 || status == 422 || status == 429 {
					state, code = "rejected", host.Code(e)
				}
				if status == 429 && s.hostinger.Gate != nil {
					delay := time.Minute
					var remote *host.Error
					if errors.As(e, &remote) && remote.RetryAfter > 0 {
						delay = remote.RetryAfter
					}
					s.hostinger.Gate.Cooldown(ctx, token, delay)
				}
			}
		}
	}
	if code == "provider_credentials" {
		_, _ = s.db.Exec(ctx, `UPDATE provider_connections SET status='restricted',error_code=$3 WHERE id=$1::uuid AND generation=$2`, d.CID, d.Generation, code)
	}
	// Use the parent context to persist timeout/uncertainty even after work expired.
	finish := m.FinishOutgoing(ctx, d, state, code)
	if state == "accepted" {
		_, _ = s.db.Exec(ctx, `UPDATE mail_sources SET sending_status='ready',sending_error_code='',sending_updated_at=now() WHERE id=$1::uuid AND generation=$2`, d.SID, d.SourceGeneration)
		_, _ = s.db.Exec(ctx, `UPDATE hostinger_jobs SET due_at=now(),poll_at=now(),requested=requested+1 WHERE source_id=$1::uuid AND kind='receiving'`, d.SID)
	} else if state == "rejected" && code == "provider_restricted" {
		_, _ = s.db.Exec(ctx, `UPDATE mail_sources SET sending_status='failed',sending_error_code=$3,sending_updated_at=now() WHERE id=$1::uuid AND generation=$2`, d.SID, d.SourceGeneration, code)
	}
	return true, finish
}
