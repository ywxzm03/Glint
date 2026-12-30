package preview

import (
	"cmp"
	"fmt"
	"strings"

	"glint/internal/domain"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const favoritesListWidth = 240

func (m *Model) favoritesPage(d settingsDesign) {
	ui.Row().Key("favorites-pane").Label("favorites-pane").
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Stretch)).Children(func() {
		m.favoritesListPane(d)
		ui.Box().Style(s.Width(1), s.Height(s.Fill), s.Background(d.divider))
		m.favoritesDetailPane(d)
	})
	m.deleteFavoriteDialog(d)
}

func (m *Model) deleteFavoriteDialog(d settingsDesign) {
	t := m.messages()
	m.confirmDialog(d, m.confirmDeleteFavorite, t.DeleteFavorite, func() string {
		return t.ConfirmDeleteFavorite
	}, m.confirmDeletePendingFavorite, func() {
		serviceActionButton(d, "cancel-delete-favorite", func() string { return t.Cancel }, false, func() bool { return false }).
			OnClick(func() { m.cancelDeleteFavorite() })
		dangerActionButton(d, "confirm-delete-favorite", t.Delete, m.confirmDeletePendingFavorite)
	})
}

func (m *Model) favoritesListPane(d settingsDesign) {
	bar := ui.Current().TitleBar()
	t := m.messages()
	ui.Column().Key("favorites-list-pane").
		Style(s.Width(favoritesListWidth), s.NoShrink(true), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(2), s.Padding(func() s.Edges {
			return s.Pad(settingsContentTopInset(bar.Get()), 14, 12, 16)
		})).Children(func() {
			ui.Text(t.NavFavorites).Role(ui.RoleHeading).Level(1).
				Style(s.FontSize(17), s.FixedLineHeight(22), s.FontWeight(650), s.LetterSpacing(-0.2), s.TextColor(d.text))
			ui.Text(func() string {
				m.favoritesView.Get()
				return t.FavoritesCount(len(m.Favorites))
			}).Style(s.FontSize(11), s.FixedLineHeight(15), s.TextColor(d.muted))
		})

		ui.ScrollView().Key("favorites-list-scroll").Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(6), s.Padding(2, 10, 14, 10)).Children(func() {
				ui.Dynamic(func() {
					m.favoritesView.Get()
					selected, _ := m.selectedFavorite()
					for _, item := range m.Favorites {
						m.favoriteListItem(d, item, item.ID == selected.ID)
					}
				})
			})
		})
	})
}

func (m *Model) favoriteListItem(d settingsDesign, item domain.Favorite, selected bool) {
	attrs := []s.Attr{
		s.Width(s.Fill), s.Height(46), s.Padding(0, 12), s.Radius(10), s.Cursor(s.CursorPointer),
		s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border),
		s.Align(s.Center), s.Justify(s.Start),
		s.Pressed(s.Scale(0.985)), buttonPressMotion,
	}
	if selected {
		selectedBorder := d.controlBorderHover
		if d.dark {
			selectedBorder = d.borderStrong
		}
		attrs = append(attrs, s.Background(d.navSelection), s.BorderColor(selectedBorder))
	} else {
		hoverBg := d.rowHover
		if d.dark {
			hoverBg = d.controlBg
		}
		attrs = append(attrs, s.Hover(s.Background(hoverBg), s.BorderColor(d.borderStrong)))
	}
	button := ui.ButtonBase().Key("favorite-item-" + item.ID).Label(item.SourceText).
		Checked(selected).Style(attrs...)
	button.Children(func() {
		ink := d.secondary
		weight := s.Weight(480)
		if selected {
			ink = d.text
			weight = 560
		}
		ui.Text(favoritePreviewText(item.SourceText)).Style(s.Width(s.Fill), s.MinWidth(0),
			s.FontSize(13.5), s.FixedLineHeight(20), s.FontWeight(weight),
			s.SingleLine(true), s.Ellipsis("..."), s.TextColor(ink))
	})
	button.OnClick(func() {
		m.selectFavorite(item.ID)
	})
}

