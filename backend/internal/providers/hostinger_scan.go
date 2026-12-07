package providers

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"io"
	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailfiles"
)

type hostingerScan struct {
	Range        bool           `json:"range,omitempty"`
	RangeHeads   []int64        `json:"range_heads,omitempty"`
	RangeAfter   []int64        `json:"range_after,omitempty"`
	UpgradeRange bool           `json:"upgrade_range,omitempty"`
	ProbedAt     time.Time      `json:"probed_at,omitempty"`
	PageCaptured bool           `json:"page_captured,omitempty"`
	StartedAt    time.Time      `json:"started_at,omitempty"`
	RetryContent bool           `json:"-"`
	PageSize     int            `json:"page_size,omitempty"`
	Preempted    bool           `json:"preempted,omitempty"`
	Resume       *hostingerScan `json:"resume,omitempty"`
	WakeVersion  int64          `json:"wake_version"`
	Folders      []host.Folder  `json:"folders"`
	Folder       int            `json:"folder"`
	Page         int            `json:"page"`
	Item         int            `json:"item"`
	Items        []host.Message `json:"items,omitempty"`
	LastPage     bool           `json:"last_page"`
	Digest       string         `json:"digest"`
	Previous     string         `json:"previous"`
	Processed    int64          `json:"processed"`
	Total        int64          `json:"total"`
	Failures     int64          `json:"failures"`
	Pass         int            `json:"pass"`
}

