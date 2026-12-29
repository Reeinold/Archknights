package downloader

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"arknights-linux-launcher/internal/config"
	"arknights-linux-launcher/internal/hashutil"
	"arknights-linux-launcher/internal/yostar"
)

type Status struct {
	State           string `json:"state"` // idle, checking, downloading, verifying, installing, paused, done, error
	Mode            string `json:"mode"`  // install, update, repair
	Version         string `json:"version"`
	Percent         int    `json:"percent"`
	DownloadedBytes int64  `json:"downloaded_bytes"`
	TotalBytes      int64  `json:"total_bytes"`
	DownloadedHuman string `json:"downloaded_human"`
	TotalHuman      string `json:"total_human"`
	SpeedBPS        int64  `json:"speed_bps"`
	SpeedHuman      string `json:"speed_human"`
	ETA             string `json:"eta"`
	FilesDone       int    `json:"files_done"`
	FilesTotal      int    `json:"files_total"`
	CurrentFile     string `json:"current_file"`
	Message         string `json:"message"`
	Error           string `json:"error,omitempty"`
}

type StartOptions struct {
	GameDir     string
	GameConfig  *yostar.GameConfig
	CDNConfig   *yostar.CDNConfig
	Repair      bool
	Concurrency int
}

type Manager struct {
	client *yostar.Client

	mu          sync.Mutex
	status      Status
	cancel      context.CancelFunc
	active      bool
	paused      bool
	activeDir   string
	subscribers map[chan Status]struct{}
	logs        []string
}

func NewManager(client *yostar.Client) *Manager {
	return &Manager{
		client:      client,
		status:      Status{State: "idle"},
		subscribers: map[chan Status]struct{}{},
		logs:        []string{},
	}
}

func (m *Manager) Status() Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.status
}

func (m *Manager) Logs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]string, len(m.logs))
	copy(out, m.logs)
	return out
}

func (m *Manager) LogExternal(msg string) {
	m.addLog(msg)
}

func (m *Manager) addLog(msg string) {
	line := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), msg)
	m.mu.Lock()
	m.logs = append(m.logs, line)
	if len(m.logs) > 250 {
		m.logs = m.logs[len(m.logs)-250:]
	}
	m.mu.Unlock()

	logsDir := config.LogsDirPath()
	if os.MkdirAll(logsDir, 0o755) == nil {
		logPath := filepath.Join(logsDir, fmt.Sprintf("launcher-%s.log", time.Now().Format("2006-01-02")))
		if f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
			_, _ = fmt.Fprintln(f, line)
			_ = f.Close()
		}
	}
}

func (m *Manager) Subscribe() chan Status {
	ch := make(chan Status, 16)
	m.mu.Lock()
	m.subscribers[ch] = struct{}{}
	st := m.status
	m.mu.Unlock()
	select {
	case ch <- st:
	default:
	}
	return ch
}

func (m *Manager) Unsubscribe(ch chan Status) {
	m.mu.Lock()
	delete(m.subscribers, ch)
	m.mu.Unlock()
	close(ch)
}

func (m *Manager) updateStatus(fn func(*Status)) {
	m.mu.Lock()
	fn(&m.status)
	m.status.DownloadedHuman = config.FormatBytes(m.status.DownloadedBytes)
	m.status.TotalHuman = config.FormatBytes(m.status.TotalBytes)
	m.status.SpeedHuman = config.FormatBytes(m.status.SpeedBPS) + "/s"
	st := m.status
	subs := make([]chan Status, 0, len(m.subscribers))
	for ch := range m.subscribers {
		subs = append(subs, ch)
	}
	m.mu.Unlock()

	for _, ch := range subs {
		select {
		case ch <- st:
		default:
			// drop stale frame if subscriber is slow
		}
	}
}

func (m *Manager) Start(opts StartOptions) error {
	m.mu.Lock()
	if m.active {
		m.mu.Unlock()
		return fmt.Errorf("download/repair task already running")
	}
	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.active = true
	m.paused = false
	m.activeDir = opts.GameDir
	m.status = Status{
		State:   "checking",
		Version: opts.GameConfig.GameLatestVersion,
		Message: "Initializing task...",
	}
	m.mu.Unlock()

	if opts.Concurrency <= 0 || opts.Concurrency > 16 {
		opts.Concurrency = 8
	}

	go func() {
		defer func() {
			m.mu.Lock()
			m.active = false
			m.cancel = nil
			m.mu.Unlock()
		}()
		m.runTask(ctx, opts)
	}()
	return nil
}

