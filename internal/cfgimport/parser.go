package cfgimport

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"cs2backup/internal/crosshair"
	"cs2backup/internal/vcfg"
	"cs2backup/internal/viewmodel"
)

// Patterns matching CS2 (CS + 44 base-57 chars) and legacy CS:GO (CSGO-xxxxx-...) crosshair share codes.
// Built directly from crosshair.Alphabet so uppercase 'O' is preserved and excluded lookalikes stay excluded.
var (
	cs2ShareCodePattern    = regexp.MustCompile(`\bCS[` + regexp.QuoteMeta(crosshair.Alphabet) + `]{44}\b`)
	legacyShareCodePattern = regexp.MustCompile(`(?i)\bCSGO(?:-[` + regexp.QuoteMeta(crosshair.Alphabet) + `]{5}){5}\b`)
)

// sensitivityKeys and radarKeys partition vcfg managed convars into user-friendly cherry-pick buckets.
var sensitivityKeys = map[string]bool{
	"sensitivity":            true,
	"zoom_sensitivity_ratio": true,
	"m_yaw":                  true,
	"sensitivity_y_scale":    true,
}

var radarKeys = map[string]bool{
	"cl_hud_radar_scale":       true,
	"cl_radar_scale":           true,
	"cl_radar_always_centered": true,
	"cl_radar_rotate":          true,
	"cl_radar_icon_scale_min":  true,
}

var viewmodelKeySet = func() map[string]bool {
	m := make(map[string]bool, len(viewmodel.AllKeys))
	for _, k := range viewmodel.AllKeys {
		m[k] = true
	}
	return m
}()

var activeCrosshairKeySet = func() map[string]bool {
	m := make(map[string]bool, 24)
	for _, c := range crosshair.Default().Convars() {
		m[c.Key] = true
	}
	return m
}()

// convarDisplayLabels provides concise Chinese labels for common CS2 convars shown in cherry-pick UI.
var convarDisplayLabels = map[string]string{
	// Sensitivity
	"sensitivity":            "鼠标灵敏度",
	"zoom_sensitivity_ratio": "开镜灵敏度倍率",
	"m_yaw":                  "水平转向系数 (m_yaw)",
	"sensitivity_y_scale":    "垂直灵敏度比例",
	// Radar
	"cl_hud_radar_scale":       "雷达 HUD 大小",
	"cl_radar_scale":           "雷达地图缩放",
	"cl_radar_always_centered": "雷达保持玩家居中",
	"cl_radar_rotate":          "雷达随视角旋转",
	"cl_radar_icon_scale_min":  "雷达图标最小缩放",
	// Viewmodel
	"viewmodel_fov":        "持枪视野 (FOV)",
	"viewmodel_offset_x":   "持枪 X 轴偏移",
	"viewmodel_offset_y":   "持枪 Y 轴偏移",
	"viewmodel_offset_z":   "持枪 Z 轴偏移",
	"viewmodel_presetpos":  "持枪预设档位",
	"cl_prefer_lefthanded": "默认左手持枪",
	// Crosshair
	"cl_crosshairstyle":                        "准星样式",
	"cl_crosshair_length":                      "准星长度",
	"cl_crosshair_thickness":                   "准星粗细",
	"cl_crosshair_gap":                         "准星间距",
	"cl_crosshairdot":                          "准星中心点",
	"cl_crosshair_t":                           "T 形准星",
	"cl_crosshair_recoil":                      "准星跟随弹道",
	"cl_crosshaircolor_r":                      "准星颜色 R",
	"cl_crosshaircolor_g":                      "准星颜色 G",
	"cl_crosshaircolor_b":                      "准星颜色 B",
	"cl_crosshaircolor_a":                      "准星透明度 A",
	"cl_crosshair_drawoutline":                 "准星描边模式",
	"cl_crosshairoutline_r":                    "描边颜色 R",
	"cl_crosshairoutline_g":                    "描边颜色 G",
	"cl_crosshairoutline_b":                    "描边颜色 B",
	"cl_crosshairoutline_a":                    "描边透明度 A",
	"cl_crosshair_dynamic_spread_limit":        "动态扩散上限",
	"cl_crosshair_dynamic_splitdist":           "动态分裂距离",
	"cl_crosshair_dynamic_splitalpha_innermod": "动态内圈透明度",
	"cl_crosshair_dynamic_splitalpha_outermod": "动态外圈透明度",
	"cl_crosshair_dynamic_maxdist_splitratio":  "动态分裂比例",
	"cl_crosshair_screen_height":               "准星基准屏幕高度",
	"cl_ironsight_dot_scale":                   "瞄具中心点缩放",
	"cl_ironsight_usecrosshaircolor":           "瞄具使用准星色",
	// Other managed convars
	"hud_scaling":                                  "HUD 整体缩放",
	"cl_hud_color":                                 "HUD 主题色",
	"safezonex":                                    "HUD 水平安全区",
	"safezoney":                                    "HUD 垂直安全区",
	"cl_predict_body_shot_fx":                      "躯干命中即时反馈",
	"cl_predict_head_shot_fx":                      "爆头命中即时反馈",
	"cl_predict_kill_ragdolls":                     "击杀布娃娃即时反馈",
	"cl_net_buffer_ticks":                          "网络抖动缓冲 (Ticks)",
	"cl_hud_telemetry_frametime_show":              "帧时间/FPS 遥测显示",
	"cl_hud_telemetry_ping_show":                   "延迟 Ping 遥测显示",
	"cl_hud_telemetry_net_misdelivery_show":        "丢包/错包遥测显示",
	"cl_hud_telemetry_net_detailed":                "详细网络遥测",
	"rate":                                         "网络带宽上限 (rate)",
	"mm_dedicated_search_maxping":                  "匹配最大延迟上限",
	"volume":                                       "主音量",
	"snd_voipvolume":                               "队内语音音量",
	"snd_headphone_eq":                             "耳机均衡器预设",
	"snd_spatialize_lerp":                          "左右声道隔离度",
	"snd_steamaudio_enable_perspective_correction": "Steam Audio 透视校正",
	"snd_mvp_volume":                               "MVP 音乐音量",
	"r_fullscreen_gamma":                           "全屏伽马亮度",
	"fps_max":                                      "帧率上限 (fps_max)",
	"cl_spec_flashbang_opacity":                    "观战闪光白屏透明度",
}

