package webdav

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"path"
	"strings"

	"cs2backup/internal/store"
)

const (
	// ConfigStoreKey is the key inside config.json managed via store.ConfigStore.
	ConfigStoreKey = "webdav_settings"
	// DefaultRemotePath is the default collection folder created under the WebDAV endpoint.
	DefaultRemotePath = "/cs2backup"
)

// ErrInsecureHTTPNotAllowed is returned when an http:// WebDAV URL is used without allow_insecure_http=true.
var ErrInsecureHTTPNotAllowed = errors.New("默认仅允许 HTTPS 连接；如确需连接局域网 HTTP NAS，请开启允许不安全 HTTP 选项")

// StoredConfig is the on-disk representation saved under "webdav_settings" in config.json.
// Plaintext passwords are NEVER persisted in this struct.
type StoredConfig struct {
	Enabled           bool   `json:"enabled"`
	EndpointURL       string `json:"endpoint_url"`
	RemotePath        string `json:"remote_path"`
	Username          string `json:"username"`
	EncryptedPassword string `json:"encrypted_password,omitempty"`
	AllowInsecureHTTP bool   `json:"allow_insecure_http"`
	LastSyncAt        string `json:"last_sync_at,omitempty"`
	LastSyncSummary   string `json:"last_sync_summary,omitempty"`
}

// ConfigView is the safe view exposed to the frontend. It NEVER includes plaintext or ciphertext passwords.
type ConfigView struct {
	Enabled           bool   `json:"enabled"`
	EndpointURL       string `json:"endpoint_url"`
	RemotePath        string `json:"remote_path"`
	Username          string `json:"username"`
	HasPassword       bool   `json:"has_password"`
	AllowInsecureHTTP bool   `json:"allow_insecure_http"`
	LastSyncAt        string `json:"last_sync_at"`
	LastSyncSummary   string `json:"last_sync_summary"`
}

// SaveConfigRequest carries WebDAV settings submitted by the UI or tests.
type SaveConfigRequest struct {
	Enabled           bool   `json:"enabled"`
	EndpointURL       string `json:"endpoint_url"`
	RemotePath        string `json:"remote_path"`
	Username          string `json:"username"`
	Password          string `json:"password,omitempty"`
	ClearPassword     bool   `json:"clear_password,omitempty"`
	AllowInsecureHTTP bool   `json:"allow_insecure_http"`
}

// ResolvedConnection holds validated connection parameters ready to construct a WebDAV Client.
type ResolvedConnection struct {
	EndpointURL       string
	RemotePath        string
	Username          string
	Password          string
	AllowInsecureHTTP bool
}

// ToView converts StoredConfig into a frontend-safe ConfigView without exposing credentials.
func (c *StoredConfig) ToView() *ConfigView {
	if c == nil {
		return &ConfigView{
			RemotePath: DefaultRemotePath,
		}
	}
	rp := c.RemotePath
	if strings.TrimSpace(rp) == "" {
		rp = DefaultRemotePath
	}
	return &ConfigView{
		Enabled:           c.Enabled,
		EndpointURL:       c.EndpointURL,
		RemotePath:        rp,
		Username:          c.Username,
		HasPassword:       strings.TrimSpace(c.EncryptedPassword) != "",
		AllowInsecureHTTP: c.AllowInsecureHTTP,
		LastSyncAt:        c.LastSyncAt,
		LastSyncSummary:   c.LastSyncSummary,
	}
}

