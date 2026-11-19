package preview

import (
	"strings"
	"time"

	"glint/internal/domain"

	"github.com/egoist/mygo/ui"
)

var (
	translationSpring = ui.Animation{
		Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.1},
	}
	servicePreviewTransition = ui.ElementTransition{
		Animation: &translationSpring,
		Height:    true,
		Position:  true,
		Enter:     &ui.Motion{Y: 7, Opacity: 0, Scale: 0.985},
		Exit:      &ui.Motion{Y: 4, Opacity: 0, Scale: 0.99},
	}
)

func (m *Model) TranslationView(c *ui.Context) {
	now := c.Now()
	composerScrolling := m.composerScrollActivity.VisibleAt(now)
	resultsScrolling := m.resultsScrollActivity.VisibleAt(now)
	if composerScrolling || resultsScrolling {
		c.AnimationFrame()
	}
	theme, d := m.theme()
	theme.ScrollbarStyle = translationScrollbarStyle(d, composerScrolling)
	c.SetTheme(theme)
	c.Root().Background(d.background)

	ui.Column(c).Fill().Padding(translationTopPadding, 12, translationBottomPadding, 12).Children(func() {
		m.translationHeader(c, d)
		m.translationComposer(c, d)
		m.languageBar(c, d)
		switch {
		case m.ShowDemo || (m.Task != nil && (len(m.Task.Results) > 0 || m.Task.Error != nil)):
			m.translationResults(c, d)
		case len(m.enabledTranslationServices()) > 0:
			m.translationServicePreviews(c, d)
		default:
			m.emptyTranslation(c, d)
		}
	})
}

func (m *Model) translationHeader(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(translationHeaderHeight).Gap(8).AlignItems(ui.Center).
		DragWindow().Children(func() {
		pin := toolbarButtonSized(c, d, "固定窗口", iconPin, m.Pinned, 12, 19.5).
			TextColor(d.toolbarIcon).Translate(-2, -3.5)
		if pin.Clicked() {
			m.Pinned = !m.Pinned
		}
		ui.Spacer(c)
	})
}

func toolbarButton(c *ui.Context, d design, label string, icon *ui.SVG, selected bool) ui.Element {
	return toolbarButtonSized(c, d, label, icon, selected, 14, 14)
}

func toolbarButtonSized(c *ui.Context, d design, label string, icon *ui.SVG, selected bool, iconWidth, iconHeight float32) ui.Element {
	button := ui.ButtonBase(c.Key(label)).Size(24, 24).Radius(6).Label(label)
	if selected {
		button = button.Background(d.accentQuiet).TextColor(d.accent)
	} else if button.Hovered() {
		button = button.Background(d.surfaceHover).TextColor(d.text)
	} else {
		button = button.TextColor(d.muted)
	}
	button.Children(func() {
		ui.Icon(c, icon).Size(iconWidth, iconHeight)
	})
	return button
}

func (m *Model) translationComposer(c *ui.Context, d design) {
	composer := ui.Column(c).Key("translation-input-shell").Label("translation-input-shell").
		FillWidth().Shrink(0).MarginY(composerMarginY).Padding(9).
		Background(d.surface).Border(1, d.border).Radius(10).Children(func() {
		input := ui.TextAreaBase(c.Key("draft"), &m.Draft).FillWidth().Lines(4, 9).
			AutoFocus().FontSize(13).FixedLineHeight(19).
			TextColor(d.text).Label("原文").
			HandleInput(func(event ui.InputEvent) bool {
				if event.Kind == ui.InputScroll {
					m.composerScrollActivity.Touch(event.Time)
				}
				return false
			}).
			OnPaste(func(text string) bool {
				if strings.TrimSpace(text) == "" {
					return false
				}
				m.pendingPaste = text
				return true
			})
		input.OnTextKey(func(key ui.TextKey) bool {
			if key.Key != ui.KeyEnter || key.Mods != 0 {
				return false
			}
			text := key.Text()
			if text == "" {
				return true
			}
			if m.OnSubmit != nil {
				m.OnSubmit(text)
			} else {
				m.ShowDemo = true
			}
			return true
		})
		if m.pendingPaste != "" {
			text := m.pendingPaste
			m.pendingPaste = ""
			start, end := input.TextSelection()
			input.ReplaceText(start, end, text)
			if m.OnSubmit != nil {
				m.OnSubmit(m.Draft)
			} else {
				m.ShowDemo = true
			}
		}
	})
	m.observeComposerHeight(composer.Bounds().H, c)
}

