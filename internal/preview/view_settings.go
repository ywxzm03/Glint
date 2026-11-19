package preview

import (
	"fmt"
	"strings"
	"time"

	"glint/internal/domain"
	"glint/internal/providers/catalog"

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
	settingsNavTransition = ui.ElementTransition{
		Duration: 160 * time.Millisecond,
		Ease:     ui.EaseOut,
		Colors:   true,
	}
)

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
}

func (m *Model) settingsPage(c *ui.Context, d design) {
	label := "settings-page-" + settingsPageLabel(m.Section)
	ui.Box(c).
		Key(label).
		Label(label).
		Fill().
		Transition(settingsPageTransition).
		Children(func() {
			if settingsSectionScrolls(m.Section) {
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
	case SectionShortcuts:
		return "shortcuts"
	case SectionAbout:
		return "about"
	default:
		return "general"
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
		FillWidth().Height(34).Padding(8, 6).Radius(7).Label(label).
		Transition(settingsNavTransition)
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
			ui.Icon(c, icon).Size(16, 16).TextColor(color).Transition(settingsNavTransition)
			ui.Text(c, label).FontSize(12).FontWeight(map[bool]int{true: 600, false: 500}[selected]).
				TextColor(map[bool]ui.Color{true: d.text, false: d.secondary}[selected]).
				Transition(settingsNavTransition)
		})
	})
	if button.Clicked() {
		m.Section = section
	}
}

func settingsSectionScrolls(section Section) bool {
	switch section {
	case SectionServices, SectionOCR, SectionAbout:
		return true
	default:
		return false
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
		m.shortcutRow(c, d, "划词翻译", "翻译当前选中的文字", "⌥", keyName(m.Config.Hotkeys.Selection))
		m.shortcutRow(c, d, "截图翻译", "框选屏幕区域并翻译", "⌥", keyName(m.Config.Hotkeys.Screenshot))
		m.shortcutRow(c, d, "输入翻译", "打开输入翻译窗口", "⌥", keyName(m.Config.Hotkeys.Input))
	})

	ui.Divider(c).Background(d.divider)
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "翻译")
		m.languageRow(c, d)
		m.preferredServiceRow(c, d)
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

func (m *Model) servicesPage(c *ui.Context, d design) {
	if m.ServiceEditing {
		m.serviceEditor(c, d)
		return
	}
	if m.AddingService {
		m.addServicePage(c, d)
		return
	}
	m.pageHeader(c, d, "服务")
	m.serviceGroup(c, d, "翻译服务", "translate")
	ui.Box(c).Height(2)
	m.serviceGroup(c, d, "OCR 服务", "ocr")
	ui.Box(c).Height(2)
	button := ui.ButtonBase(c.Key("add-service")).FillWidth().Height(38).Radius(8).
		Background(d.surface).Border(1, d.border).Label("添加服务")
	if button.Hovered() {
		button = button.Background(d.surfaceHover)
	}
	button.Children(func() {
		ui.Text(c, "＋  添加服务").FontSize(12).FontWeight(550).TextColor(d.secondary)
	})
	if button.Clicked() {
		m.AddingService = true
		m.ServiceCategory = "translate"
		m.SettingsNotice = ""
	}
}

func (m *Model) serviceGroup(c *ui.Context, d design, title, category string) {
	m.sectionTitle(c, d, title)
	services := m.servicesByCategory(category)
	if len(services) == 0 {
		ui.Row(c).FillWidth().Height(38).PaddingX(11).AlignItems(ui.Center).
			Background(d.surface).Radius(8).Children(func() {
			ui.Text(c, "暂无服务").FontSize(11).TextColor(d.muted)
		})
		return
	}
	ui.Column(c).Gap(1).Padding(2).Background(d.surface).Border(1, d.border).
		Radius(9).Children(func() {
		for i, service := range services {
			if i > 0 {
				ui.Divider(c).Background(d.divider).MarginX(10)
			}
			m.providerRow(c, d, service)
		}
	})
}

