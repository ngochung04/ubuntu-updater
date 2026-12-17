# Ubuntu Updater

Ứng dụng native Ubuntu (Go + GTK4) giúp kiểm tra và cập nhật tập trung các ứng dụng trên máy:

### Nguồn tích hợp sẵn trong binary
- **APT** (tự động ưu tiên `/usr/local/sbin/safe-apt` nếu có, fallback sang `pkexec apt` trên máy Ubuntu thường)
- **Snap**, **Firmware (`fwupdmgr`)**
- **CLI rời** (`rustup`, `codegraph`, `cua-driver`, `omo`, `claude`, `uv`, `bun`, `rtk`, `ollama`, `cursor-agent`, `herdr`)
- **Global dev packages** (`bun -g`, `npm -g`, `pipx`, `uv tool`)

### Script rời theo từng app đặc thù (`~/.config/ubuntu-updater/scripts/`)
Các script mặc định được nhúng sẵn trong binary (tự tạo khi chạy lần đầu trên máy Ubuntu mới) và có thể quản lý/thêm/sửa trực tiếp trong mục **Quản lý Script** trên UI (xem hướng dẫn chi tiết tại [scripts/README.md](scripts/README.md)):
- `antigravity.sh` — kiểm tra & cập nhật tại chỗ Antigravity
- `antigravity-ide.sh` — kiểm tra & cập nhật tại chỗ Antigravity IDE
- `jetbrains.sh` — kiểm tra JetBrains IDEs (`~/Applications/*/product-info.json`) và hiện link tải chính thức
- `local-deb.sh` — kiểm tra & cập nhật các gói `.deb` rời (`dbeaver-ce`, `onlyoffice-desktopeditors`, `cloudflared`, `docker-desktop`) và gắn nhãn gói cục bộ

## Cài đặt trên máy Ubuntu 24.04+ khác (chỉ cần 1 file binary ~2.4 MB)

Cài nhanh bằng 1 lệnh (tự tải bản mới nhất, kiểm tra SHA-256 và chạy `--install`):

```bash
curl -fsSL https://raw.githubusercontent.com/ngochung04/ubuntu-updater/master/install.sh | bash
```

Hoặc tải thủ công `ubuntu-updater-linux-amd64` từ [GitHub Releases](https://github.com/ngochung04/ubuntu-updater/releases/latest) rồi chạy:

```bash
chmod +x ./ubuntu-updater-linux-amd64
./ubuntu-updater-linux-amd64 --install
```

Lệnh `--install` tự copy binary vào `~/.local/bin/ubuntu-updater`, tạo shortcut menu ứng dụng và cài sẵn 4 script mặc định vào `~/.config/ubuntu-updater/scripts/` (không ghi đè script bạn đã chỉnh). Gỡ bỏ bằng `ubuntu-updater --uninstall`.

## Tự cập nhật & phát hành bản mới

App tự kiểm tra bản phát hành mới nhất từ `ngochung04/ubuntu-updater` (xác thực ELF + SHA-256 và thay thế atomic ngay trong giao diện). Để phát hành bản mới:

```bash
git tag v0.2.0
git push origin master v0.2.0
```

GitHub Actions (`.github/workflows/release.yml`) sẽ tự build trên `ubuntu-24.04`, nén UPX và đăng GitHub Release kèm `SHA256SUMS`.

## Build từ source

```bash
make test
make install
```

- `make install` chỉ copy script mặc định nếu chưa tồn tại trong `~/.config/ubuntu-updater/scripts/` (giữ nguyên chỉnh sửa riêng của bạn).
- Dùng `make install-scripts` nếu muốn ghi đè đồng bộ lại script mặc định từ repo.

## Sử dụng

- Mở cửa sổ desktop: `ubuntu-updater` (hoặc tìm **Ubuntu Updater** trong menu ứng dụng Ubuntu)
- Quét nhanh trên terminal (không mở GUI): `ubuntu-updater --check`
- Xuất JSON: `ubuntu-updater --json`
