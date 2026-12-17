package priv

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSafeAptDenyAndValidation(t *testing.T) {
	denied := []string{"systemd", "linux-image-generic", "gnome-shell", "network-manager", "freeipa-client", "openssh-server", "ubuntu-desktop"}
	for _, pkg := range denied {
		if !IsSafeAptDenied(pkg) {
			t.Errorf("expected %q to be denied by safe-apt", pkg)
		}
	}

	allowed := []string{"google-chrome-stable", "code", "cursor", "claude-desktop", "termius-app", "docker-ce"}
	for _, pkg := range allowed {
		if IsSafeAptDenied(pkg) {
			t.Errorf("expected %q to be allowed by safe-apt", pkg)
		}
		if !IsValidSafeAptPkg(pkg) {
			t.Errorf("expected %q to be valid safe-apt pkg name", pkg)
		}
	}

	invalid := []string{"--only-upgrade", "/tmp/foo.deb", "./bar.deb", ""}
	for _, arg := range invalid {
		if IsValidSafeAptPkg(arg) {
			t.Errorf("expected %q to be rejected by safe-apt pkg regex", arg)
		}
	}
}

func TestHasSafeAptAt(t *testing.T) {
	dir := t.TempDir()
	missing := filepath.Join(dir, "safe-apt")
	if HasSafeAptAt(missing) {
		t.Fatal("missing file should not report true")
	}
	if err := os.WriteFile(missing, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if HasSafeAptAt(missing) {
		t.Fatal("non-executable file should not report true")
	}
	if err := os.Chmod(missing, 0o755); err != nil {
		t.Fatal(err)
	}
	if !HasSafeAptAt(missing) {
		t.Fatal("executable file should report true")
	}
}

func TestBuildBatchScriptAndShellQuote(t *testing.T) {
	quoted := ShellQuote("/tmp/my app's/pkg.deb")
	if quoted != `'/tmp/my app'\''s/pkg.deb'` {
		t.Fatalf("unexpected quote: %s", quoted)
	}
	script := BuildBatchScript([]string{"apt-get install -y " + quoted, "snap refresh firefox"})
	if !strings.Contains(script, "set -euo pipefail") || !strings.Contains(script, "snap refresh firefox") {
		t.Fatalf("unexpected script:\n%s", script)
	}
}
