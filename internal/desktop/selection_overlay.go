package desktop

import (
	"context"
	"errors"
	"strconv"
	"sync"

	"glint/internal/domain"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

var ErrSelectionCancelled = errors.New("selection cancelled")

type selectionState struct {
	dragging bool
	start    mygo.Point
	end      mygo.Point
	display  mygo.Display
	content  mygo.Rectangle
}

type selectionRequest struct {
	id      uint64
	display mygo.Display
	result  chan selectionResult
	cancel  context.CancelFunc
}

type selectionResult struct {
	region domain.Region
	err    error
}

// SelectionOverlay presents one display-sized native region selector.
type SelectionOverlay struct {
	window  *mygo.Window
	present func(*mygo.Window)

	mu      sync.Mutex
	nextID  uint64
	request *selectionRequest
	state   selectionState
}

func NewSelectionOverlay(present func(*mygo.Window)) *SelectionOverlay {
	return &SelectionOverlay{present: present}
}

// Create initializes the reusable native selection panel.
func (o *SelectionOverlay) Create() {
	o.window = mygo.NewWindow(mygo.WindowOptions{
		Title:             "Glint 截图",
		Hidden:            true,
		Frameless:         true,
		Transparent:       true,
		BackgroundColor:   "transparent",
		Panel:             true,
		AlwaysOnTop:       true,
		DisableResize:     true,
		DisableMove:       true,
		DisableMinimize:   true,
		DisableMaximize:   true,
		DisableFullScreen: true,
		DisableShadow:     true,
		Content:           ui.View(o.view),
	})
	o.window.OnClose(func(e *mygo.CloseEvent) {
		e.PreventDefault()
		o.finish(selectionResult{err: ErrSelectionCancelled})
	})
}

// SelectRegion displays the selector on the display under the pointer.
func (o *SelectionOverlay) SelectRegion(ctx context.Context) (domain.Region, error) {
	display := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint())
	if display.Bounds.Width <= 0 || display.Bounds.Height <= 0 {
		return domain.Region{}, errors.New("no display available")
	}

	requestCtx, cancel := context.WithCancel(ctx)
	result := make(chan selectionResult, 1)

	o.mu.Lock()
	if o.request != nil {
		o.request.cancel()
	}
	o.nextID++
	req := &selectionRequest{
		id:      o.nextID,
		display: display,
		result:  result,
		cancel:  cancel,
	}
	o.request = req
	o.state = selectionState{display: display}
	o.mu.Unlock()

	o.window.SetContentBounds(display.Bounds)
	o.window.Update(func() {})
	o.present(o.window)
	content := o.window.ContentBounds()

	o.mu.Lock()
	if o.request == req {
		o.state.content = content
	}
	o.mu.Unlock()

	stop := context.AfterFunc(requestCtx, func() {
		o.cancelRequest(req.id)
	})
	defer stop()

	select {
	case outcome := <-result:
		cancel()
		return outcome.region, outcome.err
	case <-requestCtx.Done():
		o.cancelRequest(req.id)
		return domain.Region{}, requestCtx.Err()
	}
}

func (o *SelectionOverlay) view(c *ui.Context) {
	c.SetTheme(ui.DarkTheme())
	c.Root().Background(ui.Transparent)

	o.mu.Lock()
	state := o.state
	o.mu.Unlock()

	if c.Shortcut(0, ui.KeyEscape) {
		o.finish(selectionResult{err: ErrSelectionCancelled})
		return
	}

	box := ui.Box(c).Fill().Cursor(ui.CursorCrosshair).
		HandleInput(func(ev ui.InputEvent) bool {
			switch ev.Kind {
			case ui.InputPointerDown:
				o.pointerDown(ev.X, ev.Y)
				return true
			case ui.InputPointerMove:
				o.pointerMove(ev.X, ev.Y)
				return true
			case ui.InputPointerUp:
				if ev.Canceled {
					o.finish(selectionResult{err: ErrSelectionCancelled})
				} else {
					o.pointerUp(ev.X, ev.Y)
				}
				return true
			default:
				return false
			}
		})

	box.Draw(func(p *ui.Painter, r ui.Rect) {
		if !state.dragging {
			p.Fill(r, ui.RGBA(0, 0, 0, 0.18), 0)
			return
		}
		region := normalizeDrag(state.start, state.end, mygo.Rectangle{
			X:      0,
			Y:      0,
			Width:  state.display.Bounds.Width,
			Height: state.display.Bounds.Height,
		})
		x := float32(region.X)
		y := float32(region.Y)
		w := float32(region.Width)
		h := float32(region.Height)
		mask := ui.RGBA(0, 0, 0, 0.42)
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: y}, mask, 0)
		p.Fill(ui.Rect{X: r.X, Y: y, W: x, H: h}, mask, 0)
		p.Fill(ui.Rect{X: x + w, Y: y, W: r.W - x - w, H: h}, mask, 0)
		p.Fill(ui.Rect{X: r.X, Y: y + h, W: r.W, H: r.H - y - h}, mask, 0)
		p.Stroke(ui.Rect{X: x, Y: y, W: w, H: h}, ui.RGBA(255, 255, 255, 0.94), 1, 1)
	})
}

