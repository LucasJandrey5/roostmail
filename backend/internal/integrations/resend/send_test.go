package resend

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestSendEmailIdempotencyAndSafeFailures(t *testing.T) {
	for _, tc := range []struct {
		status int
		body   string
		retry  bool
	}{
		{200, `{"id":"accepted-id"}`, false},
		{409, `{"name":"concurrent_idempotent_requests","message":"re_do_not_expose"}`, true},
		{409, `{"name":"invalid_idempotent_request","message":"re_do_not_expose"}`, false},
		{401, `{"message":"re_do_not_expose"}`, false},
		{429, `{"message":"re_do_not_expose"}`, true},
		{503, `{"message":"re_do_not_expose"}`, true},
		{200, `{}`, true},
	} {
		c := NewWithTransport(transport(func(r *http.Request) (*http.Response, error) {
			if r.URL.String() != "https://api.resend.com/emails" || r.Method != "POST" || r.Header.Get("Idempotency-Key") != "login-notice/fixed-event" {
				t.Fatal("unsafe send request")
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}), nil)
		id, err := c.SendEmail(context.Background(), "re_test_secret", "login-notice/fixed-event", Email{From: "security@example.test", To: []string{"owner@example.test"}, Subject: "Sign-in", Text: "Completed"})
		if tc.status == 200 && tc.body != `{}` {
			if err != nil || id != "accepted-id" {
				t.Fatal("missing acceptance")
			}
			continue
		}
		var e *Error
		if !errors.As(err, &e) || e.Transient() != tc.retry || strings.Contains(err.Error(), "re_do_not_expose") {
			t.Fatalf("unexpected safe error: %v", err)
		}
	}
}