func (m *Model) servicesByCategory(category string) []domain.ServiceInstance {
	var services []domain.ServiceInstance
	for _, service := range m.Config.Services {
		definition, ok := catalog.Definition(service.ProviderID)
		if ok && definition.Category == category {
			services = append(services, service)
		}
	}
	return services
}

func (m *Model) providerRow(c *ui.Context, d design, service domain.ServiceInstance) {
	name := service.Name
	row := ui.Row(c).FillWidth().Height(42).Padding(7, 10).Gap(10).
		AlignItems(ui.Center).Radius(7).Label(name)
	if row.Hovered() {
		row.Background(d.surfaceHover)
	}
	row.Children(func() {
		providerMark(c, name, 28)
		ui.Text(c, name).Grow(1).FontSize(12).FontWeight(550).TextColor(d.text)
		if !service.Enabled {
			ui.Text(c, "已停用").FontSize(9).TextColor(d.muted)
		}
		ui.Icon(c, iconChevron).Size(13, 13).TextColor(d.muted)
	})
	if row.Clicked() {
		m.beginService(service)
	}
}

func (m *Model) addServicePage(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(30).Gap(8).AlignItems(ui.Center).Children(func() {
		back := ui.ButtonBase(c.Key("back-services")).Size(22, 22).Radius(5).Label("返回")
		if back.Hovered() {
			back = back.Background(d.surfaceHover)
		}
		back.Children(func() {
			ui.Icon(c, iconChevron).Size(10, 10).TextColor(d.secondary).Rotate(180)
		})
		if back.Clicked() {
			m.AddingService = false
		}
		ui.Text(c, "添加服务").Role(ui.RoleHeading).Level(1).
			FontSize(15).FontWeight(620).TextColor(d.text)
		ui.Spacer(c)
		m.serviceCategoryPicker(c, d)
	})
	ui.Box(c).Height(2)
	m.serviceCatalogGroup(c, d)
}

func (m *Model) serviceCategoryPicker(c *ui.Context, d design) {
	ui.Row(c).Width(168).Height(28).Shrink(0).Padding(2).Gap(2).Radius(7).
		Background(d.surface).Border(1, d.border).Children(func() {
		m.serviceCategoryTab(c, d, "translate", "翻译服务")
		m.serviceCategoryTab(c, d, "ocr", "OCR 服务")
	})
}

func (m *Model) serviceCategoryTab(c *ui.Context, d design, category, label string) {
	selected := m.ServiceCategory == category
	tab := ui.ButtonBase(c.Key("service-category-" + category)).Grow(1).Height(22).Radius(5).Label(label)
	if selected {
		tab = tab.Background(d.elevated).TextColor(d.text)
	} else if tab.Hovered() {
		tab = tab.Background(d.surfaceHover).TextColor(d.secondary)
	} else {
		tab = tab.Background(ui.Transparent).TextColor(d.muted)
	}
	tab.Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(map[bool]int{true: 600, false: 500}[selected]).
			TextColor(map[bool]ui.Color{true: d.text, false: d.muted}[selected])
	})
	if tab.Clicked() {
		m.ServiceCategory = category
	}
}

func (m *Model) serviceCatalogGroup(c *ui.Context, d design) {
	var definitions []domain.ProviderDefinition
	for _, definition := range catalog.All() {
		if definition.Category == m.ServiceCategory {
			definitions = append(definitions, definition)
		}
	}
	ui.Column(c).FillWidth().Gap(1).Padding(2).Background(d.surface).Border(1, d.border).
		Radius(8).Children(func() {
		for i, definition := range definitions {
			if i > 0 {
				ui.Divider(c).Background(d.divider).MarginX(9)
			}
			row := ui.Row(c).Key("service-catalog-"+definition.ID).FillWidth().Height(44).
				Padding(5, 9).Gap(9).AlignItems(ui.Center).Radius(6).
				Label("service-catalog-" + definition.ID)
			if row.Hovered() {
				row.Background(d.surfaceHover)
			}
			row.Children(func() {
				providerMark(c, definition.Name, 24)
				ui.Column(c).Grow(1).Gap(0).Children(func() {
					ui.Text(c, definition.Name).FontSize(11).FontWeight(580).TextColor(d.text)
					ui.Text(c, serviceSummary(definition)).FontSize(9).TextColor(d.muted)
				})
				ui.Text(c, "+").FontSize(15).FontWeight(450).TextColor(d.muted)
			})
			if row.Clicked() {
				m.beginNewService(definition)
			}
		}
	})
}

