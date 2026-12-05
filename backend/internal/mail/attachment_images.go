package mail

import (
	"bytes"
	"errors"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"strings"
)

// Previews contain only re-encoded passive PNGs, never original file bytes.
type AttachmentPreview struct{ Thumbnail, Image []byte }

func previewType(contentType *string) bool {
	if contentType == nil {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(*contentType)) {
	case "image/png", "image/jpeg", "image/gif":
		return true
	}
	return false
}

type previewWriter struct {
	bytes.Buffer
	limit int
}

func (w *previewWriter) Write(b []byte) (int, error) {
	if len(b) > w.limit-w.Len() {
		return 0, errors.New("preview exceeds limit")
	}
	return w.Buffer.Write(b)
}

func fitPreview(src image.Image, edge, limit int) []byte {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width > edge || height > edge {
		if width >= height {
			height = max(1, height*edge/width)
			width = edge
		} else {
			width = max(1, width*edge/height)
			height = edge
		}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			dst.Set(x, y, src.At(bounds.Min.X+x*bounds.Dx()/width, bounds.Min.Y+y*bounds.Dy()/height))
		}
	}
	out := &previewWriter{limit: limit}
	if err := png.Encode(out, dst); err != nil {
		return nil
	}
	return out.Bytes()
}

func attachmentPreview(data []byte, budget *int64) *AttachmentPreview {
	empty := &AttachmentPreview{}
	if len(data) > 8<<20 {
		return empty
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 16384 || config.Height > 16384 {
		return empty
	}
	if format != "png" && format != "jpeg" && format != "gif" {
		return empty
	}
	pixels := int64(config.Width) * int64(config.Height)
	if pixels > 16_000_000 || pixels > *budget {
		return empty
	}
	*budget -= pixels
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return empty
	}
	thumb := fitPreview(src, 320, 512<<10)
	full := fitPreview(src, 1600, 2<<20)
	if len(thumb) == 0 || len(full) == 0 {
		return empty
	}
	return &AttachmentPreview{thumb, full}
}
