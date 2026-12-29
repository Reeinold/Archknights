package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"arknights-linux-launcher/internal/config"
	"arknights-linux-launcher/internal/desktop"
	"arknights-linux-launcher/internal/downloader"
	"arknights-linux-launcher/internal/runner"
	"arknights-linux-launcher/internal/yostar"
	"arknights-linux-launcher/web"
)

type Server struct {
	mu       sync.RWMutex
	settings config.LauncherSettings
	client   *yostar.Client
	dlMgr    *downloader.Manager
	runMgr   *runner.Manager
}

func NewServer(initialSettings config.LauncherSettings) *Server {
	client := yostar.NewClient()
	client.SetProxy(initialSettings.ProxyURL)
	return &Server{
		settings: initialSettings,
		client:   client,
		dlMgr:    downloader.NewManager(client),
		runMgr:   runner.NewManager(),
	}
}

func (s *Server) getSettings() config.LauncherSettings {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.settings
}

func (s *Server) routes() http.Handler {
	mux := http.NewServeMux()

	staticSub, err := fs.Sub(web.StaticFS, "static")
	if err != nil {
		log.Fatalf("embed static fs: %v", err)
	}
	fileServer := http.FileServer(http.FS(staticSub))

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		data, err := fs.ReadFile(staticSub, "index.html")
		if err != nil {
			http.Error(w, "index.html missing", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write(data)
	})
	mux.Handle("/static/", http.StripPrefix("/static/", fileServer))

	mux.HandleFunc("/api/bootstrap", s.handleBootstrap)
	mux.HandleFunc("/api/settings", s.handleSettings)
	mux.HandleFunc("/api/download/start", s.handleDownloadStart)
	mux.HandleFunc("/api/download/pause", s.handleDownloadPause)
	mux.HandleFunc("/api/events", s.handleEvents)
	mux.HandleFunc("/api/game/launch", s.handleGameLaunch)
	mux.HandleFunc("/api/game/stop", s.handleGameStop)
	mux.HandleFunc("/api/game/uninstall", s.handleGameUninstall)
	mux.HandleFunc("/api/runner/state", s.handleRunnerState)
	mux.HandleFunc("/api/logs", s.handleLogs)

	return localOriginGuard(mux)
}

func isAllowedLocalOrigin(origin, reqHost string) bool {
	if strings.TrimSpace(origin) == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	origHost := strings.ToLower(u.Hostname())
	if origHost == "127.0.0.1" || origHost == "localhost" || origHost == "::1" {
		return true
	}
	if reqHost != "" {
		h := reqHost
		if parsedHost, _, splitErr := net.SplitHostPort(reqHost); splitErr == nil {
			h = parsedHost
		}
		if origHost == strings.ToLower(h) {
			return true
		}
	}
	return false
}

// localOriginGuard blocks cross-origin browser CSRF against local --web API endpoints
// (e.g. POST /api/settings setting CustomRunnerCmd) while allowing same-origin UI and CLI calls.
func localOriginGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			if !isAllowedLocalOrigin(r.Header.Get("Origin"), r.Host) {
				writeJSON(w, http.StatusForbidden, map[string]string{"error": "cross-origin request blocked"})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "GET only"})
		return
	}

	settings := s.getSettings()
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	var (
		wg          sync.WaitGroup
		baseCfg     *yostar.BaseConfig
		gameCfg     *yostar.GameConfig
		opsRes      *yostar.OperationsResource
		socialRes   *yostar.SocialMediaResource
		gameErr     error
		serverError string
	)

	wg.Add(4)
	go func() {
		defer wg.Done()
		baseCfg, _ = s.client.GetBaseConfig(ctx)
	}()
	go func() {
		defer wg.Done()
		gameCfg, gameErr = s.client.GetGameConfig(ctx)
	}()
	go func() {
		defer wg.Done()
		opsRes, _ = s.client.GetOperationsResource(ctx)
	}()
	go func() {
		defer wg.Done()
		socialRes, _ = s.client.GetSocialMediaResource(ctx)
	}()
	wg.Wait()

	serverOnline := gameErr == nil && gameCfg != nil
	if gameErr != nil {
		serverError = gameErr.Error()
	}

	localGame, _ := config.ReadLocalGameConfig(settings.GameDir)
	needsUpdate := false
	if localGame != nil && gameCfg != nil && gameCfg.GameLatestVersion != "" {
		if yostar.CompareVersions(localGame.Version, gameCfg.GameLatestVersion) < 0 {
			needsUpdate = true
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"server_online":   serverOnline,
		"server_error":    serverError,
		"settings":        settings,
		"capabilities":    runner.DetectCapabilities(),
		"disk_space":      config.GetDiskSpace(settings.GameDir),
		"base_config":     baseCfg,
		"game_config":     gameCfg,
		"operations":      opsRes,
		"social":          socialRes,
		"local_game":      localGame,
		"needs_update":    needsUpdate,
		"download_status": s.dlMgr.Status(),
		"runner_state":    s.runMgr.State(),
	})
}

