package vcfg

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
)

// Managed bind block markers placed at the end of game/csgo/cfg/autoexec.cfg.
// Independent from crosshair and viewmodel managed blocks.
const (
	ManagedKeybindsStartMarker = "// ===== 按键绑定设置（由 CS2 配置备份工具生成）====="
	ManagedKeybindsEndMarker   = "// ===== 按键绑定设置结束 ====="
)

// ManagedKeybindMutation modes.
const (
	ManagedKeybindModeUpsert = "upsert"
	ManagedKeybindModeUnbind = "unbind"
	ManagedKeybindModeRemove = "remove"
)

// HandwrittenBindConflict positions relative to the managed bind block.
const (
	ConflictPosBeforeBlock = "before_block"
	ConflictPosAfterBlock  = "after_block"
	ConflictPosOutside     = "outside_block"
	ConflictPosIncludedCFG = "included_cfg"
	ConflictPosLaunchExec  = "launch_exec"
)

// ErrMalformedManagedBindBlock is returned when autoexec.cfg contains broken or unbalanced
// managed bind block markers so we never overwrite or truncate user content.
var ErrMalformedManagedBindBlock = errors.New("autoexec.cfg 里的工具改键起止注释不完整或重复了，请先打开文件修好再保存")

// ManagedKeybindEntry represents one bind/unbind statement managed inside our autoexec.cfg block.
type ManagedKeybindEntry struct {
	Key       string `json:"key"`
	RawKey    string `json:"raw_key"`
	Action    string `json:"action"`
	IsUnbound bool   `json:"is_unbound"`
	Line      int    `json:"line"`
}

// HandwrittenBindConflict describes a handwritten bind/bindtoggle/unbind/unbindall statement
// outside our managed bind block in autoexec.cfg, an exec'd sub-CFG, or a launch +exec CFG.
type HandwrittenBindConflict struct {
	Key        string `json:"key"`
	RawKey     string `json:"raw_key"`
	Kind       string `json:"kind"`
	Action     string `json:"action"`
	SourceFile string `json:"source_file"`
	Line       int    `json:"line"`
	Raw        string `json:"raw"`
	Position   string `json:"position"`
	Overrides  bool   `json:"overrides"`
}

// ManagedKeybindsState describes the current state of the global autoexec.cfg managed bind block,
// launch-option +exec status, and handwritten bind conflict diagnostics.
type ManagedKeybindsState struct {
	AutoexecPath            string                    `json:"autoexec_path"`
	AutoexecExists          bool                      `json:"autoexec_exists"`
	HasManagedBlock         bool                      `json:"has_managed_block"`
	MalformedBlock          bool                      `json:"malformed_block"`
	AutoexecInLaunchOptions bool                      `json:"autoexec_in_launch_options"`
	Entries                 []ManagedKeybindEntry     `json:"entries"`
	Conflicts               []HandwrittenBindConflict `json:"conflicts"`
	HandwrittenBinds        []HandwrittenBindConflict `json:"handwritten_binds"`
}

// ManagedKeybindMutation specifies a single safe mutation on the autoexec.cfg managed bind block.
type ManagedKeybindMutation struct {
	Mode              string `json:"mode"`
	Key               string `json:"key"`
	Action            string `json:"action"`
	PreviousKey       string `json:"previous_key"`
	UnbindPreviousKey bool   `json:"unbind_previous_key"`
}

// ManagedKeybindWriteReport summarizes a single atomic save or clear of the managed bind block.
type ManagedKeybindWriteReport struct {
	AutoexecPath string                    `json:"autoexec_path"`
	BackupPath   string                    `json:"backup_path,omitempty"`
	Created      bool                      `json:"created"`
	EntryCount   int                       `json:"entry_count"`
	RemovedBlock bool                      `json:"removed_block"`
	Entries      []ManagedKeybindEntry     `json:"entries"`
	Conflicts    []HandwrittenBindConflict `json:"conflicts"`
	Changes      []logger.LogChange        `json:"changes"`
}

