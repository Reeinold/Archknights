package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func makeFakeELF(size int) []byte {
	b := make([]byte, size)
	copy(b, []byte{0x7f, 'E', 'L', 'F', 2, 1, 1, 0})
	return b
}

func makeTarGz(t *testing.T, name string, content []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gw)
	if err := tw.WriteHeader(&tar.Header{
		Name: name,
		Mode: 0o755,
		Size: int64(len(content)),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(content); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestCompareSemver(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v1.0.0", "1.0.0", 0},
		{"1.0.1", "1.0.0", 1},
		{"1.0.0", "1.1.0", -1},
		{"2.0.0", "1.9.9", 1},
		{"1.0.0", "1.0.0-exp.1", 1},
		{"1.0.0-exp.2", "1.0.0-exp.10", -1},
		{"1.0.1-exp.1", "1.0.0", 1},
	}
	for _, tc := range cases {
		if got := CompareSemver(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareSemver(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestSelectReleaseIsolation(t *testing.T) {
	releases := []ghRelease{
		{
			TagName: "v1.2.0-exp.1",
			Draft:   true,
			Assets:  []ghAsset{{Name: "Archknights-v1.2.0-exp.1-linux-x86_64.tar.gz", BrowserDownloadURL: "https://example/draft.tar.gz"}},
		},
		{
			TagName:    "v1.1.0-exp.2",
			Prerelease: true,
			Assets: []ghAsset{
				{Name: "Archknights-v1.1.0-exp.2-linux-x86_64.tar.gz", BrowserDownloadURL: "https://example/exp2.tar.gz"},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example/exp2.sums"},
			},
		},
		{
			TagName:    "v1.1.0-exp.1",
			Prerelease: true,
			Assets:     []ghAsset{{Name: "Archknights-v1.1.0-exp.1-linux-x86_64.tar.gz", BrowserDownloadURL: "https://example/exp1.tar.gz"}},
		},
		{
			TagName:    "v1.0.1",
			Prerelease: false,
			Assets: []ghAsset{
				{Name: "Archknights-v1.0.1-linux-x86_64.tar.gz", BrowserDownloadURL: "https://example/stable101.tar.gz"},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://example/stable101.sums"},
			},
		},
		{
			TagName:    "v1.3.0",
			Prerelease: false,
			Assets:     []ghAsset{{Name: "Archknights-v1.3.0-windows-x64.zip", BrowserDownloadURL: "https://example/win.zip"}},
		},
	}

	// Stable channel MUST ignore prereleases, drafts, and non-Linux assets.
	gotStable := SelectRelease(releases, "1.0.0", ChannelStable, ChannelStable)
	if gotStable == nil || gotStable.TagName != "v1.0.1" || gotStable.Channel != ChannelStable {
		t.Fatalf("stable channel picked %+v, want v1.0.1 (stable)", gotStable)
	}
	if gotStable.ChecksumURL != "https://example/stable101.sums" {
		t.Fatalf("expected checksum URL captured, got %q", gotStable.ChecksumURL)
	}

	// Experimental channel picks highest prerelease (v1.1.0-exp.2), ignoring draft.
	gotExp := SelectRelease(releases, "1.0.0", ChannelStable, ChannelExperimental)
	if gotExp == nil || gotExp.TagName != "v1.1.0-exp.2" || gotExp.Channel != ChannelExperimental {
		t.Fatalf("experimental channel picked %+v, want v1.1.0-exp.2", gotExp)
	}

	// Switching from experimental (1.1.0-exp.2) back to stable returns latest stable (v1.0.1).
	gotBack := SelectRelease(releases, "1.1.0-exp.2", ChannelExperimental, ChannelStable)
	if gotBack == nil || gotBack.TagName != "v1.0.1" || gotBack.Channel != ChannelStable {
		t.Fatalf("switching back to stable picked %+v, want v1.0.1", gotBack)
	}

	// Already on latest stable -> nil.
	if gotNone := SelectRelease(releases, "1.0.1", ChannelStable, ChannelStable); gotNone != nil {
		t.Fatalf("expected nil when already up to date, got %+v", gotNone)
	}
}

func TestVerifySHA256AndExtract(t *testing.T) {
	elf := makeFakeELF(minELFSize + 128)
	tgz := makeTarGz(t, "arknights-linux-launcher", elf)
	sum := sha256.Sum256(tgz)
	sums := fmt.Sprintf("%s  Archknights-v1.0.1-linux-x86_64.tar.gz\n", hex.EncodeToString(sum[:]))

	if err := VerifySHA256(tgz, sums, "Archknights-v1.0.1-linux-x86_64.tar.gz"); err != nil {
		t.Fatalf("VerifySHA256 failed unexpectedly: %v", err)
	}
	if err := VerifySHA256([]byte("tampered"), sums, "Archknights-v1.0.1-linux-x86_64.tar.gz"); err == nil {
		t.Fatal("expected SHA-256 mismatch error")
	}

	out, err := ExtractBinaryFromAsset("Archknights-v1.0.1-linux-x86_64.tar.gz", tgz)
	if err != nil {
		t.Fatalf("ExtractBinaryFromAsset failed: %v", err)
	}
	if !bytes.Equal(out, elf) {
		t.Fatal("extracted ELF bytes do not match original")
	}

	if _, err := ExtractBinaryFromAsset("arknights-linux-launcher", []byte("<html>404</html>")); err == nil {
		t.Fatal("expected rejection of non-ELF HTML page")
	}
}

func TestDownloadAndInstallAtomic(t *testing.T) {
	elf := makeFakeELF(minELFSize + 64)
	assetName := "Archknights-v1.0.1-linux-x86_64.tar.gz"
	tgz := makeTarGz(t, "arknights-linux-launcher", elf)
	sum := sha256.Sum256(tgz)
	sumsText := fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), assetName)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/asset":
			_, _ = w.Write(tgz)
		case "/sums":
			_, _ = w.Write([]byte(sumsText))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	target := filepath.Join(t.TempDir(), "arknights-linux-launcher")
	if err := os.WriteFile(target, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	rel := &ReleaseInfo{
		TagName:     "v1.0.1",
		AssetName:   assetName,
		AssetURL:    srv.URL + "/asset",
		ChecksumURL: srv.URL + "/sums",
	}
	if err := DownloadAndInstall(context.Background(), rel, target, ""); err != nil {
		t.Fatalf("DownloadAndInstall failed: %v", err)
	}

	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, elf) {
		t.Fatal("installed binary does not match downloaded ELF")
	}
}

func TestDownloadAndInstallFailsFastOnReadOnlyDir(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	defer srv.Close()

	roDir := t.TempDir()
	if err := os.Chmod(roDir, 0o555); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(roDir, 0o755) }()

	rel := &ReleaseInfo{
		TagName:   "v1.0.1",
		AssetName: "Archknights-v1.0.1-linux-x86_64.tar.gz",
		AssetURL:  srv.URL + "/asset",
	}
	err := DownloadAndInstall(context.Background(), rel, filepath.Join(roDir, "arknights-linux-launcher"), "")
	if err == nil {
		t.Fatal("expected permission error for read-only install directory")
	}
	if hits != 0 {
		t.Fatalf("expected pre-flight write check to fail before downloading, got %d HTTP hits", hits)
	}
}
