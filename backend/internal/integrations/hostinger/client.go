// Package hostinger implements the official Mail API 1.4.0, independently of Resend.
package hostinger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const BaseURL = "https://api.mail.hostinger.com/api/v1"

type Error struct {
	Status     int
	Kind       string
	RetryAfter time.Duration
}

func (e *Error) Error() string { return e.Kind }
func Code(err error) string {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return "provider_unavailable"
}
func Status(err error) int {
	var e *Error
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

type Gate interface {
	Wait(context.Context, string) error
	Cooldown(context.Context, string, time.Duration)
}
type Client struct {
	HTTP *http.Client
	Gate Gate
}

func New(g Gate) *Client {
	return &Client{HTTP: &http.Client{Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, Gate: g}
}

type Mailbox struct {
	ResourceID string `json:"resourceId"`
	Address    string `json:"address"`
}
type Account struct {
	OrderID   string    `json:"orderResourceId"`
	Mailboxes []Mailbox `json:"mailboxes"`
}
type Pagination struct {
	Page       int `json:"page"`
	PerPage    int `json:"perPage"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}
type Page[T any] struct {
	Data       []T        `json:"data"`
	Pagination Pagination `json:"pagination"`
}
type Folder struct {
	Path         string  `json:"path"`
	Name         string  `json:"name"`
	SpecialUse   *string `json:"specialUse"`
	MessageCount int64   `json:"messageCount"`
}
type Message struct {
	Subject   string           `json:"subject"`
	From      *MessageAddress  `json:"from"`
	To        []MessageAddress `json:"to"`
	CC        []MessageAddress `json:"cc"`
	MessageID string           `json:"messageId"`
	UID       int64            `json:"uid"`
	Path      string           `json:"path"`
	Date      time.Time        `json:"date"`
	Size      int64            `json:"size"`
}
type MessageAddress struct {
	Name    string `json:"name"`
	Address string `json:"address"`
}
type Webhook struct {
	ID        string   `json:"id"`
	AccountID string   `json:"accountResourceId"`
	Name      string   `json:"name"`
	URL       string   `json:"url"`
	Status    string   `json:"status"`
	Events    []string `json:"events"`
	Secret    string   `json:"secret,omitempty"`
}
type Ref struct {
	UID    int64  `json:"uid"`
	Folder string `json:"folder"`
}

// Attachment is the official send payload. JSON encodes Content as base64;
// files remain private/local until an authorized composer dispatch supplies them.
type Attachment struct {
	Filename    string `json:"filename"`
	Content     []byte `json:"content"`
	ContentType string `json:"contentType"`
}
type Send struct {
	To          []string     `json:"to"`
	CC          []string     `json:"cc,omitempty"`
	BCC         []string     `json:"bcc,omitempty"`
	Subject     string       `json:"subject"`
	Text        string       `json:"text"`
	HTML        string       `json:"html,omitempty"`
	Attachments []Attachment `json:"attachments,omitempty"`
	InReplyTo   *Ref         `json:"inReplyTo,omitempty"`
}

func (c *Client) response(ctx context.Context, token, method, path string, in any) (*http.Response, error) {
	metrics, _ := ctx.Value(timingKey{}).(*RequestTiming)
	if c.Gate != nil {
		start := time.Now()
		e := c.Gate.Wait(ctx, token)
		if metrics != nil {
			metrics.WaitMS.Add(time.Since(start).Milliseconds())
		}
		if e != nil {
			return nil, e
		}
	}
	var body io.Reader
	if in != nil {
		b, e := json.Marshal(in)
		if e != nil {
			return nil, e
		}
		body = bytes.NewReader(b)
	}
	req, e := http.NewRequestWithContext(ctx, method, BaseURL+path, body)
	if e != nil {
		return nil, e
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	start := time.Now()
	resp, e := c.HTTP.Do(req)
	if metrics != nil {
		metrics.Calls.Add(1)
		metrics.HTTPMS.Add(time.Since(start).Milliseconds())
		if strings.HasSuffix(path, "/source") {
			metrics.Sources.Add(1)
		} else if strings.Contains(path, "/messages?") || strings.Contains(path, "/messages/search?") {
			metrics.Listings.Add(1)
		}
	}
	if e != nil {
		return nil, &Error{Kind: "provider_unavailable"}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		kind := "provider_response"
		switch resp.StatusCode {
		case 401:
			kind = "provider_credentials"
		case 403:
			kind = "provider_restricted"
		case 404:
			kind = "provider_not_found"
		case 429:
			kind = "provider_throttled"
		case 422:
			kind = "provider_invalid_input"
		}
		delay := time.Minute
		if v, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && v > 0 {
			delay = time.Duration(v) * time.Second
		} else if d, err := http.ParseTime(resp.Header.Get("Retry-After")); err == nil && time.Until(d) > 0 {
			delay = time.Until(d)
		}
		if resp.StatusCode == 429 && metrics != nil {
			metrics.limited(delay)
		}
		if resp.StatusCode == 429 && c.Gate != nil {
			c.Gate.Cooldown(ctx, token, delay)
		}
		return nil, &Error{Status: resp.StatusCode, Kind: kind, RetryAfter: delay}
	}
	if method == "POST" && strings.HasSuffix(path, "/send") && resp.StatusCode != http.StatusNoContent {
		resp.Body.Close()
		return nil, &Error{Kind: "provider_response"}
	}
	return resp, nil
}
func (c *Client) request(ctx context.Context, token, method, path string, in any, out any, raw bool) ([]byte, error) {
	resp, e := c.response(ctx, token, method, path, in)
	if e != nil {
		return nil, e
	}
	defer resp.Body.Close()
	limit := int64(4 << 20)
	if raw {
		limit = 25 << 20
	}
	b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil {
		return nil, &Error{Kind: "provider_response"}
	}
	if int64(len(b)) > limit {
		return nil, &Error{Kind: "provider_response_too_large"}
	}
	if raw {
		return b, nil
	}
	if out != nil {
		if e = json.Unmarshal(b, out); e != nil {
			return nil, &Error{Kind: "provider_response"}
		}
	}
	return nil, nil
}
func (c *Client) Account(ctx context.Context, t string) (Account, error) {
	var v struct {
		Data Account `json:"data"`
	}
	_, e := c.request(ctx, t, "GET", "/me", nil, &v, false)
	if e == nil && (v.Data.OrderID == "" || v.Data.Mailboxes == nil) {
		e = &Error{Kind: "provider_response"}
	}
	return v.Data, e
}
func (c *Client) ValidateCredential(ctx context.Context, t string) error {
	if len(t) > 4096 || strings.ContainsAny(t, "\r\n") {
		return &Error{Kind: "provider_credentials"}
	}
	_, e := c.Account(ctx, t)
	return e
}
func mailbox(m string) string { return "/mailboxes/" + url.PathEscape(m) }
func (c *Client) Folders(ctx context.Context, t, m string, page int) (Page[Folder], error) {
	var p Page[Folder]
	_, e := c.request(ctx, t, "GET", fmt.Sprintf("%s/folders?page=%d&perPage=100", mailbox(m), page), nil, &p, false)
	return p, e
}
func (c *Client) Messages(ctx context.Context, t, m, f string, page int) (Page[Message], error) {
	return c.MessagesPage(ctx, t, m, f, page, 10)
}
func (c *Client) MessagesPage(ctx context.Context, t, m, f string, page, size int) (Page[Message], error) {
	var p Page[Message]
	if size < 1 || size > 100 || page < 1 {
		return p, &Error{Kind: "provider_invalid_input"}
	}
	_, e := c.request(ctx, t, "GET", fmt.Sprintf("%s/folders/%s/messages?page=%d&perPage=%d&sort=-uid", mailbox(m), url.PathEscape(f), page, size), nil, &p, false)
	return p, e
}

// UID ranges plus ascending page-one queries provide keyset receiving without
// relying on offsets that shift when earlier messages are removed.
func (c *Client) MessagesRange(ctx context.Context, t, m, f string, low, high int64, size int) (Page[Message], error) {
	var p Page[Message]
	if low < 1 || high < low || size < 1 || size > 100 {
		return p, &Error{Kind: "provider_invalid_input"}
	}
	_, err := c.request(ctx, t, "POST", fmt.Sprintf("%s/folders/%s/messages/search?page=1&perPage=%d&sort=uid", mailbox(m), url.PathEscape(f), size), map[string]string{"uid": fmt.Sprintf("%d:%d", low, high)}, &p, false)
	return p, err
}
func (c *Client) Source(ctx context.Context, t, m, f string, uid int64) ([]byte, error) {
	return c.request(ctx, t, "GET", fmt.Sprintf("%s/folders/%s/messages/%d/source", mailbox(m), url.PathEscape(f), uid), nil, nil, true)
}
func (c *Client) Webhooks(ctx context.Context, t, m string, page int) (Page[Webhook], error) {
	var p Page[Webhook]
	_, e := c.request(ctx, t, "GET", fmt.Sprintf("%s/webhooks?page=%d&perPage=100", mailbox(m), page), nil, &p, false)
	return p, e
}
func (c *Client) CreateWebhook(ctx context.Context, t, m, name, u string) (Webhook, error) {
	var v struct {
		Data Webhook `json:"data"`
	}
	_, e := c.request(ctx, t, "POST", mailbox(m)+"/webhooks", map[string]any{"name": name, "url": u, "events": []string{"message.received"}, "status": "disabled"}, &v, false)
	return v.Data, e
}
func (c *Client) RegenerateSecret(ctx context.Context, t, m, id string) (Webhook, error) {
	var v struct {
		Data Webhook `json:"data"`
	}
	_, e := c.request(ctx, t, "POST", mailbox(m)+"/webhooks/"+url.PathEscape(id)+"/regenerate-secret", nil, &v, false)
	return v.Data, e
}
func (c *Client) EnableWebhook(ctx context.Context, t, m, id string) error {
	_, e := c.request(ctx, t, "PATCH", mailbox(m)+"/webhooks/"+url.PathEscape(id), map[string]any{"status": "active", "events": []string{"message.received"}}, nil, false)
	return e
}
func (c *Client) TestWebhook(ctx context.Context, t, m, id string) error {
	var v struct {
		Data struct {
			Success    *bool `json:"success"`
			HTTPStatus int   `json:"httpStatus"`
		} `json:"data"`
	}
	_, e := c.request(ctx, t, "POST", mailbox(m)+"/webhooks/"+url.PathEscape(id)+"/test", nil, &v, false)
	if e == nil && (v.Data.HTTPStatus < 200 || v.Data.HTTPStatus >= 300 || (v.Data.Success != nil && !*v.Data.Success)) {
		e = &Error{Kind: "hostinger_callback_unreachable"}
	}
	return e
}

// Send deliberately performs exactly one HTTP attempt. No retry/idempotency
// contract exists remotely; callers durably mark dispatching before invoking it.
func (c *Client) Send(ctx context.Context, t, m string, in Send) error {
	_, e := c.request(ctx, t, "POST", mailbox(m)+"/send", in, nil, false)
	return e
}

func (c *Client) DeleteWebhook(ctx context.Context, t, m, id string) error {
	_, e := c.request(ctx, t, "DELETE", mailbox(m)+"/webhooks/"+url.PathEscape(id), nil, nil, false)
	if Status(e) == 404 {
		return nil
	}
	return e
}
func (c *Client) SetWebhookURL(ctx context.Context, t, m, id, u string) error {
	_, e := c.request(ctx, t, "PATCH", mailbox(m)+"/webhooks/"+url.PathEscape(id), map[string]any{"url": u, "status": "disabled"}, nil, false)
	return e
}

// SourceStream lends the bounded-time authoritative body to a streaming consumer.
func (c *Client) SourceStream(ctx context.Context, t, m, f string, uid int64, consume func(io.Reader) error) error {
	resp, e := c.response(ctx, t, "GET", fmt.Sprintf("%s/folders/%s/messages/%d/source", mailbox(m), url.PathEscape(f), uid), nil)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	return consume(resp.Body)
}
