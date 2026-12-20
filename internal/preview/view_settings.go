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
)

const (
	settingsNavItemHeight = 34
	settingsNavItemGap    = 3
	settingsRowHeight     = 42
	settingsSelectWidth   = 118
	settingsContentPadX   = 24
	settingsHeadingHeight = 28
)

func (m *Model) SettingsView() {
	c := ui.Current()
	if m.sectionView == nil {
		m.sectionView = ui.NewSignal(m.Section)
	} else {
		m.sectionView.Set(m.Section)
	}
	section := m.sectionView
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

func settingsContentTopInset(bar ui.TitleBar) float32 {
	if bar.Right > 0 && bar.Left == 0 {
		return max(float32(30), bar.Bottom+4)
	}
	return 30
}

func settingsRailTopInset(bar ui.TitleBar) float32 {
	return max(float32(settingsTopPadding), bar.Bottom+8)
}

func (m *Model) settingsRail(d design, section *ui.Signal[Section]) {
	bar := ui.Current().TitleBar()

	ui.Column().Style(s.Width(settingsRailWidth), s.NoShrink(true), s.Height(s.Fill), s.Padding(func() s.Edges { return s.Pad(settingsRailTopInset(bar.Get()), 12, 14, 12) }), s.Background(d.rail)).Children(func() {
		navigation := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(settingsNavItemGap))
		navigationSize := navigation.Size()
		navigation.Children(func() {
			borderWidth := float32(1)
			borderColor := d.border
			if !d.dark {
				borderWidth = 0
				borderColor = s.Transparent
			}
			selector := ui.Box().Key("settings-nav-selector").Label("settings-nav-selector").
				Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Height(settingsNavItemHeight), s.Radius(8),
					s.Background(d.surface), s.BorderWidth(borderWidth), s.BorderColor(borderColor), s.ZIndex(-1),
					s.Top(func() float32 { return settingsNavSelectorTop(section.Get(), navigationSize.Get().Height) }),
					settingsNavSelectorTransition).IgnoreInput(true)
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
	attrs := []s.Attr{
		s.Width(s.Fill), s.Height(settingsNavItemHeight), s.Padding(0, 10), s.Radius(8), s.Cursor(s.CursorPointer),
		s.TextColor(d.secondary),
		s.Pressed(s.Scale(0.985)), s.When(selected, s.TextColor(d.text), s.FontWeight(600)),
		buttonPressMotion,
	}
	if d.dark {
		attrs = append(attrs, s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)))
	} else {
		attrs = append(attrs, s.Hover(s.TextColor(d.text)))
	}
	button := ui.ButtonBase().Key(fmt.Sprintf("nav-%d", section)).Label(label).Style(attrs...)
	button.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Gap(9), s.Align(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.Width(15.5), s.Height(15.5), s.TextColor(d.muted),
				s.When(selected, s.TextColor(d.accentSoft)), settingsNavContentTransition)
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
	case SectionAbout:
		return max(0, navigationHeight-settingsNavItemHeight)
	default:
		return 0
	}
}

func settingsHeading(d design, title string) ui.Element {
	return ui.Text(title).Role(ui.RoleHeading).Level(1).
		Style(s.Width(s.Fill), s.Height(settingsHeadingHeight), s.NoShrink(true),
			s.FontSize(19), s.FontWeight(650), s.LetterSpacing(-0.2), s.TextColor(d.text))
}

func settingsCard(d design, body func()) {
	card := ui.Column().Style(s.Width(s.Fill), s.Radius(12), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border), s.Overflow(s.Clip))
	applyCardElevation(card, d).Children(body)
}

func settingsGroup(d design, title string, body func()) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		ui.Text(title).Style(s.FontSize(11), s.FixedLineHeight(16), s.FontWeight(600), s.LetterSpacing(0.3), s.TextColor(d.muted), s.Padding(0, 2))
		settingsCard(d, body)
	})
}

func settingsRowDivider(d design) {
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 14, 0, 14)).Children(func() {

		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(d.divider))
	})
}

func (m *Model) settingsNoticeBanner(d design) {
	ui.Dynamic(func() {
		m.serviceStatus.Get()
		if m.SettingsNotice == "" {
			return
		}
		statusPill("settings-error-notice", m.SettingsNotice, d.errorText, d.errorQuiet, d.errorText)
	})
}

func (m *Model) generalPage(d design) {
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
		m.configToggleRow(d, t.KeepParagraphs, &m.Config.KeepTranslationParagraphs)
	})

	settingsGroup(d, t.AppearanceGroup, func() {
		m.themeRow(d)
		settingsRowDivider(d)
		m.appLanguageRow(d)
	})
}

func (m *Model) ocrPage(d design) {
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
		ui.DynamicOn(m.configView.Get, func(uint64) { m.ocrTranslationProviderRow(d) })
		settingsRowDivider(d)
		m.configToggleRow(d, t.OCRAutoTranslate, &m.Config.OCRAutoTranslate)
	})
}

