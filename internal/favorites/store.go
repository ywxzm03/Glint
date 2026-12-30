package favorites

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"

	"glint/internal/atomicfile"
	"glint/internal/domain"
)

const currentSchemaVersion = 1

type filePayload struct {
	SchemaVersion int               `json:"schema_version"`
	Items         []domain.Favorite `json:"items"`
}

type Store struct {
	dir string
	mu  sync.Mutex
}

func OpenStore(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("favorites directory is empty")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create favorites directory: %w", err)
	}
	return &Store{dir: dir}, nil
}

func (s *Store) Load() ([]domain.Favorite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.loadUnlocked()
}

func (s *Store) Add(item domain.Favorite) ([]domain.Favorite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.loadUnlocked()
	if err != nil {
		return nil, err
	}
	filtered := make([]domain.Favorite, 0, len(items)+1)
	filtered = append(filtered, cloneFavorite(item))
	for _, existing := range items {
		if existing.ID == item.ID {
			continue
		}
		filtered = append(filtered, existing)
	}
	if err := s.saveUnlocked(filtered); err != nil {
		return nil, err
	}
	return cloneFavorites(filtered), nil
}

func (s *Store) Delete(id string) ([]domain.Favorite, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	items, err := s.loadUnlocked()
	if err != nil {
		return nil, err
	}
	filtered := make([]domain.Favorite, 0, len(items))
	for _, existing := range items {
		if existing.ID == id {
			continue
		}
		filtered = append(filtered, existing)
	}
	if len(filtered) == len(items) {
		return cloneFavorites(items), nil
	}
	if err := s.saveUnlocked(filtered); err != nil {
		return nil, err
	}
	return cloneFavorites(filtered), nil
}

func (s *Store) path() string {
	return filepath.Join(s.dir, "favorites.json")
}

func (s *Store) loadUnlocked() ([]domain.Favorite, error) {
	data, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read favorites: %w", err)
	}
	var payload filePayload
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("decode favorites: %w", err)
	}
	return cloneFavorites(payload.Items), nil
}

func (s *Store) saveUnlocked(items []domain.Favorite) error {
	payload := filePayload{
		SchemaVersion: currentSchemaVersion,
		Items:         items,
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return fmt.Errorf("encode favorites: %w", err)
	}
	data = append(data, '\n')
	if err := atomicfile.Write(s.path(), data, 0o600); err != nil {
		return fmt.Errorf("write favorites: %w", err)
	}
	return nil
}

func cloneFavorite(src domain.Favorite) domain.Favorite {
	dst := src
	dst.Translations = slices.Clone(src.Translations)
	for i := range dst.Translations {
		dst.Translations[i].Dictionary = dst.Translations[i].Dictionary.Clone()
	}
	return dst
}

func cloneFavorites(src []domain.Favorite) []domain.Favorite {
	if len(src) == 0 {
		return nil
	}
	dst := make([]domain.Favorite, len(src))
	for i, item := range src {
		dst[i] = cloneFavorite(item)
	}
	return dst
}
