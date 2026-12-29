package vcfg

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"cs2backup/internal/atomicfile"
	"cs2backup/internal/logger"
)

// Managed script & alias block markers placed strictly BEFORE ManagedKeybindsStartMarker
// in game/csgo/cfg/autoexec.cfg so aliases always register before managed binds.
const (
	ManagedScriptsStartMarker = "// ===== 自定义脚本与别名设置（由 CS2 配置备份工具生成）====="
	ManagedScriptsEndMarker   = "// ===== 自定义脚本与别名设置结束 ====="
	ManagedScriptMetaPrefix   = "// @cs2b-script "
	MaxAliasCommandLineLen    = 240
	maxSyncCallWarnDepth      = 8
)

// ScriptKind constants define the 6 supported Script IR kinds.
const (
	ScriptKindMacro        = "macro"
	ScriptKindHoldRelease  = "hold_release"
	ScriptKindToggle       = "toggle"
	ScriptKindIncrementVar = "incrementvar"
	ScriptKindMultVar      = "multvar"
	ScriptKindStateMachine = "state_machine"
)

// ErrMalformedManagedScriptBlock is returned when autoexec.cfg contains broken or duplicate
// managed script block markers so we never overwrite or truncate user content.
var ErrMalformedManagedScriptBlock = errors.New("autoexec.cfg 里的工具脚本起止注释不完整或重复了，请先打开文件修好再保存")

var scriptIDPattern = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,31}$`)

// reservedBuiltinCommands guards core CS2 engine, scripting, and movement commands against
// accidental shadowing by user-defined custom aliases (defense-in-depth alongside frontend 5,810-cmd dict).
var reservedBuiltinCommands = map[string]bool{
	"alias": true, "bind": true, "unbind": true, "unbindall": true, "bindtoggle": true,
	"binddefaults": true, "toggle": true, "incrementvar": true, "multvar": true,
	"exec": true, "execifexists": true, "exec_async": true, "echo": true, "echoln": true,
	"say": true, "say_team": true, "buy": true, "drop": true, "quit": true, "exit": true,
	"disconnect": true, "retry": true, "status": true, "clear": true, "host_writeconfig": true,
	"slot1": true, "slot2": true, "slot3": true, "slot4": true, "slot5": true,
	"slot6": true, "slot7": true, "slot8": true, "slot9": true, "slot10": true,
	"slot11": true, "slot12": true, "slot13": true, "invnext": true, "invprev": true,
	"lastinv": true, "buymenu": true, "teammenu": true, "rebuy": true, "autobuy": true,
	"switchhands": true, "switchhandsleft": true, "switchhandsright": true,
	"toggleradarscale": true, "callvote": true, "play": true, "playvol": true,
	"attack": true, "attack2": true, "jump": true, "duck": true, "forward": true,
	"back": true, "left": true, "right": true, "moveleft": true, "moveright": true,
	"sprint": true, "speed": true, "use": true, "reload": true, "zoom": true,
	"voicerecord": true, "showscores": true, "lookatweapon": true, "cl_show_team_equipment": true,
	"radialradio": true, "radialradio2": true, "radialradio3": true, "spray_menu": true,
	"player_ping": true, "messagemode": true, "messagemode2": true,
	"volume": true, "sensitivity": true, "cl_radar_scale": true, "cl_crosshairsize": true,
	"snd_voipvolume": true, "voice_modenable": true, "viewmodel_fov": true, "sv_cheats": true,
}

// ManagedScriptStateStep describes one state in a multi-command cyclic state_machine script.
type ManagedScriptStateStep struct {
	Label    string   `json:"label"`
	Commands []string `json:"commands"`
}

// ManagedScript is the unified Script IR representing a custom alias/script managed inside autoexec.cfg.
type ManagedScript struct {
	ID               string                   `json:"id"`
	Title            string                   `json:"title"`
	Kind             string                   `json:"kind"`
	Commands         []string                 `json:"commands,omitempty"`
	PressCommands    []string                 `json:"press_commands,omitempty"`
	ReleaseCommands  []string                 `json:"release_commands,omitempty"`
	Convar           string                   `json:"convar,omitempty"`
	Values           []string                 `json:"values,omitempty"`
	Min              string                   `json:"min,omitempty"`
	Max              string                   `json:"max,omitempty"`
	Step             string                   `json:"step,omitempty"`
	States           []ManagedScriptStateStep `json:"states,omitempty"`
	EntryAction      string                   `json:"entry_action"`
	GeneratedAliases []string                 `json:"generated_aliases"`
	Line             int                      `json:"line"`
	RawLines         []string                 `json:"raw_lines,omitempty"`
}

// HandwrittenAliasConflict records a handwritten alias statement outside the managed script block.
type HandwrittenAliasConflict struct {
	AliasName  string `json:"alias_name"`
	Body       string `json:"body"`
	SourceFile string `json:"source_file"`
	Line       int    `json:"line"`
	Raw        string `json:"raw"`
	Position   string `json:"position"`
	Overrides  bool   `json:"overrides"`
}

// ScriptDiagnostic reports one static-analysis error or warning for a script mutation.
type ScriptDiagnostic struct {
	Code     string   `json:"code"`
	Severity string   `json:"severity"` // "error" | "warning"
	Message  string   `json:"message"`
	Field    string   `json:"field,omitempty"`
	Details  []string `json:"details,omitempty"`
}

// ManagedScriptsState describes the current managed script block in autoexec.cfg.
type ManagedScriptsState struct {
	AutoexecPath            string                     `json:"autoexec_path"`
	AutoexecExists          bool                       `json:"autoexec_exists"`
	HasManagedBlock         bool                       `json:"has_managed_block"`
	MalformedBlock          bool                       `json:"malformed_block"`
	AutoexecInLaunchOptions bool                       `json:"autoexec_in_launch_options"`
	Scripts                 []ManagedScript            `json:"scripts"`
	Conflicts               []HandwrittenAliasConflict `json:"conflicts"`
	HandwrittenAliases      []HandwrittenAliasConflict `json:"handwritten_aliases"`
}

// ManagedScriptMutation specifies an atomic create/update operation on a managed script
// (optionally binding a key in the same atomic autoexec.cfg transaction).
type ManagedScriptMutation struct {
	Script                 ManagedScript `json:"script"`
	PreviousID             string        `json:"previous_id,omitempty"`
	BindKey                string        `json:"bind_key,omitempty"`
	UnbindOldKey           string        `json:"unbind_old_key,omitempty"`
	AllowOfflineRestricted bool          `json:"allow_offline_restricted,omitempty"`
}

// ManagedScriptDeleteRequest deletes one managed script, optionally removing managed keybinds targeting it.
type ManagedScriptDeleteRequest struct {
	ID                  string `json:"id"`
	RemoveBoundKeybinds bool   `json:"remove_bound_keybinds"`
}

// ManagedScriptWriteReport summarizes one atomic save/delete/clear of the managed scripts block.
type ManagedScriptWriteReport struct {
	AutoexecPath      string                     `json:"autoexec_path"`
	BackupPath        string                     `json:"backup_path,omitempty"`
	Created           bool                       `json:"created"`
	ScriptCount       int                        `json:"script_count"`
	RemovedBlock      bool                       `json:"removed_block"`
	Scripts           []ManagedScript            `json:"scripts"`
	Conflicts         []HandwrittenAliasConflict `json:"conflicts"`
	Diagnostics       []ScriptDiagnostic         `json:"diagnostics"`
	BoundKeysAffected []string                   `json:"bound_keys_affected"`
	Changes           []logger.LogChange         `json:"changes"`
}

type managedScriptMeta struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"`
	Title       string   `json:"title,omitempty"`
	StateLabels []string `json:"state_labels,omitempty"`
}

type compiledAliasPair struct {
	Name string
	Body string
}

type parsedAutoexecScripts struct {
	hasBlock    bool
	malformed   bool
	scripts     []ManagedScript
	handwritten []HandwrittenAliasConflict
}

func findManagedScriptsBlock(lines []string) (start, end int, malformed bool) {
	return findBlockMarkers(lines, ManagedScriptsStartMarker, ManagedScriptsEndMarker)
}

