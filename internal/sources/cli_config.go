package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"updeck/internal/config"
)

// CLIConfig declaratively describes a standalone CLI tool for Updeck to check and update.
type CLIConfig struct {
	Bin         string   `json:"bin"`
	Name        string   `json:"name,omitempty"`
	VersionArgs []string `json:"version_args,omitempty"`
	GitHub      string   `json:"github,omitempty"`
	NPM         string   `json:"npm,omitempty"`
	PyPI        string   `json:"pypi,omitempty"`
	CheckCmd    string   `json:"check_cmd,omitempty"`
	UpdateCmd   string   `json:"update,omitempty"`
	RemoveCmd   string   `json:"remove,omitempty"`
	NeedsRoot   bool     `json:"needs_root,omitempty"`
	Disabled    bool     `json:"disabled,omitempty"`
}

// DefaultCLICatalog returns widely-used open-source Linux/Ubuntu developer CLIs.
// Entries not installed on the current machine are skipped immediately with zero network calls.
func DefaultCLICatalog() []CLIConfig {
	return []CLIConfig{
		{Bin: "bun", Name: "Bun", GitHub: "oven-sh/bun", UpdateCmd: "bun upgrade"},
		{Bin: "uv", Name: "uv", GitHub: "astral-sh/uv", UpdateCmd: "uv self update"},
		{Bin: "deno", Name: "Deno", GitHub: "denoland/deno", UpdateCmd: "deno upgrade"},
		{Bin: "claude", Name: "Claude Code", NPM: "@anthropic-ai/claude-code", UpdateCmd: "claude update"},
		{Bin: "ollama", Name: "Ollama", GitHub: "ollama/ollama", UpdateCmd: "curl -fsSL https://ollama.com/install.sh | sh"},
		{Bin: "mise", Name: "mise", GitHub: "jdx/mise", UpdateCmd: "mise self-update"},
		{Bin: "starship", Name: "Starship", GitHub: "starship/starship", UpdateCmd: "curl -sS https://starship.rs/install.sh | sh -s -- -y"},
		{Bin: "flyctl", Name: "flyctl", GitHub: "superfly/flyctl", UpdateCmd: "flyctl version upgrade"},
		{Bin: "gh", Name: "GitHub CLI", GitHub: "cli/cli"},
		{Bin: "lazygit", Name: "lazygit", GitHub: "jesseduffield/lazygit"},
		{Bin: "fzf", Name: "fzf", GitHub: "junegunn/fzf"},
	}
}

// CLIConfigPath returns ~/.config/updeck/clis.json (or UPDECK_CLIS_FILE override).
func CLIConfigPath(home string) string {
	if env := strings.TrimSpace(os.Getenv("UPDECK_CLIS_FILE")); env != "" {
		return env
	}
	return filepath.Join(config.ConfigDir(home), "clis.json")
}

// LoadUserCLIs reads user-defined CLI entries from path. Missing file returns empty slice.
func LoadUserCLIs(path string) ([]CLIConfig, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return ParseCLIConfigJSON(raw)
}

// ParseCLIConfigJSON validates and parses a clis.json array.
func ParseCLIConfigJSON(raw []byte) ([]CLIConfig, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, nil
	}
	var list []CLIConfig
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("JSON clis.json không hợp lệ: %w", err)
	}
	var out []CLIConfig
	for i, c := range list {
		c.Bin = strings.TrimSpace(c.Bin)
		if c.Bin == "" {
			return nil, fmt.Errorf("mục #%d trong clis.json thiếu trường \"bin\"", i+1)
		}
		c.Name = strings.TrimSpace(c.Name)
		c.GitHub = strings.TrimSpace(c.GitHub)
		c.NPM = strings.TrimSpace(c.NPM)
		c.PyPI = strings.TrimSpace(c.PyPI)
		c.CheckCmd = strings.TrimSpace(c.CheckCmd)
		c.UpdateCmd = strings.TrimSpace(c.UpdateCmd)
		c.RemoveCmd = strings.TrimSpace(c.RemoveCmd)
		out = append(out, c)
	}
	return out, nil
}

// SaveUserCLIs atomically writes user CLI entries to path as formatted JSON.
func SaveUserCLIs(path string, list []CLIConfig) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if list == nil {
		list = []CLIConfig{}
	}
	data, err := json.MarshalIndent(list, "", "  ")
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

