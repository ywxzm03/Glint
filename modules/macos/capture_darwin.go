//go:build darwin

package macos

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/ebitengine/purego/objc"
)

const (
	cvPixelFormat32BGRA   = uint32(0x42475241)
	scFrameStatusComplete = int64(0)
	scStreamOutputScreen  = int64(0)
	shareableContentTTL   = 15 * time.Second
)

type shareableContentPrefetch struct {
	mu          sync.Mutex
	closed      bool
	inFlight    chan struct{}
	content     objc.ID
	fetchedAt   time.Time
	expiryTimer *time.Timer
	expirySeq   uint64
}

func (p *shareableContentPrefetch) clearContentLocked() {
	if p.expiryTimer != nil {
		p.expiryTimer.Stop()
		p.expiryTimer = nil
	}
	p.expirySeq++
	if p.content != 0 {
		darwinAPI.cfRelease(p.content)
		p.content = 0
		p.fetchedAt = time.Time{}
	}
}

func (p *shareableContentPrefetch) start() {
	if !darwinAPI.cgPreflightScreen() {
		return
	}
	p.mu.Lock()
	if p.closed || p.inFlight != nil {
		p.mu.Unlock()
		return
	}
	if p.content != 0 && time.Since(p.fetchedAt) < shareableContentTTL {
		p.mu.Unlock()
		return
	}
	p.clearContentLocked()
	done := make(chan struct{})
	p.inFlight = done
	p.mu.Unlock()

	go func() {
		content, err := shareableContent(context.Background())
		p.mu.Lock()
		if err == nil && content != 0 {
			if p.closed {
				darwinAPI.cfRelease(content)
			} else {
				p.content = content
				p.fetchedAt = time.Now()
				p.expirySeq++
				seq := p.expirySeq
				p.expiryTimer = time.AfterFunc(shareableContentTTL, func() {
					p.mu.Lock()
					if p.expirySeq == seq {
						p.clearContentLocked()
					}
					p.mu.Unlock()
				})
			}
		}
		p.inFlight = nil
		close(done)
		p.mu.Unlock()
	}()
}

func (p *shareableContentPrefetch) acquire(ctx context.Context) (objc.ID, bool, error) {
	p.mu.Lock()
	if p.content != 0 && time.Since(p.fetchedAt) < shareableContentTTL {
		content := p.content
		p.content = 0
		p.fetchedAt = time.Time{}
		if p.expiryTimer != nil {
			p.expiryTimer.Stop()
			p.expiryTimer = nil
		}
		p.expirySeq++
		p.mu.Unlock()
		return content, true, nil
	}
	p.clearContentLocked()
	wait := p.inFlight
	p.mu.Unlock()

	if wait != nil {
		select {
		case <-wait:
		case <-ctx.Done():
			return 0, false, ErrCaptureCancelled
		}
		p.mu.Lock()
		if p.content != 0 && time.Since(p.fetchedAt) < shareableContentTTL {
			content := p.content
			p.content = 0
			p.fetchedAt = time.Time{}
			if p.expiryTimer != nil {
				p.expiryTimer.Stop()
				p.expiryTimer = nil
			}
			p.expirySeq++
			p.mu.Unlock()
			return content, true, nil
		}
		p.mu.Unlock()
	}

	content, err := shareableContent(ctx)
	return content, false, err
}

func (p *shareableContentPrefetch) close() {
	p.mu.Lock()
	p.closed = true
	p.clearContentLocked()
	p.mu.Unlock()
}

var (
	captureClassOnce sync.Once
	captureClassErr  error
	captureStreams   = struct {
		sync.Mutex
		tasks map[objc.ID]*streamCapture
	}{tasks: map[objc.ID]*streamCapture{}}
)

func (m *nativeMacOS) PrepareCapture(context.Context) {
	m.captureCache.start()
}