func favoritePreviewText(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

func (m *Model) favoritesDetailPane(d settingsDesign) {
	ui.Column().Key("favorites-detail-pane").
		Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill)).Children(func() {
		ui.Dynamic(func() {
			m.favoritesView.Get()
			item, ok := m.selectedFavorite()
			if !ok {
				m.favoritesEmptyState(d)
				return
			}
			m.favoriteDetailContent(d, item)
		})
	})
}

func (m *Model) favoritesEmptyState(d settingsDesign) {
	t := m.messages()
	ui.Column().Key("favorites-empty").
		Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24), s.Align(s.Center), s.Justify(s.Center), s.Gap(8)).Children(func() {
		badge := ui.Box().Style(s.Width(36), s.Height(36), s.Radius(10), s.Background(d.surface),
			s.BorderWidth(1), s.BorderColor(d.border), s.Align(s.Center), s.Justify(s.Center))
		applySettingsCardElevation(badge, d).Children(func() {
			ui.Icon(iconStar).Style(s.Width(16), s.Height(16), s.TextColor(d.muted))
		})
		ui.Text(t.FavoritesEmptyTitle).Style(s.FontSize(13), s.FontWeight(540), s.TextColor(d.secondary))
	})
}

func (m *Model) favoriteDetailContent(d settingsDesign, item domain.Favorite) {
	bar := ui.Current().TitleBar()
	t := m.messages()
	ui.Column().Key("favorite-detail-"+item.ID).
		Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Align(s.Center), s.Padding(func() s.Edges {
			return s.Pad(settingsContentTopInset(bar.Get()), 18, 12, 20)
		})).Children(func() {
			ui.Text(t.FavoriteTimestamp(item.CreatedAt)).
				Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.FontSize(13.5), s.FontWeight(600), s.TextColor(d.text))
			trash := ui.ButtonBase().Key("delete-favorite").Label(t.DeleteFavorite).
				Style(s.Width(28), s.Height(28), s.NoShrink(true), s.Radius(7), s.Cursor(s.CursorPointer),
					s.TextColor(d.muted), s.Hover(s.Background(d.errorQuiet), s.TextColor(d.errorText)),
					s.Pressed(s.Background(d.surfaceActive), s.Scale(0.95)), buttonPressMotion)
			trash.Children(func() {
				ui.Icon(iconTrash).Style(s.Width(14.5), s.Height(14.5))
			})
			trash.OnClick(func() {
				m.requestDeleteFavorite(item.ID)
			})
		})

		ui.ScrollView().Key("favorite-detail-scroll-"+item.ID).
			Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(12), s.Padding(2, 20, 20, 20)).Children(func() {
				m.favoriteSourceCard(d, item)
				m.favoriteLanguageRow(d, item)
				for index, tr := range item.Translations {
					m.favoriteTranslationCard(d, item, tr, index)
				}
			})
		})
	})
}

func (m *Model) favoriteSourceCard(d settingsDesign, item domain.Favorite) {
	t := m.messages()
	speakKey := favoriteSpeakKeyPrefix + "source-" + item.ID
	copyKey := "favorite-copy-source-" + item.ID
	card := ui.Column().Key("favorite-source-card").
		Style(s.Width(s.Fill), s.Padding(12, 14, 10, 14), s.Gap(8), s.Radius(12),
			s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border))
	applySettingsCardElevation(card, d).Children(func() {
		ui.Text(item.SourceText).Selectable().
			Style(s.Width(s.Fill), s.FontSize(13.5), s.FixedLineHeight(21), s.TextColor(d.text))
		m.favoriteTextActions(d, speakKey, copyKey, t.SpeakOriginalText, t.PlayingOriginalText,
			t.CopyOriginalText, t.OriginalSpeechFailed, item.SourceText, cmp.Or(item.SourceLang, automaticLanguage))
	})
}