// MergeCLIs combines built-in defaults with user entries (user overrides or disables by bin name).
func MergeCLIs(defaults, user []CLIConfig) []CLIConfig {
	byKey := make(map[string]CLIConfig, len(defaults)+len(user))
	var order []string
	for _, c := range defaults {
		k := strings.ToLower(strings.TrimSpace(c.Bin))
		if k == "" {
			continue
		}
		if _, seen := byKey[k]; !seen {
			order = append(order, k)
		}
		byKey[k] = c
	}
	for _, c := range user {
		k := strings.ToLower(strings.TrimSpace(c.Bin))
		if k == "" {
			continue
		}
		if _, seen := byKey[k]; !seen {
			order = append(order, k)
		}
		byKey[k] = c
	}
	out := make([]CLIConfig, 0, len(order))
	for _, k := range order {
		c := byKey[k]
		if !c.Disabled {
			out = append(out, c)
		}
	}
	return out
}

const CLIConfigTemplate = `[
  {
    "bin": "mycli",
    "name": "My CLI",
    "github": "owner/repo",
    "update": "mycli upgrade"
  }
]
`

const CLIConfigGuide = `CẤU TRÚC ~/.config/updeck/clis.json (mảng JSON các CLI tùy chỉnh):
• "bin" (bắt buộc): tên lệnh trong PATH (vd: "deno", "codegraph", "rtk").
• "name": tên hiển thị (mặc định dùng tên bin).
• Nguồn kiểm tra bản mới (chọn 1):
   - "github": "owner/repo" (GitHub Releases, không tốn API quota)
   - "npm": "@scope/pkg"  |  "pypi": "pkg"
   - "check_cmd": lệnh check riêng (vd: "cua-driver check-update", "omo update --dry-run")
   - (bỏ trống): hiện ở mục Thủ công nếu có "update"
• "update": lệnh cập nhật (vd: "deno upgrade", "cua-driver update --apply").
• "remove": lệnh gỡ cài đặt cho nút Xóa (bỏ trống: chỉ xóa file chạy).
  Ghi đè CLI mặc định phải chép đủ cả "github", "update"...; lệnh chạy quyền root
  dùng đường dẫn tuyệt đối (~ là /root) và cần "needs_root": true nếu không có "update".
• "disabled": true — tắt/ẩn một CLI trong danh sách mặc định (vd: rustup, bun, uv...).`

var (
	genericArrowRe = regexp.MustCompile(`v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?)\s*(?:->|→)\s*v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?)`)
	ghRepoURLRe    = regexp.MustCompile(`https?://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)`)
	subcmdLineRe   = regexp.MustCompile(`(?m)^\s*(?:\S+\s+)?(self-update|self\s+update|check-update|upgrade|update)\b`)
	subcmdListRe   = regexp.MustCompile(`(?i)subcommands?\s*:[^\n]*`)
)

// ParseGenericCheckOutput extracts (current, latest) from common CLI update-check outputs.
func ParseGenericCheckOutput(output, fallbackCur string) (cur, latest string) {
	if c, l := ParseCodegraphCheck(output); c != "" && l != "" && c != l {
		return c, l
	}
	if c, l := ParseCuaDriverCheck(output); c != "" || l != "" {
		if c == "" {
			c = fallbackCur
		}
		return c, l
	}
	if m := omoAvailRe.FindStringSubmatch(output); len(m) == 3 {
		return m[2], m[1]
	}
	if m := genericArrowRe.FindStringSubmatch(output); len(m) == 3 {
		return m[1], m[2]
	}
	low := strings.ToLower(output)
	if strings.Contains(low, "up to date") || strings.Contains(low, "up-to-date") || strings.Contains(low, "already latest") || strings.Contains(low, "latest version") {
		if fallbackCur != "" {
			return fallbackCur, fallbackCur
		}
		if v := firstSemver(output); v != "" {
			return v, v
		}
	}
	return fallbackCur, ""
}

