package config

import (
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type Config struct {
	MailRawMaxBytes         int64
	AttachmentDir           string
	AttachmentQuota         int64
	AttachmentReserve       int64
	Address                 string
	DatabaseURL             string
	RedisURL                string
	AppOrigin               string
	CookieSecure            bool
	TrustedProxies          []string
	TOTPKey                 []byte
	ProviderKey             []byte
	HostingerCallbackOrigin string
}

func DatabaseURL() (string, error) {
	value := os.Getenv("DATABASE_URL")
	parsed, err := url.Parse(value)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "postgres" && parsed.Scheme != "postgresql") {
		return "", errors.New("DATABASE_URL must be a PostgreSQL connection URL")
	}
	return value, nil
}

func Load() (Config, error) {
	databaseURL, err := DatabaseURL()
	if err != nil {
		return Config{}, err
	}
	redisURL := os.Getenv("REDIS_URL")
	parsed, err := url.Parse(redisURL)
	if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "redis" && parsed.Scheme != "rediss") {
		return Config{}, errors.New("REDIS_URL must be a Redis connection URL")
	}
	address := os.Getenv("API_ADDR")
	if address == "" {
		address = ":8080"
	}
	if _, _, err := net.SplitHostPort(address); err != nil {
		return Config{}, errors.New("API_ADDR must be a host:port address")
	}
	origin := os.Getenv("APP_ORIGIN")
	parsedOrigin, err := url.Parse(origin)
	if err != nil || parsedOrigin == nil || parsedOrigin.Host == "" || parsedOrigin.User != nil || parsedOrigin.RawQuery != "" || parsedOrigin.Fragment != "" || parsedOrigin.Path != "" || (parsedOrigin.Scheme != "https" && parsedOrigin.Scheme != "http") {
		return Config{}, errors.New("APP_ORIGIN must be an http(s) origin without a path")
	}
	secure := parsedOrigin.Scheme == "https"
	if !secure && os.Getenv("AUTH_ALLOW_INSECURE_HTTP") != "true" {
		return Config{}, errors.New("HTTP authentication requires explicit AUTH_ALLOW_INSECURE_HTTP=true for local development")
	}
	var proxies []string
	for _, entry := range strings.Split(os.Getenv("TRUSTED_PROXY_CIDRS"), ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(entry); err != nil {
			return Config{}, errors.New("TRUSTED_PROXY_CIDRS must contain valid CIDRs")
		}
		proxies = append(proxies, entry)
	}
	key, err := TOTPKey()
	if err != nil {
		return Config{}, err
	}
	providerKey, err := ProviderKey()
	if err != nil {
		return Config{}, err
	}
	callback := os.Getenv("HOSTINGER_CALLBACK_ORIGIN")
	if callback == "" {
		callback = origin
	}
	dir := os.Getenv("ATTACHMENT_STORAGE_DIR")
	if dir != "" && !filepath.IsAbs(dir) {
		return Config{}, errors.New("ATTACHMENT_STORAGE_DIR must be absolute")
	}
	capacity := func(name string, fallback int64) (int64, error) {
		v := os.Getenv(name)
		if v == "" {
			return fallback, nil
		}
		return strconv.ParseInt(v, 10, 64)
	}
	quota, err := capacity("ATTACHMENT_STORAGE_MAX_BYTES", 10<<30)
	if err != nil || quota < 25<<20 {
		return Config{}, errors.New("invalid ATTACHMENT_STORAGE_MAX_BYTES")
	}
	reserve, err := capacity("ATTACHMENT_STORAGE_RESERVE_BYTES", 256<<20)
	if err != nil || reserve < 0 {
		return Config{}, errors.New("invalid ATTACHMENT_STORAGE_RESERVE_BYTES")
	}
	rawMax, err := capacity("MAIL_RAW_MAX_BYTES", 64<<20)
	if err != nil || rawMax < 25<<20 || rawMax > 128<<20 {
		return Config{}, errors.New("invalid MAIL_RAW_MAX_BYTES")
	}
	return Config{MailRawMaxBytes: rawMax, AttachmentDir: dir, AttachmentQuota: quota, AttachmentReserve: reserve, HostingerCallbackOrigin: callback, Address: address, DatabaseURL: databaseURL, RedisURL: redisURL, AppOrigin: origin, CookieSecure: secure, TrustedProxies: proxies, TOTPKey: key, ProviderKey: providerKey}, nil
}

// ProviderKey is optional: an unconfigured installation can still authenticate
// users and manage local inboxes. Invalid configured material is a startup error.
func ProviderKey() ([]byte, error) {
	var key []byte
	var err error
	if value := os.Getenv("PROVIDER_ENCRYPTION_KEY"); value != "" {
		key, err = base64.StdEncoding.DecodeString(value)
	} else if path := os.Getenv("PROVIDER_KEY_FILE"); path != "" {
		key, err = os.ReadFile(path)
	} else {
		return nil, nil
	}
	if err != nil || len(key) != 32 {
		return nil, errors.New("configure a persistent 32-byte PROVIDER_KEY_FILE or base64 PROVIDER_ENCRYPTION_KEY")
	}
	return key, nil
}

// TOTPKey is supplied by a secret manager/environment or a persistent raw key
// file. It is never derived from database credentials or generated per process.
func TOTPKey() ([]byte, error) {
	var key []byte
	var err error
	if value := os.Getenv("AUTH_TOTP_ENCRYPTION_KEY"); value != "" {
		key, err = base64.StdEncoding.DecodeString(value)
	} else if path := os.Getenv("AUTH_TOTP_KEY_FILE"); path != "" {
		key, err = os.ReadFile(path)
	}
	if err != nil || len(key) != 32 {
		return nil, errors.New("configure a persistent 32-byte AUTH_TOTP_KEY_FILE or base64 AUTH_TOTP_ENCRYPTION_KEY")
	}
	return key, nil
}
