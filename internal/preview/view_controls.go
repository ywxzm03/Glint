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

func toolbarButton(c *ui.Context, d design, label string, children func()) ui.Element {
	button := ui.ButtonBase(c.Key(label)).Size(24, 24).Radius(6).Label(label).TextColor(d.muted)
	if button.Hovered() {
		button = button.Background(d.surfaceHover).TextColor(d.text)
	}
	return button.Children(children)
}

func pinButton(c *ui.Context, d design, pinned bool, toggle func()) {
	label, color, angle := "固定窗口", d.toolbarIcon, float32(0)
	if pinned {
		label, color, angle = "取消固定窗口", d.pinActive, -45
	}
	pin := toolbarButton(c, d, "固定窗口", func() {
		ui.Icon(c, iconPin).Size(12, 19.5).TextColor(color).Rotate(angle)
	}).Label(label).Checked(pinned).Translate(-2, -3.5)
	if pin.Clicked() {
		toggle()
	}
}

func copyButton(c *ui.Context, d design, key, label, text string, size float32) ui.Element {
	button := ui.ButtonBase(c.Key(key)).Size(size, size).Radius(5).Label(label)
	if button.Hovered() {
		button = button.Background(d.surfaceHover)
	}
	if button.Clicked() {
		c.Services().WriteClipboard(text)
	}
	button.Children(func() {
		ui.Icon(c, iconCopy).Size(14, 14).TextColor(d.secondary)
	})
	return button
}
