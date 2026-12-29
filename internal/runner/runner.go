package runner

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"arknights-linux-launcher/assets"
	"arknights-linux-launcher/internal/config"
)

type RunnerOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Kind        string `json:"kind"` // "umu", "proton", "wine", "custom"
	BinaryPath  string `json:"binary_path"`
	ProtonPath  string `json:"proton_path,omitempty"`
	Available   bool   `json:"available"`
	Recommended bool   `json:"recommended,omitempty"`
	Notes       string `json:"notes,omitempty"`
}

type SystemCapabilities struct {
	Runners      []RunnerOption `json:"runners"`
	HasGameMode  bool           `json:"has_gamemode"`
	HasMangoHud  bool           `json:"has_mangohud"`
	HasGamescope bool           `json:"has_gamescope"`
}

type ProcessState struct {
	Running     bool      `json:"running"`
	PID         int       `json:"pid"`
	Runner      string    `json:"runner"`
	Command     string    `json:"command"`
	LogFilePath string    `json:"log_file_path,omitempty"`
	StartedAt   time.Time `json:"started_at,omitempty"`
	LastExit    string    `json:"last_exit,omitempty"`
	Logs        []string  `json:"logs"`
}

type Manager struct {
	mu               sync.Mutex
	cmd              *exec.Cmd
	launching        bool
	logFile          *os.File
	activePrefix     string
	activeWineserver string
	state            ProcessState
	maxLogs          int
	logSeq           uint64
}

func NewManager() *Manager {
	return &Manager{
		maxLogs: 400,
		state: ProcessState{
			Logs: []string{},
		},
	}
}

func DetectCapabilities() SystemCapabilities {
	caps := SystemCapabilities{
		Runners: []RunnerOption{},
	}
	if _, err := exec.LookPath("gamemoderun"); err == nil {
		caps.HasGameMode = true
	}
	if _, err := exec.LookPath("mangohud"); err == nil {
		caps.HasMangoHud = true
	}
	if _, err := exec.LookPath("gamescope"); err == nil {
		caps.HasGamescope = true
	}

	home, _ := os.UserHomeDir()
	protonDirs := findProtonInstallations(home)

	// 1. UMU-Launcher (recommended modern Proton runner outside Steam)
	if umuPath, err := exec.LookPath("umu-run"); err == nil {
		if len(protonDirs) > 0 {
			for i, p := range protonDirs {
				caps.Runners = append(caps.Runners, RunnerOption{
					ID:          "umu:" + p.Name,
					Name:        "UMU + " + p.Name,
					Kind:        "umu",
					BinaryPath:  umuPath,
					ProtonPath:  p.Dir,
					Available:   true,
					Recommended: i == 0,
					Notes:       "Proton via umu-launcher (rekomendasi terbaik di Linux)",
				})
			}
		} else {
			caps.Runners = append(caps.Runners, RunnerOption{
				ID:          "umu:default",
				Name:        "UMU-Launcher (Default Proton)",
				Kind:        "umu",
				BinaryPath:  umuPath,
				Available:   true,
				Recommended: true,
				Notes:       "Auto-manages Proton via umu-run",
			})
		}
	}

	// 2. Direct Proton binaries (Steam / GE-Proton)
	for _, p := range protonDirs {
		protonBin := filepath.Join(p.Dir, "proton")
		caps.Runners = append(caps.Runners, RunnerOption{
			ID:         "proton:" + p.Name,
			Name:       p.Name + " (Direct Proton)",
			Kind:       "proton",
			BinaryPath: protonBin,
			ProtonPath: p.Dir,
			Available:  true,
			Notes:      "Steam / GE-Proton runtime",
		})
	}

	// 3. Wine / Wine64
	if wine64, err := exec.LookPath("wine64"); err == nil {
		caps.Runners = append(caps.Runners, RunnerOption{
			ID:          "wine64",
			Name:        "Wine (wine64)",
			Kind:        "wine",
			BinaryPath:  wine64,
			Available:   true,
			Recommended: len(caps.Runners) == 0,
			Notes:       "System Wine 64-bit",
		})
	} else if wine, err := exec.LookPath("wine"); err == nil {
		caps.Runners = append(caps.Runners, RunnerOption{
			ID:          "wine",
			Name:        "Wine",
			Kind:        "wine",
			BinaryPath:  wine,
			Available:   true,
			Recommended: len(caps.Runners) == 0,
			Notes:       "System Wine",
		})
	}

	return caps
}

type protonInstall struct {
	Name string
	Dir  string
}

func findProtonInstallations(home string) []protonInstall {
	searchRoots := []string{
		filepath.Join(home, ".local", "share", "Steam", "compatibilitytools.d"),
		filepath.Join(home, ".steam", "root", "compatibilitytools.d"),
		filepath.Join(home, ".steam", "debian-installation", "compatibilitytools.d"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam", "compatibilitytools.d"),
		filepath.Join(home, ".local", "share", "Steam", "steamapps", "common"),
		filepath.Join(home, ".steam", "steam", "steamapps", "common"),
		filepath.Join(home, ".steam", "debian-installation", "steamapps", "common"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam", "steamapps", "common"),
		filepath.Join(home, ".config", "heroic", "tools", "proton"),
		filepath.Join(home, ".var", "app", "com.heroicgameslauncher.hgl", "config", "heroic", "tools", "proton"),
		"/usr/share/steam/compatibilitytools.d",
		"/usr/local/share/steam/compatibilitytools.d",
	}

	seen := map[string]bool{}
	var found []protonInstall

	for _, root := range searchRoots {
		entries, err := os.ReadDir(root)
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			full := filepath.Join(root, ent.Name())
			real, err := filepath.EvalSymlinks(full)
			if err != nil {
				real = full
			}
			if seen[real] {
				continue
			}
			protonScript := filepath.Join(real, "proton")
			if st, err := os.Stat(protonScript); err == nil && !st.IsDir() {
				seen[real] = true
				found = append(found, protonInstall{Name: ent.Name(), Dir: real})
			}
		}
	}

	sortProtonInstalls(found)
	return found
}

// protonRank orders runners for "auto" selection (lower is better).
// Dynamic wrappers such as "ProtonDriver-Auto" switch between different Proton/DXVK
// builds from launch to launch. Every switch makes Proton "upgrade" the prefix and makes
// DXVK discard its shader cache ("Cache was created with DXVK version ..."), which
// brings back shader-compile stutter in stages. Fixed builds are therefore preferred.
func findSteamClientPath(home string) string {
	candidates := []string{
		filepath.Join(home, ".local", "share", "Steam"),
		filepath.Join(home, ".steam", "root"),
		filepath.Join(home, ".steam", "debian-installation"),
		filepath.Join(home, ".var", "app", "com.valvesoftware.Steam", ".local", "share", "Steam"),
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
	}
	return filepath.Join(home, ".local", "share", "Steam")
}

type gpuVendors struct {
	HasAMD    bool
	HasNVIDIA bool
	HasIntel  bool
}

func parseGPUVendorHex(raw string, v *gpuVendors) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "0x1002":
		v.HasAMD = true
	case "0x10de":
		v.HasNVIDIA = true
	case "0x8086":
		v.HasIntel = true
	}
}