func serviceSummary(definition domain.ProviderDefinition) string {
	switch definition.ID {
	case "deepl":
		return "高精度文本翻译"
	case "zhipu":
		return "GLM 流式翻译"
	case "volcengine-ocr":
		return "截图多语言文字识别"
	default:
		return "在线服务"
	}
}

func (m *Model) serviceEditor(c *ui.Context, d design) {
	if m.ServiceDraft == nil {
		m.closeServiceEditor()
		m.servicesPage(c, d)
		return
	}
	draft := m.ServiceDraft
	definition, ok := catalog.Definition(draft.ProviderID)
	if !ok {
		m.closeServiceEditor()
		m.servicesPage(c, d)
		return
	}
	ui.Row(c).FillWidth().Height(30).Gap(8).AlignItems(ui.Center).Children(func() {
		back := ui.ButtonBase(c.Key("back-service")).Size(24, 24).Radius(6).Label("返回")
		back.Children(func() {
			ui.Icon(c, iconChevron).Size(11, 11).TextColor(d.secondary).Rotate(180)
		})
		if back.Clicked() {
			m.closeServiceEditor()
		}
		ui.Text(c, definition.Name).Role(ui.RoleHeading).Level(1).
			FontSize(19).FontWeight(650).TextColor(d.text)
		ui.Spacer(c)
		enabled := ui.Switch(c, &draft.Enabled).Label("启用")
		if enabled.Changed() {
			m.invalidateServiceValidation()
		}
	})
	if m.ServiceDraft == nil {
		return
	}

	ui.Form(c, func() {
		ui.Field(c, "名称", func() {
			input := ui.TextInput(c, &draft.Name)
			if input.Changed() {
				m.invalidateServiceValidation()
			}
		})
		for _, field := range definition.Fields {
			m.serviceField(c, d, field)
		}
	})
	if m.SettingsNotice != "" {
		ui.Text(c, m.SettingsNotice).FontSize(10).TextColor(ui.Hex("#D88B8B"))
	}
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		validationText := m.ServiceValidationMessage
		validationColor := ui.Hex("#D88B8B")
		if m.ServiceValidating {
			validationText = "正在验证…"
			validationColor = d.muted
		} else if m.ServiceValidationOK {
			validationColor = ui.Hex("#7BCB9A")
		}
		if validationText != "" {
			ui.Text(c, validationText).FontSize(10).TextColor(validationColor)
		}
		ui.Spacer(c)
		validate := ui.ButtonBase(c.Key("validate-service")).Height(28).PaddingX(12).
			Radius(6).Background(d.surface).Border(1, d.border).Label("验证")
		if m.ServiceValidating {
			validate = validate.Disabled(true).Label("验证中…")
		}
		validate.Children(func() {
			label := "验证"
			if m.ServiceValidating {
				label = "验证中…"
			}
			ui.Text(c, label).FontSize(10).FontWeight(560).TextColor(d.secondary)
		})
		if validate.Clicked() {
			m.beginServiceValidation()
		}
		deleteButton := ui.ButtonBase(c.Key("delete-service")).Height(28).PaddingX(11).
			Radius(6).Label("删除服务")
		deleteButton = deleteButton.Background(ui.Transparent).TextColor(ui.Hex("#D88B8B"))
		if deleteButton.Clicked() {
			m.deleteService()
		}
		save := ui.Button(c, "保存").Height(28).PaddingX(14).Radius(6).Label("保存服务")
		if save.Clicked() {
			m.saveService()
		}
	})
}

