package mailavatars

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// Home pages must contribute only Location headers, never markup or images.
type unreadPage struct{ t *testing.T }

func (p unreadPage) Read([]byte) (int, error) {
	p.t.Fatal("home-page body read")
	return 0, io.EOF
}
func (p unreadPage) Close() error { return nil }

func TestFetchHomePageRedirectHost(t *testing.T) {
	for _, tc := range []struct {
		name, domain, location string
		status                 int
		intermediate           bool
	}{
		{"root", "example.com.br", "https://sig.example.com.br/", 301, false},
		{"mail subdomain and multi-label suffix", "mail.example.com.br", "https://sig.example.com.br/", 302, false},
		{"relative host", "example.com.br", "//sig.example.com.br/home?ignored=1", 303, false},
		{"same-host intermediate", "example.com.br", "https://sig.example.com.br/home", 307, true},
		{"permanent redirect", "example.com.br", "https://sig.example.com.br/", 308, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newClient()
			data := iconPNG(t, 32, 32)
			calls := 0
			client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls > maxLookupRequests || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Referer") != "" {
					t.Fatal("unsafe or unbounded discovery", r.URL)
				}
				if r.URL.Hostname() == "sig.example.com.br" {
					if r.URL.Path != "/favicon.ico" || r.URL.RawQuery != "" {
						t.Fatal("home-page path/query reused as icon URL", r.URL)
					}
					return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data)), Request: r}, nil
				}
				if r.URL.Hostname() == "example.com.br" && (r.URL.Path == "/" || r.URL.Path == "/start") {
					location := tc.location
					if tc.intermediate && r.URL.Path == "/" {
						location = "/start"
					}
					return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {location}}, Body: unreadPage{t}, Request: r}, nil
				}
				return &http.Response{StatusCode: 404, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("missing")), Request: r}, nil
			})
			if got := fetch(context.Background(), client, tc.domain); !bytes.Equal(got, raster(data)) {
				t.Fatalf("home-page host not discovered: bytes=%d requests=%d", len(got), calls)
			}
		})
	}
}

func TestFetchHomePageRejectsUnsafeDiscovery(t *testing.T) {
	for _, location := range []string{
		"http://sig.example.org/", "https://example.com/", "https://example.org.attacker.com/",
		"https://127.0.0.1/", "https://[::1]/", "https://169.254.169.254/",
		"https://sig.example.org:8443/", "https://user:secret@sig.example.org/",
		"https://localhost/", "https://sig.example.org./", "https://%zz/", "",
	} {
		t.Run(location, func(t *testing.T) {
			client := newClient()
			client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.URL.Hostname() != "example.org" {
					t.Fatal("unsafe destination requested", r.URL)
				}
				if r.URL.Path == "/" {
					return &http.Response{StatusCode: 302, Header: http.Header{"Location": {location}}, Body: unreadPage{t}, Request: r}, nil
				}
				return &http.Response{StatusCode: 404, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			})
			if got := fetch(context.Background(), client, "example.org"); len(got) != 0 {
				t.Fatal("unsafe discovery returned image")
			}
		})
	}
}

func TestFetchHomePageBoundsAndCancellation(t *testing.T) {
	for _, mode := range []string{"no redirect", "loop", "budget", "canceled"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			client := newClient()
			calls, homeCalls := 0, 0
			client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				if calls > maxLookupRequests {
					t.Fatal("request budget exceeded")
				}
				if r.URL.Path == "/" || r.URL.Path == "/loop" {
					homeCalls++
					if homeCalls > maxRedirects {
						t.Fatal("home-page redirect budget exceeded")
					}
					if mode == "canceled" {
						cancel()
					}
					status, location := 302, "/loop"
					if mode == "no redirect" {
						status = 200
					}
					if mode == "budget" || mode == "canceled" {
						location = "https://sig.example.org/"
					}
					return &http.Response{StatusCode: status, Header: http.Header{"Location": {location}}, Body: unreadPage{t}, Request: r}, nil
				}
				if mode == "canceled" && ctx.Err() != nil {
					t.Fatal("continued after cancellation")
				}
				return &http.Response{StatusCode: 404, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			})
			if got := fetch(ctx, client, "mail.example.org"); len(got) != 0 {
				t.Fatal("unexpected image")
			}
			if mode == "budget" && calls != maxLookupRequests {
				t.Fatal("fallback did not use remaining request", calls)
			}
		})
	}
}
