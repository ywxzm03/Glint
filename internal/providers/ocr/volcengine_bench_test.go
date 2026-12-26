package ocr

import (
	"bytes"
	"crypto/rand"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"testing"
	"time"

	"glint/internal/domain"
)

func benchmarkDesktopPNG(b *testing.B, width, height int) []byte {
	b.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	noise := make([]byte, width*4)
	_, _ = rand.Read(noise)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			off := x * 4
			if (x/10+y/24)%4 == 0 {
				img.SetNRGBA(x, y, color.NRGBA{R: 28 ^ (noise[off] & 7), G: 30, B: 36, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 244 ^ (noise[off] & 3), G: 245, B: 248, A: 255})
			}
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		b.Fatal(err)
	}
	return buf.Bytes()
}

func BenchmarkPrepareVolcengineImage_Normal_1200x800(b *testing.B) {
	data := benchmarkDesktopPNG(b, 1200, 800)
	src := domain.Image{PNG: data, Width: 1200, Height: 800}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := prepareVolcengineImage(src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPrepareVolcengineImage_SingleLine_1200x60(b *testing.B) {
	data := benchmarkDesktopPNG(b, 1200, 60)
	src := domain.Image{PNG: data, Width: 1200, Height: 60}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := prepareVolcengineImage(src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPrepareVolcengineImage_Small_180x60(b *testing.B) {
	data := benchmarkDesktopPNG(b, 180, 60)
	src := domain.Image{PNG: data, Width: 180, Height: 60}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := prepareVolcengineImage(src); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkEncodeVolcengineForm_500KB(b *testing.B) {
	data := make([]byte, 500*1024)
	_, _ = rand.Read(data)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if _, err := encodeVolcengineForm(data, "text_block"); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSignVolcengine_700KB(b *testing.B) {
	body := make([]byte, 700*1024)
	_, _ = rand.Read(body)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		req, _ := http.NewRequest(http.MethodPost, "https://visual.volcengineapi.com?Action=MultiLanguageOCR&Version=2022-08-31", nil)
		req.Host = req.URL.Host
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		signVolcengine(req, body, "AK", "SK", now)
	}
}
