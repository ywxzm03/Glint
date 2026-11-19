package preview

import (
	"glint/internal/providers/catalog"

	"github.com/egoist/mygo/ui"
)

const (
	serviceLabelSize     = 13
	serviceTitleSize     = 14
	serviceSecondarySize = 11
	serviceControlHeight = 32
	serviceControlRadius = 7
	serviceRowHeight     = 50
	serviceGroupRadius   = 10
)

var serviceGroups = [...]struct {
	category string
	title    string
}{
	{category: "translate", title: "翻译服务"},
	{category: "ocr", title: "OCR 服务"},
}

func (m *Model) servicesPage(c *ui.Context, d design) {
	switch {
	case m.ServiceDraft != nil:
		m.serviceEditor(c, d, m.ServiceDraft)
	case m.addingService:
		m.serviceCatalog(c, d)
	default:
		m.serviceOverview(c, d)
	}
}

func (m *Model) serviceOverview(c *ui.Context, d design) {
	serviceHeader(c, d, "服务", nil, func() {
		add := ui.ButtonBase(c.Key("add-service")).Label("添加服务").
			Height(serviceControlHeight).PaddingX(10).Gap(6).Radius(serviceControlRadius).
			Background(d.surface).Border(1, d.border)
		if add.Hovered() {
			add.Background(d.surfaceHover)
		}
		add.Children(func() {
			ui.Icon(c, iconAdd).Size(14, 14).TextColor(d.secondary)
			ui.Text(c, "添加服务").FontSize(serviceLabelSize).FontWeight(500).TextColor(d.text)
		})
		if add.Clicked() {
			m.addingService = true
			m.SettingsNotice = ""
		}
	})
	m.serviceList(c, d, "configured-services",
		func(category string) bool {
			return len(m.servicesByCategory(category)) > 0
		},
		func(category string) {
			services := m.servicesByCategory(category)
			for i, service := range services {
				if i > 0 {
					serviceListDivider(c, d)
				}
				definition, _ := catalog.Definition(service.ProviderID)
				row := serviceListRow(c, d, "service-row-"+service.ID, service.Name, definition.Name, func() {
					status, color := "已停用", d.muted
					if service.Enabled {
						status, color = "已启用", d.secondary
					}
					ui.Text(c, status).FontSize(serviceSecondarySize).TextColor(color).Shrink(0)
					ui.Icon(c, iconChevron).Size(14, 14).TextColor(d.muted).Shrink(0)
				})
				if row.Clicked() {
					m.beginService(service)
				}
			}
		})
}

func (m *Model) serviceCatalog(c *ui.Context, d design) {
	serviceHeader(c, d, "添加服务", func() {
		if serviceBackButton(c, d, "back-services").Clicked() {
			m.addingService = false
		}
	}, nil)
	definitions := catalog.All()
	m.serviceList(c, d, "available-services",
		func(category string) bool {
			for _, definition := range definitions {
				if definition.Category == category {
					return true
				}
			}
			return false
		},
		func(category string) {
			first := true
			for _, definition := range definitions {
				if definition.Category != category {
					continue
				}
				if !first {
					serviceListDivider(c, d)
				}
				first = false
				row := serviceListRow(c, d, "available-"+definition.ID, definition.Name, definition.Name, func() {
					ui.Icon(c, iconAdd).Size(15, 15).TextColor(d.secondary).Shrink(0)
				})
				if row.Clicked() {
					m.beginNewService(definition)
				}
			}
		})
}

func (m *Model) serviceList(c *ui.Context, d design, key string, hasRows func(category string) bool, rows func(category string)) {
	ui.Scroll(c.Key(key)).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().PaddingY(2).Gap(18).Children(func() {
			for _, group := range serviceGroups {
				serviceSectionTitle(c, d, group.title)
				ui.Column(c.Key("service-group-"+group.category)).
					Label(group.title+"分组").FillWidth().
					Background(d.surface).Border(1, d.border).Radius(serviceGroupRadius).
					PaddingY(2).Children(func() {
					if !hasRows(group.category) {
						serviceEmptyRow(c, d)
						return
					}
					rows(group.category)
				})
			}
		})
	})
}

func serviceEmptyRow(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(60).PaddingX(14).AlignItems(ui.Center).Gap(10).Children(func() {
		ui.Box(c).Size(26, 26).Radius(7).Background(d.elevated).Center().Children(func() {
			ui.Icon(c, iconServices).Size(15, 15).TextColor(d.muted)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, "尚未添加服务").FontSize(serviceLabelSize).FontWeight(520).TextColor(d.secondary)
			ui.Text(c, "使用右上角的添加服务按钮").FontSize(serviceSecondarySize).TextColor(d.muted)
		})
	})
}

func serviceListDivider(c *ui.Context, d design) {
	ui.Divider(c).Background(d.divider).Margin(0, 46, 0, 0)
}

func serviceListRow(c *ui.Context, d design, key, name, provider string, trailing func()) ui.Element {
	row := ui.ButtonBase(c.Key(key)).Label(name).
		FillWidth().Height(serviceRowHeight).PaddingX(12).Gap(11).Radius(0)
	if row.Hovered() {
		row.Background(d.surfaceHover)
	}
	if row.Pressed() {
		row.Background(d.elevated)
	}
	row.Children(func() {
		providerMark(c, provider, 28)
		ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
			ui.Text(c, name).FillWidth().MinWidth(0).SingleLine().
				FontSize(serviceTitleSize).FontWeight(560).TextColor(d.text)
			if name != provider {
				ui.Text(c, provider).FillWidth().MinWidth(0).SingleLine().
					FontSize(serviceSecondarySize).TextColor(d.muted)
			}
		})
		trailing()
	})
	return row
}

func serviceHeader(c *ui.Context, d design, title string, leading, trailing func()) {
	ui.Row(c).FillWidth().Height(serviceControlHeight).Shrink(0).AlignItems(ui.Center).Gap(8).Children(func() {
		if leading != nil {
			leading()
		}
		settingsHeading(c, d, title).Grow(1).MinWidth(0).SingleLine()
		if trailing != nil {
			trailing()
		}
	})
}

func serviceSectionTitle(c *ui.Context, d design, title string) ui.Element {
	return ui.Text(c, title).Role(ui.RoleHeading).Level(2).
		FontSize(11).FontWeight(600).LetterSpacing(0.35).TextColor(d.secondary)
}

func serviceBackButton(c *ui.Context, d design, key string) ui.Element {
	back := ui.ButtonBase(c.Key(key)).Size(30, 30).Radius(serviceControlRadius).
		Label("返回").Tooltip("返回")
	if back.Hovered() {
		back.Background(d.surfaceHover)
	}
	back.Children(func() {
		ui.Icon(c, iconChevron).Size(18, 18).Rotate(180).TextColor(d.secondary)
	})
	return back
}
