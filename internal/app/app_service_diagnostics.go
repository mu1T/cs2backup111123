package app

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
	"cs2backup/internal/version"
	"cs2backup/internal/webdav"
)

// URLOpenerFunc opens an external HTTPS URL in the OS default browser.
type URLOpenerFunc func(targetURL string) error

var defaultURLOpener = func(targetURL string) error {
	if runtime.GOOS == "windows" {
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", targetURL).Start()
	} else if runtime.GOOS == "darwin" {
		return exec.Command("open", targetURL).Start()
	}
	return exec.Command("xdg-open", targetURL).Start()
}

var (
	reWinUserPath          = regexp.MustCompile(`(?i)([A-Z]:(?:\\\\|\\|/)Users(?:\\\\|\\|/))([^\\/"'\s\r\n]+)`)
	reUnixUserPath         = regexp.MustCompile(`(/(?:Users|home)/)([^/\s"'\\\r\n]+)`)
	reSteam64ID            = regexp.MustCompile(`\b(7656119)\d{10}\b`)
	rePinDigits            = regexp.MustCompile(`(?i)(PIN[^\d\r\n]{0,16})\b\d{4,8}\b`)
	reBearerToken          = regexp.MustCompile(`(?i)(Bearer\s+|token=)[A-Za-z0-9._-]{8,}`)
	reBasicAuth            = regexp.MustCompile(`(?i)(Basic\s+)[A-Za-z0-9+/=_-]{4,}`)
	reURLUserinfo          = regexp.MustCompile(`(?i)(https?://)([^/\s"'\\]+)@`)
	reDPAPICipher          = regexp.MustCompile(`(?i)dpapi:[A-Za-z0-9+/=_-]+`)
	reSensitiveJSONField   = regexp.MustCompile(`(?i)("(?:encrypted_password|endpoint_url|password)"\s*:\s*")((?:\\.|[^"\\])+)(")`)
	reAutoLoginUserKV      = regexp.MustCompile(`(?i)(AutoLoginUser["']?\s*[:：=]\s*["']?)([^"'\s\r\n,}]+(?:\s*->\s*[^"'\s\r\n,}]+)?)`)
	reSwitchAccountLog     = regexp.MustCompile(`((?:切换 Steam (?:登录)?账号(?:至|失败)|托盘快捷切换(?: Steam )?账号(?:至)?) \[)([^\]]+)(\])`)
	reSteamLogTarget       = regexp.MustCompile(`(\[steam\] \()([^)\r\n]+)(\))`)
	reWebDAVLogTarget      = regexp.MustCompile(`(?i)(\[webdav\] \()([^)\r\n]+)(\))`)
	reWebDAVURL            = regexp.MustCompile(`(?i)https?://[^\s"'<>)\],}]+`)
	reWebDAVKV             = regexp.MustCompile(`(?i)((?:endpoint_url|encrypted_password|password|username|user|用户名|密码|地址)["']?\s*[:：=]\s*["']?)([^"'\s\r\n,;)）\]]+(?:\s*->\s*[^"'\s\r\n,;)）\]]+)?)`)
	reLoginUsersMostRecent = regexp.MustCompile(`(loginusers\.vdf\[)([^\]]+)(\]\.MostRecent)`)
)

func redactWebDAVText(raw string) string {
	out := reWebDAVURL.ReplaceAllString(raw, "REDACTED_WEBDAV_URL")
	out = reWebDAVKV.ReplaceAllString(out, "${1}REDACTED_WEBDAV")
	return out
}

func redactWebDAVLogLines(raw string) string {
	if !strings.Contains(strings.ToLower(raw), "[webdav]") {
		return raw
	}
	lines := strings.Split(raw, "\n")
	inWebDAVBlock := false
	for i, line := range lines {
		trimmed := strings.TrimLeft(line, " \t")
		lower := strings.ToLower(line)
		if strings.Contains(lower, "[webdav]") {
			inWebDAVBlock = true
			lines[i] = redactWebDAVText(line)
			continue
		}
		if inWebDAVBlock {
			if strings.HasPrefix(line, "    - ") || strings.HasPrefix(line, "    ...") {
				lines[i] = redactWebDAVText(line)
				continue
			}
			if strings.HasPrefix(trimmed, "[") || trimmed == "" {
				inWebDAVBlock = false
			}
		}
	}
	return strings.Join(lines, "\n")
}

