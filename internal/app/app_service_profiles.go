package app

import (
	"fmt"
	"strings"
	"sync"

	"cs2backup/internal/logger"
	"cs2backup/internal/profiles"
)

// profilesSteamRunningChecker allows tests in package app to mock Steam process detection
// deterministically without modifying AppService struct fields or internal/steam.
var (
	profilesSteamRunningCheckerMu sync.RWMutex
	profilesSteamRunningChecker   func() (bool, error)
)

func currentProfilesSteamRunningChecker() func() (bool, error) {
	profilesSteamRunningCheckerMu.RLock()
	fn := profilesSteamRunningChecker
	profilesSteamRunningCheckerMu.RUnlock()
	return fn
}

func setProfilesSteamRunningCheckerForTesting(fn func() (bool, error)) func() {
	profilesSteamRunningCheckerMu.Lock()
	orig := profilesSteamRunningChecker
	profilesSteamRunningChecker = fn
	profilesSteamRunningCheckerMu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			profilesSteamRunningCheckerMu.Lock()
			profilesSteamRunningChecker = orig
			profilesSteamRunningCheckerMu.Unlock()
		})
	}
}

func (s *AppService) profilesService() (*profiles.Service, error) {
	s.mu.RLock()
	bkSvc := s.backupService
	stSvc := s.steamService
	s.mu.RUnlock()

	if bkSvc == nil {
		return nil, fmt.Errorf("backup service not initialized")
	}

	return profiles.NewService(profiles.Options{
		BackupService:       bkSvc,
		SteamService:        stSvc,
		SteamRunningChecker: currentProfilesSteamRunningChecker(),
	}), nil
}

// GetScenePresetSuggestions returns built-in recommended scene profile presets (天梯实战/练枪跑图/录集锦).
func (s *AppService) GetScenePresetSuggestions() []profiles.ScenePresetSuggestion {
	return profiles.DefaultScenePresets()
}

// ListSceneProfiles returns all saved multi-scene configuration profiles sorted newest first.
func (s *AppService) ListSceneProfiles() ([]profiles.SceneProfile, error) {
	svc, err := s.profilesService()
	if err != nil {
		return []profiles.SceneProfile{}, err
	}
	return svc.ListSceneProfiles()
}

// SaveSceneProfile captures current configuration artifacts into a named scene profile.
func (s *AppService) SaveSceneProfile(req profiles.SaveSceneRequest) (*profiles.SceneProfile, error) {
	if req.IncludeAutoexec {
		s.autoexecMu.Lock()
		defer s.autoexecMu.Unlock()
	}

	svc, err := s.profilesService()
	if err != nil {
		return nil, err
	}

	s.LogInfo(fmt.Sprintf("正在保存场景方案「%s」...", strings.TrimSpace(req.Name)))
	profile, err := svc.SaveSceneProfile(req)
	if err != nil {
		s.LogError(fmt.Sprintf("保存场景方案失败: %v", err))
		return nil, err
	}

	s.LogSuccessDetail(
		"profiles",
		profile.ID,
		fmt.Sprintf("已保存场景方案「%s」(%s)", profile.Name, strings.Join(profile.IncludedComponents, ", ")),
		[]logger.LogChange{
			{
				Kind:     "scene",
				Action:   "save",
				Key:      profile.ID,
				NewValue: strings.Join(profile.IncludedComponents, ", "),
				Note:     profile.Name,
			},
		},
	)
	s.emitEvent("profiles:updated", profile.ID)
	return profile, nil
}

