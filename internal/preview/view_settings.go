package preview

import (
	"fmt"

	"github.com/egoist/mygo/ui"
)

const appVersion = "v0.1.0"

func (m *Model) SettingsView(c *ui.Context) {
	theme, d := m.theme()
	c.SetTheme(theme)
	c.Root().Background(d.background)

	ui.Row(c).Fill().AlignItems(ui.Stretch).Children(func() {
		m.settingsRail(c, d)
		ui.Box(c).Width(1).Background(d.divider)
		ui.Column(c).Grow(1).MinWidth(0).Children(func() {
			if settingsSectionScrolls(m.Section) {
				ui.Scroll(c).Fill().Children(func() {
					m.settingsContent(c, d)
				})
			} else {
				m.settingsContent(c, d)
			}
		})
	})
}

func settingsSectionScrolls(section Section) bool {
	switch section {
	case SectionServices, SectionOCR, SectionAbout:
		return true
	default:
		return false
	}
}

func (m *Model) settingsContent(c *ui.Context, d design) {
	ui.Column(c).FillWidth().Padding(30, 30, 26, 30).Gap(14).Children(func() {
		switch m.Section {
		case SectionServices:
			m.servicesPage(c, d)
		case SectionOCR:
			m.ocrPage(c, d)
		case SectionShortcuts:
			m.shortcutsPage(c, d)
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
		ui.Column(c).Gap(2).Children(func() {
			m.navItem(c, d, SectionGeneral, "通用", iconGeneral)
			m.navItem(c, d, SectionServices, "服务", iconServices)
			m.navItem(c, d, SectionOCR, "OCR", iconOCR)
			m.navItem(c, d, SectionShortcuts, "快捷键", iconCommand)
		})
		ui.Spacer(c)
		m.navItem(c, d, SectionAbout, "关于", iconAbout)
	})
}

func (m *Model) navItem(c *ui.Context, d design, section Section, label string, icon *ui.SVG) {
	selected := m.Section == section
	button := ui.ButtonBase(c.Key(fmt.Sprintf("nav-%d", section))).
		FillWidth().Height(34).Padding(8, 6).Radius(7).Label(label)
	if selected {
		button = button.Background(d.surface).TextColor(d.text)
	} else if button.Hovered() {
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
			ui.Icon(c, icon).Size(16, 16).TextColor(color)
			ui.Text(c, label).FontSize(12).FontWeight(map[bool]int{true: 600, false: 500}[selected]).
				TextColor(map[bool]ui.Color{true: d.text, false: d.secondary}[selected])
		})
	})
	if button.Clicked() {
		m.Section = section
	}
}

func (m *Model) pageHeader(c *ui.Context, d design, title string, subtitles ...string) {
	if len(subtitles) > 0 {
		ui.Column(c).FillWidth().Height(50).Shrink(0).Gap(4).Children(func() {
			ui.Text(c, title).Role(ui.RoleHeading).Level(1).
				FontSize(19).FontWeight(650).TextColor(d.text)
			ui.Text(c, subtitles[0]).FillWidth().FontSize(11).FixedLineHeight(16).TextColor(d.muted)
		})
		return
	}
	ui.Text(c, title).FillWidth().Height(28).Role(ui.RoleHeading).Level(1).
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
		m.shortcutRow(c, d, "划词翻译", "选中文字后立即翻译", "⌥", "D")
		m.shortcutRow(c, d, "截图翻译", "框选屏幕区域并翻译文字", "⌥", "S")
		m.shortcutRow(c, d, "输入翻译", "打开独立翻译窗口", "⌥", "A")
	})

	ui.Divider(c).Background(d.divider)
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "翻译")
		m.valueRow(c, d, "默认目标语言", "原文为中文时使用英语", "简体中文")
		m.valueRow(c, d, "首选服务", "同时显示其他可用服务的结果", "OpenAI 兼容")
		m.toggleRow(c, d, "保留原文分段", "翻译时保留换行和段落", &m.KeepParagraph)
	})

	ui.Divider(c).Background(d.divider)
	ui.Column(c).Gap(10).Children(func() {
		m.sectionTitle(c, d, "外观")
		ui.Row(c).FillWidth().Gap(20).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).Gap(3).Children(func() {
				ui.Text(c, "界面主题").FontSize(12).TextColor(d.text)
				ui.Text(c, "跟随当前窗口的系统外观").FontSize(10).TextColor(d.muted)
			})
			m.segmented(c, d, &m.ThemeChoice, []string{"浅色", "深色", "跟随系统"})
		})
	})
}