// ValidateScriptID validates a base script identifier (without leading +/-).
func ValidateScriptID(rawID string) (string, error) {
	id := strings.TrimSpace(rawID)
	if id == "" {
		return "", errors.New("请填写脚本指令名")
	}
	if !scriptIDPattern.MatchString(id) {
		return "", fmt.Errorf("指令名 %q 只能用英文字母、数字和下划线，且要以字母或下划线开头（1~32 个字符）", id)
	}
	lower := strings.ToLower(id)
	if reservedBuiltinCommands[lower] {
		return "", fmt.Errorf("指令名 %q 和 CS2 自带指令重名了，换个名字（比如加个 cs2b_ 前缀）", id)
	}
	return id, nil
}

func validateScriptCommandPiece(rawCmd string) (string, error) {
	cmd := strings.TrimSpace(rawCmd)
	if cmd == "" {
		return "", nil
	}
	if strings.Contains(cmd, "//") {
		return "", fmt.Errorf("指令 %q 里不能写 //", cmd)
	}
	for _, r := range cmd {
		if r < 0x20 || r == 0x7f || r == '\r' || r == '\n' || r == '"' {
			return "", fmt.Errorf("指令 %q 里不能有双引号或换行（CS2 不支持引号套引号）", cmd)
		}
	}
	return cmd, nil
}

func normalizeScriptCommands(rawList []string) ([]string, error) {
	out := make([]string, 0, len(rawList))
	for _, item := range rawList {
		for _, piece := range SplitCFGStatements(item) {
			clean, err := validateScriptCommandPiece(piece)
			if err != nil {
				return nil, err
			}
			if clean != "" {
				out = append(out, clean)
			}
		}
	}
	return out, nil
}

func validateSimpleToken(fieldLabel, raw string) (string, error) {
	v := strings.TrimSpace(raw)
	if v == "" {
		return "", fmt.Errorf("%s不能为空", fieldLabel)
	}
	if strings.Contains(v, "//") {
		return "", fmt.Errorf("%s不能包含 //", fieldLabel)
	}
	for _, r := range v {
		if r < 0x20 || r == 0x7f || r == ' ' || r == '\t' || r == '\r' || r == '\n' || r == '"' || r == ';' {
			return "", fmt.Errorf("%s包含非法字符: %q", fieldLabel, v)
		}
	}
	return v, nil
}

func buildChunkedAliases(rootName, chunkPrefix string, cmds []string) []compiledAliasPair {
	joined := strings.Join(cmds, "; ")
	if len(joined) <= MaxAliasCommandLineLen || len(cmds) <= 1 {
		return []compiledAliasPair{{Name: rootName, Body: joined}}
	}

	var chunks []string
	var cur []string
	curLen := 0
	for _, c := range cmds {
		addLen := len(c)
		if len(cur) > 0 {
			addLen += 2
		}
		if len(cur) > 0 && curLen+addLen > MaxAliasCommandLineLen {
			chunks = append(chunks, strings.Join(cur, "; "))
			cur = []string{c}
			curLen = len(c)
		} else {
			cur = append(cur, c)
			curLen += addLen
		}
	}
	if len(cur) > 0 {
		chunks = append(chunks, strings.Join(cur, "; "))
	}
	if len(chunks) <= 1 {
		return []compiledAliasPair{{Name: rootName, Body: joined}}
	}

	pairs := make([]compiledAliasPair, 0, len(chunks)+1)
	refs := make([]string, 0, len(chunks))
	for i, body := range chunks {
		partName := fmt.Sprintf("%s_p%d", chunkPrefix, i+1)
		pairs = append(pairs, compiledAliasPair{Name: partName, Body: body})
		refs = append(refs, partName)
	}
	pairs = append(pairs, compiledAliasPair{Name: rootName, Body: strings.Join(refs, "; ")})
	return pairs
}

// CompileManagedScript normalizes a ManagedScript IR into deterministic, quote-safe CS2 alias lines.
// It returns the normalized script (with EntryAction, GeneratedAliases, and RawLines populated),
// the compiled alias pairs (for static graph analysis), and any syntax/compile error.
func CompileManagedScript(raw ManagedScript) (ManagedScript, []compiledAliasPair, error) {
	id, err := ValidateScriptID(raw.ID)
	if err != nil {
		return ManagedScript{}, nil, err
	}

	script := ManagedScript{
		ID:    id,
		Title: strings.TrimSpace(raw.Title),
		Kind:  strings.ToLower(strings.TrimSpace(raw.Kind)),
		Line:  raw.Line,
	}
	if script.Title == "" {
		script.Title = id
	}

	var pairs []compiledAliasPair
	var stateLabels []string

	switch script.Kind {
	case ScriptKindMacro:
		cmds, err := normalizeScriptCommands(raw.Commands)
		if err != nil {
			return ManagedScript{}, nil, err
		}
		if len(cmds) == 0 {
			return ManagedScript{}, nil, errors.New("快捷宏至少需要 1 条有效指令")
		}
		script.Commands = cmds
		script.EntryAction = id
		pairs = buildChunkedAliases(id, id, cmds)

	case ScriptKindHoldRelease:
		pressCmds, err := normalizeScriptCommands(raw.PressCommands)
		if err != nil {
			return ManagedScript{}, nil, err
		}
		releaseCmds, err := normalizeScriptCommands(raw.ReleaseCommands)
		if err != nil {
			return ManagedScript{}, nil, err
		}
		if len(pressCmds) == 0 || len(releaseCmds) == 0 {
			return ManagedScript{}, nil, errors.New("按下时和松开时的指令都要填")
		}
		script.PressCommands = pressCmds
		script.ReleaseCommands = releaseCmds
		script.EntryAction = "+" + id
		pairs = append(pairs, buildChunkedAliases("+"+id, id+"_on", pressCmds)...)
		pairs = append(pairs, buildChunkedAliases("-"+id, id+"_off", releaseCmds)...)

	case ScriptKindToggle:
		cvar, err := validateSimpleToken("参数名", raw.Convar)
		if err != nil {
			return ManagedScript{}, nil, err
		}
		vals := make([]string, 0, len(raw.Values))
		for _, v := range raw.Values {
			trimmed := strings.TrimSpace(v)
			if trimmed == "" {
				continue
			}
			cleanV, err := validateSimpleToken("切换值", trimmed)
			if err != nil {
				return ManagedScript{}, nil, err
			}
			vals = append(vals, cleanV)
		}
		if len(vals) == 0 {
			vals = []string{"0", "1"}
		}
		if len(vals) < 2 {
			return ManagedScript{}, nil, errors.New("循环切换至少需要 2 个值（留空默认 0 和 1）")
		}
		script.Convar = cvar
		script.Values = vals
		script.EntryAction = id
		pairs = []compiledAliasPair{{
			Name: id,
			Body: fmt.Sprintf("toggle %s %s", cvar, strings.Join(vals, " ")),
		}}

	case ScriptKindIncrementVar:
		cvar, err := validateSimpleToken("参数名", raw.Convar)
		if err != nil {
			return ManagedScript{}, nil, err
		}
		minS, maxS, stepS := strings.TrimSpace(raw.Min), strings.TrimSpace(raw.Max), strings.TrimSpace(raw.Step)
		minV, err1 := strconv.ParseFloat(minS, 64)
		maxV, err2 := strconv.ParseFloat(maxS, 64)
		deltaV, err3 := strconv.ParseFloat(stepS, 64)
		if err1 != nil || err2 != nil || err3 != nil ||
			math.IsNaN(minV) || math.IsNaN(maxV) || math.IsNaN(deltaV) ||
			math.IsInf(minV, 0) || math.IsInf(maxV, 0) || math.IsInf(deltaV, 0) {
			return ManagedScript{}, nil, errors.New("最小值、最大值和每次增减量都必须是数字")
		}
		if minV > maxV {
			return ManagedScript{}, nil, errors.New("最小值不能比最大值大")
		}
		if deltaV == 0 {
			return ManagedScript{}, nil, errors.New("每次增减量不能为 0")
		}
		script.Convar = cvar
		script.Min = minS
		script.Max = maxS
		script.Step = stepS
		script.EntryAction = id
		pairs = []compiledAliasPair{{
			Name: id,
			Body: fmt.Sprintf("incrementvar %s %s %s %s", cvar, minS, maxS, stepS),
		}}

	case ScriptKindMultVar:
		cvar, err := validateSimpleToken("参数名", raw.Convar)
		if err != nil {
			return ManagedScript{}, nil, err
		}
		minS, maxS, factorS := strings.TrimSpace(raw.Min), strings.TrimSpace(raw.Max), strings.TrimSpace(raw.Step)
		minV, err1 := strconv.ParseFloat(minS, 64)
		maxV, err2 := strconv.ParseFloat(maxS, 64)
		factorV, err3 := strconv.ParseFloat(factorS, 64)
		if err1 != nil || err2 != nil || err3 != nil ||
			math.IsNaN(minV) || math.IsNaN(maxV) || math.IsNaN(factorV) ||
			math.IsInf(minV, 0) || math.IsInf(maxV, 0) || math.IsInf(factorV, 0) {
			return ManagedScript{}, nil, errors.New("最小值、最大值和倍率都必须是数字")
		}
		if minV <= 0 || minV >= maxV {
			return ManagedScript{}, nil, errors.New("按倍率缩放要求 0 < 最小值 < 最大值")
		}
		if factorV <= 0 || math.Abs(factorV-1) < 1e-9 {
			return ManagedScript{}, nil, errors.New("倍率必须大于 0 且不能等于 1")
		}
		script.Convar = cvar
		script.Min = minS
		script.Max = maxS
		script.Step = factorS
		script.EntryAction = id
		pairs = []compiledAliasPair{{
			Name: id,
			Body: fmt.Sprintf("multvar %s %s %s %s", cvar, minS, maxS, factorS),
		}}

	case ScriptKindStateMachine:
		if len(raw.States) < 2 {
			return ManagedScript{}, nil, errors.New("多模式循环至少需要 2 个模式")
		}
		if len(raw.States) > maxStateMachineSteps {
			return ManagedScript{}, nil, fmt.Errorf("多模式循环最多支持 %d 个模式", maxStateMachineSteps)
		}
		normStates := make([]ManagedScriptStateStep, 0, len(raw.States))
		stateLabels = make([]string, 0, len(raw.States))
		for i, st := range raw.States {
			cmds, err := normalizeScriptCommands(st.Commands)
			if err != nil {
				return ManagedScript{}, nil, fmt.Errorf("模式 %d：%w", i+1, err)
			}
			if len(cmds) == 0 {
				return ManagedScript{}, nil, fmt.Errorf("模式 %d 至少填 1 条指令", i+1)
			}
			lbl := strings.TrimSpace(st.Label)
			if lbl == "" {
				lbl = fmt.Sprintf("模式 %d", i+1)
			}
			normStates = append(normStates, ManagedScriptStateStep{Label: lbl, Commands: cmds})
			stateLabels = append(stateLabels, lbl)
		}
		script.States = normStates
		script.EntryAction = id

		// Dispatcher redefinition lowering: zero nested quotes, key-agnostic, auto-recognized by logic.go.
		for i, st := range normStates {
			stateAlias := fmt.Sprintf("%s_s%d", id, i+1)
			nextAlias := fmt.Sprintf("%s_s%d", id, ((i+1)%len(normStates))+1)
			redefStmt := fmt.Sprintf("alias %s %s", id, nextAlias)

			fullBody := strings.Join(append(append([]string{}, st.Commands...), redefStmt), "; ")
			if len(fullBody) <= MaxAliasCommandLineLen {
				pairs = append(pairs, compiledAliasPair{Name: stateAlias, Body: fullBody})
			} else {
				chunkPairs := buildChunkedAliases(stateAlias+"_body", stateAlias, st.Commands)
				pairs = append(pairs, chunkPairs...)
				pairs = append(pairs, compiledAliasPair{
					Name: stateAlias,
					Body: fmt.Sprintf("%s_body; %s", stateAlias, redefStmt),
				})
			}
		}
		pairs = append(pairs, compiledAliasPair{
			Name: id,
			Body: fmt.Sprintf("%s_s1", id),
		})

	default:
		return ManagedScript{}, nil, fmt.Errorf("不支持的脚本类型: %q", raw.Kind)
	}

	genAliases := make([]string, 0, len(pairs))
	rawLines := make([]string, 0, len(pairs)+1)

	meta := managedScriptMeta{
		ID:          script.ID,
		Kind:        script.Kind,
		Title:       script.Title,
		StateLabels: stateLabels,
	}
	if metaJSON, jErr := json.Marshal(meta); jErr == nil {
		rawLines = append(rawLines, ManagedScriptMetaPrefix+string(metaJSON))
	}
	for _, p := range pairs {
		genAliases = append(genAliases, p.Name)
		rawLines = append(rawLines, fmt.Sprintf(`alias "%s" "%s"`, p.Name, p.Body))
	}
	script.GeneratedAliases = genAliases
	script.RawLines = rawLines
	return script, pairs, nil
}

