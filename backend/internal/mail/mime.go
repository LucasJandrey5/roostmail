package mail

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
	"unicode/utf8"

	message "github.com/emersion/go-message"
	_ "github.com/emersion/go-message/charset"
	mimeMail "github.com/emersion/go-message/mail"
)

const maxOriginalBytes = 25 << 20

func historyMessageID(value []byte) string {
	sum := sha256.Sum256(value)
	return historyDigestID(sum[:])
}
func historyDigestID(sum []byte) string {
	var b [32]byte
	copy(b[:], sum)
	b[6] = (b[6] & 15) | 80
	b[8] = (b[8] & 63) | 128
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// ParseMIME converts a bounded RFC822 message into provider-neutral local input.
// Provider source identity, rather than Message-ID alone, defines deduplication.
func ParseMIME(raw []byte, date time.Time, destination string) (IncomingThread, IncomingMessage, error) {
	if len(raw) > maxOriginalBytes {
		return IncomingThread{}, IncomingMessage{}, &mimeFailure{stage: "bounds", err: errInvalid}
	}
	thread, out, err := parseMIME(bytes.NewReader(raw), date, destination, historyMessageID(raw))
	if err == nil {
		attachOriginals(&out, bytes.NewReader(raw))
	}
	return thread, out, err
}

// ParseStoredMIME reads a previously bounded, integrity-checked original without
// copying the entire RFC822 source into memory. Rendered bodies remain bounded.
func ParseStoredMIME(raw io.ReadSeeker, date time.Time, destination string) (IncomingThread, IncomingMessage, error) {
	if _, err := raw.Seek(0, io.SeekStart); err != nil {
		return IncomingThread{}, IncomingMessage{}, err
	}
	h := sha256.New()
	n, err := io.Copy(h, io.LimitReader(raw, (128<<20)+1))
	if err != nil || n > 128<<20 {
		return IncomingThread{}, IncomingMessage{}, errInvalid
	}
	if _, err = raw.Seek(0, io.SeekStart); err != nil {
		return IncomingThread{}, IncomingMessage{}, err
	}
	thread, out, err := parseMIME(raw, date, destination, historyDigestID(h.Sum(nil)))
	if err == nil {
		if _, err = raw.Seek(0, io.SeekStart); err == nil {
			attachOriginals(&out, raw)
		}
	}
	return thread, out, err
}
func attachOriginals(out *IncomingMessage, raw io.Reader) {
	parts, originalErr := originalPartsReader(raw)
	for i := range out.Attachments {
		a := &out.Attachments[i]
		if data, ok := parts[a.ID]; originalErr == nil && ok {
			a.Original = &OriginalAttachment{Data: data}
		} else {
			a.Original = &OriginalAttachment{Error: "original_unavailable"}
		}
	}
}
func parseMIME(input io.Reader, date time.Time, destination string, identity string) (thread IncomingThread, out IncomingMessage, failure error) {
	stage := "bounds"
	defer func() {
		if failure != nil {
			failure = &mimeFailure{stage: stage, err: failure}
		}
	}()
	if !folderOK(destination) {
		return thread, out, errInvalid
	}
	stage = "headers"
	reader, e := mimeMail.CreateReader(input)
	if e != nil {
		return thread, out, code("history_message_invalid")
	}
	defer reader.Close()
	out.ID = identity
	out.ReceivedAt = date
	if d, err := reader.Header.Date(); err == nil && !d.IsZero() {
		out.ReceivedAt = d
	}
	if out.ReceivedAt.IsZero() {
		return thread, out, code("history_message_invalid")
	}
	out.Direction = "inbound"
	if destination == "sent" {
		out.Direction = "outbound"
	}
	subject, e := reader.Header.Subject()
	if e != nil {
		return thread, out, code("history_message_invalid")
	}
	out.Subject = ptr(subject)
	msgID, _ := reader.Header.MessageID()
	out.MessageID = ptr(msgID)
	addresses := func(name string) ([]string, error) {
		list, err := reader.Header.AddressList(name)
		if err != nil {
			return nil, err
		}
		result := []string{}
		for _, a := range list {
			result = append(result, displayAddress(a))
		}
		return result, nil
	}
	stage = "addresses"
	from, e := addresses("From")
	if e != nil {
		return thread, out, code("history_message_invalid")
	}
	out.From = ptr(strings.Join(from, ", "))
	for name, target := range map[string]*[]string{"To": &out.To, "Cc": &out.CC, "Bcc": &out.BCC, "Reply-To": &out.ReplyTo} {
		*target, e = addresses(name)
		if e != nil {
			return thread, out, code("history_message_invalid")
		}
	}
	root := msgID
	refs, _ := reader.Header.MsgIDList("References")
	if len(refs) > 0 {
		root = refs[0]
	}
	if root == "" {
		root = out.ID
	}
	thread = IncomingThread{ID: historyMessageID([]byte(root)), Folder: destination, ReceivedAt: out.ReceivedAt}
	var text, html strings.Builder
	previewPixels := int64(32_000_000)
	previewBytes := 8 << 20
	stage = "parts"
	for n := 0; ; n++ {
		if n >= 200 {
			return thread, out, code("history_message_invalid")
		}
		part, err := reader.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			return thread, out, code("history_message_invalid")
		}
		b, err := io.ReadAll(io.LimitReader(part.Body, maxOriginalBytes+1))
		if err != nil {
			return thread, out, code("history_message_invalid")
		}
		previousAttachments := len(out.Attachments)
		switch h := part.Header.(type) {
		case *mimeMail.InlineHeader:
			contentType, _, err := h.ContentType()
			if err != nil {
				return thread, out, code("history_message_invalid")
			}
			if contentType == "text/plain" || contentType == "text/html" {
				if len(b) > 8<<20 || text.Len()+html.Len()+len(b) > 8<<20 {
					out.ContentError = "mail_content_too_large"
					text.Reset()
					html.Reset()
					continue
				}
				if !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0 {
					return thread, out, code("history_message_invalid")
				}
				if contentType == "text/html" {
					html.Write(b)
				} else {
					text.Write(b)
				}
			} else {
				attachment := &mimeMail.AttachmentHeader{Header: h.Header}
				filename, err := attachment.Filename()
				if err != nil {
					return thread, out, code("history_message_invalid")
				}
				size := int64(len(b))
				var sizeValue *int64 = &size
				if len(b) > maxOriginalBytes {
					sizeValue = nil
				}
				out.Attachments = append(out.Attachments, IncomingAttachment{ID: fmt.Sprintf("part-%d", n), Filename: ptr(filename), ContentType: ptr(contentType), Size: sizeValue, ContentID: ptr(h.Get("Content-ID"))})
			}
		case *mimeMail.AttachmentHeader:
			filename, err := h.Filename()
			if err != nil && !message.IsUnknownCharset(err) {
				return thread, out, code("history_message_invalid")
			}
			contentType, _, _ := h.ContentType()
			size := int64(len(b))
			var sizeValue *int64 = &size
			if len(b) > maxOriginalBytes {
				sizeValue = nil
			}
			id := fmt.Sprintf("part-%d", n)
			out.Attachments = append(out.Attachments, IncomingAttachment{ID: id, Filename: ptr(filename), ContentType: ptr(contentType), Size: sizeValue, ContentID: ptr(h.Get("Content-ID"))})
		}
		if len(out.Attachments) > previousAttachments {
			a := &out.Attachments[len(out.Attachments)-1]
			if a.Preview == nil && previewType(a.ContentType) {
				a.Preview = attachmentPreview(b, &previewPixels)
				if len(a.Preview.Thumbnail)+len(a.Preview.Image) > previewBytes {
					a.Preview = &AttachmentPreview{}
				}
				previewBytes -= len(a.Preview.Thumbnail) + len(a.Preview.Image)
			}
		}
		if out.ContentError != "" {
			text.Reset()
			html.Reset()
		}
	}
	out.Text = ptr(text.String())
	out.HTML = ptr(html.String())
	stage = "metadata"
	_, metadata, _, validation := prepare(out)
	if validation != nil || bytes.Contains(metadata, []byte(`\u0000`)) {
		return thread, out, code("history_message_invalid")
	}
	for _, a := range out.Attachments {
		for _, value := range []*string{a.Filename, a.ContentType, a.ContentID} {
			if value != nil && strings.ContainsRune(*value, 0) {
				return thread, out, code("history_message_invalid")
			}
		}
	}
	return thread, out, nil
}

// MIMEFailureStage returns a fixed category, never an underlying parser message.
func MIMEFailureStage(err error) string {
	var f *mimeFailure
	if errors.As(err, &f) {
		return "mime_" + f.stage
	}
	return "mime_invalid"
}

type mimeFailure struct {
	stage string
	err   error
}

func (e *mimeFailure) Error() string { return e.err.Error() }
func (e *mimeFailure) Unwrap() error { return e.err }
