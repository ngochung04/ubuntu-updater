package sources

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"ubuntu-updater/internal/model"
	"ubuntu-updater/internal/priv"
)

type APTSource struct{}

func NewAPTSource() *APTSource { return &APTSource{} }
func (s *APTSource) Name() string { return "apt" }

type aptUpgrade struct {
	Pkg       string
	Latest    string
	Installed string
}

var (
	aptUpgradableRe = regexp.MustCompile(`^([^/\s]+)/\S+\s+(\S+)\s+\S+\s+\[upgradable from:\s+([^\]]+)\]`)
	aptLocalPkgRe   = regexp.MustCompile(`^([^/\s]+)/\S+\s+\S+\s+\S+\s+\[installed,local\]`)
	aptUpgradedRe   = regexp.MustCompile(`^(\d+)\s+upgraded,\s+(\d+)\s+newly installed`)
	aptNeedToGetRe  = regexp.MustCompile(`(?i)Need to get\s+(?:[0-9.,]+\s*[kMG]?B/)?([0-9.,]+)\s*([kMG]?B)`)
	aptGetLineRe    = regexp.MustCompile(`^Get:\d+\s+\S+\s+\S+\s+(\S+)\s+\S+\s+\S+\s+\[([0-9.,]+\s*[kMG]?B)\]`)
)

// APTCacheTime returns the mtime of the APT cache file if available.
func APTCacheTime() *time.Time {
	for _, p := range []string{"/var/cache/apt/pkgcache.bin", "/var/lib/apt/periodic/update-success-stamp"} {
		if info, err := os.Stat(p); err == nil {
			t := info.ModTime()
			return &t
		}
	}
	return nil
}

func ParseAptUpgradable(output string) []aptUpgrade {
	var out []aptUpgrade
	for _, line := range strings.Split(output, "\n") {
		m := aptUpgradableRe.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) == 4 {
			out = append(out, aptUpgrade{
				Pkg:       m[1],
				Latest:    m[2],
				Installed: m[3],
			})
		}
	}
	return out
}

func (s *APTSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	if _, err := exec.LookPath("apt"); err != nil {
		return nil, nil
	}

	hasSafeApt := priv.HasSafeApt()
	desktopPkgs := collectDesktopAPTPackages(ctx)
	localPkgs := collectLocalDebPackageSet(ctx)

	cmd := exec.CommandContext(ctx, "apt", "list", "--upgradable")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	rawUp, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("apt list --upgradable: %w", err)
	}
	upgrades := ParseAptUpgradable(string(rawUp))
	upgradeMap := make(map[string]aptUpgrade, len(upgrades))

	var (
		items       []model.AppItem
		systemNames []string
	)

	for _, u := range upgrades {
		upgradeMap[u.Pkg] = u
		if isPrimaryAppPackage(u.Pkg, desktopPkgs) {
			denied := hasSafeApt && priv.IsSafeAptDenied(u.Pkg)
			detail := "Kho APT"
			if denied {
				detail = "Bị safe-apt chặn cài lẻ (dùng Gói hệ thống Ubuntu)"
			}
			items = append(items, model.AppItem{
				ID:               "apt:" + u.Pkg,
				Name:             u.Pkg,
				Group:            model.GroupSystem,
				Source:           "apt",
				InstalledVersion: u.Installed,
				LatestVersion:    u.Latest,
				Status:           model.StatusOutdated,
				CanUpdate:        !denied,
				NeedsRoot:        true,
				BlockedBySafeApt: denied,
				Detail:           detail,
				Meta:             map[string]string{"pkg": u.Pkg},
			})
		} else {
			systemNames = append(systemNames, u.Pkg)
		}
	}

	if len(systemNames) > 0 {
		sort.Strings(systemNames)
		preview := systemNames
		if len(preview) > 5 {
			preview = preview[:5]
		}
		detail := strings.Join(preview, ", ")
		if len(systemNames) > 5 {
			detail += fmt.Sprintf(" và %d gói khác", len(systemNames)-5)
		}
		items = append(items, model.AppItem{
			ID:               "apt:system-bundle",
			Name:             fmt.Sprintf("Gói hệ thống Ubuntu (%d gói)", len(systemNames)),
			Group:            model.GroupSystem,
			Source:           "apt",
			InstalledVersion: fmt.Sprintf("%d gói", len(systemNames)),
			LatestVersion:    "bản mới",
			Status:           model.StatusOutdated,
			CanUpdate:        true,
			NeedsRoot:        true,
			Detail:           detail,
			Meta:             map[string]string{"pkg": "system-bundle"},
		})
	}

	// Include up-to-date manually-installed desktop/third-party APT apps for the "Tất cả" tab.
	installedVers := queryInstalledDesktopVersions(ctx, desktopPkgs, localPkgs)
	for pkg, ver := range installedVers {
		if _, hasUp := upgradeMap[pkg]; hasUp {
			continue
		}
		items = append(items, model.AppItem{
			ID:               "apt:" + pkg,
			Name:             pkg,
			Group:            model.GroupSystem,
			Source:           "apt",
			InstalledVersion: ver,
			LatestVersion:    ver,
			Status:           model.StatusUpToDate,
			CanUpdate:        false,
			NeedsRoot:        true,
			Detail:           "Kho APT",
			Meta:             map[string]string{"pkg": pkg},
		})
	}

	return items, nil
}

