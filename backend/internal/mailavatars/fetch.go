package mailavatars

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"golang.org/x/net/publicsuffix"

	_ "github.com/sergeymakinen/go-ico"
)

const (
	maxInput          = 256 << 10
	maxLookupRequests = 8
	maxRedirects      = 2
)

var deniedNetworks = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"), netip.MustParsePrefix("100.64.0.0/10"),
	netip.MustParsePrefix("192.0.0.0/24"), netip.MustParsePrefix("192.0.2.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("2001::/23"), netip.MustParsePrefix("2001:db8::/32"),
	netip.MustParsePrefix("2002::/16"), netip.MustParsePrefix("3fff::/20"),
}

func publicIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLinkLocalUnicast() {
		return false
	}
	if ip.Is6() && !netip.MustParsePrefix("2000::/3").Contains(ip) {
		return false
	}
	for _, prefix := range deniedNetworks {
		if prefix.Contains(ip) {
			return false
		}
	}
	return true
}

// Resolve on every new connection and dial the checked IP directly. TLS still
// verifies the requested hostname. Redirect hops use this same transport; no
// proxy or second DNS resolution can bypass the checked destination.
func publicDial(ctx context.Context, network, address string) (net.Conn, error) {
	dialer := net.Dialer{Timeout: 2 * time.Second}
	return dialPublic(ctx, network, address, net.DefaultResolver.LookupNetIP, dialer.DialContext)
}

func dialPublic(ctx context.Context, network, address string,
	lookup func(context.Context, string, string) ([]netip.Addr, error),
	dial func(context.Context, string, string) (net.Conn, error),
) (net.Conn, error) {
	host, port, err := net.SplitHostPort(address)
	if err != nil || port != "443" {
		return nil, errors.New("unsupported icon destination")
	}
	ips, err := lookup(ctx, "ip", host)
	if err != nil || len(ips) == 0 {
		return nil, errors.New("icon destination unavailable")
	}
	for _, ip := range ips {
		if !publicIP(ip) {
			return nil, errors.New("non-public icon destination")
		}
	}
	var last error
	for _, ip := range ips {
		var conn net.Conn
		conn, last = dial(ctx, network, net.JoinHostPort(ip.String(), port))
		if last == nil {
			return conn, nil
		}
	}
	return nil, last
}

func newClient() *http.Client {
	return &http.Client{
		Timeout:       3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			DialContext: publicDial, Proxy: nil, DisableCompression: true,
			TLSHandshakeTimeout: 2 * time.Second, ResponseHeaderTimeout: 2 * time.Second,
			MaxResponseHeaderBytes: 16 << 10, DisableKeepAlives: true,
		},
	}
}

// Redirects are handled explicitly so every hop shares the lookup request budget
// and no automatic Referer, cookies or authorization can reach the destination.
func iconRedirectAllowed(source, target *url.URL) bool {
	if target.Scheme != "https" || target.User != nil || target.Opaque != "" || (target.Port() != "" && target.Port() != "443") {
		return false
	}
	from, to := Domain("icon@"+source.Hostname()), Domain("icon@"+target.Hostname())
	if from == "" || to == "" {
		return false
	}
	fromRoot, err := publicsuffix.EffectiveTLDPlusOne(from)
	if err != nil {
		return false
	}
	toRoot, err := publicsuffix.EffectiveTLDPlusOne(to)
	return err == nil && fromRoot == toRoot
}

func fetch(ctx context.Context, client *http.Client, domain string) []byte {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	requests := 0
	hosts := domains(domain)
	for _, host := range hosts {
		for _, path := range []string{"/favicon.ico", "/favicon.png", "/apple-touch-icon.png"} {
			source := &url.URL{Scheme: "https", Host: host, Path: path}
			if result := fetchCandidate(ctx, client, source, &requests); len(result) > 0 {
				return result
			}
			if ctx.Err() != nil || requests >= maxLookupRequests {
				return nil
			}
		}
	}
	// Some sites redirect only the home page, leaving root icon paths at 404.
	// Discover a same-site host from Location headers without parsing any HTML.
	host := siteRedirectHost(ctx, client, hosts[len(hosts)-1], hosts, &requests)
	if host != "" {
		for _, path := range []string{"/favicon.ico", "/favicon.png", "/apple-touch-icon.png"} {
			source := &url.URL{Scheme: "https", Host: host, Path: path}
			if result := fetchCandidate(ctx, client, source, &requests); len(result) > 0 {
				return result
			}
		}
	}
	return nil
}

