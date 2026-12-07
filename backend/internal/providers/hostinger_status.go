package providers

import (
	"context"
	"encoding/json"
	"roostmail/backend/internal/mail"
	"roostmail/backend/internal/mailfiles"
	"time"
)

type DiscoveryIssue struct {
	Address string `json:"address"`
	Code    string `json:"code"`
}
type HostingerMailboxStatus struct {
	Capture        mail.CaptureHealth     `json:"capture"`
	Progress       mail.HostingerProgress `json:"progress"`
	SourceID       string                 `json:"source_id"`
	InboxID        string                 `json:"inbox_id"`
	Address        string                 `json:"address"`
	History        string                 `json:"history"`
	Receiving      string                 `json:"receiving"`
	Sending        string                 `json:"sending"`
	Available      bool                   `json:"available"`
	Mode           string                 `json:"receiving_mode"`
	CallbackError  string                 `json:"callback_error"`
	LastReconciled *time.Time             `json:"last_reconciled_at"`
	Processed      int64                  `json:"processed"`
	Total          int64                  `json:"total"`
}
type HostingerStorage struct {
	State    string `json:"state"`
	RawLimit int64  `json:"raw_limit_bytes"`
	*mailfiles.Capacity
}
type HostingerSummary struct {
	Storage        HostingerStorage         `json:"storage"`
	DiscoveryState string                   `json:"discovery_state"`
	DiscoveryError string                   `json:"discovery_error"`
	DiscoveredAt   *time.Time               `json:"discovered_at"`
	Issues         []DiscoveryIssue         `json:"issues"`
	Mailboxes      []HostingerMailboxStatus `json:"mailboxes"`
	PollSeconds    int                      `json:"poll_interval_seconds"`
}

func (s *Service) HostingerSummary(ctx context.Context, cid string) (HostingerSummary, error) {
	out := HostingerSummary{Issues: []DiscoveryIssue{}, Mailboxes: []HostingerMailboxStatus{}, PollSeconds: int(HostingerPollInterval.Seconds())}
	out.Storage = HostingerStorage{State: "unavailable", RawLimit: s.rawMax()}
	if store, ok := s.files.(interface {
		Capacity(context.Context) (mailfiles.Capacity, error)
	}); ok {
		if capacity, e := store.Capacity(ctx); e == nil {
			out.Storage.State = "available"
			out.Storage.Capacity = &capacity
		}
	}
	var b []byte
	if e := s.db.QueryRow(ctx, `SELECT h.discovered_at,h.discovery_errors,
 CASE WHEN c.status='disconnected' THEN 'paused' WHEN j.lease_until>now() THEN 'running' WHEN j.due_at<=now() THEN 'pending' WHEN j.error_code<>'' THEN 'failed' ELSE 'complete' END,
 COALESCE(j.error_code,'')
 FROM hostinger_connections h JOIN provider_connections c ON c.id=h.connection_id
 LEFT JOIN hostinger_jobs j ON j.connection_id=h.connection_id AND j.source_id IS NULL
 WHERE h.connection_id=$1::uuid`, cid).Scan(&out.DiscoveredAt, &b, &out.DiscoveryState, &out.DiscoveryError); e != nil {
		return out, dbError(e)
	}
	if e := json.Unmarshal(b, &out.Issues); e != nil {
		return out, e
	}
	rows, e := s.db.Query(ctx, `SELECT s.id::text,s.inbox_id::text,a.address,p.history_status,p.receiving_status,CASE WHEN NOT i.active OR c.status<>'connected' OR NOT h.available THEN 'paused' ELSE s.sending_status END,h.available,h.receiving_mode,h.callback_error,h.last_reconciled_at,h.history_processed,h.history_total,p.history_phase,p.coverage,p.stored_messages,p.exceptions,p.last_progress_at,p.last_history_check_at,p.retry_at,p.exception_retry_at,p.last_error_code,p.last_http_status FROM hostinger_mailboxes h JOIN mail_sources s ON s.id=h.source_id JOIN hostinger_source_progress p ON p.source_id=s.id JOIN inbox_addresses a ON a.inbox_id=s.inbox_id JOIN inboxes i ON i.id=s.inbox_id JOIN provider_connections c ON c.id=s.connection_id WHERE s.connection_id=$1::uuid ORDER BY a.address`, cid)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var m HostingerMailboxStatus
		if e = rows.Scan(&m.SourceID, &m.InboxID, &m.Address, &m.History, &m.Receiving, &m.Sending, &m.Available, &m.Mode, &m.CallbackError, &m.LastReconciled, &m.Processed, &m.Total, &m.Progress.Phase, &m.Progress.Coverage, &m.Progress.Stored, &m.Progress.Exceptions, &m.Progress.LastProgress, &m.Progress.LastCheck, &m.Progress.RetryAt, &m.Progress.ExceptionRetryAt, &m.Progress.LastError, &m.Progress.HTTPStatus); e != nil {
			return out, e
		}
		out.Mailboxes = append(out.Mailboxes, m)
	}
	if e = rows.Err(); e != nil {
		return out, e
	}
	rows.Close()
	for n := range out.Mailboxes {
		out.Mailboxes[n].Capture, e = mail.ReadCaptureHealth(ctx, s.db, out.Mailboxes[n].InboxID)
		if e != nil {
			return out, e
		}
	}
	return out, nil
}
