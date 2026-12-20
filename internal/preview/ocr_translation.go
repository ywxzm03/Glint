package preview

import (
	"cmp"
	"strings"

	"glint/internal/domain"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type ocrTranslationState struct {
	target  string
	text    string
	message string
	loading bool
	showing bool
}

func (m *Model) resetOCRTranslation() {
	m.ocrTranslationRequest++
	if m.ocrTranslationCancel != nil {
		m.ocrTranslationCancel()
		m.ocrTranslationCancel = nil
	}
	target := cmp.Or(m.ocrTranslation.Peek().target, m.Config.DefaultTarget, "zh-Hans")
	if target == automaticLanguage {
		target = "zh-Hans"
	}
	m.ocrTranslation.Set(ocrTranslationState{target: target})
}

func (m *Model) displayedOCRTranslation() string {
	state := m.ocrTranslation.Get()
	if state.showing {
		return state.text
	}
	return ""
}

func (m *Model) selectOCRTarget(target string) {
	state := m.ocrTranslation.Peek()
	if state.target == target {
		return
	}
	m.resetOCRTranslation()
	m.ocrTranslation.Set(ocrTranslationState{target: target})
	if state.loading || state.text != "" || state.message != "" {
		m.translateOCR()
	}
}

func (m *Model) translateOCR() {
	text := strings.TrimSpace(m.ocrResultText)
	if text == "" || m.OnOCRTranslate == nil {
		return
	}
	m.resetOCRTranslation()
	state := m.ocrTranslation.Peek()
	if _, ok := m.Config.OCRTranslationService(); !ok {
		state.message = m.messages().OCRTranslationServiceRequired
		m.ocrTranslation.Set(state)
		return
	}
	state.loading = true
	m.ocrTranslation.Set(state)
	request := m.ocrTranslationRequest
	cancel := m.OnOCRTranslate(domain.TranslateRequest{
		Text: text, Source: automaticLanguage, Target: state.target,
	}, func(translated string, err error) {
		if m.ocrTranslationRequest != request {
			return
		}
		m.ocrTranslationCancel = nil
		state.loading = false
		if err != nil {
			state.message = m.messages().OCRTranslationFailed
		} else {
			state.text = translated
			state.showing = true
		}
		m.ocrTranslation.Set(state)
	})
	if m.ocrTranslationRequest == request && m.ocrTranslation.Peek().loading {
		m.ocrTranslationCancel = cancel
	}
}

func (m *Model) ocrTranslateButton(d design, text func() string) {
	t := m.messages()
	label := func() string {
		state := m.ocrTranslation.Get()
		switch {
		case state.showing:
			return t.OCRShowOriginal
		case state.text != "":
			return t.OCRShowTranslation
		default:
			return t.OCRTranslate
		}
	}
	ui.ButtonBase().Key("ocr-result-translate").Label(label).Disabled(func() bool {
		return m.OnOCRTranslate == nil || strings.TrimSpace(text()) == "" || m.ocrTranslation.Get().loading
	}).Style(s.Height(24), s.Padding(0, 7), s.Radius(6), s.Cursor(s.CursorPointer),
		s.TextColor(d.secondary), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
		s.Pressed(s.Background(d.surfaceActive)), buttonMotion).OnClick(func() {
		state := m.ocrTranslation.Peek()
		if state.text == "" {
			m.translateOCR()
			return
		}
		state.showing = !state.showing
		m.ocrTranslation.Set(state)
	}).Children(func() {
		ui.Text(label).Style(s.FontSize(11.5), s.FontWeight(530), s.SingleLine(true))
	})
}

func (m *Model) ocrTranslationStatus(d design) {
	t := m.messages()
	message := func() string {
		state := m.ocrTranslation.Get()
		if state.loading {
			return t.OCRTranslating
		}
		if state.message != "" {
			return state.message
		}
		if speech := m.speechView.Get(); speech.key == ocrSpeakKey && speech.failed {
			return t.OCRSpeechFailed
		}
		return ""
	}
	ui.Show(func() bool { return message() != "" }, func() {
		ui.Text(message).Role(ui.RoleStatus).Style(s.Grow(0), s.NoShrink(true), s.SingleLine(true),
			s.Padding(0, 14, 5, 14), s.FontSize(10.5),
			s.TextColor(func() s.Color {
				if m.ocrTranslation.Get().loading {
					return d.activity
				}
				return d.errorText
			}))
	})
}
