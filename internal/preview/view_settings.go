package preview

import (
	"fmt"
	"strings"
	"time"

	"glint/internal/i18n"
	"glint/internal/settings"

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
	shortcutPillMotion            = ui.Animate(&ui.Transition{
		Pose:      true,
		Colors:    true,
		Animation: ui.Animation{Spring: ui.SpringOptions{Duration: 180 * time.Millisecond, Bounce: 0.16}},
	})
)

const (
	settingsNavItemHeight = 34
	settingsNavItemGap    = 3
	settingsRowHeight     = 42
	settingsSelectWidth   = 118
	settingsContentPadX   = 24
	settingsHeadingHeight = 28
	aboutGitHubURL        = "https://github.com/ywxzm03/Glint"
)

func (m *Model) SettingsView() {
	c := ui.Current()
	m.sectionView = ui.NewSignal(m.Section)
	section := m.sectionView
	bar := c.TitleBar()
	m.settingsThemedView(func(d settingsDesign) {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
			m.settingsRail(d, section)
			ui.Box().Style(s.Width(1), s.Background(d.railDivider))
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.DynamicOn(section.Get, func(Section) { m.settingsPage(d) })
			})
		})
		ui.Box().Key("settings-drag-region").Label("settings-drag-region").
			Style(s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0),
				s.Height(func() float32 { return settingsDragRegionHeight(bar.Get()) }), s.ZIndex(20)).
			Role(ui.RoleNone).DragWindow()
	})
}

func (m *Model) settingsPage(d settingsDesign) {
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
	case SectionFavorites:
		return "favorites"
	case SectionAbout:
		return "about"
	default:
		return "general"
	}
}

func (m *Model) settingsPageScrolls() bool {
	return m.Section != SectionServices && m.Section != SectionFavorites
}

func (m *Model) settingsContent(d settingsDesign) {
	bar := ui.Current().TitleBar()
	if m.Section == SectionFavorites {
		m.favoritesPage(d)
		return
	}
	if m.Section == SectionServices {
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(func() s.Edges {
			return s.Pad(settingsContentTopInset(bar.Get()), settingsContentPadX, 20, settingsContentPadX)
		})).Children(func() {
			m.servicesPage(d)
		})
		return
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(func() s.Edges {
		return s.Pad(settingsContentTopInset(bar.Get()), settingsContentPadX, 26, settingsContentPadX)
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

func settingsDragRegionHeight(bar ui.TitleBar) float32 {
	if bar.Bottom > 0 {
		return max(28, bar.Bottom)
	}
	return max(28, bar.Height)
}

func settingsContentTopInset(bar ui.TitleBar) float32 {
	drag := settingsDragRegionHeight(bar)
	if bar.Right > 0 && bar.Left == 0 {
		return max(float32(30), drag+4)
	}
	return max(float32(30), drag)
}

func settingsRailTopInset(bar ui.TitleBar) float32 {
	return max(float32(settingsTopPadding), bar.Bottom+8)
}

func (m *Model) settingsRail(d settingsDesign, section *ui.Signal[Section]) {
	bar := ui.Current().TitleBar()

	ui.Column().Style(s.Width(settingsRailWidth), s.NoShrink(true), s.Height(s.Fill), s.Padding(func() s.Edges { return s.Pad(settingsRailTopInset(bar.Get()), 12, 14, 12) }), s.Background(d.rail)).Children(func() {
		navigation := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(settingsNavItemGap))
		navigationSize := navigation.Size()
		navigation.Children(func() {
			ui.Box().Key("settings-nav-selector").Label("settings-nav-selector").
				Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(settingsNavItemHeight), s.Radius(8),
					s.Background(d.navSelection), s.ZIndex(-1),
					s.Top(func() float32 { return settingsNavSelectorTop(section.Get(), navigationSize.Get().Height) }),
					settingsNavSelectorTransition).IgnoreInput(true)
			t := m.messages()
			m.navItem(d, section, SectionGeneral, t.NavGeneral, iconGeneral)
			m.navItem(d, section, SectionServices, t.NavServices, iconServices)
			m.navItem(d, section, SectionOCR, t.NavOCR, iconOCR)
			m.navItem(d, section, SectionFavorites, t.NavFavorites, iconStar)
			ui.Spacer()
			m.navItem(d, section, SectionAbout, t.NavAbout, iconAbout)
		})
	})
}

func (m *Model) navItem(d settingsDesign, active *ui.Signal[Section], section Section, label string, icon *ui.SVG) {
	selected := func() bool { return active.Get() == section }
	button := ui.ButtonBase().Key(fmt.Sprintf("nav-%d", section)).Label(label).Style(
		s.Width(s.Fill), s.Height(settingsNavItemHeight), s.Padding(0, 10), s.Radius(8), s.Cursor(s.CursorPointer),
		s.Pressed(s.Background(d.surfaceActive), s.Scale(0.985)),
		s.Dynamic(func() s.Attr {
			if selected() {
				return s.Of(s.TextColor(d.text), s.FontWeight(600))
			}
			return s.Of(s.TextColor(d.navText), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)))
		}),
		buttonPressMotion,
	)
	button.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.Width(15.5), s.Height(15.5), s.TextColor(d.navText),
				s.When(selected, s.TextColor(d.text)), settingsNavContentTransition)
			ui.Text(label).Style(s.FontSize(13), settingsNavContentTransition)
		})
	})
	button.OnClick(func() {
		m.SetSection(section)
	})
}

