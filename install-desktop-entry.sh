#!/usr/bin/env bash
set -euo pipefail
SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
BIN_DIR="$HOME/.local/bin"
APP_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/applications"
ICON_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor/256x256/apps"
PIXMAP_DIR="${XDG_DATA_HOME:-$HOME/.local/share}/pixmaps"

mkdir -p "$BIN_DIR" "$APP_DIR" "$ICON_DIR" "$PIXMAP_DIR"

cp --remove-destination "$SCRIPT_DIR/arknights-linux-launcher" "$BIN_DIR/arknights-linux-launcher"
chmod +x "$BIN_DIR/arknights-linux-launcher"

cp "$SCRIPT_DIR/assets/icon.png" "$ICON_DIR/com.community.arknights.linuxlauncher.png"
cp "$SCRIPT_DIR/assets/icon.png" "$PIXMAP_DIR/com.community.arknights.linuxlauncher.png"

cat > "$APP_DIR/arknights-linux-launcher.desktop" <<EOF
[Desktop Entry]
Type=Application
Name=Archknights
Comment=Archknights — Community Native Linux Client for Arknights EN (Yostar API)
Exec=$BIN_DIR/arknights-linux-launcher
Icon=com.community.arknights.linuxlauncher
Terminal=false
Categories=Game;
StartupWMClass=com.community.arknights.linuxlauncher
EOF

if command -v gio >/dev/null 2>&1; then
  gio set "$BIN_DIR/arknights-linux-launcher" metadata::custom-icon "file://$ICON_DIR/com.community.arknights.linuxlauncher.png" 2>/dev/null || true
  gio set "$SCRIPT_DIR/arknights-linux-launcher" metadata::custom-icon "file://$SCRIPT_DIR/assets/icon.png" 2>/dev/null || true
  if [ -f "$SCRIPT_DIR/dist/Arknights-EN-Linux-Launcher" ]; then
    gio set "$SCRIPT_DIR/dist/Arknights-EN-Linux-Launcher" metadata::custom-icon "file://$SCRIPT_DIR/assets/icon.png" 2>/dev/null || true
  fi
fi
chmod +x "$APP_DIR/arknights-linux-launcher.desktop" "$SCRIPT_DIR/arknights-linux-launcher.desktop" 2>/dev/null || true

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "$APP_DIR" >/dev/null 2>&1 || true
fi
if command -v gtk-update-icon-cache >/dev/null 2>&1; then
  gtk-update-icon-cache -f -t "${XDG_DATA_HOME:-$HOME/.local/share}/icons/hicolor" >/dev/null 2>&1 || true
fi

echo "Installed executable: $BIN_DIR/arknights-linux-launcher"
echo "Installed icon:       $ICON_DIR/com.community.arknights.linuxlauncher.png"
echo "Installed shortcut:   $APP_DIR/arknights-linux-launcher.desktop"
