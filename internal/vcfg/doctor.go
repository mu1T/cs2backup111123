package vcfg

import (
	"fmt"
	"os"
	"sort"
	"strings"

	"cs2backup/internal/steam"
)

// Doctor severity levels and check statuses.
const (
	DoctorSeverityWarning    = "warning"
	DoctorSeveritySuggestion = "suggestion"
	DoctorStatusPass         = "pass"
	DoctorStatusInfo         = "info"
)

// Doctor check categories for structured checklist grouping.
const (
	DoctorCategoryFiles       = "files"
	DoctorCategoryLaunch      = "launch"
	DoctorCategoryCompliance  = "compliance"
	DoctorCategoryEnvironment = "environment"
)

// Doctor read-only navigation action kinds (Config Doctor never mutates any file).
const (
	DoctorActionNone          = ""
	DoctorActionOpenCFG       = "open_cfg"
	DoctorActionLaunchOptions = "launch_options"
	DoctorActionOpenKeybinds  = "open_keybinds"
)

// DoctorOptions configures external read-only inputs for Config Doctor diagnostics.
type DoctorOptions struct {
	GameCFGDir string
	CS2Running bool
	SteamCloud *steam.SteamCloudStatus
}

// DoctorFinding describes a single read-only diagnostic finding with an optional navigation hint.
type DoctorFinding struct {
	ID           string   `json:"id"`
	Severity     string   `json:"severity"`
	Category     string   `json:"category,omitempty"`
	Title        string   `json:"title"`
	Detail       string   `json:"detail"`
	Evidence     []string `json:"evidence,omitempty"`
	ActionKind   string   `json:"action_kind"`
	ActionTarget string   `json:"action_target"`
}

// DoctorCheckItem describes a single rule in the structured Config Doctor checklist,
// reporting whether it passed or surfaced a warning/suggestion along with concise evidence chips.
type DoctorCheckItem struct {
	ID           string   `json:"id"`
	Category     string   `json:"category"`
	Name         string   `json:"name"`
	Status       string   `json:"status"`
	Summary      string   `json:"summary"`
	Evidence     []string `json:"evidence"`
	ActionKind   string   `json:"action_kind"`
	ActionTarget string   `json:"action_target"`
}

// DoctorReport aggregates all read-only Config Doctor findings and structured checklist items for an account.
type DoctorReport struct {
	WarningCount     int                     `json:"warning_count"`
	SuggestionCount  int                     `json:"suggestion_count"`
	PassedCount      int                     `json:"passed_count"`
	Healthy          bool                    `json:"healthy"`
	Findings         []DoctorFinding         `json:"findings"`
	Checks           []DoctorCheckItem       `json:"checks"`
	SteamCloudStatus *steam.SteamCloudStatus `json:"steam_cloud_status,omitempty"`
}

type deprecatedLaunchRule struct {
	name   string
	reason string
}

var deprecatedLaunchFlagRules = []deprecatedLaunchRule{
	{name: "tickrate", reason: "CS2 已改用 Sub-Tick，-tickrate 不再起作用"},
	{name: "threads", reason: "CS2 会自动分配线程，手动设 -threads 反而容易卡顿掉帧"},
	{name: "high", reason: "高优先级可能跟系统音频和鼠标抢资源，容易造成微卡顿"},
	{name: "novid", reason: "CS:GO 老参数，CS2 里已经没用"},
}

type removedConvarRule struct {
	name        string
	replacement string
}

var removedCSGOConvarRules = []removedConvarRule{
	{name: "net_graph", replacement: "已取消，改用 cl_hud_telemetry_* 显示帧率与网络"},
	{name: "cl_righthand", replacement: "已取消，改用 cl_prefer_lefthanded 或 switchhands"},
	{name: "cl_interp", replacement: "CS2 已自动处理，相关缓冲改由 cl_net_buffer_ticks 控制"},
	{name: "cl_updaterate", replacement: "CS2 已固定网络速率，不再需要手动设置"},
	{name: "cl_cmdrate", replacement: "CS2 已固定网络速率，不再需要手动设置"},
}

