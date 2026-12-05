// Package resend implements the installation-owned notification subset of the Resend REST contract.
// Credentials never enter errors, logs, or public response structures.
package resend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Record struct {
	Record   string `json:"record"`
	Name     string `json:"name"`
	Type     string `json:"type"`
	Value    string `json:"value"`
	TTL      string `json:"ttl"`
	Status   string `json:"status"`
	Priority *int   `json:"priority,omitempty"`
}
type Capabilities struct {
	Sending   string `json:"sending"`
	Receiving string `json:"receiving"`
}
type Domain struct {
	ID            string       `json:"id"`
	Name          string       `json:"name"`
	Region        string       `json:"region"`
	Status        string       `json:"status"`
	OpenTracking  bool         `json:"open_tracking"`
	ClickTracking bool         `json:"click_tracking"`
	TLS           string       `json:"tls,omitempty"`
	Capabilities  Capabilities `json:"capabilities"`
	Records       []Record     `json:"records"`
}
type Page[T any] struct {
	Data    []T  `json:"data"`
	HasMore bool `json:"has_more"`
}
type Error struct {
	Code       string
	Status     int
	RetryAfter time.Duration
}

func (e *Error) Error() string { return e.Code }
func (e *Error) Transient() bool {
	return e.Status == 0 || e.Status == 429 || e.Status >= 500 || e.Code == "provider_in_progress"
}

// Gate coordinates installation-wide request spacing and provider cooldowns.
type Gate interface {
	Wait(context.Context) error
	Cooldown(context.Context, time.Duration)
}
type Client struct {
	http *http.Client
	gate Gate
}

func New(gate Gate) *Client { return NewWithTransport(http.DefaultTransport, gate) }

// NewWithTransport allows isolated transport fixtures; the production URL remains fixed.
func NewWithTransport(transport http.RoundTripper, gate Gate) *Client {
	return &Client{http: &http.Client{Transport: transport, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, gate: gate}
}
func (c *Client) do(ctx context.Context, key, method, path string, in, out any) error {
	return c.doBounded(ctx, key, method, path, in, out, 2<<20)
}
func (c *Client) doBounded(ctx context.Context, key, method, path string, in, out any, bound int64) error {
	return c.doHeaders(ctx, key, method, path, in, out, bound, nil)
}
func (c *Client) doHeaders(ctx context.Context, key, method, path string, in, out any, bound int64, headers map[string]string) error {
	if c.gate != nil {
		if err := c.gate.Wait(ctx); err != nil {
			return &Error{Code: "provider_unavailable"}
		}
	}
	var data []byte
	var err error
	if in != nil {
		data, err = json.Marshal(in)
		if err != nil {
			return &Error{Code: "provider_invalid_input", Status: 400}
		}
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.resend.com"+path, bytes.NewReader(data))
	if err != nil {
		return &Error{Code: "provider_unavailable"}
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "RoostMail/0.1")
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return &Error{Code: "provider_unavailable"}
	}
	defer res.Body.Close()
	retry := time.Duration(0)
	if seconds, e := strconv.Atoi(res.Header.Get("Retry-After")); e == nil && seconds > 0 {
		retry = time.Duration(min(seconds, 86400)) * time.Second
	}
	if retry == 0 {
		if at, e := http.ParseTime(res.Header.Get("Retry-After")); e == nil {
			retry = min(max(time.Until(at), 0), 24*time.Hour)
		}
	}
	if res.Header.Get("ratelimit-remaining") == "0" {
		if seconds, e := strconv.Atoi(res.Header.Get("ratelimit-reset")); e == nil {
			retry = max(retry, time.Duration(min(max(seconds, 1), 86400))*time.Second)
		}
	}
	if res.StatusCode == 429 {
		retry = max(retry, time.Second)
	}
	if c.gate != nil && retry > 0 {
		c.gate.Cooldown(ctx, retry)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		// Never propagate provider messages: they may echo credentials or input.
		code := "provider_unavailable"
		switch res.StatusCode {
		case 400, 422:
			code = "provider_invalid_input"
			if method == http.MethodGet && req.URL.Path == "/domains" {
				code = "provider_list_rejected"
			}

		case 401:
			code = "provider_credentials"
		case 403, 451:
			code = "provider_restricted"
		case 404:
			code = "provider_not_found"
		case 409:
			code = "provider_conflict"
			if path == "/emails" {
				var body struct {
					Name string `json:"name"`
				}
				if json.NewDecoder(io.LimitReader(res.Body, 4096)).Decode(&body) == nil && body.Name == "concurrent_idempotent_requests" {
					code = "provider_in_progress"
				}
			}
		case 429:
			code = "provider_throttled"
		}
		return &Error{Code: code, Status: res.StatusCode, RetryAfter: retry}
	}
	if out == nil {
		return nil
	}
	raw, err := io.ReadAll(io.LimitReader(res.Body, bound+1))
	if int64(len(raw)) > bound {
		return &Error{Code: "provider_response_too_large", Status: 413}
	}
	if err != nil || json.Unmarshal(raw, out) != nil {
		return &Error{Code: "provider_response", Status: 502}
	}
	return nil
}
func (c *Client) Domains(ctx context.Context, key, cursor string) (Page[Domain], error) {
	var p Page[Domain]
	err := c.do(ctx, key, "GET", listPath("/domains", cursor), nil, &p)
	if err == nil && p.Data == nil {
		err = &Error{Code: "provider_response", Status: 502}
	}
	return p, err
}

func listPath(path, cursor string) string {
	query := url.Values{"limit": {"100"}}
	if cursor != "" {
		query.Set("after", cursor)
	}
	return path + "?" + query.Encode()
}
func (c *Client) Domain(ctx context.Context, key, id string) (Domain, error) {
	var d Domain
	err := c.do(ctx, key, "GET", "/domains/"+url.PathEscape(id), nil, &d)
	if err == nil && (d.ID == "" || d.Name == "") {
		err = &Error{Code: "provider_response", Status: 502}
	}
	return d, err
}
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Code
	}
	return "provider_unavailable"
}

// ValidateCredential performs a read-only check for the preserved notice sender.
// Mailbox discovery and mail capabilities are intentionally not inferred here.
func (c *Client) ValidateCredential(ctx context.Context, key string) error {
	if !strings.HasPrefix(key, "re_") || len(key) < 10 || len(key) > 512 || strings.IndexFunc(key, func(r rune) bool { return r <= 32 || r > 126 }) >= 0 {
		return &Error{Code: "provider_credentials", Status: 401}
	}
	_, err := c.Domains(ctx, key, "")
	return err
}