func (s *Server) handleSettings(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var next config.LauncherSettings
	if err := json.NewDecoder(r.Body).Decode(&next); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid JSON: " + err.Error()})
		return
	}
	next.GameDir = config.NormalizeGameDir(next.GameDir)
	next.WinePrefix = config.NormalizeDirPath(next.WinePrefix)
	if next.MaxConcurrency <= 0 || next.MaxConcurrency > 16 {
		next.MaxConcurrency = 8
	}
	if next.ExtraEnv == nil {
		next.ExtraEnv = map[string]string{}
	}
	if err := config.SaveSettings(next); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	s.settings = next
	s.client.SetProxy(next.ProxyURL)
	s.mu.Unlock()

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "settings": next})
}

func (s *Server) handleDownloadStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	var req struct {
		Repair bool `json:"repair"`
	}
	_ = json.NewDecoder(r.Body).Decode(&req)

	settings := s.getSettings()
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	gameCfg, err := s.client.GetGameConfig(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Failed to fetch Yostar game config: " + err.Error()})
		return
	}
	cdnCfg, err := s.client.GetCDNConfig(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Failed to fetch Yostar CDN config: " + err.Error()})
		return
	}

	err = s.dlMgr.Start(downloader.StartOptions{
		GameDir:     settings.GameDir,
		GameConfig:  gameCfg,
		CDNConfig:   cdnCfg,
		Repair:      req.Repair,
		Concurrency: settings.MaxConcurrency,
	})
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDownloadPause(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	s.dlMgr.Pause()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	ch := s.dlMgr.Subscribe()
	defer s.dlMgr.Unsubscribe(ch)

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case st, ok := <-ch:
			if !ok {
				return
			}
			fmt.Fprintf(w, "data: %s\n\n", downloader.MarshalStatusJSON(st))
			flusher.Flush()
		case <-keepalive.C:
			fmt.Fprint(w, ": ping\n\n")
			flusher.Flush()
		}
	}
}

func (s *Server) handleGameLaunch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	settings := s.getSettings()
	localGame, err := config.ReadLocalGameConfig(settings.GameDir)
	if err != nil || localGame.Name == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Game is not installed in " + settings.GameDir})
		return
	}

	if err := s.runMgr.Launch(settings, settings.GameDir, localGame.Name, localGame.Params); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "runner": s.runMgr.State()})
}

func (s *Server) handleGameStop(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	if err := s.runMgr.Stop(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleGameUninstall(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "POST only"})
		return
	}
	if s.runMgr.IsRunning() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Stop the game before uninstalling"})
		return
	}
	settings := s.getSettings()
	removed, err := downloader.UninstallGame(settings.GameDir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "removed_files": removed})
}

func (s *Server) handleRunnerState(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.runMgr.State())
}

func (s *Server) handleLogs(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"downloader_logs": s.dlMgr.Logs(),
		"runner_logs":     s.runMgr.State().Logs,
	})
}

