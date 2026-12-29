package updater

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	ChannelStable       = "stable"
	ChannelExperimental = "experimental"

	minELFSize     = 1024 * 1024
	maxAssetBytes  = 100 * 1024 * 1024
	requestTimeout = 12 * time.Second
)

// Build-time metadata overridden via -ldflags in release builds.
var (
	AppVersion  = "1.0.0"
	AppChannel  = ChannelStable
	DefaultRepo = "Reeinold/Archknights"
)

// ReleaseInfo describes a selectable GitHub release build.
type ReleaseInfo struct {
	TagName     string
	Name        string
	Channel     string // "stable" or "experimental"
	Prerelease  bool
	HTMLURL     string
	AssetURL    string
	AssetName   string
	ChecksumURL string
	PublishedAt string
}

type ghAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Size               int64  `json:"size"`
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Draft       bool      `json:"draft"`
	Prerelease  bool      `json:"prerelease"`
	HTMLURL     string    `json:"html_url"`
	PublishedAt string    `json:"published_at"`
	Assets      []ghAsset `json:"assets"`
}

// NormalizeChannel coerces any value to "experimental" or "stable".
func NormalizeChannel(ch string) string {
	if strings.EqualFold(strings.TrimSpace(ch), ChannelExperimental) {
		return ChannelExperimental
	}
	return ChannelStable
}

type parsedSemver struct {
	major int
	minor int
	patch int
	pre   []string
	valid bool
}

func parseSemver(raw string) parsedSemver {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	if i := strings.IndexByte(s, '+'); i >= 0 {
		s = s[:i]
	}
	var pre []string
	if i := strings.IndexByte(s, '-'); i >= 0 {
		if preStr := s[i+1:]; preStr != "" {
			pre = strings.Split(preStr, ".")
		}
		s = s[:i]
	}
	parts := strings.Split(s, ".")
	if len(parts) < 1 || len(parts) > 3 {
		return parsedSemver{}
	}
	nums := [3]int{}
	for i := 0; i < len(parts); i++ {
		n, err := strconv.Atoi(parts[i])
		if err != nil || n < 0 {
			return parsedSemver{}
		}
		nums[i] = n
	}
	return parsedSemver{
		major: nums[0],
		minor: nums[1],
		patch: nums[2],
		pre:   pre,
		valid: true,
	}
}

// CompareSemver compares two SemVer 2.0 strings (optional leading "v").
// Returns -1 if a < b, 0 if a == b, +1 if a > b.
func CompareSemver(a, b string) int {
	pa := parseSemver(a)
	pb := parseSemver(b)
	if !pa.valid && !pb.valid {
		return strings.Compare(a, b)
	}
	if !pa.valid {
		return -1
	}
	if !pb.valid {
		return 1
	}
	for _, pair := range [][2]int{{pa.major, pb.major}, {pa.minor, pb.minor}, {pa.patch, pb.patch}} {
		if pair[0] < pair[1] {
			return -1
		}
		if pair[0] > pair[1] {
			return 1
		}
	}
	// Release without prerelease > prerelease of same core version.
	if len(pa.pre) == 0 && len(pb.pre) == 0 {
		return 0
	}
	if len(pa.pre) == 0 {
		return 1
	}
	if len(pb.pre) == 0 {
		return -1
	}
	n := len(pa.pre)
	if len(pb.pre) < n {
		n = len(pb.pre)
	}
	for i := 0; i < n; i++ {
		ia, ea := strconv.Atoi(pa.pre[i])
		ib, eb := strconv.Atoi(pb.pre[i])
		switch {
		case ea == nil && eb == nil:
			if ia < ib {
				return -1
			}
			if ia > ib {
				return 1
			}
		case ea == nil && eb != nil:
			return -1
		case ea != nil && eb == nil:
			return 1
		default:
			if c := strings.Compare(pa.pre[i], pb.pre[i]); c != 0 {
				return c
			}
		}
	}
	switch {
	case len(pa.pre) < len(pb.pre):
		return -1
	case len(pa.pre) > len(pb.pre):
		return 1
	default:
		return 0
	}
}

func isLinuxX86Asset(name string) bool {
	l := strings.ToLower(strings.TrimSpace(name))
	if l == "arknights-linux-launcher" || l == "archknights" {
		return true
	}
	if (strings.HasPrefix(l, "archknights") || strings.HasPrefix(l, "arknights")) &&
		strings.Contains(l, "linux") &&
		(strings.Contains(l, "x86_64") || strings.Contains(l, "amd64")) &&
		(strings.HasSuffix(l, ".tar.gz") || strings.HasSuffix(l, ".tgz")) {
		return true
	}
	return false
}

