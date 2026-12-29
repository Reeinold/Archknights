package downloader

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"arknights-linux-launcher/internal/config"
	"arknights-linux-launcher/internal/hashutil"
	"arknights-linux-launcher/internal/yostar"
)

func TestDownloadAndRepairFlow(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	fileAData := []byte("Arknights binary payload v1.0")
	fileBData := []byte("Asset bundle data 123456789")
	hashA := hashutil.CRC64Bytes(fileAData)
	hashB := hashutil.CRC64Bytes(fileBData)

	var srvURL string
	mux := http.NewServeMux()
	mux.HandleFunc("/api/launcher/game/config/json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 200,
			"data": map[string]any{"url": srvURL + "/manifest.json"},
		})
	})
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"source": "game/en/v1",
			"file": []map[string]any{
				{"path": "/Arknights.exe", "size": len(fileAData), "hash": hashA},
				{"path": "/data/assets.ab", "size": len(fileBData), "hash": hashB},
			},
		})
	})
	mux.HandleFunc("/game/en/v1/Arknights.exe", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fileAData)
	})
	mux.HandleFunc("/game/en/v1/data/assets.ab", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(fileBData)
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	client := yostar.NewClient()
	client.BaseURL = srv.URL

	mgr := NewManager(client)
	gameDir := filepath.Join(t.TempDir(), "Arknights_EN")

	opts := StartOptions{
		GameDir: gameDir,
		GameConfig: &yostar.GameConfig{
			GameLatestVersion:  "2.5.0",
			GameLowestVersion:  "2.5.0",
			GameLatestFilePath: "v2.5.0",
			GameStartExeName:   "Arknights.exe",
			GameStartParams:    []string{},
		},
		CDNConfig: &yostar.CDNConfig{
			PrimaryCDN: srv.URL,
			BackupCDN:  srv.URL,
		},
		Concurrency: 2,
	}

	if err := mgr.Start(opts); err != nil {
		t.Fatal(err)
	}

	// Wait for completion
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := mgr.Status()
		if st.State == "done" {
			break
		}
		if st.State == "error" {
			t.Fatalf("download failed: %s", st.Error)
		}
		time.Sleep(30 * time.Millisecond)
	}
	if mgr.Status().State != "done" {
		t.Fatalf("timed out, state=%s", mgr.Status().State)
	}

	// Verify installed files & metadata
	gotA, err := os.ReadFile(filepath.Join(gameDir, "Arknights.exe"))
	if err != nil || string(gotA) != string(fileAData) {
		t.Fatalf("Arknights.exe mismatch: %q (%v)", string(gotA), err)
	}
	lcfg, err := config.ReadLocalGameConfig(gameDir)
	if err != nil || lcfg.Version != "2.5.0" {
		t.Fatalf("unexpected local game config: %+v (%v)", lcfg, err)
	}

	// Corrupt data/assets.ab and test Repair mode!
	if err := os.WriteFile(filepath.Join(gameDir, "data/assets.ab"), []byte("CORRUPTED"), 0o644); err != nil {
		t.Fatal(err)
	}
	opts.Repair = true
	if err := mgr.Start(opts); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := mgr.Status()
		if st.State == "done" {
			break
		}
		if st.State == "error" {
			t.Fatalf("repair failed: %s", st.Error)
		}
		time.Sleep(30 * time.Millisecond)
	}
	gotB, err := os.ReadFile(filepath.Join(gameDir, "data/assets.ab"))
	if err != nil || string(gotB) != string(fileBData) {
		t.Fatalf("repair did not restore assets.ab: %q (%v)", string(gotB), err)
	}
}