// ParseHelpForCLIConfig inspects a binary's --help output to suggest a CLIConfig.
// Returns (cfg, true) only when an update command or GitHub repo is confidently detected.
func ParseHelpForCLIConfig(binName, helpText string) (CLIConfig, bool) {
	cfg := CLIConfig{Bin: binName, Name: binName}
	low := strings.ToLower(helpText)

	var hasSelfUpdate, hasSelfSpaceUpdate, hasCheckUpdate, hasUpgrade, hasUpdate bool

	// Check explicit subcommand listings ("Subcommands: a, b, update, check-update...")
	for _, m := range subcmdListRe.FindAllString(low, -1) {
		for _, tok := range strings.FieldsFunc(m, func(r rune) bool {
			return r == ',' || r == ' ' || r == '\t' || r == ':'
		}) {
			switch tok {
			case "self-update":
				hasSelfUpdate = true
			case "check-update":
				hasCheckUpdate = true
			case "upgrade":
				hasUpgrade = true
			case "update":
				hasUpdate = true
			}
		}
	}

	// Check indented command lines ("  update   Update foo...", "  foo update  ...")
	for _, m := range subcmdLineRe.FindAllStringSubmatch(helpText, -1) {
		cmd := strings.ToLower(strings.Join(strings.Fields(m[1]), " "))
		// Ensure line prefix is either whitespace or the binary name itself (avoid matching prose sentences).
		switch cmd {
		case "self-update":
			hasSelfUpdate = true
		case "self update":
			hasSelfSpaceUpdate = true
		case "check-update":
			hasCheckUpdate = true
		case "upgrade":
			hasUpgrade = true
		case "update":
			hasUpdate = true
		}
	}

	switch {
	case hasSelfUpdate:
		cfg.UpdateCmd = binName + " self-update"
	case hasSelfSpaceUpdate:
		cfg.UpdateCmd = binName + " self update"
	case hasUpdate && strings.Contains(low, "update --apply"):
		cfg.UpdateCmd = binName + " update --apply"
	case hasUpgrade:
		cfg.UpdateCmd = binName + " upgrade"
	case hasUpdate:
		cfg.UpdateCmd = binName + " update"
	}

	if hasCheckUpdate {
		cfg.CheckCmd = binName + " check-update"
	}

	if m := ghRepoURLRe.FindStringSubmatch(helpText); len(m) == 2 {
		repo := strings.TrimSuffix(strings.TrimRight(m[1], ".,;:)>]\"'"), ".git")
		parts := strings.Split(repo, "/")
		if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
			cfg.GitHub = repo
		}
	}

	if cfg.UpdateCmd == "" && cfg.GitHub == "" {
		return CLIConfig{}, false
	}
	return cfg, true
}

var discoverSkipBins = map[string]bool{
	"updeck": true, "ubuntu-updater": true,
	"uvx": true, "bunx": true, "rustup": true,
	"cargo": true, "rustc": true, "rustdoc": true, "rustfmt": true,
	"clippy-driver": true, "rust-analyzer": true, "rust-gdb": true,
	"rust-gdbgui": true, "rust-lldb": true, "rls": true,
	"cargo-fmt": true, "cargo-clippy": true, "cargo-miri": true,
	"python": true, "python3": true, "pip": true, "pip3": true,
	"node": true, "npm": true, "npx": true, "corepack": true,
}

func isELFExecutable(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(f, hdr); err != nil {
		return false
	}
	return bytes.Equal(hdr, []byte{0x7f, 'E', 'L', 'F'})
}

func isSafeCLITarget(fullPath, realPath string) bool {
	if isELFExecutable(realPath) {
		return true
	}
	// Also allow launcher symlinks pointing into versioned/installed CLI directories
	// (e.g. ~/.local/share/<app>/versions/..., ~/.<app>/versions/..., /opt/...).
	if realPath == fullPath {
		return false
	}
	if !strings.Contains(realPath, "/versions/") && !strings.Contains(realPath, "/.local/share/") && !strings.Contains(realPath, "/opt/") {
		return false
	}
	raw, err := os.ReadFile(realPath)
	if err != nil || len(raw) == 0 || len(raw) > 65536 {
		return false
	}
	return bytes.HasPrefix(raw, []byte("#!")) && bytes.Contains(raw, []byte("exec "))
}

func isManagedForeignPath(realPath string) bool {
	for _, seg := range []string{
		"/.local/share/pipx/",
		"/node_modules/",
		"/.bun/",
		"/.local/share/uv/python/",
		"/snap/",
		"/usr/bin/",
		"/usr/sbin/",
	} {
		if strings.Contains(realPath, seg) {
			return true
		}
	}
	return strings.HasPrefix(realPath, "/bin/") || strings.HasPrefix(realPath, "/sbin/")
}