// ApplySceneProfile creates a pre-switch rollback snapshot and applies a saved scene profile.
func (s *AppService) ApplySceneProfile(req profiles.ApplySceneRequest) (*profiles.ApplySceneResult, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	svc, err := s.profilesService()
	if err != nil {
		return nil, err
	}

	s.LogInfo(fmt.Sprintf("正在切换场景方案 [%s]...", req.ProfileID))
	res, err := svc.ApplySceneProfile(req)
	if err != nil {
		s.LogError(fmt.Sprintf("应用场景方案 [%s] 失败: %v", req.ProfileID, err))
		return nil, err
	}

	changes := make([]logger.LogChange, 0, len(res.AppliedComponents)+1)
	if res.RollbackSnapshotID != "" {
		changes = append(changes, logger.LogChange{
			Kind:     "snapshot",
			Action:   "add",
			Key:      res.RollbackSnapshotID,
			NewValue: res.AccountID,
			Note:     "场景切换前自动留底",
		})
	}
	for _, comp := range res.AppliedComponents {
		changes = append(changes, logger.LogChange{
			Kind:     "scene",
			Action:   "apply",
			Key:      comp,
			NewValue: res.ProfileName,
		})
	}

	s.LogSuccessDetail(
		"profiles",
		res.ProfileID,
		fmt.Sprintf("已切换至场景方案「%s」（应用项: %s）", res.ProfileName, strings.Join(res.AppliedComponents, ", ")),
		changes,
	)
	if res.RollbackSnapshotID != "" && res.AccountID != "" {
		s.emitEvent("app:backup-completed", res.AccountID)
	}
	s.emitEvent("profiles:updated", res.ProfileID)
	return res, nil
}

// DeleteSceneProfile safely deletes a saved scene profile by ID.
func (s *AppService) DeleteSceneProfile(profileID string) error {
	svc, err := s.profilesService()
	if err != nil {
		return err
	}

	s.LogInfo(fmt.Sprintf("正在删除场景方案 [%s]...", profileID))
	if err := svc.DeleteSceneProfile(profileID); err != nil {
		s.LogError(fmt.Sprintf("删除场景方案 [%s] 失败: %v", profileID, err))
		return err
	}

	s.LogSuccess(fmt.Sprintf("已删除场景方案 [%s]", profileID))
	s.emitEvent("profiles:updated", profileID)
	return nil
}

// CloneAccountConfig clones selected configuration categories from a source account to one or more smurf accounts.
func (s *AppService) CloneAccountConfig(req profiles.SmurfCloneRequest) (*profiles.SmurfCloneResult, error) {
	svc, err := s.profilesService()
	if err != nil {
		return nil, err
	}

	s.LogInfo(fmt.Sprintf("正在将账号 [%s] 配置克隆至 %d 个小号...", req.SourceAccountID, len(req.TargetAccountIDs)))
	res, err := svc.CloneAccountConfig(req)
	if err != nil {
		s.LogError(fmt.Sprintf("小号配置克隆失败: %v", err))
		return nil, err
	}

	changes := make([]logger.LogChange, 0, len(res.Results))
	for _, item := range res.Results {
		if !item.Success {
			changes = append(changes, logger.LogChange{
				Kind:   "account",
				Action: "error",
				Key:    item.TargetAccountID,
				Note:   item.Error,
			})
			continue
		}
		note := fmt.Sprintf("复制 %d 个文件", item.CopiedCount)
		if item.RollbackSnapshotID != "" {
			note += fmt.Sprintf("，留底快照 %s", item.RollbackSnapshotID)
		}
		changes = append(changes, logger.LogChange{
			Kind:     "account",
			Action:   "replace",
			Key:      item.TargetAccountID,
			NewValue: strings.Join(res.Categories, ","),
			Note:     note,
		})
	}

	summary := fmt.Sprintf(
		"小号配置克隆完成 [源 %s]：成功 %d 个，失败 %d 个（分类: %s）",
		res.SourceAccountID, res.SuccessCount, res.FailedCount, strings.Join(res.Categories, ", "),
	)
	if res.FailedCount > 0 {
		s.EmitStructuredLog(logger.LevelWarning, "smurf_clone", res.SourceAccountID, summary, changes)
	} else {
		s.LogSuccessDetail("smurf_clone", res.SourceAccountID, summary, changes)
	}

	if res.SuccessCount > 0 {
		s.emitEvent("backup:updated", res.SourceAccountID)
	}
	return res, nil
}

