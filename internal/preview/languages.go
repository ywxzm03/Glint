package preview

import (
	"cmp"

	"glint/internal/domain"

	"github.com/egoist/mygo/ui"
)

const automaticLanguage = "auto"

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
	return domain.LanguageChoice{
		Source: cmp.Or(m.languages.Source, automaticLanguage),
		Target: cmp.Or(m.languages.Target, m.Config.DefaultTarget, "zh-Hans"),
	}
}

func translationLanguageLabel(code string) string {
	for _, language := range translationLanguages {
		if language.code == code {
			return language.label
		}
	}
	return code
}

func (m *Model) languageBar(c *ui.Context, d design) {
	ui.Row(c).FillWidth().Height(translationLanguageHeight).Gap(6).AlignItems(ui.Center).Children(func() {
		choice := m.TranslationLanguages()
		languageButton(c, d, choice.Source, "源语言", "自动检测", func(code string) { m.languages.Source = code })
		canSwap := choice.Source != automaticLanguage && choice.Target != automaticLanguage && choice.Source != choice.Target
		swap := toolbarButton(c, d, "交换语言", func() {
			ui.Icon(c, iconSwap).Size(14, 14)
		}).Disabled(!canSwap)
		if swap.Clicked() {
			m.languages = domain.LanguageChoice{Source: choice.Target, Target: choice.Source}
		}
		languageButton(c, d, choice.Target, "目标语言", "自动选择", func(code string) { m.languages.Target = code })
	})
}

func languageButton(c *ui.Context, d design, code, accessibleLabel, autoLabel string, choose func(string)) {
	label := translationLanguageLabel(code)
	if code == automaticLanguage {
		label = autoLabel
	}
	button := ui.ButtonBase(c.Key(accessibleLabel)).Height(25).Basis(0).Grow(1).PaddingX(8).Gap(4).
		Justify(ui.Center).AlignItems(ui.Center).Radius(6).Label(accessibleLabel)
	if button.Hovered() {
		button = button.Background(d.surfaceHover)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(520).TextColor(d.secondary)
		ui.Icon(c, iconChevron).Size(9, 9).TextColor(d.muted).Rotate(90)
	})
	button.Menu(func(menu *ui.Menu) {
		if menu.Item(autoLabel).ID(automaticLanguage).Checked(code == automaticLanguage).Chosen() {
			choose(automaticLanguage)
		}
		for _, language := range translationLanguages {
			if menu.Item(language.label + "  " + language.english).ID(language.code).Checked(code == language.code).Chosen() {
				choose(language.code)
			}
		}
	})
}
