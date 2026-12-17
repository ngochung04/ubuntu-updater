package sources

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"ubuntu-updater/internal/model"
	"ubuntu-updater/internal/netutil"
	"ubuntu-updater/internal/priv"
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
				Meta:             map[string]string{"tool": "rustup"},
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
				Meta:             map[string]string{"tool": "rustup"},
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
	checks := []func(context.Context) []model.AppItem{
		s.checkRustup,
		s.checkCodegraph,
		s.checkCuaDriver,
		s.checkOmo,
		s.checkClaude,
		s.checkUV,
		s.checkBun,
		s.checkRTK,
		s.checkOllama,
		s.checkManualCLI("cursor-agent", "Cursor Agent", "cursor-agent update"),
		s.checkManualCLI("herdr", "Herdr", "herdr update"),
	}

	sem := make(chan struct{}, 4)
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		items []model.AppItem
	)
	for _, fn := range checks {
		fn := fn
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			res := fn(ctx)
			if len(res) > 0 {
				mu.Lock()
				items = append(items, res...)
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	return items, nil
}

func (s *CLIToolsSource) checkRustup(ctx context.Context) []model.AppItem {
	if _, err := exec.LookPath("rustup"); err != nil {
		return nil
	}
	out, _ := exec.CommandContext(ctx, "rustup", "check").CombinedOutput()
	return ParseRustupCheck(string(out))
}

func (s *CLIToolsSource) checkCodegraph(ctx context.Context) []model.AppItem {
	if _, err := exec.LookPath("codegraph"); err != nil {
		return nil
	}
	out, _ := exec.CommandContext(ctx, "codegraph", "upgrade", "--check").CombinedOutput()
	cur, latest := ParseCodegraphCheck(string(out))
	if cur == "" {
		vout, _ := exec.CommandContext(ctx, "codegraph", "--version").CombinedOutput()
		cur = firstSemver(string(vout))
	}
	return []model.AppItem{makeCLIItem("codegraph", "CodeGraph", cur, latest, "codegraph upgrade", false)}
}

func (s *CLIToolsSource) checkCuaDriver(ctx context.Context) []model.AppItem {
	if _, err := exec.LookPath("cua-driver"); err != nil {
		return nil
	}
	out, _ := exec.CommandContext(ctx, "cua-driver", "check-update").CombinedOutput()
	cur, latest := ParseCuaDriverCheck(string(out))
	if cur == "" {
		vout, _ := exec.CommandContext(ctx, "cua-driver", "--version").CombinedOutput()
		cur = firstSemver(string(vout))
	}
	return []model.AppItem{makeCLIItem("cua-driver", "cua-driver", cur, latest, "cua-driver update --apply", false)}
}

func (s *CLIToolsSource) checkOmo(ctx context.Context) []model.AppItem {
	if _, err := exec.LookPath("omo"); err != nil {
		return nil
	}
	vout, _ := exec.CommandContext(ctx, "omo", "--version").CombinedOutput()
	cur := firstSemver(string(vout))
	out, _ := exec.CommandContext(ctx, "omo", "update", "--dry-run").CombinedOutput()
	parsedCur, latest := ParseOmoDryRun(string(out), cur)
	if parsedCur != "" {
		cur = parsedCur
	}
	return []model.AppItem{makeCLIItem("omo", "omo", cur, latest, "omo update", false)}
}

func (s *CLIToolsSource) checkClaude(ctx context.Context) []model.AppItem {
	if _, err := exec.LookPath("claude"); err != nil {
		return nil
	}
	vout, _ := exec.CommandContext(ctx, "claude", "--version").CombinedOutput()
	cur := firstSemver(string(vout))
	latest, _ := netutil.FetchNPMLatest(ctx, s.httpClient, "@anthropic-ai/claude-code")
	return []model.AppItem{makeCLIItem("claude", "Claude Code", cur, latest, "claude update", false)}
}

func (s *CLIToolsSource) checkUV(ctx context.Context) []model.AppItem {
	if _, err := exec.LookPath("uv"); err != nil {
		return nil
	}
	vout, _ := exec.CommandContext(ctx, "uv", "--version").CombinedOutput()
	cur := firstSemver(string(vout))
	tag, _ := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, "astral-sh/uv")
	return []model.AppItem{makeCLIItem("uv", "uv", cur, model.NormalizeVersion(tag), "uv self update", false)}
}

