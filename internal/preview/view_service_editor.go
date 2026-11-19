package preview

import (
	"glint/internal/domain"
	"glint/internal/providers/catalog"

	"github.com/egoist/mygo/ui"
)

const (
	serviceFieldLabelWidth = 92
	serviceInputPadding    = 9
)

func (m *Model) serviceEditor(c *ui.Context, d design, draft *domain.ServiceInstance) {
	definition, _ := catalog.Definition(draft.ProviderID)
	serviceHeader(c, d, definition.Name, func() {
		if serviceBackButton(c, d, "back-service").Clicked() {
			adding := !m.servicePersisted
			m.closeServiceEditor()
			m.addingService = adding
		}
		providerMark(c, definition.Name, 24)
	}, func() {
		ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "启用").FontSize(serviceLabelSize).TextColor(d.secondary)
			if ui.Switch(c, &draft.Enabled).Label("启用").Changed() {
				m.invalidateServiceValidation()
			}
		})
	})
	if m.ServiceDraft == nil {
		return
	}

	ui.Scroll(c.Key("service-form-" + draft.ID)).FillWidth().Grow(1).MinHeight(0).Children(func() {
		m.serviceForm(c, d, definition, draft)
	})
	m.serviceFooter(c, d)
}

func (m *Model) serviceForm(c *ui.Context, d design, definition domain.ProviderDefinition, draft *domain.ServiceInstance) {
	ui.Column(c).FillWidth().PaddingY(2).Gap(12).Children(func() {
		serviceFieldRow(c, d, "服务名称", func() {
			if m.serviceTextInput(c, d, "name", "服务名称", &draft.Name, false) {
				m.invalidateServiceValidation()
			}
		})
		ui.Divider(c).Background(d.divider)
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			serviceSectionTitle(c, d, "连接")
			for _, field := range definition.Fields {
				if field.Secret {
					m.serviceEditorField(c, d, field)
				}
			}
			for _, field := range definition.Fields {
				if field.Key == "endpoint" {
					m.serviceEditorField(c, d, field)
				}
			}
		})
		var parameters []domain.ProviderField
		for _, field := range definition.Fields {
			if !field.Secret && field.Key != "endpoint" {
				parameters = append(parameters, field)
			}
		}
		if len(parameters) > 0 {
			ui.Divider(c).Background(d.divider)
			ui.Column(c).FillWidth().Gap(6).Children(func() {
				serviceSectionTitle(c, d, "参数")
				for _, field := range parameters {
					m.serviceEditorField(c, d, field)
				}
			})
		}
	})
}

func serviceFieldRow(c *ui.Context, d design, label string, control func()) {
	ui.Row(c).FillWidth().MinHeight(serviceControlHeight).AlignItems(ui.Center).Gap(12).Children(func() {
		ui.Text(c, label).Width(serviceFieldLabelWidth).Shrink(0).
			FontSize(serviceLabelSize).TextColor(d.text)
		ui.Box(c).Grow(1).MinWidth(0).Children(control)
	})
}

func (m *Model) serviceEditorField(c *ui.Context, d design, field domain.ProviderField) {
	serviceFieldRow(c, d, field.Label, func() {
		switch {
		case field.Secret:
			value := m.SecretValues[field.Key]
			if m.serviceTextInput(c, d, field.Key, field.Label, &value, true) {
				m.SecretValues[field.Key] = value
				m.SecretChanged[field.Key] = true
				m.invalidateServiceValidation()
			}
		case field.Kind == "select":
			m.serviceSelect(c, d, field)
		default:
			value := m.ServiceOptions[field.Key]
			if m.serviceTextInput(c, d, field.Key, field.Label, &value, false) {
				m.ServiceOptions[field.Key] = value
				m.invalidateServiceValidation()
			}
		}
	})
}

func (m *Model) serviceTextInput(c *ui.Context, d design, key, label string, value *string, secret bool) bool {
	shell := ui.Row(c.Key("service-field-"+key)).FillWidth().Height(serviceControlHeight).
		AlignItems(ui.Center).Background(d.surface).Border(1, d.border).Radius(serviceControlRadius)
	if secret {
		shell.Label("secret-field-"+key).Padding(0, 2, 0, 0)
	}
	changed := false
	shell.Children(func() {
		visible := m.SecretVisible[key]
		input := ui.TextInputBase(c.Key("service-value-"+key), value).Label(label).
			Grow(1).MinWidth(0).FillHeight().PaddingX(serviceInputPadding).
			FontSize(serviceLabelSize).TextColor(d.text)
		if secret && !visible {
			input.Password()
		}
		if input.Focused() {
			shell.BorderColor(d.accent)
		} else if !secret && *value != "" {
			input.TextColor(ui.Transparent)
			ui.Row(c).Absolute().Top(0).Bottom(0).Left(serviceInputPadding).Right(serviceInputPadding).
				AlignItems(ui.Center).IgnoreInput(true).Children(func() {
				ui.Text(c, *value).FillWidth().MinWidth(0).SingleLine().Role(ui.RoleNone).
					FontSize(serviceLabelSize).TextColor(d.text)
			})
		}
		changed = input.Changed()
		if secret && secretVisibilityButton(c, d, key, label, visible).Clicked() {
			m.SecretVisible[key] = !visible
		}
	})
	return changed
}