func detectGPUVendors() gpuVendors {
	var v gpuVendors
	paths, err := filepath.Glob("/sys/class/drm/card*/device/vendor")
	if err != nil {
		return v
	}
	for _, p := range paths {
		if data, err := os.ReadFile(p); err == nil {
			parseGPUVendorHex(string(data), &v)
		}
	}
	return v
}

func compilerThreadsForCPU(numCPU int) int {
	if numCPU <= 0 {
		return 1
	}
	return clampInt(numCPU/8, 1, 2)
}

func unityJobWorkerCount(numCPU int) int {
	if numCPU <= 0 {
		return 2
	}
	// Unity caps job workers at numCPU-1; never exceed physical headroom on 1-2 thread CPUs.
	if numCPU <= 2 {
		return 1
	}
	// Cap at 6 workers so on 8C/16T APUs heavy 2x-speed skill bursts don't saturate
	// Unity's job pool while still avoiding Unity's 15-thread SMT thrash.
	return clampInt(numCPU/2, 2, 6)
}

func detectSystemRAMBytes() uint64 {
	var info syscall.Sysinfo_t
	if err := syscall.Sysinfo(&info); err != nil {
		return 0
	}
	unit := uint64(info.Unit)
	if unit == 0 {
		unit = 1
	}
	return uint64(info.Totalram) * unit
}

const lowRAMThresholdBytes uint64 = 8 << 30 // 8 GiB

// buildUnityPerfArgs appends non-invasive Unity 2021.3 CLI allocator and worker
// arguments when the Performance Preset is enabled (never modifying boot.config
// or manifest-tracked game files).
func buildUnityPerfArgs(numCPU int, existing []string) []string {
	return buildUnityPerfArgsForSystem(numCPU, 0, existing)
}

// buildUnityPerfArgsForSystem scales Unity 2021.3 CLI allocator block sizes based on
// available system RAM (using a conservative profile on <8 GiB systems to avoid memory
// pressure while keeping full tuned sizes on >=8 GiB or unknown-RAM systems).
//
// Syntax matches Arknights' Unity 2021.3.39f1 Standalone Player CLI parsing:
//   - `-memorysetup-<setting> <value>` (two-token space syntax)
//   - `-job-worker-count <N>` (two-token space syntax)
// Empirically verified via Player.log (Dec 29 2026 13:20):
//   - Two-token `-memorysetup-*` and `-job-worker-count` both applied cleanly:
//     [ALLOC_BUCKET] scaled to 8.0 MB x 5 (0 failed allocs, down from >14M),
//     [ALLOC_TEMP_MAIN] had 0 overflows, and peak GC/Unload dropped to 122.1ms.
//   - [ALLOC_TEMP_Loading.PreloadManager] peaked at 3.8 MB with 46 overflows on 2 MB,
//     so preload-manager is bumped to 4 MB and background job temp to 8 MB.
// Non-invasive: never modifies boot.config or manifest-tracked game files.
//
// Backed by Arknights Player.log telemetry across general gameplay (Main Menu/Live2D,
// RIIC Base, Story, Events, CC, IS, Annihilation, boss animations, camera movement):
//   - Default 4 MB x 1 [ALLOC_BUCKET] produced >13M failed small allocations (16B-128B)
//     per session across UI, Spine2D/Live2D, Base chibis, camera movement, and combat,
//     falling back to locked dual-thread heap allocators.
//   - Default 4 MB [ALLOC_TEMP_MAIN], 256 KB [ALLOC_TEMP_Loading.PreloadManager], and
//     256 KB [ALLOC_TEMP_UnityGfxDeviceWorker] overflowed or ran tight during menu/base/
//     stage transitions, camera pan/zoom layouts, and unique boss VFX bursts.
//   - Default 4 MB [ALLOC_CACHEOBJECTS] (16-24 blocks + 40-48 MB large fallback), 2 MB
//     [ALLOC_TYPETREE] (8 blocks), 16 MB [ALLOC_DEFAULT] (8 blocks), 2 MB
//     [ALLOC_TEMP_JOB_4_FRAMES] (4 blocks), and 1 MB [ALLOC_TEMP_JOB_ASYNC] (11 blocks)
//     churned OS allocations whenever streaming AssetBundles across modes & stages.
//   - Default job workers (numCPU-1 = 15 on 8C/16T APUs) woke all SMT siblings,
//     inflating CPU power draw / cross-CCD cache churn and starving integrated GPUs.
func buildUnityPerfArgsForSystem(numCPU int, totalRAMBytes uint64, existing []string) []string {
	seen := make(map[string]bool, len(existing))
	for _, arg := range existing {
		norm := strings.TrimLeft(strings.TrimSpace(arg), "-")
		if k, _, ok := strings.Cut(norm, "="); ok {
			norm = strings.TrimSpace(k)
		}
		if norm != "" {
			seen[strings.ToLower(norm)] = true
		}
	}

	out := make([]string, 0, len(existing)+11*2+4)
	out = append(out, existing...)

	lowRAM := totalRAMBytes > 0 && totalRAMBytes < lowRAMThresholdBytes
	var memCandidates [][2]string
	if lowRAM {
		memCandidates = [][2]string{
			{"memorysetup-bucket-allocator-block-size", "4194304"},
			{"memorysetup-bucket-allocator-block-count", "4"},
			{"memorysetup-temp-allocator-size-main", "8388608"},
			{"memorysetup-temp-allocator-size-preload-manager", "4194304"},
			{"memorysetup-temp-allocator-size-gfx", "524288"},
			{"memorysetup-cache-allocator-block-size", "8388608"},
			{"memorysetup-typetree-allocator-block-size", "4194304"},
			{"memorysetup-main-allocator-block-size", "16777216"},
			{"memorysetup-thread-allocator-block-size", "16777216"},
			{"memorysetup-job-temp-allocator-block-size", "4194304"},
			{"memorysetup-job-temp-allocator-block-size-background", "4194304"},
		}
	} else {
		memCandidates = [][2]string{
			{"memorysetup-bucket-allocator-block-size", "8388608"},
			{"memorysetup-bucket-allocator-block-count", "12"},
			{"memorysetup-temp-allocator-size-main", "16777216"},
			{"memorysetup-temp-allocator-size-preload-manager", "16777216"},
			{"memorysetup-temp-allocator-size-gfx", "1048576"},
			{"memorysetup-cache-allocator-block-size", "33554432"},
			{"memorysetup-typetree-allocator-block-size", "16777216"},
			{"memorysetup-main-allocator-block-size", "33554432"},
			{"memorysetup-thread-allocator-block-size", "33554432"},
			{"memorysetup-job-temp-allocator-block-size", "8388608"},
			{"memorysetup-job-temp-allocator-block-size-background", "8388608"},
		}
	}
	for _, kv := range memCandidates {
		if seen[kv[0]] {
			continue
		}
		out = append(out, "-"+kv[0], kv[1])
	}
	if !seen["gc-max-time-slice"] {
		out = append(out, "-gc-max-time-slice", "2")
	}
	if !seen["job-worker-count"] {
		out = append(out, "-job-worker-count", strconv.Itoa(unityJobWorkerCount(numCPU)))
	}
	return out
}

