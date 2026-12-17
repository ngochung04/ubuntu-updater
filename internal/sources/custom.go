package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"ubuntu-updater/internal/model"
	"ubuntu-updater/internal/netutil"
	"ubuntu-updater/internal/priv"
)

type CustomAppRule struct {
	Name       string `json:"name"`
	GitHubRepo string `json:"github_repo,omitempty"`
	VersionCmd string `json:"version_cmd,omitempty"`
	UpdateCmd  string `json:"update_cmd,omitempty"`
}

type CustomSource struct {
	home       string
	noRedirect *http.Client
}

func NewCustomSource(home string, nrc *http.Client) *CustomSource {
	return &CustomSource{home: home, noRedirect: nrc}
}

func (s *CustomSource) Name() string { return "custom" }

func (s *CustomSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	cfgPath := filepath.Join(s.home, ".config", "ubuntu-updater", "custom.json")
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, nil // optional config file
	}
	var rules []CustomAppRule
	if err := json.Unmarshal(raw, &rules); err != nil {
		return nil, fmt.Errorf("lỗi đọc %s: %w", cfgPath, err)
	}
	var items []model.AppItem
	for _, r := range rules {
		if r.Name == "" {
			continue
		}
		var cur, latest string
		if r.VersionCmd != "" {
			out, _ := exec.CommandContext(ctx, "bash", "-c", r.VersionCmd).CombinedOutput()
			cur = firstSemver(string(out))
		}
		if r.GitHubRepo != "" {
			if tag, err := netutil.FetchGitHubLatestTag(ctx, s.noRedirect, r.GitHubRepo); err == nil {
				latest = model.NormalizeVersion(tag)
			}
		}
		status := model.StatusManual
		canUpdate := r.UpdateCmd != ""
		if latest != "" {
			if model.IsNewer(cur, latest) {
				status = model.StatusOutdated
			} else {
				status = model.StatusUpToDate
				canUpdate = false
			}
		}
		items = append(items, model.AppItem{
			ID:               "custom:" + strings.ToLower(strings.ReplaceAll(r.Name, " ", "-")),
			Name:             r.Name,
			Group:            model.GroupManualDeb,
			Source:           "custom",
			InstalledVersion: cur,
			LatestVersion:    latest,
			Status:           status,
			CanUpdate:        canUpdate,
			Detail:           "custom.json",
			Meta:             map[string]string{"update_cmd": r.UpdateCmd},
		})
	}
	return items, nil
}

func UpdateCustom(ctx context.Context, item model.AppItem, logFn model.LogFunc) error {
	cmd := strings.TrimSpace(item.Meta["update_cmd"])
	if cmd == "" {
		return fmt.Errorf("không có update_cmd cho %s", item.Name)
	}
	return priv.StreamExec(ctx, logFn, "", "", "bash", "-c", cmd)
}
