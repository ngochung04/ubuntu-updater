package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"ubuntu-updater/internal/model"
	"ubuntu-updater/internal/netutil"
	"ubuntu-updater/internal/priv"
)

const antigravityDownloadPage = "https://antigravity.google/download"

var (
	agHubRe = regexp.MustCompile(`antigravity-hub/([0-9.]+-[0-9]+)`)
	agIdeRe = regexp.MustCompile(`antigravity/stable/([0-9.]+-[0-9]+)`)
)

type AntigravitySource struct {
	home   string
	client *http.Client
}

func NewAntigravitySource(home string, client *http.Client) *AntigravitySource {
	return &AntigravitySource{home: home, client: client}
}

func (s *AntigravitySource) Name() string { return "antigravity" }

func ParseAntigravityDownloadPage(html string) (appLatest, ideLatest string, err error) {
	if m := agHubRe.FindStringSubmatch(html); len(m) == 2 {
		appLatest = m[1]
	}
	if m := agIdeRe.FindStringSubmatch(html); len(m) == 2 {
		ideLatest = m[1]
	}
	if appLatest == "" || ideLatest == "" {
		return "", "", fmt.Errorf("không đọc được phiên bản Antigravity từ trang download")
	}
	return appLatest, ideLatest, nil
}

func antigravityArch() string {
	switch runtime.GOARCH {
	case "arm64":
		return "linux-arm"
	default:
		return "linux-x64"
	}
}

func (s *AntigravitySource) Scan(ctx context.Context) ([]model.AppItem, error) {
	arch := antigravityArch()
	products := []struct {
		id    string
		label string
		dir   string
		bin   string
	}{
		{"antigravity:app", "Antigravity", "Antigravity", "antigravity"},
		{"antigravity:ide", "Antigravity IDE", "Antigravity-IDE", "antigravity-ide"},
	}

	type resolved struct {
		dest    string
		binLink string
		cur     string
		pkgMgmt bool
		found   bool
	}

	foundAny := false
	resolvedList := make([]resolved, len(products))
	for i, p := range products {
		dest, binLink, pkgMgmt, found := s.resolveProduct(p.dir, p.bin)
		cur := ""
		if found {
			foundAny = true
			cur = readAntigravityInstalledVersion(dest)
		}
		resolvedList[i] = resolved{dest: dest, binLink: binLink, cur: cur, pkgMgmt: pkgMgmt, found: found}
	}
	if !foundAny {
		return nil, nil
	}

	html, err := netutil.FetchText(ctx, s.client, antigravityDownloadPage)
	if err != nil {
		return nil, err
	}
	appLatest, ideLatest, err := ParseAntigravityDownloadPage(html)
	if err != nil {
		return nil, err
	}
	latests := []string{appLatest, ideLatest}
	urls := []string{
		fmt.Sprintf("https://storage.googleapis.com/antigravity-public/antigravity-hub/%s/%s/Antigravity.tar.gz", appLatest, arch),
		fmt.Sprintf("https://edgedl.me.gvt1.com/edgedl/release2/j0qc3/antigravity/stable/%s/%s/Antigravity%%20IDE.tar.gz", ideLatest, arch),
	}

	var items []model.AppItem
	for i, p := range products {
		r := resolvedList[i]
		if !r.found {
			continue
		}
		latest := latests[i]
		status := model.StatusUpToDate
		canUpdate := false
		detail := r.dest
		if r.pkgMgmt {
			detail = fmt.Sprintf("Gói hệ thống (%s) — cập nhật bằng APT", r.dest)
		} else if model.IsNewerBase(r.cur, latest) {
			status = model.StatusOutdated
			canUpdate = true
		}
		items = append(items, model.AppItem{
			ID:               p.id,
			Name:             p.label,
			Group:            model.GroupManualDeb,
			Source:           "antigravity",
			InstalledVersion: r.cur,
			LatestVersion:    latest,
			Status:           status,
			CanUpdate:        canUpdate,
			NeedsRoot:        false,
			Detail:           detail,
			Meta: map[string]string{
				"dir_name": p.dir,
				"bin":      p.bin,
				"dest":     r.dest,
				"bin_link": r.binLink,
				"url":      urls[i],
				"latest":   latest,
			},
		})
	}
	return items, nil
}

