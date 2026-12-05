// Package mailavatars resolves decorative sender-domain icons, never identity verification.
package mailavatars

import (
	"net"
	"net/mail"
	"strings"

	"golang.org/x/net/idna"
	"golang.org/x/net/publicsuffix"
)

var personalDomains = map[string]bool{
	"gmail.com": true, "googlemail.com": true, "outlook.com": true,
	"hotmail.com": true, "hotmail.co.uk": true, "hotmail.com.br": true,
	"live.com": true, "live.com.br": true, "msn.com": true,
	"yahoo.com": true, "yahoo.com.br": true, "yahoo.co.uk": true,
	"ymail.com": true, "icloud.com": true, "me.com": true, "mac.com": true,
	"aol.com": true, "proton.me": true, "protonmail.com": true, "pm.me": true,
	"gmx.com": true, "gmx.de": true, "mail.com": true, "fastmail.com": true,
	"uol.com.br": true, "bol.com.br": true, "terra.com.br": true,
}

// Domain parses one actual From mailbox, including address-only and IDN senders.
func Domain(from string) string {
	address, err := mail.ParseAddress(from)
	if err != nil {
		return ""
	}
	_, domain, ok := strings.Cut(address.Address, "@")
	if !ok {
		return ""
	}
	domain, err = idna.Lookup.ToASCII(strings.ToLower(domain))
	if err != nil || len(domain) > 253 || net.ParseIP(domain) != nil || strings.HasSuffix(domain, ".") {
		return ""
	}
	for _, label := range strings.Split(domain, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return ""
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return ""
			}
		}
	}
	root, err := publicsuffix.EffectiveTLDPlusOne(domain)
	_, known := publicsuffix.PublicSuffix(domain)
	if err != nil || !known || personalDomains[root] {
		return ""
	}
	return domain
}

func domains(domain string) []string {
	result := []string{domain}
	root, err := publicsuffix.EffectiveTLDPlusOne(domain)
	if err == nil && root != domain {
		result = append(result, root)
	}
	return result
}