// DiagnoseProfile executes purely read-only Config Doctor static diagnostics on a resolved
// Config Profile, Game CFG directory, and CS2 process status. Never modifies any file on disk.
func DiagnoseProfile(profile *ConfigProfile, opts DoctorOptions) *DoctorReport {
	warnings := make([]DoctorFinding, 0)
	suggestions := make([]DoctorFinding, 0)

	// ---- Warning rules ----

	// 1. .cfg.txt double-extension files under game/csgo/cfg
	doubleExtFindings := checkDoubleExtensionCFGFiles(opts.GameCFGDir)
	warnings = append(warnings, doubleExtFindings...)

	// 2. UTF-8 BOM in autoexec.cfg or any +exec target CFG
	var bomFindings []DoctorFinding
	if profile != nil {
		bomFindings = checkUTF8BOMFiles(profile)
		warnings = append(warnings, bomFindings...)
	}

	// 3. autoexec.cfg exists on disk while account LaunchOptions lacks +exec autoexec.cfg
	var missingAutoexecFinding *DoctorFinding
	if profile != nil && (profile.AutoexecMissingLaunch || (profile.AutoexecExists && !profile.AutoexecInLaunchOptions)) {
		f := DoctorFinding{
			ID:           "missing_autoexec_launch",
			Severity:     DoctorSeverityWarning,
			Category:     DoctorCategoryLaunch,
			Title:        "有 autoexec.cfg，但启动项里没加 +exec autoexec.cfg",
			Detail:       "游戏 cfg 目录里有 autoexec.cfg，但这个账号的 Steam 启动项没加 +exec autoexec.cfg，进游戏时里面的参数和改键不会自动加载。",
			Evidence:     []string{"autoexec.cfg", "缺少 +exec autoexec.cfg"},
			ActionKind:   DoctorActionLaunchOptions,
			ActionTarget: "+exec autoexec.cfg",
		}
		missingAutoexecFinding = &f
		warnings = append(warnings, f)
	}

	// 4. Valve / FACEIT restricted multi-input or SOCD alias/bind chains
	var multiInputFinding, socdFinding *DoctorFinding
	if profile != nil {
		for _, f := range checkRestrictedInputChains(profile) {
			fCopy := f
			warnings = append(warnings, fCopy)
			if fCopy.ID == "restricted_multi_input" {
				multiInputFinding = &fCopy
			} else if fCopy.ID == "restricted_socd" {
				socdFinding = &fCopy
			}
		}
	}

	// 5. cs2.exe currently running (stale disk .vcfg warning)
	var cs2RunningFinding *DoctorFinding
	if opts.CS2Running {
		f := DoctorFinding{
			ID:           "cs2_running_stale_vcfg",
			Severity:     DoctorSeverityWarning,
			Category:     DoctorCategoryEnvironment,
			Title:        "CS2 正在运行，看到的设置可能不是最新的",
			Detail:       "CS2 一般要退出游戏（或控制台输 host_writeconfig）才会把新改的设置写回硬盘，你这一局刚调的参数可能还没更新到这里。",
			Evidence:     []string{"cs2.exe 运行中"},
			ActionKind:   DoctorActionNone,
			ActionTarget: "",
		}
		cs2RunningFinding = &f
		warnings = append(warnings, f)
	}

	// ---- Suggestion rules ----

	// 1. Deprecated / harmful CS:GO launch flags (-tickrate 128, -threads, -high, -novid)
	var deprecatedLaunchFinding *DoctorFinding
	if profile != nil {
		if f := checkDeprecatedLaunchFlags(profile); f != nil {
			deprecatedLaunchFinding = f
			suggestions = append(suggestions, *f)
		}
	}

	// 2. Removed CS:GO convars (net_graph, cl_righthand, cl_interp, cl_updaterate, cl_cmdrate)
	var removedConvarsFinding *DoctorFinding
	if profile != nil {
		if f := checkRemovedCSGOConvars(profile); f != nil {
			removedConvarsFinding = f
			suggestions = append(suggestions, *f)
		}
	}

	// 3. Hardware-bound sound_device_override GUID
	var soundOverrideFinding *DoctorFinding
	if profile != nil {
		if f := checkHardwareSoundDeviceOverride(profile); f != nil {
			soundOverrideFinding = f
			suggestions = append(suggestions, *f)
		}
	}

	findings := make([]DoctorFinding, 0, len(warnings)+len(suggestions))
	findings = append(findings, warnings...)
	findings = append(findings, suggestions...)

	checks := buildDoctorChecklist(
		profile,
		doubleExtFindings,
		bomFindings,
		missingAutoexecFinding,
		deprecatedLaunchFinding,
		multiInputFinding,
		socdFinding,
		removedConvarsFinding,
		cs2RunningFinding,
		soundOverrideFinding,
		opts.SteamCloud,
	)

	passedCount := 0
	for _, c := range checks {
		if c.Status == DoctorStatusPass {
			passedCount++
		}
	}

	return &DoctorReport{
		WarningCount:     len(warnings),
		SuggestionCount:  len(suggestions),
		PassedCount:      passedCount,
		Healthy:          len(warnings) == 0 && len(suggestions) == 0,
		Findings:         findings,
		Checks:           checks,
		SteamCloudStatus: opts.SteamCloud,
	}
}

