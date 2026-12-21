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

	"updeck/internal/model"
	"updeck/internal/priv"
)

type ScriptsSource struct {
	dir string
}

func ScriptsDir(home string) string {
	if env := strings.TrimSpace(os.Getenv("UPDECK_SCRIPTS_DIR")); env != "" {
		return env
	}
	if env := strings.TrimSpace(os.Getenv("UBUNTU_UPDATER_SCRIPTS_DIR")); env != "" {
		return env
	}
	return filepath.Join(home, ".config", "updeck", "scripts")
}

func NewScriptsSource(home string) *ScriptsSource {
	dir := ScriptsDir(home)
	// Seed default scripts on first run so the standalone binary works on any Ubuntu machine.
	if strings.TrimSpace(os.Getenv("UPDECK_SCRIPTS_DIR")) == "" && strings.TrimSpace(os.Getenv("UBUNTU_UPDATER_SCRIPTS_DIR")) == "" {
		_ = EnsureDefaultScripts(dir)
	}
	return &ScriptsSource{dir: dir}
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

const ScriptContractGuide = `CHUẨN BẮT BUỘC ĐỂ SCRIPT CHẠY VỚI UPDECK:
1. Dòng đầu tiên phải có shebang hợp lệ (vd: #!/usr/bin/env bash hoặc #!/usr/bin/env python3).
2. Hỗ trợ đủ 2 tham số:
   • <script> check  → thoát mã 0 trong ≤15s, CHỈ in JSON hợp lệ ra stdout (1 object {...} hoặc mảng [...], in [] nếu app chưa cài). Mọi log debug phải ghi ra stderr (>&2).
   • <script> update [id] → chạy cập nhật tại chỗ, in log ra stdout/stderr. Muốn hiện thanh %, in: PROGRESS:<0-100> <mô tả>
3. Trường JSON bắt buộc: "name" (tên hiển thị). Khuyến nghị: "installed", "latest", "detail", "id".
   Tùy chọn: "can_update" (true/false), "action_url" (nút Tải về ↗), "compare_mode": "base", "needs_root": true.
4. Giữ nguyên đường dẫn & symlink hiện có của app đã cài trên máy.`

const TemplateGitHubRelease = `#!/usr/bin/env bash
# Mẫu kiểm tra bản mới từ GitHub Releases (không tốn API quota)
set -euo pipefail

REPO="owner/repo"
APP_NAME="My App"
BIN_PATH="$HOME/.local/bin/myapp"

case "${1:-}" in
  check)
    [ -x "$BIN_PATH" ] || { echo "[]"; exit 0; }
    cur=$("$BIN_PATH" --version 2>&1 | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -n1 || true)
    tag=$(curl -fsSI --max-time 10 "https://github.com/$REPO/releases/latest" \
      | grep -i '^location:' | sed -E 's|.*/releases/tag/([^[:space:]\r]+).*|\1|' | head -n1 || true)
    latest="${tag#v}"
    printf '{"id":"myapp","name":"%s","installed":"%s","latest":"%s","detail":"%s"}\n' \
      "$APP_NAME" "$cur" "$latest" "$BIN_PATH"
    ;;
  update)
    echo "Đang cập nhật $APP_NAME tại $BIN_PATH..."
    # Ví dụ tiến trình %:
    # echo "PROGRESS:30 Đang tải $APP_NAME (30%)"
    # ... tải và thay thế tại chỗ $BIN_PATH ...
    # echo "PROGRESS:100 Hoàn tất tải $APP_NAME"
    echo "Hãy thay bằng lệnh tải & cập nhật tại chỗ cho $APP_NAME." >&2
    exit 1
    ;;
  *)
    echo "Dùng: $0 check | update" >&2
    exit 1
    ;;
esac
`

const TemplateCLISelfUpdate = `#!/usr/bin/env bash
# Mẫu cho CLI có sẵn lệnh tự update
set -euo pipefail

BIN="mycli"
APP_NAME="My CLI"

case "${1:-}" in
  check)
    command -v "$BIN" >/dev/null 2>&1 || { echo "[]"; exit 0; }
    cur=$("$BIN" --version 2>&1 | head -n1)
    # Nếu không có nguồn kiểm tra version mới, để trống "latest" và đặt "can_update": true (mục Thủ công)
    printf '{"id":"%s","name":"%s","installed":"%s","can_update":true,"detail":"Chạy trực tiếp: %s update"}\n' \
      "$BIN" "$APP_NAME" "$cur" "$BIN"
    ;;
  update)
    exec "$BIN" update
    ;;
  *)
    echo "Dùng: $0 check | update" >&2
    exit 1
    ;;
esac
`

// ScriptValidationResult holds strict contract validation output for the UI editor.
type ScriptValidationResult struct {
	Items    []model.AppItem
	RawOut   string
	Warnings []string
	Err      error
}

// ValidateScriptSyntax checks filename, shebang, basic contract structure, and shell syntax before saving.
func ValidateScriptSyntax(rawName, content string) (warnings []string, err error) {
	if _, err := SanitizeScriptFilename(rawName); err != nil {
		return nil, err
	}
	trimmed := strings.TrimSpace(content)
	if trimmed == "" {
		return nil, fmt.Errorf("nội dung script đang trống")
	}
	firstLine := strings.SplitN(trimmed, "\n", 2)[0]
	if !strings.HasPrefix(firstLine, "#!") {
		return nil, fmt.Errorf("thiếu dòng shebang ở dòng 1 (vd: #!/usr/bin/env bash hoặc #!/usr/bin/env python3)")
	}
	if !strings.Contains(content, "check") {
		return nil, fmt.Errorf("script chưa có nhánh xử lý lệnh 'check'")
	}
	if !strings.Contains(content, "update") {
		warnings = append(warnings, "chưa thấy nhánh xử lý lệnh 'update'")
	}

	// Run shell syntax check for bash/sh scripts.
	var syntaxCmd string
	switch {
	case strings.Contains(firstLine, "bash"):
		syntaxCmd = "bash"
	case strings.HasSuffix(strings.TrimSpace(firstLine), "/sh") || strings.Contains(firstLine, " sh"):
		syntaxCmd = "sh"
	}
	if syntaxCmd != "" {
		tmp, terr := os.CreateTemp("", "updeck-syntax-*.sh")
		if terr == nil {
			tmpPath := tmp.Name()
			defer os.Remove(tmpPath)
			_, _ = tmp.WriteString(strings.ReplaceAll(content, "\r\n", "\n"))
			_ = tmp.Close()
			if out, serr := exec.Command(syntaxCmd, "-n", tmpPath).CombinedOutput(); serr != nil {
				msg := strings.TrimSpace(strings.ReplaceAll(string(out), tmpPath, rawName))
				if msg == "" {
					msg = serr.Error()
				}
				return warnings, fmt.Errorf("lỗi cú pháp %s: %s", syntaxCmd, msg)
			}
		}
	}
	return warnings, nil
}

// ValidateScriptContent performs full contract validation (syntax + live `check` + JSON schema check).
func ValidateScriptContent(ctx context.Context, rawName, content string) ScriptValidationResult {
	warnings, err := ValidateScriptSyntax(rawName, content)
	if err != nil {
		return ScriptValidationResult{Warnings: warnings, Err: err}
	}
	items, rawOut, runErr := TestScriptContent(ctx, rawName, content)
	if runErr != nil {
		return ScriptValidationResult{RawOut: rawOut, Warnings: warnings, Err: runErr}
	}
	for _, it := range items {
		if it.CanUpdate && !strings.Contains(content, "update") {
			warnings = append(warnings, fmt.Sprintf("%s đặt can_update=true nhưng script chưa có nhánh update", it.Name))
		}
	}
	return ScriptValidationResult{Items: items, RawOut: rawOut, Warnings: warnings}
}

const DefaultScriptTemplate = TemplateGitHubRelease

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
	tmpDir, err := os.MkdirTemp("", "updeck-test-*")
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
