package desktop

/*
#cgo pkg-config: gtk4
#include <stdlib.h>
#include "ui.h"
*/
import "C"

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"arknights-linux-launcher/assets"
	"arknights-linux-launcher/internal/config"
	"arknights-linux-launcher/internal/downloader"
	"arknights-linux-launcher/internal/runner"
	"arknights-linux-launcher/internal/updater"
	"arknights-linux-launcher/internal/yostar"
)

type Controller struct {
	mu           sync.Mutex
	settings     config.LauncherSettings
	client       *yostar.Client
	dlMgr        *downloader.Manager
	runMgr       *runner.Manager
	baseCfg      *yostar.BaseConfig
	gameCfg      *yostar.GameConfig
	opsRes       *yostar.OperationsResource
	socialRes    *yostar.SocialMediaResource
	localGame    *config.LocalGameConfig
	installHealth config.InstallHealth
	serverOnline bool
	serverErr    string
	lastErr      string
	dlStatus     downloader.Status

	banners           []yostar.BannerItem
	bannerCache       map[string][]byte
	bannerLoadedURL   map[int]string
	bannerIdx         int
	newsCatIdx        int
	consoleTab        int
	lastConsoleTab    int
	lastConsoleRunSeq uint64
	lastConsoleText   string
	stopCh            chan struct{}
	lastNotifiedUpdAt int64
	lastNotifiedTag   string
	pendingRelease    *updater.ReleaseInfo
	lastRefreshAt     time.Time
	startExePath      string
	startExeModNano   int64
	startExeSize      int64
}

var activeCtrl *Controller

func userDataHomeDir() string {
	if v := strings.TrimSpace(os.Getenv("XDG_DATA_HOME")); v != "" {
		return v
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share")
}

const appIconName = "com.community.arknights.linuxlauncher"

func userIconFilePath() string {
	dataHome := userDataHomeDir()
	if dataHome == "" {
		return ""
	}
	return filepath.Join(dataHome, "icons", "hicolor", "256x256", "apps", appIconName+".png")
}

func userTrayIconThemeDir() string {
	dataHome := userDataHomeDir()
	if dataHome == "" {
		return ""
	}
	return filepath.Join(dataHome, "arknights-linux-launcher", "tray-icons")
}

func ensureUserIconInstalled() {
	if len(assets.IconPNG) == 0 {
		return
	}
	dataHome := userDataHomeDir()
	if dataHome == "" {
		return
	}
	iconFile := appIconName + ".png"
	trayThemeDir := userTrayIconThemeDir()
	targets := []string{
		filepath.Join(dataHome, "icons", "hicolor", "256x256", "apps"),
		filepath.Join(dataHome, "pixmaps"),
		trayThemeDir,
		filepath.Join(trayThemeDir, "hicolor", "256x256", "apps"),
	}
	for _, dir := range targets {
		if dir == "" {
			continue
		}
		if os.MkdirAll(dir, 0o755) == nil {
			_ = os.WriteFile(filepath.Join(dir, iconFile), assets.IconPNG, 0o644)
		}
	}
	if trayThemeDir != "" {
		indexDir := filepath.Join(trayThemeDir, "hicolor")
		if os.MkdirAll(indexDir, 0o755) == nil {
			indexContent := "[Icon Theme]\nName=hicolor\nDirectories=256x256/apps\n\n[256x256/apps]\nSize=256\nType=Threshold\n"
			_ = os.WriteFile(filepath.Join(indexDir, "index.theme"), []byte(indexContent), 0o644)
		}
	}
}

// decodeIconToARGB converts an embedded PNG into big-endian ARGB32 bytes
// scaled to targetSize x targetSize for D-Bus StatusNotifierItem IconPixmap.
func decodeIconToARGB(pngBytes []byte, targetSize int) ([]byte, int, int) {
	if len(pngBytes) == 0 || targetSize <= 0 {
		return nil, 0, 0
	}
	img, _, err := image.Decode(bytes.NewReader(pngBytes))
	if err != nil {
		return nil, 0, 0
	}
	b := img.Bounds()
	srcW, srcH := b.Dx(), b.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, 0, 0
	}
	out := make([]byte, targetSize*targetSize*4)
	for y := 0; y < targetSize; y++ {
		sy0 := b.Min.Y + y*srcH/targetSize
		sy1 := b.Min.Y + (y+1)*srcH/targetSize
		if sy1 <= sy0 {
			sy1 = sy0 + 1
		}
		for x := 0; x < targetSize; x++ {
			sx0 := b.Min.X + x*srcW/targetSize
			sx1 := b.Min.X + (x+1)*srcW/targetSize
			if sx1 <= sx0 {
				sx1 = sx0 + 1
			}
			var rSum, gSum, bSum, aSum, count uint64
			for py := sy0; py < sy1; py++ {
				for px := sx0; px < sx1; px++ {
					r, g, bl, a := img.At(px, py).RGBA()
					rSum += uint64(r >> 8)
					gSum += uint64(g >> 8)
					bSum += uint64(bl >> 8)
					aSum += uint64(a >> 8)
					count++
				}
			}
			if count == 0 {
				count = 1
			}
			off := (y*targetSize + x) * 4
			// Network byte order ARGB32
			out[off+0] = byte(aSum / count)
			out[off+1] = byte(rSum / count)
			out[off+2] = byte(gSum / count)
			out[off+3] = byte(bSum / count)
		}
	}
	return out, targetSize, targetSize
}

func Run(settings config.LauncherSettings, client *yostar.Client, dlMgr *downloader.Manager, runMgr *runner.Manager) int {
	ensureUserIconInstalled()
	startPath, startMod, startSize := snapshotCurrentExe()
	ctrl := &Controller{
		settings:        settings,
		client:          client,
		dlMgr:           dlMgr,
		runMgr:          runMgr,
		dlStatus:        dlMgr.Status(),
		bannerCache:     map[string][]byte{},
		bannerLoadedURL: map[int]string{},
		lastConsoleTab:  -1,
		stopCh:          make(chan struct{}),
		startExePath:    startPath,
		startExeModNano: startMod,
		startExeSize:    startSize,
	}
	activeCtrl = ctrl
	defer func() {
		close(ctrl.stopCh)
		activeCtrl = nil
	}()

	title := C.CString("Archknights")
	defer C.free(unsafe.Pointer(title))
	return int(C.gtk_ui_run(title))
}

func (c *Controller) lang() LangPack {
	c.mu.Lock()
	code := c.settings.Language
	c.mu.Unlock()
	return GetLangPack(code)
}

