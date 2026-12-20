package preview

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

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
		ui.ScrollView().Key("service-form-"+draft.ID).Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			m.serviceForm(d, definition)
		})
		m.serviceFooter(d)
		m.serviceModelToast(d)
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
				m.serviceEditorField(d, definition, field, label)
			})
		}
	})
}

func serviceFieldBlock(d design, label string, control func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {

		ui.Text(label).Style(s.Width(s.Fill), s.SingleLine(true), s.FontSize(12), s.FontWeight(540), s.TextColor(d.secondary))
		control()
	})
}

func (m *Model) serviceEditorField(
	d design,
	definition domain.ProviderDefinition,
	field domain.ProviderField,
	label string,
) {
	switch {
	case field.Secret:
		value := ui.NewSignal(m.SecretValues[field.Key])
		m.serviceTextInput(d, field.Key, label, value, true).OnChange(func() {
			m.invalidateServiceSecrets()
			m.SecretValues[field.Key] = value.Peek()
			m.SecretChanged[field.Key] = true
			if catalog.SupportsModelDiscovery(definition.ID) && field.Key == domain.FieldAPIKey {
				m.invalidateServiceModels()
			}
			m.invalidateServiceValidation()
		})
	case definition.ID == domain.ProviderOpenAI && field.Key == domain.FieldProtocol:
		m.serviceProtocolControl(d, field, label)
	case catalog.SupportsModelDiscovery(definition.ID) && field.Key == domain.FieldModel:
		m.serviceModelField(d, label)
	case field.Kind == domain.ProviderFieldSelect:
		m.serviceSelect(d, field, label)
	default:
		value := ui.NewSignal(m.ServiceOptions[field.Key])
		m.serviceTextInput(d, field.Key, label, value, false).OnChange(func() {
			m.ServiceOptions[field.Key] = value.Peek()
			if definition.ID == domain.ProviderOpenAI && field.Key == domain.FieldBaseURL {
				m.invalidateServiceModels()
			}
			m.invalidateServiceValidation()
		})
	}
}