func labelForConvar(key string) string {
	if lbl, ok := convarDisplayLabels[key]; ok {
		return lbl
	}
	return key
}

// ParseAndSanitize parses full external .cfg contents or single-line semicolon-delimited console
// command strings (including inline CS2/legacy crosshair share codes), strips all unsafe/removed
// commands with concise Chinese explanations, and returns deterministic cherry-pickable items.
func ParseAndSanitize(rawText string) (*ParseResult, error) {
	if len(rawText) > MaxExternalCFGBytes {
		return nil, fmt.Errorf("输入内容超过 %d KB 上限，请精简后再导入", MaxExternalCFGBytes/1024)
	}

	rawBytes := []byte(rawText)
	stmts, hasBOM := vcfg.ParseCFGStatements(rawBytes, "external.cfg")

	res := &ParseResult{
		Items:           []ImportItem{},
		StrippedItems:   []StrippedItem{},
		Categories:      []CategorySummary{},
		HasBOM:          hasBOM,
		TotalStatements: len(stmts),
	}

	// Pass 1: build the complete local alias map from all alias statements in the snippet so
	// compliance/cycle/recoil checks can expand alias chains accurately before categorizing.
	localAliases := make(map[string]vcfg.AliasEntry)
	aliasOrder := make([]string, 0)
	aliasStmtMeta := make(map[string]vcfg.CFGStatement)

	for _, st := range stmts {
		if st.Kind != vcfg.StmtAlias || len(st.Args) < 1 {
			continue
		}
		name := strings.TrimSpace(st.Args[0])
		if name == "" {
			continue
		}
		body := ""
		if len(st.Args) >= 2 {
			body = strings.Join(st.Args[1:], " ")
		}
		lower := strings.ToLower(name)
		if _, seen := localAliases[lower]; !seen {
			aliasOrder = append(aliasOrder, lower)
		}
		localAliases[lower] = vcfg.AliasEntry{
			Name:       name,
			Body:       body,
			SourceFile: "external.cfg",
			Line:       st.Line,
		}
		aliasStmtMeta[lower] = st
	}

	cyclicAliases := detectSyncCyclesInLocalAliases(localAliases)
	safeAliases, blockedAliases := evaluateLocalAliasesSafety(localAliases, aliasOrder, cyclicAliases)

	// Deduplicated item collector (last effective statement wins per deterministic stable ID).
	itemIndexByID := make(map[string]int)
	upsertItem := func(it ImportItem) {
		it.CategoryLabel = CategoryLabel(it.Category)
		if idx, exists := itemIndexByID[it.ID]; exists {
			res.Items[idx] = it
			return
		}
		itemIndexByID[it.ID] = len(res.Items)
		res.Items = append(res.Items, it)
	}

	addStripped := func(cat, cmd, rawLine string, line int, reason string) {
		res.StrippedItems = append(res.StrippedItems, StrippedItem{
			Category:      cat,
			CategoryLabel: StripCategoryLabel(cat),
			Command:       cmd,
			RawLine:       strings.TrimSpace(rawLine),
			Line:          line,
			Reason:        reason,
		})
	}

	// Track whether any explicit crosshair convar or executable share code was found.
	hasCrosshairItem := false

	importDecodedCrosshair := func(code string, ch *crosshair.Crosshair, rawLine string, line int) {
		res.DetectedShareCode = code
		hasCrosshairItem = true
		for _, c := range ch.Convars() {
			upsertItem(ImportItem{
				ID:        "crosshair:" + c.Key,
				Category:  CategoryCrosshair,
				Kind:      ItemKindConvar,
				Key:       c.Key,
				Label:     labelForConvar(c.Key),
				Value:     c.Value,
				Command:   c.Line(),
				RawLine:   rawLine,
				Line:      line,
				Selected:  true,
				ShareCode: code,
			})
		}
	}

	// Pass 2: classify non-alias statements (share codes, convars, binds, bindtoggles, unbinds, destructive/cheat/etc.).
	for _, st := range stmts {
		if st.Kind == vcfg.StmtAlias {
			// Aliases are evaluated as structured scripts in Pass 3 so hold/release pairs
			// and state machines stay intact and are validated holistically.
			continue
		}

		// Check if statement is a bare crosshair share code (case-sensitive!) or `apply_crosshair_code <code>`.
		if code, decoded, ok := tryExtractStatementShareCode(st); ok {
			importDecodedCrosshair(code, decoded, st.Raw, st.Line)
			continue
		}

		// Hard-strip direct destructive / cheat / hardware / removed CS:GO commands first.
		if m, blocked := classifyDirectCommandStrip(st.Command); blocked {
			addStripped(m.category, st.Command, st.Raw, st.Line, m.reason)
			continue
		}

		switch st.Kind {
		case vcfg.StmtUnbindAll:
			addStripped(StripDestructive, "unbindall", st.Raw, st.Line, destructiveCommands["unbindall"])

		case vcfg.StmtExec:
			reason := destructiveCommands[st.Command]
			if reason == "" {
				reason = "已拦截外部脚本执行指令：请单独导入目标 CFG 文件"
			}
			addStripped(StripDestructive, st.Command, st.Raw, st.Line, reason)

		case vcfg.StmtBind:
			rawKey := strings.TrimSpace(st.Args[0])
			action := strings.TrimSpace(strings.Join(st.Args[1:], " "))
			if validKey, err := vcfg.ValidateBindKey(rawKey); err != nil {
				addStripped(StripUnsupported, st.Command, st.Raw, st.Line, fmt.Sprintf("按键名称非法：%v", err))
				continue
			} else {
				rawKey = validKey
			}
			if validAction, err := vcfg.ValidateBindAction(action); err != nil {
				addStripped(StripUnsupported, st.Command, st.Raw, st.Line, fmt.Sprintf("绑定指令格式不支持：%v", err))
				continue
			} else {
				action = validAction
			}

			// If binding invokes a `+alias` that has a companion `-alias` in localAliases, pass both
			// to compliance analysis so split press/release jumpthrow/SOCD macros cannot slip through.
			companion := findCompanionReleaseBody(action, localAliases)
			if m, blocked := inspectActionSafety(action, companion, localAliases, cyclicAliases); blocked {
				addStripped(m.category, fmt.Sprintf("bind %s", rawKey), st.Raw, st.Line, m.reason)
				continue
			}
			if m, blocked := checkBlockedAliasReference(action, companion, localAliases, blockedAliases); blocked {
				addStripped(m.category, fmt.Sprintf("bind %s", rawKey), st.Raw, st.Line, m.reason)
				continue
			}

			canonKey := vcfg.CanonicalBindKey(rawKey)
			upsertItem(ImportItem{
				ID:       "keybind:" + canonKey,
				Category: CategoryKeybinds,
				Kind:     ItemKindKeybind,
				Key:      rawKey,
				Label:    fmt.Sprintf("按键 %s", strings.ToUpper(rawKey)),
				Value:    action,
				Command:  fmt.Sprintf(`bind "%s" "%s"`, rawKey, action),
				RawLine:  st.Raw,
				Line:     st.Line,
				Selected: true,
			})

		case vcfg.StmtBindToggle:
			rawKey := strings.TrimSpace(st.Args[0])
			action := "toggle " + strings.TrimSpace(strings.Join(st.Args[1:], " "))
			if validKey, err := vcfg.ValidateBindKey(rawKey); err != nil {
				addStripped(StripUnsupported, st.Command, st.Raw, st.Line, fmt.Sprintf("按键名称非法：%v", err))
				continue
			} else {
				rawKey = validKey
			}
			if validAction, err := vcfg.ValidateBindAction(action); err != nil {
				addStripped(StripUnsupported, st.Command, st.Raw, st.Line, fmt.Sprintf("绑定指令格式不支持：%v", err))
				continue
			} else {
				action = validAction
			}

			if m, blocked := inspectActionSafety(action, "", localAliases, cyclicAliases); blocked {
				addStripped(m.category, fmt.Sprintf("bindtoggle %s", rawKey), st.Raw, st.Line, m.reason)
				continue
			}

			canonKey := vcfg.CanonicalBindKey(rawKey)
			upsertItem(ImportItem{
				ID:       "keybind:" + canonKey,
				Category: CategoryKeybinds,
				Kind:     ItemKindKeybind,
				Key:      rawKey,
				Label:    fmt.Sprintf("按键 %s (切换)", strings.ToUpper(rawKey)),
				Value:    action,
				Command:  fmt.Sprintf(`bind "%s" "%s"`, rawKey, action),
				RawLine:  st.Raw,
				Line:     st.Line,
				Selected: true,
			})

		case vcfg.StmtUnbind:
			rawKey := strings.TrimSpace(st.Args[0])
			if validKey, err := vcfg.ValidateBindKey(rawKey); err != nil {
				addStripped(StripUnsupported, st.Command, st.Raw, st.Line, fmt.Sprintf("解绑按键名称非法：%v", err))
				continue
			} else {
				rawKey = validKey
			}
			canonKey := vcfg.CanonicalBindKey(rawKey)
			upsertItem(ImportItem{
				ID:       "keybind:" + canonKey,
				Category: CategoryKeybinds,
				Kind:     ItemKindUnbind,
				Key:      rawKey,
				Label:    fmt.Sprintf("解绑按键 %s", strings.ToUpper(rawKey)),
				Value:    vcfg.UnboundSentinel,
				Command:  fmt.Sprintf(`unbind "%s"`, rawKey),
				RawLine:  st.Raw,
				Line:     st.Line,
				Selected: true,
			})

		case vcfg.StmtConvar:
			key := strings.ToLower(strings.TrimSpace(st.Command))
			val := strings.TrimSpace(strings.Join(st.Args, " "))

			// Preserve user's global crosshair display toggle untouched (consistent with internal/crosshair).
			if key == crosshair.DisplayToggleKey {
				addStripped(StripUnsupported, key, st.Raw, st.Line, "准星总开关 crosshair 由工具保持原样，不自动改写")
				continue
			}

			// 1. Crosshair active convars
			if activeCrosshairKeySet[key] {
				normVal, ok := validateCrosshairConvarValue(key, val)
				if !ok {
					addStripped(StripUnsupported, key, st.Raw, st.Line, fmt.Sprintf("准星参数 %s 的取值 %q 格式无效", key, val))
					continue
				}
				hasCrosshairItem = true
				upsertItem(ImportItem{
					ID:       "crosshair:" + key,
					Category: CategoryCrosshair,
					Kind:     ItemKindConvar,
					Key:      key,
					Label:    labelForConvar(key),
					Value:    normVal,
					Command:  key + " " + normVal,
					RawLine:  st.Raw,
					Line:     st.Line,
					Selected: true,
				})
				continue
			}

			// 2. Viewmodel convars
			if viewmodelKeySet[key] {
				normVal, ok := validateViewmodelConvarValue(key, val)
				if !ok {
					addStripped(StripUnsupported, key, st.Raw, st.Line, fmt.Sprintf("持枪视角参数 %s 的取值 %q 格式无效", key, val))
					continue
				}
				upsertItem(ImportItem{
					ID:       "viewmodel:" + key,
					Category: CategoryViewmodel,
					Kind:     ItemKindConvar,
					Key:      key,
					Label:    labelForConvar(key),
					Value:    normVal,
					Command:  key + " " + normVal,
					RawLine:  st.Raw,
					Line:     st.Line,
					Selected: true,
				})
				continue
			}

			// 3. Managed overview convars (sensitivity / radar / other_convars)
			if normKey, normVal, err := vcfg.ValidateManagedConvar(key, val); err == nil {
				cat := classifyManagedConvarCategory(normKey)
				upsertItem(ImportItem{
					ID:       cat + ":" + normKey,
					Category: cat,
					Kind:     ItemKindConvar,
					Key:      normKey,
					Label:    labelForConvar(normKey),
					Value:    normVal,
					Command:  normKey + " " + normVal,
					RawLine:  st.Raw,
					Line:     st.Line,
					Selected: true,
				})
				continue
			} else if isManagedConvarKey(key) {
				// Key IS a supported managed convar, but its value failed range/format validation.
				addStripped(StripUnsupported, key, st.Raw, st.Line, fmt.Sprintf("参数值校验未通过：%v", err))
				continue
			}

			// 4. Unrecognized / non-managed convar
			addStripped(StripUnsupported, key, st.Raw, st.Line, fmt.Sprintf("未纳入受管安全白名单的参数 %s，已跳过以防污染 autoexec.cfg", key))

		default:
			// Standalone command (e.g. `echo`, `toggleconsole`, unknown command)
			addStripped(StripUnsupported, st.Command, st.Raw, st.Line, fmt.Sprintf("非受管控制台命令 %s，已跳过", st.Command))
		}
	}

	// Pass 3: emit stripped aliases and package safe aliases into structured vcfg.ManagedScript items.
	if len(localAliases) > 0 {
		parseSafeAliases(localAliases, safeAliases, blockedAliases, aliasOrder, aliasStmtMeta, upsertItem, addStripped)
	}

	// Pass 4: if no crosshair convars/share code came from executable statements, check comments
	// for an embedded valid CS2/legacy crosshair share code (e.g. `// 分享码：CS...`).
	if code, decoded, lineNum, rawLine, ok := findCommentShareCode(rawText); ok {
		if res.DetectedShareCode == "" {
			res.DetectedShareCode = code
		}
		if !hasCrosshairItem {
			importDecodedCrosshair(code, decoded, rawLine, lineNum)
		}
	}

	res.Categories = buildCategorySummaries(res.Items)
	return res, nil
}