func (s *CLIToolsSource) checkBun(ctx context.Context) []model.AppItem {
	if _, err := exec.LookPath("bun"); err != nil {
		return nil
	}
	vout, _ := exec.CommandContext(ctx, "bun", "--version").CombinedOutput()
	cur := firstSemver(string(vout))
	tag, _ := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, "oven-sh/bun")
	return []model.AppItem{makeCLIItem("bun", "Bun", cur, model.NormalizeVersion(tag), "bun upgrade", false)}
}

func (s *CLIToolsSource) checkRTK(ctx context.Context) []model.AppItem {
	binPath, err := exec.LookPath("rtk")
	if err != nil {
		return nil
	}
	vout, _ := exec.CommandContext(ctx, binPath, "--version").CombinedOutput()
	cur := firstSemver(string(vout))
	tag, _ := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, "rtk-ai/rtk")
	latest := model.NormalizeVersion(tag)
	it := makeCLIItem("rtk", "rtk", cur, latest, "Tải binary từ GitHub rtk-ai/rtk", false)
	it.Meta["bin_path"] = binPath
	it.Meta["tag"] = tag
	return []model.AppItem{it}
}

func (s *CLIToolsSource) checkOllama(ctx context.Context) []model.AppItem {
	binPath, err := exec.LookPath("ollama")
	if err != nil {
		return nil
	}
	vout, _ := exec.CommandContext(ctx, binPath, "--version").CombinedOutput()
	cur := ParseOllamaVersion(string(vout))
	tag, _ := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, "ollama/ollama")
	latest := model.NormalizeVersion(tag)
	needsRoot := !isWritableDir(filepath.Dir(binPath))
	it := makeCLIItem("ollama", "Ollama", cur, latest, "https://ollama.com/install.sh", needsRoot)
	if needsRoot {
		it.Meta["root_cmd"] = "curl -fsSL https://ollama.com/install.sh | sh"
	}
	return []model.AppItem{it}
}

func (s *CLIToolsSource) checkManualCLI(bin, label, updateCmd string) func(context.Context) []model.AppItem {
	return func(ctx context.Context) []model.AppItem {
		if _, err := exec.LookPath(bin); err != nil {
			return nil
		}
		vout, _ := exec.CommandContext(ctx, bin, "--version").CombinedOutput()
		cur := strings.TrimSpace(strings.Split(strings.TrimSpace(string(vout)), "\n")[0])
		return []model.AppItem{{
			ID:               "cli:" + bin,
			Name:             label,
			Group:            model.GroupCLI,
			Source:           "cli",
			InstalledVersion: cur,
			Status:           model.StatusManual,
			CanUpdate:        true,
			Detail:           "Chạy trực tiếp: " + updateCmd,
			Meta:             map[string]string{"tool": bin},
		}}
	}
}

