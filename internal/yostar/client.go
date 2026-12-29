package yostar

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultAPIBaseURL  = "https://api-launcher-en.yo-star.com"
	DefaultGameTag     = "Arknights_EN"
	DefaultLauncherVer = "1.8.1"
	DefaultAuthSalt    = "DE7108E9B2842FD460F4777702727869"
	OfficialWebsiteURL = "https://www.arknights.global/"
)

// AuthHead preserves exact JSON key order expected by Yostar's API signer:
// {"game_tag":"Arknights_EN","time":...,"version":"1.8.1"}
type AuthHead struct {
	GameTag string `json:"game_tag"`
	Time    int64  `json:"time"`
	Version string `json:"version"`
}

type AuthEnvelope struct {
	Head AuthHead `json:"head"`
	Sign string   `json:"sign"`
}

// BuildAuthHeader generates the exact Authorization header used by Arknights_EN_Gamelauncher.
func BuildAuthHeader(gameTag, version, salt, body string, nowUnix int64) (string, error) {
	head := AuthHead{
		GameTag: gameTag,
		Time:    nowUnix,
		Version: version,
	}
	headBytes, err := json.Marshal(head)
	if err != nil {
		return "", err
	}
	signInput := string(headBytes) + body + salt
	sum := md5.Sum([]byte(signInput))
	env := AuthEnvelope{
		Head: head,
		Sign: hex.EncodeToString(sum[:]),
	}
	out, err := json.Marshal(env)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// FlexibleInt64 parses either a JSON number or a quoted decimal string.
type FlexibleInt64 int64

func (f *FlexibleInt64) UnmarshalJSON(b []byte) error {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		*f = 0
		return nil
	}
	if strings.HasPrefix(s, "\"") && strings.HasSuffix(s, "\"") {
		unq, err := strconv.Unquote(s)
		if err != nil {
			return err
		}
		if unq == "" {
			*f = 0
			return nil
		}
		v, err := strconv.ParseInt(unq, 10, 64)
		if err != nil {
			return err
		}
		*f = FlexibleInt64(v)
		return nil
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return err
	}
	*f = FlexibleInt64(v)
	return nil
}

type APIResponse[T any] struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Msg     string `json:"msg"`
	Data    T      `json:"data"`
}

type BaseConfig struct {
	LauncherBackgroundImg      string `json:"launcher_background_img"`
	LauncherBackgroundImgCRC64 string `json:"launcher_background_img_crc64"`
	ConfigOpen                 bool   `json:"config_open"`
	CopyrightInformation       string `json:"copyright_information"`
	PrivacyPolicy              string `json:"privacy_policy"`
	UserAgreement              string `json:"user_agreement"`
	NoticePopOpen              bool   `json:"notice_pop_open"`
	NoticeContent              string `json:"notice_content"`
	ExitLauncherOpen           bool   `json:"exit_launcher_open"`
}

type GameConfig struct {
	GameLatestVersion   string   `json:"game_latest_version"`
	GameLowestVersion   string   `json:"game_lowest_version"`
	GameLatestFilePath  string   `json:"game_latest_file_path"`
	GameStartExeName    string   `json:"game_start_exe_name"`
	GameStartParams     []string `json:"game_start_params"`
	GameUninstallScript string   `json:"game_uninstall_script"`
	DecompressionSize   string   `json:"decompression_size"`
}

type CDNConfig struct {
	PrimaryCDN string `json:"primary_cdn"`
	BackupCDN  string `json:"back_up_cdn"`
}

type ManifestURLResp struct {
	URL string `json:"url"`
}

type ManifestFileItem struct {
	Path string        `json:"path"`
	Size FlexibleInt64 `json:"size"`
	Hash string        `json:"hash"`
}

type RemoteManifest struct {
	Source string             `json:"source"`
	File   []ManifestFileItem `json:"file"`
}

type BannerItem struct {
	BannerImg string `json:"banner_img"`
	JumpURL   string `json:"jump_url"`
}

type NewsRow struct {
	PublishTime json.RawMessage `json:"publishTime"`
	Link        string          `json:"link"`
	Title       string          `json:"title"`
}

type NewsCategory struct {
	TypeLabel string    `json:"typeLabel"`
	Rows      []NewsRow `json:"rows"`
}

