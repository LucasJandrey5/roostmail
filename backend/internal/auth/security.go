package auth

import (
	"context"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"mime"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/redis/go-redis/v9"
)

func clean(value string, limit int) string {
	value = strings.ToValidUTF8(value, "")
	value = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, value)
	if len(value) > limit {
		value = value[:limit]
		for !utf8.ValidString(value) {
			value = value[:len(value)-1]
		}
	}
	return value
}

func (h *Handler) sessionCookie() string {
	if h.options.Secure {
		return "__Host-ti_session"
	}
	return "ti_session"
}
func (h *Handler) csrfCookie() string {
	if h.options.Secure {
		return "__Host-ti_csrf"
	}
	return "ti_csrf"
}
func cookieValue(r *http.Request, name string) string {
	c, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}
func (h *Handler) cookie(w http.ResponseWriter, name, value string, age int) {
	http.SetCookie(w, &http.Cookie{Name: name, Value: value, Path: "/", HttpOnly: true, Secure: h.options.Secure, SameSite: http.SameSiteLaxMode, MaxAge: age})
}
func (h *Handler) setSession(w http.ResponseWriter, token string) {
	h.cookie(w, h.sessionCookie(), token, 7*24*60*60)
	h.cookie(w, h.csrfCookie(), "", -1)
}
func (h *Handler) clearSession(w http.ResponseWriter) {
	h.cookie(w, h.sessionCookie(), "", -1)
	h.cookie(w, h.csrfCookie(), "", -1)
}
func binding(token string) string {
	if token == "" {
		return "anonymous"
	}
	return hex.EncodeToString(tokenHash(token))
}

func (h *Handler) csrf(ctx context.Context, w http.ResponseWriter, r *http.Request, session string) (string, error) {
	token := cookieValue(r, h.csrfCookie())
	if validToken(token) {
		value, err := h.redis.Get(ctx, h.prefix+"csrf:"+binding(token)).Result()
		if err == nil && value == binding(session) {
			return token, nil
		}
		if err != nil && !errors.Is(err, redis.Nil) {
			return "", err
		}
	}
	token = newToken()
	if err := h.redis.Set(ctx, h.prefix+"csrf:"+binding(token), binding(session), time.Hour).Err(); err != nil {
		return "", err
	}
	h.cookie(w, h.csrfCookie(), token, 3600)
	return token, nil
}

func (h *Handler) mutation(r *http.Request) error {
	return h.mutationMedia(r, "application/json")
}
func (h *Handler) mutationMedia(r *http.Request, expectedMedia string) error {
	if r.Header.Get("Origin") != h.options.Origin || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return errForbidden
	}
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != expectedMedia {
		return errForbidden
	}
	token := r.Header.Get("X-CSRF-Token")
	if !validToken(token) || subtle.ConstantTimeCompare([]byte(token), []byte(cookieValue(r, h.csrfCookie()))) != 1 {
		return errForbidden
	}
	value, err := h.redis.Get(r.Context(), h.prefix+"csrf:"+binding(token)).Result()
	if errors.Is(err, redis.Nil) {
		return errForbidden
	}
	if err != nil {
		return err
	}
	if value != binding(cookieValue(r, h.sessionCookie())) {
		return errForbidden
	}
	return nil
}

var throttleScript = redis.NewScript(`
local a=redis.call('INCR',KEYS[1]); if a==1 then redis.call('EXPIRE',KEYS[1],900) end
local b=redis.call('INCR',KEYS[2]); if b==1 then redis.call('EXPIRE',KEYS[2],900) end
if a>tonumber(ARGV[1]) or b>tonumber(ARGV[2]) then return 0 end
return 1`)

func (h *Handler) allowed(r *http.Request, action, email string) (bool, error) {
	ip := h.clientIP(r)
	keys := []string{h.prefix + "limit:" + action + ":account:" + binding(email), h.prefix + "limit:" + action + ":ip:" + binding(ip)}
	result, err := throttleScript.Run(r.Context(), h.redis, keys, 10, 60).Int()
	return result == 1, err
}

func (h *Handler) trusted(ip net.IP) bool {
	for _, network := range h.proxies {
		if network.Contains(ip) {
			return true
		}
	}
	return false
}
func (h *Handler) clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return ""
	}
	if h.trusted(ip) {
		parts := strings.Split(r.Header.Get("X-Forwarded-For"), ",")
		for i := len(parts) - 1; i >= 0; i-- {
			next := net.ParseIP(strings.TrimSpace(parts[i]))
			if next == nil {
				break
			}
			ip = next
			if !h.trusted(ip) {
				break
			}
		}
	}
	return ip.String()
}

func (h *Handler) attempt(r *http.Request) Attempt {
	a := Attempt{UserAgent: clean(r.UserAgent(), 512), RequestID: newID(), Outcome: "failure"}
	a.locale = "en"
	if cookieValue(r, "roostmail-locale") == "pt-BR" {
		a.locale = "pt-BR"
	}
	if ip := h.clientIP(r); ip != "" {
		a.IP = &ip
	}
	return a
}

func (h *Handler) auditFailure(w http.ResponseWriter, r *http.Request, a Attempt, status int, code, message string) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 2*time.Second)
	defer cancel()
	if err := recordAttempt(ctx, h.store.db, a); err != nil {
		h.failure(w, err)
		return
	}
	if status == http.StatusTooManyRequests {
		w.Header().Set("Retry-After", "900")
	}
	writeError(w, status, code, message, nil)
}
