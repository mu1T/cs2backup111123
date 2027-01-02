package webdav

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultHTTPTimeout    = 45 * time.Second
	maxPropfindBodyBytes  = 4 * 1024 * 1024
	maxErrorBodyBytes     = 2048
	defaultMaxGetBytes    = 10 * 1024 * 1024
	maxSnapshotZipBytes   = 128 * 1024 * 1024
	propfindRequestXML    = `<?xml version="1.0" encoding="utf-8"?><d:propfind xmlns:d="DAV:"><d:prop><d:resourcetype/><d:getcontentlength/><d:getlastmodified/><d:getetag/></d:prop></d:propfind>`
)

var (
	// ErrNotFound indicates HTTP 404 from the WebDAV server.
	ErrNotFound = errors.New("webdav resource not found")
	// ErrUnauthorized indicates HTTP 401 authentication failure.
	ErrUnauthorized = errors.New("webdav authentication failed (HTTP 401)")
	// ErrForbidden indicates HTTP 403 permission failure.
	ErrForbidden = errors.New("webdav access forbidden (HTTP 403)")
)

// ClientOptions configures a lightweight WebDAV Client.
type ClientOptions struct {
	EndpointURL       string
	RemotePath        string
	Username          string
	Password          string
	AllowInsecureHTTP bool
	HTTPClient        *http.Client
	Timeout           time.Duration
}

// ResourceInfo describes metadata returned by PROPFIND or HEAD.
type ResourceInfo struct {
	Href         string `json:"href"`
	IsDir        bool   `json:"is_dir"`
	Size         int64  `json:"size"`
	ETag         string `json:"etag,omitempty"`
	LastModified string `json:"last_modified,omitempty"`
}

// ConnectionTestResult summarizes a WebDAV connectivity and authentication probe.
type ConnectionTestResult struct {
	Success          bool   `json:"success"`
	StatusCode       int    `json:"status_code"`
	RemotePathExists bool   `json:"remote_path_exists"`
	LatencyMS        int64  `json:"latency_ms"`
	Server           string `json:"server,omitempty"`
	Message          string `json:"message"`
}

// Client is a lightweight pure-stdlib WebDAV client compatible with Nutstore (坚果云),
// Alist, Nextcloud, and Synology/NAS servers. It never logs Authorization headers or passwords.
type Client struct {
	endpoint   *url.URL
	remotePath string
	username   string
	password   string
	httpClient *http.Client

	dirMu       sync.Mutex
	ensuredDirs map[string]bool
}

// NewClient validates endpoint policy and constructs a new WebDAV Client.
func NewClient(opts ClientOptions) (*Client, error) {
	validatedURL, err := ValidateEndpointURL(opts.EndpointURL, opts.AllowInsecureHTTP)
	if err != nil {
		return nil, err
	}
	parsed, err := url.Parse(validatedURL)
	if err != nil {
		return nil, fmt.Errorf("解析 WebDAV 地址失败: %w", err)
	}
	remotePath, err := NormalizeRemotePath(opts.RemotePath)
	if err != nil {
		return nil, err
	}

	httpCli := opts.HTTPClient
	if httpCli == nil {
		timeout := opts.Timeout
		if timeout <= 0 {
			timeout = defaultHTTPTimeout
		}
		transport := &http.Transport{
			Proxy: http.ProxyFromEnvironment,
			DialContext: (&net.Dialer{
				Timeout:   10 * time.Second,
				KeepAlive: 30 * time.Second,
			}).DialContext,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 30 * time.Second,
			IdleConnTimeout:       60 * time.Second,
			MaxIdleConns:          8,
		}
		httpCli = &http.Client{
			Transport: transport,
			Timeout:   timeout,
		}
	}

	// Copy client wrapper to enforce safe redirect policy without mutating caller's client.
	safeClient := *httpCli
	origCheckRedirect := httpCli.CheckRedirect
	baseHost := strings.ToLower(parsed.Host)
	baseScheme := strings.ToLower(parsed.Scheme)
	username := opts.Username
	password := opts.Password
	safeClient.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("WebDAV 重定向次数过多")
		}
		if baseScheme == "https" && strings.ToLower(req.URL.Scheme) != "https" {
			return errors.New("拒绝从 HTTPS 降级重定向至 HTTP")
		}
		if strings.ToLower(req.URL.Host) != baseHost {
			// Never forward Basic credentials across hosts.
			req.Header.Del("Authorization")
		} else if username != "" || password != "" {
			req.SetBasicAuth(username, password)
		}
		if origCheckRedirect != nil {
			return origCheckRedirect(req, via)
		}
		return nil
	}

	return &Client{
		endpoint:    parsed,
		remotePath:  remotePath,
		username:    username,
		password:    password,
		httpClient:  &safeClient,
		ensuredDirs: make(map[string]bool),
	}, nil
}

