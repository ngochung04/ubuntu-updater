# Thiết kế: `ubuntu-updater` (Go + Native GTK4)

**Ngày:** 2026-12-17
**Trạng thái:** Đã duyệt

## 1. Mục tiêu & Phạm vi
- **Mục tiêu:** Thay thế việc phải gõ lệnh cập nhật lẻ tẻ từng ứng dụng trên Ubuntu bằng 1 ứng dụng native duy nhất tự quét toàn bộ app đang cài, hiển thị `version đang cài → version mới`, cho phép tích chọn cập nhật từng app hoặc cập nhật tất cả, kèm chế độ CLI (`--check`, `--json`).
- **Dọn dẹp `app-update`:** Gỡ symlink `~/.local/bin/app-update`, tích hợp toàn bộ logic kiểm tra & cập nhật `Antigravity` + `Antigravity IDE` vào app mới. Không chỉnh sửa hay xóa bất cứ gì trong `/mnt/newvolume/TOOL_BOX/cli-tools`.
- **Không làm (Non-goals):** Không hỗ trợ Windows/macOS hay Ubuntu < 24.04; không chạy daemon/tray ngầm (đóng cửa sổ là 0 MiB RAM); không dùng Electron/WebKit.
- **Tránh tuyệt đối (Anti-goals):** Không tự ghi đè gói do `dpkg`/APT quản lý bằng tarball; không bật hộp thoại mật khẩu lặp lại nhiều lần trong cùng 1 đợt cập nhật; không hỏi mật khẩu ngay lúc mở app chỉ để quét.

## 2. Kiến trúc & Phương án đã chọn
- **Đã cân nhắc:** (1) Python + GTK4/Libadwaita, (2) Go tĩnh `CGO_ENABLED=0` + TUI, (3) **Go + Native GTK4 (`CGO_ENABLED=1`) (Đã chọn)**.
- **Ràng buộc:** Go 1.27 (`CGO_ENABLED=1`), dùng trực tiếp `#cgo pkg-config: gtk4` (không phụ thuộc Go module ngoài hay `libgirepository1.0-dev` / `libadwaita-1-dev`), set `GSK_RENDERER=cairo` lúc khởi động (~20–30 MiB khi mở, 0 MiB khi đóng), single-instance `GtkApplication`.

## 3. Các nguồn quét tự động
1. **APT (`safe-apt` aware):** Đọc `apt list --upgradable` không cần root; tách app có `.desktop` và gom gói nền thành `Gói hệ thống Ubuntu (N gói)`. Khi `/usr/local/sbin/safe-apt` tồn tại, tự ưu tiên `sudo safe-apt update` / `upgrade` / `install <pkg...>` (gắn nhãn gói bị `DENY` khi cài lẻ); nếu không có thì fallback sang `pkexec apt`.
2. **Snap & Firmware:** `snap list` + `snap refresh --list`; `fwupdmgr get-updates --json`. Cập nhật gom trong 1 phiên `pkexec`.
3. **Antigravity & Antigravity IDE:** Cổng toàn bộ logic dò đường dẫn an toàn và cập nhật từ `app-update` sang Go.
4. **JetBrains:** Dò `product-info.json`, kiểm tra JetBrains Data Services API (`IU -> IIU`), hiện link tải chính thức.
5. **`.deb` rời (`[installed,local]`):** Check upstream không tốn quota GitHub API (`HEAD /releases/latest`) cho `dbeaver-ce`, `onlyoffice-desktopeditors`, `cloudflared`, và appcast XML cho `docker-desktop`. Tải `.deb` về `~/Downloads/ubuntu-updater/` và cài qua `pkexec` (giữ file nếu bị từ chối quyền). Các gói local tự build gắn nhãn `local`.
6. **CLI rời:** `rustup`, `codegraph`, `cua-driver`, `omo`, `claude`, `uv`, `bun`, `rtk`, `ollama`, `cursor-agent`, `herdr`.
7. **Global Dev Packages:** `bun -g`, `npm -g`, `pipx`, `uv tool`.
8. **Tùy biến:** File tùy chọn `~/.config/ubuntu-updater/custom.json`.
