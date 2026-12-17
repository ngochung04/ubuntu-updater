# Ubuntu Updater

Ứng dụng desktop & CLI (Go + GTK4, ~2.4 MB) kiểm tra và cập nhật tập trung các ứng dụng trên Ubuntu 24.04+.

## Cài đặt nhanh

```bash
curl -fsSL https://raw.githubusercontent.com/ngochung04/ubuntu-updater/master/install.sh | bash
```

Cài đặt sẽ tự tải binary mới nhất từ [Releases](https://github.com/ngochung04/ubuntu-updater/releases/latest), kiểm tra SHA-256, cài vào `~/.local/bin/ubuntu-updater`, tạo shortcut Show Apps và tạo sẵn các script mặc định trong `~/.config/ubuntu-updater/scripts/`.

- Cài phiên bản cụ thể: `VERSION=v0.1.0 curl -fsSL https://raw.githubusercontent.com/ngochung04/ubuntu-updater/master/install.sh | bash`
- Gỡ bỏ: `ubuntu-updater --uninstall`

## Hỗ trợ

- **Tích hợp sẵn:** APT (tự dùng `safe-apt` nếu có, fallback `pkexec apt`), Snap, Firmware (`fwupdmgr`), CLI rời (`rustup`, `bun`, `uv`, `claude`, `ollama`, `codegraph`, `cua-driver`, `omo`, `rtk`, `cursor-agent`, `herdr`), và global packages (`bun -g`, `npm -g`, `pipx`, `uv tool`).
- **Script tùy biến:** quản lý/thêm/sửa trực tiếp trong mục **Quản lý Script** (kèm sẵn `antigravity.sh`, `antigravity-ide.sh`, `jetbrains.sh`, `local-deb.sh` — xem chuẩn viết script tại [scripts/README.md](scripts/README.md)).
- **Tự cập nhật:** app tự kiểm tra bản mới từ GitHub Releases (xác thực ELF + SHA-256).

## Sử dụng

- Mở giao diện: `ubuntu-updater` (hoặc tìm **Ubuntu Updater** trong Show Apps)
- Quét trên terminal: `ubuntu-updater --check` · xuất JSON: `ubuntu-updater --json`

## Build & phát hành

```bash
make test && make install
```

Phát hành bản mới qua GitHub Actions:

```bash
git tag v0.1.1 && git push origin master v0.1.1
```
