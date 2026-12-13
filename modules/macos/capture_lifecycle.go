package macos

import "sync"

type capturePhase uint8

const (
	captureIdle capturePhase = iota
	captureStarting
	captureEncoding
	captureFinished
)

type captureLifecycle struct {
	mu     sync.Mutex
	phase  capturePhase
	stream uintptr
}

func newCaptureLifecycle() *captureLifecycle {
	return &captureLifecycle{}
}

func (c *captureLifecycle) start() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phase != captureIdle {
		return false
	}
	c.phase = captureStarting
	return true
}

func (c *captureLifecycle) attachStream(stream uintptr) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phase != captureStarting {
		return false
	}
	c.stream = stream
	return true
}

func (c *captureLifecycle) beginEncoding() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phase != captureStarting {
		return false
	}
	c.phase = captureEncoding
	return true
}

func (c *captureLifecycle) finish() (uintptr, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.phase == captureFinished {
		return 0, false
	}
	c.phase = captureFinished
	stream := c.stream
	c.stream = 0
	return stream, true
}
