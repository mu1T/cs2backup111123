package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"cs2backup/internal/backup"
	"cs2backup/internal/logger"
)

func (s *AppService) emitEvent(name string, data ...interface{}) {
	s.mu.RLock()
	emitter := s.emitter
	ctx := s.ctx
	s.mu.RUnlock()
	if emitter != nil {
		emitter(ctx, name, data...)
	}
}

// ActiveAccountChanges summarizes detected live config changes for the currently logged-in Steam account.
type ActiveAccountChanges struct {
	AccountID     string   `json:"accountId"`
	Username      string   `json:"username"`
	HasBackup     bool     `json:"hasBackup"`
	HasChanges    bool     `json:"hasChanges"`
	ChangedCount  int      `json:"changedCount"`
	AddedCount    int      `json:"addedCount"`
	ModifiedCount int      `json:"modifiedCount"`
	DeletedCount  int      `json:"deletedCount"`
	ChangedFiles  []string `json:"changedFiles"`
	Fingerprint   string   `json:"fingerprint"`
}

// CheckActiveAccountChanges inspects the currently logged-in Steam account's live CS2 config files
// against its latest backup and reports whether backupable files have changed.
func (s *AppService) CheckActiveAccountChanges() (*ActiveAccountChanges, error) {
	empty := &ActiveAccountChanges{
		ChangedFiles: []string{},
	}

	s.mu.RLock()
	steamSvc := s.steamService
	backupSvc := s.backupService
	s.mu.RUnlock()

	if steamSvc == nil || backupSvc == nil {
		return empty, nil
	}

	accountID := steamSvc.GetActiveAccountID()
	if accountID == "" {
		return empty, nil
	}

	summary, err := backupSvc.DetectAccountChanges(accountID)
	if err != nil {
		return nil, err
	}
	if summary == nil {
		return empty, nil
	}

	username, _ := steamSvc.ResolveUserName(accountID)
	if username == "" {
		username = accountID
	}

	files := summary.ChangedFiles
	if files == nil {
		files = []string{}
	}

	return &ActiveAccountChanges{
		AccountID:     accountID,
		Username:      username,
		HasBackup:     summary.HasBackup,
		HasChanges:    summary.HasChanges,
		ChangedCount:  summary.ChangedCount,
		AddedCount:    summary.AddedCount,
		ModifiedCount: summary.ModifiedCount,
		DeletedCount:  summary.DeletedCount,
		ChangedFiles:  files,
		Fingerprint:   summary.Fingerprint,
	}, nil
}

// BackupUser copies userdata/<accountID>/730 to backup repository.
func (s *AppService) BackupUser(accountID string) error {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("开始备份用户 [AccountID %s] Userdata 配置...", accountID))
	dropped, snap, changes, err := svc.BackupUserWithDetailedReport(accountID)
	if err != nil {
		s.LogError(fmt.Sprintf("备份用户 [AccountID %s] 失败: %v", accountID, err))
		return err
	}
	snapLabel := accountID
	totalFiles := 0
	if snap != nil {
		snapLabel = fmt.Sprintf("%s / %s", accountID, snap.ID)
		totalFiles = snap.TotalFiles
	}
	s.LogSuccessDetail(
		"backup",
		snapLabel,
		fmt.Sprintf("用户 [AccountID %s] Userdata 配置备份成功（共 %d 个文件，相对上次变动 %d 项）", accountID, totalFiles, len(changes)),
		changes,
	)

	// 自动裁剪不弹窗打断用户，但必须留痕：删了哪几个版本要能在日志里查到。
	if len(dropped) > 0 {
		s.LogInfo(fmt.Sprintf(
			"账号 [%s] 历史版本超出上限 %d，已清理最旧的 %d 个: %s",
			accountID, svc.GetRetentionLimit(), len(dropped), strings.Join(dropped, ", "),
		))
	}
	s.emitEvent("app:backup-completed", accountID)
	return nil
}

