package preview

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	darkBackgroundHex  = "#111113"
	lightBackgroundHex = "#F5F5F7"
	appleBlueDarkHex   = "#0A84FF"
	appleBlueLightHex  = "#007AFF"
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
	primary       s.Color
	primaryHover  s.Color
	primaryPress  s.Color
	primaryText   s.Color
	disabledBg    s.Color
	disabledText  s.Color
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
	accent := s.Hex(appleBlueDarkHex)
	return design{
		dark:          true,
		background:    s.Hex(darkBackgroundHex),
		rail:          s.Hex("#0B0B0D"),
		surface:       s.Hex("#1C1C1E"),
		surfaceHover:  s.Hex("#252528"),
		surfaceActive: s.Hex("#2E2E32"),
		elevated:      s.Hex("#242426"),
		inputBg:       s.Hex("#141416"),
		border:        s.Hex("#2C2C2E"),
		borderStrong:  s.Hex("#3A3A3D"),
		divider:       s.Hex("#242426"),
		windowBorder:  s.RGBA(255, 255, 255, 0.10),
		highlight:     s.RGBA(255, 255, 255, 0.06),
		textSelection: s.RGBA(10, 132, 255, 0.30),
		shadow:        s.RGBA(0, 0, 0, 0.36),
		text:          s.Hex("#F5F5F7"),
		secondary:     s.Hex("#AEAEB2"),
		muted:         s.Hex("#8E8E93"),
		toolbarIcon:   s.Hex("#AEAEB2"),
		primary:       s.Hex("#F5F5F7"),
		primaryHover:  s.Hex("#FFFFFF"),
		primaryPress:  s.Hex("#D1D1D6"),
		primaryText:   s.Hex("#111113"),
		disabledBg:    s.Hex("#19191B"),
		disabledText:  s.Hex("#636366"),
		accent:        accent,
		accentHover:   s.Hex("#3399FF"),
		accentPressed: s.Hex("#006EE6"),
		accentText:    s.Hex("#FFFFFF"),
		accentSoft:    s.Hex("#409CFF"),
		accentQuiet:   s.RGBA(10, 132, 255, 0.16),
		accentRing:    s.RGBA(10, 132, 255, 0.50),
		actionIcon:    s.Hex("#E5E5EA"),
		caret:         s.Hex("#F5F5F7"),
		switchAccent:  accent,
		switchHover:   s.Hex("#3399FF"),
		switchPressed: s.Hex("#006EE6"),
		activity:      s.Hex("#D1D1D6"),
		success:       s.Hex("#32D74B"),
		successQuiet:  s.RGBA(50, 215, 75, 0.14),
		errorText:     s.Hex("#FF6961"),
		errorQuiet:    s.RGBA(255, 105, 97, 0.13),
	}
}

func lightDesign() design {
	accent := s.Hex(appleBlueLightHex)
	return design{
		dark:          false,
		background:    s.Hex(lightBackgroundHex),
		rail:          s.Hex("#ECECEE"),
		surface:       s.Hex("#FFFFFF"),
		surfaceHover:  s.Hex("#F2F2F5"),
		surfaceActive: s.Hex("#E5E5EA"),
		elevated:      s.Hex("#FFFFFF"),
		inputBg:       s.Hex("#F8F8FA"),
		border:        s.Hex("#E2E2E7"),
		borderStrong:  s.Hex("#CECED6"),
		divider:       s.Hex("#EBEBF0"),
		windowBorder:  s.RGBA(0, 0, 0, 0.08),
		highlight:     s.RGBA(255, 255, 255, 0.94),
		textSelection: s.RGBA(0, 122, 255, 0.18),
		shadow:        s.RGBA(0, 0, 0, 0.055),
		text:          s.Hex("#1D1D1F"),
		secondary:     s.Hex("#515154"),
		muted:         s.Hex("#6E6E73"),
		toolbarIcon:   s.Hex("#515154"),
		primary:       s.Hex("#1D1D1F"),
		primaryHover:  s.Hex("#323236"),
		primaryPress:  s.Hex("#000000"),
		primaryText:   s.Hex("#FFFFFF"),
		disabledBg:    s.Hex("#EFEFF2"),
		disabledText:  s.Hex("#86868B"),
		accent:        accent,
		accentHover:   s.Hex("#0066D6"),
		accentPressed: s.Hex("#0051A8"),
		accentText:    s.Hex("#FFFFFF"),
		accentSoft:    accent,
		accentQuiet:   s.RGBA(0, 122, 255, 0.10),
		accentRing:    s.RGBA(0, 122, 255, 0.35),
		actionIcon:    s.Hex("#515154"),
		caret:         s.Hex("#1D1D1F"),
		switchAccent:  accent,
		switchHover:   s.Hex("#0066D6"),
		switchPressed: s.Hex("#0051A8"),
		activity:      s.Hex("#515154"),
		success:       s.Hex("#1B7F4B"),
		successQuiet:  s.RGBA(27, 127, 75, 0.10),
		errorText:     s.Hex("#C92A2A"),
		errorQuiet:    s.RGBA(201, 42, 42, 0.09),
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
