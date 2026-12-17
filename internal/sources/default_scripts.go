package sources

import (
	"embed"
	"io/fs"
	"os"
	"path/filepath"
)

//go:embed defaults/*.sh
var embeddedDefaultScripts embed.FS

// EnsureDefaultScripts seeds the default scripts into dir on first run (when dir
// does not exist yet or is completely empty) so the standalone binary works out
// of the box on any Ubuntu machine without overwriting user edits.
func EnsureDefaultScripts(dir string) error {
	entries, err := os.ReadDir(dir)
	if err == nil && len(entries) > 0 {
		return nil
	}
	return InstallDefaultScripts(dir, false)
}

// InstallDefaultScripts writes the embedded default scripts into dir (0755).
// When overwrite is false, existing files are left untouched.
func InstallDefaultScripts(dir string, overwrite bool) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	files, err := fs.ReadDir(embeddedDefaultScripts, "defaults")
	if err != nil {
		return err
	}
	for _, f := range files {
		if f.IsDir() {
			continue
		}
		dest := filepath.Join(dir, f.Name())
		if !overwrite {
			if _, err := os.Stat(dest); err == nil {
				continue
			}
		}
		data, err := embeddedDefaultScripts.ReadFile("defaults/" + f.Name())
		if err != nil {
			return err
		}
		if err := os.WriteFile(dest, data, 0o755); err != nil {
			return err
		}
		_ = os.Chmod(dest, 0o755)
	}
	return nil
}