func (m *Manager) Pause() {
	m.mu.Lock()
	cancel := m.cancel
	active := m.active
	dir := m.activeDir
	if active {
		m.paused = true
	}
	m.mu.Unlock()
	if active && cancel != nil {
		if dir != "" {
			_ = os.WriteFile(filepath.Join(dir, config.PausedMarkerName), []byte(`{"paused":true}`), 0o644)
		}
		m.addLog("Download paused by user (partial .tmp files preserved for resume).")
		cancel()
		m.updateStatus(func(s *Status) {
			s.State = "paused"
			s.SpeedBPS = 0
			s.ETA = "--"
			s.Message = "Paused"
		})
	}
}

func (m *Manager) isPaused(ctx context.Context) bool {
	if ctx.Err() != nil {
		return true
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.paused
}

func (m *Manager) runTask(ctx context.Context, opts StartOptions) {
	mode := "update"
	if opts.Repair {
		mode = "repair"
	} else if _, err := config.ReadLocalGameConfig(opts.GameDir); err != nil {
		mode = "install"
	}

	m.updateStatus(func(s *Status) {
		*s = Status{
			State:   "checking",
			Mode:    mode,
			Version: opts.GameConfig.GameLatestVersion,
			Message: "Fetching latest official manifest...",
		}
	})
	m.addLog(fmt.Sprintf("Starting %s task for version %s -> %s", mode, opts.GameConfig.GameLatestVersion, opts.GameDir))

	if err := os.MkdirAll(opts.GameDir, 0o755); err != nil {
		m.fail("Cannot create game directory: " + err.Error())
		return
	}

	// Fetch latest remote manifest
	remoteManifest, manifestURL, err := m.client.FetchManifest(ctx, opts.GameConfig.GameLatestVersion, opts.GameConfig.GameLatestFilePath)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		m.fail("Failed to fetch remote manifest: " + err.Error())
		return
	}
	// Deduplicate remote manifest entries by normalized path (Yostar manifests like v043.0.0
	// can contain both "//QtUIFrame.dll" and "/QtUIFrame.dll" pointing to the same file,
	// which would otherwise cause concurrent workers to race on the same .tmp file).
	rawRemoteCount := len(remoteManifest.File)
	remoteFiles := deduplicateManifestFiles(remoteManifest.File)
	if len(remoteFiles) < rawRemoteCount {
		m.addLog(fmt.Sprintf("Manifest loaded (%d unique files, %d duplicate paths deduplicated) from %s",
			len(remoteFiles), rawRemoteCount-len(remoteFiles), manifestURL))
	} else {
		m.addLog(fmt.Sprintf("Manifest loaded (%d files) from %s", len(remoteFiles), manifestURL))
	}

	// Load existing local manifest if available
	var localFiles []yostar.ManifestFileItem
	if lm, err := config.ReadLocalManifest(opts.GameDir); err == nil {
		for _, f := range lm.Files {
			localFiles = append(localFiles, yostar.ManifestFileItem{
				Path: f.Path,
				Size: f.Size,
				Hash: f.Hash,
			})
		}
		localFiles = deduplicateManifestFiles(localFiles)
	}

	var needDownload []yostar.ManifestFileItem
	var needDelete []yostar.ManifestFileItem

	if opts.Repair {
		m.updateStatus(func(s *Status) {
			s.State = "verifying"
			s.FilesTotal = len(remoteFiles)
			s.Message = "Verifying local files (CRC64-ECMA-182)..."
		})
		diffFiles, err := verifyHashes(ctx, opts.GameDir, remoteFiles, func(done, total int, cur string) {
			pct := 0
			if total > 0 {
				pct = done * 100 / total
			}
			m.updateStatus(func(s *Status) {
				s.FilesDone = done
				s.FilesTotal = total
				s.Percent = pct
				s.CurrentFile = cur
			})
		})
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			m.fail("Verification error: " + err.Error())
			return
		}
		_, obsoletes := diffManifests(localFiles, remoteFiles)
		needDownload = diffFiles
		needDelete = obsoletes
	} else {
		m.updateStatus(func(s *Status) {
			s.State = "checking"
			s.FilesTotal = len(remoteFiles)
			s.Message = "Comparing local files with latest manifest..."
		})
		dlDiff, delDiff := diffManifests(localFiles, remoteFiles)
		// Also check missing/size-mismatched files on disk, plus CRC64 on critical binaries (.exe/.dll)
		needMap := map[string]yostar.ManifestFileItem{}
		for _, item := range dlDiff {
			needMap[normalizeManifestPath(item.Path)] = item
		}
		for i, item := range remoteFiles {
			if ctx.Err() != nil {
				return
			}
			normKey := normalizeManifestPath(item.Path)
			if _, already := needMap[normKey]; !already {
				fullPath, err := safeJoin(opts.GameDir, item.Path)
				if err != nil {
					continue
				}
				st, err := os.Stat(fullPath)
				if err != nil || st.Size() != int64(item.Size) {
					needMap[normKey] = item
				} else if item.Hash != "" && isCriticalBinaryPath(normKey) {
					if gotCRC, cerr := hashutil.CRC64File(fullPath, nil); cerr != nil || gotCRC != item.Hash {
						needMap[normKey] = item
					}
				}
			}
			if i%50 == 0 || i == len(remoteFiles)-1 {
				pct := (i + 1) * 100 / max(1, len(remoteFiles))
				m.updateStatus(func(s *Status) {
					s.Percent = pct
					s.FilesDone = i + 1
				})
			}
		}
		for _, item := range remoteFiles {
			if v, ok := needMap[normalizeManifestPath(item.Path)]; ok {
				needDownload = append(needDownload, v)
			}
		}
		needDelete = delDiff
	}

	var totalBytes int64
	for _, item := range needDownload {
		totalBytes += int64(item.Size)
	}
	m.addLog(fmt.Sprintf("Plan ready: %d files to download (%s), %d obsolete files to remove", len(needDownload), config.FormatBytes(totalBytes), len(needDelete)))

	// Download queue with primary/backup CDN retry & Range resume
	if len(needDownload) > 0 {
		// Mark download in-progress so an abrupt exit/pause is always detected on restart
		_ = os.WriteFile(filepath.Join(opts.GameDir, config.PausedMarkerName), []byte(`{"in_progress":true}`), 0o644)
		if err := m.downloadAll(ctx, opts, remoteManifest.Source, needDownload, totalBytes); err != nil {
			if m.isPaused(ctx) {
				return
			}
			m.fail("Download failed: " + err.Error())
			return
		}
	}

	// Never finalize installation if paused/cancelled!
	if m.isPaused(ctx) {
		return
	}

	// Install phase: write manifest & config .tmp, delete obsolete files, commit .tmp renames
	m.updateStatus(func(s *Status) {
		s.State = "installing"
		s.Percent = 95
		s.SpeedBPS = 0
		s.ETA = "00:00:00"
		s.Message = "Finalizing installation & verifying manifest..."
	})

	manifestTmp := filepath.Join(opts.GameDir, config.ManifestFileName+".tmp")
	configTmp := filepath.Join(opts.GameDir, config.GameConfigFileName+".tmp")

	if err := config.WriteLocalManifest(
		manifestTmp,
		m.client.GameTag,
		opts.GameConfig.GameLatestVersion,
		opts.GameConfig.GameLatestFilePath,
		remoteFiles,
	); err != nil {
		m.fail("Failed writing manifest.json: " + err.Error())
		return
	}

	if err := config.WriteLocalGameConfig(configTmp, config.LocalGameConfig{
		Tag:                 m.client.GameTag,
		Name:                opts.GameConfig.GameStartExeName,
		Params:              opts.GameConfig.GameStartParams,
		Version:             opts.GameConfig.GameLatestVersion,
		GameUninstallScript: opts.GameConfig.GameUninstallScript,
	}); err != nil {
		m.fail("Failed writing game-launcher-config.json: " + err.Error())
		return
	}

	// Remove obsolete files
	for _, item := range needDelete {
		if p, err := safeJoin(opts.GameDir, item.Path); err == nil {
			_ = os.Remove(p)
		}
	}

	// Rename downloaded .tmp files into final locations
	for _, item := range needDownload {
		finalPath, err := safeJoin(opts.GameDir, item.Path)
		if err != nil {
			continue
		}
		tmpPath := finalPath + ".tmp"
		if _, err := os.Stat(tmpPath); err == nil {
			if err := os.Rename(tmpPath, finalPath); err != nil {
				m.fail(fmt.Sprintf("Failed installing %s: %v", item.Path, err))
				return
			}
		}
	}

	if err := os.Rename(manifestTmp, filepath.Join(opts.GameDir, config.ManifestFileName)); err != nil {
		m.fail("Failed committing manifest.json: " + err.Error())
		return
	}
	if err := os.Rename(configTmp, filepath.Join(opts.GameDir, config.GameConfigFileName)); err != nil {
		m.fail("Failed committing game-launcher-config.json: " + err.Error())
		return
	}
	// Clear paused/in-progress marker ONLY after full atomic installation succeeds
	_ = os.Remove(filepath.Join(opts.GameDir, config.PausedMarkerName))

	m.addLog(fmt.Sprintf("Installation complete! Arknights EN v%s is ready.", opts.GameConfig.GameLatestVersion))
	m.updateStatus(func(s *Status) {
		s.State = "done"
		s.Percent = 100
		s.DownloadedBytes = totalBytes
		s.TotalBytes = totalBytes
		s.FilesDone = len(needDownload)
		s.FilesTotal = len(needDownload)
		s.SpeedBPS = 0
		s.ETA = "00:00:00"
		s.CurrentFile = ""
		s.Message = "Game is up to date and ready to launch!"
	})
}

