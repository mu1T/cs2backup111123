package cfgimport

import (
	"fmt"
	"sort"
	"strings"

	"cs2backup/internal/crosshair"
	"cs2backup/internal/vcfg"
)

// destructiveCommands lists commands that wipe bindings, exit/disconnect the game, write disk files,
// execute external CFGs, leak credentials, or connect to remote servers.
var destructiveCommands = map[string]string{
	"unbindall":         "已拦截破坏性指令 unbindall：会清空所有现有按键绑定",
	"binddefaults":      "已拦截破坏性指令 binddefaults：会重置全部默认按键",
	"reset_gameconvars": "已拦截破坏性指令 reset_gameconvars：会重置所有游戏参数",
	"quit":              "已拦截退出指令 quit：执行后会直接关闭游戏",
	"exit":              "已拦截退出指令 exit：执行后会直接关闭游戏",
	"disconnect":        "已拦截断连指令 disconnect：执行后会退出当前服务器",
	"kill":              "已拦截自杀指令 kill：避免导入后误触发角色自杀",
	"host_writeconfig":  "已拦截写盘指令 host_writeconfig：避免意外覆盖本地配置文件",
	"writeip":           "已拦截服务端写盘指令 writeip：不应出现在玩家配置中",
	"writeid":           "已拦截服务端写盘指令 writeid：不应出现在玩家配置中",
	"exec":              "已拦截外部执行指令 exec：为防止递归加载未知 CFG，请单独导入目标文件",
	"execifexists":      "已拦截外部执行指令 execifexists：为防止递归加载未知 CFG，请单独导入目标文件",
	"exec_async":        "已拦截外部异步执行指令 exec_async：需作弊权限且存在安全风险",
	"clear":             "已拦截控制台清屏指令 clear：无需写入 autoexec.cfg",
	"con_logfile":       "已拦截日志写盘指令 con_logfile：避免在磁盘持续生成日志文件",
	"sv_password":       "已拦截密码参数 sv_password：禁止导入敏感凭据",
	"rcon_password":     "已拦截密码参数 rcon_password：禁止导入 RCON 管理员凭据",
	"rcon_address":      "已拦截敏感参数 rcon_address：禁止导入外部 RCON 服务器地址",
	"password":          "已拦截密码参数 password：禁止导入敏感连接密码",
	"connect":           "已拦截连接指令 connect：防止自动连接未知外部服务器",
}

// exactHardwareCommands lists machine/driver/device-bound convars that break portability.
var exactHardwareCommands = map[string]string{
	"sound_device_override": "已拦截本机声卡绑定 sound_device_override：导入他人声卡 GUID 会导致无声",
	"voice_device_override": "已拦截本机麦克风绑定 voice_device_override：导入他人麦克风 GUID 会导致语音异常",
	"vendorid":              "已拦截显卡硬件标识 vendorid：与本机硬件不匹配",
	"deviceid":              "已拦截显卡硬件标识 deviceid：与本机硬件不匹配",
	"mat_setvideomode":      "已拦截分辨率切换指令 mat_setvideomode：防止强制覆写本机显示模式",
	"sys_antialiasing":      "已拦截驱动级抗锯齿参数 sys_antialiasing：属于硬件视频参数",
	"joystick":              "已拦截手柄外设参数 joystick：不应由外部 CFG 改写本机外设设置",
}

// removedCSGOExactRules maps removed CS:GO convars/commands to helpful CS2 migration hints.
var removedCSGOExactRules = map[string]string{
	"net_graph":       "CS2 已移除 net_graph，请改用 cl_hud_telemetry_frametime_show / cl_hud_telemetry_ping_show 查看帧率与延迟",
	"cl_righthand":    "CS2 已移除 cl_righthand，请改用 cl_prefer_lefthanded（0 右手 / 1 左手）或按键绑定 switchhands",
	"cl_updaterate":   "CS2 已固定网络刷新率，cl_updaterate 不再起作用",
	"cl_cmdrate":      "CS2 已固定网络发包率，cl_cmdrate 不再起作用",
	"m_rawinput":      "CS2 已默认启用原始鼠标输入并移除 m_rawinput，无需再手动设置",
	"r_cleardecals":   "CS2 已移除清除弹孔/血迹指令 r_cleardecals，绑定或执行均无效",
	"cl_forcepreload": "CS2 已移除 cl_forcepreload，资源加载由 Source 2 引擎自动管理",
	"mat_queue_mode":  "CS2 已移除 Source 1 多线程参数 mat_queue_mode，引擎自动调度线程",
}