// evaluateLocalAliasesSafety evaluates every alias in localAliases for cycles, destructive/cheat/
// hardware/automation/removed-CS:GO issues (including paired +/- companion checks), and propagates
// taint across both synchronous calls and `alias <target> <next>` state-machine transitions.
func evaluateLocalAliasesSafety(
	localAliases map[string]vcfg.AliasEntry,
	aliasOrder []string,
	cyclicAliases map[string][]string,
) (map[string]vcfg.AliasEntry, map[string]stripMatch) {
	blockedReason := make(map[string]stripMatch)

	for _, lower := range aliasOrder {
		entry := localAliases[lower]
		if cycle, isCyclic := cyclicAliases[lower]; isCyclic {
			blockedReason[lower] = stripMatch{
				category: StripAutomation,
				reason:   fmt.Sprintf("已拦截循环自调用别名 %s（%s）：会导致死循环或自动连发", entry.Name, strings.Join(cycle, " → ")),
			}
			continue
		}

		// Pair check for +name / -name so split jumpthrow or SOCD macros are blocked together.
		companionBody := ""
		if strings.HasPrefix(lower, "+") {
			if minusEntry, ok := localAliases["-"+lower[1:]]; ok {
				companionBody = minusEntry.Body
			}
		} else if strings.HasPrefix(lower, "-") {
			if plusEntry, ok := localAliases["+"+lower[1:]]; ok {
				companionBody = plusEntry.Body
			}
		}

		if m, blocked := inspectActionSafety(entry.Body, companionBody, localAliases, cyclicAliases); blocked {
			blockedReason[lower] = m
		}
	}

	// Fixpoint propagation: if any remaining alias synchronously invokes OR asynchronously
	// redefines to (`alias <target> <next>`) a blocked alias, propagate the strip reason so
	// broken or partially-sanitized state machines / chains cannot slip through.
	for changed := true; changed; {
		changed = false
		for _, lower := range aliasOrder {
			if _, already := blockedReason[lower]; already {
				continue
			}
			entry := localAliases[lower]
			if m, refBlocked := findReferencedBlockedAlias(entry.Body, blockedReason); refBlocked {
				blockedReason[lower] = m
				changed = true
			}
		}
	}

	safeAliases := make(map[string]vcfg.AliasEntry, len(localAliases))
	for _, lower := range aliasOrder {
		if _, blocked := blockedReason[lower]; !blocked {
			safeAliases[lower] = localAliases[lower]
		}
	}
	return safeAliases, blockedReason
}

