package model

import "testing"

func TestCompareAndIsNewer(t *testing.T) {
	tests := []struct {
		name      string
		installed string
		latest    string
		wantNewer bool
	}{
		{"rustup minor 100 > 98", "1.98.0", "1.100.1", true},
		{"cua-driver prefix", "0.30.2", "cua-driver-rs-v0.76.7", true},
		{"bun prefix equal", "1.4.5", "bun-v1.4.5", false},
		{"rtk v prefix newer", "1.2.0", "v1.4.0", true},
		{"dbeaver newer", "26.1.5", "26.3.0", true},
		{"jetbrains 4-part", "2026.2.0.1", "2026.3.1", true},
		{"deb epoch", "1:2.43.0-1ubuntu7.5", "1:2.43.0-1ubuntu7.6", true},
		{"trailing zero equal", "1.0", "1.0.0", false},
		{"empty latest", "1.0.0", "", false},
		{"empty installed", "", "1.0.0", true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsNewer(tc.installed, tc.latest); got != tc.wantNewer {
				t.Fatalf("IsNewer(%q, %q) = %v, want %v", tc.installed, tc.latest, got, tc.wantNewer)
			}
		})
	}
}

func TestStripDebRevision(t *testing.T) {
	cases := map[string]string{
		"4.74.0-227015":           "4.74.0",
		"9.4.0-129":               "9.4.0",
		"0.19.2-1":                "0.19.2",
		"1:2.43.0-1ubuntu7.5":     "2.43.0",
		"1.5.5+dfsg-0ubuntu0.24":  "1.5.5",
		"5:29.10.2-1~ubuntu24.04": "29.10.2",
	}
	for in, want := range cases {
		if got := StripDebRevision(in); got != want {
			t.Fatalf("StripDebRevision(%q) = %q, want %q", in, got, want)
		}
	}
	if !IsNewer(StripDebRevision("4.74.0-227015"), "4.99.0") {
		t.Fatal("expected docker-desktop 4.99.0 > 4.74.0")
	}
	if !IsNewer(StripDebRevision("9.4.0-129"), "v10.0.0") {
		t.Fatal("expected onlyoffice v10.0.0 > 9.4.0")
	}
}

func TestIsNewerBaseAntigravity(t *testing.T) {
	if IsNewerBase("2.6.0-5526304964083712", "2.6.0-9999999999999999") {
		t.Fatal("same base 2.6.0 should not count as newer in IsNewerBase")
	}
	if !IsNewerBase("2.6.0-5526304964083712", "2.7.0-1111") {
		t.Fatal("2.7.0 should be newer than 2.6.0")
	}
}

func TestDisplayVersion(t *testing.T) {
	cases := map[string]string{
		"2.41.1-6030960702128128":        "2.41.1",
		"5:29.10.2-1~ubuntu24.04~noble":  "29.10.2",
		"0+git.b31ceab-sdk0+git.0b74af0": "0+gi…+git.0b74af0",
		"162.0.1-1":                      "162.0.1-1",
		"":                               "không rõ",
	}
	for in, want := range cases {
		if got := DisplayVersion(in); got != want {
			t.Errorf("DisplayVersion(%q) = %q, want %q", in, got, want)
		}
	}
}
