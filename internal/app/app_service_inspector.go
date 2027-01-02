package app

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
	"cs2backup/internal/steam"
	"cs2backup/internal/vcfg"
	"cs2backup/internal/video"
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
	report := vcfg.DiagnoseProfile(profile, vcfg.DoctorOptions{
		GameCFGDir: cfgDir,
		CS2Running: cs2Running,
		SteamCloud: cloudStatus,
	})

	// Environment check: display-mode compatibility (cs2_video.txt vs real monitor modes)
	if accountID != "game_cfg" {
		compat, _ := video.CheckAccountVideoCompatibility(strings.TrimSpace(s.GetSteamPath()), accountID)
		appendDisplayCompatDoctorCheck(report, compat)
	}

	// Environment check: Windows mouse settings (Enhance Pointer Precision & 6/11 sensitivity)
	mouseSettings, mouseErr := currentMouseSettings()
	mouseCheck, mouseFinding := buildMouseSettingsDoctorCheck(mouseSettings, mouseErr)
	report.Checks = append(report.Checks, mouseCheck)
	if mouseFinding != nil {
		report.Findings = append(report.Findings, *mouseFinding)
	}

	recomputeDoctorSummary(report)
	return report, nil
}

func appendDisplayCompatDoctorCheck(report *vcfg.DoctorReport, compat *video.DisplayModeCompatibility) {
	if report == nil || compat == nil {
		return
	}
	item := vcfg.DoctorCheckItem{
		ID:           "display_mode_compat",
		Category:     vcfg.DoctorCategoryEnvironment,
		Name:         "显示模式兼容性",
		ActionKind:   vcfg.DoctorActionNone,
		ActionTarget: "",
		Evidence:     []string{},
	}
	if compat.ConfiguredWidth > 0 && compat.ConfiguredHeight > 0 {
		modeStr := fmt.Sprintf("%dx%d", compat.ConfiguredWidth, compat.ConfiguredHeight)
		if compat.ConfiguredRefresh > 0 {
			modeStr = fmt.Sprintf("%s @ %dHz", modeStr, compat.ConfiguredRefresh)
		}
		item.Evidence = append(item.Evidence, modeStr)
	}

	switch compat.Status {
	case video.DisplayCompatWarning:
		item.Status = vcfg.DoctorSeverityWarning
		item.Summary = compat.Summary
		if compat.MaxSupportedRefresh > 0 {
			item.Evidence = append(item.Evidence, fmt.Sprintf("最高 %dHz", compat.MaxSupportedRefresh))
		}
		report.Checks = append(report.Checks, item)
		report.Findings = append(report.Findings, vcfg.DoctorFinding{
			ID:           "display_mode_compat",
			Severity:     vcfg.DoctorSeverityWarning,
			Category:     vcfg.DoctorCategoryEnvironment,
			Title:        "视频分辨率或刷新率可能不受显示器支持",
			Detail:       compat.Detail,
			Evidence:     item.Evidence,
			ActionKind:   vcfg.DoctorActionNone,
			ActionTarget: "",
		})
	case video.DisplayCompatOK:
		item.Status = vcfg.DoctorStatusPass
		item.Summary = compat.Summary
		report.Checks = append(report.Checks, item)
	default:
		item.Status = vcfg.DoctorStatusInfo
		item.Summary = compat.Summary
		report.Checks = append(report.Checks, item)
	}
}

