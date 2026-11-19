package preview

import (
	"glint/internal/domain"
	"glint/internal/providers/catalog"

	"github.com/egoist/mygo/ui"
)

func (m *Model) servicesPage(c *ui.Context, d design) {
	if m.ServiceEditing {
		m.serviceEditor(c, d)
		return
	}
	if m.AddingService {
		m.addServicePage(c, d)
		return
	}
	ui.Row(c).FillWidth().Height(28).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "服务").Role(ui.RoleHeading).Level(1).
			FontSize(19).FontWeight(650).TextColor(d.text)
		ui.Spacer(c)
		add := ui.ButtonBase(c.Key("add-service")).Height(26).PaddingX(10).Radius(6).
			Label("添加服务")
		if add.Hovered() {
			add = add.Background(d.surfaceHover)
		}
		add.Children(func() {
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "+").FontSize(11).TextColor(d.secondary)
				ui.Text(c, "添加服务").FontSize(10).FontWeight(550).TextColor(d.secondary)
			})
		})
		if add.Clicked() {
			m.AddingService = true
			m.ServiceCategory = "translate"
			m.SettingsNotice = ""
		}
	})
	m.serviceGroup(c, d, "翻译服务", "translate")
	m.serviceGroup(c, d, "OCR 服务", "ocr")
}

