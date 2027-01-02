package app

import (
	"fmt"
	"strings"

	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
)

// IsSteamRunning checks whether steam.exe or steamwebhelper.exe is currently running.
func (s *AppService) IsSteamRunning() (bool, error) {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()
	if svc == nil {
		return steam.IsSteamRunning()
	}
	return svc.IsSteamRunning()
}

// IsCS2Running checks whether cs2.exe is currently running.
func (s *AppService) IsCS2Running() (bool, error) {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()
	if svc == nil {
		return steam.IsCS2Running()
	}
	return svc.IsCS2Running()
}

// ShutdownSteam gracefully exits Steam, falling back to process termination if not closed within 5 seconds.
func (s *AppService) ShutdownSteam() error {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()

	s.LogInfo("正在向 Steam 客户端发送优雅退出指令 (-shutdown)...")
	var err error
	if svc != nil {
		err = svc.ShutdownSteam()
	} else {
		err = steam.ShutdownSteam("")
	}

	if err != nil {
		s.LogError(fmt.Sprintf("退出 Steam 客户端失败: %v", err))
		return err
	}
	s.LogSuccess("Steam 客户端已成功安全退出")
	return nil
}

// StartSteam launches steam.exe in detached background mode without blocking.
// If launchGame is true, CS2 is launched directly via -applaunch 730.
func (s *AppService) StartSteam(launchGame ...bool) error {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()

	shouldLaunchGame := len(launchGame) > 0 && launchGame[0]
	if shouldLaunchGame {
		s.LogInfo("正在启动 Steam 并运行 CS2...")
	} else {
		s.LogInfo("正在后台启动 Steam 客户端...")
	}

	var err error
	if svc != nil {
		err = svc.StartSteam(shouldLaunchGame)
	} else {
		err = steam.StartSteam("", shouldLaunchGame)
	}

	if err != nil {
		s.LogError(fmt.Sprintf("启动 Steam 客户端失败: %v", err))
		return err
	}
	if shouldLaunchGame {
		s.LogSuccess("Steam 客户端已在后台启动并拉起 CS2")
	} else {
		s.LogSuccess("Steam 客户端已在后台启动")
	}
	return nil
}

// StartCS2Game launches CS2 directly via steam.exe -applaunch 730.
func (s *AppService) StartCS2Game() error {
	return s.StartSteam(true)
}

// SwitchSteamAccount switches the active Steam account to the specified accountName.
func (s *AppService) SwitchSteamAccount(accountName string) error {
	return s.SwitchSteamAccountWithOptions(accountName, false, "")
}

// SwitchSteamAccountWithOptions switches the active Steam account and optionally starts CS2
// with serverMode ("", "perfectworld" for 国服, or "worldwide" for 国际服).
func (s *AppService) SwitchSteamAccountWithOptions(accountName string, launchCS2 bool, serverMode string) error {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()

	mode := strings.ToLower(strings.TrimSpace(serverMode))
	launchNote := ""
	if launchCS2 {
		switch mode {
		case "perfectworld":
			launchNote = "并启动 CS2（国服）"
		case "worldwide":
			launchNote = "并启动 CS2（国际服）"
		default:
			launchNote = "并启动 CS2"
		}
	}
	s.LogInfo(fmt.Sprintf("正在切换 Steam 登录账号至 [%s]%s...", accountName, launchNote))

	var (
		changes []logger.LogChange
		err     error
	)
	if svc != nil {
		changes, err = svc.SwitchSteamAccountWithOptions(accountName, launchCS2, mode)
	} else {
		changes, err = steam.SwitchSteamAccountWithOptions("", accountName, launchCS2, mode)
	}

	if err != nil {
		s.LogError(fmt.Sprintf("切换 Steam 账号失败 [%s]: %v", accountName, err))
		return err
	}
	summary := fmt.Sprintf("成功切换 Steam 账号至 [%s]，Steam 客户端正在启动", accountName)
	if launchCS2 {
		summary = fmt.Sprintf("成功切换 Steam 账号至 [%s]，正在拉起 Steam %s", accountName, launchNote)
	}
	s.LogSuccessDetail("steam", accountName, summary, changes)
	return nil
}

// GetLaunchOptions retrieves CS2 launch options for the specified account ID.
func (s *AppService) GetLaunchOptions(accountID string) (string, error) {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()
	if svc == nil {
		return "", fmt.Errorf("steam service not initialized")
	}

	return svc.GetLaunchOptions(accountID)
}

// CheckSwitchLaunchConflict checks (read-only) whether the target account's LaunchOptions
// already contains an opposite -perfectworld / -worldwide flag relative to serverMode.
func (s *AppService) CheckSwitchLaunchConflict(accountID, serverMode string) (*steam.SwitchLaunchConflict, error) {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("steam service not initialized")
	}

	return svc.CheckSwitchLaunchConflict(accountID, serverMode)
}

// SetLaunchOptions updates CS2 launch options for the specified account ID.
func (s *AppService) SetLaunchOptions(accountID, options string) error {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()
	if svc == nil {
		return fmt.Errorf("steam service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在更新账号 [%s] 的 CS2 启动项配置...", accountID))
	changes, err := svc.SetLaunchOptionsWithReport(accountID, options)
	if err != nil {
		s.LogError(fmt.Sprintf("更新启动项失败 [AccountID %s]: %v", accountID, err))
		return err
	}
	s.LogSuccessDetail(
		"launch_options",
		accountID,
		fmt.Sprintf("成功更新账号 [%s] 的 CS2 启动项配置（变更 %d 项）", accountID, len(changes)),
		changes,
	)
	return nil
}

// SyncLaunchOptions applies sanitized CS2 launch options across multiple target accounts and records structured logs.
func (s *AppService) SyncLaunchOptions(accountIDs []string, options string) (*steam.LaunchOptionsSyncResult, error) {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("steam service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在同步 CS2 启动项至 %d 个账号...", len(accountIDs)))
	res, err := svc.SyncLaunchOptions(accountIDs, options)
	if err != nil {
		s.LogError(fmt.Sprintf("同步启动项失败: %v", err))
		return nil, err
	}

	var allChanges []logger.LogChange
	targetIDs := make([]string, 0, len(res.Results))
	for _, item := range res.Results {
		targetIDs = append(targetIDs, item.AccountID)
		if !item.Success {
			allChanges = append(allChanges, logger.LogChange{
				Kind:   "kv",
				Action: "error",
				Key:    fmt.Sprintf("[%s] Apps/730/LaunchOptions", item.AccountID),
				Note:   item.Error,
			})
			continue
		}
		if item.Unchanged {
			continue
		}
		for _, ch := range item.Changes {
			tagged := ch
			if tagged.Note != "" {
				tagged.Note = fmt.Sprintf("AccountID %s · %s", item.AccountID, tagged.Note)
			} else {
				tagged.Note = fmt.Sprintf("AccountID %s", item.AccountID)
			}
			allChanges = append(allChanges, tagged)
		}
	}

	targetSummary := strings.Join(targetIDs, ",")
	summaryMsg := fmt.Sprintf(
		"启动项同步完成：成功更新 %d 个，已是最新 %d 个，失败 %d 个（变更 %d 项）",
		res.SuccessCount, res.SkippedCount, res.FailedCount, len(allChanges),
	)
	if res.FailedCount > 0 {
		s.EmitStructuredLog(logger.LevelWarning, "launch_options", targetSummary, summaryMsg, allChanges)
	} else {
		s.LogSuccessDetail("launch_options", targetSummary, summaryMsg, allChanges)
	}
	return res, nil
}
