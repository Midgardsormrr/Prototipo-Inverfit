package payments

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"strings"
)

// validVoucher only permits bounded, recognized document formats.
func validVoucher(data, name string) bool {
	if data == "" {
		return name == ""
	}
	if len(name) == 0 || len(name) > 255 || strings.ContainsAny(name, "/\\\x00\r\n") {
		return false
	}
	header, encoded, ok := strings.Cut(data, ",")
	if !ok || len(encoded) > base64.StdEncoding.EncodedLen(2*1024*1024) {
		return false
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) == 0 || len(raw) > 2*1024*1024 {
		return false
	}
	switch header {
	case "data:image/png;base64", "data:image/jpeg;base64":
		cfg, format, err := image.DecodeConfig(bytes.NewReader(raw))
		if err != nil || cfg.Width > 4096 || cfg.Height > 4096 {
			return false
		}
		if (header == "data:image/png;base64" && format != "png") || (header == "data:image/jpeg;base64" && format != "jpeg") {
			return false
		}
		_, format, err = image.Decode(bytes.NewReader(raw))
		return err == nil && (format == "png" || format == "jpeg")
	case "data:application/pdf;base64":
		return bytes.HasPrefix(raw, []byte("%PDF-")) && bytes.Contains(raw, []byte("%%EOF"))
	default:
		return false
	}
}