func findReferencedBlockedAlias(body string, blockedAliases map[string]stripMatch) (stripMatch, bool) {
	for _, stmt := range vcfg.SplitCFGStatements(body) {
		tokens := vcfg.TokenizeCFGStatement(stmt)
		if len(tokens) == 0 {
			continue
		}
		head := strings.ToLower(strings.TrimSpace(tokens[0]))
		if m, ok := blockedAliases[head]; ok {
			return m, true
		}
		if head == "alias" && len(tokens) >= 3 {
			nextTarget := strings.ToLower(strings.TrimSpace(tokens[2]))
			if m, ok := blockedAliases[nextTarget]; ok {
				return m, true
			}
		}
	}
	return stripMatch{}, false
}

func checkBlockedAliasReference(
	action string,
	companionAction string,
	localAliases map[string]vcfg.AliasEntry,
	blockedAliases map[string]stripMatch,
) (stripMatch, bool) {
	if len(blockedAliases) == 0 {
		return stripMatch{}, false
	}
	expanded := vcfg.ExpandActionCommands(action, localAliases, vcfg.DefaultComplianceExpandDepth)
	if strings.TrimSpace(companionAction) != "" {
		for k := range vcfg.ExpandActionCommands(companionAction, localAliases, vcfg.DefaultComplianceExpandDepth) {
			expanded[k] = true
		}
	}
	for cmd := range expanded {
		if m, ok := blockedAliases[cmd]; ok {
			return m, true
		}
	}
	return findReferencedBlockedAlias(action, blockedAliases)
}

