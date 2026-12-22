package providers

import (
	"context"
	"encoding/json"
	"time"

	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
)

type resumableKey struct{}

// A cooldown belongs to the credential generation, not one mailbox or lane.
// Concurrent failures share one window. Repeated windows decay after quiet time.
func (s *Service) recordThrottle(ctx context.Context, j hostingerJob, retry time.Duration) (time.Duration, error) {
	var seconds float64
	err := s.db.QueryRow(ctx, `WITH policy AS (
 SELECT connection_id,CASE WHEN cooldown_generation IS DISTINCT FROM $2 OR cooldown_until<now()-interval '5 minutes' THEN 1
 WHEN cooldown_until>now() THEN throttle_count ELSE least(throttle_count+1,5) END AS n
 FROM hostinger_connections WHERE connection_id=$1::uuid FOR UPDATE)
 UPDATE hostinger_connections h SET cooldown_generation=$2,throttle_count=p.n,
 cooldown_until=greatest(CASE WHEN h.cooldown_generation=$2 THEN h.cooldown_until END,
 now()+greatest($3::float8,least(300,$3::float8*power(2,p.n-1)))*interval '1 second'+random()*interval '500 milliseconds')
 FROM policy p,provider_connections c WHERE h.connection_id=p.connection_id AND c.id=h.connection_id AND c.generation=$2
 RETURNING extract(epoch FROM h.cooldown_until-now())::float8`, j.CID, j.Generation, retry.Seconds()).Scan(&seconds)
	return time.Duration(seconds * float64(time.Second)), err
}

// checkInbox has its own retained page. Regular polling and UID catch-up keep
// their exact cursors, including any source that vanished after enumeration.
func (s *Service) checkInbox(ctx context.Context, j hostingerJob, token string, m *mail.Service) (time.Duration, error) {
	var page hostingerScan
	if j.CheckCursor != nil {
		if err := json.Unmarshal(j.CheckCursor, &page); err != nil {
			return 0, err
		}
	} else {
		path := j.InboxPath
		var listing host.Page[host.Message]
		var err error
		if path != "" {
			listing, err = s.hostinger.MessagesPage(ctx, token, j.Remote, path, 1, 10)
		}
		if path == "" || host.Status(err) == 404 {
			folders, e := s.hostingerFolders(ctx, token, j.Remote)
			if e != nil {
				return 0, e
			}
			if len(folders) == 0 || localFolder(folders[0]) != "inbox" {
				return 0, errCode("provider_response")
			}
			path = folders[0].Path
			listing, err = s.hostinger.MessagesPage(ctx, token, j.Remote, path, 1, 10)
		}
		if err != nil {
			return 0, err
		}
		if listing.Data == nil || listing.Pagination.Page != 1 || listing.Pagination.TotalPages < 0 || len(listing.Data) > 10 {
			return 0, errCode("provider_response")
		}
		inbox := `\Inbox`
		folder := host.Folder{Path: path, SpecialUse: &inbox}
		page = hostingerScan{Folders: []host.Folder{folder}, Items: listing.Data, WakeVersion: j.Requested}
		if err = s.saveHostingerPage(ctx, j, &page, folder); err != nil {
			return 0, err
		}
	}
	if len(page.Folders) != 1 || page.Item < 0 || page.Item > len(page.Items) {
		return 0, errCode("provider_response")
	}
	folder := page.Folders[0]
	if page.Item < len(page.Items) {
		item := page.Items[page.Item]
		fetched := s.fetchRaw(ctx, token, j.Remote, folder.Path, item.UID)
		if err := s.hostingerScanItem(ctx, j, token, m, &page, folder, item, fetched); err != nil {
			return 0, err
		}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if err = s.captureFence(ctx, tx, j); err != nil {
		return 0, err
	}
	if page.Item < len(page.Items) {
		b, e := json.Marshal(page)
		if e != nil {
			return 0, e
		}
		_, err = tx.Exec(ctx, `UPDATE hostinger_jobs SET check_cursor=$2 WHERE id=$1`, j.ID, b)
		if err != nil {
			return 0, err
		}
		return 0, tx.Commit(ctx)
	}
	// A later hint is still pending. Allow a due poll step between checks.
	var poll *time.Time
	err = tx.QueryRow(ctx, `UPDATE hostinger_jobs SET check_cursor=NULL,check_done=$2,checked_at=now(),
 hinted_at=CASE WHEN requested>$2 THEN hinted_at END,
 yield_poll=COALESCE(poll_at<=now(),true),
 inbox_path=$3 WHERE id=$1 RETURNING poll_at`, j.ID, page.WakeVersion, folder.Path).Scan(&poll)
	if err != nil {
		return 0, err
	}
	if _, err = tx.Exec(ctx, `SELECT pg_notify('roostmail_mail_changed',$1)`, j.Inbox); err != nil {
		return 0, err
	}
	var delay time.Duration
	if poll != nil {
		delay = max(0, time.Until(*poll))
	}
	return delay, tx.Commit(ctx)
}
