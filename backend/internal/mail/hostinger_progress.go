package mail

import "time"

// HostingerProgress separates current work from retained coverage and the last
// failure. Both administrator summaries and authorized inbox status use the
// same database projection; callers must retain their own authorization.
type HostingerProgress struct {
	Phase            string     `json:"phase"`
	Coverage         string     `json:"coverage"`
	Stored           int64      `json:"stored_messages"`
	Exceptions       int64      `json:"exceptions"`
	LastProgress     *time.Time `json:"last_progress_at"`
	LastCheck        *time.Time `json:"last_history_check_at"`
	RetryAt          *time.Time `json:"retry_at"`
	ExceptionRetryAt *time.Time `json:"exception_retry_at"`
	LastError        string     `json:"last_error_code"`
	HTTPStatus       int        `json:"last_http_status"`
}
