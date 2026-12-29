#!/usr/bin/env bash
set -euo pipefail

if [ $# -ne 2 ]; then
  echo "Usage: $0 <stable|experimental> <version>"
  echo "  Examples:"
  echo "    $0 stable 1.0.1"
  echo "    $0 experimental 1.1.0-exp.1"
  exit 1
fi

CHANNEL="$1"
VERSION="${2#v}"
TAG="v${VERSION}"
REPO="${ARCHKNIGHTS_REPO:-Reeinold/Archknights}"

case "$CHANNEL" in
  stable)
    if echo "$VERSION" | grep -qE -- '-(exp|rc|beta|alpha)'; then
      echo "Error: stable release version must NOT contain -exp/-rc/-beta/-alpha: $VERSION"
      exit 1
    fi
    ;;
  experimental)
    if ! echo "$VERSION" | grep -qE -- '-(exp|rc|beta|alpha)'; then
      echo "Error: experimental release version must contain -exp, -rc, -beta, or -alpha (e.g. 1.1.0-exp.1): $VERSION"
      exit 1
    fi
    ;;
  *)
    echo "Error: channel must be 'stable' or 'experimental'"
    exit 1
    ;;
esac

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$SCRIPT_DIR"

echo "==> Checking C warnings, go vet, and race tests..."
gcc -Wall -Wextra -fsyntax-only $(pkg-config --cflags gtk4 gio-2.0) internal/desktop/ui.c internal/desktop/tray.c
go vet ./...
go test -race -count=1 ./...

ARCHIVE="Archknights-${TAG}-linux-x86_64.tar.gz"
rm -rf dist/pkg
mkdir -p dist/pkg/assets

echo "==> Building ${TAG} (${CHANNEL}) for ${REPO}..."
go build -ldflags="-s -w -X arknights-linux-launcher/internal/updater.AppVersion=${VERSION} -X arknights-linux-launcher/internal/updater.AppChannel=${CHANNEL} -X arknights-linux-launcher/internal/updater.DefaultRepo=${REPO}" -o dist/pkg/arknights-linux-launcher .
cp install-desktop-entry.sh README.md LICENSE dist/pkg/
cp assets/icon.png dist/pkg/assets/icon.png

tar -czf "dist/${ARCHIVE}" -C dist/pkg arknights-linux-launcher install-desktop-entry.sh assets/icon.png README.md LICENSE
rm -rf dist/pkg
(cd dist && sha256sum "${ARCHIVE}" > SHA256SUMS.txt)

echo "==> Built:"
ls -lh "dist/${ARCHIVE}" dist/SHA256SUMS.txt

if git rev-parse --git-dir >/dev/null 2>&1; then
  if git rev-parse "$TAG" >/dev/null 2>&1; then
    echo "Note: git tag $TAG already exists (skipping tag creation)."
  else
    git tag -a "$TAG" -m "Archknights ${TAG} (${CHANNEL})"
    echo "==> Created git tag ${TAG}"
  fi
fi

echo ""
echo "Next steps to publish ${CHANNEL} release ${TAG}:"
echo "  git push origin main ${TAG}"
echo "GitHub Actions will build and publish it as a $( [ "$CHANNEL" = "experimental" ] && echo "Pre-release (Experimental)" || echo "Latest Stable release" )."
