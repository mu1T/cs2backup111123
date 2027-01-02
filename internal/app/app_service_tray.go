package app

import (
	"errors"
	"fmt"
	"strings"

	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
	"cs2backup/internal/tray"
)

const trayQuickSwitchMaxAccounts = 3

// TrayActionResult describes the outcome of an asynchronous action triggered from the system tray menu.
type TrayActionResult struct {
	Action      string `json:"action"`
	Success     bool   `json:"success"`
	Blocked     bool   `json:"blocked"`
	Code        string `json:"code"`
	AccountID   string `json:"account_id"`
	AccountName string `json:"account_name"`
	Message     string `json:"message"`
}

// BuildTrayMenuItems constructs the dynamic system tray context menu on demand.
// Ready to be passed directly to tray.Options.MenuProvider from app.go.
func (s *AppService) BuildTrayMenuItems(onShow, onQuit func()) []tray.MenuItem {
	s.mu.RLock()
	steamSvc := s.steamService
	s.mu.RUnlock()

	var (
		activeID    string
		activeLabel string
		candidates  []steam.QuickSwitchAccount
	)

	if steamSvc != nil {
		activeID = steamSvc.GetActiveAccountID()
		if activeID != "" {
			activeLabel = steamSvc.GetCachedDisplayName(activeID)
		}
		candidates = steamSvc.GetQuickSwitchCandidates(trayQuickSwitchMaxAccounts)
	}

	backupItem := tray.MenuItem{
		Label:    "一键备份当前账号（未检测到活跃账号）",
		Disabled: true,
	}
	if activeID != "" {
		displayName := activeLabel
		if strings.TrimSpace(displayName) == "" {
			displayName = activeID
		}
		targetID := activeID
		targetName := displayName
		backupItem = tray.MenuItem{
			Label: fmt.Sprintf("一键备份当前账号 (%s)", targetName),
			OnClick: func() {
				s.executeTrayBackup(targetID, targetName)
			},
		}
	}

	var switchItem tray.MenuItem
	if len(candidates) == 0 {
		switchItem = tray.MenuItem{
			Label:    "快捷切换账号（无可用免密账号）",
			Disabled: true,
		}
	} else {
		subItems := make([]tray.MenuItem, 0, len(candidates))
		for _, cand := range candidates {
			c := cand
			label := formatTraySwitchAccountLabel(c)
			if c.IsActive {
				subItems = append(subItems, tray.MenuItem{
					Label:    label,
					Checked:  true,
					Disabled: true,
				})
				continue
			}
			subItems = append(subItems, tray.MenuItem{
				Label: label,
				OnClick: func() {
					s.executeTrayQuickSwitch(c)
				},
			})
		}
		switchItem = tray.MenuItem{
			Label:   "快捷切换账号",
			SubMenu: subItems,
		}
	}

	return []tray.MenuItem{
		{
			Label:   "显示主窗口",
			OnClick: onShow,
		},
		{Separator: true},
		backupItem,
		switchItem,
		{Separator: true},
		{
			Label:   "退出程序",
			OnClick: onQuit,
		},
	}
}

func formatTraySwitchAccountLabel(cand steam.QuickSwitchAccount) string {
	base := strings.TrimSpace(cand.DisplayName)
	if base == "" {
		base = strings.TrimSpace(cand.AccountName)
	}
	if base == "" {
		base = cand.AccountID
	}
	if cand.AccountName != "" && !strings.EqualFold(base, cand.AccountName) {
		base = fmt.Sprintf("%s (%s)", base, cand.AccountName)
	}
	if cand.IsActive {
		return base + " [当前]"
	}
	return base
}

func (s *AppService) executeTrayBackup(accountID, displayName string) {
	if err := s.BackupUser(accountID); err != nil {
		msg := fmt.Sprintf("托盘一键备份账号 [%s] 失败: %v", displayName, err)
		s.LogWarning(msg)
		s.emitEvent("tray:action-result", TrayActionResult{
			Action:    "backup",
			Success:   false,
			Code:      "backup_failed",
			AccountID: accountID,
			Message:   msg,
		})
		return
	}

	msg := fmt.Sprintf("托盘一键备份账号 [%s] 成功", displayName)
	s.LogSuccess(msg)
	s.emitEvent("backup:updated", accountID)
	s.emitEvent("tray:action-result", TrayActionResult{
		Action:    "backup",
		Success:   true,
		Code:      "ok",
		AccountID: accountID,
		Message:   msg,
	})
}

func (s *AppService) executeTrayQuickSwitch(cand steam.QuickSwitchAccount) {
	cfg := s.GetAppSettings()
	target := strings.TrimSpace(cand.AccountName)
	if target == "" {
		target = cand.AccountID
	}
	displayName := strings.TrimSpace(cand.DisplayName)
	if displayName == "" {
		displayName = target
	}

	err := s.SwitchSteamAccountWithOptions(target, cfg.LaunchCS2AfterSwitch, cfg.CS2LaunchServer)
	if err != nil {
		if errors.Is(err, steam.ErrCS2Running) {
			msg := fmt.Sprintf("已阻止托盘快捷切换账号 [%s]：检测到 CS2 正在运行，请先退出游戏后再切换", displayName)
			s.EmitStructuredLog(logger.LevelWarning, "steam", target, msg, nil)
			s.emitEvent("tray:action-result", TrayActionResult{
				Action:      "switch_account",
				Success:     false,
				Blocked:     true,
				Code:        "cs2_running",
				AccountID:   cand.AccountID,
				AccountName: target,
				Message:     msg,
			})
			return
		}
		if strings.Contains(err.Error(), "failed to check cs2 running state") {
			msg := fmt.Sprintf("已阻止托盘快捷切换账号 [%s]：无法确认 CS2 进程状态（安全策略已拦截），请确认游戏已关闭后重试: %v", displayName, err)
			s.EmitStructuredLog(logger.LevelWarning, "steam", target, msg, nil)
			s.emitEvent("tray:action-result", TrayActionResult{
				Action:      "switch_account",
				Success:     false,
				Blocked:     true,
				Code:        "cs2_check_failed",
				AccountID:   cand.AccountID,
				AccountName: target,
				Message:     msg,
			})
			return
		}
		msg := fmt.Sprintf("托盘快捷切换账号 [%s] 失败: %v", displayName, err)
		s.EmitStructuredLog(logger.LevelWarning, "steam", target, msg, nil)
		s.emitEvent("tray:action-result", TrayActionResult{
			Action:      "switch_account",
			Success:     false,
			Blocked:     false,
			Code:        "switch_failed",
			AccountID:   cand.AccountID,
			AccountName: target,
			Message:     msg,
		})
		return
	}

	msg := fmt.Sprintf("已通过托盘快捷切换 Steam 账号至 [%s]", displayName)
	s.emitEvent("tray:action-result", TrayActionResult{
		Action:      "switch_account",
		Success:     true,
		Code:        "ok",
		AccountID:   cand.AccountID,
		AccountName: target,
		Message:     msg,
	})
}
