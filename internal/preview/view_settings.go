package preview

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
)

const appVersion = "v0.1.0"

var (
	settingsPageAnimation = ui.Animation{
		Duration: 240 * time.Millisecond,
		Ease:     ui.EaseOut,
	}
	settingsPageTransition = ui.ElementTransition{
		Animation: &settingsPageAnimation,
		Position:  true,
		Enter:     &ui.Motion{Y: 6, Opacity: 0},
		Exit:      &ui.Motion{Y: -4, Opacity: 0},
	}
	settingsNavSelectorAnimation = ui.Animation{
		Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.08},
	}
	settingsNavSelectorTransition = ui.ElementTransition{
		Animation: &settingsNavSelectorAnimation,
		Position:  true,
	}
	settingsNavContentTransition = ui.ElementTransition{
		Duration: 160 * time.Millisecond,
		Ease:     ui.EaseOut,
		Colors:   true,
	}
	themeSelectorAnimation = ui.Animation{
		Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.06},
	}
	themeSelectorTransition = ui.ElementTransition{
		Animation: &themeSelectorAnimation,
		Position:  true,
		Size:      true,
	}
)

const (
	settingsNavItemHeight = 34
	settingsNavItemGap    = 2
	themeSelectorPadding  = 2
	themeSelectorGap      = 2
	themeSelectorHeight   = 27
	themeOptionHeight     = 21
)

var themeOptionWidths = [...]float32{42, 42, 64}

func (m *Model) SettingsView(c *ui.Context) {
	theme, d := m.theme()
	c.SetTheme(theme)
	c.Root().Background(d.background)

	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		m.settingsRail(c, d)
		ui.Box(c).Width(1).Background(d.divider)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			m.settingsPage(c, d)
		})
	})
	bar := c.TitleBar()
	ui.Box(c).Key("settings-drag-region").Label("settings-drag-region").
		Absolute().Top(0).Left(0).Right(0).Height(max(float32(28), bar.Height, bar.Bottom)).
		Role(ui.RoleNone).DragWindow().ZIndex(20)
}

func (m *Model) settingsPage(c *ui.Context, d design) {
	label := "settings-page-" + settingsPageLabel(m.Section)
	ui.Box(c).
		Key(label).
		Label(label).
		Fill().
		Transition(settingsPageTransition).
		Children(func() {
			if m.settingsPageScrolls() {
				ui.Scroll(c).Fill().Children(func() {
					m.settingsContent(c, d)
				})
				return
			}
			m.settingsContent(c, d)
		})
}

func settingsPageLabel(section Section) string {
	switch section {
	case SectionServices:
		return "services"
	case SectionOCR:
		return "ocr"
	case SectionAbout:
		return "about"
	default:
		return "general"
	}
}

func (m *Model) settingsPageScrolls() bool {
	switch m.Section {
	case SectionOCR, SectionAbout:
		return true
	default:
		return false
	}
}

func (m *Model) settingsContent(c *ui.Context, d design) {
	if m.Section == SectionServices {
		ui.Column(c).Fill().Padding(28, 16, 16, 16).Children(func() {
			m.servicesPage(c, d)
		})
		return
	}
	ui.Column(c).Fill().Padding(30, 30, 26, 30).Gap(14).Children(func() {
		switch m.Section {
		case SectionOCR:
			m.ocrPage(c, d)
		case SectionAbout:
			m.aboutPage(c, d)
		default:
			m.generalPage(c, d)
		}
	})
}

func (m *Model) settingsRail(c *ui.Context, d design) {
	ui.Column(c).Width(settingsRailWidth).Shrink(0).FillHeight().
		Padding(settingsTopPadding, 14, 14, 14).Background(d.rail).Children(func() {
		ui.Row(c).Height(26).Gap(9).AlignItems(ui.Center).Padding(6, 0).Children(func() {
			ui.Icon(c, logoMark).Width(25).Height(17).TextColor(d.text)
			ui.Text(c, "Glint").FontSize(14).FontWeight(600).TextColor(d.text)
		})
		ui.Box(c).Height(22).Shrink(0)
		ui.Column(c).Grow(1).FillWidth().Gap(settingsNavItemGap).Children(func() {
			selector := ui.Box(c).Key("settings-nav-selector").Label("settings-nav-selector").
				Absolute().Left(0).Right(0).Height(settingsNavItemHeight)
			if m.Section == SectionAbout {
				selector = selector.Bottom(0)
			} else {
				selector = selector.Top(settingsNavSelectorTop(m.Section))
			}
			selector.Radius(7).Background(d.surface).IgnoreInput(true).ZIndex(-1).
				Transition(settingsNavSelectorTransition)
			m.navItem(c, d, SectionGeneral, "通用", iconGeneral)
			m.navItem(c, d, SectionServices, "服务", iconServices)
			m.navItem(c, d, SectionOCR, "OCR", iconOCR)
			ui.Spacer(c)
			m.navItem(c, d, SectionAbout, "关于", iconAbout)
		})
	})
}

