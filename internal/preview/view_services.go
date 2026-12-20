package preview

import (
	"time"

	"glint/internal/domain"
	"glint/internal/i18n"
	"glint/internal/providers/catalog"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	serviceLabelSize     = 13
	serviceControlHeight = 32
	serviceControlRadius = 8
	serviceRowHeight     = 46
	serviceGroupRadius   = 12
)

var (
	serviceEditorTransition  = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}, Position: true, Pose: true, Opacity: true}), s.Enter(s.X(10), s.Opacity(0)))
	dialogBackdropTransition = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Opacity: true}), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)))
	dialogPanelTransition    = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 240 * time.Millisecond, Bounce: 0.08}}, Pose: true, Opacity: true}), s.Enter(s.Y(10), s.Scale(0.96), s.Opacity(0)), s.Exit(s.Y(6), s.Scale(0.97), s.Opacity(0)))
)

func serviceGroupTitle(t i18n.Messages, category domain.ProviderCategory) string {
	if category == domain.ProviderOCR {
		return t.ServiceGroupOCR
	}
	return t.ServiceGroupTranslate
}

var serviceCategories = [...]domain.ProviderCategory{
	domain.ProviderTranslation,
	domain.ProviderOCR,
}

func (m *Model) servicesPage(d design) {
	ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(m.serviceView.Get, func(uint64) {
			if m.ServiceDraft != nil {
				ui.Box().Key("service-editor-"+m.ServiceDraft.ID).
					Style(s.Width(s.Fill), s.Height(s.Fill), serviceEditorTransition).Children(func() {
					m.serviceEditor(d, m.ServiceDraft)
				})
				return
			}
			m.serviceListView(d)
		})
	})
	m.addServiceDialog(d)
	m.deleteServiceDialog(d)
	m.discardServiceDialog(d)
}

func (m *Model) serviceListView(d design) {
	t := m.messages()
	ui.Column().Key("service-list-pane").Label("service-list-pane").
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(settingsHeadingHeight), s.NoShrink(true), s.Align(s.Center)).Children(func() {
			ui.Text(t.NavServices).Role(ui.RoleHeading).Level(1).
				Style(s.Grow(1), s.Height(settingsHeadingHeight), s.FontSize(19), s.FontWeight(650), s.LetterSpacing(-0.2), s.TextColor(d.text))
			add := ui.ButtonBase().Key("add-service").Label(t.AddService).
				Style(s.Width(28), s.Height(28), s.Radius(8), s.Cursor(s.CursorPointer),
					s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.TextColor(d.secondary),
					s.Hover(s.Background(d.surfaceHover), s.BorderColor(d.borderStrong), s.TextColor(d.text)),
					s.Pressed(s.Background(d.surfaceActive), s.Scale(0.95)), buttonPressMotion)
			applyCardElevation(add, d).Children(func() {
				ui.Icon(iconAdd).Style(s.Width(14.5), s.Height(14.5))
			})
			add.OnClick(func() { m.requestAddService() })
		})
		ui.ScrollView().Key("configured-services").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(16), s.Padding(0, 0, 8, 0)).Children(func() {
				ui.Dynamic(func() {
					m.configView.Get()
					m.serviceStatus.Get()
					if m.SettingsNotice != "" {
						statusPill("settings-error-notice", m.SettingsNotice, d.errorText, d.errorQuiet, d.errorText)
					}
					t := m.messages()
					hasAny := false
					for _, category := range serviceCategories {
						services := m.servicesByCategory(category)
						if len(services) == 0 {
							continue
						}
						hasAny = true
						settingsGroup(d, serviceGroupTitle(t, category), func() {
							for i, service := range services {
								if i > 0 {
									settingsRowDivider(d)
								}
								m.serviceListItem(d, service)
							}
						})
					}
					if !hasAny {
						m.emptyServiceList(d)
					}
				})
			})
		})
	})
}

