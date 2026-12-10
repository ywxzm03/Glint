package desktop

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"

	"glint/internal/domain"
	"glint/internal/i18n"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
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
	repaint *ui.Signal[uint64]

	mu      sync.Mutex
	nextID  uint64
	request *selectionRequest
	state   selectionState
}

func NewSelectionOverlay(present func(*mygo.Window)) *SelectionOverlay {
	return &SelectionOverlay{present: present, repaint: ui.NewSignal(uint64(0))}
}

// Create initializes the reusable native selection panel.
func (o *SelectionOverlay) Create() {
	o.window = mygo.NewWindow(mygo.WindowOptions{
		Title:             i18n.Current().OverlayTitle,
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
	o.window.Update(func() { o.repaint.Update(func(revision uint64) uint64 { return revision + 1 }) })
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

func (o *SelectionOverlay) view() {
	c := ui.Current()
	c.SetTheme(ui.DarkTheme())
	c.Root().Style(s.Background(s.Transparent))

	ui.Shortcut(0, ui.KeyEscape, func() {
		o.finish(selectionResult{err: ErrSelectionCancelled})
	})
	box := ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Cursor(s.CursorCrosshair))
	box.OnPointer(func(ev ui.PointerEvent) {
		if ev.Button == 1 && ev.Kind == ui.PointerPress {
			o.finish(selectionResult{err: ErrSelectionCancelled})
			return
		}
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			o.pointerDown(ev.X, ev.Y)
		case ui.PointerMove:
			o.pointerMove(ev.X, ev.Y)
		case ui.PointerRelease:
			o.pointerUp(ev.X, ev.Y)
		case ui.PointerCancel:
			o.finish(selectionResult{err: ErrSelectionCancelled})
		}
		box.Repaint()
	})
	ui.Watch(o.repaint.Get, func(uint64, uint64) { box.Repaint() })
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		o.mu.Lock()
		state := o.state
		o.mu.Unlock()
		if !state.dragging {
			p.Fill(r, s.RGBA(0, 0, 0, 0.16), 0)
			drawSelectionHint(p, r)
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
		mask := s.RGBA(0, 0, 0, 0.44)
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: y}, mask, 0)
		p.Fill(ui.Rect{X: r.X, Y: y, W: x, H: h}, mask, 0)
		p.Fill(ui.Rect{X: x + w, Y: y, W: r.W - x - w, H: h}, mask, 0)
		p.Fill(ui.Rect{X: r.X, Y: y + h, W: r.W, H: r.H - y - h}, mask, 0)

		sel := ui.Rect{X: x, Y: y, W: w, H: h}
		// Dual-contrast frame stays crisp over both bright and dark content.
		p.Border(ui.Rect{X: x - 1, Y: y - 1, W: w + 2, H: h + 2}, s.RGBA(0, 0, 0, 0.45), 1, 2)
		p.Border(sel, s.RGBA(255, 255, 255, 0.94), 1, 1)
		drawSelectionCorners(p, sel)
		if region.Width > 1 && region.Height > 1 {
			drawSelectionBadge(p, r, sel, fmt.Sprintf("%d × %d", region.Width, region.Height))
		}
	})
}

func drawSelectionHint(p *ui.Painter, r ui.Rect) {
	text := i18n.Current().OverlayHint
	layout := p.ShapeText(text, s.Of(s.FontSize(12), s.FontWeight(500)), 0)
	tw, th := layout.Width, layout.Height
	pw := tw + 24
	ph := th + 12
	pill := ui.Rect{
		X: r.X + (r.W-pw)/2,
		Y: r.Y + 32,
		W: pw,
		H: ph,
	}
	p.Shadow(pill, ph/2, 0, 6, 18, 0, s.RGBA(0, 0, 0, 0.35))
	p.Fill(pill, s.RGBA(17, 18, 21, 0.86), ph/2)
	p.Border(pill, s.RGBA(255, 255, 255, 0.14), 1, ph/2)
	p.RichText(pill.X+12, pill.Y+(ph-th)/2, 0, ui.Span{
		Text: text,
		Style: s.Of(s.FontSize(12),
			s.FontWeight(500),
			s.TextColor(s.RGBA(243, 244, 246, 0.95))),
	})
}

func drawSelectionCorners(p *ui.Painter, sel ui.Rect) {
	if sel.W < 24 || sel.H < 24 {
		return
	}
	const arm float32 = 9
	const thickness float32 = 2
	ink := s.RGBA(255, 255, 255, 0.98)
	// Top-left
	p.Fill(ui.Rect{X: sel.X, Y: sel.Y, W: arm, H: thickness}, ink, 1)
	p.Fill(ui.Rect{X: sel.X, Y: sel.Y, W: thickness, H: arm}, ink, 1)
	// Top-right
	p.Fill(ui.Rect{X: sel.X + sel.W - arm, Y: sel.Y, W: arm, H: thickness}, ink, 1)
	p.Fill(ui.Rect{X: sel.X + sel.W - thickness, Y: sel.Y, W: thickness, H: arm}, ink, 1)
	// Bottom-left
	p.Fill(ui.Rect{X: sel.X, Y: sel.Y + sel.H - thickness, W: arm, H: thickness}, ink, 1)
	p.Fill(ui.Rect{X: sel.X, Y: sel.Y + sel.H - arm, W: thickness, H: arm}, ink, 1)
	// Bottom-right
	p.Fill(ui.Rect{X: sel.X + sel.W - arm, Y: sel.Y + sel.H - thickness, W: arm, H: thickness}, ink, 1)
	p.Fill(ui.Rect{X: sel.X + sel.W - thickness, Y: sel.Y + sel.H - arm, W: thickness, H: arm}, ink, 1)
}

func drawSelectionBadge(p *ui.Painter, viewport, sel ui.Rect, label string) {
	layout := p.ShapeText(label, s.Of(s.FontSize(11), s.FontWeight(600)), 0)
	tw, th := layout.Width, layout.Height
	pw := tw + 16
	ph := th + 8
	bx := sel.X
	if bx+pw > viewport.X+viewport.W-8 {
		bx = viewport.X + viewport.W - pw - 8
	}
	bx = max(viewport.X+8, bx)
	by := sel.Y - ph - 8
	if by < viewport.Y+8 {
		by = sel.Y + 8
	}
	badge := ui.Rect{X: bx, Y: by, W: pw, H: ph}
	p.Shadow(badge, 6, 0, 4, 12, 0, s.RGBA(0, 0, 0, 0.35))
	p.Fill(badge, s.RGBA(17, 18, 21, 0.88), 6)
	p.Border(badge, s.RGBA(255, 255, 255, 0.14), 1, 6)
	p.RichText(badge.X+8, badge.Y+(ph-th)/2, 0, ui.Span{
		Text: label,
		Style: s.Of(s.FontSize(11),
			s.FontWeight(600),
			s.TextColor(s.RGBA(243, 244, 246, 0.96))),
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
