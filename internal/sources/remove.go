package sources

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"updeck/internal/model"
	"updeck/internal/priv"
)

// RemovePlan says how to uninstall one item.
type RemovePlan struct {
	Argv    []string
	Root    bool
	AptPkg  string // set for APT/.deb removals: simulated first, run via safe-apt when present
	File    string // set when a lone binary is deleted: ownership is checked first
	Warning string
}

// PlanRemove reports whether item can be uninstalled. It runs no commands, so the UI
// can call it for every row.
func PlanRemove(it model.AppItem) (RemovePlan, bool) {
	// Drop-in scripts choose their own source name, so test script_path before Source.
	if sp := it.Meta["script_path"]; sp != "" {
		if filepath.Base(sp) != "local-deb.sh" {
			return RemovePlan{}, false
		}
		return aptRemovePlan(it.Meta["script_item_id"])
	}

	pkg := it.Meta["pkg"]
	user := func(argv ...string) (RemovePlan, bool) {
		if pkg == "" || strings.HasPrefix(pkg, "-") {
			return RemovePlan{}, false
		}
		return RemovePlan{Argv: append(argv, pkg)}, true
	}

	switch it.Source {
	case "apt":
		if it.ID == "apt:system-bundle" {
			return RemovePlan{}, false
		}
		return aptRemovePlan(pkg)
	case "snap":
		if isSnapRuntime(pkg) {
			return RemovePlan{}, false
		}
		p, ok := user("snap", "remove")
		p.Root = ok
		p.Warning = "Snap sẽ xóa cả dữ liệu của app (snapd có thể giữ bản sao lưu tạm thời)."
		return p, ok
	case "bun -g":
		return user("bun", "remove", "-g")
	case "npm -g":
		if pkg == "npm" || pkg == "corepack" {
			return RemovePlan{}, false
		}
		return user("npm", "uninstall", "-g")
	case "pipx":
		return user("pipx", "uninstall")
	case "uv tool":
		return user("uv", "tool", "uninstall")
	case "cli":
		return cliRemovePlan(it)
	}
	return RemovePlan{}, false
}

