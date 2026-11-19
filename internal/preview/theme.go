package preview

import (
	"time"

	"github.com/egoist/mygo/ui"
)

type design struct {
	background   ui.Color
	rail         ui.Color
	surface      ui.Color
	surfaceHover ui.Color
	elevated     ui.Color
	border       ui.Color
	divider      ui.Color
	text         ui.Color
	secondary    ui.Color
	muted        ui.Color
	toolbarIcon  ui.Color
	pinActive    ui.Color
	accent       ui.Color
	accentQuiet  ui.Color
	activity     ui.Color
	success      ui.Color
	errorText    ui.Color
	switchAccent ui.Color
}

func darkDesign() design {
	return design{
		background:   ui.Hex("#131416"),
		rail:         ui.Hex("#0F1012"),
		surface:      ui.Hex("#1B1D20"),
		surfaceHover: ui.Hex("#24272B"),
		elevated:     ui.Hex("#22252A"),
		border:       ui.Hex("#2A2D32"),
		divider:      ui.Hex("#24262A"),
		text:         ui.Hex("#F2F3F5"),
		secondary:    ui.Hex("#B7BBC2"),
		muted:        ui.Hex("#777D87"),
		toolbarIcon:  ui.Hex("#C0C2C5"),
		pinActive:    ui.Hex("#0A84FF"),
		accent:       ui.Hex("#9DB6D5"),
		accentQuiet:  ui.RGBA(157, 182, 213, 0.12),
		activity:     ui.Hex("#FCBE03"),
		success:      ui.Hex("#86B49A"),
		errorText:    ui.Hex("#E19696"),
		switchAccent: ui.Hex("#2F8BFF"),
	}
}

func lightDesign() design {
	return design{
		background:   ui.Hex("#F7F7F4"),
		rail:         ui.Hex("#EFEFEB"),
		surface:      ui.Hex("#FFFFFF"),
		surfaceHover: ui.Hex("#ECEDE9"),
		elevated:     ui.Hex("#FFFFFF"),
		border:       ui.Hex("#DADCD8"),
		divider:      ui.Hex("#E4E5E1"),
		text:         ui.Hex("#1A1C1F"),
		secondary:    ui.Hex("#4E535A"),
		muted:        ui.Hex("#80858D"),
		toolbarIcon:  ui.Hex("#555A60"),
		pinActive:    ui.Hex("#0066D8"),
		accent:       ui.Hex("#5F7C95"),
		accentQuiet:  ui.RGBA(95, 124, 149, 0.12),
		activity:     ui.Hex("#B87900"),
		success:      ui.Hex("#4F8062"),
		errorText:    ui.Hex("#A84444"),
		switchAccent: ui.Hex("#0878F9"),
	}
}

func (m *Model) theme() (*ui.Theme, design) {
	d := darkDesign()
	t := ui.DarkTheme()
	if !m.Dark {
		d = lightDesign()
		t = ui.LightTheme()
	}
	t.Background = d.background
	t.Surface = d.surface
	t.SurfaceHover = d.surfaceHover
	t.SurfacePressed = d.elevated
	t.Border = d.border
	t.Text = d.text
	t.TextMuted = d.muted
	t.Accent = d.accent
	t.AccentHover = d.accent.Mix(ui.Hex("#FFFFFF"), 0.16)
	t.AccentPressed = d.accent.Mix(ui.Hex("#000000"), 0.14)
	t.AccentText = ui.Hex("#101215")
	t.InactiveAccent = d.muted
	t.Selection = d.accentQuiet
	t.Focus = d.accent
	t.Success = d.success
	t.Radius = 7
	t.Spacing = 3
	t.FontSize = 13
	t.TooltipDelay = 450 * time.Millisecond
	return t, d
}

func translationScrollbarStyle(d design, visible bool) ui.ScrollbarStyle {
	style := ui.ScrollbarStyle{
		TrackWidth: 9,
		ThumbWidth: 4,
		Radius:     2,
		MinLength:  22,
		Track:      ui.RGBA(1, 1, 1, 0),
		Thumb:      d.muted.Alpha(0.62),
		Hover:      d.secondary.Alpha(0.76),
		Active:     d.accent.Alpha(0.78),
	}
	if visible {
		return style
	}
	hidden := ui.RGBA(1, 1, 1, 0)
	style.Thumb = hidden
	style.Hover = hidden
	style.Active = hidden
	return style
}
