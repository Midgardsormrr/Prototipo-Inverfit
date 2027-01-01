package payments

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestVoucherValidation(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	pngData := "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
	pdfData := "data:application/pdf;base64," + base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\n%%EOF"))
	for _, tc := range []struct {
		name, data, filename string
		want                 bool
	}{
		{"optional", "", "", true},
		{"png", pngData, "voucher.png", true},
		{"pdf", pdfData, "voucher.pdf", true},
		{"path", pngData, "../voucher.png", false},
		{"wrong type", strings.Replace(pngData, "image/png", "image/jpeg", 1), "v.jpg", false},
		{"html", "data:text/html;base64,PGgxPng8L2gxPg==", "v.html", false},
		{"truncated", "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes()[:20]), "v.png", false},
		{"large", "data:image/png;base64," + strings.Repeat("A", 3000000), "v.png", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := validVoucher(tc.data, tc.filename); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
