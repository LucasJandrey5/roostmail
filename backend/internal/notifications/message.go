// Package notifications delivers installation-owned authentication notices.
package notifications

import (
	"embed"
	"encoding/json"
	"html"
	"strings"
	"time"

	remote "roostmail/backend/internal/integrations/resend"
)

//go:embed messages/*.json
var catalogs embed.FS

func catalog(locale string) map[string]string {
	if locale != "pt-BR" {
		locale = "en"
	}
	raw, err := catalogs.ReadFile("messages/" + locale + ".json")
	if err != nil {
		panic("missing embedded notification catalog")
	}
	var values map[string]string
	if json.Unmarshal(raw, &values) != nil {
		panic("invalid embedded notification catalog")
	}
	return values
}

// Browser names are a bounded, advisory summary. Never echo an untrusted raw
// User-Agent into a security message, where it could advertise an attacker's URL.
func browserName(agent, unknown string) string {
	for _, choice := range []struct{ token, name string }{
		{"Edg/", "Microsoft Edge"}, {"EdgiOS/", "Microsoft Edge"}, {"EdgA/", "Microsoft Edge"},
		{"OPR/", "Opera"}, {"Firefox/", "Firefox"}, {"FxiOS/", "Firefox"},
		{"Chrome/", "Chrome"}, {"CriOS/", "Chrome"}, {"Safari/", "Safari"},
	} {
		if strings.Contains(agent, choice.token) {
			return choice.name
		}
	}
	return unknown
}

func render(from, origin, recipient, locale, ip, agent string, at time.Time) remote.Email {
	if locale != "pt-BR" {
		locale = "en"
	}
	c := catalog(locale)
	if ip == "" {
		ip = c["unknown"]
	}
	lines := []string{c["intro"], "", c["time"] + ": " + at.UTC().Format("2006-01-02 15:04:05"), c["browser"] + ": " + browserName(agent, c["unknown"]), c["ip"] + ": " + ip, "", c["action"], "", c["open"] + ": " + origin + "/login"}
	text := strings.Join(lines, "\n")
	// Plain semantic HTML has no images, tracking, remote assets, or user markup.
	body := "<!doctype html><html lang=\"" + locale + "\"><body><h1>" + html.EscapeString(c["subject"]) + "</h1><p>" + strings.ReplaceAll(html.EscapeString(text), "\n", "<br>") + "</p></body></html>"
	return remote.Email{From: from, To: []string{recipient}, Subject: c["subject"], Text: text, HTML: body}
}
