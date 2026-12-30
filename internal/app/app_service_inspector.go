package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/steam"
	"cs2backup/internal/vcfg"
)

// GetAccountConfigProfile resolves the read-only four-layer effective Config Profile
// (engine defaults < machine convars < user convars & keys < autoexec.cfg / launch +exec / +cvar)
// for the given Steam Account ID. Never modifies any .vcfg or CFG files.
func (s *AppService) GetAccountConfigProfile(accountID string) (*vcfg.ConfigProfile, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, fmt.Errorf("accountID 不能为空")
	}

	steamPath := strings.TrimSpace(s.GetSteamPath())
	if accountID != "game_cfg" {
		userdataRoot := "userdata"
		if steamPath != "" {
			userdataRoot = filepath.Join(steamPath, "userdata")
		}
		if _, _, err := atomicfile.ResolveSingleChild(userdataRoot, accountID); err != nil {
			return nil, fmt.Errorf("账号 ID 非法: %w", err)
		}
	}

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		cfgDir = ""
	}

	launchOptions := ""
	if accountID != "game_cfg" {
		if opts, launchErr := s.GetLaunchOptions(accountID); launchErr == nil {
			launchOptions = opts
		}
	}

	profile, err := vcfg.ResolveAccountProfile(steamPath, cfgDir, accountID, launchOptions)
	if err != nil {
		s.LogError(fmt.Sprintf("读取账号配置总览失败 [%s]: %v", accountID, err))
		return nil, err
	}
	return profile, nil
}

// DiagnoseAccountConfig runs purely read-only Config Doctor static diagnostics
// across Userdata, Game CFG, launch options, and live cs2.exe status for accountID.
// Never modifies any file on disk.
func (s *AppService) DiagnoseAccountConfig(accountID string) (*vcfg.DoctorReport, error) {
	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, fmt.Errorf("accountID 不能为空")
	}

	profile, err := s.GetAccountConfigProfile(accountID)
	if err != nil {
		return nil, err
	}

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		cfgDir = ""
	}

	cs2Running, _ := s.IsCS2Running()
	var cloudStatus *steam.SteamCloudStatus
	if accountID != "game_cfg" {
		cloudStatus = steam.DetectSteamCloudStatus(strings.TrimSpace(s.GetSteamPath()), accountID)
	}
	return vcfg.DiagnoseProfile(profile, vcfg.DoctorOptions{
		GameCFGDir: cfgDir,
		CS2Running: cs2Running,
		SteamCloud: cloudStatus,
	}), nil
}

// CompareAccountProfiles computes a strictly read-only cross-account Semantic Diff
// between two locally scanned Steam accounts, highlighting account-specific .vcfg and
// launch-option differences while annotating settings uniformly overridden by shared autoexec.cfg.
func (s *AppService) CompareAccountProfiles(leftAccountID, rightAccountID string) (*vcfg.SemanticDiffReport, error) {
	leftID := strings.TrimSpace(leftAccountID)
	rightID := strings.TrimSpace(rightAccountID)
	if leftID == "" || rightID == "" {
		return nil, fmt.Errorf("对比的两个账号 ID 不能为空")
	}
	if leftID == "game_cfg" || rightID == "game_cfg" {
		return nil, fmt.Errorf("跨账号对比仅支持本地 Steam 账号")
	}

	leftProfile, err := s.GetAccountConfigProfile(leftID)
	if err != nil {
		return nil, fmt.Errorf("读取左侧账号 [%s] 配置失败: %w", leftID, err)
	}
	rightProfile, err := s.GetAccountConfigProfile(rightID)
	if err != nil {
		return nil, fmt.Errorf("读取右侧账号 [%s] 配置失败: %w", rightID, err)
	}

	return vcfg.BuildSemanticDiff(leftProfile, rightProfile, vcfg.SemanticDiffOptions{
		Mode:               vcfg.SemanticDiffModeCrossAccount,
		LeftLabel:          leftID,
		RightLabel:         rightID,
		LiveAutoexecExists: leftProfile.AutoexecExists || rightProfile.AutoexecExists,
	}), nil
}