func (m *Model) serviceTextInput(d design, key domain.ProviderFieldKey, label string, value *ui.Signal[string], secret bool) *ui.TextInputElement {
	visible := ui.NewSignal(m.SecretVisible[key])
	shell, focused := serviceInputShell(d, key)
	if secret {
		shell.Label("secret-field-" + string(key)).Style(s.PaddingRight(3))
	}
	var input *ui.TextInputElement
	shell.Children(func() {
		viewport := m.serviceInputViewport(key)
		viewport.Children(func() {
			input = ui.TextInputBase(value)
			input.Element.Key("service-value-"+string(key)).Label(label).
				Style(s.Width(s.Fill), s.MinWidth(func() float32 {
					return serviceInputContentWidth(value.Peek(), secret && !visible.Get())
				}), s.Height(s.Fill),
					s.Padding(0, serviceInputPadding), s.Background(s.Transparent),
					s.CaretColor(d.caret), s.FontSize(serviceLabelSize), s.TextColor(d.text)).
				OnFocus(func(on bool) { focused.Set(on) })
		})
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

func serviceInputShell(d design, key domain.ProviderFieldKey) (ui.Element, *ui.Signal[bool]) {
	focused := ui.NewSignal(false)
	shell := ui.Row().Key("service-field-"+string(key)).Style(s.Width(s.Fill), s.Height(serviceControlHeight),
		s.Align(s.Center), s.Background(d.inputBg), s.Radius(serviceControlRadius), s.BorderWidth(1),
		s.BorderColor(d.border), s.Hover(s.BorderColor(d.borderStrong)),
		s.When(focused, s.BorderColor(d.accent), s.Shadow(s.BoxShadow{Spread: 2, Color: d.accentQuiet})), buttonMotion)
	return shell, focused
}

func (m *Model) serviceInputViewport(key domain.ProviderFieldKey) ui.Element {
	return ui.ScrollView().
		Key("service-input-scroll-"+string(key)).
		TrackScroll(m.serviceInputScrollState(key)).
		Scrollbars(false).
		Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Overflow(s.ScrollX))
}

func serviceInputContentWidth(value string, masked bool) float32 {
	if masked {
		value = strings.Repeat("•", utf8.RuneCountInString(value))
	}
	return ui.ShapeText(value, s.Of(s.FontSize(serviceLabelSize)), 0).Width + 2*serviceInputPadding + 1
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

func (m *Model) serviceProtocolControl(d design, field domain.ProviderField, label string) {
	value := m.ServiceOptions[field.Key]
	if value == "" {
		value = field.Default
	}
	selected := 0
	if value == domain.ProtocolResponses {
		selected = 1
	}
	choice := ui.NewSignal(selected)
	control := ui.Segmented(choice, "Completions", "Responses")
	control.FillEqually()
	control.Label(label)
	control.Style(s.Width(s.Fill), s.Height(serviceControlHeight), s.Padding(2), s.Gap(2),
		s.Background(d.inputBg), s.BorderWidth(1), s.BorderColor(d.border), s.Radius(serviceControlRadius))
	for index := range field.Choices {
		control.Choice(index).Style(s.Radius(5), s.FontSize(12), s.FontWeight(540),
			s.TextColor(d.muted), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
			s.Checked(s.Background(d.surface), s.TextColor(d.text),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 2, Color: d.shadow})))
	}
	control.OnChange(func() {
		index := choice.Peek()
		if index < 0 || index >= len(field.Choices) {
			return
		}
		m.ServiceOptions[field.Key] = field.Choices[index]
		m.invalidateServiceValidation()
	})
}

func (m *Model) serviceModelField(d design, label string) {
	value := ui.NewSignal(m.ServiceOptions[domain.FieldModel])

	ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Start)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
			shell, focused := serviceInputShell(d, domain.FieldModel)
			shell.Style(s.Width(0), s.Grow(1), s.MinWidth(0))
			shell.Children(func() {
				viewport := m.serviceInputViewport(domain.FieldModel)
				viewport.Children(func() {
					input := ui.TextInputBase(value)
					input.Element.Key("service-value-"+string(domain.FieldModel)).Label(label).
						Style(s.Width(s.Fill), s.MinWidth(serviceInputContentWidth(value.Peek(), false)), s.Height(s.Fill),
							s.Padding(0, serviceInputPadding), s.Background(s.Transparent), s.CaretColor(d.caret),
							s.FontSize(serviceLabelSize), s.TextColor(d.text)).
						OnFocus(func(on bool) {
							focused.Set(on)
							if !on {
								m.closeServiceModelMenu()
							}
						}).
						OnClick(func() {
							m.openServiceModelMenu(value)
						}).
						OnChange(func() {
							m.serviceModelChanged(value)
						})
					input.Element.Role(ui.RoleComboBox).Expanded(m.serviceModelOpen)
					input.OnTextKey(func(key ui.TextKey) bool {
						return m.serviceModelKey(value, key.Key, key.Mods)
					})
					input.AutoComplete(ui.AutoCompleteList)
					m.serviceModelPopup(d, value, viewport)
				})
			})
			m.serviceModelFetchButton(d)
		})
		m.serviceModelFetchFeedback(d)
	})
}

func (m *Model) serviceModelPopup(d design, value *ui.Signal[string], anchor ui.Element) {
	ui.PopoverBase(anchor, m.serviceModelOpen, func(panel ui.Element) {
		panel.Key("service-model-popup").
			Role(ui.RoleListBox).
			KeepFocus().
			Style(s.MinWidth(0), s.Width(anchor.Bounds().W), s.Padding(4), s.Radius(8),
				s.Background(d.elevated), s.BorderWidth(1), s.BorderColor(d.borderStrong),
				s.Shadow(s.BoxShadow{Y: 6, Blur: 18, Spread: -5, Color: d.shadow}))
		ui.ScrollView().TrackScroll(m.serviceModelListScroll).Style(s.Width(s.Fill), s.MaxHeight(216)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(1)).Children(func() {
				ui.For(func() []string {
					return m.serviceModelChoices(value.Peek())
				}, func(model string) string {
					return model
				}, func(model string) {
					option := ui.Row().Label(model).Role(ui.RoleOption).
						Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Gap(7),
							s.Radius(5), s.Cursor(s.CursorPointer), s.TextColor(d.secondary),
							s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
							s.Checked(s.Background(d.accentQuiet), s.TextColor(d.text))).
						Checked(func() bool {
							return m.serviceModelHighlight.Get() == model
						}).
						OnHover(func(inside bool) {
							if inside {
								m.serviceModelHighlight.Set(model)
							}
						}).
						OnClick(func() {
							m.chooseServiceModel(value, model)
						})
					option.Children(func() {
						ui.Text(func() string {
							if value.Get() == model {
								return "✓"
							}
							return ""
						}).Style(s.Width(12), s.NoShrink(true), s.FontSize(10.5), s.TextColor(d.accentSoft))
						ui.Text(model).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true),
							s.FontSize(11.5), s.FontWeight(520))
					})
				})
			})
		})
	}, ui.Placement{Offset: 4})
}