func recomputeDoctorSummary(report *vcfg.DoctorReport) {
	if report == nil {
		return
	}
	warnings := 0
	suggestions := 0
	for _, f := range report.Findings {
		switch f.Severity {
		case vcfg.DoctorSeverityWarning:
			warnings++
		case vcfg.DoctorSeveritySuggestion:
			suggestions++
		}
	}
	passed := 0
	for _, c := range report.Checks {
		if c.Status == vcfg.DoctorStatusPass {
			passed++
		}
	}
	report.WarningCount = warnings
	report.SuggestionCount = suggestions
	report.PassedCount = passed
	report.Healthy = warnings == 0 && suggestions == 0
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

// GetManagedConvars inspects the managed overview parameters block in game/csgo/cfg/autoexec.cfg
// alongside whether accountID's Steam launch options contain +exec autoexec.cfg. Strictly read-only.
func (s *AppService) GetManagedConvars(accountID string) (*vcfg.ManagedConvarsState, error) {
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

	state, err := vcfg.InspectManagedConvars(cfgDir, launchOptions)
	if err != nil {
		s.LogError(fmt.Sprintf("读取常用参数设置失败: %v", err))
		return nil, err
	}
	return state, nil
}

// SaveManagedConvars atomically persists batch overview ConVar edits into the dedicated managed
// block in game/csgo/cfg/autoexec.cfg. Never modifies any CS2 .vcfg file.
func (s *AppService) SaveManagedConvars(req vcfg.ManagedConvarsMutation) (*vcfg.ManagedConvarsWriteReport, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfgDir) == "" {
		return nil, fmt.Errorf("未找到 CS2 配置目录（game/csgo/cfg），请先在设置里指定 Steam 或 CS2 目录")
	}

	s.LogInfo("正在写入常用参数到 autoexec.cfg...")
	report, err := vcfg.SaveManagedConvarsFile(cfgDir, req)
	if err != nil {
		s.LogError(fmt.Sprintf("保存常用参数失败: %v", err))
		return nil, err
	}

	summary := fmt.Sprintf("已更新 autoexec.cfg 常用参数（共 %d 项）", report.EntryCount)
	if report.RemovedBlock {
		summary = "已移出 autoexec.cfg 里空的常用参数区"
	} else if report.Created {
		summary = fmt.Sprintf("已新建 autoexec.cfg 并保存常用参数（共 %d 项）", report.EntryCount)
	}
	if len(report.Changes) > 0 || report.RemovedBlock || report.Created {
		s.LogSuccessDetail("convar", report.AutoexecPath, summary, report.Changes)
	} else {
		s.LogInfo("常用参数没有变化，未改写 autoexec.cfg")
	}
	return report, nil
}

// ClearManagedConvars atomically removes the managed overview parameters block from game/csgo/cfg/autoexec.cfg,
// leaving all handwritten lines, crosshair, viewmodel, script, and keybind blocks intact.
func (s *AppService) ClearManagedConvars() (*vcfg.ManagedConvarsWriteReport, error) {
	s.autoexecMu.Lock()
	defer s.autoexecMu.Unlock()

	cfgDir, err := s.GetCS2CFGPath()
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(cfgDir) == "" {
		return nil, fmt.Errorf("未找到 CS2 配置目录（game/csgo/cfg），请先在设置里指定 Steam 或 CS2 目录")
	}

	s.LogInfo("正在清空 autoexec.cfg 里的常用参数设置...")
	report, err := vcfg.ClearManagedConvarsFile(cfgDir)
	if err != nil {
		s.LogError(fmt.Sprintf("清空常用参数设置失败: %v", err))
		return nil, err
	}

	if report.RemovedBlock {
		s.LogSuccessDetail("convar", report.AutoexecPath, fmt.Sprintf("已清空全部常用参数设置（共移出 %d 项）", len(report.Changes)), report.Changes)
	} else {
		s.LogInfo("autoexec.cfg 里还没有写入常用参数，不用清空")
	}
	return report, nil
}

var pngMagicHeader = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

const (
	maxConfigCardPNGBytes  = 10 * 1024 * 1024
	maxConfigCardTextBytes = 2 * 1024 * 1024
)

