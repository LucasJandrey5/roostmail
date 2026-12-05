package providers

import (
	"crypto/sha256"
	"encoding/hex"
	"roostmail/backend/internal/platform/secretbox"
	"strings"
)

func seal(key []byte, id, secret string) ([]byte, error) {
	if len(key) != 32 {
		return nil, errCode("provider_key_missing")
	}
	return secretbox.Seal(key, "roostmail/connections/v1/"+strings.ToLower(id), secret)
}
func unseal(key []byte, id string, data []byte) (string, error) {
	if len(key) != 32 {
		return "", errCode("provider_key_missing")
	}
	value, err := secretbox.Open(key, "roostmail/connections/v1/"+strings.ToLower(id), data)
	if err != nil {
		return "", errCode("provider_key_unreadable")
	}
	return value, nil
}
func fingerprint(secret string) string {
	v := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(v[:])
}
