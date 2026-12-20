package preview

import (
	"time"

	"github.com/egoist/mygo/ui"
)

const scrollIndicatorLifetime = 700 * time.Millisecond

type scrollActivity struct {
	last time.Time
}

func (s *scrollActivity) Touch(at time.Time) {
	s.last = at
}

func (s *scrollActivity) VisibleAt(now time.Time) bool {
	return !s.last.IsZero() && now.Sub(s.last) < scrollIndicatorLifetime
}

// Keep the indicator visible for at least one painted frame.
func showScrollIndicator(element ui.Element, d design, activity *scrollActivity) func() {
	c := ui.Current()
	element.ScrollbarStyle(translationScrollbarStyle(d)).Scrollbars(false)
	pending := false
	frames := ui.OnFrame(func(frame ui.Frame) bool {
		if pending {
			activity.Touch(frame.Now)
			pending = false
		}
		visible := activity.VisibleAt(frame.Now)
		element.Scrollbars(visible)
		return visible
	})
	return func() {
		activity.Touch(c.Now())
		pending = true
		element.Scrollbars(true)
		frames.Start()
	}
}
