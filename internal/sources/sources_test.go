package sources

import (
	"os"
	"path/filepath"
	"testing"

	"ubuntu-updater/internal/model"
)

func TestParseAptUpgradable(t *testing.T) {
	sample := `Listing...
google-chrome-stable/stable 159.0.8154.110-1 amd64 [upgradable from: 159.0.8154.107-1]
libssl3t64/noble-updates 3.0.13-0ubuntu3.5 amd64 [upgradable from: 3.0.13-0ubuntu3.4]
`
	got := ParseAptUpgradable(sample)
	if len(got) != 2 {
		t.Fatalf("got %d upgrades, want 2", len(got))
	}
	if got[0].Pkg != "google-chrome-stable" || got[0].Installed != "159.0.8154.107-1" || got[0].Latest != "159.0.8154.110-1" {
		t.Fatalf("unexpected first upgrade: %+v", got[0])
	}
}

func TestParseSnapList(t *testing.T) {
	sample := `Name                       Version                         Rev   Size    Publisher    Notes
core24                     20261106                        2322  70.1MB  canonical**  base
firefox                    162.0.1-1                       9362  313MB   mozilla**    -
WARNING: There is 1 new warning. See 'snap warnings'.
`
	got := ParseSnapList(sample)
	if len(got) != 2 || got[1].Name != "firefox" || got[1].Version != "162.0.1-1" {
		t.Fatalf("unexpected snaps: %+v", got)
	}
}

func TestParseAntigravityDownloadPage(t *testing.T) {
	html := `<a href="https://storage.googleapis.com/antigravity-public/antigravity-hub/2.7.0-5526304964083712/linux-x64/Antigravity.tar.gz">Hub</a>
<a href="https://edgedl.me.gvt1.com/edgedl/release2/j0qc3/antigravity/stable/1.23.0-112233/linux-x64/Antigravity%20IDE.tar.gz">IDE</a>`
	app, ide, err := ParseAntigravityDownloadPage(html)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if app != "2.7.0-5526304964083712" || ide != "1.23.0-112233" {
		t.Fatalf("got app=%q ide=%q", app, ide)
	}
}

