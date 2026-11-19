package preview

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	streamWordFade   = 150 * time.Millisecond
	streamBurstTime  = 100 * time.Millisecond
	streamMaxStagger = 30 * time.Millisecond
	windowAnimTime   = 250 * time.Millisecond
)

type RevealSpan struct {
	Text  string
	Alpha float32
}

type revealPart struct {
	text  string
	start time.Time
}

// StreamingText keeps the provider target and gives each newly arrived word
// its own fade window. Old words stay visible while later words arrive.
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

// revealCurve is the cubic fade found in Bob's StreamingTextView.
func revealCurve(progress float64) float64 {
	inverse := 1 - progress
	return progress*progress*progress +
		3*progress*progress*inverse +
		0.3*progress*inverse*inverse
}

// WindowHeightAnimator follows a moving target over the same 250 ms interval
// Bob uses for its height constraint. Retargeting starts from the current value.
type WindowHeightAnimator struct {
	current float64
	from    float64
	target  float64
	started time.Time
}

func NewWindowHeightAnimator(height int, now time.Time) *WindowHeightAnimator {
	value := float64(height)
	return &WindowHeightAnimator{
		current: value,
		from:    value,
		target:  value,
		started: now,
	}
}

func (a *WindowHeightAnimator) Current() float64 {
	return a.current
}

func (a *WindowHeightAnimator) SetTarget(height int, now time.Time) {
	value := float64(height)
	if value == a.target {
		return
	}
	a.Advance(now)
	a.from = a.current
	a.target = value
	a.started = now
}

func (a *WindowHeightAnimator) Advance(now time.Time) {
	if a.started.IsZero() || a.current == a.target {
		return
	}
	progress := float64(now.Sub(a.started)) / float64(windowAnimTime)
	progress = max(0, min(1, progress))
	inverse := 1 - progress
	eased := 1 - inverse*inverse*inverse
	a.current = a.from + (a.target-a.from)*eased
	if progress == 1 {
		a.current = a.target
	}
}

func (a *WindowHeightAnimator) Settled() bool {
	return a.current == a.target
}
