package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"arknights-linux-launcher/internal/hashutil"
	"arknights-linux-launcher/internal/yostar"
)

const (
	ManifestFileName    = "manifest.json"
	GameConfigFileName  = "game-launcher-config.json"
	PausedMarkerName    = ".download-paused.json"
	GameDirSuffix       = "Archknights"
)

// LauncherSettings stores user-configurable Linux launcher preferences.
type LauncherSettings struct {
	GameDir          string            `json:"game_dir"`
	RunnerID         string            `json:"runner_id"`
	CustomRunnerCmd  string            `json:"custom_runner_cmd"`
	WinePrefix       string            `json:"wine_prefix"`
	UseGameMode      bool              `json:"use_gamemode"`
	UseMangoHud      bool              `json:"use_mangohud"`
	WindowFixMode    string            `json:"window_fix_mode"`    // "off", "virtual_desktop"
	WindowResolution string            `json:"window_resolution"`  // e.g. "1920x1080" (for Virtual Desktop)
	UseWayland       bool              `json:"use_wayland"`        // PROTON_ENABLE_WAYLAND=1
	PerfPreset       bool              `json:"perf_preset"`        // ntsync/fsync/dxvk/radv optimizations
	ExtraEnv         map[string]string `json:"extra_env"`
	ProxyURL         string            `json:"proxy_url"`
	MaxConcurrency   int               `json:"max_concurrency"`
	Language         string            `json:"language"`
	LanguageChosen   bool              `json:"language_chosen"`
	UpdateChannel    string            `json:"update_channel"` // "stable" or "experimental"
}

func xdgDataHome(home string) string {
	if v := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); v != "" {
		return v
	}
	return filepath.Join(home, ".local", "share")
}

func DefaultSettings() LauncherSettings {
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "."
	}
	return LauncherSettings{
		GameDir:          filepath.Join(home, "Games", "YostarGames", GameDirSuffix),
		RunnerID:         "auto",
		WinePrefix:       filepath.Join(xdgDataHome(home), "arknights-linux-launcher", "prefix"),
		UseGameMode:      true,
		WindowFixMode:    "off",
		WindowResolution: "1920x1080",
		UseWayland:       false,
		PerfPreset:       true,
		ExtraEnv:         map[string]string{},
		MaxConcurrency:   8,
		Language:         "en",
		LanguageChosen:   false,
		UpdateChannel:    "stable",
	}
}

func LogsDirPath() string {
	home, _ := os.UserHomeDir()
	if home == "" {
		home = "."
	}
	return filepath.Join(xdgDataHome(home), "arknights-linux-launcher", "logs")
}

func SettingsFilePath() string {
	cfgDir, err := os.UserConfigDir()
	if err != nil || cfgDir == "" {
		home, _ := os.UserHomeDir()
		cfgDir = filepath.Join(home, ".config")
	}
	return filepath.Join(cfgDir, "arknights-linux-launcher", "settings.json")
}

func LoadSettings() LauncherSettings {
	s := DefaultSettings()
	p := SettingsFilePath()
	raw, err := os.ReadFile(p)
	if err != nil {
		return s
	}
	_ = json.Unmarshal(raw, &s)
	if s.GameDir == "" {
		s.GameDir = DefaultSettings().GameDir
	}
	if s.WinePrefix == "" {
		s.WinePrefix = DefaultSettings().WinePrefix
	}
	// Auto-recover if an older build appended /Arknights_EN or /Archknights onto the WinePrefix path
	pfxBase := filepath.Base(s.WinePrefix)
	if strings.EqualFold(pfxBase, GameDirSuffix) || strings.EqualFold(pfxBase, "Arknights_EN") {
		parent := filepath.Dir(s.WinePrefix)
		if st, err := os.Stat(filepath.Join(parent, "pfx")); err == nil && st.IsDir() {
			s.WinePrefix = parent
		}
	}
	if s.MaxConcurrency <= 0 || s.MaxConcurrency > 16 {
		s.MaxConcurrency = 8
	}
	if s.ExtraEnv == nil {
		s.ExtraEnv = map[string]string{}
	}
	if s.Language == "" {
		s.Language = "en"
	}
	if s.WindowFixMode == "" || s.WindowFixMode == "auto" || s.WindowFixMode == "gamescope" {
		s.WindowFixMode = "off"
	}
	if s.WindowResolution == "" {
		s.WindowResolution = "1920x1080"
	}
	if !strings.EqualFold(s.UpdateChannel, "experimental") {
		s.UpdateChannel = "stable"
	} else {
		s.UpdateChannel = "experimental"
	}
	return s
}

