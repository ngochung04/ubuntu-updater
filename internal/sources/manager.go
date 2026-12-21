package sources

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"updeck/internal/model"
	"updeck/internal/netutil"
	"updeck/internal/priv"
)

type Source interface {
	Name() string
	Scan(ctx context.Context) ([]model.AppItem, error)
}

type Manager struct {
	sources          []Source
	httpClient       *http.Client
	noRedirectClient *http.Client
	home             string
}

func NewManager(appVersion string) *Manager {
	home, _ := os.UserHomeDir()
	hc := netutil.DefaultClient()
	nrc := netutil.NoRedirectClient()
	return &Manager{
		httpClient:       hc,
		noRedirectClient: nrc,
		home:             home,
		sources: []Source{
			NewSelfUpdateSource(appVersion, hc, nrc),
			NewAPTSource(),
			NewSnapSource(),
			NewFwupdSource(),
			NewCLIToolsSource(home, hc, nrc),
			NewDevPkgsSource(home, hc),
			NewScriptsSource(home),
		},
	}
}

func (m *Manager) ScanAll(ctx context.Context) model.ScanReport {
	start := time.Now()
	var (
		mu     sync.Mutex
		wg     sync.WaitGroup
		items  []model.AppItem
		errors []model.SourceError
	)

	for _, src := range m.sources {
		src := src
		wg.Add(1)
		go func() {
			defer wg.Done()
			sctx, cancel := context.WithTimeout(ctx, 25*time.Second)
			defer cancel()

			res, err := src.Scan(sctx)
			mu.Lock()
			defer mu.Unlock()
			if len(res) > 0 {
				items = append(items, res...)
			}
			if err != nil {
				errors = append(errors, model.SourceError{
					Source:  src.Name(),
					Message: err.Error(),
				})
			}
		}()
	}
	wg.Wait()
	if m.httpClient != nil {
		m.httpClient.CloseIdleConnections()
	}
	if m.noRedirectClient != nil {
		m.noRedirectClient.CloseIdleConnections()
	}

	sortItems(items)
	sort.Slice(errors, func(i, j int) bool { return errors[i].Source < errors[j].Source })

	dur := time.Since(start)
	return model.ScanReport{
		ScannedAt:    time.Now(),
		Duration:     dur,
		DurationSec:  float64(dur.Milliseconds()) / 1000.0,
		APTCacheTime: APTCacheTime(),
		HasSafeApt:   priv.HasSafeApt(),
		Items:        items,
		Errors:       errors,
	}
}

func sortItems(items []model.AppItem) {
	statusRank := func(s model.Status) int {
		switch s {
		case model.StatusOutdated:
			return 0
		case model.StatusManual:
			return 1
		case model.StatusUpToDate:
			return 2
		case model.StatusLocal:
			return 3
		case model.StatusUnknown:
			return 4
		default:
			return 5
		}
	}
	sort.Slice(items, func(i, j int) bool {
		ri, rj := statusRank(items[i].Status), statusRank(items[j].Status)
		if ri != rj {
			return ri < rj
		}
		return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
	})
}

func (m *Manager) ScriptsDir() string {
	return ScriptsDir(m.home)
}

func (m *Manager) CLIConfigPath() string {
	return CLIConfigPath(m.home)
}

func (m *Manager) Home() string {
	return m.home
}

func (m *Manager) RefreshAPT(ctx context.Context, askPass model.PasswordProvider, logFn model.LogFunc) error {
	if priv.HasSafeApt() {
		return priv.RunSafeApt(ctx, askPass, logFn, "update")
	}
	return priv.RunPkexecBatch(ctx, logFn, []string{"DEBIAN_FRONTEND=noninteractive apt-get update"})
}