// recoilAttackCommands identifies fire commands used in recoil/auto-fire heuristics.
var recoilAttackCommands = map[string]bool{
	"+attack": true,
	"attack":  true,
}

// recoilAimAdjustCommands identifies camera pitch/yaw/sensitivity-pitch commands paired with +attack in recoil macros.
var recoilAimAdjustCommands = map[string]bool{
	"pitch":      true,
	"+pitch":     true,
	"-pitch":     true,
	"yaw":        true,
	"+yaw":       true,
	"-yaw":       true,
	"+lookdown":  true,
	"-lookdown":  true,
	"lookdown":   true,
	"+lookup":    true,
	"-lookup":    true,
	"lookup":     true,
	"+turnup":    true,
	"-turnup":    true,
	"+turndown":  true,
	"-turndown":  true,
	"+turnleft":  true,
	"-turnleft":  true,
	"+turnright": true,
	"-turnright": true,
	"m_pitch":    true,
}

// stripMatch captures the hard-strip verdict for a command or action.
type stripMatch struct {
	category string
	reason   string
}

// classifyDirectCommandStrip evaluates a single lowercase command/convar name against all
// non-macro hard-strip rules (destructive, cheat/sv_*, hardware/GUID, removed CS:GO).
func classifyDirectCommandStrip(rawCmd string) (stripMatch, bool) {
	cmd := strings.ToLower(strings.TrimSpace(rawCmd))
	if cmd == "" {
		return stripMatch{}, false
	}

	// 1. Destructive / session / external-exec / credentials
	if reason, ok := destructiveCommands[cmd]; ok {
		return stripMatch{category: StripDestructive, reason: reason}, true
	}

	// 2. Cheats & server convars (sv_cheats, vcfg cheat list, sv_*)
	if cmd == "sv_cheats" {
		return stripMatch{
			category: StripCheat,
			reason:   "已拦截作弊开关 sv_cheats：官服和竞技平台无效且存在风险",
		}, true
	}
	if cheats := vcfg.DetectCheatScriptCommands(map[string]bool{cmd: true}); len(cheats) > 0 {
		return stripMatch{
			category: StripCheat,
			reason:   fmt.Sprintf("已拦截需要 sv_cheats 1 的作弊/跑图指令 %s：不写入日常 autoexec.cfg", cmd),
		}, true
	}
	if strings.HasPrefix(cmd, "sv_") {
		return stripMatch{
			category: StripCheat,
			reason:   fmt.Sprintf("已拦截服务端参数 %s（sv_*）：仅本地房主/服务器有效", cmd),
		}, true
	}

	// 3. Hardware / driver / video GUIDs
	if reason, ok := exactHardwareCommands[cmd]; ok {
		return stripMatch{category: StripHardware, reason: reason}, true
	}
	if strings.HasPrefix(cmd, "setting.") {
		return stripMatch{
			category: StripHardware,
			reason:   fmt.Sprintf("已拦截视频硬件预设参数 %s（setting.*）：请在画质设置中按本机显示器配置", cmd),
		}, true
	}
	if strings.HasPrefix(cmd, "sdl_") {
		return stripMatch{
			category: StripHardware,
			reason:   fmt.Sprintf("已拦截底层 SDL 驱动参数 %s：与本机显示/外设环境强绑定", cmd),
		}, true
	}
	if strings.HasPrefix(cmd, "joystick_") {
		return stripMatch{
			category: StripHardware,
			reason:   fmt.Sprintf("已拦截手柄外设参数 %s（joystick_*）", cmd),
		}, true
	}

	// 4. Removed CS:GO convars & legacy/deleted crosshair convars
	if reason, ok := removedCSGOExactRules[cmd]; ok {
		return stripMatch{category: StripRemovedCSGO, reason: reason}, true
	}
	if strings.HasPrefix(cmd, "net_graph") {
		return stripMatch{
			category: StripRemovedCSGO,
			reason:   fmt.Sprintf("CS2 已移除 %s，请改用 cl_hud_telemetry_* 遥测显示参数", cmd),
		}, true
	}
	if strings.HasPrefix(cmd, "cl_interp") {
		return stripMatch{
			category: StripRemovedCSGO,
			reason:   fmt.Sprintf("CS2 已改用 Sub-Tick 并移除 %s，网络缓冲请改用 cl_net_buffer_ticks", cmd),
		}, true
	}
	if strings.HasPrefix(cmd, "cl_bob") {
		return stripMatch{
			category: StripRemovedCSGO,
			reason:   fmt.Sprintf("CS2 已移除持枪晃动参数 %s，写入后不会生效", cmd),
		}, true
	}
	if strings.HasPrefix(cmd, "cl_viewmodel_shift_") {
		return stripMatch{
			category: StripRemovedCSGO,
			reason:   fmt.Sprintf("CS2 已移除 %s，持枪位置请改用 viewmodel_fov 与 viewmodel_offset_x/y/z", cmd),
		}, true
	}
	if replacement, gone := crosshair.DeletedConvars[cmd]; gone {
		return stripMatch{
			category: StripRemovedCSGO,
			reason:   fmt.Sprintf("CS2 已删除旧准星指令 %s，请改用 %s", cmd, replacement),
		}, true
	}
	if replacement, hidden := crosshair.LegacyHiddenConvars[cmd]; hidden {
		return stripMatch{
			category: StripRemovedCSGO,
			reason:   fmt.Sprintf("旧准星指令 %s 在 CS2 已不控制外观，请改用 %s", cmd, replacement),
		}, true
	}

	return stripMatch{}, false
}