func (m *Manager) downloadAll(
	ctx context.Context,
	opts StartOptions,
	source string,
	items []yostar.ManifestFileItem,
	totalBytes int64,
) error {
	var downloaded atomic.Int64
	var speedWindowBytes atomic.Int64
	var filesDone atomic.Int64

	// Pre-count existing partial .tmp bytes for accurate progress
	for _, item := range items {
		if p, err := safeJoin(opts.GameDir, item.Path); err == nil {
			if st, err := os.Stat(p + ".tmp"); err == nil {
				sz := st.Size()
				if sz > int64(item.Size) && item.Size > 0 {
					sz = int64(item.Size)
				}
				downloaded.Add(sz)
			}
		}
	}

	m.updateStatus(func(s *Status) {
		s.State = "downloading"
		s.TotalBytes = totalBytes
		s.DownloadedBytes = downloaded.Load()
		s.FilesTotal = len(items)
		s.FilesDone = 0
		s.Message = "Downloading game files from official Yostar CDN..."
	})

	// Progress ticker every 500ms
	tickerCtx, stopTicker := context.WithCancel(ctx)
	defer stopTicker()
	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		defer ticker.Stop()
		lastTick := time.Now()
		for {
			select {
			case <-tickerCtx.Done():
				return
			case now := <-ticker.C:
				dt := now.Sub(lastTick).Seconds()
				lastTick = now
				if dt <= 0 {
					dt = 0.5
				}
				window := speedWindowBytes.Swap(0)
				bps := int64(float64(window) / dt)
				curDone := downloaded.Load()
				if curDone > totalBytes && totalBytes > 0 {
					curDone = totalBytes
				}
				pct := 100
				if totalBytes > 0 {
					pct = int(curDone * 100 / totalBytes)
				}
				eta := "--"
				if bps > 0 && totalBytes > curDone {
					remSec := (totalBytes - curDone) / bps
					eta = formatDuration(remSec)
				}
				m.updateStatus(func(s *Status) {
					if s.State == "downloading" {
						s.DownloadedBytes = curDone
						s.TotalBytes = totalBytes
						s.Percent = pct
						s.SpeedBPS = bps
						s.ETA = eta
						s.FilesDone = int(filesDone.Load())
					}
				})
			}
		}
	}()

	jobs := make(chan yostar.ManifestFileItem, len(items))
	for _, it := range items {
		jobs <- it
	}
	close(jobs)

	var firstErr error
	var errOnce sync.Once
	workCtx, cancelWork := context.WithCancel(ctx)
	defer cancelWork()

	var wg sync.WaitGroup
	workers := opts.Concurrency
	if workers > len(items) {
		workers = len(items)
	}

	// Download client without 30s total timeout (streaming large game files)
	dlClient := &http.Client{
		Transport: m.client.Transport(),
	}

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range jobs {
				if workCtx.Err() != nil {
					return
				}
				m.updateStatus(func(s *Status) {
					s.CurrentFile = item.Path
				})
				err := m.downloadSingleFile(workCtx, dlClient, opts, source, item, &downloaded, &speedWindowBytes)
				if err != nil {
					if workCtx.Err() != nil {
						return
					}
					errOnce.Do(func() {
						firstErr = fmt.Errorf("%s: %w", item.Path, err)
						cancelWork()
					})
					return
				}
				filesDone.Add(1)
			}
		}()
	}

	wg.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return firstErr
}