func (m *Model) favoriteLanguageRow(d settingsDesign, item domain.Favorite) {
	t := m.messages()
	english := t.IsEnglish()
	sourceLabel := favoriteLanguageLabel(item.SourceLang, t.AutoDetect, english)
	targetLabel := favoriteLanguageLabel(item.TargetLang, t.AutoDetect, english)
	ui.Row().Key("favorite-language-row").
		Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		favoriteLanguagePill(d, sourceLabel)
		ui.Icon(iconChevronsRight).Style(s.Width(13), s.Height(13), s.TextColor(d.muted))
		favoriteLanguagePill(d, targetLabel)
	})
}

func favoriteLanguageLabel(code, autoLabel string, english bool) string {
	if code == "" || code == automaticLanguage {
		return autoLabel
	}
	return translationLanguageLabel(code, english)
}

func favoriteLanguagePill(d settingsDesign, label string) {
	pill := ui.Box().Style(s.Height(26), s.Padding(0, 11), s.Radius(7), s.Align(s.Center), s.Justify(s.Center),
		s.Background(d.controlBg), s.BorderWidth(1), s.BorderColor(d.borderStrong))
	applySettingsControlElevation(pill, d).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.FontWeight(520), s.TextColor(d.secondary), s.SingleLine(true))
	})
}

func (m *Model) favoriteTranslationCard(d settingsDesign, item domain.Favorite, tr domain.FavoriteTranslation, index int) {
	t := m.messages()
	providerID := tr.ProviderID
	if providerID == "" {
		providerID = m.providerIDForService(tr.ServiceID)
	}
	providerName := tr.ServiceName
	if providerID != "" {
		providerName = t.ProviderName(string(providerID), providerName)
	}
	keySuffix := fmt.Sprintf("%s-%d-%s", item.ID, index, tr.ServiceID)
	speakKey := favoriteSpeakKeyPrefix + "result-" + keySuffix
	copyKey := "favorite-copy-result-" + keySuffix

	card := ui.Column().Key("favorite-result-card-"+keySuffix).
		Style(s.Width(s.Fill), s.Padding(11, 14, 10, 14), s.Gap(8), s.Radius(12),
			s.Background(d.surface), s.BorderWidth(1), s.BorderColor(d.border))
	applySettingsCardElevation(card, d).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Gap(7), s.Align(s.Center)).Children(func() {
			providerMark(d.design, providerID, tr.ServiceName, 19)
			ui.Text(providerName).Style(s.FontSize(12.5), s.FontWeight(560), s.TextColor(d.secondary), s.SingleLine(true))
		})
		if tr.Dictionary != nil {
			m.dictionaryResultBody(d.design, "fav-"+keySuffix, tr.Dictionary)
		} else {
			ui.Text(tr.Text).Selectable().
				Style(s.Width(s.Fill), s.FontSize(13.5), s.FixedLineHeight(21), s.TextColor(d.text))
		}
		m.favoriteTextActions(d, speakKey, copyKey,
			t.SpeakTranslationLabel(providerName), t.PlayingTranslationLabel(providerName),
			t.CopyTranslationLabel(providerName), t.SpeechPlaybackFailed,
			tr.Text, cmp.Or(tr.Target, item.TargetLang))
	})
}

func (m *Model) favoriteTextActions(
	d settingsDesign,
	speakKey, copyKey string,
	speakLabel, playingLabel, copyLabel, failedLabel string,
	text, language string,
) {
	getText := func() string { return text }
	getLanguage := func() string { return language }
	ui.Row().Style(s.Width(s.Fill), s.Height(textActionSize), s.MarginLeft(-4), s.Gap(textActionGap), s.Align(s.Center)).Children(func() {
		if m.OnSpeak != nil {
			m.speakButton(d.design, speakKey, speakLabel, playingLabel, getText, getLanguage, textActionSize)
		}
		m.copyButton(d.design, copyKey, copyLabel, getText, textActionSize)
		ui.Show(func() bool {
			speech := m.speechView.Get()
			return speech.key == speakKey && speech.failed
		}, func() {
			ui.Text(failedLabel).Role(ui.RoleStatus).
				Style(s.FontSize(11), s.TextColor(d.errorText), s.SingleLine(true))
		})
	})
}
