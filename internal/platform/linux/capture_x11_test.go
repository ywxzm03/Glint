//go:build linux

package linux

import (
	"context"
	"image/color"
	"testing"
	"unsafe"
)

func TestXImageRGBADecodesBGRA(t *testing.T) {
	pixels := []byte{
		0, 0, 255, 0,
		255, 0, 0, 0,
	}
	img := &xImage{
		Width:        2,
		Height:       1,
		Data:         uintptr(unsafe.Pointer(&pixels[0])),
		ByteOrder:    x11LSBFirst,
		BytesPerLine: 8,
		BitsPerPixel: 32,
		RedMask:      0x00ff0000,
		GreenMask:    0x0000ff00,
		BlueMask:     0x000000ff,
	}
	decoded, err := xImageRGBA(context.Background(), img)
	if err != nil {
		t.Fatal(err)
	}
	first := color.RGBAModel.Convert(decoded.At(0, 0)).(color.RGBA)
	second := color.RGBAModel.Convert(decoded.At(1, 0)).(color.RGBA)
	if first.R != 255 || first.G != 0 || first.B != 0 || first.A != 255 {
		t.Fatalf("first pixel = %+v, want red", first)
	}
	if second.R != 0 || second.G != 0 || second.B != 255 || second.A != 255 {
		t.Fatalf("second pixel = %+v, want blue", second)
	}
}
