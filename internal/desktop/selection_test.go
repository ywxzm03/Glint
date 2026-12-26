package desktop

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestNormalizeDragSupportsReverseDirection(t *testing.T) {
	region := normalizeDrag(
		mygo.Point{X: 300, Y: 220},
		mygo.Point{X: 40, Y: 60},
		mygo.Rectangle{X: 0, Y: 0, Width: 400, Height: 300},
	)

	if region.X != 40 || region.Y != 60 || region.Width != 260 || region.Height != 160 {
		t.Fatalf("region = %+v", region)
	}
}

func TestNormalizeDragClampsToDisplay(t *testing.T) {
	region := normalizeDrag(
		mygo.Point{X: -20, Y: 280},
		mygo.Point{X: 460, Y: 340},
		mygo.Rectangle{X: 0, Y: 0, Width: 400, Height: 300},
	)

	if region.X != 0 || region.Y != 280 || region.Width != 400 || region.Height != 20 {
		t.Fatalf("region = %+v", region)
	}
}

func TestSelectionRegionMapsContentOffsetBackToDisplay(t *testing.T) {
	region := selectionRegion(
		mygo.Rectangle{X: 100, Y: 40, Width: 400, Height: 300},
		mygo.Rectangle{X: 100, Y: 68, Width: 400, Height: 272},
		mygo.Point{X: 40, Y: 60},
		mygo.Point{X: 140, Y: 100},
	)

	if region.X != 40 || region.Y != 88 || region.Width != 100 || region.Height != 40 {
		t.Fatalf("region = %+v", region)
	}
}

type fakeOverlayWindow struct {
	mu        sync.Mutex
	bounds    mygo.Rectangle
	hidden    int
	destroyed int
	shown     int
	onClose   func(*mygo.CloseEvent)
	onDestroy func()
}

func (w *fakeOverlayWindow) SetContentBounds(bounds mygo.Rectangle) {
	w.mu.Lock()
	w.bounds = bounds
	w.mu.Unlock()
}

func (w *fakeOverlayWindow) ContentBounds() mygo.Rectangle {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.bounds
}

func (w *fakeOverlayWindow) Hide() {
	w.mu.Lock()
	w.hidden++
	w.mu.Unlock()
}

func (w *fakeOverlayWindow) Destroy() {
	w.mu.Lock()
	w.destroyed++
	cb := w.onDestroy
	w.mu.Unlock()
	if cb != nil {
		cb()
	}
}

func (w *fakeOverlayWindow) OnClose(fn func(*mygo.CloseEvent)) func() {
	w.mu.Lock()
	w.onClose = fn
	w.mu.Unlock()
	return func() {}
}

func TestSelectionOverlayDestroysWindowPerRequest(t *testing.T) {
	display := mygo.Display{ID: 7, Bounds: mygo.Rectangle{X: -1920, Y: 0, Width: 1920, Height: 1080}}
	var created []*fakeOverlayWindow
	var createdOpts []mygo.WindowOptions
	presented := make(chan struct{}, 1)

	overlay := newSelectionOverlayWithHooks(
		func(w overlayWindow) {
			w.(*fakeOverlayWindow).shown++
			presented <- struct{}{}
		},
		func() mygo.Display { return display },
		func(opts mygo.WindowOptions) overlayWindow {
			w := &fakeOverlayWindow{bounds: display.Bounds}
			created = append(created, w)
			createdOpts = append(createdOpts, opts)
			return w
		},
		nil,
	)

	done := make(chan selectionResult, 1)
	go func() {
		region, err := overlay.SelectRegion(context.Background())
		done <- selectionResult{region: region, err: err}
	}()

	<-presented
	reqID := activeRequestID(overlay)
	if overlay.pointerMoveFor(reqID, 5, 5) {
		t.Fatal("hover pointer move before drag should not request repaint")
	}
	if !overlay.pointerDownFor(reqID, 10, 20) {
		t.Fatal("pointerDownFor should request repaint")
	}
	if overlay.pointerMoveFor(reqID, 10, 20) {
		t.Fatal("duplicate pointer position should not request repaint")
	}
	if !overlay.pointerMoveFor(reqID, 110, 120) {
		t.Fatal("pointerMoveFor during drag should request repaint")
	}
	overlay.pointerUpFor(reqID, 110, 120)

	res := <-done
	if res.err != nil {
		t.Fatal(res.err)
	}
	if res.region.DisplayID != "7" || res.region.X != 10 || res.region.Y != 20 || res.region.Width != 100 || res.region.Height != 100 {
		t.Fatalf("region = %+v", res.region)
	}
	overlay.Close()
	if len(created) != 1 || created[0].hidden != 1 || created[0].destroyed != 1 {
		t.Fatalf("window lifecycle = %+v", created)
	}
	if createdOpts[0].Position == nil || *createdOpts[0].Position != (mygo.Point{X: -1920, Y: 0}) ||
		createdOpts[0].Width != 1920 || createdOpts[0].Height != 1080 {
		t.Fatalf("window opts = %+v", createdOpts[0])
	}
}

