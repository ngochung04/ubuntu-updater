package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// FavoritesPath returns ~/.config/ubuntu-updater/favorites.json.
func FavoritesPath(home string) string {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".config", "ubuntu-updater", "favorites.json")
}

// LoadFavorites reads the saved favorite app IDs. Missing file returns an empty map.
func LoadFavorites(path string) (map[string]bool, error) {
	favs := make(map[string]bool)
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return favs, nil
		}
		return favs, err
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil {
		return favs, err
	}
	for _, id := range ids {
		if id != "" {
			favs[id] = true
		}
	}
	return favs, nil
}

// SaveFavorites atomically persists favorite app IDs as a sorted JSON array.
func SaveFavorites(path string, favs map[string]bool) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	ids := make([]string, 0, len(favs))
	for id, ok := range favs {
		if ok && id != "" {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	data, err := json.MarshalIndent(ids, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}
