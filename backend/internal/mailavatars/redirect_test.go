package mailavatars

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestFetchSameSiteRedirects(t *testing.T) {
	for _, tc := range []struct {
		name      string
		locations []string
	}{
		{"www", []string{"https://www.example.org/favicon.ico"}},
		{"relative", []string{"/assets/brand.ico"}},
		{"protocol relative", []string{"//www.example.org/brand.ico"}},
		{"two hops", []string{"https://www.example.org/icon", "/assets/brand.png"}},
		{"explicit HTTPS port", []string{"https://www.example.org:443/favicon.ico"}},
		{"uppercase host", []string{"https://WWW.EXAMPLE.ORG/favicon.ico"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newClient()
			calls := 0
			current, err := url.Parse("https://example.org/favicon.ico")
			if err != nil {
				t.Fatal(err)
			}
			expected := []string{current.String()}
			for _, location := range tc.locations {
				next, err := url.Parse(location)
				if err != nil {
					t.Fatal(err)
				}
				current = current.ResolveReference(next)
				expected = append(expected, current.String())
			}
			data := iconPNG(t, 32, 32)
			client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("Referer") != "" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
					t.Fatal("credentials or referrer on redirect")
				}
				if calls >= len(expected) || r.URL.String() != expected[calls] {
					t.Fatalf("expected redirect request %v, got %s", expected, r.URL)
				}
				calls++
				if calls <= len(tc.locations) {
					return &http.Response{StatusCode: 301, Header: http.Header{"Location": {tc.locations[calls-1]}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
				}
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data)), Request: r}, nil
			})
			got := fetch(context.Background(), client, "example.org")
			if !bytes.Equal(got, raster(data)) || calls != len(tc.locations)+1 {
				t.Fatalf("redirect image missing: bytes=%d requests=%d", len(got), calls)
			}
		})
	}
}

func TestFetchHostingerStyleFallback(t *testing.T) {
	client := newClient()
	var requests []string
	data := iconPNG(t, 48, 48)
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.URL.String())
		switch r.URL.Hostname() {
		case "bounce.mail.example.co.uk":
			return nil, errors.New("DNS has no usable address")
		case "example.co.uk":
			return &http.Response{StatusCode: 301, Header: http.Header{"Location": {"https://www.example.co.uk" + r.URL.Path}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		case "www.example.co.uk":
			return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(data)), Request: r}, nil
		default:
			t.Fatal("unexpected destination", r.URL)
			return nil, errors.New("unexpected destination")
		}
	})
	if got := fetch(context.Background(), client, "bounce.mail.example.co.uk"); !bytes.Equal(got, raster(data)) || len(requests) != 5 {
		t.Fatalf("root/www fallback failed: bytes=%d requests=%v", len(got), requests)
	}
}

func TestFetchRejectsUnsafeRedirects(t *testing.T) {
	for _, location := range []string{
		"http://www.example.org/favicon.ico", "https://other.example.com/favicon.ico",
		"https://example.org.attacker.com/favicon.ico", "https://127.0.0.1/private",
		"https://[::1]/private", "https://169.254.169.254/latest", "https://localhost/private",
		"https://www.example.org:8443/icon", "https://user:secret@www.example.org/icon",
		"https://www.example.org./icon", "ftp://www.example.org/icon", "https://%zz/icon", "",
	} {
		t.Run(location, func(t *testing.T) {
			client := newClient()
			calls := 0
			client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "example.org" || (r.URL.Path != "/" && r.URL.Path != "/favicon.ico" && r.URL.Path != "/favicon.png" && r.URL.Path != "/apple-touch-icon.png") {
					t.Fatal("unsafe destination requested", r.URL)
				}
				return &http.Response{StatusCode: 302, Header: http.Header{"Location": {location}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			})
			if got := fetch(context.Background(), client, "example.org"); len(got) != 0 || calls != 4 {
				t.Fatalf("unsafe redirect accepted: bytes=%d requests=%d", len(got), calls)
			}
		})
	}
}

func TestFetchRedirectLimits(t *testing.T) {
	for _, status := range []int{301, 302, 303, 307, 308} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			client := newClient()
			calls := 0
			client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				return &http.Response{StatusCode: status, Header: http.Header{"Location": {"/loop"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			})
			if got := fetch(context.Background(), client, "mail.example.org"); len(got) != 0 || calls != 8 {
				t.Fatalf("lookup must stop after eight requests: bytes=%d requests=%d", len(got), calls)
			}
		})
	}
}

func TestFetchRejectsThirdRedirect(t *testing.T) {
	client := newClient()
	calls := 0
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		// Candidate -> hop one -> hop two -> forbidden third hop.
		if r.URL.Path == "/third" {
			t.Fatal("third redirect followed")
		}
		location := "/first"
		if r.URL.Path == "/first" {
			location = "/second"
		}
		if r.URL.Path == "/second" {
			location = "/third"
		}
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {location}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})
	if got := fetch(context.Background(), client, "example.org"); len(got) != 0 || calls != 8 {
		t.Fatalf("redirect bound failed: bytes=%d requests=%d", len(got), calls)
	}
}

func TestRedirectFinalImageValidation(t *testing.T) {
	for _, tc := range []struct {
		name     string
		status   int
		encoding string
		body     []byte
	}{
		{"missing image", 404, "", []byte("missing")},
		{"HTML", 200, "", []byte("<html>brand page</html>")},
		{"SVG", 200, "", []byte("<svg></svg>")},
		{"compressed", 200, "gzip", iconPNG(t, 32, 32)},
		{"too large", 200, "", bytes.Repeat([]byte{1}, maxInput+1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := newClient()
			calls := 0
			client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Path != "/brand" {
					return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"/brand"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
				}
				return &http.Response{StatusCode: tc.status, Header: http.Header{"Content-Encoding": {tc.encoding}}, ContentLength: -1, Body: io.NopCloser(bytes.NewReader(tc.body)), Request: r}, nil
			})
			if got := fetch(context.Background(), client, "example.org"); len(got) != 0 || calls != 8 {
				t.Fatalf("redirected image validation failed: bytes=%d requests=%d", len(got), calls)
			}
		})
	}
}

func TestRedirectCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	client := newClient()
	calls := 0
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		cancel()
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"/brand"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})
	if got := fetch(ctx, client, "example.org"); len(got) != 0 || calls != 1 {
		t.Fatalf("continued after cancellation: bytes=%d requests=%d", len(got), calls)
	}
}
