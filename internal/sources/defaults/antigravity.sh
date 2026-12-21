#!/usr/bin/env bash
# Kiểm tra và cập nhật tại chỗ Antigravity (giữ nguyên đường dẫn & symlink hiện có)
set -euo pipefail

APP_ID="antigravity"
APP_NAME="Antigravity"
APP_DIR_NAME="Antigravity"
APP_BIN="antigravity"
ALT_APP_BIN="antigravity-app"
DOWNLOAD_PAGE="https://antigravity.google/download"

case "$(uname -m)" in
  x86_64) ARCH="linux-x64" ;;
  aarch64 | arm64) ARCH="linux-arm" ;;
  *) echo "Kiến trúc không hỗ trợ: $(uname -m)" >&2; exit 1 ;;
esac

json_escape() {
  local s=$1
  s=${s//\\/\\\\}; s=${s//\"/\\\"}; s=${s//$'\n'/\\n}; s=${s//$'\r'/}; s=${s//$'\t'/\\t}
  printf '%s' "$s"
}

trim_quotes() {
  local s=$1
  s="${s#"${s%%[![:space:]]*}"}"; s="${s%"${s##*[![:space:]]*}"}"
  case "$s" in \"*\") s="${s#\"}"; s="${s%\"}" ;; \'*\') s="${s#\'}"; s="${s%\'}" ;; esac
  printf '%s\n' "$s"
}

has_real_bin() {
  local dir=$1
  ([ -x "$dir/$APP_BIN" ] && [ ! -L "$dir/$APP_BIN" ]) || ([ -x "$dir/$ALT_APP_BIN" ] && [ ! -L "$dir/$ALT_APP_BIN" ])
}

is_safe_dir() {
  local dir=$1 real
  [ -d "$dir" ] || return 1
  real=$(readlink -f "$dir" 2>/dev/null) || return 1
  case "$real" in
    /|/bin|/sbin|/usr|/usr/bin|/usr/sbin|/usr/local|/usr/local/bin|/opt|"$HOME"|"$HOME/bin"|"$HOME/.local"|"$HOME/.local/bin"|"$HOME/Applications") return 1 ;;
  esac
  has_real_bin "$real" || return 1
  [ -d "$real/resources" ] || [ -f "$real/.installed-version" ]
}

is_pkg_managed() {
  local real
  real=$(readlink -f "$1" 2>/dev/null || echo "$1")
  case "$real" in /usr/local/*) ;; /usr/*) return 0 ;; esac
  command -v dpkg-query >/dev/null 2>&1 && (dpkg-query -S "$real/$APP_BIN" >/dev/null 2>&1 || dpkg-query -S "$real/$ALT_APP_BIN" >/dev/null 2>&1)
}

extract_paths() {
  local q="'" dq='"' bins="(${APP_BIN}|${ALT_APP_BIN})"
  grep -oE "(${dq}/[^${dq}[:cntrl:]]+/(bin/)?${bins}${dq}|${q}/[^${q}[:cntrl:]]+/(bin/)?${bins}${q}|(^|[[:space:]=])/[^${q}${dq}[:space:]]+/(bin/)?${bins}([[:space:]]|\$))" <<<"$1" 2>/dev/null \
    | sed -E 's/^[[:space:]=]+//; s/[[:space:]]+$//' || true
}

from_bin_path() {
  local real dir parent
  [ -n "$1" ] || return 1
  real=$(readlink -f "$1" 2>/dev/null) || return 1
  [ -f "$real" ] || return 1
  dir=$(dirname "$real")
  if is_safe_dir "$dir"; then echo "$dir"; return 0; fi
  if [ "$(basename "$dir")" = "bin" ]; then
    parent=$(dirname "$dir")
    if is_safe_dir "$parent"; then echo "$parent"; return 0; fi
  fi
  return 1
}

from_path_or_wrapper() {
  local found real size text match
  if found=$(from_bin_path "$1"); then echo "$found"; return 0; fi
  real=$(readlink -f "$1" 2>/dev/null || echo "$1")
  [ -f "$real" ] && [ -r "$real" ] || return 1
  size=$(stat -c%s "$real" 2>/dev/null || echo 999999)
  [ "$size" -le 65536 ] || return 1
  head -c 2 "$real" 2>/dev/null | grep -q '^#!' || return 1
  text=$(cat "$real" 2>/dev/null || true)
  while IFS= read -r match; do
    [ -n "$match" ] || continue
    match=$(trim_quotes "$match")
    if found=$(from_bin_path "$match"); then echo "$found"; return 0; fi
  done < <(extract_paths "$text")
  return 1
}

detect_dir() {
  local cmd_path found d f line match base sub cand b
  for b in "$APP_BIN" "$ALT_APP_BIN"; do
    cmd_path=$(command -v "$b" 2>/dev/null || true)
    if [ -n "$cmd_path" ] && found=$(from_path_or_wrapper "$cmd_path"); then echo "$found"; return 0; fi
  done
  for d in "${XDG_DATA_HOME:-$HOME/.local/share}/applications" "/usr/local/share/applications" "/usr/share/applications"; do
    [ -d "$d" ] || continue
    for f in "$d"/*.desktop; do
      [ -f "$f" ] && [ -r "$f" ] && grep -q "$APP_BIN" "$f" 2>/dev/null || continue
      while IFS= read -r line; do
        while IFS= read -r match; do
          [ -n "$match" ] || continue
          match=$(trim_quotes "$match")
          if found=$(from_path_or_wrapper "$match"); then echo "$found"; return 0; fi
        done < <(extract_paths "${line#Exec=}")
      done < <(grep -E '^Exec=' "$f" 2>/dev/null || true)
    done
  done
  for base in "$HOME/Applications" "$HOME/.local/opt" "$HOME/.local/share" "$HOME/opt" "$HOME/Apps" "/opt"; do
    for sub in "$APP_DIR_NAME" "$APP_BIN"; do
      cand="$base/$sub"
      if is_safe_dir "$cand"; then readlink -f "$cand"; return 0; fi
    done
  done
  return 1
}

read_version() {
  local dir=$1
  if [ -f "$dir/.installed-version" ]; then
    tr -d '\r\n' < "$dir/.installed-version"
  elif [ -f "$dir/resources/app/product.json" ]; then
    grep -oE '"ideVersion": *"[^"]+"' "$dir/resources/app/product.json" | head -n1 | cut -d'"' -f4 || true
  fi
}

fetch_latest() {
  local page ver
  page=$(curl -fsSL --max-time 15 "$DOWNLOAD_PAGE")
  ver=$(grep -oE 'antigravity-hub/[0-9.]+-[0-9]+' <<<"$page" | head -n1 | cut -d/ -f2 || true)
  [ -n "$ver" ] || { echo "Không đọc được phiên bản $APP_NAME từ $DOWNLOAD_PAGE" >&2; exit 1; }
  printf '%s' "$ver"
}

is_newer_base() {
  local cur="${1%%-*}" new="${2%%-*}"
  [ -n "$2" ] || return 1
  [ -n "$1" ] || return 0
  [ "$cur" != "$new" ] && [ "$(printf '%s\n%s\n' "$cur" "$new" | sort -V | tail -n1)" = "$new" ]
}

case "${1:-}" in
  check)
    dest=$(detect_dir || true)
    [ -n "$dest" ] || { echo "[]"; exit 0; }
    cur=$(read_version "$dest")
    latest=$(fetch_latest)
    detail="$dest"; can_update="false"; status="up_to_date"
    if is_pkg_managed "$dest"; then
      detail="Gói hệ thống ($dest) — cập nhật bằng APT"
      is_newer_base "$cur" "$latest" && status="outdated" || true
    elif is_newer_base "$cur" "$latest"; then
      status="outdated"
      if [ -w "$dest" ] && [ -w "$(dirname "$dest")" ]; then
        can_update="true"
      else
        detail="$dest (không có quyền ghi — giữ nguyên đường dẫn)"
      fi
    fi
    printf '{"id":"%s","name":"%s","source":"antigravity","group":"manual_deb","installed":"%s","latest":"%s","status":"%s","can_update":%s,"detail":"%s","compare_mode":"base"}\n' \
      "$APP_ID" "$APP_NAME" "$(json_escape "$cur")" "$(json_escape "$latest")" "$status" "$can_update" "$(json_escape "$detail")"
    ;;
  update)
    dest=$(detect_dir || true)
    [ -n "$dest" ] && is_safe_dir "$dest" || { echo "Không tìm thấy thư mục cài hợp lệ cho $APP_NAME." >&2; exit 1; }
    is_pkg_managed "$dest" && { echo "$APP_NAME do gói hệ thống quản lý ($dest), bỏ qua." >&2; exit 1; }
    [ -w "$dest" ] && [ -w "$(dirname "$dest")" ] || { echo "Không có quyền ghi tại $dest — giữ nguyên đường dẫn." >&2; exit 1; }
    latest=$(fetch_latest)
    url="https://storage.googleapis.com/antigravity-public/antigravity-hub/$latest/$ARCH/Antigravity.tar.gz"
    work=$(mktemp -d); trap 'rm -rf "${work:-}"' EXIT
    tar_path="$work/pkg.tar.gz"; extract_dir="$work/x"; mkdir -p "$extract_dir"
    echo "Đang tải $APP_NAME ($latest)..."
    python3 - "$url" "$tar_path" "$APP_NAME" <<'PY'
import sys, urllib.request
url, dest, label = sys.argv[1], sys.argv[2], sys.argv[3]
req = urllib.request.Request(url, headers={"User-Agent": "updeck/1.0"})
with urllib.request.urlopen(req) as resp, open(dest, "wb") as f:
    total = int(resp.headers.get("Content-Length") or 0)
    got = 0; last_pct = -1
    while True:
        chunk = resp.read(65536)
        if not chunk: break
        f.write(chunk); got += len(chunk)
        if total > 0:
            pct = min(100, int(got * 100 / total))
            if pct != last_pct and (pct == 100 or pct - last_pct >= 2):
                last_pct = pct
                print(f"PROGRESS:{pct} Đang tải {label} ({got/1048576:.1f} / {total/1048576:.1f} MB)", flush=True)
PY
    echo "Đang giải nén $APP_NAME..."
    tar -xzf "$tar_path" -C "$extract_dir"
    rm -f "$tar_path"
    extracted=""
    if has_real_bin "$extract_dir"; then
      extracted="$extract_dir"
    else
      for d in "$extract_dir"/*/; do
        [ -d "$d" ] || continue
        if has_real_bin "${d%/}"; then extracted="${d%/}"; break; fi
      done
    fi
    [ -n "$extracted" ] || { echo "Không thấy binary $APP_BIN / $ALT_APP_BIN trong gói tải về." >&2; exit 1; }
    if [ ! -e "$extracted/$APP_BIN" ] && [ -x "$extracted/$ALT_APP_BIN" ]; then
      ln -s "$ALT_APP_BIN" "$extracted/$APP_BIN"
    fi
    real_bin="$APP_BIN"
    if [ -x "$extracted/$ALT_APP_BIN" ] && [ ! -L "$extracted/$ALT_APP_BIN" ]; then
      real_bin="$ALT_APP_BIN"
    fi
    backup="${dest}.bak-updater"; rm -rf "$backup"
    mv "$dest" "$backup"
    if ! mv "$extracted" "$dest" 2>/dev/null; then
      if ! cp -a "$extracted" "$dest"; then rm -rf "$dest"; mv "$backup" "$dest"; echo "Lỗi thay thế bản mới, đã khôi phục bản cũ." >&2; exit 1; fi
    fi
    rm -rf "$backup"
    printf '%s\n' "$latest" > "$dest/.installed-version"
    # Sync StartupWMClass in user .desktop files pointing to $dest so GNOME Dock keeps the icon matched.
    user_apps="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
    if [ -d "$user_apps" ]; then
      for f in "$user_apps"/*.desktop; do
        [ -f "$f" ] && [ -w "$f" ] && grep -qF "$dest/" "$f" 2>/dev/null || continue
        if grep -qE "^StartupWMClass=(${APP_BIN}|${ALT_APP_BIN})$" "$f" 2>/dev/null; then
          sed -i -E "s/^StartupWMClass=(${APP_BIN}|${ALT_APP_BIN})$/StartupWMClass=${real_bin}/" "$f"
        fi
      done
      command -v update-desktop-database >/dev/null 2>&1 && update-desktop-database "$user_apps" 2>/dev/null || true
    fi
    echo "Đã cập nhật tại chỗ $APP_NAME -> $latest ($dest), giữ nguyên toàn bộ path & symlink."
    ;;
  *)
    echo "Dùng: $0 check | update" >&2; exit 1 ;;
esac
