package preview

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

type speechPlayback struct {
	key     string
	request uint64
	playing bool
	failed  bool
}

func (m *Model) resetSpeech() {
	m.speechView.Set(speechPlayback{request: m.speechView.Peek().request + 1})
}

func (m *Model) resetTranslationSpeech() {
	if m.speechView.Peek().key != ocrSpeakKey {
		m.resetSpeech()
	}
}

func (m *Model) playSpeech(key, text, language string) {
	request := m.speechView.Peek().request + 1
	m.speechView.Set(speechPlayback{key: key, request: request})
	post := ui.Current().Post
	m.OnSpeak(text, language, func() {
		post(func() {
			if m.speechView.Peek().request == request {
				m.speechView.Set(speechPlayback{key: key, request: request, playing: true})
			}
		})
	}, func(err error) {
		post(func() {
			if m.speechView.Peek().request == request {
				m.speechView.Set(speechPlayback{key: key, request: request + 1, failed: err != nil})
			}
		})
	})
}

func drawSpeakingIcon(p *ui.Painter, r ui.Rect, d design) {
	const period = 1050 * time.Millisecond
	inner, outer := float32(1), float32(1)
	if !p.Preferences().ReduceMotion {
		phase := float64(p.Now().UnixNano()%int64(period)) / float64(period) * 2 * math.Pi
		inner = 0.74 + 0.26*float32(math.Cos(phase))
		outer = 0.74 + 0.26*float32(math.Cos(phase-1.6))
		p.AnimationFrameRate(30)
	}
	ink := d.actionIcon
	body, waveInner, waveOuter := iconSpeakerBody, iconSpeakerWaveInner, iconSpeakerWaveOuter
	if !d.dark {
		body, waveInner, waveOuter = iconSpeakerBodyStrong, iconSpeakerWaveInnerStrong, iconSpeakerWaveOuterStrong
	} else {
		ink = d.accent.Mix(d.text, 0.37)
	}
	p.Icon(body, r, ink)
	p.Icon(waveInner, r, ink.Alpha(inner))
	p.Icon(waveOuter, r, ink.Alpha(outer))
}