// RestoreVersionSelective 把账号还原到指定历史版本（支持选择性还原）。
//
// 还原前会自动留一个「还原前自动留底」的版本，所以还原本身可以再撤销。
func (s *AppService) RestoreVersionSelective(accountID, snapshotID string, categories []string) (*backup.RestoreResult, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	if backup.IsFullRestoreSelection(categories) {
		s.LogInfo(fmt.Sprintf("正在把账号 [%s] 还原到历史版本 [%s]...", accountID, snapshotID))
	} else {
		s.LogInfo(fmt.Sprintf("正在把账号 [%s] 选择性还原到历史版本 [%s] (范围: %s)...", accountID, snapshotID, strings.Join(categories, ", ")))
	}

	res, err := svc.RestoreVersionSelective(accountID, snapshotID, categories)
	if err != nil {
		s.LogError(fmt.Sprintf("还原账号 [%s] 到版本 [%s] 失败: %v", accountID, snapshotID, err))
		return res, err
	}

	var restoreChanges []logger.LogChange
	if res != nil {
		restoreChanges = res.Changes
	}
	if res != nil && res.Selective {
		s.LogSuccessDetail(
			"restore",
			fmt.Sprintf("%s/%s", accountID, snapshotID),
			fmt.Sprintf("账号 [%s] 已选择性还原到版本 [%s] (范围: %s，变更明细 %d 项)", accountID, snapshotID, strings.Join(res.Categories, ", "), len(restoreChanges)),
			restoreChanges,
		)
	} else {
		s.LogSuccessDetail(
			"restore",
			fmt.Sprintf("%s/%s", accountID, snapshotID),
			fmt.Sprintf("账号 [%s] 已还原到版本 [%s]（变更明细 %d 项）", accountID, snapshotID, len(restoreChanges)),
			restoreChanges,
		)
	}
	if res != nil && len(res.DroppedVersions) > 0 {
		s.LogInfo(fmt.Sprintf("历史版本超出上限，已清理最旧的 %d 个: %s", len(res.DroppedVersions), strings.Join(res.DroppedVersions, ", ")))
	}
	s.logSteamCloudRestoreGuidance(accountID, res)
	return res, nil
}

// RestoreVersion 把账号还原到指定历史版本。
//
// 还原前会自动留一个「还原前自动留底」的版本，所以还原本身可以再撤销。
func (s *AppService) RestoreVersion(accountID, versionID string) (*backup.RestoreResult, error) {
	return s.RestoreVersionSelective(accountID, versionID, nil)
}

// ListGameCFGVersions 返回通用 CFG 的历史版本，最新的在前。
func (s *AppService) ListGameCFGVersions() ([]string, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return []string{}, nil
	}
	return svc.ListGameCFGVersions()
}

// RestoreGameCFGVersion 把通用 CFG 还原到指定历史版本。
func (s *AppService) RestoreGameCFGVersion(versionID string) (int, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return 0, fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在把通用 CFG 还原到版本 [%s]...", versionID))
	n, changes, err := svc.RestoreGameCFGVersionWithReport(versionID)
	if err != nil {
		s.LogError(fmt.Sprintf("还原通用 CFG 到版本 [%s] 失败: %v", versionID, err))
		return 0, err
	}
	s.LogSuccessDetail(
		"restore",
		"game_cfg/"+versionID,
		fmt.Sprintf("通用 CFG 已还原到版本 [%s]，共 %d 个文件（变更明细 %d 项）", versionID, n, len(changes)),
		changes,
	)
	return n, nil
}

// PreviewBackupPrune 返回「如果现在收敛会删掉哪些历史版本」，一个都不删。
func (s *AppService) PreviewBackupPrune(accountID string) ([]string, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return []string{}, nil
	}
	return svc.PreviewPrune(accountID)
}

