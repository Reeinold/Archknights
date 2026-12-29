package desktop

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"arknights-linux-launcher/assets"
)

func TestDecodeIconToARGB(t *testing.T) {
	argb, w, h := decodeIconToARGB(assets.IconPNG, 64)
	if w != 64 || h != 64 {
		t.Fatalf("expected 64x64, got %dx%d", w, h)
	}
	if len(argb) != 64*64*4 {
		t.Fatalf("expected %d bytes, got %d", 64*64*4, len(argb))
	}
	nonZero := 0
	for _, b := range argb {
		if b != 0 {
			nonZero++
		}
	}
	if nonZero == 0 {
		t.Fatal("expected non-zero ARGB icon bytes")
	}
}

func TestEnsureUserIconInstalledCreatesTrayLayouts(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_DATA_HOME", tmp)

	ensureUserIconInstalled()

	iconFile := appIconName + ".png"
	wantPNGs := []string{
		filepath.Join(tmp, "icons", "hicolor", "256x256", "apps", iconFile),
		filepath.Join(tmp, "pixmaps", iconFile),
		filepath.Join(tmp, "arknights-linux-launcher", "tray-icons", iconFile),
		filepath.Join(tmp, "arknights-linux-launcher", "tray-icons", "hicolor", "256x256", "apps", iconFile),
	}
	for _, p := range wantPNGs {
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("expected icon at %s: %v", p, err)
		}
		if len(data) == 0 || !bytes.Equal(data, assets.IconPNG) {
			t.Fatalf("icon at %s does not match embedded assets.IconPNG", p)
		}
	}

	indexPath := filepath.Join(tmp, "arknights-linux-launcher", "tray-icons", "hicolor", "index.theme")
	indexBytes, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatalf("expected hicolor index.theme at %s: %v", indexPath, err)
	}
	indexText := string(indexBytes)
	for _, want := range []string{"[Icon Theme]", "Name=hicolor", "Directories=256x256/apps", "Size=256", "Type=Threshold"} {
		if !strings.Contains(indexText, want) {
			t.Fatalf("index.theme missing %q: %q", want, indexText)
		}
	}
}
