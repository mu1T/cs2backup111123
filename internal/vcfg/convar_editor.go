package vcfg

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
)

// Managed overview convars block markers placed in game/csgo/cfg/autoexec.cfg.
// Independent from crosshair, viewmodel, keybinds, and custom scripts blocks.
const (
	ManagedConvarsStartMarker = "// ===== 常用参数设置（由 CS2 配置备份工具生成）====="
	ManagedConvarsEndMarker   = "// ===== 常用参数设置结束 ====="
)

// ErrMalformedManagedConvarsBlock is returned when autoexec.cfg has broken or duplicated
// managed overview parameter markers so we never overwrite or truncate user content.
var ErrMalformedManagedConvarsBlock = errors.New("autoexec.cfg 里的工具参数设置起止注释不完整或重复了，请先打开文件修好再保存")

// ManagedConvarEntry represents one parameter managed inside our autoexec.cfg block.
type ManagedConvarEntry struct {
	Name  string `json:"name"`
	Value string `json:"value"`
	Line  int    `json:"line"`
}

// ManagedConvarsState describes the current state of the global autoexec.cfg managed overview parameter block.
type ManagedConvarsState struct {
	AutoexecPath            string               `json:"autoexec_path"`
	AutoexecExists          bool                 `json:"autoexec_exists"`
	HasManagedBlock         bool                 `json:"has_managed_block"`
	MalformedBlock          bool                 `json:"malformed_block"`
	AutoexecInLaunchOptions bool                 `json:"autoexec_in_launch_options"`
	Entries                 []ManagedConvarEntry `json:"entries"`
}

// ManagedConvarsMutation specifies a batch upsert/remove mutation on the managed overview parameters block.
type ManagedConvarsMutation struct {
	Updates    map[string]string `json:"updates"`
	RemoveKeys []string          `json:"remove_keys"`
}

// ManagedConvarsWriteReport summarizes an atomic save or clear of the managed overview parameters block.
type ManagedConvarsWriteReport struct {
	AutoexecPath string               `json:"autoexec_path"`
	BackupPath   string               `json:"backup_path,omitempty"`
	Created      bool                 `json:"created"`
	EntryCount   int                  `json:"entry_count"`
	RemovedBlock bool                 `json:"removed_block"`
	Entries      []ManagedConvarEntry `json:"entries"`
	Changes      []logger.LogChange   `json:"changes"`
}

type managedConvarKind int

const (
	convarKindFloat managedConvarKind = iota
	convarKindInt
	convarKindBool
	convarKindEnum
)

type managedConvarRule struct {
	kind     managedConvarKind
	min      float64
	max      float64
	decimals int
	enumVals []string
}

// canonicalManagedConvarOrder keeps emitted lines in deterministic section order matching ConfigOverviewTab.
// Hardware-bound `sound_device_override` is intentionally excluded to preserve cross-machine portability.
var canonicalManagedConvarOrder = []string{
	// Mouse & Sensitivity
	"sensitivity",
	"zoom_sensitivity_ratio",
	"m_yaw",
	"sensitivity_y_scale",
	// Radar & HUD
	"cl_hud_radar_scale",
	"cl_radar_scale",
	"cl_radar_always_centered",
	"cl_radar_rotate",
	"cl_radar_icon_scale_min",
	"hud_scaling",
	"cl_hud_color",
	"safezonex",
	"safezoney",
	// Network & Telemetry
	"cl_predict_body_shot_fx",
	"cl_predict_head_shot_fx",
	"cl_predict_kill_ragdolls",
	"cl_net_buffer_ticks",
	"cl_hud_telemetry_frametime_show",
	"cl_hud_telemetry_ping_show",
	"cl_hud_telemetry_net_misdelivery_show",
	"cl_hud_telemetry_net_detailed",
	"rate",
	"mm_dedicated_search_maxping",
	// Audio & Visuals
	"volume",
	"snd_voipvolume",
	"snd_headphone_eq",
	"snd_spatialize_lerp",
	"snd_steamaudio_enable_perspective_correction",
	"snd_mvp_volume",
	"r_fullscreen_gamma",
	"fps_max",
	"cl_spec_flashbang_opacity",
}

