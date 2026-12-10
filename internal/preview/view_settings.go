package preview

import (
	"fmt"
	"strings"
	"time"

	"glint/internal/i18n"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	settingsPageAnimation = ui.Animation{
		Duration: 220 * time.Millisecond,
		Ease:     ui.EaseOut,
	}
	settingsPageTransition       = s.Of(ui.Animate(&ui.Transition{Animation: settingsPageAnimation, Position: true, Pose: true, Opacity: true}), s.Enter(s.Y(6), s.Opacity(0)), s.Exit(s.Y(-4), s.Opacity(0)))
	settingsNavSelectorAnimation = ui.Animation{
		Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.08},
	}
	settingsNavSelectorTransition = s.Of(ui.Animate(&ui.Transition{Animation: settingsNavSelectorAnimation, Position: true}))
	settingsNavContentTransition  = s.Of(ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.EaseOut}, Colors: true}))
	themeSelectorAnimation        = ui.Animation{
		Spring: ui.SpringOptions{Duration: 220 * time.Millisecond, Bounce: 0.06},
	}
	themeSelectorTransition = s.Of(ui.Animate(&ui.Transition{Animation: themeSelectorAnimation, Position: true, Size: true}))
)

const (
	settingsNavItemHeight = 34
	settingsNavItemGap    = 3
	settingsRowHeight     = 44
	themeSelectorPadding  = 2
	themeSelectorGap      = 2
	themeSelectorHeight   = 28
	themeOptionHeight     = 22
)

var (
	themeOptionWidthsZH = [...]float32{44, 44, 68}
	themeOptionWidthsEN = [...]float32{48, 48, 56}
)

func themeOptionWidthsFor(t i18n.Messages) [3]float32 {
	if t.IsEnglish() {
		return themeOptionWidthsEN
	}
	return themeOptionWidthsZH
}

func (m *Model) SettingsView() {
	c := ui.Current()
	section := ui.NewSignal(m.Section)
	bar := c.TitleBar()
	m.themedView(func(d design) {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			m.settingsRail(d, section)
			ui.Box().Style(s.Width(1), s.Background(d.divider))
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.DynamicOn(section.Get, func(Section) { m.settingsPage(d) })
			})
		})
		ui.Box().Key("settings-drag-region").Label("settings-drag-region").
			Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
				s.Height(func() float32 { metrics := bar.Get(); return max(28, metrics.Height, metrics.Bottom) }), s.ZIndex(20)).
			Role(ui.RoleNone).DragWindow()
	})
}

func (m *Model) settingsPage(d design) {
	label := "settings-page-" + settingsPageLabel(m.Section)

	ui.Box().
		Key(label).
		Label(label).
		Style(s.Width(s.Fill), s.Height(s.Fill)).
		Style(settingsPageTransition).
		Children(func() {

			if m.settingsPageScrolls() {
				ui.ScrollView().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
					m.settingsContent(d)
				})
				return
			}
			m.settingsContent(d)
		})
}

func settingsPageLabel(section Section) string {
	switch section {
	case SectionServices:
		return "services"
	case SectionOCR:
		return "ocr"
	case SectionAbout:
		return "about"
	default:
		return "general"
	}
}

func (m *Model) settingsPageScrolls() bool {
	return m.Section != SectionServices
}

