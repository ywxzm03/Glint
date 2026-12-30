package preview

import (
	"cmp"
	"strings"

	"glint/internal/domain"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	automaticLanguage   = "auto"
	defaultSwapFallback = "en"
)

var translationLanguages = [...]struct{ code, label, english string }{
	{"zh-Hans", "简体中文", "Simplified Chinese"},
	{"en", "英语", "English"},
	{"zh-Hant", "中文繁体", "Traditional Chinese"},
	{"ja", "日语", "Japanese"},
	{"ko", "韩语", "Korean"},
	{"fr", "法语", "French"},
	{"ru", "俄语", "Russian"},
	{"de", "德语", "German"},
	{"es", "西班牙语", "Spanish"},
	{"it", "意大利语", "Italian"},
	{"pt", "葡萄牙语", "Portuguese"},
	{"pl", "波兰语", "Polish"},
	{"nl", "荷兰语", "Dutch"},
	{"ar", "阿拉伯语", "Arabic"},
}

func (m *Model) TranslationLanguages() domain.LanguageChoice {
	target := cmp.Or(m.languages.Target, m.Config.DefaultTarget, "zh-Hans")
	if target == automaticLanguage {
		target = defaultSwapFallback
	}
	return domain.LanguageChoice{
		Source: cmp.Or(m.languages.Source, automaticLanguage),
		Target: target,
	}
}

func swappedLanguages(current domain.LanguageChoice, defaultTarget string) domain.LanguageChoice {
	nextSource := current.Target
	nextTarget := current.Source
	if nextTarget == automaticLanguage {
		nextTarget = defaultSwapFallback
		if nextSource == nextTarget {
			nextTarget = cmp.Or(defaultTarget, "zh-Hans")
			if nextTarget == automaticLanguage || nextTarget == nextSource {
				nextTarget = "zh-Hans"
			}
		}
	}
	return domain.LanguageChoice{Source: nextSource, Target: nextTarget}
}

func translationLanguageLabel(code string, english bool) string {
	for _, language := range translationLanguages {
		if language.code == code {
			if english {
				return language.english
			}
			return language.label
		}
	}
	return code
}

func (m *Model) languageBar(d design) {
	t := m.messages()
	english := t.IsEnglish()
	choice := ui.NewSignal(m.TranslationLanguages())
	ui.Watch(func() uint64 {
		return m.configView.Get() + m.languagesView.Get()
	}, func(uint64, uint64) { choice.Set(m.TranslationLanguages()) })
	angle := ui.NewSignal(float32(m.swapCount) * 180)
	update := func(languages domain.LanguageChoice) {
		m.languages = languages
		choice.Set(languages)
		m.favoritesView.Update(nextRevision)
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(translationLanguageHeight), s.NoShrink(true), s.Align(s.Center)).Children(func() {
		bar := ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Padding(3), s.Gap(4), s.Align(s.Center),
			s.Radius(8), s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.divider))
		applyCardElevation(bar, d).Children(func() {
			languageButton(d, "source-language", func() string { return choice.Get().Source }, t.SourceLabel, t.AutoDetect, english, s.Start, func(code string) {
				languages := choice.Peek()
				if languages.Source == code {
					return
				}
				languages.Source = code
				update(languages)
				if (m.Task != nil || m.ShowDemo) && strings.TrimSpace(m.Draft) != "" {
					m.submitDraft(m.Draft)
				}
			})
			swap := ui.ButtonBase().Key("swap-languages").Label(t.SwapLanguages).KeepFocus().
				Disabled(func() bool { return choice.Get().Source == choice.Get().Target }).
				Style(s.Width(26), s.Height(24), s.Radius(6), s.Cursor(s.CursorPointer), s.TextColor(d.muted),
					s.Disabled(s.TextColor(d.muted.Alpha(0.45))), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
					s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text), s.Scale(0.90)), buttonPressMotion)
			swap.OnKey(func(ev ui.KeyEvent) bool {
				return ev.Key == ui.KeyEnter
			})
			swap.OnClick(func() {
				languages := swappedLanguages(choice.Peek(), m.Config.DefaultTarget)
				update(languages)
				m.swapCount++
				angle.Set(float32(m.swapCount) * 180)
				if strings.TrimSpace(m.Draft) != "" {
					m.submitDraft(m.Draft)
				}
			}).Children(func() {
				ui.Icon(iconSwap).Style(s.Width(13.5), s.Height(13.5), s.Rotate(angle),
					ui.Animate(&ui.Transition{Animation: swapSpringAnim, Pose: true}))
			})
			languageButton(d, "target-language", func() string { return choice.Get().Target }, t.TargetLabel, "", english, s.End, func(code string) {
				languages := choice.Peek()
				if languages.Target == code {
					return
				}
				languages.Target = code
				update(languages)
				if (m.Task != nil || m.ShowDemo) && strings.TrimSpace(m.Draft) != "" {
					m.submitDraft(m.Draft)
				}
			})
		})
	})
}