func TestPauseDoesNotFinalizeAndResumesCleanly(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	fileData := []byte("Arknights large chunk payload 1234567890")
	fileHash := hashutil.CRC64Bytes(fileData)

	blockDownload := make(chan struct{})
	downloadStarted := make(chan struct{}, 1)
	var srvURL string

	mux := http.NewServeMux()
	mux.HandleFunc("/api/launcher/game/config/json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 200,
			"data": map[string]any{"url": srvURL + "/manifest.json"},
		})
	})
	mux.HandleFunc("/manifest.json", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"source": "game/en/v1",
			"file": []map[string]any{
				{"path": "/Arknights.exe", "size": len(fileData), "hash": fileHash},
			},
		})
	})
	mux.HandleFunc("/game/en/v1/Arknights.exe", func(w http.ResponseWriter, r *http.Request) {
		select {
		case downloadStarted <- struct{}{}:
		default:
		}
		select {
		case <-blockDownload:
			_, _ = w.Write(fileData)
		case <-r.Context().Done():
			return
		}
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()
	srvURL = srv.URL

	client := yostar.NewClient()
	client.BaseURL = srv.URL

	mgr := NewManager(client)
	gameDir := filepath.Join(t.TempDir(), "Arknights_EN")

	opts := StartOptions{
		GameDir: gameDir,
		GameConfig: &yostar.GameConfig{
			GameLatestVersion:  "2.5.0",
			GameLowestVersion:  "2.5.0",
			GameLatestFilePath: "v2.5.0",
			GameStartExeName:   "Arknights.exe",
		},
		CDNConfig: &yostar.CDNConfig{
			PrimaryCDN: srv.URL,
			BackupCDN:  srv.URL,
		},
		Concurrency: 1,
	}

	if err := mgr.Start(opts); err != nil {
		t.Fatal(err)
	}

	select {
	case <-downloadStarted:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not start in time")
	}

	// Pause mid-download!
	mgr.Pause()
	time.Sleep(150 * time.Millisecond)

	if st := mgr.Status(); st.State != "paused" {
		t.Fatalf("expected state=paused after Pause(), got %q", st.State)
	}
	if _, err := config.ReadLocalGameConfig(gameDir); err == nil {
		t.Fatal("game-launcher-config.json must NOT be written when download is paused!")
	}
	h := config.CheckInstallHealth(gameDir)
	if h.Complete || !h.HasPausedMark {
		t.Fatalf("expected incomplete+paused health, got %+v", h)
	}

	// Unblock CDN and resume!
	close(blockDownload)
	if err := mgr.Start(opts); err != nil {
		t.Fatalf("resume failed: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if mgr.Status().State == "done" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if mgr.Status().State != "done" {
		t.Fatalf("expected done after resume, got %q", mgr.Status().State)
	}
	h = config.CheckInstallHealth(gameDir)
	if !h.Complete || h.HasPausedMark || h.MissingFiles != 0 {
		t.Fatalf("expected complete health after resume, got %+v", h)
	}

	// Deleting a file must immediately mark install incomplete
	_ = os.Remove(filepath.Join(gameDir, "Arknights.exe"))
	h = config.CheckInstallHealth(gameDir)
	if h.Complete || h.MissingFiles == 0 {
		t.Fatalf("expected incomplete health when exe is missing, got %+v", h)
	}
}

func TestDeduplicateAndDiffDoubleSlashManifests(t *testing.T) {
	oldList := []yostar.ManifestFileItem{
		{Path: "/QtUIFrame.dll", Size: 200, Hash: "111"},
		{Path: "/OldFile.dll", Size: 100, Hash: "222"},
	}
	// Simulates Yostar v043.0.0 manifest with both "//QtUIFrame.dll" and "/QtUIFrame.dll"
	newRaw := []yostar.ManifestFileItem{
		{Path: "//QtUIFrame.dll", Size: 210, Hash: "333"},
		{Path: "/QtUIFrame.dll", Size: 210, Hash: "333"},
		{Path: "//Arknights.exe", Size: 500, Hash: "444"},
	}

	deduped := deduplicateManifestFiles(newRaw)
	if len(deduped) != 2 {
		t.Fatalf("expected 2 unique entries after deduplication, got %d: %+v", len(deduped), deduped)
	}
	if deduped[0].Path != "/QtUIFrame.dll" || deduped[1].Path != "/Arknights.exe" {
		t.Fatalf("unexpected normalized paths: %+v", deduped)
	}

	needDL, needDel := diffManifests(oldList, deduped)
	if len(needDL) != 2 {
		t.Fatalf("expected 2 files to download, got %d: %+v", len(needDL), needDL)
	}
	if len(needDel) != 1 || needDel[0].Path != "/OldFile.dll" {
		t.Fatalf("expected only /OldFile.dll obsolete, got %+v", needDel)
	}

	// Unchanged file with "//" in new manifest must NOT be falsely deleted or redownloaded
	sameNew := deduplicateManifestFiles([]yostar.ManifestFileItem{
		{Path: "//QtUIFrame.dll", Size: 200, Hash: "111"},
	})
	needDL2, needDel2 := diffManifests(oldList[:1], sameNew)
	if len(needDL2) != 0 || len(needDel2) != 0 {
		t.Fatalf("expected 0 diff when only slash prefix changed, got dl=%+v del=%+v", needDL2, needDel2)
	}
}

func TestUninstallGameCleansEmptyDirs(t *testing.T) {
	gameDir := t.TempDir()
	nested := filepath.Join(gameDir, "Arknights_Data", "StreamingAssets")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "bundle.ab"), []byte("data"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := config.WriteLocalManifest(filepath.Join(gameDir, config.ManifestFileName), "Arknights_EN", "2.5.0", "test", []yostar.ManifestFileItem{
		{Path: "/Arknights_Data/StreamingAssets/bundle.ab", Size: 4, Hash: "0"},
	}); err != nil {
		t.Fatal(err)
	}

	removed, err := UninstallGame(gameDir)
	if err != nil {
		t.Fatalf("UninstallGame failed: %v", err)
	}
	if removed != 1 {
		t.Fatalf("removed = %d, want 1", removed)
	}
	if _, err := os.Stat(filepath.Join(gameDir, "Arknights_Data")); !os.IsNotExist(err) {
		t.Fatalf("expected empty Arknights_Data directory to be pruned, stat err=%v", err)
	}
	if _, err := os.Stat(gameDir); err != nil {
		t.Fatalf("root gameDir itself should still exist: %v", err)
	}
}