func (m *Model) languageBar(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(translationLanguageHeight).Gap(6).AlignItems(ui.Center).Children(func() {
		languageButton(c, d, "自动检测", "源语言")
		swap := toolbarButton(c, d, "交换语言", iconSwap, false)
		if swap.Clicked() {
			c.Toast("已交换语言")
		}
		languageButton(c, d, "简体中文", "目标语言")
	})
}

func languageButton(c *ui.Context, d design, label, accessibleLabel string) ui.Element {
	button := ui.ButtonBase(c.Key(accessibleLabel)).Height(25).Grow(1).PaddingX(8).Gap(4).
		Justify(ui.Center).AlignItems(ui.Center).Radius(6).Label(accessibleLabel)
	if button.Hovered() {
		button = button.Background(d.surfaceHover)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(520).TextColor(d.secondary)
		ui.Icon(c, iconChevron).Size(9, 9).TextColor(d.muted).Rotate(90)
	})
	return button
}

func (m *Model) translationResults(c *ui.Context, d design) {
	m.translationResultsScroll(c, d, func() {
		if m.Task != nil {
			if m.Task.Error != nil && len(m.Task.Results) == 0 {
				m.resultCard(c, d, "task-error", "Glint", m.Task.Error.Message, nil, false, false, false)
				return
			}
			for _, result := range m.Task.Results {
				text, reveal, streaming := m.resultPresentation(result, c.Now(), d)
				active := serviceActivityVisible(result.State)
				copyable := result.State == "succeeded" && result.Output != nil && text != ""
				if streaming || active {
					c.AnimationFrame()
				}
				m.resultCard(c, d, result.ServiceID, result.ServiceName, text, reveal, result.Preferred, active, copyable)
			}
			return
		}
		m.resultCard(c, d, "demo-zhipu", "智谱翻译", "设计并不是装饰，而是让复杂的事情显得自然。", nil, true, false, false)
		m.resultCard(c, d, "demo-deepl", "DeepL", "Design is not decoration. It makes complex things feel natural.", nil, false, false, false)
	})
}

func (m *Model) translationResultsScroll(c *ui.Context, d design, children func()) {
	scrolling := m.resultsScrollActivity.VisibleAt(c.Now())
	scroll := ui.Scroll(c).Key("translation-results-scroll").Label("翻译结果").
		Fill().TrackScroll(&m.resultsScroll).
		Scrollbars(scrolling).
		ScrollbarStyle(translationScrollbarStyle(d, scrolling))
	scroll.HandleInput(func(event ui.InputEvent) bool {
		if event.Kind == ui.InputScroll {
			m.resultsScrollActivity.Touch(event.Time)
		}
		return false
	})
	scroll.Children(func() {
		stack := ui.Column(c).FillWidth().Gap(resultListGap).PaddingY(resultListPaddingY).Children(children)
		if m.Task != nil && len(m.Task.Results) > 0 {
			for _, result := range m.Task.Results {
				if m.resultLayouts[result.ServiceID].opening {
					_, windowHeight := c.Size()
					overflow := max(0, m.translationNaturalHeight(c.Now())-TranslationMaxHeight)
					stack.MaxHeight(max(0, windowHeight+float32(overflow-m.translationChromeHeight())))
					break
				}
			}
		}
	})
}

func (m *Model) translationServicePreviews(c *ui.Context, d design) {
	m.translationResultsScroll(c, d, func() {
		for _, service := range m.enabledTranslationServices() {
			m.servicePreviewCard(c, d, service)
		}
	})
}

func (m *Model) servicePreviewCard(c *ui.Context, d design, service domain.ServiceInstance) {
	ui.Row(c).Key("translation-service-preview-"+service.ID).
		Label("translation-service-preview-"+service.ID).
		FillWidth().Height(servicePreviewHeight).Shrink(0).PaddingX(10).Gap(8).
		AlignItems(ui.Center).Radius(9).Background(d.surface).Border(1, d.divider).
		Transition(servicePreviewTransition).Children(func() {
		providerMark(c, service.Name, 22)
		ui.Text(c, service.Name).FontSize(13).FontWeight(560).TextColor(d.text)
		ui.Spacer(c)
		ui.Icon(c, iconChevron).Size(12, 12).TextColor(d.secondary)
	})
}

func (m *Model) resultPresentation(
	result domain.ServiceResult,
	now time.Time,
	d design,
) (string, []ui.Span, bool) {
	stream := m.streams[result.ServiceID]
	if stream == nil {
		return resultStreamTarget(result), nil, false
	}
	reveal := stream.Reveal(now)
	spans := make([]ui.Span, len(reveal))
	for index, part := range reveal {
		alpha := max(float32(0.004), part.Alpha)
		spans[index] = ui.Span{Text: part.Text, Color: d.text.Alpha(alpha)}
	}
	return stream.VisibleText(now), spans, !stream.Settled(now)
}

