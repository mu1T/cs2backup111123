package app

import (
	"fmt"
	"strings"

	"cs2backup/internal/backup"
)

// Snapshot API Delegations

// GetSnapshots retrieves all snapshots for the specified account ID.
func (s *AppService) GetSnapshots(accountID string) ([]backup.SnapshotInfo, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	return svc.GetSnapshots(accountID)
}

// CreateSnapshot creates a new immutable snapshot of the account's userdata/730.
func (s *AppService) CreateSnapshot(accountID, note string) (*backup.SnapshotInfo, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在为账号 [%s] 创建配置快照 (备注: %s)...", accountID, note))
	snap, dropped, changes, err := svc.CreateSnapshotWithDetailedReport(accountID, note)
	if err != nil {
		s.LogError(fmt.Sprintf("创建快照失败 [AccountID %s]: %v", accountID, err))
		return nil, err
	}
	s.LogSuccessDetail(
		"backup",
		fmt.Sprintf("%s/%s", accountID, snap.ID),
		fmt.Sprintf("成功创建配置快照 [AccountID %s, ID %s, 文件数 %d, 变动 %d 项]", accountID, snap.ID, snap.TotalFiles, len(changes)),
		changes,
	)
	if len(dropped) > 0 {
		s.LogInfo(fmt.Sprintf(
			"账号 [%s] 历史版本超出上限 %d，已清理最旧的 %d 个: %s",
			accountID, svc.GetRetentionLimit(), len(dropped), strings.Join(dropped, ", "),
		))
	}
	s.emitEvent("app:backup-completed", accountID)
	return snap, nil
}

// RestoreSnapshot restores the specified snapshot into the target account userdata.
func (s *AppService) RestoreSnapshot(accountID, snapshotID string) (*backup.RestoreResult, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在恢复账号 [%s] 的快照版本 [%s] (已自动生成原配置回滚存档)...", accountID, snapshotID))
	res, err := svc.RestoreSnapshotWithReport(accountID, snapshotID)
	if err != nil {
		s.LogError(fmt.Sprintf("还原快照失败 [AccountID %s, ID %s]: %v", accountID, snapshotID, err))
		return res, err
	}
	s.LogSuccessDetail(
		"restore",
		fmt.Sprintf("%s/%s", accountID, snapshotID),
		fmt.Sprintf("成功恢复账号 [%s] 的快照版本 [%s]（变更明细 %d 项）", accountID, snapshotID, len(res.Changes)),
		res.Changes,
	)
	if res != nil && len(res.DroppedVersions) > 0 {
		s.LogInfo(fmt.Sprintf("历史版本超出上限，已清理最旧的 %d 个: %s", len(res.DroppedVersions), strings.Join(res.DroppedVersions, ", ")))
	}
	s.logSteamCloudRestoreGuidance(accountID, res)
	return res, nil
}

// DeleteSnapshot deletes the specified snapshot from disk and manifest.
func (s *AppService) DeleteSnapshot(accountID, snapshotID string) error {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在删除账号 [%s] 的历史快照 [%s]...", accountID, snapshotID))
	if err := svc.DeleteSnapshot(accountID, snapshotID); err != nil {
		s.LogError(fmt.Sprintf("删除快照失败 [AccountID %s, ID %s]: %v", accountID, snapshotID, err))
		return err
	}
	s.LogSuccess(fmt.Sprintf("已成功删除账号 [%s] 的历史快照 [%s]", accountID, snapshotID))
	return nil
}

// CompareSnapshot compares a snapshot against live Steam userdata.
func (s *AppService) CompareSnapshot(accountID, snapshotID string) ([]backup.FileDiffItem, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在比对账号 [%s] 快照 [%s] 与本地实时配置差异...", accountID, snapshotID))
	items, err := svc.CompareSnapshot(accountID, snapshotID)
	if err != nil {
		s.LogError(fmt.Sprintf("差异比对失败 [AccountID %s, ID %s]: %v", accountID, snapshotID, err))
		return nil, err
	}
	s.LogSuccess(fmt.Sprintf("比对完成 [AccountID %s, ID %s]: 共比对 %d 个配置文件", accountID, snapshotID, len(items)))
	return items, nil
}