// CompareSnapshotSemanticDiff computes a strictly .vcfg-only Semantic Diff for an account's
// snapshot against live local userdata (when targetSnapshotID == "") or against another snapshot
// (when targetSnapshotID != ""). Live autoexec.cfg is never merged into either side; instead,
// LiveAutoexecExists and AutoexecNotice indicate whether live autoexec.cfg may override values in-game.
func (s *AppService) CompareSnapshotSemanticDiff(accountID, snapshotID, targetSnapshotID string) (*vcfg.SemanticDiffReport, error) {
	acctID := strings.TrimSpace(accountID)
	baseID := strings.TrimSpace(snapshotID)
	targetID := strings.TrimSpace(targetSnapshotID)

	if acctID == "" || acctID == "game_cfg" {
		return nil, fmt.Errorf("账号 ID 无效")
	}
	if baseID == "" {
		return nil, fmt.Errorf("基准快照 ID 不能为空")
	}

	backupPath := strings.TrimSpace(s.GetBackupPath())
	if backupPath == "" {
		return nil, fmt.Errorf("备份仓库路径未配置")
	}

	snapshotsRoot := filepath.Join(backupPath, "snapshots")
	accountSnapsDir, _, err := atomicfile.ResolveSingleChild(snapshotsRoot, acctID)
	if err != nil {
		return nil, fmt.Errorf("账号 ID 非法: %w", err)
	}
	leftSnapDir, _, err := atomicfile.ResolveSingleChild(accountSnapsDir, baseID)
	if err != nil {
		return nil, fmt.Errorf("基准快照 ID 非法: %w", err)
	}
	if fi, statErr := os.Stat(leftSnapDir); statErr != nil || !fi.IsDir() {
		return nil, fmt.Errorf("基准快照目录不存在: %s", leftSnapDir)
	}

	leftProfile, err := vcfg.ResolveSnapshotProfile(leftSnapDir)
	if err != nil {
		return nil, fmt.Errorf("解析基准快照 [%s] 失败: %w", baseID, err)
	}

	var (
		rightProfile *vcfg.ConfigProfile
		mode         string
		rightLabel   string
	)
	if targetID == "" {
		steamPath := strings.TrimSpace(s.GetSteamPath())
		if steamPath == "" {
			return nil, fmt.Errorf("Steam 路径未配置")
		}
		userdataRoot := filepath.Join(steamPath, "userdata")
		accountUserdataDir, _, err := atomicfile.ResolveSingleChild(userdataRoot, acctID)
		if err != nil {
			return nil, fmt.Errorf("账号目录非法: %w", err)
		}
		liveDir := filepath.Join(accountUserdataDir, "730")
		rightProfile, err = vcfg.ResolveSnapshotProfile(liveDir)
		if err != nil {
			return nil, fmt.Errorf("解析本地实时 .vcfg 失败: %w", err)
		}
		mode = vcfg.SemanticDiffModeSnapshotLive
		rightLabel = "本地配置"
	} else {
		rightSnapDir, _, err := atomicfile.ResolveSingleChild(accountSnapsDir, targetID)
		if err != nil {
			return nil, fmt.Errorf("目标快照 ID 非法: %w", err)
		}
		if fi, statErr := os.Stat(rightSnapDir); statErr != nil || !fi.IsDir() {
			return nil, fmt.Errorf("目标快照目录不存在: %s", rightSnapDir)
		}
		rightProfile, err = vcfg.ResolveSnapshotProfile(rightSnapDir)
		if err != nil {
			return nil, fmt.Errorf("解析目标快照 [%s] 失败: %w", targetID, err)
		}
		mode = vcfg.SemanticDiffModeSnapshotPair
		rightLabel = targetID
	}

	liveAutoexecExists := false
	if cfgDir, cfgErr := s.GetCS2CFGPath(); cfgErr == nil {
		resolvedCFG := vcfg.ResolveGameCFGDir(cfgDir)
		if resolvedCFG != "" {
			if fi, statErr := os.Stat(filepath.Join(resolvedCFG, vcfg.AutoexecFileName)); statErr == nil && !fi.IsDir() {
				liveAutoexecExists = true
			}
		}
	}

	return vcfg.BuildSemanticDiff(leftProfile, rightProfile, vcfg.SemanticDiffOptions{
		Mode:               mode,
		LeftLabel:          baseID,
		RightLabel:         rightLabel,
		LiveAutoexecExists: liveAutoexecExists,
	}), nil
}

