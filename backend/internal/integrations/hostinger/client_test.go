package hostinger

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image/png"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFormattedSendContractPreservesRecipientsAndBinaryAttachments(t *testing.T) {
	c := New(nil)
	binary, err := os.ReadFile("testdata/composer-validation.png")
	if err != nil {
		t.Fatal(err)
	}
	image, err := png.Decode(bytes.NewReader(binary))
	if err != nil || image.Bounds().Dx() != 1 || image.Bounds().Dy() != 1 {
		t.Fatal("invalid synthetic image fixture", err)
	}
	calls := 0
	c.HTTP.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != http.MethodPost || r.URL.Path != "/api/v1/mailboxes/AC123/send" || r.Header.Get("Content-Type") != "application/json" {
			t.Fatal("send request contract")
		}
		var payload struct {
			To, CC, BCC []string
			Text, HTML  string
			Attachments []Attachment
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		if len(payload.To) != 1 || len(payload.CC) != 1 || len(payload.BCC) != 1 || payload.Text != "Synthetic validation" || payload.HTML != "<p><strong>Synthetic</strong> validation</p>" {
			t.Fatal("body/recipient serialization")
		}
		if len(payload.Attachments) != 2 || payload.Attachments[0].Filename != "synthetic.png" || payload.Attachments[0].ContentType != "image/png" || !bytes.Equal(payload.Attachments[0].Content, binary) || payload.Attachments[1].Content == nil || len(payload.Attachments[1].Content) != 0 {
			t.Fatal("attachment encoding changed bytes or empty file")
		}
		return &http.Response{StatusCode: 204, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
	})
	err = c.Send(context.Background(), "synthetic", "AC123", Send{
		To: []string{"to@example.test"}, CC: []string{"cc@example.test"}, BCC: []string{"bcc@example.test"},
		Text: "Synthetic validation", HTML: "<p><strong>Synthetic</strong> validation</p>",
		Attachments: []Attachment{{Filename: "synthetic.png", Content: binary, ContentType: "image/png"}, {Filename: "empty.txt", Content: []byte{}, ContentType: "text/plain"}},
	})
	if err != nil || calls != 1 {
		t.Fatal("acceptance/no-retry contract", err, calls)
	}
}

func TestPlainSendDoesNotAddRichFields(t *testing.T) {
	b, err := json.Marshal(Send{To: []string{"recipient@example.test"}, Text: "Existing composition"})
	if err != nil || bytes.Contains(b, []byte(`"html"`)) || bytes.Contains(b, []byte(`"attachments"`)) {
		t.Fatal("plain composition payload changed", err)
	}
}

type transportFunc func(*http.Request) (*http.Response, error)

func (f transportFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type gate struct {
	waits int
	delay time.Duration
}

func (g *gate) Wait(context.Context, string) error                    { g.waits++; return nil }
func (g *gate) Cooldown(_ context.Context, _ string, d time.Duration) { g.delay = d }
func TestOfficialTransportAuthPathsAndRetryAfter(t *testing.T) {
	g := &gate{}
	c := New(g)
	calls := 0
	c.HTTP.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Host != "api.mail.hostinger.com" || r.Header.Get("Authorization") != "Bearer synthetic" {
			t.Fatal("credential target")
		}
		if calls == 1 {
			if !strings.Contains(r.URL.EscapedPath(), "INBOX%2FChild") {
				t.Fatal("folder escaping", r.URL)
			}
			return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"123"}}, Body: io.NopCloser(strings.NewReader(`{"error":"must never be exposed"}`))}, nil
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":{"orderResourceId":"OR123","mailboxes":[]}}`))}, nil
	})
	_, e := c.Messages(context.Background(), "synthetic", "AC123", "INBOX/Child", 2)
	if Code(e) != "provider_throttled" || g.delay != 123*time.Second || calls != 1 {
		t.Fatal("retry contract", e, g.delay, calls)
	}
	a, e := c.Account(context.Background(), "synthetic")
	if e != nil || a.OrderID != "OR123" || g.waits != 2 {
		t.Fatal("envelope", a, e)
	}
}
func TestSendNeverRetriesAmbiguousOutcomes(t *testing.T) {
	for _, status := range []int{0, 200, 204, 401, 403, 422, 429, 500, 504} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c := New(nil)
			calls := 0
			c.HTTP.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
				calls++
				if status == 0 {
					return nil, context.DeadlineExceeded
				}
				return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(""))}, nil
			})
			e := c.Send(context.Background(), "synthetic", "AC123", Send{To: []string{"recipient@example.test"}})
			if calls != 1 || (status == 204) != (e == nil) {
				t.Fatal("send contract", calls, status, e)
			}
			if e != nil && strings.Contains(e.Error(), "synthetic") {
				t.Fatal("credential in error")
			}
		})
	}
}
func TestMalformedEnvelopeAndRedirectRejected(t *testing.T) {
	c := New(nil)
	c.HTTP.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":{}}`))}, nil
	})
	if _, e := c.Account(context.Background(), "token"); Code(e) != "provider_response" {
		t.Fatal(e)
	}
	if !errors.Is(c.HTTP.CheckRedirect(nil, nil), http.ErrUseLastResponse) {
		t.Fatal("redirects permitted")
	}
}