// buildURL joins endpoint base path + optional remotePath + relative path with per-segment URL escaping.
func (c *Client) buildURL(includeRemotePath bool, relPath string, trailingSlash bool) (string, error) {
	u := *c.endpoint
	segments := make([]string, 0, 8)

	appendCleanSegments := func(raw string) error {
		trimmed := strings.TrimSpace(raw)
		if trimmed == "" || trimmed == "/" {
			return nil
		}
		if strings.ContainsRune(trimmed, 0) || strings.ContainsRune(trimmed, '\\') {
			return fmt.Errorf("invalid webdav path: %q", raw)
		}
		for _, seg := range strings.Split(trimmed, "/") {
			if seg == "" || seg == "." {
				continue
			}
			if seg == ".." {
				return fmt.Errorf("path traversal rejected in webdav path: %q", raw)
			}
			segments = append(segments, seg)
		}
		return nil
	}

	if err := appendCleanSegments(u.Path); err != nil {
		return "", err
	}
	if includeRemotePath {
		if err := appendCleanSegments(c.remotePath); err != nil {
			return "", err
		}
	}
	if err := appendCleanSegments(relPath); err != nil {
		return "", err
	}

	escaped := make([]string, 0, len(segments))
	raw := make([]string, 0, len(segments))
	for _, seg := range segments {
		escaped = append(escaped, url.PathEscape(seg))
		raw = append(raw, seg)
	}

	if len(segments) == 0 {
		u.Path = "/"
		u.RawPath = "/"
	} else {
		u.Path = "/" + strings.Join(raw, "/")
		u.RawPath = "/" + strings.Join(escaped, "/")
		if trailingSlash {
			u.Path += "/"
			u.RawPath += "/"
		}
	}
	return u.String(), nil
}

func (c *Client) newRequest(ctx context.Context, method, targetURL string, body io.Reader) (*http.Request, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, method, targetURL, body)
	if err != nil {
		return nil, err
	}
	if c.username != "" || c.password != "" {
		req.SetBasicAuth(c.username, c.password)
	}
	req.Header.Set("User-Agent", "CS2Backup-WebDAV/2.5")
	return req, nil
}

func drainAndClose(body io.ReadCloser) {
	if body == nil {
		return
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(body, maxErrorBodyBytes))
	_ = body.Close()
}

func statusToError(method string, statusCode int) error {
	switch statusCode {
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusForbidden:
		return ErrForbidden
	case http.StatusNotFound:
		return ErrNotFound
	default:
		return fmt.Errorf("WebDAV %s 请求失败 (HTTP %d)", method, statusCode)
	}
}

// multistatus XML structures (namespace-agnostic via local element names).
type xmlMultistatus struct {
	Responses []xmlResponse `xml:"response"`
}

type xmlResponse struct {
	Href      string        `xml:"href"`
	Propstats []xmlPropstat `xml:"propstat"`
}

type xmlPropstat struct {
	Status string  `xml:"status"`
	Prop   xmlProp `xml:"prop"`
}

type xmlProp struct {
	ResourceType  xmlResourceType `xml:"resourcetype"`
	ContentLength string          `xml:"getcontentlength"`
	LastModified  string          `xml:"getlastmodified"`
	ETag          string          `xml:"getetag"`
}

type xmlResourceType struct {
	Collection *struct{} `xml:"collection"`
}

