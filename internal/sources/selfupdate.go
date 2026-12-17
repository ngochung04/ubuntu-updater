package sources

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"ubuntu-updater/internal/model"
	"ubuntu-updater/internal/netutil"
)

const DefaultSelfUpdateRepo = "ngochung04/ubuntu-updater"

type SelfUpdateSource struct {
	currentVersion string
	repo           string
	httpClient     *http.Client
	noRedirect     *http.Client
}

func NewSelfUpdateSource(currentVersion string, hc, nrc *http.Client) *SelfUpdateSource {
	repo := strings.TrimSpace(os.Getenv("UBUNTU_UPDATER_REPO"))
	if repo == "" {
		repo = DefaultSelfUpdateRepo
	}
	return &SelfUpdateSource{
		currentVersion: currentVersion,
		repo:           repo,
		httpClient:     hc,
		noRedirect:     nrc,
	}
}

func (s *SelfUpdateSource) Name() string { return "self-update" }

func (s *SelfUpdateSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	exePath, err := os.Executable()
	if err != nil {
		return nil, nil
	}
	if real, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = real
	}

	cur := model.NormalizeVersion(s.currentVersion)
	if cur == "" {
		cur = "0.1.0"
	}
	tag, err := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, s.repo)
	if err != nil {
		// Repo has no releases yet or offline: report current version cleanly without noisy errors.
		return []model.AppItem{{
			ID:               "self:ubuntu-updater",
			Name:             "Ubuntu Updater",
			Group:            model.GroupManualDeb,
			Source:           "self",
			InstalledVersion: cur,
			LatestVersion:    cur,
			Status:           model.StatusUpToDate,
			CanUpdate:        false,
			Detail:           fmt.Sprintf("%s (GitHub %s)", exePath, s.repo),
		}}, nil
	}

	latest := model.NormalizeVersion(tag)
	assetName := fmt.Sprintf("ubuntu-updater-linux-%s", runtime.GOARCH)
	dlURL := fmt.Sprintf("https://github.com/%s/releases/download/%s/%s", s.repo, tag, assetName)
	sumsURL := fmt.Sprintf("https://github.com/%s/releases/download/%s/SHA256SUMS", s.repo, tag)

	status := model.StatusUpToDate
	canUpdate := false
	detail := fmt.Sprintf("%s (GitHub %s)", exePath, s.repo)
	if model.IsNewer(cur, latest) {
		status = model.StatusOutdated
		if isWritableDir(filepath.Dir(exePath)) {
			canUpdate = true
		} else {
			detail = fmt.Sprintf("%s (không có quyền ghi — cập nhật thủ công từ GitHub)", exePath)
		}
	}

	return []model.AppItem{{
		ID:               "self:ubuntu-updater",
		Name:             "Ubuntu Updater",
		Group:            model.GroupManualDeb,
		Source:           "self",
		InstalledVersion: cur,
		LatestVersion:    latest,
		Status:           status,
		CanUpdate:        canUpdate,
		NeedsRoot:        false,
		Detail:           detail,
		ActionURL:        fmt.Sprintf("https://github.com/%s/releases/tag/%s", s.repo, tag),
		Meta: map[string]string{
			"tag":           tag,
			"asset_name":    assetName,
			"download_url":  dlURL,
			"checksums_url": sumsURL,
			"exe_path":      exePath,
		},
	}}, nil
}

// ParseSHA256Sums extracts the lowercase hex digest for assetName from a SHA256SUMS file.
func ParseSHA256Sums(content, assetName string) string {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) >= 2 {
			name := strings.TrimPrefix(fields[1], "*")
			if name == assetName && len(fields[0]) == 64 {
				return strings.ToLower(fields[0])
			}
		}
	}
	return ""
}

// UpdateSelf downloads the new release binary, verifies ELF magic & optional SHA-256,
// and atomically replaces exePath on the same filesystem.
func UpdateSelf(ctx context.Context, client *http.Client, item model.AppItem, logFn model.LogFunc) error {
	dlURL := item.Meta["download_url"]
	sumsURL := item.Meta["checksums_url"]
	assetName := item.Meta["asset_name"]
	exePath := item.Meta["exe_path"]
	tag := item.Meta["tag"]

	if dlURL == "" || exePath == "" {
		return fmt.Errorf("thiếu thông tin tải bản mới cho Ubuntu Updater")
	}

	stage := filepath.Join(filepath.Dir(exePath), ".ubuntu-updater.new")
	_ = os.Remove(stage)
	defer os.Remove(stage)

	if logFn != nil {
		logFn(fmt.Sprintf("Đang tải Ubuntu Updater %s từ %s...", tag, dlURL))
	}
	lastPct := -1
	dlClient := client
	if dlClient == nil {
		dlClient = &http.Client{Timeout: 0}
	}
	err := netutil.DownloadToFile(ctx, dlClient, dlURL, stage, func(dl, total int64) {
		if logFn != nil && total > 0 {
			pct := int(dl * 100 / total)
			if pct > 100 {
				pct = 100
			}
			if pct != lastPct && (pct == 100 || pct-lastPct >= 2) {
				lastPct = pct
				logFn(fmt.Sprintf("PROGRESS:%d Đang tải Ubuntu Updater (%.1f / %.1f MB)", pct, float64(dl)/1048576, float64(total)/1048576))
			}
		}
	})
	if err != nil {
		return err
	}

	// Verify valid Linux ELF binary (blocks HTML error pages from overwriting executable).
	if err := verifyELFFile(stage); err != nil {
		return err
	}

	// Verify SHA-256 when SHA256SUMS is published on the release.
	if sumsURL != "" && assetName != "" {
		if sumsText, serr := netutil.FetchText(ctx, client, sumsURL); serr == nil {
			if wantHash := ParseSHA256Sums(sumsText, assetName); wantHash != "" {
				gotHash, herr := fileSHA256(stage)
				if herr != nil {
					return herr
				}
				if gotHash != wantHash {
					return fmt.Errorf("sai mã kiểm tra SHA-256 (tải về: %s, kỳ vọng: %s)", gotHash, wantHash)
				}
				if logFn != nil {
					logFn("Đã xác thực SHA-256 hợp lệ.")
				}
			}
		}
	}

	if err := os.Chmod(stage, 0o755); err != nil {
		return err
	}
	if err := os.Rename(stage, exePath); err != nil {
		return fmt.Errorf("không thể thay thế binary tại %s: %w", exePath, err)
	}
	if logFn != nil {
		logFn(fmt.Sprintf("Đã cập nhật Ubuntu Updater lên %s tại %s — hãy đóng và mở lại app để dùng bản mới!", tag, exePath))
	}
	return nil
}

func verifyELFFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	hdr := make([]byte, 4)
	if _, err := io.ReadFull(f, hdr); err != nil {
		return fmt.Errorf("file tải về quá ngắn hoặc hỏng: %w", err)
	}
	if !bytes.Equal(hdr, []byte{0x7f, 'E', 'L', 'F'}) {
		return fmt.Errorf("file tải về không phải binary Linux ELF hợp lệ")
	}
	return nil
}

func fileSHA256(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