func pickAssets(assets []ghAsset) (assetURL, assetName, checksumURL string) {
	var fallbackURL, fallbackName string
	for _, a := range assets {
		l := strings.ToLower(strings.TrimSpace(a.Name))
		if l == "sha256sums.txt" || l == "sha256sums" {
			checksumURL = a.BrowserDownloadURL
			continue
		}
		if !isLinuxX86Asset(a.Name) {
			continue
		}
		// Prefer tar.gz release archive over bare binary when both exist.
		if strings.HasSuffix(l, ".tar.gz") || strings.HasSuffix(l, ".tgz") {
			assetURL = a.BrowserDownloadURL
			assetName = a.Name
		} else if fallbackURL == "" {
			fallbackURL = a.BrowserDownloadURL
			fallbackName = a.Name
		}
	}
	if assetURL == "" {
		assetURL = fallbackURL
		assetName = fallbackName
	}
	return assetURL, assetName, checksumURL
}

// SelectRelease picks the best isolated release matching wantChannel.
// Stable strictly ignores prereleases; switching back from an experimental build
// to stable selects the latest stable release so users can safely return.
func SelectRelease(releases []ghRelease, currentVersion, currentChannel, wantChannel string) *ReleaseInfo {
	want := NormalizeChannel(wantChannel)
	onExp := NormalizeChannel(currentChannel) == ChannelExperimental || strings.Contains(currentVersion, "-")

	var best *ReleaseInfo
	for _, r := range releases {
		if r.Draft || r.TagName == "" {
			continue
		}
		if want == ChannelStable && r.Prerelease {
			continue
		}
		assetURL, assetName, checksumURL := pickAssets(r.Assets)
		if assetURL == "" {
			continue
		}

		cmp := CompareSemver(r.TagName, currentVersion)
		eligible := cmp > 0
		if want == ChannelStable && onExp && !r.Prerelease {
			eligible = true
		}
		if !eligible {
			continue
		}

		ch := ChannelStable
		if r.Prerelease {
			ch = ChannelExperimental
		}
		if best == nil || CompareSemver(r.TagName, best.TagName) > 0 {
			best = &ReleaseInfo{
				TagName:     r.TagName,
				Name:        r.Name,
				Channel:     ch,
				Prerelease:  r.Prerelease,
				HTMLURL:     r.HTMLURL,
				AssetURL:    assetURL,
				AssetName:   assetName,
				ChecksumURL: checksumURL,
				PublishedAt: r.PublishedAt,
			}
		}
	}
	return best
}

func makeHTTPClient(proxyURL string) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if p := strings.TrimSpace(proxyURL); p != "" {
		if u, err := url.Parse(p); err == nil {
			tr.Proxy = http.ProxyURL(u)
		}
	}
	return &http.Client{
		Transport: tr,
		Timeout:   requestTimeout,
	}
}

// CheckLatest queries GitHub Releases for repo and returns an update matching wantChannel.
// Returns (nil, nil) when the repository is not yet published (HTTP 404) or already up to date.
func CheckLatest(ctx context.Context, repo, currentVersion, currentChannel, wantChannel, proxyURL string) (*ReleaseInfo, error) {
	repo = strings.TrimSpace(repo)
	if repo == "" {
		return nil, nil
	}
	endpoint := "https://api.github.com/repos/" + repo + "/releases?per_page=15"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Archknights/"+currentVersion)

	client := makeHTTPClient(proxyURL)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, nil
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned HTTP %d", resp.StatusCode)
	}
	var releases []ghRelease
	if err := json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("failed decoding GitHub releases: %w", err)
	}
	return SelectRelease(releases, currentVersion, currentChannel, wantChannel), nil
}

// VerifySHA256 verifies data against the matching entry in a sha256sum file.
// Returns an error if assetName is listed with a mismatched digest, or missing.
func VerifySHA256(data []byte, sumsText, assetName string) error {
	target := strings.TrimSpace(assetName)
	if target == "" {
		return errors.New("empty asset name for SHA-256 check")
	}
	var expected string
	for _, line := range strings.Split(sumsText, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = path.Base(strings.ReplaceAll(name, "\\", "/"))
		if name == target {
			expected = strings.ToLower(fields[0])
			break
		}
	}
	if expected == "" {
		return fmt.Errorf("checksum entry not found for %s", target)
	}
	sum := sha256.Sum256(data)
	got := hex.EncodeToString(sum[:])
	if got != expected {
		return fmt.Errorf("SHA-256 mismatch for %s (got %s, want %s)", target, got, expected)
	}
	return nil
}

