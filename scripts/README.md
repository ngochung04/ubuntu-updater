# Drop-in Update Scripts (`~/.config/ubuntu-updater/scripts/`)

Mọi file có quyền thực thi (`chmod +x`) nằm trong `~/.config/ubuntu-updater/scripts/` sẽ tự động được `ubuntu-updater` quét song song khi khởi động và khi bấm **Quét lại**.

## Giao ước 2 lệnh

1. **`<script> check`** — in ra stdout 1 JSON object `{...}` hoặc mảng JSON `[{...}, ...]` (trống hoặc `[]` nếu app chưa cài trên máy):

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

Các trường tùy chọn: `source` (mặc định là tên file script), `group` (`manual_deb` | `cli` | `dev_pkg` | `system`), `status` (`outdated` | `up_to_date` | `manual` | `local` — bỏ trống sẽ tự so `installed` vs `latest`), `compare_mode` (`"base"` chỉ so phần trước dấu `-`), `action_url` (hiện nút `Tải về ↗`), `needs_root`.

2. **`<script> update [id1 id2 ...]`** — chạy lệnh cập nhật và in log ra stdout/stderr (sẽ stream realtime vào khung Nhật ký của app).
   - Muốn hiển thị thanh tiến trình `%` thay vì in nhiều dòng log, chỉ cần in dòng dạng:
     `PROGRESS:42 Đang tải MyApp (12.5 / 30.0 MB)`

## Mẫu thêm app mới (10 dòng)

```bash
#!/usr/bin/env bash
set -euo pipefail
case "${1:-}" in
  check)
    cur=$(myapp --version | grep -oE '[0-9.]+' | head -n1)
    latest=$(curl -sSI https://github.com/org/myapp/releases/latest | grep -i '^location:' | sed -E 's|.*/tag/v?([^[:space:]]+).*|\1|')
    printf '{"name":"MyApp","installed":"%s","latest":"%s","detail":"~/Applications/MyApp"}\n' "$cur" "$latest"
    ;;
  update)
    echo "Đang cập nhật MyApp..."
    # lệnh tải & thay thế tại chỗ của bạn
    ;;
esac
```
