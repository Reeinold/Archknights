package runner

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnalyzeLastSessionLogin(t *testing.T) {
	healthyLog := `
[2026-12-16 14:15:27][info]HGU8SDKSubmitGameData dataType:7
[2026-12-16 14:15:41][info]HGU8SDKSubmitGameData dataType:6
[2026-12-16 14:15:50][info]HGU8SDKSubmitGameData dataType:8
`
	if a, s := analyzeLastSessionLogin(healthyLog); a != 1 || s != 1 {
		t.Fatalf("healthyLog: got attempts=%d successes=%d, want 1, 1", a, s)
	}

	error400Log := `
[2026-12-16 14:15:27][info]HGU8SDKSubmitGameData dataType:7
[2026-12-16 14:15:41][info]HGU8SDKSubmitGameData dataType:6
[2026-12-16 14:15:50][info]HGU8SDKSubmitGameData dataType:8
[2026-12-22 12:58:17][info]HGU8SDKSubmitGameData dataType:7
[2026-12-22 12:58:25][info]HGU8SDKSubmitGameData dataType:6
[2026-12-22 12:58:48][info]HGU8SDKSubmitGameData dataType:6
[2026-12-22 12:59:02][info]HGU8SDKSubmitGameData dataType:6
`
	if a, s := analyzeLastSessionLogin(error400Log); a != 3 || s != 0 {
		t.Fatalf("error400Log: got attempts=%d successes=%d, want 3, 0", a, s)
	}
}

func TestAutoCleanStaleYostarSession(t *testing.T) {
	pfx := t.TempDir()
	appDir := filepath.Join(pfx, "pfx", "drive_c", "users", "steamuser", "AppData", "LocalLow", "Yostar", "Arknights_EN")
	if err := os.MkdirAll(filepath.Join(appDir, "sdklogs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(appDir, "Cookies"), 0o755); err != nil {
		t.Fatal(err)
	}
	userInfo := filepath.Join(appDir, "YoSDK_UserInfo_en")
	cookieFile := filepath.Join(appDir, "Cookies", "Library")
	u8Log := filepath.Join(appDir, "sdklogs", "u8sdk_pc.log")

	// Healthy session must preserve YoSDK_UserInfo_en
	_ = os.WriteFile(userInfo, []byte(`{"Token":"ok"}`), 0o644)
	_ = os.WriteFile(cookieFile, []byte("abc"), 0o644)
	_ = os.WriteFile(u8Log, []byte("HGU8SDKSubmitGameData dataType:7\nHGU8SDKSubmitGameData dataType:6\nHGU8SDKSubmitGameData dataType:8\n"), 0o644)

	if cleaned, _ := autoCleanStaleYostarSession(pfx); cleaned {
		t.Fatal("expected healthy session NOT to be cleaned")
	}
	if _, err := os.Stat(userInfo); err != nil {
		t.Fatalf("healthy YoSDK_UserInfo_en should remain: %v", err)
	}

	// Must preserve YoSDK_UserInfo_en and Cookies while clearing HTTPCache
	if err := os.MkdirAll(filepath.Join(appDir, "HTTPCache"), 0o755); err != nil {
		t.Fatal(err)
	}
	cacheFile := filepath.Join(appDir, "HTTPCache", "stale.tmp")
	_ = os.WriteFile(cacheFile, []byte("cached"), 0o644)
	_ = os.WriteFile(u8Log, []byte("HGU8SDKSubmitGameData dataType:7\nHGU8SDKSubmitGameData dataType:6\nHGU8SDKSubmitGameData dataType:6\n"), 0o644)

	if cleaned, _ := autoCleanStaleYostarSession(pfx); cleaned {
		t.Fatal("expected autoCleanStaleYostarSession to keep login session intact")
	}
	if _, err := os.Stat(userInfo); err != nil {
		t.Fatalf("YoSDK_UserInfo_en should remain intact: %v", err)
	}
	if _, err := os.Stat(cookieFile); err != nil {
		t.Fatalf("cookie file should remain intact: %v", err)
	}
	if _, err := os.Stat(cacheFile); !os.IsNotExist(err) {
		t.Fatalf("HTTPCache entry should have been cleared")
	}
}
