package envpath

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// EnsureUserPATH augments the process PATH with common user tool directories
// (including the highest installed NVM node version) so GUI launches from
// .desktop files find user-installed CLIs identically to login shells.
func EnsureUserPATH(home string) string {
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil || home == "" {
			return os.Getenv("PATH")
		}
	}
	next := BuildUserPATH(home, os.Getenv("PATH"))
	_ = os.Setenv("PATH", next)
	return next
}

// BuildUserPATH returns a deduplicated PATH with existing user tool directories
// prepended before currentPath.
func BuildUserPATH(home, currentPath string) string {
	candidates := []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".bun", "bin"),
		filepath.Join(home, ".cargo", "bin"),
		filepath.Join(home, ".local", "go", "bin"),
	}
	if nvmBin := latestNVMNodeBin(filepath.Join(home, ".nvm", "versions", "node")); nvmBin != "" {
		candidates = append(candidates, nvmBin)
	}

	seen := make(map[string]struct{})
	var out []string
	add := func(dir string) {
		if dir == "" {
			return
		}
		clean := filepath.Clean(dir)
		if _, ok := seen[clean]; ok {
			return
		}
		seen[clean] = struct{}{}
		out = append(out, clean)
	}

	for _, dir := range candidates {
		if info, err := os.Stat(dir); err == nil && info.IsDir() {
			add(dir)
		}
	}
	for _, part := range strings.Split(currentPath, string(os.PathListSeparator)) {
		add(part)
	}
	return strings.Join(out, string(os.PathListSeparator))
}

func latestNVMNodeBin(nodeVersionsDir string) string {
	entries, err := os.ReadDir(nodeVersionsDir)
	if err != nil {
		return ""
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		bin := filepath.Join(nodeVersionsDir, e.Name(), "bin")
		if info, err := os.Stat(bin); err == nil && info.IsDir() {
			dirs = append(dirs, e.Name())
		}
	}
	if len(dirs) == 0 {
		return ""
	}
	sort.Slice(dirs, func(i, j int) bool {
		return compareSimpleSemver(dirs[i], dirs[j]) < 0
	})
	return filepath.Join(nodeVersionsDir, dirs[len(dirs)-1], "bin")
}

func compareSimpleSemver(a, b string) int {
	pa := strings.Split(strings.TrimPrefix(strings.TrimPrefix(a, "v"), "V"), ".")
	pb := strings.Split(strings.TrimPrefix(strings.TrimPrefix(b, "v"), "V"), ".")
	maxLen := len(pa)
	if len(pb) > maxLen {
		maxLen = len(pb)
	}
	for i := 0; i < maxLen; i++ {
		var na, nb int
		if i < len(pa) {
			na, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			nb, _ = strconv.Atoi(pb[i])
		}
		if na != nb {
			if na < nb {
				return -1
			}
			return 1
		}
	}
	return strings.Compare(a, b)
}
