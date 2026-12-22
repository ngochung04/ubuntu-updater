package sources

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed defaults/*.sh
var embeddedDefaultScripts embed.FS

const defaultsHashFile = ".defaults.sha256"

// knownLegacyDefaultHashes lists SHA-256 digests of unmodified bundled scripts
// shipped in earlier releases (v0.1.0–v0.2.1) so older installs upgrade cleanly
// without ever overwriting user-edited scripts.
var knownLegacyDefaultHashes = map[string]map[string]bool{
	"antigravity.sh": {
		"7d8de52ef5e0be8958e4f34f23026bc2e7229940c206c7f13197b22c0bebf1cc": true,
		"9144ee613a055198c5143aaf352f1da3105f6b0a528f142594da2c877d038173": true,
		"92e7118eab4cc7e80cf68947910c9b153c829a13a772d5b41d68614382dc693c": true,
		"cf66245fe2523d54532040f54d462c2a1925dfe7a97535666326ddaaf42fbdc9": true,
	},
	"antigravity-ide.sh": {
		"41d8ef7e449777dd695e94d64304cd3e32f39efd2c8608e510460f7176ae9117": true,
		"fead76d8e78397e39330dd76751b20482e7e80fc25ab46ae1246b37496d0484b": true,
	},
	"jetbrains.sh": {
		"90ab6ff31e5050cc2de288696058071857e60fc6bf7122c80033c0d35eb095b1": true,
		"b1df8929f6bbc00cf2467a2adb506557b5f2ce28541f689a8cab6689af30283b": true,
	},
	"local-deb.sh": {
		"b36379518363b0b0b65072295d068f27adc5f06b63feca43e04c495282080743": true,
		"d08551b34565ad9e3ccb84b560101fa464e6f0430a2b0775d96c51b2706f19d8": true,
	},
}

func sha256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func loadDefaultHashes(dir string) map[string]string {
	m := make(map[string]string)
	raw, err := os.ReadFile(filepath.Join(dir, defaultsHashFile))
	if err != nil {
		return m
	}
	_ = json.Unmarshal(raw, &m)
	return m
}

func saveDefaultHashes(dir string, m map[string]string) {
	if data, err := json.MarshalIndent(m, "", "  "); err == nil {
		_ = os.WriteFile(filepath.Join(dir, defaultsHashFile), append(data, '\n'), 0o644)
	}
}

func isUnmodifiedDefault(name, curHash string, recorded map[string]string) bool {
	if recorded[name] != "" && recorded[name] == curHash {
		return true
	}
	return knownLegacyDefaultHashes[name][curHash]
}

// EnsureDefaultScripts seeds default scripts when dir does not exist or is empty,
// and silently upgrades existing unmodified default scripts to the latest bundled version
// without touching user-customized scripts or recreating scripts the user deleted.
func EnsureDefaultScripts(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) == 0 {
		return InstallDefaultScripts(dir, false)
	}
	return upgradeUnmodifiedDefaultScripts(dir)
}

func upgradeUnmodifiedDefaultScripts(dir string) error {
	files, err := fs.ReadDir(embeddedDefaultScripts, "defaults")
	if err != nil {
		return err
	}
	recorded := loadDefaultHashes(dir)
	dirty := false
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		dest := filepath.Join(dir, name)
		info, err := os.Stat(dest)
		if err != nil || info.IsDir() {
			continue
		}
		existing, err := os.ReadFile(dest)
		if err != nil {
			continue
		}
		data, err := embeddedDefaultScripts.ReadFile("defaults/" + name)
		if err != nil {
			return err
		}
		curHash := sha256Hex(existing)
		newHash := sha256Hex(data)
		if bytes.Equal(existing, data) {
			if recorded[name] != newHash {
				recorded[name] = newHash
				dirty = true
			}
			continue
		}
		if !isUnmodifiedDefault(name, curHash, recorded) {
			continue
		}
		mode := info.Mode().Perm()
		if mode == 0 {
			mode = 0o755
		}
		if err := os.WriteFile(dest, data, mode); err != nil {
			return err
		}
		_ = os.Chmod(dest, mode)
		recorded[name] = newHash
		dirty = true
	}
	if dirty {
		saveDefaultHashes(dir, recorded)
	}
	return nil
}

// InstallDefaultScripts writes the embedded default scripts into dir (0755).
// When overwrite is false, existing user-modified files are left untouched, while
// missing files are created and unmodified older bundled defaults are upgraded in place.
func InstallDefaultScripts(dir string, overwrite bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files, err := fs.ReadDir(embeddedDefaultScripts, "defaults")
	if err != nil {
		return err
	}
	recorded := loadDefaultHashes(dir)
	dirty := false
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		name := f.Name()
		dest := filepath.Join(dir, name)
		data, err := embeddedDefaultScripts.ReadFile("defaults/" + name)
		if err != nil {
			return err
		}
		newHash := sha256Hex(data)
		mode := os.FileMode(0o755)
		if info, err := os.Stat(dest); err == nil && !info.IsDir() {
			if !overwrite {
				existing, rerr := os.ReadFile(dest)
				if rerr != nil {
					continue
				}
				curHash := sha256Hex(existing)
				if bytes.Equal(existing, data) {
					if recorded[name] != newHash {
						recorded[name] = newHash
						dirty = true
					}
					continue
				}
				if !isUnmodifiedDefault(name, curHash, recorded) {
					continue
				}
				mode = info.Mode().Perm()
			}
		}
		if err := os.WriteFile(dest, data, mode); err != nil {
			return err
		}
		_ = os.Chmod(dest, mode)
		recorded[name] = newHash
		dirty = true
	}
	if dirty {
		saveDefaultHashes(dir, recorded)
	}
	return nil
}
