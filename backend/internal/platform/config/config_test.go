package config

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
)

func TestAuthenticationConfiguration(t *testing.T) {
	t.Setenv("PROVIDER_KEY_FILE", "")
	t.Setenv("PROVIDER_ENCRYPTION_KEY", "")
	t.Setenv("AUTH_TOTP_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("DATABASE_URL", "postgres://test:dummy@localhost/test?sslmode=disable")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("API_ADDR", ":8080")
	t.Setenv("APP_ORIGIN", "https://inbox.example.test")
	t.Setenv("AUTH_ALLOW_INSECURE_HTTP", "")
	t.Setenv("TRUSTED_PROXY_CIDRS", "")
	cfg, err := Load()
	if err != nil || !cfg.CookieSecure || len(cfg.TrustedProxies) != 0 {
		t.Fatal("HTTPS must default to secure cookies and no trusted proxies")
	}
	t.Setenv("APP_ORIGIN", "http://localhost:3100")
	if _, err := Load(); err == nil {
		t.Fatal("HTTP accepted without explicit local opt-in")
	}
	t.Setenv("AUTH_ALLOW_INSECURE_HTTP", "true")
	if cfg, err := Load(); err != nil || cfg.CookieSecure {
		t.Fatal("explicit development HTTP rejected")
	}
	for _, origin := range []string{"", "https://inbox.example.test/path", "https://person@inbox.example.test", "https://inbox.example.test?x=1", "https://inbox.example.test#fragment"} {
		t.Setenv("APP_ORIGIN", origin)
		if _, err := Load(); err == nil {
			t.Fatal("invalid origin accepted")
		}
	}
	t.Setenv("APP_ORIGIN", "https://inbox.example.test")
	t.Setenv("TRUSTED_PROXY_CIDRS", "not-a-network")
	if _, err := Load(); err == nil {
		t.Fatal("invalid proxy range accepted")
	}
}

func TestTOTPKeyConfiguration(t *testing.T) {
	t.Setenv("AUTH_TOTP_ENCRYPTION_KEY", "")
	t.Setenv("AUTH_TOTP_KEY_FILE", "")
	if _, err := TOTPKey(); err == nil {
		t.Fatal("missing key accepted")
	}
	t.Setenv("AUTH_TOTP_ENCRYPTION_KEY", "not-base64")
	if _, err := TOTPKey(); err == nil {
		t.Fatal("malformed key accepted")
	}
	t.Setenv("AUTH_TOTP_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 16)))
	if _, err := TOTPKey(); err == nil {
		t.Fatal("short key accepted")
	}
	t.Setenv("AUTH_TOTP_ENCRYPTION_KEY", "")
	path := filepath.Join(t.TempDir(), "key")
	if err := os.WriteFile(path, make([]byte, 32), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("AUTH_TOTP_KEY_FILE", path)
	if value, err := TOTPKey(); err != nil || len(value) != 32 {
		t.Fatal("raw key file rejected")
	}
	t.Setenv("AUTH_TOTP_KEY_FILE", path+".missing")
	if _, err := TOTPKey(); err == nil {
		t.Fatal("missing key file accepted")
	}
}

func TestProviderKeyConfiguration(t *testing.T) {
	t.Setenv("PROVIDER_ENCRYPTION_KEY", "")
	t.Setenv("PROVIDER_KEY_FILE", "")
	if key, err := ProviderKey(); err != nil || len(key) != 0 {
		t.Fatal("optional key", err)
	}
	t.Setenv("PROVIDER_ENCRYPTION_KEY", "bad")
	if _, err := ProviderKey(); err == nil {
		t.Fatal("bad key accepted")
	}
	t.Setenv("PROVIDER_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if key, err := ProviderKey(); err != nil || len(key) != 32 {
		t.Fatal(err)
	}
}

func TestRawMailConfigurationBounds(t *testing.T) {
	t.Setenv("AUTH_TOTP_ENCRYPTION_KEY", base64.StdEncoding.EncodeToString(make([]byte, 32)))
	t.Setenv("DATABASE_URL", "postgres://fixture:dummy@localhost/fixture?sslmode=disable")
	t.Setenv("REDIS_URL", "redis://localhost:6379/0")
	t.Setenv("APP_ORIGIN", "https://mail.example.test")
	t.Setenv("MAIL_RAW_MAX_BYTES", "")
	if cfg, err := Load(); err != nil || cfg.MailRawMaxBytes != 64<<20 {
		t.Fatal("raw default", cfg.MailRawMaxBytes, err)
	}
	for _, value := range []string{"0", "-1", "26214399", "134217729", "invalid"} {
		t.Setenv("MAIL_RAW_MAX_BYTES", value)
		if _, err := Load(); err == nil {
			t.Fatal("unbounded raw configuration", value)
		}
	}
	for _, value := range []string{"26214400", "134217728"} {
		t.Setenv("MAIL_RAW_MAX_BYTES", value)
		if _, err := Load(); err != nil {
			t.Fatal("bounded raw configuration", value, err)
		}
	}
}