// collectExpandedTokensAndTargets expands an executable action string through localAliases and returns:
//   - expandedCmds: head command tokens via vcfg.ExpandActionCommands
//   - referencedConvars: target convar names referenced by toggle/incrementvar/multvar statements
func collectExpandedTokensAndTargets(action string, localAliases map[string]vcfg.AliasEntry) (map[string]bool, map[string]bool) {
	expandedCmds := vcfg.ExpandActionCommands(action, localAliases, vcfg.DefaultComplianceExpandDepth)
	targets := make(map[string]bool)

	var visit func(body string, depth int, visited map[string]bool)
	visit = func(body string, depth int, visited map[string]bool) {
		for _, stmt := range vcfg.SplitCFGStatements(body) {
			tokens := vcfg.TokenizeCFGStatement(stmt)
			if len(tokens) == 0 {
				continue
			}
			head := strings.ToLower(strings.TrimSpace(tokens[0]))
			if head == "" {
				continue
			}
			if (head == "toggle" || head == "incrementvar" || head == "multvar") && len(tokens) >= 2 {
				target := strings.ToLower(strings.TrimSpace(tokens[1]))
				if target != "" {
					targets[target] = true
				}
			}
			// If statement is `alias <target> <next>`, do NOT treat <next> as a synchronous call here,
			// but DO inspect <next> if it is inline commands containing dangerous ops.
			if head == "alias" {
				continue
			}
			if depth < vcfg.DefaultComplianceExpandDepth && !visited[head] {
				if entry, ok := localAliases[head]; ok && strings.TrimSpace(entry.Body) != "" {
					nextVisited := make(map[string]bool, len(visited)+1)
					for k, v := range visited {
						nextVisited[k] = v
					}
					nextVisited[head] = true
					visit(entry.Body, depth+1, nextVisited)
				}
			}
		}
	}
	visit(action, 0, map[string]bool{})

	return expandedCmds, targets
}