func settingsNavSelectorTop(section Section, navigationHeight float32) float32 {
	switch section {
	case SectionServices:
		return settingsNavItemHeight + settingsNavItemGap
	case SectionOCR:
		return 2 * (settingsNavItemHeight + settingsNavItemGap)
	case SectionFavorites:
		return 3 * (settingsNavItemHeight + settingsNavItemGap)
	case SectionAbout:
		return max(0, navigationHeight-settingsNavItemHeight)
	default:
		return 0
	}
}

func settingsHeading(d settingsDesign, title string) ui.Element {
	return ui.Text(title).Role(ui.RoleHeading).Level(1).
		Style(s.Width(s.Fill), s.Height(settingsHeadingHeight), s.NoShrink(true),
			s.FontSize(19), s.FontWeight(650), s.LetterSpacing(-0.2), s.TextColor(d.text))
}

func settingsCard(d settingsDesign, body func()) {
	card := ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Overflow(s.Clip))
	applySettingsCardElevation(card, d).Children(body)
}

func settingsGroup(d settingsDesign, title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		ui.Text(title).Style(s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(600), s.LetterSpacing(0.3), s.TextColor(d.sectionTitle), s.Padding(0, 2))
		settingsCard(d, body)
	})
}

func settingsRowDivider(d settingsDesign) {
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 14, 0, 14)).Children(func() {

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(d.divider))
	})
}

func (m *Model) settingsNoticeBanner(d settingsDesign) {
	ui.Dynamic(func() {
		m.serviceStatus.Get()
		if m.SettingsNotice == "" {
			return
		}
		statusPill("settings-error-notice", m.SettingsNotice, d.errorText, d.errorQuiet, d.errorText)
	})
}

func (m *Model) generalPage(d settingsDesign) {
	t := m.messages()
	settingsHeading(d, t.NavGeneral)
	m.settingsNoticeBanner(d)

	settingsGroup(d, t.ShortcutsGroup, func() {
		m.shortcutRow(d, shortcutSelection, t.HotkeySelection, func() string { return m.Config.Hotkeys.Selection })
		settingsRowDivider(d)
		m.shortcutRow(d, shortcutScreenshot, t.HotkeyScreenshot, func() string { return m.Config.Hotkeys.Screenshot })
		settingsRowDivider(d)
		m.shortcutRow(d, shortcutInput, t.HotkeyInput, func() string { return m.Config.Hotkeys.Input })
	})

	settingsGroup(d, t.TranslationGroup, func() {
		m.languageRow(d)
		settingsRowDivider(d)
		m.translationWindowPositionRow(d)
		settingsRowDivider(d)
		m.configToggleRow(d, t.KeepParagraphs, &m.Config.KeepTranslationParagraphs)
	})

	settingsGroup(d, t.AppearanceGroup, func() {
		m.themeRow(d)
		settingsRowDivider(d)
		m.appLanguageRow(d)
	})

	settingsGroup(d, t.SystemGroup, func() {
		m.toggleRow(
			d,
			t.LaunchAtLogin,
			m.launchAtLoginView,
			func() bool { return m.LaunchAtLogin },
			m.setLaunchAtLogin,
		)
	})
}

