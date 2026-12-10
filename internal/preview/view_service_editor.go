package preview

import (
	"glint/internal/domain"
	"glint/internal/i18n"
	"glint/internal/providers/catalog"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const serviceInputPadding = 10

func (m *Model) serviceEditor(d design, draft *domain.ServiceInstance) {
	definition, ok := catalog.Definition(draft.ProviderID)
	if !ok {
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(12)).Children(func() {
		m.serviceEditorHeader(d, definition)
		ui.ScrollView().Key("service-form-"+draft.ID).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			m.serviceForm(d, definition)
		})
		m.serviceFooter(d)
	})
}

func (m *Model) serviceEditorHeader(

	d design,
	definition domain.ProviderDefinition,
) {
	t := m.messages()
	ui.Row().Style(s.Width(s.Fill), s.Height(30), s.NoShrink(true), s.Align(s.Center), s.Gap(10)).Children(func() {
		providerMark(d, definition.Name, 26)

		ui.Text(t.ProviderName(string(definition.ID), definition.Name)).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(14), s.FontWeight(600), s.LetterSpacing(-0.1), s.TextColor(d.text))
	})
}

func (m *Model) serviceForm(

	d design,
	definition domain.ProviderDefinition,
) {
	t := m.messages()
	form := ui.Column().Key("service-editor-form").Label(t.ServiceFormLabel).
		Style(s.Width(s.Fill), s.Padding(14), s.Gap(12), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Radius(serviceGroupRadius))
	applyCardElevation(form, d).Children(func() {
		for index, field := range definition.Fields {
			if index > 0 {

				ui.Divider().Style(s.Background(d.divider))
			}
			label := t.ProviderFieldLabel(string(field.Key), field.Label)
			serviceFieldBlock(d, label, func() {
				m.serviceEditorField(d, field, label)
			})
		}
	})
}

func serviceFieldBlock(d design, label string, control func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {

		ui.Text(label).Style(s.Width(s.Fill), s.SingleLine(true), s.FontSize(11.5), s.FontWeight(540), s.TextColor(d.secondary))
		control()
	})
}

func (m *Model) serviceEditorField(d design, field domain.ProviderField, label string) {
	switch {
	case field.Secret:
		value := ui.NewSignal(m.SecretValues[field.Key])
		m.serviceTextInput(d, field.Key, label, value, true).OnChange(func() {
			m.invalidateServiceSecrets()
			m.SecretValues[field.Key] = value.Peek()
			m.SecretChanged[field.Key] = true
			m.invalidateServiceValidation()
		})
	case field.Kind == domain.ProviderFieldSelect:
		m.serviceSelect(d, field, label)
	default:
		value := ui.NewSignal(m.ServiceOptions[field.Key])
		m.serviceTextInput(d, field.Key, label, value, false).OnChange(func() {
			m.ServiceOptions[field.Key] = value.Peek()
			m.invalidateServiceValidation()
		})
	}
}

func (m *Model) serviceTextInput(d design, key domain.ProviderFieldKey, label string, value *ui.Signal[string], secret bool) *ui.TextInputElement {
	visible := ui.NewSignal(m.SecretVisible[key])
	focused := ui.NewSignal(false)
	shell := ui.Row().Key("service-field-"+string(key)).Style(s.Width(s.Fill), s.Height(serviceControlHeight),
		s.Align(s.Center), s.Background(d.inputBg), s.Radius(serviceControlRadius), s.BorderWidth(1),
		s.BorderColor(d.border), s.Hover(s.BorderColor(d.borderStrong)),
		s.When(focused, s.BorderColor(d.accent), s.Shadow(s.BoxShadow{Spread: 2, Color: d.accentQuiet})), buttonMotion)
	if secret {
		shell.Label("secret-field-" + string(key)).Style(s.PaddingRight(3))
	}
	var input *ui.TextInputElement
	shell.Children(func() {
		input = ui.TextInputBase(value)
		input.Element.Key("service-value-"+string(key)).Label(label).
			Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, serviceInputPadding), s.Background(s.Transparent),
				s.CaretColor(d.accent), s.FontSize(serviceLabelSize), s.TextColor(d.text)).
			OnFocus(func(on bool) { focused.Set(on) })
		if secret {
			input.Password(func() bool { return !visible.Get() })
			secretVisibilityButton(d, m.messages(), key, label, visible).OnClick(func() {
				on := !visible.Peek()
				m.SecretVisible[key] = on
				visible.Set(on)
			})
		}
	})
	return input
}

