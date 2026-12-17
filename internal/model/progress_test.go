package model

import "testing"

func TestParseProgressLine(t *testing.T) {
	pct, msg, ok := ParseProgressLine("PROGRESS:42 Đang tải ONLYOFFICE (112.1 / 266.4 MB)")
	if !ok || pct != 42 || msg != "Đang tải ONLYOFFICE (112.1 / 266.4 MB)" {
		t.Fatalf("got pct=%d msg=%q ok=%v", pct, msg, ok)
	}
	pct, msg, ok = ParseProgressLine("PROGRESS:100")
	if !ok || pct != 100 || msg != "" {
		t.Fatalf("got pct=%d msg=%q ok=%v", pct, msg, ok)
	}
	if _, _, ok := ParseProgressLine("Đang tải bình thường..."); ok {
		t.Fatal("non-progress line should not match")
	}
}