// ValidateBindKey validates a CS2 key token before emitting it into a managed autoexec.cfg block.
func ValidateBindKey(rawKey string) (string, error) {
	key := strings.TrimSpace(rawKey)
	if key == "" {
		return "", errors.New("按键名称不能为空")
	}
	if strings.Contains(key, "//") {
		return "", errors.New("按键名称不能包含注释符 //")
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f || r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == '"' || r == ';' {
			return "", fmt.Errorf("按键名称包含非法字符: %q", key)
		}
	}
	return key, nil
}

// ValidateBindAction validates a CS2 bind action string before emitting it into a managed autoexec.cfg block.
func ValidateBindAction(rawAction string) (string, error) {
	action := strings.TrimSpace(rawAction)
	if action == "" {
		return "", errors.New("请填写要绑定的指令")
	}
	for _, r := range action {
		if r < 0x20 || r == 0x7f || r == '\r' || r == '\n' || r == '"' {
			return "", errors.New("绑定指令里不能有双引号或换行")
		}
	}
	return action, nil
}

// InspectManagedKeybinds reads game/csgo/cfg/autoexec.cfg, any exec'd sub-CFGs inside Game CFG,
// and any launch-option `+exec <other>.cfg` files without modifying disk, returning the managed
// bind block state and handwritten conflict diagnostics.
func InspectManagedKeybinds(gameCFGDir, launchOptions string) (*ManagedKeybindsState, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	launch := ParseLaunchOptions(launchOptions)

	state := &ManagedKeybindsState{
		AutoexecInLaunchOptions: launch.HasAutoexec,
		Entries:                 []ManagedKeybindEntry{},
		Conflicts:               []HandwrittenBindConflict{},
		HandwrittenBinds:        []HandwrittenBindConflict{},
	}
	if resolvedDir == "" {
		return state, nil
	}

	autoexecPath := filepath.Join(resolvedDir, AutoexecFileName)
	state.AutoexecPath = autoexecPath

	data, err := os.ReadFile(autoexecPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("读取 autoexec.cfg 失败: %w", err)
	}

	var parsed parsedAutoexecManaged
	if err == nil {
		state.AutoexecExists = true
		parsed = parseAutoexecManagedState(string(data), resolvedDir)
		state.HasManagedBlock = parsed.hasBlock
		state.MalformedBlock = parsed.malformed
		state.Entries = parsed.entries
		state.HandwrittenBinds = parsed.handwritten
	}

	// Also scan non-autoexec Steam launch `+exec <file>` targets, which CS2 executes AFTER
	// autoexec.cfg and can therefore override our managed bind block.
	if len(launch.Execs) > 0 {
		var realCFGDir string
		var realChecked bool
		visited := make(map[string]bool)
		if absAuto, absErr := filepath.Abs(autoexecPath); absErr == nil {
			visited[strings.ToLower(filepath.Clean(absAuto))] = true
		}
		for _, le := range launch.Execs {
			if isAutoexecTarget(le.Target) {
				continue
			}
			scanIncludedCFGForBinds(
				resolvedDir,
				&realCFGDir,
				&realChecked,
				le.Target,
				ConflictPosLaunchExec,
				true,
				1,
				visited,
				&state.HandwrittenBinds,
			)
		}
	}

	state.Conflicts = filterActiveConflicts(state.Entries, state.HandwrittenBinds, state.HasManagedBlock)
	return state, nil
}

