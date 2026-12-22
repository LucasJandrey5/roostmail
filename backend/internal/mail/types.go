// Package mail owns local message history, shared inbox reading, and independent pipeline status.
package mail

import (
	"bytes"
	"encoding/json"
	"regexp"
	"time"
)

type code string

func (e code) Error() string { return string(e) }

const (
	errNotFound     code = "mail_not_found"
	errForbidden    code = "forbidden"
	errInvalid      code = "mail_invalid_request"
	errCursor       code = "mail_invalid_cursor"
	errSnapshot     code = "mail_invalid_snapshot"
	errStale        code = "mail_cursor_stale"
	errConflict     code = "mail_state_conflict"
	errSource       code = "mail_source_unavailable"
	errRefreshLimit code = "mail_refresh_limited"
	errLarge        code = "mail_request_too_large"
)

var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var decimal = regexp.MustCompile(`^(0|[1-9][0-9]{0,18})$`)

func validID(s string) bool { return uuid.MatchString(s) }

type Thread struct {
	ReadVersion        string    `json:"read_version"`
	LatestMessageID    string    `json:"latest_message_id"`
	FavoriteMessageID  *string   `json:"favorite_message_id"`
	ID                 string    `json:"id"`
	InboxID            string    `json:"inbox_id"`
	Subject            *string   `json:"subject"`
	LatestSender       *string   `json:"latest_sender"`
	Preview            *string   `json:"preview"`
	LastActivityAt     time.Time `json:"last_activity_at"`
	Folder             string    `json:"folder"`
	FolderVersion      string    `json:"folder_version"`
	MessageCount       int64     `json:"message_count"`
	UnreadMessageCount int64     `json:"unread_message_count"`
	HasUnread          bool      `json:"has_unread"`
	HasOutbound        bool      `json:"has_outbound"`
	HasAttachments     bool      `json:"has_attachments"`
}
type Attachment struct {
	DownloadURL *string `json:"download_url,omitempty"`
	PreviewURL  *string `json:"preview_url,omitempty"`
	ID          string  `json:"id"`
	Filename    *string `json:"filename"`
	ContentType *string `json:"content_type"`
	SizeBytes   *int64  `json:"size_bytes"`
	ContentID   *string `json:"content_id"`
}
type Envelope struct {
	From              *string  `json:"from"`
	To                []string `json:"to"`
	CC                []string `json:"cc"`
	BCC               []string `json:"bcc"`
	ReplyTo           []string `json:"reply_to"`
	Subject           *string  `json:"subject"`
	InternetMessageID *string  `json:"internet_message_id"`
}
type Message struct {
	SenderAvatarURL *string `json:"sender_avatar_url,omitempty"`
	IsFavorite      bool    `json:"is_favorite"`
	Envelope
	ID               string       `json:"id"`
	InboxID          string       `json:"inbox_id"`
	ThreadID         string       `json:"thread_id"`
	Direction        string       `json:"direction"`
	OccurredAt       time.Time    `json:"occurred_at"`
	IsRead           bool         `json:"is_read"`
	ContentState     string       `json:"content_state"`
	ContentErrorCode *string      `json:"content_error_code"`
	Text             *string      `json:"text"`
	HTML             *string      `json:"html"`
	Attachments      []Attachment `json:"attachments"`
}
type ThreadPage struct {
	TotalThreads int64    `json:"total_threads"`
	Items        []Thread `json:"items"`
	NextCursor   string   `json:"next_cursor,omitempty"`
	ListRevision string   `json:"list_revision"`
	HistoryState string   `json:"history_state"`
}
type MessagePage struct {
	PreviousCursor string    `json:"previous_cursor,omitempty"`
	Thread         Thread    `json:"thread"`
	Items          []Message `json:"items"`
	NextCursor     string    `json:"next_cursor,omitempty"`
	SnapshotToken  string    `json:"snapshot_token"`
	ReadVersion    string    `json:"read_version"`
}
type ReadInput struct {
	IsRead          *bool    `json:"is_read"`
	ExpectedVersion string   `json:"expected_read_version"`
	MessageIDs      []string `json:"message_ids,omitempty"`
	SnapshotToken   string   `json:"snapshot_token,omitempty"`
}

// UnmarshalJSON preserves target presence so null or mixed targets cannot bypass
// the contract's exclusive message_ids/snapshot_token request shape.
func (in *ReadInput) UnmarshalJSON(raw []byte) error {
	type plain ReadInput
	var decoded plain
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(&decoded); e != nil {
		return e
	}
	var fields map[string]json.RawMessage
	if e := json.Unmarshal(raw, &fields); e != nil {
		return e
	}
	_, ids := fields["message_ids"]
	_, snapshot := fields["snapshot_token"]
	if ids == snapshot {
		return errInvalid
	}
	for _, value := range fields {
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
			return errInvalid
		}
	}
	*in = ReadInput(decoded)
	return nil
}

type ReadResult struct {
	Thread      Thread `json:"thread"`
	ReadVersion string `json:"read_version"`
}
type StageStatus struct {
	State     string     `json:"state"`
	ErrorCode string     `json:"error_code"`
	UpdatedAt *time.Time `json:"updated_at"`
}
type FolderCount struct {
	TotalMessages int64  `json:"total_messages"`
	Folder        string `json:"folder"`
	TotalThreads  int64  `json:"total_threads"`
	UnreadThreads int64  `json:"unread_threads"`
}
type Capabilities struct {
	Draft       bool `json:"can_manage_drafts"`
	SharedState bool `json:"can_change_shared_state"`
	OwnRead     bool `json:"can_change_own_read_state"` // Deprecated compatibility alias for Read.
	Read        bool `json:"can_change_read_state"`
	Send        bool `json:"can_send"`
}
type Status struct {
	FavoriteMessages int64            `json:"favorite_messages"`
	TotalMessages    int64            `json:"total_messages"`
	UnreadMessages   int64            `json:"unread_messages"`
	ReceivedMessages int64            `json:"received_messages"`
	SentMessages     int64            `json:"sent_messages"`
	InboxID          string           `json:"inbox_id"`
	HistoryState     string           `json:"history_state"`
	UnreadThreads    int64            `json:"unread_threads"`
	Folders          []FolderCount    `json:"folders"`
	Capabilities     Capabilities     `json:"capabilities"`
	Connection       StageStatus      `json:"connection"`
	History          StageStatus      `json:"history"`
	Receiving        StageStatus      `json:"receiving"`
	Sending          StageStatus      `json:"sending"`
	Hostinger        *HostingerStatus `json:"hostinger,omitempty"`
}

type HostingerStatus struct {
	Check          *InboxCheck       `json:"inbox_check,omitempty"`
	Capture        CaptureHealth     `json:"capture"`
	Progress       HostingerProgress `json:"progress"`
	Mode           string            `json:"receiving_mode"`
	PollSeconds    int               `json:"poll_interval_seconds"`
	CallbackError  string            `json:"callback_error"`
	LastReconciled *time.Time        `json:"last_reconciled_at"`
	LastCallback   *time.Time        `json:"last_callback_at"`
	Processed      int64             `json:"processed"`
	Total          int64             `json:"total"`
	Passes         int               `json:"passes"`
	SentObserved   int64             `json:"sent_observed"`
}
