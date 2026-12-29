package vcfg

import (
	"fmt"
	"sort"
	"strings"
)

// Compliance issue codes shared between Config Doctor and Managed Script static analysis.
const (
	ComplianceCodeMultiInput = "restricted_multi_input"
	ComplianceCodeSOCD       = "restricted_socd"
	ComplianceCodeCheatCmd   = "cheat_command"
)

const (
	// DefaultComplianceExpandDepth bounds recursive alias expansion for safety checks.
	DefaultComplianceExpandDepth = 8
)

// RestrictedMultiInputBaseActions lists the 24 official CS2 input actions restricted from
// multi-input binds since Valve's August 19, 2024 release notes (`cl_allow_multi_input_binds`),
// plus legacy CS:GO aliases (`moveleft`, `moveright`, `speed`) that players still carry over.
var RestrictedMultiInputBaseActions = map[string]bool{
	"sprint":      true,
	"reload":      true,
	"attack":      true,
	"attack2":     true,
	"turnleft":    true,
	"turnright":   true,
	"turnup":      true,
	"turndown":    true,
	"forward":     true,
	"back":        true,
	"left":        true,
	"right":       true,
	"moveup":      true,
	"movedown":    true,
	"klook":       true,
	"use":         true,
	"jump":        true,
	"duck":        true,
	"strafe":      true,
	"zoom":        true,
	"yaw":         true,
	"pitch":       true,
	"forwardback": true,
	"rightleft":   true,
	// Legacy CS:GO movement names still encountered in migrated configs
	"moveleft":  true,
	"moveright": true,
	"speed":     true,
}

// knownCheatScriptCommands covers high-risk sv_cheats-protected commands commonly pasted into
// practice scripts that silently fail or get blocked on official CS2 servers.
var knownCheatScriptCommands = map[string]bool{
	"exec_async":                 true,
	"cl_allow_multi_input_binds": true,
	"reset_gameconvars":          true,
	"sv_cheats":                  true,
	"noclip":                     true,
	"god":                        true,
	"gods":                       true,
	"buddha":                     true,
	"impulse":                    true,
	"thirdperson":                true,
	"ent_fire":                   true,
	"ent_create":                 true,
	"r_drawothermodels":          true,
	"mat_wireframe":              true,
	"host_timescale":             true,
	"sv_rethrow_last_grenade":    true,
}

// ComplianceIssue represents one Valve anti-automation or cheat-protection finding on an action.
type ComplianceIssue struct {
	Code            string   `json:"code"`
	Severity        string   `json:"severity"`
	Message         string   `json:"message"`
	MatchedCommands []string `json:"matched_commands,omitempty"`
}

// ExpandActionCommands recursively expands semicolon-separated statements and invoked aliases
// up to maxDepth (defaulting to DefaultComplianceExpandDepth if <= 0), returning the lowercase
// set of invoked head command tokens. Cycle-safe via per-branch visited tracking.
func ExpandActionCommands(action string, aliases map[string]AliasEntry, maxDepth int) map[string]bool {
	if maxDepth <= 0 {
		maxDepth = DefaultComplianceExpandDepth
	}
	aliasIndex := buildAliasIndex(aliases)
	return expandActionCommandsWithIndex(action, aliasIndex, 0, maxDepth, map[string]bool{})
}

func expandActionCommandsWithIndex(action string, aliasIndex map[string]AliasEntry, depth, maxDepth int, visited map[string]bool) map[string]bool {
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
		if depth < maxDepth && !visited[cmd] {
			if a, ok := aliasIndex[cmd]; ok && strings.TrimSpace(a.Body) != "" {
				nextVisited := copyVisited(visited, cmd)
				for sub := range expandActionCommandsWithIndex(a.Body, aliasIndex, depth+1, maxDepth, nextVisited) {
					cmds[sub] = true
				}
			}
		}
	}
	return cmds
}

