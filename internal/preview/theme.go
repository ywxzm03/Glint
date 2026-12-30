package preview

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	darkBackgroundHex  = "#1D1D1D"
	lightBackgroundHex = "#FFFFFF"
	appleBlueHex       = "#007AFF"
)

// WindowBackgroundHex returns the native window backdrop color matching the active theme.
func WindowBackgroundHex(dark bool) string {
	if dark {
		return darkBackgroundHex
	}
	return lightBackgroundHex
}

var (
	colorHoverAnim = ui.Animation{
		Duration: 140 * time.Millisecond,
		Ease:     ui.EaseOut,
		Oklab:    true,
	}
	pressScaleAnim = ui.Animation{
		Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.08},
	}
	pinSpringAnim = ui.Animation{
		Spring: ui.SpringOptions{Duration: 260 * time.Millisecond, Bounce: 0.16},
	}
	swapSpringAnim = ui.Animation{
		Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.12},
	}
	iconSwapTransition = ui.ContentTransition{
		Animation: ui.Animation{
			Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.12},
		},
	}
)

type design struct {
	dark               bool
	background         s.Color
	rail               s.Color
	canvasBg           s.Color
	surface            s.Color
	surfaceHover       s.Color
	surfaceActive      s.Color
	elevated           s.Color
	controlBg          s.Color
	controlHover       s.Color
	controlPressed     s.Color
	controlBorderHover s.Color
	border             s.Color
	borderStrong       s.Color
	divider            s.Color
	windowBorder       s.Color
	popoverBorder      s.Color
	popoverShadow1     s.Color
	popoverShadow2     s.Color
	highlight          s.Color
	textSelection      s.Color
	shadow             s.Color
	text               s.Color
	secondary          s.Color
	muted              s.Color
	toolbarIcon        s.Color
	primary            s.Color
	primaryHover       s.Color
	primaryPress       s.Color
	primaryText        s.Color
	disabledBg         s.Color
	disabledText       s.Color
	accent             s.Color
	accentHover        s.Color
	accentPressed      s.Color
	accentText         s.Color
	accentSoft         s.Color
	accentQuiet        s.Color
	accentRing         s.Color
	actionIcon         s.Color
	caret              s.Color
	switchAccent       s.Color
	switchHover        s.Color
	switchPressed      s.Color
	activity           s.Color
	success            s.Color
	successQuiet       s.Color
	errorText          s.Color
	errorQuiet         s.Color
}

func darkDesign() design {
	accent := s.Hex(appleBlueHex)
	return design{
		dark:               true,
		background:         s.Hex(darkBackgroundHex),
		rail:               s.Hex("#262727"),
		canvasBg:           s.Hex(darkBackgroundHex),
		surface:            s.Hex("#262626"),
		surfaceHover:       s.RGBA(255, 255, 255, 0.06),
		surfaceActive:      s.Hex("#404040"),
		elevated:           s.Hex("#262626"),
		controlBg:          s.Hex("#303030"),
		controlHover:       s.Hex("#383838"),
		controlPressed:     s.Hex("#404040"),
		controlBorderHover: s.Hex("#585858"),
		border:             s.Hex("#2D2D2D"),
		borderStrong:       s.Hex("#464646"),
		divider:            s.RGBA(255, 255, 255, 0.10),
		windowBorder:       s.RGBA(255, 255, 255, 0.10),
		popoverBorder:      s.RGBA(255, 255, 255, 0.14),
		popoverShadow1:     s.RGBA(0, 0, 0, 0.35),
		popoverShadow2:     s.RGBA(0, 0, 0, 0.60),
		highlight:          s.RGBA(255, 255, 255, 0.04),
		textSelection:      s.RGBA(96, 165, 250, 0.32),
		shadow:             s.RGBA(0, 0, 0, 0.28),
		text:               s.Hex("#FAFAFA"),
		secondary:          s.Hex("#A1A1A1"),
		muted:              s.Hex("#808080"),
		toolbarIcon:        s.Hex("#A1A1A1"),
		primary:            s.Hex("#E5E5E5"),
		primaryHover:       s.Hex("#D4D4D4"),
		primaryPress:       s.Hex("#BDBDBD"),
		primaryText:        s.Hex("#171717"),
		disabledBg:         s.Hex("#2A2A2A"),
		disabledText:       s.Hex("#666666"),
		accent:             accent,
		accentHover:        s.Hex("#1E88FF"),
		accentPressed:      s.Hex("#0066D6"),
		accentText:         s.Hex("#FFFFFF"),
		accentSoft:         s.Hex("#60A5FA"),
		accentQuiet:        s.RGBA(0, 122, 255, 0.18),
		accentRing:         s.RGBA(59, 130, 246, 0.60),
		actionIcon:         s.Hex("#A1A1A1"),
		caret:              s.Hex("#FAFAFA"),
		switchAccent:       accent,
		switchHover:        s.Hex("#1E88FF"),
		switchPressed:      s.Hex("#0066D6"),
		activity:           s.Hex("#A1A1A1"),
		success:            s.Hex("#00C950"),
		successQuiet:       s.RGBA(0, 201, 80, 0.14),
		errorText:          s.Hex("#FF6467"),
		errorQuiet:         s.Hex("#332021"),
	}
}