func (m *Model) navItem(c *ui.Context, d design, section Section, label string, icon *ui.SVG) {
	selected := m.Section == section
	button := ui.ButtonBase(c.Key(fmt.Sprintf("nav-%d", section))).
		FillWidth().Height(settingsNavItemHeight).Padding(8, 6).Radius(7).Label(label).
		Transition(settingsNavContentTransition)
	if !selected && button.Hovered() {
		button = button.Background(d.surfaceHover).TextColor(d.text)
	} else {
		button = button.TextColor(d.muted)
	}
	button.Children(func() {
		ui.Row(c).Fill().Gap(9).AlignItems(ui.Center).Children(func() {
			color := d.muted
			if selected {
				color = d.accent
			}
			ui.Icon(c, icon).Size(16, 16).TextColor(color).Transition(settingsNavContentTransition)
			ui.Text(c, label).FontSize(12).FontWeight(map[bool]int{true: 600, false: 500}[selected]).
				TextColor(map[bool]ui.Color{true: d.text, false: d.secondary}[selected]).
				Transition(settingsNavContentTransition)
		})
	})
	if button.Clicked() {
		if m.Section != section {
			m.cancelShortcutCapture()
		}
		m.Section = section
		if section == SectionServices {
			m.ensureServiceSelection()
		}
	}
}

func settingsNavSelectorTop(section Section) float32 {
	switch section {
	case SectionServices:
		return settingsNavItemHeight + settingsNavItemGap
	case SectionOCR:
		return 2 * (settingsNavItemHeight + settingsNavItemGap)
	default:
		return 0
	}
}

func (m *Model) pageHeader(c *ui.Context, d design, title string, subtitles ...string) {
	if len(subtitles) > 0 {
		ui.Column(c).FillWidth().Height(50).Shrink(0).Gap(4).Children(func() {
			settingsHeading(c, d, title)
			ui.Text(c, subtitles[0]).FillWidth().FontSize(11).FixedLineHeight(16).TextColor(d.muted)
		})
		return
	}
	settingsHeading(c, d, title).FillWidth().Height(28)
}

func settingsHeading(c *ui.Context, d design, title string) ui.Element {
	return ui.Text(c, title).Role(ui.RoleHeading).Level(1).
		FontSize(19).FontWeight(650).TextColor(d.text)
}

func (m *Model) sectionTitle(c *ui.Context, d design, title string) {
	ui.Text(c, title).FontSize(10).FontWeight(600).LetterSpacing(0.45).
		TextColor(d.muted).Padding(1, 0)
}

func (m *Model) generalPage(c *ui.Context, d design) {
	m.pageHeader(c, d, "通用")

	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "快捷键")
		m.shortcutRow(c, d, shortcutSelection, "划词翻译", "翻译当前选中的文字", m.Config.Hotkeys.Selection)
		m.shortcutRow(c, d, shortcutScreenshot, "截图翻译", "框选屏幕区域并翻译", m.Config.Hotkeys.Screenshot)
		m.shortcutRow(c, d, shortcutInput, "输入翻译", "打开输入翻译窗口", m.Config.Hotkeys.Input)
	})

	ui.Divider(c).Background(d.divider)
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "翻译")
		m.languageRow(c, d)
		m.configToggleRow(c, d, "保留原文分段", "翻译时保留换行和段落",
			&m.Config.KeepTranslationParagraphs)
	})

	ui.Divider(c).Background(d.divider)
	ui.Column(c).Gap(10).Children(func() {
		m.sectionTitle(c, d, "外观")
		ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, "界面主题").FontSize(12).TextColor(d.text)
			})
			m.themeSelector(c, d)
		})
	})
}

func (m *Model) ocrPage(c *ui.Context, d design) {
	m.pageHeader(c, d, "OCR")
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "截图识别")
		m.shortcutRow(c, d, shortcutOCR, "快捷键", "按下后框选屏幕区域识别文字", m.Config.Hotkeys.OCR)
	})
	ui.Divider(c).Background(d.divider)
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "输出")
		m.configToggleRow(c, d, "保留段落结构", "按屏幕中的行与段落整理结果",
			&m.Config.KeepOCRParagraphs)
		m.configToggleRow(c, d, "自动复制结果", "识别完成后写入剪贴板",
			&m.Config.OCRAutoCopy)
	})
}

func (m *Model) aboutPage(c *ui.Context, d design) {
	m.pageHeader(c, d, "关于", "一个简洁、安静、且优雅的翻译工具")
	ui.Row(c).Gap(13).AlignItems(ui.Center).PaddingY(4).Children(func() {
		ui.Box(c).Size(42, 42).Radius(11).Background(d.surface).Center().Children(func() {
			ui.Icon(c, logoMark).Size(30, 20).TextColor(d.text)
		})
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, "Glint").FontSize(16).FontWeight(650).TextColor(d.text)
			ui.Text(c, appVersion).FontSize(10).TextColor(d.muted)
		})
	})
}

