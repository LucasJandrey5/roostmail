package mailavatars

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"testing"
)

func TestRasterSupportedFormats(t *testing.T) {
	source := image.NewNRGBA(image.Rect(0, 0, 160, 80))
	for _, tc := range []struct {
		name   string
		encode func(io.Writer, image.Image) error
	}{
		{"PNG", func(w io.Writer, m image.Image) error { return png.Encode(w, m) }},
		{"JPEG", func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) }},
		{"GIF", func(w io.Writer, m image.Image) error { return gif.Encode(w, m, nil) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var input bytes.Buffer
			if err := tc.encode(&input, source); err != nil {
				t.Fatal(err)
			}
			output := raster(input.Bytes())
			config, err := png.DecodeConfig(bytes.NewReader(output))
			if err != nil || config.Width != 80 || config.Height != 40 {
				t.Fatal("not a bounded passive PNG", config, err)
			}
		})
	}
	palette := color.Palette{color.NRGBA{R: 255, A: 255}, color.NRGBA{B: 255, A: 255}}
	first, second := image.NewPaletted(image.Rect(0, 0, 16, 16), palette), image.NewPaletted(image.Rect(0, 0, 16, 16), palette)
	second.SetColorIndex(0, 0, 1)
	var animated bytes.Buffer
	if err := gif.EncodeAll(&animated, &gif.GIF{Image: []*image.Paletted{first, second}, Delay: []int{1, 1}}); err != nil {
		t.Fatal(err)
	}
	output, err := png.Decode(bytes.NewReader(raster(animated.Bytes())))
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(output.At(0, 0)); got != palette[0] {
		t.Fatal("did not retain first frame", got)
	}
}

func TestFetchContinuesAfterInvalidCandidate(t *testing.T) {
	client := newClient()
	calls := 0
	data := iconPNG(t, 16, 16)
	client.Transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		body := []byte("<html>missing icon</html>")
		if r.URL.Path == "/apple-touch-icon.png" {
			body = data
		}
		return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(bytes.NewReader(body)), Request: r}, nil
	})
	if got := fetch(context.Background(), client, "example.org"); !bytes.Equal(got, raster(data)) || calls != 3 {
		t.Fatalf("invalid candidate stopped fallback: bytes=%d calls=%d", len(got), calls)
	}
}