func (m *Manager) UpdateItems(ctx context.Context, items []model.AppItem, askPass model.PasswordProvider, logFn model.LogFunc) error {
	if len(items) == 0 {
		return nil
	}
	log := func(s string) {
		if logFn != nil {
			logFn(s)
		}
	}

	var (
		aptPkgs        []string
		aptFullUpgrade bool
		snapPkgs       []string
		doFwupd        bool
		userItems      []model.AppItem
		scriptOrder    []string
		scriptBatches  = make(map[string][]string)
		rootShellCmds  []string
		failed         []string
	)

	for _, it := range items {
		if sp := it.Meta["script_path"]; sp != "" {
			if _, seen := scriptBatches[sp]; !seen {
				scriptOrder = append(scriptOrder, sp)
			}
			scriptBatches[sp] = append(scriptBatches[sp], it.Meta["script_item_id"])
			continue
		}
		switch it.Source {
		case "apt":
			if it.ID == "apt:system-bundle" {
				aptFullUpgrade = true
			} else if pkg := it.Meta["pkg"]; pkg != "" {
				aptPkgs = append(aptPkgs, pkg)
			}
		case "snap":
			if pkg := it.Meta["pkg"]; pkg != "" {
				snapPkgs = append(snapPkgs, pkg)
			}
		case "fwupd":
			doFwupd = true
		case "cli":
			if it.NeedsRoot && it.Meta["root_cmd"] != "" {
				rootShellCmds = append(rootShellCmds, it.Meta["root_cmd"])
			} else {
				userItems = append(userItems, it)
			}
		default:
			userItems = append(userItems, it)
		}
	}

	// 1. APT updates (safe-apt when present, otherwise included in single pkexec batch).
	if aptFullUpgrade || len(aptPkgs) > 0 {
		if priv.HasSafeApt() {
			if aptFullUpgrade {
				log("=== Cập nhật toàn bộ APT qua safe-apt ===")
				tr := newAPTProgressTracker(logFn, "")
				err := priv.RunSafeApt(ctx, askPass, tr.Log, "upgrade")
				tr.Finish(err)
				if err != nil {
					log(fmt.Sprintf("[LỖI] safe-apt upgrade: %v", err))
					failed = append(failed, "apt-upgrade")
				}
			}
			var allowed []string
			for _, pkg := range aptPkgs {
				if priv.IsSafeAptDenied(pkg) {
					if !aptFullUpgrade {
						log(fmt.Sprintf("[BỎ QUA] %s bị safe-apt chặn cài lẻ — hãy chọn 'Gói hệ thống Ubuntu' để chạy safe-apt upgrade.", pkg))
					}
					continue
				}
				if priv.IsValidSafeAptPkg(pkg) {
					allowed = append(allowed, pkg)
				}
			}
			if len(allowed) > 0 && !aptFullUpgrade {
				log(fmt.Sprintf("=== Cập nhật %d gói APT qua safe-apt ===", len(allowed)))
				args := append([]string{"install"}, allowed...)
				tr := newAPTProgressTracker(logFn, "")
				err := priv.RunSafeApt(ctx, askPass, tr.Log, args...)
				tr.Finish(err)
				if err != nil {
					log(fmt.Sprintf("[LỖI] safe-apt install: %v", err))
					failed = append(failed, "apt")
				}
			}
		} else {
			if aptFullUpgrade {
				rootShellCmds = append(rootShellCmds, "DEBIAN_FRONTEND=noninteractive apt-get upgrade -y")
			} else if len(aptPkgs) > 0 {
				quoted := make([]string, len(aptPkgs))
				for i, p := range aptPkgs {
					quoted[i] = priv.ShellQuote(p)
				}
				rootShellCmds = append(rootShellCmds, "DEBIAN_FRONTEND=noninteractive apt-get install -y --only-upgrade "+strings.Join(quoted, " "))
			}
		}
	}

	// 2. Batch Snap, Firmware, and any other built-in root commands into ONE pkexec elevation.
	if len(snapPkgs) > 0 {
		quoted := make([]string, len(snapPkgs))
		for i, p := range snapPkgs {
			quoted[i] = priv.ShellQuote(p)
		}
		rootShellCmds = append(rootShellCmds, "snap refresh "+strings.Join(quoted, " "))
	}
	if doFwupd {
		rootShellCmds = append(rootShellCmds, "fwupdmgr update -y")
	}

	if len(rootShellCmds) > 0 {
		log(fmt.Sprintf("=== Chạy %d tác vụ quyền quản trị (1 lần pkexec) ===", len(rootShellCmds)))
		tr := newAPTProgressTracker(logFn, "")
		err := priv.RunPkexecBatch(ctx, tr.Log, rootShellCmds)
		tr.Finish(err)
		if err != nil {
			log(fmt.Sprintf("[LỖI] pkexec batch: %v", err))
			failed = append(failed, "pkexec")
		}
	}

	// 3. Drop-in script updates (batched per script so multi-item scripts like local-deb elevate once).
	for _, sp := range scriptOrder {
		ids := scriptBatches[sp]
		log(fmt.Sprintf("=== Chạy script %s (%s) ===", sp, strings.Join(ids, ", ")))
		if err := RunScriptUpdate(ctx, sp, ids, logFn); err != nil {
			log(fmt.Sprintf("[LỖI] %s: %v", sp, err))
			failed = append(failed, sp)
		} else {
			log(fmt.Sprintf("[XONG] %s", sp))
		}
	}

	// 4. Built-in user-space updates (no root required).
	for _, it := range userItems {
		log(fmt.Sprintf("=== Cập nhật %s (%s) ===", it.Name, it.Source))
		var err error
		switch it.Source {
		case "self":
			err = UpdateSelf(ctx, nil, it, logFn)
		case "cli":
			err = UpdateCLITool(ctx, m.httpClient, it, logFn)
		case "bun -g", "npm -g", "pipx", "uv tool":
			err = UpdateDevPkg(ctx, it, logFn)
		default:
			log(fmt.Sprintf("[BỎ QUA] %s chưa hỗ trợ cập nhật tự động.", it.Name))
			continue
		}
		if err != nil {
			log(fmt.Sprintf("[LỖI] %s: %v", it.Name, err))
			failed = append(failed, it.Name)
		} else {
			log(fmt.Sprintf("[XONG] %s", it.Name))
		}
	}

	if len(failed) > 0 {
		return fmt.Errorf("một số mục cập nhật thất bại: %s", strings.Join(failed, ", "))
	}
	return nil
}