func isELF(data []byte) bool {
	return len(data) >= minELFSize &&
		data[0] == 0x7f && data[1] == 'E' && data[2] == 'L' && data[3] == 'F'
}

func isExpectedBinaryName(name string) bool {
	base := strings.ToLower(path.Base(strings.ReplaceAll(name, "\\", "/")))
	return base == "arknights-linux-launcher" ||
		base == "archknights" ||
		base == "arknights-en-linux-launcher"
}

// ExtractBinaryFromAsset extracts and validates the Linux ELF binary from a release asset.
func ExtractBinaryFromAsset(assetName string, raw []byte) ([]byte, error) {
	l := strings.ToLower(strings.TrimSpace(assetName))
	if strings.HasSuffix(l, ".tar.gz") || strings.HasSuffix(l, ".tgz") {
		gz, err := gzip.NewReader(bytes.NewReader(raw))
		if err != nil {
			return nil, fmt.Errorf("invalid gzip archive: %w", err)
		}
		defer gz.Close()

		tr := tar.NewReader(gz)
		for {
			hdr, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return nil, fmt.Errorf("invalid tar archive: %w", err)
			}
			if hdr.Typeflag != tar.TypeReg {
				continue
			}
			if !isExpectedBinaryName(hdr.Name) {
				continue
			}
			data, err := io.ReadAll(io.LimitReader(tr, maxAssetBytes))
			if err != nil {
				return nil, fmt.Errorf("failed reading binary from archive: %w", err)
			}
			if !isELF(data) {
				return nil, fmt.Errorf("archive binary %s is not a valid Linux ELF executable", hdr.Name)
			}
			return data, nil
		}
		return nil, errors.New("no Archknights ELF executable found inside release archive")
	}

	if !isELF(raw) {
		return nil, errors.New("downloaded asset is not a valid Linux ELF executable")
	}
	return raw, nil
}

func downloadBytes(ctx context.Context, client *http.Client, rawURL string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Archknights/"+AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("download exceeds size limit (%d bytes)", limit)
	}
	return data, nil
}

// DownloadAndInstall downloads rel, verifies SHA-256 when published, validates
// the ELF executable, and atomically replaces targetExePath.
func DownloadAndInstall(ctx context.Context, rel *ReleaseInfo, targetExePath, proxyURL string) error {
	if rel == nil || rel.AssetURL == "" {
		return errors.New("no release asset URL available")
	}
	if targetExePath == "" {
		return errors.New("empty target executable path")
	}

	// Pre-flight write check before downloading up to 100 MB so system-managed
	// installs (e.g. /usr/bin via pacman -U) fail fast with an actionable hint.
	probe, err := os.CreateTemp(filepath.Dir(targetExePath), ".archknights-update-probe-*")
	if err != nil {
		return fmt.Errorf("cannot self-update %s (directory not writable — if installed via pacman/package manager, update with pacman -U): %w", targetExePath, err)
	}
	probeName := probe.Name()
	_ = probe.Close()
	_ = os.Remove(probeName)

	client := makeHTTPClient(proxyURL)
	client.Timeout = 2 * time.Minute

	raw, err := downloadBytes(ctx, client, rel.AssetURL, maxAssetBytes)
	if err != nil {
		return fmt.Errorf("download failed: %w", err)
	}
	if rel.ChecksumURL != "" {
		sums, err := downloadBytes(ctx, client, rel.ChecksumURL, 1024*1024)
		if err != nil {
			return fmt.Errorf("checksum download failed: %w", err)
		}
		if err := VerifySHA256(raw, string(sums), rel.AssetName); err != nil {
			return err
		}
	}
	bin, err := ExtractBinaryFromAsset(rel.AssetName, raw)
	if err != nil {
		return err
	}

	tmpPath := targetExePath + ".update.tmp"
	if err := os.WriteFile(tmpPath, bin, 0o755); err != nil {
		return fmt.Errorf("failed writing update binary: %w", err)
	}
	if err := os.Rename(tmpPath, targetExePath); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("failed replacing executable: %w", err)
	}
	return nil
}