// DetectRestrictedMultiInput checks whether the expanded command set triggers >= 2 distinct
// Valve 2024-08-19 restricted base input actions (ignoring whether prefixed with + or -).
// Pressing & releasing the exact same single action (e.g. `+duck; -duck`) yields 1 base action
// and does NOT false-positive.
func DetectRestrictedMultiInput(cmds map[string]bool) []string {
	if len(cmds) == 0 {
		return nil
	}
	baseToRaw := make(map[string]string)
	for cmd := range cmds {
		trimmed := strings.ToLower(strings.TrimSpace(cmd))
		if trimmed == "" {
			continue
		}
		base := trimmed
		if strings.HasPrefix(base, "+") || strings.HasPrefix(base, "-") {
			base = base[1:]
		}
		if !RestrictedMultiInputBaseActions[base] {
			continue
		}
		// Prefer keeping '+' token when both '+' and '-' exist for clearer diagnostics
		if existing, ok := baseToRaw[base]; !ok || (strings.HasPrefix(trimmed, "+") && !strings.HasPrefix(existing, "+")) {
			baseToRaw[base] = trimmed
		}
	}
	if len(baseToRaw) < 2 {
		return nil
	}
	matched := make([]string, 0, len(baseToRaw))
	for _, raw := range baseToRaw {
		matched = append(matched, raw)
	}
	sort.Strings(matched)
	return matched
}

// DetectRestrictedSOCD checks whether an expanded command set mixes opposing directional
// movement inputs (Null-Bind / SOCD counter-strafe automation), which Valve kicks on official servers.
func DetectRestrictedSOCD(cmds map[string]bool) []string {
	if len(cmds) == 0 {
		return nil
	}
	var matched []string
	addPair := func(a, b string) {
		matched = append(matched, a, b)
	}
	if cmds["+forward"] && cmds["+back"] {
		addPair("+forward", "+back")
	} else if cmds["+forward"] && cmds["-back"] {
		addPair("+forward", "-back")
	} else if cmds["+back"] && cmds["-forward"] {
		addPair("+back", "-forward")
	}

	if cmds["+left"] && cmds["+right"] {
		addPair("+left", "+right")
	} else if cmds["+left"] && cmds["-right"] {
		addPair("+left", "-right")
	} else if cmds["+right"] && cmds["-left"] {
		addPair("+right", "-left")
	}

	if cmds["+moveleft"] && cmds["+moveright"] {
		addPair("+moveleft", "+moveright")
	} else if cmds["+moveleft"] && cmds["-moveright"] {
		addPair("+moveleft", "-moveright")
	} else if cmds["+moveright"] && cmds["-moveleft"] {
		addPair("+moveright", "-moveleft")
	}
	if len(matched) == 0 {
		return nil
	}
	return collectUniqueNonEmpty(matched...)
}

// DetectCheatScriptCommands returns sorted known sv_cheats-protected commands present in cmds.
func DetectCheatScriptCommands(cmds map[string]bool) []string {
	if len(cmds) == 0 {
		return nil
	}
	var out []string
	for cmd := range cmds {
		if knownCheatScriptCommands[strings.ToLower(strings.TrimSpace(cmd))] {
			out = append(out, cmd)
		}
	}
	sort.Strings(out)
	return out
}

// CheckActionCompliance runs SOCD, Valve 24-action multi-input, and cheat-command checks
// against a single executable action string (expanding referenced aliases).
func CheckActionCompliance(action string, aliases map[string]AliasEntry) []ComplianceIssue {
	cmds := ExpandActionCommands(action, aliases, DefaultComplianceExpandDepth)
	return CheckCommandsCompliance(cmds)
}

// CheckCommandsCompliance evaluates an already-expanded command set for Valve compliance issues.
func CheckCommandsCompliance(cmds map[string]bool) []ComplianceIssue {
	var issues []ComplianceIssue
	if socd := DetectRestrictedSOCD(cmds); len(socd) > 0 {
		issues = append(issues, ComplianceIssue{
			Code:            ComplianceCodeSOCD,
			Severity:        "error",
			Message:         fmt.Sprintf("同时操作了相反方向的移动（SOCD：%s），官服和 FACEIT 严禁使用，触发会被踢出对局。", strings.Join(socd, " + ")),
			MatchedCommands: socd,
		})
	}
	if multi := DetectRestrictedMultiInput(cmds); len(multi) > 0 {
		issues = append(issues, ComplianceIssue{
			Code:            ComplianceCodeMultiInput,
			Severity:        "error",
			Message:         fmt.Sprintf("一个键同时绑了多个受限动作（%s），官服会直接忽略（只在本地开 sv_cheats 1 跑图时能用）。", strings.Join(multi, " + ")),
			MatchedCommands: multi,
		})
	}
	if cheats := DetectCheatScriptCommands(cmds); len(cheats) > 0 {
		issues = append(issues, ComplianceIssue{
			Code:            ComplianceCodeCheatCmd,
			Severity:        "warning",
			Message:         fmt.Sprintf("里面有需要 sv_cheats 1 的指令（%s），只在本地跑图/自定义服有效，官服按了没反应。", strings.Join(cheats, "、")),
			MatchedCommands: cheats,
		})
	}
	return issues
}