var managedConvarRules = map[string]managedConvarRule{
	// Mouse & Sensitivity
	"sensitivity":            {kind: convarKindFloat, min: 0.01, max: 100, decimals: 4},
	"zoom_sensitivity_ratio": {kind: convarKindFloat, min: 0.01, max: 10, decimals: 4},
	"m_yaw":                  {kind: convarKindFloat, min: 0.0001, max: 1, decimals: 5},
	"sensitivity_y_scale":    {kind: convarKindFloat, min: 0.1, max: 10, decimals: 4},
	// Radar & HUD
	"cl_hud_radar_scale":       {kind: convarKindFloat, min: 0.8, max: 1.3, decimals: 2},
	"cl_radar_scale":           {kind: convarKindFloat, min: 0.25, max: 1.0, decimals: 2},
	"cl_radar_always_centered": {kind: convarKindBool},
	"cl_radar_rotate":          {kind: convarKindBool},
	"cl_radar_icon_scale_min":  {kind: convarKindFloat, min: 0.4, max: 1.25, decimals: 2},
	"hud_scaling":              {kind: convarKindFloat, min: 0.5, max: 1.1, decimals: 2},
	"cl_hud_color":             {kind: convarKindEnum, enumVals: []string{"0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}},
	"safezonex":                {kind: convarKindFloat, min: 0.5, max: 1.0, decimals: 2},
	"safezoney":                {kind: convarKindFloat, min: 0.5, max: 1.0, decimals: 2},
	// Network & Telemetry
	"cl_predict_body_shot_fx":               {kind: convarKindBool},
	"cl_predict_head_shot_fx":               {kind: convarKindBool},
	"cl_predict_kill_ragdolls":              {kind: convarKindBool},
	"cl_net_buffer_ticks":                   {kind: convarKindEnum, enumVals: []string{"0", "1", "2"}},
	"cl_hud_telemetry_frametime_show":       {kind: convarKindEnum, enumVals: []string{"0", "1", "2"}},
	"cl_hud_telemetry_ping_show":            {kind: convarKindEnum, enumVals: []string{"0", "1", "2"}},
	"cl_hud_telemetry_net_misdelivery_show": {kind: convarKindEnum, enumVals: []string{"0", "1", "2"}},
	"cl_hud_telemetry_net_detailed":         {kind: convarKindBool},
	"rate":                                  {kind: convarKindInt, min: 98304, max: 1000000},
	"mm_dedicated_search_maxping":           {kind: convarKindInt, min: 25, max: 350},
	// Audio & Visuals
	"volume":                                       {kind: convarKindFloat, min: 0, max: 1, decimals: 2},
	"snd_voipvolume":                               {kind: convarKindFloat, min: 0, max: 2, decimals: 2},
	"snd_headphone_eq":                             {kind: convarKindEnum, enumVals: []string{"0", "1", "2"}},
	"snd_spatialize_lerp":                          {kind: convarKindFloat, min: 0, max: 1, decimals: 2},
	"snd_steamaudio_enable_perspective_correction": {kind: convarKindBool},
	"snd_mvp_volume":                               {kind: convarKindFloat, min: 0, max: 1, decimals: 2},
	"r_fullscreen_gamma":                           {kind: convarKindFloat, min: 1.0, max: 4.0, decimals: 2},
	"fps_max":                                      {kind: convarKindInt, min: 0, max: 1000},
	"cl_spec_flashbang_opacity":                    {kind: convarKindFloat, min: 0, max: 1, decimals: 2},
}

var managedConvarOrderIndex = func() map[string]int {
	m := make(map[string]int, len(canonicalManagedConvarOrder))
	for i, name := range canonicalManagedConvarOrder {
		m[name] = i
	}
	return m
}()

// ValidateManagedConvar validates and normalizes an editable overview ConVar key/value pair.
func ValidateManagedConvar(rawKey, rawValue string) (string, string, error) {
	key := strings.ToLower(strings.TrimSpace(rawKey))
	rule, ok := managedConvarRules[key]
	if !ok {
		return "", "", fmt.Errorf("参数 %q 不支持写入常用参数受管区", rawKey)
	}

	val := strings.TrimSpace(rawValue)
	if val == "" {
		return "", "", fmt.Errorf("参数 %s 的取值不能为空", key)
	}
	if strings.ContainsAny(val, "\r\n;\"'") || strings.Contains(val, "//") {
		return "", "", fmt.Errorf("参数 %s 的取值包含非法字符", key)
	}

	switch rule.kind {
	case convarKindBool:
		switch strings.ToLower(val) {
		case "1", "true":
			return key, "1", nil
		case "0", "false":
			return key, "0", nil
		default:
			return "", "", fmt.Errorf("参数 %s 仅支持 0 或 1（当前: %q）", key, rawValue)
		}
	case convarKindEnum:
		for _, allowed := range rule.enumVals {
			if val == allowed {
				return key, allowed, nil
			}
		}
		return "", "", fmt.Errorf("参数 %s 取值不在支持范围内（当前: %q）", key, rawValue)
	case convarKindInt:
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", "", fmt.Errorf("参数 %s 需要填写数字（当前: %q）", key, rawValue)
		}
		rounded := math.Round(f)
		if rounded < rule.min || rounded > rule.max {
			return "", "", fmt.Errorf("参数 %s 超出允许范围 [%.0f, %.0f]", key, rule.min, rule.max)
		}
		return key, strconv.FormatInt(int64(rounded), 10), nil
	case convarKindFloat:
		f, err := strconv.ParseFloat(val, 64)
		if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
			return "", "", fmt.Errorf("参数 %s 需要填写数字（当前: %q）", key, rawValue)
		}
		if f < rule.min-1e-9 || f > rule.max+1e-9 {
			return "", "", fmt.Errorf("参数 %s 超出允许范围 [%g, %g]", key, rule.min, rule.max)
		}
		formatted := strconv.FormatFloat(f, 'f', rule.decimals, 64)
		formatted = strings.TrimRight(formatted, "0")
		formatted = strings.TrimRight(formatted, ".")
		if formatted == "" || formatted == "-0" {
			formatted = "0"
		}
		return key, formatted, nil
	default:
		return "", "", fmt.Errorf("未知的参数校验类型: %s", key)
	}
}

