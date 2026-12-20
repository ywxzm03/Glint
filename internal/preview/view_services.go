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
	serviceTitleSize     = 12
	serviceControlHeight = 32
	serviceControlRadius = 7
	serviceRowHeight     = 42
	serviceGroupRadius   = 10
	serviceListWidth     = 170
	servicePaneGap       = settingsContentPadX
)

var (
	serviceEditorTransition  = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 180 * time.Millisecond, Ease: ui.EaseOut}, Position: true, Size: true, Colors: true, Shadow: true, Pose: true, Opacity: true}), s.Enter(s.Y(5), s.Opacity(0)))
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
	t := m.messages()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(16)).Children(func() {
		settingsHeading(d, t.NavServices)
		ui.Row().Style(s.Grow(1), s.MinHeight(0), s.Align(s.Stretch), s.Gap(servicePaneGap)).Children(func() {
			m.serviceListPane(d)

			ui.Box().Style(s.Width(1), s.Height(s.Fill), s.NoShrink(true), s.Background(d.divider))
			m.serviceEditorPane(d)
		})
	})
	m.addServiceDialog(d)
	m.deleteServiceDialog(d)
	m.discardServiceDialog(d)
}

func (m *Model) serviceListPane(d design) {
	ui.Column().Key("service-list-pane").Label("service-list-pane").
		Style(s.Width(serviceListWidth), s.Height(s.Fill), s.Gap(10)).Children(func() {
		ui.ScrollView().Key("configured-services").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {
				ui.Dynamic(func() {
					m.configView.Get()
					m.serviceView.Get()
					t := m.messages()
					for _, category := range serviceCategories {
						services := m.servicesForList(category)
						if len(services) == 0 {
							continue
						}
						ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
							serviceSectionTitle(d, serviceGroupTitle(t, category))
							ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
								for _, service := range services {
									m.serviceListItem(d, service)
								}
							})
						})
					}
				})
			})
		})
		m.serviceListActions(d)
	})
}

func (m *Model) servicesForList(category domain.ProviderCategory) []domain.ServiceInstance {
	services := m.servicesByCategory(category)
	if m.ServiceDraft == nil || m.servicePersisted {
		return services
	}
	definition, ok := catalog.Definition(m.ServiceDraft.ProviderID)
	if ok && definition.Category == category {
		services = append(services, *m.ServiceDraft)
	}
	return services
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
	selected := m.ServiceDraft != nil && m.ServiceDraft.ID == service.ID
	row := ui.Row().Key("service-row-"+service.ID).Style(s.Width(s.Fill), s.Height(serviceRowHeight), s.Padding(0, 6),
		s.Gap(6), s.Align(s.Center), s.Radius(8), s.BorderWidth(1), s.BorderColor(s.Transparent),
		s.Hover(s.Background(d.surfaceHover)), buttonMotion)
	if selected {
		row.Style(s.Background(d.surface), s.BorderColor(d.border), s.Hover(s.Background(d.surface)))
		applyCardElevation(row, d)
	}
	row.Children(func() {
		selectButton := ui.ButtonBase().Key("select-service-"+service.ID).Label(name).
			Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(2, 4), s.Gap(8), s.Radius(6), s.Cursor(s.CursorPointer))
		selectButton.Children(func() {
			providerMark(d, definition.ID, definition.Name, 24)
			ink := d.text
			weight := 540
			if !service.Enabled {
				ink = d.muted
				weight = 500
			} else if !selected {
				ink = d.secondary
			}

			ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(serviceTitleSize), s.FontWeight(s.Weight(
				weight)), s.TextColor(ink))
		})
		selectButton.OnClick(func() {
			m.requestServiceSwitch(service)
		})

		if !m.hasService(service.ID) {

			ui.Box().Style(s.Padding(2, 6), s.Radius(4), s.Background(d.accentQuiet), s.NoShrink(true)).Children(func() {

				ui.Text(t.UnsavedBadge).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(d.accentSoft))
			})
			return
		}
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
	})
}

func (m *Model) serviceListActions(d design) {
	t := m.messages()
	bar := ui.Row().Style(s.Width(s.Fill), s.Height(30), s.NoShrink(true), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Radius(serviceControlRadius), s.Overflow(s.Clip))
	applyCardElevation(bar, d).Children(func() {
		add := serviceListActionButton(d, "add-service", t.AddService, iconAdd, false, func() bool { return false })

		add.OnClick(func() {
			m.requestAddService()
		})

		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(d.divider))
		remove := serviceListActionButton(d, "delete-service", t.DeleteService, iconMinus, true, func() bool { m.serviceView.Get(); return m.ServiceDraft == nil })
		remove.OnClick(func() {
			m.requestDeleteService()
		})
	})
}

func serviceListActionButton(d design, key, label string, icon *ui.SVG, destructive bool, disabled func() bool) ui.Element {
	hoverBg, hoverInk := d.surfaceHover, d.text
	if destructive {
		hoverBg, hoverInk = d.errorQuiet, d.errorText
	}
	button := ui.ButtonBase().Key(key).Label(label).Disabled(disabled).
		Style(s.Grow(1), s.Height(s.Fill), s.Cursor(s.CursorPointer), s.TextColor(d.secondary),
			s.Disabled(s.TextColor(d.muted.Alpha(0.5))), s.Hover(s.Background(hoverBg), s.TextColor(hoverInk)),
			s.Pressed(s.Background(d.surfaceActive), s.TextColor(hoverInk)), buttonMotion)
	button.Children(func() { ui.Icon(icon).Style(s.Width(14), s.Height(14)) })
	return button
}