func (m *Model) settingsContent(d design) {
	bar := ui.Current().TitleBar()
	if m.Section == SectionServices {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(26, 18, 18, 18)).Children(func() {
			m.servicesPage(d)
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(func() s.Edges {
		return s.Pad(settingsContentTopInset(bar.Get()), 30, 26, 30)
	}), s.Gap(16)).Children(func() {
		switch m.Section {
		case SectionOCR:
			m.ocrPage(d)
		case SectionAbout:
			m.aboutPage(d)
		default:
			m.generalPage(d)
		}
	})
}

func settingsContentTopInset(bar ui.TitleBar) float32 {
	if bar.Right > 0 && bar.Left == 0 {
		return max(float32(30), bar.Bottom+4)
	}
	return 30
}

func settingsRailTopInset(bar ui.TitleBar) float32 {
	if bar.Left > 0 {
		return max(float32(settingsTopPadding), bar.Bottom+8)
	}
	return 22
}

func (m *Model) settingsRail(d design, section *ui.Signal[Section]) {
	bar := ui.Current().TitleBar()

	ui.Column().Style(s.Width(settingsRailWidth), s.NoShrink(true), s.Height(s.Fill), s.Padding(func() s.Edges { return s.Pad(settingsRailTopInset(bar.Get()), 12, 14, 12) }), s.Background(d.rail)).Children(func() {
		ui.Row().Style(s.Height(30), s.Gap(9), s.Align(s.Center), s.Padding(0, 6, 0, 6)).Children(func() {

			brandBadge := ui.Box().Style(s.Width(26), s.Height(24), s.Radius(7), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Align(s.Center), s.Justify(s.Center))
			applyCardElevation(brandBadge, d).Children(func() {

				ui.Icon(logoMark).Style(s.Width(17), s.Height(12), s.TextColor(d.text))
			})

			ui.Text("Glint").Style(s.FontSize(14), s.FontWeight(650), s.LetterSpacing(-0.15), s.TextColor(d.text))
		})
		ui.Box().Style(s.Height(20), s.NoShrink(true))
		ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(settingsNavItemGap)).Children(func() {
			selector := ui.Box().Key("settings-nav-selector").Label("settings-nav-selector").
				Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(settingsNavItemHeight), s.Radius(8),
					s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.ZIndex(-1),
					s.Dynamic(func() s.Attr {
						if section.Get() == SectionAbout {
							return s.Bottom(0)
						}
						return s.Top(settingsNavSelectorTop(section.Get()))
					}), settingsNavSelectorTransition).IgnoreInput(true)
			applyCardElevation(selector, d)
			t := m.messages()
			m.navItem(d, section, SectionGeneral, t.NavGeneral, iconGeneral)
			m.navItem(d, section, SectionServices, t.NavServices, iconServices)
			m.navItem(d, section, SectionOCR, t.NavOCR, iconOCR)
			ui.Spacer()
			m.navItem(d, section, SectionAbout, t.NavAbout, iconAbout)
		})
	})
}

func (m *Model) navItem(d design, active *ui.Signal[Section], section Section, label string, icon *ui.SVG) {
	selected := func() bool { return active.Get() == section }
	button := ui.ButtonBase().Key(fmt.Sprintf("nav-%d", section)).Label(label).
		Style(s.Width(s.Fill), s.Height(settingsNavItemHeight), s.Padding(0, 10), s.Radius(8), s.Cursor(s.CursorPointer),
			s.TextColor(d.secondary), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
			s.Pressed(s.Scale(0.985)), s.When(selected, s.TextColor(d.text), s.FontWeight(600)),
			buttonPressMotion)
	button.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.Width(15.5), s.Height(15.5), s.TextColor(d.muted),
				s.When(selected, s.TextColor(d.accentSoft)), settingsNavContentTransition)
			ui.Text(label).Style(s.FontSize(12.5), settingsNavContentTransition)
		})
	})
	button.OnClick(func() {
		if m.Section != section {
			m.CancelShortcutCapture()
		}
		if section == SectionServices {
			m.ensureServiceSelection()
		}
		m.Section = section
		active.Set(section)
	})
}

func settingsNavSelectorTop(section Section) float32 {
	switch section {
	case SectionServices:
		return settingsNavItemHeight + settingsNavItemGap
	case SectionOCR:
		return 2 * (settingsNavItemHeight + settingsNavItemGap)
	default:
		return 0
	}
}

func (m *Model) pageHeader(d design, title string, subtitles ...string) {
	if len(subtitles) > 0 {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(4)).Children(func() {
			settingsHeading(d, title)

			ui.Text(subtitles[0]).Style(s.Width(s.Fill), s.FontSize(11.5), s.FixedLineHeight(17), s.TextColor(d.muted))
		})
		return
	}
	settingsHeading(d, title).Style(s.Width(s.Fill), s.Height(26))
}

func settingsHeading(d design, title string) ui.Element {

	return ui.Text(title).Role(ui.RoleHeading).Level(1).
		Style(s.FontSize(19), s.FontWeight(650), s.LetterSpacing(-0.2), s.TextColor(d.text))
}

func settingsCard(d design, body func()) {
	card := ui.Column().Style(s.Width(s.Fill), s.Radius(10), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Overflow(s.Clip))
	applyCardElevation(card, d).Children(body)
}

func settingsGroup(d design, title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.LetterSpacing(0.3), s.TextColor(d.muted), s.Padding(0, 2))
		settingsCard(d, body)
	})
}

func settingsRowDivider(d design) {
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 14, 0, 14)).Children(func() {

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(d.divider))
	})
}

