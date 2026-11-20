//go:build windows

package windows

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"runtime"
	"strconv"
	"syscall"
	"unsafe"

	"glint/internal/domain"

	"golang.org/x/sys/windows"
)

const (
	effectiveDPI = 0
	sourceCopy   = 0x00CC0020
	captureBlt   = 0x40000000
	dibRGBColors = 0
	biRGB        = 0
)

type captureMonitorInfo struct {
	Size    uint32
	Monitor captureRect
	Work    captureRect
	Flags   uint32
}

type captureBitmapInfoHeader struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ColorsUsed    uint32
	ColorsNeeded  uint32
}

var (
	captureUser32   = windows.NewLazySystemDLL("user32.dll")
	captureGDI32    = windows.NewLazySystemDLL("gdi32.dll")
	captureShcore   = windows.NewLazySystemDLL("shcore.dll")
	captureDwmapi   = windows.NewLazySystemDLL("dwmapi.dll")
	captureMonitor  = captureUser32.NewProc("GetMonitorInfoW")
	captureGetDC    = captureUser32.NewProc("GetDC")
	captureRelease  = captureUser32.NewProc("ReleaseDC")
	captureCreateDC = captureGDI32.NewProc("CreateCompatibleDC")
	captureCreateBM = captureGDI32.NewProc("CreateCompatibleBitmap")
	captureSelect   = captureGDI32.NewProc("SelectObject")
	captureBitBlt   = captureGDI32.NewProc("BitBlt")
	captureDIBits   = captureGDI32.NewProc("GetDIBits")
	captureDeleteDC = captureGDI32.NewProc("DeleteDC")
	captureDelete   = captureGDI32.NewProc("DeleteObject")
	captureDPI      = captureShcore.NewProc("GetDpiForMonitor")
	captureFlush    = captureDwmapi.NewProc("DwmFlush")
)

func CaptureRegion(ctx context.Context, region domain.Region) (domain.Image, error) {
	if err := captureContextError(ctx); err != nil {
		return domain.Image{}, err
	}
	monitorHandle, err := parseDisplayHandle(region.DisplayID)
	if err != nil {
		return domain.Image{}, err
	}
	monitorRect, dpiX, dpiY, err := displayGeometry(monitorHandle)
	if err != nil {
		return domain.Image{}, err
	}
	rect, err := mapRegion(region, monitorRect, dpiX, dpiY)
	if err != nil {
		return domain.Image{}, err
	}
	if err := flushDesktop(ctx); err != nil {
		return domain.Image{}, err
	}
	pixels, err := capturePixels(ctx, rect)
	if err != nil {
		return domain.Image{}, err
	}
	if err := convertBGRA(ctx, pixels); err != nil {
		return domain.Image{}, err
	}
	width := int(rect.Right - rect.Left)
	height := int(rect.Bottom - rect.Top)
	source := &image.RGBA{
		Pix:    pixels,
		Stride: width * 4,
		Rect:   image.Rect(0, 0, width, height),
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		return domain.Image{}, captureFailed("encode PNG", err)
	}
	if err := captureContextError(ctx); err != nil {
		return domain.Image{}, err
	}
	return domain.Image{PNG: encoded.Bytes(), Width: width, Height: height}, nil
}

func parseDisplayHandle(value string) (uintptr, error) {
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, captureFailed("parse display id", err)
	}
	if id == 0 {
		return 0, captureFailed("parse display id", errors.New("display id is zero"))
	}
	return uintptr(id), nil
}

func displayGeometry(handle uintptr) (captureRect, uint32, uint32, error) {
	if err := captureMonitor.Find(); err != nil {
		return captureRect{}, 0, 0, captureFailed("load GetMonitorInfoW", err)
	}
	var info captureMonitorInfo
	info.Size = uint32(unsafe.Sizeof(info))
	ok, _, callErr := captureMonitor.Call(handle, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return captureRect{}, 0, 0, captureCallError("GetMonitorInfoW", callErr)
	}
	if info.Monitor.Right <= info.Monitor.Left || info.Monitor.Bottom <= info.Monitor.Top {
		return captureRect{}, 0, 0, captureFailed("GetMonitorInfoW", errors.New("display bounds are empty"))
	}
	if err := captureDPI.Find(); err != nil {
		return captureRect{}, 0, 0, captureFailed("load GetDpiForMonitor", err)
	}
	var dpiX, dpiY uint32
	hresult, _, _ := captureDPI.Call(
		handle,
		effectiveDPI,
		uintptr(unsafe.Pointer(&dpiX)),
		uintptr(unsafe.Pointer(&dpiY)),
	)
	if int32(uint32(hresult)) < 0 {
		return captureRect{}, 0, 0, captureHRESULT("GetDpiForMonitor", hresult)
	}
	if dpiX == 0 || dpiY == 0 {
		return captureRect{}, 0, 0, captureFailed("GetDpiForMonitor", errors.New("display DPI is zero"))
	}
	return info.Monitor, dpiX, dpiY, nil
}

