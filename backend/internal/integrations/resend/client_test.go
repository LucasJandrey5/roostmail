package resend

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestTransportSafetyAndPagination(t *testing.T) {
	calls := 0
	c := NewWithTransport(transport(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.URL.Scheme != "https" || r.URL.Host != "api.resend.com" || r.Header.Get("Authorization") != "Bearer re_test_secret" {
			t.Fatal("unsafe request")
		}
		if r.URL.Query().Get("after") != "cursor&other=1" {
			t.Fatal("cursor not encoded")
		}
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":[],"has_more":false}`))}, nil
	}), nil)
	p, err := c.Domains(context.Background(), "re_test_secret", "cursor&other=1")
	if err != nil || p.HasMore || calls != 1 {
		t.Fatal(p, err, calls)
	}
}

func TestListPaginationOmitsAbsentCursor(t *testing.T) {
	for _, resource := range []string{"domains"} {
		for _, cursor := range []string{"", "10000000-0000-4000-8000-000000000001"} {
			t.Run(resource+"/"+cursor, func(t *testing.T) {
				c := NewWithTransport(transport(func(r *http.Request) (*http.Response, error) {
					query := r.URL.Query()
					if query.Has("after") && query.Get("after") == "" {
						return &http.Response{StatusCode: 422, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"name":"validation_error","message":"after must be a UUID"}`))}, nil
					}
					if r.URL.Path != "/"+resource || query.Get("limit") != "100" || query.Get("after") != cursor || query.Has("after") != (cursor != "") {
						t.Fatal("incorrect pagination request", r.URL.Path, query)
					}
					return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"data":[],"has_more":false}`))}, nil
				}), nil)
				_, err := c.Domains(context.Background(), "re_fixture", cursor)
				if err != nil {
					t.Fatal("list request rejected", err)
				}
			})
		}
	}
}
func TestErrorRedactionAndCooldown(t *testing.T) {
	gate := &testGate{}
	c := NewWithTransport(transport(func(r *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 429, Header: http.Header{"Retry-After": []string{"7"}}, Body: io.NopCloser(strings.NewReader(`{"message":"secret re_do_not_expose"}`))}, nil
	}), gate)
	_, err := c.Domains(context.Background(), "re_do_not_expose", "")
	var e *Error
	if !errors.As(err, &e) || e.Code != "provider_throttled" || e.RetryAfter != 7*time.Second || gate.delay != 7*time.Second || strings.Contains(err.Error(), "re_do") {
		t.Fatal(err, gate.delay)
	}
}

type testGate struct{ delay time.Duration }

func TestListRejectionIsNotFormValidation(t *testing.T) {
	for _, status := range []int{400, 422} {
		c := NewWithTransport(transport(func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{"message":"secret re_do_not_expose"}`))}, nil
		}), nil)
		for _, path := range []string{"/domains"} {
			err := c.do(context.Background(), "re_do_not_expose", http.MethodGet, path, nil, nil)
			if Code(err) != "provider_list_rejected" || strings.Contains(err.Error(), "re_do") {
				t.Fatal("unsafe or misleading list error", err)
			}
		}
		err := c.do(context.Background(), "re_do_not_expose", http.MethodPost, "/domains", map[string]string{"name": "example.test"}, nil)
		if Code(err) != "provider_invalid_input" {
			t.Fatal("mutation validation changed", err)
		}
	}
}

func (g *testGate) Wait(context.Context) error                  { return nil }
func (g *testGate) Cooldown(_ context.Context, d time.Duration) { g.delay = d }
func TestRedirectNotFollowedAndBodyBounded(t *testing.T) {
	calls := 0
	c := NewWithTransport(transport(func(r *http.Request) (*http.Response, error) {
		calls++
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://untrusted.test"}}, Body: io.NopCloser(strings.NewReader(""))}, nil
	}), nil)
	_, err := c.Domains(context.Background(), "re_dummy", "")
	if err == nil || calls != 1 {
		t.Fatal("redirect followed", err, calls)
	}
	c = NewWithTransport(transport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(strings.Repeat(" ", 2<<20) + "{}"))}, nil
	}), nil)
	if _, err = c.Domains(context.Background(), "re_dummy", ""); err == nil {
		t.Fatal("unbounded response accepted")
	}
}