func parseSafeAliases(
	localAliases map[string]vcfg.AliasEntry,
	safeAliases map[string]vcfg.AliasEntry,
	blockedReason map[string]stripMatch,
	aliasOrder []string,
	aliasStmtMeta map[string]vcfg.CFGStatement,
	upsertItem func(ImportItem),
	addStripped func(cat, cmd, rawLine string, line int, reason string),
) {
	// Emit stripped reports for unsafe aliases in deterministic source order.
	for _, lower := range aliasOrder {
		if m, blocked := blockedReason[lower]; blocked {
			st := aliasStmtMeta[lower]
			entry := localAliases[lower]
			addStripped(m.category, "alias "+entry.Name, st.Raw, st.Line, m.reason)
		}
	}

	if len(safeAliases) == 0 {
		return
	}

	// Step 3b: infer structured scripts (hold_release, state_machine, toggle, incrementvar, multvar)
	// via vcfg.AnalyzeStandaloneAliases, then convert remaining standalone safe aliases into macro scripts.
	consumed := make(map[string]bool)
	standalone := vcfg.AnalyzeStandaloneAliases(safeAliases, nil)

	// Process inferred structured scripts in deterministic source order.
	for _, lower := range aliasOrder {
		if consumed[lower] {
			continue
		}
		logic, ok := standalone[lower]
		if !ok || logic == nil {
			continue
		}
		entry := safeAliases[lower]
		st := aliasStmtMeta[lower]

		var candidate vcfg.ManagedScript
		var rawLines []string

		switch logic.Kind {
		case vcfg.LogicKindHoldRelease:
			baseID := strings.TrimPrefix(logic.HoldAlias, "+")
			candidate = vcfg.ManagedScript{
				ID:              baseID,
				Title:           baseID,
				Kind:            vcfg.ScriptKindHoldRelease,
				PressCommands:   splitNonEmptyStatements(logic.HoldBody),
				ReleaseCommands: splitNonEmptyStatements(logic.ReleaseBody),
				Line:            entry.Line,
			}
			rawLines = collectAliasRawLines(logic.InvolvedAliases, aliasStmtMeta)

		case vcfg.LogicKindStateMachine:
			states := make([]vcfg.ManagedScriptStateStep, 0, len(logic.Steps))
			for _, step := range logic.Steps {
				states = append(states, vcfg.ManagedScriptStateStep{
					Label:    step.Label,
					Commands: step.Commands,
				})
			}
			candidate = vcfg.ManagedScript{
				ID:     logic.DispatcherName,
				Title:  logic.DispatcherName,
				Kind:   vcfg.ScriptKindStateMachine,
				States: states,
				Line:   entry.Line,
			}
			rawLines = collectAliasRawLines(logic.InvolvedAliases, aliasStmtMeta)

		case vcfg.LogicKindToggle:
			candidate = vcfg.ManagedScript{
				ID:     entry.Name,
				Title:  entry.Name,
				Kind:   vcfg.ScriptKindToggle,
				Convar: logic.Convar,
				Values: logic.Values,
				Line:   entry.Line,
			}
			rawLines = []string{st.Raw}

		case vcfg.LogicKindIncrementVar:
			candidate = vcfg.ManagedScript{
				ID:     entry.Name,
				Title:  entry.Name,
				Kind:   vcfg.ScriptKindIncrementVar,
				Convar: logic.Convar,
				Min:    logic.Min,
				Max:    logic.Max,
				Step:   logic.Delta,
				Line:   entry.Line,
			}
			rawLines = []string{st.Raw}

		case vcfg.LogicKindMultVar:
			candidate = vcfg.ManagedScript{
				ID:     entry.Name,
				Title:  entry.Name,
				Kind:   vcfg.ScriptKindMultVar,
				Convar: logic.Convar,
				Min:    logic.Min,
				Max:    logic.Max,
				Step:   logic.Factor,
				Line:   entry.Line,
			}
			rawLines = []string{st.Raw}
		default:
			continue
		}

		compiled, _, err := vcfg.CompileManagedScript(candidate)
		if err != nil {
			addStripped(StripUnsupported, "alias "+entry.Name, strings.Join(rawLines, "; "), entry.Line, fmt.Sprintf("脚本无法安全编译：%v", err))
		} else {
			scriptCopy := compiled
			upsertItem(ImportItem{
				ID:       "script:" + strings.ToLower(scriptCopy.ID),
				Category: CategoryScripts,
				Kind:     ItemKindScript,
				Key:      scriptCopy.EntryAction,
				Label:    fmt.Sprintf("脚本 %s (%s)", scriptCopy.ID, scriptKindLabel(scriptCopy.Kind)),
				Value:    scriptSummaryValue(scriptCopy),
				Command:  strings.Join(scriptCopy.RawLines, "\n"),
				RawLine:  strings.Join(rawLines, "; "),
				Line:     entry.Line,
				Selected: true,
				Script:   &scriptCopy,
			})
		}

		consumed[lower] = true
		for _, inv := range logic.InvolvedAliases {
			consumed[strings.ToLower(inv)] = true
		}
	}

	// Remaining unconsumed safe aliases become plain macro scripts (or stripped if orphan +/- or invalid ID/empty).
	for _, lower := range aliasOrder {
		if consumed[lower] {
			continue
		}
		entry, ok := safeAliases[lower]
		if !ok {
			continue
		}
		st := aliasStmtMeta[lower]
		if strings.HasPrefix(entry.Name, "+") || strings.HasPrefix(entry.Name, "-") {
			addStripped(StripUnsupported, "alias "+entry.Name, st.Raw, st.Line, "不成对的按住/松开别名（缺少配对的 +/- 别名），已跳过")
			continue
		}
		cmds := splitNonEmptyStatements(entry.Body)
		if len(cmds) == 0 {
			addStripped(StripUnsupported, "alias "+entry.Name, st.Raw, st.Line, "空别名定义，已跳过")
			continue
		}
		candidate := vcfg.ManagedScript{
			ID:       entry.Name,
			Title:    entry.Name,
			Kind:     vcfg.ScriptKindMacro,
			Commands: cmds,
			Line:     entry.Line,
		}
		compiled, _, err := vcfg.CompileManagedScript(candidate)
		if err != nil {
			addStripped(StripUnsupported, "alias "+entry.Name, st.Raw, st.Line, fmt.Sprintf("别名校验未通过：%v", err))
			continue
		}
		scriptCopy := compiled
		upsertItem(ImportItem{
			ID:       "script:" + strings.ToLower(scriptCopy.ID),
			Category: CategoryScripts,
			Kind:     ItemKindScript,
			Key:      scriptCopy.EntryAction,
			Label:    fmt.Sprintf("别名 %s", scriptCopy.ID),
			Value:    strings.Join(scriptCopy.Commands, "; "),
			Command:  strings.Join(scriptCopy.RawLines, "\n"),
			RawLine:  st.Raw,
			Line:     entry.Line,
			Selected: true,
			Script:   &scriptCopy,
		})
	}
}