// DiscoverLocalCLIs safely scans user binary directories for standalone ELF CLIs
// not yet in DefaultCLICatalog or existing user clis.json, probes `--help` with a
// short timeout, and returns newly discovered entries.
func DiscoverLocalCLIs(ctx context.Context, home string) ([]CLIConfig, error) {
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return nil, err
		}
	}

	known := make(map[string]bool)
	for _, c := range DefaultCLICatalog() {
		known[strings.ToLower(c.Bin)] = true
	}
	userPath := CLIConfigPath(home)
	existing, _ := LoadUserCLIs(userPath)
	for _, c := range existing {
		known[strings.ToLower(c.Bin)] = true
	}

	dirs := []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, "bin"),
		filepath.Join(home, ".cargo", "bin"),
		"/usr/local/bin",
	}

	type cand struct {
		name      string
		fullPath  string
		realPath  string
		exactName bool
	}
	var cands []cand
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, e := range entries {
			name := e.Name()
			low := strings.ToLower(name)
			if e.IsDir() || strings.HasPrefix(name, ".") || discoverSkipBins[low] || known[low] {
				continue
			}
			if strings.HasSuffix(low, ".sh") || strings.HasSuffix(low, ".py") || strings.HasSuffix(low, ".js") ||
				strings.HasSuffix(low, ".mjs") || strings.HasSuffix(low, ".ts") || strings.HasSuffix(low, ".bak") ||
				strings.HasSuffix(low, "~") {
				continue
			}
			full := filepath.Join(dir, name)
			info, err := os.Stat(full)
			if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
				continue
			}
			real, err := filepath.EvalSymlinks(full)
			if err != nil {
				real = full
			}
			if isManagedForeignPath(real) || !isSafeCLITarget(full, real) {
				continue
			}
			cands = append(cands, cand{
				name:      name,
				fullPath:  full,
				realPath:  real,
				exactName: filepath.Base(real) == name,
			})
		}
	}

	// Prefer canonical binary names over alias symlinks (e.g., cursor-agent over agent).
	sort.Slice(cands, func(i, j int) bool {
		if cands[i].exactName != cands[j].exactName {
			return cands[i].exactName
		}
		return cands[i].name < cands[j].name
	})

	seenReal := make(map[string]bool)
	seenName := make(map[string]bool)
	var unique []cand
	for _, c := range cands {
		low := strings.ToLower(c.name)
		if seenReal[c.realPath] || seenName[low] {
			continue
		}
		seenReal[c.realPath] = true
		seenName[low] = true
		unique = append(unique, c)
	}

	var (
		mu         sync.Mutex
		wg         sync.WaitGroup
		discovered []CLIConfig
		sem        = make(chan struct{}, 4)
	)
	for _, c := range unique {
		c := c
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			cfg, ok := probeLocalCLI(ctx, c.name, c.fullPath)
			if !ok {
				return
			}
			mu.Lock()
			discovered = append(discovered, cfg)
			mu.Unlock()
		}()
	}
	wg.Wait()

	sort.Slice(discovered, func(i, j int) bool {
		return strings.ToLower(discovered[i].Bin) < strings.ToLower(discovered[j].Bin)
	})
	return discovered, nil
}

func probeLocalCLI(ctx context.Context, binName, fullPath string) (CLIConfig, bool) {
	helpOut := runShortCmd(ctx, 1500*time.Millisecond, fullPath, "--help")
	if helpOut == "" {
		return CLIConfig{}, false
	}
	cfg, ok := ParseHelpForCLIConfig(binName, helpOut)
	if !ok {
		return CLIConfig{}, false
	}

	// Probe secondary help for check flags (`upgrade --check`, `update --dry-run`)
	if cfg.CheckCmd == "" && cfg.GitHub == "" {
		switch cfg.UpdateCmd {
		case binName + " upgrade":
			subHelp := runShortCmd(ctx, 1200*time.Millisecond, fullPath, "upgrade", "--help")
			if strings.Contains(subHelp, "--check") {
				cfg.CheckCmd = binName + " upgrade --check"
			}
		case binName + " update":
			subHelp := runShortCmd(ctx, 1200*time.Millisecond, fullPath, "update", "--help")
			if strings.Contains(subHelp, "--dry-run") {
				cfg.CheckCmd = binName + " update --dry-run"
			}
		}
	}
	return cfg, true
}

func runShortCmd(ctx context.Context, timeout time.Duration, name string, args ...string) string {
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(tctx, name, args...)
	cmd.Env = append(os.Environ(), "LC_ALL=C", "NO_COLOR=1")
	out, _ := cmd.CombinedOutput()
	return string(out)
}

// DiscoverAndSaveCLIs runs DiscoverLocalCLIs and appends new entries to ~/.config/updeck/clis.json.
func DiscoverAndSaveCLIs(ctx context.Context, home string) (added []CLIConfig, cfgPath string, err error) {
	cfgPath = CLIConfigPath(home)
	existing, err := LoadUserCLIs(cfgPath)
	if err != nil {
		return nil, cfgPath, err
	}
	found, err := DiscoverLocalCLIs(ctx, home)
	if err != nil {
		return nil, cfgPath, err
	}
	if len(found) == 0 {
		return nil, cfgPath, nil
	}
	seen := make(map[string]bool, len(existing))
	for _, c := range existing {
		seen[strings.ToLower(c.Bin)] = true
	}
	for _, c := range found {
		if !seen[strings.ToLower(c.Bin)] {
			existing = append(existing, c)
			added = append(added, c)
			seen[strings.ToLower(c.Bin)] = true
		}
	}
	if len(added) > 0 {
		if err := SaveUserCLIs(cfgPath, existing); err != nil {
			return nil, cfgPath, err
		}
	}
	return added, cfgPath, nil
}