func (m *Model) serviceModelChanged(value *ui.Signal[string]) {
	current := value.Peek()
	m.ServiceOptions[domain.FieldModel] = current
	m.ServiceModelError = ""
	if m.SettingsNotice == m.messages().ModelNotFound {
		m.SettingsNotice = ""
	}
	m.invalidateServiceValidation()
	if m.serviceModelSuppressOpen {
		m.serviceModelSuppressOpen = false
		m.closeServiceModelMenu()
		return
	}
	m.serviceModelFiltering = true
	choices := m.serviceModelChoices(current)
	if len(choices) == 0 {
		m.closeServiceModelMenu()
		return
	}
	if !slices.Contains(choices, m.serviceModelHighlight.Peek()) {
		m.serviceModelHighlight.Set(choices[0])
	}
	m.serviceModelOpen.Set(true)
}

func (m *Model) serviceModelKey(value *ui.Signal[string], key ui.Key, mods ui.Modifiers) bool {
	if mods != 0 {
		return false
	}
	switch key {
	case ui.KeyDown, ui.KeyUp:
		m.moveServiceModelHighlight(value.Peek(), key == ui.KeyDown)
		return true
	case ui.KeyEnter:
		if !m.serviceModelOpen.Peek() {
			return false
		}
		model := m.serviceModelHighlight.Peek()
		if slices.Contains(m.serviceModelChoices(value.Peek()), model) {
			m.chooseServiceModel(value, model)
			return true
		}
	case ui.KeyEscape:
		if m.serviceModelOpen.Peek() {
			m.closeServiceModelMenu()
			return true
		}
	}
	return false
}

func (m *Model) moveServiceModelHighlight(current string, forward bool) {
	wasOpen := m.serviceModelOpen.Peek()
	if !wasOpen {
		m.serviceModelFiltering = false
	}
	choices := m.serviceModelChoices(current)
	if len(choices) == 0 {
		m.closeServiceModelMenu()
		return
	}
	if !wasOpen {
		m.serviceModelOpen.Set(true)
	}
	index := slices.Index(choices, m.serviceModelHighlight.Peek())
	switch {
	case index < 0 && forward:
		index = 0
	case index < 0:
		index = len(choices) - 1
	case forward:
		index = min(index+1, len(choices)-1)
	default:
		index = max(index-1, 0)
	}
	m.serviceModelHighlight.Set(choices[index])
	m.serviceModelListScroll.ScrollTo(0, float32(index*31), ui.Smooth)
}

func (m *Model) openServiceModelMenu(value *ui.Signal[string]) {
	if len(m.ServiceModels) == 0 {
		m.closeServiceModelMenu()
		return
	}
	m.serviceModelFiltering = false
	choices := m.serviceModelChoices(value.Peek())
	if len(choices) == 0 {
		m.closeServiceModelMenu()
		return
	}
	if !slices.Contains(choices, m.serviceModelHighlight.Peek()) {
		m.serviceModelHighlight.Set("")
	}
	m.serviceModelOpen.Set(true)
}

func (m *Model) serviceModelChoices(current string) []string {
	query := ""
	if m.serviceModelFiltering {
		query = current
	}
	return filterModelIDs(m.ServiceModels, query)
}

func (m *Model) closeServiceModelMenu() {
	m.serviceModelOpen.Set(false)
	m.serviceModelHighlight.Set("")
	m.serviceModelFiltering = false
}

func (m *Model) chooseServiceModel(value *ui.Signal[string], model string) {
	m.serviceModelSuppressOpen = true
	m.ServiceOptions[domain.FieldModel] = model
	value.Set(model)
	m.closeServiceModelMenu()
	m.invalidateServiceValidation()
}

func (m *Model) serviceModelFetchFeedback(d design) {
	ui.Dynamic(func() {
		m.serviceStatus.Get()
		text := ""
		color := d.success
		switch {
		case m.ServiceModelsFetchFailed:
			text = m.messages().FetchFailed
			color = d.errorText
		case m.ServiceModelsLoaded:
			text = fmt.Sprintf(m.messages().ModelsFetchedFmt, len(m.ServiceModels))
			if d.dark {
				color = d.accentSoft
			}
		}
		ui.Row().Style(s.Width(s.Fill), s.Height(16), s.Align(s.Center)).Children(func() {
			if text == "" {
				return
			}
			ui.Text(text).Role(ui.RoleStatus).
				Style(s.Width(s.Fill), s.SingleLine(true), s.FontSize(11), s.FontWeight(520), s.TextColor(color))
		})
	})
}

