package cfgimport

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/backup"
	"cs2backup/internal/crosshair"
	"cs2backup/internal/logger"
	"cs2backup/internal/vcfg"
	"cs2backup/internal/viewmodel"
)

// ApplyTextOutcome holds the in-memory result of applying selected import items to autoexec.cfg text.
type ApplyTextOutcome struct {
	Parsed            *ParseResult
	BeforeText        string
	AfterText         string
	Diff              *backup.DiffResult
	AppliedItems      []ImportItem
	AppliedCategories []string
	Changes           []logger.LogChange
	Warnings          []string
}

// BuildPreview parses and sanitizes rawText, computes the target autoexec.cfg text after applying
// selected items into the 5 existing managed blocks, and returns an exact line diff.
func BuildPreview(existingAutoexec, gameCFGDir string, req PreviewRequest) (*ImportPreview, error) {
	outcome, err := ApplyToAutoexecText(existingAutoexec, gameCFGDir, ApplyRequest{
		RawText:      req.RawText,
		SelectedIDs:  req.SelectedIDs,
		UseSelection: req.UseSelection,
	})
	if err != nil {
		return nil, err
	}

	hasChanges := outcome.BeforeText != outcome.AfterText
	return &ImportPreview{
		Items:             outcome.Parsed.Items,
		StrippedItems:     outcome.Parsed.StrippedItems,
		Categories:        outcome.Parsed.Categories,
		DetectedShareCode: outcome.Parsed.DetectedShareCode,
		BeforeText:        outcome.BeforeText,
		AfterText:         outcome.AfterText,
		Diff:              outcome.Diff,
		SelectedCount:     len(outcome.AppliedItems),
		TotalSafeCount:    len(outcome.Parsed.Items),
		StrippedCount:     len(outcome.Parsed.StrippedItems),
		HasChanges:        hasChanges,
		Warnings:          outcome.Warnings,
	}, nil
}

