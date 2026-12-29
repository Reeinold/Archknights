#!/usr/bin/env bash
set -euo pipefail

if [ $# -ne 3 ]; then
  echo "Usage: $0 <binary_path> <version> <out_dir>" >&2
  exit 1
fi

BIN_PATH="$(readlink -f "$1")"
RAW_VERSION="${2#v}"
OUT_DIR="$(mkdir -p "$3" && cd "$3" && pwd)"

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
PKGNAME="archknights-bin"
# Arch pkgver cannot contain hyphens; normalize e.g. 1.1.0-exp.1 -> 1.1.0.exp.1
PKGVER="${RAW_VERSION//-/.}"
PKGREL="1"
OUT_PKG="${OUT_DIR}/${PKGNAME}-${PKGVER}-${PKGREL}-x86_64.pkg.tar.zst"

if [ ! -f "$BIN_PATH" ]; then
  echo "Error: binary not found at $BIN_PATH" >&2
  exit 1
fi

STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

mkdir -p \
  "${STAGE}/usr/bin" \
  "${STAGE}/usr/share/applications" \
  "${STAGE}/usr/share/icons/hicolor/256x256/apps" \
  "${STAGE}/usr/share/pixmaps" \
  "${STAGE}/usr/share/licenses/${PKGNAME}"

install -m 755 "$BIN_PATH" "${STAGE}/usr/bin/arknights-linux-launcher"
ln -s arknights-linux-launcher "${STAGE}/usr/bin/archknights"
install -m 644 "${SCRIPT_DIR}/assets/icon.png" "${STAGE}/usr/share/icons/hicolor/256x256/apps/com.community.arknights.linuxlauncher.png"
install -m 644 "${SCRIPT_DIR}/assets/icon.png" "${STAGE}/usr/share/pixmaps/com.community.arknights.linuxlauncher.png"
install -m 644 "${SCRIPT_DIR}/LICENSE" "${STAGE}/usr/share/licenses/${PKGNAME}/LICENSE"

cat > "${STAGE}/usr/share/applications/archknights.desktop" <<'EOF'
[Desktop Entry]
Type=Application
Name=Archknights
Comment=Archknights — Community Native Linux Client for Arknights EN (Yostar API)
Exec=/usr/bin/arknights-linux-launcher
Icon=com.community.arknights.linuxlauncher
Terminal=false
Categories=Game;
StartupWMClass=com.community.arknights.linuxlauncher
EOF
chmod 644 "${STAGE}/usr/share/applications/archknights.desktop"

SIZE="$(du -sb "${STAGE}/usr" | awk '{print $1}')"
BUILDDATE="$(date +%s)"

cat > "${STAGE}/.PKGINFO" <<EOF
pkgname = ${PKGNAME}
pkgbase = ${PKGNAME}
pkgver = ${PKGVER}-${PKGREL}
pkgdesc = Native Linux desktop launcher (GTK4 + Go) for Arknights EN PC Client via Proton, UMU, and Wine
url = https://github.com/Reeinold/Archknights
builddate = ${BUILDDATE}
packager = Reeinold <Reeinold@users.noreply.github.com>
size = ${SIZE}
arch = x86_64
license = MIT
conflict = archknights
conflict = archknights-git
provides = archknights
depend = gtk4
depend = glibc
optdepend = umu-launcher: Recommended Proton runner outside Steam
optdepend = wine: Run Arknights via system Wine
optdepend = gamemode: Boost CPU/GPU priority while playing
optdepend = mangohud: Live FPS and frame-time overlay
optdepend = libnotify: Desktop update notifications
EOF

(
  cd "$STAGE"
  LANG=C bsdtar -czf .MTREE --format=mtree \
    --options='!all,use-set,type,uid,gid,mode,time,size,md5,sha256,link' \
    .PKGINFO usr
  LANG=C bsdtar --zstd --uid 0 --gid 0 --uname root --gname root \
    -cf "$OUT_PKG" .PKGINFO .MTREE usr
)

echo "Built Arch package: ${OUT_PKG}"
