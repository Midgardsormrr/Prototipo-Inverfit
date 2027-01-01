package signature

import (
	"bytes"
	"encoding/base64"
	"image/png"
	"strings"
)

// Valid comprueba que la firma sea un PNG acotado con trazos visibles.
func Valid(data string) bool {
	raw, ok := strings.CutPrefix(data, "data:image/png;base64,")
	if !ok || len(raw) > 500000 {
		return false
	}
	b, err := base64.StdEncoding.DecodeString(raw)
	if err != nil {
		return false
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	if err != nil || cfg.Width > 2048 || cfg.Height > 1024 {
		return false
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return false
	}
	ink := 0
	for y := 0; y < cfg.Height; y++ {
		for x := 0; x < cfg.Width; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a > 20000 && r+g+b < a*2 {
				ink++
				if ink >= 24 {
					return true
				}
			}
		}
	}
	return false
}
