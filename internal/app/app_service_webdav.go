package app

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"cs2backup/internal/backup"
	"cs2backup/internal/logger"
	"cs2backup/internal/webdav"
)

const (
	webdavTestTimeout    = 20 * time.Second
	webdavPreviewTimeout = 30 * time.Second
	webdavSyncTimeout    = 5 * time.Minute
)

var (
	webdavSyncLocks       sync.Map // *AppService -> *sync.Mutex
	webdavTestHTTPClients sync.Map // *AppService -> *http.Client
)

func (s *AppService) lockWebDAVSync() func() {
	actual, _ := webdavSyncLocks.LoadOrStore(s, &sync.Mutex{})
	mu := actual.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (s *AppService) webdavHTTPClient() *http.Client {
	if val, ok := webdavTestHTTPClients.Load(s); ok {
		if cli, ok := val.(*http.Client); ok {
			return cli
		}
	}
	return nil
}

// SetWebDAVHTTPClientForTesting injects a custom *http.Client for WebDAV operations on this AppService
// (e.g., httptest.NewTLSServer().Client()) and returns a restore callback.
func (s *AppService) SetWebDAVHTTPClientForTesting(client *http.Client) func() {
	prev, hadPrev := webdavTestHTTPClients.Load(s)
	if client == nil {
		webdavTestHTTPClients.Delete(s)
	} else {
		webdavTestHTTPClients.Store(s, client)
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			if hadPrev {
				webdavTestHTTPClients.Store(s, prev)
			} else {
				webdavTestHTTPClients.Delete(s)
			}
		})
	}
}

func (s *AppService) webdavBackupPath() string {
	s.mu.RLock()
	bkSvc := s.backupService
	cfgDir := s.configDir
	s.mu.RUnlock()

	if bkSvc != nil {
		if bp := strings.TrimSpace(bkSvc.GetBackupPath()); bp != "" {
			return bp
		}
	}
	return backup.DefaultBackupPath(cfgDir)
}

// GetWebDAVConfig returns the frontend-safe WebDAV configuration view.
// It NEVER returns plaintext or encrypted passwords.
func (s *AppService) GetWebDAVConfig() (*webdav.ConfigView, error) {
	s.mu.RLock()
	cs := s.cfgStore
	s.mu.RUnlock()
	if cs == nil {
		return nil, fmt.Errorf("config store not initialized")
	}
	return webdav.LoadConfigView(cs)
}

// SaveWebDAVConfig validates and persists WebDAV configuration with DPAPI password protection.
func (s *AppService) SaveWebDAVConfig(req webdav.SaveConfigRequest) (*webdav.ConfigView, error) {
	s.mu.RLock()
	cs := s.cfgStore
	s.mu.RUnlock()
	if cs == nil {
		return nil, fmt.Errorf("config store not initialized")
	}

	view, err := webdav.SaveConfig(cs, req)
	if err != nil {
		s.EmitStructuredLog(logger.LevelError, "webdav", "config", fmt.Sprintf("保存 WebDAV 云同步配置失败: %v", err), nil)
		return nil, err
	}

	s.EmitStructuredLog(
		logger.LevelSuccess,
		"webdav",
		"config",
		fmt.Sprintf("WebDAV 云同步配置已保存（启用: %v，已配置密码: %v，允许 HTTP: %v）",
			view.Enabled, view.HasPassword, view.AllowInsecureHTTP),
		nil,
	)
	return view, nil
}

// TestWebDAVConnection tests connectivity and authentication using unsaved form inputs,
// falling back to the stored encrypted password when Password is left blank.
func (s *AppService) TestWebDAVConnection(req webdav.SaveConfigRequest) (*webdav.ConnectionTestResult, error) {
	s.mu.RLock()
	cs := s.cfgStore
	s.mu.RUnlock()

	conn, err := webdav.ResolveConnectionForTest(cs, req)
	if err != nil {
		s.EmitStructuredLog(logger.LevelError, "webdav", "test", fmt.Sprintf("WebDAV 配置校验失败: %v", err), nil)
		return nil, err
	}

	client, err := webdav.NewClient(webdav.ClientOptions{
		EndpointURL:       conn.EndpointURL,
		RemotePath:        conn.RemotePath,
		Username:          conn.Username,
		Password:          conn.Password,
		AllowInsecureHTTP: conn.AllowInsecureHTTP,
		HTTPClient:        s.webdavHTTPClient(),
		Timeout:           webdavTestTimeout,
	})
	if err != nil {
		s.EmitStructuredLog(logger.LevelError, "webdav", "test", fmt.Sprintf("创建 WebDAV 客户端失败: %v", err), nil)
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), webdavTestTimeout)
	defer cancel()

	res, err := client.TestConnection(ctx)
	if err != nil {
		s.EmitStructuredLog(logger.LevelError, "webdav", "test", fmt.Sprintf("WebDAV 连接测试失败: %v", err), nil)
		return res, err
	}

	s.EmitStructuredLog(
		logger.LevelSuccess,
		"webdav",
		"test",
		fmt.Sprintf("WebDAV 连接测试成功 (HTTP %d, 耗时 %dms, 远程目录存在: %v)", res.StatusCode, res.LatencyMS, res.RemotePathExists),
		nil,
	)
	return res, nil
}