// ApplyToAutoexecText applies selected safe items purely in memory onto existingAutoexec in
// deterministic managed-block order:
//
//  1. crosshair (cl_crosshair_screen_height guaranteed last)
//  2. viewmodel (viewmodel_presetpos 0 guaranteed first)
//  3. managed convars (sensitivity + radar + other_convars)
//  4. managed scripts (placed before keybinds)
//  5. managed keybinds
//
// All user custom lines outside the managed blocks remain untouched.
func ApplyToAutoexecText(existingAutoexec, gameCFGDir string, req ApplyRequest) (*ApplyTextOutcome, error) {
	parsed, err := ParseAndSanitize(req.RawText)
	if err != nil {
		return nil, err
	}

	selectedItems := applySelectionFlags(parsed.Items, req.SelectedIDs, req.UseSelection)
	parsed.Categories = buildCategorySummaries(parsed.Items)

	updated := existingAutoexec
	changes := make([]logger.LogChange, 0)
	warnings := make([]string, 0)
	appliedCategories := make([]string, 0, len(CanonicalCategories))

	// Group selected items by target managed block while preserving order within each group.
	var (
		crosshairItems []ImportItem
		viewmodelItems []ImportItem
		convarItems    []ImportItem
		scriptItems    []ImportItem
		keybindItems   []ImportItem
	)

	unselectedScripts := make(map[string]bool)
	for _, it := range parsed.Items {
		if it.Category == CategoryScripts && !it.Selected && it.Script != nil {
			unselectedScripts[strings.ToLower(it.Script.EntryAction)] = true
			unselectedScripts[strings.ToLower(it.Script.ID)] = true
		}
	}

	for _, it := range selectedItems {
		switch it.Category {
		case CategoryCrosshair:
			crosshairItems = append(crosshairItems, it)
		case CategoryViewmodel:
			viewmodelItems = append(viewmodelItems, it)
		case CategorySensitivity, CategoryRadar, CategoryOtherConvars:
			convarItems = append(convarItems, it)
		case CategoryScripts:
			scriptItems = append(scriptItems, it)
		case CategoryKeybinds:
			keybindItems = append(keybindItems, it)
		}
	}

	// 1. Crosshair managed block (preserving cl_crosshair_screen_height last via crosshair.ApplyToCFG,
	//    while preserving the existing crosshair block slot for byte-identical idempotency).
	if len(crosshairItems) > 0 {
		baseParsed := crosshair.ParseCFG(updated)
		ch := baseParsed.Crosshair
		for _, it := range crosshairItems {
			applyCrosshairConvar(&ch, it.Key, it.Value)
		}
		ch.Normalize()
		shareCode := crosshair.Encode(ch)
		nextText, chReport := applyCrosshairPreservingBlockSlot(updated, ch, shareCode)
		updated = nextText
		changes = append(changes, chReport.Changes...)
		appliedCategories = append(appliedCategories, CategoryCrosshair)
	}

	// 2. Viewmodel managed block (preserving viewmodel_presetpos 0 first via viewmodel.WriteToAutoexecText).
	// Apply viewmodel_presetpos first (if selected) so alphabetically sorted snippets (where presetpos
	// trails offset_z) never clobber explicit selected fov/offset values.
	if len(viewmodelItems) > 0 {
		vm := parseViewmodelFromAutoexec(updated)
		for _, it := range viewmodelItems {
			if it.Key == viewmodel.KeyPresetPos {
				applyViewmodelConvar(&vm, it.Key, it.Value)
			}
		}
		for _, it := range viewmodelItems {
			if it.Key != viewmodel.KeyPresetPos {
				applyViewmodelConvar(&vm, it.Key, it.Value)
			}
		}
		vm.Normalize()
		nextText, vmReport := viewmodel.WriteToAutoexecText(updated, vm)
		updated = nextText
		changes = append(changes, vmReport.Changes...)
		appliedCategories = append(appliedCategories, CategoryViewmodel)
	}

	// 3. Managed convars block (sensitivity, radar, other_convars)
	if len(convarItems) > 0 {
		updates := make(map[string]string, len(convarItems))
		hasSens, hasRadar, hasOther := false, false, false
		for _, it := range convarItems {
			updates[it.Key] = it.Value
			switch it.Category {
			case CategorySensitivity:
				hasSens = true
			case CategoryRadar:
				hasRadar = true
			case CategoryOtherConvars:
				hasOther = true
			}
		}
		nextText, cvReport, cvErr := vcfg.ApplyManagedConvarsText(updated, vcfg.ManagedConvarsMutation{
			Updates: updates,
		})
		if cvErr != nil {
			return nil, fmt.Errorf("应用常用参数受管区失败: %w", cvErr)
		}
		updated = nextText
		changes = append(changes, cvReport.Changes...)
		if hasRadar {
			appliedCategories = append(appliedCategories, CategoryRadar)
		}
		if hasSens {
			appliedCategories = append(appliedCategories, CategorySensitivity)
		}
		if hasOther {
			appliedCategories = append(appliedCategories, CategoryOtherConvars)
		}
	}

	// 4. Managed scripts block (placed strictly before managed keybinds)
	if len(scriptItems) > 0 {
		appliedAnyScript := false
		for _, it := range scriptItems {
			if it.Script == nil {
				continue
			}
			// Passing PreviousID == Script.ID enables idempotent upsert when re-importing the same script ID.
			nextText, scReport, scErr := vcfg.ApplyManagedScriptText(updated, gameCFGDir, vcfg.ManagedScriptMutation{
				Script:     *it.Script,
				PreviousID: it.Script.ID,
			})
			if scErr != nil {
				return nil, fmt.Errorf("应用脚本 %q 失败: %w", it.Script.ID, scErr)
			}
			updated = nextText
			if scReport != nil {
				changes = append(changes, scReport.Changes...)
			}
			appliedAnyScript = true
		}
		if appliedAnyScript {
			appliedCategories = append(appliedCategories, CategoryScripts)
		}
	}

	// 5. Managed keybinds block
	if len(keybindItems) > 0 {
		for _, it := range keybindItems {
			mut := vcfg.ManagedKeybindMutation{
				Key: it.Key,
			}
			if it.Kind == ItemKindUnbind {
				mut.Mode = vcfg.ManagedKeybindModeUnbind
			} else {
				mut.Mode = vcfg.ManagedKeybindModeUpsert
				mut.Action = it.Value
				// Warn if user selected a bind calling a script from the same snippet that they unchecked.
				for _, stmt := range vcfg.SplitCFGStatements(it.Value) {
					tokens := vcfg.TokenizeCFGStatement(stmt)
					if len(tokens) > 0 && unselectedScripts[strings.ToLower(strings.TrimSpace(tokens[0]))] {
						warnings = append(warnings, fmt.Sprintf("按键 %s 绑定了未勾选的脚本 %s，如当前 autoexec.cfg 未定义该别名则按键不会生效", it.Key, tokens[0]))
					}
				}
			}
			nextText, kbReport, kbErr := vcfg.ApplyManagedKeybindText(updated, mut)
			if kbErr != nil {
				return nil, fmt.Errorf("应用按键绑定 %q 失败: %w", it.Key, kbErr)
			}
			updated = nextText
			changes = append(changes, kbReport.Changes...)
		}
		appliedCategories = append(appliedCategories, CategoryKeybinds)
	}

	diff, err := backup.GetTextDiff(existingAutoexec, updated)
	if err != nil {
		return nil, fmt.Errorf("计算配置差异预览失败: %w", err)
	}

	return &ApplyTextOutcome{
		Parsed:            parsed,
		BeforeText:        existingAutoexec,
		AfterText:         updated,
		Diff:              diff,
		AppliedItems:      selectedItems,
		AppliedCategories: uniqueOrdered(appliedCategories),
		Changes:           changes,
		Warnings:          uniqueOrdered(warnings),
	}, nil
}

