package vcfg

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// LogicKind constants classify structured interactive CS2 bind/alias logic.
const (
	LogicKindToggle       = "toggle"
	LogicKindIncrementVar = "incrementvar"
	LogicKindMultVar      = "multvar"
	LogicKindHoldRelease  = "hold_release"
	LogicKindStateMachine = "state_machine"
)

const (
	maxLogicAliasDepth   = 4
	maxStateMachineSteps = 16
	maxIncrementPreview  = 8
)

// LogicStep describes a single state, action phase, or transition within a BindingLogic card.
type LogicStep struct {
	Label      string   `json:"label"`
	AliasName  string   `json:"alias_name,omitempty"`
	Commands   []string `json:"commands"`
	NextTarget string   `json:"next_target,omitempty"`
	RawBody    string   `json:"raw_body,omitempty"`
}

// BindingLogic captures read-only structured analysis of toggle/bindtoggle, incrementvar,
// multvar, paired +foo/-foo hold-release aliases, and cyclic state-machine aliases.
type BindingLogic struct {
	Kind            string      `json:"kind"`
	Summary         string      `json:"summary"`
	Convar          string      `json:"convar,omitempty"`
	Values          []string    `json:"values,omitempty"`
	Min             string      `json:"min,omitempty"`
	Max             string      `json:"max,omitempty"`
	Delta           string      `json:"delta,omitempty"`
	Factor          string      `json:"factor,omitempty"`
	HoldAlias       string      `json:"hold_alias,omitempty"`
	ReleaseAlias    string      `json:"release_alias,omitempty"`
	HoldBody        string      `json:"hold_body,omitempty"`
	ReleaseBody     string      `json:"release_body,omitempty"`
	DispatcherName  string      `json:"dispatcher_name,omitempty"`
	IsCyclic        bool        `json:"is_cyclic"`
	Steps           []LogicStep `json:"steps"`
	SourceFiles     []string    `json:"source_files,omitempty"`
	InvolvedAliases []string    `json:"involved_aliases,omitempty"`
}

// AttachProfileLogic enriches every active binding in profile with read-only structured
// BindingLogic analysis (toggle, incrementvar, hold/release +foo/-foo, cyclic state machines).
func AttachProfileLogic(profile *ConfigProfile) {
	if profile == nil || len(profile.Bindings) == 0 {
		return
	}
	aliasIndex := buildAliasIndex(profile.Aliases)

	keys := make([]string, 0, len(profile.Bindings))
	for k := range profile.Bindings {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, k := range keys {
		entry := profile.Bindings[k]
		if entry.IsUnbound || strings.TrimSpace(entry.Action) == "" {
			continue
		}
		logic := analyzeBindingLogicWithIndex(entry.RawKey, entry.Action, entry.SourceFile, aliasIndex)
		if logic != nil {
			entry.Logic = logic
			profile.Bindings[k] = entry
		}
	}
}

// AnalyzeBindingLogic parses a single binding's action against an alias table into
// structured read-only BindingLogic, or returns nil for plain/simple binds.
func AnalyzeBindingLogic(bindKey, action string, aliases map[string]AliasEntry) *BindingLogic {
	return analyzeBindingLogicWithIndex(bindKey, action, "", buildAliasIndex(aliases))
}

// BindingLogicEqual compares two BindingLogic pointers by their effective runtime semantics
// (ignoring incidental metadata like source filenames).
func BindingLogicEqual(a, b *BindingLogic) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Kind != b.Kind ||
		!strings.EqualFold(a.Convar, b.Convar) ||
		a.Min != b.Min ||
		a.Max != b.Max ||
		a.Delta != b.Delta ||
		a.Factor != b.Factor ||
		!strings.EqualFold(a.HoldAlias, b.HoldAlias) ||
		!strings.EqualFold(a.ReleaseAlias, b.ReleaseAlias) ||
		strings.TrimSpace(a.HoldBody) != strings.TrimSpace(b.HoldBody) ||
		strings.TrimSpace(a.ReleaseBody) != strings.TrimSpace(b.ReleaseBody) ||
		!strings.EqualFold(a.DispatcherName, b.DispatcherName) ||
		a.IsCyclic != b.IsCyclic {
		return false
	}
	if len(a.Values) != len(b.Values) {
		return false
	}
	for i := range a.Values {
		if a.Values[i] != b.Values[i] {
			return false
		}
	}
	if len(a.Steps) != len(b.Steps) {
		return false
	}
	for i := range a.Steps {
		sa, sb := a.Steps[i], b.Steps[i]
		if !strings.EqualFold(sa.AliasName, sb.AliasName) ||
			!strings.EqualFold(sa.NextTarget, sb.NextTarget) ||
			len(sa.Commands) != len(sb.Commands) {
			return false
		}
		for j := range sa.Commands {
			if strings.TrimSpace(sa.Commands[j]) != strings.TrimSpace(sb.Commands[j]) {
				return false
			}
		}
	}
	return true
}