func findManagedConvarsBlock(lines []string) (start int, end int, malformed bool) {
	start = -1
	end = -1
	for i, line := range lines {
		t := strings.TrimSpace(line)
		if t == ManagedConvarsStartMarker {
			if start != -1 {
				return -1, -1, true
			}
			start = i
		} else if t == ManagedConvarsEndMarker {
			if end != -1 {
				return -1, -1, true
			}
			end = i
		}
	}
	if (start == -1) != (end == -1) {
		return -1, -1, true
	}
	if start != -1 && end <= start {
		return -1, -1, true
	}
	return start, end, false
}

func parseManagedConvarsEntries(lines []string, start, end int) []ManagedConvarEntry {
	if start < 0 || end <= start {
		return []ManagedConvarEntry{}
	}
	byKey := make(map[string]ManagedConvarEntry)
	for i := start + 1; i < end; i++ {
		stmts, _ := ParseCFGStatements([]byte(lines[i]), AutoexecFileName)
		for _, st := range stmts {
			if st.Kind != StmtConvar || len(st.Args) < 1 {
				continue
			}
			k := strings.ToLower(strings.TrimSpace(st.Command))
			if _, allowed := managedConvarRules[k]; !allowed {
				continue
			}
			byKey[k] = ManagedConvarEntry{
				Name:  k,
				Value: strings.TrimSpace(st.Args[0]),
				Line:  i + 1,
			}
		}
	}
	return sortManagedConvarEntries(byKey)
}

func trimTrailingEmptyLines(lines []string) []string {
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	out := make([]string, end)
	copy(out, lines[:end])
	return out
}

func sortManagedConvarEntries(byKey map[string]ManagedConvarEntry) []ManagedConvarEntry {
	out := make([]ManagedConvarEntry, 0, len(byKey))
	for _, e := range byKey {
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		oi, okI := managedConvarOrderIndex[out[i].Name]
		oj, okJ := managedConvarOrderIndex[out[j].Name]
		if okI && okJ && oi != oj {
			return oi < oj
		}
		return out[i].Name < out[j].Name
	})
	return out
}

// InspectManagedConvars reads game/csgo/cfg/autoexec.cfg without modifying disk and returns
// the managed overview parameters block state.
func InspectManagedConvars(gameCFGDir, launchOptions string) (*ManagedConvarsState, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	launch := ParseLaunchOptions(launchOptions)

	state := &ManagedConvarsState{
		AutoexecInLaunchOptions: launch.HasAutoexec,
		Entries:                 []ManagedConvarEntry{},
	}
	if resolvedDir == "" {
		return state, nil
	}

	autoexecPath := filepath.Join(resolvedDir, AutoexecFileName)
	state.AutoexecPath = autoexecPath

	data, err := os.ReadFile(autoexecPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return state, nil
		}
		return nil, fmt.Errorf("读取 autoexec.cfg 失败: %w", err)
	}

	state.AutoexecExists = true
	lines, _, _, _ := SplitLinesWithMeta(string(data))
	start, end, malformed := findManagedConvarsBlock(lines)
	state.MalformedBlock = malformed
	if !malformed && start >= 0 && end > start {
		state.HasManagedBlock = true
		state.Entries = parseManagedConvarsEntries(lines, start, end)
	}
	return state, nil
}

