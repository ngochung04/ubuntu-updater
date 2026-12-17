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

// ScriptInfo describes a script file inside the user scripts directory.
type ScriptInfo struct {
	Name        string
	Path        string
	Enabled     bool
	Description string
	SizeBytes   int64
}

const DefaultScriptTemplate = `#!/usr/bin/env bash
# Mô tả ngắn cho app của bạn
set -euo pipefail

case "${1:-}" in
  check)
    # In JSON 1 object hoặc mảng JSON (để trống hoặc [] nếu app chưa cài)
    # Ví dụ:
    # cur=$(myapp --version | grep -oE '[0-9.]+' | head -n1)
    # latest=$(curl -fsSI https://github.com/org/repo/releases/latest | grep -i '^location:' | sed -E 's|.*/tag/v?([^[:space:]]+).*|\1|')
    # printf '{"id":"my-app","name":"My App","installed":"%s","latest":"%s","detail":"~/Applications/MyApp"}\n' "$cur" "$latest"
    echo "[]"
    ;;
  update)
    echo "Đang cập nhật..."
    # Có thể in tiến trình % bằng dòng:
    # echo "PROGRESS:50 Đang tải My App (50%)"
    ;;
  *)
    echo "Dùng: $0 check | update" >&2
    exit 1
    ;;
esac
`

// SanitizeScriptFilename validates and normalizes a user-provided script filename.
func SanitizeScriptFilename(name string) (string, error) {
	s := strings.TrimSpace(name)
	if s == "" {
		return "", fmt.Errorf("tên script không được để trống")
	}
	if strings.ContainsAny(s, `/\`) || strings.Contains(s, "..") || strings.HasPrefix(s, ".") {
		return "", fmt.Errorf("tên script không hợp lệ: %q", name)
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.') {
			return "", fmt.Errorf("tên script chỉ nên gồm chữ, số, '-', '_', '.'")
		}
	}
	if !strings.Contains(s, ".") {
		s += ".sh"
	}
	return s, nil
}

// ListScripts returns all non-hidden, non-README script files in dir (both enabled and disabled).
func ListScripts(dir string) ([]ScriptInfo, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var out []ScriptInfo
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(strings.ToUpper(name), "README") ||
			strings.HasSuffix(name, "~") || strings.HasSuffix(name, ".bak") {
			continue
		}
		full := filepath.Join(dir, name)
		info, err := os.Stat(full)
		if err != nil || info.IsDir() {
			continue
		}
		out = append(out, ScriptInfo{
			Name:        name,
			Path:        full,
			Enabled:     info.Mode()&0o111 != 0,
			Description: readScriptDescription(full),
			SizeBytes:   info.Size(),
		})
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name) })
	return out, nil
}

func readScriptDescription(path string) string {
	raw, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#!") {
			continue
		}
		if strings.HasPrefix(line, "#") {
			return strings.TrimSpace(strings.TrimLeft(line, "#"))
		}
		break
	}
	return ""
}

// SaveScript writes content to dir/<name> and marks it executable (0755).
func SaveScript(dir, rawName, content string) (string, error) {
	name, err := SanitizeScriptFilename(rawName)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	content = strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	dest := filepath.Join(dir, name)
	if err := os.WriteFile(dest, []byte(content), 0o755); err != nil {
		return "", err
	}
	if err := os.Chmod(dest, 0o755); err != nil {
		return "", err
	}
	return dest, nil
}

// SetScriptEnabled toggles the executable bits of a script (0755 vs 0644).
func SetScriptEnabled(path string, enabled bool) error {
	mode := os.FileMode(0o644)
	if enabled {
		mode = 0o755
	}
	return os.Chmod(path, mode)
}

// DeleteScript removes a script file inside dir (verifying it stays within dir).
func DeleteScript(dir, path string) error {
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if filepath.Dir(absPath) != absDir {
		return fmt.Errorf("từ chối xóa file ngoài thư mục scripts")
	}
	return os.Remove(absPath)
}

// TestScriptContent runs `<tmp> check` on unsaved editor content and returns parsed items + raw output.
func TestScriptContent(ctx context.Context, scriptName, content string) ([]model.AppItem, string, error) {
	name, err := SanitizeScriptFilename(scriptName)
	if err != nil {
		name = "test.sh"
	}
	tmpDir, err := os.MkdirTemp("", "ubuntu-updater-test-*")
	if err != nil {
		return nil, "", err
	}
	defer os.RemoveAll(tmpDir)

	tmpPath, err := SaveScript(tmpDir, name, content)
	if err != nil {
		return nil, "", err
	}
	return TestScriptFile(ctx, tmpPath)
}

// TestScriptFile runs `<scriptPath> check` and returns parsed items + raw stdout/stderr.
func TestScriptFile(ctx context.Context, scriptPath string) ([]model.AppItem, string, error) {
	sctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(sctx, scriptPath, "check")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()

	rawOut := strings.TrimSpace(stdout.String())
	rawErr := strings.TrimSpace(stderr.String())
	combined := rawOut
	if rawErr != "" {
		if combined != "" {
			combined += "\n"
		}
		combined += "[stderr] " + rawErr
	}
	if runErr != nil {
		if rawErr != "" {
			return nil, combined, fmt.Errorf("%s", rawErr)
		}
		return nil, combined, runErr
	}
	items, err := ParseScriptCheckOutput(scriptPath, stdout.Bytes())
	return items, combined, err
}
