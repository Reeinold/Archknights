package config

import (
	"os"
	"path/filepath"
	"testing"

	"arknights-linux-launcher/internal/yostar"
)

func TestNormalizeGameDirAppendsDedicatedSubfolder(t *testing.T) {
	if GameDirSuffix != "Archknights" {
		t.Fatalf("GameDirSuffix = %q, want %q", GameDirSuffix, "Archknights")
	}

	parent := t.TempDir()

	// Picking a generic root like /data/Games should auto-append Archknights
	got := NormalizeGameDir(parent)
	want := filepath.Join(parent, "Archknights")
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	// Picking a path that already ends in Archknights must NOT double-nest
	got2 := NormalizeGameDir(want)
	if got2 != want {
		t.Fatalf("double-nested path: got %q, want %q", got2, want)
	}

	// Legacy Arknights_EN and Arknights folders must NOT double-nest
	legacyEN := filepath.Join(parent, "Arknights_EN")
	if gotLegacy := NormalizeGameDir(legacyEN); gotLegacy != legacyEN {
		t.Fatalf("expected legacy %q preserved, got %q", legacyEN, gotLegacy)
	}
	named := filepath.Join(parent, "Arknights")
	if gotNamed := NormalizeGameDir(named); gotNamed != named {
		t.Fatalf("expected %q preserved, got %q", named, gotNamed)
	}

	// Existing direct Arknights.exe installation is preserved
	existing := t.TempDir()
	if err := os.WriteFile(filepath.Join(existing, "Arknights.exe"), []byte("exe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got3 := NormalizeGameDir(existing); got3 != existing {
		t.Fatalf("expected existing install dir %q to be preserved, got %q", existing, got3)
	}

	// Existing game-launcher-config.json with Yostar DefaultGameTag ("Arknights_EN") is preserved
	existingCfg := t.TempDir()
	if err := WriteLocalGameConfig(filepath.Join(existingCfg, GameConfigFileName), LocalGameConfig{
		Tag: yostar.DefaultGameTag,
	}); err != nil {
		t.Fatal(err)
	}
	if gotCfg := NormalizeGameDir(existingCfg); gotCfg != existingCfg {
		t.Fatalf("expected existing config dir %q to be preserved, got %q", existingCfg, gotCfg)
	}

	// WinePrefix normalization must never append Archknights
	prefix := filepath.Join(parent, "prefix")
	if gotPfx := NormalizeDirPath(prefix); gotPfx != prefix {
		t.Fatalf("NormalizeDirPath altered prefix: got %q, want %q", gotPfx, prefix)
	}
}