// PreviewWebDAVSync performs a read-only dry-run comparison between local snapshots and remote index.json.
func (s *AppService) PreviewWebDAVSync() (*webdav.SyncPreview, error) {
	s.mu.RLock()
	cs := s.cfgStore
	cfgDir := s.configDir
	s.mu.RUnlock()
	if cs == nil {
		return nil, fmt.Errorf("config store not initialized")
	}

	conn, err := webdav.ResolveSavedConnection(cs, false)
	if err != nil {
		s.EmitStructuredLog(logger.LevelError, "webdav", "preview", fmt.Sprintf("WebDAV 同步预览失败: %v", err), nil)
		return nil, err
	}

	client, err := webdav.NewClient(webdav.ClientOptions{
		EndpointURL:       conn.EndpointURL,
		RemotePath:        conn.RemotePath,
		Username:          conn.Username,
		Password:          conn.Password,
		AllowInsecureHTTP: conn.AllowInsecureHTTP,
		HTTPClient:        s.webdavHTTPClient(),
		Timeout:           webdavPreviewTimeout,
	})
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), webdavPreviewTimeout)
	defer cancel()

	preview, err := webdav.PreviewSync(ctx, client, webdav.SyncOptions{
		BackupPath: s.webdavBackupPath(),
		ConfigDir:  cfgDir,
	})
	if err != nil {
		s.EmitStructuredLog(logger.LevelError, "webdav", "preview", fmt.Sprintf("WebDAV 同步预览失败: %v", err), nil)
		return nil, err
	}

	s.EmitStructuredLog(
		logger.LevelInfo,
		"webdav",
		"preview",
		fmt.Sprintf("WebDAV 同步预览完成：待上传 %d 个，待下载 %d 个，跳过 %d 个，冲突 %d 个",
			len(preview.ToUpload), len(preview.ToDownload), preview.SkippedCount, len(preview.Conflicts)),
		nil,
	)
	return preview, nil
}

// SyncWebDAV executes an incremental snapshot ZIP sync ("push", "pull", or "both") with conflict preservation.
// Updates last_sync_at/last_sync_summary and emits "backup:updated" when remote snapshots are imported.
func (s *AppService) SyncWebDAV(direction string) (*webdav.SyncResult, error) {
	unlock := s.lockWebDAVSync()
	defer unlock()

	s.mu.RLock()
	cs := s.cfgStore
	cfgDir := s.configDir
	s.mu.RUnlock()
	if cs == nil {
		return nil, fmt.Errorf("config store not initialized")
	}

	conn, err := webdav.ResolveSavedConnection(cs, true)
	if err != nil {
		s.EmitStructuredLog(logger.LevelError, "webdav", "sync", fmt.Sprintf("启动 WebDAV 同步失败: %v", err), nil)
		return nil, err
	}

	client, err := webdav.NewClient(webdav.ClientOptions{
		EndpointURL:       conn.EndpointURL,
		RemotePath:        conn.RemotePath,
		Username:          conn.Username,
		Password:          conn.Password,
		AllowInsecureHTTP: conn.AllowInsecureHTTP,
		HTTPClient:        s.webdavHTTPClient(),
		Timeout:           webdavSyncTimeout,
	})
	if err != nil {
		return nil, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), webdavSyncTimeout)
	defer cancel()

	s.EmitStructuredLog(logger.LevelInfo, "webdav", "sync", fmt.Sprintf("正在执行 WebDAV 增量同步（方向: %s）...", strings.ToLower(strings.TrimSpace(direction))), nil)
	res, err := webdav.Sync(ctx, client, direction, webdav.SyncOptions{
		BackupPath: s.webdavBackupPath(),
		ConfigDir:  cfgDir,
	})
	if err != nil {
		s.EmitStructuredLog(logger.LevelError, "webdav", "sync", fmt.Sprintf("WebDAV 同步失败: %v", err), nil)
		return nil, err
	}

	if updateErr := webdav.UpdateSyncStatus(cs, res.CompletedAt, res.Summary); updateErr != nil {
		s.EmitStructuredLog(logger.LevelWarning, "webdav", "sync", fmt.Sprintf("更新 WebDAV 同步时间失败: %v", updateErr), nil)
	}

	if len(res.Downloaded) > 0 {
		s.emitEvent("backup:updated", "webdav")
	}

	level := logger.LevelSuccess
	if len(res.Conflicts) > 0 {
		level = logger.LevelWarning
	}
	s.EmitStructuredLog(level, "webdav", "sync", fmt.Sprintf("WebDAV 同步完成（方向: %s）：%s", res.Direction, res.Summary), nil)
	return res, nil
}
