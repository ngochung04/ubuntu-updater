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
)

type LocalDebSource struct {
	home       string
	httpClient *http.Client
	noRedirect *http.Client
}

func NewLocalDebSource(home string, hc, nrc *http.Client) *LocalDebSource {
	return &LocalDebSource{home: home, httpClient: hc, noRedirect: nrc}
}

func (s *LocalDebSource) Name() string { return "local-deb" }

type localDebPkg struct {
	Pkg     string
	Version string
}

var localDebRe = regexp.MustCompile(`^([^/\s]+)/\S+\s+(\S+)\s+\S+\s+\[installed,local\]`)

func ParseLocalDebs(output string) []localDebPkg {
	var out []localDebPkg
	for _, line := range strings.Split(output, "\n") {
		m := localDebRe.FindStringSubmatch(strings.TrimSpace(line))
		if len(m) == 3 {
			out = append(out, localDebPkg{Pkg: m[1], Version: m[2]})
		}
	}
	return out
}

var (
	dockerEnclosureRe = regexp.MustCompile(`<enclosure\b[^>]*>`)
	dockerURLRe       = regexp.MustCompile(`\burl="([^"]+)"`)
	dockerShortVerRe  = regexp.MustCompile(`shortVersionString="([^"]+)"`)
)

func ParseDockerDesktopAppcast(raw []byte) (version, downloadURL string, err error) {
	// Docker Desktop appcast.xml contains non-strict XML namespace attributes (e.g. d4w:url).
	text := string(raw)
	for _, enc := range dockerEnclosureRe.FindAllString(text, -1) {
		um := dockerURLRe.FindStringSubmatch(enc)
		vm := dockerShortVerRe.FindStringSubmatch(enc)
		if len(um) == 2 && len(vm) == 2 && um[1] != "" && vm[1] != "" {
			return vm[1], um[1], nil
		}
	}
	return "", "", fmt.Errorf("không tìm thấy bản Docker Desktop trong appcast")
}

func debArch() string {
	switch runtime.GOARCH {
	case "arm64":
		return "arm64"
	default:
		return "amd64"
	}
}

func (s *LocalDebSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	if _, err := exec.LookPath("apt"); err != nil {
		return nil, nil
	}
	cmd := exec.CommandContext(ctx, "apt", "list", "--installed")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	locals := ParseLocalDebs(string(out))
	if len(locals) == 0 {
		return nil, nil
	}

	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		items []model.AppItem
	)

	arch := debArch()
	for _, pkg := range locals {
		// Skip internal keyring packages.
		if strings.HasSuffix(pkg.Pkg, "-archive-keyring") {
			continue
		}
		pkg := pkg
		wg.Add(1)
		go func() {
			defer wg.Done()
			it := s.checkLocalDeb(ctx, pkg, arch)
			mu.Lock()
			items = append(items, it)
			mu.Unlock()
		}()
	}
	wg.Wait()
	return items, nil
}

func (s *LocalDebSource) checkLocalDeb(ctx context.Context, pkg localDebPkg, arch string) model.AppItem {
	baseInstalled := model.StripDebRevision(pkg.Version)
	makeKnown := func(label, latest, dlURL, detail string) model.AppItem {
		normLatest := model.NormalizeVersion(latest)
		status := model.StatusUpToDate
		canUpdate := false
		if model.IsNewer(baseInstalled, normLatest) {
			status = model.StatusOutdated
			canUpdate = dlURL != ""
		}
		return model.AppItem{
			ID:               "local-deb:" + pkg.Pkg,
			Name:             label,
			Group:            model.GroupManualDeb,
			Source:           "local-deb",
			InstalledVersion: baseInstalled,
			LatestVersion:    normLatest,
			Status:           status,
			CanUpdate:        canUpdate,
			NeedsRoot:        true,
			Detail:           detail,
			ActionURL:        dlURL,
			Meta: map[string]string{
				"pkg":          pkg.Pkg,
				"download_url": dlURL,
				"filename":     fmt.Sprintf("%s_%s_%s.deb", pkg.Pkg, normLatest, arch),
			},
		}
	}

	switch pkg.Pkg {
	case "dbeaver-ce":
		tag, err := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, "dbeaver/dbeaver")
		if err == nil {
			ver := model.NormalizeVersion(tag)
			url := fmt.Sprintf("https://github.com/dbeaver/dbeaver/releases/download/%s/dbeaver-ce_%s_%s.deb", tag, ver, arch)
			return makeKnown("DBeaver CE", ver, url, "Gói .deb rời (GitHub dbeaver/dbeaver)")
		}
	case "onlyoffice-desktopeditors":
		tag, err := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, "ONLYOFFICE/DesktopEditors")
		if err == nil {
			url := fmt.Sprintf("https://github.com/ONLYOFFICE/DesktopEditors/releases/download/%s/onlyoffice-desktopeditors_%s.deb", tag, arch)
			return makeKnown("ONLYOFFICE Desktop", tag, url, "Gói .deb rời (GitHub ONLYOFFICE)")
		}
	case "cloudflared":
		tag, err := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, "cloudflare/cloudflared")
		if err == nil {
			url := fmt.Sprintf("https://github.com/cloudflare/cloudflared/releases/download/%s/cloudflared-linux-%s.deb", tag, arch)
			return makeKnown("cloudflared", tag, url, "Gói .deb rời (GitHub cloudflare)")
		}
	case "docker-desktop":
		appcastURL := fmt.Sprintf("https://desktop.docker.com/linux/main/%s/appcast.xml", arch)
		body, err := netutil.FetchText(ctx, s.httpClient, appcastURL)
		if err == nil {
			if ver, dlURL, perr := ParseDockerDesktopAppcast([]byte(body)); perr == nil {
				return makeKnown("Docker Desktop", ver, dlURL, "Gói .deb rời (Docker Desktop)")
			}
		}
	}

	return model.AppItem{
		ID:               "local-deb:" + pkg.Pkg,
		Name:             pkg.Pkg,
		Group:            model.GroupManualDeb,
		Source:           "local-deb",
		InstalledVersion: baseInstalled,
		Status:           model.StatusLocal,
		CanUpdate:        false,
		NeedsRoot:        true,
		Detail:           "Gói .deb cài cục bộ (không có repo APT)",
		Meta:             map[string]string{"pkg": pkg.Pkg},
	}
}

func DownloadLocalDeb(ctx context.Context, client *http.Client, home string, item model.AppItem, logFn model.LogFunc) (string, error) {
	dlURL := item.Meta["download_url"]
	filename := item.Meta["filename"]
	if dlURL == "" || filename == "" {
		return "", fmt.Errorf("không có link tải .deb cho %s", item.Name)
	}
	dest := filepath.Join(home, "Downloads", "ubuntu-updater", filename)
	if logFn != nil {
		logFn(fmt.Sprintf("Đang tải %s -> %s", dlURL, dest))
	}
	err := netutil.DownloadToFile(ctx, &http.Client{Timeout: 0}, dlURL, dest, func(dl, total int64) {
		if logFn != nil && total > 0 {
			logFn(fmt.Sprintf("  %s: %.1f / %.1f MB", item.Name, float64(dl)/1048576, float64(total)/1048576))
		}
	})
	if err != nil {
		return "", err
	}
	return dest, nil
}
