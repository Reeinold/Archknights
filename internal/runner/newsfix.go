package runner

import (
	"os"
	"path/filepath"
	"strings"
)

const cefOverrideHeader = `[Software\\Wine\\AppDefaults\\CefViewWing.exe\\DllOverrides]`

// ApplyCefViewNewsFix configures Wine's per-application DLL overrides exclusively for
// CefViewWing.exe (Arknights' in-game News WebView subprocess) inside the prefix's user.reg.
//
// Why this fixes the black box & lag when opening News:
//   - DXVK/vkd3d-proton creates opaque Vulkan swapchains (VK_COMPOSITE_ALPHA_OPAQUE_BIT_KHR),
//     turning transparent CSS margins around the News panel into solid black rectangles and
//     drawing a second DXVK HUD + stalling GPU init for several seconds.
//   - Disabling d3d11/d3d12/dxgi ONLY for CefViewWing.exe keeps Arknights.exe at full DXVK speed
//     while making CEF fall back to Software 2D GDI (UpdateLayeredWindow alpha compositing).
func ApplyCefViewNewsFix(winePrefix string, enable bool) (string, error) {
	candidates := []string{
		filepath.Join(winePrefix, "pfx", "user.reg"), // Proton prefix layout
		filepath.Join(winePrefix, "user.reg"),        // Standard Wine prefix layout
	}
	var regPath string
	for _, c := range candidates {
		if st, err := os.Stat(c); err == nil && !st.IsDir() {
			regPath = c
			break
		}
	}
	if regPath == "" {
		return "", nil // Prefix not initialized yet; will apply on next launch
	}

	raw, err := os.ReadFile(regPath)
	if err != nil {
		return regPath, err
	}

	updated := patchUserRegCefSection(string(raw), enable)
	if updated == string(raw) {
		return regPath, nil
	}

	tmpPath := regPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(updated), 0o644); err != nil {
		return regPath, err
	}
	if err := os.Rename(tmpPath, regPath); err != nil {
		_ = os.Remove(tmpPath)
		return regPath, err
	}
	return regPath, nil
}

func patchUserRegCefSection(content string, enable bool) string {
	lines := strings.Split(content, "\n")
	var out []string
	skipping := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "[") {
			if strings.HasPrefix(trimmed, cefOverrideHeader) {
				skipping = true
				continue
			}
			skipping = false
		}
		if skipping {
			continue
		}
		out = append(out, line)
	}

	// Trim trailing blank lines cleanly before optionally appending
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}

	if enable {
		out = append(out,
			"",
			cefOverrideHeader+" 1700000000",
			`#time=1da000000000000`,
			`"d3d11"=""`,
			`"d3d12"=""`,
			`"d3d12core"=""`,
			`"dxgi"=""`,
			"",
		)
	} else {
		out = append(out, "")
	}
	return strings.Join(out, "\n")
}