func (m *Model) serviceField(c *ui.Context, d design, field domain.ProviderField) {
	ui.Field(c, field.Label, func() {
		if field.Secret {
			value := m.SecretValues[field.Key]
			ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
				input := ui.TextInput(c, &value).Grow(1).Label(field.Label)
				if !m.SecretVisible[field.Key] {
					input = input.Password()
				}
				if value == "" && m.ServiceDraft.SecretRef != "" {
					input = input.Placeholder("未修改")
				}
				if input.Changed() {
					m.SecretValues[field.Key] = value
					m.SecretChanged[field.Key] = true
					m.invalidateServiceValidation()
				}
				toggleLabel := "显示 " + field.Label
				icon := iconEyeOff
				if m.SecretVisible[field.Key] {
					toggleLabel = "隐藏 " + field.Label
					icon = iconEye
				}
				toggle := ui.ButtonBase(c.Key("secret-visibility-"+field.Key)).
					Size(32, 32).Radius(7).Background(d.surface).Border(1, d.border).Label(toggleLabel)
				toggle.Children(func() {
					ui.Icon(c, icon).Size(15, 15).TextColor(d.secondary)
				})
				if toggle.Clicked() {
					m.SecretVisible[field.Key] = !m.SecretVisible[field.Key]
				}
			})
			return
		}
		value := m.ServiceOptions[field.Key]
		if field.Kind == "select" && len(field.Choices) > 0 {
			selectInput := ui.Select(c, &value, field.Choices)
			if selectInput.Changed() {
				m.ServiceOptions[field.Key] = value
				m.invalidateServiceValidation()
			}
			return
		}
		input := ui.TextInput(c, &value)
		if input.Changed() {
			m.ServiceOptions[field.Key] = value
			m.invalidateServiceValidation()
		}
	})
}

func (m *Model) ocrPage(c *ui.Context, d design) {
	m.pageHeader(c, d, "OCR")
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "截图识别")
		m.hotkeyInputRow(c, d, "全局快捷键", &m.Config.Hotkeys.OCR)
		m.textInputRow(c, d, "识别语言", &m.Config.OCRLanguage)
		m.ocrServiceRow(c, d)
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

func (m *Model) shortcutsPage(c *ui.Context, d design) {
	m.pageHeader(c, d, "快捷键")
	ui.Column(c).Gap(2).Children(func() {
		m.sectionTitle(c, d, "全局快捷键")
		m.hotkeyInputRow(c, d, "划词翻译", &m.Config.Hotkeys.Selection)
		m.hotkeyInputRow(c, d, "截图翻译", &m.Config.Hotkeys.Screenshot)
		m.hotkeyInputRow(c, d, "输入翻译", &m.Config.Hotkeys.Input)
		m.hotkeyInputRow(c, d, "截图 OCR", &m.Config.Hotkeys.OCR)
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

func (m *Model) configToggleRow(c *ui.Context, d design, name, detail string, on *bool) {
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Column(c).Grow(1).Gap(3).Children(func() {
			ui.Text(c, name).FontSize(12).TextColor(d.text)
			ui.Text(c, detail).FontSize(10).TextColor(d.muted)
		})
		toggle := ui.Switch(c, on).Label(name)
		if toggle.Changed() {
			m.savePreferences()
		}
	})
}

func (m *Model) languageRow(c *ui.Context, d design) {
	options := []string{"简体中文", "繁體中文", "英语", "日语", "韩语", "法语", "德语", "西班牙语"}
	current := languageLabel(m.Config.DefaultTarget)
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "默认目标语言").Grow(1).FontSize(12).TextColor(d.text)
		selector := ui.Select(c, &current, options).Width(150).Height(27).Label("默认目标语言")
		if selector.Changed() {
			m.Config.DefaultTarget = languageCode(current)
			m.savePreferences()
		}
	})
}