func buildDoctorChecklist(
	profile *ConfigProfile,
	doubleExtFindings []DoctorFinding,
	bomFindings []DoctorFinding,
	missingAutoexec *DoctorFinding,
	deprecatedLaunch *DoctorFinding,
	multiInput *DoctorFinding,
	socd *DoctorFinding,
	removedConvars *DoctorFinding,
	cs2Running *DoctorFinding,
	soundOverride *DoctorFinding,
	steamCloud *steam.SteamCloudStatus,
) []DoctorCheckItem {
	checks := make([]DoctorCheckItem, 0, 10)

	// 1. Files: .cfg.txt double extension
	if len(doubleExtFindings) > 0 {
		ev := make([]string, 0, len(doubleExtFindings))
		for _, f := range doubleExtFindings {
			if f.ActionTarget != "" {
				ev = append(ev, f.ActionTarget)
			}
		}
		checks = append(checks, DoctorCheckItem{
			ID:           "double_ext_cfg",
			Category:     DoctorCategoryFiles,
			Name:         "文件后缀（防止 .cfg.txt）",
			Status:       DoctorSeverityWarning,
			Summary:      fmt.Sprintf("有 %d 个文件被存成了 .cfg.txt，游戏里 exec 读不到", len(doubleExtFindings)),
			Evidence:     ev,
			ActionKind:   doubleExtFindings[0].ActionKind,
			ActionTarget: doubleExtFindings[0].ActionTarget,
		})
	} else {
		checks = append(checks, DoctorCheckItem{
			ID:       "double_ext_cfg",
			Category: DoctorCategoryFiles,
			Name:     "文件后缀（防止 .cfg.txt）",
			Status:   DoctorStatusPass,
			Summary:  "没有误存成 .cfg.txt 的配置文件",
			Evidence: []string{},
		})
	}

	// 2. Files: UTF-8 BOM
	if len(bomFindings) > 0 {
		ev := make([]string, 0, len(bomFindings))
		for _, f := range bomFindings {
			if f.ActionTarget != "" {
				ev = append(ev, f.ActionTarget)
			}
		}
		checks = append(checks, DoctorCheckItem{
			ID:           "utf8_bom",
			Category:     DoctorCategoryFiles,
			Name:         "文件编码（无 BOM）",
			Status:       DoctorSeverityWarning,
			Summary:      fmt.Sprintf("有 %d 个 CFG 文件带 BOM 头，第一行指令会失效", len(bomFindings)),
			Evidence:     ev,
			ActionKind:   bomFindings[0].ActionKind,
			ActionTarget: bomFindings[0].ActionTarget,
		})
	} else {
		checks = append(checks, DoctorCheckItem{
			ID:       "utf8_bom",
			Category: DoctorCategoryFiles,
			Name:     "文件编码（无 BOM）",
			Status:   DoctorStatusPass,
			Summary:  "CFG 文件编码正常",
			Evidence: []string{},
		})
	}

	// 3. Launch: +exec autoexec.cfg
	if missingAutoexec != nil {
		checks = append(checks, DoctorCheckItem{
			ID:           "missing_autoexec_launch",
			Category:     DoctorCategoryLaunch,
			Name:         "启动项自动加载 autoexec",
			Status:       DoctorSeverityWarning,
			Summary:      "目录里有 autoexec.cfg，但启动项里没加 +exec autoexec.cfg",
			Evidence:     nonNilStrings(missingAutoexec.Evidence),
			ActionKind:   missingAutoexec.ActionKind,
			ActionTarget: missingAutoexec.ActionTarget,
		})
	} else {
		passSummary := "还没建 autoexec.cfg，不需要配启动项"
		if profile != nil && profile.AutoexecExists {
			passSummary = "已加 +exec autoexec.cfg，进游戏会自动加载"
		}
		checks = append(checks, DoctorCheckItem{
			ID:       "missing_autoexec_launch",
			Category: DoctorCategoryLaunch,
			Name:     "启动项自动加载 autoexec",
			Status:   DoctorStatusPass,
			Summary:  passSummary,
			Evidence: []string{},
		})
	}

	// 4. Launch: deprecated CS:GO launch flags
	if deprecatedLaunch != nil {
		checks = append(checks, DoctorCheckItem{
			ID:           "deprecated_launch_flags",
			Category:     DoctorCategoryLaunch,
			Name:         "过时的 CS:GO 启动参数",
			Status:       DoctorSeveritySuggestion,
			Summary:      fmt.Sprintf("有 %d 个旧版启动参数已经失效或容易引起卡顿", len(deprecatedLaunch.Evidence)),
			Evidence:     nonNilStrings(deprecatedLaunch.Evidence),
			ActionKind:   deprecatedLaunch.ActionKind,
			ActionTarget: deprecatedLaunch.ActionTarget,
		})
	} else {
		checks = append(checks, DoctorCheckItem{
			ID:       "deprecated_launch_flags",
			Category: DoctorCategoryLaunch,
			Name:     "过时的 CS:GO 启动参数",
			Status:   DoctorStatusPass,
			Summary:  "没有 -tickrate / -threads / -high / -novid 这些旧参数",
			Evidence: []string{},
		})
	}

	// 5. Compliance: restricted multi-input chains
	if multiInput != nil {
		actionKind := multiInput.ActionKind
		actionTarget := multiInput.ActionTarget
		if actionKind == DoctorActionNone {
			actionKind = DoctorActionOpenKeybinds
		}
		checks = append(checks, DoctorCheckItem{
			ID:           "restricted_multi_input",
			Category:     DoctorCategoryCompliance,
			Name:         "一键多动作限制（跳投等）",
			Status:       DoctorSeverityWarning,
			Summary:      fmt.Sprintf("有 %d 处一个键绑了多个受限动作，官服会直接屏蔽", len(multiInput.Evidence)),
			Evidence:     nonNilStrings(multiInput.Evidence),
			ActionKind:   actionKind,
			ActionTarget: actionTarget,
		})
	} else {
		checks = append(checks, DoctorCheckItem{
			ID:       "restricted_multi_input",
			Category: DoctorCategoryCompliance,
			Name:     "一键多动作限制（跳投等）",
			Status:   DoctorStatusPass,
			Summary:  "没有触发官服屏蔽的多动作组合键",
			Evidence: []string{},
		})
	}

	// 6. Compliance: SOCD / Null-Bind
	if socd != nil {
		actionKind := socd.ActionKind
		actionTarget := socd.ActionTarget
		if actionKind == DoctorActionNone {
			actionKind = DoctorActionOpenKeybinds
		}
		checks = append(checks, DoctorCheckItem{
			ID:           "restricted_socd",
			Category:     DoctorCategoryCompliance,
			Name:         "急停脚本 / SOCD 限制",
			Status:       DoctorSeverityWarning,
			Summary:      fmt.Sprintf("有 %d 处反方向移动抵消绑定，官服和 FACEIT 会踢出对局", len(socd.Evidence)),
			Evidence:     nonNilStrings(socd.Evidence),
			ActionKind:   actionKind,
			ActionTarget: actionTarget,
		})
	} else {
		checks = append(checks, DoctorCheckItem{
			ID:       "restricted_socd",
			Category: DoctorCategoryCompliance,
			Name:     "急停脚本 / SOCD 限制",
			Status:   DoctorStatusPass,
			Summary:  "没有 SOCD / 急停抵消绑定",
			Evidence: []string{},
		})
	}

	// 7. Compliance: removed CS:GO convars
	if removedConvars != nil {
		checks = append(checks, DoctorCheckItem{
			ID:           "removed_csgo_convars",
			Category:     DoctorCategoryCompliance,
			Name:         "失效的 CS:GO 老指令",
			Status:       DoctorSeveritySuggestion,
			Summary:      fmt.Sprintf("有 %d 条 CS2 已删除的老指令，建议清掉或换新指令", len(removedConvars.Evidence)),
			Evidence:     nonNilStrings(removedConvars.Evidence),
			ActionKind:   removedConvars.ActionKind,
			ActionTarget: removedConvars.ActionTarget,
		})
	} else {
		checks = append(checks, DoctorCheckItem{
			ID:       "removed_csgo_convars",
			Category: DoctorCategoryCompliance,
			Name:     "失效的 CS:GO 老指令",
			Status:   DoctorStatusPass,
			Summary:  "没有 net_graph / cl_righthand / cl_interp 这些失效老指令",
			Evidence: []string{},
		})
	}

	// 8. Environment: CS2 running stale .vcfg
	if cs2Running != nil {
		checks = append(checks, DoctorCheckItem{
			ID:           "cs2_running_stale_vcfg",
			Category:     DoctorCategoryEnvironment,
			Name:         "CS2 运行状态",
			Status:       DoctorSeverityWarning,
			Summary:      "CS2 正在运行，退出游戏前硬盘里的配置可能还没更新",
			Evidence:     nonNilStrings(cs2Running.Evidence),
			ActionKind:   DoctorActionNone,
			ActionTarget: "",
		})
	} else {
		checks = append(checks, DoctorCheckItem{
			ID:       "cs2_running_stale_vcfg",
			Category: DoctorCategoryEnvironment,
			Name:     "CS2 运行状态",
			Status:   DoctorStatusPass,
			Summary:  "游戏没在运行，读取的是最新配置",
			Evidence: []string{},
		})
	}

	// 9. Environment: hardware-bound sound_device_override
	if soundOverride != nil {
		checks = append(checks, DoctorCheckItem{
			ID:           "hardware_sound_device_override",
			Category:     DoctorCategoryEnvironment,
			Name:         "音频设备跨电脑兼容",
			Status:       DoctorSeveritySuggestion,
			Summary:      "音频写死了这台电脑的声卡编号，换电脑或换耳机可能没声音",
			Evidence:     nonNilStrings(soundOverride.Evidence),
			ActionKind:   soundOverride.ActionKind,
			ActionTarget: soundOverride.ActionTarget,
		})
	} else {
		checks = append(checks, DoctorCheckItem{
			ID:       "hardware_sound_device_override",
			Category: DoctorCategoryEnvironment,
			Name:     "音频设备跨电脑兼容",
			Status:   DoctorStatusPass,
			Summary:  "音频跟随系统默认设备，换电脑也不会没声音",
			Evidence: []string{},
		})
	}

	// 10. Environment (informational): Steam Cloud Status
	checks = append(checks, buildSteamCloudDoctorCheck(steamCloud))

	return checks
}