func parseMultistatusXML(data []byte) ([]ResourceInfo, error) {
	var ms xmlMultistatus
	if err := xml.Unmarshal(data, &ms); err != nil {
		return nil, fmt.Errorf("解析 WebDAV PROPFIND 响应失败: %w", err)
	}
	out := make([]ResourceInfo, 0, len(ms.Responses))
	for _, r := range ms.Responses {
		info := ResourceInfo{
			Href: strings.TrimSpace(r.Href),
		}
		for _, ps := range r.Propstats {
			// Accept 200 OK propstats (or empty status on minimalist servers).
			if ps.Status != "" && !strings.Contains(ps.Status, " 200 ") && !strings.HasSuffix(ps.Status, " 200") {
				continue
			}
			if ps.Prop.ResourceType.Collection != nil {
				info.IsDir = true
			}
			if szStr := strings.TrimSpace(ps.Prop.ContentLength); szStr != "" {
				if sz, err := strconv.ParseInt(szStr, 10, 64); err == nil && sz >= 0 {
					info.Size = sz
				}
			}
			if lm := strings.TrimSpace(ps.Prop.LastModified); lm != "" {
				info.LastModified = lm
			}
			if et := strings.TrimSpace(ps.Prop.ETag); et != "" {
				info.ETag = et
			}
		}
		out = append(out, info)
	}
	return out, nil
}

// Propfind issues a WebDAV PROPFIND request with Depth "0" or "1".
func (c *Client) Propfind(ctx context.Context, relPath string, depth int) ([]ResourceInfo, int, error) {
	return c.propfindInternal(ctx, true, relPath, depth)
}

func (c *Client) propfindInternal(ctx context.Context, includeRemotePath bool, relPath string, depth int) ([]ResourceInfo, int, error) {
	if depth != 0 && depth != 1 {
		return nil, 0, fmt.Errorf("unsupported PROPFIND depth: %d", depth)
	}
	targetURL, err := c.buildURL(includeRemotePath, relPath, true)
	if err != nil {
		return nil, 0, err
	}
	req, err := c.newRequest(ctx, "PROPFIND", targetURL, strings.NewReader(propfindRequestXML))
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Depth", strconv.Itoa(depth))
	req.Header.Set("Content-Type", "application/xml; charset=utf-8")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, fmt.Errorf("WebDAV PROPFIND 连接失败: %w", sanitizeNetErr(err))
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode == http.StatusMultiStatus || resp.StatusCode == http.StatusOK {
		body, readErr := io.ReadAll(io.LimitReader(resp.Body, maxPropfindBodyBytes+1))
		if readErr != nil {
			return nil, resp.StatusCode, fmt.Errorf("读取 WebDAV PROPFIND 响应失败: %w", readErr)
		}
		if int64(len(body)) > maxPropfindBodyBytes {
			return nil, resp.StatusCode, errors.New("WebDAV PROPFIND 响应体积超出安全限制")
		}
		if len(bytes.TrimSpace(body)) == 0 {
			return []ResourceInfo{}, resp.StatusCode, nil
		}
		items, parseErr := parseMultistatusXML(body)
		if parseErr != nil {
			return nil, resp.StatusCode, parseErr
		}
		return items, resp.StatusCode, nil
	}

	return nil, resp.StatusCode, statusToError("PROPFIND", resp.StatusCode)
}

// Mkcol creates a single collection directory under remote_path.
// Treats 200, 201, 204, and 405 (collection already exists per RFC 4918) as success.
func (c *Client) Mkcol(ctx context.Context, relPath string) error {
	return c.mkcolRaw(ctx, true, relPath)
}

func (c *Client) mkcolRaw(ctx context.Context, includeRemotePath bool, relPath string) error {
	targetURL, err := c.buildURL(includeRemotePath, relPath, true)
	if err != nil {
		return err
	}
	req, err := c.newRequest(ctx, "MKCOL", targetURL, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("WebDAV MKCOL 连接失败: %w", sanitizeNetErr(err))
	}
	defer drainAndClose(resp.Body)

	switch resp.StatusCode {
	case http.StatusCreated, http.StatusOK, http.StatusNoContent, http.StatusMethodNotAllowed:
		return nil
	default:
		return statusToError("MKCOL", resp.StatusCode)
	}
}