func (c *Controller) pushLangLabels() {
	lp := c.lang()
	cBadge := C.CString("🌐 " + lp.Badge)
	cConsole := C.CString(lp.ConsoleBtn)
	cSettings := C.CString(lp.SettingsBtn)
	cChangeDir := C.CString(lp.ChangeFolderBtn)
	cPause := C.CString(lp.PauseBtn)
	cCheckUpd := C.CString(lp.CheckUpdates)
	cRepair := C.CString(lp.VerifyRepair)
	cOpenDir := C.CString(lp.OpenGameFolder)
	cUninstall := C.CString(lp.UninstallGame)
	cRunnerWarn := C.CString(lp.RunnerWarn)
	cNoNews := C.CString(lp.NoNews)
	cLogsHint := C.CString(lp.LogsHint)
	cSaveLog := C.CString(lp.SaveLogBtn)
	cOpenLogs := C.CString(lp.OpenLogsDirBtn)
	cUnTitle := C.CString(lp.UninstallTitle)
	cUnDetail := C.CString(lp.UninstallDetail)
	cCancel := C.CString(lp.CancelBtn)
	cSave := C.CString(lp.SaveBtn)
	cSetTitle := C.CString(lp.SettingsTitle)
	cGameDir := C.CString(lp.GameDirLabel)
	cRunner := C.CString(lp.RunnerLabel)
	cCustRun := C.CString(lp.CustomRunnerLabel)
	cPrefix := C.CString(lp.PrefixLabel)
	cWinMode := C.CString(lp.WindowModeLabel)
	cWinDirect := C.CString(lp.WinModeDirect)
	cWinVirt := C.CString(lp.WinModeVirt)
	cVirtRes := C.CString(lp.VirtResLabel)
	cWayTitle := C.CString(lp.ToggleWaylandTitle)
	cWaySub := C.CString(lp.ToggleWaylandSub)
	cPerfTitle := C.CString(lp.TogglePerfTitle)
	cPerfSub := C.CString(lp.TogglePerfSub)
	cGmSub := C.CString(lp.ToggleGameModeSub)
	cMhSub := C.CString(lp.ToggleMangoHudSub)
	cExpTitle := C.CString(lp.ToggleExpTitle)
	cExpSub := C.CString(lp.ToggleExpSub)
	cParallel := C.CString(lp.ParallelLabel)
	cProxy := C.CString(lp.ProxyLabel)
	cExtraEnv := C.CString(lp.ExtraEnvLabel)
	cPickTitle := C.CString(lp.PickFolderTitle)
	cSaveTitle := C.CString(lp.SaveLogTitle)
	defer func() {
		C.free(unsafe.Pointer(cBadge))
		C.free(unsafe.Pointer(cConsole))
		C.free(unsafe.Pointer(cSettings))
		C.free(unsafe.Pointer(cChangeDir))
		C.free(unsafe.Pointer(cPause))
		C.free(unsafe.Pointer(cCheckUpd))
		C.free(unsafe.Pointer(cRepair))
		C.free(unsafe.Pointer(cOpenDir))
		C.free(unsafe.Pointer(cUninstall))
		C.free(unsafe.Pointer(cRunnerWarn))
		C.free(unsafe.Pointer(cNoNews))
		C.free(unsafe.Pointer(cLogsHint))
		C.free(unsafe.Pointer(cSaveLog))
		C.free(unsafe.Pointer(cOpenLogs))
		C.free(unsafe.Pointer(cUnTitle))
		C.free(unsafe.Pointer(cUnDetail))
		C.free(unsafe.Pointer(cCancel))
		C.free(unsafe.Pointer(cSave))
		C.free(unsafe.Pointer(cSetTitle))
		C.free(unsafe.Pointer(cGameDir))
		C.free(unsafe.Pointer(cRunner))
		C.free(unsafe.Pointer(cCustRun))
		C.free(unsafe.Pointer(cPrefix))
		C.free(unsafe.Pointer(cWinMode))
		C.free(unsafe.Pointer(cWinDirect))
		C.free(unsafe.Pointer(cWinVirt))
		C.free(unsafe.Pointer(cVirtRes))
		C.free(unsafe.Pointer(cWayTitle))
		C.free(unsafe.Pointer(cWaySub))
		C.free(unsafe.Pointer(cPerfTitle))
		C.free(unsafe.Pointer(cPerfSub))
		C.free(unsafe.Pointer(cGmSub))
		C.free(unsafe.Pointer(cMhSub))
		C.free(unsafe.Pointer(cExpTitle))
		C.free(unsafe.Pointer(cExpSub))
		C.free(unsafe.Pointer(cParallel))
		C.free(unsafe.Pointer(cProxy))
		C.free(unsafe.Pointer(cExtraEnv))
		C.free(unsafe.Pointer(cPickTitle))
		C.free(unsafe.Pointer(cSaveTitle))
	}()
	labels := C.UiLangLabels{
		lang_badge:           cBadge,
		console_btn:          cConsole,
		settings_btn:         cSettings,
		change_folder_btn:    cChangeDir,
		pause_btn:            cPause,
		check_updates:        cCheckUpd,
		verify_repair:        cRepair,
		open_game_folder:     cOpenDir,
		uninstall_game:       cUninstall,
		runner_warn:          cRunnerWarn,
		no_news:              cNoNews,
		logs_hint:            cLogsHint,
		save_log_btn:         cSaveLog,
		open_logs_dir_btn:    cOpenLogs,
		uninstall_title:      cUnTitle,
		uninstall_detail:     cUnDetail,
		cancel_btn:           cCancel,
		save_btn:             cSave,
		settings_title:       cSetTitle,
		game_dir_label:       cGameDir,
		runner_label:         cRunner,
		custom_runner_label:  cCustRun,
		prefix_label:         cPrefix,
		window_mode_label:    cWinMode,
		win_mode_direct:      cWinDirect,
		win_mode_virt:        cWinVirt,
		virt_res_label:       cVirtRes,
		toggle_wayland_title: cWayTitle,
		toggle_wayland_sub:   cWaySub,
		toggle_perf_title:    cPerfTitle,
		toggle_perf_sub:      cPerfSub,
		toggle_gamemode_sub:  cGmSub,
		toggle_mangohud_sub:  cMhSub,
		toggle_exp_title:     cExpTitle,
		toggle_exp_sub:       cExpSub,
		parallel_label:       cParallel,
		proxy_label:          cProxy,
		extra_env_label:      cExtraEnv,
		pick_folder_title:    cPickTitle,
		save_log_title:       cSaveTitle,
	}
	C.gtk_ui_apply_lang_labels(&labels)
}

func snapshotCurrentExe() (string, int64, int64) {
	exePath, err := os.Executable()
	if err != nil {
		return "", 0, 0
	}
	exePath = strings.TrimSuffix(exePath, " (deleted)")
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = strings.TrimSuffix(resolved, " (deleted)")
	}
	if st, err := os.Stat(exePath); err == nil && !st.IsDir() {
		return exePath, st.ModTime().UnixNano(), st.Size()
	}
	return exePath, 0, 0
}

func (c *Controller) detectClientUpdateAvailable() (bool, int64) {
	// Detect only local in-place replacement of the running binary (public installs
	// are completely isolated from any developer scratch directory).
	var newestNano int64
	updated := false

	if curExe, err := os.Executable(); err == nil && strings.HasSuffix(curExe, " (deleted)") {
		updated = true
	}

	if p := c.startExePath; p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Size() >= 1024*1024 {
			modNano := st.ModTime().UnixNano()
			if modNano > newestNano {
				newestNano = modNano
			}
			if c.startExeModNano > 0 {
				if modNano > c.startExeModNano+int64(2*time.Second) {
					updated = true
				} else if st.Size() != c.startExeSize && modNano >= c.startExeModNano {
					updated = true
				}
			}
		}
	}
	if updated && newestNano > 0 {
		return true, newestNano / int64(time.Second)
	}
	return false, 0
}