// NormalizeRemotePath validates and cleans a WebDAV remote folder path (e.g. "/cs2backup").
func NormalizeRemotePath(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return DefaultRemotePath, nil
	}
	if strings.ContainsRune(trimmed, 0) {
		return "", errors.New("远程路径包含非法空字符")
	}
	replaced := strings.ReplaceAll(trimmed, `\`, "/")
	for _, seg := range strings.Split(replaced, "/") {
		if seg == ".." {
			return "", errors.New("远程路径不允许包含 .. 路径穿越")
		}
	}
	cleaned := path.Clean("/" + replaced)
	if cleaned == "." || cleaned == "" {
		return DefaultRemotePath, nil
	}
	return cleaned, nil
}

// ValidateEndpointURL validates scheme, host, userinfo prohibition, and HTTPS enforcement.
func ValidateEndpointURL(rawURL string, allowInsecureHTTP bool) (string, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", errors.New("WebDAV 服务器地址不能为空")
	}
	if strings.ContainsRune(trimmed, 0) {
		return "", errors.New("WebDAV 服务器地址包含非法字符")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", fmt.Errorf("WebDAV 服务器地址格式无效: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https":
		// Always allowed.
	case "http":
		if !allowInsecureHTTP {
			return "", ErrInsecureHTTPNotAllowed
		}
	default:
		return "", fmt.Errorf("不支持的 WebDAV 协议 %q（仅支持 https:// 或显式允许的 http://）", u.Scheme)
	}
	if strings.TrimSpace(u.Host) == "" {
		return "", errors.New("WebDAV 服务器地址缺少主机名")
	}
	if u.User != nil {
		return "", errors.New("WebDAV 地址不能包含内嵌用户名或密码，请使用单独的凭据输入框")
	}
	if u.RawQuery != "" || u.Fragment != "" {
		return "", errors.New("WebDAV 服务器地址不能包含查询参数或锚点")
	}
	u.Scheme = scheme
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawPath = ""
	return u.String(), nil
}

// LoadStoredConfig reads "webdav_settings" from ConfigStore via ReadRaw.
func LoadStoredConfig(cs *store.ConfigStore) (*StoredConfig, error) {
	cfg := &StoredConfig{
		RemotePath: DefaultRemotePath,
	}
	if cs == nil {
		return cfg, nil
	}
	raw, err := cs.ReadRaw()
	if err != nil {
		return cfg, err
	}
	val, ok := raw[ConfigStoreKey]
	if !ok || val == nil {
		return cfg, nil
	}
	encoded, err := json.Marshal(val)
	if err != nil {
		return cfg, err
	}
	if err := json.Unmarshal(encoded, cfg); err != nil {
		return &StoredConfig{RemotePath: DefaultRemotePath}, err
	}
	if strings.TrimSpace(cfg.RemotePath) == "" {
		cfg.RemotePath = DefaultRemotePath
	}
	return cfg, nil
}

// LoadConfigView loads the frontend-safe ConfigView from ConfigStore.
func LoadConfigView(cs *store.ConfigStore) (*ConfigView, error) {
	cfg, err := LoadStoredConfig(cs)
	if err != nil {
		return nil, err
	}
	return cfg.ToView(), nil
}

// SaveConfig validates and persists WebDAV configuration via ConfigStore.Update.
// Passwords are encrypted with the active SecretProtector and NEVER stored in plaintext.
func SaveConfig(cs *store.ConfigStore, req SaveConfigRequest) (*ConfigView, error) {
	if cs == nil {
		return nil, errors.New("config store not initialized")
	}

	existing, err := LoadStoredConfig(cs)
	if err != nil {
		return nil, fmt.Errorf("读取已有 WebDAV 配置失败: %w", err)
	}

	endpoint := strings.TrimSpace(req.EndpointURL)
	if req.Enabled || endpoint != "" {
		endpoint, err = ValidateEndpointURL(endpoint, req.AllowInsecureHTTP)
		if err != nil {
			return nil, err
		}
	}

	remotePath, err := NormalizeRemotePath(req.RemotePath)
	if err != nil {
		return nil, err
	}

	encPassword := existing.EncryptedPassword
	if req.ClearPassword {
		encPassword = ""
	} else if req.Password != "" {
		protected, protErr := ProtectSecret(req.Password)
		if protErr != nil {
			return nil, fmt.Errorf("加密 WebDAV 密码失败: %w", protErr)
		}
		encPassword = protected
	}

	updated := StoredConfig{
		Enabled:           req.Enabled,
		EndpointURL:       endpoint,
		RemotePath:        remotePath,
		Username:          strings.TrimSpace(req.Username),
		EncryptedPassword: encPassword,
		AllowInsecureHTTP: req.AllowInsecureHTTP,
		LastSyncAt:        existing.LastSyncAt,
		LastSyncSummary:   existing.LastSyncSummary,
	}

	if err := cs.Update(func(raw map[string]interface{}) error {
		raw[ConfigStoreKey] = updated
		return nil
	}); err != nil {
		return nil, fmt.Errorf("保存 WebDAV 配置失败: %w", err)
	}

	return updated.ToView(), nil
}

// UpdateSyncStatus updates only last_sync_at and last_sync_summary inside "webdav_settings".
func UpdateSyncStatus(cs *store.ConfigStore, lastSyncAt, summary string) error {
	if cs == nil {
		return nil
	}
	return cs.Update(func(raw map[string]interface{}) error {
		cfg := StoredConfig{RemotePath: DefaultRemotePath}
		if val, ok := raw[ConfigStoreKey]; ok && val != nil {
			if encoded, err := json.Marshal(val); err == nil {
				_ = json.Unmarshal(encoded, &cfg)
			}
		}
		cfg.LastSyncAt = lastSyncAt
		cfg.LastSyncSummary = summary
		raw[ConfigStoreKey] = cfg
		return nil
	})
}

func normalizedEndpointOrigin(rawURL string) (scheme, host string, ok bool) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return "", "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", "", false
	}
	scheme = strings.ToLower(strings.TrimSpace(u.Scheme))
	hostname := strings.ToLower(strings.TrimSpace(u.Hostname()))
	if scheme == "" || hostname == "" {
		return "", "", false
	}
	port := strings.TrimSpace(u.Port())
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host = net.JoinHostPort(hostname, port)
	} else {
		host = hostname
	}
	return scheme, host, true
}

func sameEndpointOrigin(urlA, urlB string) bool {
	schemeA, hostA, okA := normalizedEndpointOrigin(urlA)
	schemeB, hostB, okB := normalizedEndpointOrigin(urlB)
	return okA && okB && schemeA == schemeB && hostA == hostB
}

// ResolveConnectionForTest merges unsaved request inputs with saved credentials (when password is left blank)
// and validates the resulting connection without modifying config.json.
// Stored passwords are ONLY reused when req.EndpointURL is empty or matches the saved endpoint's
// normalized (scheme, host), preventing cross-host or HTTPS->HTTP credential leakage.
func ResolveConnectionForTest(cs *store.ConfigStore, req SaveConfigRequest) (*ResolvedConnection, error) {
	existing, err := LoadStoredConfig(cs)
	if err != nil {
		return nil, fmt.Errorf("读取已有 WebDAV 配置失败: %w", err)
	}

	endpoint := strings.TrimSpace(req.EndpointURL)
	allowInsecure := req.AllowInsecureHTTP
	if endpoint == "" {
		endpoint = strings.TrimSpace(existing.EndpointURL)
		allowInsecure = existing.AllowInsecureHTTP
	}

	validatedEndpoint, err := ValidateEndpointURL(endpoint, allowInsecure)
	if err != nil {
		return nil, err
	}

	rawRemotePath := strings.TrimSpace(req.RemotePath)
	if rawRemotePath == "" {
		rawRemotePath = existing.RemotePath
	}
	remotePath, err := NormalizeRemotePath(rawRemotePath)
	if err != nil {
		return nil, err
	}

	username := strings.TrimSpace(req.Username)
	if username == "" && strings.TrimSpace(req.EndpointURL) == "" {
		username = strings.TrimSpace(existing.Username)
	}

	canReuseStoredPassword := strings.TrimSpace(req.EndpointURL) == "" ||
		sameEndpointOrigin(validatedEndpoint, existing.EndpointURL)

	password := ""
	if req.ClearPassword {
		password = ""
	} else if req.Password != "" {
		password = req.Password
	} else if canReuseStoredPassword && strings.TrimSpace(existing.EncryptedPassword) != "" {
		plain, decErr := UnprotectSecret(existing.EncryptedPassword)
		if decErr != nil {
			return nil, fmt.Errorf("解密已保存的 WebDAV 密码失败: %w", decErr)
		}
		password = plain
	}

	return &ResolvedConnection{
		EndpointURL:       validatedEndpoint,
		RemotePath:        remotePath,
		Username:          username,
		Password:          password,
		AllowInsecureHTTP: allowInsecure,
	}, nil
}

// ResolveSavedConnection loads and decrypts the persisted WebDAV connection settings.
func ResolveSavedConnection(cs *store.ConfigStore, requireEnabled bool) (*ResolvedConnection, error) {
	cfg, err := LoadStoredConfig(cs)
	if err != nil {
		return nil, fmt.Errorf("读取 WebDAV 配置失败: %w", err)
	}
	if requireEnabled && !cfg.Enabled {
		return nil, errors.New("WebDAV 云同步尚未启用，请先在设置中启用并保存")
	}
	validatedEndpoint, err := ValidateEndpointURL(cfg.EndpointURL, cfg.AllowInsecureHTTP)
	if err != nil {
		return nil, err
	}
	remotePath, err := NormalizeRemotePath(cfg.RemotePath)
	if err != nil {
		return nil, err
	}

	password := ""
	if strings.TrimSpace(cfg.EncryptedPassword) != "" {
		plain, decErr := UnprotectSecret(cfg.EncryptedPassword)
		if decErr != nil {
			return nil, fmt.Errorf("解密 WebDAV 密码失败: %w", decErr)
		}
		password = plain
	}

	return &ResolvedConnection{
		EndpointURL:       validatedEndpoint,
		RemotePath:        remotePath,
		Username:          strings.TrimSpace(cfg.Username),
		Password:          password,
		AllowInsecureHTTP: cfg.AllowInsecureHTTP,
	}, nil
}

// DiagnosticSummary returns a strictly redacted summary safe for diagnostic bundle exports.
// It exposes ONLY enabled, configured, and last_sync_at — never endpoint URL, username, or secrets.
func DiagnosticSummary(cs *store.ConfigStore) map[string]interface{} {
	cfg, err := LoadStoredConfig(cs)
	if err != nil || cfg == nil {
		return map[string]interface{}{
			"enabled":      false,
			"configured":   false,
			"last_sync_at": "",
		}
	}
	return map[string]interface{}{
		"enabled":      cfg.Enabled,
		"configured":   strings.TrimSpace(cfg.EndpointURL) != "",
		"last_sync_at": cfg.LastSyncAt,
	}
}
