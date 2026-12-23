# Remove (uninstall) apps and CLIs — design

**Intent:** remove an installed app or CLI from the machine, from its row in Updeck.
Hiding a CLI from the list already exists (`"disabled": true` in `clis.json`).

**Goals:** per-row "Xóa" button; confirmation showing exactly what will run; rescan afterwards.

**Non-goals (v1):** fwupd, the APT system bundle, Updeck itself, drop-in script apps other than
`local-deb` (their contract is only `check`/`update`), bulk removal, purging config or data,
a terminal `remove` command.

## Approaches
1. **One `RemovePlan(item)` in `sources`, used by the UI** (picked): one place decides what is
   removable and how; testable without GTK.
2. A `remove` verb in the script contract and per-source `Remove` methods: more code, and custom
   scripts would need rewriting.

## Behaviour
| Source | Removal |
|---|---|
| apt, local-deb | `safe-apt remove`, else `pkexec apt-get remove`. `apt-get -s` preview lists every package; refused if any is on the safe-apt deny list |
| snap | `snap remove` (runtimes excluded) |
| bun -g, npm -g, pipx, uv tool | the manager's own uninstall (`npm` itself excluded) |
| CLI | `"remove"` from `clis.json`; else delete only the binary file. No file delete when apt/npm/etc. own it. `ollama` and `bun` need an explicit `"remove"` |
| rustup toolchain | `rustup toolchain uninstall <name>`; rustup itself `rustup self uninstall -y` |
