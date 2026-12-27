#!/usr/bin/env bash
set -euo pipefail

REPO="${ARCHKNIGHTS_REPO:-Reeinold/Archknights}"
CHANNEL="stable"

for arg in "$@"; do
  case "$arg" in
    --experimental)
      CHANNEL="experimental"
      ;;
    -h|--help)
      echo "Usage: install.sh [--experimental]"
      echo "Downloads, verifies SHA-256, and installs Archknights into ~/.local/bin."
      exit 0
      ;;
    *)
      echo "Unknown option: $arg" >&2
      exit 1
      ;;
  esac
done

ARCH="$(uname -m)"
if [ "$ARCH" != "x86_64" ]; then
  echo "Error: Prebuilt binaries currently support x86_64 only (detected: $ARCH)." >&2
  exit 1
fi

for cmd in curl tar sha256sum; do
  if ! command -v "$cmd" >/dev/null 2>&1; then
    echo "Error: required command '$cmd' is not installed." >&2
    exit 1
  fi
done

# Check GTK4 runtime availability (warn with exact install command if missing)
if command -v ldconfig >/dev/null 2>&1; then
  if ! ldconfig -p 2>/dev/null | grep -q 'libgtk-4\.so\.1'; then
    echo "Warning: GTK4 runtime (libgtk-4.so.1) was not found. Install it with:"
    echo "  Arch / CachyOS: sudo pacman -S gtk4"
    echo "  Fedora/Bazzite: sudo dnf install gtk4"
    echo "  Ubuntu/Debian:  sudo apt install libgtk-4-1"
  fi
fi

API_URL="https://api.github.com/repos/${REPO}/releases?per_page=15"
TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

echo "==> Fetching latest ${CHANNEL} release from ${REPO}..."
JSON="$(curl -fsSL -H "Accept: application/vnd.github+json" -H "User-Agent: Archknights-Installer" "$API_URL")"

RESOLVED=""
if command -v python3 >/dev/null 2>&1; then
  RESOLVED="$(printf '%s' "$JSON" | python3 -c '
import json, sys
ch = sys.argv[1]
releases = json.load(sys.stdin)
for r in releases:
    if r.get("draft"):
        continue
    if ch == "stable" and r.get("prerelease"):
        continue
    asset_url = asset_name = sums_url = ""
    for a in r.get("assets", []):
        name = a.get("name", "")
        nl = name.lower()
        if nl in ("sha256sums.txt", "sha256sums"):
            sums_url = a.get("browser_download_url", "")
        elif "linux" in nl and ("x86_64" in nl or "amd64" in nl) and nl.endswith((".tar.gz", ".tgz")):
            asset_url = a.get("browser_download_url", "")
            asset_name = name
    if asset_url:
        print(f"{r.get(\"tag_name\", \"\")}|{asset_name}|{asset_url}|{sums_url}")
        break
' "$CHANNEL")"
else
  # Minimal fallback without python3 (latest stable release endpoint)
  if [ "$CHANNEL" = "stable" ]; then
    REL_JSON="$(curl -fsSL -H "Accept: application/vnd.github+json" -H "User-Agent: Archknights-Installer" "https://api.github.com/repos/${REPO}/releases/latest")"
    TAG="$(printf '%s' "$REL_JSON" | grep -oE '"tag_name"[[:space:]]*:[[:space:]]*"[^"]+"' | head -n1 | sed -E 's/.*"([^"]+)"$/\1/')"
    ASSET_URL="$(printf '%s' "$REL_JSON" | grep -oE '"browser_download_url"[[:space:]]*:[[:space:]]*"[^"]*linux[^"]*x86_64[^"]*\.tar\.gz"' | head -n1 | sed -E 's/.*"([^"]+)"$/\1/')"
    ASSET_NAME="$(basename "$ASSET_URL")"
    SUMS_URL="$(printf '%s' "$REL_JSON" | grep -oE '"browser_download_url"[[:space:]]*:[[:space:]]*"[^"]*SHA256SUMS\.txt"' | head -n1 | sed -E 's/.*"([^"]+)"$/\1/')"
    if [ -n "$ASSET_URL" ]; then
      RESOLVED="${TAG}|${ASSET_NAME}|${ASSET_URL}|${SUMS_URL}"
    fi
  else
    echo "Error: python3 is required to resolve --experimental releases." >&2
    exit 1
  fi
fi

if [ -z "$RESOLVED" ]; then
  echo "Error: No matching ${CHANNEL} Linux x86_64 release found for ${REPO}." >&2
  exit 1
fi

IFS='|' read -r TAG ASSET_NAME ASSET_URL SUMS_URL <<< "$RESOLVED"
echo "==> Downloading Archknights ${TAG} (${ASSET_NAME})..."
curl -fL --progress-bar "$ASSET_URL" -o "${TMPDIR}/${ASSET_NAME}"

if [ -n "$SUMS_URL" ]; then
  echo "==> Verifying SHA-256 checksum..."
  curl -fsSL "$SUMS_URL" -o "${TMPDIR}/SHA256SUMS.txt"
  (cd "$TMPDIR" && sha256sum -c --ignore-missing SHA256SUMS.txt)
fi

echo "==> Extracting and installing..."
tar -xzf "${TMPDIR}/${ASSET_NAME}" -C "$TMPDIR"
chmod +x "${TMPDIR}/arknights-linux-launcher" "${TMPDIR}/install-desktop-entry.sh"
(cd "$TMPDIR" && ./install-desktop-entry.sh)
ln -sf "$HOME/.local/bin/arknights-linux-launcher" "$HOME/.local/bin/archknights"

echo ""
echo "Archknights ${TAG} installed successfully!"
echo "  Run from your application menu ('Archknights') or via terminal: archknights"
if ! printf '%s' ":${PATH}:" | grep -q ":${HOME}/.local/bin:"; then
  echo "  Note: Add ~/.local/bin to your PATH to launch 'archknights' from any terminal."
fi