func (m *Model) shortcutRow(
	c *ui.Context,
	d design,
	target shortcutTarget,
	name string,
	detail string,
	chord string,
) {
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(12).FontWeight(520).TextColor(d.text)
			ui.Text(c, detail).FontSize(10).TextColor(d.muted)
		})
		label := shortcutDisplay(chord)
		recording := m.shortcutCapture == target
		if recording {
			label = "请按快捷键"
		}
		button := ui.ButtonBase(c).Key("shortcut-capture-"+shortcutTargetName(target)).
			Label("设置"+name+"快捷键").
			MinWidth(56).Height(24).PaddingX(5).Radius(6).
			Background(d.surface).Border(1, map[bool]ui.Color{true: d.accent, false: d.border}[recording]).
			HandleInput(func(event ui.InputEvent) bool {
				return m.CaptureShortcut(event)
			})
		if button.Hovered() {
			button.Background(d.surfaceHover)
		}
		button.Children(func() {
			ui.Text(c, label).FontSize(10).FontWeight(600).
				TextColor(map[bool]ui.Color{true: d.text, false: d.secondary}[recording])
		})
		if button.Clicked() && !recording {
			m.beginShortcutCapture(target)
		}
	})
	if m.shortcutCapture == target && m.shortcutError != "" {
		ui.Text(c, m.shortcutError).FillWidth().FontSize(10).TextColor(d.accent)
	}
}

func shortcutTargetName(target shortcutTarget) string {
	switch target {
	case shortcutSelection:
		return "selection"
	case shortcutScreenshot:
		return "screenshot"
	case shortcutInput:
		return "input"
	case shortcutOCR:
		return "ocr"
	default:
		return "none"
	}
}

func (m *Model) configToggleRow(c *ui.Context, d design, name, detail string, on *bool) {
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(12).TextColor(d.text)
			ui.Text(c, detail).FontSize(10).TextColor(d.muted)
		})
		toggle := compactSwitch(c, d, on, "settings-toggle-"+name, name)
		if toggle.Changed() {
			m.savePreferences()
		}
	})
}

func (m *Model) languageRow(c *ui.Context, d design) {
	options := make([]string, 0, len(translationLanguages))
	for _, language := range translationLanguages {
		options = append(options, language.label)
	}
	current := translationLanguageLabel(m.Config.DefaultTarget)
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "默认目标语言").Grow(1).FontSize(12).TextColor(d.text)
		selector := ui.Select(c, &current, options).Width(150).Height(27).Label("默认目标语言")
		if selector.Changed() {
			for _, language := range translationLanguages {
				if current == language.label {
					m.Config.DefaultTarget = language.code
					m.savePreferences()
					break
				}
			}
		}
	})
}

func (m *Model) themeSelector(c *ui.Context, d design) {
	labels := []string{"浅色", "深色", "跟随系统"}
	selected := 0
	switch m.Config.Theme {
	case "dark":
		selected = 1
	case "system":
		selected = 2
	}
	groupWidth := float32(2*themeSelectorPadding + 2*themeSelectorGap)
	for _, width := range themeOptionWidths {
		groupWidth += width
	}
	group := ui.Row(c).Height(themeSelectorHeight).Width(groupWidth).
		Padding(themeSelectorPadding).Gap(themeSelectorGap).Radius(7).
		Background(d.rail).Border(1, d.divider)
	group.Children(func() {
		ui.Box(c).Key("theme-selector").Label("theme-selector").
			Absolute().
			Left(themeSelectorOffset(selected)).
			Top(themeSelectorPadding).
			Width(themeOptionWidths[selected]).
			Height(themeOptionHeight).
			Radius(5).
			Background(d.elevated).
			IgnoreInput(true).
			ZIndex(-1).
			Transition(themeSelectorTransition)
		for i, label := range labels {
			active := selected == i
			button := ui.ButtonBase(c.Key(fmt.Sprintf("theme-%d", i))).
				Width(themeOptionWidths[i]).Height(themeOptionHeight).
				Radius(5).Label(label)
			button.Children(func() {
				ui.Text(c, label).FontSize(11).FontWeight(map[bool]int{true: 540, false: 500}[active]).
					TextColor(map[bool]ui.Color{true: d.text, false: d.muted}[active])
			})
			if button.Clicked() {
				m.Config.Theme = []string{"light", "dark", "system"}[i]
				m.Dark = m.Config.Theme != "light"
				m.savePreferences()
			}
		}
	})
}

func themeSelectorOffset(index int) float32 {
	offset := float32(themeSelectorPadding)
	for i := 0; i < index; i++ {
		offset += themeOptionWidths[i] + themeSelectorGap
	}
	return offset
}