func TestWebhookTestUsesRequiredHTTPStatusWithOptionalSuccess(t *testing.T) {
	for _, body := range []string{`{"data":{"httpStatus":204}}`, `{"data":{"httpStatus":200,"success":true}}`, `{"data":{"httpStatus":503}}`, `{"data":{"httpStatus":204,"success":false}}`} {
		c := New(nil)
		c.HTTP.Transport = transportFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}, nil
		})
		e := c.TestWebhook(context.Background(), "synthetic", "AC123", "hook")
		want := strings.Contains(body, `503`) || strings.Contains(body, `false`)
		if want != (e != nil) {
			t.Fatal("reachability result", body, e)
		}
	}
}

func TestMessagesRangeUsesBoundedAscendingUIDSearch(t *testing.T) {
	c := New(nil)
	calls := 0
	c.HTTP.Transport = transportFunc(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Method != "POST" || !strings.Contains(r.URL.EscapedPath(), "INBOX%2FChild/messages/search") || r.URL.Query().Get("page") != "1" || r.URL.Query().Get("perPage") != "100" || r.URL.Query().Get("sort") != "uid" {
			t.Fatal("UID range contract", r.URL)
		}
		var payload map[string]string
		if e := json.NewDecoder(r.Body).Decode(&payload); e != nil {
			t.Fatal(e)
		}
		if len(payload) != 1 || payload["uid"] != "101:211" {
			t.Fatal("UID range payload")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":[],"pagination":{"page":1,"perPage":100,"totalPages":0}}`))}, nil
	})
	if _, e := c.MessagesRange(context.Background(), "synthetic", "AC123", "INBOX/Child", 101, 211, 100); e != nil {
		t.Fatal(e)
	}
	for _, bounds := range [][3]int64{{0, 1, 100}, {2, 1, 100}, {1, 2, 101}} {
		if _, e := c.MessagesRange(context.Background(), "synthetic", "AC123", "INBOX", bounds[0], bounds[1], int(bounds[2])); e == nil {
			t.Fatal("invalid range accepted")
		}
	}
	if calls != 1 {
		t.Fatal("invalid range reached provider")
	}
}

func TestThrottleTimingPreservesRetryDeadline(t *testing.T) {
	for _, header := range []string{"", "broken", time.Now().Add(90 * time.Second).UTC().Format(http.TimeFormat)} {
		g := &gate{}
		c := New(g)
		timing := &RequestTiming{}
		c.HTTP.Transport = transportFunc(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": {header}}, Body: io.NopCloser(strings.NewReader("{}"))}, nil
		})
		_, err := c.Account(WithTiming(context.Background(), timing), "synthetic")
		if Status(err) != 429 || timing.Limited.Load() != 1 || timing.Calls.Load() != 1 || timing.RetryMS.Load() != g.delay.Milliseconds() {
			t.Fatal("missing throttle timing")
		}
		if header == "" || header == "broken" {
			if g.delay != time.Minute {
				t.Fatal("incorrect fallback", g.delay)
			}
		} else if g.delay < 80*time.Second || g.delay > 90*time.Second {
			t.Fatal("dated deadline", g.delay)
		}
	}
}
