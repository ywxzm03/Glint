package preview

import (
	"time"

	"glint/internal/i18n"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	compactSwitchWidth   = 32
	compactSwitchHeight  = 18
	copyFeedbackDuration = 1400 * time.Millisecond
)

var (
	buttonMotion      = ui.Animate(&ui.Transition{Animation: colorHoverAnim, Colors: true, Shadow: true})
	buttonPressMotion = ui.Animate(&ui.Transition{Animation: pressScaleAnim, Colors: true, Pose: true})

	menuPanelEnterFromTop = s.Of(
		ui.Animate(&ui.Transition{
			Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.06}},
			Pose:      true,
			Opacity:   true,
		}),
		s.Enter(s.Y(-4), s.Scale(0.97), s.Opacity(0)),
		s.Exit(s.Y(-3), s.Scale(0.98), s.Opacity(0)),
	)
	menuPanelEnterFromBottom = s.Of(
		ui.Animate(&ui.Transition{
			Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.06}},
			Pose:      true,
			Opacity:   true,
		}),
		s.Enter(s.Y(4), s.Scale(0.97), s.Opacity(0)),
		s.Exit(s.Y(3), s.Scale(0.98), s.Opacity(0)),
	)
)

func styleGlintMenuPanel(panel ui.Element, d design, minWidth, maxWidth, maxHeight float32, side ui.Side) ui.Element {
	shadow := s.RGBA(0, 0, 0, 0.45)
	if !d.dark {
		shadow = s.RGBA(0, 0, 0, 0.14)
	}
	transition := menuPanelEnterFromTop
	if side == ui.SideTop {
		transition = menuPanelEnterFromBottom
	}
	scrollbar := translationScrollbarStyle(d)
	scrollbar.TrackWidth = 6
	scrollbar.ThumbWidth = 2.5
	return panel.FocusRing(false).ScrollbarStyle(scrollbar).
		Style(s.MinWidth(minWidth), s.MaxWidth(maxWidth), s.MaxHeight(maxHeight), s.Padding(4), s.Gap(2), s.Radius(10),
			s.Overflow(s.Scroll), s.Background(d.elevated), s.BorderWidth(1), s.BorderColor(d.borderStrong),
			s.Shadow(
				s.BoxShadow{Y: 1, Color: d.highlight, Inset: true},
				s.BoxShadow{Y: 10, Blur: 26, Spread: -6, Color: shadow},
			),
			transition)
}

func styleGlintMenuItem(item ui.Element, d design, height float32, selected bool) ui.Element {
	itemHover, itemPressed := d.surfaceActive, d.borderStrong
	if !d.dark {
		itemHover, itemPressed = d.surfaceHover, d.surfaceActive
	}
	ink := d.secondary
	if selected {
		ink = d.text
	}
	return item.FocusRing(false).Style(
		s.Width(s.Fill), s.Height(height), s.Padding(0, 10, 0, 8), s.Gap(8), s.Radius(6),
		s.Align(s.Center), s.Cursor(s.CursorPointer), s.TextColor(ink),
		s.Hover(s.Background(itemHover), s.TextColor(d.text)),
		s.Focused(s.Background(itemHover), s.TextColor(d.text)),
		s.Pressed(s.Background(itemPressed), s.TextColor(d.text)),
		s.Disabled(s.TextColor(d.muted.Alpha(0.5))),
		buttonMotion,
	)
}

func glintMenuCheckIcon(d design) {
	ui.Icon(iconCheck).Style(s.Width(13), s.Height(13), s.NoShrink(true), s.TextColor(d.primary))
}

func applyCardElevation(el ui.Element, d design) ui.Element {
	highlight := s.BoxShadow{Y: 1, Color: d.highlight, Inset: true}
	if d.dark {
		return el.Style(s.Shadow(highlight))
	}
	return el.Style(s.Shadow(highlight, s.BoxShadow{Y: 1, Blur: 4, Color: d.shadow}))
}

func compactSwitch(d design, enabled *ui.Signal[bool], key, label string) ui.Element {
	c := ui.Current()
	theme := ui.Untrack(func() ui.Theme { return *c.Theme() })
	theme.Accent = d.switchAccent
	theme.AccentHover = d.switchHover
	theme.AccentPressed = d.switchPressed
	theme.Selection = d.accentQuiet
	theme.Focus = d.accentRing
	theme.InactiveAccent = d.switchAccent
	var toggle ui.Element
	ui.Themed(&theme).Key(key).Style(s.Background(s.Transparent), s.NoShrink(true)).Children(func() {
		toggle = ui.Switch(enabled, "").Label(label).
			Style(s.Width(compactSwitchWidth), s.Height(compactSwitchHeight), s.Cursor(s.CursorPointer))
	})
	return toggle
}

func pinButton(d design, t i18n.Messages, pinned bool, toggle func()) {
	on := ui.NewSignal(pinned)
	pinButtonSignal(d, t, on, func() {
		toggle()
		on.Set(!on.Peek())
	})
}