func buildSteamCloudDoctorCheck(cloud *steam.SteamCloudStatus) DoctorCheckItem {
	item := DoctorCheckItem{
		ID:           "steam_cloud_status",
		Category:     DoctorCategoryEnvironment,
		Name:         "Steam 云同步状态",
		Status:       DoctorStatusInfo,
		ActionKind:   DoctorActionNone,
		ActionTarget: "",
	}

	switch {
	case cloud != nil && cloud.CloudTracked:
		item.Summary = fmt.Sprintf(
			"已开启 Steam 云同步（当前同步 %d 个 CS2 配置文件）。还原配置后如遇 Steam 云冲突提示，请选择「上传本地文件」",
			cloud.TrackedFileCount,
		)
		item.Evidence = []string{
			"已开启云同步",
			fmt.Sprintf("同步 %d 个配置文件", cloud.TrackedFileCount),
			"冲突时选「上传本地文件」",
		}
	case cloud != nil && cloud.State == steam.SteamCloudStateDisabled:
		item.Summary = "已在 Steam 中关闭 CS2 云同步，还原本地配置后不会触发云同步冲突"
		item.Evidence = []string{"云同步已关闭"}
	case cloud != nil && cloud.CloudEnabled:
		item.Summary = "Steam 已开启 CS2 云同步，暂未检测到本地同步记录；若启动时遇云冲突，请选择「上传本地文件」"
		item.Evidence = []string{"已开启云同步", "暂无本地同步记录"}
	default:
		item.Summary = "未检测到 CS2 云同步记录，还原本地配置后通常不会触发云同步冲突"
		item.Evidence = []string{"未检测到云同步记录"}
	}
	return item
}

