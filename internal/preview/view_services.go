package preview

import (
	"glint/internal/domain"
	"glint/internal/providers/catalog"

	"github.com/egoist/mygo/ui"
)

const (
	serviceLabelSize     = 13
	serviceTitleSize     = 12
	serviceSecondarySize = 10
	serviceControlHeight = 30
	serviceControlRadius = 7
	serviceRowHeight     = 42
	serviceGroupRadius   = 9
	serviceListWidth     = 160
	servicePaneGap       = 14
	serviceSwitchWidth   = 32
	serviceSwitchHeight  = 18
)

var serviceGroups = [...]struct {
	category string
	title    string
}{
	{category: "translate", title: "翻译"},
	{category: "ocr", title: "OCR"},
}

func (m *Model) servicesPage(c *ui.Context, d design) {
	ui.Column(c).Fill().Gap(12).Children(func() {
		settingsHeading(c, d, "服务").FillWidth().Shrink(0)
		ui.Row(c).Grow(1).MinHeight(0).AlignItems(ui.Stretch).Gap(servicePaneGap).Children(func() {
			m.serviceListPane(c, d)
			ui.Box(c).Width(1).FillHeight().Shrink(0).Background(d.divider)
			m.serviceEditorPane(c, d)
		})
	})
	if m.addingService {
		m.addServiceDialog(c, d)
	}
}

func (m *Model) serviceListPane(c *ui.Context, d design) {
	ui.Column(c).Key("service-list-pane").Label("service-list-pane").
		Width(serviceListWidth).FillHeight().Gap(8).Children(func() {
		ui.Scroll(c.Key("configured-services")).FillWidth().Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() {
				hasServices := false
				for _, group := range serviceGroups {
					services := m.servicesForList(group.category)
					if len(services) == 0 {
						continue
					}
					hasServices = true
					serviceSectionTitle(c, d, group.title)
					ui.Column(c).FillWidth().Gap(2).Children(func() {
						for _, service := range services {
							m.serviceListItem(c, d, service)
						}
					})
				}
				if !hasServices {
					m.emptyServiceList(c, d)
				}
			})
		})
		m.serviceListActions(c, d)
	})
}

