package yostar

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestBuildAuthHeader(t *testing.T) {
	hdr, err := BuildAuthHeader("Arknights_EN", "1.8.1", DefaultAuthSalt, "", 1700000000)
	if err != nil {
		t.Fatal(err)
	}
	var env AuthEnvelope
	if err := json.Unmarshal([]byte(hdr), &env); err != nil {
		t.Fatal(err)
	}
	if env.Head.GameTag != "Arknights_EN" || env.Head.Version != "1.8.1" || env.Head.Time != 1700000000 {
		t.Fatalf("unexpected head: %+v", env.Head)
	}
	if len(env.Sign) != 32 {
		t.Fatalf("expected 32-char hex md5 sign, got %q", env.Sign)
	}
}

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.0", "1.0.1", -1},
		{"2.1.0", "1.9.9", 1},
		{"1.8", "1.8.0", 0},
		{"", "1.0.0", -1},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestClientEndpoints(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/launcher/game/config", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") == "" {
			http.Error(w, "missing auth", http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 200,
			"data": map[string]any{
				"game_latest_version":   "2.5.0",
				"game_lowest_version":   "2.4.0",
				"game_latest_file_path": "manifest/2.5.0",
				"game_start_exe_name":   "Arknights.exe",
				"game_start_params":     []string{"--lang=en"},
				"decompression_size":    "12.5 GB",
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := NewClient()
	c.BaseURL = srv.URL

	cfg, err := c.GetGameConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if cfg.GameLatestVersion != "2.5.0" || cfg.GameStartExeName != "Arknights.exe" {
		t.Fatalf("unexpected game config: %+v", cfg)
	}
}

func TestClientConcurrentSetProxyAndDo(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 200,
			"data": map[string]any{"launcher_background_img": ""},
		})
	}))
	defer srv.Close()

	c := NewClient()
	c.BaseURL = srv.URL

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			c.SetProxy("")
		}
	}()
	go func() {
		defer wg.Done()
		for i := 0; i < 40; i++ {
			if _, err := c.GetBaseConfig(context.Background()); err != nil {
				t.Errorf("GetBaseConfig failed: %v", err)
				return
			}
			_ = c.Transport()
		}
	}()
	wg.Wait()
}
