package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"updeck/internal/model"
	"updeck/internal/sources"
)

func RunCheck(ctx context.Context, mgr *sources.Manager, asJSON bool, out io.Writer) error {
	report := mgr.ScanAll(ctx)
	if asJSON {
		enc := json.NewEncoder(out)
		enc.SetIndent("", "  ")
		return enc.Encode(report)
	}

	var outdated, manual, total int
	for _, it := range report.Items {
		total++
		switch it.Status {
		case model.StatusOutdated:
			outdated++
		case model.StatusManual:
			manual++
		}
	}

	aptMode := "apt"
	if report.HasSafeApt {
		aptMode = "safe-apt"
	}
	cacheStr := "không rõ"
	if report.APTCacheTime != nil {
		cacheStr = report.APTCacheTime.Format("15:04 02/01")
	}

	fmt.Fprintf(out, "Updeck — Đã quét %d app trong %.1fs (%d có bản mới, %d thủ công) · APT: %s (cache %s)\n",
		total, report.DurationSec, outdated, manual, aptMode, cacheStr)

	if outdated == 0 {
		fmt.Fprintln(out, "Tất cả các ứng dụng kiểm tra được đều đã ở bản mới nhất.")
	} else {
		fmt.Fprintln(out, "\nCác bản cập nhật hiện có:")
		tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
		fmt.Fprintln(tw, "ỨNG DỤNG\tHIỆN TẠI\tBẢN MỚI\tNGUỒN\tGHI CHÚ")
		for _, it := range report.Items {
			if it.Status != model.StatusOutdated {
				continue
			}
			note := it.Detail
			if it.BlockedBySafeApt {
				note = "[safe-apt chặn cài lẻ]"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\n", it.Name, orDash(it.InstalledVersion), orDash(it.LatestVersion), it.Source, note)
		}
		_ = tw.Flush()
	}

	if len(report.Errors) > 0 {
		fmt.Fprintln(out, "\nCảnh báo nguồn quét:")
		for _, e := range report.Errors {
			fmt.Fprintf(out, "  - %s: %s\n", e.Source, e.Message)
		}
	}
	return nil
}

func orDash(s string) string {
	if strings.TrimSpace(s) == "" {
		return "-"
	}
	return s
}

func RunDiscoverCLI(ctx context.Context, home string, out io.Writer) error {
	added, cfgPath, err := sources.DiscoverAndSaveCLIs(ctx, home)
	if err != nil {
		return err
	}
	if len(added) == 0 {
		fmt.Fprintf(out, "Không phát hiện thêm CLI mới nào (cấu hình hiện tại: %s).\n", cfgPath)
		return nil
	}
	fmt.Fprintf(out, "Đã phát hiện và thêm %d CLI vào %s:\n", len(added), cfgPath)
	tw := tabwriter.NewWriter(out, 0, 2, 2, ' ', 0)
	fmt.Fprintln(tw, "CLI\tCHECK\tUPDATE")
	for _, c := range added {
		chk := c.CheckCmd
		if chk == "" && c.GitHub != "" {
			chk = "github:" + c.GitHub
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\n", c.Bin, orDash(chk), orDash(c.UpdateCmd))
	}
	_ = tw.Flush()
	return nil
}