type OperationsResource struct {
	OperationsResourceOpen bool         `json:"operations_resource_open"`
	BannerLoop             bool         `json:"banner_loop"`
	TimeInterval           int          `json:"time_interval"`
	OperationsBannerList   []BannerItem `json:"operations_banner_list"`
	NewsList               struct {
		Code int `json:"code"`
		Data struct {
			News []NewsCategory `json:"news"`
		} `json:"data"`
	} `json:"news_list"`
}

type SocialMediaItem struct {
	Channel string `json:"social_media_channel"`
	JumpURL string `json:"jump_url"`
	QRImg   string `json:"qr_img"`
}

type SocialMediaResource struct {
	SocialMediaResourceOpen bool              `json:"social_media_resource_open"`
	SocialMediaResourceList []SocialMediaItem `json:"social_media_resource_list"`
}

// Client communicates with Yostar's official Arknights EN launcher backend.
type Client struct {
	BaseURL    string
	GameTag    string
	Version    string
	Salt       string
	mu         sync.RWMutex
	HTTPClient *http.Client
}

func NewClient() *Client {
	return &Client{
		BaseURL: DefaultAPIBaseURL,
		GameTag: DefaultGameTag,
		Version: DefaultLauncherVer,
		Salt:    DefaultAuthSalt,
		HTTPClient: &http.Client{
			Timeout: 45 * time.Second,
		},
	}
}

func (c *Client) httpClient() *http.Client {
	c.mu.RLock()
	hc := c.HTTPClient
	c.mu.RUnlock()
	if hc == nil {
		return http.DefaultClient
	}
	return hc
}

// Do executes req using the client's current HTTPClient safely under concurrent SetProxy updates.
func (c *Client) Do(req *http.Request) (*http.Response, error) {
	return c.httpClient().Do(req)
}

// Transport returns the client's current HTTP RoundTripper safely.
func (c *Client) Transport() http.RoundTripper {
	return c.httpClient().Transport
}

func (c *Client) SetProxy(proxyURL string) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	if strings.TrimSpace(proxyURL) != "" {
		if parsed, err := url.Parse(proxyURL); err == nil {
			transport.Proxy = http.ProxyURL(parsed)
		}
	} else {
		transport.Proxy = http.ProxyFromEnvironment
	}
	next := &http.Client{
		Timeout:   45 * time.Second,
		Transport: transport,
	}
	c.mu.Lock()
	c.HTTPClient = next
	c.mu.Unlock()
}

func (c *Client) getSignedJSON(ctx context.Context, endpoint string, out any) error {
	fullURL := strings.TrimRight(c.BaseURL, "/") + endpoint
	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fullURL, nil)
		if err != nil {
			return err
		}
		authHeader, err := BuildAuthHeader(c.GameTag, c.Version, c.Salt, "", time.Now().Unix())
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json;charset=UTF-8")
		req.Header.Set("Authorization", authHeader)
		req.Header.Set("User-Agent", "Arknights_EN_Gamelauncher/"+c.Version)
		req.Header.Set("Cache-Control", "no-cache")
		req.Header.Set("Pragma", "no-cache")

		resp, err := c.Do(req)
		if err != nil {
			lastErr = err
			if attempt == 0 && ctx.Err() == nil {
				time.Sleep(600 * time.Millisecond)
				continue
			}
			return err
		}
		body, rerr := io.ReadAll(resp.Body)
		resp.Body.Close()
		if rerr != nil {
			lastErr = rerr
			if attempt == 0 && ctx.Err() == nil {
				time.Sleep(600 * time.Millisecond)
				continue
			}
			return rerr
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return fmt.Errorf("HTTP %d from %s: %s", resp.StatusCode, endpoint, string(body))
		}
		if err := json.Unmarshal(body, out); err != nil {
			return fmt.Errorf("decode %s: %w", endpoint, err)
		}
		return nil
	}
	return lastErr
}

func (c *Client) GetBaseConfig(ctx context.Context) (*BaseConfig, error) {
	var resp APIResponse[BaseConfig]
	if err := c.getSignedJSON(ctx, "/api/launcher/base/config", &resp); err != nil {
		return nil, err
	}
	if resp.Code != 200 {
		return nil, fmt.Errorf("base config API error (%d): %s%s", resp.Code, resp.Message, resp.Msg)
	}
	return &resp.Data, nil
}