func sanitizeConfigCardFilename(name, ext string) string {
	clean := strings.TrimSpace(name)
	clean = strings.ReplaceAll(clean, "\\", "_")
	clean = strings.ReplaceAll(clean, "/", "_")
	clean = filepath.Base(clean)
	replacer := strings.NewReplacer(":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	clean = strings.TrimSpace(replacer.Replace(clean))
	if clean == "" || clean == "." || clean == ".." {
		clean = "cs2-config-card"
	}
	if !strings.HasSuffix(strings.ToLower(clean), "."+ext) {
		clean += "." + ext
	}
	return clean
}

// SaveConfigCardFile prompts for a native save path and writes a shareable CS2 config card
// as either a PNG image (base64 encoded) or Markdown/plain text document.
// Returns ("", nil) if the user cancels the save dialog.
func (s *AppService) SaveConfigCardFile(defaultFilename, format, content string) (string, error) {
	fmtKind := strings.ToLower(strings.TrimSpace(format))
	var (
		payload       []byte
		title         string
		filterDisplay string
		filterPattern string
	)

	switch fmtKind {
	case "png":
		raw := strings.TrimSpace(content)
		if idx := strings.Index(raw, "base64,"); idx >= 0 {
			raw = strings.TrimSpace(raw[idx+len("base64,"):])
		}
		if raw == "" {
			return "", fmt.Errorf("图片内容为空，无法保存")
		}
		// Base64 expands 3 bytes to 4 chars; reject oversized inputs before allocating full buffer.
		if len(raw) > (maxConfigCardPNGBytes/3+2)*4 {
			return "", fmt.Errorf("图片体积超过 10MB 限制，无法保存")
		}
		decoded, err := base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return "", fmt.Errorf("图片编码无效: %w", err)
		}
		if len(decoded) > maxConfigCardPNGBytes {
			return "", fmt.Errorf("图片体积超过 10MB 限制，无法保存")
		}
		if len(decoded) < len(pngMagicHeader) || !bytes.Equal(decoded[:len(pngMagicHeader)], pngMagicHeader) {
			return "", fmt.Errorf("图片内容不是有效的 PNG 文件")
		}
		payload = decoded
		title = "保存 CS2 配置名片图片"
		filterDisplay = "PNG 图片 (*.png)"
		filterPattern = "*.png"
	case "md", "txt":
		if strings.TrimSpace(content) == "" {
			return "", fmt.Errorf("清单内容为空，无法保存")
		}
		if len(content) > maxConfigCardTextBytes {
			return "", fmt.Errorf("清单内容过大，无法保存")
		}
		payload = []byte(content)
		if fmtKind == "md" {
			title = "保存 CS2 配置清单 (Markdown)"
			filterDisplay = "Markdown 文件 (*.md)"
			filterPattern = "*.md"
		} else {
			title = "保存 CS2 配置清单 (文本)"
			filterDisplay = "文本文件 (*.txt)"
			filterPattern = "*.txt"
		}
	default:
		return "", fmt.Errorf("不支持的导出格式: %s", format)
	}

	s.mu.RLock()
	picker := s.savePicker
	s.mu.RUnlock()
	if picker == nil {
		return "", fmt.Errorf("保存文件对话框未就绪")
	}

	suggested := sanitizeConfigCardFilename(defaultFilename, fmtKind)
	outPath, err := picker(title, suggested, filterDisplay, filterPattern)
	if err != nil {
		s.LogError(fmt.Sprintf("选择保存路径失败: %v", err))
		return "", err
	}
	outPath = strings.TrimSpace(outPath)
	if outPath == "" {
		return "", nil
	}
	if !strings.HasSuffix(strings.ToLower(outPath), "."+fmtKind) {
		outPath += "." + fmtKind
	}

	if _, err := atomicfile.Write(outPath, payload, atomicfile.Options{Mode: 0o644}); err != nil {
		s.LogError(fmt.Sprintf("保存配置名片失败: %v", err))
		return "", fmt.Errorf("写入文件失败: %w", err)
	}

	s.LogSuccess(fmt.Sprintf("已保存配置名片: %s", outPath))
	return outPath, nil
}

// backupAccountLocalConfigVDF creates a timestamped .bak copy of userdata/<acctID>/config/localconfig.vdf
// before Config Doctor launch-option fixes modify it.
func (s *AppService) backupAccountLocalConfigVDF(accountID string) (string, error) {
	steamPath := strings.TrimSpace(s.GetSteamPath())
	if steamPath == "" {
		return "", nil
	}
	userdataRoot := filepath.Join(steamPath, "userdata")
	acctDir, _, err := atomicfile.ResolveSingleChild(userdataRoot, accountID)
	if err != nil {
		return "", err
	}
	vdfPath := filepath.Join(acctDir, "config", "localconfig.vdf")
	raw, err := os.ReadFile(vdfPath)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", fmt.Errorf("备份 localconfig.vdf 失败: %w", err)
	}
	bakPath := fmt.Sprintf("%s.bak.%s", vdfPath, time.Now().Format("20060102_150405"))
	if _, err := atomicfile.Write(bakPath, raw, atomicfile.Options{Mode: 0o644}); err != nil {
		return "", fmt.Errorf("写入 localconfig.vdf 留底备份失败: %w", err)
	}
	return bakPath, nil
}