func readAntigravityInstalledVersion(dir string) string {
	if raw, err := os.ReadFile(filepath.Join(dir, ".installed-version")); err == nil {
		if v := strings.TrimSpace(string(raw)); v != "" {
			return v
		}
	}
	if raw, err := os.ReadFile(filepath.Join(dir, "resources", "app", "product.json")); err == nil {
		var p struct {
			IDEVersion string `json:"ideVersion"`
			Version    string `json:"version"`
		}
		if json.Unmarshal(raw, &p) == nil {
			if p.IDEVersion != "" {
				return p.IDEVersion
			}
			if p.Version != "" {
				return p.Version
			}
		}
	}
	return ""
}

func IsSafeAntigravityDir(dir, bin, home string) bool {
	if dir == "" {
		return false
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}
	real = filepath.Clean(real)
	forbidden := map[string]bool{
		"/": true, "/bin": true, "/sbin": true, "/usr": true, "/usr/bin": true,
		"/usr/sbin": true, "/usr/local": true, "/usr/local/bin": true, "/opt": true,
		filepath.Clean(home):                             true,
		filepath.Clean(filepath.Join(home, "bin")):       true,
		filepath.Clean(filepath.Join(home, ".local")):    true,
		filepath.Clean(filepath.Join(home, ".local/bin")): true,
		filepath.Clean(filepath.Join(home, "Applications")): true,
	}
	if forbidden[real] {
		return false
	}
	binPath := filepath.Join(real, bin)
	info, err := os.Lstat(binPath)
	if err != nil || info.Mode()&os.ModeSymlink != 0 || info.Mode()&0o111 == 0 {
		return false
	}
	if _, err := os.Stat(filepath.Join(real, "resources")); err == nil {
		return true
	}
	if _, err := os.Stat(filepath.Join(real, ".installed-version")); err == nil {
		return true
	}
	return false
}

func (s *AntigravitySource) resolveProduct(name, bin string) (dest, binLink string, pkgManaged, found bool) {
	binLink = filepath.Join(s.home, ".local", "bin", bin)
	var detected string

	// 1. Check PATH binary or wrapper script.
	if cmdPath, err := exec.LookPath(bin); err == nil {
		if d := detectAntigravityFromPathOrWrapper(cmdPath, bin, s.home); d != "" {
			detected = d
			binLink = cmdPath
		}
	}
	// 2. Check common user/system folders.
	if detected == "" {
		bases := []string{
			filepath.Join(s.home, "Applications"),
			filepath.Join(s.home, ".local", "opt"),
			filepath.Join(s.home, ".local", "share"),
			filepath.Join(s.home, "opt"),
			filepath.Join(s.home, "Apps"),
			"/opt",
		}
		subs := []string{name, bin}
		if name == "Antigravity-IDE" {
			subs = append(subs, "Antigravity IDE")
		}
		for _, base := range bases {
			for _, sub := range subs {
				cand := filepath.Join(base, sub)
				if IsSafeAntigravityDir(cand, bin, s.home) {
					if real, err := filepath.EvalSymlinks(cand); err == nil {
						detected = real
						break
					}
				}
			}
			if detected != "" {
				break
			}
		}
	}

	if detected == "" {
		return filepath.Join(s.home, "Applications", name), binLink, false, false
	}
	if isAntigravityPkgManaged(detected, bin) {
		return detected, binLink, true, true
	}
	return detected, binLink, false, true
}

func detectAntigravityFromPathOrWrapper(path, bin, home string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		dir := filepath.Dir(real)
		if IsSafeAntigravityDir(dir, bin, home) {
			return dir
		}
		if filepath.Base(dir) == "bin" {
			parent := filepath.Dir(dir)
			if IsSafeAntigravityDir(parent, bin, home) {
				return parent
			}
		}
		// Inspect small shebang wrapper scripts.
		if info, err := os.Stat(real); err == nil && info.Size() <= 65536 {
			if raw, err := os.ReadFile(real); err == nil && strings.HasPrefix(string(raw), "#!") {
				re := regexp.MustCompile(`(/[^"'\s]+/(?:bin/)?` + regexp.QuoteMeta(bin) + `)`)
				for _, m := range re.FindAllStringSubmatch(string(raw), -1) {
					if r2, err := filepath.EvalSymlinks(m[1]); err == nil {
						d2 := filepath.Dir(r2)
						if IsSafeAntigravityDir(d2, bin, home) {
							return d2
						}
					}
				}
			}
		}
	}
	return ""
}