func (m *nativeMacOS) CaptureRegion(ctx context.Context, region Region) (Image, error) {
	if err := ctx.Err(); err != nil {
		return Image{}, ErrCaptureCancelled
	}
	if !darwinAPI.cgPreflightScreen() {
		return Image{}, ErrPermissionDenied
	}

	content, fromCache, err := m.captureCache.acquire(ctx)
	if err != nil {
		return Image{}, err
	}
	img, err := captureRegionWithContent(ctx, content, region)
	darwinAPI.cfRelease(content)
	if err == nil || !fromCache || ctx.Err() != nil {
		return img, err
	}

	// Retry once with a fresh shareable content snapshot if a prefetched snapshot became stale.
	fresh, err := shareableContent(ctx)
	if err != nil {
		return Image{}, err
	}
	defer darwinAPI.cfRelease(fresh)
	return captureRegionWithContent(ctx, fresh, region)
}

func captureRegionWithContent(ctx context.Context, content objc.ID, region Region) (Image, error) {
	display := findDisplay(content, region.DisplayID)
	if display == 0 {
		return Image{}, ErrCaptureFailed
	}
	excluded := ownWindows(content, int32(os.Getpid()))
	if excluded == 0 {
		return Image{}, ErrCaptureFailed
	}
	defer release(excluded)
	filter := send(
		send(class("SCContentFilter"), "alloc"),
		"initWithDisplay:excludingWindows:",
		display,
		excluded,
	)
	if filter == 0 {
		return Image{}, ErrCaptureFailed
	}
	defer release(filter)

	screenFrame, scale, ok := screenGeometry(region.DisplayID)
	if !ok {
		return Image{}, ErrCaptureFailed
	}
	geometry := captureGeometry(
		rect{
			x:      region.X,
			y:      region.Y,
			width:  region.Width,
			height: region.Height,
		},
		screenFrame,
		scale,
		region.MaxEdge,
	)
	configuration := streamConfiguration(geometry)
	if configuration == 0 {
		return Image{}, ErrCaptureFailed
	}
	defer release(configuration)

	screenshotClass := class("SCScreenshotManager")
	if screenshotClass != 0 && objc.Send[bool](
		screenshotClass,
		selRespondsToSelector,
		sel("captureImageWithFilter:configuration:completionHandler:"),
	) {
		imageID, err := captureImage(ctx, filter, configuration)
		if err != nil {
			return Image{}, err
		}
		defer darwinAPI.cgImageRelease(imageID)
		return encodeImage(imageID, geometry.captureScale)
	}
	return captureImageStream(ctx, filter, configuration, geometry.captureScale)
}

func shareableContent(ctx context.Context) (objc.ID, error) {
	type result struct {
		content objc.ID
		err     objc.ID
	}
	done := make(chan result, 1)
	var abandoned atomic.Bool
	block := objc.NewBlock(func(_ objc.Block, content, err objc.ID) {
		withPool(func() {
			if content != 0 {
				content = content.Send(selRetain)
			}
			if abandoned.Load() {
				if content != 0 {
					darwinAPI.cfRelease(content)
				}
				return
			}
			done <- result{content: content, err: err}
		})
	})
	defer block.Release()

	withPool(func() {
		send(
			class("SCShareableContent"),
			"getShareableContentExcludingDesktopWindows:onScreenWindowsOnly:completionHandler:",
			false,
			true,
			block,
		)
	})

	select {
	case <-ctx.Done():
		abandoned.Store(true)
		return 0, ErrCaptureCancelled
	case <-time.After(5 * time.Second):
		abandoned.Store(true)
		return 0, ErrCaptureFailed
	case result := <-done:
		if result.err != 0 || result.content == 0 {
			if result.content != 0 {
				darwinAPI.cfRelease(result.content)
			}
			return 0, ErrCaptureFailed
		}
		return result.content, nil
	}
}

func findDisplay(content objc.ID, displayID uint32) objc.ID {
	var display objc.ID
	withPool(func() {
		displays := send(content, "displays")
		count := objc.Send[uint64](displays, selCount)
		for index := uint64(0); index < count; index++ {
			candidate := send(displays, "objectAtIndex:", index)
			if objc.Send[uint32](candidate, sel("displayID")) == displayID {
				display = candidate
				return
			}
		}
	})
	return display
}

