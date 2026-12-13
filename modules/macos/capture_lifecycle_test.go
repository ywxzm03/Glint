package macos

import (
	"sync"
	"testing"
)

func TestCaptureLifecycleRejectsStartAfterCancel(t *testing.T) {
	lifecycle := newCaptureLifecycle()
	if _, ok := lifecycle.finish(); !ok {
		t.Fatal("initial cancel should finish")
	}
	if lifecycle.start() {
		t.Fatal("start after cancel should be rejected")
	}
}

func TestCaptureLifecycleEncodesOnlyFirstFrame(t *testing.T) {
	lifecycle := newCaptureLifecycle()
	if !lifecycle.start() || !lifecycle.attachStream(99) {
		t.Fatal("capture did not start")
	}
	if !lifecycle.beginEncoding() {
		t.Fatal("first frame was rejected")
	}
	if lifecycle.beginEncoding() {
		t.Fatal("second frame was accepted")
	}
	if stream, ok := lifecycle.finish(); !ok || stream != 99 {
		t.Fatalf("finish = %d, %v", stream, ok)
	}
	if _, ok := lifecycle.finish(); ok {
		t.Fatal("duplicate finish was accepted")
	}
}

func TestCaptureLifecycleFinishWinsConcurrentRaceOnce(t *testing.T) {
	lifecycle := newCaptureLifecycle()
	if !lifecycle.start() {
		t.Fatal("capture did not start")
	}

	var wg sync.WaitGroup
	wg.Add(2)
	var finishes int
	var mu sync.Mutex
	go func() {
		defer wg.Done()
		lifecycle.attachStream(42)
		lifecycle.beginEncoding()
		if _, ok := lifecycle.finish(); ok {
			mu.Lock()
			finishes++
			mu.Unlock()
		}
	}()
	go func() {
		defer wg.Done()
		if _, ok := lifecycle.finish(); ok {
			mu.Lock()
			finishes++
			mu.Unlock()
		}
	}()
	wg.Wait()

	if finishes != 1 {
		t.Fatalf("finishes = %d", finishes)
	}
}