func (m *Model) resultCard(
	c *ui.Context,
	d design,
	id string,
	provider string,
	text string,
	reveal []ui.Span,
	preferred bool,
	active bool,
	copyable bool,
) {
	layout := m.resultLayouts[id]
	open := !layout.collapsed
	card := ui.Column(c).Key("translation-result-"+id).Label("translation-result-"+id).
		FillWidth().Shrink(0).Padding(resultCardPaddingY, 10).Gap(resultBodyGap).Radius(9).Clip().
		Background(d.surface)
	if preferred {
		card = card.Border(resultCardBorder, d.accent.Alpha(0.48))
	} else {
		card = card.Border(resultCardBorder, d.divider)
	}
	card.Children(func() {
		parts := ui.CollapsibleBase(c.Key("translation-result-toggle-"+id), &open)
		header := parts.Trigger.Label("translation-result-toggle-" + id).
			FillWidth().Height(resultHeaderHeight).PaddingX(0).Gap(8).
			AlignItems(ui.Center).Radius(6)
		if header.Changed() {
			layout.collapsed = !open
			layout.opening = open && text != ""
		}
		header.Children(func() {
			providerMark(c, provider, 22)
			ui.Text(c, provider).FontSize(13).FontWeight(560).TextColor(d.text)
			if active {
				activityDots(c, d, id)
			}
			ui.Spacer(c)
			ui.Icon(c, resultChevron).Size(resultChevronSize, resultChevronSize).TextColor(d.secondary).
				Rotate(90 * parts.Progress())
		})
		if text == "" {
			layout.expandedHeight = resultHeaderOnlyHeight
			layout.opening = false
			return
		}
		panel := parts.Panel(func() {
			if len(reveal) > 0 {
				ui.RichText(c, reveal...).FillWidth().FontSize(12).FixedLineHeight(18).TextColor(d.text)
			} else {
				ui.Text(c, text).FillWidth().FontSize(12).FixedLineHeight(18).TextColor(d.text)
			}
			if !copyable {
				return
			}
			ui.Row(c).FillWidth().Height(resultCopyFooterHeight).AlignItems(ui.Center).Children(func() {
				button := ui.ButtonBase(c.Key("copy-"+id)).Size(resultCopyFooterHeight, resultCopyFooterHeight).
					Radius(5).Label("复制 " + provider + " 译文")
				if button.Hovered() {
					button = button.Background(d.surfaceHover)
				}
				if button.Clicked() {
					c.Services().WriteClipboard(text)
				}
				button.Children(func() {
					ui.Icon(c, iconCopy).Size(14, 14).TextColor(d.secondary)
				})
				ui.Spacer(c)
			})
		})
		if panel.Valid() {
			if height := panel.LayoutBounds().H; height > 0 {
				layout.expandedHeight = resultHeaderOnlyHeight + resultBodyGap + height
			} else {
				c.AnimationFrame()
			}
		}
		if layout.opening && parts.Progress() == 1 {
			_, windowHeight := c.Size()
			layout.opening = windowHeight < float32(m.TranslationWindowHeight(c.Now()))
		}
	})
	if layout.opening {
		card.Shrink(1).MinHeight(resultHeaderOnlyHeight)
	}
	m.setResultLayout(id, layout)
}

func activityDots(c *ui.Context, d design, id string) {
	ui.Row(c).Gap(2).AlignItems(ui.Center).Height(12).Children(func() {
		for index := 0; index < activityDotCount; index++ {
			label := "translation-activity-" + id + "-dot-" + string(rune('0'+index))
			alpha, scale := activityDotMotion(c.Now(), index)
			ui.Box(c).
				Key(label).
				Label(label).
				Size(activityDotSize, activityDotSize).
				Radius(activityDotSize/2).
				Background(d.activity.Alpha(alpha)).
				Scale(scale, scale)
		}
	})
}

func serviceActivityVisible(state string) bool {
	return state == "queued" || state == "running" || state == "streaming"
}

func (m *Model) emptyTranslation(c *ui.Context, d design) {
	ui.Column(c).Fill().Center().Gap(8).Children(func() {
		ui.Box(c).Size(34, 34).Radius(9).Background(d.surface).Center().Children(func() {
			ui.Icon(c, iconSwap).Size(16, 16).TextColor(d.muted)
		})
		ui.Text(c, "输入文字后按 Enter").FontSize(11).TextColor(d.secondary)
		ui.Text(c, "也可以使用 ⌥ D 翻译当前选区").FontSize(9).TextColor(d.muted)
	})
}