func (m *Model) ocrTranslationProviderRow(d design) {
	t := m.messages()
	services := m.enabledTranslationServices()
	options := []string{t.OCRChooseTranslationProvider}
	names := map[string]int{options[0]: 1}
	for _, service := range services {
		names[service.Name]++
	}
	for i, service := range services {
		label := service.Name
		if names[label] > 1 {
			label = fmt.Sprintf("%s (%d)", label, i+1)
		}
		options = append(options, label)
	}
	m.selectRow(d, "settings-ocr-translation-provider", t.OCRTranslationProvider, options, func() string {
		for i, service := range services {
			if service.ID == m.Config.OCRTranslationServiceID {
				return options[i+1]
			}
		}
		return options[0]
	}, func(index int) {
		m.Config.OCRTranslationServiceID = ""
		if index > 0 {
			m.Config.OCRTranslationServiceID = services[index-1].ID
		}
		m.savePreferences()
	})
}

func (m *Model) aboutPage(d design) {
	t := m.messages()
	settingsHeading(d, t.NavAbout)

	hero := ui.Row().Style(s.Width(s.Fill), s.Padding(16), s.Gap(14), s.Align(s.Center), s.Radius(12), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border))
	applyCardElevation(hero, d).Children(func() {
		emblem := ui.Box().Key("about-glint-emblem").Label("about-glint-emblem").
			Style(s.Width(48), s.Height(48), s.Radius(12), s.Background(s.Hex("#FFFFFF")), s.BorderWidth(1), s.BorderColor(d.border), s.Overflow(s.Clip))
		applyCardElevation(emblem, d).Children(func() {
			ui.Image(glintAppIcon).Fit(ui.FillBox).Style(s.Width(48), s.Height(48))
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
				bg := d.elevated
				border := d.borderStrong
				textColor := d.text
				if m.UpdateState.Installed {
					label = t.RestartToUpdate
					action = m.relaunchForUpdate
					bg = d.accentQuiet
					border = d.accent
					textColor = d.accentSoft
				}
				button := ui.ButtonBase().Key("settings-check-updates").Label(label).
					Style(s.Height(28), s.Padding(0, 12), s.Radius(7), s.Cursor(s.CursorPointer),
						s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.TextColor(textColor),
						s.Hover(s.Background(d.surfaceHover), s.BorderColor(border.Mix(d.text, 0.14))),
						s.Pressed(s.Background(d.surfaceActive), s.Scale(0.975)),
						buttonPressMotion)
				applyCardElevation(button, d).Children(func() {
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

func (m *Model) shortcutRow(d design, target shortcutTarget, name string, chord func() string) {
	c := ui.Current()
	recording := func() bool {
		m.shortcutView.Get()
		return m.shortcutCapture == target
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(settingsRowHeight), s.Padding(0, 14), s.Gap(12), s.Align(s.Center)).Children(func() {
		ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.FontSize(13), s.FontWeight(500), s.TextColor(d.text))
		t := m.messages()
		button := ui.ButtonBase().Key("shortcut-capture-"+shortcutTargetName(target)).
			Label(t.SetShortcutLabel(name)).Style(s.MinWidth(56), s.Height(25), s.Padding(0, 8), s.Radius(6),
			s.Cursor(s.CursorPointer), s.Background(d.elevated), s.BorderWidth(1), s.BorderColor(d.borderStrong), s.TextColor(d.secondary),
			s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)), s.Pressed(s.Background(d.surfaceActive), s.Scale(0.96)),
			s.When(recording, s.Background(d.accentQuiet), s.BorderColor(d.accent), s.TextColor(d.accent)),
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
				Style(s.FontSize(11), s.FontWeight(600), s.LetterSpacing(0.4), s.TextColor(func() s.Color {
					if recording() {
						return d.accent
					}
					return d.secondary
				}))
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

func (m *Model) configToggleRow(d design, name string, on *bool) {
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
	d design,
	name string,
	revision *ui.Signal[uint64],
	get func() bool,
	set func(bool),
) {
	m.toggleRowWithStatus(d, name, nil, revision, get, set)
}

func (m *Model) toggleRowWithStatus(
	d design,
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
					ui.Text(status).Style(s.FontSize(11), s.TextColor(d.muted))
				})
			}
		})
		value := ui.NewSignal(get())
		ui.Watch(revision.Get, func(uint64, uint64) { value.Set(get()) })
		compactSwitch(d, value, "settings-toggle-"+name, name).OnChange(func() {
			set(value.Peek())
		})
	})
}

func (m *Model) selectRow(
	d design,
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
				Style(s.Width(settingsSelectWidth), s.Height(28), s.Radius(7), s.Background(d.inputBg), s.BorderWidth(1), s.BorderColor(d.border), s.FontSize(12), s.Cursor(s.CursorPointer)).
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

func (m *Model) languageRow(d design) {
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

func (m *Model) appLanguageRow(d design) {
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

func (m *Model) themeRow(d design) {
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
