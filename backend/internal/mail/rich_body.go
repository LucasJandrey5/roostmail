package mail

import (
	"bytes"
	"encoding/json"
	"html"
	"io"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const richBodyLimit = 256 << 10

type richDocument struct {
	Version int      `json:"version"`
	Doc     richNode `json:"doc"`
}
type richNode struct {
	Type    string                     `json:"type"`
	Content []richNode                 `json:"content,omitempty"`
	Text    string                     `json:"text,omitempty"`
	Marks   []richMark                 `json:"marks,omitempty"`
	Attrs   map[string]json.RawMessage `json:"attrs,omitempty"`
}
type richMark struct {
	Type  string                     `json:"type"`
	Attrs map[string]json.RawMessage `json:"attrs,omitempty"`
}

func strictJSON(raw []byte, out any) error {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if e := d.Decode(out); e != nil {
		return errInvalid
	}
	if d.Decode(new(any)) != io.EOF {
		return errInvalid
	}
	return nil
}
func richLink(value string) bool {
	if value == "" || len(value) > 2048 || !utf8.ValidString(value) || strings.IndexFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.IsSpace(r) }) >= 0 {
		return false
	}
	u, e := url.Parse(value)
	if e != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		return u.Hostname() != "" && u.User == nil && u.Opaque == ""
	case "mailto":
		return u.Opaque != "" && !strings.ContainsAny(strings.ToLower(value), "\\") && !strings.Contains(strings.ToLower(value), "%0a") && !strings.Contains(strings.ToLower(value), "%0d")
	}
	return false
}