func ownWindows(content objc.ID, pid int32) objc.ID {
	var excluded objc.ID
	withPool(func() {
		excluded = send(class("NSMutableArray"), "new")
		windows := send(content, "windows")
		count := objc.Send[uint64](windows, selCount)
		for index := uint64(0); index < count; index++ {
			window := send(windows, "objectAtIndex:", index)
			application := send(window, "owningApplication")
			if application != 0 &&
				int32(objc.Send[int64](application, sel("processID"))) == pid {
				send(excluded, "addObject:", window)
			}
		}
	})
	return excluded
}

func screenGeometry(displayID uint32) (rect, float64, bool) {
	var (
		frame rect
		scale float64
		ok    bool
	)
	withPool(func() {
		screens := send(class("NSScreen"), "screens")
		count := objc.Send[uint64](screens, selCount)
		key := nsString("NSScreenNumber")
		for index := uint64(0); index < count; index++ {
			screen := send(screens, "objectAtIndex:", index)
			number := send(screen, "deviceDescription").Send(selObjectForKey, key)
			if number == 0 || objc.Send[uint32](number, selUnsignedIntValue) != displayID {
				continue
			}
			current := objc.Send[cgRect](screen, sel("frame"))
			frame = rect{
				x:      current.Origin.X,
				y:      current.Origin.Y,
				width:  current.Size.W,
				height: current.Size.H,
			}
			scale = objc.Send[float64](screen, sel("backingScaleFactor"))
			ok = true
			return
		}
	})
	return frame, scale, ok
}

func streamConfiguration(geometry CaptureGeometry) objc.ID {
	var configuration objc.ID
	withPool(func() {
		configuration = send(class("SCStreamConfiguration"), "new")
		send(configuration, "setSourceRect:", geometry.sourceRect.cg())
		send(configuration, "setWidth:", uint64(geometry.pixelWidth))
		send(configuration, "setHeight:", uint64(geometry.pixelHeight))
		send(configuration, "setPixelFormat:", cvPixelFormat32BGRA)
		send(configuration, "setShowsCursor:", false)
		send(configuration, "setCapturesAudio:", false)
		send(configuration, "setQueueDepth:", int64(1))
		send(configuration, "setScalesToFit:", geometry.captureScale < 1)
	})
	return configuration
}

func captureImage(ctx context.Context, filter, configuration objc.ID) (objc.ID, error) {
	type result struct {
		image objc.ID
		err   objc.ID
	}
	done := make(chan result, 1)
	var abandoned atomic.Bool
	block := objc.NewBlock(func(_ objc.Block, image, err objc.ID) {
		withPool(func() {
			if image != 0 {
				image = darwinAPI.cgImageRetain(image)
			}
			if abandoned.Load() {
				if image != 0 {
					darwinAPI.cgImageRelease(image)
				}
				return
			}
			done <- result{image: image, err: err}
		})
	})
	defer block.Release()

	withPool(func() {
		send(
			class("SCScreenshotManager"),
			"captureImageWithFilter:configuration:completionHandler:",
			filter,
			configuration,
			block,
		)
	})
	select {
	case <-ctx.Done():
		abandoned.Store(true)
		return 0, ErrCaptureCancelled
	case <-time.After(5 * time.Second):
		abandoned.Store(true)
		return 0, ErrCaptureFailed
	case result := <-done:
		if result.err != 0 || result.image == 0 {
			if result.image != 0 {
				darwinAPI.cgImageRelease(result.image)
			}
			return 0, ErrCaptureFailed
		}
		return result.image, nil
	}
}

type streamResult struct {
	image Image
	err   error
}

type streamCapture struct {
	ctx          context.Context
	stream       objc.ID
	delegate     objc.ID
	queue        objc.ID
	lifecycle    *captureLifecycle
	captureScale float64
	result       chan streamResult
	stopOnce     sync.Once
}