// checkRemoteClientUpdate queries GitHub Releases according to the user's selected
// Stable/Experimental channel, completely isolated from local dev builds.
func (c *Controller) checkRemoteClientUpdate(force bool) *updater.ReleaseInfo {
	c.mu.Lock()
	wantCh := updater.NormalizeChannel(c.settings.UpdateChannel)
	proxy := c.settings.ProxyURL
	lastTag := c.lastNotifiedTag
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	rel, err := updater.CheckLatest(ctx, updater.DefaultRepo, updater.AppVersion, updater.AppChannel, wantCh, proxy)
	if err != nil {
		if force {
			c.dlMgr.LogExternal("[Client] Update check warning: " + err.Error())
		}
		return nil
	}
	if rel == nil {
		c.mu.Lock()
		c.pendingRelease = nil
		c.mu.Unlock()
		return nil
	}

	c.mu.Lock()
	c.pendingRelease = rel
	already := !force && lastTag == rel.TagName
	c.lastNotifiedTag = rel.TagName
	c.mu.Unlock()

	if !already {
		lp := c.lang()
		msg := fmt.Sprintf(lp.ClientUpdateFmt, rel.TagName, rel.Channel)
		c.dlMgr.LogExternal("[Client] " + msg)
		c.showNotice(msg, lp.UpdateRestartBtn)
		sendDesktopNotification("Archknights", msg)
	}
	return rel
}

func sendDesktopNotification(title, body string) {
	bin, err := exec.LookPath("notify-send")
	if err != nil {
		return
	}
	iconArg := "com.community.arknights.linuxlauncher"
	if p := userIconFilePath(); p != "" {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			iconArg = p
		}
	}
	_ = exec.Command(bin, "-a", "Archknights", "-i", iconArg, title, body).Start()
}

func (c *Controller) showNotice(msg, actionLabel string) {
	cMsg := C.CString(msg)
	cAct := C.CString(actionLabel)
	defer func() {
		C.free(unsafe.Pointer(cMsg))
		C.free(unsafe.Pointer(cAct))
	}()
	C.gtk_ui_show_toast_notice(cMsg, cAct)
}

func (c *Controller) checkClientUpdate() {
	avail, modUnix := c.detectClientUpdateAvailable()
	if !avail {
		return
	}
	c.mu.Lock()
	already := c.lastNotifiedUpdAt == modUnix
	c.lastNotifiedUpdAt = modUnix
	c.mu.Unlock()
	if already {
		return
	}
	lp := c.lang()
	c.dlMgr.LogExternal("[Client] " + lp.ClientUpdateReady)
	c.showNotice(lp.ClientUpdateReady, lp.UpdateRestartBtn)
	sendDesktopNotification("Archknights", lp.ClientUpdateReady)
}

func (c *Controller) startBackgroundLoops() {
	// Subscribe to downloader progress
	go func() {
		ch := c.dlMgr.Subscribe()
		defer c.dlMgr.Unsubscribe(ch)
		var prevState string
		for {
			select {
			case <-c.stopCh:
				return
			case st, ok := <-ch:
				if !ok {
					return
				}
				c.mu.Lock()
				c.dlStatus = st
				if st.State == "error" && st.Error != "" {
					c.lastErr = st.Error
				} else if st.State == "downloading" || st.State == "checking" || st.State == "done" {
					c.lastErr = ""
					c.serverErr = ""
				}
				c.mu.Unlock()
				c.pushProgress(st)
				if st.State != prevState {
					c.pushSnapshot()
				}
				if st.State == "done" && prevState != "done" {
					go c.refreshAll()
				}
				prevState = st.State
			}
		}
	}()

	// Poll runner status & refresh console ONLY when console window is open
	go func() {
		ticker := time.NewTicker(1500 * time.Millisecond)
		defer ticker.Stop()
		var wasRunning bool
		for {
			select {
			case <-c.stopCh:
				return
			case <-ticker.C:
				running := c.runMgr.IsRunning()
				if running != wasRunning {
					wasRunning = running
					c.pushSnapshot()
				}
				if C.gtk_ui_is_console_open() != 0 {
					c.pushConsoleLogs(false)
				}
			}
		}
	}()

	// Auto-rotate banners (paused automatically while the game is running or window is hidden in tray!)
	go func() {
		ticker := time.NewTicker(6 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-c.stopCh:
				return
			case <-ticker.C:
				if c.runMgr.IsRunning() || C.gtk_ui_is_window_visible() == 0 {
					continue
				}
				c.mu.Lock()
				n := len(c.banners)
				c.mu.Unlock()
				if n > 1 {
					c.navigateBanner(1)
				}
			}
		}
	}()

	// Periodically check for local in-place binary replacement (zero network cost; paused while game is running)
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-c.stopCh:
				return
			case <-ticker.C:
				if c.runMgr.IsRunning() {
					continue
				}
				c.checkClientUpdate()
			}
		}
	}()

	// Check GitHub Releases (Stable vs Experimental channel) on startup and every 30 minutes (paused while game is running)
	go func() {
		select {
		case <-c.stopCh:
			return
		case <-time.After(3 * time.Second):
			if !c.runMgr.IsRunning() {
				c.checkRemoteClientUpdate(false)
			}
		}
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-c.stopCh:
				return
			case <-ticker.C:
				if c.runMgr.IsRunning() {
					continue
				}
				c.checkRemoteClientUpdate(false)
			}
		}
	}()

	// Periodically keep launcher News & Event Banners synced (paused while game is running)
	go func() {
		ticker := time.NewTicker(10 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-c.stopCh:
				return
			case <-ticker.C:
				if c.runMgr.IsRunning() {
					continue
				}
				c.refreshAll()
			}
		}
	}()
}

func bannersChanged(oldList, newList []yostar.BannerItem) bool {
	if len(oldList) != len(newList) {
		return true
	}
	for i := range oldList {
		if oldList[i].BannerImg != newList[i].BannerImg || oldList[i].JumpURL != newList[i].JumpURL {
			return true
		}
	}
	return false
}

