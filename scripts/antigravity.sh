#!/usr/bin/env bash
# Drop-in ubuntu-updater script for Antigravity & Antigravity IDE.
# Updates strictly in-place on already-installed directories (never alters PATH or symlinks).
# Contract:
#   antigravity.sh check
#   antigravity.sh update [antigravity-app] [antigravity-ide]
set -euo pipefail

DOWNLOAD_PAGE="https://antigravity.google/download"

case "$(uname -m)" in
  x86_64) ARCH="linux-x64" ;;
  aarch64 | arm64) ARCH="linux-arm" ;;
  *) echo "Kiến trúc không hỗ trợ: $(uname -m)" >&2; exit 1 ;;
esac

json_escape() {
  local s=$1
  s=${s//\\/\\\\}
  s=${s//\"/\\\"}
  s=${s//$'\n'/\\n}
  s=${s//$'\r'/}
  s=${s//$'\t'/\\t}
  printf '%s' "$s"
}

trim_quotes() {
  local s=$1
  s="${s#"${s%%[![:space:]]*}"}"
  s="${s%"${s##*[![:space:]]*}"}"
  case "$s" in
    \"*\") s="${s#\"}"; s="${s%\"}" ;;
    \'*\') s="${s#\'}"; s="${s%\'}" ;;
  esac
  printf '%s\n' "$s"
}

is_safe_install_dir() {
  local dir=$1 bin=$2 real
  [ -d "$dir" ] || return 1
  real=$(readlink -f "$dir" 2>/dev/null) || return 1
  case "$real" in
    /|/bin|/sbin|/usr|/usr/bin|/usr/sbin|/usr/local|/usr/local/bin|/opt|"$HOME"|"$HOME/bin"|"$HOME/.local"|"$HOME/.local/bin"|"$HOME/Applications")
      return 1
      ;;
  esac
  [ -x "$real/$bin" ] && [ ! -L "$real/$bin" ] || return 1
  [ -d "$real/resources" ] || [ -f "$real/.installed-version" ]
}

is_pkg_managed() {
  local dir=$1 bin=$2 real
  real=$(readlink -f "$dir" 2>/dev/null || echo "$dir")
  case "$real" in
    /usr/*)
      case "$real" in
        /usr/local/*) ;;
        *) return 0 ;;
      esac
      ;;
  esac
  if command -v dpkg-query >/dev/null 2>&1 && dpkg-query -S "$real/$bin" >/dev/null 2>&1; then
    return 0
  fi
  return 1
}

extract_bin_paths() {
  local bin=$1 text=$2 q="'" dq='"'
  grep -oE "(${dq}/[^${dq}[:cntrl:]]+/(bin/)?${bin}${dq}|${q}/[^${q}[:cntrl:]]+/(bin/)?${bin}${q}|(^|[[:space:]=])/[^${q}${dq}[:space:]]+/(bin/)?${bin}([[:space:]]|\$))" <<<"$text" 2>/dev/null \
    | sed -E 's/^[[:space:]=]+//; s/[[:space:]]+$//' || true
}

candidate_from_bin_path() {
  local p=$1 bin=$2 real dir parent
  [ -n "$p" ] || return 1
  real=$(readlink -f "$p" 2>/dev/null) || return 1
  [ -f "$real" ] || return 1
  dir=$(dirname "$real")
  if is_safe_install_dir "$dir" "$bin"; then
    echo "$dir"
    return 0
  fi
  if [ "$(basename "$dir")" = "bin" ]; then
    parent=$(dirname "$dir")
    if is_safe_install_dir "$parent" "$bin"; then
      echo "$parent"
      return 0
    fi
  fi
  return 1
}

detect_from_path_or_wrapper() {
  local p=$1 bin=$2 found real size text match
  if found=$(candidate_from_bin_path "$p" "$bin"); then
    echo "$found"
    return 0
  fi
  real=$(readlink -f "$p" 2>/dev/null || echo "$p")
  [ -f "$real" ] && [ -r "$real" ] || return 1
  size=$(stat -c%s "$real" 2>/dev/null || echo 999999)
  [ "$size" -le 65536 ] || return 1
  head -c 2 "$real" 2>/dev/null | grep -q '^#!' || return 1
  text=$(cat "$real" 2>/dev/null || true)
  while IFS= read -r match; do
    [ -n "$match" ] || continue
    match=$(trim_quotes "$match")
    if found=$(candidate_from_bin_path "$match" "$bin"); then
      echo "$found"
      return 0
    fi
  done < <(extract_bin_paths "$bin" "$text")
  return 1
}

detect_from_desktop() {
  local bin=$1 d f line match found
  local dirs=(
    "${XDG_DATA_HOME:-$HOME/.local/share}/applications"
    "/usr/local/share/applications"
    "/usr/share/applications"
  )
  for d in "${dirs[@]}"; do
    [ -d "$d" ] || continue
    for f in "$d"/*.desktop; do
      [ -f "$f" ] && [ -r "$f" ] || continue
      grep -q "$bin" "$f" 2>/dev/null || continue
      while IFS= read -r line; do
        while IFS= read -r match; do
          [ -n "$match" ] || continue
          match=$(trim_quotes "$match")
          if found=$(detect_from_path_or_wrapper "$match" "$bin"); then
            echo "$found"
            return 0
          fi
        done < <(extract_bin_paths "$bin" "${line#Exec=}")
      done < <(grep -E '^Exec=' "$f" 2>/dev/null || true)
      while IFS= read -r line; do
        line=$(trim_quotes "${line#Path=}")
        if is_safe_install_dir "$line" "$bin"; then
          readlink -f "$line"
          return 0
        fi
      done < <(grep -E '^Path=' "$f" 2>/dev/null || true)
    done
  done
  return 1
}

detect_install_dir() {
  local name=$1 bin=$2 cmd_path found base sub cand
  cmd_path=$(command -v "$bin" 2>/dev/null || true)
  if [ -n "$cmd_path" ] && found=$(detect_from_path_or_wrapper "$cmd_path" "$bin"); then
    echo "$found"
    return 0
  fi
  if found=$(detect_from_desktop "$bin"); then
    echo "$found"
    return 0
  fi
  local bases=("$HOME/Applications" "$HOME/.local/opt" "$HOME/.local/share" "$HOME/opt" "$HOME/Apps" "/opt")
  local subs=("$name" "$bin")
  [ "$name" = "Antigravity-IDE" ] && subs+=("Antigravity IDE")
  for base in "${bases[@]}"; do
    for sub in "${subs[@]}"; do
      cand="$base/$sub"
      if is_safe_install_dir "$cand" "$bin"; then
        readlink -f "$cand"
        return 0
      fi
    done
  done
  return 1
}

read_installed_version() {
  local dir=$1 v=""
  if [ -f "$dir/.installed-version" ]; then
    v=$(tr -d '\r\n' < "$dir/.installed-version")
  elif [ -f "$dir/resources/app/product.json" ]; then
    v=$(grep -oE '"ideVersion": *"[^"]+"' "$dir/resources/app/product.json" | head -n1 | cut -d'"' -f4 || true)
  fi
  echo "$v"
}

fetch_latest_versions() {
  local page
  page=$(curl -fsSL --max-time 15 "$DOWNLOAD_PAGE")
  APP_LATEST=$(grep -oE 'antigravity-hub/[0-9.]+-[0-9]+' <<<"$page" | head -n1 | cut -d/ -f2 || true)
  IDE_LATEST=$(grep -oE 'antigravity/stable/[0-9.]+-[0-9]+' <<<"$page" | head -n1 | cut -d/ -f3 || true)
  [ -n "$APP_LATEST" ] && [ -n "$IDE_LATEST" ] || {
    echo "Không đọc được phiên bản từ $DOWNLOAD_PAGE" >&2
    exit 1
  }
}

base_ver() { echo "${1%%-*}"; }

is_newer_base() {
  local cur new
  [ -n "$2" ] || return 1
  [ -n "$1" ] || return 0
  cur=$(base_ver "$1")
  new=$(base_ver "$2")
  [ "$cur" != "$new" ] && [ "$(printf '%s\n%s\n' "$cur" "$new" | sort -V | tail -n1)" = "$new" ]
}

emit_product_json() {
  local id=$1 label=$2 dir_name=$3 bin=$4 latest=$5
  local dest cur detail can_update status
  dest=$(detect_install_dir "$dir_name" "$bin" || true)
  [ -n "$dest" ] || return 1

  cur=$(read_installed_version "$dest")
  detail="$dest"
  can_update="false"
  status="up_to_date"

  if is_pkg_managed "$dest" "$bin"; then
    detail="Gói hệ thống ($dest) — cập nhật bằng APT"
    is_newer_base "$cur" "$latest" && status="outdated" || status="up_to_date"
  elif is_newer_base "$cur" "$latest"; then
    status="outdated"
    if [ -w "$dest" ] && [ -w "$(dirname "$dest")" ]; then
      can_update="true"
    else
      detail="$dest (không có quyền ghi — giữ nguyên đường dẫn)"
    fi
  fi

  printf '{"id":"%s","name":"%s","source":"antigravity","group":"manual_deb","installed":"%s","latest":"%s","status":"%s","can_update":%s,"detail":"%s","compare_mode":"base"}' \
    "$(json_escape "$id")" \
    "$(json_escape "$label")" \
    "$(json_escape "$cur")" \
    "$(json_escape "$latest")" \
    "$(json_escape "$status")" \
    "$can_update" \
    "$(json_escape "$detail")"
}

cmd_check() {
  local app_dest ide_dest
  app_dest=$(detect_install_dir "Antigravity" "antigravity" || true)
  ide_dest=$(detect_install_dir "Antigravity-IDE" "antigravity-ide" || true)
  if [ -z "$app_dest" ] && [ -z "$ide_dest" ]; then
    echo "[]"
    return 0
  fi

  fetch_latest_versions
  local out=()
  local item
  if item=$(emit_product_json "antigravity-app" "Antigravity" "Antigravity" "antigravity" "$APP_LATEST"); then
    out+=("$item")
  fi
  if item=$(emit_product_json "antigravity-ide" "Antigravity IDE" "Antigravity-IDE" "antigravity-ide" "$IDE_LATEST"); then
    out+=("$item")
  fi

  printf '['
  local i
  for i in "${!out[@]}"; do
    [ "$i" -gt 0 ] && printf ','
    printf '%s' "${out[$i]}"
  done
  printf ']\n'
}

update_one() {
  local label=$1 dir_name=$2 bin=$3 url=$4 latest=$5
  local dest work tar_path extract_dir extracted backup
  dest=$(detect_install_dir "$dir_name" "$bin" || true)
  if [ -z "$dest" ] || ! is_safe_install_dir "$dest" "$bin"; then
    echo "Không tìm thấy thư mục cài hợp lệ cho $label (không tự đổi đường dẫn)." >&2
    return 1
  fi
  if is_pkg_managed "$dest" "$bin"; then
    echo "$label đang do gói hệ thống quản lý ($dest), bỏ qua." >&2
    return 1
  fi
  if [ ! -w "$dest" ] || [ ! -w "$(dirname "$dest")" ]; then
    echo "Không có quyền ghi tại $dest — giữ nguyên đường dẫn." >&2
    return 1
  fi

  work=$(mktemp -d)
  trap 'rm -rf "${work:-}"' RETURN
  tar_path="$work/pkg.tar.gz"
  extract_dir="$work/x"
  mkdir -p "$extract_dir"

  echo "Đang tải $label ($latest)..."
  python3 - "$url" "$tar_path" "$label" <<'PY'
import sys, urllib.request
url, dest, label = sys.argv[1], sys.argv[2], sys.argv[3]
req = urllib.request.Request(url, headers={"User-Agent": "ubuntu-updater/1.0"})
with urllib.request.urlopen(req) as resp, open(dest, "wb") as f:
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
                print(f"PROGRESS:{pct} Đang tải {label} ({got/1048576:.1f} / {total/1048576:.1f} MB)", flush=True)
PY
  echo "Đang giải nén $label..."
  tar -xzf "$tar_path" -C "$extract_dir"
  rm -f "$tar_path"

  if [ -x "$extract_dir/$bin" ]; then
    extracted="$extract_dir"
  else
    extracted=$(find "$extract_dir" -mindepth 1 -maxdepth 1 -type d -print -quit)
    extracted=${extracted:-$extract_dir}
  fi
  if [ ! -x "$extracted/$bin" ]; then
    echo "Không thấy file thực thi $bin trong gói tải về." >&2
    return 1
  fi

  backup="${dest}.bak-updater"
  rm -rf "$backup"
  mv "$dest" "$backup"
  if ! mv "$extracted" "$dest" 2>/dev/null; then
    if ! cp -a "$extracted" "$dest"; then
      rm -rf "$dest"
      mv "$backup" "$dest"
      echo "Lỗi chép bản mới vào $dest — đã khôi phục bản cũ." >&2
      return 1
    fi
  fi
  rm -rf "$backup"
  printf '%s\n' "$latest" > "$dest/.installed-version"
  echo "Đã cập nhật tại chỗ $label -> $latest ($dest), giữ nguyên toàn bộ path & symlink."
}

cmd_update() {
  fetch_latest_versions
  local app_url="https://storage.googleapis.com/antigravity-public/antigravity-hub/$APP_LATEST/$ARCH/Antigravity.tar.gz"
  local ide_url="https://edgedl.me.gvt1.com/edgedl/release2/j0qc3/antigravity/stable/$IDE_LATEST/$ARCH/Antigravity%20IDE.tar.gz"

  local targets=("$@")
  [ "${#targets[@]}" -eq 0 ] && targets=("antigravity-app" "antigravity-ide")

  local rc=0 t
  for t in "${targets[@]}"; do
    case "$t" in
      antigravity-app|antigravity)
        update_one "Antigravity" "Antigravity" "antigravity" "$app_url" "$APP_LATEST" || rc=1
        ;;
      antigravity-ide)
        update_one "Antigravity IDE" "Antigravity-IDE" "antigravity-ide" "$ide_url" "$IDE_LATEST" || rc=1
        ;;
      *)
        echo "Không nhận diện được mục: $t" >&2
        rc=1
        ;;
    esac
  done
  return "$rc"
}

case "${1:-}" in
  check)  shift; cmd_check "$@" ;;
  update) shift; cmd_update "$@" ;;
  *) echo "Dùng: $0 check | update [antigravity-app] [antigravity-ide]" >&2; exit 1 ;;
esac
