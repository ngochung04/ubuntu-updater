# Ubuntu Updater Implementation Plan

- [x] Spec approved (`docs/superpowers/specs/2026-12-17-ubuntu-updater-design.md`)
- [x] Task 1: Project scaffolding, `envpath`, `model` (items + version comparison) & unit tests
- [x] Task 2: `netutil` (GitHub HEAD redirect, npm, PyPI, downloader) & `priv` (`safe-apt` + `pkexec` batching) & unit tests
- [x] Task 3: All 8 update source adapters (`apt`, `snap`/`fwupd`, `antigravity`, `jetbrains`, `localdeb`, `clitools`, `devpkgs`, `custom`), `cli` mode & parser tests
- [x] Task 4: Direct CGo GTK4 UI (`#cgo pkg-config: gtk4`, zero Go module deps), `Makefile`, `.desktop`, install to `~/.local/bin/ubuntu-updater`, remove `~/.local/bin/app-update` symlink (leaving `cli-tools` untouched), end-to-end verification