// ApplyBackupPrune 按当前上限收敛，并把被删的版本 ID 写进日志。
func (s *AppService) ApplyBackupPrune(accountID string) ([]string, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return []string{}, fmt.Errorf("backup service not initialized")
	}

	dropped, err := svc.ApplyPrune(accountID)
	if err != nil {
		s.LogError(fmt.Sprintf("清理账号 [%s] 的历史版本失败: %v", accountID, err))
		return nil, err
	}
	if len(dropped) > 0 {
		s.LogSuccess(fmt.Sprintf(
			"账号 [%s] 历史版本已收敛到 %d 个，清理了 %d 个: %s",
			accountID, svc.GetRetentionLimit(), len(dropped), strings.Join(dropped, ", "),
		))
	}
	return dropped, nil
}

// PreviewBackupCleanup 预览可清理的 .bak.* 与 deleted_cfg/ 残留备份文件，不删除任何文件。
func (s *AppService) PreviewBackupCleanup(minAgeDays int) (*backup.BackupResiduePreview, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return &backup.BackupResiduePreview{
			Groups: []backup.BackupResidueGroup{},
			Items:  []backup.BackupResidueItem{},
		}, nil
	}
	return svc.PreviewBackupCleanup(minAgeDays)
}

// CleanBackupResidue 安全清理已验证的 .bak.* 与 deleted_cfg/ 残留备份文件（跳过符号链接与非备份文件）。
func (s *AppService) CleanBackupResidue(minAgeDays int) (*backup.BackupCleanupResult, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	res, err := svc.CleanBackupResidue(minAgeDays)
	if err != nil {
		s.LogError(fmt.Sprintf("清理残留备份文件失败: %v", err))
		return nil, err
	}
	if res.DeletedFiles > 0 {
		s.LogSuccess(fmt.Sprintf("已清理 %d 个残留备份文件，释放 %d 字节", res.DeletedFiles, res.FreedBytes))
	} else {
		s.LogInfo("没有需要清理的残留备份文件")
	}
	if len(res.FailedPaths) > 0 {
		s.LogWarning(fmt.Sprintf("有 %d 个残留备份文件清理失败", len(res.FailedPaths)))
	}
	return res, nil
}

// GetBackupRetention 返回每个账号保留的历史版本数。0 表示不清理。
func (s *AppService) GetBackupRetention() int {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return 0
	}
	return svc.GetRetentionLimit()
}

// SetBackupRetention 设置每个账号保留的历史版本数，并持久化。
//
// 只影响之后的备份：改小不会立刻删掉现有历史，等下一次备份时才收敛。
func (s *AppService) SetBackupRetention(n int) error {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return fmt.Errorf("backup service not initialized")
	}
	if err := svc.SetRetentionLimit(n); err != nil {
		s.LogError(fmt.Sprintf("保存历史版本上限失败: %v", err))
		return err
	}
	s.LogSuccess(fmt.Sprintf("历史版本保留上限已设为 %d", svc.GetRetentionLimit()))
	return nil
}

// RestoreUser restores userdata/<sourceAccountID>/730 into target userdata/<targetAccountID>/730.
func (s *AppService) RestoreUser(targetAccountID, sourceAccountID string) (*backup.RestoreResult, error) {
	return s.RestoreUserSelective(targetAccountID, sourceAccountID, nil)
}

