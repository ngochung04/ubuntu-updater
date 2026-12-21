package config

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
)

// ConfigDir returns ~/.config/updeck.
func ConfigDir(home string) string {
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".config", "updeck")
}

// FavoritesPath returns ~/.config/updeck/favorites.json.
func FavoritesPath(home string) string {
	return filepath.Join(ConfigDir(home), "favorites.json")
}

// MigrateLegacyConfig copies favorites.json and scripts/* from the legacy
// ~/.config/ubuntu-updater directory into ~/.config/updeck without overwriting
// any existing files in ~/.config/updeck.
func MigrateLegacyConfig(home string) {
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil || home == "" {
			return
		}
	}
	oldDir := filepath.Join(home, ".config", "ubuntu-updater")
	info, err := os.Stat(oldDir)
	if err != nil || !info.IsDir() {
		return
	}
	newDir := ConfigDir(home)

	// Migrate favorites.json if missing in ~/.config/updeck.
	oldFav := filepath.Join(oldDir, "favorites.json")
	newFav := filepath.Join(newDir, "favorites.json")
	if _, err := os.Stat(newFav); os.IsNotExist(err) {
		if raw, rerr := os.ReadFile(oldFav); rerr == nil {
			if os.MkdirAll(newDir, 0o755) == nil {
				_ = os.WriteFile(newFav, raw, 0o644)
			}
		}
	}

	// Migrate scripts/* without overwriting any existing scripts in ~/.config/updeck/scripts.
	oldScripts := filepath.Join(oldDir, "scripts")
	entries, err := os.ReadDir(oldScripts)
	if err != nil || len(entries) == 0 {
		return
	}
	newScripts := filepath.Join(newDir, "scripts")
	if os.MkdirAll(newScripts, 0o755) != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		dst := filepath.Join(newScripts, e.Name())
		if _, err := os.Stat(dst); err == nil {
			continue
		}
		src := filepath.Join(oldScripts, e.Name())
		fi, err := os.Stat(src)
		if err != nil || fi.IsDir() {
			continue
		}
		if raw, rerr := os.ReadFile(src); rerr == nil {
			_ = os.WriteFile(dst, raw, fi.Mode().Perm())
		}
	}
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