func (m *Model) emptyServiceList(d design) {
	t := m.messages()
	ui.Column().Style(s.Width(s.Fill), s.Padding(64, 0), s.Align(s.Center), s.Justify(s.Center), s.Gap(12)).Children(func() {
		btn := ui.ButtonBase().Key("empty-add-service").Label(t.AddService).
			Style(s.Height(34), s.Padding(0, 14), s.Gap(6), s.Radius(8), s.Cursor(s.CursorPointer),
				s.Background(d.primary), s.TextColor(d.primaryText),
				s.Hover(s.Background(d.primaryHover)), s.Pressed(s.Background(d.primaryPress), s.Scale(0.975)),
				buttonPressMotion)
		btn.Children(func() {
			ui.Icon(iconAdd).Style(s.Width(14), s.Height(14))
			ui.Text(t.AddService).Style(s.FontSize(12), s.FontWeight(560))
		})
		btn.OnClick(func() { m.requestAddService() })
	})
}

func (m *Model) serviceListItem(d design, service domain.ServiceInstance) {
	definition, ok := catalog.Definition(service.ProviderID)
	if !ok {
		return
	}
	t := m.messages()
	name := service.Name
	if name == "" || name == definition.Name {
		name = t.ProviderName(string(definition.ID), definition.Name)
	}
	ui.Row().Key("service-row-"+service.ID).Style(s.Width(s.Fill), s.Height(serviceRowHeight), s.Padding(0, 12, 0, 10),
		s.Gap(10), s.Align(s.Center), s.Hover(s.Background(d.surfaceHover)), buttonMotion).Children(func() {
		selectButton := ui.ButtonBase().Key("select-service-"+service.ID).Label(name).
			Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 4), s.Gap(10), s.Cursor(s.CursorPointer))
		selectButton.Children(func() {
			providerMark(d, definition.ID, definition.Name, 24)
			ink := d.text
			weight := 520
			if !service.Enabled {
				ink = d.muted
				weight = 480
			}
			ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Weight(weight)), s.TextColor(ink))
		})
		selectButton.OnClick(func() {
			m.requestServiceSwitch(service)
		})

		enabled := ui.NewSignal(service.Enabled)
		compactSwitch(d, enabled, "service-enabled-"+service.ID, t.EnableServiceLabel(name)).OnChange(func() {
			m.setServiceEnabled(service.ID, enabled.Peek())
			for _, saved := range m.Config.Services {
				if saved.ID == service.ID {
					enabled.Set(saved.Enabled)
					break
				}
			}
		})
		ui.Icon(iconChevron).Style(s.Width(13), s.Height(13), s.TextColor(d.muted))
	})
}

func (m *Model) addServiceDialog(d design) {
	t := m.messages()
	scrim := s.RGBA(0, 0, 0, 0.52)
	if !d.dark {
		scrim = s.RGBA(0, 0, 0, 0.22)
	}

	ui.DialogBase(m.addingService, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(scrim), dialogBackdropTransition)
		panel.Role(ui.RoleDialog).Label(t.AddService).
			Style(s.Width(420), s.Padding(18), s.Radius(14), s.Background(d.background), s.BorderWidth(1),
				s.BorderColor(d.borderStrong), dialogPanelTransition,
				s.Shadow(s.BoxShadow{Y: 1, Color: d.highlight, Inset: true},
					s.BoxShadow{Y: 18, Blur: 44, Spread: -8, Color: s.RGBA(0, 0, 0, 0.42)})).
			Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
					ui.Text(t.AddService).Style(s.FontSize(14), s.FontWeight(620), s.TextColor(d.text))
					for _, category := range serviceCategories {
						definitions := catalogForCategory(category)
						if len(definitions) == 0 {
							continue
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
							serviceSectionTitle(d, serviceGroupTitle(t, category))
							ui.Box().Style(s.Columns(s.Repeat(2, s.Fr(1))), s.Gap(8)).Children(func() {
								for _, definition := range definitions {
									addServiceProviderButton(d, t, definition, func() {
										m.beginNewService(definition)
									})
								}
							})
						})
					}
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Padding(2, 0, 0, 0)).Children(func() {
						cancel := serviceActionButton(d, "cancel-add-service", func() string { return t.Cancel }, false, func() bool { return false })
						cancel.OnClick(func() {
							m.addingService.Set(false)
						})
					})
				})
			})
	})
}

func catalogForCategory(category domain.ProviderCategory) []domain.ProviderDefinition {
	var definitions []domain.ProviderDefinition
	for _, definition := range catalog.All() {
		if definition.Category == category {
			definitions = append(definitions, definition)
		}
	}
	return definitions
}