func (c *Client) GetGameConfig(ctx context.Context) (*GameConfig, error) {
	var resp APIResponse[GameConfig]
	if err := c.getSignedJSON(ctx, "/api/launcher/game/config", &resp); err != nil {
		return nil, err
	}
	if resp.Code != 200 {
		return nil, fmt.Errorf("game config API error (%d): %s%s", resp.Code, resp.Message, resp.Msg)
	}
	return &resp.Data, nil
}

func (c *Client) GetCDNConfig(ctx context.Context) (*CDNConfig, error) {
	var resp APIResponse[CDNConfig]
	if err := c.getSignedJSON(ctx, "/api/launcher/advanced/game/download/cdn", &resp); err != nil {
		return nil, err
	}
	if resp.Code != 200 {
		return nil, fmt.Errorf("cdn config API error (%d): %s%s", resp.Code, resp.Message, resp.Msg)
	}
	return &resp.Data, nil
}

func (c *Client) GetOperationsResource(ctx context.Context) (*OperationsResource, error) {
	var resp APIResponse[OperationsResource]
	if err := c.getSignedJSON(ctx, "/api/launcher/operations/resource", &resp); err != nil {
		return nil, err
	}
	if resp.Code != 200 {
		return nil, fmt.Errorf("operations API error (%d): %s%s", resp.Code, resp.Message, resp.Msg)
	}
	return &resp.Data, nil
}

func (c *Client) GetSocialMediaResource(ctx context.Context) (*SocialMediaResource, error) {
	var resp APIResponse[SocialMediaResource]
	if err := c.getSignedJSON(ctx, "/api/launcher/social/media/resource", &resp); err != nil {
		return nil, err
	}
	if resp.Code != 200 {
		return nil, fmt.Errorf("social media API error (%d): %s%s", resp.Code, resp.Message, resp.Msg)
	}
	return &resp.Data, nil
}

func (c *Client) GetManifestURL(ctx context.Context, version, filePath string) (string, error) {
	q := url.Values{}
	q.Set("version", version)
	q.Set("file_path", filePath)
	endpoint := "/api/launcher/game/config/json?" + q.Encode()

	var resp APIResponse[ManifestURLResp]
	if err := c.getSignedJSON(ctx, endpoint, &resp); err != nil {
		return "", err
	}
	if resp.Code != 200 {
		return "", fmt.Errorf("manifest url API error (%d): %s%s", resp.Code, resp.Message, resp.Msg)
	}
	if resp.Data.URL == "" {
		return "", fmt.Errorf("empty manifest url returned for version=%s", version)
	}
	sep := "?"
	if strings.Contains(resp.Data.URL, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%snocache=%d", resp.Data.URL, sep, time.Now().UnixMilli()), nil
}

func (c *Client) FetchManifest(ctx context.Context, version, filePath string) (*RemoteManifest, string, error) {
	manifestURL, err := c.GetManifestURL(ctx, version, filePath)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, manifestURL, nil)
	if err != nil {
		return nil, manifestURL, err
	}
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := c.Do(req)
	if err != nil {
		return nil, manifestURL, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, manifestURL, fmt.Errorf("manifest download HTTP %d", resp.StatusCode)
	}
	var manifest RemoteManifest
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return nil, manifestURL, fmt.Errorf("decode manifest: %w", err)
	}
	return &manifest, manifestURL, nil
}

// CompareVersions compares dot-separated version strings (returns -1, 0, or 1).
func CompareVersions(v1, v2 string) int {
	a1 := strings.Split(strings.TrimSpace(v1), ".")
	a2 := strings.Split(strings.TrimSpace(v2), ".")
	n := len(a1)
	if len(a2) > n {
		n = len(a2)
	}
	for i := 0; i < n; i++ {
		var n1, n2 int
		if i < len(a1) {
			n1, _ = strconv.Atoi(a1[i])
		}
		if i < len(a2) {
			n2, _ = strconv.Atoi(a2[i])
		}
		if n1 > n2 {
			return 1
		}
		if n1 < n2 {
			return -1
		}
	}
	return 0
}