// GetNetcafeSessionStatus returns the current persisted netcafe temporary session state.
func (s *AppService) GetNetcafeSessionStatus() (*profiles.NetcafeSessionStatus, error) {
	svc, err := s.profilesService()
	if err != nil {
		return nil, err
	}
	return svc.GetNetcafeSessionStatus()
}

// PickNetcafePortablePackage opens a file picker for choosing a portable ZIP package for netcafe mode.
func (s *AppService) PickNetcafePortablePackage() (string, error) {
	s.mu.RLock()
	picker := s.singlePicker
	s.mu.RUnlock()

	if picker == nil {
		return "", fmt.Errorf("file picker not configured")
	}

	file, err := picker("选择网吧临时便携配置包", "CS2 便携配置包 (*.zip)", "*.zip")
	if err != nil {
		s.LogError(fmt.Sprintf("选择网吧便携配置包异常: %v", err))
		return "", err
	}
	return strings.TrimSpace(file), nil
}

// EnterNetcafeSession captures the host machine baseline and applies the user's temporary config.
func (s *AppService) EnterNetcafeSession(req profiles.EnterNetcafeRequest) (*profiles.NetcafeSessionStatus, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	svc, err := s.profilesService()
	if err != nil {
		return nil, err
	}

	s.LogInfo(fmt.Sprintf("正在进入网吧无痕临时模式（目标账号: %s）...", req.TargetAccountID))
	status, err := svc.EnterNetcafeSession(req)
	if err != nil {
		s.LogError(fmt.Sprintf("进入网吧无痕临时模式失败: %v", err))
		return nil, err
	}

	s.LogSuccessDetail(
		"netcafe",
		status.SessionID,
		fmt.Sprintf(
			"已进入网吧无痕临时模式 [%s]：来源 %s，应用 CFG %d 个（新增 %d 个）",
			status.SessionID, status.SourceLabel, status.AppliedCFGCount, len(status.AddedCFGFiles),
		),
		[]logger.LogChange{
			{
				Kind:     "netcafe",
				Action:   "enter",
				Key:      status.TargetAccountID,
				NewValue: status.SourceLabel,
				Note:     fmt.Sprintf("新增 CFG %d 个", len(status.AddedCFGFiles)),
			},
		},
	)
	s.emitEvent("netcafe:updated", status)
	if status.TempImportedSourceID != "" {
		s.emitEvent("backup:updated", status.TempImportedSourceID)
	}
	return status, nil
}

// ExitNetcafeSession restores the original host machine baseline and removes temporary user traces.
func (s *AppService) ExitNetcafeSession(req profiles.ExitNetcafeRequest) (*profiles.ExitNetcafeResult, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	svc, err := s.profilesService()
	if err != nil {
		return nil, err
	}

	s.LogInfo("正在退出网吧无痕临时模式并还原原机配置...")
	res, err := svc.ExitNetcafeSession(req)
	if err != nil {
		s.LogError(fmt.Sprintf("退出网吧无痕临时模式失败: %v", err))
		return nil, err
	}

	summary := fmt.Sprintf(
		"已退出网吧临时模式 [%s]：还原原机 CFG %d 个，清理新增临时 CFG %d 个",
		res.SessionID, len(res.RestoredCFGFiles), len(res.DeletedCFGFiles),
	)
	changes := []logger.LogChange{
		{
			Kind:     "netcafe",
			Action:   "exit",
			Key:      res.TargetAccountID,
			NewValue: fmt.Sprintf("restored=%d, deleted=%d", len(res.RestoredCFGFiles), len(res.DeletedCFGFiles)),
			Note:     res.DeletedTempImportID,
		},
	}
	if len(res.Warnings) > 0 {
		s.EmitStructuredLog(logger.LevelWarning, "netcafe", res.SessionID, summary+"（含警告）", changes)
	} else {
		s.LogSuccessDetail("netcafe", res.SessionID, summary, changes)
	}
	s.emitEvent("netcafe:updated", nil)
	if res.DeletedTempImportID != "" {
		s.emitEvent("backup:updated", res.DeletedTempImportID)
	}
	return res, nil
}