func findCompanionReleaseBody(action string, localAliases map[string]vcfg.AliasEntry) string {
	var parts []string
	seen := make(map[string]bool)
	for _, stmt := range vcfg.SplitCFGStatements(action) {
		tokens := vcfg.TokenizeCFGStatement(stmt)
		if len(tokens) == 0 {
			continue
		}
		head := strings.ToLower(strings.TrimSpace(tokens[0]))
		if strings.HasPrefix(head, "+") {
			minusKey := "-" + head[1:]
			if !seen[minusKey] {
				if minusEntry, ok := localAliases[minusKey]; ok && strings.TrimSpace(minusEntry.Body) != "" {
					seen[minusKey] = true
					parts = append(parts, minusEntry.Body)
				}
			}
		}
	}
	return strings.Join(parts, "; ")
}

func collectAliasRawLines(involved []string, meta map[string]vcfg.CFGStatement) []string {
	seen := make(map[string]bool, len(involved))
	out := make([]string, 0, len(involved))
	for _, name := range involved {
		k := strings.ToLower(strings.TrimSpace(name))
		if seen[k] {
			continue
		}
		seen[k] = true
		if st, ok := meta[k]; ok && strings.TrimSpace(st.Raw) != "" {
			out = append(out, strings.TrimSpace(st.Raw))
		}
	}
	return out
}

