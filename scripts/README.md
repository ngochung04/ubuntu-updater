# Drop-in Update Scripts (`~/.config/ubuntu-updater/scripts/`)

Every executable file (`chmod +x`) placed in `~/.config/ubuntu-updater/scripts/` is automatically scanned in parallel by `ubuntu-updater`.

## Two-Command Contract

### 1. `<script> check`

Exit `0` within 15 seconds and write **only** valid JSON to `stdout` — either a single object `{...}` or an array `[{...}, ...]` (output `[]` if the app is not installed). Send debug messages to `stderr` (`>&2`).

```json
{
  "id": "my-app",
  "name": "My App",
  "installed": "1.2.0",
  "latest": "1.3.0",
  "detail": "/home/user/Applications/MyApp",
  "can_update": true
}
```

**Fields:**
- **Required:** `name`
- **Recommended:** `id`, `installed`, `latest`, `detail`
- **Optional:**
  - `source`: Source badge label (defaults to the script filename without extension)
  - `group`: `manual_deb` | `cli` | `dev_pkg` | `system`
  - `status`: `outdated` | `up_to_date` | `manual` | `local` (auto-detected from `installed` vs `latest` when omitted)
  - `can_update`: `true` | `false`
  - `compare_mode`: `"base"` to compare only the version prefix before `-`
  - `action_url`: External download link shown as a download button when `can_update` is `false`
  - `needs_root`: `true` if the update requires elevated privileges

### 2. `<script> update [id1 id2 ...]`

Perform the update in place (preserving existing paths and symlinks) and stream output to `stdout`/`stderr`.

To drive the UI percentage progress bar instead of flooding the log drawer, print lines in this format:

```text
PROGRESS:42 Downloading MyApp (12.5 / 30.0 MB)
```

## Minimal Example

```bash
#!/usr/bin/env bash
# Check and update MyApp from GitHub Releases
set -euo pipefail

case "${1:-}" in
  check)
    command -v myapp >/dev/null 2>&1 || { echo "[]"; exit 0; }
    cur=$(myapp --version | grep -oE '[0-9]+\.[0-9]+\.[0-9]+' | head -n1)
    latest=$(curl -fsSI --max-time 10 https://github.com/org/myapp/releases/latest \
      | grep -i '^location:' | sed -E 's|.*/tag/v?([^[:space:]\r]+).*|\1|' | head -n1)
    printf '{"id":"myapp","name":"MyApp","installed":"%s","latest":"%s","detail":"~/.local/bin/myapp"}\n' "$cur" "$latest"
    ;;
  update)
    echo "PROGRESS:20 Downloading MyApp..."
    # Download and atomically replace binary here
    echo "PROGRESS:100 MyApp updated"
    ;;
  *)
    echo "Usage: $0 check | update" >&2
    exit 1
    ;;
esac
```
