package preview

import "github.com/egoist/mygo/ui"

func (m *Model) TranslationView(c *ui.Context) {
	theme, d := m.theme()
	c.SetTheme(theme)
	c.Root().Background(d.background)

	ui.Column(c).Fill().Padding(12, 12, 10, 12).Children(func() {
		m.translationHeader(c, d)
		m.translationComposer(c, d)
		m.languageBar(c, d)
		if m.Task != nil || m.ShowDemo {
			m.translationResults(c, d)
		} else {
			m.emptyTranslation(c, d)
		}
	})
}

func (m *Model) translationHeader(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(24).Gap(8).AlignItems(ui.Center).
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
	ui.Column(c).FillWidth().Height(68).MarginY(1).Padding(9).
		Background(d.surface).Border(1, d.border).Radius(10).Children(func() {
		input := ui.TextAreaBase(c.Key("draft"), &m.Draft).Fill().AutoFocus().FontSize(13).FixedLineHeight(19).
			TextColor(d.text).Placeholder("输入或粘贴需要翻译的文字").
			PlaceholderColor(d.muted).Label("原文")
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
	})
}

func (m *Model) languageBar(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(34).Gap(6).AlignItems(ui.Center).Children(func() {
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
	ui.Scroll(c).Fill().Children(func() {
		ui.Column(c).FillWidth().Gap(6).PaddingY(4).Children(func() {
			if m.Task != nil {
				if m.Task.Error != nil && len(m.Task.Results) == 0 {
					resultCard(c, d, "Glint", m.Task.Error.Message, false)
					return
				}
				for _, result := range m.Task.Results {
					text := result.PartialText
					if result.Output != nil {
						text = result.Output.Text
					}
					if result.Error != nil {
						text = result.Error.Message
					}
					if text == "" {
						text = "正在翻译…"
					}
					resultCard(c, d, result.ServiceName, text, result.Preferred)
				}
				return
			}
			resultCard(c, d, "智谱翻译", "设计并不是装饰，而是让复杂的事情显得自然。", true)
			resultCard(c, d, "DeepL", "Design is not decoration. It makes complex things feel natural.", false)
		})
	})
}

func resultCard(c *ui.Context, d design, provider, text string, preferred bool) {
	card := ui.Column(c).FillWidth().Height(60).Shrink(0).Padding(7, 9).Gap(4).Radius(9).
		Background(d.surface)
	if preferred {
		card = card.Border(1, d.accent.Alpha(0.48))
	} else {
		card = card.Border(1, d.divider)
	}
	card.Children(func() {
		ui.Row(c).FillWidth().Gap(7).AlignItems(ui.Center).Children(func() {
			providerMark(c, provider, 19)
			ui.Text(c, provider).FontSize(10).FontWeight(600).TextColor(d.secondary)
			ui.Spacer(c)
			if preferred {
				ui.Text(c, "首选").FontSize(8).TextColor(d.accent)
			}
		})
		ui.Text(c, text).FontSize(11).FixedLineHeight(16).TextColor(d.text)
	})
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