func SaveSettings(s LauncherSettings) error {
	p := SettingsFilePath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, data, 0o644)
}

// NormalizeDirPath cleans a directory path and expands a leading "~/".
func NormalizeDirPath(dir string) string {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return ""
	}
	if strings.HasPrefix(dir, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			dir = filepath.Join(home, dir[2:])
		}
	}
	return filepath.Clean(dir)
}

// NormalizeGameDir ensures the game directory ends cleanly with Archknights
// (keeping installs isolated while supporting custom roots),
// unless the selected directory is already an Archknights/Arknights folder or contains one.
func NormalizeGameDir(dir string) string {
	cleaned := NormalizeDirPath(dir)
	if cleaned == "" {
		return DefaultSettings().GameDir
	}
	baseLower := strings.ToLower(filepath.Base(cleaned))
	if strings.Contains(baseLower, "archknights") || strings.Contains(baseLower, "arknights") {
		return cleaned
	}
	// Preserve an existing direct Arknights installation if already present in cleaned
	if _, err := os.Stat(filepath.Join(cleaned, "Arknights.exe")); err == nil {
		return cleaned
	}
	if cfg, err := ReadLocalGameConfig(cleaned); err == nil && strings.EqualFold(cfg.Tag, yostar.DefaultGameTag) {
		return cleaned
	}
	return filepath.Join(cleaned, GameDirSuffix)
}

// LocalGameConfig mirrors Yostar's game-launcher-config.json format.
type LocalGameConfig struct {
	Tag                 string   `json:"tag"`
	Name                string   `json:"name"`
	Params              []string `json:"params"`
	Version             string   `json:"version"`
	GameUninstallScript string   `json:"gameUninstallScript"`
	VC                  string   `json:"vc,omitempty"`
}

// LocalManifestFile mirrors each file entry inside Yostar's manifest.json.
type LocalManifestFile struct {
	Path string               `json:"path"`
	Size yostar.FlexibleInt64 `json:"size"`
	Hash string               `json:"hash"`
	VC   string               `json:"vc,omitempty"`
}

// LocalManifest mirrors Yostar's manifest.json format.
type LocalManifest struct {
	Name    string              `json:"name"`
	Version string              `json:"version"`
	Basis   string              `json:"basis"`
	VC      string              `json:"vc,omitempty"`
	Files   []LocalManifestFile `json:"files"`
}

