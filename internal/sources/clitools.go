package sources

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"updeck/internal/model"
	"updeck/internal/netutil"
	"updeck/internal/priv"
)

type CLIToolsSource struct {
	home       string
	httpClient *http.Client
	noRedirect *http.Client
}

func NewCLIToolsSource(home string, hc, nrc *http.Client) *CLIToolsSource {
	return &CLIToolsSource{home: home, httpClient: hc, noRedirect: nrc}
}

func (s *CLIToolsSource) Name() string { return "cli" }

var (
	semverRe        = regexp.MustCompile(`v?(\d+\.\d+\.\d+(?:-[0-9A-Za-z.]+)?)`)
	rustupUpdateRe  = regexp.MustCompile(`^(\S+)\s+-\s+update available\s*:\s*([0-9.]+).*?->\s*([0-9.]+)`)
	rustupUpToDate  = regexp.MustCompile(`^(\S+)\s+-\s+Up to date\s*:\s*([0-9.]+)`)
	codegraphLineRe = regexp.MustCompile(`(?i)current\s+v?([0-9.]+)\s+latest\s+v?([0-9.]+)`)
	cuaCurrentRe    = regexp.MustCompile(`(?i)Current:\s*v?([0-9.]+)`)
	cuaLatestRe     = regexp.MustCompile(`(?i)Latest:\s*v?([0-9.]+)`)
	omoAvailRe      = regexp.MustCompile(`(?i)omo\s+v?([0-9.]+)\s+is available\s*\(running\s+v?([0-9.]+)\)`)
	ollamaVerRe     = regexp.MustCompile(`(?i)version is\s+v?([0-9]+\.[0-9]+\.[0-9]+)`)
)

func ParseRustupCheck(output string) []model.AppItem {
	var items []model.AppItem
	for _, line := range strings.Split(output, "\n") {
		line = strings.TrimSpace(line)
		if m := rustupUpdateRe.FindStringSubmatch(line); len(m) == 4 {
			name := "rustup"
			if m[1] != "rustup" {
				name = "rust (" + strings.Split(m[1], "-")[0] + ")"
			}
			items = append(items, model.AppItem{
				ID:               "cli:rustup:" + m[1],
				Name:             name,
				Group:            model.GroupCLI,
				Source:           "cli",
				InstalledVersion: m[2],
				LatestVersion:    m[3],
				Status:           model.StatusOutdated,
				CanUpdate:        true,
				Detail:           "rustup update",
				Meta:             map[string]string{"tool": "rustup", "update_cmd": "rustup update"},
			})
		} else if m := rustupUpToDate.FindStringSubmatch(line); len(m) == 3 {
			name := "rustup"
			if m[1] != "rustup" {
				name = "rust (" + strings.Split(m[1], "-")[0] + ")"
			}
			items = append(items, model.AppItem{
				ID:               "cli:rustup:" + m[1],
				Name:             name,
				Group:            model.GroupCLI,
				Source:           "cli",
				InstalledVersion: m[2],
				LatestVersion:    m[2],
				Status:           model.StatusUpToDate,
				Detail:           "rustup",
				Meta:             map[string]string{"tool": "rustup", "update_cmd": "rustup update"},
			})
		}
	}
	return items
}

func ParseCodegraphCheck(output string) (cur, latest string) {
	if m := codegraphLineRe.FindStringSubmatch(output); len(m) == 3 {
		return m[1], m[2]
	}
	if m := semverRe.FindStringSubmatch(output); len(m) == 2 {
		return m[1], m[1]
	}
	return "", ""
}

func ParseCuaDriverCheck(output string) (cur, latest string) {
	if m := cuaCurrentRe.FindStringSubmatch(output); len(m) == 2 {
		cur = m[1]
	}
	if m := cuaLatestRe.FindStringSubmatch(output); len(m) == 2 {
		latest = m[1]
	}
	return cur, latest
}

