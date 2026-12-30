package preview

import (
	"strconv"
	"strings"

	"glint/internal/domain"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (m *Model) dictionaryResultBody(d design, keyPrefix string, entry *domain.DictionaryEntry) {
	if entry == nil {
		return
	}
	t := m.messages()
	ui.Column().Key("dictionary-body-"+keyPrefix).Style(s.Width(s.Fill), s.Gap(9)).Children(func() {
		if len(entry.Phonetics) > 0 {
			m.dictionaryPhoneticsRow(d, keyPrefix, entry.Word, entry.Phonetics)
		}
		if len(entry.Parts) > 0 {
			dictionaryPartsSection(d, entry.Parts)
		}
		if len(entry.Exchanges) > 0 {
			m.dictionaryExchangesSection(d, keyPrefix, entry.Exchanges)
		}
		if len(entry.Phrases) > 0 {
			title := ""
			if len(entry.Parts) > 0 {
				title = t.DictPhrases
			}
			m.dictionaryPhrasesSection(d, keyPrefix, title, entry.Phrases)
		}
	})
}

func (m *Model) dictionaryWordLink(d design, key, word string, fontSize float32) {
	target := strings.TrimSpace(word)
	if target == "" {
		return
	}
	btn := ui.ButtonBase().Key(key).Label(target).
		Style(s.Padding(1, 4), s.Radius(4.5), s.Cursor(s.CursorPointer),
			s.TextColor(d.accentSoft),
			s.Hover(s.Background(d.surfaceHover), s.TextColor(d.accentHover)),
			s.Pressed(s.Background(d.surfaceActive), s.Scale(0.97)),
			buttonPressMotion)
	btn.OnClick(func() {
		m.lookupWord(target)
	})
	btn.Children(func() {
		ui.Text(target).Style(s.FontSize(fontSize), s.FontWeight(540))
	})
}

func (m *Model) dictionaryPhoneticsRow(
	d design,
	keyPrefix string,
	word string,
	phonetics []domain.DictionaryPhonetic,
) {
	t := m.messages()
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(6)).Children(func() {
		for i, phonetic := range phonetics {
			p := phonetic
			label := p.Label
			switch label {
			case "UK":
				label = t.DictPhoneticUK
			case "US":
				label = t.DictPhoneticUS
			}
			display := "/" + p.Value + "/"
			if label == "" {
				display = "[" + p.Value + "]"
			}

			speakKey := "speak-dict-" + keyPrefix + "-" + strconv.Itoa(i)
			if m.OnSpeak != nil && strings.TrimSpace(word) != "" && p.Language != "" {
				playing := func() bool {
					speech := m.speechView.Get()
					return speech.key == speakKey && speech.playing
				}
				pill := ui.ButtonBase().Key(speakKey).Label(strings.TrimSpace(label + " " + display)).
					Style(s.Height(24), s.Padding(0, 8), s.Gap(5), s.Align(s.Center), s.Radius(6),
						s.Cursor(s.CursorPointer), s.Background(d.controlBg), s.BorderWidth(1), s.BorderColor(d.borderStrong),
						s.Hover(s.Background(d.controlHover), s.BorderColor(d.controlBorderHover)),
						s.Pressed(s.Background(d.controlPressed), s.Scale(0.97)),
						s.When(playing, s.Background(d.accentQuiet), s.BorderColor(d.accentRing)),
						buttonPressMotion)
				pill.OnClick(func() {
					m.playSpeech(speakKey, word, p.Language)
				})
				pill.Children(func() {
					if label != "" {
						ui.Text(label).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(d.muted))
					}
					ui.Text(display).Style(s.FontSize(12), s.FontWeight(480), s.TextColor(d.text))
					icon := iconSpeaker
					if !d.dark {
						icon = iconSpeakerStrong
					}
					ui.Icon(icon).Style(s.Width(11.5), s.Height(11.5), s.TextColor(d.muted),
						s.When(playing, s.TextColor(d.accentSoft)))
				})
				continue
			}

			ui.Row().Style(s.Height(24), s.Padding(0, 8), s.Gap(5), s.Align(s.Center), s.Radius(6),
				s.Background(d.controlBg), s.BorderWidth(1), s.BorderColor(d.borderStrong)).Children(func() {
				if label != "" {
					ui.Text(label).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(d.muted))
				}
				ui.Text(display).Style(s.FontSize(12), s.FontWeight(480), s.TextColor(d.text)).Selectable()
			})
		}
	})
}