func (m *Model) ocrPage(d settingsDesign) {
	t := m.messages()
	settingsHeading(d, t.NavOCR)
	m.settingsNoticeBanner(d)

	settingsGroup(d, t.ScreenshotOCRGroup, func() {
		m.shortcutRow(d, shortcutOCR, t.ShortcutLabel, func() string { return m.Config.Hotkeys.OCR })
	})

	settingsGroup(d, t.OutputGroup, func() {
		m.configToggleRow(d, t.KeepOCRParagraphs, &m.Config.KeepOCRParagraphs)
		settingsRowDivider(d)
		m.configToggleRow(d, t.OCRAutoCopy, &m.Config.OCRAutoCopy)
	})

	settingsGroup(d, t.TranslationGroup, func() {
		m.configToggleRow(d, t.OCRAutoTranslate, &m.Config.OCRAutoTranslate)
		settingsRowDivider(d)
		m.configToggleRow(d, t.OCRPinOnSelectionTranslate, &m.Config.OCRPinOnSelectionTranslate)
	})
}

func (m *Model) aboutPage(d settingsDesign) {
	c := ui.Current()
	t := m.messages()
	settingsHeading(d, t.NavAbout)

	emblemBorder := d.windowBorder
	if d.dark {
		emblemBorder = d.popoverBorder
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(4, 0, 4, 0), s.Align(s.Center)).Children(func() {
		ui.Box().Key("about-glint-emblem").Label("about-glint-emblem").
			Style(s.Width(56), s.Height(56), s.Radius(15), s.Background(s.Hex("#FFFFFF")),
				s.BorderWidth(1), s.BorderColor(emblemBorder), s.Overflow(s.Clip),
				s.Shadow(
					s.BoxShadow{Y: 1, Blur: 2, Color: d.popoverShadow1},
					s.BoxShadow{Y: 8, Blur: 22, Color: d.popoverShadow2},
				)).Children(func() {
			ui.Image(previewAppIcon()).Fit(ui.FillBox).Style(s.Width(s.Fill), s.Height(s.Fill))
		})
		ui.Text("Glint").Style(s.MarginTop(14), s.FontSize(21), s.FontWeight(650), s.LetterSpacing(0.3), s.TextColor(d.text))
		ui.Text(t.AboutTagline).Style(s.MarginTop(5), s.FontSize(13), s.TextColor(d.rowSubtitle))
	})

	m.updatesGroup(d)
	aboutLinksGroup(d, t, func() { c.OpenURL(aboutGitHubURL) })
}

func aboutLinksGroup(d settingsDesign, t i18n.Messages, onGitHubClick func()) {
	settingsGroup(d, t.LinksGroup, func() {
		hovered := ui.NewSignal(false)
		ui.Row().Key("about-github-link").Role(ui.RoleLink).Label("GitHub").Style(
			s.Width(s.Fill),
			s.MinHeight(54),
			s.Padding(11, 14),
			s.Gap(12),
			s.Align(s.Center),
			s.Justify(s.SpaceBetween),
			s.Cursor(s.CursorPointer),
			s.Hover(s.Background(d.rowHover)),
			buttonMotion,
		).OnHover(hovered.Set).OnClick(onGitHubClick).Children(func() {
			ui.Icon(iconGitHub).Style(s.Width(18), s.Height(18), s.NoShrink(true), s.TextColor(d.text))
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text("GitHub").Style(s.FontSize(13), s.FontWeight(520), s.TextColor(d.text))
				ui.Text(t.GitHubSubtitle).Style(s.FontSize(11.5), s.TextColor(d.rowSubtitle))
			})
			ui.Icon(iconExternalLink).Style(
				s.Width(14),
				s.Height(14),
				s.NoShrink(true),
				s.TextColor(func() s.Color {
					if hovered.Get() {
						return d.text
					}
					return d.muted
				}),
			)
		})
	})
}