// ApplyManagedKeybindText applies a single mutation to an autoexec.cfg text buffer in memory,
// keeping all non-managed lines, EOL style, trailing newline, and BOM intact.
func ApplyManagedKeybindText(existing string, req ManagedKeybindMutation) (string, ManagedKeybindWriteReport, error) {
	report := ManagedKeybindWriteReport{
		Entries:   []ManagedKeybindEntry{},
		Conflicts: []HandwrittenBindConflict{},
		Changes:   []logger.LogChange{},
	}

	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = ManagedKeybindModeUpsert
	}
	if mode != ManagedKeybindModeUpsert && mode != ManagedKeybindModeUnbind && mode != ManagedKeybindModeRemove {
		return "", report, fmt.Errorf("不支持的改键操作模式: %s", req.Mode)
	}

	rawKey, err := ValidateBindKey(req.Key)
	if err != nil {
		return "", report, err
	}
	normKey := NormalizeBindKey(rawKey)

	var cleanAction string
	if mode == ManagedKeybindModeUpsert {
		trimmedAct := strings.TrimSpace(req.Action)
		if trimmedAct == UnboundSentinel {
			mode = ManagedKeybindModeUnbind
		} else {
			cleanAction, err = ValidateBindAction(trimmedAct)
			if err != nil {
				return "", report, err
			}
		}
	}

	var prevRawKey string
	if strings.TrimSpace(req.PreviousKey) != "" {
		prevRawKey, err = ValidateBindKey(req.PreviousKey)
		if err != nil {
			return "", report, fmt.Errorf("原按键名称无效: %w", err)
		}
	}

	lines, eol, trailingNewline, bom := SplitLinesWithMeta(existing)
	if existing == "" {
		trailingNewline = true
	}

	start, end, malformed := findManagedKeybindsBlock(lines)
	if malformed {
		return "", report, ErrMalformedManagedBindBlock
	}

	entries := make([]ManagedKeybindEntry, 0)
	if start >= 0 && end > start {
		entries = parseManagedEntries(lines[start+1:end], start+2)
	}

	beforeByKey := make(map[string]ManagedKeybindEntry, len(entries))
	for _, e := range entries {
		beforeByKey[CanonicalBindKey(e.Key)] = e
	}

	// Handle rebind from a physically different previous key.
	if mode == ManagedKeybindModeUpsert && prevRawKey != "" && !BindKeysEquivalent(prevRawKey, rawKey) {
		if req.UnbindPreviousKey {
			entries = upsertManagedEntry(entries, ManagedKeybindEntry{
				Key:       NormalizeBindKey(prevRawKey),
				RawKey:    prevRawKey,
				Action:    UnboundSentinel,
				IsUnbound: true,
			})
		} else {
			// If previous key had an entry inside our managed block, remove it when moved to a new key.
			entries = removeManagedEntry(entries, prevRawKey)
		}
	}

	switch mode {
	case ManagedKeybindModeUpsert:
		entries = upsertManagedEntry(entries, ManagedKeybindEntry{
			Key:       normKey,
			RawKey:    rawKey,
			Action:    cleanAction,
			IsUnbound: false,
		})
	case ManagedKeybindModeUnbind:
		entries = upsertManagedEntry(entries, ManagedKeybindEntry{
			Key:       normKey,
			RawKey:    rawKey,
			Action:    UnboundSentinel,
			IsUnbound: true,
		})
	case ManagedKeybindModeRemove:
		entries = removeManagedEntry(entries, rawKey)
	}

	// Remove previous managed block from lines (and any single separator blank line right before it).
	baseLines := stripManagedKeybindsBlock(lines, start, end)

	var outLines []string
	if len(entries) == 0 {
		outLines = baseLines
		report.RemovedBlock = start >= 0
	} else {
		outLines = append(outLines, baseLines...)
		if len(outLines) > 0 && strings.TrimSpace(outLines[len(outLines)-1]) != "" {
			outLines = append(outLines, "")
		}
		blockLines := renderManagedKeybindsBlock(entries)
		firstEntryLine := len(outLines) + 2 // 1-indexed line after start marker
		for i := range entries {
			entries[i].Line = firstEntryLine + i
		}
		outLines = append(outLines, blockLines...)
	}

	report.Entries = entries
	report.EntryCount = len(entries)
	report.Changes = diffManagedEntries(beforeByKey, entries)

	updated := JoinLinesWithMeta(outLines, eol, trailingNewline, bom)
	parsedAfter := parseAutoexecManagedState(updated, "")
	report.Conflicts = filterActiveConflicts(parsedAfter.entries, parsedAfter.handwritten, parsedAfter.hasBlock)

	return updated, report, nil
}