const (
	crosshairBlockStartPrefix = "// ===== 准星设置（由 CS2 配置备份工具生成"
	crosshairBlockEndMarker   = "// ===== 准星设置结束 ====="
)

func findCrosshairBlock(lines []string) (start, end int) {
	start, end = -1, -1
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if start < 0 && strings.HasPrefix(t, crosshairBlockStartPrefix) {
			start = i
			continue
		}
		if start >= 0 && t == crosshairBlockEndMarker {
			end = i
			break
		}
	}
	if start < 0 || end < 0 {
		return -1, -1
	}
	return start, end
}

// applyCrosshairPreservingBlockSlot delegates to crosshair.ApplyToCFG and, if existingText
// already had a crosshair managed block before subsequent lines (such as viewmodel/convars/
// scripts/keybinds blocks), restores the updated crosshair block to its original slot so
// repeated imports remain byte-identical and preserve deterministic block ordering.
func applyCrosshairPreservingBlockSlot(existingText string, ch crosshair.Crosshair, shareCode string) (string, crosshair.WriteReport) {
	origLines, _, _, _ := vcfg.SplitLinesWithMeta(existingText)
	origStart, origEnd := findCrosshairBlock(origLines)

	nextText, report := crosshair.ApplyToCFG(existingText, ch, shareCode)
	if origStart < 0 || origEnd >= len(origLines)-1 {
		return nextText, report
	}

	hadLeadingBlank := origStart > 0 && strings.TrimSpace(origLines[origStart-1]) == ""
	insertIdx := origStart
	if hadLeadingBlank {
		insertIdx = origStart - 1
	}

	nextLines, eol, trailingNewline, bom := vcfg.SplitLinesWithMeta(nextText)
	newStart, newEnd := findCrosshairBlock(nextLines)
	if newStart < 0 || newEnd != len(nextLines)-1 {
		return nextText, report
	}

	block := make([]string, newEnd-newStart+1)
	copy(block, nextLines[newStart:newEnd+1])

	cutEnd := newStart
	if cutEnd > 0 && strings.TrimSpace(nextLines[cutEnd-1]) == "" {
		cutEnd--
	}
	body := nextLines[:cutEnd]
	if insertIdx > len(body) {
		insertIdx = len(body)
	}

	out := make([]string, 0, len(body)+len(block)+1)
	out = append(out, body[:insertIdx]...)
	if hadLeadingBlank && len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
		out = append(out, "")
	}
	out = append(out, block...)
	out = append(out, body[insertIdx:]...)

	return vcfg.JoinLinesWithMeta(out, eol, trailingNewline, bom), report
}