func splitNonEmptyStatements(body string) []string {
	raw := vcfg.SplitCFGStatements(body)
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		if trimmed := strings.TrimSpace(s); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func scriptKindLabel(kind string) string {
	switch kind {
	case vcfg.ScriptKindHoldRelease:
		return "按住/松开"
	case vcfg.ScriptKindToggle:
		return "循环切换"
	case vcfg.ScriptKindIncrementVar:
		return "步进增减"
	case vcfg.ScriptKindMultVar:
		return "倍率缩放"
	case vcfg.ScriptKindStateMachine:
		return "多模式循环"
	default:
		return "快捷宏"
	}
}

func scriptSummaryValue(s vcfg.ManagedScript) string {
	switch s.Kind {
	case vcfg.ScriptKindHoldRelease:
		return fmt.Sprintf("按下: %s | 松开: %s", strings.Join(s.PressCommands, "; "), strings.Join(s.ReleaseCommands, "; "))
	case vcfg.ScriptKindToggle:
		return fmt.Sprintf("toggle %s %s", s.Convar, strings.Join(s.Values, " "))
	case vcfg.ScriptKindIncrementVar:
		return fmt.Sprintf("incrementvar %s %s %s %s", s.Convar, s.Min, s.Max, s.Step)
	case vcfg.ScriptKindMultVar:
		return fmt.Sprintf("multvar %s %s %s %s", s.Convar, s.Min, s.Max, s.Step)
	case vcfg.ScriptKindStateMachine:
		return fmt.Sprintf("%d 档循环状态机", len(s.States))
	default:
		return strings.Join(s.Commands, "; ")
	}
}

// tryExtractStatementShareCode checks whether a CFG statement is a standalone CS2/legacy crosshair
// share code or `apply_crosshair_code <code>`, using original case-preserving tokens from st.Raw.
func tryExtractStatementShareCode(st vcfg.CFGStatement) (string, *crosshair.Crosshair, bool) {
	tokens := vcfg.TokenizeCFGStatement(st.Raw)
	if len(tokens) == 0 {
		return "", nil, false
	}
	var candidate string
	if len(tokens) == 1 {
		candidate = strings.TrimSpace(tokens[0])
	} else if strings.EqualFold(tokens[0], "apply_crosshair_code") && len(tokens) >= 2 {
		candidate = strings.TrimSpace(tokens[1])
	} else {
		return "", nil, false
	}
	if !looksLikeShareCode(candidate) {
		return "", nil, false
	}
	ch, err := crosshair.Decode(candidate)
	if err != nil {
		return "", nil, false
	}
	return candidate, ch, true
}

func looksLikeShareCode(tok string) bool {
	if len(tok) < 25 || len(tok) > 60 {
		return false
	}
	if strings.HasPrefix(tok, "CS") {
		return true
	}
	return len(tok) >= 4 && strings.EqualFold(tok[:4], "CSGO")
}

// findCommentShareCode scans raw text lines for a valid CS2 or legacy crosshair share code
// (including lines commented with `//`), returning the first checksum-verified code.
func findCommentShareCode(rawText string) (code string, ch *crosshair.Crosshair, lineNum int, rawLine string, ok bool) {
	norm := strings.ReplaceAll(string(vcfg.StripUTF8BOM([]byte(rawText))), "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	lines := strings.Split(norm, "\n")
	for i, line := range lines {
		for _, cand := range cs2ShareCodePattern.FindAllString(line, -1) {
			if decoded, err := crosshair.Decode(cand); err == nil {
				return cand, decoded, i + 1, strings.TrimSpace(line), true
			}
		}
		for _, cand := range legacyShareCodePattern.FindAllString(line, -1) {
			if decoded, err := crosshair.Decode(cand); err == nil {
				return cand, decoded, i + 1, strings.TrimSpace(line), true
			}
		}
	}
	return "", nil, 0, "", false
}

func classifyManagedConvarCategory(key string) string {
	if sensitivityKeys[key] {
		return CategorySensitivity
	}
	if radarKeys[key] {
		return CategoryRadar
	}
	return CategoryOtherConvars
}

func isManagedConvarKey(key string) bool {
	if sensitivityKeys[key] || radarKeys[key] {
		return true
	}
	_, ok := convarDisplayLabels[key]
	return ok && !activeCrosshairKeySet[key] && !viewmodelKeySet[key]
}

func validateCrosshairConvarValue(key, raw string) (string, bool) {
	val := strings.TrimSpace(raw)
	if val == "" || strings.ContainsAny(val, "\r\n;\"'") || strings.Contains(val, "//") {
		return "", false
	}
	switch key {
	case "cl_crosshairdot", "cl_crosshair_t", "cl_crosshair_recoil", "cl_ironsight_usecrosshaircolor":
		switch strings.ToLower(val) {
		case "1", "true", "yes", "on":
			return "1", true
		case "0", "false", "no", "off":
			return "0", true
		default:
			return "", false
		}
	case "cl_crosshair_dynamic_splitalpha_innermod",
		"cl_crosshair_dynamic_splitalpha_outermod",
		"cl_crosshair_dynamic_maxdist_splitratio",
		"cl_ironsight_dot_scale":
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", false
		}
		return strconv.FormatFloat(f, 'f', -1, 64), true
	default:
		// Integer pixel/color/style/height fields
		if n, err := strconv.Atoi(val); err == nil {
			return strconv.Itoa(n), true
		}
		if f, err := strconv.ParseFloat(val, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return strconv.Itoa(int(math.Round(f))), true
		}
		return "", false
	}
}

func validateViewmodelConvarValue(key, raw string) (string, bool) {
	val := strings.TrimSpace(raw)
	if val == "" || strings.ContainsAny(val, "\r\n;\"'") || strings.Contains(val, "//") {
		return "", false
	}
	switch key {
	case viewmodel.KeyLeftHanded:
		switch strings.ToLower(val) {
		case "1", "true", "yes", "on":
			return "1", true
		case "0", "false", "no", "off":
			return "0", true
		default:
			return "", false
		}
	case viewmodel.KeyPresetPos:
		if n, err := strconv.Atoi(val); err == nil {
			return strconv.Itoa(n), true
		}
		if f, err := strconv.ParseFloat(val, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
			return strconv.Itoa(int(math.Round(f))), true
		}
		return "", false
	default:
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", false
		}
		return strconv.FormatFloat(f, 'f', -1, 64), true
	}
}