// GetManagedKeybinds inspects the global game/csgo/cfg/autoexec.cfg managed bind block,
// handwritten bind conflicts, and whether accountID's Steam launch options include +exec autoexec.cfg.
// Strictly read-only; never modifies any .vcfg or CFG files.
func (s *AppService) GetManagedKeybinds(accountID string) (*vcfg.ManagedKeybindsState, error) {
	acctID := strings.TrimSpace(accountID)
	if acctID != "" && acctID != "game_cfg" {
		steamPath := strings.TrimSpace(s.GetSteamPath())
		userdataRoot := "userdata"
		if steamPath != "" {
			userdataRoot = filepath.Join(steamPath, "userdata")
		}
		if _, _, err := atomicfile.ResolveSingleChild(userdataRoot, acctID); err != nil {
			return nil, fmt.Errorf("账号 ID 非法: %w", err)
		}
	}

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		cfgDir = ""
	}

	launchOptions := ""
	if acctID != "" && acctID != "game_cfg" {
		if opts, launchErr := s.GetLaunchOptions(acctID); launchErr == nil {
			launchOptions = opts
		}
	}

	state, err := vcfg.InspectManagedKeybinds(cfgDir, launchOptions)
	if err != nil {
		s.LogError(fmt.Sprintf("读取 autoexec.cfg 改键失败: %v", err))
		return nil, err
	}
	return state, nil
}

// SaveManagedKeybind safely writes a rebind, add-bind, unbind, or single-key revert into the
// managed bind block at the end of game/csgo/cfg/autoexec.cfg using atomicfile.Write.
// Never modifies any CS2 .vcfg file.
func (s *AppService) SaveManagedKeybind(req vcfg.ManagedKeybindMutation) (*vcfg.ManagedKeybindWriteReport, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfgDir) == "" {
		return nil, fmt.Errorf("未定位到 CS2 配置目录（game/csgo/cfg），请先在路径设置中指定 Steam 或 CS2 目录")
	}

	s.LogInfo("正在保存改键到 autoexec.cfg...")
	report, err := vcfg.SaveManagedKeybindFile(cfgDir, req)
	if err != nil {
		s.LogError(fmt.Sprintf("保存改键失败: %v", err))
		return nil, err
	}

	summary := fmt.Sprintf("已更新 autoexec.cfg 改键（共 %d 项）", report.EntryCount)
	if report.RemovedBlock {
		summary = "已移除 autoexec.cfg 里空的改键区"
	} else if report.Created {
		summary = fmt.Sprintf("已新建 autoexec.cfg 并保存改键（共 %d 项）", report.EntryCount)
	}
	s.LogSuccessDetail("keybind", report.AutoexecPath, summary, report.Changes)
	return report, nil
}

// ClearManagedKeybinds atomically removes the managed bind block from game/csgo/cfg/autoexec.cfg,
// leaving all handwritten lines, crosshair block, viewmodel block, and managed scripts block untouched.
func (s *AppService) ClearManagedKeybinds() (*vcfg.ManagedKeybindWriteReport, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfgDir) == "" {
		return nil, fmt.Errorf("未找到 CS2 配置目录（game/csgo/cfg），请先在设置里指定 Steam 或 CS2 目录")
	}

	s.LogInfo("正在撤销 autoexec.cfg 里的工具改键...")
	report, err := vcfg.ClearManagedKeybindsFile(cfgDir)
	if err != nil {
		s.LogError(fmt.Sprintf("撤销工具改键失败: %v", err))
		return nil, err
	}

	if report.RemovedBlock {
		s.LogSuccessDetail("keybind", report.AutoexecPath, fmt.Sprintf("已撤销全部工具改键（移出 %d 项）", len(report.Changes)), report.Changes)
	} else {
		s.LogInfo("autoexec.cfg 里还没有工具改键，不用清空")
	}
	return report, nil
}

// GetManagedScripts inspects the global game/csgo/cfg/autoexec.cfg managed script & alias block,
// handwritten alias conflicts, and whether accountID's Steam launch options include +exec autoexec.cfg.
// Strictly read-only; never modifies any .vcfg or CFG files.
func (s *AppService) GetManagedScripts(accountID string) (*vcfg.ManagedScriptsState, error) {
	acctID := strings.TrimSpace(accountID)
	if acctID != "" && acctID != "game_cfg" {
		steamPath := strings.TrimSpace(s.GetSteamPath())
		userdataRoot := "userdata"
		if steamPath != "" {
			userdataRoot = filepath.Join(steamPath, "userdata")
		}
		if _, _, err := atomicfile.ResolveSingleChild(userdataRoot, acctID); err != nil {
			return nil, fmt.Errorf("账号 ID 非法: %w", err)
		}
	}

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		cfgDir = ""
	}

	launchOptions := ""
	if acctID != "" && acctID != "game_cfg" {
		if opts, launchErr := s.GetLaunchOptions(acctID); launchErr == nil {
			launchOptions = opts
		}
	}

	state, err := vcfg.InspectManagedScripts(cfgDir, launchOptions)
	if err != nil {
		s.LogError(fmt.Sprintf("读取自定义脚本失败: %v", err))
		return nil, err
	}
	return state, nil
}