func lightDesign() design {
	accent := s.Hex(appleBlueHex)
	return design{
		dark:               false,
		background:         s.Hex(lightBackgroundHex),
		rail:               s.Hex("#F8F8FA"),
		canvasBg:           s.Hex("#F4F4F7"),
		surface:            s.Hex("#FBFBFC"),
		surfaceHover:       s.Hex("#F1F1F4"),
		surfaceActive:      s.Hex("#E4E4E9"),
		elevated:           s.Hex("#FFFFFF"),
		controlBg:          s.Hex("#FFFFFF"),
		controlHover:       s.Hex("#FAFAFC"),
		controlPressed:     s.Hex("#EFEFF3"),
		controlBorderHover: s.Hex("#D4D4DC"),
		border:             s.Hex("#EAEAEF"),
		borderStrong:       s.Hex("#E2E2E8"),
		divider:            s.Hex("#EAEAEF"),
		windowBorder:       s.RGBA(0, 0, 0, 0.08),
		popoverBorder:      s.RGBA(0, 0, 0, 0.12),
		popoverShadow1:     s.RGBA(0, 0, 0, 0.06),
		popoverShadow2:     s.RGBA(0, 0, 0, 0.11),
		highlight:          s.RGBA(255, 255, 255, 0.72),
		textSelection:      s.RGBA(0, 122, 255, 0.18),
		shadow:             s.RGBA(0, 0, 0, 0.04),
		text:               s.Hex("#2C2C31"),
		secondary:          s.Hex("#55555B"),
		muted:              s.Hex("#84848A"),
		toolbarIcon:        s.Hex("#55555B"),
		primary:            s.Hex("#2C2C31"),
		primaryHover:       s.Hex("#45454B"),
		primaryPress:       s.Hex("#1F1F24"),
		primaryText:        s.Hex("#FFFFFF"),
		disabledBg:         s.Hex("#EFEFF3"),
		disabledText:       s.Hex("#84848A"),
		accent:             accent,
		accentHover:        s.Hex("#006CE6"),
		accentPressed:      s.Hex("#005FCC"),
		accentText:         s.Hex("#FFFFFF"),
		accentSoft:         accent,
		accentQuiet:        s.RGBA(0, 122, 255, 0.08),
		accentRing:         s.RGBA(0, 122, 255, 0.35),
		actionIcon:         s.Hex("#55555B"),
		caret:              s.Hex("#2C2C31"),
		switchAccent:       accent,
		switchHover:        s.Hex("#006CE6"),
		switchPressed:      s.Hex("#005FCC"),
		activity:           s.Hex("#55555B"),
		success:            s.Hex("#16A34A"),
		successQuiet:       s.RGBA(22, 163, 74, 0.10),
		errorText:          s.Hex("#D92D20"),
		errorQuiet:         s.Hex("#FEF2F2"),
	}
}

type viewKey struct {
	dark   bool
	locale string
}

func (m *Model) themedView(draw func(design)) {
	c := ui.Current()
	c.Root().Style(s.Background(func() s.Color {
		return s.Hex(WindowBackgroundHex(m.darkView.Get()))
	}))
	ui.DynamicOn(func() viewKey {
		return viewKey{dark: m.darkView.Get(), locale: m.localeView.Get()}
	}, func(viewKey) {
		theme, d := m.theme()
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { draw(d) })
	})
}

func (m *Model) theme() (*ui.Theme, design) {
	if m.Dark {
		d := darkDesign()
		return buildUITheme(d, true), d
	}
	d := lightDesign()
	return buildUITheme(d, false), d
}