func languageButton(d design, key string, code func() string, accessibleLabel, autoLabel string, english bool, align s.Alignment, choose func(string)) {
	open := ui.NewSignal(false)
	menu := ui.MenuBase(open)
	menu.Trigger.Key(key).Label(accessibleLabel).Style(s.Height(24), s.Basis(0),
		s.Grow(1), s.Padding(0, 8), s.Gap(4), s.Justify(s.Center), s.Align(s.Center), s.Radius(5.5),
		s.Cursor(s.CursorPointer), s.TextColor(d.secondary), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
		s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text)),
		s.When(open, s.Background(d.surfaceActive), s.TextColor(d.text)), buttonMotion)
	menu.Trigger.Children(func() {
		ui.Text(func() string {
			current := code()
			if autoLabel != "" && current == automaticLanguage {
				return autoLabel
			}
			return translationLanguageLabel(current, english)
		}).Style(s.FontSize(12), s.FontWeight(530))
		ui.Icon(iconChevron).Style(s.Width(10), s.Height(10), s.TextColor(d.muted.Mix(d.secondary, 0.35)), s.Rotate(90))
	})
	attachLanguageMenu(menu, d, key, accessibleLabel, code, autoLabel, english,
		ui.Placement{Side: ui.SideBottom, Align: align, Offset: 6, EdgeMargin: 8}, choose)
}

func compactLanguageButton(d design, key string, code func() string, accessibleLabel, autoLabel string, english bool, choose func(string)) {
	open := ui.NewSignal(false)
	menu := ui.MenuBase(open)
	menu.Trigger.Key(key).Label(accessibleLabel).Style(s.Height(s.Fill),
		s.Padding(0, 7), s.Gap(3), s.Justify(s.Center), s.Align(s.Center),
		s.Cursor(s.CursorPointer), s.TextColor(d.secondary), s.Hover(s.Background(d.surfaceHover), s.TextColor(d.text)),
		s.Pressed(s.Background(d.surfaceActive), s.TextColor(d.text)),
		s.When(open, s.Background(d.surfaceActive), s.TextColor(d.text)), buttonMotion)
	menu.Trigger.Children(func() {
		ui.Text(func() string {
			current := code()
			if autoLabel != "" && current == automaticLanguage {
				return autoLabel
			}
			return translationLanguageLabel(current, english)
		}).Style(s.FontSize(12), s.FontWeight(520), s.SingleLine(true))
		ui.Icon(iconChevron).Style(s.Width(10), s.Height(10), s.TextColor(d.muted), s.Rotate(90))
	})
	attachLanguageMenu(menu, d, key, accessibleLabel, code, autoLabel, english,
		ui.Placement{Side: ui.SideTop, Align: s.Start, Offset: 6, EdgeMargin: 10}, choose)
}

func attachLanguageMenu(
	menu *ui.MenuParts,
	d design,
	key string,
	accessibleLabel string,
	code func() string,
	autoLabel string,
	english bool,
	place ui.Placement,
	choose func(string),
) {
	menu.Popup(func(panel ui.Element) {
		styleGlintMenuPanel(panel, d, 196, 248, 240, place.Side).Key(key + "-menu").Label(accessibleLabel)
		current := code()
		if autoLabel != "" {
			selected := current == automaticLanguage
			weight := s.Weight(500)
			if selected {
				weight = 560
			}
			item := styleGlintMenuItem(menu.Item(), d, 28, selected).
				Key(key + "-option-" + automaticLanguage).Label(autoLabel).Checked(selected).
				OnClick(func() { choose(automaticLanguage) })
			item.Children(func() {
				ui.Text(autoLabel).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."),
					s.FontSize(12), s.FontWeight(weight))
				if selected {
					glintMenuCheckIcon(d)
				}
			})
		}
		for _, language := range translationLanguages {
			primary, secondary := language.label, language.english
			if english {
				primary, secondary = language.english, language.label
			}
			label := primary + "  " + secondary
			langCode := language.code
			selected := current == langCode
			weight := s.Weight(500)
			if selected {
				weight = 560
			}
			item := styleGlintMenuItem(menu.Item(), d, 28, selected).
				Key(key + "-option-" + langCode).Label(label).Checked(selected).
				OnClick(func() { choose(langCode) })
			item.Children(func() {
				ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(primary).Style(s.NoShrink(true), s.SingleLine(true), s.FontSize(12), s.FontWeight(weight))
					ui.Text(secondary).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.Ellipsis("..."),
						s.FontSize(11), s.TextColor(d.muted))
				})
				if selected {
					glintMenuCheckIcon(d)
				}
			})
		}
	}, place)
}
