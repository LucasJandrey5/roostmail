package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"
)

var errMFA = errors.New("invalid second factor")
var errMFARequired = errors.New("second factor enrollment required")
var errMFAPolicy = errors.New("second factor required by policy")

type MFAState struct {
	Required               bool   `json:"required"`
	Enrolled               bool   `json:"enrolled"`
	State                  string `json:"state"`
	RecoveryCodesRemaining int    `json:"recovery_codes_remaining"`
}

func totpCipher(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, errors.New("TOTP encryption requires a persistent 32-byte key")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func (h *Handler) sealSecret(user string, secret []byte) ([]byte, error) {
	nonce := make([]byte, h.totp.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return h.totp.Seal(append([]byte{1}, nonce...), nonce, secret, []byte("roostmail:totp:"+user)), nil
}
func (h *Handler) openSecret(user string, value []byte) ([]byte, error) {
	n := h.totp.NonceSize()
	if len(value) < 1+n+h.totp.Overhead() || value[0] != 1 {
		return nil, errors.New("invalid encrypted factor")
	}
	return h.totp.Open(nil, value[1:1+n], value[1+n:], []byte("roostmail:totp:"+user))
}

// RFC 4226 dynamic truncation, with the RFC 6238 30-second moving counter.
// SHA-1 here is the interoperable TOTP HMAC algorithm, not password hashing.
func totpCode(secret []byte, counter int64, digits int) string {
	var message [8]byte
	binary.BigEndian.PutUint64(message[:], uint64(counter))
	mac := hmac.New(sha1.New, secret)
	_, _ = mac.Write(message[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 15
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	modulus := uint32(1000000)
	if digits == 8 {
		modulus = 100000000
	}
	return fmt.Sprintf("%0*d", digits, value%modulus)
}
func matchTOTP(secret []byte, code string, now time.Time, previous int64) (int64, bool) {
	if len(code) != 6 {
		return 0, false
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	current := now.Unix() / 30
	for _, step := range []int64{1, 0, -1} {
		counter := current + step
		if counter > previous && subtle.ConstantTimeCompare([]byte(totpCode(secret, counter, 6)), []byte(code)) == 1 {
			return counter, true
		}
	}
	return 0, false
}
func newTOTPSecret() ([]byte, error) {
	value := make([]byte, 20)
	_, err := rand.Read(value)
	return value, err
}
func enrollmentURI(email string, secret []byte) (string, string) {
	key := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
	query := url.Values{"secret": {key}, "issuer": {"RoostMail"}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return key, "otpauth://totp/" + url.PathEscape("RoostMail:"+email) + "?" + query.Encode()
}
func recoveryValue(code string) string {
	return strings.ToUpper(strings.ReplaceAll(strings.TrimSpace(code), "-", ""))
}
func newRecoveryCodes() ([]string, error) {
	result := make([]string, 10)
	for i := range result {
		var value [16]byte
		if _, err := rand.Read(value[:]); err != nil {
			return nil, err
		}
		raw := strings.ToUpper(hex.EncodeToString(value[:]))
		result[i] = raw[:8] + "-" + raw[8:16] + "-" + raw[16:24] + "-" + raw[24:]
	}
	return result, nil
}