func (m *Model) updatesGroup(d settingsDesign) {
	c := ui.Current()
	t := m.messages()
	settingsGroup(d, t.UpdatesGroup, func() {
		m.toggleRowWithStatus(
			d,
			t.AutoCheckUpdates,
			func() string {
				m.updateView.Get()
				if m.UpdateState.LastCheck.IsZero() {
					return ""
				}
				return strings.TrimPrefix(t.UpdateCheckSubtitle(c.Now(), m.UpdateState.LastCheck), t.AutoCheckBase+t.LastCheckedPrefix)
			},
			m.updateView,
			func() bool { return m.UpdateState.AutomaticChecks },
			m.setAutomaticChecks,
		)
		settingsRowDivider(d)
		m.toggleRow(
			d,
			t.AutoDownloads,
			m.updateView,
			func() bool { return m.UpdateState.AutomaticDownloads },
			m.setAutomaticDownloads,
		)
		settingsRowDivider(d)
		ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
				ui.Text(func() string {
					m.updateView.Get()
					return t.CurrentVersion + " " + m.displayVersion()
				}).Style(s.FontSize(13), s.FontWeight(520), s.TextColor(d.text))
				ui.Dynamic(func() {
					m.updateView.Get()
					detail := t.UpdateVersionDetail(m.UpdateState.AvailableVersion, m.UpdateState.Installed)
					if detail == "" {
						return
					}
					color := d.accentSoft
					if !m.UpdateState.Installed {
						color = d.muted
					}
					ui.Text(detail).Style(s.FontSize(11), s.TextColor(color))
				})
			})

			ui.Dynamic(func() {
				m.updateView.Get()
				label := t.CheckForUpdates
				action := m.checkForUpdates
				bg := d.controlBg
				border := d.borderStrong
				hoverBg := d.controlHover
				hoverBorder := d.controlBorderHover
				pressedBg := d.controlPressed
				textColor := d.text
				if m.UpdateState.Installed {
					label = t.RestartToUpdate
					action = m.relaunchForUpdate
					bg = d.accentQuiet
					border = d.accent
					hoverBg = d.accentQuiet
					hoverBorder = d.accentHover
					pressedBg = d.accentQuiet
					textColor = d.accentSoft
				}
				button := ui.ButtonBase().Key("settings-check-updates").Label(label).
					Style(s.Height(28), s.Padding(0, 12), s.Radius(7), s.Cursor(s.CursorPointer),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.TextColor(textColor),
						s.Hover(s.Background(hoverBg), s.BorderColor(hoverBorder)),
						s.Pressed(s.Background(pressedBg), s.Scale(0.975)),
						buttonPressMotion)
				applySettingsControlElevation(button, d).Children(func() {
					ui.Text(label).Style(s.FontSize(12), s.FontWeight(560))
				})
				button.OnClick(action)
			})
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

func (m *Model) shortcutRow(d settingsDesign, target shortcutTarget, name string, chord func() string) {
	c := ui.Current()
	t := m.messages()
	recording := func() bool {
		m.shortcutView.Get()
		return m.shortcutCapture == target
	}
	hasError := func() bool {
		return recording() && m.shortcutError != ""
	}
	currentChord := func() string {
		m.configView.Get()
		return strings.TrimSpace(chord())
	}
	errorBg := d.errorText.Alpha(0.08)
	if d.dark {
		errorBg = d.errorText.Alpha(0.16)
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(500), s.TextColor(d.text))
		var button ui.Element
		button = ui.ButtonBase().
			Key("shortcut-capture-" + shortcutTargetName(target)).
			Label(t.SetShortcutLabel(name)).
			FocusRing(false).
			Style(
				s.MinWidth(settingsSelectWidth),
				s.Height(28),
				s.Padding(0, 10),
				s.Radius(7),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Cursor(s.CursorPointer),
				s.NoShrink(true),
				shortcutPillMotion,
				s.Dynamic(func() s.Attr {
					switch {
					case hasError():
						return s.Of(
							s.Background(errorBg),
							s.BorderWidth(1.5),
							s.BorderStyle(s.Solid),
							s.BorderColor(d.errorText),
						)
					case recording():
						return s.Of(
							s.Background(d.accentQuiet),
							s.BorderWidth(1.5),
							s.BorderStyle(s.Solid),
							s.BorderColor(d.accent),
							s.Scale(1.02),
						)
					case currentChord() == "":
						return s.Of(
							s.Background(s.Transparent),
							s.BorderWidth(1),
							s.BorderStyle(s.Solid),
							s.BorderColor(d.borderStrong),
							s.Hover(s.Background(d.controlBg), s.BorderColor(d.controlBorderHover)),
							s.Pressed(s.Background(d.controlPressed), s.Scale(0.98)),
						)
					default:
						return s.Of(
							s.Background(d.controlBg),
							s.BorderWidth(1),
							s.BorderStyle(s.Solid),
							s.BorderColor(d.borderStrong),
							settingsControlElevation(d),
							s.Hover(s.Background(d.controlHover), s.BorderColor(d.controlBorderHover)),
							s.Pressed(s.Background(d.controlPressed), s.Scale(0.98)),
						)
					}
				}),
			).
			OnKey(func(event ui.KeyEvent) bool { return m.CaptureShortcut(event, c.Now()) }).
			OnFocus(func(in bool) {
				if !in && m.shortcutCapture == target {
					m.CancelShortcutCapture()
				}
			}).
			OnClick(func() {
				if m.shortcutCapture == target {
					m.CancelShortcutCapture()
					return
				}
				m.beginShortcutCapture(target)
				button.Focus()
			})
		button.Children(func() {
			ui.Text(func() string {
				if recording() {
					if m.shortcutError != "" {
						return m.shortcutError
					}
					return t.ShortcutRecording
				}
				return m.shortcutDisplay(currentChord())
			}).Style(s.Dynamic(func() s.Attr {
				color := d.text
				weight := s.Weight(550)
				switch {
				case hasError():
					color = d.errorText
					weight = s.Weight(500)
				case recording():
					color = d.accent
					weight = s.Weight(500)
				case currentChord() == "":
					color = d.muted
					weight = s.Weight(400)
				}
				return s.Of(
					s.FontSize(12),
					s.FontWeight(weight),
					s.TextColor(color),
					s.NoWrap(true),
				)
			}))
		})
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

func (m *Model) configToggleRow(d settingsDesign, name string, on *bool) {
	m.toggleRow(
		d,
		name,
		m.configView,
		func() bool { return *on },
		func(value bool) {
			*on = value
			m.savePreferences()
		},
	)
}

func (m *Model) toggleRow(
	d settingsDesign,
	name string,
	revision *ui.Signal[uint64],
	get func() bool,
	set func(bool),
) {
	m.toggleRowWithStatus(d, name, nil, revision, get, set)
}

func (m *Model) toggleRowWithStatus(
	d settingsDesign,
	name string,
	status func() string,
	revision *ui.Signal[uint64],
	get func() bool,
	set func(bool),
) {
	ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(name).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(d.text))
			if status != nil {
				ui.Show(func() bool { return status() != "" }, func() {
					ui.Text(status).Style(s.FontSize(11), s.TextColor(d.rowSubtitle))
				})
			}
		})
		value := ui.NewSignal(get())
		ui.Watch(revision.Get, func(uint64, uint64) { value.Set(get()) })
		compactSwitch(d.design, value, "settings-toggle-"+name, name).OnChange(func() {
			set(value.Peek())
		})
	})
}