func (c *Controller) refreshAll() {
	c.mu.Lock()
	c.lastErr = ""
	settings := c.settings
	prevGameCfg := c.gameCfg
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()

	var (
		wg        sync.WaitGroup
		baseCfg   *yostar.BaseConfig
		gameCfg   *yostar.GameConfig
		opsRes    *yostar.OperationsResource
		socialRes *yostar.SocialMediaResource
		gameErr   error
	)
	wg.Add(4)
	go func() { defer wg.Done(); baseCfg, _ = c.client.GetBaseConfig(ctx) }()
	go func() { defer wg.Done(); gameCfg, gameErr = c.client.GetGameConfig(ctx) }()
	go func() { defer wg.Done(); opsRes, _ = c.client.GetOperationsResource(ctx) }()
	go func() { defer wg.Done(); socialRes, _ = c.client.GetSocialMediaResource(ctx) }()
	wg.Wait()

	localGame, _ := config.ReadLocalGameConfig(settings.GameDir)
	health := config.CheckInstallHealth(settings.GameDir)

	c.mu.Lock()
	if baseCfg != nil {
		c.baseCfg = baseCfg
	}
	if gameCfg != nil {
		c.gameCfg = gameCfg
	}
	if opsRes != nil {
		c.opsRes = opsRes
	}
	if socialRes != nil {
		c.socialRes = socialRes
	}
	c.localGame = localGame
	c.installHealth = health
	if gameErr == nil && gameCfg != nil {
		c.serverOnline = true
		c.serverErr = ""
	} else if prevGameCfg == nil {
		c.serverOnline = false
		if gameErr != nil {
			c.serverErr = gameErr.Error()
		}
	}
	if opsRes != nil && opsRes.OperationsResourceOpen {
		if bannersChanged(c.banners, opsRes.OperationsBannerList) {
			c.banners = opsRes.OperationsBannerList
			c.bannerLoadedURL = map[int]string{}
			c.bannerCache = map[string][]byte{}
			C.gtk_ui_clear_banner_cache()
		}
	}
	c.lastRefreshAt = time.Now()
	c.bannerIdx = 0
	hasBanners := len(c.banners) > 0
	c.mu.Unlock()

	c.pushSnapshot()
	c.pushNews()
	c.pushSocials()

	if baseCfg != nil && baseCfg.LauncherBackgroundImg != "" {
		go c.loadBackground(baseCfg.LauncherBackgroundImg)
	}
	if hasBanners {
		go c.showBanner(0, 0)
	}
	go c.checkClientUpdate()
}

func (c *Controller) fetchImageBytes(imgURL string) ([]byte, error) {
	c.mu.Lock()
	if cached, ok := c.bannerCache[imgURL]; ok {
		c.mu.Unlock()
		return cached, nil
	}
	c.mu.Unlock()

	req, err := http.NewRequest(http.MethodGet, imgURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16*1024*1024))
	if err != nil {
		return nil, err
	}

	c.mu.Lock()
	c.bannerCache[imgURL] = data
	c.mu.Unlock()
	return data, nil
}

func (c *Controller) loadBackground(imgURL string) {
	data, err := c.fetchImageBytes(imgURL)
	if err != nil || len(data) == 0 {
		return
	}
	C.gtk_ui_set_background_bytes((*C.uchar)(unsafe.Pointer(&data[0])), C.int(len(data)))
	c.mu.Lock()
	delete(c.bannerCache, imgURL)
	c.mu.Unlock()
}

func (c *Controller) showBanner(idx int, direction int) {
	c.mu.Lock()
	if len(c.banners) == 0 {
		c.mu.Unlock()
		return
	}
	idx = ((idx % len(c.banners)) + len(c.banners)) % len(c.banners)
	c.bannerIdx = idx
	item := c.banners[idx]
	total := len(c.banners)
	loadedSameURL := c.bannerLoadedURL[idx] == item.BannerImg
	c.mu.Unlock()

	cJump := C.CString(item.JumpURL)
	cCounter := C.CString(fmt.Sprintf("%d / %d", idx+1, total))
	defer C.free(unsafe.Pointer(cJump))
	defer C.free(unsafe.Pointer(cCounter))

	// Reuse already-decoded GPU GdkTexture ONLY if it still matches this URL
	if loadedSameURL && C.gtk_ui_show_cached_banner(C.int(idx), cJump, cCounter, C.int(direction)) != 0 {
		return
	}

	data, err := c.fetchImageBytes(item.BannerImg)
	if err != nil || len(data) == 0 {
		return
	}
	C.gtk_ui_set_banner_bytes(C.int(idx), (*C.uchar)(unsafe.Pointer(&data[0])), C.int(len(data)), cJump, cCounter, C.int(direction))
	// Free raw bytes from Go cache once decoded and cached in GTK4
	c.mu.Lock()
	c.bannerLoadedURL[idx] = item.BannerImg
	delete(c.bannerCache, item.BannerImg)
	c.mu.Unlock()
}

func (c *Controller) navigateBanner(delta int) {
	c.mu.Lock()
	next := c.bannerIdx + delta
	c.mu.Unlock()
	go c.showBanner(next, delta)
}

func (c *Controller) pushSnapshot() {
	c.mu.Lock()
	settings := c.settings
	online := c.serverOnline
	srvErr := c.serverErr
	lastErr := c.lastErr
	baseCfg := c.baseCfg
	gameCfg := c.gameCfg
	localGame := c.localGame
	health := c.installHealth
	dl := c.dlStatus
	lp := GetLangPack(settings.Language)
	c.mu.Unlock()

	caps := runner.DetectCapabilities()
	isRunning := c.runMgr.IsRunning()
	disk := config.GetDiskSpace(settings.GameDir)

	serverPill := lp.ServerConnected
	if !online {
		serverPill = lp.ServerOffline
	}

	runnerOK := len(caps.Runners) > 0 || settings.RunnerID == "custom"
	runnerPill := "Runner: None"
	if settings.RunnerID == "custom" {
		runnerPill = "Runner: Custom"
	} else if len(caps.Runners) > 0 {
		chosen := caps.Runners[0]
		for _, r := range caps.Runners {
			if r.ID == settings.RunnerID {
				chosen = r
				break
			}
		}
		runnerPill = "Runner: " + chosen.Name
	}

	noticeText := ""
	if baseCfg != nil && baseCfg.NoticePopOpen {
		noticeText = baseCfg.NoticeContent
	}

	localVer := lp.NotInstalled
	incomplete := health.HasPausedMark || (health.Installed && !health.Complete)
	if incomplete {
		localVer = lp.FormatIncomplete(health.MissingFiles)
	} else if localGame != nil && localGame.Version != "" {
		localVer = localGame.Version
	}

	serverVer := "—"
	clientSize := "—"
	needsUpdate := false
	if gameCfg != nil {
		if gameCfg.GameLatestVersion != "" {
			serverVer = gameCfg.GameLatestVersion
		}
		if gameCfg.DecompressionSize != "" {
			clientSize = gameCfg.DecompressionSize
		}
		if !incomplete && localGame != nil && localGame.Version != "" && yostar.CompareVersions(localGame.Version, gameCfg.GameLatestVersion) < 0 {
			needsUpdate = true
		}
	}

	busy := dl.State == "checking" || dl.State == "downloading" || dl.State == "verifying" || dl.State == "installing"
	primaryEnabled := 1
	primaryRunning := 0
	showPause := 0
	var primaryLabel string

	switch {
	case isRunning:
		primaryRunning = 1
		primaryLabel = lp.StopGameCTA
	case busy:
		primaryEnabled = 0
		if dl.State != "installing" {
			showPause = 1
		}
		primaryLabel = lp.WorkingCTA
	case dl.State == "paused" || incomplete:
		primaryLabel = lp.ResumeCTA
	case localGame == nil || localGame.Version == "" || !health.Complete:
		primaryLabel = lp.DownloadInstallCTA
	case needsUpdate:
		primaryLabel = lp.UpdateGameCTA
	default:
		primaryLabel = lp.LaunchCTA
	}

	errText := lastErr
	if errText == "" && srvErr != "" {
		errText = srvErr
	}

	cSrvPill := C.CString(serverPill)
	cRunPill := C.CString(runnerPill)
	cNotice := C.CString(noticeText)
	cLocalVer := C.CString(localVer)
	cServerVer := C.CString(serverVer)
	cSize := C.CString(clientSize)
	cDisk := C.CString(disk.FreeHuman)
	cGameDir := C.CString(settings.GameDir)
	cPrimary := C.CString(primaryLabel)
	cErr := C.CString(errText)
	defer func() {
		C.free(unsafe.Pointer(cSrvPill))
		C.free(unsafe.Pointer(cRunPill))
		C.free(unsafe.Pointer(cNotice))
		C.free(unsafe.Pointer(cLocalVer))
		C.free(unsafe.Pointer(cServerVer))
		C.free(unsafe.Pointer(cSize))
		C.free(unsafe.Pointer(cDisk))
		C.free(unsafe.Pointer(cGameDir))
		C.free(unsafe.Pointer(cPrimary))
		C.free(unsafe.Pointer(cErr))
	}()

	snap := C.UiSnapshot{
		server_online:       boolToInt(online),
		server_pill_text:    cSrvPill,
		runner_pill_text:    cRunPill,
		runner_ok:           boolToInt(runnerOK),
		notice_text:         cNotice,
		local_version:       cLocalVer,
		server_version:      cServerVer,
		client_size:         cSize,
		disk_free:           cDisk,
		game_dir:            cGameDir,
		primary_label:       cPrimary,
		primary_enabled:     C.int(primaryEnabled),
		primary_running:     C.int(primaryRunning),
		show_pause:          C.int(showPause),
		show_runner_warning: boolToInt(!runnerOK),
		error_text:          cErr,
	}
	C.gtk_ui_apply_snapshot(&snap)

	// Sync Waybar tray menu labels (Run/Stop, Show, Quit)
	trayRun := lp.TrayRun
	trayShow := lp.TrayShow
	trayQuit := lp.TrayQuit
	if isRunning {
		trayRun = lp.TrayStop
	}
	cTrayRun := C.CString(trayRun)
	cTrayShow := C.CString(trayShow)
	cTrayQuit := C.CString(trayQuit)
	defer func() {
		C.free(unsafe.Pointer(cTrayRun))
		C.free(unsafe.Pointer(cTrayShow))
		C.free(unsafe.Pointer(cTrayQuit))
	}()
	C.gtk_ui_update_tray_labels(cTrayRun, cTrayShow, cTrayQuit)
}

