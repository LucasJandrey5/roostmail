// Package secretbox provides purpose-bound encryption for server-side secrets.
package secretbox

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
)

var ErrKey = errors.New("secret key unavailable")

func aead(key []byte) (cipher.AEAD, error) {
	if len(key) != 32 {
		return nil, ErrKey
	}
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, ErrKey
	}
	return cipher.NewGCM(b)
}
func Seal(key []byte, purpose, value string) ([]byte, error) {
	g, e := aead(key)
	if e != nil {
		return nil, e
	}
	n := make([]byte, g.NonceSize())
	if _, e = rand.Read(n); e != nil {
		return nil, e
	}
	return g.Seal(append([]byte{1}, n...), n, []byte(value), []byte(purpose)), nil
}
func Open(key []byte, purpose string, data []byte) (string, error) {
	g, e := aead(key)
	if e != nil {
		return "", e
	}
	if len(data) < 1+g.NonceSize()+g.Overhead() || data[0] != 1 {
		return "", ErrKey
	}
	b, e := g.Open(nil, data[1:1+g.NonceSize()], data[1+g.NonceSize():], []byte(purpose))
	if e != nil {
		return "", ErrKey
	}
	return string(b), nil
}
