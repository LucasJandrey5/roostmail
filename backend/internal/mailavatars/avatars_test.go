package mailavatars

import (
	"bytes"
	"context"
	"encoding/binary"
	"image"
	"image/color"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/sergeymakinen/go-ico"
)

func TestDomain(t *testing.T) {
	for _, tc := range []struct{ from, want string }{
		{`"Example, Inc." <news@mail.example.co.uk>`, "mail.example.co.uk"},
		{"news@EXAMPLE.org", "example.org"}, {"news@bücher.de", "xn--bcher-kva.de"},
		{"person@gmail.com", ""}, {"person@news.yahoo.com.br", ""},
		{"Name only", ""}, {"one@example.org, two@example.com", ""},
		{"person@localhost", ""}, {"person@127.0.0.1", ""},
		{"person@example.org.", ""}, {"person@-bad.com", ""},
		{"person@example.internal", ""}, {"person@co.uk", ""},
	} {
		if got := Domain(tc.from); got != tc.want {
			t.Errorf("Domain(%q) = %q, want %q", tc.from, got, tc.want)
		}
	}
	if got := domains("mail.example.co.uk"); len(got) != 2 || got[1] != "example.co.uk" {
		t.Fatal(got)
	}
}

func TestPublicDestinationsAndPinnedDial(t *testing.T) {
	for _, raw := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.1.2.3", "192.0.2.1", "198.18.0.1", "224.0.0.1", "240.0.0.1", "::1", "::", "fe80::1", "fc00::1", "::ffff:127.0.0.1", "2001:db8::1", "2002:7f00:1::1", "64:ff9b::7f00:1"} {
		if publicIP(netip.MustParseAddr(raw)) {
			t.Errorf("allowed %s", raw)
		}
	}
	for _, raw := range []string{"8.8.8.8", "2606:4700:4700::1111"} {
		if !publicIP(netip.MustParseAddr(raw)) {
			t.Errorf("blocked public %s", raw)
		}
	}
	lookups, dials := 0, 0
	lookup := func(context.Context, string, string) ([]netip.Addr, error) {
		lookups++
		return []netip.Addr{netip.MustParseAddr("8.8.8.8")}, nil
	}
	dial := func(_ context.Context, _, address string) (net.Conn, error) {
		dials++
		if address != "8.8.8.8:443" {
			t.Fatal("hostname resolved again", address)
		}
		return nil, nil
	}
	_, err := dialPublic(context.Background(), "tcp", "example.org:443", lookup, dial)
	if err != nil || lookups != 1 || dials != 1 {
		t.Fatal(lookups, dials, err)
	}
	lookup = func(context.Context, string, string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("10.0.0.1")}, nil
	}
	_, err = dialPublic(context.Background(), "tcp", "example.org:443", lookup, dial)
	if err == nil || dials != 1 {
		t.Fatal("mixed public/private DNS reached dial")
	}
	_, err = dialPublic(context.Background(), "tcp", "example.org:80", lookup, dial)
	if err == nil || dials != 1 {
		t.Fatal("allowed non-HTTPS port")
	}
}

func iconPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			m.Set(x, y, color.NRGBA{R: 90, B: 160, A: 255})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, m); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

func TestRasterBoundsAndICO(t *testing.T) {
	data := iconPNG(t, 160, 80)
	config, err := png.DecodeConfig(bytes.NewReader(raster(data)))
	if err != nil || config.Width != 80 || config.Height != 40 {
		t.Fatal(config, err)
	}
	for _, bad := range [][]byte{[]byte(`<svg onload="alert(1)"></svg>`), []byte("<html>not an icon</html>"), data[:20], iconPNG(t, 513, 8), iconPNG(t, 1, 1), bytes.Repeat([]byte{0}, maxInput+1)} {
		if len(raster(bad)) != 0 {
			t.Fatal("accepted invalid or oversized image")
		}
	}
	var encoded bytes.Buffer
	if err := ico.Encode(&encoded, image.NewNRGBA(image.Rect(0, 0, 32, 32))); err != nil {
		t.Fatal(err)
	}
	valid := append([]byte{}, encoded.Bytes()...)
	if len(raster(valid)) == 0 {
		t.Fatal("valid ICO rejected")
	}
	bad := append([]byte{}, valid...)
	binary.LittleEndian.PutUint32(bad[14:18], ^uint32(0))
	if len(raster(bad)) != 0 {
		t.Fatal("unbounded ICO frame accepted")
	}
	bad = append([]byte{}, valid...)
	binary.LittleEndian.PutUint16(bad[4:6], 65535)
	if len(raster(bad)) != 0 {
		t.Fatal("unbounded ICO count accepted")
	}
	// Palette values above the decoder's bounded table must fail before decode.
	bad = append([]byte{}, valid...)
	offset := binary.LittleEndian.Uint32(bad[18:22])
	if len(bad) >= int(offset)+40 && !bytes.HasPrefix(bad[offset:], []byte("\x89PNG")) {
		binary.LittleEndian.PutUint32(bad[offset+32:], 65535)
		if len(raster(bad)) != 0 {
			t.Fatal("unbounded ICO palette accepted")
		}
	}
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestFetchCandidatesBoundsAndRedirects(t *testing.T) {
	client := newClient()
	requests := []string{}
	data := iconPNG(t, 32, 32)
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.URL.String())
		if r.URL.Scheme != "https" || r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" || r.Header.Get("Referer") != "" {
			t.Fatal("unsafe icon request")
		}
		status, body := 404, []byte("missing")
		if r.URL.String() == "https://example.co.uk/favicon.png" {
			status, body = 200, data
		}
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
	})
	if len(fetch(context.Background(), client, "mail.example.co.uk")) == 0 || len(requests) != 5 {
		t.Fatal(requests)
	}
	requests = nil
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		requests = append(requests, r.URL.String())
		return &http.Response{StatusCode: 302, Header: http.Header{"Location": {"https://127.0.0.1/private"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
	})
	if len(fetch(context.Background(), client, "example.org")) != 0 || len(requests) != 4 {
		t.Fatal("redirect followed", requests)
	}
	for _, encoding := range []string{"", "gzip"} {
		client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{"Content-Encoding": {encoding}}, ContentLength: -1, Body: io.NopCloser(bytes.NewReader(bytes.Repeat([]byte{1}, maxInput+1))), Request: r}, nil
		})
		if len(fetch(context.Background(), client, "example.org")) != 0 {
			t.Fatal("oversized or compressed body accepted")
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if len(fetch(ctx, client, "example.org")) != 0 {
		t.Fatal("canceled lookup returned image")
	}
}