type unityPlayerLogStats struct {
	BucketFailedTotal     int64
	BucketBlockSize       string
	BucketUsedBlocks      int64
	TempMainInitSize      string
	TempMainOverflows     int64
	TempPreloadInitSize   string
	TempPreloadOverflows  int64
	CacheMainBlockSize    string
	CacheMainPeakBlocks   int64
	CacheThreadPeakBlocks int64
	TypeTreePeakBlocks    int64
	JobAsyncUsedBlocks    int64
	JobWorkerCount        int
	PeakUnloadMS          float64
	PeakMarkObjectsMS     float64
}

// analyzeUnityPlayerLog parses key allocator, worker-thread, and asset-GC stall
// metrics from Arknights' Unity Player.log so stutters across menus, Base, and
// stages as well as CLI override effectiveness can be diagnosed from game logs.
func analyzeUnityPlayerLog(logText string) unityPlayerLogStats {
	var st unityPlayerLogStats
	section := ""
	bucketParsed := false
	inFirstBucket := false
	jobWorkers := map[string]bool{}

	for _, rawLine := range strings.Split(logText, "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[ALLOC_") {
			if inFirstBucket {
				inFirstBucket = false
				bucketParsed = true
			}
			section = line
			if strings.HasPrefix(line, "[ALLOC_BUCKET]") && !bucketParsed {
				inFirstBucket = true
			}
			if strings.HasPrefix(line, "[ALLOC_TEMP_Job.Worker ") && strings.HasSuffix(line, "]") {
				jobWorkers[line] = true
			}
			continue
		}

		if inFirstBucket {
			if strings.HasPrefix(line, "Large Block size ") && st.BucketBlockSize == "" {
				st.BucketBlockSize = strings.TrimSpace(strings.TrimPrefix(line, "Large Block size "))
			}
			if strings.HasPrefix(line, "Used Block count ") && st.BucketUsedBlocks == 0 {
				valStr := strings.TrimSpace(strings.TrimPrefix(line, "Used Block count "))
				if n, err := strconv.ParseInt(valStr, 10, 64); err == nil && n > 0 {
					st.BucketUsedBlocks = n
				}
			}
			if idx := strings.Index(line, "Failed count:"); idx >= 0 {
				valStr := strings.TrimSpace(line[idx+len("Failed count:"):])
				if n, err := strconv.ParseInt(valStr, 10, 64); err == nil && n > 0 {
					st.BucketFailedTotal += n
				}
			}
		}

		if strings.HasPrefix(line, "Initial Block Size ") {
			valStr := strings.TrimSpace(strings.TrimPrefix(line, "Initial Block Size "))
			switch section {
			case "[ALLOC_TEMP_MAIN]":
				if st.TempMainInitSize == "" {
					st.TempMainInitSize = valStr
				}
			case "[ALLOC_TEMP_Loading.PreloadManager]":
				if st.TempPreloadInitSize == "" {
					st.TempPreloadInitSize = valStr
				}
			}
		}

		if section == "[ALLOC_CACHEOBJECTS_MAIN]" && strings.HasPrefix(line, "Requested Block Size ") && st.CacheMainBlockSize == "" {
			st.CacheMainBlockSize = strings.TrimSpace(strings.TrimPrefix(line, "Requested Block Size "))
		}

		if strings.HasPrefix(line, "Overflow Count ") {
			valStr := strings.TrimSpace(strings.TrimPrefix(line, "Overflow Count "))
			if n, err := strconv.ParseInt(valStr, 10, 64); err == nil && n > 0 {
				switch section {
				case "[ALLOC_TEMP_MAIN]":
					st.TempMainOverflows = n
				case "[ALLOC_TEMP_Loading.PreloadManager]":
					st.TempPreloadOverflows = n
				}
			}
		}

		if strings.HasPrefix(line, "Peak Block count ") {
			valStr := strings.TrimSpace(strings.TrimPrefix(line, "Peak Block count "))
			if n, err := strconv.ParseInt(valStr, 10, 64); err == nil && n > 0 {
				switch section {
				case "[ALLOC_CACHEOBJECTS_MAIN]":
					st.CacheMainPeakBlocks = n
				case "[ALLOC_CACHEOBJECTS_THREAD]":
					st.CacheThreadPeakBlocks = n
				case "[ALLOC_TYPETREE_MAIN]":
					st.TypeTreePeakBlocks = n
				}
			}
		}

		if strings.HasPrefix(line, "Used Block Count ") && strings.HasPrefix(section, "[ALLOC_TEMP_JOB_ASYNC") {
			valStr := strings.TrimSpace(strings.TrimPrefix(line, "Used Block Count "))
			if n, err := strconv.ParseInt(valStr, 10, 64); err == nil && n > 0 {
				st.JobAsyncUsedBlocks = n
			}
		}

		if strings.HasPrefix(line, "Total:") && strings.Contains(line, "MarkObjects:") {
			rest := strings.TrimSpace(strings.TrimPrefix(line, "Total:"))
			if msField, _, ok := strings.Cut(rest, " ms"); ok {
				if v, err := strconv.ParseFloat(strings.TrimSpace(msField), 64); err == nil && v > st.PeakUnloadMS {
					st.PeakUnloadMS = v
				}
			}
			if idx := strings.Index(line, "MarkObjects:"); idx >= 0 {
				mRest := strings.TrimSpace(line[idx+len("MarkObjects:"):])
				if msField, _, ok := strings.Cut(mRest, " ms"); ok {
					if v, err := strconv.ParseFloat(strings.TrimSpace(msField), 64); err == nil && v > st.PeakMarkObjectsMS {
						st.PeakMarkObjectsMS = v
					}
				}
			}
		}
	}
	st.JobWorkerCount = len(jobWorkers)
	return st
}

