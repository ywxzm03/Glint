package preview

import (
	"testing"
	"time"

	"glint/internal/domain"

	"github.com/egoist/mygo/ui"
)

func TestTranslationComposerFavoriteToggle(t *testing.T) {
	model := NewModel()
	model.SetDraft("你好")
	model.Task = &domain.TaskSnapshot{
		SourceText: "你好",
		Source:     "zh-Hans",
		Target:     "en",
		Results: []domain.ServiceResult{
			{
				ServiceID: "zhipu", ServiceName: "智谱翻译", State: "succeeded",
				Output: &domain.Translation{Text: "Hello", Target: "en"},
			},
			{
				ServiceID: "deepl", ServiceName: "DeepL", State: "succeeded",
				Output: &domain.Translation{Text: "Hello", Target: "en"},
			},
		},
	}
	model.OnSpeak = func(_, _ string, started func(), _ func(error)) { started() }

	tester := newTimedTester(model.TranslationView, TranslationWidth, tallTranslationTestHeight)
	defer tester.Close()

	composer, ok := tester.Find("translation-input-shell")
	if !ok {
		t.Fatal("translation composer is missing")
	}
	tester.MoveTo(ui.Point{X: composer.X + 24, Y: composer.Y + composer.H - 14})

	copyBtn, ok := tester.Find("复制原文")
	if !ok {
		t.Fatal("copy button is missing")
	}
	starBtn, ok := tester.AccessByRole(ui.RoleButton, "收藏")
	if !ok {
		t.Fatal("favorite star button is missing")
	}
	if starBtn.Bounds.X <= copyBtn.X {
		t.Fatalf("favorite button x = %.1f should be to the right of copy button x = %.1f", starBtn.Bounds.X, copyBtn.X)
	}
	if starBtn.Checked {
		t.Fatal("favorite button should start unchecked")
	}

	if err := tester.Click("收藏"); err != nil {
		t.Fatal(err)
	}
	if len(model.Favorites) != 1 {
		t.Fatalf("favorites len = %d, want 1", len(model.Favorites))
	}
	fav := model.Favorites[0]
	if fav.SourceText != "你好" || fav.SourceLang != "zh-Hans" || fav.TargetLang != "en" || len(fav.Translations) != 2 {
		t.Fatalf("unexpected favorite payload: %+v", fav)
	}
	starBtn, ok = tester.AccessByRole(ui.RoleButton, "取消收藏")
	if !ok || !starBtn.Checked {
		t.Fatalf("favorite button should become checked after click: %+v", starBtn)
	}

	if err := tester.Click("取消收藏"); err != nil {
		t.Fatal(err)
	}
	if len(model.Favorites) != 0 {
		t.Fatalf("favorites len = %d, want 0 after unstar", len(model.Favorites))
	}
	if _, ok := tester.AccessByRole(ui.RoleButton, "收藏"); !ok {
		t.Fatal("favorite button should return to unchecked label after unstar")
	}
}