func (m *Model) selectRow(
	d settingsDesign,
	key, label string,
	options []string,
	get func() string,
	onSelect func(index int),
) {
	current := ui.NewSignal(get())
	ui.Watch(m.configView.Get, func(uint64, uint64) {
		current.Set(get())
	})
	ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14, 0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.Grow(1), s.FontSize(13), s.FontWeight(520), s.TextColor(d.text))

		theme := ui.Untrack(func() ui.Theme { return *ui.Current().Theme() })
		theme.Accent = d.accent
		theme.AccentHover = d.accentHover
		theme.AccentPressed = d.accentPressed
		theme.AccentText = d.accentText
		theme.InactiveAccent = d.accent
		var selector ui.Element
		ui.Themed(&theme).Style(s.Background(s.Transparent), s.NoShrink(true)).Children(func() {
			selector = ui.Select(current, options).Key(key).
				Style(s.Width(settingsSelectWidth), s.Height(28), s.Radius(7), s.Background(d.controlBg), s.BorderWidth(1), s.BorderColor(d.borderStrong), s.FontSize(12), s.Cursor(s.CursorPointer)).
				Label(label)
		})
		selector.OnChange(func() {
			selected := current.Peek()
			for i, option := range options {
				if option == selected {
					onSelect(i)
					break
				}
			}
		})
	})
}