func readPreviousPlayerLogSummary(winePrefix string) string {
	type logCandidate struct {
		path    string
		modTime time.Time
	}
	var candidates []logCandidate
	for _, appDir := range findArknightsAppDataDirs(winePrefix) {
		p := filepath.Join(appDir, "Player.log")
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			candidates = append(candidates, logCandidate{path: p, modTime: info.ModTime()})
		}
	}
	// Prefer the most recently written Player.log when a prefix has multiple Wine/Proton users.
	sort.SliceStable(candidates, func(i, j int) bool {
		return candidates[i].modTime.After(candidates[j].modTime)
	})
	for _, cand := range candidates {
		raw, err := readTailBytes(cand.path, 4*1024*1024)
		if err != nil || raw == "" {
			continue
		}
		st := analyzeUnityPlayerLog(raw)
		if st.BucketFailedTotal == 0 && st.TempMainOverflows == 0 && st.TempPreloadOverflows == 0 &&
			st.CacheMainPeakBlocks == 0 && st.CacheThreadPeakBlocks == 0 && st.TypeTreePeakBlocks == 0 &&
			st.JobAsyncUsedBlocks == 0 && st.PeakUnloadMS <= 0 && st.JobWorkerCount == 0 &&
			st.BucketBlockSize == "" && st.TempMainInitSize == "" {
			continue
		}
		bucketSize := st.BucketBlockSize
		if bucketSize == "" {
			bucketSize = "unknown"
		}
		if st.BucketUsedBlocks > 0 {
			bucketSize = fmt.Sprintf("%sx%d", bucketSize, st.BucketUsedBlocks)
		}
		tempMainSize := st.TempMainInitSize
		if tempMainSize == "" {
			tempMainSize = "unknown"
		}
		preloadPart := fmt.Sprintf("preloadOverflow=%d", st.TempPreloadOverflows)
		if st.TempPreloadInitSize != "" {
			preloadPart = fmt.Sprintf("preload=%s (overflow=%d)", st.TempPreloadInitSize, st.TempPreloadOverflows)
		}
		summary := fmt.Sprintf(
			"Previous Player.log telemetry: peak GC/Unload=%.1fms (MarkObjects=%.1fms), jobWorkers=%d, bucketBlock=%s (failed=%d), tempMain=%s (overflow=%d), %s",
			st.PeakUnloadMS, st.PeakMarkObjectsMS, st.JobWorkerCount, bucketSize, st.BucketFailedTotal, tempMainSize, st.TempMainOverflows, preloadPart,
		)
		if st.CacheMainPeakBlocks > 0 || st.CacheThreadPeakBlocks > 0 || st.TypeTreePeakBlocks > 0 || st.JobAsyncUsedBlocks > 0 {
			cachePart := fmt.Sprintf("%d/%d", st.CacheMainPeakBlocks, st.CacheThreadPeakBlocks)
			if st.CacheMainBlockSize != "" {
				cachePart = fmt.Sprintf("%s %d/%d", st.CacheMainBlockSize, st.CacheMainPeakBlocks, st.CacheThreadPeakBlocks)
			}
			summary += fmt.Sprintf(
				", cacheBlocks=%s, typeTreeBlocks=%d, asyncJobBlocks=%d",
				cachePart, st.TypeTreePeakBlocks, st.JobAsyncUsedBlocks,
			)
		}
		return summary
	}
	return ""
}

func hasKernelNTSync() bool {
	_, err := os.Stat("/dev/ntsync")
	return err == nil
}