func (m *Model) generalPage(d design) {
	t := m.messages()
	m.pageHeader(d, t.NavGeneral)

	settingsCard(d, func() {
		m.appLanguageRow(d)
	})

	settingsGroup(d, t.ShortcutsGroup, func() {
		m.shortcutRow(d, shortcutSelection, t.HotkeySelection, t.HotkeySelectionD, func() string { return m.Config.Hotkeys.Selection })
		settingsRowDivider(d)
		m.shortcutRow(d, shortcutScreenshot, t.HotkeyScreenshot, t.HotkeyScreenshotD, func() string { return m.Config.Hotkeys.Screenshot })
		settingsRowDivider(d)
		m.shortcutRow(d, shortcutInput, t.HotkeyInput, t.HotkeyInputD, func() string { return m.Config.Hotkeys.Input })
	})

	settingsGroup(d, t.TranslationGroup, func() {
		m.languageRow(d)
		settingsRowDivider(d)
		m.configToggleRow(d, t.KeepParagraphs, t.KeepParagraphsD,
			&m.Config.KeepTranslationParagraphs)
	})

	settingsGroup(d, t.AppearanceGroup, func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14, 0, 14), s.Gap(16), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(2)).Children(func() {
				ui.Text(t.ThemeLabel).Style(s.FontSize(12.5), s.FontWeight(520), s.TextColor(d.text))
			})
			m.themeSelector(d)
		})
	})
}

func (m *Model) ocrPage(d design) {
	t := m.messages()
	m.pageHeader(d, t.NavOCR)

	settingsGroup(d, t.ScreenshotOCRGroup, func() {
		m.shortcutRow(d, shortcutOCR, t.ShortcutLabel, t.HotkeyOCRD, func() string { return m.Config.Hotkeys.OCR })
	})

	settingsGroup(d, t.OutputGroup, func() {
		m.configToggleRow(d, t.KeepOCRParagraphs, t.KeepOCRParagraphsD,
			&m.Config.KeepOCRParagraphs)
		settingsRowDivider(d)
		m.configToggleRow(d, t.OCRAutoCopy, t.OCRAutoCopyD,
			&m.Config.OCRAutoCopy)
	})
}

func (m *Model) aboutPage(d design) {
	t := m.messages()
	m.pageHeader(d, t.NavAbout, t.AboutSubtitle)

	hero := ui.Row().Style(s.Width(s.Fill), s.Padding(16), s.Gap(14), s.Align(s.Center), s.Radius(10), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border))
	applyCardElevation(hero, d).Children(func() {
		emblem := ui.Box().Style(s.Width(46), s.Height(46), s.Radius(12), ui.GradientFill(ui.LinearGradient{
			From:  d.elevated,
			To:    d.rail,
			Angle: 180,
		}), s.BorderWidth(1), s.BorderColor(d.borderStrong), s.Align(s.Center), s.Justify(s.Center))
		applyCardElevation(emblem, d).Children(func() {
			ui.Icon(logoMark).Style(s.Width(28), s.Height(19), s.TextColor(d.text))
		})
		ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
			ui.Text("Glint").Style(s.FontSize(16), s.FontWeight(650), s.LetterSpacing(-0.2), s.TextColor(d.text))
			ui.Text(t.AboutTagline).Style(s.FontSize(11), s.TextColor(d.muted))
		})
	})

	m.updatesGroup(d)
}

func (m *Model) updatesGroup(d design) {
	c := ui.Current()
	t := m.messages()
	settingsGroup(d, t.UpdatesGroup, func() {
		m.toggleRow(
			d,
			t.AutoCheckUpdates,
			func() string {
				m.updateView.Get()
				return t.UpdateCheckSubtitle(c.Now(), m.UpdateState.LastCheck)
			},
			m.updateView,
			func() bool { return m.UpdateState.AutomaticChecks },
			m.setAutomaticChecks,
		)
		settingsRowDivider(d)
		m.toggleRow(
			d,
			t.AutoDownloads,
			func() string { return t.AutoDownloadsD },
			m.updateView,
			func() bool { return m.UpdateState.AutomaticDownloads },
			m.setAutomaticDownloads,
		)
		settingsRowDivider(d)
		ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Text(func() string {
				m.updateView.Get()
				return t.CurrentVersion + " " + m.displayVersion()
			}).Style(s.Grow(1), s.MinWidth(0), s.FontSize(12.5), s.FontWeight(520), s.TextColor(d.text))

			button := ui.ButtonBase().Key("settings-check-updates").Label(t.CheckForUpdates).
				Style(s.Height(28), s.Padding(0, 12), s.Radius(7), s.Cursor(s.CursorPointer),
					s.Background(d.elevated), s.BorderWidth(1), s.BorderColor(d.borderStrong), s.TextColor(d.text),
					s.Hover(s.Background(d.surfaceHover), s.BorderColor(d.borderStrong.Mix(d.text, 0.14))),
					s.Pressed(s.Background(d.surfaceActive), s.Scale(0.975)),
					buttonPressMotion)
			applyCardElevation(button, d).Children(func() {
				ui.Text(t.CheckForUpdates).Style(s.FontSize(11.5), s.FontWeight(560))
			})
			button.OnClick(m.checkForUpdates)
		})
	})
}

