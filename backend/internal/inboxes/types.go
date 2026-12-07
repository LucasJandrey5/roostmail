package inboxes

import (
	"errors"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"roostmail/backend/internal/platform/validation"
)

var (
	ErrNotFound   = errors.New("inbox not found")
	ErrForbidden  = errors.New("inbox action forbidden")
	ErrMember     = errors.New("select an active member")
	ErrConflict   = errors.New("inbox address already in use")
	ErrConnection = errors.New("select an available Hostinger or Resend connection")
	ErrBound      = errors.New("inbox address is bound to a provider")
)

type Capability string

const (
	Read Capability = "read"
	Send Capability = "send"
)

type Inbox struct {
	ConnectionID string    `json:"connection_id,omitempty"`
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Address      string    `json:"address"`
	Active       bool      `json:"active"`
	CanSend      bool      `json:"can_send"`
	Color        string    `json:"color,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}
type Member struct {
	UserID  string `json:"user_id"`
	Name    string `json:"name"`
	Email   string `json:"email"`
	Active  bool   `json:"active"`
	CanSend bool   `json:"can_send"`
}
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}
type Input struct {
	ConnectionID *string `json:"connection_id"`
	Name         *string `json:"name"`
	Address      *string `json:"address"`
	Active       *bool   `json:"active"`
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)
var localPattern = regexp.MustCompile("^[a-z0-9!#$%&'*+/=?^_`{|}~.-]+$")
var domainPattern = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]*[a-z0-9])?$`)

func validID(id string) bool { return uuidPattern.MatchString(id) }

// NormalizeAddress shares the installation's address policy with provider
// discovery. Provider-specific limits remain in each adapter.
func NormalizeAddress(value string) (string, bool) { return normalizeAddress(value) }

// Configured inbox addresses are ASCII and case-insensitive in this installation.
// Dots and plus suffixes remain significant; provider aliases are never inferred.
func normalizeAddress(value string) (string, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if len(value) > 254 {
		return "", false
	}
	parsed, err := mail.ParseAddress(value)
	if err != nil || parsed.Address != value || parsed.Name != "" {
		return "", false
	}
	local, domain, ok := strings.Cut(value, "@")
	if !ok || len(local) > 64 || !localPattern.MatchString(local) || strings.HasPrefix(local, ".") || strings.HasSuffix(local, ".") || strings.Contains(local, "..") {
		return "", false
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return "", false
	}
	for _, label := range labels {
		if len(label) > 63 || !domainPattern.MatchString(label) {
			return "", false
		}
	}
	return value, true
}

func (in *Input) validate(create bool) validation.Fields {
	fields := validation.Fields{}
	if create && (in.ConnectionID == nil || !validID(*in.ConnectionID)) {
		fields["connection_id"] = validation.Field{Code: "inbox_connection", Message: "Choose an available Hostinger or Resend connection."}
	}
	if !create && in.ConnectionID != nil {
		fields["connection_id"] = validation.Field{Code: "inbox_connection", Message: "An inbox connection cannot be changed."}
	}
	if create && in.Name == nil {
		fields["name"] = validation.Field{Code: "required_name", Message: "Enter an inbox name."}
	}
	if create && in.Address == nil {
		fields["address"] = validation.Field{Code: "required_address", Message: "Enter an email address."}
	}
	if in.Name != nil {
		name := strings.TrimSpace(*in.Name)
		if !utf8.ValidString(name) || utf8.RuneCountInString(name) < 1 || utf8.RuneCountInString(name) > 100 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
			fields["name"] = validation.Field{Code: "inbox_name", Message: "Use 1–100 characters without control characters.", Params: map[string]int{"min": 1, "max": 100}}
		}
		in.Name = &name
	}
	if in.Address != nil {
		address, ok := normalizeAddress(*in.Address)
		if !ok {
			fields["address"] = validation.Field{Code: "ascii_email", Message: "Enter an email address, such as support@example.com. Use an ASCII address."}
		}
		in.Address = &address
	}
	if !create && in.Name == nil && in.Address == nil && in.Active == nil {
		fields["form"] = validation.Field{Code: "empty_update", Message: "Provide an inbox name, email address, or status."}
	}
	return fields
}