func ParseOmoDryRun(output, fallbackCur string) (cur, latest string) {
	if m := omoAvailRe.FindStringSubmatch(output); len(m) == 3 {
		return m[2], m[1]
	}
	return fallbackCur, fallbackCur
}

func ParseOllamaVersion(output string) string {
	if m := ollamaVerRe.FindStringSubmatch(output); len(m) == 2 {
		return m[1]
	}
	if m := semverRe.FindStringSubmatch(output); len(m) == 2 {
		return m[1]
	}
	return ""
}

func firstSemver(s string) string {
	if m := semverRe.FindStringSubmatch(s); len(m) == 2 {
		return m[1]
	}
	return strings.TrimSpace(strings.Split(strings.TrimSpace(s), "\n")[0])
}

func (s *CLIToolsSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	userCLIs, cfgErr := LoadUserCLIs(CLIConfigPath(s.home))
	userBins := make(map[string]bool, len(userCLIs))
	rustupDisabled := false
	for _, c := range userCLIs {
		low := strings.ToLower(c.Bin)
		userBins[low] = true
		if low == "rustup" && c.Disabled {
			rustupDisabled = true
		}
	}

	merged := MergeCLIs(DefaultCLICatalog(), userCLIs)

	sem := make(chan struct{}, 4)
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		items []model.AppItem
	)

	if !rustupDisabled {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if res := s.checkRustup(ctx); len(res) > 0 {
				mu.Lock()
				items = append(items, res...)
				mu.Unlock()
			}
		}()
	}

	for _, cfg := range merged {
		cfg := cfg
		if strings.EqualFold(cfg.Bin, "rustup") {
			continue
		}
		isUserEntry := userBins[strings.ToLower(cfg.Bin)]
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if it, ok := s.checkConfiguredCLI(ctx, cfg, isUserEntry); ok {
				mu.Lock()
				items = append(items, it)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return items, cfgErr
}

func (s *CLIToolsSource) checkRustup(ctx context.Context) []model.AppItem {
	if _, err := exec.LookPath("rustup"); err != nil {
		return nil
	}
	out, _ := exec.CommandContext(ctx, "rustup", "check").CombinedOutput()
	return ParseRustupCheck(string(out))
}

func (s *CLIToolsSource) checkConfiguredCLI(ctx context.Context, cfg CLIConfig, isUserEntry bool) (model.AppItem, bool) {
	binPath, err := exec.LookPath(cfg.Bin)
	if err != nil {
		return model.AppItem{}, false
	}
	realPath := binPath
	if resolved, rerr := filepath.EvalSymlinks(binPath); rerr == nil {
		realPath = resolved
	}
	// For built-in catalog entries, avoid duplicating binaries managed by APT/Snap.
	if !isUserEntry && (strings.HasPrefix(realPath, "/snap/") || (strings.HasPrefix(realPath, "/usr/bin/") && isDpkgOwned(ctx, realPath))) {
		return model.AppItem{}, false
	}

	label := cfg.Name
	if label == "" {
		label = cfg.Bin
	}

	verArgs := cfg.VersionArgs
	if len(verArgs) == 0 {
		verArgs = []string{"--version"}
	}
	vout, _ := exec.CommandContext(ctx, binPath, verArgs...).CombinedOutput()
	cur := firstSemver(string(vout))
	if strings.EqualFold(cfg.Bin, "ollama") {
		if ov := ParseOllamaVersion(string(vout)); ov != "" {
			cur = ov
		}
	}

	var latest string
	hasCheckSource := cfg.CheckCmd != "" || cfg.GitHub != "" || cfg.NPM != "" || cfg.PyPI != ""

	switch {
	case cfg.CheckCmd != "":
		cout, _ := runShellOutput(ctx, cfg.CheckCmd)
		parsedCur, parsedLat := ParseGenericCheckOutput(string(cout), cur)
		if parsedCur != "" {
			cur = parsedCur
		}
		latest = parsedLat
	case cfg.GitHub != "":
		tag, _ := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, cfg.GitHub)
		latest = model.NormalizeVersion(tag)
	case cfg.NPM != "":
		latest, _ = netutil.FetchNPMLatest(ctx, s.httpClient, cfg.NPM)
	case cfg.PyPI != "":
		latest, _ = netutil.FetchPyPILatest(ctx, s.httpClient, cfg.PyPI)
	}

	needsRoot := cfg.NeedsRoot
	if !needsRoot && cfg.UpdateCmd != "" && !isWritableDir(filepath.Dir(realPath)) {
		needsRoot = true
	}

	detail := cfg.UpdateCmd
	if detail == "" && cfg.GitHub != "" {
		detail = "GitHub " + cfg.GitHub
	}

	var (
		status    = model.StatusUpToDate
		canUpdate = false
		actionURL = ""
	)
	if !hasCheckSource {
		if cfg.UpdateCmd != "" {
			status = model.StatusManual
			canUpdate = true
			detail = "Chạy trực tiếp: " + cfg.UpdateCmd
		} else {
			status = model.StatusLocal
		}
	} else if latest == "" {
		status = model.StatusUnknown
	} else if model.IsNewer(cur, latest) {
		status = model.StatusOutdated
		if cfg.UpdateCmd != "" {
			canUpdate = true
		} else if cfg.GitHub != "" {
			actionURL = fmt.Sprintf("https://github.com/%s/releases/latest", cfg.GitHub)
		}
	}

	meta := map[string]string{
		"tool":       cfg.Bin,
		"bin_path":   binPath,
		"update_cmd": cfg.UpdateCmd,
		"remove_cmd": cfg.RemoveCmd,
	}
	if needsRoot && cfg.UpdateCmd != "" {
		meta["root_cmd"] = cfg.UpdateCmd
	}

	return model.AppItem{
		ID:               "cli:" + strings.ToLower(cfg.Bin),
		Name:             label,
		Group:            model.GroupCLI,
		Source:           "cli",
		InstalledVersion: cur,
		LatestVersion:    latest,
		Status:           status,
		CanUpdate:        canUpdate,
		NeedsRoot:        needsRoot,
		Detail:           detail,
		ActionURL:        actionURL,
		Meta:             meta,
	}, true
}