func (m *Model) serviceEditorPane(d design) {
	ui.Box().Key("service-editor-pane").Label("service-editor-pane").
		Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(m.serviceView.Get, func(uint64) {
			if m.ServiceDraft == nil {
				m.emptyServiceEditor(d)
				return
			}
			ui.Box().Key("service-editor-"+m.ServiceDraft.ID).
				Style(s.Width(s.Fill), s.Height(s.Fill), serviceEditorTransition).Children(func() {
				m.serviceEditor(d, m.ServiceDraft)
			})
		})
	})
}

func (m *Model) emptyServiceEditor(d design) {
	t := m.messages()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {

		badge := ui.Box().Style(s.Width(44), s.Height(44), s.Radius(12), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Align(s.Center), s.Justify(s.Center))
		applyCardElevation(badge, d).Children(func() {

			ui.Icon(iconServices).Style(s.Width(19), s.Height(19), s.TextColor(d.muted))
		})

		ui.Text(t.SelectServicePrompt).Style(s.FontSize(12.5), s.FontWeight(540), s.TextColor(d.secondary))
	})
}

func (m *Model) addServiceDialog(d design) {
	t := m.messages()
	scrim := s.RGBA(0, 0, 0, 0.52)
	if !d.dark {
		scrim = s.RGBA(15, 23, 42, 0.24)
	}

	ui.DialogBase(m.addingService, func(backdrop, panel ui.Element) {

		backdrop.Style(s.Background(scrim), dialogBackdropTransition)
		panel.Role(ui.RoleDialog).Label(t.AddService).
			Style(s.Width(432), s.Padding(18), s.Radius(12), s.Background(d.background), s.BorderWidth(1),
				s.BorderColor(d.borderStrong), dialogPanelTransition,
				s.Shadow(s.BoxShadow{Y: 1, Color: d.highlight, Inset: true},
					s.BoxShadow{Y: 16, Blur: 40, Spread: -6, Color: s.RGBA(0, 0, 0, 0.45)})).
			Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(14)).Children(func() {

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
	actions func(),
) {
	scrim := s.RGBA(0, 0, 0, 0.52)
	if !d.dark {
		scrim = s.RGBA(0, 0, 0, 0.22)
	}
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(scrim), dialogBackdropTransition)
		panel.Role(ui.RoleDialog).Label(accessibleLabel).
			Style(s.Width(300), s.Padding(18), s.Radius(12), s.Background(d.surface), s.BorderWidth(1),
				s.BorderColor(d.borderStrong), dialogPanelTransition,
				s.Shadow(s.BoxShadow{Y: 1, Color: d.highlight, Inset: true},
					s.BoxShadow{Y: 16, Blur: 40, Spread: -6, Color: s.RGBA(0, 0, 0, 0.40)})).
			Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(16)).Children(func() {
					ui.Text(title).Style(s.Width(s.Fill), s.FontSize(13), s.FontWeight(600), s.TextColor(d.text))
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.End), s.Gap(8)).Children(actions)
				})
			})
	})
}

func (m *Model) deleteServiceDialog(d design) {
	t := m.messages()
	m.confirmDialog(d, m.confirmDelete, t.DeleteService, func() string {
		m.serviceView.Get()
		return t.ConfirmDeleteService(m.currentServiceDisplayName())
	}, func() {
		serviceActionButton(d, "cancel-delete-service", func() string { return t.Cancel }, false, func() bool { return false }).
			OnClick(func() { m.confirmDelete.Set(false) })
		danger := ui.ButtonBase().Key("confirm-delete-service").Label(t.Delete).
			Style(s.Width(78), s.Height(serviceControlHeight), s.Radius(serviceControlRadius), s.Cursor(s.CursorPointer),
				s.Background(d.errorText), s.BorderWidth(1), s.BorderColor(d.errorText), s.TextColor(s.Hex("#FFFFFF")),
				s.Hover(s.Background(d.errorText.Alpha(0.88))), s.Pressed(s.Scale(0.975)), buttonPressMotion)
		danger.Children(func() {
			ui.Text(t.Delete).Style(s.FontSize(12), s.FontWeight(560))
		})
		danger.OnClick(func() { m.confirmDeleteService() })
	})
}

func (m *Model) discardServiceDialog(d design) {
	t := m.messages()
	m.confirmDialog(d, m.confirmDiscard, t.ConfirmDiscardService, func() string {
		return t.ConfirmDiscardService
	}, func() {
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
		Style(s.Width(s.Fill), s.Height(40), s.Padding(0, 10), s.Gap(9), s.Radius(9), s.Cursor(s.CursorPointer),
			s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border),
			s.Pressed(s.Background(d.surfaceActive), s.BorderColor(d.accent.Alpha(0.55)), s.Scale(0.98)),
			s.Hover(s.Background(d.surfaceHover), s.BorderColor(d.borderStrong)), buttonPressMotion)
	applyCardElevation(button, d).Children(func() {
		providerMark(d, definition.ID, definition.Name, 24)

		ui.Text(label).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(serviceLabelSize), s.FontWeight(540), s.TextColor(d.text))

		ui.Icon(iconAdd).Style(s.Width(13), s.Height(13), s.TextColor(d.muted))
	})
	button.OnClick(func() {
		onClick()
	})
}

func serviceSectionTitle(d design, title string) ui.Element {

	return ui.Text(title).Role(ui.RoleHeading).Level(2).
		Style(s.FontSize(11), s.FontWeight(600), s.LetterSpacing(0.35), s.TextColor(d.muted), s.Padding(0, 4, 0, 4))
}