// RedactSensitiveText strips OS usernames in paths, Steam64 IDs, LAN PINs, Steam login names,
// WebDAV credentials/URLs/DPAPI ciphertexts, and auth tokens so exported diagnostic bundles
// can be safely shared in bug reports.
func RedactSensitiveText(raw string) string {
	out := reWinUserPath.ReplaceAllString(raw, "${1}REDACTED_USER")
	out = reUnixUserPath.ReplaceAllString(out, "${1}REDACTED_USER")
	out = reSteam64ID.ReplaceAllString(out, "${1}**********")
	out = rePinDigits.ReplaceAllString(out, "${1}******")
	out = reBearerToken.ReplaceAllString(out, "${1}REDACTED_TOKEN")
	out = reBasicAuth.ReplaceAllString(out, "${1}REDACTED_AUTH")
	out = reURLUserinfo.ReplaceAllString(out, "${1}REDACTED_CREDENTIALS@")
	out = reDPAPICipher.ReplaceAllString(out, "dpapi:REDACTED_SECRET")
	out = reSensitiveJSONField.ReplaceAllString(out, "${1}REDACTED_SECRET${3}")
	out = reAutoLoginUserKV.ReplaceAllString(out, "${1}REDACTED_ACCOUNT")
	out = reSwitchAccountLog.ReplaceAllString(out, "${1}REDACTED_ACCOUNT${3}")
	out = reSteamLogTarget.ReplaceAllString(out, "${1}REDACTED_ACCOUNT${3}")
	out = reWebDAVLogTarget.ReplaceAllString(out, "${1}REDACTED_WEBDAV${3}")
	out = reLoginUsersMostRecent.ReplaceAllString(out, "${1}REDACTED_ACCOUNT${3}")
	out = redactWebDAVLogLines(out)
	return out
}

func isSensitiveWebDAVKey(key string) bool {
	lk := strings.ToLower(strings.TrimSpace(key))
	for _, tok := range []string{"password", "encrypted_password", "endpoint", "url", "username", "user", "auth", "token", "webdav"} {
		if strings.Contains(lk, tok) {
			return true
		}
	}
	return false
}

func sanitizeLogEntriesForDiagnostics(entries []logger.LogEntry) []logger.LogEntry {
	out := make([]logger.LogEntry, len(entries))
	for i, e := range entries {
		isWebDAV := strings.EqualFold(e.Category, "webdav")
		e.Message = RedactSensitiveText(e.Message)
		if isWebDAV {
			e.Message = redactWebDAVText(e.Message)
		}
		if strings.EqualFold(e.Category, "steam") && strings.TrimSpace(e.Target) != "" {
			e.Target = "REDACTED_ACCOUNT"
		} else if isWebDAV && strings.TrimSpace(e.Target) != "" {
			e.Target = "REDACTED_WEBDAV"
		} else {
			e.Target = RedactSensitiveText(e.Target)
		}
		if len(e.Changes) > 0 {
			changes := make([]logger.LogChange, len(e.Changes))
			for j, c := range e.Changes {
				isAutoLogin := strings.Contains(strings.ToLower(c.Key), "autologinuser")
				isWebDAVSensitive := isWebDAV && isSensitiveWebDAVKey(c.Key)
				c.Key = RedactSensitiveText(c.Key)
				if isAutoLogin {
					if strings.TrimSpace(c.OldValue) != "" {
						c.OldValue = "REDACTED_ACCOUNT"
					}
					if strings.TrimSpace(c.NewValue) != "" {
						c.NewValue = "REDACTED_ACCOUNT"
					}
				} else if isWebDAVSensitive {
					if strings.TrimSpace(c.OldValue) != "" {
						c.OldValue = "REDACTED_WEBDAV"
					}
					if strings.TrimSpace(c.NewValue) != "" {
						c.NewValue = "REDACTED_WEBDAV"
					}
				} else {
					c.OldValue = RedactSensitiveText(c.OldValue)
					c.NewValue = RedactSensitiveText(c.NewValue)
					if isWebDAV {
						c.OldValue = redactWebDAVText(c.OldValue)
						c.NewValue = redactWebDAVText(c.NewValue)
					}
				}
				c.Note = RedactSensitiveText(c.Note)
				if isWebDAV {
					c.Note = redactWebDAVText(c.Note)
				}
				changes[j] = c
			}
			e.Changes = changes
		}
		out[i] = e
	}
	return out
}