// SaveManagedScript atomically persists a custom alias/script into the managed scripts block
// (strictly before the managed keybinds block) in game/csgo/cfg/autoexec.cfg, optionally binding a key.
func (s *AppService) SaveManagedScript(req vcfg.ManagedScriptMutation) (*vcfg.ManagedScriptWriteReport, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfgDir) == "" {
		return nil, fmt.Errorf("未找到 CS2 配置目录（game/csgo/cfg），请先在设置里指定 Steam 或 CS2 目录")
	}

	s.LogInfo(fmt.Sprintf("正在保存脚本「%s」到 autoexec.cfg...", strings.TrimSpace(req.Script.ID)))
	report, err := vcfg.SaveManagedScriptFile(cfgDir, req)
	if err != nil {
		s.LogError(fmt.Sprintf("保存脚本失败: %v", err))
		return nil, err
	}

	summary := fmt.Sprintf("已更新 autoexec.cfg 脚本（共 %d 个）", report.ScriptCount)
	if report.Created {
		summary = fmt.Sprintf("已新建 autoexec.cfg 并保存脚本（共 %d 个）", report.ScriptCount)
	}
	if len(report.BoundKeysAffected) > 0 {
		summary += fmt.Sprintf("，同时绑好了按键：%s", strings.Join(report.BoundKeysAffected, "、"))
	}
	if req.AllowOfflineRestricted {
		summary += "（仅本地跑图用）"
	}
	s.LogSuccessDetail("script", report.AutoexecPath, summary, report.Changes)
	return report, nil
}

// DeleteManagedScript atomically deletes one managed script from game/csgo/cfg/autoexec.cfg,
// optionally removing managed keybinds targeting that script.
func (s *AppService) DeleteManagedScript(req vcfg.ManagedScriptDeleteRequest) (*vcfg.ManagedScriptWriteReport, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfgDir) == "" {
		return nil, fmt.Errorf("未找到 CS2 配置目录（game/csgo/cfg），请先在设置里指定 Steam 或 CS2 目录")
	}

	s.LogInfo(fmt.Sprintf("正在删除脚本「%s」...", strings.TrimSpace(req.ID)))
	report, err := vcfg.DeleteManagedScriptFile(cfgDir, req)
	if err != nil {
		s.LogError(fmt.Sprintf("删除脚本失败: %v", err))
		return nil, err
	}

	if len(report.Changes) > 0 {
		summary := fmt.Sprintf("已删除脚本「%s」（还剩 %d 个）", strings.TrimSpace(req.ID), report.ScriptCount)
		if len(report.BoundKeysAffected) > 0 {
			summary += fmt.Sprintf("，顺带清掉了按键：%s", strings.Join(report.BoundKeysAffected, "、"))
		}
		s.LogSuccessDetail("script", report.AutoexecPath, summary, report.Changes)
	} else {
		s.LogInfo(fmt.Sprintf("autoexec.cfg 里没找到脚本「%s」", strings.TrimSpace(req.ID)))
	}
	return report, nil
}

// ClearManagedScripts atomically clears the entire managed scripts block from game/csgo/cfg/autoexec.cfg.
func (s *AppService) ClearManagedScripts(removeBoundKeybinds bool) (*vcfg.ManagedScriptWriteReport, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfgDir) == "" {
		return nil, fmt.Errorf("未找到 CS2 配置目录（game/csgo/cfg），请先在设置里指定 Steam 或 CS2 目录")
	}

	s.LogInfo("正在清空自定义脚本...")
	report, err := vcfg.ClearManagedScriptsFile(cfgDir, removeBoundKeybinds)
	if err != nil {
		s.LogError(fmt.Sprintf("清空自定义脚本失败: %v", err))
		return nil, err
	}

	if report.RemovedBlock {
		summary := fmt.Sprintf("已清空自定义脚本（共移出 %d 项）", len(report.Changes))
		if len(report.BoundKeysAffected) > 0 {
			summary += fmt.Sprintf("，顺带清掉了按键：%s", strings.Join(report.BoundKeysAffected, "、"))
		}
		s.LogSuccessDetail("script", report.AutoexecPath, summary, report.Changes)
	} else {
		s.LogInfo("autoexec.cfg 里还没有自定义脚本，不用清空")
	}
	return report, nil
}