func digest(v []byte) string { b := sha256.Sum256(v); return hex.EncodeToString(b[:]) }
func folderSignature(f []host.Folder) string {
	type entry struct {
		Path, Use string
		Count     int64
	}
	v := []entry{}
	for _, b := range f {
		u := ""
		if b.SpecialUse != nil {
			u = *b.SpecialUse
		}
		v = append(v, entry{b.Path, u, b.MessageCount})
	}
	b, _ := json.Marshal(v)
	return digest(b)
}
func (s *Service) hostingerFolders(ctx context.Context, t, m string) ([]host.Folder, error) {
	out := []host.Folder{}
	seen := map[string]bool{}
	for n := 1; n <= 100; n++ {
		p, e := s.hostinger.Folders(ctx, t, m, n)
		if e != nil {
			return nil, e
		}
		if p.Data == nil {
			return nil, errCode("provider_response")
		}
		for _, f := range p.Data {
			if !validName(f.Path, 2048) || f.MessageCount < 0 || seen[f.Path] {
				return nil, errCode("provider_response")
			}
			seen[f.Path] = true
			out = append(out, f)
		}
		if p.Pagination.TotalPages <= n {
			sort.Slice(out, func(i, j int) bool {
				left, right := localFolder(out[i]) == "inbox", localFolder(out[j]) == "inbox"
				if left != right {
					return left
				}
				return out[i].Path < out[j].Path
			})
			return out, nil
		}
	}
	return nil, errCode("provider_discovery_limit")
}
func localFolder(f host.Folder) string {
	use := ""
	if f.SpecialUse != nil {
		use = strings.ToLower(*f.SpecialUse)
	}
	switch use {
	case `\sent`:
		return "sent"
	case `\junk`:
		return "spam"
	case `\trash`:
		return "trash"
	case `\archive`:
		return "archive"
	}
	switch strings.ToLower(f.Path) {
	case "inbox":
		return "inbox"
	case "inbox.sent":
		return "sent"
	case "inbox.junk", "inbox.spam":
		return "spam"
	case "inbox.trash":
		return "trash"
	}
	return "archive"
}
func (s *Service) hostingerScan(ctx context.Context, j hostingerJob, token string, m *mail.Service) (time.Duration, error) {
	c := hostingerScan{}
	if e := json.Unmarshal(j.Cursor, &c); e != nil {
		return time.Minute, e
	}
	// Interrupt at most once per durable receiving page. A fresh all-folder pass
	// starts with Inbox; the original pending page is retained and resumed, even
	// under continuous callbacks, so older folders/items cannot starve.
	if j.Kind == "receiving" && c.Folders != nil && (j.Requested > c.WakeVersion || c.Range && time.Since(c.ProbedAt) >= HostingerPollInterval) && c.Resume == nil && !c.Preempted {
		paused := c
		paused.Preempted = true
		paused.WakeVersion = j.Requested
		paused.ProbedAt = time.Now()
		c = hostingerScan{Resume: &paused}
	}
	if c.PageSize == 0 && c.Folders != nil {
		c.PageSize = 10
	}
	if c.Folders == nil {
		c.PageSize = 10
		if j.Kind == "history" {
			c.PageSize = 100
		}
		folders, e := s.hostingerFolders(ctx, token, j.Remote)
		if e != nil {
			return time.Minute, e
		}
		c.Folders = folders
		if j.Kind == "receiving" {
			if e = s.initReceivingRanges(ctx, j, &c); e != nil {
				return time.Minute, e
			}
		}
		c.StartedAt = time.Now()
		c.WakeVersion = j.Requested
		c.Page = 1
		c.Digest = folderSignature(folders)
		c.Total = 0
		for _, f := range folders {
			c.Total += f.MessageCount
		}
		if j.Kind == "history" {
			e = s.db.QueryRow(ctx, `UPDATE mail_sources SET history_status='running',history_error_code='',history_updated_at=now() WHERE id=$1::uuid AND generation=$2 RETURNING now()`, j.SID, j.SourceGeneration).Scan(&c.StartedAt)
			if e != nil {
				return time.Minute, e
			}
		}
	}
	if j.Kind == "receiving" && c.RangeHeads == nil {
		c.UpgradeRange = true
		if e := s.initReceivingRanges(ctx, j, &c); e != nil {
			return time.Minute, e
		}
	}
	delay := time.Duration(0)
	if c.Folder < len(c.Folders) {
		folder := c.Folders[c.Folder]
		if c.Range && c.Items == nil && c.RangeAfter[c.Folder] >= c.RangeHeads[c.Folder] {
			if e := s.receivingBoundary(ctx, j, folder.Path, c.RangeHeads[c.Folder]); e != nil {
				return time.Minute, e
			}
			c.Folder++
			return 0, s.saveHostingerCursor(ctx, j, c)
		}
		// Older workers saved pending listing pages without capture records.
		// Preserve and account for those exact entries before any source GET.
		if c.Items != nil && !c.PageCaptured {
			c.PageCaptured = true
			if e := s.saveHostingerPage(ctx, j, c, folder); e != nil {
				return time.Minute, e
			}
		}
		if c.Items == nil {
			var p host.Page[host.Message]
			var e error
			if c.Range {
				p, e = s.hostinger.MessagesRange(ctx, token, j.Remote, folder.Path, c.RangeAfter[c.Folder]+1, c.RangeHeads[c.Folder], 100)
			} else {
				p, e = s.hostinger.MessagesPage(ctx, token, j.Remote, folder.Path, c.Page, c.PageSize)
			}
			if host.Status(e) == 404 {
				c.Folder++
				c.Page = 1
				return delay, s.saveHostingerCursor(ctx, j, c)
			}
			if e != nil {
				return time.Minute, e
			}
			if p.Data == nil || p.Pagination.Page != c.Page || p.Pagination.TotalPages < 0 || len(p.Data) > c.PageSize {
				return time.Minute, errCode("provider_response")
			}
			if j.Kind == "receiving" {
				if c.Range {
					previous := c.RangeAfter[c.Folder]
					for _, item := range p.Data {
						if item.UID <= previous || item.UID > c.RangeHeads[c.Folder] {
							return time.Minute, errCode("provider_response")
						}
						previous = item.UID
					}
				} else {
					for _, item := range p.Data {
						c.RangeHeads[c.Folder] = max(c.RangeHeads[c.Folder], item.UID)
					}
					if c.RangeHeads[c.Folder] < c.RangeAfter[c.Folder] {
						c.RangeAfter[c.Folder] = 0
					}
				}
			}
			c.Items = p.Data
			c.PageCaptured = true
			c.Item = 0
			c.LastPage = p.Pagination.TotalPages <= c.Page || len(p.Data) == 0
			// Save the page itself before fetching bodies, so restarts and concurrent
			// offset changes cannot silently replace unprocessed entries of this page.
			if e = s.saveHostingerPage(ctx, j, c, folder); e != nil {
				return time.Minute, e
			}
		}
		if c.Item < len(c.Items) {
			batch := 1
			if j.Kind == "history" {
				batch = 2
			}
			items := c.Items[c.Item:min(c.Item+batch, len(c.Items))]
			for _, item := range items {
				if item.UID < 1 || item.Path != folder.Path {
					return time.Minute, errCode("provider_response")
				}
			}
			// At most two bounded sources stream to private files. Capture is applied in
			// provider order, and every item gets its own durable checkpoint. No
			// provisional mail or unverified UID cache bypasses raw identity.
			results := s.hostingerFetchBatch(ctx, token, j.Remote, folder.Path, items)
			for n, item := range items {
				if e := s.hostingerScanItem(ctx, j, token, m, &c, folder, item, results[n]); e != nil {
					return time.Minute, e
				}
				if e := s.saveHostingerCursor(ctx, j, c); e != nil {
					return time.Minute, e
				}
			}
			return delay, nil
		} else {
			if c.Range && len(c.Items) > 0 {
				c.RangeAfter[c.Folder] = c.Items[len(c.Items)-1].UID
			}
			c.Items = nil
			c.PageCaptured = false
			c.Item = 0
			if c.Range {
				c.Preempted = false
				if c.LastPage || c.RangeAfter[c.Folder] >= c.RangeHeads[c.Folder] {
					if e := s.receivingBoundary(ctx, j, folder.Path, c.RangeHeads[c.Folder]); e != nil {
						return time.Minute, e
					}
					c.Folder++
				}
			} else if c.LastPage || j.Kind == "receiving" {
				c.Folder++
				c.Page = 1
			} else {
				c.Page++
			}
		}
		return delay, s.saveHostingerCursor(ctx, j, c)
	}
	if j.Kind == "receiving" {
		if !c.Range {
			if e := s.receivingFresh(ctx, j, c.Failures); e != nil {
				return time.Minute, e
			}
		}
		if c.Resume != nil {
			return 0, s.saveHostingerCursor(ctx, j, *c.Resume)
		}
		if c.UpgradeRange {
			return 0, s.saveHostingerCursor(ctx, j, hostingerScan{})
		}
		if !c.Range {
			c.Range = true
			c.Folder = 0
			c.Page = 1
			c.PageSize = 100
			return 0, s.saveHostingerCursor(ctx, j, c)
		}
		delay := HostingerPollInterval
		if j.Requested > c.WakeVersion {
			delay = 0
		}
		return delay, s.saveHostingerCursor(ctx, j, hostingerScan{})
	}
	// A changing offset list is never declared complete from totalPages alone.
	// Compare two complete manifests and the folder set/counts at both boundaries.
	current, e := s.hostingerFolders(ctx, token, j.Remote)
	if e != nil {
		return time.Minute, e
	}
	stable := folderSignature(current) == folderSignature(c.Folders) && c.Previous == c.Digest
	c.Pass++
	if stable {
		tx, e := s.db.Begin(ctx)
		if e != nil {
			return time.Minute, e
		}
		defer tx.Rollback(ctx)
		var valid bool
		e = tx.QueryRow(ctx, `SELECT c.generation=$3 AND s.generation=$2 AND c.status='connected' AND j.lease_token=$4::uuid FROM mail_sources s JOIN provider_connections c ON c.id=s.connection_id JOIN hostinger_jobs j ON j.id=$5::uuid WHERE s.id=$1::uuid FOR SHARE OF c,s,j`, j.SID, j.SourceGeneration, j.Generation, j.Token, j.ID).Scan(&valid)
		if e != nil {
			return time.Minute, e
		}
		if !valid {
			return time.Minute, errCode("provider_connection_changed")
		}
		// Only a complete enumeration may retire exceptions not observed in this pass.
		if !c.StartedAt.IsZero() {
			_, e = tx.Exec(ctx, `UPDATE hostinger_message_errors SET active=false WHERE source_id=$1::uuid AND generation=$2 AND source_generation=$3 AND active AND observed_at<$4`, j.SID, j.Generation, j.SourceGeneration, c.StartedAt)
			if e != nil {
				return time.Minute, e
			}
		}
		var remaining int
		if e = tx.QueryRow(ctx, `SELECT (SELECT count(*) FROM hostinger_message_errors WHERE source_id=$1::uuid AND generation=$2 AND source_generation=$3 AND active)+(SELECT count(*) FROM mail_raw_sources r WHERE r.source_id=$1::uuid AND r.state='pending')`, j.SID, j.Generation, j.SourceGeneration).Scan(&remaining); e != nil {
			return time.Minute, e
		}
		coverage, code := "complete", ""
		if c.Failures > 0 || remaining > 0 {
			coverage, code = "partial", "hostinger_content_invalid"
		}
		_, e = tx.Exec(ctx, `UPDATE mail_sources SET history_status='complete',history_state=$3,history_error_code=$4,history_updated_at=now() WHERE id=$1::uuid AND generation=$2`, j.SID, j.SourceGeneration, coverage, code)
		if e != nil {
			return time.Minute, e
		}
		_, e = tx.Exec(ctx, `UPDATE hostinger_mailboxes SET history_completed_at=now(),history_passes=$2 WHERE source_id=$1::uuid`, j.SID, c.Pass)
		if e != nil {
			return time.Minute, e
		}
		if e = tx.Commit(ctx); e != nil {
			return time.Minute, e
		}
		return hostingerReconcileInterval, s.saveHostingerCursor(ctx, j, hostingerScan{})
	}
	previous := c.Digest
	if folderSignature(current) != folderSignature(c.Folders) {
		previous = ""
	}
	next := hostingerScan{Previous: previous, Pass: c.Pass}
	return delay, s.saveHostingerCursor(ctx, j, next)
}

