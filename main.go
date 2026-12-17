package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"ubuntu-updater/internal/cli"
	"ubuntu-updater/internal/envpath"
	"ubuntu-updater/internal/sources"
	"ubuntu-updater/internal/ui"
)

const appVersion = "0.1.0"

func main() {
	envpath.EnsureUserPATH("")

	checkFlag := flag.Bool("check", false, "Quét tất cả ứng dụng và in kết quả ra terminal (không mở GUI)")
	jsonFlag := flag.Bool("json", false, "Xuất kết quả quét dưới dạng JSON")
	verFlag := flag.Bool("version", false, "Hiển thị phiên bản ubuntu-updater")
	flag.Parse()

	if *verFlag {
		fmt.Printf("ubuntu-updater %s\n", appVersion)
		return
	}

	mgr := sources.NewManager()

	if *checkFlag || *jsonFlag {
		if err := cli.RunCheck(context.Background(), mgr, *jsonFlag, os.Stdout); err != nil {
			fmt.Fprintf(os.Stderr, "Lỗi: %v\n", err)
			os.Exit(1)
		}
		return
	}

	// Avoid loading Vulkan/Mesa/libLLVM GPU drivers for a lightweight desktop utility.
	if os.Getenv("GSK_RENDERER") == "" {
		_ = os.Setenv("GSK_RENDERER", "cairo")
	}

	os.Exit(ui.Run(mgr, appVersion))
}
