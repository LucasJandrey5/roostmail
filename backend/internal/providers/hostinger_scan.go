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
	host "roostmail/backend/internal/integrations/hostinger"
	"roostmail/backend/internal/mail"
)

type hostingerScan struct {
	PageSize    int            `json:"page_size,omitempty"`
	Preempted   bool           `json:"preempted,omitempty"`
	Resume      *hostingerScan `json:"resume,omitempty"`
	WakeVersion int64          `json:"wake_version"`
	Folders     []host.Folder  `json:"folders"`
	Folder      int            `json:"folder"`
	Page        int            `json:"page"`
	Item        int            `json:"item"`
	Items       []host.Message `json:"items,omitempty"`
	LastPage    bool           `json:"last_page"`
	Digest      string         `json:"digest"`
	Previous    string         `json:"previous"`
	Processed   int64          `json:"processed"`
	Total       int64          `json:"total"`
	Failures    int64          `json:"failures"`
	Pass        int            `json:"pass"`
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
	// Interrupt at most once per durable receiving pass. A fresh all-folder pass
	// starts with Inbox; the original pending page is retained and resumed, even
	// under continuous callbacks, so older folders/items cannot starve.
	if j.Kind == "receiving" && c.Folders != nil && j.Requested > c.WakeVersion && c.Resume == nil && !c.Preempted {
		paused := c
		paused.Preempted = true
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
		c.WakeVersion = j.Requested
		c.Page = 1
		c.Digest = folderSignature(folders)
		c.Total = 0
		for _, f := range folders {
			c.Total += f.MessageCount
		}
		if j.Kind == "history" {
			_, e = s.db.Exec(ctx, `UPDATE mail_sources SET history_status='running',history_error_code='',history_updated_at=now() WHERE id=$1::uuid AND generation=$2`, j.SID, j.SourceGeneration)
			if e != nil {
				return time.Minute, e
			}
		}
	}
	delay := time.Duration(0)
	if c.Folder < len(c.Folders) {
		folder := c.Folders[c.Folder]
		if c.Items == nil {
			p, e := s.hostinger.MessagesPage(ctx, token, j.Remote, folder.Path, c.Page, c.PageSize)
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
			c.Items = p.Data
			c.Item = 0
			c.LastPage = p.Pagination.TotalPages <= c.Page || len(p.Data) == 0
			// Save the page itself before fetching bodies, so restarts and concurrent
			// offset changes cannot silently replace unprocessed entries of this page.
			if e = s.saveHostingerCursor(ctx, j, c); e != nil {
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
			// At most two 25 MiB responses exist at once. Completion is applied in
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
		} else {
			c.Items = nil
			c.Item = 0
			if c.LastPage || j.Kind == "receiving" {
				c.Folder++
				c.Page = 1
			} else {
				c.Page++
			}
		}
		if j.Kind == "history" {
			_, e := s.db.Exec(ctx, `UPDATE hostinger_mailboxes h SET history_processed=$3,history_total=$4,history_passes=$5 FROM mail_sources s WHERE h.source_id=$1::uuid AND s.id=h.source_id AND s.generation=$2`, j.SID, j.SourceGeneration, c.Processed, c.Total, c.Pass)
			if e != nil {
				return time.Minute, e
			}
		}
		return delay, s.saveHostingerCursor(ctx, j, c)
	}
	if j.Kind == "receiving" {
		if c.Resume != nil {
			return 0, s.saveHostingerCursor(ctx, j, *c.Resume)
		}
		tx, e := s.db.Begin(ctx)
		if e != nil {
			return time.Minute, e
		}
		defer tx.Rollback(ctx)
		_, e = tx.Exec(ctx, `UPDATE hostinger_mailboxes h SET last_reconciled_at=now() FROM mail_sources s WHERE h.source_id=$1::uuid AND s.id=h.source_id AND s.generation=$2`, j.SID, j.SourceGeneration)
		if e != nil {
			return time.Minute, e
		}
		_, e = tx.Exec(ctx, `UPDATE mail_sources SET receiving_status=$3,receiving_error_code=$4,receiving_updated_at=now() WHERE id=$1::uuid AND generation=$2`, j.SID, j.SourceGeneration, map[bool]string{true: "delayed", false: "ready"}[c.Failures > 0], map[bool]string{true: "hostinger_content_invalid", false: ""}[c.Failures > 0])
		if e != nil {
			return time.Minute, e
		}
		if e = tx.Commit(ctx); e != nil {
			return time.Minute, e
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
	stable := folderSignature(current) == folderSignature(c.Folders) && c.Previous == c.Digest && c.Failures == 0
	c.Pass++
	if stable {
		_, e = s.db.Exec(ctx, `UPDATE mail_sources SET history_status='complete',history_state='complete',history_error_code='',history_updated_at=now() WHERE id=$1::uuid AND generation=$2`, j.SID, j.SourceGeneration)
		if e != nil {
			return time.Minute, e
		}
		_, e = s.db.Exec(ctx, `UPDATE hostinger_mailboxes h SET history_completed_at=now(),history_passes=$3 FROM mail_sources s WHERE h.source_id=$1::uuid AND s.id=h.source_id AND s.generation=$2`, j.SID, j.SourceGeneration, c.Pass)
		if e != nil {
			return time.Minute, e
		}
		return hostingerReconcileInterval, s.saveHostingerCursor(ctx, j, hostingerScan{})
	}
	previous := c.Digest
	if folderSignature(current) != folderSignature(c.Folders) {
		previous = ""
	}
	next := hostingerScan{Previous: previous, Pass: c.Pass}
	if c.Failures > 0 {
		_, e = s.db.Exec(ctx, `UPDATE mail_sources SET history_status='failed',history_state='partial',history_error_code='hostinger_content_invalid',history_updated_at=now() WHERE id=$1::uuid AND generation=$2`, j.SID, j.SourceGeneration)
		if e != nil {
			return time.Minute, e
		}
		delay = hostingerReconcileInterval
	}
	return delay, s.saveHostingerCursor(ctx, j, next)
}

type hostingerFetched struct {
	raw []byte
	err error
}

func (s *Service) hostingerFetchBatch(ctx context.Context, token, remote, folder string, items []host.Message) []hostingerFetched {
	results := make([]hostingerFetched, len(items))
	var wg sync.WaitGroup
	for i, item := range items {
		wg.Add(1)
		go func(i int, item host.Message) {
			defer wg.Done()
			results[i].raw, results[i].err = s.hostinger.Source(ctx, token, remote, folder, item.UID)
		}(i, item)
	}
	wg.Wait()
	return results
}

func (s *Service) hostingerScanItem(ctx context.Context, j hostingerJob, token string, m *mail.Service, c *hostingerScan, folder host.Folder, item host.Message, fetched hostingerFetched) error {
	raw, e := fetched.raw, fetched.err
	if host.Status(e) == 404 {
		c.Item++
		return nil
	}
	if e != nil {
		if safeCode(e) != "provider_response_too_large" {
			return e
		}
		c.Failures++
		c.Item++
		c.Processed++
		sum := digest([]byte(fmt.Sprintf("oversized:%s:%d:%d", folder.Path, item.UID, item.Size)))
		_, e = s.db.Exec(ctx, `INSERT INTO hostinger_message_errors(source_id,folder,uid,digest,error_code) VALUES($1::uuid,$2,$3,$4,'hostinger_content_invalid') ON CONFLICT(source_id,folder,uid,digest) DO UPDATE SET observed_at=now()`, j.SID, folder.Path, item.UID, sum)
		return e
	}
	sum := digest(raw)
	identity := fmt.Sprintf("%s\x00%d\x00%s", folder.Path, item.UID, sum)
	key := "hostinger:" + digest([]byte(identity))
	key, e = s.hostingerMessageKey(ctx, j, token, folder.Path, item.UID, sum, key)
	if e != nil {
		return e
	}
	thread, message, parse := mail.ParseMIME(raw, item.Date, localFolder(folder))
	if parse != nil {
		c.Failures++
		_, e = s.db.Exec(ctx, `INSERT INTO hostinger_message_errors(source_id,folder,uid,digest,error_code) VALUES($1::uuid,$2,$3,$4,'hostinger_content_invalid') ON CONFLICT(source_id,folder,uid,digest) DO UPDATE SET observed_at=now()`, j.SID, folder.Path, item.UID, sum)
		if e != nil {
			return e
		}
	} else {
		message.ID = key
		if message.Direction == "inbound" {
			message.BCC = nil
		}
		if e = m.Ingest(ctx, j.SID, j.SourceGeneration, j.Generation, thread, message); e != nil {
			return e
		}
		tx, err := s.db.Begin(ctx)
		if err != nil {
			return err
		}
		defer tx.Rollback(ctx)
		var valid bool
		err = tx.QueryRow(ctx, `SELECT c.generation=$2 AND s.generation=$3 AND c.status='connected' FROM mail_sources s JOIN provider_connections c ON c.id=s.connection_id WHERE s.id=$1::uuid FOR SHARE OF c,s`, j.SID, j.Generation, j.SourceGeneration).Scan(&valid)
		if err == nil && !valid {
			err = errCode("provider_connection_changed")
		}
		if err == nil {
			_, err = tx.Exec(ctx, `INSERT INTO hostinger_occurrences(source_id,folder,uid,digest,message_key) VALUES($1::uuid,$2,$3,$4,$5) ON CONFLICT(source_id,folder,uid,digest) DO UPDATE SET observed_at=now()`, j.SID, folder.Path, item.UID, sum, key)
		}
		if err == nil {
			_, err = tx.Exec(ctx, `DELETE FROM hostinger_message_errors WHERE source_id=$1::uuid AND folder=$2 AND uid=$3 AND digest=$4`, j.SID, folder.Path, item.UID, sum)
		}
		if err == nil {
			err = tx.Commit(ctx)
		}
		if err != nil {
			return err
		}
	}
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
		_, err = s.hostinger.Source(ctx, token, j.Remote, p.folder, p.uid)
		if host.Status(err) == 404 {
			return p.key, nil
		}
		if err != nil {
			return "", err
		}
	}
	return fallback, nil
}
