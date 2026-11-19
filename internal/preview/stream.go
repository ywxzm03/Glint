package preview

import (
	"math"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	streamWordFade             = 150 * time.Millisecond
	streamBurstTime            = 100 * time.Millisecond
	streamMaxStagger           = 30 * time.Millisecond
	activityDotCount           = 2
	activityDotStagger         = 220 * time.Millisecond
	activityDotPeriod          = 880 * time.Millisecond
	activityDotPulse           = 520 * time.Millisecond
	activityDotSize    float32 = 7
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
	target string
	parts  []revealPart
}

func NewStreamingText() *StreamingText {
	return &StreamingText{}
}

func (s *StreamingText) Target() string {
	return s.target
}

func (s *StreamingText) SetTarget(target string, now time.Time) {
	if target == s.target {
		return
	}
	if target == "" || s.target == "" || !strings.HasPrefix(target, s.target) {
		s.target = target
		s.parts = scheduleRevealParts(splitRevealParts(target), now)
		return
	}

	oldTarget := s.target
	suffix := target[len(oldTarget):]
	s.target = target
	lastPartActive := len(s.parts) > 0 && now.Before(s.parts[len(s.parts)-1].start.Add(streamWordFade))
	if lastPartActive && endsInsideLatinWord(oldTarget) {
		firstBoundary := firstWordBoundary(suffix)
		s.parts[len(s.parts)-1].text += suffix[:firstBoundary]
		suffix = suffix[firstBoundary:]
	}
	s.parts = append(s.parts, scheduleRevealParts(splitRevealParts(suffix), now)...)
}

func (s *StreamingText) VisibleText(now time.Time) string {
	var text strings.Builder
	for _, part := range s.parts {
		if part.start.After(now) {
			break
		}
		text.WriteString(part.text)
	}
	return text.String()
}

func (s *StreamingText) Reveal(now time.Time) []RevealSpan {
	spans := make([]RevealSpan, 0, len(s.parts))
	for _, part := range s.parts {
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

func activityDotAlpha(now time.Time, index int) float32 {
	_, pulse := activityDotPhase(now, index)
	eased := 1 - (1-pulse)*(1-pulse)*(1-pulse)
	return float32(0.2 + 0.8*eased)
}

func activityDotPhase(now time.Time, index int) (progress, pulse float64) {
	offset := (now.UnixNano() - int64(time.Duration(index)*activityDotStagger)) %
		int64(activityDotPeriod)
	if offset < 0 {
		offset += int64(activityDotPeriod)
	}
	progress = min(float64(offset)/float64(activityDotPulse), 1)
	return progress, 1 - progress
}

func activityDotMotion(now time.Time, index int) (pulse, lift, scale float32) {
	progress, phase := activityDotPhase(now, index)
	pulse = float32(1 - (1-phase)*(1-phase)*(1-phase))
	settle := float32(1 - progress)
	rebound := float32(math.Sin(2*math.Pi*progress)) * settle
	lift = -3 * pulse
	scale = 0.82 + 0.32*pulse + 0.1*rebound
	return pulse, lift, scale
}

func absFloat64(value float64) float64 {
	if value < 0 {
		return -value
	}
	return value
}
