package preview

import "github.com/egoist/mygo/ui"

const (
	compactSwitchWidth  = 32
	compactSwitchHeight = 18
)

func compactSwitch(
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
		toggle = ui.Switch(c, enabled).Size(compactSwitchWidth, compactSwitchHeight).Label(label)
	})
	return toggle
}
