package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cs2backup/internal/steam"
)

// GetUsers returns the local Steam accounts discovered from loginusers.vdf / userdata.
// 下载来的远程备份不算账号（它们是归档标签），由 GetRemoteBackups 单独提供，
// 否则列表里会出现点「登录」也没反应的假账号。
func (s *AppService) GetUsers() ([]steam.UserCardInfo, error) {
	s.mu.RLock()
	svc := s.steamService
	bkSvc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("steam service not initialized")
	}
	users, err := svc.GetUsers()
	if err != nil {
		s.LogWarning(fmt.Sprintf("读取 Steam 用户失败: %v", err))
		return nil, err
	}

	for i := range users {
		if users[i].Tags == nil {
			users[i].Tags = []string{}
		}
		if bkSvc != nil {
			lastAt, count := bkSvc.GetAccountBackupSummary(users[i].AccountID)
			users[i].LastBackupAt = lastAt
			users[i].SnapshotCount = count
		}
	}

	// 远程备份只是备份仓库里的一个存档，不是本机 Steam 账号：
	// 不进入账号列表（否则会出现可点「登录」的假账号），仅在「还原此备份」的来源里可选。
	return users, nil
}

// GetRemoteBackups returns display labels for downloaded/imported remote backup archives
// (including cfg-only remote backups without 730/).
// 它们不是 Steam 账号，只作为「还原来源」与清理列表出现。
func (s *AppService) GetRemoteBackups() []steam.UserCardInfo {
	s.mu.RLock()
	bkSvc := s.backupService
	s.mu.RUnlock()
	if bkSvc == nil {
		return []steam.UserCardInfo{}
	}
	remoteDirs, err := bkSvc.ListRemoteBackupDirs()
	if err != nil {
		return []steam.UserCardInfo{}
	}
	bp := bkSvc.GetBackupPath()
	cards := make([]steam.UserCardInfo, 0, len(remoteDirs))
	for _, acc := range remoteDirs {
		if strings.HasPrefix(acc, "remote_") {
			cards = append(cards, s.buildRemoteUserCard(bp, acc))
		}
	}
	return cards
}

// DeleteRemoteBackup deletes a downloaded or imported remote_* backup directory and emits backup:updated.
func (s *AppService) DeleteRemoteBackup(remoteID string) error {
	s.mu.RLock()
	bkSvc := s.backupService
	s.mu.RUnlock()
	if bkSvc == nil {
		return fmt.Errorf("backup service not initialized")
	}

	if err := bkSvc.DeleteRemoteBackup(remoteID); err != nil {
		s.LogError(fmt.Sprintf("删除远程备份 [%s] 失败: %v", remoteID, err))
		return err
	}
	s.LogSuccess(fmt.Sprintf("已删除远程备份: %s", remoteID))
	s.emitEvent("backup:updated", remoteID)
	return nil
}

func (s *AppService) buildRemoteUserCard(backupPath, accountID string) steam.UserCardInfo {
	infoPath := filepath.Join(backupPath, "userdata_backup", accountID, "remote_info.json")
	username := "来自其它设备的备份"
	sourceName := ""
	downloadTime := ""

	if data, err := os.ReadFile(infoPath); err == nil {
		var rInfo struct {
			AccountID    string `json:"account_id"`
			Username     string `json:"username"`
			SourceName   string `json:"source_name"`
			DownloadTime string `json:"download_time"`
			Type         string `json:"type"`
		}
		if err := json.Unmarshal(data, &rInfo); err == nil {
			if rInfo.Username != "" {
				username = rInfo.Username
			}
			sourceName = rInfo.SourceName
			downloadTime = rInfo.DownloadTime
		}
	}

	notes := ""
	if sourceName != "" && downloadTime != "" {
		notes = fmt.Sprintf("来源设备: %s (下载时间: %s)", sourceName, downloadTime)
	} else if sourceName != "" {
		notes = fmt.Sprintf("来源设备: %s", sourceName)
	} else if downloadTime != "" {
		notes = fmt.Sprintf("下载时间: %s", downloadTime)
	}

	displayName := username
	if sourceName != "" {
		displayName = fmt.Sprintf("%s (%s)", username, sourceName)
	}

	return steam.UserCardInfo{
		AccountID: accountID,
		Username:  displayName,
		Notes:     notes,
		Tags:      []string{},
		IsRecent:  false,
	}
}

// SaveUserNote persists custom user notes for an account ID.
func (s *AppService) SaveUserNote(accountID string, note string) error {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()
	if svc == nil {
		return fmt.Errorf("steam service not initialized")
	}
	if err := svc.SaveUserNote(accountID, note); err != nil {
		s.LogError(fmt.Sprintf("保存用户备注失败 [AccountID %s]: %v", accountID, err))
		return err
	}
	s.LogSuccess(fmt.Sprintf("已保存用户备注 [AccountID %s]: %s", accountID, note))
	return nil
}

// SaveUserTags normalizes and persists custom tags for an account ID in config/user_tags.json.
func (s *AppService) SaveUserTags(accountID string, tags []string) ([]string, error) {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("steam service not initialized")
	}
	saved, err := svc.SaveUserTags(accountID, tags)
	if err != nil {
		s.LogError(fmt.Sprintf("保存账号标签失败 [AccountID %s]: %v", accountID, err))
		return nil, err
	}
	s.LogSuccess(fmt.Sprintf("已保存账号标签 [AccountID %s]: %s", accountID, strings.Join(saved, ", ")))
	return saved, nil
}

// ResolveUserName returns the username for an account ID.
func (s *AppService) ResolveUserName(accountID string) (string, error) {
	s.mu.RLock()
	svc := s.steamService
	s.mu.RUnlock()
	if svc == nil {
		return accountID, fmt.Errorf("steam service not initialized")
	}
	return svc.ResolveUserName(accountID)
}

// GetBackedUpAccounts returns a list of account IDs that have existing backups.
func (s *AppService) GetBackedUpAccounts() ([]string, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return []string{}, nil
	}
	return svc.GetBackedUpAccounts()
}
