#!/usr/bin/env bash
# Drop-in ubuntu-updater script for standalone .deb packages ([installed,local]).
# Checks upstream releases (zero GitHub API quota via HEAD /releases/latest)
# and installs selected .deb packages in one pkexec batch, keeping downloads in ~/Downloads/ubuntu-updater.
set -euo pipefail

cmd="${1:-}"
shift || true

case "$cmd" in
  check)
    exec python3 - <<'PY'
import concurrent.futures, json, os, platform, re, subprocess, urllib.request

arch = "arm64" if platform.machine() in ("aarch64", "arm64") else "amd64"

env = dict(os.environ, LC_ALL="C")
try:
    out = subprocess.check_output(["apt", "list", "--installed"], env=env, text=True, stderr=subprocess.DEVNULL)
except Exception:
    print("[]")
    raise SystemExit(0)

local_re = re.compile(r"^([^/\s]+)/\S+\s+(\S+)\s+\S+\s+\[installed,local\]")
locals_list = []
for line in out.splitlines():
    m = local_re.match(line.strip())
    if m and not m.group(1).endswith("-archive-keyring"):
        locals_list.append((m.group(1), m.group(2)))

if not locals_list:
    print("[]")
    raise SystemExit(0)

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

no_redir = urllib.request.build_opener(NoRedirect())

def strip_deb_rev(v: str) -> str:
    v = re.sub(r"^\d+:", "", v.strip())
    for sep in ("-", "+", "~"):
        if sep in v:
            v = v.split(sep, 1)[0]
    return v.strip()

def norm_ver(v: str) -> str:
    return re.sub(r"^(?:[a-zA-Z][a-zA-Z0-9._-]*-)?[vV](?=\d)", "", v.strip())

def gh_latest_tag(repo: str) -> str:
    req = urllib.request.Request(
        f"https://github.com/{repo}/releases/latest",
        method="HEAD",
        headers={"User-Agent": "ubuntu-updater/1.0"},
    )
    try:
        no_redir.open(req, timeout=10)
    except urllib.error.HTTPError as e:
        loc = e.headers.get("Location", "")
        marker = "/releases/tag/"
        if marker in loc:
            return loc.split(marker, 1)[1].split("?", 1)[0].strip("/")
    return ""

def docker_desktop_latest() -> tuple[str, str]:
    url = f"https://desktop.docker.com/linux/main/{arch}/appcast.xml"
    req = urllib.request.Request(url, headers={"User-Agent": "ubuntu-updater/1.0"})
    with urllib.request.urlopen(req, timeout=12) as resp:
        text = resp.read().decode("utf-8", errors="replace")
    for enc in re.findall(r"<enclosure\b[^>]*>", text):
        um = re.search(r'\burl="([^"]+)"', enc)
        vm = re.search(r'shortVersionString="([^"]+)"', enc)
        if um and vm:
            return vm.group(1), um.group(1)
    return "", ""

def ver_key(v: str):
    return [int(p) if p.isdigit() else p for p in re.split(r"[.\-_+~]+", v) if p]

def is_newer(cur: str, lat: str) -> bool:
    if not lat:
        return False
    if not cur:
        return True
    a, b = ver_key(cur), ver_key(lat)
    m = max(len(a), len(b))
    for i in range(m):
        va = a[i] if i < len(a) else 0
        vb = b[i] if i < len(b) else 0
        if type(va) is type(vb):
            if va != vb:
                return va < vb
        else:
            sa, sb = str(va), str(vb)
            if sa != sb:
                return sa < sb
    return False

def check_one(entry):
    pkg, raw_ver = entry
    cur = strip_deb_rev(raw_ver)

    def known(label, latest, dl_url, detail):
        lat = norm_ver(latest)
        outdated = is_newer(cur, lat)
        return {
            "id": pkg,
            "name": label,
            "source": "local-deb",
            "group": "manual_deb",
            "installed": cur,
            "latest": lat,
            "status": "outdated" if outdated else "up_to_date",
            "needs_root": True,
            "detail": detail,
            "action_url": dl_url,
            "can_update": bool(dl_url and outdated),
        }

    try:
        if pkg == "dbeaver-ce":
            tag = gh_latest_tag("dbeaver/dbeaver")
            if tag:
                v = norm_ver(tag)
                return known("DBeaver CE", v, f"https://github.com/dbeaver/dbeaver/releases/download/{tag}/dbeaver-ce_{v}_{arch}.deb", "Gói .deb rời (GitHub dbeaver/dbeaver)")
        elif pkg == "onlyoffice-desktopeditors":
            tag = gh_latest_tag("ONLYOFFICE/DesktopEditors")
            if tag:
                return known("ONLYOFFICE Desktop", tag, f"https://github.com/ONLYOFFICE/DesktopEditors/releases/download/{tag}/onlyoffice-desktopeditors_{arch}.deb", "Gói .deb rời (GitHub ONLYOFFICE)")
        elif pkg == "cloudflared":
            tag = gh_latest_tag("cloudflare/cloudflared")
            if tag:
                return known("cloudflared", tag, f"https://github.com/cloudflare/cloudflared/releases/download/{tag}/cloudflared-linux-{arch}.deb", "Gói .deb rời (GitHub cloudflare)")
        elif pkg == "docker-desktop":
            v, u = docker_desktop_latest()
            if v and u:
                return known("Docker Desktop", v, u, "Gói .deb rời (Docker Desktop)")
    except Exception:
        pass

    return {
        "id": pkg,
        "name": pkg,
        "source": "local-deb",
        "group": "manual_deb",
        "installed": cur,
        "status": "local",
        "can_update": False,
        "needs_root": True,
        "detail": "Gói .deb cài cục bộ (không có repo APT)",
    }

