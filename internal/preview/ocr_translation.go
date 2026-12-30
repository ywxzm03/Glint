package preview

import (
	"cmp"
	"fmt"
	"strings"

	"glint/internal/domain"
	"glint/internal/settings"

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

func (m *Model) selectOCRTranslationService(serviceID string) {
	if m.Config.OCRTranslationServiceID == serviceID {
		return
	}
	m.Config.OCRTranslationServiceID = serviceID
	if m.SettingsCommands.SavePreferences != nil {
		m.savePreferences()
		if m.Config.OCRTranslationServiceID != serviceID {
			return
		}
	} else {
		m.persistedConfig = settings.CloneConfig(m.Config)
		m.configView.Update(nextRevision)
	}
	state := m.ocrTranslation.Peek()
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
	loading := func() bool { return m.ocrTranslation.Get().loading }
	showing := func() bool { return m.ocrTranslation.Get().showing }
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
	ui.ButtonBase().Key("ocr-result-translate").Label(label).Checked(showing).Disabled(func() bool {
		return m.OnOCRTranslate == nil || strings.TrimSpace(text()) == "" || loading()
	}).Style(s.Width(28), s.Height(s.Fill), s.Cursor(s.CursorPointer),
		s.TextColor(d.actionIcon), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
		s.Pressed(s.Background(d.surfaceActive), s.Scale(0.94)),
		s.When(showing, s.Background(d.surfaceActive), s.TextColor(d.primary)),
		s.Disabled(s.TextColor(d.muted.Alpha(0.5))), buttonPressMotion).OnClick(func() {
		state := m.ocrTranslation.Peek()
		if state.text == "" {
			m.translateOCR()
			return
		}
		state.showing = !state.showing
		m.ocrTranslation.Set(state)
	}).Children(func() {
		ui.Dynamic(func() {
			if loading() {
				ui.Spinner().Label(t.OCRTranslating).Style(s.Width(14), s.Height(14), s.TextColor(d.primary))
				return
			}
			icon := iconTranslate
			ink := d.actionIcon
			if showing() {
				icon = iconOriginal
				ink = d.primary
			}
			ui.Icon(icon).Style(s.Width(14.5), s.Height(14.5), s.TextColor(ink)).ContentTransition(iconSwapTransition)
		})
	})
}

func (m *Model) ocrProviderButton(d design) {
	t := m.messages()
	open := ui.NewSignal(false)
	menu := ui.MenuBase(open)
	menu.Trigger.Key("ocr-translation-provider").Label(t.OCRTranslationProvider).
		Style(s.Width(28), s.Height(s.Fill), s.Justify(s.Center), s.Align(s.Center),
			s.Cursor(s.CursorPointer), s.TextColor(d.secondary),
			s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
			s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text), s.Scale(0.94)),
			s.When(open, s.Background(d.surfaceActive), s.TextColor(d.text)),
			buttonPressMotion)
	menu.Trigger.Children(func() {
		ui.DynamicOn(m.configView.Get, func(uint64) {
			if service, ok := m.Config.OCRTranslationService(); ok {
				providerMark(d, service.ProviderID, service.Name, 18)
			} else {
				ui.Icon(iconServices).Style(s.Width(15), s.Height(15), s.TextColor(d.muted))
			}
		})
	})

	menu.Popup(func(panel ui.Element) {
		styleGlintMenuPanel(panel, d, 168, 228, 220, ui.SideTop).
			Key("ocr-translation-provider-menu").Label(t.OCRTranslationProvider)

		services := m.enabledTranslationServices()
		if len(services) == 0 {
			item := styleGlintMenuItem(menu.Item(), d, 30, false).
				Key("ocr-provider-add-service").Label(t.AddService).Disabled(m.OnOpenSettings == nil)
			if m.OnOpenSettings != nil {
				item.OnClick(func() { m.openSettings(SectionServices) })
			}
			item.Children(func() {
				ui.Icon(iconAdd).Style(s.Width(14), s.Height(14), s.NoShrink(true))
				ui.Text(t.AddService).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."),
					s.FontSize(12), s.FontWeight(520))
			})
			return
		}

		names := make(map[string]int, len(services))
		for _, service := range services {
			names[service.Name]++
		}
		for i, service := range services {
			label := service.Name
			if names[label] > 1 {
				label = fmt.Sprintf("%s (%d)", label, i+1)
			}
			id := service.ID
			selected := id == m.Config.OCRTranslationServiceID
			weight := s.Weight(500)
			if selected {
				weight = 560
			}
			item := styleGlintMenuItem(menu.Item(), d, 30, selected).
				Key("ocr-provider-option-"+id).Label(label).Checked(selected).
				OnClick(func() {
					m.selectOCRTranslationService(id)
				})
			item.Children(func() {
				providerMark(d, service.ProviderID, service.Name, 16)
				ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."),
					s.FontSize(12), s.FontWeight(weight))
				if selected {
					glintMenuCheckIcon(d)
				}
			})
		}
	}, ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 6, EdgeMargin: 10})
}

func (m *Model) ocrTranslationStatus(d design) {
	t := m.messages()
	message := func() string {
		state := m.ocrTranslation.Get()
		if state.loading {
			return ""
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
		ui.Row().Style(s.Width(s.Fill), s.Grow(0), s.NoShrink(true), s.Padding(0, 14, 6, 14), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(message).Role(ui.RoleStatus).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true),
				s.FontSize(11), s.TextColor(d.errorText))
			ui.Dynamic(func() {
				state := m.ocrTranslation.Get()
				m.configView.Get()
				if state.loading || state.message == "" {
					return
				}
				if state.message == t.OCRTranslationServiceRequired && len(m.enabledTranslationServices()) == 0 && m.OnOpenSettings != nil {
					btn := ui.ButtonBase().Key("ocr-error-open-settings").Label(t.OpenSettings).
						Style(s.Height(20), s.Padding(0, 7), s.Radius(5), s.Cursor(s.CursorPointer),
							s.Background(d.controlBg), s.BorderWidth(1), s.BorderColor(d.borderStrong),
							s.TextColor(d.text), s.Hover(s.Background(d.controlHover), s.BorderColor(d.controlBorderHover)),
							s.Pressed(s.Background(d.controlPressed), s.Scale(0.96)), buttonPressMotion)
					btn.Children(func() {
						ui.Text(t.OpenSettings).Style(s.FontSize(11), s.FontWeight(540))
					})
					btn.OnClick(func() { m.openSettings(SectionServices) })
					return
				}
				if state.message == t.OCRTranslationFailed {
					retryIconButton(d, "ocr-result-retry", t.Retry, 20, m.translateOCR)
				}
			})
		})
	})
}
