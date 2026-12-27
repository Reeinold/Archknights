#!/usr/bin/env bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

PKGNAME="archknights-bin"
AUR_REPO="ssh://aur@aur.archlinux.org/${PKGNAME}.git"
VERSION="${1:-}"
if [ -z "$VERSION" ]; then
  VERSION="$(git describe --tags --abbrev=0 2>/dev/null | sed 's/^v//' || true)"
fi
VERSION="${VERSION#v}"
if [ -z "$VERSION" ]; then
  echo "Usage: $0 <version>  (e.g. $0 1.0.0)" >&2
  exit 1
fi

TAG="v${VERSION}"
ARCHIVE="Archknights-${TAG}-linux-x86_64.tar.gz"
SUMS_URL="https://github.com/Reeinold/Archknights/releases/download/${TAG}/SHA256SUMS.txt"

echo "==> Fetching SHA-256 for ${TAG}..."
SHA256="$(curl -fsSL "$SUMS_URL" | awk -v f="$ARCHIVE" '$2 == f || $2 == "*"f {print $1; exit}')"
if [ -z "$SHA256" ]; then
  echo "Error: could not find checksum for ${ARCHIVE} at ${SUMS_URL}" >&2
  exit 1
fi

PKGBUILD="aur/${PKGNAME}/PKGBUILD"
echo "==> Updating ${PKGBUILD} to pkgver=${VERSION} sha256=${SHA256}..."
sed -i -E "s/^pkgver=.*/pkgver=${VERSION}/" "$PKGBUILD"
sed -i -E "s/^pkgrel=.*/pkgrel=1/" "$PKGBUILD"
sed -i -E "s/^sha256sums=.*/sha256sums=('${SHA256}')/" "$PKGBUILD"

echo "==> Regenerating .SRCINFO..."
(cd "aur/${PKGNAME}" && makepkg --printsrcinfo > .SRCINFO)

TMPDIR="$(mktemp -d)"
trap 'rm -rf "$TMPDIR"' EXIT

echo "==> Cloning AUR repository ${AUR_REPO}..."
git clone "$AUR_REPO" "${TMPDIR}/${PKGNAME}"
cp "aur/${PKGNAME}/PKGBUILD" "aur/${PKGNAME}/.SRCINFO" "${TMPDIR}/${PKGNAME}/"
cd "${TMPDIR}/${PKGNAME}"

if git diff --quiet && [ -z "$(git ls-files --others --exclude-standard)" ]; then
  echo "AUR package ${PKGNAME} is already up to date at ${VERSION}."
  exit 0
fi

git add PKGBUILD .SRCINFO
git commit -m "Update ${PKGNAME} to ${VERSION}"
git push origin HEAD:master
echo "==> Published ${PKGNAME} ${VERSION} to AUR! Users can now run: yay -S ${PKGNAME}"
