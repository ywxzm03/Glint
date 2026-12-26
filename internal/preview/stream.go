package preview

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	streamWordFade               = 150 * time.Millisecond
	streamBurstTime              = 100 * time.Millisecond
	streamMaxStagger             = 30 * time.Millisecond
	activityDotCount             = 5
	activityDotPeriod            = 960 * time.Millisecond
	activityDotWaveWidth         = 2.0
	activityDotSize      float32 = 5
)

type RevealSpan struct {
	Text  string
	Alpha float32
}

type revealPart struct {
	text  string
	start time.Time
}

type StreamingText struct {
	target        strings.Builder
	parts         []revealPart
	settledPrefix strings.Builder
	settledCount  int
	visibleCache  string
	visibleCount  int
}

func NewStreamingText() *StreamingText {
	return &StreamingText{}
}

func (s *StreamingText) SetTarget(target string, now time.Time) {
	current := s.target.String()
	if target == current {
		return
	}
	if target == "" || current == "" || !strings.HasPrefix(target, current) {
		s.target.Reset()
		s.target.WriteString(target)
		s.parts = scheduleRevealParts(splitRevealParts(target), now)
		s.settledPrefix.Reset()
		s.settledCount = 0
		s.visibleCache = ""
		s.visibleCount = -1
		return
	}
	s.appendTarget(target[len(current):], current, now)
}

func (s *StreamingText) AppendTarget(target string, now time.Time) {
	if target == "" {
		return
	}
	s.appendTarget(target, s.target.String(), now)
}

func (s *StreamingText) appendTarget(suffix, current string, now time.Time) {
	s.target.WriteString(suffix)
	lastPartActive := len(s.parts) > s.settledCount && now.Before(s.parts[len(s.parts)-1].start.Add(streamWordFade))
	if lastPartActive && endsInsideLatinWord(current) {
		firstBoundary := firstWordBoundary(suffix)
		s.parts[len(s.parts)-1].text += suffix[:firstBoundary]
		suffix = suffix[firstBoundary:]
		s.visibleCount = -1
	}
	s.parts = append(s.parts, scheduleRevealParts(splitRevealParts(suffix), now)...)
}

func (s *StreamingText) advanceSettled(now time.Time) {
	for s.settledCount < len(s.parts) && !now.Before(s.parts[s.settledCount].start.Add(streamWordFade)) {
		s.settledPrefix.WriteString(s.parts[s.settledCount].text)
		s.settledCount++
	}
	if s.settledCount > 0 && s.settledCount == len(s.parts) {
		s.parts = nil
		s.settledCount = 0
		s.visibleCache = s.settledPrefix.String()
		s.visibleCount = 0
	}
}

func (s *StreamingText) VisibleText(now time.Time) string {
	s.advanceSettled(now)
	n := s.settledCount
	for n < len(s.parts) && !s.parts[n].start.After(now) {
		n++
	}
	if n == s.visibleCount {
		return s.visibleCache
	}
	if n == s.settledCount {
		s.visibleCache = s.settledPrefix.String()
		s.visibleCount = n
		return s.visibleCache
	}
	var text strings.Builder
	text.WriteString(s.settledPrefix.String())
	for i := s.settledCount; i < n; i++ {
		text.WriteString(s.parts[i].text)
	}
	s.visibleCache = text.String()
	s.visibleCount = n
	return s.visibleCache
}

func (s *StreamingText) Reveal(now time.Time) []RevealSpan {
	s.advanceSettled(now)
	extra := 0
	if s.settledPrefix.Len() > 0 {
		extra = 1
	}
	spans := make([]RevealSpan, 0, extra+len(s.parts)-s.settledCount)
	if extra == 1 {
		spans = append(spans, RevealSpan{
			Text:  s.settledPrefix.String(),
			Alpha: 1,
		})
	}
	for i := s.settledCount; i < len(s.parts); i++ {
		part := s.parts[i]
		if part.start.After(now) {
			break
		}
		progress := float64(now.Sub(part.start)) / float64(streamWordFade)
		progress = max(0, min(1, progress))
		spans = append(spans, RevealSpan{
			Text:  part.text,
			Alpha: float32(revealCurve(progress)),
		})
	}
	return spans
}

func (s *StreamingText) Settled(now time.Time) bool {
	if len(s.parts) == 0 {
		return true
	}
	return !now.Before(s.parts[len(s.parts)-1].start.Add(streamWordFade))
}