// RestoreUserSelective restores selected categories of userdata/<sourceAccountID>/730 into target userdata/<targetAccountID>/730.
func (s *AppService) RestoreUserSelective(targetAccountID, sourceAccountID string, categories []string) (*backup.RestoreResult, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	if backup.IsFullRestoreSelection(categories) {
		s.LogInfo(fmt.Sprintf("开始还原用户配置至 [目标 AccountID %s] (来源: %s)...", targetAccountID, sourceAccountID))
	} else {
		s.LogInfo(fmt.Sprintf("开始选择性还原用户配置至 [目标 AccountID %s] (来源: %s, 范围: %s)...", targetAccountID, sourceAccountID, strings.Join(categories, ", ")))
	}
	res, err := svc.RestoreUserSelectiveWithReport(targetAccountID, sourceAccountID, categories)
	if err != nil {
		s.LogError(fmt.Sprintf("还原用户 [AccountID %s] 失败: %v", targetAccountID, err))
		return res, err
	}
	var restoreChanges []logger.LogChange
	if res != nil {
		restoreChanges = res.Changes
	}
	if res != nil && res.Selective {
		s.LogSuccessDetail(
			"restore",
			targetAccountID,
			fmt.Sprintf("用户 [AccountID %s] Userdata 选择性还原成功 (范围: %s，变更明细 %d 项，已生成安全回滚存档)", targetAccountID, strings.Join(res.Categories, ", "), len(restoreChanges)),
			restoreChanges,
		)
	} else {
		s.LogSuccessDetail(
			"restore",
			targetAccountID,
			fmt.Sprintf("用户 [AccountID %s] Userdata 配置还原成功 (变更明细 %d 项，已生成安全回滚存档)", targetAccountID, len(restoreChanges)),
			restoreChanges,
		)
	}
	if res != nil && len(res.DroppedVersions) > 0 {
		s.LogInfo(fmt.Sprintf("历史版本超出上限，已清理最旧的 %d 个: %s", len(res.DroppedVersions), strings.Join(res.DroppedVersions, ", ")))
	}
	s.logSteamCloudRestoreGuidance(targetAccountID, res)
	return res, nil
}

func (s *AppService) logSteamCloudRestoreGuidance(accountID string, res *backup.RestoreResult) {
	if res == nil || res.SteamCloudStatus == nil || !res.SteamCloudStatus.CloudTracked {
		return
	}
	s.LogInfo(fmt.Sprintf(
		"Steam 云同步提醒：账号 [%s] 正在通过 Steam 云同步 %d 个配置文件，下次启动 CS2 如弹出云冲突提示，请选择「上传本地文件」",
		accountID,
		res.SteamCloudStatus.TrackedFileCount,
	))
}

// ListUserCFGFiles scans userdata/<accountID>/730/local/cfg for the config editor.
func (s *AppService) ListUserCFGFiles(accountID string) ([]backup.GameCFGFile, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}
	return svc.ListUserCFGFiles(accountID)
}

// ListGameCFGFiles scans game/csgo/cfg and classifies each file by origin.
func (s *AppService) ListGameCFGFiles() ([]backup.GameCFGFile, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}
	return svc.ListGameCFGFiles()
}

// BackupGameCFG backs up CS2 game configs with mode "all", "custom", or "selected".
func (s *AppService) BackupGameCFG(mode string, selectedFiles []string) (int, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return 0, fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("开始备份 CS2 全局游戏配置 (模式: %s)...", mode))
	count, changes, err := svc.BackupGameCFGWithReport(mode, selectedFiles)
	if err != nil {
		s.LogError(fmt.Sprintf("备份 CS2 游戏配置失败: %v", err))
		return 0, err
	}
	s.LogSuccessDetail(
		"backup",
		"game_cfg",
		fmt.Sprintf("成功备份 %d 个 CS2 游戏配置文件 (模式: %s)", count, mode),
		changes,
	)
	return count, nil
}

// RestoreGameCFG restores CS2 game configs into game/csgo/cfg.
func (s *AppService) RestoreGameCFG() (int, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return 0, fmt.Errorf("backup service not initialized")
	}

	s.LogInfo("开始还原 CS2 全局游戏配置...")
	count, changes, err := svc.RestoreGameCFGWithReport()
	if err != nil {
		s.LogError(fmt.Sprintf("还原 CS2 游戏配置失败: %v", err))
		return 0, err
	}
	s.LogSuccessDetail(
		"restore",
		"game_cfg",
		fmt.Sprintf("成功还原 %d 个 CS2 游戏配置（变更明细 %d 项，原配置已备份至全局回滚点）", count, len(changes)),
		changes,
	)
	return count, nil
}

// GetBackedUpLaunchOptions returns captured Launch Options metadata for all backed-up accounts and remote backups.
func (s *AppService) GetBackedUpLaunchOptions() ([]backup.BackupLaunchOptionsMeta, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return []backup.BackupLaunchOptionsMeta{}, nil
	}
	return svc.GetBackedUpLaunchOptions()
}