// UpdateSnapshotNote updates the note of an existing snapshot.
func (s *AppService) UpdateSnapshotNote(accountID, snapshotID, note string) (*backup.SnapshotInfo, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	updated, err := svc.UpdateSnapshotNote(accountID, snapshotID, note)
	if err != nil {
		s.LogError(fmt.Sprintf("修改快照备注失败 [AccountID %s, ID %s]: %v", accountID, snapshotID, err))
		return nil, err
	}
	s.LogSuccess(fmt.Sprintf("已更新账号 [%s] 快照 [%s] 的备注", accountID, snapshotID))
	return updated, nil
}

// ToggleSnapshotPin toggles whether a snapshot is pinned (exempt from auto-pruning).
func (s *AppService) ToggleSnapshotPin(accountID, snapshotID string) (*backup.SnapshotInfo, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	updated, err := svc.ToggleSnapshotPin(accountID, snapshotID)
	if err != nil {
		s.LogError(fmt.Sprintf("切换快照置顶状态失败 [AccountID %s, ID %s]: %v", accountID, snapshotID, err))
		return nil, err
	}
	if updated.Pinned {
		s.LogSuccess(fmt.Sprintf("已置顶账号 [%s] 的快照 [%s]（自动清理时跳过）", accountID, snapshotID))
	} else {
		s.LogSuccess(fmt.Sprintf("已取消账号 [%s] 快照 [%s] 的置顶", accountID, snapshotID))
	}
	return updated, nil
}

// CompareSnapshots compares two snapshots belonging to the same account.
func (s *AppService) CompareSnapshots(accountID, baseSnapshotID, targetSnapshotID string) ([]backup.FileDiffItem, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在比对账号 [%s] 快照 [%s] 与 [%s] 的差异...", accountID, baseSnapshotID, targetSnapshotID))
	items, err := svc.CompareSnapshots(accountID, baseSnapshotID, targetSnapshotID)
	if err != nil {
		s.LogError(fmt.Sprintf("双快照对比失败 [AccountID %s, %s vs %s]: %v", accountID, baseSnapshotID, targetSnapshotID, err))
		return nil, err
	}
	s.LogSuccess(fmt.Sprintf("双快照对比完成 [AccountID %s, %s vs %s]: 共比对 %d 个配置文件", accountID, baseSnapshotID, targetSnapshotID, len(items)))
	return items, nil
}

// GetTextDiff compares two strings line-by-line.
func (s *AppService) GetTextDiff(textA, textB string) (*backup.DiffResult, error) {
	return backup.GetTextDiff(textA, textB)
}

// VerifySnapshotIntegrity re-hashes every file inside a snapshot against its manifest file_hashes.
func (s *AppService) VerifySnapshotIntegrity(accountID, snapshotID string) (*backup.SnapshotIntegrityReport, error) {
	s.mu.RLock()
	svc := s.backupService
	s.mu.RUnlock()
	if svc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	s.LogInfo(fmt.Sprintf("正在校验账号 [%s] 快照 [%s] 的 SHA-256 完整性...", accountID, snapshotID))
	report, err := svc.VerifySnapshotIntegrity(accountID, snapshotID)
	if err != nil {
		s.LogError(fmt.Sprintf("校验快照完整性失败 [AccountID %s, ID %s]: %v", accountID, snapshotID, err))
		return nil, err
	}
	if report.Healthy {
		s.LogSuccess(fmt.Sprintf("快照校验通过 [AccountID %s, ID %s]：共 %d 个文件全部完整", accountID, snapshotID, report.OKCount))
	} else {
		s.LogWarning(fmt.Sprintf(
			"快照校验发现异常 [AccountID %s, ID %s]：完整 %d / 缺失 %d / 损坏 %d / 多余 %d",
			accountID, snapshotID, report.OKCount, report.MissingCount, report.TamperedCount, report.ExtraCount,
		))
	}
	return report, nil
}