func scheduleRevealParts(parts []string, now time.Time) []revealPart {
	if len(parts) == 0 {
		return nil
	}
	stagger := streamMaxStagger
	if len(parts) > 1 {
		stagger = min(stagger, streamBurstTime/time.Duration(len(parts)-1))
	}
	scheduled := make([]revealPart, len(parts))
	for index, part := range parts {
		scheduled[index] = revealPart{
			text:  part,
			start: now.Add(time.Duration(index) * stagger),
		}
	}
	return scheduled
}

func splitRevealParts(text string) []string {
	if text == "" {
		return nil
	}
	var parts []string
	for len(text) > 0 {
		r, size := utf8.DecodeRuneInString(text)
		switch {
		case isLatinWordRune(r):
			end := size
			for end < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if !isLatinWordRune(next) {
					break
				}
				end += nextSize
			}
			parts = append(parts, text[:end])
			text = text[end:]
		case isCJKWordRune(r):
			end := size
			runes := 1
			for end < len(text) && runes < 3 {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if !isCJKWordRune(next) {
					break
				}
				end += nextSize
				runes++
			}
			parts = append(parts, text[:end])
			text = text[end:]
		default:
			end := size
			for end < len(text) {
				next, nextSize := utf8.DecodeRuneInString(text[end:])
				if isLatinWordRune(next) || isCJKWordRune(next) {
					break
				}
				end += nextSize
			}
			parts = append(parts, text[:end])
			text = text[end:]
		}
	}
	return parts
}

func firstWordBoundary(text string) int {
	for index := 0; index < len(text); {
		r, size := utf8.DecodeRuneInString(text[index:])
		if !isLatinWordRune(r) {
			return index
		}
		index += size
	}
	return len(text)
}

func endsInsideLatinWord(text string) bool {
	if text == "" {
		return false
	}
	r, _ := utf8.DecodeLastRuneInString(text)
	return isLatinWordRune(r)
}

func isLatinWordRune(r rune) bool {
	return unicode.IsLetter(r) && !isCJKWordRune(r) || unicode.IsDigit(r) || r == '_'
}

func isCJKWordRune(r rune) bool {
	return unicode.Is(unicode.Han, r) || unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) || unicode.Is(unicode.Hangul, r)
}

func revealCurve(progress float64) float64 {
	inverse := 1 - progress
	return progress*progress*progress +
		3*progress*progress*inverse +
		0.3*progress*inverse*inverse
}

type WindowHeightAnimator struct {
	current  float64
	velocity float64
	target   float64
	last     time.Time
}

func NewWindowHeightAnimator(height int, now time.Time) *WindowHeightAnimator {
	value := float64(height)
	return &WindowHeightAnimator{
		current: value,
		target:  value,
		last:    now,
	}
}

func (a *WindowHeightAnimator) Current() float64 {
	return a.current
}

func (a *WindowHeightAnimator) SetTarget(height int, now time.Time) {
	value := float64(height)
	a.Advance(now)
	if value == a.target {
		return
	}
	a.target = value
}

func (a *WindowHeightAnimator) Advance(now time.Time) {
	elapsed := min(now.Sub(a.last).Seconds(), 0.1)
	a.last = now
	if elapsed <= 0 || a.current == a.target && absFloat64(a.velocity) < 0.01 {
		return
	}
	const (
		stiffness = 520.0
		damping   = 31.0
		step      = 1.0 / 240.0
	)
	for elapsed > 0 {
		delta := min(elapsed, step)
		acceleration := (a.target-a.current)*stiffness - a.velocity*damping
		a.velocity += acceleration * delta
		a.current += a.velocity * delta
		elapsed -= delta
	}
	if absFloat64(a.target-a.current) < 0.05 && absFloat64(a.velocity) < 0.1 {
		a.current = a.target
		a.velocity = 0
	}
}

func (a *WindowHeightAnimator) Settled() bool {
	return a.current == a.target
}

func activityDotMotion(now time.Time, index int) (alpha, scale float32) {
	offset := now.UnixNano() % int64(activityDotPeriod)
	if offset < 0 {
		offset += int64(activityDotPeriod)
	}
	head := float64(offset) / float64(activityDotPeriod) * float64(activityDotCount-1)
	distance := absFloat64(float64(index) - head)
	pulse := 0.0
	if distance < activityDotWaveWidth {
		pulse = 0.5 + 0.5*math.Cos(math.Pi*distance/activityDotWaveWidth)
	}
	alpha = float32(0.18 + 0.82*pulse)
	scale = float32(0.55 + 0.75*pulse)
	return alpha, scale
}

func absFloat64(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}