func secretVisibilityButton(d design, t i18n.Messages, key domain.ProviderFieldKey, field string, visible *ui.Signal[bool]) ui.Element {
	button := ui.ButtonBase().Key("secret-visibility-"+string(key)).Label(func() string {
		if visible.Get() {
			return t.HideFieldLabel(field)
		}
		return t.ShowFieldLabel(field)
	}).Style(s.Width(26), s.Height(26), s.Radius(5), s.Cursor(s.CursorPointer), s.TextColor(d.muted),
		s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
		s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text)), buttonMotion)
	button.Children(func() {
		ui.Icon(func() *ui.SVG {
			if visible.Get() {
				return iconEyeOff
			}
			return iconEye
		}).Style(s.Width(14), s.Height(14)).ContentTransition(iconSwapTransition)
	})
	return button
}

func (m *Model) serviceSelect(d design, field domain.ProviderField, fieldLabel string) {
	t := m.messages()
	value := m.ServiceOptions[field.Key]
	if value == "" {
		value = field.Default
	}
	selected := ui.NewSignal(serviceChoiceLabel(t, field.Key, value))
	labels := make([]string, len(field.Choices))
	for i, choice := range field.Choices {
		labels[i] = serviceChoiceLabel(t, field.Key, choice)
	}
	ui.Select(selected, labels).Key("service-value-"+field.Key).Label(fieldLabel).
		Style(s.Width(s.Fill), s.Height(serviceControlHeight), s.Padding(0, 10), s.Radius(serviceControlRadius),
			s.Background(d.inputBg), s.BorderWidth(1), s.BorderColor(d.border), s.Cursor(s.CursorPointer), s.FontSize(serviceLabelSize)).
		OnChange(func() {
			for i, label := range labels {
				if label == selected.Peek() {
					m.ServiceOptions[field.Key] = field.Choices[i]
					m.invalidateServiceValidation()
					return
				}
			}
		})
}

func serviceChoiceLabel(t i18n.Messages, field domain.ProviderFieldKey, value string) string {
	if field == domain.FieldMode {
		switch value {
		case "default":
			return t.ModeGeneral
		case "text_block":
			return t.ModeTextBlock
		}
	}
	return value
}

func (m *Model) serviceFooter(d design) {
	t := m.messages()
	ui.Column().Key("service-action-bar").Label(t.ServiceActionsLabel).
		Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(2, 0), s.Gap(8)).Children(func() {
		ui.Divider().Style(s.Background(d.divider))
		ui.Dynamic(func() {
			m.serviceStatus.Get()
			if m.SettingsNotice != "" {
				statusPill("service-save-notice", m.SettingsNotice, d.errorText, d.errorQuiet, d.errorText)
			}
			if m.ServiceSecretsLoading {
				statusPill("service-secrets-loading", t.LoadingSecrets, d.accentSoft, d.accentQuiet, d.secondary)
			}
			if m.ServiceValidationMessage != "" {
				if m.ServiceValidationOK {
					statusPill("service-validation-result", m.ServiceValidationMessage, d.success, d.successQuiet, d.success)
				} else {
					statusPill("service-validation-result", m.ServiceValidationMessage, d.errorText, d.errorQuiet, d.errorText)
				}
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Height(serviceControlHeight), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Spacer()
			disabled := func() bool {
				m.serviceStatus.Get()
				return m.ServiceValidating || m.ServiceSecretsLoading || m.storedCredentialUnavailable()
			}
			label := func() string {
				m.serviceStatus.Get()
				if m.ServiceValidating {
					return t.Validating
				}
				return t.Validate
			}
			serviceActionButton(d, "validate-service", label, false, disabled).OnClick(m.beginServiceValidation)
			serviceActionButton(d, "save-service", func() string { return t.Save }, true,
				func() bool { return disabled() || !m.serviceDirty() }).OnClick(m.saveService)
		})
	})
}

func serviceActionButton(d design, key string, label func() string, primary bool, disabled func() bool) ui.Element {
	bg, border, ink := d.elevated, d.borderStrong, d.text
	hover, pressed, hoverBorder := d.surfaceHover, d.surfaceActive, d.borderStrong.Mix(d.text, 0.14)
	if primary {
		bg, border, ink = d.accent, d.accentHover, d.accentText
		hover, pressed, hoverBorder = d.accentHover, d.accentPressed, d.accentHover
	}
	button := ui.ButtonBase().Key(key).Label(label).Disabled(disabled).
		Style(s.Width(78), s.Height(serviceControlHeight), s.Radius(serviceControlRadius), s.Cursor(s.CursorPointer),
			s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.TextColor(ink),
			s.Hover(s.Background(hover), s.BorderColor(hoverBorder)), s.Pressed(s.Background(pressed), s.Scale(0.975)),
			s.Disabled(s.Background(d.surface), s.BorderColor(d.divider), s.TextColor(d.muted)), buttonPressMotion)
	applyCardElevation(button, d).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(560))
	})
	return button
}