// EnsureDir recursively creates remote_path and any relative subdirectories using MKCOL.
// Created prefixes are cached per Client instance to minimize requests (important for Nutstore rate limits).
func (c *Client) EnsureDir(ctx context.Context, relPath string) error {
	// Build full list of segments relative to endpoint root (starting from remotePath).
	var allSegments []string
	if rp := strings.Trim(c.remotePath, "/"); rp != "" {
		allSegments = append(allSegments, strings.Split(rp, "/")...)
	}
	cleanedRel := strings.Trim(strings.ReplaceAll(strings.TrimSpace(relPath), `\`, "/"), "/")
	if cleanedRel != "" && cleanedRel != "." {
		for _, seg := range strings.Split(cleanedRel, "/") {
			if seg == "" || seg == "." {
				continue
			}
			if seg == ".." {
				return fmt.Errorf("path traversal rejected in EnsureDir: %q", relPath)
			}
			allSegments = append(allSegments, seg)
		}
	}

	if len(allSegments) == 0 {
		return nil
	}

	cur := ""
	for _, seg := range allSegments {
		if cur == "" {
			cur = seg
		} else {
			cur = cur + "/" + seg
		}

		c.dirMu.Lock()
		already := c.ensuredDirs[cur]
		c.dirMu.Unlock()
		if already {
			continue
		}

		if err := c.mkcolRaw(ctx, false, cur); err != nil {
			return err
		}

		c.dirMu.Lock()
		c.ensuredDirs[cur] = true
		c.dirMu.Unlock()
	}
	return nil
}

// Head checks whether a resource exists under remote_path.
func (c *Client) Head(ctx context.Context, relPath string) (bool, *ResourceInfo, error) {
	targetURL, err := c.buildURL(true, relPath, false)
	if err != nil {
		return false, nil, err
	}
	req, err := c.newRequest(ctx, http.MethodHead, targetURL, nil)
	if err != nil {
		return false, nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return false, nil, fmt.Errorf("WebDAV HEAD 连接失败: %w", sanitizeNetErr(err))
	}
	defer drainAndClose(resp.Body)

	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		sz := resp.ContentLength
		if sz < 0 {
			sz = 0
		}
		return true, &ResourceInfo{
			Href:         relPath,
			Size:         sz,
			ETag:         resp.Header.Get("ETag"),
			LastModified: resp.Header.Get("Last-Modified"),
		}, nil
	case http.StatusNotFound:
		return false, nil, nil
	default:
		return false, nil, statusToError("HEAD", resp.StatusCode)
	}
}

// Get downloads a resource under remote_path into memory up to maxBytes.
func (c *Client) Get(ctx context.Context, relPath string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 {
		maxBytes = defaultMaxGetBytes
	}
	targetURL, err := c.buildURL(true, relPath, false)
	if err != nil {
		return nil, err
	}
	req, err := c.newRequest(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("WebDAV GET 连接失败: %w", sanitizeNetErr(err))
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return nil, statusToError("GET", resp.StatusCode)
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取 WebDAV 文件失败: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("WebDAV 文件体积超过安全限制 (%d 字节)", maxBytes)
	}
	return data, nil
}

// GetToFile streams a resource under remote_path into dstPath while computing its SHA-256 hex digest.
func (c *Client) GetToFile(ctx context.Context, relPath, dstPath string, maxBytes int64) (string, int64, error) {
	if maxBytes <= 0 {
		maxBytes = maxSnapshotZipBytes
	}
	targetURL, err := c.buildURL(true, relPath, false)
	if err != nil {
		return "", 0, err
	}
	req, err := c.newRequest(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return "", 0, err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", 0, fmt.Errorf("WebDAV 下载连接失败: %w", sanitizeNetErr(err))
	}
	defer drainAndClose(resp.Body)

	if resp.StatusCode != http.StatusOK {
		return "", 0, statusToError("GET", resp.StatusCode)
	}

	f, err := os.Create(dstPath)
	if err != nil {
		return "", 0, fmt.Errorf("创建临时下载文件失败: %w", err)
	}
	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxBytes+1)
	written, copyErr := io.Copy(io.MultiWriter(f, hasher), limited)
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(dstPath)
		return "", 0, fmt.Errorf("下载 WebDAV 文件流失败: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		return "", 0, fmt.Errorf("关闭临时下载文件失败: %w", closeErr)
	}
	if written > maxBytes {
		_ = os.Remove(dstPath)
		return "", 0, fmt.Errorf("WebDAV 下载文件超过安全大小限制 (%d 字节)", maxBytes)
	}
	return hex.EncodeToString(hasher.Sum(nil)), written, nil
}

// Put uploads a byte slice to relPath under remote_path with an explicit Content-Length.
func (c *Client) Put(ctx context.Context, relPath string, data []byte, contentType string) error {
	return c.PutReader(ctx, relPath, bytes.NewReader(data), int64(len(data)), contentType)
}

// PutReader uploads a sized reader to relPath under remote_path.
func (c *Client) PutReader(ctx context.Context, relPath string, r io.Reader, size int64, contentType string) error {
	if parent := path.Dir(strings.Trim(strings.ReplaceAll(relPath, `\`, "/"), "/")); parent != "" && parent != "." && parent != "/" {
		if err := c.EnsureDir(ctx, parent); err != nil {
			return err
		}
	} else {
		if err := c.EnsureDir(ctx, ""); err != nil {
			return err
		}
	}

	targetURL, err := c.buildURL(true, relPath, false)
	if err != nil {
		return err
	}
	req, err := c.newRequest(ctx, http.MethodPut, targetURL, r)
	if err != nil {
		return err
	}
	if size >= 0 {
		req.ContentLength = size
	}
	if strings.TrimSpace(contentType) != "" {
		req.Header.Set("Content-Type", contentType)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("WebDAV PUT 连接失败: %w", sanitizeNetErr(err))
	}
	defer drainAndClose(resp.Body)

	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		return nil
	default:
		return statusToError("PUT", resp.StatusCode)
	}
}

// Delete removes a resource under remote_path. Returns ErrNotFound on HTTP 404.
func (c *Client) Delete(ctx context.Context, relPath string) error {
	targetURL, err := c.buildURL(true, relPath, false)
	if err != nil {
		return err
	}
	req, err := c.newRequest(ctx, http.MethodDelete, targetURL, nil)
	if err != nil {
		return err
	}
	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("WebDAV DELETE 连接失败: %w", sanitizeNetErr(err))
	}
	defer drainAndClose(resp.Body)

	switch resp.StatusCode {
	case http.StatusOK, http.StatusNoContent:
		return nil
	default:
		return statusToError("DELETE", resp.StatusCode)
	}
}

// TestConnection verifies WebDAV endpoint reachability and credentials using PROPFIND Depth 0.
func (c *Client) TestConnection(ctx context.Context) (*ConnectionTestResult, error) {
	start := time.Now()
	_, statusCode, err := c.propfindInternal(ctx, true, "", 0)
	latency := time.Since(start).Milliseconds()

	if err == nil {
		return &ConnectionTestResult{
			Success:          true,
			StatusCode:       statusCode,
			RemotePathExists: true,
			LatencyMS:        latency,
			Message:          "WebDAV 连接成功，远程目录已就绪",
		}, nil
	}

	if errors.Is(err, ErrNotFound) {
		// Remote subfolder may not exist yet on first run; probe endpoint root.
		_, rootStatus, rootErr := c.propfindInternal(ctx, false, "", 0)
		latency = time.Since(start).Milliseconds()
		if rootErr == nil {
			return &ConnectionTestResult{
				Success:          true,
				StatusCode:       rootStatus,
				RemotePathExists: false,
				LatencyMS:        latency,
				Message:          "WebDAV 连接成功，远程同步目录尚未创建（首次同步时将自动创建）",
			}, nil
		}
		res := &ConnectionTestResult{
			Success:          false,
			StatusCode:       rootStatus,
			RemotePathExists: false,
			LatencyMS:        latency,
			Message:          friendlyConnectionErr(rootErr, rootStatus),
		}
		return res, errors.New(res.Message)
	}

	res := &ConnectionTestResult{
		Success:          false,
		StatusCode:       statusCode,
		RemotePathExists: false,
		LatencyMS:        latency,
		Message:          friendlyConnectionErr(err, statusCode),
	}
	return res, errors.New(res.Message)
}

func friendlyConnectionErr(err error, statusCode int) string {
	switch {
	case errors.Is(err, ErrUnauthorized):
		return "WebDAV 认证失败 (HTTP 401)，请检查用户名或应用密码"
	case errors.Is(err, ErrForbidden):
		return "WebDAV 访问被拒绝 (HTTP 403)，请检查目录读写权限"
	case errors.Is(err, ErrNotFound):
		return "WebDAV 服务路径不存在 (HTTP 404)，请检查服务器地址"
	case statusCode > 0:
		return fmt.Sprintf("WebDAV 服务器返回异常状态 (HTTP %d)", statusCode)
	default:
		return fmt.Sprintf("无法连接 WebDAV 服务器: %v", sanitizeNetErr(err))
	}
}

// sanitizeNetErr removes any embedded URL userinfo from net/url errors before returning them.
func sanitizeNetErr(err error) error {
	if err == nil {
		return nil
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if parsed, parseErr := url.Parse(urlErr.URL); parseErr == nil {
			parsed.User = nil
			return fmt.Errorf("%s %s: %v", urlErr.Op, parsed.String(), urlErr.Err)
		}
	}
	return err
}