func (m *Model) languageRow(d settingsDesign) {
	t := m.messages()
	english := t.IsEnglish()
	options := make([]string, 0, len(translationLanguages))
	for _, language := range translationLanguages {
		options = append(options, translationLanguageLabel(language.code, english))
	}
	m.selectRow(
		d,
		"settings-default-target",
		t.DefaultTargetLang,
		options,
		func() string { return translationLanguageLabel(m.Config.DefaultTarget, english) },
		func(index int) {
			m.Config.DefaultTarget = translationLanguages[index].code
			m.savePreferences()
		},
	)
}

func (m *Model) appLanguageRow(d settingsDesign) {
	t := m.messages()
	settingsOrder := [...]string{i18n.SettingSystem, i18n.LangZH, i18n.LangEN}
	options := make([]string, len(settingsOrder))
	for i, code := range settingsOrder {
		options[i] = t.LanguageOptionLabel(code)
	}
	m.selectRow(
		d,
		"settings-app-language",
		t.LanguageLabel,
		options,
		func() string { return t.LanguageOptionLabel(m.Config.Language) },
		func(index int) {
			m.Config.Language = settingsOrder[index]
			m.savePreferences()
		},
	)
}

func (m *Model) translationWindowPositionRow(d settingsDesign) {
	t := m.messages()
	positions := [...]string{
		settings.TranslationWindowPositionCenter,
		settings.TranslationWindowPositionCursor,
		settings.TranslationWindowPositionLeft,
		settings.TranslationWindowPositionRight,
	}
	options := []string{
		t.WindowPositionCenter,
		t.WindowPositionCursor,
		t.WindowPositionLeft,
		t.WindowPositionRight,
	}
	m.selectRow(
		d,
		"settings-translation-window-position",
		t.TranslationWindowPosition,
		options,
		func() string { return t.WindowPositionOptionLabel(m.Config.TranslationWindowPosition) },
		func(index int) {
			m.Config.TranslationWindowPosition = positions[index]
			m.savePreferences()
		},
	)
}

func (m *Model) themeRow(d settingsDesign) {
	t := m.messages()
	themes := [...]string{"light", "dark", "system"}
	options := []string{t.ThemeLight, t.ThemeDark, t.ThemeSystem}
	m.selectRow(
		d,
		"settings-theme",
		t.ThemeLabel,
		options,
		func() string { return t.ThemeOptionLabel(m.Config.Theme) },
		func(index int) {
			m.Config.Theme = themes[index]
			m.savePreferences()
		},
	)
}