func isAntigravityPkgManaged(dir, bin string) bool {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		real = dir
	}
	if strings.HasPrefix(real, "/usr/") && !strings.HasPrefix(real, "/usr/local/") {
		return true
	}
	if _, err := exec.LookPath("dpkg-query"); err == nil {
		if err := exec.Command("dpkg-query", "-S", filepath.Join(real, bin)).Run(); err == nil {
			return true
		}
	}
	return false
}

func UpdateAntigravity(ctx context.Context, client *http.Client, item model.AppItem, logFn model.LogFunc) error {
	home, _ := os.UserHomeDir()
	dest := item.Meta["dest"]
	bin := item.Meta["bin"]
	binLink := item.Meta["bin_link"]
	url := item.Meta["url"]
	latest := item.Meta["latest"]

	if dest == "" || bin == "" || url == "" {
		return fmt.Errorf("thiếu thông tin cài đặt Antigravity")
	}
	if !IsSafeAntigravityDir(dest, bin, home) {
		// Allow fresh install into ~/Applications/<name>, forbid unsafe roots.
		if dest == "/" || dest == home || dest == "/opt" || dest == "/usr" || dest == "/usr/local" {
			return fmt.Errorf("đường dẫn cài đặt không an toàn: %s", dest)
		}
	}

	tmpDir, err := os.MkdirTemp("", "ubuntu-updater-ag-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmpDir)

	tarPath := filepath.Join(tmpDir, "pkg.tar.gz")
	extractDir := filepath.Join(tmpDir, "x")
	if err := os.MkdirAll(extractDir, 0o755); err != nil {
		return err
	}

	if logFn != nil {
		logFn(fmt.Sprintf("Đang tải %s (%s)...", item.Name, latest))
	}
	err = netutil.DownloadToFile(ctx, &http.Client{Timeout: 0}, url, tarPath, func(dl, total int64) {
		if logFn != nil && total > 0 {
			logFn(fmt.Sprintf("  %s: %.1f / %.1f MB", item.Name, float64(dl)/1048576, float64(total)/1048576))
		}
	})
	if err != nil {
		return err
	}

	if logFn != nil {
		logFn("Đang giải nén...")
	}
	if err := priv.StreamExec(ctx, logFn, "", "", "tar", "-xzf", tarPath, "-C", extractDir); err != nil {
		return err
	}

	extracted := extractDir
	if _, err := os.Stat(filepath.Join(extractDir, bin)); err != nil {
		entries, _ := os.ReadDir(extractDir)
		for _, e := range entries {
			if e.IsDir() {
				extracted = filepath.Join(extractDir, e.Name())
				break
			}
		}
	}
	if info, err := os.Stat(filepath.Join(extracted, bin)); err != nil || info.Mode()&0o111 == 0 {
		return fmt.Errorf("không thấy file chạy %s trong gói tải về", bin)
	}

	// Atomic-ish swap with backup rollback.
	backup := dest + ".bak-updater"
	_ = os.RemoveAll(backup)
	hadOld := false
	if _, err := os.Stat(dest); err == nil {
		if err := os.Rename(dest, backup); err != nil {
			return fmt.Errorf("không thể sao lưu bản cũ: %w", err)
		}
		hadOld = true
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		if hadOld {
			_ = os.Rename(backup, dest)
		}
		return err
	}
	if err := moveDir(extracted, dest); err != nil {
		if hadOld {
			_ = os.RemoveAll(dest)
			_ = os.Rename(backup, dest)
		}
		return err
	}
	if hadOld {
		_ = os.RemoveAll(backup)
	}

	_ = os.WriteFile(filepath.Join(dest, ".installed-version"), []byte(latest+"\n"), 0o644)

	// Preserve existing non-symlink wrapper script; update symlink otherwise.
	if binLink != "" {
		if info, err := os.Lstat(binLink); err == nil && info.Mode()&os.ModeSymlink == 0 {
			if logFn != nil {
				logFn(fmt.Sprintf("Đã cài %s vào %s (giữ nguyên wrapper %s)", item.Name, dest, binLink))
			}
		} else {
			_ = os.MkdirAll(filepath.Dir(binLink), 0o755)
			_ = os.Remove(binLink)
			_ = os.Symlink(filepath.Join(dest, bin), binLink)
			if logFn != nil {
				logFn(fmt.Sprintf("Đã cập nhật symlink %s -> %s", binLink, filepath.Join(dest, bin)))
			}
		}
	}
	return nil
}

// moveDir handles cross-device moves (e.g. /tmp -> ~/Applications on another mount).
func moveDir(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	return exec.Command("cp", "-a", src, dst).Run()
}