// ClearManagedKeybindsText removes only the managed keybinds block from autoexec.cfg text,
// leaving all handwritten lines, crosshair block, and viewmodel block untouched.
func ClearManagedKeybindsText(existing string) (string, ManagedKeybindWriteReport, error) {
	report := ManagedKeybindWriteReport{
		Entries:   []ManagedKeybindEntry{},
		Conflicts: []HandwrittenBindConflict{},
		Changes:   []logger.LogChange{},
	}

	lines, eol, trailingNewline, bom := SplitLinesWithMeta(existing)
	start, end, malformed := findManagedKeybindsBlock(lines)
	if malformed {
		return "", report, ErrMalformedManagedBindBlock
	}
	if start < 0 || end < 0 {
		return existing, report, nil
	}

	oldEntries := parseManagedEntries(lines[start+1:end], start+2)
	for _, old := range oldEntries {
		report.Changes = append(report.Changes, logger.LogChange{
			Kind:     "bind",
			Action:   "remove",
			Key:      "bind " + old.RawKey,
			OldValue: old.Action,
			Note:     "已从 autoexec.cfg 移出",
		})
	}

	outLines := stripManagedKeybindsBlock(lines, start, end)
	report.RemovedBlock = true
	report.EntryCount = 0

	return JoinLinesWithMeta(outLines, eol, trailingNewline, bom), report, nil
}