// buildPerfPresetEnv generates GPU/CPU/kernel-aware environment variables for Proton/DXVK
// without forcing VSync or hurting performance on AMD, NVIDIA, or Intel systems.
func buildPerfPresetEnv(gpus gpuVendors, numCPU int, hasNTSync bool, winePrefix, runnerID string) []string {
	threads := compilerThreadsForCPU(numCPU)
	// Leave VSync/present mode and FPS cap to Arknights' own in-game settings (no
	// dxgi.maxFrameRate dual-limiter contention and no syncInterval/present-mode
	// override):
	//   - dxgi.maxFrameLatency=2 keeps menu/stage frame pacing tight at 120 FPS
	//     without 3-frame sawtooth drops (120 <-> 90 FPS).
	//   - dxvk.enableGraphicsPipelineLibrary=True enables instant GPL fast-linking
	//     and disables DXVK background pipeline re-optimization threads (Arknights is
	//     CPU-bound around ~69% GPU usage, so avoiding background compile spikes keeps
	//     0.1% lows smooth during heavy skill VFX bursts, matching v1.0.0 behavior).
	//   - dxvk.enableMemoryDefrag=False disables live GPU memory defragmentation
	//     (DXVK 3.2.1 defaults to Auto), which can stutter shared-memory APUs when
	//     Arknights unloads 18k+ assets returning from stages to the Main Menu.
	dxvkCfg := fmt.Sprintf("dxgi.maxFrameLatency=2;dxvk.enableGraphicsPipelineLibrary=True;dxvk.enableMemoryDefrag=False;dxvk.numCompilerThreads=%d", threads)

	vars := []string{}
	if winePrefix != "" {
		dxvkCache := filepath.Join(winePrefix, "dxvk-cache", cacheKey(runnerID))
		if err := os.MkdirAll(dxvkCache, 0o755); err == nil {
			vars = append(vars, "DXVK_STATE_CACHE_PATH="+dxvkCache)
		}
		vkd3dCache := filepath.Join(winePrefix, "vkd3d-cache", cacheKey(runnerID))
		if err := os.MkdirAll(vkd3dCache, 0o755); err == nil {
			vars = append(vars, "VKD3D_SHADER_CACHE_PATH="+vkd3dCache)
		}
		mesaCache := filepath.Join(winePrefix, "mesa-cache")
		if err := os.MkdirAll(mesaCache, 0o755); err == nil {
			vars = append(vars, "MESA_SHADER_CACHE_DIR="+mesaCache)
		}
		if gpus.HasNVIDIA {
			nvCache := filepath.Join(winePrefix, "nv-cache")
			if err := os.MkdirAll(nvCache, 0o755); err == nil {
				vars = append(vars, "__GL_SHADER_DISK_CACHE_PATH="+nvCache)
			}
		}
	}

	if hasNTSync {
		vars = append(vars, "PROTON_USE_NTSYNC=1")
	}
	vars = append(vars,
		"WINEFSYNC=1",
		"WINEESYNC=1",
	)
	if gpus.HasAMD || (!gpus.HasAMD && !gpus.HasNVIDIA && !gpus.HasIntel) {
		vars = append(vars,
			"AMD_VULKAN_ICD=RADV",
			"RADV_PERFTEST=gpl",
			"ENABLE_LAYER_MESA_ANTI_LAG=0",
		)
	}
	if !gpus.HasNVIDIA {
		vars = append(vars, "PROTON_HIDE_NVIDIA_GPU=1")
	}
	if gpus.HasNVIDIA {
		vars = append(vars,
			"__GL_SHADER_DISK_CACHE=1",
			"__GL_SHADER_DISK_CACHE_SKIP_CLEANUP=1",
		)
	}
	vars = append(vars,
		"DXVK_LATENCY_SLEEP=0",
		"DXVK_ASYNC=0",
		"DXVK_GPLASYNCCACHE=1",
		"DXVK_CONFIG="+dxvkCfg,
		"PROTON_NO_XIM=1",
		"PROTON_NO_VR=1",
		"DXVK_ENABLE_NVAPI=0",
		"PROTON_FORCE_LARGE_ADDRESS_AWARE=1",
		"WINE_LARGE_ADDRESS_AWARE=1",
		"DXVK_STATE_CACHE=1",
		"DXVK_LOG_LEVEL=none",
		"DXVK_LOG_PATH=none",
		"VKD3D_DEBUG=none",
		"WINEDEBUG=-all",
		"STAGING_SHARED_MEMORY=1",
		"MESA_SHADER_CACHE_DISABLE=false",
		"MESA_SHADER_CACHE_MAX_SIZE=10G",
		"PULSE_LATENCY_MSEC=60",
	)
	return vars
}

func protonRank(name string) int {
	l := strings.ToLower(name)
	switch {
	case strings.Contains(l, "auto") || strings.Contains(l, "driver"):
		return 9
	case strings.Contains(l, "ge-proton") || strings.Contains(l, "cachyos"):
		return 0
	case strings.Contains(l, "experimental"):
		return 1
	default:
		return 2
	}
}

func sortProtonInstalls(found []protonInstall) {
	sort.SliceStable(found, func(i, j int) bool {
		ri, rj := protonRank(found[i].Name), protonRank(found[j].Name)
		if ri != rj {
			return ri < rj
		}
		return found[i].Name > found[j].Name
	})
}

// cacheKey turns a runner ID into a safe directory name.
func cacheKey(id string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(id) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '.', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	if b.Len() == 0 {
		return "default"
	}
	return b.String()
}

// sanitizeEnv returns a copy of base with any variable in stripKeys removed (case-sensitive).
func sanitizeEnv(base []string, stripKeys ...string) []string {
	strip := make(map[string]bool, len(stripKeys))
	for _, k := range stripKeys {
		strip[k] = true
	}
	out := make([]string, 0, len(base))
	for _, kv := range base {
		k, _, ok := strings.Cut(kv, "=")
		if ok && strip[k] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// setEnvVars deduplicates and overrides environment keys in base so glibc
// getenv() always reads the launcher's intended value instead of an earlier
// inherited entry (e.g. from ~/.config/hypr/proton-driver-env.conf).
func setEnvVars(base []string, kvs ...string) []string {
	keys := make(map[string]bool, len(kvs))
	for _, kv := range kvs {
		if k, _, ok := strings.Cut(kv, "="); ok && k != "" {
			keys[k] = true
		}
	}
	out := make([]string, 0, len(base)+len(kvs))
	for _, kv := range base {
		if k, _, ok := strings.Cut(kv, "="); ok && keys[k] {
			continue
		}
		out = append(out, kv)
	}
	for _, kv := range kvs {
		if k, _, ok := strings.Cut(kv, "="); ok && k != "" {
			out = append(out, kv)
		}
	}
	return out
}

// ensureNetGuard writes the embedded socket resilience LD_PRELOAD library so TCP
// connections fail fast (~10-12s instead of 15 min) when WiFi drops or roams,
// preventing Unity/WinHTTP/AliyunSLS freezes during in-game reconnects.
func ensureNetGuard() string {
	if runtime.GOARCH != "amd64" || len(assets.NetGuardSO) == 0 {
		return ""
	}
	baseDir := filepath.Dir(config.LogsDirPath())
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return ""
	}
	soPath := filepath.Join(baseDir, "libak_net_guard.so")
	if cur, err := os.ReadFile(soPath); err == nil && bytes.Equal(cur, assets.NetGuardSO) {
		return soPath
	}
	tmpPath := soPath + ".tmp"
	if err := os.WriteFile(tmpPath, assets.NetGuardSO, 0o755); err != nil {
		return ""
	}
	if err := os.Rename(tmpPath, soPath); err != nil {
		_ = os.Remove(tmpPath)
		return ""
	}
	return soPath
}

func appendEnvPreload(env []string, soPath string) []string {
	if soPath == "" {
		return env
	}
	for i, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == "LD_PRELOAD" {
			for _, part := range strings.Split(v, ":") {
				if strings.TrimSpace(part) == soPath {
					return env
				}
			}
			if v == "" {
				env[i] = "LD_PRELOAD=" + soPath
			} else {
				env[i] = "LD_PRELOAD=" + soPath + ":" + v
			}
			return env
		}
	}
	return append(env, "LD_PRELOAD="+soPath)
}