func (c *Controller) pushProgress(st downloader.Status) {
	// Only show active progress card while task is actively running (not when paused, so RESUME CTA is shown!)
	busy := st.State == "checking" || st.State == "downloading" || st.State == "verifying" || st.State == "installing"
	frac := float64(st.Percent) / 100.0
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}

	cMsg := C.CString(st.Message)
	cPct := C.CString(fmt.Sprintf("%d%%", st.Percent))
	cBytes := C.CString(fmt.Sprintf("%s / %s", st.DownloadedHuman, st.TotalHuman))
	cSpeed := C.CString(st.SpeedHuman)
	cEta := C.CString("ETA " + st.ETA)
	cFiles := C.CString(fmt.Sprintf("%d / %d files", st.FilesDone, st.FilesTotal))
	cCur := C.CString(st.CurrentFile)
	defer func() {
		C.free(unsafe.Pointer(cMsg))
		C.free(unsafe.Pointer(cPct))
		C.free(unsafe.Pointer(cBytes))
		C.free(unsafe.Pointer(cSpeed))
		C.free(unsafe.Pointer(cEta))
		C.free(unsafe.Pointer(cFiles))
		C.free(unsafe.Pointer(cCur))
	}()

	pr := C.UiProgress{
		visible:      boolToInt(busy),
		fraction:     C.double(frac),
		message:      cMsg,
		percent_text: cPct,
		bytes_text:   cBytes,
		speed_text:   cSpeed,
		eta_text:     cEta,
		files_text:   cFiles,
		current_file: cCur,
	}
	C.gtk_ui_apply_progress(&pr)
}

func (c *Controller) pushNews() {
	c.mu.Lock()
	ops := c.opsRes
	activeCat := c.newsCatIdx
	c.mu.Unlock()

	var tabParts []string
	var itemParts []string
	if ops != nil && ops.NewsList.Code == 0 {
		cats := ops.NewsList.Data.News
		if activeCat >= len(cats) {
			activeCat = 0
		}
		for i, cat := range cats {
			act := "0"
			if i == activeCat {
				act = "1"
			}
			tabParts = append(tabParts, sanitizeDelim(cat.TypeLabel)+"\x1f"+act)
		}
		if len(cats) > 0 {
			rows := sortNewsRowsNewestFirst(cats[activeCat].Rows)
			for i, row := range rows {
				if i >= 10 {
					break
				}
				dateStr := formatPublishTime(string(row.PublishTime))
				itemParts = append(itemParts, sanitizeDelim(row.Title)+"\x1f"+sanitizeDelim(dateStr)+"\x1f"+sanitizeDelim(row.Link))
			}
		}
	}

	encoded := strings.Join(tabParts, "\x1d") + "\x1e" + strings.Join(itemParts, "\x1d")
	cEnc := C.CString(encoded)
	defer C.free(unsafe.Pointer(cEnc))
	C.gtk_ui_set_news_json(cEnc)
}

func (c *Controller) pushSocials() {
	c.mu.Lock()
	soc := c.socialRes
	c.mu.Unlock()

	var parts []string
	if soc != nil && soc.SocialMediaResourceOpen {
		for _, item := range soc.SocialMediaResourceList {
			if item.JumpURL != "" {
				parts = append(parts, sanitizeDelim(item.Channel)+"\x1f"+sanitizeDelim(item.JumpURL))
			}
		}
	}
	cEnc := C.CString(strings.Join(parts, "\x1d"))
	defer C.free(unsafe.Pointer(cEnc))
	C.gtk_ui_set_social_json(cEnc)
}

func (c *Controller) pushConsoleLogs(force bool) {
	c.mu.Lock()
	tab := c.consoleTab
	lastTab := c.lastConsoleTab
	lastSeq := c.lastConsoleRunSeq
	lastTxt := c.lastConsoleText
	c.mu.Unlock()

	var lines []string
	var runSeq uint64
	if tab == 1 {
		runSeq = c.runMgr.LogSeq()
		if !force && lastTab == 1 && lastSeq == runSeq {
			return
		}
		lines = c.runMgr.State().Logs
	} else {
		lines = c.dlMgr.Logs()
	}
	text := c.lang().NoLogs
	if len(lines) > 0 {
		text = strings.Join(lines, "\n")
	}
	if !force && lastTab == tab && lastTxt == text {
		if tab == 1 {
			c.mu.Lock()
			c.lastConsoleRunSeq = runSeq
			c.mu.Unlock()
		}
		return
	}
	c.mu.Lock()
	c.lastConsoleTab = tab
	if tab == 1 {
		c.lastConsoleRunSeq = runSeq
	}
	c.lastConsoleText = text
	c.mu.Unlock()

	cTxt := C.CString(text)
	defer C.free(unsafe.Pointer(cTxt))
	C.gtk_ui_set_console_text(cTxt)
}

