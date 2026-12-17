package model

import (
	"strconv"
	"strings"
)

// ParseProgressLine parses structured progress lines emitted by updaters/scripts:
// "PROGRESS:<0-100> <optional message>"
func ParseProgressLine(line string) (pct int, msg string, ok bool) {
	if !strings.HasPrefix(line, "PROGRESS:") {
		return 0, "", false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(line, "PROGRESS:"))
	if rest == "" {
		return 0, "", false
	}
	numStr := rest
	if idx := strings.IndexAny(rest, " \t"); idx >= 0 {
		numStr = rest[:idx]
		msg = strings.TrimSpace(rest[idx+1:])
	}
	n, err := strconv.Atoi(numStr)
	if err != nil {
		return 0, "", false
	}
	if n < 0 {
		n = 0
	}
	if n > 100 {
		n = 100
	}
	return n, msg, true
}
