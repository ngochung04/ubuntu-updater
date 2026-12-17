package sources

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"

	"ubuntu-updater/internal/model"
	"ubuntu-updater/internal/netutil"
)

type JetBrainsSource struct {
	home   string
	client *http.Client
}

func NewJetBrainsSource(home string, client *http.Client) *JetBrainsSource {
	return &JetBrainsSource{home: home, client: client}
}

func (s *JetBrainsSource) Name() string { return "jetbrains" }

type jetbrainsProductInfo struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	ProductCode string `json:"productCode"`
}

// JetBrainsAPICode maps product-info.json productCode to JetBrains Data Services API code.
func JetBrainsAPICode(productCode string) string {
	switch productCode {
	case "IU":
		return "IIU"
	case "IC":
		return "IIC"
	case "PY":
		return "PCP"
	case "PC":
		return "PCC"
	case "DB":
		return "DG"
	default:
		return productCode
	}
}

func ParseJetBrainsReleaseJSON(apiCode string, raw []byte) (version, downloadURL string, err error) {
	var payload map[string][]struct {
		Version   string `json:"version"`
		Downloads map[string]struct {
			Link string `json:"link"`
		} `json:"downloads"`
	}
	if err := json.Unmarshal(raw, &payload); err != nil {
		return "", "", err
	}
	list := payload[apiCode]
	if len(list) == 0 {
		return "", "", fmt.Errorf("không thấy bản phát hành JetBrains cho %s", apiCode)
	}
	rel := list[0]
	key := "linux"
	if runtime.GOARCH == "arm64" {
		if _, ok := rel.Downloads["linuxARM64"]; ok {
			key = "linuxARM64"
		}
	}
	return rel.Version, rel.Downloads[key].Link, nil
}

func (s *JetBrainsSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	patterns := []string{
		filepath.Join(s.home, "Applications", "*", "product-info.json"),
		filepath.Join(s.home, ".local", "share", "JetBrains", "Toolbox", "apps", "*", "*", "product-info.json"),
	}
	var found []string
	for _, pat := range patterns {
		if m, err := filepath.Glob(pat); err == nil {
			found = append(found, m...)
		}
	}
	if len(found) == 0 {
		return nil, nil
	}

	var items []model.AppItem
	for _, infoPath := range found {
		raw, err := os.ReadFile(infoPath)
		if err != nil {
			continue
		}
		var pi jetbrainsProductInfo
		if err := json.Unmarshal(raw, &pi); err != nil || pi.ProductCode == "" || pi.Version == "" {
			continue
		}
		apiCode := JetBrainsAPICode(pi.ProductCode)
		u := fmt.Sprintf("https://data.services.jetbrains.com/products/releases?code=%s&latest=true&type=release", apiCode)
		body, err := netutil.FetchText(ctx, s.client, u)
		if err != nil {
			continue
		}
		latest, dlURL, err := ParseJetBrainsReleaseJSON(apiCode, []byte(body))
		if err != nil {
			continue
		}
		status := model.StatusUpToDate
		detail := filepath.Dir(infoPath)
		if model.IsNewer(pi.Version, latest) {
			status = model.StatusOutdated
			detail = fmt.Sprintf("%s (mở link tải để cập nhật an toàn)", filepath.Dir(infoPath))
		}
		items = append(items, model.AppItem{
			ID:               "jetbrains:" + apiCode,
			Name:             pi.Name,
			Group:            model.GroupManualDeb,
			Source:           "jetbrains",
			InstalledVersion: pi.Version,
			LatestVersion:    latest,
			Status:           status,
			CanUpdate:        false,
			NeedsRoot:        false,
			Detail:           detail,
			ActionURL:        dlURL,
		})
	}
	return items, nil
}