func TestFavoritesSettingsPageSelectCopySpeakDelete(t *testing.T) {
	model := NewModel()
	model.Section = SectionFavorites
	var spokenText, spokenLang string
	model.OnSpeak = func(text, lang string, started func(), _ func(error)) {
		spokenText, spokenLang = text, lang
		started()
	}
	model.SetFavorites([]domain.Favorite{
		{
			ID:         "fav-1",
			SourceText: "你好",
			SourceLang: "zh-Hans",
			TargetLang: "en",
			Translations: []domain.FavoriteTranslation{
				{ServiceID: "zhipu", ProviderID: domain.ProviderZhipu, ServiceName: "智谱翻译", Text: "Hello", Target: "en"},
				{ServiceID: "deepl", ProviderID: domain.ProviderDeepL, ServiceName: "DeepL", Text: "Hi there", Target: "en"},
			},
			CreatedAt: time.Date(2026, 12, 20, 17, 11, 21, 0, time.UTC),
		},
		{
			ID:         "fav-2",
			SourceText: "Good morning",
			SourceLang: "en",
			TargetLang: "zh-Hans",
			Translations: []domain.FavoriteTranslation{
				{ServiceID: "deepl", ProviderID: domain.ProviderDeepL, ServiceName: "DeepL", Text: "早上好", Target: "zh-Hans"},
			},
			CreatedAt: time.Date(2026, 12, 20, 16, 0, 0, 0, time.UTC),
		},
	})

	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	defer tester.Close()

	if !tester.HasText("2 项") || !tester.HasText("2026年12月20日 17:11:21") || !tester.HasText("简体中文") || !tester.HasText("英语") {
		t.Fatal("favorites page missing expected header, timestamp, or language labels")
	}
	if !tester.HasText("Hi there") {
		t.Fatal("favorites detail missing translation result")
	}

	if err := tester.Click("复制 DeepL 译文"); err != nil {
		t.Fatal(err)
	}
	if got := tester.Clipboard(); got != "Hi there" {
		t.Fatalf("clipboard = %q, want %q", got, "Hi there")
	}

	if err := tester.Click("朗读 DeepL 译文"); err != nil {
		t.Fatal(err)
	}
	if spokenText != "Hi there" || spokenLang != "en" {
		t.Fatalf("spoken = %q/%q, want Hi there/en", spokenText, spokenLang)
	}

	if err := tester.Click("Good morning"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("早上好") {
		t.Fatal("clicking second favorite did not display its translation")
	}

	if err := tester.Click("删除收藏"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("删除这条收藏？") {
		t.Fatal("delete favorite did not show confirmation dialog")
	}
	if err := tester.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if len(model.Favorites) != 2 {
		t.Fatalf("canceling delete removed favorite: len=%d", len(model.Favorites))
	}

	if err := tester.Click("删除收藏"); err != nil {
		t.Fatal(err)
	}
	if err := tester.Click("删除"); err != nil {
		t.Fatal(err)
	}
	if len(model.Favorites) != 1 || !tester.HasText("1 项") || !tester.HasText("Hi there") {
		t.Fatalf("deleting second favorite did not fall back to first: len=%d", len(model.Favorites))
	}

	if err := tester.Click("删除收藏"); err != nil {
		t.Fatal(err)
	}
	tester.Key(0, ui.KeyEnter)
	if !tester.HasText("0 项") || !tester.HasText("暂无收藏") {
		t.Fatal("pressing Enter did not confirm deleting last favorite")
	}
}

func TestFavoritesYoudaoDictionaryWordLinksJumpToTranslate(t *testing.T) {
	model := NewModel()
	model.Section = SectionFavorites
	var lookedUp string
	model.OnLookupWord = func(word string) {
		lookedUp = word
	}
	model.SetFavorites([]domain.Favorite{{
		ID:         "fav-youdao",
		SourceText: "你好",
		SourceLang: "zh-Hans",
		TargetLang: "en",
		Translations: []domain.FavoriteTranslation{{
			ServiceID:   "youdao",
			ProviderID:  domain.ProviderYoudao,
			ServiceName: "有道翻译",
			Text:        "[nǐ hǎo]\nhello  你好",
			Target:      "en",
			Dictionary: &domain.DictionaryEntry{
				Word: "你好",
				Phonetics: []domain.DictionaryPhonetic{
					{Value: "nǐ hǎo", Language: "zh-Hans"},
				},
				Phrases: []domain.DictionaryPhrase{
					{Word: "hello", Means: []string{"喂，你好"}},
					{Word: "how do you do", Means: []string{"你好"}},
				},
			},
		}},
		CreatedAt: time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC),
	}})

	tester := ui.NewTester(model.SettingsView, SettingsWidth, SettingsHeight)
	defer tester.Close()

	if !tester.HasText("hello") || !tester.HasText("how do you do") {
		t.Fatal("favorites detail should render rich Youdao dictionary phrases")
	}
	if err := tester.Click("hello"); err != nil {
		t.Fatal(err)
	}
	if lookedUp != "hello" {
		t.Fatalf("favorite link lookup = %q, want hello", lookedUp)
	}

	// Clicking an English word while target language is English switches target to zh-Hans.
	model.languages = domain.LanguageChoice{Source: "zh-Hans", Target: "en"}
	model.PrepareLookup("hello")
	if langs := model.TranslationLanguages(); langs.Source != "auto" || langs.Target != "zh-Hans" {
		t.Fatalf("prepared lookup languages = %+v, want auto -> zh-Hans", langs)
	}
}