func isPrimaryAppPackage(pkg string, desktopPkgs map[string]bool) bool {
	if desktopPkgs[pkg] {
		return true
	}
	for _, known := range []string{
		"google-chrome-stable", "microsoft-edge-stable", "code", "cursor",
		"claude-desktop", "termius-app", "docker-ce", "docker-ce-cli",
		"docker-compose-plugin", "flameshot", "diodon", "ibus-bamboo", "glab",
	} {
		if pkg == known {
			return true
		}
	}
	return false
}

func collectDesktopAPTPackages(ctx context.Context) map[string]bool {
	res := make(map[string]bool)
	matches, err := filepath.Glob("/usr/share/applications/*.desktop")
	if err != nil || len(matches) == 0 {
		return res
	}
	args := append([]string{"-S"}, matches...)
	out, _ := exec.CommandContext(ctx, "dpkg-query", args...).Output()
	for _, line := range strings.Split(string(out), "\n") {
		if idx := strings.Index(line, ":"); idx > 0 {
			for _, pkg := range strings.Split(line[:idx], ",") {
				pkg = strings.TrimSpace(pkg)
				if pkg != "" {
					res[pkg] = true
				}
			}
		}
	}
	return res
}

func collectLocalDebPackageSet(ctx context.Context) map[string]bool {
	res := make(map[string]bool)
	cmd := exec.CommandContext(ctx, "apt", "list", "--installed")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return res
	}
	for _, line := range strings.Split(string(out), "\n") {
		if m := aptLocalPkgRe.FindStringSubmatch(strings.TrimSpace(line)); len(m) == 2 {
			res[m[1]] = true
		}
	}
	return res
}

func queryInstalledDesktopVersions(ctx context.Context, desktopPkgs, localPkgs map[string]bool) map[string]string {
	out := make(map[string]string)
	manualRaw, err := exec.CommandContext(ctx, "apt-mark", "showmanual").Output()
	if err != nil {
		return out
	}
	var targets []string
	for _, line := range strings.Split(string(manualRaw), "\n") {
		pkg := strings.TrimSpace(line)
		if pkg == "" || localPkgs[pkg] {
			continue
		}
		if isPrimaryAppPackage(pkg, desktopPkgs) {
			targets = append(targets, pkg)
		}
	}
	if len(targets) == 0 {
		return out
	}
	args := append([]string{"-W", "-f=${Package}\t${Version}\n"}, targets...)
	verRaw, _ := exec.CommandContext(ctx, "dpkg-query", args...).Output()
	for _, line := range strings.Split(string(verRaw), "\n") {
		parts := strings.SplitN(line, "\t", 2)
		if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
			out[parts[0]] = parts[1]
		}
	}
	return out
}

// aptProgressTracker wraps an APT log callback to emit structured PROGRESS:<0-100>
// lines during long non-TTY apt-get downloads and dpkg install phases.
type aptProgressTracker struct {
	logFn       model.LogFunc
	archivesDir string
	initialDebs map[string]bool

	mu          sync.Mutex
	totalPkgs   int
	totalBytes  int64
	gotBytes    int64
	downloading bool
	installStep int
	lastPct     int
	sawActivity bool
	stopCh      chan struct{}
	stopOnce    sync.Once
}

func newAPTProgressTracker(logFn model.LogFunc, archivesDir string) *aptProgressTracker {
	if archivesDir == "" {
		archivesDir = "/var/cache/apt/archives"
	}
	initDebs := make(map[string]bool)
	if entries, err := os.ReadDir(archivesDir); err == nil {
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".deb") {
				initDebs[e.Name()] = true
			}
		}
	}
	return &aptProgressTracker{
		logFn:       logFn,
		archivesDir: archivesDir,
		initialDebs: initDebs,
		lastPct:     -1,
		stopCh:      make(chan struct{}),
	}
}

func parseAPTSizeBytes(numStr, unit string) int64 {
	v, err := strconv.ParseFloat(strings.ReplaceAll(numStr, ",", "."), 64)
	if err != nil || v <= 0 {
		return 0
	}
	switch strings.ToUpper(unit) {
	case "GB":
		return int64(v * 1000 * 1000 * 1000)
	case "MB":
		return int64(v * 1000 * 1000)
	case "KB":
		return int64(v * 1000)
	default:
		return int64(v)
	}
}