func pinButtonSignal(d design, t i18n.Messages, on *ui.Signal[bool], toggle func()) {
	button := ui.ButtonBase().Key("window-pin").Label(func() string {
		if on.Get() {
			return t.UnpinWindow
		}
		return t.PinWindow
	}).Checked(on).Style(s.Width(24), s.Height(24), s.Radius(6), s.Cursor(s.CursorPointer),
		s.TextColor(d.toolbarIcon), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
		s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text), s.Scale(0.92)),
		s.When(on, s.Background(d.surfaceActive), s.TextColor(d.primary)),
		buttonPressMotion)
	button.Children(func() {
		ui.Icon(func() *ui.SVG {
			if on.Get() {
				return iconPinFilled
			}
			return iconPin
		}).Style(s.Width(14.5), s.Height(14.5), s.TextColor(d.toolbarIcon), s.Rotate(35),
			s.When(on, s.TextColor(d.primary), s.Rotate(0)),
			ui.Animate(&ui.Transition{Animation: pinSpringAnim, Pose: true}))
	})
	button.OnClick(toggle)
}

func settingsIconButton(d design, label string, onClick func()) {
	button := ui.ButtonBase().Key("open-settings").Label(label).
		Style(s.Width(24), s.Height(24), s.Radius(6), s.Cursor(s.CursorPointer),
			s.TextColor(d.toolbarIcon), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
			s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text), s.Scale(0.92)),
			buttonPressMotion)
	button.Children(func() {
		ui.Icon(iconSettings).Style(s.Width(14.5), s.Height(14.5))
	})
	button.OnClick(onClick)
}

func retryIconButton(d design, key, label string, size float32, onClick func()) ui.Element {
	button := ui.ButtonBase().Key(key).Label(label).
		Style(s.Width(size), s.Height(size), s.Radius(6), s.Cursor(s.CursorPointer),
			s.TextColor(d.actionIcon), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
			s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text), s.Scale(0.92)),
			buttonPressMotion)
	button.Children(func() {
		ui.Icon(iconRetry).Style(s.Width(14), s.Height(14))
	})
	button.OnClick(onClick)
	return button
}

func (m *Model) copyButton(d design, key, label string, text func() string, size float32) ui.Element {
	c := ui.Current()
	copied := ui.NewSignal(m.isRecentlyCopied(key, c.Now()))
	var cancel func()
	ui.OnCleanup(func() {
		if cancel != nil {
			cancel()
		}
	})
	button := ui.ButtonBase().Key(key).Label(label).Style(s.Width(size), s.Height(size), s.Radius(6),
		s.Cursor(s.CursorPointer), s.TextColor(d.actionIcon), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
		s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text), s.Scale(0.92)),
		s.When(copied, s.Background(d.successQuiet), s.TextColor(d.success)), buttonPressMotion)
	reset := func(after time.Duration) {
		if cancel != nil {
			cancel()
		}
		cancel = c.After(after, func() { copied.Set(false) })
	}
	if copied.Peek() {
		reset(copyFeedbackDuration - c.Now().Sub(m.copiedAt[key]))
	}
	button.OnClick(func() {
		c.Clipboard().SetText(text())
		m.markCopied(key, c.Now())
		copied.Set(true)
		reset(copyFeedbackDuration)
	})
	button.Children(func() {
		ui.Icon(func() *ui.SVG {
			if copied.Get() {
				return iconCheck
			}
			return iconCopy
		}).Style(s.Width(14.5), s.Height(14.5), s.TextColor(d.actionIcon), s.When(copied, s.TextColor(d.success))).ContentTransition(iconSwapTransition)
	})
	return button
}

func (m *Model) speakButton(
	d design,
	key string,
	label string,
	playingLabel string,
	text func() string,
	language func() string,
	size float32,
) ui.Element {
	playing := func() bool {
		speech := m.speechView.Get()
		return speech.key == key && speech.playing
	}
	button := ui.ButtonBase().Key(key).Label(func() string {
		if playing() {
			return playingLabel
		}
		return label
	}).Style(s.Width(size), s.Height(size), s.Radius(6), s.Cursor(s.CursorPointer),
		s.Hover(s.Background(d.surfaceHover)), s.Pressed(s.Background(d.surfaceActive), s.Scale(0.92)),
		s.When(playing, s.Background(d.surfaceActive)), buttonPressMotion)
	button.OnClick(func() { m.playSpeech(key, text(), language()) })
	button.Children(func() {
		ui.DynamicOn(playing, func(active bool) {
			if active {
				ui.Box().Style(s.Width(14.5), s.Height(14.5)).Draw(func(p *ui.Painter, r ui.Rect) {
					drawSpeakingIcon(p, r, d)
				})
				return
			}
			icon := iconSpeaker
			if !d.dark {
				icon = iconSpeakerStrong
			}
			ui.Icon(icon).Style(s.Width(14.5), s.Height(14.5), s.TextColor(d.actionIcon))
		})
	})
	return button
}

func statusPill(key, message string, dotColor, bgColor, textColor s.Color) {
	ui.Row().Key(key).Style(s.Width(s.Fill), s.Padding(6, 10), s.Gap(7), s.Align(s.Center),
		s.Radius(8), s.Background(bgColor),
		ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: ui.EaseOut}, Pose: true, Opacity: true}),
		s.Enter(s.Y(3), s.Opacity(0)), s.Exit(s.Y(-2), s.Opacity(0))).Children(func() {
		ui.Box().Style(s.Width(6), s.Height(6), s.NoShrink(true), s.Radius(3), s.Background(dotColor))
		ui.Text(message).Style(s.Grow(1), s.MinWidth(0), s.MaxLines(2), s.FontSize(11), s.TextColor(textColor)).Role(ui.RoleStatus)
	})
}
