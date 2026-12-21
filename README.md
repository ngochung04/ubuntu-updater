# Updeck

[![Latest Release](https://img.shields.io/github/v/release/ngochung04/updeck?sort=semver)](https://github.com/ngochung04/updeck/releases/latest)
[![Release Workflow](https://github.com/ngochung04/updeck/actions/workflows/release.yml/badge.svg)](https://github.com/ngochung04/updeck/actions/workflows/release.yml)
[![Platform](https://img.shields.io/badge/platform-Ubuntu%2024.04%2B%20(amd64)-E95420)](https://ubuntu.com)
[![Go + GTK4](https://img.shields.io/badge/stack-Go%20%2B%20GTK4-00ADD8)](https://go.dev)

A lightweight native desktop & CLI update deck for Ubuntu 24.04+ built with Go and GTK4 (zero third-party Go dependencies, ~2.4 MB single binary, ~38 MiB RAM).

Check and update APT packages, Snaps, firmware, standalone CLI tools, global dev packages, and custom drop-in scripts from one place instead of running separate update commands.

## Features

- **Unified Parallel Scanning:** Scans all installed sources concurrently in a few seconds with no password prompt on startup.
- **Full Refresh on Demand:** Press `Ctrl+R` (or click **Kiểm tra cập nhật**) to refresh APT metadata and re-scan every source.
- **Smart Privilege Handling:** Automatically uses `/usr/local/sbin/safe-apt` when installed and falls back to standard `pkexec apt-get` on any Ubuntu machine; batches root operations cleanly.
- **Favorites & Selective Updates:** Star frequently updated apps for quick batch updates; nothing is pre-selected by default.
- **Live Progress & Log Drawer:** Displays percentage progress bars for downloads and APT installs alongside a collapsible live output drawer.
- **Drop-in Custom Scripts:** Add, edit, validate, toggle, or test custom update scripts directly in the UI.
- **Built-in Self-Updater:** Checks GitHub Releases directly (verifying Linux ELF magic and `SHA256SUMS`) and performs an atomic binary swap with one-click restart.
- **CLI & Automation Ready:** Run headless checks or JSON output without initializing GTK.

## Supported Sources

| Category | Sources |
| :--- | :--- |
| **System** | APT (`safe-apt` or `pkexec apt-get`), Snap (`snap refresh`), Firmware (`fwupdmgr`) |
| **Standalone CLIs** | `rustup`, `bun`, `uv`, `claude`, `ollama`, `codegraph`, `cua-driver`, `omo`, `rtk`, `cursor-agent`, `herdr` |
| **Global Dev Packages** | `bun add -g`, `npm -g`, `pipx`, `uv tool` |
| **Custom Scripts (Built-in)** | `antigravity.sh`, `antigravity-ide.sh`, `jetbrains.sh`, `local-deb.sh` (plus any user script) |
| **Self-Update** | `ngochung04/updeck` via GitHub Releases |

## Installation

### Quick Install (Recommended)

```bash
curl -fsSL https://raw.githubusercontent.com/ngochung04/updeck/master/install.sh | bash
```

The installer downloads the latest `linux-amd64` binary from [GitHub Releases](https://github.com/ngochung04/updeck/releases/latest), verifies `SHA256SUMS`, installs to `~/.local/bin/updeck`, creates the desktop launcher & icon, and seeds default scripts into `~/.config/updeck/scripts/`.

> **Upgrading from `ubuntu-updater` (`v0.1.x`)?** Updeck automatically migrates your existing `~/.config/ubuntu-updater/` favorites and custom scripts to `~/.config/updeck/`, removes the duplicate legacy desktop entry, and keeps a compatibility symlink `~/.local/bin/ubuntu-updater -> updeck`.

To install a specific version:

```bash
VERSION=v0.2.0 curl -fsSL https://raw.githubusercontent.com/ngochung04/updeck/master/install.sh | bash
```

### Manual Install

Download `updeck-linux-amd64` from [Releases](https://github.com/ngochung04/updeck/releases/latest), verify it against `SHA256SUMS`, and run:

```bash
chmod +x updeck-linux-amd64
./updeck-linux-amd64 --install
```

### Uninstall

```bash
updeck --uninstall
```

Removes the installed binary, compatibility symlink, desktop launcher, and icon while preserving your `~/.config/updeck/` scripts and favorites.

## Usage

### Desktop App

Launch **Updeck** from your application menu or run:

```bash
updeck
```

**Keyboard shortcuts:**
- `Ctrl+F` — Focus search bar
- `Ctrl+R` / `F5` — Full update check (refreshes APT + rescans all sources)
- `Esc` — Clear search filter

### CLI

```bash
updeck --check     # Print available updates in the terminal
updeck --json      # Output full scan report as JSON
updeck --version   # Print installed version
updeck --install   # Install binary, desktop entry, icon, and default scripts
updeck --uninstall # Remove binary, desktop entry, and icon
```

## Custom Update Scripts

Any executable file in `~/.config/updeck/scripts/` is automatically discovered and executed in parallel during scans. Scripts can also be created, edited, syntax-checked, and tested directly inside the app's Script Manager.

Every script implements two subcommands:
- `<script> check` — Outputs valid JSON (`{...}` or `[{...}]`, or `[]` if not installed) to stdout.
- `<script> update [id...]` — Performs the update in place, optionally emitting `PROGRESS:<0-100> <message>` lines for the UI progress bar.

See [scripts/README.md](scripts/README.md) for the full contract and starter template.

## File Locations

| Path | Purpose |
| :--- | :--- |
| `~/.local/bin/updeck` | Installed binary (with `ubuntu-updater` compat symlink) |
| `~/.local/share/applications/updeck.desktop` | Application menu entry |
| `~/.local/share/icons/hicolor/scalable/apps/updeck.svg` | Application icon |
| `~/.config/updeck/scripts/` | Custom and default drop-in scripts |
| `~/.config/updeck/favorites.json` | Saved favorite apps |

## Building from Source

### Prerequisites (Ubuntu 24.04+)

```bash
sudo apt install build-essential pkg-config libgtk-4-dev
# Optional: UPX for ~2.4 MB compressed binary
sudo apt install upx-ucl
```

Requires **Go 1.27+** (matching [`go.mod`](go.mod)).

### Build, Test & Install

```bash
git clone https://github.com/ngochung04/updeck.git
cd updeck

make test      # Validate bundled scripts and run Go unit tests
make build     # Build optimized binary (UPX-compressed if upx is installed)
make install   # Build and run --install locally
```

## Releasing

Tagging `v*` triggers [`.github/workflows/release.yml`](.github/workflows/release.yml), which runs all tests, builds and compresses `updeck-linux-amd64`, generates `SHA256SUMS`, and publishes a GitHub Release:

```bash
git tag -a v0.2.1 -m "Release v0.2.1"
git push origin master v0.2.1
```

## Contributing

Contributions are welcome!

1. Fork the repository and create a feature branch.
2. Make sure `make test` and `go vet ./...` pass cleanly.
3. Open a pull request describing the change and how it was tested.
