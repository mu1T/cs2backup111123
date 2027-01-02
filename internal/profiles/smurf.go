package profiles

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cs2backup/internal/backup"
)

func resolveSmurfCategories(rawCategories []string, preserveTargetVideo bool) ([]string, bool, error) {
	selected := make(map[string]bool, len(backup.AllRestoreCategories))

	if len(rawCategories) == 0 {
		// Default to the 5 userdata file categories; launch_options stays opt-in because it
		// requires Steam to be closed before mutating localconfig.vdf.
		for _, cat := range backup.UserdataFileRestoreCategories {
			selected[cat] = true
		}
	} else {
		validSet := make(map[string]bool, len(backup.AllRestoreCategories))
		for _, cat := range backup.AllRestoreCategories {
			validSet[cat] = true
		}
		for _, raw := range rawCategories {
			cat := strings.ToLower(strings.TrimSpace(raw))
			if cat == "" {
				continue
			}
			if !validSet[cat] {
				return nil, false, fmt.Errorf("未知的克隆分类: %s", raw)
			}
			selected[cat] = true
		}
		if len(selected) == 0 {
			return nil, false, errors.New("至少需要选择一个克隆分类")
		}
	}

	if preserveTargetVideo {
		delete(selected, backup.RestoreCategoryVideo)
	}

	canonical := make([]string, 0, len(selected))
	for _, cat := range backup.AllRestoreCategories {
		if selected[cat] {
			canonical = append(canonical, cat)
		}
	}
	if len(canonical) == 0 {
		return nil, false, errors.New("已勾选保留小号画质且未选择其他克隆分类，请至少保留一项配置分类")
	}

	return canonical, selected[backup.RestoreCategoryLaunchOptions], nil
}

// CloneAccountConfig clones selected configuration categories from one source account to one
// or more target accounts, refreshing the source backup snapshot first if live data exists
// and delegating each target restore to backup.Service.RestoreUserSelectiveWithReport so
// every target gets its own automatic pre-restore rollback snapshot and Steam Cloud preservation.
func (s *Service) CloneAccountConfig(req SmurfCloneRequest) (*SmurfCloneResult, error) {
	bp, err := s.backupPath()
	if err != nil {
		return nil, err
	}
	sp, err := s.steamPath()
	if err != nil {
		return nil, err
	}

	sourceID, err := validateAccountID(req.SourceAccountID)
	if err != nil {
		return nil, fmt.Errorf("源账号无效: %w", err)
	}

	if len(req.TargetAccountIDs) == 0 {
		return nil, errors.New("请至少选择一个目标小号")
	}

	seen := make(map[string]bool, len(req.TargetAccountIDs))
	targets := make([]string, 0, len(req.TargetAccountIDs))
	for _, rawTarget := range req.TargetAccountIDs {
		targetID, tErr := validateAccountID(rawTarget)
		if tErr != nil {
			return nil, fmt.Errorf("目标账号无效: %w", tErr)
		}
		if targetID == sourceID {
			return nil, fmt.Errorf("%w: 目标账号列表中包含源账号 [%s]", ErrSelfCloneNotAllowed, sourceID)
		}
		if seen[targetID] {
			continue
		}
		seen[targetID] = true
		targets = append(targets, targetID)
	}
	if len(targets) == 0 {
		return nil, errors.New("请至少选择一个有效的目标小号")
	}

	categories, includesLaunchOptions, err := resolveSmurfCategories(req.Categories, req.PreserveTargetVideo)
	if err != nil {
		return nil, err
	}

	if includesLaunchOptions {
		if err := s.requireSteamClosed("克隆启动项到小号"); err != nil {
			return nil, err
		}
	}

	// Ensure source has a fresh backup snapshot/mirror when live 730/ exists;
	// otherwise verify an existing backup mirror is available (e.g. remote_* or archived source).
	var sourceSnapshotID string
	liveSource730 := filepath.Join(sp, "userdata", sourceID, "730")
	if fi, statErr := os.Stat(liveSource730); statErr == nil && fi.IsDir() {
		_, snap, _, bkErr := s.backupSvc.BackupUserWithDetailedReport(sourceID)
		if bkErr != nil {
			return nil, fmt.Errorf("刷新源账号 [%s] 最新备份快照失败: %w", sourceID, bkErr)
		}
		if snap != nil {
			sourceSnapshotID = snap.ID
		}
	} else {
		mirror730 := filepath.Join(bp, "userdata_backup", sourceID, "730")
		if mfi, mErr := os.Stat(mirror730); mErr != nil || !mfi.IsDir() {
			return nil, fmt.Errorf("源账号 [%s] 不存在实时配置目录或可用备份镜像", sourceID)
		}
	}

	result := &SmurfCloneResult{
		SourceAccountID:     sourceID,
		SourceSnapshotID:    sourceSnapshotID,
		Categories:          categories,
		PreserveTargetVideo: req.PreserveTargetVideo,
		TotalTargets:        len(targets),
		Results:             make([]SmurfCloneTargetResult, 0, len(targets)),
	}

	for _, targetID := range targets {
		beforeSnaps := make(map[string]bool)
		if existingSnaps, snapErr := s.backupSvc.GetSnapshots(targetID); snapErr == nil {
			for _, sn := range existingSnaps {
				beforeSnaps[sn.ID] = true
			}
		}

		restoreRes, restoreErr := s.backupSvc.RestoreUserSelectiveWithReport(targetID, sourceID, categories)
		if restoreErr != nil {
			result.FailedCount++
			result.Results = append(result.Results, SmurfCloneTargetResult{
				TargetAccountID: targetID,
				Success:         false,
				RestoredFiles:   []string{},
				Error:           restoreErr.Error(),
			})
			continue
		}

		var rollbackSnapID string
		if afterSnaps, snapErr := s.backupSvc.GetSnapshots(targetID); snapErr == nil {
			for _, sn := range afterSnaps {
				if !beforeSnaps[sn.ID] {
					rollbackSnapID = sn.ID
					break
				}
			}
		}

		restoredFiles := []string{}
		var loRestored, loSkipped bool
		if restoreRes != nil {
			if restoreRes.RestoredFiles != nil {
				restoredFiles = restoreRes.RestoredFiles
			}
			loRestored = restoreRes.LaunchOptionsRestored
			loSkipped = restoreRes.LaunchOptionsSkipped
		}

		result.SuccessCount++
		result.Results = append(result.Results, SmurfCloneTargetResult{
			TargetAccountID:       targetID,
			Success:               true,
			RollbackSnapshotID:    rollbackSnapID,
			CopiedCount:           len(restoredFiles),
			RestoredFiles:         restoredFiles,
			LaunchOptionsRestored: loRestored,
			LaunchOptionsSkipped:  loSkipped,
		})
	}

	return result, nil
}