// SaveManagedKeybindFile atomically updates (or creates) game/csgo/cfg/autoexec.cfg's managed bind block.
// Never modifies any .vcfg file.
func SaveManagedKeybindFile(gameCFGDir string, req ManagedKeybindMutation) (*ManagedKeybindWriteReport, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	if resolvedDir == "" {
		return nil, errors.New("未定位到 CS2 配置目录（game/csgo/cfg），请先在路径设置中指定 Steam 或 CS2 目录")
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

	updated, report, err := ApplyManagedKeybindText(string(original), req)
	if err != nil {
		return nil, err
	}

	// If file didn't exist and remove resulted in nothing to write, avoid creating an empty file.
	if created && report.EntryCount == 0 {
		report.AutoexecPath = autoexecPath
		return &report, nil
	}

	res, err := atomicfile.Write(autoexecPath, []byte(updated), atomicfile.Options{Backup: !created})
	if err != nil {
		return nil, err
	}

	report.AutoexecPath = autoexecPath
	report.BackupPath = res.BackupPath
	report.Created = created || res.Created

	// Re-evaluate conflicts including any exec'd sub-CFGs in resolvedDir.
	parsedAfter := parseAutoexecManagedState(updated, resolvedDir)
	report.Conflicts = filterActiveConflicts(parsedAfter.entries, parsedAfter.handwritten, parsedAfter.hasBlock)

	return &report, nil
}

// ClearManagedKeybindsFile atomically strips our managed bind block from game/csgo/cfg/autoexec.cfg.
func ClearManagedKeybindsFile(gameCFGDir string) (*ManagedKeybindWriteReport, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	if resolvedDir == "" {
		return nil, errors.New("未定位到 CS2 配置目录（game/csgo/cfg），请先在路径设置中指定 Steam 或 CS2 目录")
	}

	autoexecPath := filepath.Join(resolvedDir, AutoexecFileName)
	original, err := os.ReadFile(autoexecPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ManagedKeybindWriteReport{
				AutoexecPath: autoexecPath,
				Entries:      []ManagedKeybindEntry{},
				Conflicts:    []HandwrittenBindConflict{},
				Changes:      []logger.LogChange{},
			}, nil
		}
		return nil, fmt.Errorf("读取 autoexec.cfg 失败: %w", err)
	}

	updated, report, err := ClearManagedKeybindsText(string(original))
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

// ---- Internal helpers ----

type parsedAutoexecManaged struct {
	hasBlock    bool
	malformed   bool
	entries     []ManagedKeybindEntry
	handwritten []HandwrittenBindConflict
}

func stmtToHandwrittenConflict(stmt CFGStatement, pos string, overrides bool) (HandwrittenBindConflict, bool) {
	switch stmt.Kind {
	case StmtBind:
		if len(stmt.Args) >= 2 {
			rawK := strings.TrimSpace(stmt.Args[0])
			if nk := NormalizeBindKey(rawK); nk != "" {
				return HandwrittenBindConflict{
					Key:        nk,
					RawKey:     rawK,
					Kind:       "bind",
					Action:     strings.Join(stmt.Args[1:], " "),
					SourceFile: stmt.SourceFile,
					Line:       stmt.Line,
					Raw:        stmt.Raw,
					Position:   pos,
					Overrides:  overrides,
				}, true
			}
		}
	case StmtBindToggle:
		if len(stmt.Args) >= 2 {
			rawK := strings.TrimSpace(stmt.Args[0])
			if nk := NormalizeBindKey(rawK); nk != "" {
				return HandwrittenBindConflict{
					Key:        nk,
					RawKey:     rawK,
					Kind:       "bindtoggle",
					Action:     "toggle " + strings.Join(stmt.Args[1:], " "),
					SourceFile: stmt.SourceFile,
					Line:       stmt.Line,
					Raw:        stmt.Raw,
					Position:   pos,
					Overrides:  overrides,
				}, true
			}
		}
	case StmtUnbind:
		if len(stmt.Args) >= 1 {
			rawK := strings.TrimSpace(stmt.Args[0])
			if nk := NormalizeBindKey(rawK); nk != "" {
				return HandwrittenBindConflict{
					Key:        nk,
					RawKey:     rawK,
					Kind:       "unbind",
					Action:     UnboundSentinel,
					SourceFile: stmt.SourceFile,
					Line:       stmt.Line,
					Raw:        stmt.Raw,
					Position:   pos,
					Overrides:  overrides,
				}, true
			}
		}
	case StmtUnbindAll:
		return HandwrittenBindConflict{
			Key:        "unbindall",
			RawKey:     "unbindall",
			Kind:       "unbindall",
			Action:     "unbindall",
			SourceFile: stmt.SourceFile,
			Line:       stmt.Line,
			Raw:        stmt.Raw,
			Position:   pos,
			Overrides:  overrides,
		}, true
	}
	return HandwrittenBindConflict{}, false
}

func parseAutoexecManagedState(text string, gameCFGDir string) parsedAutoexecManaged {
	lines, _, _, _ := SplitLinesWithMeta(text)
	start, end, malformed := findManagedKeybindsBlock(lines)
	hasBlock := !malformed && start >= 0 && end > start
	scriptStart, scriptEnd, scriptMalformed := findManagedScriptsBlock(lines)
	hasScriptBlock := !scriptMalformed && scriptStart >= 0 && scriptEnd > scriptStart

	var entries []ManagedKeybindEntry
	if hasBlock {
		entries = parseManagedEntries(lines[start+1:end], start+2)
	} else {
		entries = []ManagedKeybindEntry{}
	}

	handwritten := make([]HandwrittenBindConflict, 0)
	type pendingExec struct {
		target   string
		afterBlk bool
	}
	var execQueue []pendingExec

	for i, rawLine := range lines {
		if hasBlock && i >= start && i <= end {
			continue
		}
		if hasScriptBlock && i >= scriptStart && i <= scriptEnd {
			continue
		}
		clean := StripCFGLineComment(rawLine)
		if clean == "" {
			continue
		}

		pos := ConflictPosOutside
		overrides := false
		if hasBlock {
			if i < start {
				pos = ConflictPosBeforeBlock
			} else {
				pos = ConflictPosAfterBlock
				overrides = true
			}
		}

		lineNum := i + 1
		for _, stmtText := range SplitCFGStatements(clean) {
			tokens := TokenizeCFGStatement(stmtText)
			if len(tokens) == 0 {
				continue
			}
			cmd := strings.ToLower(strings.TrimSpace(tokens[0]))
			args := tokens[1:]
			stmt := CFGStatement{
				Kind:       classifyCFGStatement(cmd, args),
				Command:    cmd,
				Args:       args,
				Raw:        stmtText,
				Line:       lineNum,
				SourceFile: AutoexecFileName,
			}

			if conflict, ok := stmtToHandwrittenConflict(stmt, pos, overrides); ok {
				handwritten = append(handwritten, conflict)
				continue
			}
			if stmt.Kind == StmtExec && len(stmt.Args) >= 1 && gameCFGDir != "" {
				execQueue = append(execQueue, pendingExec{
					target:   stmt.Args[0],
					afterBlk: hasBlock && i > end,
				})
			}
		}
	}

	// Scan included exec sub-CFGs inside gameCFGDir (bounded depth & cycle-safe)
	if gameCFGDir != "" && len(execQueue) > 0 {
		var realCFGDir string
		var realChecked bool
		visited := make(map[string]bool)
		if absAuto, err := filepath.Abs(filepath.Join(gameCFGDir, AutoexecFileName)); err == nil {
			visited[strings.ToLower(filepath.Clean(absAuto))] = true
		}
		for _, item := range execQueue {
			scanIncludedCFGForBinds(
				gameCFGDir,
				&realCFGDir,
				&realChecked,
				item.target,
				ConflictPosIncludedCFG,
				item.afterBlk,
				1,
				visited,
				&handwritten,
			)
		}
	}

	return parsedAutoexecManaged{
		hasBlock:    hasBlock,
		malformed:   malformed,
		entries:     entries,
		handwritten: handwritten,
	}
}

func scanIncludedCFGForBinds(
	cfgDir string,
	realCFGDir *string,
	realChecked *bool,
	rawTarget string,
	position string,
	overrides bool,
	depth int,
	visited map[string]bool,
	out *[]HandwrittenBindConflict,
) {
	if depth > MaxExecDepth {
		return
	}
	fullPath, relSlash, outside, missing := resolveContainedCFGPath(cfgDir, realCFGDir, realChecked, rawTarget)
	if outside || missing {
		return
	}
	key := strings.ToLower(filepath.Clean(fullPath))
	if visited[key] {
		return
	}
	visited[key] = true
	defer delete(visited, key)

	data, err := os.ReadFile(fullPath)
	if err != nil {
		return
	}
	stmts, _ := ParseCFGStatements(data, relSlash)
	for _, stmt := range stmts {
		if conflict, ok := stmtToHandwrittenConflict(stmt, position, overrides); ok {
			*out = append(*out, conflict)
			continue
		}
		if stmt.Kind == StmtExec && len(stmt.Args) >= 1 {
			scanIncludedCFGForBinds(cfgDir, realCFGDir, realChecked, stmt.Args[0], position, overrides, depth+1, visited, out)
		}
	}
}

func filterActiveConflicts(entries []ManagedKeybindEntry, handwritten []HandwrittenBindConflict, hasBlock bool) []HandwrittenBindConflict {
	if !hasBlock || len(handwritten) == 0 {
		return []HandwrittenBindConflict{}
	}
	managedCanonical := make(map[string]bool, len(entries))
	for _, e := range entries {
		managedCanonical[CanonicalBindKey(e.Key)] = true
	}
	out := make([]HandwrittenBindConflict, 0)
	for _, h := range handwritten {
		if (h.Kind == "unbindall" && h.Overrides) || managedCanonical[CanonicalBindKey(h.Key)] {
			out = append(out, h)
		}
	}
	return out
}

func findBlockMarkers(lines []string, startMarker, endMarker string) (start, end int, malformed bool) {
	start, end = -1, -1
	startCount := 0
	endCount := 0
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == startMarker {
			startCount++
			if start < 0 {
				start = i
			}
			continue
		}
		if trimmed == endMarker {
			endCount++
			if start >= 0 && end < 0 {
				end = i
			}
		}
	}
	if startCount == 0 && endCount == 0 {
		return -1, -1, false
	}
	if startCount != 1 || endCount != 1 || start < 0 || end <= start {
		return -1, -1, true
	}
	return start, end, false
}