// The first new host is enough: its icon URLs may themselves redirect through
// the existing checked path. Never fetch or interpret the home-page body.
func siteRedirectHost(ctx context.Context, client *http.Client, host string, known []string, requests *int) string {
	source := &url.URL{Scheme: "https", Host: host, Path: "/"}
	target := source
	for hop := 0; hop < maxRedirects; hop++ {
		response, err := iconRequest(ctx, client, target, requests)
		if err != nil {
			return ""
		}
		response.Body.Close()
		switch response.StatusCode {
		case 301, 302, 303, 307, 308:
		default:
			return ""
		}
		next, err := response.Location()
		if err != nil || !iconRedirectAllowed(source, next) {
			return ""
		}
		domain := Domain("icon@" + next.Hostname())
		seen := false
		for _, previous := range known {
			seen = seen || previous == domain
		}
		if !seen {
			return domain
		}
		target = next
	}
	return ""
}

func iconRequest(ctx context.Context, client *http.Client, target *url.URL, requests *int) (*http.Response, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if *requests >= maxLookupRequests {
		return nil, errors.New("icon request limit reached")
	}
	req, err := http.NewRequestWithContext(ctx, "GET", target.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "RoostMail/1.0 (sender icon)")
	req.Header.Set("Accept", "image/png,image/x-icon,image/jpeg,image/gif")
	(*requests)++
	return client.Do(req)
}

func fetchCandidate(ctx context.Context, client *http.Client, source *url.URL, requests *int) []byte {
	target := source
	for hop := 0; hop <= maxRedirects && *requests < maxLookupRequests; hop++ {
		response, err := iconRequest(ctx, client, target, requests)
		if err != nil {
			return nil
		}
		switch response.StatusCode {
		case 301, 302, 303, 307, 308:
			next, err := response.Location()
			response.Body.Close()
			if err != nil || !iconRedirectAllowed(source, next) {
				return nil
			}
			target = next
			continue
		}
		var data []byte
		if response.StatusCode == 200 && response.ContentLength <= maxInput && response.Header.Get("Content-Encoding") == "" {
			data, err = io.ReadAll(io.LimitReader(response.Body, maxInput+1))
		}
		response.Body.Close()
		if err == nil && len(data) > 0 && len(data) <= maxInput {
			return raster(data)
		}
		return nil
	}
	return nil
}

func raster(data []byte) (output []byte) {
	// Keep malformed third-party decoder inputs from terminating the worker.
	defer func() {
		if recover() != nil {
			output = nil
		}
	}()
	if len(data) > maxInput || !safeFormat(data) {
		return nil
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 8 || config.Height < 8 || config.Width > 512 || config.Height > 512 {
		return nil
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil || source.Bounds().Dx() != config.Width || source.Bounds().Dy() != config.Height {
		return nil
	}
	// Fit to an 80px square without stretching. The application supplies padding.
	w, h := config.Width, config.Height
	if w > 80 || h > 80 {
		if w >= h {
			h = max(1, h*80/w)
			w = 80
		} else {
			w = max(1, w*80/h)
			h = 80
		}
	}
	result := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			result.Set(x, y, source.At(source.Bounds().Min.X+x*config.Width/w, source.Bounds().Min.Y+y*config.Height/h))
		}
	}
	var out bytes.Buffer
	if png.Encode(&out, result) != nil || out.Len() > 64<<10 {
		return nil
	}
	return out.Bytes()
}

// Validate the ICO container and every embedded header before the decoder can
// allocate from attacker-controlled frame counts, offsets, palettes or sizes.
func safeFormat(data []byte) bool {
	if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) || bytes.HasPrefix(data, []byte("\xff\xd8")) || bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")) {
		return true
	}
	if len(data) < 6 || !bytes.HasPrefix(data, []byte{0, 0, 1, 0}) {
		return false
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count < 1 || count > 16 || 6+16*count > len(data) {
		return false
	}
	for i := 0; i < count; i++ {
		entry := data[6+16*i : 6+16*(i+1)]
		size, offset := uint64(binary.LittleEndian.Uint32(entry[8:])), uint64(binary.LittleEndian.Uint32(entry[12:]))
		if size < 40 || offset < uint64(6+16*count) || offset+size > uint64(len(data)) {
			return false
		}
		frame := data[offset : offset+size]
		if bytes.HasPrefix(frame, []byte("\x89PNG\r\n\x1a\n")) {
			config, err := png.DecodeConfig(bytes.NewReader(frame))
			if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 512 || config.Height > 512 {
				return false
			}
		} else {
			header := binary.LittleEndian.Uint32(frame)
			width, height := int32(binary.LittleEndian.Uint32(frame[4:])), int32(binary.LittleEndian.Uint32(frame[8:]))
			colors := binary.LittleEndian.Uint32(frame[32:])
			if header != 40 || width < 1 || width > 512 || height < 2 || height > 1024 || height%2 != 0 || colors > 256 {
				return false
			}
		}
	}
	return true
}
