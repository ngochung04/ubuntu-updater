package sources

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"updeck/internal/model"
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
	if len(got) != 2 || got[1].Name != "firefox" || got[1].Version != "162.0.1-1" || got[1].Rev != "9362" {
		t.Fatalf("unexpected snaps: %+v", got)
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

func TestScriptsSourceScanAndUpdate(t *testing.T) {
	dir := t.TempDir()

	// 1. Single-object script with auto status & base comparison
	s1 := filepath.Join(dir, "demo.sh")
	_ = os.WriteFile(s1, []byte(`#!/usr/bin/env bash
if [ "$1" = "check" ]; then
  echo '{"id":"demo-app","name":"Demo App","installed":"2.6.0-111","latest":"2.7.0-222","compare_mode":"base","detail":"/tmp/demo"}'
elif [ "$1" = "update" ]; then
  shift
  echo "UPDATED:$*"
fi
`), 0o755)

	// 2. Multi-item JSON array script
	s2 := filepath.Join(dir, "multi.sh")
	_ = os.WriteFile(s2, []byte(`#!/usr/bin/env bash
if [ "$1" = "check" ]; then
  echo '[{"id":"a","name":"Alpha","installed":"1.0.0","latest":"1.0.0"},{"id":"b","name":"Beta","installed":"1.0.0","latest":"2.0.0","action_url":"https://example.com/beta.tar.gz","can_update":false}]'
fi
`), 0o755)

	// 3. Non-executable file & README must be ignored
	_ = os.WriteFile(filepath.Join(dir, "ignored.sh"), []byte("#!/bin/sh\nexit 1\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "README.md"), []byte("docs"), 0o755)

	src := NewScriptsSourceAt(dir)
	items, err := src.Scan(context.Background())
	if err != nil {
		t.Fatalf("Scan returned error: %v", err)
	}
	if len(items) != 3 {
		t.Fatalf("got %d items, want 3: %+v", len(items), items)
	}

	byID := make(map[string]model.AppItem)
	for _, it := range items {
		byID[it.ID] = it
	}
	demo := byID["script:demo:demo-app"]
	if demo.Status != model.StatusOutdated || !demo.CanUpdate || demo.Source != "demo" {
		t.Fatalf("unexpected demo item: %+v", demo)
	}
	alpha := byID["script:multi:a"]
	if alpha.Status != model.StatusUpToDate || alpha.CanUpdate {
		t.Fatalf("unexpected alpha item: %+v", alpha)
	}
	beta := byID["script:multi:b"]
	if beta.Status != model.StatusOutdated || beta.CanUpdate || beta.ActionURL != "https://example.com/beta.tar.gz" {
		t.Fatalf("unexpected beta item: %+v", beta)
	}

	var logs []string
	if err := RunScriptUpdate(context.Background(), s1, []string{"demo-app", "extra"}, func(line string) {
		logs = append(logs, line)
	}); err != nil {
		t.Fatalf("RunScriptUpdate failed: %v", err)
	}
	joined := strings.Join(logs, "\n")
	if !strings.Contains(joined, "UPDATED:demo-app extra") {
		t.Fatalf("expected UPDATED log, got: %q", joined)
	}
}

func TestScriptCRUDAndValidation(t *testing.T) {
	dir := t.TempDir()

	for _, bad := range []string{"", "../hack.sh", "a/b.sh", ".hidden.sh", "has space.sh"} {
		if _, err := SanitizeScriptFilename(bad); err == nil {
			t.Errorf("expected invalid filename %q to fail", bad)
		}
	}
	gotName, err := SanitizeScriptFilename("my-tool")
	if err != nil || gotName != "my-tool.sh" {
		t.Fatalf("got %q, err=%v", gotName, err)
	}

	content := "#!/usr/bin/env bash\n# Check MyTool\n[ \"$1\" = check ] && echo '{\"name\":\"MyTool\",\"installed\":\"1.0\",\"latest\":\"1.1\"}'\n"
	p, err := SaveScript(dir, "my-tool", content)
	if err != nil {
		t.Fatalf("SaveScript: %v", err)
	}
	list, err := ListScripts(dir)
	if err != nil || len(list) != 1 || !list[0].Enabled || list[0].Description != "Check MyTool" {
		t.Fatalf("unexpected ListScripts: %+v err=%v", list, err)
	}

	items, _, err := TestScriptFile(context.Background(), p)
	if err != nil || len(items) != 1 || items[0].Name != "MyTool" || items[0].Status != model.StatusOutdated {
		t.Fatalf("TestScriptFile: items=%+v err=%v", items, err)
	}

	if err := SetScriptEnabled(p, false); err != nil {
		t.Fatal(err)
	}
	list, _ = ListScripts(dir)
	if list[0].Enabled {
		t.Fatal("expected script to be disabled")
	}

	if err := DeleteScript(dir, "/etc/passwd"); err == nil {
		t.Fatal("must refuse deleting outside scripts dir")
	}
	if err := DeleteScript(dir, p); err != nil {
		t.Fatalf("DeleteScript: %v", err)
	}
	list, _ = ListScripts(dir)
	if len(list) != 0 {
		t.Fatalf("expected empty dir after delete, got %+v", list)
	}
}

func TestValidateScriptContractAndDefaultSeeding(t *testing.T) {
	// Missing shebang must fail
	if _, err := ValidateScriptSyntax("a.sh", "echo hello"); err == nil {
		t.Fatal("expected missing shebang to fail")
	}
	// Broken bash syntax must fail
	if _, err := ValidateScriptSyntax("a.sh", "#!/usr/bin/env bash\ncase $1 in\n  check) if then fi ;;\nesac\n"); err == nil {
		t.Fatal("expected invalid bash syntax to fail")
	}
	// Valid contract passes full check
	res := ValidateScriptContent(context.Background(), "good.sh", "#!/usr/bin/env bash\ncase \"${1:-}\" in\n  check) echo '{\"name\":\"GoodApp\",\"installed\":\"1.0\",\"latest\":\"1.2\"}' ;;\n  update) echo ok ;;\nesac\n")
	if res.Err != nil || len(res.Items) != 1 || res.Items[0].Name != "GoodApp" {
		t.Fatalf("expected valid script, got %+v", res)
	}

	// Default seeding installs antigravity.sh, antigravity-ide.sh, jetbrains.sh, local-deb.sh
	seedDir := filepath.Join(t.TempDir(), "scripts")
	if err := EnsureDefaultScripts(seedDir); err != nil {
		t.Fatalf("EnsureDefaultScripts: %v", err)
	}
	seeded, err := ListScripts(seedDir)
	if err != nil {
		t.Fatal(err)
	}
	names := make(map[string]bool)
	for _, s := range seeded {
		names[s.Name] = true
		if !s.Enabled {
			t.Errorf("default script %s should be executable", s.Name)
		}
	}
	for _, want := range []string{"antigravity.sh", "antigravity-ide.sh", "jetbrains.sh", "local-deb.sh"} {
		if !names[want] {
			t.Errorf("missing seeded default script %s (got %v)", want, names)
		}
	}
}

func TestAPTProgressTracker(t *testing.T) {
	dir := t.TempDir()
	// Existing cached .deb should be ignored in download delta
	if err := os.WriteFile(filepath.Join(dir, "old.deb"), make([]byte, 5000), 0o644); err != nil {
		t.Fatal(err)
	}

	var progress []string
	tr := newAPTProgressTracker(func(line string) {
		if strings.HasPrefix(line, "PROGRESS:") {
			progress = append(progress, line)
		}
	}, dir)
	defer tr.Stop()

	tr.Log("2 upgraded, 0 newly installed, 0 to remove and 3 not upgraded.")
	tr.Log("Need to get 468 MB of archives.")
	tr.Log("Get:1 https://packages.microsoft.com/repos/code stable/main amd64 code amd64 1.151.1 [263 MB]")
	tr.Log("Get:2 https://downloads.claude.ai/claude-desktop/apt/stable stable/main amd64 claude-desktop amd64 19.39161.4 [204 MB]")
	tr.Log("Fetched 468 MB in 52s (9,000 kB/s)")
	tr.Log("Unpacking claude-desktop (19.39161.4) over (19.28495.1) ...")
	tr.Log("Unpacking code (1.151.1) over (1.151.0) ...")
	tr.Log("Setting up code (1.151.1) ...")
	tr.Log("Setting up claude-desktop (19.39161.4) ...")
	tr.Log("Processing triggers for desktop-file-utils (0.27-2build1) ...")
	tr.Finish(nil)

	if len(progress) < 7 {
		t.Fatalf("expected >=7 progress updates, got %d: %v", len(progress), progress)
	}
	if !strings.HasPrefix(progress[0], "PROGRESS:2 ") {
		t.Errorf("first progress = %q, want PROGRESS:2 ...", progress[0])
	}
	if last := progress[len(progress)-1]; !strings.HasPrefix(last, "PROGRESS:100 ") {
		t.Errorf("last progress = %q, want PROGRESS:100 ...", last)
	}
}

func TestCLIConfigMergeAndParsers(t *testing.T) {
	// Parse, save, load, and merge with override + disable
	cfgPath := filepath.Join(t.TempDir(), "clis.json")
	user, err := ParseCLIConfigJSON([]byte(`[
		{"bin": "bun", "disabled": true},
		{"bin": "uv", "name": "UV Custom", "github": "astral-sh/uv", "update": "uv self update"},
		{"bin": "mycli", "github": "org/mycli", "update": "mycli upgrade"}
	]`))
	if err != nil || len(user) != 3 {
		t.Fatalf("ParseCLIConfigJSON: len=%d err=%v", len(user), err)
	}
	if err := SaveUserCLIs(cfgPath, user); err != nil {
		t.Fatalf("SaveUserCLIs: %v", err)
	}
	reloaded, err := LoadUserCLIs(cfgPath)
	if err != nil || len(reloaded) != 3 {
		t.Fatalf("LoadUserCLIs: len=%d err=%v", len(reloaded), err)
	}
	merged := MergeCLIs(DefaultCLICatalog(), reloaded)
	byBin := make(map[string]CLIConfig, len(merged))
	for _, c := range merged {
		byBin[c.Bin] = c
	}
	if _, exists := byBin["bun"]; exists {
		t.Fatal("disabled built-in bun must be excluded")
	}
	if byBin["uv"].Name != "UV Custom" {
		t.Fatalf("expected user override for uv, got %+v", byBin["uv"])
	}
	if byBin["mycli"].GitHub != "org/mycli" {
		t.Fatalf("expected custom mycli in merged list, got %+v", byBin["mycli"])
	}

	// Generic check output parser
	if cur, lat := ParseGenericCheckOutput("v1.2.0 -> v1.4.0", "1.2.0"); cur != "1.2.0" || lat != "1.4.0" {
		t.Fatalf("arrow parse got %q -> %q", cur, lat)
	}
	if cur, lat := ParseGenericCheckOutput("Already up to date!", "2.0.0"); cur != "2.0.0" || lat != "2.0.0" {
		t.Fatalf("up-to-date parse got %q -> %q", cur, lat)
	}

	// Help parser for auto-discovery
	cuaHelp := "Usage: cua-driver [SUBCOMMAND]\nSubcommands: mcp, update, check-update\n  cua-driver update --apply\n"
	if cfg, ok := ParseHelpForCLIConfig("cua-driver", cuaHelp); !ok || cfg.CheckCmd != "cua-driver check-update" || cfg.UpdateCmd != "cua-driver update --apply" {
		t.Fatalf("unexpected cua-driver discovery: ok=%v cfg=%+v", ok, cfg)
	}
	ghHelp := "Usage: foo [OPTIONS]\n  self-update   Update foo\nHomepage: https://github.com/acme/foo\n"
	if cfg, ok := ParseHelpForCLIConfig("foo", ghHelp); !ok || cfg.UpdateCmd != "foo self-update" || cfg.GitHub != "acme/foo" {
		t.Fatalf("unexpected foo discovery: ok=%v cfg=%+v", ok, cfg)
	}
	if _, ok := ParseHelpForCLIConfig("helper", "Usage: helper --port 8080\nRuns local daemon.\n"); ok {
		t.Fatal("helper without update command or GitHub URL should not be discovered")
	}
}

func TestEnsureDefaultScriptsUpgradesUnmodifiedOnly(t *testing.T) {
	for name, set := range knownLegacyDefaultHashes {
		for h := range set {
			if len(h) != 64 {
				t.Errorf("legacy hash for %s has invalid length %d: %q", name, len(h), h)
			}
		}
	}

	dir := t.TempDir()
	if err := EnsureDefaultScripts(dir); err != nil {
		t.Fatalf("initial EnsureDefaultScripts: %v", err)
	}

	// Simulate an unmodified older antigravity.sh tracked by .defaults.sha256 (disabled 0644).
	oldContent := []byte("#!/usr/bin/env bash\n# old bundled version\n")
	agPath := filepath.Join(dir, "antigravity.sh")
	if err := os.WriteFile(agPath, oldContent, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(agPath, 0o644); err != nil {
		t.Fatal(err)
	}
	hashes := loadDefaultHashes(dir)
	hashes["antigravity.sh"] = sha256Hex(oldContent)
	saveDefaultHashes(dir, hashes)

	// Simulate a user-customized jetbrains.sh (hash does not match recorded default).
	jbPath := filepath.Join(dir, "jetbrains.sh")
	if err := os.WriteFile(jbPath, []byte("#!/usr/bin/env bash\n# my custom edit\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Simulate a user-deleted local-deb.sh (should stay deleted on startup EnsureDefaultScripts).
	ldPath := filepath.Join(dir, "local-deb.sh")
	_ = os.Remove(ldPath)

	if err := EnsureDefaultScripts(dir); err != nil {
		t.Fatalf("upgrade EnsureDefaultScripts: %v", err)
	}

	// 1. Unmodified antigravity.sh must be upgraded to latest bundled version and keep 0644 mode.
	agNew, _ := os.ReadFile(agPath)
	if !strings.Contains(string(agNew), "antigravity-app") {
		t.Fatal("expected unmodified antigravity.sh to be upgraded to latest bundled version")
	}
	if info, err := os.Stat(agPath); err != nil || info.Mode().Perm() != 0o644 {
		t.Fatalf("expected disabled mode 0644 preserved, got %v err=%v", info.Mode().Perm(), err)
	}

	// 2. User-edited jetbrains.sh must remain untouched.
	jbRaw, _ := os.ReadFile(jbPath)
	if !strings.Contains(string(jbRaw), "# my custom edit") {
		t.Fatal("user-edited jetbrains.sh must not be overwritten")
	}

	// 3. Deleted local-deb.sh must not be recreated on startup.
	if _, err := os.Stat(ldPath); !os.IsNotExist(err) {
		t.Fatal("deleted local-deb.sh should not be recreated on startup")
	}
}