with concurrent.futures.ThreadPoolExecutor(max_workers=6) as pool:
    items = list(pool.map(check_one, locals_list))

print(json.dumps(items, ensure_ascii=False))
PY
    ;;
  update)
    if [ "$#" -eq 0 ]; then
      echo "Cần truyền tên gói .deb cần cập nhật." >&2
      exit 1
    fi
    exec python3 - "$@" <<'PY'
import os, platform, re, subprocess, sys, urllib.request

arch = "arm64" if platform.machine() in ("aarch64", "arm64") else "amd64"
dl_dir = os.path.expanduser("~/Downloads/ubuntu-updater")
os.makedirs(dl_dir, exist_ok=True)

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, req, fp, code, msg, headers, newurl):
        return None

no_redir = urllib.request.build_opener(NoRedirect())

def norm_ver(v: str) -> str:
    return re.sub(r"^(?:[a-zA-Z][a-zA-Z0-9._-]*-)?[vV](?=\d)", "", v.strip())

def gh_latest_tag(repo: str) -> str:
    req = urllib.request.Request(
        f"https://github.com/{repo}/releases/latest",
        method="HEAD",
        headers={"User-Agent": "ubuntu-updater/1.0"},
    )
    try:
        no_redir.open(req, timeout=10)
    except urllib.error.HTTPError as e:
        loc = e.headers.get("Location", "")
        if "/releases/tag/" in loc:
            return loc.split("/releases/tag/", 1)[1].split("?", 1)[0].strip("/")
    raise RuntimeError(f"không lấy được tag mới nhất từ {repo}")

def resolve_deb(pkg: str) -> tuple[str, str]:
    if pkg == "dbeaver-ce":
        tag = gh_latest_tag("dbeaver/dbeaver")
        v = norm_ver(tag)
        return f"https://github.com/dbeaver/dbeaver/releases/download/{tag}/dbeaver-ce_{v}_{arch}.deb", f"dbeaver-ce_{v}_{arch}.deb"
    if pkg == "onlyoffice-desktopeditors":
        tag = gh_latest_tag("ONLYOFFICE/DesktopEditors")
        v = norm_ver(tag)
        return f"https://github.com/ONLYOFFICE/DesktopEditors/releases/download/{tag}/onlyoffice-desktopeditors_{arch}.deb", f"onlyoffice-desktopeditors_{v}_{arch}.deb"
    if pkg == "cloudflared":
        tag = gh_latest_tag("cloudflare/cloudflared")
        v = norm_ver(tag)
        return f"https://github.com/cloudflare/cloudflared/releases/download/{tag}/cloudflared-linux-{arch}.deb", f"cloudflared_{v}_{arch}.deb"
    if pkg == "docker-desktop":
        url = f"https://desktop.docker.com/linux/main/{arch}/appcast.xml"
        req = urllib.request.Request(url, headers={"User-Agent": "ubuntu-updater/1.0"})
        with urllib.request.urlopen(req, timeout=12) as resp:
            text = resp.read().decode("utf-8", errors="replace")
        for enc in re.findall(r"<enclosure\b[^>]*>", text):
            um = re.search(r'\burl="([^"]+)"', enc)
            vm = re.search(r'shortVersionString="([^"]+)"', enc)
            if um and vm:
                return um.group(1), f"docker-desktop_{vm.group(1)}_{arch}.deb"
        raise RuntimeError("không tìm thấy URL Docker Desktop trong appcast")
    raise RuntimeError(f"chưa cấu hình nguồn tải .deb cho {pkg}")

downloaded = []
for pkg in sys.argv[1:]:
    url, fname = resolve_deb(pkg)
    dest = os.path.join(dl_dir, fname)
    part = dest + ".part"
    print(f"Đang tải {pkg}: {url}", flush=True)
    req = urllib.request.Request(url, headers={"User-Agent": "ubuntu-updater/1.0"})
    with urllib.request.urlopen(req) as resp, open(part, "wb") as f:
        total = int(resp.headers.get("Content-Length") or 0)
        got = 0
        last_pct = -1
        while True:
            chunk = resp.read(65536)
            if not chunk:
                break
            f.write(chunk)
            got += len(chunk)
            if total > 0:
                pct = min(100, int(got * 100 / total))
                if pct != last_pct and (pct == 100 or pct - last_pct >= 2):
                    last_pct = pct
                    print(f"PROGRESS:{pct} Đang tải {pkg} ({got/1048576:.1f} / {total/1048576:.1f} MB)", flush=True)
    os.replace(part, dest)
    downloaded.append(dest)
    print(f"Đã tải xong: {dest}", flush=True)

if downloaded:
    print(f"Đang cài {len(downloaded)} gói .deb qua pkexec...", flush=True)
    rc = subprocess.call(["pkexec", "env", "DEBIAN_FRONTEND=noninteractive", "apt-get", "install", "-y", *downloaded])
    if rc != 0:
        print("Cài đặt qua pkexec không thành công hoặc bị từ chối quyền.", file=sys.stderr)
        for p in downloaded:
            print(f"-> File .deb đã lưu sẵn tại: {p}", flush=True)
        raise SystemExit(rc)
PY
    ;;
  *)
    echo "Dùng: $0 check | update <pkg...>" >&2
    exit 1
    ;;
esac
