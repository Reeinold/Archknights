<div align="center">
  <img src="docs/images/archknights-logo.png" alt="Archknights — Arknights Arch Linux Launcher Logo" width="128" />
  <h1>Archknights</h1>
  <p><strong>Arknights Linux &amp; Arknights Arch Linux Native PC Launcher</strong></p>
  <p>
    <a href="https://github.com/Reeinold/Archknights/releases"><img src="https://img.shields.io/github/v/release/Reeinold/Archknights?include_prereleases&style=flat-square&color=00b8f0" alt="Release" /></a>
    <a href="LICENSE"><img src="https://img.shields.io/github/license/Reeinold/Archknights?style=flat-square&color=22c55e" alt="License: MIT" /></a>
    <img src="https://img.shields.io/badge/Platform-Linux%20x86__64-0d131d?style=flat-square&logo=linux&logoColor=white" alt="Platform: Linux x86_64" />
    <img src="https://img.shields.io/badge/Built%20with-GTK4%20%2B%20Go-3584e4?style=flat-square" alt="Built with GTK4 + Go" />
  </p>
</div>

**Archknights** is a lightweight, native **Arknights Linux** desktop client (**Launcher Arknights Arch** / **Arknights Arch Linux**) built with **GTK4 + Go** (~8 MB single binary, no Electron or browser overhead) for playing the official **Arknights EN PC Client** on Linux (**Arch Linux, CachyOS, Fedora, Bazzite, Ubuntu, Debian, and SteamOS**). It speaks directly to Yostar's official launcher API to download, verify, update, and launch Arknights via **Proton, UMU, Wine, and DXVK** on **Hyprland, KDE Plasma, GNOME, Sway, and X11**.

> **Unofficial Community Project:** Archknights is an independent open-source project and is **not** affiliated with, endorsed by, or supported by Hypergryph or Yostar.

---

## Why I Built Archknights

The official Arknights EN PC launcher (`Arknights_EN_Gamelauncher-1.8.1-setup.exe`) is distributed as a Windows-only executable. I built **Archknights** for the Linux community so players can install, update, and enjoy the official Arknights PC client natively on Linux — without needing to install Windows, dual-boot, or rely on heavy emulators.

---

## Important Notices

> **⚠️ In-Game Payments Have NOT Been Tested**
> Real-money purchases / top-up checkout flows inside the game have **not** been tested on Linux yet. Please use caution or complete purchases on an officially supported platform (Android, iOS, or official Windows client) until payment behavior is verified.

> **🌐 Language Support (Launcher vs. In-Game Text)**
> The **Archknights launcher UI** supports **5 languages** — **English, Indonesian, Japanese, Chinese, and Korean** — with a first-run language picker and a switcher in the top bar.
> **However, in-game text and voice languages are controlled by Arknights itself** and must be configured inside the game's own Settings menu.

---

## Tested Hardware & Multi-GPU / Multi-Distro Support

Archknights was developed and benchmarked primarily on:

| Component | Tested Development Machine |
|---|---|
| **OS / Distro** | Arch Linux |
| **Desktop / Compositor** | Hyprland 0.57.2 (Lua IPC) |
| **CPU** | AMD Ryzen 7 255 (8C / 16T, Zen 4) |
| **GPU / Driver** | **AMD Radeon 780M Graphics (Mesa RADV Phoenix, GPL)** |
| **Runner** | Proton - Experimental (`ntsync` enabled) |
| **Display** | 1920×1200 @ 60 Hz (`eDP-1`) |

**NVIDIA & Intel GPUs are supported too** — Archknights automatically inspects `/sys/class/drm/card*/device/vendor`, CPU thread count, kernel `/dev/ntsync`, and your Hyprland/DE environment at launch:

- **AMD (RADV)**: Enables `AMD_VULKAN_ICD=RADV` and `RADV_PERFTEST=gpl` automatically.
- **NVIDIA**: Avoids hiding the GPU, skips RADV-only flags, and creates a dedicated `__GL_SHADER_DISK_CACHE_PATH`.
- **Intel**: Skips RADV-only flags and tunes DXVK compiler threads to your CPU count (`clamp(threads/4, 2, 4)`).
- **Distros & Runners**: Automatically discovers **Steam**, **Debian Steam**, **Flatpak Steam**, **Heroic** (native & Flatpak), **`proton-cachyos`**, **`GE-Proton`**, **`umu-launcher`**, and system **Wine** across **Arch, CachyOS, Fedora/Bazzite, Ubuntu/Debian, and SteamOS**.
- **Compositors**: Supports **Hyprland 0.57+ (Lua)**, **Hyprland <0.57 (classic `windowrulev2`)**, and safely no-ops on **KDE Plasma, GNOME, Sway, and X11**.

*Community test reports and benchmarks from **NVIDIA** and **Intel** users are warmly welcome!*

---

## Key Features

- **Native GTK4 Desktop UI (~8 MB binary)**: Rhodes Island dark theme, live official backgrounds, rotating event banners, synced News tabs, desktop tray icon (`StatusNotifierItem` / Waybar), and real-time log console.
- **Official Yostar Launcher API**: Downloads directly from Yostar's CDN with MD5 `Authorization` signing compatible with `manifest.json` and `game-launcher-config.json`.
- **Parallel Resumable Downloader & CRC64 Repair**: 1–16 parallel workers, HTTP `Range` resume, Primary ↔ Backup CDN failover, diff updates, and **CRC64 verification** for critical binaries (`.dll`, `.exe`, `.gryph`, `/u8data/*`, `/webviewconfig/*`).
- **Isolated Install Folder**: Automatically creates a dedicated `Archknights/` subfolder when picking a generic directory (while keeping existing `Arknights_EN/` installs intact without double-nesting).
- **Smooth Performance Preset (No Forced VSync)**: Kernel sync (`NTSYNC` / `FSYNC` / `ESYNC`), DXVK Graphics Pipeline Library, async shader cache, `PROTON_NO_XIM=1`, `dxgi.maxFrameLatency=2`, and a `dxgi.maxFrameRate=120` ceiling to prevent Wine timer overshoot and loading-screen spikes without forcing VSync.
- **WiFi Reconnect Anti-Freeze (`libak_net_guard.so`)**: Embedded `LD_PRELOAD` shim (x86_64, `GLIBC_2.34+`) that bounds TCP retry timeouts (~12 s instead of 15 min) and prefers IPv4 first on dual-stack ISPs to prevent Unity/WinHTTP freezes and intermittent HTTP 400 mismatches.
- **Isolated Release Channels (`Stable` / `Experimental`)**: Built-in GitHub Releases self-updater with SHA-256 checksum & ELF validation, atomic replacement, and an opt-in **Experimental** toggle inside Settings.

---

## Isolated Release Channels (Stable vs. Experimental)

Public builds are **completely isolated** from local development changes — nothing changes for users until an official GitHub Release tag is published.

| Channel | Default | Receives | Best For |
|---|---|---|---|
| **Stable** | ✅ On (default) | Official public releases (`v1.0.0`, `v1.0.1`, ...) only | Everyone who wants predictable, tested builds |
| **Experimental** | Off (opt-in toggle) | Early pre-releases (`v1.1.0-exp.1`, `-rc.1`, `-beta.1`, ...) plus newer stable releases | Testers who want fixes and new features early |