type hostingerFetched struct {
	object mailfiles.Object
	err    error
}

func (s *Service) hostingerFetchBatch(ctx context.Context, token, remote, folder string, items []host.Message) []hostingerFetched {
	results := make([]hostingerFetched, len(items))
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Add(1)
		go func(i int, item host.Message) {
			defer wg.Done()
			results[i] = s.fetchRaw(ctx, token, remote, folder, item.UID)
		}(i, item)
	}
	wg.Wait()
	return results
}

func (s *Service) hostingerScanItem(ctx context.Context, j hostingerJob, token string, m *mail.Service, c *hostingerScan, folder host.Folder, item host.Message, fetched hostingerFetched) error {
	e := fetched.err
	if host.Status(e) == 404 {
		if err := s.captureFailure(ctx, j, folder.Path, item.UID, "source_disappeared"); err != nil {
			return err
		}
		c.Item++
		return s.hostingerClearFailures(ctx, j, folder.Path, item.UID)
	}
	if e != nil {
		if safeCode(e) != "provider_response_too_large" {
			reason := "source_unavailable"
			if safeCode(e) == "storage_unavailable" {
				reason = "storage_unavailable"
			}
			if err := s.captureFailure(ctx, j, folder.Path, item.UID, reason); err != nil {
				return err
			}
			return e
		}
		c.Failures++
		c.Item++
		c.Processed++
		sum := digest([]byte(fmt.Sprintf("oversized:%s:%d:%d", folder.Path, item.UID, item.Size)))
		c.Digest = digest([]byte(c.Digest + fmt.Sprintf("%s\x00%d\x00%s", folder.Path, item.UID, sum)))
		if !c.RetryContent {
			cached, err := s.hostingerCachedFailure(ctx, j, folder.Path, item.UID, sum)
			if err != nil {
				return err
			}
			if cached {
				return nil
			}
		}
		return s.hostingerContentFailure(ctx, j, folder, item, sum, "message_too_large")
	}

	sum := fetched.object.SHA256
	if sum == "" {
		return errCode("provider_response")
	}
	if err := s.captureIdentity(ctx, j, folder.Path, item.UID, sum, false); err != nil {
		return err
	}
	if err := s.saveRaw(ctx, j, folder, item, fetched.object); err != nil {
		return err
	}
	if c.RetryContent {
		if _, err := s.db.Exec(ctx, `UPDATE mail_raw_sources SET state='pending',retry_at=now() WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND digest=$4 AND state='failed'`, j.SID, folder.Path, item.UID, sum); err != nil {
			return err
		}
	}
	failed, err := s.hostingerCachedFailure(ctx, j, folder.Path, item.UID, sum)
	if err != nil {
		return err
	}
	if failed {
		c.Failures++
	}
	identity := fmt.Sprintf("%s\x00%d\x00%s", folder.Path, item.UID, sum)
	c.Digest = digest([]byte(c.Digest + identity))
	c.Processed++
	c.Item++
	return nil
}