func captureImageStream(
	ctx context.Context,
	filter, configuration objc.ID,
	captureScale float64,
) (Image, error) {
	if err := registerCaptureClass(); err != nil {
		return Image{}, ErrCaptureFailed
	}

	queue := createDispatchQueue("local.glint.screen-capture")
	if queue == 0 {
		return Image{}, ErrCaptureFailed
	}
	delegate := send(class("GlintSCStreamOutput"), "new")
	stream := send(
		send(class("SCStream"), "alloc"),
		"initWithFilter:configuration:delegate:",
		filter,
		configuration,
		delegate,
	)
	if stream == 0 {
		release(delegate)
		darwinAPI.dispatchRelease(queue)
		return Image{}, ErrCaptureFailed
	}

	task := &streamCapture{
		ctx:          ctx,
		stream:       stream,
		delegate:     delegate,
		queue:        queue,
		lifecycle:    newCaptureLifecycle(),
		captureScale: captureScale,
		result:       make(chan streamResult, 1),
	}
	if !task.lifecycle.start() || !task.lifecycle.attachStream(uintptr(stream)) {
		release(stream)
		release(delegate)
		darwinAPI.dispatchRelease(queue)
		return Image{}, ErrCaptureCancelled
	}
	captureStreams.Lock()
	captureStreams.tasks[stream] = task
	captureStreams.Unlock()

	var addError objc.ID
	if !objc.Send[bool](
		stream,
		sel("addStreamOutput:type:sampleHandlerQueue:error:"),
		delegate,
		scStreamOutputScreen,
		queue,
		&addError,
	) {
		task.finish(Image{}, ErrCaptureFailed)
		return task.await()
	}

	started := objc.NewBlock(func(_ objc.Block, err objc.ID) {
		if err != 0 {
			task.finish(Image{}, ErrCaptureFailed)
		}
	})
	withPool(func() {
		send(stream, "startCaptureWithCompletionHandler:", started)
	})
	started.Release()

	select {
	case <-ctx.Done():
		task.finish(Image{}, ErrCaptureCancelled)
		return Image{}, ErrCaptureCancelled
	case <-time.After(5 * time.Second):
		task.finish(Image{}, ErrCaptureFailed)
		return Image{}, ErrCaptureFailed
	case result := <-task.result:
		return result.image, result.err
	}
}

func (t *streamCapture) await() (Image, error) {
	select {
	case <-t.ctx.Done():
		return Image{}, ErrCaptureCancelled
	case <-time.After(5 * time.Second):
		return Image{}, ErrCaptureFailed
	case result := <-t.result:
		return result.image, result.err
	}
}

func (t *streamCapture) finish(image Image, err error) {
	stream, ok := t.lifecycle.finish()
	if !ok {
		return
	}
	captureStreams.Lock()
	delete(captureStreams.tasks, t.stream)
	captureStreams.Unlock()
	if stream != 0 {
		go t.stop()
	}
	t.result <- streamResult{image: image, err: err}
}

func (t *streamCapture) stop() {
	t.stopOnce.Do(func() {
		stream := t.stream
		delegate := t.delegate
		queue := t.queue
		done := objc.NewBlock(func(_ objc.Block, _ objc.ID) {
			withPool(func() {
				release(stream)
				release(delegate)
				darwinAPI.dispatchRelease(queue)
			})
		})
		withPool(func() {
			send(stream, "stopCaptureWithCompletionHandler:", done)
		})
		done.Release()
	})
}

func registerCaptureClass() error {
	captureClassOnce.Do(func() {
		var protocols []*objc.Protocol
		if protocol := objc.GetProtocol("SCStreamOutput"); protocol != nil {
			protocols = append(protocols, protocol)
		}
		if protocol := objc.GetProtocol("SCStreamDelegate"); protocol != nil {
			protocols = append(protocols, protocol)
		}
		_, captureClassErr = objc.RegisterClass(
			"GlintSCStreamOutput",
			objc.GetClass("NSObject"),
			protocols,
			nil,
			[]objc.MethodDef{
				{Cmd: sel("stream:didOutputSampleBuffer:ofType:"), Fn: streamDidOutput},
				{Cmd: sel("stream:didStopWithError:"), Fn: streamDidStop},
			},
		)
	})
	return captureClassErr
}