func isDpkgOwned(ctx context.Context, path string) bool {
	if _, err := exec.LookPath("dpkg-query"); err != nil {
		return false
	}
	return exec.CommandContext(ctx, "dpkg-query", "-S", path).Run() == nil
}

func isWritableDir(dir string) bool {
	f, err := os.CreateTemp(dir, ".upman-w-*")
	if err != nil {
		return false
	}
	name := f.Name()
	_ = f.Close()
	_ = os.Remove(name)
	return true
}

func needsShell(cmd string) bool {
	return strings.ContainsAny(cmd, "|&;<>()$`\"'~*?")
}

func runShellOutput(ctx context.Context, cmdStr string) ([]byte, error) {
	if needsShell(cmdStr) {
		return exec.CommandContext(ctx, "bash", "-c", cmdStr).CombinedOutput()
	}
	fields := strings.Fields(cmdStr)
	if len(fields) == 0 {
		return nil, fmt.Errorf("lệnh rỗng")
	}
	return exec.CommandContext(ctx, fields[0], fields[1:]...).CombinedOutput()
}

func UpdateCLITool(ctx context.Context, _ *http.Client, item model.AppItem, logFn model.LogFunc) error {
	cmdStr := strings.TrimSpace(item.Meta["update_cmd"])
	if cmdStr == "" {
		return fmt.Errorf("không rõ lệnh cập nhật cho %s", item.Name)
	}
	if needsShell(cmdStr) {
		return priv.StreamExec(ctx, logFn, "", "", "bash", "-c", cmdStr)
	}
	fields := strings.Fields(cmdStr)
	if len(fields) == 0 {
		return fmt.Errorf("lệnh cập nhật rỗng cho %s", item.Name)
	}
	return priv.StreamExec(ctx, logFn, "", "", fields[0], fields[1:]...)
}
