package signature

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

func TestValid(t *testing.T) {
	encode := func(img image.Image) string {
		t.Helper()
		var b bytes.Buffer
		if err := png.Encode(&b, img); err != nil {
			t.Fatal(err)
		}
		return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	}
	blank := image.NewRGBA(image.Rect(0, 0, 12, 12))
	ink := image.NewRGBA(image.Rect(0, 0, 12, 12))
	for x := 0; x < 12; x++ {
		ink.Set(x, 4, color.Black)
		ink.Set(x, 5, color.Black)
	}
	oversized := image.NewRGBA(image.Rect(0, 0, 2049, 1))
	for _, tc := range []struct {
		name, data string
		valid      bool
	}{
		{"ink", encode(ink), true},
		{"transparent", encode(blank), false},
		{"dimensions", encode(oversized), false},
		{"text", "test-signature", false},
		{"invalid base64", "data:image/png;base64,%%%", false},
		{"size", "data:image/png;base64," + strings.Repeat("A", 500001), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Valid(tc.data); got != tc.valid {
				t.Fatalf("got %v, want %v", got, tc.valid)
			}
		})
	}
}
