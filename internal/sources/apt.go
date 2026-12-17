package sources

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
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