func ReadLocalGameConfig(gameDir string) (*LocalGameConfig, error) {
	p := filepath.Join(gameDir, GameConfigFileName)
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var cfg LocalGameConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func WriteLocalGameConfig(path string, cfg LocalGameConfig) error {
	if cfg.Params == nil {
		cfg.Params = []string{}
	}
	cfg.VC = hashutil.ObjectHash(
		cfg.Tag,
		cfg.Name,
		strings.Join(cfg.Params, ","),
		cfg.Version,
		cfg.GameUninstallScript,
	)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func ReadLocalManifest(gameDir string) (*LocalManifest, error) {
	p := filepath.Join(gameDir, ManifestFileName)
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var m LocalManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

func WriteLocalManifest(path, gameTag, version, basis string, files []yostar.ManifestFileItem) error {
	m := LocalManifest{
		Name:    gameTag,
		Version: version,
		Basis:   basis,
		VC:      hashutil.ObjectHash(gameTag, version, basis),
		Files:   make([]LocalManifestFile, 0, len(files)),
	}
	for _, f := range files {
		m.Files = append(m.Files, LocalManifestFile{
			Path: f.Path,
			Size: f.Size,
			Hash: f.Hash,
			VC:   hashutil.ObjectHash(f.Path, strconv.FormatInt(int64(f.Size), 10), f.Hash),
		})
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, raw, 0o644)
}

func EnsureExeSuffix(name string) string {
	if strings.HasSuffix(strings.ToLower(name), ".exe") {
		return name
	}
	return name + ".exe"
}

// InstallHealth reports whether a local game installation is complete,
// paused/incomplete, or missing.
type InstallHealth struct {
	Installed     bool `json:"installed"`
	Complete      bool `json:"complete"`
	HasPausedMark bool `json:"has_paused_mark"`
	MissingFiles  int  `json:"missing_files"`
	TotalFiles    int  `json:"total_files"`
}

// CheckInstallHealth performs a fast stat-based check of manifest.json,
// game-launcher-config.json, the game executable, and any paused marker.
func CheckInstallHealth(gameDir string) InstallHealth {
	h := InstallHealth{}
	if _, err := os.Stat(filepath.Join(gameDir, PausedMarkerName)); err == nil {
		h.HasPausedMark = true
	}

	cfg, err := ReadLocalGameConfig(gameDir)
	if err != nil || cfg.Version == "" || cfg.Name == "" {
		return h
	}
	h.Installed = true

	// Verify main game executable exists
	exePath := filepath.Join(gameDir, EnsureExeSuffix(cfg.Name))
	if st, err := os.Stat(exePath); err != nil || st.IsDir() || st.Size() == 0 {
		h.MissingFiles++
	}

	// Verify every file in manifest.json exists with expected size
	lm, err := ReadLocalManifest(gameDir)
	if err != nil || len(lm.Files) == 0 {
		h.Complete = !h.HasPausedMark && h.MissingFiles == 0
		return h
	}

	h.TotalFiles = len(lm.Files)
	for _, f := range lm.Files {
		rel := strings.TrimLeft(strings.ReplaceAll(f.Path, "\\", "/"), "/")
		p := filepath.Join(gameDir, filepath.Clean(rel))
		st, serr := os.Stat(p)
		if serr != nil || st.IsDir() || (int64(f.Size) > 0 && st.Size() != int64(f.Size)) {
			h.MissingFiles++
		}
	}

	h.Complete = !h.HasPausedMark && h.MissingFiles == 0
	return h
}

type DiskSpaceInfo struct {
	Path      string `json:"path"`
	FreeBytes uint64 `json:"free_bytes"`
	Total     uint64 `json:"total_bytes"`
	FreeHuman string `json:"free_human"`
}

func GetDiskSpace(targetDir string) DiskSpaceInfo {
	probe := targetDir
	for {
		if _, err := os.Stat(probe); err == nil {
			break
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			probe = "/"
			break
		}
		probe = parent
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(probe, &stat); err != nil {
		return DiskSpaceInfo{Path: probe, FreeHuman: "Unknown"}
	}
	free := stat.Bavail * uint64(stat.Bsize)
	total := stat.Blocks * uint64(stat.Bsize)
	return DiskSpaceInfo{
		Path:      probe,
		FreeBytes: free,
		Total:     total,
		FreeHuman: FormatBytes(int64(free)),
	}
}

func FormatBytes(b int64) string {
	if b <= 0 {
		return "0 B"
	}
	units := []string{"B", "KB", "MB", "GB", "TB"}
	val := float64(b)
	idx := 0
	for val >= 1024 && idx < len(units)-1 {
		val /= 1024
		idx++
	}
	return fmt.Sprintf("%.2f %s", val, units[idx])
}