func (m *Manager) downloadSingleFile(
	ctx context.Context,
	dlClient *http.Client,
	opts StartOptions,
	source string,
	item yostar.ManifestFileItem,
	downloaded *atomic.Int64,
	speedWindow *atomic.Int64,
) error {
	finalPath, err := safeJoin(opts.GameDir, item.Path)
	if err != nil {
		return err
	}
	tmpPath := finalPath + ".tmp"
	if err := os.MkdirAll(filepath.Dir(tmpPath), 0o755); err != nil {
		return err
	}

	// Matches official retry pattern: primary x4 -> backup x3 -> primary x3
	retrySchedule := []int{1, 1, 1, 1, 0, 0, 0, 1, 1, 1}
	domains := []string{opts.CDNConfig.BackupCDN, opts.CDNConfig.PrimaryCDN}

	var lastErr error
	for attempt, domIdx := range retrySchedule {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		domain := strings.TrimSpace(domains[domIdx])
		if domain == "" {
			domain = strings.TrimSpace(domains[1-domIdx])
		}
		if domain == "" {
			return errors.New("no CDN domain available")
		}

		dlURL, err := buildDownloadURL(domain, source, item.Path)
		if err != nil {
			return err
		}

		// Check if .tmp already complete
		var startOffset int64
		if st, err := os.Stat(tmpPath); err == nil {
			startOffset = st.Size()
		}
		if item.Size > 0 && startOffset == int64(item.Size) {
			crc, cerr := hashutil.CRC64File(tmpPath, nil)
			if cerr == nil && (item.Hash == "" || crc == item.Hash) {
				return nil
			}
			// Hash mismatch on existing .tmp -> remove and redownload
			_ = os.Remove(tmpPath)
			downloaded.Add(-startOffset)
			startOffset = 0
		} else if item.Size > 0 && startOffset > int64(item.Size) {
			_ = os.Remove(tmpPath)
			downloaded.Add(-startOffset)
			startOffset = 0
		}

		req, err := http.NewRequestWithContext(ctx, http.MethodGet, dlURL, nil)
		if err != nil {
			return err
		}
		if startOffset > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", startOffset))
		}

		resp, err := dlClient.Do(req)
		if err != nil {
			lastErr = err
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt+1) * 500 * time.Millisecond):
			}
			continue
		}

		err = writeResponseToTmp(resp, tmpPath, startOffset, downloaded, speedWindow)
		resp.Body.Close()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			lastErr = err
			continue
		}

		// Verify CRC64-ECMA-182
		if item.Hash != "" {
			gotCRC, cerr := hashutil.CRC64File(tmpPath, nil)
			if cerr != nil {
				lastErr = cerr
				_ = os.Remove(tmpPath)
				continue
			}
			if gotCRC != item.Hash {
				m.addLog(fmt.Sprintf("CRC64 mismatch for %s (got %s, want %s) — retrying (%d/10)", item.Path, gotCRC, item.Hash, attempt+1))
				if st, serr := os.Stat(tmpPath); serr == nil {
					downloaded.Add(-st.Size())
				}
				_ = os.Remove(tmpPath)
				lastErr = fmt.Errorf("crc64 mismatch: got %s want %s", gotCRC, item.Hash)
				continue
			}
		}

		return nil
	}

	return fmt.Errorf("exceeded retries: %w", lastErr)
}

