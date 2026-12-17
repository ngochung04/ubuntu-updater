package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"ubuntu-updater/internal/model"
	"ubuntu-updater/internal/netutil"
	"ubuntu-updater/internal/priv"
)

type DevPkgsSource struct {
	home       string
	httpClient *http.Client
}

func NewDevPkgsSource(home string, hc *http.Client) *DevPkgsSource {
	return &DevPkgsSource{home: home, httpClient: hc}
}

func (s *DevPkgsSource) Name() string { return "dev-pkgs" }

type pkgVer struct {
	Name    string
	Version string
}

func ParseBunGlobalDir(globalDir string) []pkgVer {
	raw, err := os.ReadFile(filepath.Join(globalDir, "package.json"))
	if err != nil {
		return nil
	}
	var pj struct {
		Dependencies map[string]string `json:"dependencies"`
	}
	if err := json.Unmarshal(raw, &pj); err != nil {
		return nil
	}
	var out []pkgVer
	for name, spec := range pj.Dependencies {
		ver := strings.TrimLeft(spec, "^~>=< ")
		nmPkg := filepath.Join(globalDir, "node_modules", filepath.FromSlash(name), "package.json")
		if b, err := os.ReadFile(nmPkg); err == nil {
			var installed struct {
				Version string `json:"version"`
			}
			if json.Unmarshal(b, &installed) == nil && installed.Version != "" {
				ver = installed.Version
			}
		}
		out = append(out, pkgVer{Name: name, Version: ver})
	}
	return out
}

func ParseNPMGlobalListJSON(raw []byte) []pkgVer {
	var p struct {
		Dependencies map[string]struct {
			Version string `json:"version"`
		} `json:"dependencies"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return nil
	}
	var out []pkgVer
	for name, info := range p.Dependencies {
		if info.Version != "" {
			out = append(out, pkgVer{Name: name, Version: info.Version})
		}
	}
	return out
}

func ParsePipxVenvsDir(venvsDir string) []pkgVer {
	entries, err := os.ReadDir(venvsDir)
	if err != nil {
		return nil
	}
	var out []pkgVer
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		metaPath := filepath.Join(venvsDir, e.Name(), "pipx_metadata.json")
		raw, err := os.ReadFile(metaPath)
		if err != nil {
			continue
		}
		var m struct {
			MainPackage struct {
				Package        string `json:"package"`
				PackageVersion string `json:"package_version"`
			} `json:"main_package"`
		}
		if json.Unmarshal(raw, &m) == nil && m.MainPackage.Package != "" {
			out = append(out, pkgVer{Name: m.MainPackage.Package, Version: m.MainPackage.PackageVersion})
		}
	}
	return out
}

func ParseUVToolList(output string) []pkgVer {
	var out []pkgVer
	for _, line := range strings.Split(output, "\n") {
		if line == "" || strings.HasPrefix(line, "-") || strings.HasPrefix(line, " ") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && strings.HasPrefix(fields[1], "v") {
			out = append(out, pkgVer{Name: fields[0], Version: strings.TrimPrefix(fields[1], "v")})
		}
	}
	return out
}

func (s *DevPkgsSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	type task struct {
		source   string
		registry string // "npm" or "pypi"
		pkg      pkgVer
	}
	var tasks []task

	// 1. bun -g
	if _, err := exec.LookPath("bun"); err == nil {
		for _, p := range ParseBunGlobalDir(filepath.Join(s.home, ".bun", "install", "global")) {
			tasks = append(tasks, task{source: "bun -g", registry: "npm", pkg: p})
		}
	}

	// 2. npm -g
	if _, err := exec.LookPath("npm"); err == nil {
		if out, err := exec.CommandContext(ctx, "npm", "list", "-g", "--depth=0", "--json").Output(); err == nil {
			for _, p := range ParseNPMGlobalListJSON(out) {
				tasks = append(tasks, task{source: "npm -g", registry: "npm", pkg: p})
			}
		}
	}

	// 3. pipx
	pipxSeen := make(map[string]bool)
	if _, err := exec.LookPath("pipx"); err == nil {
		for _, p := range ParsePipxVenvsDir(filepath.Join(s.home, ".local", "share", "pipx", "venvs")) {
			pipxSeen[strings.ToLower(p.Name)] = true
			tasks = append(tasks, task{source: "pipx", registry: "pypi", pkg: p})
		}
	}

	// 4. uv tool
	if _, err := exec.LookPath("uv"); err == nil {
		if out, err := exec.CommandContext(ctx, "uv", "tool", "list").Output(); err == nil {
			for _, p := range ParseUVToolList(string(out)) {
				if pipxSeen[strings.ToLower(p.Name)] {
					continue
				}
				tasks = append(tasks, task{source: "uv tool", registry: "pypi", pkg: p})
			}
		}
	}

	if len(tasks) == 0 {
		return nil, nil
	}

	sem := make(chan struct{}, 8)
	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		items []model.AppItem
	)

	for _, t := range tasks {
		t := t
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			var (
				latest string
				err    error
			)
			if t.registry == "npm" {
				latest, err = netutil.FetchNPMLatest(ctx, s.httpClient, t.pkg.Name)
			} else {
				latest, err = netutil.FetchPyPILatest(ctx, s.httpClient, t.pkg.Name)
			}

			status := model.StatusUpToDate
			canUpdate := false
			detail := t.source
			if err != nil || latest == "" {
				status = model.StatusUnknown
				if err != nil {
					detail = fmt.Sprintf("%s (%v)", t.source, err)
				}
			} else if model.IsNewer(t.pkg.Version, latest) {
				status = model.StatusOutdated
				canUpdate = true
			}

			mu.Lock()
			items = append(items, model.AppItem{
				ID:               t.source + ":" + t.pkg.Name,
				Name:             t.pkg.Name,
				Group:            model.GroupDevPkg,
				Source:           t.source,
				InstalledVersion: t.pkg.Version,
				LatestVersion:    latest,
				Status:           status,
				CanUpdate:        canUpdate,
				Detail:           detail,
				Meta:             map[string]string{"pkg": t.pkg.Name},
			})
			mu.Unlock()
		}()
	}
	wg.Wait()
	return items, nil
}

func UpdateDevPkg(ctx context.Context, item model.AppItem, logFn model.LogFunc) error {
	pkg := item.Meta["pkg"]
	if pkg == "" {
		return fmt.Errorf("thiếu tên gói cho %s", item.Name)
	}
	switch item.Source {
	case "bun -g":
		return priv.StreamExec(ctx, logFn, "", "", "bun", "add", "-g", pkg+"@latest")
	case "npm -g":
		return priv.StreamExec(ctx, logFn, "", "", "npm", "install", "-g", pkg+"@latest")
	case "pipx":
		return priv.StreamExec(ctx, logFn, "", "", "pipx", "upgrade", pkg)
	case "uv tool":
		return priv.StreamExec(ctx, logFn, "", "", "uv", "tool", "upgrade", pkg)
	default:
		return fmt.Errorf("nguồn không hỗ trợ: %s", item.Source)
	}
}
