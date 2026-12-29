package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"arknights-linux-launcher/internal/config"
)

func TestWebServerEndpoints(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	mockYostar := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/launcher/game/config":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{
					"game_latest_version":   "2.5.1",
					"game_lowest_version":   "2.5.0",
					"game_latest_file_path": "pkg/2.5.1",
					"game_start_exe_name":   "Arknights.exe",
					"decompression_size":    "14.2 GB",
				},
			})
		case "/api/launcher/base/config":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"code": 200,
				"data": map[string]any{"launcher_background_img": ""},
			})
		default:
			_ = json.NewEncoder(w).Encode(map[string]any{"code": 200, "data": map[string]any{}})
		}
	}))
	defer mockYostar.Close()

	settings := config.DefaultSettings()
	settings.GameDir = t.TempDir()
	srv := NewServer(settings)
	srv.client.BaseURL = mockYostar.URL

	handler := srv.routes()

	// 1. Index HTML
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "ARKNIGHTS") {
		t.Fatalf("unexpected / response: code=%d", rec.Code)
	}

	// 2. Static JS & CSS
	for _, asset := range []string{"/static/app.js", "/static/style.css"} {
		rec = httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, asset, nil))
		if rec.Code != http.StatusOK || rec.Body.Len() == 0 {
			t.Fatalf("unexpected %s response: code=%d len=%d", asset, rec.Code, rec.Body.Len())
		}
	}

	// 3. Bootstrap API
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/bootstrap", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("bootstrap failed: code=%d body=%s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["server_online"] != true {
		t.Fatalf("expected server_online=true, got %+v", payload["server_online"])
	}
}

func TestSyncInstalledBinary(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "arknights-linux-launcher")
	src := filepath.Join(dir, "Arknights-EN-Linux-Launcher")

	if err := os.WriteFile(dst, []byte("old-bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src, []byte("new-bin-content"), 0o755); err != nil {
		t.Fatal(err)
	}

	oldTime := time.Now().Add(-1 * time.Hour)
	newTime := time.Now()
	_ = os.Chtimes(dst, oldTime, oldTime)
	_ = os.Chtimes(src, newTime, newTime)

	updated, err := syncInstalledBinary(dst, src, 5)
	if err != nil {
		t.Fatal(err)
	}
	if !updated {
		t.Fatal("expected binary to be updated when source is newer")
	}
	got, _ := os.ReadFile(dst)
	if string(got) != "new-bin-content" {
		t.Fatalf("expected new-bin-content, got %q", string(got))
	}

	// Running again with same timestamps should be a no-op
	updated2, err := syncInstalledBinary(dst, src, 5)
	if err != nil {
		t.Fatal(err)
	}
	if updated2 {
		t.Fatal("expected no update when timestamps match")
	}
}

func TestWebServerBlocksCrossOriginMutations(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	settings := config.DefaultSettings()
	settings.GameDir = t.TempDir()
	srv := NewServer(settings)
	handler := srv.routes()

	// Cross-origin POST must be rejected with 403
	req := httptest.NewRequest(http.MethodPost, "/api/settings", strings.NewReader(`{}`))
	req.Host = "127.0.0.1:8765"
	req.Header.Set("Origin", "https://evil.example")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin POST, got %d (%s)", rec.Code, rec.Body.String())
	}

	// Same-origin localhost POST must NOT be blocked by CSRF middleware
	if !isAllowedLocalOrigin("http://127.0.0.1:8765", "127.0.0.1:8765") || !isAllowedLocalOrigin("http://localhost:8765", "127.0.0.1:8765") {
		t.Fatal("expected localhost origins to be allowed")
	}
	if isAllowedLocalOrigin("https://evil.example", "127.0.0.1:8765") || isAllowedLocalOrigin("javascript:alert(1)", "127.0.0.1:8765") {
		t.Fatal("expected non-local / malformed origins to be rejected")
	}
}