func buildCategorySummaries(items []ImportItem) []CategorySummary {
	totals := make(map[string]int, len(CanonicalCategories))
	selected := make(map[string]int, len(CanonicalCategories))
	for _, it := range items {
		totals[it.Category]++
		if it.Selected {
			selected[it.Category]++
		}
	}
	out := make([]CategorySummary, 0, len(CanonicalCategories))
	for _, cat := range CanonicalCategories {
		if totals[cat] == 0 {
			continue
		}
		out = append(out, CategorySummary{
			Category:      cat,
			Label:         CategoryLabel(cat),
			TotalCount:    totals[cat],
			SelectedCount: selected[cat],
		})
	}
	return out
}

// applySelectionFlags updates item.Selected in place and returns the filtered list of selected items.
func applySelectionFlags(items []ImportItem, selectedIDs []string, useSelection bool) []ImportItem {
	// Default: when useSelection is false and selectedIDs is empty, all safe items are selected.
	selectAll := !useSelection && len(selectedIDs) == 0

	selectedSet := make(map[string]bool, len(selectedIDs))
	for _, id := range selectedIDs {
		if trimmed := strings.TrimSpace(id); trimmed != "" {
			selectedSet[trimmed] = true
		}
	}

	chosen := make([]ImportItem, 0, len(items))
	for i := range items {
		if selectAll {
			items[i].Selected = true
		} else {
			items[i].Selected = selectedSet[items[i].ID]
		}
		if items[i].Selected {
			chosen = append(chosen, items[i])
		}
	}
	return chosen
}

// uniqueOrdered deduplicates non-empty strings while preserving first-seen order.
func uniqueOrdered(in []string) []string {
	seen := make(map[string]bool, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
