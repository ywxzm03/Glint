//go:build linux

package linux

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"math/bits"
	"sync"
	"unsafe"

	"glint/internal/domain"
)

const (
	x11ZPixmap  = 2
	x11LSBFirst = 0
)

type x11API struct {
	openDisplay       func(*byte) uintptr
	defaultRootWindow func(uintptr) uintptr
	getImage          func(uintptr, uintptr, int32, int32, uint32, uint32, uintptr, int32) uintptr
	destroyImage      func(uintptr) int32
	closeDisplay      func(uintptr) int32
}

var (
	x11Once sync.Once
	x11     x11API
	x11Err  error
)

func loadX11() (*x11API, error) {
	x11Once.Do(func() {
		lib, err := openLibrary("libX11.so.6", "libX11.so")
		if err != nil {
			x11Err = err
			return
		}
		for _, binding := range []struct {
			fn   any
			name string
		}{
			{&x11.openDisplay, "XOpenDisplay"},
			{&x11.defaultRootWindow, "XDefaultRootWindow"},
			{&x11.getImage, "XGetImage"},
			{&x11.destroyImage, "XDestroyImage"},
			{&x11.closeDisplay, "XCloseDisplay"},
		} {
			if err := bindSymbol(lib, binding.fn, binding.name); err != nil {
				x11Err = err
				return
			}
		}
	})
	if x11Err != nil {
		return nil, x11Err
	}
	return &x11, nil
}

type xImage struct {
	Width          int32
	Height         int32
	XOffset        int32
	YOffset        int32
	Format         int32
	Data           uintptr
	ByteOrder      int32
	BitmapUnit     int32
	BitmapBitOrder int32
	BitmapPad      int32
	Depth          int32
	BytesPerLine   int32
	BitsPerPixel   int32
	RedMask        uintptr
	GreenMask      uintptr
	BlueMask       uintptr
}

func captureX11(
	ctx context.Context,
	display displayGeometry,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
	if err := ctx.Err(); err != nil {
		return domain.Image{}, err
	}
	api, err := loadX11()
	if err != nil {
		return domain.Image{}, captureFailed("load X11", err)
	}
	handle := api.openDisplay(nil)
	if handle == 0 {
		return domain.Image{}, captureFailed("open X display", errors.New("XOpenDisplay returned nil"))
	}
	defer api.closeDisplay(handle)

	root := api.defaultRootWindow(handle)
	if root == 0 {
		return domain.Image{}, captureFailed("X11 root window", errors.New("XDefaultRootWindow returned zero"))
	}
	rect, err := mapDisplayRegion(region, display)
	if err != nil {
		return domain.Image{}, err
	}
	ximage := api.getImage(
		handle,
		root,
		int32(rect.Left),
		int32(rect.Top),
		uint32(rect.width()),
		uint32(rect.height()),
		^uintptr(0),
		x11ZPixmap,
	)
	if ximage == 0 {
		return domain.Image{}, captureFailed("XGetImage", errors.New("XGetImage returned nil"))
	}
	defer api.destroyImage(ximage)

	rgba, err := xImageRGBA(ctx, (*xImage)(pointerFromUintptr(ximage)))
	if err != nil {
		return domain.Image{}, err
	}
	source := captureRect{
		Left:   0,
		Top:    0,
		Right:  rgba.Bounds().Dx(),
		Bottom: rgba.Bounds().Dy(),
	}
	return encodeCapture(ctx, rgba, source, budget)
}

func xImageRGBA(ctx context.Context, img *xImage) (*image.RGBA, error) {
	if img == nil {
		return nil, captureFailed("decode XImage", errors.New("XImage is nil"))
	}
	width, height := int(img.Width), int(img.Height)
	if err := validateSourceBounds(width, height); err != nil {
		return nil, err
	}
	bitsPerPixel := int(img.BitsPerPixel)
	if bitsPerPixel != 16 && bitsPerPixel != 24 && bitsPerPixel != 32 {
		return nil, captureFailed(
			"decode XImage",
			fmt.Errorf("unsupported bits per pixel %d", bitsPerPixel),
		)
	}
	stride := int(img.BytesPerLine)
	rowBytes := (width*bitsPerPixel + 7) / 8
	if stride < rowBytes {
		return nil, captureFailed("decode XImage", errors.New("XImage row is shorter than its width"))
	}
	if img.Data == 0 {
		return nil, captureFailed("decode XImage", errors.New("XImage data is nil"))
	}
	if stride > math.MaxInt/height {
		return nil, captureFailed("decode XImage", errors.New("XImage size overflows"))
	}
	data := unsafe.Slice((*byte)(pointerFromUintptr(img.Data)), stride*height)
	rgba := image.NewRGBA(image.Rect(0, 0, width, height))
	littleEndian := img.ByteOrder == x11LSBFirst

	for y := 0; y < height; y++ {
		if y%64 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		row := data[y*stride : y*stride+rowBytes]
		output := rgba.Pix[y*rgba.Stride : y*rgba.Stride+width*4]
		for x := 0; x < width; x++ {
			var value uint32
			switch bitsPerPixel {
			case 32:
				offset := x * 4
				if littleEndian {
					value = uint32(row[offset]) |
						uint32(row[offset+1])<<8 |
						uint32(row[offset+2])<<16 |
						uint32(row[offset+3])<<24
				} else {
					value = uint32(row[offset])<<24 |
						uint32(row[offset+1])<<16 |
						uint32(row[offset+2])<<8 |
						uint32(row[offset+3])
				}
			case 24:
				offset := x * 3
				if littleEndian {
					value = uint32(row[offset]) |
						uint32(row[offset+1])<<8 |
						uint32(row[offset+2])<<16
				} else {
					value = uint32(row[offset])<<16 |
						uint32(row[offset+1])<<8 |
						uint32(row[offset+2])
				}
			case 16:
				offset := x * 2
				if littleEndian {
					value = uint32(row[offset]) | uint32(row[offset+1])<<8
				} else {
					value = uint32(row[offset])<<8 | uint32(row[offset+1])
				}
			}
			output[x*4] = scaleMask(value, uint32(img.RedMask))
			output[x*4+1] = scaleMask(value, uint32(img.GreenMask))
			output[x*4+2] = scaleMask(value, uint32(img.BlueMask))
			output[x*4+3] = 255
		}
	}
	return rgba, nil
}

func scaleMask(value, mask uint32) uint8 {
	if mask == 0 {
		return 0
	}
	shift := bits.TrailingZeros32(mask)
	maximum := mask >> shift
	if maximum == 0 {
		return 0
	}
	channel := (value & mask) >> shift
	return uint8((uint64(channel)*255 + uint64(maximum)/2) / uint64(maximum))
}