func (c *Controller) startDownloadOrRepair(repair bool) {
	c.mu.Lock()
	c.lastErr = ""
	c.serverErr = ""
	settings := c.settings
	c.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
	defer cancel()

	gameCfg, err := c.client.GetGameConfig(ctx)
	if err != nil {
		c.setError("Failed to fetch Yostar game config: " + err.Error())
		return
	}
	cdnCfg, err := c.client.GetCDNConfig(ctx)
	if err != nil {
		c.setError("Failed to fetch Yostar CDN config: " + err.Error())
		return
	}
	if err := c.dlMgr.Start(downloader.StartOptions{
		GameDir:     settings.GameDir,
		GameConfig:  gameCfg,
		CDNConfig:   cdnCfg,
		Repair:      repair,
		Concurrency: settings.MaxConcurrency,
	}); err != nil {
		c.setError(err.Error())
	}
}

func (c *Controller) setError(msg string) {
	c.mu.Lock()
	c.lastErr = msg
	c.mu.Unlock()
	cMsg := C.CString(msg)
	defer C.free(unsafe.Pointer(cMsg))
	C.gtk_ui_show_toast_error(cMsg)
}

func sanitizeDelim(s string) string {
	s = strings.ReplaceAll(s, "\x1d", " ")
	s = strings.ReplaceAll(s, "\x1e", " ")
	s = strings.ReplaceAll(s, "\x1f", " ")
	return s
}

func parsePublishTimeUnix(raw string) int64 {
	raw = strings.Trim(strings.TrimSpace(raw), `"`)
	if raw == "" || raw == "null" {
		return 0
	}
	if len(raw) >= 10 && raw[4] == '-' && raw[7] == '-' {
		if t, err := time.Parse("2006-01-02", raw[:10]); err == nil {
			return t.UnixMilli()
		}
	}
	var ms int64
	if _, err := fmt.Sscanf(raw, "%d", &ms); err == nil {
		if ms > 1e11 {
			return ms
		}
		if ms > 1e8 {
			return ms * 1000
		}
	}
	return 0
}

func sortNewsRowsNewestFirst(rows []yostar.NewsRow) []yostar.NewsRow {
	out := make([]yostar.NewsRow, len(rows))
	copy(out, rows)
	sort.SliceStable(out, func(i, j int) bool {
		return parsePublishTimeUnix(string(out[i].PublishTime)) > parsePublishTimeUnix(string(out[j].PublishTime))
	})
	return out
}

func formatPublishTime(raw string) string {
	raw = strings.Trim(strings.TrimSpace(raw), `"`)
	if raw == "" || raw == "null" {
		return ""
	}
	if len(raw) >= 10 && raw[4] == '-' && raw[7] == '-' {
		return strings.ReplaceAll(raw[:10], "-", "/")
	}
	var ms int64
	if _, err := fmt.Sscanf(raw, "%d", &ms); err == nil && ms > 1e11 {
		return time.UnixMilli(ms).Format("2006/01/02")
	}
	return raw
}

