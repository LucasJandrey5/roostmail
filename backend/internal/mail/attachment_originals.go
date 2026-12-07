package mail

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	stdmail "net/mail"
	"net/textproto"
	"roostmail/backend/internal/mailfiles"
	"strings"
)

type OriginalAttachment struct {
	Data   []byte
	Object mailfiles.Object
	Error  string
}

// Extract leaf payloads without charset conversion. IDs follow the existing
// depth-first leaf numbering; transfer encodings alone are removed.
func originalParts(raw []byte) (map[string][]byte, error) {
	if len(raw) > maxOriginalBytes {
		return nil, errLarge
	}
	return originalPartsReader(bytes.NewReader(raw))
}
func originalPartsReader(input io.Reader) (map[string][]byte, error) {
	root, err := stdmail.ReadMessage(input)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{}
	part, total := 0, 0
	var walk func(textproto.MIMEHeader, io.Reader, int) error
	walk = func(header textproto.MIMEHeader, body io.Reader, depth int) error {
		if depth > 20 || part >= 200 {
			return errLarge
		}
		kind, params, err := mime.ParseMediaType(header.Get("Content-Type"))
		if err != nil && header.Get("Content-Type") != "" {
			return err
		}
		if strings.HasPrefix(kind, "multipart/") {
			boundary := params["boundary"]
			if boundary == "" {
				return errInvalid
			}
			reader := multipart.NewReader(body, boundary)
			for {
				p, err := reader.NextRawPart()
				if err == io.EOF {
					break
				}
				if err != nil {
					return err
				}
				if err = walk(p.Header, p, depth+1); err != nil {
					return err
				}
			}
			return nil
		}
		switch strings.ToLower(strings.TrimSpace(header.Get("Content-Transfer-Encoding"))) {
		case "base64":
			body = base64.NewDecoder(base64.StdEncoding, body)
		case "quoted-printable":
			body = quotedprintable.NewReader(body)
		case "", "7bit", "8bit", "binary":
		default:
			return errInvalid
		}
		disposition, _, _ := mime.ParseMediaType(header.Get("Content-Disposition"))
		if (kind == "text/plain" || kind == "text/html" || kind == "") && disposition != "attachment" {
			if _, err = io.Copy(io.Discard, io.LimitReader(body, 128<<20)); err != nil {
				return err
			}
			part++
			return nil
		}
		b, err := io.ReadAll(io.LimitReader(body, int64(maxOriginalBytes-total)+1))
		if err != nil {
			return err
		}
		total += len(b)
		if total > maxOriginalBytes {
			return errLarge
		}
		out[fmt.Sprintf("part-%d", part)] = b
		part++
		return nil
	}
	err = walk(textproto.MIMEHeader(root.Header), root.Body, 0)
	return out, err
}
