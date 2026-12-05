package auth

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPasswordPolicyAndHash(t *testing.T) {
	p := passwords{make(chan struct{}, 1)}
	for _, password := range []string{"short", strings.Repeat("x", 15), strings.Repeat("x", 129), "passwordpassword", "abc\x00defghijklmnop"} {
		if validPassword(password) {
			t.Errorf("accepted weak/invalid password")
		}
	}
	password := "A deliberately long phrase 2026!"
	if !validPassword(password) {
		t.Fatal("passphrase rejected")
	}
	hash, err := p.hash(context.Background(), password)
	if err != nil {
		t.Fatal(err)
	}
	second, err := p.hash(context.Background(), password)
	if err != nil {
		t.Fatal(err)
	}
	if hash == second {
		t.Fatal("password salts reused")
	}
	if !p.verify(context.Background(), password, hash) || p.verify(context.Background(), "wrong password", hash) {
		t.Fatal("password comparison failed")
	}
	for _, bad := range []string{"", strings.Replace(hash, "m=65536", "m=4294967295", 1), strings.Replace(hash, "v=19", "v=16", 1), hash + "$extra"} {
		if p.verify(context.Background(), password, bad) {
			t.Fatal("malformed hash accepted")
		}
	}
	unicodeHash, err := p.hash(context.Background(), "Caf\u00e9 is my favorite place!")
	if err != nil {
		t.Fatal(err)
	}
	if !p.verify(context.Background(), "Cafe\u0301 is my favorite place!", unicodeHash) {
		t.Fatal("NFC normalization mismatch")
	}
}

func TestEmailIdentityAndMetadata(t *testing.T) {
	email, valid := normalizeEmail("  Person+one@Example.COM  ")
	if !valid || email != "person+one@example.com" {
		t.Fatal("email normalization failed")
	}
	for _, email := range []string{"Name <person@example.com>", "not an email", "a@example.com\r\nInjected: true"} {
		if _, valid := normalizeEmail(email); valid {
			t.Fatal("invalid login identifier accepted")
		}
	}
	if got := clean(strings.Repeat("é", 300)+"\x00\n", 512); len(got) > 512 || strings.ContainsRune(got, 0) {
		t.Fatal("audit metadata not bounded")
	}
	h := Handler{}
	r := httptest.NewRequest("POST", "http://example.test", nil)
	r.RemoteAddr = "198.51.100.5:1234"
	r.Header.Set("X-Forwarded-For", "203.0.113.99")
	if h.clientIP(r) != "198.51.100.5" {
		t.Fatal("untrusted forwarded address accepted")
	}
}

func TestSessionCookieAttributes(t *testing.T) {
	h := Handler{options: Options{Secure: true}}
	w := httptest.NewRecorder()
	h.setSession(w, newToken())
	cookies := w.Result().Cookies()
	if len(cookies) != 2 || cookies[0].Name != "__Host-ti_session" || !cookies[0].HttpOnly || !cookies[0].Secure || cookies[0].Domain != "" || cookies[0].Path != "/" || cookies[0].MaxAge != 604800 {
		t.Fatal("insecure session cookie")
	}
}

func BenchmarkPasswordHash(b *testing.B) {
	p := passwords{make(chan struct{}, 1)}
	for b.Loop() {
		if _, err := p.hash(context.Background(), "A benchmark-only password phrase!"); err != nil {
			b.Fatal(err)
		}
	}
}
