package netutil

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const userAgent = "ubuntu-updater/1.0"

// DefaultClient returns a shared HTTP client with sensible timeouts.
func DefaultClient() *http.Client {
	return &http.Client{Timeout: 15 * time.Second}
}

// NoRedirectClient returns an HTTP client that stops at 3xx responses so callers
// can inspect the Location header (used for zero-quota GitHub release checks).
func NoRedirectClient() *http.Client {
	return &http.Client{
		Timeout: 12 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// FetchGitHubLatestTag resolves the latest release tag via HEAD /releases/latest
// without consuming GitHub REST API quota.
func FetchGitHubLatestTag(ctx context.Context, client *http.Client, repo string) (string, error) {
	return FetchGitHubLatestTagFromURL(ctx, client, fmt.Sprintf("https://github.com/%s/releases/latest", repo))
}

func FetchGitHubLatestTagFromURL(ctx context.Context, client *http.Client, releaseURL string) (string, error) {
	if client == nil {
		client = NoRedirectClient()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, releaseURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 300 || resp.StatusCode >= 400 {
		return "", fmt.Errorf("không tìm thấy redirect release (HTTP %d)", resp.StatusCode)
	}
	loc := resp.Header.Get("Location")
	const marker = "/releases/tag/"
	idx := strings.Index(loc, marker)
	if idx < 0 {
		return "", fmt.Errorf("location không chứa tag release: %q", loc)
	}
	tag := loc[idx+len(marker):]
	if q := strings.IndexAny(tag, "?#"); q >= 0 {
		tag = tag[:q]
	}
	tag = strings.TrimRight(tag, "/")
	if decoded, err := url.PathUnescape(tag); err == nil {
		tag = decoded
	}
	if tag == "" {
		return "", fmt.Errorf("tag release rỗng từ %q", loc)
	}
	return tag, nil
}

// FetchNPMLatest queries the npm registry latest dist-tag version for pkg.
func FetchNPMLatest(ctx context.Context, client *http.Client, pkg string) (string, error) {
	return FetchNPMLatestFromBase(ctx, client, "https://registry.npmjs.org", pkg)
}

func FetchNPMLatestFromBase(ctx context.Context, client *http.Client, baseURL, pkg string) (string, error) {
	if client == nil {
		client = DefaultClient()
	}
	u := fmt.Sprintf("%s/%s/latest", strings.TrimRight(baseURL, "/"), pkg)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("npm %s: HTTP %d", pkg, resp.StatusCode)
	}
	var payload struct {
		Version string `json:"version"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&payload); err != nil {
		return "", err
	}
	if payload.Version == "" {
		return "", fmt.Errorf("npm %s: thiếu version", pkg)
	}
	return payload.Version, nil
}

// FetchPyPILatest queries PyPI JSON metadata for the latest version of pkg.
func FetchPyPILatest(ctx context.Context, client *http.Client, pkg string) (string, error) {
	return FetchPyPILatestFromBase(ctx, client, "https://pypi.org", pkg)
}

func FetchPyPILatestFromBase(ctx context.Context, client *http.Client, baseURL, pkg string) (string, error) {
	if client == nil {
		client = DefaultClient()
	}
	u := fmt.Sprintf("%s/pypi/%s/json", strings.TrimRight(baseURL, "/"), url.PathEscape(pkg))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("pypi %s: HTTP %d", pkg, resp.StatusCode)
	}
	var payload struct {
		Info struct {
			Version string `json:"version"`
		} `json:"info"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&payload); err != nil {
		return "", err
	}
	if payload.Info.Version == "" {
		return "", fmt.Errorf("pypi %s: thiếu version", pkg)
	}
	return payload.Info.Version, nil
}

// FetchText retrieves a text/HTML/XML/JSON body up to 8 MiB.
func FetchText(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	if client == nil {
		client = DefaultClient()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GET %s: HTTP %d", rawURL, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// DownloadToFile streams rawURL into destPath atomically via a .part temp file.
func DownloadToFile(ctx context.Context, client *http.Client, rawURL, destPath string, onProgress func(downloaded, total int64)) error {
	if client == nil {
		client = &http.Client{Timeout: 0} // bounded by ctx for large tarballs/debs
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tải %s thất bại: HTTP %d", rawURL, resp.StatusCode)
	}

	partPath := destPath + ".part"
	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(partPath)
		}
	}()

	buf := make([]byte, 64*1024)
	var downloaded int64
	total := resp.ContentLength
	lastReport := time.Now()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			downloaded += int64(n)
			if onProgress != nil && time.Since(lastReport) >= 400*time.Millisecond {
				onProgress(downloaded, total)
				lastReport = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if onProgress != nil {
		onProgress(downloaded, total)
	}
	if err := f.Close(); err != nil {
		return err
	}
	cleanup = false
	if err := os.Rename(partPath, destPath); err != nil {
		_ = os.Remove(partPath)
		return err
	}
	return nil
}