func findManagedKeybindsBlock(lines []string) (start, end int, malformed bool) {
	return findBlockMarkers(lines, ManagedKeybindsStartMarker, ManagedKeybindsEndMarker)
}

func parseManagedEntries(blockBody []string, firstLineNum int) []ManagedKeybindEntry {
	entries := make([]ManagedKeybindEntry, 0, len(blockBody))
	for i, rawLine := range blockBody {
		clean := StripCFGLineComment(rawLine)
		if clean == "" {
			continue
		}
		lineNum := firstLineNum + i
		for _, stmtText := range SplitCFGStatements(clean) {
			tokens := TokenizeCFGStatement(stmtText)
			if len(tokens) == 0 {
				continue
			}
			cmd := strings.ToLower(strings.TrimSpace(tokens[0]))
			switch cmd {
			case "bind":
				if len(tokens) >= 3 {
					rawK := strings.TrimSpace(tokens[1])
					nk := NormalizeBindKey(rawK)
					if nk != "" {
						entries = upsertManagedEntry(entries, ManagedKeybindEntry{
							Key:       nk,
							RawKey:    rawK,
							Action:    strings.Join(tokens[2:], " "),
							IsUnbound: false,
							Line:      lineNum,
						})
					}
				}
			case "unbind":
				if len(tokens) >= 2 {
					rawK := strings.TrimSpace(tokens[1])
					nk := NormalizeBindKey(rawK)
					if nk != "" {
						entries = upsertManagedEntry(entries, ManagedKeybindEntry{
							Key:       nk,
							RawKey:    rawK,
							Action:    UnboundSentinel,
							IsUnbound: true,
							Line:      lineNum,
						})
					}
				}
			}
		}
	}
	return entries
}

