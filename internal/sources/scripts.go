package sources

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"ubuntu-updater/internal/model"
	"ubuntu-updater/internal/priv"
)

type ScriptsSource struct {
	dir string
}

func ScriptsDir(home string) string {
	if env := strings.TrimSpace(os.Getenv("UBUNTU_UPDATER_SCRIPTS_DIR")); env != "" {
		return env
	}
	return filepath.Join(home, ".config", "ubuntu-updater", "scripts")
}

func NewScriptsSource(home string) *ScriptsSource {
	return &ScriptsSource{dir: ScriptsDir(home)}
}

func NewScriptsSourceAt(dir string) *ScriptsSource {
	return &ScriptsSource{dir: dir}
}

func (s *ScriptsSource) Name() string { return "scripts" }

type scriptOutputItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Source      string `json:"source"`
	Group       string `json:"group"`
	Installed   string `json:"installed"`
	Latest      string `json:"latest"`
	Status      string `json:"status"`
	CanUpdate   *bool  `json:"can_update"`
	NeedsRoot   bool   `json:"needs_root"`
	Detail      string `json:"detail"`
	ActionURL   string `json:"action_url"`
	CompareMode string `json:"compare_mode"`
}

func (s *ScriptsSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}

	var scriptPaths []string
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(strings.ToUpper(name), "README") ||
			strings.HasSuffix(name, "~") || strings.HasSuffix(name, ".bak") {
			continue
		}
		full := filepath.Join(s.dir, name)
		info, err := os.Stat(full)
		if err != nil || info.IsDir() || info.Mode()&0o111 == 0 {
			continue
		}
		scriptPaths = append(scriptPaths, full)
	}
	if len(scriptPaths) == 0 {
		return nil, nil
	}
	sort.Strings(scriptPaths)

	var (
		mu    sync.Mutex
		wg    sync.WaitGroup
		items []model.AppItem
		errs  []string
	)

	for _, sp := range scriptPaths {
		sp := sp
		wg.Add(1)
		go func() {
			defer wg.Done()
			sctx, cancel := context.WithTimeout(ctx, 20*time.Second)
			defer cancel()

			parsed, err := runScriptCheck(sctx, sp)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				errs = append(errs, fmt.Sprintf("%s: %v", filepath.Base(sp), err))
				return
			}
			items = append(items, parsed...)
		}()
	}
	wg.Wait()

	if len(errs) > 0 {
		sort.Strings(errs)
		return items, fmt.Errorf("%s", strings.Join(errs, "; "))
	}
	return items, nil
}

func runScriptCheck(ctx context.Context, scriptPath string) ([]model.AppItem, error) {
	cmd := exec.CommandContext(ctx, scriptPath, "check")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, fmt.Errorf("%s", msg)
	}

	raw := bytes.TrimSpace(stdout.Bytes())
	if len(raw) == 0 {
		return nil, nil
	}
	return ParseScriptCheckOutput(scriptPath, raw)
}

func ParseScriptCheckOutput(scriptPath string, raw []byte) ([]model.AppItem, error) {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, nil
	}

	var entries []scriptOutputItem
	if raw[0] == '[' {
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, fmt.Errorf("JSON mảng không hợp lệ: %w", err)
		}
	} else {
		var single scriptOutputItem
		if err := json.Unmarshal(raw, &single); err != nil {
			return nil, fmt.Errorf("JSON đối tượng không hợp lệ: %w", err)
		}
		entries = []scriptOutputItem{single}
	}

	baseSource := strings.TrimSuffix(filepath.Base(scriptPath), filepath.Ext(scriptPath))
	var items []model.AppItem
	for _, e := range entries {
		if strings.TrimSpace(e.Name) == "" {
			continue
		}
		src := strings.TrimSpace(e.Source)
		if src == "" {
			src = baseSource
		}
		itemKey := strings.TrimSpace(e.ID)
		if itemKey == "" {
			itemKey = strings.ToLower(strings.ReplaceAll(e.Name, " ", "-"))
		}
		grp := model.GroupManualDeb
		switch e.Group {
		case string(model.GroupCLI):
			grp = model.GroupCLI
		case string(model.GroupDevPkg):
			grp = model.GroupDevPkg
		case string(model.GroupSystem):
			grp = model.GroupSystem
		}

		status := model.Status(strings.TrimSpace(e.Status))
		if status == "" {
			if strings.TrimSpace(e.Latest) != "" {
				var newer bool
				if e.CompareMode == "base" {
					newer = model.IsNewerBase(e.Installed, e.Latest)
				} else {
					newer = model.IsNewer(e.Installed, e.Latest)
				}
				if newer {
					status = model.StatusOutdated
				} else {
					status = model.StatusUpToDate
				}
			} else if e.CanUpdate != nil && *e.CanUpdate {
				status = model.StatusManual
			} else {
				status = model.StatusLocal
			}
		}

		canUpdate := false
		if e.CanUpdate != nil {
			canUpdate = *e.CanUpdate
		} else if status == model.StatusOutdated && e.ActionURL == "" {
			canUpdate = true
		}

		items = append(items, model.AppItem{
			ID:               fmt.Sprintf("script:%s:%s", src, itemKey),
			Name:             e.Name,
			Group:            grp,
			Source:           src,
			InstalledVersion: strings.TrimSpace(e.Installed),
			LatestVersion:    strings.TrimSpace(e.Latest),
			Status:           status,
			CanUpdate:        canUpdate,
			NeedsRoot:        e.NeedsRoot,
			Detail:           strings.TrimSpace(e.Detail),
			ActionURL:        strings.TrimSpace(e.ActionURL),
			Meta: map[string]string{
				"script_path":    scriptPath,
				"script_item_id": itemKey,
			},
		})
	}
	return items, nil
}

func RunScriptUpdate(ctx context.Context, scriptPath string, itemIDs []string, logFn model.LogFunc) error {
	args := append([]string{"update"}, itemIDs...)
	if logFn != nil {
		logFn(fmt.Sprintf("$ %s %s", filepath.Base(scriptPath), strings.Join(args, " ")))
	}
	return priv.StreamExec(ctx, logFn, "", "", scriptPath, args...)
}
