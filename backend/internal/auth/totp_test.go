package auth

import (
	"bytes"
	"testing"
	"time"
)

func TestTOTPRFC6238VectorsAndReplay(t *testing.T) {
	secret := []byte("12345678901234567890")
	for _, v := range []struct {
		timestamp int64
		code      string
	}{{59, "94287082"}, {1111111109, "07081804"}, {1111111111, "14050471"}, {1234567890, "89005924"}, {2000000000, "69279037"}, {20000000000, "65353130"}} {
		if got := totpCode(secret, v.timestamp/30, 8); got != v.code {
			t.Fatalf("RFC vector at %d: %s", v.timestamp, got)
		}
	}
	now := time.Unix(1234567890, 0)
	counter := now.Unix() / 30
	code := totpCode(secret, counter, 6)
	if _, ok := matchTOTP(secret, code, now, -1); !ok {
		t.Fatal("valid code rejected")
	}
	if _, ok := matchTOTP(secret, code, now, counter); ok {
		t.Fatal("replay accepted")
	}
	for _, code := range []string{"12345", "1234567", "１２３４５６", " 123456", totpCode(secret, counter-2, 6), totpCode(secret, counter+2, 6)} {
		if _, ok := matchTOTP(secret, code, now, -1); ok {
			t.Fatal("invalid code accepted")
		}
	}
	for _, offset := range []int64{-1, 1} {
		if _, ok := matchTOTP(secret, totpCode(secret, counter+offset, 6), now, -1); !ok {
			t.Fatal("clock tolerance rejected")
		}
	}
}
func TestTOTPSecretEncryption(t *testing.T) {
	if _, err := totpCipher(nil); err == nil {
		t.Fatal("missing key accepted")
	}
	a, _ := totpCipher(make([]byte, 32))
	h := Handler{totp: a}
	secret := []byte("12345678901234567890")
	value, err := h.sealSecret("user-one", secret)
	if err != nil || bytes.Contains(value, secret) {
		t.Fatal("seed not encrypted")
	}
	again, _ := h.sealSecret("user-one", secret)
	if bytes.Equal(value, again) {
		t.Fatal("nonce reused")
	}
	if got, err := h.openSecret("user-one", value); err != nil || !bytes.Equal(got, secret) {
		t.Fatal("cannot decrypt")
	}
	if _, err := h.openSecret("user-two", value); err == nil {
		t.Fatal("cross-account seed accepted")
	}
	value[len(value)-1] ^= 1
	if _, err := h.openSecret("user-one", value); err == nil {
		t.Fatal("tampered seed accepted")
	}
	for _, value := range [][]byte{nil, {1}, {2, 3, 4}} {
		if _, err := h.openSecret("user-one", value); err == nil {
			t.Fatal("malformed seed accepted")
		}
	}
	codes, err := newRecoveryCodes()
	if err != nil || len(codes) != 10 {
		t.Fatal("recovery codes unavailable")
	}
	seen := map[string]bool{}
	for _, code := range codes {
		raw := recoveryValue(code)
		if len(raw) != 32 || seen[raw] {
			t.Fatal("invalid recovery entropy/uniqueness")
		}
		seen[raw] = true
	}
}