func boolToInt(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// === C -> GO EXPORTED CALLBACKS ===

//export goOnAppReady
func goOnAppReady() {
	if activeCtrl == nil {
		return
	}
	if len(assets.ClientIconPNG) > 0 {
		C.gtk_ui_set_client_icon_bytes((*C.uchar)(unsafe.Pointer(&assets.ClientIconPNG[0])), C.int(len(assets.ClientIconPNG)))
	} else if len(assets.IconPNG) > 0 {
		C.gtk_ui_set_client_icon_bytes((*C.uchar)(unsafe.Pointer(&assets.IconPNG[0])), C.int(len(assets.IconPNG)))
	}
	a24, _, _ := decodeIconToARGB(assets.IconPNG, 24)
	a32, _, _ := decodeIconToARGB(assets.IconPNG, 32)
	a64, _, _ := decodeIconToARGB(assets.IconPNG, 64)
	var p24, p32, p64 *C.uchar
	if len(a24) == 24*24*4 {
		p24 = (*C.uchar)(unsafe.Pointer(&a24[0]))
	}
	if len(a32) == 32*32*4 {
		p32 = (*C.uchar)(unsafe.Pointer(&a32[0]))
	}
	if len(a64) == 64*64*4 {
		p64 = (*C.uchar)(unsafe.Pointer(&a64[0]))
	}
	iconName := ""
	iconThemeDir := ""
	if d := userTrayIconThemeDir(); d != "" {
		if st, err := os.Stat(filepath.Join(d, appIconName+".png")); err == nil && !st.IsDir() {
			iconName = appIconName
			iconThemeDir = d
		}
	}
	cIconName := C.CString(iconName)
	cIconTheme := C.CString(iconThemeDir)
	defer C.free(unsafe.Pointer(cIconName))
	defer C.free(unsafe.Pointer(cIconTheme))
	C.gtk_ui_init_tray(cIconName, cIconTheme, p24, p32, p64)
	activeCtrl.pushLangLabels()
	activeCtrl.mu.Lock()
	targetCh := updater.NormalizeChannel(activeCtrl.settings.UpdateChannel)
	activeCtrl.mu.Unlock()
	activeCtrl.dlMgr.LogExternal(fmt.Sprintf("[Client] Archknights v%s (%s build, update channel: %s)", updater.AppVersion, updater.AppChannel, targetCh))
	activeCtrl.startBackgroundLoops()
	go activeCtrl.refreshAll()

	activeCtrl.mu.Lock()
	chosen := activeCtrl.settings.LanguageChosen
	activeCtrl.mu.Unlock()
	if !chosen {
		C.gtk_ui_open_language_picker()
	}
	if os.Getenv("ARKNIGHTS_LAUNCHER_UPDATED") == "1" {
		_ = os.Unsetenv("ARKNIGHTS_LAUNCHER_UPDATED")
		lp := activeCtrl.lang()
		activeCtrl.showNotice(lp.ClientUpdatedNow, "")
		sendDesktopNotification("Archknights", lp.ClientUpdatedNow)
	}
}

//export goOnTrayLog
func goOnTrayLog(msg *C.char) {
	c := activeCtrl
	if c == nil || msg == nil {
		return
	}
	c.dlMgr.LogExternal("[Tray] " + C.GoString(msg))
}

//export goOnTrayRun
func goOnTrayRun() {
	c := activeCtrl
	if c == nil {
		return
	}
	go func() {
		if c.runMgr.IsRunning() {
			if err := c.runMgr.Stop(); err != nil {
				c.setError(err.Error())
			}
			c.pushSnapshot()
			return
		}
		c.mu.Lock()
		settings := c.settings
		localGame := c.localGame
		c.mu.Unlock()

		health := config.CheckInstallHealth(settings.GameDir)
		if !health.Complete || localGame == nil || localGame.Name == "" {
			// Not installed or needs update/resume -> bring launcher window to front!
			C.gtk_ui_show_window()
			goOnPrimaryClick()
			return
		}
		if err := c.runMgr.Launch(settings, settings.GameDir, localGame.Name, localGame.Params); err != nil {
			C.gtk_ui_show_window()
			c.setError(err.Error())
		}
		c.pushSnapshot()
	}()
}

//export goOnTrayQuit
func goOnTrayQuit() {
	c := activeCtrl
	if c != nil {
		c.dlMgr.Pause()
	}
	C.gtk_ui_quit()
}

//export goOnPrimaryClick
func goOnPrimaryClick() {
	c := activeCtrl
	if c == nil {
		return
	}
	go func() {
		if c.runMgr.IsRunning() {
			if err := c.runMgr.Stop(); err != nil {
				c.setError(err.Error())
			}
			c.pushSnapshot()
			return
		}
		c.mu.Lock()
		settings := c.settings
		localGame := c.localGame
		gameCfg := c.gameCfg
		dlState := c.dlStatus.State
		c.mu.Unlock()

		health := config.CheckInstallHealth(settings.GameDir)
		c.mu.Lock()
		c.installHealth = health
		c.mu.Unlock()

		needsUpdate := health.Complete && localGame != nil && gameCfg != nil && yostar.CompareVersions(localGame.Version, gameCfg.GameLatestVersion) < 0
		if dlState == "paused" || !health.Complete || localGame == nil || localGame.Version == "" || needsUpdate {
			c.startDownloadOrRepair(false)
			return
		}
		if err := c.runMgr.Launch(settings, settings.GameDir, localGame.Name, localGame.Params); err != nil {
			c.setError(err.Error())
		}
		c.pushSnapshot()
	}()
}

//export goOnPauseClick
func goOnPauseClick() {
	if activeCtrl != nil {
		go activeCtrl.dlMgr.Pause()
	}
}

//export goOnRefreshClick
func goOnRefreshClick() {
	c := activeCtrl
	if c == nil {
		return
	}
	go func() {
		lp := c.lang()
		c.showNotice(lp.CheckingUpdates, "")
		c.refreshAll()

		if avail, modUnix := c.detectClientUpdateAvailable(); avail {
			c.mu.Lock()
			c.lastNotifiedUpdAt = modUnix
			c.mu.Unlock()
			c.showNotice(lp.ClientUpdateReady, lp.UpdateRestartBtn)
			sendDesktopNotification("Archknights", lp.ClientUpdateReady)
			return
		}
		if rel := c.checkRemoteClientUpdate(true); rel != nil {
			return
		}

		c.mu.Lock()
		online := c.serverOnline
		localGame := c.localGame
		gameCfg := c.gameCfg
		c.mu.Unlock()

		if !online || gameCfg == nil {
			c.setError(lp.UpdateCheckFailed)
			return
		}
		if localGame != nil && localGame.Version != "" && yostar.CompareVersions(localGame.Version, gameCfg.GameLatestVersion) < 0 {
			c.showNotice(fmt.Sprintf(lp.GameUpdateReadyFmt, localGame.Version, gameCfg.GameLatestVersion), "")
			return
		}
		ver := gameCfg.GameLatestVersion
		if localGame != nil && localGame.Version != "" {
			ver = localGame.Version
		}
		c.showNotice(fmt.Sprintf(lp.UpToDateFmt, ver), "")
	}()
}

//export goOnRepairClick
func goOnRepairClick() {
	if activeCtrl != nil {
		go activeCtrl.startDownloadOrRepair(true)
	}
}

//export goOnUninstallConfirm
func goOnUninstallConfirm() {
	c := activeCtrl
	if c == nil {
		return
	}
	go func() {
		if c.runMgr.IsRunning() {
			c.setError(c.lang().StopBeforeUninst)
			return
		}
		c.mu.Lock()
		gameDir := c.settings.GameDir
		c.mu.Unlock()
		if _, err := downloader.UninstallGame(gameDir); err != nil {
			c.setError(err.Error())
			return
		}
		c.refreshAll()
	}()
}

//export goOnSelectLanguage
func goOnSelectLanguage(langCode *C.char) {
	c := activeCtrl
	if c == nil {
		return
	}
	code := strings.TrimSpace(C.GoString(langCode))
	if code == "" {
		code = "en"
	}
	c.mu.Lock()
	c.settings.Language = code
	c.settings.LanguageChosen = true
	next := c.settings
	c.mu.Unlock()

	_ = config.SaveSettings(next)
	c.pushLangLabels()
	c.pushSnapshot()
	c.pushNews()
}

//export goOnRestartToUpdate
func goOnRestartToUpdate() {
	c := activeCtrl
	if c == nil {
		return
	}
	go func() {
		c.dlMgr.Pause()
		exePath := c.startExePath
		if exePath == "" {
			if p, err := os.Executable(); err == nil {
				exePath = strings.TrimSuffix(p, " (deleted)")
			}
		}
		if exePath == "" {
			return
		}

		c.mu.Lock()
		rel := c.pendingRelease
		proxy := c.settings.ProxyURL
		c.mu.Unlock()

		if rel != nil {
			lp := c.lang()
			msg := fmt.Sprintf(lp.ClientDownloading, rel.TagName)
			c.dlMgr.LogExternal("[Client] " + msg)
			c.showNotice(msg, "")
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			err := updater.DownloadAndInstall(ctx, rel, exePath, proxy)
			cancel()
			if err != nil {
				errMsg := fmt.Sprintf(lp.ClientUpdateFailFmt, err.Error())
				c.dlMgr.LogExternal("[Client] " + errMsg)
				c.setError(errMsg)
				return
			}
		}

		cmd := exec.Command(exePath, os.Args[1:]...)
		cmd.Env = append(os.Environ(), "ARKNIGHTS_LAUNCHER_REEXEC=1", "ARKNIGHTS_LAUNCHER_UPDATED=1")
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		_ = cmd.Start()
		C.gtk_ui_quit()
	}()
}

//export goOnOpenSettings
func goOnOpenSettings() {
	c := activeCtrl
	if c == nil {
		return
	}
	c.mu.Lock()
	s := c.settings
	c.mu.Unlock()

	caps := runner.DetectCapabilities()
	rParts := []string{"auto\x1fAuto-detect (UMU / Proton / Wine)"}
	for _, r := range caps.Runners {
		rParts = append(rParts, sanitizeDelim(r.ID)+"\x1f"+sanitizeDelim(r.Name))
	}
	rParts = append(rParts, "custom\x1fCustom Runner Command...")

	var envLines []string
	for k, v := range s.ExtraEnv {
		envLines = append(envLines, k+"="+v)
	}

	cDir := C.CString(s.GameDir)
	cRun := C.CString(s.RunnerID)
	cCust := C.CString(s.CustomRunnerCmd)
	cPref := C.CString(s.WinePrefix)
	cWinFix := C.CString(s.WindowFixMode)
	cWinRes := C.CString(s.WindowResolution)
	cProxy := C.CString(s.ProxyURL)
	cEnv := C.CString(strings.Join(envLines, "\n"))
	cRunners := C.CString(strings.Join(rParts, "\x1d"))
	defer func() {
		C.free(unsafe.Pointer(cDir))
		C.free(unsafe.Pointer(cRun))
		C.free(unsafe.Pointer(cCust))
		C.free(unsafe.Pointer(cPref))
		C.free(unsafe.Pointer(cWinFix))
		C.free(unsafe.Pointer(cWinRes))
		C.free(unsafe.Pointer(cProxy))
		C.free(unsafe.Pointer(cEnv))
		C.free(unsafe.Pointer(cRunners))
	}()

	d := C.UiSettingsData{
		game_dir:          cDir,
		runner_id:         cRun,
		custom_runner_cmd: cCust,
		wine_prefix:       cPref,
		use_gamemode:      boolToInt(s.UseGameMode),
		use_mangohud:      boolToInt(s.UseMangoHud),
		window_fix_mode:   cWinFix,
		window_resolution: cWinRes,
		gamescope_fs:        boolToInt(s.UseWayland),
		perf_preset:         boolToInt(s.PerfPreset),
		update_experimental: boolToInt(updater.NormalizeChannel(s.UpdateChannel) == updater.ChannelExperimental),
		max_concurrency:     C.int(s.MaxConcurrency),
		proxy_url:         cProxy,
		extra_env_text:    cEnv,
		runners_json:      cRunners,
	}
	C.gtk_ui_open_settings_dialog(&d)
}

//export goOnSaveSettings
func goOnSaveSettings(
	gameDir *C.char,
	runnerID *C.char,
	customCmd *C.char,
	winePrefix *C.char,
	useGameMode C.int,
	useMangoHud C.int,
	windowFixMode *C.char,
	windowResolution *C.char,
	gamescopeFS C.int,
	perfPreset C.int,
	updateExperimental C.int,
	maxConcurrency C.int,
	proxyURL *C.char,
	extraEnvText *C.char,
) {
	c := activeCtrl
	if c == nil {
		return
	}
	extraEnv := map[string]string{}
	for _, line := range strings.Split(C.GoString(extraEnvText), "\n") {
		if idx := strings.Index(line, "="); idx > 0 {
			k := strings.TrimSpace(line[:idx])
			v := strings.TrimSpace(line[idx+1:])
			if k != "" {
				extraEnv[k] = v
			}
		}
	}

	c.mu.Lock()
	next := c.settings
	prevChannel := updater.NormalizeChannel(next.UpdateChannel)
	next.GameDir = config.NormalizeGameDir(C.GoString(gameDir))
	next.RunnerID = C.GoString(runnerID)
	next.CustomRunnerCmd = strings.TrimSpace(C.GoString(customCmd))
	next.WinePrefix = config.NormalizeDirPath(C.GoString(winePrefix))
	if next.WinePrefix == "" {
		next.WinePrefix = config.DefaultSettings().WinePrefix
	}
	next.UseGameMode = useGameMode != 0
	next.UseMangoHud = useMangoHud != 0
	next.WindowFixMode = strings.TrimSpace(C.GoString(windowFixMode))
	if next.WindowFixMode != "virtual_desktop" {
		next.WindowFixMode = "off"
	}
	next.WindowResolution = strings.TrimSpace(C.GoString(windowResolution))
	if next.WindowResolution == "" {
		next.WindowResolution = "1920x1080"
	}
	next.UseWayland = gamescopeFS != 0
	next.PerfPreset = perfPreset != 0
	if updateExperimental != 0 {
		next.UpdateChannel = updater.ChannelExperimental
	} else {
		next.UpdateChannel = updater.ChannelStable
	}
	channelChanged := next.UpdateChannel != prevChannel
	if channelChanged {
		c.lastNotifiedTag = ""
		c.pendingRelease = nil
	}
	next.MaxConcurrency = int(maxConcurrency)
	if next.MaxConcurrency <= 0 || next.MaxConcurrency > 16 {
		next.MaxConcurrency = 8
	}
	next.ProxyURL = strings.TrimSpace(C.GoString(proxyURL))
	next.ExtraEnv = extraEnv
	c.settings = next
	c.client.SetProxy(next.ProxyURL)
	c.mu.Unlock()

	if err := config.SaveSettings(next); err != nil {
		c.setError(c.lang().SaveSettingsErr + err.Error())
		return
	}
	go c.refreshAll()
	if channelChanged {
		go c.checkRemoteClientUpdate(true)
	}
}

//export goOnQuickChangeGameDir
func goOnQuickChangeGameDir(newDir *C.char) {
	c := activeCtrl
	if c == nil {
		return
	}
	chosen := config.NormalizeGameDir(C.GoString(newDir))
	if chosen == "" {
		return
	}
	c.mu.Lock()
	next := c.settings
	next.GameDir = chosen
	c.settings = next
	c.mu.Unlock()

	if err := config.SaveSettings(next); err != nil {
		c.setError(c.lang().SaveFolderErr + err.Error())
		return
	}
	go c.refreshAll()
}

//export goOnOpenGameFolder
func goOnOpenGameFolder() {
	c := activeCtrl
	if c == nil {
		return
	}
	c.mu.Lock()
	dir := c.settings.GameDir
	c.mu.Unlock()
	if dir == "" {
		return
	}
	_ = os.MkdirAll(dir, 0o755)
	if _, err := exec.LookPath("xdg-open"); err == nil {
		_ = exec.Command("xdg-open", dir).Start()
	}
}

//export goOnOpenLogsFolder
func goOnOpenLogsFolder() {
	dir := config.LogsDirPath()
	_ = os.MkdirAll(dir, 0o755)
	if _, err := exec.LookPath("xdg-open"); err == nil {
		_ = exec.Command("xdg-open", dir).Start()
	}
}

//export goOnSaveLogToFile
func goOnSaveLogToFile(filePath *C.char, tab C.int) {
	c := activeCtrl
	if c == nil {
		return
	}
	dest := strings.TrimSpace(C.GoString(filePath))
	if dest == "" {
		return
	}
	var lines []string
	if int(tab) == 1 {
		lines = c.runMgr.State().Logs
	} else {
		lines = c.dlMgr.Logs()
	}
	content := strings.Join(lines, "\n") + "\n"
	if err := os.WriteFile(dest, []byte(content), 0o644); err != nil {
		c.setError("Failed to save log file: " + err.Error())
	}
}

//export goOnOpenConsole
func goOnOpenConsole(tab C.int) {
	c := activeCtrl
	if c == nil {
		return
	}
	c.mu.Lock()
	c.consoleTab = int(tab)
	c.mu.Unlock()
	c.pushConsoleLogs(true)
}

//export goOnOpenURL
func goOnOpenURL(urlStr *C.char) {
	u := strings.TrimSpace(C.GoString(urlStr))
	if u == "" {
		return
	}
	if _, err := exec.LookPath("xdg-open"); err == nil {
		_ = exec.Command("xdg-open", u).Start()
	}
}

//export goOnBannerNav
func goOnBannerNav(delta C.int) {
	if activeCtrl != nil {
		activeCtrl.navigateBanner(int(delta))
	}
}

//export goOnNewsTabSelect
func goOnNewsTabSelect(idx C.int) {
	c := activeCtrl
	if c == nil {
		return
	}
	c.mu.Lock()
	c.newsCatIdx = int(idx)
	c.mu.Unlock()
	c.pushNews()
}

//export goOnWindowShown
func goOnWindowShown() {
	c := activeCtrl
	if c == nil {
		return
	}
	c.mu.Lock()
	last := c.lastRefreshAt
	c.mu.Unlock()
	if !c.runMgr.IsRunning() && time.Since(last) >= 5*time.Minute {
		go c.refreshAll()
	}
}