func (m *Model) serviceGroup(c *ui.Context, d design, title, category string) {
	m.sectionTitle(c, d, title)
	services := m.servicesByCategory(category)
	if len(services) == 0 {
		ui.Row(c).FillWidth().Height(44).PaddingX(12).AlignItems(ui.Center).
			Background(d.surface).Border(1, d.divider).Radius(9).Children(func() {
			ui.Text(c, "尚未添加服务").FontSize(10).TextColor(d.muted)
		})
		return
	}
	ui.Column(c).FillWidth().Gap(1).Padding(2).Background(d.surface).
		Border(1, d.divider).Radius(9).Children(func() {
		for index, service := range services {
			if index > 0 {
				ui.Divider(c).Background(d.divider).MarginX(11)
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

func (m *Model) enabledTranslationServices() []domain.ServiceInstance {
	var services []domain.ServiceInstance
	for _, service := range m.Config.Services {
		definition, ok := catalog.Definition(service.ProviderID)
		if ok && definition.Category == "translate" && service.Enabled {
			services = append(services, service)
		}
	}
	return services
}

func (m *Model) providerRow(c *ui.Context, d design, service domain.ServiceInstance) {
	row := ui.Row(c).FillWidth().Height(46).Padding(6, 10).Gap(10).
		AlignItems(ui.Center).Radius(7).Label(service.Name)
	if row.Hovered() {
		row.Background(d.surfaceHover)
	}
	row.Children(func() {
		providerMark(c, service.Name, 28)
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Text(c, service.Name).FontSize(12).FontWeight(580).TextColor(d.text)
			status := "已启用"
			color := d.success
			if !service.Enabled {
				status = "已停用"
				color = d.muted
			}
			ui.Text(c, status).FontSize(9).TextColor(color)
		})
		ui.Icon(c, iconChevron).Size(12, 12).TextColor(d.muted)
	})
	if row.Clicked() {
		m.beginService(service)
	}
}

func (m *Model) addServicePage(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(30).Gap(8).AlignItems(ui.Center).Children(func() {
		back := ui.ButtonBase(c.Key("back-services")).Size(24, 24).Radius(5).Label("返回")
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
			FontSize(16).FontWeight(620).TextColor(d.text)
		ui.Spacer(c)
		m.serviceCategoryPicker(c, d)
	})
	m.serviceCatalogGroup(c, d)
}

func (m *Model) serviceCategoryPicker(c *ui.Context, d design) {
	ui.Row(c).Width(168).Height(28).Shrink(0).Padding(2).Gap(2).Radius(7).
		Background(d.surface).Border(1, d.divider).Children(func() {
		m.serviceCategoryTab(c, d, "translate", "翻译服务")
		m.serviceCategoryTab(c, d, "ocr", "OCR 服务")
	})
}

func (m *Model) serviceCategoryTab(c *ui.Context, d design, category, label string) {
	selected := m.ServiceCategory == category
	tab := ui.ButtonBase(c.Key("service-category-" + category)).
		Grow(1).Height(22).Radius(5).Label(label)
	if selected {
		tab = tab.Background(d.elevated).TextColor(d.text)
	} else if tab.Hovered() {
		tab = tab.Background(d.surfaceHover)
	}
	tab.Children(func() {
		color := d.muted
		weight := 500
		if selected {
			color = d.text
			weight = 620
		}
		ui.Text(c, label).FontSize(10).FontWeight(weight).TextColor(color)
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
	ui.Column(c).FillWidth().Gap(1).Padding(2).Background(d.surface).
		Border(1, d.divider).Radius(9).Children(func() {
		for index, definition := range definitions {
			if index > 0 {
				ui.Divider(c).Background(d.divider).MarginX(10)
			}
			row := ui.Row(c).Key("service-catalog-"+definition.ID).FillWidth().Height(44).
				Padding(5, 9).Gap(9).AlignItems(ui.Center).Radius(7).
				Label("service-catalog-" + definition.ID)
			if row.Hovered() {
				row.Background(d.surfaceHover)
			}
			row.Children(func() {
				providerMark(c, definition.Name, 26)
				ui.Column(c).Grow(1).Gap(1).Children(func() {
					ui.Text(c, definition.Name).FontSize(11).FontWeight(590).TextColor(d.text)
					ui.Text(c, serviceSummary(definition)).FontSize(9).TextColor(d.muted)
				})
				ui.Row(c).Height(22).PaddingX(8).AlignItems(ui.Center).Radius(5).
					Background(d.elevated).Children(func() {
					ui.Text(c, "添加").FontSize(9).FontWeight(560).TextColor(d.secondary)
				})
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
	ui.Column(c).FillWidth().Fill().Gap(12).Children(func() {
		m.serviceEditorHeader(c, d, definition, draft)
		if m.ServiceDraft == nil {
			return
		}
		ui.Scroll(c).Grow(1).MinHeight(0).Scrollbars(false).Children(func() {
			ui.Column(c).FillWidth().Gap(14).PaddingY(2).Children(func() {
				m.serviceEditorSection(c, d, "基本信息", func() {
					m.serviceTextField(c, d, "服务名称", draft, &draft.Name)
				})
				m.serviceEditorFields(c, d, definition, false)
				m.serviceEditorFields(c, d, definition, true)
			})
		})
		if m.SettingsNotice != "" {
			ui.Text(c, m.SettingsNotice).FillWidth().FontSize(9).
				FixedLineHeight(13).TextColor(ui.Hex("#D88B8B"))
		}
		m.serviceActions(c, d)
	})
}

func (m *Model) serviceEditorHeader(
	c *ui.Context,
	d design,
	definition domain.ProviderDefinition,
	draft *domain.ServiceInstance,
) {
	ui.Row(c).FillWidth().Height(38).Gap(9).AlignItems(ui.Center).Children(func() {
		back := ui.ButtonBase(c.Key("back-service")).Size(24, 24).Radius(6).Label("返回")
		if back.Hovered() {
			back = back.Background(d.surfaceHover)
		}
		back.Children(func() {
			ui.Icon(c, iconChevron).Size(10, 10).TextColor(d.secondary).Rotate(180)
		})
		if back.Clicked() {
			m.closeServiceEditor()
		}
		providerMark(c, definition.Name, 28)
		ui.Column(c).Grow(1).Gap(1).Children(func() {
			ui.Text(c, draft.Name).Role(ui.RoleHeading).Level(1).
				FontSize(16).FontWeight(640).TextColor(d.text)
			if draft.Name != definition.Name {
				ui.Text(c, definition.Name).FontSize(9).TextColor(d.muted)
			}
		})
		enabled := ui.Switch(c, &draft.Enabled).Label("启用")
		if enabled.Changed() {
			m.invalidateServiceValidation()
		}
	})
}

func (m *Model) serviceEditorSection(c *ui.Context, d design, title string, content func()) {
	ui.Column(c).FillWidth().Gap(7).Children(func() {
		ui.Text(c, title).FontSize(9).FontWeight(620).LetterSpacing(0.5).TextColor(d.muted)
		content()
	})
}

func (m *Model) serviceEditorFields(
	c *ui.Context,
	d design,
	definition domain.ProviderDefinition,
	secret bool,
) {
	hasFields := false
	for _, field := range definition.Fields {
		if field.Secret == secret {
			hasFields = true
			break
		}
	}
	if !hasFields {
		return
	}
	title := "连接配置"
	if secret {
		title = "凭据"
	}
	m.serviceEditorSection(c, d, title, func() {
		ui.Column(c).FillWidth().Gap(10).Children(func() {
			for _, field := range definition.Fields {
				if field.Secret == secret {
					m.serviceField(c, d, field)
				}
			}
		})
	})
}

func (m *Model) serviceTextField(
	c *ui.Context,
	d design,
	label string,
	owner *domain.ServiceInstance,
	value *string,
) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(d.secondary)
		shell := ui.Row(c).FillWidth().Height(32).PaddingX(10).
			Background(d.surface).Border(1, d.divider).Radius(7)
		shell.Children(func() {
			input := ui.TextInputBase(c, value).Fill().FontSize(11).Label(label).TextColor(d.text)
			if input.Changed() && owner == m.ServiceDraft {
				m.invalidateServiceValidation()
			}
		})
	})
}

func (m *Model) serviceField(c *ui.Context, d design, field domain.ProviderField) {
	if field.Secret {
		m.secretField(c, d, field)
		return
	}
	value := m.ServiceOptions[field.Key]
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, field.Label).Grow(1).FontSize(10).TextColor(d.secondary)
			if !field.Required {
				ui.Text(c, "可选").FontSize(8).TextColor(d.muted)
			}
		})
		if field.Kind == "select" && len(field.Choices) > 0 {
			selectInput := ui.Select(c, &value, field.Choices).
				FillWidth().Height(32).Label(field.Label)
			if selectInput.Changed() {
				m.ServiceOptions[field.Key] = value
				m.invalidateServiceValidation()
			}
			return
		}
		ui.Row(c).FillWidth().Height(32).PaddingX(10).Background(d.surface).
			Border(1, d.divider).Radius(7).Children(func() {
			input := ui.TextInputBase(c, &value).Fill().FontSize(11).Label(field.Label).TextColor(d.text)
			if input.Changed() {
				m.ServiceOptions[field.Key] = value
				m.invalidateServiceValidation()
			}
		})
	})
}

func (m *Model) secretField(c *ui.Context, d design, field domain.ProviderField) {
	value := m.SecretValues[field.Key]
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, field.Label).FontSize(10).TextColor(d.secondary)
		shellLabel := "secret-field-" + field.Key
		ui.Row(c).Key(shellLabel).Label(shellLabel).
			FillWidth().Height(32).Padding(1, 1, 1, 9).
			Background(d.surface).Border(1, d.divider).Radius(7).Children(func() {
			input := ui.TextInputBase(c, &value).Fill().FontSize(11).Label(field.Label).TextColor(d.text)
			if !m.SecretVisible[field.Key] {
				input = input.Password()
			}
			if input.Changed() {
				m.SecretValues[field.Key] = value
				m.SecretChanged[field.Key] = true
				m.invalidateServiceValidation()
			}
			visible := m.SecretVisible[field.Key]
			label := "显示 " + field.Label
			icon := iconEyeOff
			if visible {
				label = "隐藏 " + field.Label
				icon = iconEye
			}
			toggle := ui.ButtonBase(c.Key("secret-visibility-"+field.Key)).
				Size(30, 30).Radius(6).Background(ui.Transparent).Label(label)
			if toggle.Hovered() {
				toggle = toggle.Background(d.surfaceHover)
			}
			toggle.Children(func() {
				ui.Icon(c, icon).Size(14, 14).TextColor(d.muted)
			})
			if toggle.Clicked() {
				m.SecretVisible[field.Key] = !visible
			}
		})
	})
}

