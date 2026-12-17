# Ubuntu Updater

Ứng dụng native Ubuntu (Go + GTK4) giúp kiểm tra và cập nhật tập trung các ứng dụng trên máy:
- **APT** (tự động ưu tiên `/usr/local/sbin/safe-apt` nếu có, fallback sang `pkexec apt` trên máy Ubuntu thường), **Snap**, **Firmware (`fwupdmgr`)**
- **Antigravity & Antigravity IDE** (thay thế hoàn toàn `app-update`)
- **JetBrains IDEs** (`~/Applications/*/product-info.json`)
- **Gói `.deb` rời** (`dbeaver-ce`, `onlyoffice-desktopeditors`, `cloudflared`, `docker-desktop`, và gắn nhãn các gói cài cục bộ khác)
- **CLI rời** (`rustup`, `codegraph`, `cua-driver`, `omo`, `claude`, `uv`, `bun`, `rtk`, `ollama`, `cursor-agent`, `herdr`)
- **Global dev packages** (`bun -g`, `npm -g`, `pipx`, `uv tool`)
- **Tùy biến thêm:** `~/.config/ubuntu-updater/custom.json`

## Build & Cài đặt

```bash
make test
make install
```

## Sử dụng

- Mở cửa sổ desktop: `ubuntu-updater` (hoặc tìm **Ubuntu Updater** trong menu ứng dụng Ubuntu)
- Quét nhanh trên terminal (không mở GUI): `ubuntu-updater --check`
- Xuất JSON: `ubuntu-updater --json`