func writeResponseToTmp(
	resp *http.Response,
	tmpPath string,
	startOffset int64,
	downloaded *atomic.Int64,
	speedWindow *atomic.Int64,
) error {
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusPartialContent {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	flags := os.O_CREATE | os.O_WRONLY
	if resp.StatusCode == http.StatusPartialContent && startOffset > 0 {
		flags |= os.O_APPEND
	} else {
		if startOffset > 0 {
			downloaded.Add(-startOffset)
		}
		flags |= os.O_TRUNC
	}

	f, err := os.OpenFile(tmpPath, flags, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	buf := make([]byte, 128*1024)
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			downloaded.Add(int64(n))
			speedWindow.Add(int64(n))
		}
		if rerr == io.EOF {
			return nil
		}
		if rerr != nil {
			return rerr
		}
	}
}

func (m *Manager) fail(msg string) {
	m.addLog("ERROR: " + msg)
	m.updateStatus(func(s *Status) {
		s.State = "error"
		s.SpeedBPS = 0
		s.ETA = "--"
		s.Error = msg
		s.Message = msg
	})
}

func buildDownloadURL(domain, source, relPath string) (string, error) {
	u, err := url.Parse(domain)
	if err != nil {
		return "", err
	}
	var segments []string
	for _, s := range strings.Split(source, "/") {
		if s != "" {
			segments = append(segments, s)
		}
	}
	for _, s := range strings.Split(strings.ReplaceAll(relPath, "\\", "/"), "/") {
		if s != "" {
			segments = append(segments, s)
		}
	}
	if len(segments) > 0 {
		u.Path = "/" + path.Join(segments...)
	}
	return u.String(), nil
}

