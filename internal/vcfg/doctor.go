package vcfg

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// Doctor severity levels.
const (
	DoctorSeverityWarning    = "warning"
	DoctorSeveritySuggestion = "suggestion"
)

// Doctor read-only navigation action kinds (Config Doctor never mutates any file).
const (
	DoctorActionNone          = ""
	DoctorActionOpenCFG       = "open_cfg"
	DoctorActionLaunchOptions = "launch_options"
)

// DoctorOptions configures external read-only inputs for Config Doctor diagnostics.
type DoctorOptions struct {
	GameCFGDir string
	CS2Running bool
}

// DoctorFinding describes a single read-only diagnostic finding with an optional navigation hint.
type DoctorFinding struct {
	ID           string `json:"id"`
	Severity     string `json:"severity"`
	Title        string `json:"title"`
	Detail       string `json:"detail"`
	ActionKind   string `json:"action_kind"`
	ActionTarget string `json:"action_target"`
}

// DoctorReport aggregates all read-only Config Doctor findings for an account.
type DoctorReport struct {
	WarningCount    int             `json:"warning_count"`
	SuggestionCount int             `json:"suggestion_count"`
	Healthy         bool            `json:"healthy"`
	Findings        []DoctorFinding `json:"findings"`
}

type deprecatedLaunchRule struct {
	name   string
	reason string
}

var deprecatedLaunchFlagRules = []deprecatedLaunchRule{
	{name: "tickrate", reason: "CS2 已切换为 Sub-Tick 架构，-tickrate 参数已失效"},
	{name: "threads", reason: "Source 2 会自动调度多线程，手动指定 -threads 反而容易导致帧时间波动"},
	{name: "high", reason: "强制高进程优先级可能抢占音频/输入与系统线程，在现代 Windows 上反而易引发微卡顿"},
	{name: "novid", reason: "CS:GO 遗留参数，CS2 不再需要或已被忽略"},
}

type removedConvarRule struct {
	name        string
	replacement string
}

var removedCSGOConvarRules = []removedConvarRule{
	{name: "net_graph", replacement: "已移除，请改用 cl_hud_telemetry_* 遥测指令"},
	{name: "cl_righthand", replacement: "已移除，请改用 cl_prefer_lefthanded 或 switchhands"},
	{name: "cl_interp", replacement: "已由 Source 2 Sub-Tick 与 cl_net_buffer_ticks 替代"},
	{name: "cl_updaterate", replacement: "已由 Source 2 Sub-Tick 固定速率替代"},
	{name: "cl_cmdrate", replacement: "已由 Source 2 Sub-Tick 固定速率替代"},
}

// DiagnoseProfile executes purely read-only Config Doctor static diagnostics on a resolved
// Config Profile, Game CFG directory, and CS2 process status. Never modifies any file on disk.
func DiagnoseProfile(profile *ConfigProfile, opts DoctorOptions) *DoctorReport {
	warnings := make([]DoctorFinding, 0)
	suggestions := make([]DoctorFinding, 0)

	// ---- Warning rules ----

	// 1. .cfg.txt double-extension files under game/csgo/cfg
	warnings = append(warnings, checkDoubleExtensionCFGFiles(opts.GameCFGDir)...)

	// 2. UTF-8 BOM in autoexec.cfg or any +exec target CFG
	if profile != nil {
		warnings = append(warnings, checkUTF8BOMFiles(profile)...)
	}

	// 3. autoexec.cfg exists on disk while account LaunchOptions lacks +exec autoexec.cfg
	if profile != nil && (profile.AutoexecMissingLaunch || (profile.AutoexecExists && !profile.AutoexecInLaunchOptions)) {
		warnings = append(warnings, DoctorFinding{
			ID:           "missing_autoexec_launch",
			Severity:     DoctorSeverityWarning,
			Title:        "存在 autoexec.cfg，但启动项缺少 +exec autoexec.cfg",
			Detail:       "检测到 Game CFG 目录中存在 autoexec.cfg，但当前账号的 Steam 启动项未包含 +exec autoexec.cfg，进游戏后其中的自定义参数与按键可能不会自动生效。",
			ActionKind:   DoctorActionLaunchOptions,
			ActionTarget: "+exec autoexec.cfg",
		})
	}

	// 4. Valve / FACEIT restricted multi-input or SOCD alias/bind chains
	if profile != nil {
		warnings = append(warnings, checkRestrictedInputChains(profile)...)
	}

	// 5. cs2.exe currently running (stale disk .vcfg warning)
	if opts.CS2Running {
		warnings = append(warnings, DoctorFinding{
			ID:           "cs2_running_stale_vcfg",
			Severity:     DoctorSeverityWarning,
			Title:        "CS2 正在运行，磁盘 .vcfg 可能滞后",
			Detail:       "检测到 cs2.exe 正在运行。CS2 通常在正常退出（或执行 host_writeconfig）时才将内存中的设置刷写到磁盘 .vcfg，当前体检与总览数值可能尚未包含你本局刚修改的设置。",
			ActionKind:   DoctorActionNone,
			ActionTarget: "",
		})
	}

	// ---- Suggestion rules ----

	// 1. Deprecated / harmful CS:GO launch flags (-tickrate 128, -threads, -high, -novid)
	if profile != nil {
		if f := checkDeprecatedLaunchFlags(profile); f != nil {
			suggestions = append(suggestions, *f)
		}
	}

	// 2. Removed CS:GO convars (net_graph, cl_righthand, cl_interp, cl_updaterate, cl_cmdrate)
	if profile != nil {
		if f := checkRemovedCSGOConvars(profile); f != nil {
			suggestions = append(suggestions, *f)
		}
	}

	// 3. Hardware-bound sound_device_override GUID
	if profile != nil {
		if f := checkHardwareSoundDeviceOverride(profile); f != nil {
			suggestions = append(suggestions, *f)
		}
	}

	findings := make([]DoctorFinding, 0, len(warnings)+len(suggestions))
	findings = append(findings, warnings...)
	findings = append(findings, suggestions...)

	return &DoctorReport{
		WarningCount:    len(warnings),
		SuggestionCount: len(suggestions),
		Healthy:         len(warnings) == 0 && len(suggestions) == 0,
		Findings:        findings,
	}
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
			Title:        fmt.Sprintf("检测到双扩展名配置文件：%s", name),
			Detail:       fmt.Sprintf("Windows 隐藏已知文件扩展名时容易将 %s 误保存为 %s，导致 CS2 无法通过 exec %s 识别该脚本。请确认并在文件管理器中将其重命名为 .cfg 后缀。", expectedName, name, expectedName),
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
			Title:        fmt.Sprintf("配置文件包含 UTF-8 BOM 头：%s", filePath),
			Detail:       fmt.Sprintf("%s 开头包含 UTF-8 BOM 字节（EF BB BF）。CS2 控制台解析器会把 BOM 拼在首行指令前，导致第一条指令静默失效（Unknown command）。建议用编辑器另存为「无 BOM 的 UTF-8」。", filePath),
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
		if isRestrictedMultiInput(cmds) && !seenMulti[label] {
			seenMulti[label] = true
			multiHits = append(multiHits, hit{label: label, sourceFile: sourceFile})
		}
		if isRestrictedSOCD(cmds) && !seenSOCD[label] {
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
		cmds := expandActionCommands(entry.Body, aliasMap, 0, map[string]bool{strings.ToLower(entry.Name): true})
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
		cmds := expandActionCommands(entry.Action, aliasMap, 0, map[string]bool{})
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
			Title:        "检测到受限的多输入自动化绑定（跳投 / 复合动作链）",
			Detail:       fmt.Sprintf("检测到将多个游戏动作合并到单次按键的绑定或别名（%s）。Valve 自 2024 年 8 月更新及 FACEIT 规则已限制在单次按键链中组合 +jump 与 -attack/-attack2 等多输入自动化脚本，可能导致官方服务器踢出或平台合规风险。", strings.Join(labels, "；")),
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
			Title:        "检测到受限的反方向急停 / SOCD（Null-Bind）链",
			Detail:       fmt.Sprintf("检测到在同一按键或别名链中同时操作对向移动指令（%s）。Valve 官方服务器与 FACEIT 均已禁止 SOCD / Null-Bind（急停脚本）自动抵消反方向移动，触发可能被服务器直接踢出对局。", strings.Join(labels, "；")),
			ActionKind:   actionKind,
			ActionTarget: actionTarget,
		})
	}
	return out
}

