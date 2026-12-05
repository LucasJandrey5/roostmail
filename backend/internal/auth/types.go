package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"time"
)

type User struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	Role      string    `json:"role"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

type Invitation struct {
	ID         int64      `json:"id"`
	Email      string     `json:"email"`
	CreatedAt  time.Time  `json:"created_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	AcceptedAt *time.Time `json:"accepted_at"`
	RevokedAt  *time.Time `json:"revoked_at"`
}

type Attempt struct {
	ID         int64     `json:"id"`
	OccurredAt time.Time `json:"occurred_at"`
	Email      *string   `json:"attempted_email"`
	UserID     *string   `json:"user_id"`
	IP         *string   `json:"ip_address"`
	UserAgent  string    `json:"user_agent"`
	Outcome    string    `json:"outcome"`
	Reason     string    `json:"reason_code"`
	RequestID  string    `json:"request_id"`
	locale     string
	loginAlert bool
}

func newID() string {
	var value [16]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic("secure randomness unavailable")
	}
	value[6] = (value[6] & 0x0f) | 0x40
	value[8] = (value[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", value[0:4], value[4:6], value[6:8], value[8:10], value[10:16])
}

func newToken() string {
	var value [32]byte
	if _, err := rand.Read(value[:]); err != nil {
		panic("secure randomness unavailable")
	}
	return base64.RawURLEncoding.EncodeToString(value[:])
}

func tokenHash(token string) []byte { value := sha256.Sum256([]byte(token)); return value[:] }

func validToken(token string) bool {
	value, err := base64.RawURLEncoding.DecodeString(token)
	return err == nil && len(value) == 32 && len(token) == 43
}