func nonNilStrings(in []string) []string {
	if len(in) == 0 {
		return []string{}
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func checkDoubleExtensionCFGFiles(rawCFGDir string) []DoctorFinding {
	cfgDir := ResolveGameCFGDir(rawCFGDir)
	if cfgDir == "" {
		return nil
	}
	entries, err := os.ReadDir(cfgDir)
	if err != nil {
		return nil
	}
	var badFiles []string
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasSuffix(strings.ToLower(name), ".cfg.txt") {
			badFiles = append(badFiles, name)
		}
	}
	sort.Strings(badFiles)

	out := make([]DoctorFinding, 0, len(badFiles))
	for _, name := range badFiles {
		expectedName := name[:len(name)-4]
		out = append(out, DoctorFinding{
			ID:           "double_ext_cfg:" + strings.ToLower(name),
			Severity:     DoctorSeverityWarning,
			Category:     DoctorCategoryFiles,
			Title:        fmt.Sprintf("文件后缀多了一个 .txt：%s", name),
			Detail:       fmt.Sprintf("系统隐藏后缀时容易把 %s 存成 %s，游戏里 exec %s 会读不到。请到文件夹里改回 .cfg 后缀。", expectedName, name, expectedName),
			Evidence:     []string{name},
			ActionKind:   DoctorActionOpenCFG,
			ActionTarget: name,
		})
	}
	return out
}

func checkUTF8BOMFiles(profile *ConfigProfile) []DoctorFinding {
	seen := make(map[string]bool)
	var bomFiles []string

	for _, f := range profile.ScannedCFGFiles {
		if !f.HasBOM || strings.TrimSpace(f.Path) == "" {
			continue
		}
		key := strings.ToLower(f.Path)
		if !seen[key] {
			seen[key] = true
			bomFiles = append(bomFiles, f.Path)
		}
	}
	if profile.AutoexecHasBOM && !seen[strings.ToLower(AutoexecFileName)] {
		seen[strings.ToLower(AutoexecFileName)] = true
		bomFiles = append(bomFiles, AutoexecFileName)
	}
	sort.Strings(bomFiles)

	out := make([]DoctorFinding, 0, len(bomFiles))
	for _, filePath := range bomFiles {
		out = append(out, DoctorFinding{
			ID:           "utf8_bom:" + strings.ToLower(filePath),
			Severity:     DoctorSeverityWarning,
			Category:     DoctorCategoryFiles,
			Title:        fmt.Sprintf("文件带 UTF-8 BOM 头：%s", filePath),
			Detail:       fmt.Sprintf("%s 开头带了隐藏的 BOM 字节，CS2 会把它拼在第一行指令前面，导致第一行直接失效。用编辑器另存为「无 BOM 的 UTF-8」就行。", filePath),
			Evidence:     []string{filePath},
			ActionKind:   DoctorActionOpenCFG,
			ActionTarget: filePath,
		})
	}
	return out
}

func checkRestrictedInputChains(profile *ConfigProfile) []DoctorFinding {
	aliasMap := make(map[string]AliasEntry, len(profile.Aliases))
	for name, entry := range profile.Aliases {
		aliasMap[strings.ToLower(strings.TrimSpace(name))] = entry
	}

	type hit struct {
		label      string
		sourceFile string
	}
	var multiHits []hit
	var socdHits []hit
	seenMulti := make(map[string]bool)
	seenSOCD := make(map[string]bool)

	record := func(label, sourceFile string, cmds map[string]bool) {
		if len(DetectRestrictedMultiInput(cmds)) > 0 && !seenMulti[label] {
			seenMulti[label] = true
			multiHits = append(multiHits, hit{label: label, sourceFile: sourceFile})
		}
		if len(DetectRestrictedSOCD(cmds)) > 0 && !seenSOCD[label] {
			seenSOCD[label] = true
			socdHits = append(socdHits, hit{label: label, sourceFile: sourceFile})
		}
	}

	// Inspect aliases in deterministic order
	aliasKeys := make([]string, 0, len(profile.Aliases))
	for k := range profile.Aliases {
		aliasKeys = append(aliasKeys, k)
	}
	sort.Strings(aliasKeys)
	for _, k := range aliasKeys {
		entry := profile.Aliases[k]
		cmds := expandActionCommandsWithIndex(entry.Body, aliasMap, 0, DefaultComplianceExpandDepth, map[string]bool{strings.ToLower(entry.Name): true})
		record(fmt.Sprintf("alias %s", entry.Name), entry.SourceFile, cmds)
	}

	// Inspect active bindings in deterministic order
	bindKeys := make([]string, 0, len(profile.Bindings))
	for k := range profile.Bindings {
		bindKeys = append(bindKeys, k)
	}
	sort.Strings(bindKeys)
	for _, k := range bindKeys {
		entry := profile.Bindings[k]
		if entry.IsUnbound || strings.TrimSpace(entry.Action) == "" {
			continue
		}
		cmds := expandActionCommandsWithIndex(entry.Action, aliasMap, 0, DefaultComplianceExpandDepth, map[string]bool{})
		srcFile := ""
		if entry.Source == SourceAutoexec || entry.Source == SourceLaunchExec {
			srcFile = entry.SourceFile
		} else {
			// If a .vcfg bind invokes an alias from autoexec/CFG, preserve that CFG file for navigation
			srcFile = resolveAliasSourceFile(entry.Action, aliasMap)
		}
		record(fmt.Sprintf("bind %s (%s)", entry.RawKey, entry.Action), srcFile, cmds)
	}

	var out []DoctorFinding
	if len(multiHits) > 0 {
		labels := make([]string, 0, len(multiHits))
		actionKind := DoctorActionNone
		actionTarget := ""
		for _, h := range multiHits {
			labels = append(labels, h.label)
			if actionTarget == "" && h.sourceFile != "" {
				actionKind = DoctorActionOpenCFG
				actionTarget = h.sourceFile
			}
		}
		out = append(out, DoctorFinding{
			ID:           "restricted_multi_input",
			Severity:     DoctorSeverityWarning,
			Category:     DoctorCategoryCompliance,
			Title:        "一键绑了多个受限动作（如跳投）",
			Detail:       fmt.Sprintf("以下按键或别名把多个移动/开火/跳跃动作绑在了一起（%s）。CS2 官服和 FACEIT 已禁止这类组合键，进官服会被直接忽略。", strings.Join(labels, "；")),
			Evidence:     labels,
			ActionKind:   actionKind,
			ActionTarget: actionTarget,
		})
	}
	if len(socdHits) > 0 {
		labels := make([]string, 0, len(socdHits))
		actionKind := DoctorActionNone
		actionTarget := ""
		for _, h := range socdHits {
			labels = append(labels, h.label)
			if actionTarget == "" && h.sourceFile != "" {
				actionKind = DoctorActionOpenCFG
				actionTarget = h.sourceFile
			}
		}
		out = append(out, DoctorFinding{
			ID:           "restricted_socd",
			Severity:     DoctorSeverityWarning,
			Category:     DoctorCategoryCompliance,
			Title:        "有反方向急停 / SOCD 绑定",
			Detail:       fmt.Sprintf("以下按键或别名同时操作了相反方向的移动（%s）。官服和 FACEIT 严禁这类急停脚本，触发会被直接踢出对局。", strings.Join(labels, "；")),
			Evidence:     labels,
			ActionKind:   actionKind,
			ActionTarget: actionTarget,
		})
	}
	return out
}

func resolveAliasSourceFile(action string, aliases map[string]AliasEntry) string {
	for _, stmt := range SplitCFGStatements(action) {
		tokens := TokenizeCFGStatement(stmt)
		if len(tokens) == 0 {
			continue
		}
		cmd := strings.ToLower(strings.TrimSpace(tokens[0]))
		if a, ok := aliases[cmd]; ok && a.SourceFile != "" {
			return a.SourceFile
		}
	}
	return ""
}

func checkDeprecatedLaunchFlags(profile *ConfigProfile) *DoctorFinding {
	ruleByName := make(map[string]deprecatedLaunchRule, len(deprecatedLaunchFlagRules))
	for _, r := range deprecatedLaunchFlagRules {
		ruleByName[r.name] = r
	}

	seen := make(map[string]bool)
	var matchedFlags []string
	var reasons []string

	for _, flag := range profile.LaunchOptions.Flags {
		name := strings.ToLower(strings.TrimSpace(flag.Name))
		rule, ok := ruleByName[name]
		if !ok || seen[name] {
			continue
		}
		seen[name] = true
		display := "-" + name
		if strings.TrimSpace(flag.Value) != "" {
			display = display + " " + strings.TrimSpace(flag.Value)
		}
		matchedFlags = append(matchedFlags, display)
		reasons = append(reasons, fmt.Sprintf("%s：%s", display, rule.reason))
	}

	if len(matchedFlags) == 0 {
		return nil
	}

	return &DoctorFinding{
		ID:           "deprecated_launch_flags",
		Severity:     DoctorSeveritySuggestion,
		Category:     DoctorCategoryLaunch,
		Title:        fmt.Sprintf("启动项里有旧版 CS:GO 参数（%s）", strings.Join(matchedFlags, ", ")),
		Detail:       strings.Join(reasons, "；") + "。建议进启动项里清掉不用的老参数。",
		Evidence:     matchedFlags,
		ActionKind:   DoctorActionLaunchOptions,
		ActionTarget: "",
	}
}

func checkRemovedCSGOConvars(profile *ConfigProfile) *DoctorFinding {
	ruleByName := make(map[string]removedConvarRule, len(removedCSGOConvarRules))
	for _, r := range removedCSGOConvarRules {
		ruleByName[r.name] = r
	}

	type foundConvar struct {
		name       string
		sourceFile string
		source     string
	}
	found := make(map[string]foundConvar)

	// Check resolved convars (machine_convars, user_convars, autoexec, launch_exec, launch_cvar)
	for name, entry := range profile.Convars {
		lower := strings.ToLower(strings.TrimSpace(name))
		if _, ok := ruleByName[lower]; !ok {
			continue
		}
		if entry.Source == SourceDefault {
			continue
		}
		found[lower] = foundConvar{
			name:       lower,
			sourceFile: entry.SourceFile,
			source:     entry.Source,
		}
	}

	// Also check raw CFG statements (catches bare commands with 0 args or overridden statements)
	for _, stmt := range profile.CFGStatements {
		lower := strings.ToLower(strings.TrimSpace(stmt.Command))
		if _, ok := ruleByName[lower]; !ok {
			continue
		}
		if existing, exists := found[lower]; !exists || existing.sourceFile == "" {
			found[lower] = foundConvar{
				name:       lower,
				sourceFile: stmt.SourceFile,
				source:     SourceAutoexec,
			}
		}
	}

	// Also check direct +cvar launch options (even without value)
	for _, cv := range profile.LaunchOptions.Convars {
		lower := strings.ToLower(strings.TrimSpace(cv.Name))
		if _, ok := ruleByName[lower]; !ok {
			continue
		}
		if _, exists := found[lower]; !exists {
			found[lower] = foundConvar{
				name:       lower,
				sourceFile: "launch_options",
				source:     SourceLaunchConvar,
			}
		}
	}

	if len(found) == 0 {
		return nil
	}

	// Deterministic order following removedCSGOConvarRules
	var names []string
	var details []string
	var evidence []string
	actionKind := DoctorActionNone
	actionTarget := ""
	hasLaunchOnly := false

	for _, rule := range removedCSGOConvarRules {
		item, ok := found[rule.name]
		if !ok {
			continue
		}
		names = append(names, rule.name)
		loc := item.sourceFile
		if loc == "" {
			loc = item.source
		}
		evidence = append(evidence, fmt.Sprintf("%s (%s)", rule.name, loc))
		details = append(details, fmt.Sprintf("%s（%s）：%s", rule.name, loc, rule.replacement))

		if item.source == SourceAutoexec || item.source == SourceLaunchExec {
			if item.sourceFile != "" {
				if actionTarget == "" || strings.EqualFold(item.sourceFile, AutoexecFileName) {
					actionKind = DoctorActionOpenCFG
					actionTarget = item.sourceFile
				}
			}
		} else if item.source == SourceLaunchConvar {
			hasLaunchOnly = true
		}
	}
	if actionKind == DoctorActionNone && hasLaunchOnly {
		actionKind = DoctorActionLaunchOptions
	}

	return &DoctorFinding{
		ID:           "removed_csgo_convars",
		Severity:     DoctorSeveritySuggestion,
		Category:     DoctorCategoryCompliance,
		Title:        fmt.Sprintf("有 CS2 已删除的老指令（%s）", strings.Join(names, ", ")),
		Detail:       strings.Join(details, "；") + "。",
		Evidence:     evidence,
		ActionKind:   actionKind,
		ActionTarget: actionTarget,
	}
}

func checkHardwareSoundDeviceOverride(profile *ConfigProfile) *DoctorFinding {
	entry, ok := profile.Convars["sound_device_override"]
	if !ok || entry.Source == SourceDefault {
		return nil
	}
	val := strings.TrimSpace(entry.Value)
	val = strings.Trim(val, `"`)
	if val == "" || val == "0" || strings.EqualFold(val, "default") {
		return nil
	}

	actionKind := DoctorActionNone
	actionTarget := ""
	if (entry.Source == SourceAutoexec || entry.Source == SourceLaunchExec) && entry.SourceFile != "" {
		actionKind = DoctorActionOpenCFG
		actionTarget = entry.SourceFile
	}

	loc := entry.SourceFile
	if loc == "" {
		loc = entry.Source
	}

	return &DoctorFinding{
		ID:           "hardware_sound_device_override",
		Severity:     DoctorSeveritySuggestion,
		Category:     DoctorCategoryEnvironment,
		Title:        "音频设备写死了本机声卡（sound_device_override）",
		Detail:       fmt.Sprintf("%s 里把音频设备固定成了 %s。换电脑或换耳机后可能没声音，建议在游戏音频设置里切回「默认设备」。", loc, val),
		Evidence:     []string{fmt.Sprintf("sound_device_override (%s)", loc), val},
		ActionKind:   actionKind,
		ActionTarget: actionTarget,
	}
}
