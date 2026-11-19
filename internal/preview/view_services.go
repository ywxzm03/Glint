package preview

import (
	"glint/internal/providers/catalog"

	"github.com/egoist/mygo/ui"
)

const (
	serviceLabelSize     = 12
	serviceSecondarySize = 11
	serviceControlHeight = 32
	serviceControlRadius = 6
	serviceRowHeight     = 44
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
	serviceList(c, d, "configured-services", func(category string) {
		services := m.servicesByCategory(category)
		if len(services) == 0 {
			ui.Row(c).FillWidth().Height(serviceRowHeight).PaddingX(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "未添加服务").FontSize(serviceLabelSize).TextColor(d.muted)
			})
			return
		}
		for i, service := range services {
			if i > 0 {
				serviceListDivider(c, d)
			}
			definition, _ := catalog.Definition(service.ProviderID)
			row := serviceListRow(c, d, "configured-"+service.ID, service.Name, definition.Name, func() {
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
	serviceList(c, d, "available-services", func(category string) {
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

func serviceList(c *ui.Context, d design, key string, rows func(category string)) {
	ui.Scroll(c.Key(key)).FillWidth().Grow(1).MinHeight(0).Children(func() {
		ui.Column(c).FillWidth().PaddingY(2).Gap(16).Children(func() {
			for _, group := range serviceGroups {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					serviceSectionTitle(c, d, group.title).PaddingX(8)
					ui.Column(c).FillWidth().Children(func() {
						rows(group.category)
					})
				})
			}
		})
	})
}

func serviceListDivider(c *ui.Context, d design) {
	ui.Divider(c).Background(d.divider).Margin(0, 8, 0, 42)
}

func serviceListRow(c *ui.Context, d design, key, name, provider string, trailing func()) ui.Element {
	row := ui.ButtonBase(c.Key(key)).Label(name).
		FillWidth().Height(serviceRowHeight).PaddingX(8).Gap(10).Radius(serviceControlRadius)
	if row.Hovered() {
		row.Background(d.surfaceHover)
	}
	if row.Pressed() {
		row.Background(d.elevated)
	}
	row.Children(func() {
		providerMark(c, provider, 24)
		ui.Text(c, name).Grow(1).MinWidth(0).SingleLine().
			FontSize(13).FontWeight(520).TextColor(d.text)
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
		FontSize(serviceSecondarySize).FontWeight(600).TextColor(d.secondary)
}

func serviceBackButton(c *ui.Context, d design, key string) ui.Element {
	back := ui.ButtonBase(c.Key(key)).Size(28, 28).Radius(serviceControlRadius).
		Label("返回").Tooltip("返回")
	if back.Hovered() {
		back.Background(d.surfaceHover)
	}
	back.Children(func() {
		ui.Icon(c, iconChevron).Size(18, 18).Rotate(180).TextColor(d.secondary)
	})
	return back
}