// hostingerMessageKey preserves local identity/reading across an unambiguous
// move: identical raw content and exactly one prior occurrence which the API
// confirms is gone. Simultaneous identical copies and ambiguous matches retain
// separate identities; a Message-ID alone never merges content.
func (s *Service) hostingerMessageKey(ctx context.Context, j hostingerJob, token, folder string, uid int64, sum, fallback string) (string, error) {
	var saved string
	err := s.db.QueryRow(ctx, `SELECT message_key FROM hostinger_occurrences WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND digest=$4`, j.SID, folder, uid, sum).Scan(&saved)
	if err == nil {
		return saved, nil
	}
	if err != pgx.ErrNoRows {
		return "", err
	}
	rows, err := s.db.Query(ctx, `SELECT folder,uid,message_key FROM hostinger_occurrences WHERE source_id=$1::uuid AND digest=$2 AND (folder<>$3 OR uid<>$4) ORDER BY observed_at DESC LIMIT 2`, j.SID, sum, folder, uid)
	if err != nil {
		return "", err
	}
	type prior struct {
		folder, key string
		uid         int64
	}
	candidates := []prior{}
	for rows.Next() {
		var p prior
		if err = rows.Scan(&p.folder, &p.uid, &p.key); err != nil {
			rows.Close()
			return "", err
		}
		candidates = append(candidates, p)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return "", err
	}
	if len(candidates) == 1 {
		p := candidates[0]
		err = s.hostinger.SourceStream(ctx, token, j.Remote, p.folder, p.uid, func(io.Reader) error { return nil })
		if host.Status(err) == 404 {
			return p.key, nil
		}
		if err != nil {
			return "", err
		}
	}
	return fallback, nil
}
