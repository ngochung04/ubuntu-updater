package selfinstall

import (
	_ "embed"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ubuntu-updater/internal/sources"
)

//go:embed ubuntu-updater.svg
var appIconSVG []byte

const desktopTemplate = `[Desktop Entry]
Type=Application
Name=Ubuntu Updater
GenericName=Quản lý cập nhật ứng dụng
Comment=Quét và cập nhật tập trung APT, Snap, CLI, global packages và script tùy chỉnh
Exec=%s
Icon=%s
Terminal=false
Categories=System;PackageManager;
StartupNotify=true
StartupWMClass=dev.hungdn.UbuntuUpdater
`

// Install copies srcExe into ~/.local/bin/ubuntu-updater, creates the .desktop launcher,
// and ensures default update scripts exist in ~/.config/ubuntu-updater/scripts/.
func Install(srcExe, home string, out io.Writer) error {
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return err
		}
	}
	if srcExe == "" {
		var err error
		srcExe, err = os.Executable()
		if err != nil {
			return err
		}
	}
	if real, err := filepath.EvalSymlinks(srcExe); err == nil {
		srcExe = real
	}

	binDir := filepath.Join(home, ".local", "bin")
	dstBin := filepath.Join(binDir, "ubuntu-updater")
	appsDir := filepath.Join(home, ".local", "share", "applications")
	dstDesktop := filepath.Join(appsDir, "ubuntu-updater.desktop")
	iconThemeDir := filepath.Join(home, ".local", "share", "icons", "hicolor")
	iconDir := filepath.Join(iconThemeDir, "scalable", "apps")
	dstIcon := filepath.Join(iconDir, "ubuntu-updater.svg")
	scriptsDir := filepath.Join(home, ".config", "ubuntu-updater", "scripts")

	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(appsDir, 0o755); err != nil {
		return err
	}
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		return err
	}

	// Copy binary atomically so replacing a running instance succeeds cleanly on Linux.
	if filepath.Clean(srcExe) != filepath.Clean(dstBin) {
		if err := copyExecutableAtomic(srcExe, dstBin); err != nil {
			return fmt.Errorf("không thể cài binary vào %s: %w", dstBin, err)
		}
	}

	if err := os.WriteFile(dstIcon, appIconSVG, 0o644); err != nil {
		return fmt.Errorf("không thể cài icon vào %s: %w", dstIcon, err)
	}

	desktopContent := fmt.Sprintf(desktopTemplate, dstBin, dstIcon)
	if err := os.WriteFile(dstDesktop, []byte(desktopContent), 0o644); err != nil {
		return fmt.Errorf("không thể tạo file .desktop: %w", err)
	}

	if err := sources.InstallDefaultScripts(scriptsDir, false); err != nil {
		return fmt.Errorf("không thể tạo script mặc định: %w", err)
	}

	refreshDesktopCaches(appsDir, iconThemeDir)

	if out != nil {
		fmt.Fprintf(out, "Đã cài đặt binary:  %s\n", dstBin)
		fmt.Fprintf(out, "Icon ứng dụng:      %s\n", dstIcon)
		fmt.Fprintf(out, "Shortcut menu app:  %s\n", dstDesktop)
		fmt.Fprintf(out, "Thư mục script:     %s\n", scriptsDir)
		if !pathContainsDir(os.Getenv("PATH"), binDir) {
			fmt.Fprintf(out, "Lưu ý: thêm %s vào PATH để gõ thẳng lệnh 'ubuntu-updater'.\n", binDir)
		}
	}
	return nil
}

// Uninstall removes ~/.local/bin/ubuntu-updater and the .desktop shortcut while keeping user config/scripts.
func Uninstall(home string, out io.Writer) error {
	if home == "" {
		var err error
		home, err = os.UserHomeDir()
		if err != nil {
			return err
		}
	}
	dstBin := filepath.Join(home, ".local", "bin", "ubuntu-updater")
	appsDir := filepath.Join(home, ".local", "share", "applications")
	dstDesktop := filepath.Join(appsDir, "ubuntu-updater.desktop")
	iconThemeDir := filepath.Join(home, ".local", "share", "icons", "hicolor")
	dstIcon := filepath.Join(iconThemeDir, "scalable", "apps", "ubuntu-updater.svg")
	cfgDir := filepath.Join(home, ".config", "ubuntu-updater")

	for _, p := range []string{dstBin, dstDesktop, dstIcon} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	refreshDesktopCaches(appsDir, iconThemeDir)
	if out != nil {
		fmt.Fprintf(out, "Đã gỡ bỏ %s và %s.\n", dstBin, dstDesktop)
		fmt.Fprintf(out, "Cấu hình & script cá nhân được giữ nguyên tại: %s\n", cfgDir)
	}
	return nil
}

func refreshDesktopCaches(appsDir, iconThemeDir string) {
	if _, err := exec.LookPath("gtk-update-icon-cache"); err == nil {
		_ = exec.Command("gtk-update-icon-cache", "-f", "-t", iconThemeDir).Run()
	}
	if _, err := exec.LookPath("update-desktop-database"); err == nil {
		_ = exec.Command("update-desktop-database", appsDir).Run()
	}
}

func copyExecutableAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func pathContainsDir(pathEnv, dir string) bool {
	want := filepath.Clean(dir)
	for _, part := range strings.Split(pathEnv, string(os.PathListSeparator)) {
		if part != "" && filepath.Clean(part) == want {
			return true
		}
	}
	return false
}