// applyExtraEnv overlays user-configured ExtraEnv entries onto env in deterministic
// key order while preserving composite Performance Preset variables:
//   - DXVK_CONFIG (non-empty) appends after preset options so user keys override
//     specific DXVK settings (DXVK parses left-to-right) without wiping GPL/defrag/threads.
//   - LD_PRELOAD (non-empty) merges colon-separated libraries without dropping NetGuard.
//   - Empty values or all other keys override directly so users can opt out cleanly.
func applyExtraEnv(env []string, extra map[string]string) []string {
	if len(extra) == 0 {
		return env
	}
	type pair struct{ k, v string }
	ordered := make([]pair, 0, len(extra))
	for k, v := range extra {
		k = strings.TrimSpace(k)
		if k != "" {
			ordered = append(ordered, pair{k: k, v: v})
		}
	}
	sort.Slice(ordered, func(i, j int) bool { return ordered[i].k < ordered[j].k })

	for _, p := range ordered {
		switch p.k {
		case "DXVK_CONFIG":
			trimmed := strings.Trim(strings.TrimSpace(p.v), ";")
			if trimmed == "" {
				env = setEnvVars(env, "DXVK_CONFIG=")
				continue
			}
			existing := ""
			for _, kv := range env {
				if ek, ev, ok := strings.Cut(kv, "="); ok && ek == "DXVK_CONFIG" {
					existing = strings.Trim(strings.TrimSpace(ev), ";")
				}
			}
			if existing != "" {
				env = setEnvVars(env, "DXVK_CONFIG="+existing+";"+trimmed)
			} else {
				env = setEnvVars(env, "DXVK_CONFIG="+trimmed)
			}
		case "LD_PRELOAD":
			trimmed := strings.TrimSpace(p.v)
			if trimmed == "" {
				env = setEnvVars(env, "LD_PRELOAD=")
				continue
			}
			for _, part := range strings.Split(trimmed, ":") {
				part = strings.TrimSpace(part)
				if part != "" {
					env = appendEnvPreload(env, part)
				}
			}
		default:
			env = setEnvVars(env, p.k+"="+p.v)
		}
	}
	return env
}

// findWineserver locates the wineserver binary matching the selected runner so Stop()
// can cleanly terminate daemonized Wine/CEF child processes if the game ever freezes.
func findWineserver(selected *RunnerOption) string {
	if selected != nil && selected.ProtonPath != "" {
		for _, sub := range []string{"files/bin/wineserver", "dist/bin/wineserver"} {
			p := filepath.Join(selected.ProtonPath, sub)
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	if p, err := exec.LookPath("wineserver"); err == nil {
		return p
	}
	return ""
}

func resolveWinePrefixDir(winePrefix string) string {
	pfx := filepath.Join(winePrefix, "pfx")
	if st, err := os.Stat(pfx); err == nil && st.IsDir() {
		return pfx
	}
	return winePrefix
}

// detectConflictingGameFiles checks if gameDir contains untracked foreign game binaries
// (such as Endfield.exe or U8CoreUI.dll from Arknights: Endfield) that conflict with
// Arknights' own QtUIFrame.dll / U8SDK.dll after updates.
func detectConflictingGameFiles(gameDir string) []string {
	lm, err := config.ReadLocalManifest(gameDir)
	if err != nil || len(lm.Files) == 0 {
		return nil
	}
	tracked := make(map[string]bool, len(lm.Files))
	for _, f := range lm.Files {
		norm := strings.ToLower(strings.TrimLeft(strings.ReplaceAll(f.Path, "\\", "/"), "/"))
		tracked[norm] = true
	}
	var warnings []string
	for _, suspect := range []string{"Endfield.exe", "U8CoreUI.dll"} {
		if tracked[strings.ToLower(suspect)] {
			continue
		}
		if st, err := os.Stat(filepath.Join(gameDir, suspect)); err == nil && !st.IsDir() {
			warnings = append(warnings, fmt.Sprintf(
				"Found untracked conflicting file %q in %s (not in Arknights manifest.json). Keep Arknights in its own dedicated folder (e.g. .../Archknights) separate from other games like Endfield to prevent post-update crashes.",
				suspect, gameDir,
			))
		}
	}
	return warnings
}

func (m *Manager) closeLogFileLocked() {
	if m.logFile != nil {
		_ = m.logFile.Close()
		m.logFile = nil
	}
}

func (m *Manager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.state.Running
}

func (m *Manager) LogSeq() uint64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.logSeq
}

func (m *Manager) State() ProcessState {
	m.mu.Lock()
	defer m.mu.Unlock()
	logsCopy := make([]string, len(m.state.Logs))
	copy(logsCopy, m.state.Logs)
	st := m.state
	st.Logs = logsCopy
	return st
}

func (m *Manager) appendLog(line string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	ts := time.Now().Format("15:04:05")
	formatted := fmt.Sprintf("[%s] %s", ts, line)
	m.state.Logs = append(m.state.Logs, formatted)
	if len(m.state.Logs) > m.maxLogs {
		drop := len(m.state.Logs) - m.maxLogs
		clear(m.state.Logs[:drop])
		m.state.Logs = m.state.Logs[drop:]
	}
	m.logSeq++
	if m.logFile != nil {
		_, _ = fmt.Fprintln(m.logFile, formatted)
	}
}

func parseResolution(res string) (string, string) {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(res)), "x")
	if len(parts) == 2 && parts[0] != "" && parts[1] != "" {
		return parts[0], parts[1]
	}
	return "1920", "1080"
}

