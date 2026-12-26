package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyCefViewNewsFix(t *testing.T) {
	prefix := t.TempDir()
	pfxDir := filepath.Join(prefix, "pfx")
	if err := os.MkdirAll(pfxDir, 0o755); err != nil {
		t.Fatal(err)
	}
	userReg := filepath.Join(pfxDir, "user.reg")
	initial := "WINE REGISTRY Version 2\n\n[Software\\\\Wine\\\\DllOverrides] 1700000000\n\"d3d11\"=\"native,builtin\"\n"
	if err := os.WriteFile(userReg, []byte(initial), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Enable fix
	gotPath, err := ApplyCefViewNewsFix(prefix, true)
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != userReg {
		t.Fatalf("got path %s, want %s", gotPath, userReg)
	}
	raw, _ := os.ReadFile(userReg)
	txt := string(raw)
	if !strings.Contains(txt, cefOverrideHeader) || !strings.Contains(txt, `"d3d11"=""`) || !strings.Contains(txt, `"dxgi"=""`) {
		t.Fatalf("expected CefViewWing DllOverrides section, got:\n%s", txt)
	}
	if !strings.Contains(txt, `"d3d11"="native,builtin"`) {
		t.Fatalf("existing global DllOverrides were modified:\n%s", txt)
	}

	// 2. Idempotent re-apply
	if _, err := ApplyCefViewNewsFix(prefix, true); err != nil {
		t.Fatal(err)
	}
	raw2, _ := os.ReadFile(userReg)
	if strings.Count(string(raw2), cefOverrideHeader) != 1 {
		t.Fatalf("duplicate sections created:\n%s", string(raw2))
	}

	// 3. Disable cleanly removes only CefViewWing section
	if _, err := ApplyCefViewNewsFix(prefix, false); err != nil {
		t.Fatal(err)
	}
	raw3, _ := os.ReadFile(userReg)
	txt3 := string(raw3)
	if strings.Contains(txt3, cefOverrideHeader) {
		t.Fatalf("section was not removed when disabled:\n%s", txt3)
	}
	if !strings.Contains(txt3, `"d3d11"="native,builtin"`) {
		t.Fatalf("existing global DllOverrides lost after disable:\n%s", txt3)
	}
}