// SetURLOpener overrides the external URL opener (wired to Wails BrowserOpenURL in desktop mode).
func (s *AppService) SetURLOpener(fn URLOpenerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.urlOpener = fn
}

// SetUpdateCheckConfigForTesting injects a custom HTTP client and API URL for isolated update-check tests.
func (s *AppService) SetUpdateCheckConfigForTesting(client *http.Client, apiURL string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.updateCheckClient = client
	s.updateCheckURL = apiURL
}

type diagnosticFileMeta struct {
	Name     string `json:"name"`
	Size     int64  `json:"size"`
	Modified string `json:"modified"`
	Origin   string `json:"origin,omitempty"`
}

// ExportDiagnosticBundle prompts for a save location and writes a sanitized diagnostic ZIP archive
// containing app metadata, non-secret settings, rotated & in-memory logs, and file inventory metadata.
// Returns ("", nil) when the user cancels the save dialog.
func (s *AppService) ExportDiagnosticBundle() (string, error) {
	s.mu.RLock()
	picker := s.savePicker
	info := s.info
	cfgStore := s.cfgStore
	logBuf := s.logBuffer
	s.mu.RUnlock()

	if picker == nil {
		return "", fmt.Errorf("保存文件对话框未就绪")
	}

	ts := time.Now().Format("20060102_150405")
	defaultName := fmt.Sprintf("cs2backup-diagnostics-%s.zip", ts)
	outPath, err := picker("导出脱敏诊断包", defaultName, "ZIP 诊断压缩包 (*.zip)", "*.zip")
	if err != nil {
		s.LogError(fmt.Sprintf("选择诊断包保存路径失败: %v", err))
		return "", err
	}
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(outPath), ".zip") {
		outPath += ".zip"
	}

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addJSON := func(name string, v interface{}) error {
		raw, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		redacted := RedactSensitiveText(string(raw))
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(redacted))
		return err
	}

	addText := func(name, content string) error {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = w.Write([]byte(RedactSensitiveText(content)))
		return err
	}

	steamPath := s.GetSteamPath()
	backupPath := s.GetBackupPath()
	cs2CfgPath, _ := s.GetCS2CFGPath()
	gameFiles, _ := s.ListGameCFGFiles()
	users, _ := s.GetUsers()

	summary := map[string]interface{}{
		"generated_at":          time.Now().Format(time.RFC3339),
		"app_name":              info.Name,
		"app_version":           info.Version,
		"os":                    runtime.GOOS,
		"arch":                  runtime.GOARCH,
		"go_version":            runtime.Version(),
		"steam_path_detected":   strings.TrimSpace(steamPath) != "",
		"steam_path_redacted":   RedactSensitiveText(steamPath),
		"cs2_cfg_detected":      strings.TrimSpace(cs2CfgPath) != "",
		"cs2_cfg_redacted":      RedactSensitiveText(cs2CfgPath),
		"backup_path_redacted":  RedactSensitiveText(backupPath),
		"scanned_account_count": len(users),
		"game_cfg_file_count":   len(gameFiles),
		"privacy_note":          "已自动脱敏系统用户名、Steam64、PIN 与访问令牌，不包含任何登录凭证或个人配置文件原文。",
	}
	if err := addJSON("summary.json", summary); err != nil {
		return "", fmt.Errorf("写入诊断摘要失败: %w", err)
	}

	sanitizedSettings := map[string]interface{}{
		"app_settings":     s.GetAppSettings(),
		"backup_retention": s.GetBackupRetention(),
	}
	if cfgStore != nil {
		lanCfg := cfgStore.GetLANSettings()
		sanitizedSettings["lan_settings"] = map[string]interface{}{
			"port":         lanCfg.Port,
			"pin_enabled":  lanCfg.PINEnabled,
			"rate_limit":   lanCfg.RateLimit,
			"bind_address": lanCfg.BindAddress,
		}
		sanitizedSettings["webdav_settings"] = webdav.DiagnosticSummary(cfgStore)
	}
	if err := addJSON("settings_sanitized.json", sanitizedSettings); err != nil {
		return "", fmt.Errorf("写入脱敏设置失败: %w", err)
	}

	inventory := make([]diagnosticFileMeta, 0, len(gameFiles))
	for _, f := range gameFiles {
		inventory = append(inventory, diagnosticFileMeta{
			Name:     f.Name,
			Size:     f.Size,
			Modified: f.Modified,
			Origin:   f.Source,
		})
	}
	sort.Slice(inventory, func(i, j int) bool { return inventory[i].Name < inventory[j].Name })
	if err := addJSON("game_cfg_inventory.json", inventory); err != nil {
		return "", fmt.Errorf("写入 CFG 清单失败: %w", err)
	}

	if logBuf != nil {
		if err := addJSON("logs/memory_logs.json", sanitizeLogEntriesForDiagnostics(logBuf.GetAll())); err != nil {
			return "", fmt.Errorf("写入内存日志失败: %w", err)
		}
		for _, logFile := range logBuf.ListLogFiles() {
			data, readErr := os.ReadFile(logFile)
			if readErr != nil {
				continue
			}
			if err := addText("logs/"+filepath.Base(logFile), string(data)); err != nil {
				return "", fmt.Errorf("写入滚动日志失败: %w", err)
			}
		}
	}

	if err := zw.Close(); err != nil {
		return "", fmt.Errorf("打包诊断 ZIP 失败: %w", err)
	}

	if _, err := atomicfile.Write(outPath, buf.Bytes(), atomicfile.Options{Mode: 0o644}); err != nil {
		s.LogError(fmt.Sprintf("保存脱敏诊断包失败: %v", err))
		return "", fmt.Errorf("保存诊断包失败: %w", err)
	}

	s.LogSuccess(fmt.Sprintf("已导出脱敏诊断包: %s", outPath))
	return outPath, nil
}

