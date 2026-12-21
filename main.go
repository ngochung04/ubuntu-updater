package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"runtime/debug"

	"updeck/internal/cli"
	"updeck/internal/config"
	"updeck/internal/envpath"
	"updeck/internal/selfinstall"
	"updeck/internal/sources"
	"updeck/internal/ui"
)

var appVersion = "0.2.0"

func main() {
	// Keep Go heap compact and return freed memory aggressively.
	debug.SetGCPercent(25)
	debug.SetMemoryLimit(24 << 20)
	if os.Getenv("MALLOC_ARENA_MAX") == "" {
		_ = os.Setenv("MALLOC_ARENA_MAX", "2")
	}

	envpath.EnsureUserPATH("")
	config.MigrateLegacyConfig("")

	checkFlag := flag.Bool("check", false, "Quét tất cả ứng dụng và in kết quả ra terminal (không mở GUI)")
	jsonFlag := flag.Bool("json", false, "Xuất kết quả quét dưới dạng JSON")
	discoverCLIFlag := flag.Bool("discover-cli", false, "Tự quét các CLI rời trên máy và lưu cấu hình vào ~/.config/updeck/clis.json")
	installFlag := flag.Bool("install", false, "Tự cài đặt binary vào ~/.local/bin, tạo shortcut menu và script mặc định")
	uninstallFlag := flag.Bool("uninstall", false, "Gỡ bỏ binary khỏi ~/.local/bin và shortcut menu (giữ lại cấu hình)")
	verFlag := flag.Bool("version", false, "Hiển thị phiên bản updeck")
	flag.Parse()

	if *verFlag {
		fmt.Printf("updeck %s\n", appVersion)
		return
	}
	if *discoverCLIFlag {
		if err := cli.RunDiscoverCLI(context.Background(), "", os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "Lỗi quét CLI: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if *installFlag {
		if err := selfinstall.Install("", "", os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "Lỗi cài đặt: %v\n", err)
			os.Exit(1)
		}
		return
	}
	if *uninstallFlag {
		if err := selfinstall.Uninstall("", os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "Lỗi gỡ cài đặt: %v\n", err)
			os.Exit(1)
		}
		return
	}

	mgr := sources.NewManager(appVersion)

	if *checkFlag || *jsonFlag {
		if err := cli.RunCheck(context.Background(), mgr, *jsonFlag, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "Lỗi: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// Disable GL/Vulkan/Mesa/libLLVM GPU drivers for a lightweight 2D desktop utility.
	// Cuts GTK 4.14 PSS from ~80 MiB down to ~20-25 MiB with zero visual trade-off.
	if os.Getenv("GSK_RENDERER") == "" {
		_ = os.Setenv("GSK_RENDERER", "cairo")
	}
	if os.Getenv("GDK_DEBUG") == "" {
		_ = os.Setenv("GDK_DEBUG", "gl-disable,vulkan-disable")
	}
	if os.Getenv("GDK_DISABLE") == "" {
		_ = os.Setenv("GDK_DISABLE", "gl,vulkan")
	}

	os.Exit(ui.Run(mgr, appVersion))
}
