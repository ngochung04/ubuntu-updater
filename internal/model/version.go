package model

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	epochRe     = regexp.MustCompile(`^\d+:`)
	tagPrefixRe = regexp.MustCompile(`^(?i)(?:[a-z][a-z0-9._-]*-)?v(\d)`)
	segSplitRe  = regexp.MustCompile(`[.\-_+~]+`)
)

// NormalizeVersion strips common tag prefixes (v, bun-v, cua-driver-rs-v) and
// Debian epochs (e.g. "1:2.43.0" -> "2.43.0").
func NormalizeVersion(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return ""
	}
	s = epochRe.ReplaceAllString(s, "")
	s = tagPrefixRe.ReplaceAllString(s, "$1")
	return strings.TrimSpace(s)
}

// StripDebRevision removes Debian epoch, upstream +dfsg/~ubuntu suffixes, and
// packaging revision (e.g. "4.74.0-227015" -> "4.74.0", "9.4.0-129" -> "9.4.0").
func StripDebRevision(v string) string {
	s := NormalizeVersion(v)
	for _, sep := range []string{"-", "+", "~"} {
		if idx := strings.Index(s, sep); idx > 0 {
			s = s[:idx]
		}
	}
	return strings.TrimSpace(s)
}

// BaseVersion returns the version prefix before "-" (matches app-update base()).
func BaseVersion(v string) string {
	s := NormalizeVersion(v)
	if idx := strings.Index(s, "-"); idx > 0 {
		return s[:idx]
	}
	return s
}

// CompareVersions compares two version strings numerically by segment.
// Returns -1 if a < b, 0 if equal, 1 if a > b.
func CompareVersions(a, b string) int {
	na := NormalizeVersion(a)
	nb := NormalizeVersion(b)
	if na == nb {
		return 0
	}
	pa := splitSegments(na)
	pb := splitSegments(nb)
	maxLen := len(pa)
	if len(pb) > maxLen {
		maxLen = len(pb)
	}
	for i := 0; i < maxLen; i++ {
		sa := "0"
		sb := "0"
		hasA := i < len(pa)
		hasB := i < len(pb)
		if hasA {
			sa = pa[i]
		}
		if hasB {
			sb = pb[i]
		}
		ia, errA := strconv.ParseInt(sa, 10, 64)
		ib, errB := strconv.ParseInt(sb, 10, 64)
		if errA == nil && errB == nil {
			if ia < ib {
				return -1
			}
			if ia > ib {
				return 1
			}
			continue
		}
		if sa != sb {
			if !hasA {
				return -1
			}
			if !hasB {
				return 1
			}
			if sa < sb {
				return -1
			}
			return 1
		}
	}
	return 0
}

func splitSegments(v string) []string {
	if v == "" {
		return nil
	}
	raw := segSplitRe.Split(v, -1)
	out := make([]string, 0, len(raw))
	for _, r := range raw {
		if r != "" {
			out = append(out, r)
		}
	}
	return out
}

// IsNewer returns true when latest is non-empty and newer than installed
// (or installed is empty).
func IsNewer(installed, latest string) bool {
	if strings.TrimSpace(latest) == "" {
		return false
	}
	if strings.TrimSpace(installed) == "" {
		return true
	}
	return CompareVersions(installed, latest) < 0
}

// IsNewerBase compares only the major.minor.patch base part before "-",
// matching legacy app-update semantics for Antigravity builds.
func IsNewerBase(installed, latest string) bool {
	if strings.TrimSpace(latest) == "" {
		return false
	}
	if strings.TrimSpace(installed) == "" {
		return true
	}
	return CompareVersions(BaseVersion(installed), BaseVersion(latest)) < 0
}

// DisplayVersion shortens noisy build suffixes and long git hashes for clean UI display
// while keeping full versions available in tooltips.
func DisplayVersion(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return "không rõ"
	}
	// Antigravity-style long numeric build suffix: 2.41.1-6030960702128128 -> 2.41.1
	if idx := strings.Index(s, "-"); idx > 0 {
		suffix := s[idx+1:]
		if len(suffix) >= 8 && isAllDigits(suffix) {
			return s[:idx]
		}
	}
	// Long Ubuntu/Snap git strings: 0+git.b31ceab-sdk0+git.0b74af0 -> 0+git.0b74af0
	if len(s) > 20 {
		if idx := strings.LastIndex(s, "+git."); idx > 0 {
			tail := s[idx:]
			if len(tail) <= 16 {
				return s[:min(4, idx)] + "…" + tail
			}
		}
		// Debian distro revision: 5:29.10.2-1~ubuntu24.04~noble -> 29.10.2
		if strings.Contains(s, "~ubuntu") || strings.Contains(s, "ubuntu") {
			if stripped := StripDebRevision(s); stripped != "" && len(stripped) < len(s) {
				return stripped
			}
		}
		return s[:17] + "…"
	}
	return s
}

func isAllDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return len(s) > 0
}