func normalizeManifestPath(relPath string) string {
	n := strings.ReplaceAll(relPath, "\\", "/")
	n = strings.TrimLeft(n, "/")
	cleaned := path.Clean(n)
	if cleaned == "" || cleaned == "." {
		return ""
	}
	return "/" + cleaned
}

func isCriticalBinaryPath(normPath string) bool {
	lower := strings.ToLower(normPath)
	return strings.HasSuffix(lower, ".dll") ||
		strings.HasSuffix(lower, ".exe") ||
		strings.HasSuffix(lower, ".gryph") ||
		strings.HasPrefix(lower, "/u8data/") ||
		strings.HasPrefix(lower, "/webviewconfig/")
}

// deduplicateManifestFiles collapses duplicate entries that resolve to the same normalized
// path (e.g. "//QtUIFrame.dll" and "/QtUIFrame.dll"), preserving deterministic order.
func deduplicateManifestFiles(files []yostar.ManifestFileItem) []yostar.ManifestFileItem {
	idxByNorm := make(map[string]int, len(files))
	out := make([]yostar.ManifestFileItem, 0, len(files))
	for _, f := range files {
		norm := normalizeManifestPath(f.Path)
		if norm == "" {
			continue
		}
		f.Path = norm
		if idx, exists := idxByNorm[norm]; exists {
			out[idx] = f
			continue
		}
		idxByNorm[norm] = len(out)
		out = append(out, f)
	}
	return out
}

func diffManifests(oldList, newList []yostar.ManifestFileItem) (needDownload, needDelete []yostar.ManifestFileItem) {
	newMap := make(map[string]yostar.ManifestFileItem, len(newList))
	for _, f := range newList {
		norm := normalizeManifestPath(f.Path)
		if norm == "" {
			continue
		}
		f.Path = norm
		newMap[norm] = f
	}
	oldMap := make(map[string]yostar.ManifestFileItem, len(oldList))
	for _, f := range oldList {
		norm := normalizeManifestPath(f.Path)
		if norm == "" {
			continue
		}
		f.Path = norm
		oldMap[norm] = f
		if _, exists := newMap[norm]; !exists {
			needDelete = append(needDelete, f)
		}
	}
	seenNew := make(map[string]bool, len(newList))
	for _, f := range newList {
		norm := normalizeManifestPath(f.Path)
		if norm == "" || seenNew[norm] {
			continue
		}
		seenNew[norm] = true
		f.Path = norm
		if oldItem, ok := oldMap[norm]; !ok || oldItem.Hash != f.Hash || oldItem.Size != f.Size {
			needDownload = append(needDownload, f)
		}
	}
	return needDownload, needDelete
}

