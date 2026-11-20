package preview

import (
	"glint/internal/domain"
	"glint/internal/providers/catalog"

	"github.com/egoist/mygo/ui"
)

const serviceInputPadding = 8

func (m *Model) serviceEditor(c *ui.Context, d design, draft *domain.ServiceInstance) {
	definition, ok := catalog.Definition(draft.ProviderID)
	if !ok {
		m.closeServiceEditor()
		return
	}
	ui.Column(c).Fill().Gap(10).Children(func() {
		m.serviceEditorHeader(c, d, definition)
		ui.Scroll(c.Key("service-form-" + draft.ID)).FillWidth().Grow(1).MinHeight(0).Children(func() {
			m.serviceForm(c, d, definition, draft)
		})
		m.serviceFooter(c, d)
	})
}

func (m *Model) serviceEditorHeader(
	c *ui.Context,
	d design,
	definition domain.ProviderDefinition,
) {
	ui.Row(c).FillWidth().Height(30).Shrink(0).AlignItems(ui.Center).Gap(9).Children(func() {
		providerMark(c, definition.Name, 24)
		ui.Text(c, definition.Name).Grow(1).MinWidth(0).SingleLine().
			FontSize(serviceTitleSize).FontWeight(560).TextColor(d.text)
	})
}

func (m *Model) serviceForm(
	c *ui.Context,
	d design,
	definition domain.ProviderDefinition,
	draft *domain.ServiceInstance,
) {
	ui.Column(c.Key("service-editor-form")).Label("服务配置表单").
		FillWidth().Padding(12).Gap(11).
		Background(d.surface).Border(1, d.border).Radius(serviceGroupRadius).Children(func() {
		for index, field := range definition.Fields {
			if index > 0 {
				ui.Divider(c).Background(d.divider)
			}
			serviceFieldBlock(c, d, field.Label, func() {
				m.serviceEditorField(c, d, field)
			})
		}
	})
}

func serviceFieldBlock(c *ui.Context, d design, label string, control func()) {
	ui.Column(c).FillWidth().Gap(5).Children(func() {
		ui.Text(c, label).FillWidth().SingleLine().
			FontSize(11).FontWeight(520).TextColor(d.secondary)
		control()
	})
}

func (m *Model) serviceEditorField(c *ui.Context, d design, field domain.ProviderField) {
	switch {
	case field.Secret:
		value := m.SecretValues[field.Key]
		if m.serviceTextInput(c, d, field.Key, field.Label, &value, true) {
			m.invalidateServiceSecrets()
			m.SecretValues[field.Key] = value
			m.SecretChanged[field.Key] = true
			m.invalidateServiceValidation()
		}
	case field.Kind == domain.ProviderFieldSelect:
		m.serviceSelect(c, d, field)
	default:
		value := m.ServiceOptions[field.Key]
		if m.serviceTextInput(c, d, field.Key, field.Label, &value, false) {
			m.ServiceOptions[field.Key] = value
			m.invalidateServiceValidation()
		}
	}
}

func (m *Model) serviceTextInput(
	c *ui.Context,
	d design,
	key domain.ProviderFieldKey,
	label string,
	value *string,
	secret bool,
) bool {
	shell := ui.Row(c.Key("service-field-"+string(key))).FillWidth().Height(serviceControlHeight).
		AlignItems(ui.Center).Background(d.rail).Border(1, d.border).Radius(serviceControlRadius)
	if secret {
		shell.Label("secret-field-"+string(key)).Padding(0, 2, 0, 0)
	}
	changed := false
	shell.Children(func() {
		visible := m.SecretVisible[key]
		input := ui.TextInputBase(c.Key("service-value-"+string(key)), value).Label(label).
			Grow(1).MinWidth(0).FillHeight().PaddingX(serviceInputPadding).
			Background(ui.Transparent).FontSize(serviceLabelSize).TextColor(d.text)
		if secret && !visible {
			input.Password()
		}
		if input.Focused() {
			shell.BorderColor(d.accent)
		}
		changed = input.Changed()
		if secret && secretVisibilityButton(c, d, key, label, visible).Clicked() {
			m.SecretVisible[key] = !visible
		}
	})
	return changed
}

func secretVisibilityButton(
	c *ui.Context,
	d design,
	key domain.ProviderFieldKey,
	field string,
	visible bool,
) ui.Element {
	label, icon := "显示 "+field, iconEye
	if visible {
		label, icon = "隐藏 "+field, iconEyeOff
	}
	button := ui.ButtonBase(c.Key("secret-visibility-"+string(key))).
		Size(26, 26).Radius(5).Label(label)
	if button.Hovered() {
		button.Background(d.surfaceHover)
	}
	button.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(d.secondary)
	})
	return button
}

func (m *Model) serviceSelect(c *ui.Context, d design, field domain.ProviderField) {
	value := m.ServiceOptions[field.Key]
	if value == "" {
		value = field.Default
	}
	selected := serviceChoiceLabel(field.Key, value)
	labels := make([]string, len(field.Choices))
	for i, choice := range field.Choices {
		labels[i] = serviceChoiceLabel(field.Key, choice)
	}
	selectInput := ui.Select(c.Key("service-value-"+field.Key), &selected, labels).
		FillWidth().Height(serviceControlHeight).PaddingX(9).Radius(serviceControlRadius).
		Background(d.rail).Border(1, d.border).FontSize(serviceLabelSize).Label(field.Label)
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

func serviceChoiceLabel(field domain.ProviderFieldKey, value string) string {
	if field == domain.FieldMode {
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
	ui.Column(c.Key("service-action-bar")).Label("服务操作").
		FillWidth().Shrink(0).PaddingY(1).Gap(7).Children(func() {
		ui.Divider(c).Background(d.divider)
		if m.SettingsNotice != "" {
			serviceMessage(c, "service-save-notice", m.SettingsNotice, d.errorText)
		}
		if m.ServiceSecretsLoading {
			serviceMessage(c, "service-secrets-loading", "正在读取服务密钥…", d.secondary)
		}
		if m.ServiceValidationMessage != "" {
			ink := d.errorText
			if m.ServiceValidationOK {
				ink = d.success
			}
			serviceMessage(c, "service-validation-result", m.ServiceValidationMessage, ink)
		}
		actionsDisabled := m.ServiceValidating || m.ServiceSecretsLoading || m.storedCredentialUnavailable()
		ui.Row(c).FillWidth().Height(serviceControlHeight).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Spacer(c)
			label := "验证"
			if m.ServiceValidating {
				label = "验证中…"
			}
			if serviceActionButton(c, d, "validate-service", label, false, actionsDisabled).Clicked() {
				m.beginServiceValidation()
			}
			if serviceActionButton(c, d, "save-service", "保存", true, actionsDisabled || !m.serviceDirty()).Clicked() {
				m.saveService()
			}
		})
	})
}

func serviceMessage(c *ui.Context, key, message string, ink ui.Color) {
	ui.Text(c.Key(key), message).FillWidth().MaxLines(2).Role(ui.RoleStatus).
		FontSize(serviceSecondarySize).TextColor(ink)
}

func serviceActionButton(c *ui.Context, d design, key, label string, primary, disabled bool) ui.Element {
	button := ui.ButtonBase(c.Key(key)).Size(74, serviceControlHeight).Radius(serviceControlRadius).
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