To switch channels, open **Settings → Experimental Update Channel** inside Archknights and click **Save**. When a matching release is published on [GitHub Releases](https://github.com/Reeinold/Archknights/releases), Archknights notifies you and lets you click **Update & Restart** (verified via `SHA256SUMS.txt` and ELF header checks).

---

## Development Journey (Phases 1–5)

Here is how Archknights evolved across real testing sessions on Linux:

### Phase 1 — Reverse-Engineering & First Launch on RADV
Unpacked the official Windows launcher protocol, built the Go downloader and GTK4 client, and got Arknights running directly on Linux via Proton + Mesa RADV (early unoptimized lobby baseline at ~13 FPS with default DXVK/shader settings).

![Phase 1: Early lobby boot on AMD Radeon 780M RADV](docs/images/phase1-early-lobby-radv.jpg)

### Phase 2 — In-Game News Popup Development (Hyprland)
Arknights opens in-game News as a separate CefViewWing/Unity `Form` window. On tiling/fullscreen Wayland compositors, it went through several bugs — hidden behind blur, stalling on fullscreen transitions, rendering cropped/tiled at 10 FPS, and getting toggled into a 50/50 split — before we fixed `hl.dsp.window.float` (`action = 'enable'` instead of `'set'`) and implemented the adaptive Lua/classic overlay watcher.

| News hidden behind blurred game | Early floating popup (frame-time spikes) |
|---|---|
| ![News behind blur](docs/images/phase2-news-behind-blur.jpg) | ![Early News popup](docs/images/phase2-news-popup-early.jpg) |

| Fullscreen transition stall | News tiled & cropped at 10 FPS (FIFO) |
|---|---|
| ![Fullscreen stall](docs/images/phase2-news-fullscreen-stall.jpg) | ![News tiled cropped](docs/images/phase2-news-tiled-cropped.jpg) |

| News tiled 50/50 split bug (`action='set'`) | Fixed: clean floating News popup (61 FPS / 16.3 ms) |
|---|---|
| ![News tiled 50/50 bug](docs/images/phase2-news-tiled-5050.jpg) | ![Fixed News popup](docs/images/phase2-news-fixed-popup.jpg) |

### Phase 3 — Error Code 400 & Viewport Split Debugging
Tracked down intermittent **"Verification system service failed (Error code: 400)"** to corrupted 256-byte `.gryph` signature files and dual-stack IPv4/IPv6 mismatches — permanently solved with mandatory CRC64 checking on `.gryph`/`.dll`/`.exe` files plus IPv4-first DNS preference in `libak_net_guard.so`. Also resolved half-screen rendering artifacts during window mode transitions.

| Error code 400 investigation | Half-screen viewport artifact |
|---|---|
| ![Error code 400](docs/images/phase3-error-400.jpg) | ![Split window bug](docs/images/phase3-split-window-bug.jpg) |

### Phase 4 — Polished GTK4 UI, Live News Sync & Clean Updates
Refined the launcher UI with synced official banners and News tabs, tray integration, 5-language picker, clean in-game updates without post-update crashes, and an adaptive cross-GPU/cross-distro preset.

| Archknights GTK4 launcher paired with in-game News | Clean in-game update boot (60 FPS) |
|---|---|
| ![Launcher UI and News](docs/images/phase4-launcher-ui-and-news.jpg) | ![In-game update clean](docs/images/phase4-ingame-update-clean.jpg) |

### Phase 5 — Stable 60 FPS & 120 FPS Combat Benchmarks
After removing forced VSync, tuning `DXVK_GPLASYNCCACHE=1`, `dxvk.enableGraphicsPipelineLibrary=True`, `dxgi.maxFrameLatency=2`, `dxgi.maxFrameRate=120`, and `PROTON_NO_XIM=1`, combat and auto-deploy stabilized cleanly on the AMD Radeon 780M iGPU.

| In-game settings (High, 120 FPS, AA On, V-Sync Off) | Final tuned Auto-Deploy 5× (121 FPS / 8.3 ms, flat frame-time) |
|---|---|
| ![In-game settings](docs/images/phase5-ingame-settings.jpg) | ![Final 120 FPS combat](docs/images/phase5-combat-120fps-final.jpg) |

| Stable 60 FPS combat (16.7 ms) | Auto-Deploy 3× combat (65 FPS DXVK / 116 AVG) |
|---|---|
| ![Stable 60 FPS combat](docs/images/phase5-combat-60fps-stable.jpg) | ![Auto-deploy combat](docs/images/phase5-combat-autodeploy.jpg) |

| High-FPS uncapped test (133 FPS / 1% 104 FPS) | Peak uncapped stage test (140 FPS / 7.1 ms) |
|---|---|
| ![133 FPS stage benchmark](docs/images/phase5-combat-133fps.jpg) | ![140 FPS combat benchmark](docs/images/phase5-combat-140fps.jpg) |

---

## Installation

### Option 1: Quick 1-Line Bash Installer (All Linux Distros — Recommended)
Downloads the latest release, verifies `SHA256SUMS.txt`, and installs the desktop shortcut & `archknights` command into `~/.local/bin` (no `sudo` required):

```bash
# Stable (recommended)
curl -fsSL https://raw.githubusercontent.com/Reeinold/Archknights/main/scripts/install.sh | bash

# Experimental (opt-in pre-releases)
curl -fsSL https://raw.githubusercontent.com/Reeinold/Archknights/main/scripts/install.sh | bash -s -- --experimental
```

### Option 2: Arch Linux / CachyOS (`pacman` / `makepkg` / AUR)
Install directly with `pacman -U` right now (prebuilt `.pkg.tar.zst` attached to each GitHub Release):

```bash
sudo pacman -U https://github.com/Reeinold/Archknights/releases/download/v1.0.0/archknights-bin-1.0.0-1-x86_64.pkg.tar.zst
```

Or build/install locally from the included PKGBUILDs ([`aur/archknights-bin`](aur/archknights-bin) and [`aur/archknights`](aur/archknights)):

```bash
git clone https://github.com/Reeinold/Archknights.git
cd Archknights/aur/archknights-bin
makepkg -si
```

> **AUR (`yay -S archknights-bin`) Status:** Arch Linux has temporarily paused new AUR account registrations. The `PKGBUILD` and `.SRCINFO` files are already prepared and will be published to AUR as soon as registrations reopen.

### Option 3: Manual Prebuilt Linux Release
1. Download the latest `Archknights-v*-linux-x86_64.tar.gz` from [GitHub Releases](https://github.com/Reeinold/Archknights/releases).
2. Extract and install the desktop entry + icon:
   ```bash
   tar -xzf Archknights-v*-linux-x86_64.tar.gz
   chmod +x install-desktop-entry.sh arknights-linux-launcher
   ./install-desktop-entry.sh
   ```
3. Launch **Archknights** from your application menu (or run `~/.local/bin/arknights-linux-launcher`).

### Option 4: Build from Source
Prerequisites: **Go 1.22+**, **GCC**, **pkg-config**, and **GTK4 development headers**.

```bash
# Arch Linux / CachyOS / EndeavourOS
sudo pacman -S go gcc pkgconf gtk4

# Fedora / Bazzite
sudo dnf install golang gcc pkgconf-pkg-config gtk4-devel

# Ubuntu / Debian / Pop!_OS
sudo apt install golang-go gcc pkg-config libgtk-4-dev
```

```bash
git clone https://github.com/Reeinold/Archknights.git
cd Archknights
go build -ldflags="-s -w" -o arknights-linux-launcher .
./install-desktop-entry.sh
```

### Installing a Compatibility Runner (Required to Play)
Because Arknights' PC client is a Windows executable (`.exe`), install one of these runners:

- **Arch / CachyOS**: `sudo pacman -S wine` or `yay -S umu-launcher proton-ge-custom-bin` (CachyOS users can also use `proton-cachyos`, automatically prioritized).
- **Steam**: Any Steam **Proton - Experimental** or **GE-Proton** build is detected automatically (native, Debian, Flatpak, or Heroic).
- **Fedora**: `sudo dnf install wine`
- **Ubuntu / Debian**: `sudo apt install wine64`

---

## Maintainer: Publishing Isolated Releases

Use the helper script to validate, test, package, and tag a release:

```bash
# Publish a Stable release (visible to ALL users)
./scripts/release.sh stable 1.0.1
git push origin main v1.0.1

# Publish an Experimental pre-release (visible ONLY to users with Experimental toggled ON)
./scripts/release.sh experimental 1.1.0-exp.1
git push origin main v1.1.0-exp.1
```

GitHub Actions (`.github/workflows/release.yml`) automatically runs `gcc -Wall -Wextra`, `go vet`, `go test -race`, builds the x86_64 release tarball + `SHA256SUMS.txt`, and publishes it as a GitHub Release (`prerelease: true` for experimental tags, `false` for stable tags).

---

## Roadmap & Future Plans

- **Arknights CN Server support via Bilibili** (separate server profile alongside Global/EN).
- Real-world verification of in-game payment/checkout flows on Linux.
- Community benchmarks & tuning feedback for **NVIDIA** and **Intel** GPUs.
- Optional Flatpak / AppImage packaging.

---

## License

Released under the [MIT License](LICENSE).
