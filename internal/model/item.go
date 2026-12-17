package model

import "time"

type Status string

const (
	StatusOutdated Status = "outdated"
	StatusUpToDate Status = "up_to_date"
	StatusManual   Status = "manual"
	StatusLocal    Status = "local"
	StatusUnknown  Status = "unknown"
	StatusError    Status = "error"
)

type Group string

const (
	GroupManualDeb Group = "manual_deb"
	GroupCLI       Group = "cli"
	GroupDevPkg    Group = "dev_pkg"
	GroupSystem    Group = "system"
)

func (g Group) Label() string {
	switch g {
	case GroupManualDeb:
		return "App cài tay & .deb rời"
	case GroupCLI:
		return "CLI & Công cụ Dev"
	case GroupDevPkg:
		return "Global Packages (bun / npm / Python)"
	case GroupSystem:
		return "Hệ thống (APT / Snap / Firmware)"
	default:
		return string(g)
	}
}

func (g Group) Order() int {
	switch g {
	case GroupManualDeb:
		return 0
	case GroupCLI:
		return 1
	case GroupDevPkg:
		return 2
	case GroupSystem:
		return 3
	default:
		return 99
	}
}

type AppItem struct {
	ID               string            `json:"id"`
	Name             string            `json:"name"`
	Group            Group             `json:"group"`
	Source           string            `json:"source"`
	InstalledVersion string            `json:"installed_version"`
	LatestVersion    string            `json:"latest_version,omitempty"`
	Status           Status            `json:"status"`
	CanUpdate        bool              `json:"can_update"`
	NeedsRoot        bool              `json:"needs_root"`
	BlockedBySafeApt bool              `json:"blocked_by_safe_apt,omitempty"`
	Detail           string            `json:"detail,omitempty"`
	ActionURL        string            `json:"action_url,omitempty"`
	Meta             map[string]string `json:"meta,omitempty"`
}

type SourceError struct {
	Source  string `json:"source"`
	Message string `json:"message"`
}

type ScanReport struct {
	ScannedAt    time.Time     `json:"scanned_at"`
	Duration     time.Duration `json:"duration_ns"`
	DurationSec  float64       `json:"duration_sec"`
	APTCacheTime *time.Time    `json:"apt_cache_time,omitempty"`
	HasSafeApt   bool          `json:"has_safe_apt"`
	Items        []AppItem     `json:"items"`
	Errors       []SourceError `json:"errors,omitempty"`
}

type LogFunc func(line string)
type PasswordProvider func() (string, bool)
