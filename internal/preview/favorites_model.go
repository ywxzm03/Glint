package preview

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"glint/internal/domain"
)

const favoriteSpeakKeyPrefix = "favorite-speak-"

func (m *Model) SetFavorites(items []domain.Favorite) {
	cloned := make([]domain.Favorite, len(items))
	for i, item := range items {
		item.Translations = slices.Clone(item.Translations)
		for j := range item.Translations {
			item.Translations[j].Dictionary = item.Translations[j].Dictionary.Clone()
		}
		cloned[i] = item
	}
	m.Favorites = cloned
	m.ensureSelectedFavorite()
	m.favoritesView.Update(nextRevision)
}

func (m *Model) ensureSelectedFavorite() {
	if len(m.Favorites) == 0 {
		m.selectedFavoriteID = ""
		return
	}
	for _, item := range m.Favorites {
		if item.ID == m.selectedFavoriteID {
			return
		}
	}
	m.selectedFavoriteID = m.Favorites[0].ID
}

func (m *Model) selectFavorite(id string) {
	if m.selectedFavoriteID == id {
		return
	}
	m.selectedFavoriteID = id
	m.resetFavoritesSpeech()
	m.favoritesView.Update(nextRevision)
}

func (m *Model) selectedFavorite() (domain.Favorite, bool) {
	if len(m.Favorites) == 0 {
		return domain.Favorite{}, false
	}
	for _, item := range m.Favorites {
		if item.ID == m.selectedFavoriteID {
			return item, true
		}
	}
	return m.Favorites[0], true
}

func (m *Model) effectiveTranslationLanguages(sourceText string) (string, string) {
	langs := m.TranslationLanguages()
	source, target := langs.Source, langs.Target
	if m.Task != nil && strings.TrimSpace(m.Task.SourceText) == sourceText {
		if m.Task.Source != "" && m.Task.Source != automaticLanguage {
			source = m.Task.Source
		} else {
			for _, result := range m.Task.Results {
				if result.State == "succeeded" && result.Output != nil && result.Output.Source != "" {
					source = result.Output.Source
					break
				}
			}
		}
		if m.Task.Target != "" {
			target = m.Task.Target
		}
	}
	return source, target
}

func (m *Model) matchingFavoriteID(draft string) string {
	trimmed := strings.TrimSpace(draft)
	if trimmed == "" {
		return ""
	}
	_, target := m.effectiveTranslationLanguages(trimmed)
	for _, item := range m.Favorites {
		if strings.TrimSpace(item.SourceText) == trimmed && item.TargetLang == target {
			return item.ID
		}
	}
	return ""
}

func (m *Model) buildCurrentFavorite(draft string, now time.Time) (domain.Favorite, bool) {
	trimmed := strings.TrimSpace(draft)
	if trimmed == "" {
		return domain.Favorite{}, false
	}
	sourceLang, targetLang := m.effectiveTranslationLanguages(trimmed)
	var translations []domain.FavoriteTranslation
	if m.Task != nil && strings.TrimSpace(m.Task.SourceText) == trimmed {
		for _, result := range m.Task.Results {
			if result.State != "succeeded" || result.Output == nil || strings.TrimSpace(result.Output.Text) == "" {
				continue
			}
			translations = append(translations, domain.FavoriteTranslation{
				ServiceID:   result.ServiceID,
				ProviderID:  m.providerIDForService(result.ServiceID),
				ServiceName: result.ServiceName,
				Text:        result.Output.Text,
				Target:      cmp.Or(result.Output.Target, targetLang),
				Dictionary:  result.Output.Dictionary.Clone(),
			})
		}
	} else if m.ShowDemo {
		for _, id := range []string{"demo-zhipu", "demo-deepl"} {
			result := m.translationResult(id)
			if result.Output == nil || strings.TrimSpace(result.Output.Text) == "" {
				continue
			}
			translations = append(translations, domain.FavoriteTranslation{
				ServiceID:   result.ServiceID,
				ProviderID:  m.providerIDForService(result.ServiceID),
				ServiceName: result.ServiceName,
				Text:        result.Output.Text,
				Target:      targetLang,
			})
		}
	}
	m.favoriteSeq++
	return domain.Favorite{
		ID:           fmt.Sprintf("%d-%d", now.UnixNano(), m.favoriteSeq),
		SourceText:   trimmed,
		SourceLang:   sourceLang,
		TargetLang:   targetLang,
		Translations: translations,
		CreatedAt:    now,
	}, true
}

func (m *Model) toggleCurrentFavorite(draft string, now time.Time) {
	if id := m.matchingFavoriteID(draft); id != "" {
		m.deleteFavorite(id)
		return
	}
	item, ok := m.buildCurrentFavorite(draft, now)
	if !ok {
		return
	}
	if m.OnAddFavorite != nil {
		saved, err := m.OnAddFavorite(item)
		if err != nil {
			return
		}
		m.SetFavorites(saved)
		return
	}
	next := make([]domain.Favorite, 0, len(m.Favorites)+1)
	next = append(next, item)
	next = append(next, m.Favorites...)
	m.SetFavorites(next)
}

func (m *Model) requestDeleteFavorite(id string) {
	if id == "" {
		return
	}
	m.pendingDeleteFavoriteID = id
	m.confirmDeleteFavorite.Set(true)
}

func (m *Model) cancelDeleteFavorite() {
	m.pendingDeleteFavoriteID = ""
	if m.confirmDeleteFavorite != nil {
		m.confirmDeleteFavorite.Set(false)
	}
}

func (m *Model) confirmDeletePendingFavorite() {
	id := m.pendingDeleteFavoriteID
	m.cancelDeleteFavorite()
	if id != "" {
		m.deleteFavorite(id)
	}
}

func (m *Model) deleteFavorite(id string) {
	nextSelected := m.selectedFavoriteID
	if nextSelected == id {
		idx := slices.IndexFunc(m.Favorites, func(item domain.Favorite) bool { return item.ID == id })
		switch {
		case idx >= 0 && idx+1 < len(m.Favorites):
			nextSelected = m.Favorites[idx+1].ID
		case idx > 0:
			nextSelected = m.Favorites[idx-1].ID
		default:
			nextSelected = ""
		}
	}
	m.resetFavoritesSpeech()
	if m.OnDeleteFavorite != nil {
		saved, err := m.OnDeleteFavorite(id)
		if err != nil {
			return
		}
		m.selectedFavoriteID = nextSelected
		m.SetFavorites(saved)
		return
	}
	filtered := make([]domain.Favorite, 0, len(m.Favorites))
	for _, item := range m.Favorites {
		if item.ID != id {
			filtered = append(filtered, item)
		}
	}
	m.selectedFavoriteID = nextSelected
	m.SetFavorites(filtered)
}