func makeCLIItem(tool, label, cur, latest, detail string, needsRoot bool) model.AppItem {
	status := model.StatusUpToDate
	canUpdate := false
	if latest == "" {
		status = model.StatusUnknown
	} else if model.IsNewer(cur, latest) {
		status = model.StatusOutdated
		canUpdate = true
	}
	return model.AppItem{
		ID:               "cli:" + tool,
		Name:             label,
		Group:            model.GroupCLI,
		Source:           "cli",
		InstalledVersion: cur,
		LatestVersion:    latest,
		Status:           status,
		CanUpdate:        canUpdate,
		NeedsRoot:        needsRoot,
		Detail:           detail,
		Meta:             map[string]string{"tool": tool},
	}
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

func UpdateCLITool(ctx context.Context, client *http.Client, item model.AppItem, logFn model.LogFunc) error {
	switch item.Meta["tool"] {
	case "rustup":
		return priv.StreamExec(ctx, logFn, "", "", "rustup", "update")
	case "codegraph":
		return priv.StreamExec(ctx, logFn, "", "", "codegraph", "upgrade")
	case "cua-driver":
		return priv.StreamExec(ctx, logFn, "", "", "cua-driver", "update", "--apply")
	case "omo":
		return priv.StreamExec(ctx, logFn, "", "", "omo", "update")
	case "claude":
		return priv.StreamExec(ctx, logFn, "", "", "claude", "update")
	case "uv":
		return priv.StreamExec(ctx, logFn, "", "", "uv", "self", "update")
	case "bun":
		return priv.StreamExec(ctx, logFn, "", "", "bun", "upgrade")
	case "cursor-agent":
		return priv.StreamExec(ctx, logFn, "", "", "cursor-agent", "update")
	case "herdr":
		return priv.StreamExec(ctx, logFn, "", "", "herdr", "update")
	case "rtk":
		return updateRTKBinary(ctx, item, logFn)
	case "ollama":
		return priv.StreamExec(ctx, logFn, "", "", "bash", "-c", "curl -fsSL https://ollama.com/install.sh | sh")
	default:
		return fmt.Errorf("không rõ lệnh cập nhật cho %s", item.Name)
	}
}

func updateRTKBinary(ctx context.Context, item model.AppItem, logFn model.LogFunc) error {
	tag := item.Meta["tag"]
	binPath := item.Meta["bin_path"]
	if tag == "" || binPath == "" {
		return fmt.Errorf("thiếu tag hoặc đường dẫn rtk")
	}
	arch := "x86_64"
	if runtime.GOARCH == "arm64" {
		arch = "aarch64"
	}
	url := fmt.Sprintf("https://github.com/rtk-ai/rtk/releases/download/%s/rtk-%s-unknown-linux-musl.tar.gz", tag, arch)
	tmpDir, err := os.MkdirTemp("", "ubuntu-updater-rtk-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	tarPath := filepath.Join(tmpDir, "rtk.tar.gz")
	if logFn != nil {
		logFn("Đang tải " + url)
	}
	lastPct := -1
	if err := netutil.DownloadToFile(ctx, &http.Client{Timeout: 0}, url, tarPath, func(dl, total int64) {
		if logFn != nil && total > 0 {
			pct := int(dl * 100 / total)
			if pct > 100 {
				pct = 100
			}
			if pct != lastPct && (pct == 100 || pct-lastPct >= 2) {
				lastPct = pct
				logFn(fmt.Sprintf("PROGRESS:%d Đang tải rtk (%.1f / %.1f MB)", pct, float64(dl)/1048576, float64(total)/1048576))
			}
		}
	}); err != nil {
		return err
	}
	if err := priv.StreamExec(ctx, logFn, "", "", "tar", "-xzf", tarPath, "-C", tmpDir); err != nil {
		return err
	}
	newBin := filepath.Join(tmpDir, "rtk")
	if _, err := os.Stat(newBin); err != nil {
		return fmt.Errorf("không tìm thấy binary rtk sau khi giải nén")
	}
	if err := os.Chmod(newBin, 0o755); err != nil {
		return err
	}
	stage := binPath + ".new"
	if err := moveFile(newBin, stage); err != nil {
		return err
	}
	if err := os.Chmod(stage, 0o755); err != nil {
		_ = os.Remove(stage)
		return err
	}
	return os.Rename(stage, binPath)
}

func moveFile(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return err
	}
	return os.WriteFile(dst, data, 0o755)
}