func (o *SelectionOverlay) pointerDown(x, y float32) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.request == nil {
		return
	}
	point := mygo.Point{X: int(x), Y: int(y)}
	o.state.dragging = true
	o.state.start = point
	o.state.end = point
}

func (o *SelectionOverlay) pointerMove(x, y float32) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if !o.state.dragging {
		return
	}
	o.state.end = mygo.Point{X: int(x), Y: int(y)}
}

func (o *SelectionOverlay) pointerUp(x, y float32) {
	o.mu.Lock()
	if !o.state.dragging || o.request == nil {
		o.mu.Unlock()
		return
	}
	o.state.end = mygo.Point{X: int(x), Y: int(y)}
	state := o.state
	req := o.request
	o.mu.Unlock()

	bounds := state.display.Bounds
	local := normalizeDrag(state.start, state.end, mygo.Rectangle{
		X:      0,
		Y:      0,
		Width:  bounds.Width,
		Height: bounds.Height,
	})
	if local.Width <= 1 || local.Height <= 1 {
		o.finishFor(req.id, selectionResult{err: errors.New("selected region is empty")})
		return
	}
	content := state.content
	if content.Width <= 0 || content.Height <= 0 {
		content = state.display.Bounds
	}
	local = selectionRegion(state.display.Bounds, content, state.start, state.end)
	o.finishFor(req.id, selectionResult{region: domain.Region{
		DisplayID: strconv.FormatInt(state.display.ID, 10),
		X:         float64(local.X),
		Y:         float64(local.Y),
		Width:     float64(local.Width),
		Height:    float64(local.Height),
	}})
}

func selectionRegion(
	display mygo.Rectangle,
	content mygo.Rectangle,
	start mygo.Point,
	end mygo.Point,
) mygo.Rectangle {
	local := normalizeDrag(start, end, mygo.Rectangle{
		X:      0,
		Y:      0,
		Width:  content.Width,
		Height: content.Height,
	})
	local.X += content.X - display.X
	local.Y += content.Y - display.Y
	local.X = max(0, min(local.X, display.Width))
	local.Y = max(0, min(local.Y, display.Height))
	local.Width = min(local.Width, display.Width-local.X)
	local.Height = min(local.Height, display.Height-local.Y)
	return local
}

func (o *SelectionOverlay) cancelRequest(id uint64) {
	o.mu.Lock()
	if o.request == nil || o.request.id != id {
		o.mu.Unlock()
		return
	}
	o.mu.Unlock()
	o.finishFor(id, selectionResult{err: ErrSelectionCancelled})
}

func (o *SelectionOverlay) finish(result selectionResult) {
	o.mu.Lock()
	if o.request == nil {
		o.mu.Unlock()
		return
	}
	id := o.request.id
	o.mu.Unlock()
	o.finishFor(id, result)
}

func (o *SelectionOverlay) finishFor(id uint64, result selectionResult) {
	o.mu.Lock()
	if o.request == nil || o.request.id != id {
		o.mu.Unlock()
		return
	}
	req := o.request
	o.request = nil
	o.state.dragging = false
	o.mu.Unlock()

	o.window.Hide()
	req.result <- result
}