func formatMB(b int64) string {
	return fmt.Sprintf("%.1f MB", float64(b)/1_000_000.0)
}

func (t *aptProgressTracker) emitLocked(pct int, msg string) {
	if t.logFn == nil {
		return
	}
	if pct < t.lastPct {
		pct = t.lastPct
	}
	if pct > 100 {
		pct = 100
	}
	t.lastPct = pct
	t.sawActivity = true
	t.logFn(fmt.Sprintf("PROGRESS:%d %s", pct, msg))
}

func (t *aptProgressTracker) startPollerLocked() {
	if t.downloading {
		return
	}
	t.downloading = true
	go func() {
		ticker := time.NewTicker(1 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-t.stopCh:
				return
			case <-ticker.C:
				t.pollArchives()
			}
		}
	}()
}

func (t *aptProgressTracker) pollArchives() {
	entries, err := os.ReadDir(t.archivesDir)
	if err != nil {
		return
	}
	var added int64
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".deb") || t.initialDebs[e.Name()] {
			continue
		}
		if info, ierr := e.Info(); ierr == nil {
			added += info.Size()
		}
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	if !t.downloading || t.totalBytes <= 0 || added <= t.gotBytes {
		return
	}
	t.gotBytes = added
	if added > t.totalBytes {
		added = t.totalBytes
	}
	pct := 2 + int(added*72/t.totalBytes)
	if pct > 74 {
		pct = 74
	}
	t.emitLocked(pct, fmt.Sprintf("Đang tải gói APT (%s / %s)...", formatMB(added), formatMB(t.totalBytes)))
}

func (t *aptProgressTracker) Log(line string) {
	if t.logFn != nil {
		t.logFn(line)
	}
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	if m := aptUpgradedRe.FindStringSubmatch(trimmed); len(m) == 3 {
		u, _ := strconv.Atoi(m[1])
		n, _ := strconv.Atoi(m[2])
		if u+n > 0 {
			t.totalPkgs = u + n
		}
		return
	}
	if m := aptNeedToGetRe.FindStringSubmatch(trimmed); len(m) == 3 {
		t.totalBytes = parseAPTSizeBytes(m[1], m[2])
		if t.totalBytes > 0 {
			t.emitLocked(2, fmt.Sprintf("Đang tải gói APT (%s)...", formatMB(t.totalBytes)))
			t.startPollerLocked()
		}
		return
	}
	if m := aptGetLineRe.FindStringSubmatch(trimmed); len(m) == 3 {
		pct := t.lastPct
		if pct < 4 {
			pct = 4
		}
		msg := fmt.Sprintf("Đang tải %s (%s)...", m[1], m[2])
		if t.totalBytes > 0 {
			msg = fmt.Sprintf("Đang tải %s (%s · tổng %s)...", m[1], m[2], formatMB(t.totalBytes))
		}
		t.emitLocked(pct, msg)
		t.startPollerLocked()
		return
	}
	if strings.HasPrefix(trimmed, "Fetched ") {
		t.downloading = false
		t.emitLocked(75, "Đã tải xong gói APT — đang cài đặt...")
		return
	}
	if strings.HasPrefix(trimmed, "Unpacking ") {
		t.downloading = false
		t.installStep++
		if fs := strings.Fields(strings.TrimPrefix(trimmed, "Unpacking ")); len(fs) > 0 {
			t.emitLocked(t.installPctLocked(), fmt.Sprintf("Đang giải nén %s...", fs[0]))
		}
		return
	}
	if strings.HasPrefix(trimmed, "Setting up ") {
		t.downloading = false
		t.installStep++
		if fs := strings.Fields(strings.TrimPrefix(trimmed, "Setting up ")); len(fs) > 0 {
			t.emitLocked(t.installPctLocked(), fmt.Sprintf("Đang cấu hình %s...", fs[0]))
		}
		return
	}
	if strings.HasPrefix(trimmed, "Processing triggers") {
		t.downloading = false
		t.emitLocked(98, "Đang hoàn tất cấu hình hệ thống...")
	}
}

func (t *aptProgressTracker) installPctLocked() int {
	steps := t.totalPkgs * 2
	if steps < 2 {
		steps = 2
	}
	pct := 75 + (t.installStep*22)/steps
	if pct > 97 {
		pct = 97
	}
	return pct
}

func (t *aptProgressTracker) Finish(err error) {
	t.Stop()
	t.mu.Lock()
	defer t.mu.Unlock()
	if err == nil && t.sawActivity {
		t.emitLocked(100, "Hoàn tất cập nhật APT")
	}
}

func (t *aptProgressTracker) Stop() {
	t.mu.Lock()
	t.downloading = false
	t.mu.Unlock()
	t.stopOnce.Do(func() { close(t.stopCh) })
}