func flushDesktop(ctx context.Context) error {
	if err := captureFlush.Find(); err != nil {
		return captureFailed("load DwmFlush", err)
	}
	hresult, _, _ := captureFlush.Call()
	if int32(uint32(hresult)) < 0 {
		return captureHRESULT("DwmFlush", hresult)
	}
	return captureContextError(ctx)
}

func capturePixels(ctx context.Context, rect captureRect) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	width := int(rect.Right - rect.Left)
	height := int(rect.Bottom - rect.Top)
	if err := validateCaptureSize(width, height); err != nil {
		return nil, err
	}
	if err := captureContextError(ctx); err != nil {
		return nil, err
	}
	if err := captureGetDC.Find(); err != nil {
		return nil, captureFailed("load GetDC", err)
	}
	screenDC, _, callErr := captureGetDC.Call(0)
	if screenDC == 0 {
		return nil, captureCallError("GetDC", callErr)
	}
	defer captureRelease.Call(0, screenDC)

	if err := captureCreateDC.Find(); err != nil {
		return nil, captureFailed("load CreateCompatibleDC", err)
	}
	memoryDC, _, callErr := captureCreateDC.Call(screenDC)
	if memoryDC == 0 {
		return nil, captureCallError("CreateCompatibleDC", callErr)
	}
	defer captureDeleteDC.Call(memoryDC)

	if err := captureCreateBM.Find(); err != nil {
		return nil, captureFailed("load CreateCompatibleBitmap", err)
	}
	bitmap, _, callErr := captureCreateBM.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, captureCallError("CreateCompatibleBitmap", callErr)
	}
	defer captureDelete.Call(bitmap)

	if err := captureSelect.Find(); err != nil {
		return nil, captureFailed("load SelectObject", err)
	}
	previous, _, callErr := captureSelect.Call(memoryDC, bitmap)
	if previous == 0 {
		return nil, captureCallError("SelectObject", callErr)
	}
	selected := true
	defer func() {
		if selected {
			captureSelect.Call(memoryDC, previous)
		}
	}()

	if err := captureBitBlt.Find(); err != nil {
		return nil, captureFailed("load BitBlt", err)
	}
	copied, _, callErr := captureBitBlt.Call(
		memoryDC,
		0,
		0,
		uintptr(width),
		uintptr(height),
		screenDC,
		uintptr(int64(rect.Left)),
		uintptr(int64(rect.Top)),
		uintptr(sourceCopy|captureBlt),
	)
	if copied == 0 {
		return nil, captureCallError("BitBlt", callErr)
	}
	if err := captureContextError(ctx); err != nil {
		return nil, err
	}

	restored, _, callErr := captureSelect.Call(memoryDC, previous)
	if restored == 0 {
		return nil, captureCallError("restore selected bitmap", callErr)
	}
	selected = false

	if err := captureDIBits.Find(); err != nil {
		return nil, captureFailed("load GetDIBits", err)
	}
	pixels := make([]byte, width*height*4)
	header := captureBitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(captureBitmapInfoHeader{})),
		Width:       int32(width),
		Height:      -int32(height),
		Planes:      1,
		BitCount:    32,
		Compression: biRGB,
	}
	rows, _, callErr := captureDIBits.Call(
		screenDC,
		bitmap,
		0,
		uintptr(height),
		uintptr(unsafe.Pointer(&pixels[0])),
		uintptr(unsafe.Pointer(&header)),
		dibRGBColors,
	)
	if int(rows) != height {
		if callErr != syscall.Errno(0) {
			return nil, captureFailed("GetDIBits", callErr)
		}
		return nil, captureFailed("GetDIBits", fmt.Errorf("copied %d of %d rows", rows, height))
	}
	if err := captureContextError(ctx); err != nil {
		return nil, err
	}
	return pixels, nil
}

func captureCallError(operation string, callErr error) error {
	if callErr == nil || callErr == syscall.Errno(0) {
		callErr = errors.New("Win32 call returned failure")
	}
	return captureFailed(operation, callErr)
}

func captureHRESULT(operation string, hresult uintptr) error {
	return captureFailed(operation, fmt.Errorf("HRESULT 0x%08x", uint32(hresult)))
}