// ValidateManagedScript executes the full static analysis pipeline (syntax, reserved-word check,
// managed & handwritten collisions, dual-edge call-graph cycle detection, +alias compound warning,
// and Valve 24-action/SOCD/cheat compliance).
func ValidateManagedScript(
	raw ManagedScript,
	existingManaged []ManagedScript,
	previousID string,
	handwritten []HandwrittenAliasConflict,
	allowOfflineRestricted bool,
) (ManagedScript, []compiledAliasPair, []ScriptDiagnostic) {
	diags := make([]ScriptDiagnostic, 0)

	compiled, pairs, err := CompileManagedScript(raw)
	if err != nil {
		diags = append(diags, ScriptDiagnostic{
			Code:     "syntax_invalid",
			Severity: "error",
			Message:  err.Error(),
		})
		return ManagedScript{}, nil, diags
	}

	prevLower := strings.ToLower(strings.TrimSpace(previousID))
	genLowerSet := make(map[string]bool, len(compiled.GeneratedAliases))
	for _, a := range compiled.GeneratedAliases {
		al := strings.ToLower(a)
		genLowerSet[al] = true
		base := strings.TrimLeft(al, "+-")
		if reservedBuiltinCommands[al] || (al != base && reservedBuiltinCommands[base] && strings.HasPrefix(al, "+")) {
			diags = append(diags, ScriptDiagnostic{
				Code:     "reserved_builtin",
				Severity: "error",
				Field:    "id",
				Message:  fmt.Sprintf("生成的指令名 %q 和 CS2 自带指令重名，请换个名字", a),
			})
		}
	}

	// Check collision with other managed scripts
	for _, other := range existingManaged {
		if prevLower != "" && strings.EqualFold(other.ID, prevLower) {
			continue
		}
		if strings.EqualFold(other.ID, compiled.ID) {
			diags = append(diags, ScriptDiagnostic{
				Code:     "duplicate_script_id",
				Severity: "error",
				Field:    "id",
				Message:  fmt.Sprintf("已经有同名脚本 %q 了，换个名字或直接编辑原脚本", other.ID),
			})
			continue
		}
		for _, otherAlias := range other.GeneratedAliases {
			if genLowerSet[strings.ToLower(otherAlias)] {
				diags = append(diags, ScriptDiagnostic{
					Code:     "managed_alias_collision",
					Severity: "error",
					Field:    "id",
					Message:  fmt.Sprintf("指令名 %q 和现有脚本 %q 撞名了", otherAlias, other.ID),
				})
			}
		}
	}

	// Build combined alias table (handwritten + other managed + candidate compiled pairs)
	// for dual-edge call-graph cycle analysis & compliance expansion.
	combinedAliases := make(map[string]AliasEntry)
	for _, h := range handwritten {
		kl := strings.ToLower(strings.TrimSpace(h.AliasName))
		if kl != "" {
			combinedAliases[kl] = AliasEntry{
				Name:       h.AliasName,
				Body:       h.Body,
				SourceFile: h.SourceFile,
				Line:       h.Line,
			}
		}
	}
	for _, other := range existingManaged {
		if prevLower != "" && strings.EqualFold(other.ID, prevLower) {
			continue
		}
		if _, otherPairs, cErr := CompileManagedScript(other); cErr == nil {
			for _, op := range otherPairs {
				combinedAliases[strings.ToLower(op.Name)] = AliasEntry{
					Name: op.Name,
					Body: op.Body,
				}
			}
		}
	}
	for _, p := range pairs {
		combinedAliases[strings.ToLower(p.Name)] = AliasEntry{
			Name: p.Name,
			Body: p.Body,
		}
	}

	// Dual-edge graph: check ONLY synchronous call edges (skip `alias <target> <next>` redefinitions).
	if cycle := detectSyncAliasCycle(pairs, combinedAliases); len(cycle) > 0 {
		diags = append(diags, ScriptDiagnostic{
			Code:     "sync_alias_cycle",
			Severity: "error",
			Message:  fmt.Sprintf("脚本互相调用形成了死循环：%s，进游戏会直接卡断", strings.Join(cycle, " → ")),
			Details:  cycle,
		})
	} else if depth := measureMaxSyncCallDepth(pairs, combinedAliases); depth > maxSyncCallWarnDepth {
		diags = append(diags, ScriptDiagnostic{
			Code:     "deep_alias_chain",
			Severity: "warning",
			Message:  fmt.Sprintf("脚本套了 %d 层别名（建议不超过 %d 层），以后不太好排查", depth, maxSyncCallWarnDepth),
		})
	}

	// Warn if macro or state_machine mixes a custom `+alias` with other commands on the same press
	checkCompoundPlusAlias := func(label string, cmds []string) {
		if len(cmds) <= 1 {
			return
		}
		for _, c := range cmds {
			toks := TokenizeCFGStatement(c)
			if len(toks) == 0 {
				continue
			}
			head := strings.ToLower(strings.TrimSpace(toks[0]))
			if strings.HasPrefix(head, "+") && len(head) > 1 {
				minus := "-" + head[1:]
				if _, hasMinus := combinedAliases[minus]; hasMinus {
					diags = append(diags, ScriptDiagnostic{
						Code:     "compound_plus_alias",
						Severity: "warning",
						Message:  fmt.Sprintf("%s把 %q 和别的指令写在一起了，松手时不会自动触发 %q，松开后可能回不去", label, toks[0], minus),
					})
				}
			}
		}
	}
	if compiled.Kind == ScriptKindMacro {
		checkCompoundPlusAlias("快捷宏", compiled.Commands)
	} else if compiled.Kind == ScriptKindStateMachine {
		for _, st := range compiled.States {
			checkCompoundPlusAlias("模式「"+st.Label+"」", st.Commands)
		}
	}

	// Handwritten conflict warnings
	for _, h := range handwritten {
		if genLowerSet[strings.ToLower(strings.TrimSpace(h.AliasName))] {
			posDesc := "在手写配置里"
			if h.Overrides {
				posDesc = "在后面，会顶掉这个脚本"
			} else if h.Position == ConflictPosBeforeBlock {
				posDesc = "在前面，会被这个脚本顶掉"
			}
			diags = append(diags, ScriptDiagnostic{
				Code:     "handwritten_alias_conflict",
				Severity: "warning",
				Field:    "id",
				Message:  fmt.Sprintf("和手写别名重名：%s 第 %d 行（alias %s，%s）", h.SourceFile, h.Line, h.AliasName, posDesc),
				Details:  []string{fmt.Sprintf("%s:%d %s", h.SourceFile, h.Line, h.Raw)},
			})
		}
	}

	// Valve 24-action multi-input, SOCD & sv_cheats compliance checks
	// Evaluate each distinct key-event action independently so press vs release or state1 vs state2 never cross-contaminate!
	appendCompliance := func(scopeLabel string, actionStr string) {
		issues := CheckActionCompliance(actionStr, combinedAliases)
		for _, iss := range issues {
			sev := iss.Severity
			msg := iss.Message
			if scopeLabel != "" {
				msg = scopeLabel + "：" + msg
			}
			if (iss.Code == ComplianceCodeMultiInput || iss.Code == ComplianceCodeSOCD) && allowOfflineRestricted {
				sev = "warning"
				msg += "（已选择仅本地跑图用）"
			}
			diags = append(diags, ScriptDiagnostic{
				Code:     iss.Code,
				Severity: sev,
				Message:  msg,
				Details:  iss.MatchedCommands,
			})
		}
	}

	switch compiled.Kind {
	case ScriptKindMacro:
		appendCompliance("", strings.Join(compiled.Commands, "; "))
	case ScriptKindHoldRelease:
		appendCompliance("按下时", strings.Join(compiled.PressCommands, "; "))
		appendCompliance("松开时", strings.Join(compiled.ReleaseCommands, "; "))
	case ScriptKindStateMachine:
		for _, st := range compiled.States {
			appendCompliance("模式「"+st.Label+"」", strings.Join(st.Commands, "; "))
		}
	case ScriptKindToggle, ScriptKindIncrementVar, ScriptKindMultVar:
		appendCompliance("", compiled.Convar)
	}

	return compiled, pairs, diags
}