func (m *Model) serviceModelToast(d design) {
	ui.Dynamic(func() {
		m.serviceStatus.Get()
		if m.ServiceModelError == "" {
			return
		}
		ui.Row().Key("service-model-toast").Label(m.ServiceModelError).
			Role(ui.RoleStatus).
			Style(s.Position(s.Absolute), s.Right(2), s.Bottom(50), s.MaxWidth(190),
				s.Padding(7, 10), s.Gap(7), s.Align(s.Center), s.Radius(7),
				s.Background(d.elevated), s.BorderWidth(1), s.BorderColor(d.errorText.Alpha(0.35)),
				s.Shadow(s.BoxShadow{Y: 5, Blur: 16, Spread: -4, Color: d.shadow}),
				ui.Animate(&ui.Transition{
					Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut},
					Pose:      true, Opacity: true,
				}),
				s.Enter(s.Y(4), s.Opacity(0)), s.Exit(s.Y(2), s.Opacity(0))).Children(func() {
			ui.Box().Style(s.Width(6), s.Height(6), s.NoShrink(true), s.Radius(3), s.Background(d.errorText))
			ui.Text(m.ServiceModelError).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(2),
				s.FontSize(10.5), s.FontWeight(520), s.TextColor(d.errorText))
		})
	})
}

func filterModelIDs(models []string, query string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return models
	}
	var starts, contains []string
	for _, model := range models {
		lower := strings.ToLower(model)
		switch {
		case strings.HasPrefix(lower, query):
			starts = append(starts, model)
		case strings.Contains(lower, query):
			contains = append(contains, model)
		}
	}
	return append(starts, contains...)
}

func (m *Model) serviceModelFetchButton(d design) {
	t := m.messages()
	loading := func() bool {
		m.serviceStatus.Get()
		return m.ServiceModelsLoading
	}
	label := func() string {
		if loading() {
			return t.FetchingModels
		}
		return t.FetchModels
	}
	button := ui.ButtonBase().Key("fetch-openai-models").Label(label).
		Disabled(func() bool {
			return loading() || m.ServiceSecretsLoading
		}).
		Style(s.Width(84), s.Height(serviceControlHeight), s.Radius(serviceControlRadius),
			s.Cursor(s.CursorPointer), s.Background(d.elevated), s.BorderWidth(1),
			s.BorderColor(d.border), s.TextColor(d.secondary),
			s.Hover(s.Background(d.surfaceHover), s.BorderColor(d.borderStrong), s.TextColor(d.text)),
			s.Pressed(s.Background(d.surfaceActive), s.Scale(0.975)),
			s.Disabled(s.Background(d.surface), s.BorderColor(d.divider), s.TextColor(d.muted)), buttonPressMotion)
	applyCardElevation(button, d).Children(func() {
		ui.Dynamic(func() {
			if loading() {
				ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(6), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Spinner().Label(t.FetchingModels).Style(s.Width(12), s.Height(12))
					ui.Text(t.FetchingModels).Style(s.FontSize(11), s.FontWeight(540))
				})
				return
			}
			ui.Text(t.FetchModels).Style(s.FontSize(11), s.FontWeight(540))
		})
	})
	button.OnClick(func() {
		m.beginServiceModelsFetch(false)
	})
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
			if m.ServiceSaved {
				statusPill("service-saved-notice", t.Saved, d.success, d.successQuiet, d.success)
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
				return m.ServiceValidating || m.ServiceSecretsLoading || m.ServiceModelsLoading ||
					m.storedCredentialUnavailable()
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
		bg, border, ink = d.primary, d.primary, d.primaryText
		hover, pressed, hoverBorder = d.primaryHover, d.primaryPress, d.primaryHover
	}
	button := ui.ButtonBase().Key(key).Label(label).Disabled(disabled).
		Style(s.Width(78), s.Height(serviceControlHeight), s.Radius(serviceControlRadius), s.Cursor(s.CursorPointer),
			s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.TextColor(ink),
			s.Hover(s.Background(hover), s.BorderColor(hoverBorder)), s.Pressed(s.Background(pressed), s.Scale(0.975)),
			s.Disabled(s.Background(d.disabledBg), s.BorderColor(d.border), s.TextColor(d.disabledText)), buttonPressMotion)
	applyCardElevation(button, d).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(560))
	})
	return button
}