// applyCrosshairConvar overlays a single validated CS2 crosshair convar onto ch.
func applyCrosshairConvar(c *crosshair.Crosshair, key, raw string) bool {
	switch key {
	case "cl_crosshairstyle":
		c.Style = parseIntWithFallback(raw, c.Style)
	case "cl_crosshair_length":
		c.Length = parseIntWithFallback(raw, c.Length)
	case "cl_crosshair_thickness":
		c.Thickness = parseIntWithFallback(raw, c.Thickness)
	case "cl_crosshair_gap":
		c.Gap = parseIntWithFallback(raw, c.Gap)
	case "cl_crosshairdot":
		c.Dot = parseBoolWithFallback(raw, c.Dot)
	case "cl_crosshair_t":
		c.TStyle = parseBoolWithFallback(raw, c.TStyle)
	case "cl_crosshair_recoil":
		c.FollowRecoil = parseBoolWithFallback(raw, c.FollowRecoil)
	case "cl_crosshaircolor_r":
		c.Color.R = parseIntWithFallback(raw, c.Color.R)
	case "cl_crosshaircolor_g":
		c.Color.G = parseIntWithFallback(raw, c.Color.G)
	case "cl_crosshaircolor_b":
		c.Color.B = parseIntWithFallback(raw, c.Color.B)
	case "cl_crosshaircolor_a":
		c.Color.A = parseIntWithFallback(raw, c.Color.A)
	case "cl_crosshair_drawoutline":
		c.OutlineMode = parseIntWithFallback(raw, c.OutlineMode)
	case "cl_crosshairoutline_r":
		c.OutlineColor.R = parseIntWithFallback(raw, c.OutlineColor.R)
	case "cl_crosshairoutline_g":
		c.OutlineColor.G = parseIntWithFallback(raw, c.OutlineColor.G)
	case "cl_crosshairoutline_b":
		c.OutlineColor.B = parseIntWithFallback(raw, c.OutlineColor.B)
	case "cl_crosshairoutline_a":
		c.OutlineColor.A = parseIntWithFallback(raw, c.OutlineColor.A)
	case "cl_crosshair_dynamic_spread_limit":
		c.SpreadLimit = parseIntWithFallback(raw, c.SpreadLimit)
	case "cl_crosshair_dynamic_splitdist":
		c.SplitDist = parseIntWithFallback(raw, c.SplitDist)
	case "cl_crosshair_dynamic_splitalpha_innermod":
		c.InnerAlpha = parseFloatWithFallback(raw, c.InnerAlpha)
	case "cl_crosshair_dynamic_splitalpha_outermod":
		c.OuterAlpha = parseFloatWithFallback(raw, c.OuterAlpha)
	case "cl_crosshair_dynamic_maxdist_splitratio":
		c.SplitRatio = parseFloatWithFallback(raw, c.SplitRatio)
	case "cl_crosshair_screen_height":
		c.ScreenHeight = parseIntWithFallback(raw, c.ScreenHeight)
	case "cl_ironsight_dot_scale":
		c.ScopeDotScale = parseFloatWithFallback(raw, c.ScopeDotScale)
	case "cl_ironsight_usecrosshaircolor":
		c.ScopeDotUseColor = parseBoolWithFallback(raw, c.ScopeDotUseColor)
	default:
		return false
	}
	return true
}

// parseViewmodelFromAutoexec reconstructs the current Viewmodel baseline from autoexec.cfg text.
func parseViewmodelFromAutoexec(text string) viewmodel.Viewmodel {
	vm := viewmodel.Default()
	stmts, _ := vcfg.ParseCFGStatements([]byte(text), vcfg.AutoexecFileName)
	for _, st := range stmts {
		if st.Kind != vcfg.StmtConvar || len(st.Args) == 0 {
			continue
		}
		applyViewmodelConvar(&vm, st.Command, st.Args[0])
	}
	vm.Normalize()
	return vm
}

// applyViewmodelConvar overlays a single CS2 viewmodel convar onto vm, honoring official presetpos side effects.
func applyViewmodelConvar(vm *viewmodel.Viewmodel, key, raw string) bool {
	switch key {
	case viewmodel.KeyFOV:
		if v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			vm.FOV = v
			return true
		}
	case viewmodel.KeyOffsetX:
		if v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			vm.OffsetX = v
			return true
		}
	case viewmodel.KeyOffsetY:
		if v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			vm.OffsetY = v
			return true
		}
	case viewmodel.KeyOffsetZ:
		if v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
			vm.OffsetZ = v
			return true
		}
	case viewmodel.KeyPresetPos:
		v := parseIntWithFallback(raw, vm.PresetPos)
		vm.PresetPos = v
		if preset, isOfficial := viewmodel.OfficialPreset(v); isOfficial {
			vm.FOV = preset.FOV
			vm.OffsetX = preset.OffsetX
			vm.OffsetY = preset.OffsetY
			vm.OffsetZ = preset.OffsetZ
		}
		return true
	case viewmodel.KeyLeftHanded:
		vm.LeftHanded = parseBoolWithFallback(raw, vm.LeftHanded)
		return true
	}
	return false
}

func parseIntWithFallback(raw string, fallback int) int {
	s := strings.TrimSpace(raw)
	if v, err := strconv.Atoi(s); err == nil {
		return v
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil && !math.IsNaN(f) && !math.IsInf(f, 0) {
		return int(math.Round(f))
	}
	return fallback
}

func parseFloatWithFallback(raw string, fallback float64) float64 {
	if v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
		return v
	}
	return fallback
}