// GetUserRollbackInfo returns details about an account's rollback point, including whether rollback modifies Launch Options.
func (s *AppService) GetUserRollbackInfo(accountID string) (*backup.UserRollbackInfo, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return &backup.UserRollbackInfo{}, nil
	}
	return svc.GetUserRollbackInfo(accountID)
}

// HasUserRollback checks if an automatic pre-restore rollback snapshot exists for the target account.
func (s *AppService) HasUserRollback(accountID string) bool {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return false
	}
	return svc.HasUserRollback(accountID)
}

// RollbackUserRestore restores the pre-restore rollback snapshot back to the account's userdata/730 directory
// and restores pre-restore Launch Options if the prior restore modified them.
func (s *AppService) RollbackUserRestore(accountID string) error {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("开始撤销账号 [%s] 的还原操作并回退...", accountID))
	if err := svc.RollbackUserRestore(accountID); err != nil {
		s.LogError(fmt.Sprintf("撤销还原账号 [%s] 失败: %v", accountID, err))
		return err
	}
	s.LogSuccess(fmt.Sprintf("成功撤销账号 [%s] 的还原，已恢复至操作前的配置状态", accountID))
	return nil
}

// RollbackUserRestoreSkipLaunchOptions restores only the pre-restore userdata/730 files without touching Launch Options.
func (s *AppService) RollbackUserRestoreSkipLaunchOptions(accountID string) error {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("开始撤销账号 [%s] 的配置还原（跳过启动项）...", accountID))
	if err := svc.RollbackUserRestoreSkipLaunchOptions(accountID); err != nil {
		s.LogError(fmt.Sprintf("撤销还原账号 [%s] 失败: %v", accountID, err))
		return err
	}
	s.LogSuccess(fmt.Sprintf("已撤销账号 [%s] 的其余配置还原（保留当前启动项未改）", accountID))
	return nil
}

// HasGameCFGRollback checks if an automatic pre-restore rollback snapshot exists for the global game CFG.
func (s *AppService) HasGameCFGRollback() bool {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return false
	}
	return svc.HasGameCFGRollback()
}

// RollbackGameCFG restores the pre-restore rollback snapshot back to the CS2 game cfg directory.
func (s *AppService) RollbackGameCFG() (int, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return 0, fmt.Errorf("backup service not initialized")
	}

	s.LogInfo("开始撤销游戏通用 CFG 的还原操作并回退...")
	count, err := svc.RollbackGameCFG()
	if err != nil {
		s.LogError(fmt.Sprintf("撤销通用配置还原失败: %v", err))
		return 0, err
	}
	s.LogSuccess(fmt.Sprintf("成功撤销通用配置还原，已恢复 %d 个文件至操作前的配置状态", count))
	return count, nil
}

// SelectCFGFiles prompts the user to select .cfg, .vcfg, or .txt files.
func (s *AppService) SelectCFGFiles() ([]string, error) {
	s.mu.RLock()
	picker := s.filePicker
	s.mu.RUnlock()

	if picker == nil {
		return nil, fmt.Errorf("file picker not configured")
	}

	files, err := picker("选择 CS2 配置文件备份", "CS2 配置文件 (*.cfg, *.vcfg, *.txt)", "*.cfg;*.vcfg;*.txt")
	if err != nil {
		s.LogError(fmt.Sprintf("选择配置文件异常: %v", err))
		return nil, err
	}
	return files, nil
}

// ReadConfigFile securely reads the text content of a CS2 config file.
func (s *AppService) ReadConfigFile(accountID, relPath string) (string, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return "", fmt.Errorf("backup service not initialized")
	}

	return svc.ReadConfigFile(accountID, relPath)
}

// CreateConfigFile 新建一个空的 cfg 文件，返回最终文件名（已补 .cfg 后缀）。
// 与保存不同，它只能新建：同名文件存在就报错，绝不覆盖。
func (s *AppService) CreateConfigFile(accountID, name string) (string, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return "", fmt.Errorf("backup service not initialized")
	}

	created, err := svc.CreateConfigFile(accountID, name)
	if err != nil {
		return "", err
	}
	s.LogInfo(fmt.Sprintf("已新建配置文件 [%s/%s]", accountID, created))
	return created, nil
}

