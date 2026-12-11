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
	halftoneMode = 4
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
	captureUser32      = windows.NewLazySystemDLL("user32.dll")
	captureGDI32       = windows.NewLazySystemDLL("gdi32.dll")
	captureShcore      = windows.NewLazySystemDLL("shcore.dll")
	captureDwmapi      = windows.NewLazySystemDLL("dwmapi.dll")
	captureMonitor     = captureUser32.NewProc("GetMonitorInfoW")
	captureGetDC       = captureUser32.NewProc("GetDC")
	captureRelease     = captureUser32.NewProc("ReleaseDC")
	captureCreateDC    = captureGDI32.NewProc("CreateCompatibleDC")
	captureCreateDIB   = captureGDI32.NewProc("CreateDIBSection")
	captureSelect      = captureGDI32.NewProc("SelectObject")
	captureSetStretch  = captureGDI32.NewProc("SetStretchBltMode")
	captureSetBrushOrg = captureGDI32.NewProc("SetBrushOrgEx")
	captureBitBlt      = captureGDI32.NewProc("BitBlt")
	captureStretchBlt  = captureGDI32.NewProc("StretchBlt")
	captureGdiFlush    = captureGDI32.NewProc("GdiFlush")
	captureDeleteDC    = captureGDI32.NewProc("DeleteDC")
	captureDelete      = captureGDI32.NewProc("DeleteObject")
	captureDPI         = captureShcore.NewProc("GetDpiForMonitor")
	captureFlush       = captureDwmapi.NewProc("DwmFlush")
)

func CaptureRegion(
	ctx context.Context,
	region domain.Region,
	budget domain.CaptureBudget,
) (domain.Image, error) {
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
	target, err := computeCaptureTarget(rect, budget.MaxEdge)
	if err != nil {
		return domain.Image{}, err
	}
	if err := flushDesktop(ctx); err != nil {
		return domain.Image{}, err
	}
	encoded, err := capturePNG(ctx, target)
	if err != nil {
		return domain.Image{}, err
	}
	return domain.Image{
		PNG:          encoded,
		Width:        target.outputWidth,
		Height:       target.outputHeight,
		CaptureScale: target.captureScale,
	}, nil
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

func capturePNG(ctx context.Context, target captureTarget) ([]byte, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	width := target.outputWidth
	height := target.outputHeight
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

	if err := captureCreateDIB.Find(); err != nil {
		return nil, captureFailed("load CreateDIBSection", err)
	}
	header := captureBitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(captureBitmapInfoHeader{})),
		Width:       int32(width),
		Height:      -int32(height),
		Planes:      1,
		BitCount:    32,
		Compression: biRGB,
	}
	var bits unsafe.Pointer
	bitmap, _, callErr := captureCreateDIB.Call(
		memoryDC,
		uintptr(unsafe.Pointer(&header)),
		dibRGBColors,
		uintptr(unsafe.Pointer(&bits)),
		0,
		0,
	)
	if bitmap == 0 || bits == nil {
		return nil, captureCallError("CreateDIBSection", callErr)
	}
	defer captureDelete.Call(bitmap)

	if err := captureSelect.Find(); err != nil {
		return nil, captureFailed("load SelectObject", err)
	}
	previous, _, callErr := captureSelect.Call(memoryDC, bitmap)
	if previous == 0 {
		return nil, captureCallError("SelectObject", callErr)
	}
	defer captureSelect.Call(memoryDC, previous)

	srcW := int(target.source.Right - target.source.Left)
	srcH := int(target.source.Bottom - target.source.Top)
	if width == srcW && height == srcH {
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
			uintptr(int64(target.source.Left)),
			uintptr(int64(target.source.Top)),
			uintptr(sourceCopy|captureBlt),
		)
		if copied == 0 {
			return nil, captureCallError("BitBlt", callErr)
		}
	} else {
		if err := captureSetStretch.Find(); err != nil {
			return nil, captureFailed("load SetStretchBltMode", err)
		}
		if mode, _, callErr := captureSetStretch.Call(memoryDC, halftoneMode); mode == 0 {
			return nil, captureCallError("SetStretchBltMode", callErr)
		}
		if err := captureSetBrushOrg.Find(); err != nil {
			return nil, captureFailed("load SetBrushOrgEx", err)
		}
		_, _, _ = captureSetBrushOrg.Call(memoryDC, 0, 0, 0)
		if err := captureStretchBlt.Find(); err != nil {
			return nil, captureFailed("load StretchBlt", err)
		}
		copied, _, callErr := captureStretchBlt.Call(
			memoryDC,
			0,
			0,
			uintptr(width),
			uintptr(height),
			screenDC,
			uintptr(int64(target.source.Left)),
			uintptr(int64(target.source.Top)),
			uintptr(srcW),
			uintptr(srcH),
			uintptr(sourceCopy|captureBlt),
		)
		if copied == 0 {
			return nil, captureCallError("StretchBlt", callErr)
		}
	}
	if err := captureContextError(ctx); err != nil {
		return nil, err
	}
	if err := captureGdiFlush.Find(); err == nil {
		_, _, _ = captureGdiFlush.Call()
	}

	pixels := unsafe.Slice((*byte)(bits), width*height*4)
	if err := convertBGRA(ctx, pixels); err != nil {
		return nil, err
	}
	source := &image.RGBA{
		Pix:    pixels,
		Stride: width * 4,
		Rect:   image.Rect(0, 0, width, height),
	}
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, source); err != nil {
		return nil, captureFailed("encode PNG", err)
	}
	if err := captureContextError(ctx); err != nil {
		return nil, err
	}
	return encoded.Bytes(), nil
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