func buildAliasIndex(aliases map[string]AliasEntry) map[string]AliasEntry {
	index := make(map[string]AliasEntry, len(aliases))
	if len(aliases) == 0 {
		return index
	}
	names := make([]string, 0, len(aliases))
	for name := range aliases {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		entry := aliases[name]
		lower := strings.ToLower(strings.TrimSpace(name))
		if lower != "" {
			index[lower] = entry
		}
	}
	return index
}

func analyzeBindingLogicWithIndex(bindKey, action, bindSourceFile string, aliasIndex map[string]AliasEntry) *BindingLogic {
	trimmed := strings.TrimSpace(action)
	if trimmed == "" || trimmed == UnboundSentinel {
		return nil
	}

	// 1. Paired +foo / -foo hold-release custom aliases (direct single +foo bind only)
	if logic := parseHoldReleaseLogic(trimmed, bindSourceFile, aliasIndex); logic != nil {
		return logic
	}

	// 2. Cyclic state-machine aliases (dispatcher redefinition, wrapper alias, or key re-bind loop)
	if logic := parseStateMachineLogic(bindKey, trimmed, bindSourceFile, aliasIndex); logic != nil {
		return logic
	}

	// 3. Direct or alias-wrapped toggle
	if logic := resolveAcrossAliases(trimmed, bindSourceFile, aliasIndex, parseDirectToggleLogic); logic != nil {
		return logic
	}

	// 4. Direct or alias-wrapped incrementvar
	if logic := resolveAcrossAliases(trimmed, bindSourceFile, aliasIndex, parseDirectIncrementVarLogic); logic != nil {
		return logic
	}

	// 5. Direct or alias-wrapped multvar
	if logic := resolveAcrossAliases(trimmed, bindSourceFile, aliasIndex, parseDirectMultVarLogic); logic != nil {
		return logic
	}

	return nil
}