// extractSyncCallTargets returns alias names synchronously invoked by body,
// intentionally excluding delayed redefinition statements (`alias <name> <next>`) and `bind`/`unbind`.
func extractSyncCallTargets(body string, aliases map[string]AliasEntry) []string {
	var targets []string
	seen := make(map[string]bool)
	for _, stmt := range SplitCFGStatements(body) {
		toks := TokenizeCFGStatement(stmt)
		if len(toks) == 0 {
			continue
		}
		head := strings.ToLower(strings.TrimSpace(toks[0]))
		if head == "" || head == "alias" || head == "bind" || head == "unbind" || head == "bindtoggle" {
			continue
		}
		if _, isAlias := aliases[head]; isAlias && !seen[head] {
			seen[head] = true
			targets = append(targets, head)
		}
	}
	return targets
}

func detectSyncAliasCycle(candidatePairs []compiledAliasPair, aliases map[string]AliasEntry) []string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	color := make(map[string]int)
	var stack []string
	var foundCycle []string

	var dfs func(node string) bool
	dfs = func(node string) bool {
		color[node] = gray
		stack = append(stack, node)
		entry, ok := aliases[node]
		if ok {
			for _, next := range extractSyncCallTargets(entry.Body, aliases) {
				if color[next] == gray {
					idx := 0
					for i, s := range stack {
						if s == next {
							idx = i
							break
						}
					}
					foundCycle = append([]string{}, stack[idx:]...)
					foundCycle = append(foundCycle, next)
					return true
				}
				if color[next] == white && dfs(next) {
					return true
				}
			}
		}
		stack = stack[:len(stack)-1]
		color[node] = black
		return false
	}

	for _, p := range candidatePairs {
		start := strings.ToLower(p.Name)
		if color[start] == white && dfs(start) {
			return foundCycle
		}
	}
	return nil
}

func measureMaxSyncCallDepth(candidatePairs []compiledAliasPair, aliases map[string]AliasEntry) int {
	memo := make(map[string]int)
	var depthOf func(node string, visited map[string]bool) int
	depthOf = func(node string, visited map[string]bool) int {
		if v, ok := memo[node]; ok {
			return v
		}
		entry, ok := aliases[node]
		if !ok {
			return 0
		}
		best := 0
		for _, next := range extractSyncCallTargets(entry.Body, aliases) {
			if visited[next] {
				continue
			}
			d := 1 + depthOf(next, copyVisited(visited, next))
			if d > best {
				best = d
			}
		}
		memo[node] = best
		return best
	}

	maxD := 0
	for _, p := range candidatePairs {
		start := strings.ToLower(p.Name)
		if d := depthOf(start, map[string]bool{start: true}); d > maxD {
			maxD = d
		}
	}
	return maxD
}

func hasBlockingDiagnostic(diags []ScriptDiagnostic) (bool, string) {
	var errs []string
	for _, d := range diags {
		if d.Severity == "error" {
			errs = append(errs, d.Message)
		}
	}
	if len(errs) == 0 {
		return false, ""
	}
	return true, strings.Join(errs, "；")
}

