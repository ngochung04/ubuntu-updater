#!/usr/bin/env bash
# Drop-in ubuntu-updater script for JetBrains IDEs (~/Applications & Toolbox).
# Reports latest release + official download URL (does not overwrite a running IDE).
set -euo pipefail

cmd="${1:-}"
case "$cmd" in
  check)
    exec python3 - <<'PY'
import glob, json, os, platform, urllib.request

API_MAP = {
    "IU": "IIU",
    "IC": "IIC",
    "PY": "PCP",
    "PC": "PCC",
    "DB": "DG",
}

home = os.path.expanduser("~")
patterns = [
    os.path.join(home, "Applications", "*", "product-info.json"),
    os.path.join(home, ".local", "share", "JetBrains", "Toolbox", "apps", "*", "*", "product-info.json"),
]

found = []
for pat in patterns:
    found.extend(glob.glob(pat))

if not found:
    print("[]")
    raise SystemExit(0)

is_arm = platform.machine() in ("aarch64", "arm64")
items = []

for info_path in sorted(set(found)):
    try:
        with open(info_path, "r", encoding="utf-8") as f:
            pi = json.load(f)
    except Exception:
        continue
    code = pi.get("productCode", "")
    cur = pi.get("version", "")
    name = pi.get("name", "")
    if not (code and cur and name):
        continue

    api_code = API_MAP.get(code, code)
    url = f"https://data.services.jetbrains.com/products/releases?code={api_code}&latest=true&type=release"
    try:
        req = urllib.request.Request(url, headers={"User-Agent": "ubuntu-updater/1.0"})
        with urllib.request.urlopen(req, timeout=12) as resp:
            data = json.loads(resp.read().decode("utf-8"))
        rels = data.get(api_code) or []
        if not rels:
            continue
        rel = rels[0]
        latest = rel.get("version", "")
        downloads = rel.get("downloads") or {}
        dl_key = "linuxARM64" if (is_arm and "linuxARM64" in downloads) else "linux"
        dl_link = (downloads.get(dl_key) or {}).get("link", "")
    except Exception:
        continue

    inst_dir = os.path.dirname(info_path)
    items.append({
        "id": api_code.lower(),
        "name": name,
        "source": "jetbrains",
        "group": "manual_deb",
        "installed": cur,
        "latest": latest,
        "can_update": False,
        "detail": f"{inst_dir} (mở link tải để cập nhật an toàn)",
        "action_url": dl_link,
    })

print(json.dumps(items, ensure_ascii=False))
PY
    ;;
  update)
    echo "JetBrains IDE chỉ mở link tải chính thức để tránh ghi đè khi IDE đang chạy."
    ;;
  *)
    echo "Dùng: $0 check | update" >&2
    exit 1
    ;;
esac