// ApplyManagedConvarsText applies a batch upsert/remove mutation to an autoexec.cfg text buffer in memory,
// keeping all non-managed lines, EOL style, trailing newline, and BOM intact.
func ApplyManagedConvarsText(existing string, req ManagedConvarsMutation) (string, ManagedConvarsWriteReport, error) {
	report := ManagedConvarsWriteReport{
		Entries: []ManagedConvarEntry{},
		Changes: []logger.LogChange{},
	}

	lines, eol, trailingNewline, bom := SplitLinesWithMeta(existing)
	if existing == "" {
		trailingNewline = true
	}

	start, end, malformed := findManagedConvarsBlock(lines)
	if malformed {
		return "", report, ErrMalformedManagedConvarsBlock
	}

	current := make(map[string]ManagedConvarEntry)
	if start >= 0 && end > start {
		for _, e := range parseManagedConvarsEntries(lines, start, end) {
			current[e.Name] = e
		}
	}

	// Validate removals first
	removeSet := make(map[string]bool, len(req.RemoveKeys))
	for _, rawKey := range req.RemoveKeys {
		k := strings.ToLower(strings.TrimSpace(rawKey))
		if k == "" {
			continue
		}
		if _, ok := managedConvarRules[k]; !ok {
			return "", report, fmt.Errorf("参数 %q 不支持从常用参数受管区移出", rawKey)
		}
		removeSet[k] = true
	}

	// Validate updates
	normalizedUpdates := make(map[string]string, len(req.Updates))
	for rawKey, rawVal := range req.Updates {
		k, v, err := ValidateManagedConvar(rawKey, rawVal)
		if err != nil {
			return "", report, err
		}
		normalizedUpdates[k] = v
		delete(removeSet, k) // explicit update wins over simultaneous remove
	}

	next := make(map[string]ManagedConvarEntry, len(current)+len(normalizedUpdates))
	for k, e := range current {
		next[k] = e
	}

	// Apply removals & record changes
	removedKeys := make([]string, 0, len(removeSet))
	for k := range removeSet {
		removedKeys = append(removedKeys, k)
	}
	sort.Strings(removedKeys)
	for _, k := range removedKeys {
		if prev, existed := next[k]; existed {
			delete(next, k)
			report.Changes = append(report.Changes, logger.LogChange{
				Kind:     "cvar",
				Action:   "remove",
				Key:      k,
				OldValue: prev.Value,
			})
		}
	}

	// Apply upserts & record changes in deterministic order
	updatedKeys := make([]string, 0, len(normalizedUpdates))
	for k := range normalizedUpdates {
		updatedKeys = append(updatedKeys, k)
	}
	sort.Slice(updatedKeys, func(i, j int) bool {
		return managedConvarOrderIndex[updatedKeys[i]] < managedConvarOrderIndex[updatedKeys[j]]
	})
	for _, k := range updatedKeys {
		v := normalizedUpdates[k]
		if prev, existed := next[k]; existed {
			if prev.Value != v {
				next[k] = ManagedConvarEntry{Name: k, Value: v}
				report.Changes = append(report.Changes, logger.LogChange{
					Kind:     "cvar",
					Action:   "replace",
					Key:      k,
					OldValue: prev.Value,
					NewValue: v,
				})
			}
		} else {
			next[k] = ManagedConvarEntry{Name: k, Value: v}
			report.Changes = append(report.Changes, logger.LogChange{
				Kind:     "cvar",
				Action:   "add",
				Key:      k,
				NewValue: v,
			})
		}
	}

	sortedEntries := sortManagedConvarEntries(next)
	if len(sortedEntries) == 0 {
		// If block becomes empty, remove markers cleanly.
		if start >= 0 && end > start {
			newLines := stripBlockRange(lines, start, end)
			report.RemovedBlock = true
			report.EntryCount = 0
			report.Entries = []ManagedConvarEntry{}
			return JoinLinesWithMeta(newLines, eol, trailingNewline, bom), report, nil
		}
		return existing, report, nil
	}

	blockLines := make([]string, 0, len(sortedEntries)+2)
	blockLines = append(blockLines, ManagedConvarsStartMarker)
	for _, e := range sortedEntries {
		blockLines = append(blockLines, fmt.Sprintf("%s %s", e.Name, e.Value))
	}
	blockLines = append(blockLines, ManagedConvarsEndMarker)

	var outLines []string
	blockStartLineIdx := 0
	if start >= 0 && end > start {
		blockStartLineIdx = start
		outLines = make([]string, 0, len(lines)-(end-start+1)+len(blockLines))
		outLines = append(outLines, lines[:start]...)
		outLines = append(outLines, blockLines...)
		outLines = append(outLines, lines[end+1:]...)
	} else {
		trimmed := trimTrailingEmptyLines(lines)
		outLines = make([]string, 0, len(trimmed)+1+len(blockLines))
		if len(trimmed) > 0 {
			outLines = append(outLines, trimmed...)
			outLines = append(outLines, "")
		}
		blockStartLineIdx = len(outLines)
		outLines = append(outLines, blockLines...)
	}

	for i := range sortedEntries {
		sortedEntries[i].Line = blockStartLineIdx + 2 + i
	}
	report.EntryCount = len(sortedEntries)
	report.Entries = sortedEntries
	return JoinLinesWithMeta(outLines, eol, trailingNewline, bom), report, nil
}

