package config

import (
	"os"
	"path/filepath"
	"strings"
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

func TestMigrateLegacyConfig(t *testing.T) {
	home := t.TempDir()
	oldDir := filepath.Join(home, ".config", "ubuntu-updater")
	oldScripts := filepath.Join(oldDir, "scripts")
	if err := os.MkdirAll(oldScripts, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldDir, "favorites.json"), []byte("[\"cli:bun\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldScripts, "custom.sh"), []byte("#!/usr/bin/env bash\necho []\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	MigrateLegacyConfig(home)

	favs, err := LoadFavorites(FavoritesPath(home))
	if err != nil || !favs["cli:bun"] {
		t.Fatalf("expected migrated favorite cli:bun, got %v err=%v", favs, err)
	}
	migratedScript := filepath.Join(ConfigDir(home), "scripts", "custom.sh")
	info, err := os.Stat(migratedScript)
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("expected executable migrated script at %s, err=%v", migratedScript, err)
	}

	// Must not overwrite existing files in ~/.config/updeck
	_ = os.WriteFile(migratedScript, []byte("#!/usr/bin/env bash\n# edited\n"), 0o755)
	MigrateLegacyConfig(home)
	raw, _ := os.ReadFile(migratedScript)
	if !strings.Contains(string(raw), "# edited") {
		t.Fatal("MigrateLegacyConfig must not overwrite existing scripts")
	}
}