// AnalyzeStandaloneAliases inspects aliases not already represented by a bound BindingLogic
// (such as unbound paired +foo/-foo aliases or unbound state-machine dispatchers) and returns
// a map keyed by primary lowercase alias name.
func AnalyzeStandaloneAliases(aliases map[string]AliasEntry, covered map[string]bool) map[string]*BindingLogic {
	aliasIndex := buildAliasIndex(aliases)
	if len(aliasIndex) == 0 {
		return nil
	}
	seen := make(map[string]bool, len(covered))
	for k, v := range covered {
		if v {
			seen[strings.ToLower(strings.TrimSpace(k))] = true
		}
	}

	names := make([]string, 0, len(aliasIndex))
	for k := range aliasIndex {
		names = append(names, k)
	}
	sort.Strings(names)

	out := make(map[string]*BindingLogic)
	for _, lower := range names {
		if seen[lower] {
			continue
		}
		entry := aliasIndex[lower]
		logic := analyzeBindingLogicWithIndex("", entry.Name, entry.SourceFile, aliasIndex)
		if logic == nil {
			continue
		}
		out[lower] = logic
		seen[lower] = true
		for _, inv := range logic.InvolvedAliases {
			seen[strings.ToLower(inv)] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// parseHoldReleaseLogic recognizes Source 2 / CS2 paired `+foo` / `-foo` custom aliases.
// In CS2, automatic `-foo` execution on key release only fires when the bind invokes a single
// `+foo` command directly (compound binds such as `slot1; +myhold` do not auto-fire `-myhold`).
func parseHoldReleaseLogic(action, bindSourceFile string, aliasIndex map[string]AliasEntry) *BindingLogic {
	if len(aliasIndex) == 0 {
		return nil
	}
	stmts := SplitCFGStatements(action)
	if len(stmts) != 1 {
		return nil
	}
	tokens := TokenizeCFGStatement(stmts[0])
	if len(tokens) != 1 {
		return nil
	}
	tok := strings.TrimSpace(tokens[0])
	if !strings.HasPrefix(tok, "+") || len(tok) <= 1 {
		return nil
	}

	plusLower := strings.ToLower(tok)
	minusLower := "-" + plusLower[1:]
	plusEntry, hasPlus := aliasIndex[plusLower]
	minusEntry, hasMinus := aliasIndex[minusLower]
	if !hasPlus || !hasMinus {
		return nil
	}

	plusCmds := nonEmptyStatements(plusEntry.Body)
	minusCmds := nonEmptyStatements(minusEntry.Body)
	sources := collectUniqueNonEmpty(bindSourceFile, plusEntry.SourceFile, minusEntry.SourceFile)

	return &BindingLogic{
		Kind:         LogicKindHoldRelease,
		Summary:      fmt.Sprintf("按住/松开切换：%s / %s", plusEntry.Name, minusEntry.Name),
		HoldAlias:    plusEntry.Name,
		ReleaseAlias: minusEntry.Name,
		HoldBody:     plusEntry.Body,
		ReleaseBody:  minusEntry.Body,
		IsCyclic:     false,
		Steps: []LogicStep{
			{
				Label:     fmt.Sprintf("按下 (%s)", plusEntry.Name),
				AliasName: plusEntry.Name,
				Commands:  plusCmds,
				RawBody:   plusEntry.Body,
			},
			{
				Label:     fmt.Sprintf("松开 (%s)", minusEntry.Name),
				AliasName: minusEntry.Name,
				Commands:  minusCmds,
				RawBody:   minusEntry.Body,
			},
		},
		SourceFiles:     sources,
		InvolvedAliases: collectUniqueLower(plusEntry.Name, minusEntry.Name),
	}
}

type transitionMatcher func(tokens []string) (nextTarget string, ok bool)

func parseStateMachineLogic(bindKey, action, bindSourceFile string, aliasIndex map[string]AliasEntry) *BindingLogic {
	if len(aliasIndex) == 0 {
		return nil
	}
	stmts := SplitCFGStatements(action)
	if len(stmts) == 0 {
		return nil
	}

	// Check inline re-bind loop directly on the binding action itself:
	// e.g. `bind "v" "voice_modenable 1; bind v voice_off"` + `alias voice_off "voice_modenable 0; bind v voice_on"`
	if CanonicalBindKey(bindKey) != "" {
		if logic := traceInlineRebindStateMachine(bindKey, action, bindSourceFile, aliasIndex); logic != nil {
			return logic
		}
	}

	// Find the primary invoked alias token
	var entryAlias AliasEntry
	foundEntry := false
	for _, stmt := range stmts {
		tokens := TokenizeCFGStatement(stmt)
		if len(tokens) == 0 {
			continue
		}
		if a, ok := aliasIndex[strings.ToLower(strings.TrimSpace(tokens[0]))]; ok {
			entryAlias = a
			foundEntry = true
			break
		}
	}
	if !foundEntry {
		return nil
	}

	// Unwrap single-token wrapper alias hops (`alias wrap "cur"` -> `cur` -> `state1`),
	// trying each candidate along the chain as a dispatcher or re-bind loop start.
	chain := unwrapSingleAliasChain(entryAlias, aliasIndex, maxLogicAliasDepth)
	wrapperSources := []string{bindSourceFile}

	for idx, cand := range chain {
		wrapperSources = collectUniqueNonEmpty(append(wrapperSources, cand.SourceFile)...)

		// Pattern A: Self-redefining dispatcher alias (`alias cur state1`, `alias state1 "...; alias cur state2"`)
		startAlias := cand
		if idx+1 < len(chain) {
			startAlias = chain[idx+1]
		}
		dispatcherName := cand.Name
		dispatcherMatcher := func(tokens []string) (string, bool) {
			if len(tokens) >= 3 && strings.EqualFold(tokens[0], "alias") && strings.EqualFold(strings.TrimSpace(tokens[1]), dispatcherName) {
				targetTokens := TokenizeCFGStatement(strings.TrimSpace(strings.Join(tokens[2:], " ")))
				if len(targetTokens) > 0 {
					return strings.TrimSpace(targetTokens[0]), true
				}
			}
			return "", false
		}
		if logic := walkStateMachine(startAlias, dispatcherName, wrapperSources, aliasIndex, dispatcherMatcher); logic != nil {
			var chainNames []string
			for _, c := range chain[:idx+1] {
				chainNames = append(chainNames, c.Name)
			}
			logic.InvolvedAliases = collectUniqueLower(append(chainNames, logic.InvolvedAliases...)...)
			return logic
		}

		// Pattern B: Key re-bind loop (`bind "v" "state1"` or `bind "scancode25" "state1"`, `alias state1 "...; bind v state2"`)
		if CanonicalBindKey(bindKey) != "" {
			rebindMatcher := makeRebindMatcher(bindKey)
			if logic := walkStateMachine(cand, "bind "+strings.TrimSpace(bindKey), wrapperSources, aliasIndex, rebindMatcher); logic != nil {
				var chainNames []string
				for _, c := range chain[:idx+1] {
					chainNames = append(chainNames, c.Name)
				}
				logic.InvolvedAliases = collectUniqueLower(append(chainNames, logic.InvolvedAliases...)...)
				return logic
			}
		}
	}

	return nil
}

func unwrapSingleAliasChain(start AliasEntry, aliasIndex map[string]AliasEntry, maxHops int) []AliasEntry {
	chain := []AliasEntry{start}
	visited := map[string]bool{strings.ToLower(strings.TrimSpace(start.Name)): true}
	cur := start

	for len(chain) <= maxHops {
		stmts := SplitCFGStatements(cur.Body)
		if len(stmts) != 1 {
			break
		}
		tokens := TokenizeCFGStatement(stmts[0])
		if len(tokens) != 1 {
			break
		}
		nextLower := strings.ToLower(strings.TrimSpace(tokens[0]))
		if visited[nextLower] {
			break
		}
		next, ok := aliasIndex[nextLower]
		if !ok {
			break
		}
		visited[nextLower] = true
		chain = append(chain, next)
		cur = next
	}
	return chain
}

func makeRebindMatcher(bindKey string) transitionMatcher {
	return func(tokens []string) (string, bool) {
		if len(tokens) >= 3 && strings.EqualFold(tokens[0], "bind") && BindKeysEquivalent(tokens[1], bindKey) {
			targetTokens := TokenizeCFGStatement(strings.TrimSpace(strings.Join(tokens[2:], " ")))
			if len(targetTokens) > 0 {
				return strings.TrimSpace(targetTokens[0]), true
			}
		}
		return "", false
	}
}

func extractStepPayloadAndTransition(body string, matcher transitionMatcher) (payload []string, nextTarget string) {
	payload = make([]string, 0)
	for _, stmt := range SplitCFGStatements(body) {
		tokens := TokenizeCFGStatement(stmt)
		if target, ok := matcher(tokens); ok {
			nextTarget = target
			continue
		}
		if trimmed := strings.TrimSpace(stmt); trimmed != "" {
			payload = append(payload, trimmed)
		}
	}
	return payload, nextTarget
}

func traceInlineRebindStateMachine(rawBindKey, action, bindSourceFile string, aliasIndex map[string]AliasEntry) *BindingLogic {
	matcher := makeRebindMatcher(rawBindKey)
	payload, nextTarget := extractStepPayloadAndTransition(action, matcher)
	if nextTarget == "" {
		return nil
	}
	nextAlias, ok := aliasIndex[strings.ToLower(strings.TrimSpace(nextTarget))]
	if !ok {
		return nil
	}

	firstStep := LogicStep{
		Label:      "状态 1",
		Commands:   payload,
		NextTarget: nextTarget,
		RawBody:    action,
	}
	return walkStateMachineWithPrefix(firstStep, nextAlias, "bind "+strings.TrimSpace(rawBindKey), collectUniqueNonEmpty(bindSourceFile), aliasIndex, matcher)
}

func walkStateMachine(startAlias AliasEntry, dispatcherLabel string, initialSources []string, aliasIndex map[string]AliasEntry, matcher transitionMatcher) *BindingLogic {
	return walkStateMachineWithPrefix(LogicStep{}, startAlias, dispatcherLabel, initialSources, aliasIndex, matcher)
}

func walkStateMachineWithPrefix(prefixStep LogicStep, startAlias AliasEntry, dispatcherLabel string, initialSources []string, aliasIndex map[string]AliasEntry, matcher transitionMatcher) *BindingLogic {
	steps := make([]LogicStep, 0, 4)
	if prefixStep.Label != "" {
		steps = append(steps, prefixStep)
	}
	visited := make(map[string]bool)
	sources := collectUniqueNonEmpty(initialSources...)
	isCyclic := false
	cur := startAlias

	for len(steps) < maxStateMachineSteps {
		curLower := strings.ToLower(strings.TrimSpace(cur.Name))
		if visited[curLower] {
			isCyclic = true
			break
		}
		visited[curLower] = true
		sources = collectUniqueNonEmpty(append(sources, cur.SourceFile)...)

		payload, nextTarget := extractStepPayloadAndTransition(cur.Body, matcher)
		if nextTarget == "" {
			if len(steps) == 0 {
				return nil
			}
			steps = append(steps, LogicStep{
				Label:     fmt.Sprintf("状态 %d", len(steps)+1),
				AliasName: cur.Name,
				Commands:  payload,
				RawBody:   cur.Body,
			})
			break
		}

		steps = append(steps, LogicStep{
			Label:      fmt.Sprintf("状态 %d", len(steps)+1),
			AliasName:  cur.Name,
			Commands:   payload,
			NextTarget: nextTarget,
			RawBody:    cur.Body,
		})

		nextLower := strings.ToLower(strings.TrimSpace(nextTarget))
		if visited[nextLower] {
			isCyclic = true
			break
		}
		nextAlias, ok := aliasIndex[nextLower]
		if !ok {
			break
		}
		cur = nextAlias
	}

	if len(steps) < 2 {
		return nil
	}

	names := make([]string, 0, len(steps))
	for _, s := range steps {
		if s.AliasName != "" {
			names = append(names, s.AliasName)
		} else {
			names = append(names, s.Label)
		}
	}
	chain := strings.Join(names, " → ")
	summary := fmt.Sprintf("按顺序切换 %d 种模式（%s）", len(steps), chain)
	if isCyclic {
		summary = fmt.Sprintf("在 %d 种模式间循环（%s → ↺）", len(steps), chain)
	}
	var stepAliases []string
	for _, s := range steps {
		if s.AliasName != "" {
			stepAliases = append(stepAliases, s.AliasName)
		}
	}
	if dispatcherLabel != "" && !strings.HasPrefix(dispatcherLabel, "bind ") {
		stepAliases = append([]string{dispatcherLabel}, stepAliases...)
	}
	return &BindingLogic{
		Kind:            LogicKindStateMachine,
		Summary:         summary,
		DispatcherName:  dispatcherLabel,
		IsCyclic:        isCyclic,
		Steps:           steps,
		SourceFiles:     sources,
		InvolvedAliases: collectUniqueLower(stepAliases...),
	}
}

type directLogicParser func(action, sourceFile string) *BindingLogic

func resolveAcrossAliases(action, sourceFile string, aliasIndex map[string]AliasEntry, parseDirect directLogicParser) *BindingLogic {
	return resolveAcrossAliasesDepth(action, sourceFile, aliasIndex, parseDirect, 0, map[string]bool{})
}

func resolveAcrossAliasesDepth(action, sourceFile string, aliasIndex map[string]AliasEntry, parseDirect directLogicParser, depth int, visited map[string]bool) *BindingLogic {
	if logic := parseDirect(action, sourceFile); logic != nil {
		return logic
	}
	if depth >= maxLogicAliasDepth || len(aliasIndex) == 0 {
		return nil
	}
	for _, stmt := range SplitCFGStatements(action) {
		tokens := TokenizeCFGStatement(stmt)
		if len(tokens) == 0 {
			continue
		}
		lower := strings.ToLower(strings.TrimSpace(tokens[0]))
		if visited[lower] {
			continue
		}
		if a, ok := aliasIndex[lower]; ok && strings.TrimSpace(a.Body) != "" {
			nextVisited := copyVisited(visited, lower)
			if logic := resolveAcrossAliasesDepth(a.Body, a.SourceFile, aliasIndex, parseDirect, depth+1, nextVisited); logic != nil {
				logic.SourceFiles = collectUniqueNonEmpty(append([]string{sourceFile}, logic.SourceFiles...)...)
				logic.InvolvedAliases = collectUniqueLower(append([]string{a.Name}, logic.InvolvedAliases...)...)
				return logic
			}
		}
	}
	return nil
}

// parseDirectToggleLogic parses `toggle <cvar> [v1 v2 ...]` statements while preserving any
// sibling companion commands (such as `playvol` or `echo`) on the same line.
// Top-level CFG `bindtoggle` statements are normalized to `toggle` in profile.go, whereas
// a `bindtoggle` nested inside a bind/alias action rebinds another key rather than toggling on this key.
func parseDirectToggleLogic(action, sourceFile string) *BindingLogic {
	allStmts := nonEmptyStatements(action)
	for stmtIdx, stmt := range allStmts {
		tokens := TokenizeCFGStatement(stmt)
		if len(tokens) < 2 {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(tokens[0]), "toggle") {
			continue
		}

		cvar := strings.TrimSpace(tokens[1])
		var values []string
		if len(tokens) == 2 && strings.ContainsAny(cvar, " \t") {
			// Legacy single-quoted group: `toggle "cl_radar_scale 0.4 0.8"`
			parts := strings.Fields(cvar)
			if len(parts) == 0 {
				continue
			}
			cvar = parts[0]
			values = parts[1:]
		} else if len(tokens) > 2 {
			values = make([]string, len(tokens)-2)
			copy(values, tokens[2:])
		}

		if cvar == "" {
			continue
		}
		if len(values) == 0 {
			values = []string{"0", "1"}
		}

		companions := collectCompanionStatements(allStmts, stmtIdx)
		displayValues := make([]string, len(values))
		steps := make([]LogicStep, 0, len(values))
		for i, v := range values {
			disp := formatToggleDisplayValue(v)
			displayValues[i] = disp
			nextIdx := (i + 1) % len(values)
			stepCmds := append([]string{cvar + " " + disp}, companions...)
			steps = append(steps, LogicStep{
				Label:      fmt.Sprintf("状态 %d", i+1),
				Commands:   stepCmds,
				NextTarget: fmt.Sprintf("状态 %d", nextIdx+1),
			})
		}

		summary := fmt.Sprintf("循环切换 %s（%s）", cvar, strings.Join(displayValues, " → "))
		if len(values) == 2 && ((values[0] == "0" && values[1] == "1") || (values[0] == "1" && values[1] == "0")) {
			summary = fmt.Sprintf("开关切换 %s（%s ⇄ %s）", cvar, displayValues[0], displayValues[1])
		}

		return &BindingLogic{
			Kind:        LogicKindToggle,
			Summary:     summary,
			Convar:      cvar,
			Values:      displayValues,
			IsCyclic:    true,
			Steps:       steps,
			SourceFiles: collectUniqueNonEmpty(sourceFile),
		}
	}
	return nil
}

func formatToggleDisplayValue(v string) string {
	if v == "" {
		return `""`
	}
	if strings.ContainsAny(v, " \t") {
		return `"` + v + `"`
	}
	return v
}

func parseDirectIncrementVarLogic(action, sourceFile string) *BindingLogic {
	allStmts := nonEmptyStatements(action)
	for stmtIdx, stmt := range allStmts {
		tokens := TokenizeCFGStatement(stmt)
		if len(tokens) < 5 {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(tokens[0]), "incrementvar") {
			continue
		}

		cvar := strings.TrimSpace(tokens[1])
		minStr := strings.TrimSpace(tokens[2])
		maxStr := strings.TrimSpace(tokens[3])
		deltaStr := strings.TrimSpace(tokens[4])
		if cvar == "" {
			continue
		}

		companions := collectCompanionStatements(allStmts, stmtIdx)
		values := enumerateIncrementValues(minStr, maxStr, deltaStr)
		dirLabel := "递增"
		deltaDisplay := deltaStr
		if dVal, err := strconv.ParseFloat(deltaStr, 64); err == nil {
			if dVal < 0 {
				dirLabel = "递减"
			} else if dVal > 0 && !strings.HasPrefix(deltaStr, "+") {
				deltaDisplay = "+" + deltaStr
			}
		}

		steps := make([]LogicStep, 0)
		if len(values) > 0 {
			for i, v := range values {
				nextIdx := (i + 1) % len(values)
				stepCmds := append([]string{cvar + " " + v}, companions...)
				steps = append(steps, LogicStep{
					Label:      fmt.Sprintf("档位 %d", i+1),
					Commands:   stepCmds,
					NextTarget: fmt.Sprintf("档位 %d", nextIdx+1),
				})
			}
		} else {
			stepCmds := append([]string{fmt.Sprintf("%s 在 %s ~ %s 之间每次 %s（到头自动循环）", cvar, minStr, maxStr, deltaDisplay)}, companions...)
			steps = append(steps, LogicStep{
				Label:    fmt.Sprintf("逐档%s", dirLabel),
				Commands: stepCmds,
			})
		}

		summary := fmt.Sprintf("逐档%s %s（%s ~ %s，每次 %s）", dirLabel, cvar, minStr, maxStr, deltaDisplay)

		return &BindingLogic{
			Kind:        LogicKindIncrementVar,
			Summary:     summary,
			Convar:      cvar,
			Values:      values,
			Min:         minStr,
			Max:         maxStr,
			Delta:       deltaStr,
			IsCyclic:    true,
			Steps:       steps,
			SourceFiles: collectUniqueNonEmpty(sourceFile),
		}
	}
	return nil
}

func parseDirectMultVarLogic(action, sourceFile string) *BindingLogic {
	allStmts := nonEmptyStatements(action)
	for stmtIdx, stmt := range allStmts {
		tokens := TokenizeCFGStatement(stmt)
		if len(tokens) < 5 {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(tokens[0]), "multvar") {
			continue
		}

		cvar := strings.TrimSpace(tokens[1])
		minStr := strings.TrimSpace(tokens[2])
		maxStr := strings.TrimSpace(tokens[3])
		factorStr := strings.TrimSpace(tokens[4])
		if cvar == "" {
			continue
		}

		companions := collectCompanionStatements(allStmts, stmtIdx)
		values := enumerateMultValues(minStr, maxStr, factorStr)
		dirLabel := "按倍率缩放"
		if fVal, err := strconv.ParseFloat(factorStr, 64); err == nil {
			if fVal > 1 {
				dirLabel = "按倍率放大"
			} else if fVal > 0 && fVal < 1 {
				dirLabel = "按倍率缩小"
			}
		}

		steps := make([]LogicStep, 0)
		if len(values) > 0 {
			for i, v := range values {
				nextIdx := (i + 1) % len(values)
				stepCmds := append([]string{cvar + " " + v}, companions...)
				steps = append(steps, LogicStep{
					Label:      fmt.Sprintf("档位 %d", i+1),
					Commands:   stepCmds,
					NextTarget: fmt.Sprintf("档位 %d", nextIdx+1),
				})
			}
		} else {
			stepCmds := append([]string{fmt.Sprintf("%s 在 %s ~ %s 之间每次乘 ×%s（到头自动循环）", cvar, minStr, maxStr, factorStr)}, companions...)
			steps = append(steps, LogicStep{
				Label:    dirLabel,
				Commands: stepCmds,
			})
		}

		summary := fmt.Sprintf("%s %s（%s ~ %s，每次 ×%s）", dirLabel, cvar, minStr, maxStr, factorStr)

		return &BindingLogic{
			Kind:        LogicKindMultVar,
			Summary:     summary,
			Convar:      cvar,
			Values:      values,
			Min:         minStr,
			Max:         maxStr,
			Factor:      factorStr,
			IsCyclic:    true,
			Steps:       steps,
			SourceFiles: collectUniqueNonEmpty(sourceFile),
		}
	}
	return nil
}

func enumerateMultValues(minStr, maxStr, factorStr string) []string {
	minVal, err1 := strconv.ParseFloat(minStr, 64)
	maxVal, err2 := strconv.ParseFloat(maxStr, 64)
	factor, err3 := strconv.ParseFloat(factorStr, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil
	}
	if math.IsNaN(minVal) || math.IsNaN(maxVal) || math.IsNaN(factor) ||
		math.IsInf(minVal, 0) || math.IsInf(maxVal, 0) || math.IsInf(factor, 0) {
		return nil
	}
	if factor <= 0 || math.Abs(factor-1) < 1e-9 || minVal <= 0 || minVal >= maxVal {
		return nil
	}

	out := make([]string, 0, maxIncrementPreview)
	if factor > 1 {
		cur := minVal
		for len(out) <= maxIncrementPreview && cur <= maxVal+1e-9 {
			out = append(out, formatCleanFloat(cur))
			cur *= factor
		}
	} else {
		cur := maxVal
		for len(out) <= maxIncrementPreview && cur >= minVal-1e-9 {
			out = append(out, formatCleanFloat(cur))
			cur *= factor
		}
	}
	if len(out) < 2 || len(out) > maxIncrementPreview {
		return nil
	}
	return out
}

func collectCompanionStatements(all []string, skipIdx int) []string {
	if len(all) <= 1 {
		return nil
	}
	out := make([]string, 0, len(all)-1)
	for i, s := range all {
		if i == skipIdx {
			continue
		}
		out = append(out, s)
	}
	return out
}

func collectUniqueLower(items ...string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		lower := strings.ToLower(strings.TrimSpace(item))
		if lower == "" || seen[lower] {
			continue
		}
		seen[lower] = true
		out = append(out, lower)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func enumerateIncrementValues(minStr, maxStr, deltaStr string) []string {
	minVal, err1 := strconv.ParseFloat(minStr, 64)
	maxVal, err2 := strconv.ParseFloat(maxStr, 64)
	delta, err3 := strconv.ParseFloat(deltaStr, 64)
	if err1 != nil || err2 != nil || err3 != nil {
		return nil
	}
	if math.IsNaN(minVal) || math.IsNaN(maxVal) || math.IsNaN(delta) ||
		math.IsInf(minVal, 0) || math.IsInf(maxVal, 0) || math.IsInf(delta, 0) {
		return nil
	}
	if delta == 0 || minVal > maxVal {
		return nil
	}

	span := maxVal - minVal
	absDelta := math.Abs(delta)
	if span == 0 {
		return []string{formatCleanFloat(minVal)}
	}
	approxSteps := int(math.Floor(span/absDelta+1e-9)) + 1
	if approxSteps < 2 || approxSteps > maxIncrementPreview {
		return nil
	}

	out := make([]string, 0, approxSteps)
	if delta > 0 {
		for i := 0; i < approxSteps; i++ {
			v := minVal + float64(i)*delta
			if v > maxVal+1e-9 {
				break
			}
			out = append(out, formatCleanFloat(v))
		}
	} else {
		for i := 0; i < approxSteps; i++ {
			v := maxVal + float64(i)*delta
			if v < minVal-1e-9 {
				break
			}
			out = append(out, formatCleanFloat(v))
		}
	}
	if len(out) < 2 {
		return nil
	}
	return out
}

func formatCleanFloat(v float64) string {
	rounded := math.Round(v*1e6) / 1e6
	if rounded == 0 {
		return "0"
	}
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}

func nonEmptyStatements(body string) []string {
	raw := SplitCFGStatements(body)
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		if t := strings.TrimSpace(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func copyVisited(visited map[string]bool, extra string) map[string]bool {
	next := make(map[string]bool, len(visited)+1)
	for k, v := range visited {
		next[k] = v
	}
	next[extra] = true
	return next
}

func collectUniqueNonEmpty(items ...string) []string {
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for _, item := range items {
		trimmed := strings.TrimSpace(item)
		if trimmed == "" {
			continue
		}
		lower := strings.ToLower(trimmed)
		if seen[lower] {
			continue
		}
		seen[lower] = true
		out = append(out, trimmed)
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
