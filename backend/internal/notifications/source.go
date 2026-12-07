package notifications

import "context"

// Delivery keeps decrypted credentials in worker memory only. The source owns
// a short connection lease so replacement/disconnect cannot race a dispatch.
type Delivery struct {
	From, Key, ConnectionID, LeaseToken string
	Generation                          int64
	Provider, MailboxID                 string
	NonIdempotent                       bool
}
type Source interface {
	AcquireNotification(context.Context, int64, int64) (Delivery, error)
	ReleaseNotification(context.Context, Delivery) error
}
type SourceError struct {
	Code  string
	Retry bool
}

func (e *SourceError) Error() string { return e.Code }
