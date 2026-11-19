package preview

import "time"

const scrollIndicatorLifetime = 100 * time.Millisecond

type scrollActivity struct {
	last time.Time
}

func (s *scrollActivity) Touch(at time.Time) {
	s.last = at
}

func (s *scrollActivity) VisibleAt(now time.Time) bool {
	return !s.last.IsZero() && now.Sub(s.last) < scrollIndicatorLifetime
}