func (m *Model) servicesForList(category string) []domain.ServiceInstance {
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

func (m *Model) serviceListItem(c *ui.Context, d design, service domain.ServiceInstance) {
	definition, ok := catalog.Definition(service.ProviderID)
	if !ok {
		return
	}
	name := service.Name
	if name == "" {
		name = definition.Name
	}
	selected := m.ServiceDraft != nil && m.ServiceDraft.ID == service.ID
	row := ui.Row(c.Key("service-row-" + service.ID)).FillWidth().Height(serviceRowHeight).
		PaddingX(4).Gap(6).AlignItems(ui.Center).Radius(serviceControlRadius)
	if selected {
		row.Background(d.surface)
	}
	row.Children(func() {
		selectButton := ui.ButtonBase(c.Key("select-service-"+service.ID)).Label(name).
			Grow(1).FillHeight().Padding(2, 4).Gap(8).Radius(5)
		if !selected && selectButton.Hovered() {
			row.Background(d.surfaceHover)
		}
		selectButton.Children(func() {
			providerMark(c, definition.Name, 24)
			ink := d.text
			if !service.Enabled {
				ink = d.secondary
			}
			ui.Text(c, name).Grow(1).MinWidth(0).SingleLine().
				FontSize(serviceTitleSize).FontWeight(530).TextColor(ink)
		})
		if selectButton.Clicked() {
			m.beginService(service)
		}
		if !m.hasService(service.ID) {
			ui.Text(c, "未保存").Shrink(0).FontSize(serviceSecondarySize).TextColor(d.muted)
			return
		}
		enabled := service.Enabled
		toggle := serviceSwitch(c, d, &enabled, "service-enabled-"+service.ID, "启用 "+name)
		if toggle.Changed() {
			m.setServiceEnabled(service.ID, enabled)
		}
	})
}

func serviceSwitch(
	c *ui.Context,
	d design,
	enabled *bool,
	key string,
	label string,
) ui.Element {
	theme := *c.Theme()
	theme.Accent = d.switchAccent
	theme.AccentHover = d.switchAccent.Mix(ui.Hex("#FFFFFF"), 0.14)
	theme.AccentPressed = d.switchAccent.Mix(ui.Hex("#000000"), 0.14)
	theme.Selection = d.switchAccent.Alpha(0.18)
	theme.Focus = d.switchAccent
	theme.InactiveAccent = d.switchAccent
	var toggle ui.Element
	ui.Themed(c.Key(key), &theme).Background(ui.Transparent).Shrink(0).Children(func() {
		toggle = ui.Switch(c, enabled).Size(serviceSwitchWidth, serviceSwitchHeight).Label(label)
	})
	return toggle
}

func (m *Model) emptyServiceList(c *ui.Context, d design) {
	ui.Column(c).FillWidth().Padding(10).Gap(5).Children(func() {
		ui.Text(c, "尚未添加服务").FontSize(serviceLabelSize).FontWeight(520).TextColor(d.secondary)
		ui.Text(c, "使用下方 + 添加").FontSize(serviceSecondarySize).TextColor(d.muted)
	})
}

func (m *Model) serviceListActions(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(serviceControlHeight).Shrink(0).
		Background(d.surface).Border(1, d.border).Radius(serviceControlRadius).Children(func() {
		add := serviceListActionButton(c, d, "add-service", "添加服务", iconAdd, false)
		if add.Clicked() {
			m.addingService = true
			m.SettingsNotice = ""
		}
		ui.Box(c).Width(1).FillHeight().Background(d.border)
		remove := serviceListActionButton(c, d, "delete-service", "删除服务", iconMinus, m.ServiceDraft == nil)
		if remove.Clicked() {
			m.deleteService()
		}
	})
}

func serviceListActionButton(
	c *ui.Context,
	d design,
	key string,
	label string,
	icon *ui.SVG,
	disabled bool,
) ui.Element {
	button := ui.ButtonBase(c.Key(key)).Grow(1).FillHeight().Radius(6).
		Label(label).Disabled(disabled)
	if !disabled && button.Hovered() {
		button.Background(d.surfaceHover)
	}
	ink := d.secondary
	if disabled {
		ink = d.muted
	}
	button.Children(func() {
		ui.Icon(c, icon).Size(14, 14).TextColor(ink)
	})
	return button
}

func (m *Model) serviceEditorPane(c *ui.Context, d design) {
	ui.Box(c).Key("service-editor-pane").Label("service-editor-pane").
		Grow(1).MinWidth(0).FillHeight().Children(func() {
		if m.ServiceDraft == nil {
			m.emptyServiceEditor(c, d)
			return
		}
		m.serviceEditor(c, d, m.ServiceDraft)
	})
}

func (m *Model) emptyServiceEditor(c *ui.Context, d design) {
	ui.Column(c).Fill().Center().Gap(8).Children(func() {
		ui.Box(c).Size(38, 38).Radius(10).Background(d.surface).Center().Children(func() {
			ui.Icon(c, iconServices).Size(18, 18).TextColor(d.muted)
		})
		ui.Text(c, "选择一个服务").FontSize(serviceLabelSize).FontWeight(520).TextColor(d.secondary)
	})
}

func (m *Model) addServiceDialog(c *ui.Context, d design) {
	ui.Modal(c, &m.addingService, func() {
		ui.Column(c).Width(420).Gap(18).Children(func() {
			settingsHeading(c, d, "添加服务")
			for _, group := range serviceGroups {
				definitions := catalogForCategory(group.category)
				if len(definitions) == 0 {
					continue
				}
				serviceSectionTitle(c, d, group.title)
				ui.Grid(c).Columns(2).Gap(8).Children(func() {
					for _, definition := range definitions {
						addServiceProviderButton(c, d, definition, func() {
							m.beginNewService(definition)
						})
					}
				})
			}
			ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
				cancel := serviceActionButton(c, d, "cancel-add-service", "取消", false, false)
				if cancel.Clicked() {
					m.addingService = false
				}
			})
		})
	}).Label("添加服务")
}

func catalogForCategory(category string) []domain.ProviderDefinition {
	var definitions []domain.ProviderDefinition
	for _, definition := range catalog.All() {
		if definition.Category == category {
			definitions = append(definitions, definition)
		}
	}
	return definitions
}

func addServiceProviderButton(
	c *ui.Context,
	d design,
	definition domain.ProviderDefinition,
	onClick func(),
) {
	button := ui.ButtonBase(c.Key("add-provider-"+definition.ID)).Label(definition.Name).
		FillWidth().Height(42).PaddingX(10).Gap(8).Radius(8).
		Background(d.surface).Border(1, d.border)
	if button.Hovered() {
		button.Background(d.surfaceHover)
	}
	button.Children(func() {
		providerMark(c, definition.Name, 24)
		ui.Text(c, definition.Name).Grow(1).MinWidth(0).SingleLine().
			FontSize(serviceLabelSize).FontWeight(520).TextColor(d.text)
	})
	if button.Clicked() {
		onClick()
	}
}

func serviceSectionTitle(c *ui.Context, d design, title string) ui.Element {
	return ui.Text(c, title).Role(ui.RoleHeading).Level(2).
		FontSize(10).FontWeight(600).LetterSpacing(0.35).TextColor(d.secondary)
}