func aptRemovePlan(pkg string) (RemovePlan, bool) {
	// safe-apt's deny list applies even on machines without safe-apt.
	if !priv.IsValidSafeAptPkg(pkg) || priv.IsSafeAptDenied(pkg) {
		return RemovePlan{}, false
	}
	return RemovePlan{
		Argv:   []string{"env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "remove", "-y", "--", pkg},
		Root:   true,
		AptPkg: pkg,
	}, true
}

func cliRemovePlan(it model.AppItem) (RemovePlan, bool) {
	tool := strings.ToLower(it.Meta["tool"])
	if tool == "updeck" {
		return RemovePlan{}, false
	}
	if tool == "rustup" {
		name := strings.TrimPrefix(it.ID, "cli:rustup:")
		if name == "rustup" {
			return RemovePlan{
				Argv:    []string{"rustup", "self", "uninstall", "-y"},
				Warning: "Gỡ rustup sẽ xóa TOÀN BỘ toolchain Rust và các CLI trong ~/.cargo.",
			}, true
		}
		if name == it.ID || name == "" || strings.HasPrefix(name, "-") {
			return RemovePlan{}, false
		}
		return RemovePlan{Argv: []string{"rustup", "toolchain", "uninstall", name}}, true
	}

	if cmd := it.Meta["remove_cmd"]; cmd != "" {
		argv := strings.Fields(cmd)
		if needsShell(cmd) {
			argv = []string{"bash", "-c", cmd}
		}
		return RemovePlan{Argv: argv, Root: it.NeedsRoot}, true
	}

	// Deleting only the binary would leave ollama's service and bun's global packages behind.
	path := it.Meta["bin_path"]
	if tool == "ollama" || tool == "bun" || !filepath.IsAbs(path) {
		return RemovePlan{}, false
	}
	real := path
	if r, err := filepath.EvalSymlinks(path); err == nil {
		real = r
	}
	if isManagedForeignPath(real) || strings.Contains(real, "/.local/share/uv/tools/") {
		return RemovePlan{}, false
	}
	p := RemovePlan{
		Argv:    []string{"rm", "-f", "--", path},
		Root:    !isWritableDir(filepath.Dir(path)),
		File:    path,
		Warning: "Chỉ xóa file chạy. Dữ liệu và cấu hình được giữ lại.",
	}
	return p, true
}

// Command is the line shown to the user before anything runs.
func (p RemovePlan) Command() string {
	if p.AptPkg != "" && priv.HasSafeApt() {
		return "sudo safe-apt remove " + p.AptPkg
	}
	cmd := strings.Join(p.Argv, " ")
	if len(p.Argv) == 3 && p.Argv[0] == "bash" && p.Argv[1] == "-c" {
		cmd = p.Argv[2]
		if p.Root {
			cmd = "bash -c " + priv.ShellQuote(cmd)
		}
	}
	if p.Root {
		cmd = "pkexec " + cmd
	}
	return cmd
}

// ParseAptSimulation reads `apt-get -s remove` output.
func ParseAptSimulation(out string) (removed, installed []string) {
	for _, line := range strings.Split(out, "\n") {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		switch f[0] {
		case "Remv":
			removed = append(removed, f[1])
		case "Inst":
			installed = append(installed, f[1])
		}
	}
	return removed, installed
}

// PrepareRemove does the slow checks behind the confirmation dialog and returns its details.
func PrepareRemove(ctx context.Context, p RemovePlan) (string, error) {
	if p.File != "" {
		real, err := filepath.EvalSymlinks(p.File)
		if err != nil {
			real = p.File
		}
		if isDpkgOwned(ctx, p.File) || isDpkgOwned(ctx, real) {
			return "", fmt.Errorf("%s thuộc một gói APT, hãy gỡ gói đó", p.File)
		}
		if real != p.File {
			return "Chỉ xóa liên kết, giữ nguyên: " + real, nil
		}
		return "", nil
	}
	if p.AptPkg == "" {
		return "", nil
	}

	cmd := exec.CommandContext(ctx, "apt-get", "-s", "remove", "--", p.AptPkg)
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("không mô phỏng được lệnh gỡ: %s", strings.TrimSpace(string(out)))
	}
	removed, installed := ParseAptSimulation(string(out))
	if len(removed) == 0 {
		return "", fmt.Errorf("APT không có gì để gỡ cho %s", p.AptPkg)
	}
	for _, pkg := range removed {
		if priv.IsSafeAptDenied(pkg) {
			return "", fmt.Errorf("gỡ %s sẽ kéo theo gói hệ thống %s", p.AptPkg, pkg)
		}
	}
	detail := fmt.Sprintf("Sẽ gỡ %d gói: %s", len(removed), strings.Join(removed, ", "))
	if len(installed) > 0 {
		detail += fmt.Sprintf("\nSẽ cài thêm %d gói: %s", len(installed), strings.Join(installed, ", "))
	}
	return detail, nil
}

// RunRemove executes a plan, elevating only when it has to.
func RunRemove(ctx context.Context, p RemovePlan, askPass model.PasswordProvider, logFn model.LogFunc) error {
	if len(p.Argv) == 0 {
		return fmt.Errorf("không có lệnh gỡ")
	}
	if p.AptPkg != "" && priv.HasSafeApt() {
		return priv.RunSafeApt(ctx, askPass, logFn, "remove", p.AptPkg)
	}
	if p.Root {
		quoted := make([]string, len(p.Argv))
		for i, a := range p.Argv {
			quoted[i] = priv.ShellQuote(a)
		}
		return priv.RunPkexecBatch(ctx, logFn, []string{strings.Join(quoted, " ")})
	}
	if logFn != nil {
		logFn("$ " + p.Command())
	}
	return priv.StreamExec(ctx, logFn, "", "", p.Argv[0], p.Argv[1:]...)
}