// CheckForUpdates performs a lightweight check against the official GitHub Releases API.
// It only returns metadata and a verified release page URL; it never downloads or replaces binaries.
func (s *AppService) CheckForUpdates() (*version.UpdateCheckResult, error) {
	s.mu.RLock()
	client := s.updateCheckClient
	apiURL := s.updateCheckURL
	currentVer := s.info.Version
	s.mu.RUnlock()

	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()

	res, err := version.CheckLatestRelease(ctx, client, apiURL, currentVer)
	if err != nil {
		s.LogError(fmt.Sprintf("检查新版本失败: %v", err))
		return nil, err
	}
	if res.HasUpdate {
		s.LogInfo(fmt.Sprintf("发现新版本 %s（当前 %s）", res.LatestVersion, res.CurrentVersion))
	} else {
		s.LogInfo(fmt.Sprintf("当前已是最新版本 (%s)", res.CurrentVersion))
	}
	return res, nil
}

// OpenReleasePage opens a verified official GitHub release URL in the user's browser.
func (s *AppService) OpenReleasePage(targetURL string) error {
	clean := strings.TrimSpace(targetURL)
	if clean == "" {
		clean = version.DefaultFallbackReleaseURL
	}
	if !version.IsAllowedReleaseURL(clean) {
		return fmt.Errorf("仅允许打开官方 GitHub 发布页面")
	}

	s.mu.RLock()
	opener := s.urlOpener
	s.mu.RUnlock()
	if opener == nil {
		opener = defaultURLOpener
	}
	return opener(clean)
}