func (m *Model) displayVersion() string {
	version := strings.TrimSpace(m.AppVersion)
	if version == "" {
		return m.messages().UnknownVersion
	}
	return version
}

func (m *Model) shortcutRow(d design, target shortcutTarget, name, detail string, chord func() string) {
	c := ui.Current()
	recording := func() bool {
		m.shortcutView.Get()
		return m.shortcutCapture == target
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(520), s.TextColor(d.text))
			ui.Text(detail).Style(s.FontSize(10.5), s.TextColor(d.muted))
		})
		t := m.messages()
		button := ui.ButtonBase().Key("shortcut-capture-"+shortcutTargetName(target)).
			Label(t.SetShortcutLabel(name)).Style(s.MinWidth(56), s.Height(25), s.Padding(0, 6), s.Radius(6),
			s.Cursor(s.CursorPointer), s.Background(d.elevated), s.BorderWidth(1), s.BorderColor(d.borderStrong), s.TextColor(d.secondary),
			s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)), s.Pressed(s.Background(d.surfaceActive), s.Scale(0.96)),
			s.When(recording, s.Background(d.accentQuiet), s.BorderColor(d.accent), s.TextColor(d.accentSoft)),
			buttonPressMotion)
		applyCardElevation(button, d)
		button.OnKey(func(event ui.KeyEvent) bool { return m.CaptureShortcut(event, c.Now()) })
		button.OnClick(func() {
			if m.shortcutCapture != target {
				m.beginShortcutCapture(target)
				button.Focus()
			}
		})
		button.Children(func() {
			ui.Text(func() string { m.configView.Get(); return m.shortcutDisplay(chord()) }).
				Style(s.FontSize(10.5), s.FontWeight(600), s.LetterSpacing(0.4))
		})
	})
	ui.Dynamic(func() {
		if recording() && m.shortcutError != "" {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 14, 10, 14)).Children(func() {
				statusPill("shortcut-error-"+shortcutTargetName(target), m.shortcutError, d.errorText, d.errorQuiet, d.errorText)
			})
		}
	})
}

func shortcutTargetName(target shortcutTarget) string {
	switch target {
	case shortcutSelection:
		return "selection"
	case shortcutScreenshot:
		return "screenshot"
	case shortcutInput:
		return "input"
	case shortcutOCR:
		return "ocr"
	default:
		return "none"
	}
}

func (m *Model) configToggleRow(d design, name, detail string, on *bool) {
	m.toggleRow(
		d,
		name,
		func() string { return detail },
		m.configView,
		func() bool { return *on },
		func(value bool) {
			*on = value
			m.savePreferences()
		},
	)
}

func (m *Model) toggleRow(
	d design,
	name string,
	detail func() string,
	revision *ui.Signal[uint64],
	get func() bool,
	set func(bool),
) {
	ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(12.5), s.FontWeight(520), s.TextColor(d.text))
			ui.Text(detail).Style(s.FontSize(10.5), s.TextColor(d.muted))
		})
		value := ui.NewSignal(get())
		ui.Watch(revision.Get, func(uint64, uint64) { value.Set(get()) })
		compactSwitch(d, value, "settings-toggle-"+name, name).OnChange(func() {
			set(value.Peek())
		})
	})
}