func (m *Model) serviceActions(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(32).Gap(8).AlignItems(ui.Center).Children(func() {
		if m.servicePersisted {
			remove := ui.ButtonBase(c.Key("delete-service")).Height(32).PaddingX(8).
				Radius(7).Label("删除")
			remove = remove.Background(ui.Transparent)
			remove.Children(func() {
				ui.Text(c, "删除").FontSize(11).FontWeight(540).TextColor(ui.Hex("#D88B8B"))
			})
			if remove.Clicked() {
				m.deleteService()
			}
		}
		if m.ServiceValidationMessage != "" {
			color := ui.Hex("#D88B8B")
			if m.ServiceValidationOK {
				color = d.success
			}
			ui.Text(c, m.ServiceValidationMessage).FontSize(9).TextColor(color)
		}
		ui.Spacer(c)
		validateLabel := "验证"
		if m.ServiceValidating {
			validateLabel = "验证中…"
		}
		validate := serviceActionButton(c, d, "validate-service", validateLabel, false, m.ServiceValidating)
		if validate.Clicked() {
			m.beginServiceValidation()
		}
		save := serviceActionButton(c, d, "save-service", "保存", true, !m.serviceDirty() || m.ServiceValidating)
		if save.Clicked() {
			m.saveService()
		}
	})
}

func serviceActionButton(
	c *ui.Context,
	d design,
	key string,
	label string,
	primary bool,
	disabled bool,
) ui.Element {
	button := ui.ButtonBase(c.Key(key)).Height(32).PaddingX(13).Radius(7).
		Label(label).Disabled(disabled)
	background := d.elevated
	text := d.secondary
	if disabled {
		background = d.surface
		text = d.muted
	} else if primary {
		background = d.accent
		text = d.background
	}
	button = button.Background(background)
	button.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(590).TextColor(text)
	})
	return button
}