func (m *Model) confirmDialog(
	d design,
	open *ui.Signal[bool],
	accessibleLabel string,
	title func() string,
	onConfirm func(),
	actions func(),
) {
	scrim := s.RGBA(0, 0, 0, 0.52)
	if !d.dark {
		scrim = s.RGBA(0, 0, 0, 0.22)
	}
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(scrim), dialogBackdropTransition)
		panel.Role(ui.RoleDialog).Label(accessibleLabel).
			Style(s.Width(300), s.Padding(18), s.Radius(14), s.Background(d.surface), s.BorderWidth(1),
				s.BorderColor(d.borderStrong), dialogPanelTransition,
				s.Shadow(s.BoxShadow{Y: 1, Color: d.highlight, Inset: true},
					s.BoxShadow{Y: 18, Blur: 44, Spread: -8, Color: s.RGBA(0, 0, 0, 0.40)})).
			Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
					ui.Text(title).Style(s.Width(s.Fill), s.FontSize(13), s.FontWeight(600), s.TextColor(d.text))
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(actions)
				})
			})
		if onConfirm != nil {
			panel.OnKey(func(ev ui.KeyEvent) bool {
				if ev.Key == ui.KeyEnter && ev.Mods == 0 {
					onConfirm()
					return true
				}
				return false
			})
		}
	})
}

func dangerActionButton(d design, key, label string, onClick func()) ui.Element {
	danger := ui.ButtonBase().Key(key).Label(label).AutoFocus().
		Style(s.Width(76), s.Height(serviceControlHeight), s.Radius(serviceControlRadius), s.Cursor(s.CursorPointer),
			s.Background(d.errorText), s.BorderWidth(1), s.BorderColor(d.errorText), s.TextColor(s.Hex("#FFFFFF")),
			s.Hover(s.Background(d.errorText.Alpha(0.88))), s.Pressed(s.Scale(0.975)), buttonPressMotion)
	danger.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(560))
	})
	danger.OnClick(onClick)
	return danger
}

func (m *Model) deleteServiceDialog(d design) {
	t := m.messages()
	m.confirmDialog(d, m.confirmDelete, t.DeleteService, func() string {
		m.serviceView.Get()
		return t.ConfirmDeleteService(m.currentServiceDisplayName())
	}, m.confirmDeleteService, func() {
		serviceActionButton(d, "cancel-delete-service", func() string { return t.Cancel }, false, func() bool { return false }).
			OnClick(func() { m.confirmDelete.Set(false) })
		dangerActionButton(d, "confirm-delete-service", t.Delete, m.confirmDeleteService)
	})
}

func (m *Model) discardServiceDialog(d design) {
	t := m.messages()
	m.confirmDialog(d, m.confirmDiscard, t.ConfirmDiscardService, func() string {
		return t.ConfirmDiscardService
	}, nil, func() {
		serviceActionButton(d, "cancel-discard-service", func() string { return t.Cancel }, false, func() bool { return false }).
			OnClick(func() { m.cancelDiscardService() })
		serviceActionButton(d, "confirm-discard-service", func() string { return t.Discard }, true, func() bool { return false }).
			OnClick(func() { m.confirmDiscardService() })
	})
}

func addServiceProviderButton(
	d design,
	t i18n.Messages,
	definition domain.ProviderDefinition,
	onClick func(),
) {
	label := t.ProviderName(string(definition.ID), definition.Name)
	button := ui.ButtonBase().Key("add-provider-"+string(definition.ID)).Label(label).
		Style(s.Width(s.Fill), s.Height(42), s.Padding(0, 12), s.Gap(9), s.Radius(10), s.Cursor(s.CursorPointer),
			s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border),
			s.Pressed(s.Background(d.surfaceActive), s.Scale(0.98)),
			s.Hover(s.Background(d.surfaceHover), s.BorderColor(d.borderStrong)), buttonPressMotion)
	applyCardElevation(button, d).Children(func() {
		providerMark(d, definition.ID, definition.Name, 22)
		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(serviceLabelSize), s.FontWeight(520), s.TextColor(d.text))
		ui.Icon(iconAdd).Style(s.Width(13), s.Height(13), s.TextColor(d.muted))
	})
	button.OnClick(onClick)
}

func serviceSectionTitle(d design, title string) ui.Element {
	return ui.Text(title).Role(ui.RoleHeading).Level(2).
		Style(s.FontSize(11), s.FontWeight(600), s.LetterSpacing(0.35), s.TextColor(d.muted), s.Padding(0, 2))
}