// InspectManagedScripts reads game/csgo/cfg/autoexec.cfg, included exec sub-CFGs, and launch +exec
// targets without modifying disk, returning all managed scripts and handwritten alias conflicts.
func InspectManagedScripts(gameCFGDir, launchOptions string) (*ManagedScriptsState, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	launch := ParseLaunchOptions(launchOptions)

	state := &ManagedScriptsState{
		AutoexecInLaunchOptions: launch.HasAutoexec,
		Scripts:                 []ManagedScript{},
		Conflicts:               []HandwrittenAliasConflict{},
		HandwrittenAliases:      []HandwrittenAliasConflict{},
	}
	if resolvedDir == "" {
		return state, nil
	}

	autoexecPath := filepath.Join(resolvedDir, AutoexecFileName)
	state.AutoexecPath = autoexecPath

	data, err := os.ReadFile(autoexecPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil {
		state.AutoexecExists = true
		parsed := parseAutoexecScriptsState(string(data), resolvedDir)
		state.HasManagedBlock = parsed.hasBlock
		state.MalformedBlock = parsed.malformed
		state.Scripts = parsed.scripts
		state.HandwrittenAliases = parsed.handwritten
	}

	// Scan launch-option `+exec <other>.cfg` files (run after autoexec.cfg, so overrides = true)
	if len(launch.Execs) > 0 {
		var realCFGDir string
		var realChecked bool
		visited := make(map[string]bool)
		if absAuto, absErr := filepath.Abs(autoexecPath); absErr == nil {
			visited[strings.ToLower(filepath.Clean(absAuto))] = true
		}
		for _, lx := range launch.Execs {
			if isAutoexecTarget(lx.Target) {
				continue
			}
			scanIncludedCFGForAliases(
				resolvedDir,
				&realCFGDir,
				&realChecked,
				lx.Target,
				ConflictPosLaunchExec,
				true,
				1,
				visited,
				&state.HandwrittenAliases,
			)
		}
	}

	state.Conflicts = filterActiveAliasConflicts(state.Scripts, state.HandwrittenAliases, state.HasManagedBlock)
	return state, nil
}

func parseAutoexecScriptsState(text string, gameCFGDir string) parsedAutoexecScripts {
	lines, _, _, _ := SplitLinesWithMeta(text)
	start, end, malformed := findManagedScriptsBlock(lines)
	hasBlock := !malformed && start >= 0 && end > start

	var scripts []ManagedScript
	if hasBlock {
		scripts = parseManagedScriptsBlock(lines[start+1:end], start+2)
	} else {
		scripts = []ManagedScript{}
	}

	handwritten := make([]HandwrittenAliasConflict, 0)
	type pendingExec struct {
		target   string
		afterBlk bool
	}
	var execQueue []pendingExec

	for i, rawLine := range lines {
		if hasBlock && i >= start && i <= end {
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

			if stmt.Kind == StmtAlias && len(stmt.Args) >= 1 {
				name := strings.TrimSpace(stmt.Args[0])
				body := ""
				if len(stmt.Args) >= 2 {
					body = strings.Join(stmt.Args[1:], " ")
				}
				if name != "" {
					handwritten = append(handwritten, HandwrittenAliasConflict{
						AliasName:  name,
						Body:       body,
						SourceFile: AutoexecFileName,
						Line:       lineNum,
						Raw:        stmt.Raw,
						Position:   pos,
						Overrides:  overrides,
					})
				}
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

	if gameCFGDir != "" && len(execQueue) > 0 {
		var realCFGDir string
		var realChecked bool
		visited := make(map[string]bool)
		if absAuto, err := filepath.Abs(filepath.Join(gameCFGDir, AutoexecFileName)); err == nil {
			visited[strings.ToLower(filepath.Clean(absAuto))] = true
		}
		for _, item := range execQueue {
			scanIncludedCFGForAliases(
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

	return parsedAutoexecScripts{
		hasBlock:    hasBlock,
		malformed:   malformed,
		scripts:     scripts,
		handwritten: handwritten,
	}
}

func scanIncludedCFGForAliases(
	cfgDir string,
	realCFGDir *string,
	realChecked *bool,
	rawTarget string,
	position string,
	overrides bool,
	depth int,
	visited map[string]bool,
	out *[]HandwrittenAliasConflict,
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
		if stmt.Kind == StmtAlias && len(stmt.Args) >= 1 {
			name := strings.TrimSpace(stmt.Args[0])
			body := ""
			if len(stmt.Args) >= 2 {
				body = strings.Join(stmt.Args[1:], " ")
			}
			if name != "" {
				*out = append(*out, HandwrittenAliasConflict{
					AliasName:  name,
					Body:       body,
					SourceFile: relSlash,
					Line:       stmt.Line,
					Raw:        stmt.Raw,
					Position:   position,
					Overrides:  overrides,
				})
			}
			continue
		}
		if stmt.Kind == StmtExec && len(stmt.Args) >= 1 {
			scanIncludedCFGForAliases(cfgDir, realCFGDir, realChecked, stmt.Args[0], position, overrides, depth+1, visited, out)
		}
	}
}

func filterActiveAliasConflicts(scripts []ManagedScript, handwritten []HandwrittenAliasConflict, hasBlock bool) []HandwrittenAliasConflict {
	if !hasBlock || len(handwritten) == 0 {
		return []HandwrittenAliasConflict{}
	}
	managedSet := make(map[string]bool)
	for _, s := range scripts {
		for _, a := range s.GeneratedAliases {
			managedSet[strings.ToLower(a)] = true
		}
	}
	out := make([]HandwrittenAliasConflict, 0)
	for _, h := range handwritten {
		if managedSet[strings.ToLower(strings.TrimSpace(h.AliasName))] {
			out = append(out, h)
		}
	}
	return out
}

// parseManagedScriptsBlock restores ManagedScripts losslessly from `// @cs2b-script {...}` sections,
// falling back to logic.go inference if the user hand-edited lines inside the managed block.
func parseManagedScriptsBlock(blockBody []string, firstLineNum int) []ManagedScript {
	type rawGroup struct {
		meta    *managedScriptMeta
		line    int
		aliases []AliasEntry
	}

	var groups []*rawGroup
	var current *rawGroup

	for i, rawLine := range blockBody {
		trimmed := strings.TrimSpace(rawLine)
		lineNum := firstLineNum + i
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, ManagedScriptMetaPrefix) {
			jsonStr := strings.TrimSpace(strings.TrimPrefix(trimmed, ManagedScriptMetaPrefix))
			var meta managedScriptMeta
			if err := json.Unmarshal([]byte(jsonStr), &meta); err == nil && strings.TrimSpace(meta.ID) != "" {
				current = &rawGroup{meta: &meta, line: lineNum}
				groups = append(groups, current)
				continue
			}
		}

		clean := StripCFGLineComment(rawLine)
		if clean == "" {
			continue
		}
		for _, stmtText := range SplitCFGStatements(clean) {
			toks := TokenizeCFGStatement(stmtText)
			if len(toks) < 2 || !strings.EqualFold(toks[0], "alias") {
				continue
			}
			aName := strings.TrimSpace(toks[1])
			aBody := strings.Join(toks[2:], " ")
			if aName == "" {
				continue
			}
			if current == nil {
				current = &rawGroup{line: lineNum}
				groups = append(groups, current)
			}
			current.aliases = append(current.aliases, AliasEntry{
				Name:       aName,
				Body:       aBody,
				Source:     SourceAutoexec,
				SourceFile: AutoexecFileName,
				Line:       lineNum,
			})
		}
	}

	scripts := make([]ManagedScript, 0, len(groups))
	for _, g := range groups {
		if len(g.aliases) == 0 {
			continue
		}
		if g.meta != nil {
			if restored, ok := restoreScriptFromGroup(*g.meta, g.aliases, g.line); ok {
				scripts = append(scripts, restored)
				continue
			}
		}
		// Fallback inference for hand-edited lines inside the managed block
		scripts = append(scripts, inferScriptsFromUnannotatedAliases(g.aliases)...)
	}
	return scripts
}

func expandChunkedBody(body string, localMap map[string]AliasEntry, depth int) []string {
	if depth > 4 {
		return nonEmptyStatements(body)
	}
	var out []string
	for _, stmt := range nonEmptyStatements(body) {
		toks := TokenizeCFGStatement(stmt)
		if len(toks) == 1 {
			if sub, ok := localMap[strings.ToLower(toks[0])]; ok {
				out = append(out, expandChunkedBody(sub.Body, localMap, depth+1)...)
				continue
			}
		}
		out = append(out, stmt)
	}
	return out
}

func restoreScriptFromGroup(meta managedScriptMeta, aliases []AliasEntry, lineNum int) (ManagedScript, bool) {
	localMap := make(map[string]AliasEntry, len(aliases))
	for _, a := range aliases {
		localMap[strings.ToLower(a.Name)] = a
	}

	id := strings.TrimSpace(meta.ID)
	idLower := strings.ToLower(id)
	title := strings.TrimSpace(meta.Title)
	if title == "" {
		title = id
	}

	raw := ManagedScript{
		ID:    id,
		Title: title,
		Kind:  strings.ToLower(strings.TrimSpace(meta.Kind)),
		Line:  lineNum,
	}

	switch raw.Kind {
	case ScriptKindMacro:
		entry, ok := localMap[idLower]
		if !ok {
			return ManagedScript{}, false
		}
		raw.Commands = expandChunkedBody(entry.Body, localMap, 0)

	case ScriptKindHoldRelease:
		plusE, okP := localMap["+"+idLower]
		minusE, okM := localMap["-"+idLower]
		if !okP || !okM {
			return ManagedScript{}, false
		}
		raw.PressCommands = expandChunkedBody(plusE.Body, localMap, 0)
		raw.ReleaseCommands = expandChunkedBody(minusE.Body, localMap, 0)

	case ScriptKindToggle:
		entry, ok := localMap[idLower]
		if !ok {
			return ManagedScript{}, false
		}
		logic := parseDirectToggleLogic(entry.Body, AutoexecFileName)
		if logic == nil {
			return ManagedScript{}, false
		}
		raw.Convar = logic.Convar
		raw.Values = logic.Values

	case ScriptKindIncrementVar:
		entry, ok := localMap[idLower]
		if !ok {
			return ManagedScript{}, false
		}
		logic := parseDirectIncrementVarLogic(entry.Body, AutoexecFileName)
		if logic == nil {
			return ManagedScript{}, false
		}
		raw.Convar = logic.Convar
		raw.Min = logic.Min
		raw.Max = logic.Max
		raw.Step = logic.Delta

	case ScriptKindMultVar:
		entry, ok := localMap[idLower]
		if !ok {
			return ManagedScript{}, false
		}
		logic := parseDirectMultVarLogic(entry.Body, AutoexecFileName)
		if logic == nil {
			return ManagedScript{}, false
		}
		raw.Convar = logic.Convar
		raw.Min = logic.Min
		raw.Max = logic.Max
		raw.Step = logic.Factor

	case ScriptKindStateMachine:
		logic := analyzeBindingLogicWithIndex("", id, AutoexecFileName, localMap)
		if logic == nil || logic.Kind != LogicKindStateMachine || len(logic.Steps) < 2 {
			return ManagedScript{}, false
		}
		states := make([]ManagedScriptStateStep, 0, len(logic.Steps))
		for i, step := range logic.Steps {
			lbl := step.Label
			if i < len(meta.StateLabels) && strings.TrimSpace(meta.StateLabels[i]) != "" {
				lbl = strings.TrimSpace(meta.StateLabels[i])
			}
			var cmds []string
			for _, c := range step.Commands {
				cmds = append(cmds, expandChunkedBody(c, localMap, 0)...)
			}
			states = append(states, ManagedScriptStateStep{
				Label:    lbl,
				Commands: cmds,
			})
		}
		raw.States = states

	default:
		return ManagedScript{}, false
	}

	compiled, _, err := CompileManagedScript(raw)
	if err != nil {
		return ManagedScript{}, false
	}
	compiled.Line = lineNum
	return compiled, true
}

func inferScriptsFromUnannotatedAliases(aliases []AliasEntry) []ManagedScript {
	localMap := make(map[string]AliasEntry, len(aliases))
	for _, a := range aliases {
		localMap[strings.ToLower(a.Name)] = a
	}

	consumed := make(map[string]bool)
	out := make([]ManagedScript, 0)

	// First infer structured standalone logic (hold_release, state_machine, toggle, incrementvar, multvar)
	standalone := AnalyzeStandaloneAliases(localMap, nil)
	keys := make([]string, 0, len(standalone))
	for k := range standalone {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		if consumed[k] {
			continue
		}
		logic := standalone[k]
		entry := localMap[k]
		var candidate ManagedScript
		switch logic.Kind {
		case LogicKindHoldRelease:
			baseID := strings.TrimPrefix(logic.HoldAlias, "+")
			candidate = ManagedScript{
				ID:              baseID,
				Title:           baseID,
				Kind:            ScriptKindHoldRelease,
				PressCommands:   nonEmptyStatements(logic.HoldBody),
				ReleaseCommands: nonEmptyStatements(logic.ReleaseBody),
				Line:            entry.Line,
			}
		case LogicKindStateMachine:
			states := make([]ManagedScriptStateStep, 0, len(logic.Steps))
			for _, s := range logic.Steps {
				states = append(states, ManagedScriptStateStep{Label: s.Label, Commands: s.Commands})
			}
			candidate = ManagedScript{
				ID:     logic.DispatcherName,
				Title:  logic.DispatcherName,
				Kind:   ScriptKindStateMachine,
				States: states,
				Line:   entry.Line,
			}
		case LogicKindToggle:
			candidate = ManagedScript{
				ID:     entry.Name,
				Title:  entry.Name,
				Kind:   ScriptKindToggle,
				Convar: logic.Convar,
				Values: logic.Values,
				Line:   entry.Line,
			}
		case LogicKindIncrementVar:
			candidate = ManagedScript{
				ID:     entry.Name,
				Title:  entry.Name,
				Kind:   ScriptKindIncrementVar,
				Convar: logic.Convar,
				Min:    logic.Min,
				Max:    logic.Max,
				Step:   logic.Delta,
				Line:   entry.Line,
			}
		case LogicKindMultVar:
			candidate = ManagedScript{
				ID:     entry.Name,
				Title:  entry.Name,
				Kind:   ScriptKindMultVar,
				Convar: logic.Convar,
				Min:    logic.Min,
				Max:    logic.Max,
				Step:   logic.Factor,
				Line:   entry.Line,
			}
		}
		if compiled, _, err := CompileManagedScript(candidate); err == nil {
			compiled.Line = entry.Line
			out = append(out, compiled)
			consumed[k] = true
			for _, inv := range logic.InvolvedAliases {
				consumed[strings.ToLower(inv)] = true
			}
		}
	}

	// Remaining unconsumed aliases become plain macros
	for _, a := range aliases {
		kl := strings.ToLower(a.Name)
		if consumed[kl] || strings.HasPrefix(a.Name, "+") || strings.HasPrefix(a.Name, "-") {
			continue
		}
		candidate := ManagedScript{
			ID:       a.Name,
			Title:    a.Name,
			Kind:     ScriptKindMacro,
			Commands: nonEmptyStatements(a.Body),
			Line:     a.Line,
		}
		if compiled, _, err := CompileManagedScript(candidate); err == nil {
			compiled.Line = a.Line
			out = append(out, compiled)
			consumed[kl] = true
		}
	}

	return out
}

func renderManagedScriptsBlock(scripts []ManagedScript) []string {
	lines := make([]string, 0, len(scripts)*4+2)
	lines = append(lines, ManagedScriptsStartMarker)
	for i, s := range scripts {
		if i > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, s.RawLines...)
	}
	lines = append(lines, ManagedScriptsEndMarker)
	return lines
}

// spliceManagedScriptsBlock writes the scripts block strictly BEFORE the managed keybinds block
// (if present), or appends it cleanly at EOF if no managed keybinds block exists yet.
func spliceManagedScriptsBlock(lines []string, oldStart, oldEnd int, scripts []ManagedScript) []string {
	cleaned := stripBlockRange(lines, oldStart, oldEnd)
	if len(scripts) == 0 {
		for len(cleaned) > 0 && strings.TrimSpace(cleaned[len(cleaned)-1]) == "" {
			cleaned = cleaned[:len(cleaned)-1]
		}
		return cleaned
	}

	block := renderManagedScriptsBlock(scripts)
	kbStart, _, kbMalformed := findManagedKeybindsBlock(cleaned)
	if !kbMalformed && kbStart >= 0 {
		// Insert strictly BEFORE the managed keybinds block
		before := make([]string, kbStart)
		copy(before, cleaned[:kbStart])
		for len(before) > 0 && strings.TrimSpace(before[len(before)-1]) == "" {
			before = before[:len(before)-1]
		}
		after := cleaned[kbStart:]
		out := make([]string, 0, len(before)+len(block)+len(after)+2)
		out = append(out, before...)
		if len(before) > 0 {
			out = append(out, "")
		}
		out = append(out, block...)
		out = append(out, "")
		out = append(out, after...)
		return out
	}

	for len(cleaned) > 0 && strings.TrimSpace(cleaned[len(cleaned)-1]) == "" {
		cleaned = cleaned[:len(cleaned)-1]
	}
	if len(cleaned) > 0 {
		cleaned = append(cleaned, "")
	}
	return append(cleaned, block...)
}

func upsertManagedScript(scripts []ManagedScript, next ManagedScript, previousID string) []ManagedScript {
	targetID := strings.TrimSpace(previousID)
	if targetID == "" {
		targetID = next.ID
	}
	for i := range scripts {
		if strings.EqualFold(scripts[i].ID, targetID) || strings.EqualFold(scripts[i].ID, next.ID) {
			scripts[i] = next
			return scripts
		}
	}
	return append(scripts, next)
}

func removeManagedScript(scripts []ManagedScript, id string) ([]ManagedScript, *ManagedScript) {
	out := make([]ManagedScript, 0, len(scripts))
	var removed *ManagedScript
	for i := range scripts {
		if strings.EqualFold(scripts[i].ID, id) {
			cp := scripts[i]
			removed = &cp
			continue
		}
		out = append(out, scripts[i])
	}
	return out, removed
}

func diffManagedScripts(before map[string]ManagedScript, after []ManagedScript) []logger.LogChange {
	changes := make([]logger.LogChange, 0)
	afterByLower := make(map[string]ManagedScript, len(after))
	for _, cur := range after {
		kl := strings.ToLower(cur.ID)
		afterByLower[kl] = cur
		prev, existed := before[kl]
		if !existed {
			changes = append(changes, logger.LogChange{
				Kind:     "script",
				Action:   "add",
				Key:      cur.EntryAction,
				NewValue: fmt.Sprintf("%s (%s)", cur.Title, cur.Kind),
				Note:     "写入 autoexec.cfg 脚本区",
			})
		} else if strings.Join(prev.RawLines, "\n") != strings.Join(cur.RawLines, "\n") {
			changes = append(changes, logger.LogChange{
				Kind:     "script",
				Action:   "replace",
				Key:      cur.EntryAction,
				OldValue: fmt.Sprintf("%s (%s)", prev.Title, prev.Kind),
				NewValue: fmt.Sprintf("%s (%s)", cur.Title, cur.Kind),
				Note:     "写入 autoexec.cfg 脚本区",
			})
		}
	}
	for kl, prev := range before {
		if _, still := afterByLower[kl]; !still {
			changes = append(changes, logger.LogChange{
				Kind:     "script",
				Action:   "remove",
				Key:      prev.EntryAction,
				OldValue: fmt.Sprintf("%s (%s)", prev.Title, prev.Kind),
				Note:     "已从 autoexec.cfg 脚本区移出",
			})
		}
	}
	return changes
}

// ApplyManagedScriptText applies a ManagedScriptMutation purely in memory against existing
// autoexec.cfg content, validating static rules and optionally updating the managed keybinds block
// in the same atomic text transformation.
func ApplyManagedScriptText(existingText string, gameCFGDir string, req ManagedScriptMutation) (string, *ManagedScriptWriteReport, error) {
	lines, eol, trailingNewline, bom := SplitLinesWithMeta(existingText)
	start, end, malformed := findManagedScriptsBlock(lines)
	if malformed {
		return "", nil, ErrMalformedManagedScriptBlock
	}

	parsed := parseAutoexecScriptsState(existingText, gameCFGDir)
	beforeMap := make(map[string]ManagedScript, len(parsed.scripts))
	var previousEntryAction string
	for _, s := range parsed.scripts {
		beforeMap[strings.ToLower(s.ID)] = s
		if req.PreviousID != "" && strings.EqualFold(s.ID, req.PreviousID) {
			previousEntryAction = s.EntryAction
		}
	}

	compiled, _, diags := ValidateManagedScript(
		req.Script,
		parsed.scripts,
		req.PreviousID,
		parsed.handwritten,
		req.AllowOfflineRestricted,
	)
	if blocked, errMsg := hasBlockingDiagnostic(diags); blocked {
		return "", &ManagedScriptWriteReport{
			Diagnostics: diags,
		}, errors.New(errMsg)
	}

	nextScripts := upsertManagedScript(append([]ManagedScript{}, parsed.scripts...), compiled, req.PreviousID)
	finalLines := spliceManagedScriptsBlock(lines, start, end, nextScripts)
	if existingText == "" {
		trailingNewline = true
	}
	updatedText := JoinLinesWithMeta(finalLines, eol, trailingNewline, bom)

	var boundKeysAffected []string
	allChanges := diffManagedScripts(beforeMap, nextScripts)

	// If renaming or changing kind changed EntryAction, keep existing managed binds referencing it in sync!
	if previousEntryAction != "" && !strings.EqualFold(previousEntryAction, compiled.EntryAction) {
		kbParsed := parseAutoexecManagedState(updatedText, gameCFGDir)
		if kbParsed.hasBlock && !kbParsed.malformed {
			for _, kb := range kbParsed.entries {
				if !kb.IsUnbound && strings.EqualFold(strings.TrimSpace(kb.Action), previousEntryAction) {
					nextText, kbReport, kbErr := ApplyManagedKeybindText(updatedText, ManagedKeybindMutation{
						Mode:        ManagedKeybindModeUpsert,
						Key:         kb.RawKey,
						Action:      compiled.EntryAction,
						PreviousKey: kb.RawKey,
					})
					if kbErr != nil {
						return "", nil, kbErr
					}
					updatedText = nextText
					boundKeysAffected = append(boundKeysAffected, kb.RawKey)
					allChanges = append(allChanges, kbReport.Changes...)
				}
			}
		}
	}

	// Optional same-transaction keybind creation/update
	if strings.TrimSpace(req.BindKey) != "" {
		kbMut := ManagedKeybindMutation{
			Mode:              ManagedKeybindModeUpsert,
			Key:               strings.TrimSpace(req.BindKey),
			Action:            compiled.EntryAction,
			PreviousKey:       strings.TrimSpace(req.UnbindOldKey),
			UnbindPreviousKey: strings.TrimSpace(req.UnbindOldKey) != "",
		}
		nextText, kbReport, kbErr := ApplyManagedKeybindText(updatedText, kbMut)
		if kbErr != nil {
			return "", nil, kbErr
		}
		updatedText = nextText
		boundKeysAffected = append(boundKeysAffected, kbMut.Key)
		allChanges = append(allChanges, kbReport.Changes...)
	}

	reparsed := parseAutoexecScriptsState(updatedText, gameCFGDir)
	report := &ManagedScriptWriteReport{
		ScriptCount:       len(reparsed.scripts),
		RemovedBlock:      len(reparsed.scripts) == 0,
		Scripts:           reparsed.scripts,
		Conflicts:         filterActiveAliasConflicts(reparsed.scripts, reparsed.handwritten, reparsed.hasBlock),
		Diagnostics:       diags,
		BoundKeysAffected: collectUniqueNonEmpty(boundKeysAffected...),
		Changes:           allChanges,
	}
	if report.BoundKeysAffected == nil {
		report.BoundKeysAffected = []string{}
	}
	return updatedText, report, nil
}

// SaveManagedScriptFile atomically persists a ManagedScriptMutation into game/csgo/cfg/autoexec.cfg.
func SaveManagedScriptFile(gameCFGDir string, req ManagedScriptMutation) (*ManagedScriptWriteReport, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	if resolvedDir == "" {
		return nil, errors.New("未定位到 CS2 配置目录（game/csgo/cfg）")
	}
	autoexecPath := filepath.Join(resolvedDir, AutoexecFileName)

	existingBytes, err := os.ReadFile(autoexecPath)
	created := false
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			created = true
			existingBytes = nil
		} else {
			return nil, err
		}
	}

	updatedText, report, err := ApplyManagedScriptText(string(existingBytes), resolvedDir, req)
	if err != nil {
		return report, err
	}

	writeRes, err := atomicfile.Write(autoexecPath, []byte(updatedText), atomicfile.Options{Backup: !created})
	if err != nil {
		return nil, err
	}

	report.AutoexecPath = autoexecPath
	report.BackupPath = writeRes.BackupPath
	report.Created = created
	return report, nil
}

// DeleteManagedScriptText removes one managed script in memory (optionally removing managed keybinds targeting it).
func DeleteManagedScriptText(existingText string, gameCFGDir string, req ManagedScriptDeleteRequest) (string, *ManagedScriptWriteReport, error) {
	id := strings.TrimSpace(req.ID)
	if id == "" {
		return "", nil, errors.New("要删除的脚本标识不能为空")
	}

	lines, eol, trailingNewline, bom := SplitLinesWithMeta(existingText)
	start, end, malformed := findManagedScriptsBlock(lines)
	if malformed {
		return "", nil, ErrMalformedManagedScriptBlock
	}
	if start < 0 {
		return existingText, &ManagedScriptWriteReport{
			Scripts:           []ManagedScript{},
			Conflicts:         []HandwrittenAliasConflict{},
			Diagnostics:       []ScriptDiagnostic{},
			BoundKeysAffected: []string{},
			Changes:           []logger.LogChange{},
		}, nil
	}

	parsed := parseAutoexecScriptsState(existingText, gameCFGDir)
	beforeMap := make(map[string]ManagedScript, len(parsed.scripts))
	for _, s := range parsed.scripts {
		beforeMap[strings.ToLower(s.ID)] = s
	}

	nextScripts, removed := removeManagedScript(parsed.scripts, id)
	if removed == nil {
		return existingText, &ManagedScriptWriteReport{
			ScriptCount:       len(parsed.scripts),
			Scripts:           parsed.scripts,
			Conflicts:         filterActiveAliasConflicts(parsed.scripts, parsed.handwritten, parsed.hasBlock),
			Diagnostics:       []ScriptDiagnostic{},
			BoundKeysAffected: []string{},
			Changes:           []logger.LogChange{},
		}, nil
	}

	finalLines := spliceManagedScriptsBlock(lines, start, end, nextScripts)
	updatedText := JoinLinesWithMeta(finalLines, eol, trailingNewline, bom)

	var boundKeysAffected []string
	allChanges := diffManagedScripts(beforeMap, nextScripts)

	if req.RemoveBoundKeybinds {
		kbParsed := parseAutoexecManagedState(updatedText, gameCFGDir)
		if kbParsed.hasBlock && !kbParsed.malformed {
			for _, kb := range kbParsed.entries {
				if !kb.IsUnbound && strings.EqualFold(strings.TrimSpace(kb.Action), removed.EntryAction) {
					nextText, kbReport, kbErr := ApplyManagedKeybindText(updatedText, ManagedKeybindMutation{
						Mode: ManagedKeybindModeRemove,
						Key:  kb.RawKey,
					})
					if kbErr != nil {
						return "", nil, kbErr
					}
					updatedText = nextText
					boundKeysAffected = append(boundKeysAffected, kb.RawKey)
					allChanges = append(allChanges, kbReport.Changes...)
				}
			}
		}
	}

	reparsed := parseAutoexecScriptsState(updatedText, gameCFGDir)
	report := &ManagedScriptWriteReport{
		ScriptCount:       len(reparsed.scripts),
		RemovedBlock:      len(reparsed.scripts) == 0,
		Scripts:           reparsed.scripts,
		Conflicts:         filterActiveAliasConflicts(reparsed.scripts, reparsed.handwritten, reparsed.hasBlock),
		Diagnostics:       []ScriptDiagnostic{},
		BoundKeysAffected: collectUniqueNonEmpty(boundKeysAffected...),
		Changes:           allChanges,
	}
	if report.BoundKeysAffected == nil {
		report.BoundKeysAffected = []string{}
	}
	return updatedText, report, nil
}

// DeleteManagedScriptFile atomically removes a managed script from game/csgo/cfg/autoexec.cfg.
func DeleteManagedScriptFile(gameCFGDir string, req ManagedScriptDeleteRequest) (*ManagedScriptWriteReport, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	if resolvedDir == "" {
		return nil, errors.New("未定位到 CS2 配置目录（game/csgo/cfg）")
	}
	autoexecPath := filepath.Join(resolvedDir, AutoexecFileName)
	existingBytes, err := os.ReadFile(autoexecPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ManagedScriptWriteReport{
				AutoexecPath:      autoexecPath,
				Scripts:           []ManagedScript{},
				Conflicts:         []HandwrittenAliasConflict{},
				Diagnostics:       []ScriptDiagnostic{},
				BoundKeysAffected: []string{},
				Changes:           []logger.LogChange{},
			}, nil
		}
		return nil, err
	}

	updatedText, report, err := DeleteManagedScriptText(string(existingBytes), resolvedDir, req)
	if err != nil {
		return nil, err
	}
	report.AutoexecPath = autoexecPath
	if len(report.Changes) == 0 {
		return report, nil
	}

	writeRes, err := atomicfile.Write(autoexecPath, []byte(updatedText), atomicfile.Options{Backup: true})
	if err != nil {
		return nil, err
	}
	report.BackupPath = writeRes.BackupPath
	return report, nil
}

// ClearManagedScriptsText removes the entire managed scripts block in memory.
func ClearManagedScriptsText(existingText string, gameCFGDir string, removeBoundKeybinds bool) (string, *ManagedScriptWriteReport, error) {
	lines, eol, trailingNewline, bom := SplitLinesWithMeta(existingText)
	start, end, malformed := findManagedScriptsBlock(lines)
	if malformed {
		return "", nil, ErrMalformedManagedScriptBlock
	}
	if start < 0 {
		return existingText, &ManagedScriptWriteReport{
			Scripts:           []ManagedScript{},
			Conflicts:         []HandwrittenAliasConflict{},
			Diagnostics:       []ScriptDiagnostic{},
			BoundKeysAffected: []string{},
			Changes:           []logger.LogChange{},
		}, nil
	}

	parsed := parseAutoexecScriptsState(existingText, gameCFGDir)
	beforeMap := make(map[string]ManagedScript, len(parsed.scripts))
	clearedActions := make(map[string]bool, len(parsed.scripts))
	for _, s := range parsed.scripts {
		beforeMap[strings.ToLower(s.ID)] = s
		clearedActions[strings.ToLower(s.EntryAction)] = true
	}

	finalLines := spliceManagedScriptsBlock(lines, start, end, nil)
	updatedText := JoinLinesWithMeta(finalLines, eol, trailingNewline, bom)

	var boundKeysAffected []string
	allChanges := diffManagedScripts(beforeMap, nil)

	if removeBoundKeybinds && len(clearedActions) > 0 {
		kbParsed := parseAutoexecManagedState(updatedText, gameCFGDir)
		if kbParsed.hasBlock && !kbParsed.malformed {
			for _, kb := range kbParsed.entries {
				if !kb.IsUnbound && clearedActions[strings.ToLower(strings.TrimSpace(kb.Action))] {
					nextText, kbReport, kbErr := ApplyManagedKeybindText(updatedText, ManagedKeybindMutation{
						Mode: ManagedKeybindModeRemove,
						Key:  kb.RawKey,
					})
					if kbErr != nil {
						return "", nil, kbErr
					}
					updatedText = nextText
					boundKeysAffected = append(boundKeysAffected, kb.RawKey)
					allChanges = append(allChanges, kbReport.Changes...)
				}
			}
		}
	}

	report := &ManagedScriptWriteReport{
		ScriptCount:       0,
		RemovedBlock:      true,
		Scripts:           []ManagedScript{},
		Conflicts:         []HandwrittenAliasConflict{},
		Diagnostics:       []ScriptDiagnostic{},
		BoundKeysAffected: collectUniqueNonEmpty(boundKeysAffected...),
		Changes:           allChanges,
	}
	if report.BoundKeysAffected == nil {
		report.BoundKeysAffected = []string{}
	}
	return updatedText, report, nil
}

// ClearManagedScriptsFile atomically strips the managed scripts block from game/csgo/cfg/autoexec.cfg.
func ClearManagedScriptsFile(gameCFGDir string, removeBoundKeybinds bool) (*ManagedScriptWriteReport, error) {
	resolvedDir := ResolveGameCFGDir(gameCFGDir)
	if resolvedDir == "" {
		return nil, errors.New("未定位到 CS2 配置目录（game/csgo/cfg）")
	}
	autoexecPath := filepath.Join(resolvedDir, AutoexecFileName)
	existingBytes, err := os.ReadFile(autoexecPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &ManagedScriptWriteReport{
				AutoexecPath:      autoexecPath,
				Scripts:           []ManagedScript{},
				Conflicts:         []HandwrittenAliasConflict{},
				Diagnostics:       []ScriptDiagnostic{},
				BoundKeysAffected: []string{},
				Changes:           []logger.LogChange{},
			}, nil
		}
		return nil, err
	}

	updatedText, report, err := ClearManagedScriptsText(string(existingBytes), resolvedDir, removeBoundKeybinds)
	if err != nil {
		return nil, err
	}
	report.AutoexecPath = autoexecPath
	if !report.RemovedBlock {
		return report, nil
	}

	writeRes, err := atomicfile.Write(autoexecPath, []byte(updatedText), atomicfile.Options{Backup: true})
	if err != nil {
		return nil, err
	}
	report.BackupPath = writeRes.BackupPath
	return report, nil
}