func (m *Manager) Launch(settings config.LauncherSettings, gameDir, exeName string, gameParams []string) error {
	m.mu.Lock()
	if m.state.Running {
		pid := m.state.PID
		m.mu.Unlock()
		return fmt.Errorf("game is already running (PID %d)", pid)
	}
	if m.launching {
		m.mu.Unlock()
		return fmt.Errorf("game launch already in progress")
	}
	m.launching = true
	m.mu.Unlock()

	started := false
	defer func() {
		if !started {
			m.mu.Lock()
			m.launching = false
			m.mu.Unlock()
		}
	}()

	exeFullPath := filepath.Join(gameDir, config.EnsureExeSuffix(exeName))
	if _, err := os.Stat(exeFullPath); err != nil {
		return fmt.Errorf("game executable not found: %s", exeFullPath)
	}

	if err := os.MkdirAll(settings.WinePrefix, 0o755); err != nil {
		return fmt.Errorf("create wine prefix: %w", err)
	}

	caps := DetectCapabilities()
	var selected *RunnerOption

	if settings.RunnerID == "custom" && strings.TrimSpace(settings.CustomRunnerCmd) != "" {
		selected = &RunnerOption{
			ID:         "custom",
			Name:       "Custom Runner",
			Kind:       "custom",
			BinaryPath: strings.TrimSpace(settings.CustomRunnerCmd),
			Available:  true,
		}
	} else if settings.RunnerID != "" && settings.RunnerID != "auto" {
		for i := range caps.Runners {
			if caps.Runners[i].ID == settings.RunnerID {
				selected = &caps.Runners[i]
				break
			}
		}
	}

	if selected == nil && len(caps.Runners) > 0 {
		selected = &caps.Runners[0]
	}

	if selected == nil {
		return fmt.Errorf("no Wine / Proton / UMU-Launcher found on this system. Install Steam Proton, `wine` or `umu-launcher`, or set a Custom Runner in Settings")
	}

	// Open a persistent per-session log file so the user can inspect/share logs later
	logsDir := config.LogsDirPath()
	_ = os.MkdirAll(logsDir, 0o755)
	logFilePath := filepath.Join(logsDir, fmt.Sprintf("game-%s.log", time.Now().Format("2006-01-02_15-04-05")))
	lf, lfErr := os.OpenFile(logFilePath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)

	m.mu.Lock()
	if m.logFile != nil {
		_ = m.logFile.Close()
		m.logFile = nil
	}
	if lfErr == nil {
		m.logFile = lf
		m.state.LogFilePath = logFilePath
	}
	m.mu.Unlock()

	// Warn if another Hypergryph/Unity game (e.g. Arknights: Endfield) shares the exact same folder
	// and left conflicting untracked DLLs such as U8CoreUI.dll that crash QtUIFrame.dll after updates.
	if warnings := detectConflictingGameFiles(gameDir); len(warnings) > 0 {
		for _, w := range warnings {
			m.appendLog("WARNING: " + w)
		}
	}

	// Cleanly remove any previous CefViewWing.exe DllOverrides from user.reg (restoring original News behavior)
	if regPath, rerr := ApplyCefViewNewsFix(settings.WinePrefix, false); rerr != nil {
		m.appendLog("user.reg cleanup warning: " + rerr.Error())
	} else if regPath != "" {
		m.appendLog("Restored original CefViewWing config in " + regPath)
	}

	var argv []string
	// Strip unstable inherited graphics/sync/logging/Wayland variables that can cause
	// XWayland swapchain deadlocks, SDL Wayland mismatches, or disk log spam during stages.
	stripKeys := []string{
		"ENABLE_LAYER_MESA_ANTI_LAG",
		"DXVK_LATENCY_SLEEP",
		"MESA_VK_WSI_PRESENT_MODE",
		"DXVK_CONFIG",
		"DXVK_ASYNC",
		"DXVK_FRAME_RATE",
		"vblank_mode",
		"mesa_glthread",
		"PROTON_LOG",
		"PROTON_LOG_DIR",
		"SDL_VIDEODRIVER",
		"QT_QPA_PLATFORM",
		"GDK_BACKEND",
	}
	if !settings.UseMangoHud {
		stripKeys = append(stripKeys, "MANGOHUD", "MANGOHUD_DLSYM", "MANGOAPP_ACTIVE")
	}
	env := sanitizeEnv(os.Environ(), stripKeys...)
	env = setEnvVars(env, "WINEPREFIX="+settings.WinePrefix)

	if cleaned, reason := autoCleanStaleYostarSession(settings.WinePrefix); cleaned && reason != "" {
		m.appendLog(reason)
	}

	if summary := readPreviousPlayerLogSummary(settings.WinePrefix); summary != "" {
		m.appendLog(summary)
	}

	// Stable Linux Performance & Reconnect Anti-Freeze Preset:
	// - Adapts to AMD (RADV GPL), NVIDIA, and Intel GPUs, CPU thread count (2-4 DXVK
	//   compiler threads, physical-core-scaled Unity job workers), and kernel NTSYNC.
	// - Uses DXVK GPL "Auto" (instant unoptimized stubs + background optimized pipeline
	//   builds) and automatic VRAM defrag across Main Menu, Base, Story, Events, CC,
	//   IS, boss animations, and camera-movement layouts, without forcing VSync or FPS caps.
	// - Tunes Unity 2021.3 CLI bucket/temp/cache/typetree/heap/job allocators without
	//   touching boot.config, and stabilizes PipeWire/PulseAudio buffer latency.
	// - Enables PROTON_NO_XIM=1 to avoid XWayland XIM input latency stalls.
	// - Loads libak_net_guard.so via LD_PRELOAD (x86_64) so stalled WiFi TCP sockets recover
	//   cleanly in ~10-12s instead of freezing Unity/WinHTTP for 2-15 minutes.
	launchParams := append([]string(nil), gameParams...)
	if settings.PerfPreset {
		if ngPath := ensureNetGuard(); ngPath != "" {
			env = appendEnvPreload(env, ngPath)
			m.appendLog("Network reconnect guard active: " + ngPath)
		}
		gpus := detectGPUVendors()
		numCPU := runtime.NumCPU()
		presetVars := buildPerfPresetEnv(gpus, numCPU, hasKernelNTSync(), settings.WinePrefix, selected.ID)
		env = setEnvVars(env, presetVars...)
		launchParams = buildUnityPerfArgsForSystem(numCPU, detectSystemRAMBytes(), launchParams)
		if caps.HasGameMode && !settings.UseGameMode {
			m.appendLog("Tip: GameMode (gamemoderun) is installed but disabled in Settings; enabling it can improve CPU/GPU scheduling across menus, Base, and stages.")
		}
	}
	if settings.UseWayland {
		env = setEnvVars(env, "PROTON_ENABLE_WAYLAND=1")
	}

	// Window Mode: Direct Native Window (default, no Gamescope) or optional Wine Virtual Desktop
	winFix := settings.WindowFixMode
	if winFix != "virtual_desktop" {
		winFix = "off"
	}
	resW, resH := parseResolution(settings.WindowResolution)
	resStr := resW + "x" + resH

	useVirtualDesktop := (winFix == "virtual_desktop")
	switch selected.Kind {
	case "umu":
		if selected.ProtonPath != "" {
			env = setEnvVars(env, "PROTONPATH="+selected.ProtonPath)
		}
		env = setEnvVars(env, "GAMEID=umu-default")
		if useVirtualDesktop {
			argv = append(argv, selected.BinaryPath, "explorer", "/desktop=Arknights,"+resStr, exeFullPath)
		} else {
			argv = append(argv, selected.BinaryPath, exeFullPath)
		}
		argv = append(argv, launchParams...)
	case "proton":
		home, _ := os.UserHomeDir()
		steamPath := findSteamClientPath(home)
		env = setEnvVars(env,
			"STEAM_COMPAT_DATA_PATH="+settings.WinePrefix,
			"STEAM_COMPAT_CLIENT_INSTALL_PATH="+steamPath,
		)
		if useVirtualDesktop {
			argv = append(argv, selected.BinaryPath, "run", "explorer", "/desktop=Arknights,"+resStr, exeFullPath)
		} else {
			argv = append(argv, selected.BinaryPath, "run", exeFullPath)
		}
		argv = append(argv, launchParams...)
	case "wine":
		if useVirtualDesktop {
			argv = append(argv, selected.BinaryPath, "explorer", "/desktop=Arknights,"+resStr, exeFullPath)
		} else {
			argv = append(argv, selected.BinaryPath, exeFullPath)
		}
		argv = append(argv, launchParams...)
	case "custom":
		parts := strings.Fields(selected.BinaryPath)
		argv = append(argv, parts...)
		argv = append(argv, exeFullPath)
		argv = append(argv, launchParams...)
	}

	if settings.UseMangoHud && caps.HasMangoHud {
		argv = append([]string{"mangohud"}, argv...)
	}
	if settings.UseGameMode && caps.HasGameMode {
		m.appendLog("GameMode active: wrapping launch with gamemoderun")
		argv = append([]string{"gamemoderun"}, argv...)
	}

	env = applyExtraEnv(env, settings.ExtraEnv)

	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = gameDir
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		m.mu.Lock()
		m.closeLogFileLocked()
		m.mu.Unlock()
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		m.mu.Lock()
		m.closeLogFileLocked()
		m.mu.Unlock()
		return err
	}

	cmdStr := strings.Join(argv, " ")
	m.appendLog("========================================")
	m.appendLog("Runner: " + selected.Name + " | WindowFix: " + winFix + " (" + resStr + ") | PerfPreset: " + fmt.Sprintf("%v", settings.PerfPreset))
	m.appendLog("Log file: " + logFilePath)
	m.appendLog("Command: " + cmdStr)

	if err := cmd.Start(); err != nil {
		m.appendLog("Launch failed: " + err.Error())
		m.mu.Lock()
		m.closeLogFileLocked()
		m.mu.Unlock()
		return err
	}

	if strings.Contains(strings.ToLower(selected.Name), "auto") {
		m.appendLog("Tip: \"" + selected.Name + "\" switches Proton/DXVK builds between launches, which resets the shader cache and causes stutter. Pick a fixed runner (e.g. Proton - Experimental or GE-Proton) in Settings.")
	}

	watchCtx, watchCancel := context.WithCancel(context.Background())
	go WatchHyprlandNews(watchCtx, m.appendLog)
	restorePower := func() {}
	if settings.PerfPreset {
		restorePower = BoostPowerProfile(m.appendLog)
	}
	wineserverBin := findWineserver(selected)

	m.mu.Lock()
	m.cmd = cmd
	m.launching = false
	started = true
	m.activePrefix = settings.WinePrefix
	m.activeWineserver = wineserverBin
	m.state.Running = true
	m.state.PID = cmd.Process.Pid
	m.state.Runner = selected.Name
	m.state.Command = cmdStr
	m.state.StartedAt = time.Now()
	m.state.LastExit = ""
	m.mu.Unlock()

	pipeReader := func(r io.Reader, prefix string) {
		scanner := bufio.NewScanner(r)
		scanner.Buffer(make([]byte, 64*1024), 1024*1024)
		for scanner.Scan() {
			m.appendLog(prefix + scanner.Text())
		}
	}
	go pipeReader(stdout, "[OUT] ")
	go pipeReader(stderr, "[ERR] ")

	go func() {
		waitErr := cmd.Wait()
		exitMsg := "Exited cleanly (code 0)"
		if waitErr != nil {
			exitMsg = "Exited: " + waitErr.Error()
		}
		m.appendLog(exitMsg)
		watchCancel()
		restorePower()
		m.mu.Lock()
		m.cmd = nil
		m.activePrefix = ""
		m.activeWineserver = ""
		m.state.Running = false
		m.state.PID = 0
		m.state.LastExit = exitMsg
		m.closeLogFileLocked()
		m.mu.Unlock()
	}()

	return nil
}

