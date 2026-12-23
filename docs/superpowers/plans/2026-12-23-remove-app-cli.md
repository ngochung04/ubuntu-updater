# Remove App/CLI Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Per-row "Xóa" button that uninstalls an app or CLI after confirmation.

**Architecture:** `internal/sources/remove.go` decides what is removable and how; `internal/ui` only renders.

**Tech Stack:** Go, GTK4 via cgo.

**Spec:** `docs/superpowers/specs/2026-12-23-remove-app-cli-design.md`

## Global Constraints

- No new dependencies. UI copy in Vietnamese.
- No commit or `git add` (user rule).
- Tests never uninstall anything real.

## Review Focus

- Removing a package that drags system packages with it: refused.
- Script item that reports source `apt`/`snap`: no button.
- rustup toolchain row: never `self uninstall`.
- CLI symlink: only the link is deleted, never its target.
- Package name starting with `-`: rejected.

### Task 1: Removal logic

**Files:** Create `internal/sources/remove.go`, `internal/sources/remove_test.go`; modify `cli_config.go`, `clitools.go`.

**Interfaces (produces):**
- `type RemovePlan struct { Argv []string; Root bool; AptPkg, File, Warning string }`
- `PlanRemove(it model.AppItem) (RemovePlan, bool)` — cheap, decides button visibility
- `(RemovePlan) Command() string`
- `PrepareRemove(ctx, RemovePlan) (detail string, err error)` — apt simulation, dpkg ownership
- `RunRemove(ctx, RemovePlan, model.PasswordProvider, model.LogFunc) error`
- `ParseAptSimulation(out string) (removed, installed []string)`
- `CLIConfig.RemoveCmd` (`json:"remove"`), copied to `Meta["remove_cmd"]`

- [ ] Write failing tests, run `go test ./internal/sources/`
- [ ] Implement, run tests to pass

### Task 2: UI and docs

**Files:** Modify `internal/ui/app.go`, `README.md`, `CLIConfigGuide`.

- [ ] "Xóa" button (`danger-btn`, disabled while busy); confirm dialog with focus on "Hủy"
- [ ] `go vet ./... && go test ./... && make build`