// ClearManagedConvarsText removes the managed overview parameters block cleanly from autoexec.cfg text.
func ClearManagedConvarsText(existing string) (string, ManagedConvarsWriteReport, error) {
	report := ManagedConvarsWriteReport{
		Entries: []ManagedConvarEntry{},
		Changes: []logger.LogChange{},
	}

	lines, eol, trailingNewline, bom := SplitLinesWithMeta(existing)
	start, end, malformed := findManagedConvarsBlock(lines)
	if malformed {
		return "", report, ErrMalformedManagedConvarsBlock
	}
	if start < 0 || end <= start {
		return existing, report, nil
	}

	prevEntries := parseManagedConvarsEntries(lines, start, end)
	for _, e := range prevEntries {
		report.Changes = append(report.Changes, logger.LogChange{
			Kind:     "cvar",
			Action:   "remove",
			Key:      e.Name,
			OldValue: e.Value,
		})
	}

	newLines := stripBlockRange(lines, start, end)
	report.RemovedBlock = true
	return JoinLinesWithMeta(newLines, eol, trailingNewline, bom), report, nil
}

// SaveManagedConvarsFile atomically persists batch overview ConVar edits into game/csgo/cfg/autoexec.cfg.
func SaveManagedConvarsFile(gameCFGDir string, req ManagedConvarsMutation) (*ManagedConvarsWriteReport, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	if resolvedDir == "" {
		return nil, errors.New("未找到 CS2 配置目录（game/csgo/cfg），请先在路径设置中指定 Steam 或 CS2 目录")
	}
	if err := os.MkdirAll(resolvedDir, 0755); err != nil {
		return nil, fmt.Errorf("创建 CS2 配置目录失败: %w", err)
	}

	autoexecPath := filepath.Join(resolvedDir, AutoexecFileName)
	original, err := os.ReadFile(autoexecPath)
	created := false
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			created = true
			original = nil
		} else {
			return nil, fmt.Errorf("读取 autoexec.cfg 失败: %w", err)
		}
	}

	updated, report, err := ApplyManagedConvarsText(string(original), req)
	if err != nil {
		return nil, err
	}
	report.AutoexecPath = autoexecPath
	report.Created = created && (len(report.Entries) > 0)

	// No-op when nothing changed and file already matches
	if !created && updated == string(original) {
		return &report, nil
	}
	if created && len(report.Entries) == 0 {
		return &report, nil
	}

	res, err := atomicfile.Write(autoexecPath, []byte(updated), atomicfile.Options{Backup: !created})
	if err != nil {
		return nil, err
	}
	report.BackupPath = res.BackupPath
	return &report, nil
}

// ClearManagedConvarsFile atomically removes the managed overview parameters block from autoexec.cfg.
func ClearManagedConvarsFile(gameCFGDir string) (*ManagedConvarsWriteReport, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	if resolvedDir == "" {
		return nil, errors.New("未找到 CS2 配置目录（game/csgo/cfg），请先在路径设置中指定 Steam 或 CS2 目录")
	}

	autoexecPath := filepath.Join(resolvedDir, AutoexecFileName)
	original, err := os.ReadFile(autoexecPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ManagedConvarsWriteReport{
				AutoexecPath: autoexecPath,
				Entries:      []ManagedConvarEntry{},
				Changes:      []logger.LogChange{},
			}, nil
		}
		return nil, fmt.Errorf("读取 autoexec.cfg 失败: %w", err)
	}

	updated, report, err := ClearManagedConvarsText(string(original))
	if err != nil {
		return nil, err
	}
	report.AutoexecPath = autoexecPath
	if !report.RemovedBlock {
		return &report, nil
	}

	res, err := atomicfile.Write(autoexecPath, []byte(updated), atomicfile.Options{Backup: true})
	if err != nil {
		return nil, err
	}
	report.BackupPath = res.BackupPath
	return &report, nil
}