// CreatePracticeCFG creates a ready-to-use CS2 offline practice.cfg template without overwriting existing files.
func (s *AppService) CreatePracticeCFG(accountID string) (string, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return "", fmt.Errorf("backup service not initialized")
	}

	created, err := svc.CreatePracticeCFG(accountID)
	if err != nil {
		s.LogError(fmt.Sprintf("新建跑图模板失败 [%s]: %v", accountID, err))
		return "", err
	}
	s.LogSuccess(fmt.Sprintf("已新建跑图练习模板 [%s/%s]", accountID, created))
	return created, nil
}

// DeleteConfigFile backs up and deletes a custom config file (official and core .vcfg files are protected).
func (s *AppService) DeleteConfigFile(accountID, relPath string) error {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return fmt.Errorf("backup service not initialized")
	}

	backupPath, err := svc.DeleteConfigFile(accountID, relPath)
	if err != nil {
		s.LogError(fmt.Sprintf("删除配置文件失败 [%s/%s]: %v", accountID, relPath, err))
		return err
	}
	s.LogSuccessDetail(
		"config_editor",
		fmt.Sprintf("%s/%s", accountID, relPath),
		fmt.Sprintf("已删除自定义配置文件 [%s/%s]（已留底备份）", accountID, relPath),
		[]logger.LogChange{
			{
				Kind:     "file",
				Action:   "remove",
				Key:      relPath,
				OldValue: relPath,
				Note:     fmt.Sprintf("删除前留底: %s", filepath.Base(backupPath)),
			},
		},
	)
	return nil
}

// RenameConfigFile renames a custom config file inside its same directory and returns the new relative path.
func (s *AppService) RenameConfigFile(accountID, oldRelPath, newName string) (string, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return "", fmt.Errorf("backup service not initialized")
	}

	newRel, err := svc.RenameConfigFile(accountID, oldRelPath, newName)
	if err != nil {
		s.LogError(fmt.Sprintf("重命名配置文件失败 [%s/%s -> %s]: %v", accountID, oldRelPath, newName, err))
		return "", err
	}
	s.LogSuccessDetail(
		"config_editor",
		fmt.Sprintf("%s/%s", accountID, newRel),
		fmt.Sprintf("已重命名配置文件 [%s -> %s]", oldRelPath, newRel),
		[]logger.LogChange{
			{
				Kind:     "file",
				Action:   "replace",
				Key:      oldRelPath,
				OldValue: oldRelPath,
				NewValue: newRel,
			},
		},
	)
	return newRel, nil
}

// GetConfigFileReadOnly reports whether a CS2 config file has the read-only attribute set.
func (s *AppService) GetConfigFileReadOnly(accountID, relPath string) (bool, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return false, fmt.Errorf("backup service not initialized")
	}

	return svc.GetConfigFileReadOnly(accountID, relPath)
}

// SaveConfigFileText securely saves text content to a CS2 config file and optionally restores read-only locking.
func (s *AppService) SaveConfigFileText(accountID, relPath, content string, restoreReadOnly bool) error {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在保存配置文件 [%s/%s]...", accountID, relPath))
	changes, err := svc.SaveConfigFileTextWithReportAndOptions(accountID, relPath, content, restoreReadOnly)
	if err != nil {
		s.LogError(fmt.Sprintf("保存配置文件失败 [%s/%s]: %v", accountID, relPath, err))
		return err
	}
	msg := fmt.Sprintf("成功保存配置文件 [%s/%s]（变更 %d 项）", accountID, relPath, len(changes))
	if restoreReadOnly {
		msg = fmt.Sprintf("成功保存配置文件 [%s/%s]（变更 %d 项，已恢复只读锁定）", accountID, relPath, len(changes))
	}
	s.LogSuccessDetail(
		"config_editor",
		fmt.Sprintf("%s/%s", accountID, relPath),
		msg,
		changes,
	)
	return nil
}