func (m *Model) servicesPage(c *ui.Context, d design) {
	m.pageHeader(c, d, "服务")
	m.sectionTitle(c, d, "翻译服务")
	ui.Column(c).Gap(1).Padding(2).Background(d.surface).Border(1, d.border).
		Radius(9).Children(func() {
		m.providerRow(c, d, "智谱")
		ui.Divider(c).Background(d.divider).MarginX(10)
		m.providerRow(c, d, "DeepL")
		ui.Divider(c).Background(d.divider).MarginX(10)
		m.providerRow(c, d, "OpenAI 兼容")
	})
	ui.Box(c).Height(2)
	m.sectionTitle(c, d, "OCR 服务")
	ui.Column(c).Gap(1).Padding(2).Background(d.surface).Border(1, d.border).
		Radius(9).Children(func() {
		m.providerRow(c, d, "火山 OCR")
		ui.Divider(c).Background(d.divider).MarginX(10)
		m.providerRow(c, d, "macOS 离线识别")
	})
}

func (m *Model) providerRow(c *ui.Context, d design, name string) {
	row := ui.Row(c).FillWidth().Height(42).Padding(7, 10).Gap(10).
		AlignItems(ui.Center).Radius(7).Label(name)
	if row.Hovered() {
		row.Background(d.surfaceHover)
	}
	row.Children(func() {
		providerMark(c, name, 28)
		ui.Text(c, name).Grow(1).FontSize(12).FontWeight(550).TextColor(d.text)
		ui.Icon(c, iconChevron).Size(13, 13).TextColor(d.muted)
	})
}

func (m *Model) ocrPage(c *ui.Context, d design) {
	m.pageHeader(c, d, "OCR")
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "截图识别")
		m.valueRow(c, d, "全局快捷键", "截图后自动识别框选区域", "⌥ S")
		m.valueRow(c, d, "识别语言", "自动判断文字和排版方向", "自动")
		m.valueRow(c, d, "首选识别服务", "识别失败时再尝试在线服务", "macOS 离线识别")
	})
	ui.Divider(c).Background(d.divider)
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "输出")
		m.toggleRow(c, d, "保留段落结构", "按屏幕中的行与段落整理结果", &m.KeepParagraph)
		m.toggleRow(c, d, "自动复制结果", "识别完成后写入剪贴板", &m.LaunchAtLogin)
	})
}

func (m *Model) shortcutsPage(c *ui.Context, d design) {
	m.pageHeader(c, d, "快捷键")
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "全局快捷键")
		m.shortcutRow(c, d, "划词翻译", "翻译当前选中的文字", "⌥", "D")
		m.shortcutRow(c, d, "截图翻译", "框选区域并翻译其中的文字", "⌥", "S")
		m.shortcutRow(c, d, "输入翻译", "清空输入并打开翻译窗口", "⌥", "A")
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

func (m *Model) shortcutRow(c *ui.Context, d design, name, detail, modifier, key string) {
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(12).FontWeight(520).TextColor(d.text)
			ui.Text(c, detail).FontSize(10).TextColor(d.muted)
		})
		keycap(c, d, modifier+" "+key)
	})
}

func keycap(c *ui.Context, d design, label string) {
	ui.Box(c).MinWidth(25).Height(24).PaddingX(7).Center().Background(d.surface).
		Border(1, d.border).Radius(6).Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(600).TextColor(d.secondary)
	})
}

func (m *Model) valueRow(c *ui.Context, d design, name, detail, value string) {
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(12).TextColor(d.text)
			ui.Text(c, detail).FontSize(10).TextColor(d.muted)
		})
		ui.Row(c).Height(25).PaddingX(8).Gap(5).Radius(6).Background(d.surface).
			AlignItems(ui.Center).Children(func() {
			ui.Text(c, value).FontSize(10).TextColor(d.secondary)
			ui.Icon(c, iconChevron).Size(10, 10).TextColor(d.muted).Rotate(90)
		})
	})
}

func (m *Model) toggleRow(c *ui.Context, d design, name, detail string, on *bool) {
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(12).TextColor(d.text)
			ui.Text(c, detail).FontSize(10).TextColor(d.muted)
		})
		ui.Switch(c, on).Label(name)
	})
}

func (m *Model) segmented(c *ui.Context, d design, selected *int, labels []string) {
	group := ui.Row(c).Height(27).Padding(2).Gap(2).Radius(7).
		Background(d.rail).Border(1, d.divider)
	group.Children(func() {
		for i, label := range labels {
			active := *selected == i
			button := ui.ButtonBase(c.Key(fmt.Sprintf("segment-%d", i))).Height(21).
				PaddingX(8).Radius(5).Label(label)
			if active {
				button = button.Background(d.elevated).TextColor(d.text)
			} else {
				button = button.TextColor(d.muted)
			}
			button.Children(func() {
				ui.Text(c, label).FontSize(9).TextColor(map[bool]ui.Color{true: d.text, false: d.muted}[active])
			})
			if button.Clicked() {
				*selected = i
				m.Dark = i != 0
			}
		}
	})
}