func TestSelectionOverlayDestroysWindowOnContextCancel(t *testing.T) {
	display := mygo.Display{ID: 1, Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 1440, Height: 900}}
	var win *fakeOverlayWindow
	presented := make(chan struct{}, 1)

	overlay := newSelectionOverlayWithHooks(
		func(overlayWindow) { presented <- struct{}{} },
		func() mygo.Display { return display },
		func(mygo.WindowOptions) overlayWindow {
			win = &fakeOverlayWindow{bounds: display.Bounds}
			return win
		},
		nil,
	)

	ctx, cancel := context.WithCancel(context.Background())
	errs := make(chan error, 1)
	go func() {
		_, err := overlay.SelectRegion(ctx)
		errs <- err
	}()

	<-presented
	cancel()

	if err := <-errs; !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context.Canceled", err)
	}
	overlay.Close()
	if win == nil || win.destroyed != 1 {
		t.Fatalf("window not destroyed on cancel: %+v", win)
	}
}

func TestSelectionOverlaySerializesRapidRequests(t *testing.T) {
	display := mygo.Display{ID: 1, Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 1440, Height: 900}}
	var mu sync.Mutex
	var events []string
	var windows []*fakeOverlayWindow
	firstPresented := make(chan struct{}, 1)
	secondPresented := make(chan struct{}, 1)

	overlay := newSelectionOverlayWithHooks(
		func(overlayWindow) {
			mu.Lock()
			n := len(windows)
			mu.Unlock()
			if n == 1 {
				firstPresented <- struct{}{}
			} else if n == 2 {
				secondPresented <- struct{}{}
			}
		},
		func() mygo.Display { return display },
		func(mygo.WindowOptions) overlayWindow {
			mu.Lock()
			idx := len(windows) + 1
			events = append(events, "create")
			w := &fakeOverlayWindow{
				bounds: display.Bounds,
				onDestroy: func() {
					mu.Lock()
					events = append(events, "destroy")
					mu.Unlock()
				},
			}
			windows = append(windows, w)
			mu.Unlock()
			_ = idx
			return w
		},
		nil,
	)

	firstErr := make(chan error, 1)
	go func() {
		_, err := overlay.SelectRegion(context.Background())
		firstErr <- err
	}()
	<-firstPresented

	secondDone := make(chan selectionResult, 1)
	go func() {
		region, err := overlay.SelectRegion(context.Background())
		secondDone <- selectionResult{region: region, err: err}
	}()

	select {
	case <-secondPresented:
	case <-time.After(2 * time.Second):
		t.Fatal("second request did not present after canceling first")
	}

	if err := <-firstErr; !errors.Is(err, ErrSelectionCancelled) && !errors.Is(err, context.Canceled) {
		t.Fatalf("first error = %v", err)
	}

	// Complete second request cleanly.
	reqID := activeRequestID(overlay)
	overlay.pointerDownFor(reqID, 5, 5)
	overlay.pointerUpFor(reqID, 55, 55)
	res := <-secondDone
	if res.err != nil {
		t.Fatalf("second error = %v", res.err)
	}
	overlay.Close()

	mu.Lock()
	defer mu.Unlock()
	// First window must be destroyed BEFORE second window is created.
	wantOrder := []string{"create", "destroy", "create", "destroy"}
	if len(events) != len(wantOrder) {
		t.Fatalf("events = %v, want %v", events, wantOrder)
	}
	for i := range wantOrder {
		if events[i] != wantOrder[i] {
			t.Fatalf("events = %v, want %v", events, wantOrder)
		}
	}
}

func TestSelectionOverlayBatchesOpenAndReturnsBeforeAsyncDestroy(t *testing.T) {
	display := mygo.Display{ID: 1, Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 1440, Height: 900}}
	presented := make(chan struct{}, 1)
	releaseDestroy := make(chan struct{})
	mainCalls := 0
	var win *fakeOverlayWindow

	overlay := newSelectionOverlayWithHooks(
		func(overlayWindow) { presented <- struct{}{} },
		func() mygo.Display { return display },
		func(mygo.WindowOptions) overlayWindow {
			win = &fakeOverlayWindow{
				bounds: display.Bounds,
				onDestroy: func() {
					<-releaseDestroy
				},
			}
			return win
		},
		func(fn func()) {
			mainCalls++
			fn()
		},
	)

	done := make(chan selectionResult, 1)
	go func() {
		region, err := overlay.SelectRegion(context.Background())
		done <- selectionResult{region: region, err: err}
	}()

	<-presented
	reqID := activeRequestID(overlay)
	overlay.pointerDownFor(reqID, 10, 10)
	overlay.pointerUpFor(reqID, 60, 60)

	select {
	case res := <-done:
		if res.err != nil {
			t.Fatalf("select error = %v", res.err)
		}
	case <-time.After(time.Second):
		t.Fatal("SelectRegion blocked waiting for async Destroy")
	}
	if mainCalls != 1 {
		t.Fatalf("runOnMain calls = %d, want 1", mainCalls)
	}
	close(releaseDestroy)
	overlay.Close()
	if win.destroyed != 1 {
		t.Fatalf("destroyed = %d, want 1", win.destroyed)
	}
}

func activeRequestID(o *SelectionOverlay) uint64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.request == nil {
		return 0
	}
	return o.request.id
}