func dictionaryPartsSection(d design, parts []domain.DictionaryPart) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
		for _, part := range parts {
			if part.Part == "" {
				for _, mean := range part.Means {
					ui.Text(mean).Style(s.Width(s.Fill), s.FontSize(13), s.FixedLineHeight(20), s.TextColor(d.text)).Selectable()
				}
				continue
			}
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
				ui.Box().Style(s.Padding(1.5, 6), s.MarginTop(1.5), s.Radius(5), s.NoShrink(true),
					s.Background(d.accentQuiet)).Children(func() {
					ui.Text(part.Part).Style(s.FontSize(11), s.FontWeight(600), s.TextColor(d.accentSoft))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
					for _, mean := range part.Means {
						ui.Text(mean).Style(s.Width(s.Fill), s.FontSize(13), s.FixedLineHeight(20), s.TextColor(d.text)).Selectable()
					}
				})
			})
		}
	})
}

func (m *Model) dictionaryExchangesSection(d design, keyPrefix string, exchanges []domain.DictionaryExchange) {
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.GapX(10), s.GapY(4)).Children(func() {
		for i, item := range exchanges {
			ui.Row().Style(s.Wrap(true), s.Gap(3), s.Align(s.Center)).Children(func() {
				ui.Text(item.Name).Style(s.FontSize(11), s.TextColor(d.muted))
				for j, word := range item.Words {
					if j > 0 {
						ui.Text("/").Style(s.FontSize(11), s.TextColor(d.muted))
					}
					key := "dict-ex-" + keyPrefix + "-" + strconv.Itoa(i) + "-" + strconv.Itoa(j)
					m.dictionaryWordLink(d, key, word, 11.5)
				}
			})
		}
	})
}

func (m *Model) dictionaryPhrasesSection(d design, keyPrefix, title string, phrases []domain.DictionaryPhrase) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		if title != "" {
			ui.Text(title).Style(s.FontSize(11), s.FontWeight(600), s.LetterSpacing(0.3), s.TextColor(d.muted))
		}
		for i, phrase := range phrases {
			key := "dict-phrase-" + keyPrefix + "-" + strconv.Itoa(i)
			ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.GapX(6), s.GapY(2), s.Align(s.Center)).Children(func() {
				fontSize := float32(12.5)
				if title == "" {
					fontSize = 13
				}
				m.dictionaryWordLink(d, key, phrase.Word, fontSize)
				if len(phrase.Means) > 0 {
					ui.Text(strings.Join(phrase.Means, "；")).
						Style(s.FontSize(12), s.FixedLineHeight(18), s.TextColor(d.secondary)).Selectable()
				}
			})
		}
	})
}

func estimatedDictionaryCardHeight(entry *domain.DictionaryEntry) int {
	if entry == nil {
		return resultHeaderOnlyHeight
	}
	height := resultHeaderOnlyHeight + resultBodyGap
	if len(entry.Phonetics) > 0 {
		height += 32
	}
	for _, part := range entry.Parts {
		for _, mean := range part.Means {
			height += estimatedLineCount(mean, 46)*20 + 6
		}
	}
	if len(entry.Exchanges) > 0 {
		height += 28
	}
	if len(entry.Phrases) > 0 {
		height += 22 + len(entry.Phrases)*26
	}
	return height
}