// detectSyncCyclesInLocalAliases detects synchronous alias recursion cycles (e.g. `alias a "+attack; a"`
// or `alias a "b"; alias b "a"`), while permitting safe asynchronous state-machine redefinitions
// (`alias mode "mode1"; alias mode1 "...; alias mode mode2"`).
func detectSyncCyclesInLocalAliases(localAliases map[string]vcfg.AliasEntry) map[string][]string {
	if len(localAliases) == 0 {
		return nil
	}

	// Build synchronous call adjacency list
	adj := make(map[string][]string, len(localAliases))
	for name, entry := range localAliases {
		seenEdge := make(map[string]bool)
		for _, stmt := range vcfg.SplitCFGStatements(entry.Body) {
			tokens := vcfg.TokenizeCFGStatement(stmt)
			if len(tokens) == 0 {
				continue
			}
			callee := strings.ToLower(strings.TrimSpace(tokens[0]))
			if callee == "" || callee == "alias" {
				continue
			}
			if _, isAlias := localAliases[callee]; isAlias && !seenEdge[callee] {
				seenEdge[callee] = true
				adj[name] = append(adj[name], callee)
			}
		}
		sort.Strings(adj[name])
	}

	// For each alias, check whether it can reach a cycle via synchronous calls.
	cyclic := make(map[string][]string)
	names := make([]string, 0, len(localAliases))
	for k := range localAliases {
		names = append(names, k)
	}
	sort.Strings(names)

	for _, start := range names {
		var path []string
		onStack := make(map[string]int)
		visited := make(map[string]bool)

		var dfs func(u string) []string
		dfs = func(u string) []string {
			if idx, ok := onStack[u]; ok {
				cycle := make([]string, 0, len(path)-idx+1)
				cycle = append(cycle, path[idx:]...)
				cycle = append(cycle, u)
				return cycle
			}
			if visited[u] {
				return nil
			}
			visited[u] = true
			onStack[u] = len(path)
			path = append(path, u)
			for _, v := range adj[u] {
				if c := dfs(v); len(c) > 0 {
					return c
				}
			}
			delete(onStack, u)
			path = path[:len(path)-1]
			return nil
		}

		if c := dfs(start); len(c) > 0 {
			cyclic[start] = c
		}
	}

	return cyclic
}

// detectRecoilPattern checks whether an expanded command/target set combines +attack with
// camera pitch/yaw/lookdown/m_pitch adjustments (typical recoil compensation or auto-fire macros).
func detectRecoilPattern(expandedCmds, targets map[string]bool) []string {
	hasAttack := false
	for cmd := range recoilAttackCommands {
		if expandedCmds[cmd] {
			hasAttack = true
			break
		}
	}
	if !hasAttack {
		return nil
	}

	var aimMatched []string
	for cmd := range recoilAimAdjustCommands {
		if expandedCmds[cmd] || targets[cmd] {
			aimMatched = append(aimMatched, cmd)
		}
	}
	if len(aimMatched) == 0 {
		return nil
	}
	sort.Strings(aimMatched)
	return append([]string{"+attack"}, aimMatched...)
}