func openBrowser(url string) {
	if _, err := exec.LookPath("xdg-open"); err == nil {
		_ = exec.Command("xdg-open", url).Start()
	}
}

// syncInstalledBinary checks whether sourcePath is newer than exePath and atomically
// replaces exePath with sourcePath. Returns true if exePath was updated.
func syncInstalledBinary(exePath, sourcePath string, minBytes int64) (bool, error) {
	srcInfo, err := os.Stat(sourcePath)
	if err != nil || srcInfo.IsDir() || srcInfo.Size() < minBytes {
		return false, err
	}
	dstInfo, err := os.Stat(exePath)
	if err != nil {
		return false, err
	}
	if !srcInfo.ModTime().After(dstInfo.ModTime().Add(2 * time.Second)) {
		return false, nil
	}

	in, err := os.Open(sourcePath)
	if err != nil {
		return false, err
	}
	defer in.Close()

	tmpPath := exePath + ".update.tmp"
	out, err := os.OpenFile(tmpPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return false, err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		_ = os.Remove(tmpPath)
		return false, err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return false, err
	}
	if err := os.Rename(tmpPath, exePath); err != nil {
		_ = os.Remove(tmpPath)
		return false, err
	}
	return true, nil
}

func maybeAutoUpdateClient() {
	if os.Getenv("ARKNIGHTS_LAUNCHER_REEXEC") == "1" {
		return
	}
	sourceBin := strings.TrimSpace(os.Getenv("ARKNIGHTS_DEV_SYNC_BIN"))
	if sourceBin == "" {
		return
	}
	exePath, err := os.Executable()
	if err != nil {
		return
	}
	if resolved, err := filepath.EvalSymlinks(exePath); err == nil {
		exePath = resolved
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	installedBin := filepath.Join(home, ".local", "bin", "arknights-linux-launcher")
	if exePath != installedBin {
		return
	}
	updated, err := syncInstalledBinary(exePath, sourceBin, 1024*1024)
	if err != nil || !updated {
		return
	}
	log.Printf("Updated client binary from %s; relaunching...", sourceBin)
	_ = syscall.Exec(exePath, os.Args, append(os.Environ(), "ARKNIGHTS_LAUNCHER_REEXEC=1", "ARKNIGHTS_LAUNCHER_UPDATED=1"))
}

func main() {
	maybeAutoUpdateClient()
	webMode := flag.Bool("web", false, "Run in local web-server mode instead of the native GTK4 desktop client")
	host := flag.String("host", "127.0.0.1", "Host address to bind (used with --web)")
	port := flag.Int("port", 8765, "HTTP port for the web launcher UI (used with --web)")
	autoOpen := flag.Bool("open", true, "Automatically open browser in --web mode")
	gameDirFlag := flag.String("game-dir", "", "Override game install directory")
	flag.Parse()

	settings := config.LoadSettings()
	if strings.TrimSpace(*gameDirFlag) != "" {
		settings.GameDir = config.NormalizeGameDir(*gameDirFlag)
	}

	srv := NewServer(settings)

	if !*webMode {
		log.Printf("Launching Arknights EN Native Linux Desktop Client (GTK4)...")
		log.Printf("Game directory: %s", settings.GameDir)
		code := desktop.Run(settings, srv.client, srv.dlMgr, srv.runMgr)
		if code != 0 {
			log.Fatalf("desktop client exited with code %d", code)
		}
		return
	}

	addr := fmt.Sprintf("%s:%d", *host, *port)
	uiURL := fmt.Sprintf("http://%s", addr)

	log.Printf("Arknights EN Linux Web Launcher listening on %s", uiURL)
	log.Printf("Game directory: %s", settings.GameDir)

	if *autoOpen {
		go func() {
			time.Sleep(400 * time.Millisecond)
			openBrowser(uiURL)
		}()
	}

	httpServer := &http.Server{
		Addr:              addr,
		Handler:           srv.routes(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	if err := httpServer.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