func verifyHashes(ctx context.Context, gameDir string, files []yostar.ManifestFileItem, cb func(done, total int, cur string)) ([]yostar.ManifestFileItem, error) {
	var diff []yostar.ManifestFileItem
	for i, item := range files {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if cb != nil {
			cb(i, len(files), item.Path)
		}
		fullPath, err := safeJoin(gameDir, item.Path)
		if err != nil {
			continue
		}
		if _, err := os.Stat(fullPath); err != nil {
			diff = append(diff, item)
			continue
		}
		got, err := hashutil.CRC64File(fullPath, nil)
		if err != nil || (item.Hash != "" && got != item.Hash) {
			diff = append(diff, item)
		}
	}
	if cb != nil {
		cb(len(files), len(files), "")
	}
	return diff, nil
}

func safeJoin(baseDir, relPath string) (string, error) {
	normalized := strings.ReplaceAll(relPath, "\\", "/")
	normalized = strings.TrimLeft(normalized, "/")
	cleanRel := filepath.Clean(normalized)
	if cleanRel == "" || cleanRel == "." || filepath.IsAbs(cleanRel) || strings.HasPrefix(cleanRel, "..") {
		return "", fmt.Errorf("unsafe manifest path: %s", relPath)
	}
	absBase, err := filepath.Abs(baseDir)
	if err != nil {
		return "", err
	}
	joined := filepath.Join(absBase, cleanRel)
	if !strings.HasPrefix(joined, absBase+string(filepath.Separator)) && joined != absBase {
		return "", fmt.Errorf("path escapes game directory: %s", relPath)
	}
	return joined, nil
}

func formatDuration(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	h := sec / 3600
	m := (sec % 3600) / 60
	s := sec % 60
	return fmt.Sprintf("%02d:%02d:%02d", h, m, s)
}

// UninstallGame removes files tracked by manifest.json plus launcher metadata.
func UninstallGame(gameDir string) (int, error) {
	absDir, err := filepath.Abs(gameDir)
	if err != nil {
		return 0, err
	}
	if absDir == "/" || absDir == "/home" || absDir == "/usr" || absDir == "/etc" {
		return 0, fmt.Errorf("refusing to uninstall protected system path: %s", absDir)
	}
	lm, err := config.ReadLocalManifest(absDir)
	if err != nil {
		return 0, fmt.Errorf("manifest.json not found in %s: %w", absDir, err)
	}
	removed := 0
	dirs := make(map[string]struct{})
	for _, f := range lm.Files {
		if p, err := safeJoin(absDir, f.Path); err == nil {
			if os.Remove(p) == nil {
				removed++
			}
			for d := filepath.Dir(p); len(d) > len(absDir) && strings.HasPrefix(d, absDir+string(filepath.Separator)); d = filepath.Dir(d) {
				dirs[d] = struct{}{}
			}
		}
	}
	// Prune empty subdirectories deepest-first without removing absDir or non-empty folders.
	sortedDirs := make([]string, 0, len(dirs))
	for d := range dirs {
		sortedDirs = append(sortedDirs, d)
	}
	sort.Slice(sortedDirs, func(i, j int) bool {
		return len(sortedDirs[i]) > len(sortedDirs[j])
	})
	for _, d := range sortedDirs {
		_ = os.Remove(d)
	}
	_ = os.Remove(filepath.Join(absDir, config.ManifestFileName))
	_ = os.Remove(filepath.Join(absDir, config.GameConfigFileName))
	_ = os.Remove(filepath.Join(absDir, config.PausedMarkerName))
	return removed, nil
}

func MarshalStatusJSON(st Status) []byte {
	b, _ := json.Marshal(st)
	return b
}