func buildUITheme(d design, dark bool) *ui.Theme {
	if dark {
		t := ui.DarkTheme()
		t.Background = d.background
		t.Surface = d.elevated
		t.SurfaceHover = s.Hex("#333333")
		t.SurfacePressed = d.controlPressed
		t.Border = s.Hex("#363636")
		t.Text = d.text
		t.TextMuted = d.secondary
		t.Accent = d.accent
		t.AccentHover = d.accentHover
		t.AccentPressed = d.accentPressed
		t.AccentText = d.accentText
		t.InactiveAccent = d.accent
		t.Selection = d.textSelection
		t.Focus = d.accentRing
		t.FocusRingWidth = 1.5
		t.FocusRingOffset = 1
		t.Scrollbar = s.RGBA(255, 255, 255, 0.22)
		t.Inverse = d.text
		t.InverseText = d.background
		t.Success = d.success
		t.Danger = d.errorText
		t.Radius = 7
		t.Spacing = 3
		t.FontSize = 13
		t.TooltipDelay = 450 * time.Millisecond
		return t
	}
	t := ui.LightTheme()
	t.Background = d.background
	t.Surface = d.elevated
	t.SurfaceHover = d.surfaceHover
	t.SurfacePressed = d.surfaceActive
	t.Border = d.borderStrong
	t.Text = s.Hex("#1D1D1F")
	t.TextMuted = d.muted
	t.Accent = d.accent
	t.AccentHover = d.accentHover
	t.AccentPressed = d.accentPressed
	t.AccentText = d.accentText
	t.InactiveAccent = d.accent
	t.Selection = d.accentQuiet
	t.Focus = d.accentRing
	t.FocusRingWidth = 1.5
	t.FocusRingOffset = 1
	t.Success = d.success
	t.Danger = d.errorText
	t.Radius = 7
	t.Spacing = 3
	t.FontSize = 13
	t.TooltipDelay = 450 * time.Millisecond
	return t
}

func translationScrollbarStyle(d design) ui.ScrollbarStyle {
	return ui.ScrollbarStyle{
		TrackWidth: 8,
		ThumbWidth: 3.5,
		Radius:     2,
		MinLength:  24,
		Track:      s.Transparent,
		Thumb:      d.muted.Alpha(0.58),
		Hover:      d.secondary.Alpha(0.76),
		Active:     d.accent.Alpha(0.82),
	}
}

type settingsDesign struct {
	design
	railDivider  s.Color
	navSelection s.Color
	navText      s.Color
	sectionTitle s.Color
	rowSubtitle  s.Color
	rowHover     s.Color
	focusBorder  s.Color
	pillBg       s.Color
	backdrop     s.Color
}

func settingsDarkDesign() settingsDesign {
	return settingsDesign{
		design:       darkDesign(),
		railDivider:  s.Hex("#1F2020"),
		navSelection: s.Hex("#363737"),
		navText:      s.Hex("#FAFAFA"),
		sectionTitle: s.Hex("#FAFAFA"),
		rowSubtitle:  s.Hex("#A1A1A1"),
		rowHover:     s.RGBA(255, 255, 255, 0.045),
		focusBorder:  s.Hex("#737373"),
		pillBg:       s.Hex("#333333"),
		backdrop:     s.RGBA(0, 0, 0, 0.45),
	}
}

func settingsLightDesign() settingsDesign {
	return settingsDesign{
		design:       lightDesign(),
		railDivider:  s.Hex("#EAEAEF"),
		navSelection: s.Hex("#E4E4E9"),
		navText:      s.Hex("#55555B"),
		sectionTitle: s.Hex("#84848A"),
		rowSubtitle:  s.Hex("#84848A"),
		rowHover:     s.Hex("#F4F4F7"),
		focusBorder:  s.Hex("#D4D4DC"),
		pillBg:       s.Hex("#EAEAEF"),
		backdrop:     s.RGBA(18, 18, 24, 0.22),
	}
}

func (m *Model) settingsThemedView(draw func(settingsDesign)) {
	c := ui.Current()
	c.Root().Style(s.Background(func() s.Color {
		return s.Hex(WindowBackgroundHex(m.darkView.Get()))
	}))
	ui.DynamicOn(func() viewKey {
		return viewKey{dark: m.darkView.Get(), locale: m.localeView.Get()}
	}, func(viewKey) {
		theme, d := m.settingsTheme()
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { draw(d) })
	})
}

func (m *Model) settingsTheme() (*ui.Theme, settingsDesign) {
	if m.Dark {
		d := settingsDarkDesign()
		return buildUITheme(d.design, true), d
	}
	d := settingsLightDesign()
	return buildUITheme(d.design, false), d
}

func applySettingsCardElevation(el ui.Element, d settingsDesign) ui.Element {
	return el.Style(s.Shadow(
		s.BoxShadow{Y: 1, Blur: 0, Color: d.highlight, Inset: true},
	))
}

func settingsControlElevation(d settingsDesign) s.Attr {
	return s.Shadow(
		s.BoxShadow{Y: 1, Blur: 0, Color: d.highlight, Inset: true},
		s.BoxShadow{Y: 1, Blur: 2, Color: d.shadow},
	)
}

func applySettingsControlElevation(el ui.Element, d settingsDesign) ui.Element {
	return el.Style(settingsControlElevation(d))
}

func applySettingsPopoverElevation(el ui.Element, d settingsDesign) ui.Element {
	return el.Style(s.Shadow(
		s.BoxShadow{Y: 1, Blur: 0, Color: d.highlight, Inset: true},
		s.BoxShadow{Y: 2, Blur: 8, Color: d.popoverShadow1},
		s.BoxShadow{Y: 10, Blur: 26, Color: d.popoverShadow2},
	))
}