func TestIsSafeAntigravityDir(t *testing.T) {
	home := t.TempDir()
	appsDir := filepath.Join(home, "Applications")
	goodDir := filepath.Join(appsDir, "Antigravity")
	if err := os.MkdirAll(filepath.Join(goodDir, "resources"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(goodDir, "antigravity"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if !IsSafeAntigravityDir(goodDir, "antigravity", home) {
		t.Fatal("expected valid Antigravity dir to be safe")
	}
	if IsSafeAntigravityDir(appsDir, "antigravity", home) {
		t.Fatal("Applications root must never be considered a safe install dir")
	}
	if IsSafeAntigravityDir(home, "antigravity", home) {
		t.Fatal("HOME must never be considered a safe install dir")
	}
}

func TestAntigravityDesktopAndQuotedSpaceDetection(t *testing.T) {
	home := t.TempDir()
	ideDir := filepath.Join(home, "tools", "Antigravity IDE")
	if err := os.MkdirAll(filepath.Join(ideDir, "resources"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ideDir, "antigravity-ide"), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	desktopDir := filepath.Join(home, ".local", "share", "applications")
	if err := os.MkdirAll(desktopDir, 0o755); err != nil {
		t.Fatal(err)
	}
	desktop := "[Desktop Entry]\nExec=\"" + filepath.Join(ideDir, "antigravity-ide") + "\" --no-sandbox %U\n"
	if err := os.WriteFile(filepath.Join(desktopDir, "antigravity-ide.desktop"), []byte(desktop), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := DetectAntigravityFromDesktopDirs([]string{desktopDir}, "antigravity-ide", home); got != ideDir {
		t.Fatalf("got %q, want %q", got, ideDir)
	}
	if got := DetectAntigravityFromDesktopDirs([]string{desktopDir}, "antigravity", home); got != "" {
		t.Fatalf("antigravity-ide.desktop must not match antigravity, got %q", got)
	}
}

func TestJetBrainsMappingAndJSON(t *testing.T) {
	if got := JetBrainsAPICode("IU"); got != "IIU" {
		t.Fatalf("got %q, want IIU", got)
	}
	raw := []byte(`{"IIU":[{"version":"2026.3.1","downloads":{"linux":{"link":"https://download.jetbrains.com/idea/idea-2026.3.1.tar.gz"},"linuxARM64":{"link":"https://download.jetbrains.com/idea/idea-2026.3.1-aarch64.tar.gz"}}}]}`)
	ver, link, err := ParseJetBrainsReleaseJSON("IIU", raw)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if ver != "2026.3.1" || link == "" {
		t.Fatalf("got ver=%q link=%q", ver, link)
	}
}

func TestLocalDebAndDockerAppcast(t *testing.T) {
	aptList := `dbeaver-ce/now 26.1.5 amd64 [installed,local]
translate-app/now 0.1.0-1 amd64 [installed,local]
git/noble-updates 1:2.43.0-1ubuntu7.5 amd64 [installed]
`
	debs := ParseLocalDebs(aptList)
	if len(debs) != 2 || debs[0].Pkg != "dbeaver-ce" || debs[1].Pkg != "translate-app" {
		t.Fatalf("unexpected local debs: %+v", debs)
	}

	xmlData := []byte(`<?xml version="1.0"?><rss xmlns:sparkle="http://www.andymatuschak.org/xml-namespaces/sparkle"><channel><item><enclosure url="https://desktop.docker.com/linux/main/amd64/245822/docker-desktop-amd64.deb" sparkle:version="245822" sparkle:shortVersionString="4.99.0" d4w:url="" /></item></channel></rss>`)
	ver, url, err := ParseDockerDesktopAppcast(xmlData)
	if err != nil || ver != "4.99.0" || url != "https://desktop.docker.com/linux/main/amd64/245822/docker-desktop-amd64.deb" {
		t.Fatalf("unexpected appcast: ver=%q url=%q err=%v", ver, url, err)
	}
}

func TestCLIToolParsers(t *testing.T) {
	rustupOut := `stable-x86_64-unknown-linux-gnu - update available: 1.98.0 (88d9e12ae 2026-08-18) -> 1.100.1 (20ddd0171 2026-11-25)
rustup - update available : 1.29.0 -> 1.29.3`
	ritems := ParseRustupCheck(rustupOut)
	if len(ritems) != 2 || ritems[0].Status != model.StatusOutdated || ritems[1].LatestVersion != "1.29.3" {
		t.Fatalf("unexpected rustup items: %+v", ritems)
	}

	cgCur, cgLat := ParseCodegraphCheck("CodeGraph  current v1.6.3  latest v1.6.7\nAn update is available")
	if cgCur != "1.6.3" || cgLat != "1.6.7" {
		t.Fatalf("codegraph got %q -> %q", cgCur, cgLat)
	}

	cuaCur, cuaLat := ParseCuaDriverCheck("Current: 0.30.2\nLatest:  0.76.7\nUpdate available.")
	if cuaCur != "0.30.2" || cuaLat != "0.76.7" {
		t.Fatalf("cua got %q -> %q", cuaCur, cuaLat)
	}

	omoCur, omoLat := ParseOmoDryRun("omo 5.1.139 is available (running 5.1.48). Replace this binary with:", "5.1.48")
	if omoCur != "5.1.48" || omoLat != "5.1.139" {
		t.Fatalf("omo got %q -> %q", omoCur, omoLat)
	}

	ollamaVer := ParseOllamaVersion("Warning: could not connect to a running Ollama instance\nWarning: client version is 0.30.9")
	if ollamaVer != "0.30.9" {
		t.Fatalf("ollama got %q, want 0.30.9", ollamaVer)
	}
}

func TestDevPkgParsers(t *testing.T) {
	bunDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(bunDir, "node_modules", "@openai", "codex"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(bunDir, "package.json"), []byte(`{"dependencies":{"@openai/codex":"^0.178.0"}}`), 0o644)
	_ = os.WriteFile(filepath.Join(bunDir, "node_modules", "@openai", "codex", "package.json"), []byte(`{"version":"0.178.2"}`), 0o644)
	buns := ParseBunGlobalDir(bunDir)
	if len(buns) != 1 || buns[0].Name != "@openai/codex" || buns[0].Version != "0.178.2" {
		t.Fatalf("unexpected bun pkgs: %+v", buns)
	}

	pipxDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(pipxDir, "markitdown"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(pipxDir, "markitdown", "pipx_metadata.json"), []byte(`{"main_package":{"package":"markitdown","package_version":"0.1.6"}}`), 0o644)
	pipxs := ParsePipxVenvsDir(pipxDir)
	if len(pipxs) != 1 || pipxs[0].Name != "markitdown" || pipxs[0].Version != "0.1.6" {
		t.Fatalf("unexpected pipx pkgs: %+v", pipxs)
	}
}