func (m *Model) languageRow(d design) {
	t := m.messages()
	english := t.IsEnglish()
	options := make([]string, 0, len(translationLanguages))
	for _, language := range translationLanguages {
		options = append(options, translationLanguageLabel(language.code, english))
	}
	current := ui.NewSignal(translationLanguageLabel(m.Config.DefaultTarget, english))
	ui.Watch(m.configView.Get, func(uint64, uint64) {
		current.Set(translationLanguageLabel(m.Config.DefaultTarget, english))
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14, 0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(t.DefaultTargetLang).Style(s.Grow(1), s.FontSize(12.5), s.FontWeight(520), s.TextColor(d.text))

		selector := ui.Select(current, options).Style(s.Width(152), s.Height(28), s.Radius(7), s.Background(d.inputBg), s.BorderWidth(1), s.BorderColor(d.border), s.FontSize(12), s.Cursor(s.CursorPointer)).Label(t.DefaultTargetLang)

		selector.OnChange(func() {
			for _, language := range translationLanguages {
				if current.Peek() == translationLanguageLabel(language.code, english) {
					m.Config.DefaultTarget = language.code
					m.savePreferences()
					break
				}
			}
		})
	})
}

func (m *Model) appLanguageRow(d design) {
	t := m.messages()
	settingsOrder := [...]string{i18n.SettingSystem, i18n.LangZH, i18n.LangEN}
	options := make([]string, len(settingsOrder))
	for i, code := range settingsOrder {
		options[i] = t.LanguageOptionLabel(code)
	}
	current := ui.NewSignal(t.LanguageOptionLabel(m.Config.Language))
	ui.Watch(m.configView.Get, func(uint64, uint64) {
		current.Set(t.LanguageOptionLabel(m.Config.Language))
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14, 0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(t.LanguageLabel).Style(s.Grow(1), s.FontSize(12.5), s.FontWeight(520), s.TextColor(d.text))

		selector := ui.Select(current, options).Key("settings-app-language").
			Style(s.Width(152), s.Height(28), s.Radius(7), s.Background(d.inputBg), s.BorderWidth(1), s.BorderColor(d.border), s.FontSize(12), s.Cursor(s.CursorPointer)).
			Label(t.LanguageLabel)

		selector.OnChange(func() {
			selectedLabel := current.Peek()
			for i, label := range options {
				if label == selectedLabel {
					m.Config.Language = settingsOrder[i]
					m.savePreferences()
					break
				}
			}
		})
	})
}

func (m *Model) themeSelector(d design) {
	t := m.messages()
	widths := themeOptionWidthsFor(t)
	themes := [...]string{"light", "dark", "system"}
	labels := [...]string{t.ThemeLight, t.ThemeDark, t.ThemeSystem}
	selected := func() int {
		m.configView.Get()
		for i, theme := range themes {
			if m.Config.Theme == theme {
				return i
			}
		}
		return 0
	}
	groupWidth := float32(2*themeSelectorPadding + 2*themeSelectorGap)
	for _, width := range widths {
		groupWidth += width
	}
	ui.Row().Style(s.Height(themeSelectorHeight), s.Width(groupWidth), s.Padding(themeSelectorPadding),
		s.Gap(themeSelectorGap), s.Radius(8), s.Background(d.rail), s.BorderWidth(1), s.BorderColor(d.border)).Children(func() {
		ui.Box().Key("theme-selector").Label("theme-selector").Style(s.Position(s.Absolute),
			s.Left(func() float32 { return themeSelectorOffset(widths, selected()) }), s.Top(themeSelectorPadding),
			s.Width(func() float32 { return widths[selected()] }), s.Height(themeOptionHeight),
			s.Radius(5.5), s.Background(d.elevated), s.BorderWidth(1), s.BorderColor(d.borderStrong),
			s.ZIndex(-1), themeSelectorTransition).IgnoreInput(true)
		for i, label := range labels {
			active := func() bool { return selected() == i }
			ui.ButtonBase().Key(fmt.Sprintf("theme-%d", i)).Label(label).Checked(active).
				Style(s.Width(widths[i]), s.Height(themeOptionHeight), s.Radius(5.5), s.Cursor(s.CursorPointer),
					s.TextColor(d.muted), s.Hover(s.TextColor(d.text)), s.When(active, s.TextColor(d.text)), buttonMotion).
				OnClick(func() { m.Config.Theme = themes[i]; m.savePreferences() }).
				Children(func() { ui.Text(label).Style(s.FontSize(10.5), s.FontWeight(560)) })
		}
	})
}

func themeSelectorOffset(widths [3]float32, index int) float32 {
	offset := float32(themeSelectorPadding)
	for i := 0; i < index; i++ {
		offset += widths[i] + themeSelectorGap
	}
	return offset
}
