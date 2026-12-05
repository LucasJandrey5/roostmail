package providers

import (
	"crypto/rand"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type errCode string

func (e errCode) Error() string { return string(e) }

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var localPattern = regexp.MustCompile(`^[a-z0-9._%\-]+$`)

func id() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic("random source unavailable")
	}
	b[6] = (b[6] & 15) | 64
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}
func validName(v string, n int) bool {
	return utf8.ValidString(v) && utf8.RuneCountInString(v) > 0 && utf8.RuneCountInString(v) <= n && strings.IndexFunc(v, unicode.IsControl) < 0
}

// Provider is persisted with each connection and source; remote identities are connection scoped.
type Provider string

const (
	Resend    Provider = "resend"
	Hostinger Provider = "hostinger"
)

type Definition struct {
	Provider             Provider `json:"provider"`
	CredentialsAvailable bool     `json:"credentials_available"`
	MailAvailable        bool     `json:"mail_available"`
}

func Definitions() []Definition {
	return []Definition{{Resend, true, false}, {Hostinger, true, true}}
}

type Connection struct {
	ID            string     `json:"id"`
	Provider      Provider   `json:"provider"`
	Name          string     `json:"name"`
	Fingerprint   string     `json:"fingerprint"`
	Generation    int64      `json:"generation"`
	Status        string     `json:"status"`
	LastCheckedAt *time.Time `json:"last_checked_at"`
	ErrorCode     string     `json:"error_code"`
	CreatedAt     time.Time  `json:"created_at"`
}
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}
