package providers

import (
	"context"
	"encoding/json"
	"time"
)

type DiscoveryIssue struct {
	Address string `json:"address"`
	Code    string `json:"code"`
}
type HostingerMailboxStatus struct {
	SourceID       string     `json:"source_id"`
	InboxID        string     `json:"inbox_id"`
	Address        string     `json:"address"`
	History        string     `json:"history"`
	Receiving      string     `json:"receiving"`
	Sending        string     `json:"sending"`
	Available      bool       `json:"available"`
	Mode           string     `json:"receiving_mode"`
	CallbackError  string     `json:"callback_error"`
	LastReconciled *time.Time `json:"last_reconciled_at"`
	Processed      int64      `json:"processed"`
	Total          int64      `json:"total"`
}
type HostingerSummary struct {
	DiscoveredAt *time.Time               `json:"discovered_at"`
	Issues       []DiscoveryIssue         `json:"issues"`
	Mailboxes    []HostingerMailboxStatus `json:"mailboxes"`
	PollSeconds  int                      `json:"poll_interval_seconds"`
}

func (s *Service) HostingerSummary(ctx context.Context, cid string) (HostingerSummary, error) {
	out := HostingerSummary{Issues: []DiscoveryIssue{}, Mailboxes: []HostingerMailboxStatus{}, PollSeconds: int(HostingerPollInterval.Seconds())}
	var b []byte
	if e := s.db.QueryRow(ctx, `SELECT discovered_at,discovery_errors FROM hostinger_connections WHERE connection_id=$1::uuid`, cid).Scan(&out.DiscoveredAt, &b); e != nil {
		return out, dbError(e)
	}
	if e := json.Unmarshal(b, &out.Issues); e != nil {
		return out, e
	}
	rows, e := s.db.Query(ctx, `SELECT s.id::text,s.inbox_id::text,a.address,CASE WHEN NOT i.active OR c.status<>'connected' OR NOT h.available THEN 'paused' ELSE s.history_status END,CASE WHEN NOT i.active OR c.status<>'connected' OR NOT h.available THEN 'paused' WHEN s.receiving_status='ready' AND s.receiving_updated_at<now()-interval '3 minutes' THEN 'delayed' ELSE s.receiving_status END,CASE WHEN NOT i.active OR c.status<>'connected' OR NOT h.available THEN 'paused' ELSE s.sending_status END,h.available,h.receiving_mode,h.callback_error,h.last_reconciled_at,h.history_processed,h.history_total FROM hostinger_mailboxes h JOIN mail_sources s ON s.id=h.source_id JOIN inbox_addresses a ON a.inbox_id=s.inbox_id JOIN inboxes i ON i.id=s.inbox_id JOIN provider_connections c ON c.id=s.connection_id WHERE s.connection_id=$1::uuid ORDER BY a.address`, cid)
	if e != nil {
		return out, e
	}
	defer rows.Close()
	for rows.Next() {
		var m HostingerMailboxStatus
		if e = rows.Scan(&m.SourceID, &m.InboxID, &m.Address, &m.History, &m.Receiving, &m.Sending, &m.Available, &m.Mode, &m.CallbackError, &m.LastReconciled, &m.Processed, &m.Total); e != nil {
			return out, e
		}
		out.Mailboxes = append(out.Mailboxes, m)
	}
	return out, rows.Err()
}