// inspectActionSafety performs full safety, compliance, recoil, and cycle analysis on any executable
// action string (bind action, alias body, or hold/release pair).
//
// If companionAction is non-empty (e.g. `-foo` body when inspecting `+foo`), its expanded commands
// are merged for SOCD, Valve multi-input, and recoil checks so split press/release jumpthrows or
// null-binds cannot bypass compliance checks.
func inspectActionSafety(
	action string,
	companionAction string,
	localAliases map[string]vcfg.AliasEntry,
	cyclicAliases map[string][]string,
) (stripMatch, bool) {
	expanded, targets := collectExpandedTokensAndTargets(action, localAliases)
	if strings.TrimSpace(companionAction) != "" {
		compCmds, compTargets := collectExpandedTokensAndTargets(companionAction, localAliases)
		for k := range compCmds {
			expanded[k] = true
		}
		for k := range compTargets {
			targets[k] = true
		}
	}

	// 1. Check if action references any cyclic self-alias
	sortedCmds := make([]string, 0, len(expanded))
	for c := range expanded {
		sortedCmds = append(sortedCmds, c)
	}
	sort.Strings(sortedCmds)

	for _, c := range sortedCmds {
		if cycle, isCyclic := cyclicAliases[c]; isCyclic {
			return stripMatch{
				category: StripAutomation,
				reason:   fmt.Sprintf("已拦截循环自调用别名/宏（%s）：会导致死循环或疑似自动连发脚本", strings.Join(cycle, " → ")),
			}, true
		}
	}

	// 2. Check destructive, cheat, and hardware commands inside expanded commands and toggle/var targets.
	allTokens := make([]string, 0, len(sortedCmds)+len(targets))
	allTokens = append(allTokens, sortedCmds...)
	sortedTargets := make([]string, 0, len(targets))
	for t := range targets {
		sortedTargets = append(sortedTargets, t)
	}
	sort.Strings(sortedTargets)
	allTokens = append(allTokens, sortedTargets...)

	// Prioritize destructive > cheat > hardware > automation > removed_csgo for deterministic reporting.
	for _, tok := range allTokens {
		if m, blocked := classifyDirectCommandStrip(tok); blocked && m.category == StripDestructive {
			return m, true
		}
	}
	for _, tok := range allTokens {
		if m, blocked := classifyDirectCommandStrip(tok); blocked && m.category == StripCheat {
			return m, true
		}
	}
	for _, tok := range allTokens {
		if m, blocked := classifyDirectCommandStrip(tok); blocked && m.category == StripHardware {
			return m, true
		}
	}

	// 3. Recoil / auto-fire pattern check (+attack paired with pitch/yaw/+lookdown/m_pitch)
	if recoilMatched := detectRecoilPattern(expanded, targets); len(recoilMatched) > 0 {
		return stripMatch{
			category: StripAutomation,
			reason:   fmt.Sprintf("已拦截疑似压枪/自动射击宏（%s）：严禁导入自动控制视角或连发脚本", strings.Join(recoilMatched, " + ")),
		}, true
	}

	// 4. Valve official anti-automation compliance (SOCD / 24-action multi-input / cheat scripts)
	issues := vcfg.CheckCommandsCompliance(expanded)
	for _, issue := range issues {
		switch issue.Code {
		case vcfg.ComplianceCodeSOCD:
			return stripMatch{
				category: StripAutomation,
				reason:   fmt.Sprintf("已拦截 SOCD/急停对冲宏（%s）：官服与竞技平台严禁使用，触发会被踢出对局", strings.Join(issue.MatchedCommands, " + ")),
			}, true
		case vcfg.ComplianceCodeMultiInput:
			return stripMatch{
				category: StripAutomation,
				reason:   fmt.Sprintf("已拦截多动作组合宏（%s）：违反 Valve 多输入限制（如一键跳投/蹲跳/Sub-Tick 宏）", strings.Join(issue.MatchedCommands, " + ")),
			}, true
		case vcfg.ComplianceCodeCheatCmd:
			return stripMatch{
				category: StripCheat,
				reason:   fmt.Sprintf("已拦截需 sv_cheats 1 的指令（%s）：不写入日常 autoexec.cfg", strings.Join(issue.MatchedCommands, "、")),
			}, true
		}
	}

	// 5. Removed CS:GO commands hidden inside binds/aliases (e.g. `bind f "+lookatweapon; r_cleardecals"` or `bindtoggle q cl_righthand`)
	for _, tok := range allTokens {
		if m, blocked := classifyDirectCommandStrip(tok); blocked && m.category == StripRemovedCSGO {
			return m, true
		}
	}

	return stripMatch{}, false
}
