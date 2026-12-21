#!/usr/bin/env bash
set -euo pipefail

REPO="ngochung04/updeck"
ASSET="updeck-linux-amd64"
VERSION="${VERSION:-latest}"

if [ "$(uname -s)" != "Linux" ]; then
  echo "Error: updeck only supports Linux (Ubuntu 24.04+)." >&2
  exit 1
fi

ARCH="$(uname -m)"
if [ "$ARCH" != "x86_64" ] && [ "$ARCH" != "amd64" ]; then
  echo "Error: prebuilt binaries are currently available for x86_64/amd64 only (detected: $ARCH)." >&2
  exit 1
fi

if [ "$VERSION" = "latest" ]; then
  BASE_URL="https://github.com/${REPO}/releases/latest/download"
else
  BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
fi

fetch() {
  local url="$1" out="$2"
  if command -v curl >/dev/null 2>&1; then
    curl -fL --progress-bar "$url" -o "$out"
  elif command -v wget >/dev/null 2>&1; then
    wget -q --show-progress "$url" -O "$out"
  else
    echo "Error: curl or wget is required to download updeck." >&2
    exit 1
  fi
}

TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

echo "Downloading ${ASSET} (${VERSION}) from ${REPO}..."
fetch "${BASE_URL}/${ASSET}" "${TMPDIR}/${ASSET}"

if command -v sha256sum >/dev/null 2>&1; then
  if fetch "${BASE_URL}/SHA256SUMS" "${TMPDIR}/SHA256SUMS" 2>/dev/null; then
    echo "Verifying SHA-256 checksum..."
    (cd "$TMPDIR" && grep " ${ASSET}$" SHA256SUMS | sha256sum -c --status -)
  fi
fi

chmod +x "${TMPDIR}/${ASSET}"
"${TMPDIR}/${ASSET}" --install

if [[ ":$PATH:" != *":$HOME/.local/bin:"* ]]; then
  echo
  echo "Note: ~/.local/bin is not in your current PATH. Restart your shell or add:"
  echo '  export PATH="$HOME/.local/bin:$PATH"'
fi
