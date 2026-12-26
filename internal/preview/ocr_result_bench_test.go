package preview

import (
	"bytes"
	"crypto/rand"
	"image"
	"image/color"
	"image/png"
	"testing"

	"glint/internal/domain"
)

func benchmarkPreviewPNG(b *testing.B, width, height int) []byte {
	b.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, width, height))
	noise := make([]byte, width*4)
	_, _ = rand.Read(noise)
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			off := x * 4
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x + y) % 256 ^ int(noise[off]&0x1f)),
				G: uint8((x*2 + y) % 256 ^ int(noise[off+1]&0x1f)),
				B: uint8((y * 3) % 256 ^ int(noise[off+2]&0x1f)),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		b.Fatal(err)
	}
	return buf.Bytes()
}

func BenchmarkSetOCRPreview_1200x800(b *testing.B) {
	data := benchmarkPreviewPNG(b, 1200, 800)
	model := NewModel()
	preview := domain.OCRPreview{
		Image: domain.Image{PNG: data, Width: 1200, Height: 800},
		Text:  "Sample OCR text",
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := model.SetOCRPreview(preview); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSetOCRPreview_2048x1152(b *testing.B) {
	data := benchmarkPreviewPNG(b, 2048, 1152)
	model := NewModel()
	preview := domain.OCRPreview{
		Image: domain.Image{PNG: data, Width: 2048, Height: 1152},
		Text:  "Sample OCR text",
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := model.SetOCRPreview(preview); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkSetOCRPreviewWithPredecodedBitmap_2048x1152(b *testing.B) {
	data := benchmarkPreviewPNG(b, 2048, 1152)
	bitmap, err := DecodeOCRPreviewBitmap(data)
	if err != nil {
		b.Fatal(err)
	}
	model := NewModel()
	preview := domain.OCRPreview{
		Image: domain.Image{PNG: data, Width: 2048, Height: 1152},
		Text:  "Sample OCR text",
	}
	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if err := model.SetOCRPreviewWithBitmap(preview, bitmap); err != nil {
			b.Fatal(err)
		}
	}
}