const maxAliasExpandDepth = 4

func expandActionCommands(action string, aliases map[string]AliasEntry, depth int, visited map[string]bool) map[string]bool {
	cmds := make(map[string]bool)
	for _, stmt := range SplitCFGStatements(action) {
		tokens := TokenizeCFGStatement(stmt)
		if len(tokens) == 0 {
			continue
		}
		cmd := strings.ToLower(strings.TrimSpace(tokens[0]))
		if cmd == "" {
			continue
		}
		cmds[cmd] = true
		if depth < maxAliasExpandDepth && !visited[cmd] {
			if a, ok := aliases[cmd]; ok && strings.TrimSpace(a.Body) != "" {
				nextVisited := make(map[string]bool, len(visited)+1)
				for k, v := range visited {
					nextVisited[k] = v
				}
				nextVisited[cmd] = true
				for sub := range expandActionCommands(a.Body, aliases, depth+1, nextVisited) {
					cmds[sub] = true
				}
			}
		}
	}
	return cmds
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

func isRestrictedMultiInput(cmds map[string]bool) bool {
	return cmds["+jump"] && (cmds["-attack"] || cmds["-attack2"])
}

func isRestrictedSOCD(cmds map[string]bool) bool {
	// Forward / Back opposing movement pair (at least one + action paired with opposing + or -)
	if (cmds["+forward"] && (cmds["+back"] || cmds["-back"])) ||
		(cmds["+back"] && (cmds["+forward"] || cmds["-forward"])) {
		return true
	}
	// Strafe Left / Right opposing movement pair (CS:GO +moveleft/+moveright and CS2 +left/+right)
	if (cmds["+moveleft"] && (cmds["+moveright"] || cmds["-moveright"])) ||
		(cmds["+moveright"] && (cmds["+moveleft"] || cmds["-moveleft"])) {
		return true
	}
	if (cmds["+left"] && (cmds["+right"] || cmds["-right"])) ||
		(cmds["+right"] && (cmds["+left"] || cmds["-left"])) {
		return true
	}
	return false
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
		Title:        fmt.Sprintf("启动项包含过时或可能影响帧率的 CS:GO 参数（%s）", strings.Join(matchedFlags, ", ")),
		Detail:       strings.Join(reasons, "；") + "。建议在启动项编辑器中核对并清理不再需要的旧参数。",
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
		Title:        fmt.Sprintf("检测到已移除的 CS:GO 废弃指令（%s）", strings.Join(names, ", ")),
		Detail:       strings.Join(details, "；") + "。",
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
		Title:        "音频设备已绑定本机硬件 GUID（sound_device_override）",
		Detail:       fmt.Sprintf("当前 %s 中的 sound_device_override 为 %s。该设备 GUID 与本机声卡强绑定，若将此配置还原到其他电脑或更换耳机/声卡，可能导致 CS2 无声音；跨设备迁移时建议在游戏音频设置中切回默认设备。", loc, val),
		ActionKind:   actionKind,
		ActionTarget: actionTarget,
	}
}
