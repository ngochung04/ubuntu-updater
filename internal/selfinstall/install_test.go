package selfinstall

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallAndUninstall(t *testing.T) {
	home := t.TempDir()
	srcDir := t.TempDir()
	fakeBin := filepath.Join(srcDir, "updeck")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\necho hi\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Seed legacy files to verify clean migration & deduplication.
	legacyDesktop := filepath.Join(home, ".local", "share", "applications", "ubuntu-updater.desktop")
	_ = os.MkdirAll(filepath.Dir(legacyDesktop), 0o755)
	_ = os.WriteFile(legacyDesktop, []byte("[Desktop Entry]\nName=Ubuntu Updater\n"), 0o644)
	legacyCfg := filepath.Join(home, ".config", "ubuntu-updater")
	_ = os.MkdirAll(legacyCfg, 0o755)
	_ = os.WriteFile(filepath.Join(legacyCfg, "favorites.json"), []byte("[\"apt:code\"]\n"), 0o644)

	var out bytes.Buffer
	if err := Install(fakeBin, home, &out); err != nil {
		t.Fatalf("Install failed: %v", err)
	}

	dstBin := filepath.Join(home, ".local", "bin", "updeck")
	info, err := os.Stat(dstBin)
	if err != nil || info.Mode()&0o111 == 0 {
		t.Fatalf("expected executable installed at %s", dstBin)
	}
	legacyBin := filepath.Join(home, ".local", "bin", "ubuntu-updater")
	if target, err := os.Readlink(legacyBin); err != nil || target != "updeck" {
		t.Fatalf("expected compat symlink %s -> updeck, got %q err=%v", legacyBin, target, err)
	}
	if _, err := os.Stat(legacyDesktop); !os.IsNotExist(err) {
		t.Fatal("expected legacy ubuntu-updater.desktop to be removed")
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "updeck", "favorites.json")); err != nil {
		t.Fatal("expected legacy favorites.json to be migrated to ~/.config/updeck")
	}

	dstIcon := filepath.Join(home, ".local", "share", "icons", "hicolor", "scalable", "apps", "updeck.svg")
	dstDesktop := filepath.Join(home, ".local", "share", "applications", "updeck.desktop")
	deskBytes, err := os.ReadFile(dstDesktop)
	if err != nil || !strings.Contains(string(deskBytes), "Exec="+dstBin) || !strings.Contains(string(deskBytes), "Icon="+dstIcon) || !strings.Contains(string(deskBytes), "Categories=System;PackageManager;\n") {
		t.Fatalf("unexpected .desktop content: %q err=%v", string(deskBytes), err)
	}

	if iconBytes, err := os.ReadFile(dstIcon); err != nil || !strings.Contains(string(iconBytes), "<svg") {
		t.Fatalf("expected SVG icon installed at %s, err=%v", dstIcon, err)
	}

	// Default scripts must be seeded without overwriting edits
	agScript := filepath.Join(home, ".config", "updeck", "scripts", "antigravity.sh")
	agIdeScript := filepath.Join(home, ".config", "updeck", "scripts", "antigravity-ide.sh")
	for _, p := range []string{agScript, agIdeScript} {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("missing seeded script %s", p)
		}
	}
	_ = os.WriteFile(agScript, []byte("#!/bin/sh\n# custom user edit\n"), 0o755)
	if err := Install(fakeBin, home, &out); err != nil {
		t.Fatalf("re-install failed: %v", err)
	}
	raw, _ := os.ReadFile(agScript)
	if !strings.Contains(string(raw), "custom user edit") {
		t.Fatal("Install must not overwrite existing user script edits")
	}

	// Uninstall removes binary, compat symlink, .desktop, icon, and preserves ~/.config/updeck
	if err := Uninstall(home, &out); err != nil {
		t.Fatalf("Uninstall failed: %v", err)
	}
	if _, err := os.Stat(dstBin); !os.IsNotExist(err) {
		t.Fatal("expected binary to be removed")
	}
	if _, err := os.Lstat(legacyBin); !os.IsNotExist(err) {
		t.Fatal("expected compat symlink to be removed")
	}
	if _, err := os.Stat(dstDesktop); !os.IsNotExist(err) {
		t.Fatal("expected .desktop to be removed")
	}
	if _, err := os.Stat(dstIcon); !os.IsNotExist(err) {
		t.Fatal("expected icon to be removed")
	}
	if _, err := os.Stat(agScript); err != nil {
		t.Fatal("expected user scripts to be preserved on uninstall")
	}
}
