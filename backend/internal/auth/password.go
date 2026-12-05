package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"net/mail"
	"strings"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"
)

const hashMemory = 64 * 1024
const hashIterations = 3

type passwords struct{ slots chan struct{} }

func normalizeEmail(email string) (string, bool) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	return email, err == nil && address.Address == email && len(email) <= 254 && strings.Count(email, "@") == 1 && !strings.ContainsAny(email, "\r\n\x00")
}

func validName(name string) bool {
	return utf8.ValidString(name) && utf8.RuneCountInString(name) >= 1 && utf8.RuneCountInString(name) <= 100 && !strings.ContainsFunc(name, unicode.IsControl)
}

func validPassword(password string) bool {
	password = norm.NFC.String(password)
	if !utf8.ValidString(password) || utf8.RuneCountInString(password) < 15 || utf8.RuneCountInString(password) > 128 || strings.ContainsRune(password, 0) {
		return false
	}
	// Reject common long choices as well as repetitions. This starter blocklist
	// is intentionally local: creating an account never sends its password away.
	blocked := map[string]bool{"passwordpassword": true, "123456789012345": true, "1234567890123456": true, "qwertyuiopasdfgh": true, "letmeinletmeinletmein": true, "correct horse battery staple": true}
	if blocked[strings.ToLower(password)] {
		return false
	}
	var first rune
	repeated := true
	for index, char := range password {
		if index == 0 {
			first = char
		}
		if char != first {
			repeated = false
		}
	}
	return !repeated
}

func (p passwords) derive(ctx context.Context, password string, salt []byte) ([]byte, error) {
	select {
	case p.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-p.slots }()
	return argon2.IDKey([]byte(norm.NFC.String(password)), salt, hashIterations, hashMemory, 1, 32), nil
}

func (p passwords) hash(ctx context.Context, password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	key, err := p.derive(ctx, password, salt)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=3,p=1$%s$%s", base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func (p passwords) verify(ctx context.Context, password, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" || parts[2] != "v=19" || parts[3] != "m=65536,t=3,p=1" {
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil || len(salt) != 16 {
		return false
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(expected) != 32 {
		return false
	}
	key, err := p.derive(ctx, password, salt)
	return err == nil && subtle.ConstantTimeCompare(key, expected) == 1
}