func secretVisibilityButton(c *ui.Context, d design, key, field string, visible bool) ui.Element {
	label, icon := "显示 "+field, iconEye
	if visible {
		label, icon = "隐藏 "+field, iconEyeOff
	}
	button := ui.ButtonBase(c.Key("secret-visibility-"+key)).
		Size(26, 26).Radius(5).Label(label)
	if button.Hovered() {
		button.Background(d.surfaceHover)
	}
	button.Children(func() {
		ui.Icon(c, icon).Size(15, 15).TextColor(d.secondary)
	})
	return button
}

func (m *Model) serviceSelect(c *ui.Context, d design, field domain.ProviderField) {
	value := m.ServiceOptions[field.Key]
	if value == "" {
		value = optionText(field.Default)
	}
	selected := serviceChoiceLabel(field.Key, value)
	labels := make([]string, len(field.Choices))
	for i, choice := range field.Choices {
		labels[i] = serviceChoiceLabel(field.Key, choice)
	}
	selectInput := ui.Select(c.Key("service-value-"+field.Key), &selected, labels).
		FillWidth().Height(serviceControlHeight).PaddingX(10).Radius(serviceControlRadius).
		Border(1, d.border).FontSize(serviceLabelSize).Label(field.Label)
	if selectInput.Changed() {
		for i, label := range labels {
			if label == selected {
				m.ServiceOptions[field.Key] = field.Choices[i]
				m.invalidateServiceValidation()
				break
			}
		}
	}
}

func serviceChoiceLabel(field, value string) string {
	if field == "mode" {
		switch value {
		case "default":
			return "通用"
		case "text_block":
			return "文本块"
		}
	}
	return value
}

func (m *Model) serviceFooter(c *ui.Context, d design) {
	ui.Column(c).FillWidth().Shrink(0).Gap(8).Children(func() {
		ui.Divider(c).Background(d.divider)
		if m.SettingsNotice != "" {
			serviceMessage(c, "service-save-notice", m.SettingsNotice, d.errorText)
		}
		if m.ServiceValidationMessage != "" {
			ink := d.errorText
			if m.ServiceValidationOK {
				ink = d.success
			}
			serviceMessage(c, "service-validation-result", m.ServiceValidationMessage, ink)
		}
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if m.servicePersisted && deleteServiceButton(c, d).Clicked() {
				m.deleteService()
				return
			}
			ui.Spacer(c)
			label := "验证"
			if m.ServiceValidating {
				label = "验证中…"
			}
			if serviceActionButton(c, d, "validate-service", label, false, m.ServiceValidating).Clicked() {
				m.beginServiceValidation()
			}
			if serviceActionButton(c, d, "save-service", "保存", true, m.ServiceValidating || !m.serviceDirty()).Clicked() {
				m.saveService()
			}
		})
	})
}

func serviceMessage(c *ui.Context, key, message string, ink ui.Color) {
	ui.Text(c.Key(key), message).FillWidth().MaxLines(2).Role(ui.RoleStatus).
		FontSize(serviceSecondarySize).TextColor(ink)
}

func deleteServiceButton(c *ui.Context, d design) ui.Element {
	button := ui.ButtonBase(c.Key("delete-service")).Height(serviceControlHeight).
		PaddingX(8).Radius(serviceControlRadius).Label("删除服务")
	if button.Hovered() {
		button.Background(d.surfaceHover)
	}
	button.Children(func() {
		ui.Text(c, "删除服务").FontSize(serviceLabelSize).FontWeight(500).TextColor(d.errorText)
	})
	return button
}

func serviceActionButton(c *ui.Context, d design, key, label string, primary, disabled bool) ui.Element {
	button := ui.ButtonBase(c.Key(key)).Size(76, serviceControlHeight).Radius(serviceControlRadius).
		Label(label).Disabled(disabled)
	background, ink := d.elevated, d.text
	switch {
	case disabled:
		background, ink = d.surface.Mix(d.background, 0.4), d.muted
	case primary:
		background, ink = d.accent, d.background
		if button.Hovered() {
			background = background.Mix(ink, 0.12)
		}
	case button.Hovered():
		background = d.surfaceHover
	}
	if !disabled && button.Pressed() {
		background = background.Mix(ink, 0.16)
	}
	button.Background(background).Children(func() {
		ui.Text(c, label).FontSize(serviceLabelSize).FontWeight(550).TextColor(ink)
	})
	return button
}