func killWinePrefix(wineserverBin, winePrefix, flag string) {
	if wineserverBin == "" || winePrefix == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, wineserverBin, flag)
	c.Env = append(os.Environ(), "WINEPREFIX="+resolveWinePrefixDir(winePrefix))
	_ = c.Run()
}

func (m *Manager) Stop() error {
	m.mu.Lock()
	cmd := m.cmd
	prefix := m.activePrefix
	wsBin := m.activeWineserver
	m.mu.Unlock()
	if cmd == nil || cmd.Process == nil {
		return fmt.Errorf("game is not running")
	}
	pid := cmd.Process.Pid
	m.appendLog(fmt.Sprintf("Stopping game process group (PGID %d)...", pid))
	// Kill entire process group (-pid) and terminate wineserver so frozen/daemonized
	// Arknights.exe / CefViewWing.exe / PlatformProcess.exe processes exit cleanly.
	_ = syscall.Kill(-pid, syscall.SIGTERM)
	go func(targetCmd *exec.Cmd, pgid int, ws, pfx string) {
		killWinePrefix(ws, pfx, "-k")
		time.Sleep(2 * time.Second)
		m.mu.Lock()
		stillSame := m.cmd == targetCmd
		m.mu.Unlock()
		if stillSame {
			_ = syscall.Kill(-pgid, syscall.SIGKILL)
			killWinePrefix(ws, pfx, "-k9")
		}
	}(cmd, pid, wsBin, prefix)
	return nil
}