// ApplyConfigDoctorFix executes one of the 4 confirmed mechanical Config Doctor fixes
// (double_ext_cfg, utf8_bom, missing_autoexec_launch, deprecated_launch_flags) with automatic backup.
func (s *AppService) ApplyConfigDoctorFix(accountID, fixKind, target string) (*vcfg.DoctorFixReport, error) {
	acctID := strings.TrimSpace(accountID)
	kind := strings.TrimSpace(fixKind)
	tgt := strings.TrimSpace(target)

	switch kind {
	case vcfg.DoctorFixDoubleExt:
		s.autoexecMu.Lock()
		defer s.autoexecMu.Unlock()

		cfgDir, err := s.GetCS2CFGPath()
		if err != nil {
			return nil, err
		}
		var targets []string
		if tgt != "" {
			targets = []string{tgt}
		}
		rep, err := vcfg.FixDoubleExtensionCFG(cfgDir, targets)
		if err != nil {
			s.LogError(fmt.Sprintf("修复双后缀文件失败: %v", err))
			return nil, err
		}
		if len(rep.Changes) > 0 {
			s.LogSuccessDetail("doctor_fix", cfgDir, rep.Summary, rep.Changes)
		}
		return rep, nil

	case vcfg.DoctorFixUTF8BOM:
		s.autoexecMu.Lock()
		defer s.autoexecMu.Unlock()

		cfgDir, err := s.GetCS2CFGPath()
		if err != nil {
			return nil, err
		}
		var targets []string
		if tgt != "" {
			targets = []string{tgt}
		} else if acctID != "" {
			if prof, profErr := s.GetAccountConfigProfile(acctID); profErr == nil && prof != nil {
				for _, f := range prof.ScannedCFGFiles {
					if f.HasBOM && strings.TrimSpace(f.Path) != "" {
						targets = append(targets, f.Path)
					}
				}
				if prof.AutoexecHasBOM {
					targets = append(targets, vcfg.AutoexecFileName)
				}
			}
		}
		if len(targets) == 0 {
			targets = []string{vcfg.AutoexecFileName}
		}
		rep, err := vcfg.FixStripUTF8BOM(cfgDir, targets)
		if err != nil {
			s.LogError(fmt.Sprintf("移除 UTF-8 BOM 失败: %v", err))
			return nil, err
		}
		if len(rep.Changes) > 0 {
			s.LogSuccessDetail("doctor_fix", cfgDir, rep.Summary, rep.Changes)
		}
		return rep, nil

	case vcfg.DoctorFixMissingAutoexec:
		if acctID == "" || acctID == "game_cfg" {
			return nil, fmt.Errorf("请先选择要修复启动项的 Steam 账号")
		}
		cur, err := s.GetLaunchOptions(acctID)
		if err != nil {
			return nil, fmt.Errorf("读取当前启动项失败: %w", err)
		}
		updated, changed := vcfg.EnsureAutoexecInLaunchOptions(cur)
		rep := &vcfg.DoctorFixReport{
			FixKind:     vcfg.DoctorFixMissingAutoexec,
			FixedItems:  []string{},
			BackupPaths: []string{},
			Changes:     []logger.LogChange{},
		}
		if !changed {
			rep.Summary = "启动项中已包含 +exec autoexec.cfg，无需修改"
			return rep, nil
		}
		bakPath, bakErr := s.backupAccountLocalConfigVDF(acctID)
		if bakErr != nil {
			return nil, bakErr
		}
		if err := s.SetLaunchOptions(acctID, updated); err != nil {
			return nil, err
		}
		if bakPath != "" {
			rep.BackupPaths = append(rep.BackupPaths, bakPath)
		}
		rep.FixedItems = []string{"+exec autoexec.cfg"}
		rep.Summary = "已向启动项补充 +exec autoexec.cfg（已留底备份）"
		rep.Changes = []logger.LogChange{
			{
				Kind:     "flag",
				Action:   "add",
				Key:      "+exec autoexec.cfg",
				OldValue: cur,
				NewValue: updated,
				Note:     "配置检查一键修复",
			},
		}
		return rep, nil

	case vcfg.DoctorFixDeprecatedLaunch:
		if acctID == "" || acctID == "game_cfg" {
			return nil, fmt.Errorf("请先选择要清理启动项的 Steam 账号")
		}
		cur, err := s.GetLaunchOptions(acctID)
		if err != nil {
			return nil, fmt.Errorf("读取当前启动项失败: %w", err)
		}
		updated, removed := vcfg.StripDeprecatedLaunchFlags(cur)
		rep := &vcfg.DoctorFixReport{
			FixKind:     vcfg.DoctorFixDeprecatedLaunch,
			FixedItems:  removed,
			BackupPaths: []string{},
			Changes:     []logger.LogChange{},
		}
		if len(removed) == 0 {
			rep.Summary = "未检测到需要清理的废弃启动参数"
			return rep, nil
		}
		bakPath, bakErr := s.backupAccountLocalConfigVDF(acctID)
		if bakErr != nil {
			return nil, bakErr
		}
		if err := s.SetLaunchOptions(acctID, updated); err != nil {
			return nil, err
		}
		if bakPath != "" {
			rep.BackupPaths = append(rep.BackupPaths, bakPath)
		}
		rep.Summary = fmt.Sprintf("已清理 %d 个废弃启动参数（%s，已留底备份）", len(removed), strings.Join(removed, "、"))
		for _, flag := range removed {
			rep.Changes = append(rep.Changes, logger.LogChange{
				Kind:     "flag",
				Action:   "remove",
				Key:      flag,
				OldValue: flag,
				Note:     "配置检查一键清理过时参数",
			})
		}
		return rep, nil

	default:
		return nil, fmt.Errorf("不支持的一键修复类型: %s", fixKind)
	}
}
