package favorites

import (
	"testing"
	"time"

	"glint/internal/domain"
)

func TestStoreAddLoadDelete(t *testing.T) {
	store, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	items, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 0 {
		t.Fatalf("initial favorites = %d, want 0", len(items))
	}

	first := domain.Favorite{
		ID:         "fav-1",
		SourceText: "你好",
		SourceLang: "zh-Hans",
		TargetLang: "en",
		Translations: []domain.FavoriteTranslation{
			{ServiceID: "zhipu", ProviderID: domain.ProviderZhipu, ServiceName: "智谱翻译", Text: "Hello", Target: "en"},
			{ServiceID: "deepl", ProviderID: domain.ProviderDeepL, ServiceName: "DeepL", Text: "Hello", Target: "en"},
		},
		CreatedAt: time.Date(2026, 12, 20, 17, 11, 21, 0, time.UTC),
	}
	second := domain.Favorite{
		ID:         "fav-2",
		SourceText: "Hello",
		SourceLang: "en",
		TargetLang: "zh-Hans",
		Translations: []domain.FavoriteTranslation{
			{ServiceID: "deepl", ProviderID: domain.ProviderDeepL, ServiceName: "DeepL", Text: "你好", Target: "zh-Hans"},
		},
		CreatedAt: time.Date(2026, 12, 20, 17, 12, 0, 0, time.UTC),
	}

	if _, err := store.Add(first); err != nil {
		t.Fatal(err)
	}
	items, err = store.Add(second)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].ID != "fav-2" || items[1].ID != "fav-1" {
		t.Fatalf("unexpected order after add: %+v", items)
	}

	reloaded, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(reloaded) != 2 || reloaded[1].Translations[0].ProviderID != domain.ProviderZhipu {
		t.Fatalf("reloaded favorites mismatch: %+v", reloaded)
	}

	items, err = store.Delete("fav-2")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].ID != "fav-1" {
		t.Fatalf("after delete = %+v, want only fav-1", items)
	}
}
