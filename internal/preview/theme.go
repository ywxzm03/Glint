package preview

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	darkBackgroundHex  = "#111215"
	lightBackgroundHex = "#F5F5F5"
	interactionBlueHex = "#1F6FEB"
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
	dark          bool
	background    s.Color
	rail          s.Color
	surface       s.Color
	surfaceHover  s.Color
	surfaceActive s.Color
	elevated      s.Color
	inputBg       s.Color
	border        s.Color
	borderStrong  s.Color
	divider       s.Color
	windowBorder  s.Color
	highlight     s.Color
	textSelection s.Color
	shadow        s.Color
	text          s.Color
	secondary     s.Color
	muted         s.Color
	toolbarIcon   s.Color
	accent        s.Color
	accentHover   s.Color
	accentPressed s.Color
	accentText    s.Color
	accentSoft    s.Color
	accentQuiet   s.Color
	accentRing    s.Color
	actionIcon    s.Color
	caret         s.Color
	switchAccent  s.Color
	switchHover   s.Color
	switchPressed s.Color
	activity      s.Color
	success       s.Color
	successQuiet  s.Color
	errorText     s.Color
	errorQuiet    s.Color
}

func darkDesign() design {
	accent := s.Hex(interactionBlueHex)
	return design{
		dark:          true,
		background:    s.Hex(darkBackgroundHex),
		rail:          s.Hex("#0C0D10"),
		surface:       s.Hex("#181A1F"),
		surfaceHover:  s.Hex("#20232B"),
		surfaceActive: s.Hex("#262A34"),
		elevated:      s.Hex("#232730"),
		inputBg:       s.Hex("#121418"),
		border:        s.Hex("#262932"),
		borderStrong:  s.Hex("#353A47"),
		divider:       s.Hex("#1F222A"),
		windowBorder:  s.RGBA(255, 255, 255, 0.09),
		highlight:     s.RGBA(255, 255, 255, 0.055),
		textSelection: s.RGBA(88, 156, 255, 0.32),
		shadow:        s.RGBA(0, 0, 0, 0.36),
		text:          s.Hex("#F3F4F6"),
		secondary:     s.Hex("#A8AEBA"),
		muted:         s.Hex("#6E7482"),
		toolbarIcon:   s.Hex("#B2B8C5"),
		accent:        accent,
		accentHover:   s.Hex("#347EF2"),
		accentPressed: s.Hex("#195ED0"),
		accentText:    s.Hex("#FFFFFF"),
		accentSoft:    s.Hex("#589CFF"),
		accentQuiet:   s.RGBA(31, 111, 235, 0.16),
		accentRing:    s.RGBA(68, 147, 248, 0.55),
		actionIcon:    s.Hex("#F3F4F6"),
		caret:         s.Hex(interactionBlueHex),
		switchAccent:  accent,
		switchHover:   s.Hex("#347EF2"),
		switchPressed: s.Hex("#195ED0"),
		activity:      s.Hex("#E5A93C"),
		success:       s.Hex("#34C77B"),
		successQuiet:  s.RGBA(52, 199, 123, 0.14),
		errorText:     s.Hex("#F06E6E"),
		errorQuiet:    s.RGBA(240, 110, 110, 0.12),
	}
}

func lightDesign() design {
	accent := s.Hex("#383838")
	return design{
		dark:          false,
		background:    s.Hex(lightBackgroundHex),
		rail:          s.Hex("#F0F0F0"),
		surface:       s.Hex("#FFFFFF"),
		surfaceHover:  s.Hex("#F3F3F3"),
		surfaceActive: s.Hex("#E9E9E9"),
		elevated:      s.Hex("#FFFFFF"),
		inputBg:       s.Hex("#F8F8F8"),
		border:        s.Hex("#E2E2E2"),
		borderStrong:  s.Hex("#CECECE"),
		divider:       s.Hex("#ECECEC"),
		windowBorder:  s.RGBA(0, 0, 0, 0.08),
		highlight:     s.RGBA(255, 255, 255, 0.92),
		textSelection: s.RGBA(0, 0, 0, 0.14),
		shadow:        s.RGBA(0, 0, 0, 0.06),
		text:          s.Hex("#383838"),
		secondary:     s.Hex("#676767"),
		muted:         s.Hex("#8C8C8C"),
		toolbarIcon:   s.Hex("#6B6B6B"),
		accent:        accent,
		accentHover:   s.Hex("#4A4A4A"),
		accentPressed: s.Hex("#242424"),
		accentText:    s.Hex("#FFFFFF"),
		accentSoft:    s.Hex("#666666"),
		accentQuiet:   s.RGBA(0, 0, 0, 0.06),
		accentRing:    s.RGBA(0, 0, 0, 0.16),
		actionIcon:    s.Hex("#666666"),
		caret:         s.Hex(interactionBlueHex),
		switchAccent:  s.Hex("#0A84FF"),
		switchHover:   s.Hex("#0071E3"),
		switchPressed: s.Hex("#0062CC"),
		activity:      s.Hex("#666666"),
		success:       s.Hex("#1F7A4C"),
		successQuiet:  s.RGBA(31, 122, 76, 0.09),
		errorText:     s.Hex("#B33A3A"),
		errorQuiet:    s.RGBA(179, 58, 58, 0.09),
	}
}

type viewKey struct {
	dark   bool
	locale string
}

func (m *Model) themedView(draw func(design)) {
	c := ui.Current()
	c.Root().Style(s.Background(func() s.Color {
		if m.darkView.Get() {
			return s.Hex(darkBackgroundHex)
		}
		return s.Hex(lightBackgroundHex)
	}))
	ui.DynamicOn(func() viewKey {
		return viewKey{dark: m.darkView.Get(), locale: m.localeView.Get()}
	}, func(viewKey) {
		theme, d := m.theme()
		ui.Themed(theme).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() { draw(d) })
	})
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
	t.SurfacePressed = d.surfaceActive
	t.Border = d.border
	t.Text = d.text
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
	return t, d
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
