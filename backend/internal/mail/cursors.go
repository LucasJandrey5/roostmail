package mail

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"time"

	"golang.org/x/crypto/hkdf"
)

type cursor struct {
	Backwards    bool      `json:"back,omitempty"`
	ReadRevision int64     `json:"rr,omitempty"`
	Tier         int       `json:"tier,omitempty"`
	Cost         int64     `json:"cost,omitempty"`
	Score        int64     `json:"score,omitempty"`
	Kind         string    `json:"k"`
	Actor        string    `json:"a"`
	Inbox        string    `json:"i"`
	Thread       string    `json:"t,omitempty"`
	Folder       string    `json:"f,omitempty"`
	Limit        int       `json:"l,omitempty"`
	Revision     int64     `json:"r,omitempty"`
	Watermark    int64     `json:"w,omitempty"`
	AfterAt      time.Time `json:"at,omitzero"`
	AfterID      string    `json:"id,omitempty"`
	Expires      int64     `json:"exp"`
}

func (s *Service) cursorKey() ([]byte, error) {
	if len(s.key) != 32 {
		return nil, code("service_unavailable")
	}
	k := make([]byte, 32)
	_, e := io.ReadFull(hkdf.New(sha256.New, s.key, nil, []byte("roostmail/mail-cursors/v1")), k)
	return k, e
}
func (s *Service) sign(c cursor) (string, error) {
	key, e := s.cursorKey()
	if e != nil {
		return "", e
	}
	if c.Expires == 0 {
		c.Expires = s.now().Add(15 * time.Minute).Unix()
	}
	data, e := json.Marshal(c)
	if e != nil {
		return "", e
	}
	body := base64.RawURLEncoding.EncodeToString(data)
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(body))
	return body + "." + base64.RawURLEncoding.EncodeToString(h.Sum(nil)), nil
}
func (s *Service) parse(token string, scope cursor) (cursor, error) {
	var c cursor
	if len(token) > 2048 {
		return c, errCursor
	}
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return c, errCursor
	}
	key, e := s.cursorKey()
	if e != nil {
		return c, e
	}
	sig, e := base64.RawURLEncoding.DecodeString(parts[1])
	if e != nil {
		return c, errCursor
	}
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(parts[0]))
	if !hmac.Equal(sig, h.Sum(nil)) {
		return c, errCursor
	}
	raw, e := base64.RawURLEncoding.DecodeString(parts[0])
	if e != nil || json.Unmarshal(raw, &c) != nil {
		return c, errCursor
	}
	if c.Kind != scope.Kind || c.Actor != scope.Actor || c.Inbox != scope.Inbox || c.Thread != scope.Thread || c.Folder != scope.Folder || c.Limit != scope.Limit || c.Expires <= s.now().Unix() || c.Expires > s.now().Add(15*time.Minute).Unix()+5 || c.Watermark < 0 || c.Revision < 0 {
		return c, errCursor
	}
	if c.AfterID != "" && (!validID(c.AfterID) || c.AfterAt.IsZero()) {
		return c, errCursor
	}
	return c, nil
}