func parseBoolWithFallback(raw string, fallback bool) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	}
	return fallback
}

// ReadExternalCFGFile reads an external .cfg file safely, capping size at MaxExternalCFGBytes (1 MB),
// rejecting binary files containing NUL bytes, and stripping any leading UTF-8 BOM.
func ReadExternalCFGFile(filePath string) (*FileLoadResult, error) {
	cleanPath := strings.TrimSpace(filePath)
	if cleanPath == "" {
		return &FileLoadResult{Cancelled: true}, nil
	}

	fi, err := os.Stat(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}
	if fi.IsDir() {
		return nil, fmt.Errorf("所选路径是文件夹而非配置文件: %s", cleanPath)
	}
	if fi.Size() > MaxExternalCFGBytes {
		return nil, fmt.Errorf("配置文件体积超过 1 MB 上限（当前 %.2f MB），无法导入", float64(fi.Size())/(1024*1024))
	}

	f, err := os.Open(cleanPath)
	if err != nil {
		return nil, fmt.Errorf("打开配置文件失败: %w", err)
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, MaxExternalCFGBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取配置文件内容失败: %w", err)
	}
	if len(data) > MaxExternalCFGBytes {
		return nil, fmt.Errorf("配置文件体积超过 1 MB 上限，无法导入")
	}

	sniffLen := len(data)
	if sniffLen > 8192 {
		sniffLen = 8192
	}
	if bytes.IndexByte(data[:sniffLen], 0) >= 0 {
		return nil, fmt.Errorf("文件包含二进制数据，不是有效的 CS2 文本配置文件")
	}

	hasBOM := vcfg.HasUTF8BOM(data)
	stripped := vcfg.StripUTF8BOM(data)

	return &FileLoadResult{
		Cancelled: false,
		FilePath:  cleanPath,
		FileName:  filepath.Base(cleanPath),
		Content:   string(stripped),
		SizeBytes: len(stripped),
		HasBOM:    hasBOM,
	}, nil
}

// ApplyToAutoexecFile reads <gameCFGDir>/autoexec.cfg, applies selected safe items into existing
// managed blocks, and atomically writes ONLY autoexec.cfg with automatic .bak backup.
// Never touches any .vcfg or cs2_video.txt file.
func ApplyToAutoexecFile(gameCFGDir string, req ApplyRequest) (*ApplyResult, error) {
	resolvedDir := vcfg.ResolveGameCFGDir(gameCFGDir)
	if resolvedDir == "" {
		return nil, fmt.Errorf("未定位到 CS2 配置目录（game/csgo/cfg），请先在路径设置中指定 Steam 或 CS2 目录")
	}

	autoexecPath := filepath.Join(resolvedDir, vcfg.AutoexecFileName)
	existingBytes, err := os.ReadFile(autoexecPath)
	existed := true
	if err != nil {
		if os.IsNotExist(err) {
			existed = false
			existingBytes = nil
		} else {
			return nil, fmt.Errorf("读取 autoexec.cfg 失败: %w", err)
		}
	}

	outcome, err := ApplyToAutoexecText(string(existingBytes), resolvedDir, req)
	if err != nil {
		return nil, err
	}

	if len(outcome.AppliedItems) == 0 {
		return nil, fmt.Errorf("未选择任何可导入的安全配置项")
	}

	var writeRes atomicfile.Result
	if !existed || outcome.BeforeText != outcome.AfterText {
		writeRes, err = atomicfile.Write(autoexecPath, []byte(outcome.AfterText), atomicfile.Options{Backup: true})
		if err != nil {
			return nil, fmt.Errorf("写入 autoexec.cfg 失败: %w", err)
		}
	}

	skippedCount := len(outcome.Parsed.Items) - len(outcome.AppliedItems)
	if skippedCount < 0 {
		skippedCount = 0
	}

	return &ApplyResult{
		AutoexecPath:      autoexecPath,
		BackupPath:        writeRes.BackupPath,
		Created:           !existed || writeRes.Created,
		AppliedCount:      len(outcome.AppliedItems),
		SkippedCount:      skippedCount,
		StrippedCount:     len(outcome.Parsed.StrippedItems),
		AppliedCategories: outcome.AppliedCategories,
		AppliedItems:      outcome.AppliedItems,
		Diff:              outcome.Diff,
		Changes:           outcome.Changes,
		Warnings:          outcome.Warnings,
	}, nil
}
