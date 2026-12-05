package mail

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"
	"time"
)

func attachmentPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	src := image.NewNRGBA(image.Rect(0, 0, width, height))
	src.Set(0, 0, color.NRGBA{R: 200, A: 255})
	var b bytes.Buffer
	if err := png.Encode(&b, src); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func attachmentMIME(t *testing.T) []byte {
	return []byte("From: sender@example.test\r\nTo: target@example.test\r\nSubject: Images\r\nMIME-Version: 1.0\r\nContent-Type: multipart/mixed; boundary=fixture\r\n\r\n--fixture\r\nContent-Type: text/plain\r\n\r\nBody\r\n--fixture\r\nContent-Type: image/png\r\nContent-Disposition: attachment; filename=sample.png\r\nContent-Transfer-Encoding: base64\r\n\r\n" + base64.StdEncoding.EncodeToString(attachmentPNG(t, 2000, 1000)) + "\r\n--fixture--\r\n")
}

func TestAttachmentRasterPreviews(t *testing.T) {
	_, m, err := ParseMIME(attachmentMIME(t), time.Now(), "inbox")
	must(t, err)
	if len(m.Attachments) != 1 || m.Attachments[0].Preview == nil {
		t.Fatal("missing preview")
	}
	preview := m.Attachments[0].Preview
	for i, data := range [][]byte{preview.Thumbnail, preview.Image} {
		config, format, err := image.DecodeConfig(bytes.NewReader(data))
		must(t, err)
		edge := 320
		if i == 1 {
			edge = 1600
		}
		if format != "png" || config.Width != edge || config.Height != edge/2 {
			t.Fatal("preview geometry", config, format)
		}
	}
	encoded, err := json.Marshal(m)
	must(t, err)
	if strings.Contains(string(encoded), base64.StdEncoding.EncodeToString(preview.Image)) {
		t.Fatal("preview bytes leaked into metadata")
	}
	budget := int64(1)
	if len(attachmentPreview(attachmentPNG(t, 20, 20), &budget).Image) != 0 || budget != 1 {
		t.Fatal("pixel budget not enforced")
	}
	budget = 32_000_000
	for _, bad := range [][]byte{[]byte("<svg onload='active()'></svg>"), []byte("not an image"), make([]byte, 8<<20+1)} {
		if len(attachmentPreview(bad, &budget).Image) != 0 {
			t.Fatal("invalid image accepted")
		}
	}
	if previewType(ptr("image/svg+xml")) || previewType(ptr("text/html")) || !previewType(ptr("image/jpeg")) {
		t.Fatal("type eligibility")
	}
	out := &previewWriter{limit: 2}
	if _, err = out.Write([]byte("long")); err == nil {
		t.Fatal("output bound")
	}
	for _, format := range []string{"jpeg", "gif"} {
		var input bytes.Buffer
		src := image.NewNRGBA(image.Rect(0, 0, 40, 20))
		if format == "jpeg" {
			must(t, jpeg.Encode(&input, src, nil))
		} else {
			must(t, gif.Encode(&input, src, nil))
		}
		pixels := int64(1000)
		if len(attachmentPreview(input.Bytes(), &pixels).Image) == 0 {
			t.Fatal("supported raster rejected", format)
		}
	}
}