// Render only the versioned, bounded editor schema. No client HTML, styles or
// arbitrary attributes cross the outgoing boundary. Plain drafts remain valid.
func renderRichBody(raw json.RawMessage) (canonical json.RawMessage, text, markup string, err error) {
	if len(raw) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, "", "", nil
	}
	if len(raw) > richBodyLimit || !utf8.Valid(raw) {
		return nil, "", "", errInvalid
	}
	var doc richDocument
	if strictJSON(raw, &doc) != nil || doc.Version != 1 {
		return nil, "", "", errInvalid
	}
	count := 0
	var render func(richNode, int) (string, string, error)
	render = func(n richNode, depth int) (string, string, error) {
		count++
		if count > 2048 || depth > 12 || !utf8.ValidString(n.Text) || strings.ContainsRune(n.Text, 0) {
			return "", "", errInvalid
		}
		inline := n.Type == "text" || n.Type == "hardBreak"
		if !inline && (n.Text != "" || len(n.Marks) > 0) {
			return "", "", errInvalid
		}
		if n.Type != "orderedList" && len(n.Attrs) > 0 {
			return "", "", errInvalid
		}
		var parts, htmlParts []string
		for _, child := range n.Content {
			allowed := false
			switch n.Type {
			case "doc":
				allowed = child.Type == "paragraph" || child.Type == "bulletList" || child.Type == "orderedList"
			case "paragraph":
				allowed = child.Type == "text" || child.Type == "hardBreak"
			case "bulletList", "orderedList":
				allowed = child.Type == "listItem"
			case "listItem":
				allowed = child.Type == "paragraph" || child.Type == "bulletList" || child.Type == "orderedList"
			}
			if !allowed {
				return "", "", errInvalid
			}
			plain, h, e := render(child, depth+1)
			if e != nil {
				return "", "", e
			}
			parts = append(parts, plain)
			htmlParts = append(htmlParts, h)
		}
		body := strings.Join(htmlParts, "")
		switch n.Type {
		case "doc":
			if depth != 0 || len(parts) == 0 {
				return "", "", errInvalid
			}
			return strings.Join(parts, "\n\n"), body, nil
		case "paragraph":
			if len(parts) == 0 {
				body = "<br>"
			}
			return strings.Join(parts, ""), "<p>" + body + "</p>", nil
		case "listItem":
			if len(parts) == 0 || n.Content[0].Type != "paragraph" {
				return "", "", errInvalid
			}
			return strings.Join(parts, "\n"), "<li>" + body + "</li>", nil
		case "bulletList", "orderedList":
			if len(parts) == 0 {
				return "", "", errInvalid
			}
			start := 1
			tag := "ul"
			attr := ""
			if n.Type == "orderedList" {
				tag = "ol"
				for key, value := range n.Attrs {
					switch key {
					case "start":
						if string(value) == "null" || json.Unmarshal(value, &start) != nil || start < 1 || start > 999999 {
							return "", "", errInvalid
						}
					case "type":
						if string(value) != "null" {
							return "", "", errInvalid
						}
					default:
						return "", "", errInvalid
					}
				}
				if start != 1 {
					attr = ` start="` + strconv.Itoa(start) + `"`
				}
			}
			for i, part := range parts {
				prefix := "- "
				if tag == "ol" {
					prefix = strconv.Itoa(start+i) + ". "
				}
				parts[i] = prefix + strings.ReplaceAll(part, "\n", "\n  ")
			}
			return strings.Join(parts, "\n"), "<" + tag + attr + ">" + body + "</" + tag + ">", nil
		case "text", "hardBreak":
			if len(n.Content) > 0 || (n.Type == "text" && n.Text == "") || (n.Type == "hardBreak" && n.Text != "") || len(n.Marks) > 4 {
				return "", "", errInvalid
			}
			plain := n.Text
			body = html.EscapeString(n.Text)
			if n.Type == "hardBreak" {
				plain = "\n"
				body = "<br>"
			}
			seen := map[string]bool{}
			for _, mark := range n.Marks {
				if seen[mark.Type] {
					return "", "", errInvalid
				}
				seen[mark.Type] = true
				tag := ""
				switch mark.Type {
				case "bold":
					tag = "strong"
				case "italic":
					tag = "em"
				case "underline":
					tag = "u"
				case "link":
					var href string
					if json.Unmarshal(mark.Attrs["href"], &href) != nil || !richLink(href) {
						return "", "", errInvalid
					}
					for key, value := range mark.Attrs {
						switch key {
						case "href":
						case "target", "class", "title":
							if string(value) != "null" {
								return "", "", errInvalid
							}
						case "rel":
							if string(value) != "null" && string(value) != `"noopener noreferrer"` {
								return "", "", errInvalid
							}
						default:
							return "", "", errInvalid
						}
					}
					mark.Attrs["href"], _ = json.Marshal(href)
					body = `<a href="` + html.EscapeString(href) + `" rel="noopener noreferrer">` + body + `</a>`
					continue
				default:
					return "", "", errInvalid
				}
				if len(mark.Attrs) > 0 {
					return "", "", errInvalid
				}
				body = "<" + tag + ">" + body + "</" + tag + ">"
			}
			return plain, body, nil
		}
		return "", "", errInvalid
	}
	text, markup, err = render(doc.Doc, 0)
	if err != nil || len(text) > 48<<10 || len(markup) > richBodyLimit {
		return nil, "", "", errInvalid
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	err = encoder.Encode(doc)
	canonical = bytes.TrimSpace(buffer.Bytes())
	if err != nil || len(canonical) > richBodyLimit {
		return nil, "", "", errInvalid
	}
	return canonical, text, markup, nil
}

func sameDraftContent(a, b DraftContent) bool {
	ar, _, _, ae := renderRichBody(a.BodyDocument)
	br, _, _, be := renderRichBody(b.BodyDocument)
	return slices.Equal(a.AttachmentIDs, b.AttachmentIDs) && ae == nil && be == nil && bytes.Equal(ar, br) && a.ToInput == b.ToInput && a.CCInput == b.CCInput && a.BCCInput == b.BCCInput && a.Subject == b.Subject && a.Body == b.Body && a.ReplyMessageID == b.ReplyMessageID
}
