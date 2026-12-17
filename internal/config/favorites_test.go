package config

import (
	"path/filepath"
	"testing"
)

func TestLoadAndSaveFavorites(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "favorites.json")

	// Missing file returns empty map without error
	favs, err := LoadFavorites(p)
	if err != nil || len(favs) != 0 {
		t.Fatalf("expected empty map, got %v err=%v", favs, err)
	}

	input := map[string]bool{
		"cli:claude":                     true,
		"script:antigravity:antigravity": true,
		"apt:ignored":                    false,
	}
	if err := SaveFavorites(p, input); err != nil {
		t.Fatalf("SaveFavorites: %v", err)
	}

	loaded, err := LoadFavorites(p)
	if err != nil {
		t.Fatalf("LoadFavorites: %v", err)
	}
	if len(loaded) != 2 || !loaded["cli:claude"] || !loaded["script:antigravity:antigravity"] {
		t.Fatalf("unexpected loaded favorites: %v", loaded)
	}
}