func upsertManagedEntry(entries []ManagedKeybindEntry, next ManagedKeybindEntry) []ManagedKeybindEntry {
	for i := range entries {
		if BindKeysEquivalent(entries[i].Key, next.Key) {
			entries[i] = next
			return entries
		}
	}
	return append(entries, next)
}

func removeManagedEntry(entries []ManagedKeybindEntry, key string) []ManagedKeybindEntry {
	out := make([]ManagedKeybindEntry, 0, len(entries))
	for _, e := range entries {
		if BindKeysEquivalent(e.Key, key) {
			continue
		}
		out = append(out, e)
	}
	return out
}

func renderManagedKeybindsBlock(entries []ManagedKeybindEntry) []string {
	lines := make([]string, 0, len(entries)+2)
	lines = append(lines, ManagedKeybindsStartMarker)
	for _, e := range entries {
		if e.IsUnbound {
			lines = append(lines, fmt.Sprintf(`unbind "%s"`, e.RawKey))
		} else {
			lines = append(lines, fmt.Sprintf(`bind "%s" "%s"`, e.RawKey, e.Action))
		}
	}
	lines = append(lines, ManagedKeybindsEndMarker)
	return lines
}

func stripBlockRange(lines []string, start, end int) []string {
	if start < 0 || end < 0 {
		out := make([]string, len(lines))
		copy(out, lines)
		return out
	}
	cutStart := start
	if cutStart > 0 && strings.TrimSpace(lines[cutStart-1]) == "" {
		cutStart--
	}
	out := make([]string, 0, len(lines)-(end-cutStart+1))
	out = append(out, lines[:cutStart]...)
	out = append(out, lines[end+1:]...)
	return out
}

func stripManagedKeybindsBlock(lines []string, start, end int) []string {
	return stripBlockRange(lines, start, end)
}

func diffManagedEntries(before map[string]ManagedKeybindEntry, after []ManagedKeybindEntry) []logger.LogChange {
	changes := make([]logger.LogChange, 0)
	afterByCanon := make(map[string]ManagedKeybindEntry, len(after))
	for _, cur := range after {
		canon := CanonicalBindKey(cur.Key)
		afterByCanon[canon] = cur
		prev, existed := before[canon]
		if !existed {
			changes = append(changes, logger.LogChange{
				Kind:     "bind",
				Action:   "add",
				Key:      "bind " + cur.RawKey,
				NewValue: cur.Action,
				Note:     "写入 autoexec.cfg 改键区",
			})
		} else if prev.Action != cur.Action || prev.IsUnbound != cur.IsUnbound || !strings.EqualFold(prev.RawKey, cur.RawKey) {
			changes = append(changes, logger.LogChange{
				Kind:     "bind",
				Action:   "replace",
				Key:      "bind " + cur.RawKey,
				OldValue: prev.Action,
				NewValue: cur.Action,
				Note:     "写入 autoexec.cfg 改键区",
			})
		}
	}
	for canon, prev := range before {
		if _, still := afterByCanon[canon]; !still {
			changes = append(changes, logger.LogChange{
				Kind:     "bind",
				Action:   "remove",
				Key:      "bind " + prev.RawKey,
				OldValue: prev.Action,
				Note:     "已从 autoexec.cfg 改键区移出",
			})
		}
	}
	return changes
}