func (m *Model) preferredServiceRow(c *ui.Context, d design) {
	services := m.translationServices()
	if len(services) == 0 {
		m.valueRow(c, d, "首选服务", "", "未配置")
		return
	}
	labels := make([]string, 0, len(services))
	current := "未指定"
	for _, service := range services {
		label := service.Name
		if service.ID == m.Config.PreferredTranslationServiceID {
			current = label
		}
		labels = append(labels, label)
	}
	labels = append([]string{"未指定"}, labels...)
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "首选服务").Grow(1).FontSize(12).TextColor(d.text)
		selector := ui.Select(c, &current, labels).Width(170).Height(27).Label("首选服务")
		if selector.Changed() {
			m.Config.PreferredTranslationServiceID = ""
			for _, service := range services {
				if service.Name == current {
					m.Config.PreferredTranslationServiceID = service.ID
					break
				}
			}
			m.savePreferences()
		}
	})
}

func (m *Model) translationServices() []domain.ServiceInstance {
	return m.servicesByCategory("translate")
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
	group := ui.Row(c).Height(27).Padding(2).Gap(2).Radius(7).
		Background(d.rail).Border(1, d.divider)
	group.Children(func() {
		for i, label := range labels {
			active := selected == i
			button := ui.ButtonBase(c.Key(fmt.Sprintf("theme-%d", i))).Height(21).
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
				m.Config.Theme = []string{"light", "dark", "system"}[i]
				m.Dark = m.Config.Theme != "light"
				m.savePreferences()
			}
		}
	})
}

func (m *Model) hotkeyInputRow(c *ui.Context, d design, name string, value *string) {
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).Grow(1).FontSize(12).TextColor(d.text)
		input := ui.TextInput(c, value).Width(145).Height(27).Label(name)
		if input.Changed() {
			m.savePreferences()
		}
	})
}

func (m *Model) textInputRow(c *ui.Context, d design, name string, value *string) {
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, name).Grow(1).FontSize(12).TextColor(d.text)
		input := ui.TextInput(c, value).Width(145).Height(27).Label(name)
		if input.Changed() {
			m.savePreferences()
		}
	})
}

func (m *Model) ocrServiceRow(c *ui.Context, d design) {
	services := m.servicesByCategory("ocr")
	if len(services) == 0 {
		m.valueRow(c, d, "首选识别服务", "", "未配置")
		return
	}
	labels := make([]string, 0, len(services))
	current := services[0].Name
	for _, service := range services {
		labels = append(labels, service.Name)
		if service.ID == m.Config.OCRServiceID {
			current = service.Name
		}
	}
	ui.Row(c).FillWidth().Height(36).Padding(1, 2).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "首选识别服务").Grow(1).FontSize(12).TextColor(d.text)
		selector := ui.Select(c, &current, labels).Width(170).Height(27).Label("首选识别服务")
		if selector.Changed() {
			for _, service := range services {
				if service.Name == current {
					m.Config.OCRServiceID = service.ID
					m.savePreferences()
					break
				}
			}
		}
	})
}

func keyName(chord string) string {
	parts := strings.Split(chord, "+")
	if len(parts) == 0 {
		return ""
	}
	return strings.ToUpper(parts[len(parts)-1])
}

func languageLabel(code string) string {
	switch code {
	case "zh-Hant":
		return "繁體中文"
	case "en":
		return "英语"
	case "ja":
		return "日语"
	case "ko":
		return "韩语"
	case "fr":
		return "法语"
	case "de":
		return "德语"
	case "es":
		return "西班牙语"
	default:
		return "简体中文"
	}
}

func languageCode(label string) string {
	switch label {
	case "繁體中文":
		return "zh-Hant"
	case "英语":
		return "en"
	case "日语":
		return "ja"
	case "韩语":
		return "ko"
	case "法语":
		return "fr"
	case "德语":
		return "de"
	case "西班牙语":
		return "es"
	default:
		return "zh-Hans"
	}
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