func streamDidOutput(_ objc.ID, _ objc.SEL, stream, sampleBuffer objc.ID, outputType int64) {
	if outputType != scStreamOutputScreen {
		return
	}
	captureStreams.Lock()
	task := captureStreams.tasks[stream]
	captureStreams.Unlock()
	if task == nil {
		return
	}
	task.writeSample(sampleBuffer)
}

func streamDidStop(_ objc.ID, _ objc.SEL, stream, _ objc.ID) {
	captureStreams.Lock()
	task := captureStreams.tasks[stream]
	captureStreams.Unlock()
	if task != nil {
		task.finish(Image{}, ErrCaptureFailed)
	}
}

func (t *streamCapture) writeSample(sampleBuffer objc.ID) {
	if !darwinAPI.sampleBufferValid(sampleBuffer) ||
		!darwinAPI.sampleBufferReady(sampleBuffer) {
		return
	}
	attachments := darwinAPI.sampleBufferAttachments(sampleBuffer, false)
	if attachments == 0 {
		return
	}
	attachment := send(attachments, "objectAtIndex:", uint64(0))
	if attachment == 0 {
		return
	}
	status := attachment.Send(selObjectForKey, darwinAPI.streamFrameStatus)
	if status == 0 ||
		objc.Send[int64](status, selIntegerValue) != scFrameStatusComplete {
		return
	}
	pixelBuffer := darwinAPI.sampleBufferImageBuffer(sampleBuffer)
	if pixelBuffer == 0 || !t.lifecycle.beginEncoding() {
		return
	}

	var (
		image Image
		err   error
	)
	withPool(func() {
		image, err = encodePixelBuffer(pixelBuffer, t.captureScale)
	})
	if err != nil {
		t.finish(Image{}, ErrCaptureFailed)
		return
	}
	t.finish(image, nil)
}

func encodePixelBuffer(pixelBuffer objc.ID, captureScale float64) (Image, error) {
	source := send(class("CIImage"), "imageWithCVPixelBuffer:", pixelBuffer)
	if source == 0 {
		return Image{}, ErrCaptureFailed
	}
	extent := objc.Send[cgRect](source, sel("extent"))
	renderer := send(class("CIContext"), "contextWithOptions:", objc.ID(0))
	image := objc.Send[objc.ID](
		renderer,
		sel("createCGImage:fromRect:"),
		source,
		extent,
	)
	if image == 0 {
		return Image{}, ErrCaptureFailed
	}
	defer darwinAPI.cgImageRelease(image)
	return encodeImage(image, captureScale)
}

func encodeImage(image objc.ID, captureScale float64) (Image, error) {
	width := int(darwinAPI.cgImageWidth(image))
	height := int(darwinAPI.cgImageHeight(image))
	if width <= 0 || height <= 0 {
		return Image{}, ErrCaptureFailed
	}

	data := darwinAPI.cfDataCreate(objc.ID(0), 0)
	if data == 0 {
		return Image{}, ErrCaptureFailed
	}
	defer darwinAPI.cfRelease(data)

	destination := darwinAPI.imageDestinationCreate(
		data,
		nsString("public.png"),
		1,
		objc.ID(0),
	)
	if destination == 0 {
		return Image{}, ErrCaptureFailed
	}
	defer darwinAPI.cfRelease(destination)
	darwinAPI.imageDestinationAdd(destination, image, objc.ID(0))
	if !darwinAPI.imageDestinationFinish(destination) {
		return Image{}, ErrCaptureFailed
	}

	length := darwinAPI.cfDataLength(data)
	bytes := darwinAPI.cfDataBytes(data)
	if length <= 0 || bytes == nil {
		return Image{}, ErrCaptureFailed
	}
	png := append([]byte(nil), unsafe.Slice((*byte)(bytes), int(length))...)
	return Image{
		PNG:          png,
		Width:        width,
		Height:       height,
		CaptureScale: captureScale,
	}, nil
}
