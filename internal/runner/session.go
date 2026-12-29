package runner

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// findArknightsAppDataDirs locates Yostar/Arknights_EN LocalLow directories
// inside the given Wine/Proton prefix.
func findArknightsAppDataDirs(winePrefix string) []string {
	pfx := resolveWinePrefixDir(winePrefix)
	usersDir := filepath.Join(pfx, "drive_c", "users")
	entries, err := os.ReadDir(usersDir)
	if err != nil {
		return nil
	}
	var dirs []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		candidate := filepath.Join(usersDir, e.Name(), "AppData", "LocalLow", "Yostar", "Arknights_EN")
		if st, err := os.Stat(candidate); err == nil && st.IsDir() {
			dirs = append(dirs, candidate)
		}
	}
	return dirs
}

// analyzeLastSessionLogin inspects the tail of u8sdk_pc.log to determine whether
// the most recent game launch had failed login attempts (dataType:6) with zero
// successful character entries (dataType:8) — the exact signature of Yostar PC
// SDK's stuck-token "Verification system service failed (Error code: 400)" loop.
func analyzeLastSessionLogin(logText string) (attempts int, successes int) {
	lines := strings.Split(logText, "\n")
	lastStartIdx := -1
	for i, line := range lines {
		if strings.Contains(line, "HGU8SDKSubmitGameData dataType:7") {
			lastStartIdx = i
		}
	}
	start := 0
	if lastStartIdx >= 0 {
		start = lastStartIdx + 1
	}
	for i := start; i < len(lines); i++ {
		line := lines[i]
		if strings.Contains(line, "HGU8SDKSubmitGameData dataType:6") {
			attempts++
		} else if strings.Contains(line, "HGU8SDKSubmitGameData dataType:8") {
			successes++
		}
	}
	return attempts, successes
}

func readTailBytes(path string, maxBytes int64) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return "", err
	}
	size := st.Size()
	offset := int64(0)
	if size > maxBytes {
		offset = size - maxBytes
	}
	if offset > 0 {
		if _, err := f.Seek(offset, io.SeekStart); err != nil {
			return "", err
		}
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil && len(data) == 0 {
		return "", err
	}
	text := string(data)
	if offset > 0 {
		if nl := strings.IndexByte(text, '\n'); nl >= 0 && nl+1 < len(text) {
			text = text[nl+1:]
		}
	}
	return text, nil
}

func clearDirContents(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(dir, e.Name()))
	}
}

// autoCleanStaleYostarSession clears only temporary HTTPCache entries inside
// the Wine prefix before launching so stale HTTP responses never linger, while
// preserving YoSDK_UserInfo_en so the user stays logged in.
func autoCleanStaleYostarSession(winePrefix string) (bool, string) {
	dirs := findArknightsAppDataDirs(winePrefix)
	for _, appDir := range dirs {
		clearDirContents(filepath.Join(appDir, "HTTPCache"))
	}
	return false, ""
}
