package sources

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"

	"ubuntu-updater/internal/model"
)

type SnapSource struct{}

func NewSnapSource() *SnapSource { return &SnapSource{} }
func (s *SnapSource) Name() string { return "snap" }

type snapEntry struct {
	Name    string
	Version string
	Rev     string
}

func ParseSnapList(output string) []snapEntry {
	var out []snapEntry
	lines := strings.Split(output, "\n")
	for i, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || i == 0 && strings.HasPrefix(line, "Name") {
			continue
		}
		if strings.HasPrefix(line, "WARNING:") || strings.HasPrefix(line, "All snaps") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 && fields[0] != "Name" {
			rev := ""
			if len(fields) >= 3 {
				rev = fields[2]
			}
			out = append(out, snapEntry{Name: fields[0], Version: fields[1], Rev: rev})
		}
	}
	return out
}

func isSnapRuntime(name string) bool {
	if name == "bare" || name == "snapd" || name == "gtk-common-themes" {
		return true
	}
	for _, prefix := range []string{"core", "gnome-", "mesa-", "kf5-", "kf6-", "qt"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return false
}

func (s *SnapSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	if _, err := exec.LookPath("snap"); err != nil {
		return nil, nil
	}

	listCmd := exec.CommandContext(ctx, "snap", "list")
	listCmd.Env = append(os.Environ(), "LC_ALL=C")
	listOut, err := listCmd.Output()
	if err != nil {
		return nil, err
	}
	installed := ParseSnapList(string(listOut))

	refCmd := exec.CommandContext(ctx, "snap", "refresh", "--list")
	refCmd.Env = append(os.Environ(), "LC_ALL=C")
	refOut, _ := refCmd.CombinedOutput()
	refreshMap := make(map[string]snapEntry)
	for _, r := range ParseSnapList(string(refOut)) {
		refreshMap[r.Name] = r
	}

	var items []model.AppItem
	for _, inst := range installed {
		if ref, ok := refreshMap[inst.Name]; ok {
			curVer := inst.Version
			newVer := ref.Version
			if curVer == newVer && ref.Rev != "" {
				if inst.Rev != "" {
					curVer = inst.Version + " (r" + inst.Rev + ")"
				}
				newVer = ref.Version + " (r" + ref.Rev + ")"
			}
			items = append(items, model.AppItem{
				ID:               "snap:" + inst.Name,
				Name:             inst.Name,
				Group:            model.GroupSystem,
				Source:           "snap",
				InstalledVersion: curVer,
				LatestVersion:    newVer,
				Status:           model.StatusOutdated,
				CanUpdate:        true,
				NeedsRoot:        true,
				Detail:           "Snap Store",
				Meta:             map[string]string{"pkg": inst.Name},
			})
			continue
		}
		if isSnapRuntime(inst.Name) {
			continue
		}
		items = append(items, model.AppItem{
			ID:               "snap:" + inst.Name,
			Name:             inst.Name,
			Group:            model.GroupSystem,
			Source:           "snap",
			InstalledVersion: inst.Version,
			LatestVersion:    inst.Version,
			Status:           model.StatusUpToDate,
			CanUpdate:        false,
			NeedsRoot:        true,
			Detail:           "Snap Store",
			Meta:             map[string]string{"pkg": inst.Name},
		})
	}
	return items, nil
}

type FwupdSource struct{}

func NewFwupdSource() *FwupdSource { return &FwupdSource{} }
func (s *FwupdSource) Name() string { return "fwupd" }

type fwupdPayload struct {
	Devices []struct {
		Name     string `json:"Name"`
		Version  string `json:"Version"`
		Releases []struct {
			Version string `json:"Version"`
		} `json:"Releases"`
	} `json:"Devices"`
}

func ParseFwupdJSON(data []byte) []model.AppItem {
	var p fwupdPayload
	if err := json.Unmarshal(data, &p); err != nil {
		return nil
	}
	var items []model.AppItem
	for _, dev := range p.Devices {
		if len(dev.Releases) == 0 {
			continue
		}
		latest := dev.Releases[0].Version
		if latest == "" || !model.IsNewer(dev.Version, latest) {
			continue
		}
		items = append(items, model.AppItem{
			ID:               "fwupd:" + strings.ToLower(strings.ReplaceAll(dev.Name, " ", "-")),
			Name:             "Firmware: " + dev.Name,
			Group:            model.GroupSystem,
			Source:           "fwupd",
			InstalledVersion: dev.Version,
			LatestVersion:    latest,
			Status:           model.StatusOutdated,
			CanUpdate:        true,
			NeedsRoot:        true,
			Detail:           "fwupdmgr",
		})
	}
	return items
}

func (s *FwupdSource) Scan(ctx context.Context) ([]model.AppItem, error) {
	if _, err := exec.LookPath("fwupdmgr"); err != nil {
		return nil, nil
	}
	// Exit code 2 means no updates available; parse JSON regardless.
	out, _ := exec.CommandContext(ctx, "fwupdmgr", "get-updates", "--json").Output()
	return ParseFwupdJSON(out), nil
}
