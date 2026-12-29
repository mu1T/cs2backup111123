package vcfg

import (
	"math"
	"path"
	"sort"
	"strconv"
	"strings"
)

// SemanticDiffMode identifies the comparison scope of a SemanticDiffReport.
const (
	SemanticDiffModeCrossAccount = "cross_account"
	SemanticDiffModeSnapshotLive = "snapshot_live"
	SemanticDiffModeSnapshotPair = "snapshot_pair"
)

// SemanticStatus classifies the difference state of a ConVar, Key Binding, or Launch Option.
const (
	SemanticStatusAdded    = "added"
	SemanticStatusRemoved  = "removed"
	SemanticStatusModified = "modified"
	SemanticStatusSame     = "same"
)

// SemanticDiffOptions configures BuildSemanticDiff output labels and comparison mode.
type SemanticDiffOptions struct {
	Mode               string
	LeftLabel          string
	RightLabel         string
	LiveAutoexecExists bool
}

// SemanticConvarDiff represents the semantic comparison of a single canonical ConVar.
type SemanticConvarDiff struct {
	Name                   string `json:"name"`
	Status                 string `json:"status"`
	LeftValue              string `json:"left_value"`
	RightValue             string `json:"right_value"`
	LeftSource             string `json:"left_source"`
	RightSource            string `json:"right_source"`
	LeftSourceFile         string `json:"left_source_file,omitempty"`
	RightSourceFile        string `json:"right_source_file,omitempty"`
	LeftVCFGValue          string `json:"left_vcfg_value,omitempty"`
	RightVCFGValue         string `json:"right_vcfg_value,omitempty"`
	LeftVCFGSource         string `json:"left_vcfg_source,omitempty"`
	RightVCFGSource        string `json:"right_vcfg_source,omitempty"`
	SharedAutoexecOverride bool   `json:"shared_autoexec_override"`
	UnderlyingVCFGDiffers  bool   `json:"underlying_vcfg_differs"`
}

// SemanticBindingDiff represents the semantic comparison of a single normalized key binding.
type SemanticBindingDiff struct {
	Key                    string        `json:"key"`
	RawKey                 string        `json:"raw_key"`
	Status                 string        `json:"status"`
	LeftAction             string        `json:"left_action"`
	RightAction            string        `json:"right_action"`
	LeftIsUnbound          bool          `json:"left_is_unbound"`
	RightIsUnbound         bool          `json:"right_is_unbound"`
	LeftSource             string        `json:"left_source"`
	RightSource            string        `json:"right_source"`
	LeftSourceFile         string        `json:"left_source_file,omitempty"`
	RightSourceFile        string        `json:"right_source_file,omitempty"`
	LeftVCFGAction         string        `json:"left_vcfg_action,omitempty"`
	RightVCFGAction        string        `json:"right_vcfg_action,omitempty"`
	LeftVCFGSource         string        `json:"left_vcfg_source,omitempty"`
	RightVCFGSource        string        `json:"right_vcfg_source,omitempty"`
	LeftLogic              *BindingLogic `json:"left_logic,omitempty"`
	RightLogic             *BindingLogic `json:"right_logic,omitempty"`
	SharedAutoexecOverride bool          `json:"shared_autoexec_override"`
	UnderlyingVCFGDiffers  bool          `json:"underlying_vcfg_differs"`
}

// SemanticLaunchOptionDiff represents the comparison of a single launch option directive
// (`-flag`, `+exec <file>`, or `+cvar <val>`) in cross-account comparisons.
type SemanticLaunchOptionDiff struct {
	Key        string `json:"key"`
	Kind       string `json:"kind"`
	Status     string `json:"status"`
	LeftValue  string `json:"left_value"`
	RightValue string `json:"right_value"`
}

// SemanticDiffSummary aggregates counts across convars, bindings, launch options,
// and shared autoexec.cfg overrides.
type SemanticDiffSummary struct {
	ConvarTotal             int `json:"convar_total"`
	ConvarChanged           int `json:"convar_changed"`
	ConvarAdded             int `json:"convar_added"`
	ConvarRemoved           int `json:"convar_removed"`
	ConvarModified          int `json:"convar_modified"`
	ConvarSame              int `json:"convar_same"`
	BindingTotal            int `json:"binding_total"`
	BindingChanged          int `json:"binding_changed"`
	BindingAdded            int `json:"binding_added"`
	BindingRemoved          int `json:"binding_removed"`
	BindingModified         int `json:"binding_modified"`
	BindingSame             int `json:"binding_same"`
	LaunchOptionTotal       int `json:"launch_option_total"`
	LaunchOptionChanged     int `json:"launch_option_changed"`
	SharedAutoexecOverrides int `json:"shared_autoexec_overrides"`
	UnderlyingVCFGDiffCount int `json:"underlying_vcfg_diff_count"`
}

// SemanticDiffReport is the complete read-only Semantic Diff result between two Config Profiles.
type SemanticDiffReport struct {
	Mode                  string                     `json:"mode"`
	LeftLabel             string                     `json:"left_label"`
	RightLabel            string                     `json:"right_label"`
	LiveAutoexecExists    bool                       `json:"live_autoexec_exists"`
	AutoexecNotice        string                     `json:"autoexec_notice,omitempty"`
	LeftLaunchOptionsRaw  string                     `json:"left_launch_options_raw,omitempty"`
	RightLaunchOptionsRaw string                     `json:"right_launch_options_raw,omitempty"`
	LeftAliases           map[string]AliasEntry      `json:"left_aliases"`
	RightAliases          map[string]AliasEntry      `json:"right_aliases"`
	Convars               []SemanticConvarDiff       `json:"convars"`
	Bindings              []SemanticBindingDiff      `json:"bindings"`
	LaunchOptions         []SemanticLaunchOptionDiff `json:"launch_options"`
	Summary               SemanticDiffSummary        `json:"summary"`
}

// BuildSemanticDiff computes a purely read-only Semantic Diff between two resolved Config Profiles.
func BuildSemanticDiff(left, right *ConfigProfile, opts SemanticDiffOptions) *SemanticDiffReport {
	mode := opts.Mode
	if mode == "" {
		mode = SemanticDiffModeCrossAccount
	}

	report := &SemanticDiffReport{
		Mode:               mode,
		LeftLabel:          opts.LeftLabel,
		RightLabel:         opts.RightLabel,
		LiveAutoexecExists: opts.LiveAutoexecExists,
		LeftAliases:        make(map[string]AliasEntry),
		RightAliases:       make(map[string]AliasEntry),
		Convars:            []SemanticConvarDiff{},
		Bindings:           []SemanticBindingDiff{},
		LaunchOptions:      []SemanticLaunchOptionDiff{},
	}

	if mode == SemanticDiffModeSnapshotLive || mode == SemanticDiffModeSnapshotPair {
		if opts.LiveAutoexecExists {
			report.AutoexecNotice = "游戏目录里有 autoexec.cfg：这里只对比两边的账号 .vcfg，进游戏时 autoexec.cfg 可能会覆盖同名设置。"
		} else {
			report.AutoexecNotice = "这里只对比两边的账号 .vcfg（不含游戏目录的 autoexec.cfg）。"
		}
	}

	if left == nil {
		left = &ConfigProfile{}
	}
	if right == nil {
		right = &ConfigProfile{}
	}

	for k, v := range left.Aliases {
		report.LeftAliases[k] = v
	}
	for k, v := range right.Aliases {
		report.RightAliases[k] = v
	}

	isCrossAccount := mode == SemanticDiffModeCrossAccount

	// 1. ConVars semantic diff
	convarSet := make(map[string]struct{}, len(left.Convars)+len(right.Convars))
	for k := range left.Convars {
		convarSet[k] = struct{}{}
	}
	for k := range right.Convars {
		convarSet[k] = struct{}{}
	}
	convarNames := make([]string, 0, len(convarSet))
	for k := range convarSet {
		convarNames = append(convarNames, k)
	}
	sort.Strings(convarNames)

	for _, name := range convarNames {
		lEntry, hasL := left.Convars[name]
		rEntry, hasR := right.Convars[name]

		diff := SemanticConvarDiff{
			Name: name,
		}
		if hasL {
			diff.LeftValue = lEntry.Value
			diff.LeftSource = lEntry.Source
			diff.LeftSourceFile = lEntry.SourceFile
			diff.LeftVCFGValue = lEntry.VCFGValue
			diff.LeftVCFGSource = lEntry.VCFGSource
		}
		if hasR {
			diff.RightValue = rEntry.Value
			diff.RightSource = rEntry.Source
			diff.RightSourceFile = rEntry.SourceFile
			diff.RightVCFGValue = rEntry.VCFGValue
			diff.RightVCFGSource = rEntry.VCFGSource
		}

		switch {
		case hasL && !hasR:
			diff.Status = SemanticStatusRemoved
			report.Summary.ConvarRemoved++
			report.Summary.ConvarChanged++
		case !hasL && hasR:
			diff.Status = SemanticStatusAdded
			report.Summary.ConvarAdded++
			report.Summary.ConvarChanged++
		case convarValuesEqual(lEntry.Value, rEntry.Value):
			diff.Status = SemanticStatusSame
			report.Summary.ConvarSame++
			if isCrossAccount && lEntry.Source == SourceAutoexec && rEntry.Source == SourceAutoexec {
				diff.SharedAutoexecOverride = true
				report.Summary.SharedAutoexecOverrides++
				if underlyingValuesDiffer(lEntry.VCFGValue, rEntry.VCFGValue, true) {
					diff.UnderlyingVCFGDiffers = true
					report.Summary.UnderlyingVCFGDiffCount++
				}
			}
		default:
			diff.Status = SemanticStatusModified
			report.Summary.ConvarModified++
			report.Summary.ConvarChanged++
		}

		report.Convars = append(report.Convars, diff)
	}
	report.Summary.ConvarTotal = len(report.Convars)

	// 2. Key bindings semantic diff
	bindSet := make(map[string]struct{}, len(left.Bindings)+len(right.Bindings))
	for k := range left.Bindings {
		bindSet[k] = struct{}{}
	}
	for k := range right.Bindings {
		bindSet[k] = struct{}{}
	}
	bindKeys := make([]string, 0, len(bindSet))
	for k := range bindSet {
		bindKeys = append(bindKeys, k)
	}
	sort.Strings(bindKeys)

	for _, key := range bindKeys {
		lEntry, hasL := left.Bindings[key]
		rEntry, hasR := right.Bindings[key]

		rawKey := key
		if hasR && strings.TrimSpace(rEntry.RawKey) != "" {
			rawKey = rEntry.RawKey
		} else if hasL && strings.TrimSpace(lEntry.RawKey) != "" {
			rawKey = lEntry.RawKey
		}

		diff := SemanticBindingDiff{
			Key:    key,
			RawKey: rawKey,
		}
		if hasL {
			diff.LeftAction = lEntry.Action
			diff.LeftIsUnbound = lEntry.IsUnbound
			diff.LeftSource = lEntry.Source
			diff.LeftSourceFile = lEntry.SourceFile
			diff.LeftVCFGAction = lEntry.VCFGAction
			diff.LeftVCFGSource = lEntry.VCFGSource
			diff.LeftLogic = lEntry.Logic
		}
		if hasR {
			diff.RightAction = rEntry.Action
			diff.RightIsUnbound = rEntry.IsUnbound
			diff.RightSource = rEntry.Source
			diff.RightSourceFile = rEntry.SourceFile
			diff.RightVCFGAction = rEntry.VCFGAction
			diff.RightVCFGSource = rEntry.VCFGSource
			diff.RightLogic = rEntry.Logic
		}

		switch {
		case hasL && !hasR:
			diff.Status = SemanticStatusRemoved
			report.Summary.BindingRemoved++
			report.Summary.BindingChanged++
		case !hasL && hasR:
			diff.Status = SemanticStatusAdded
			report.Summary.BindingAdded++
			report.Summary.BindingChanged++
		case bindingActionsEqual(lEntry, rEntry):
			diff.Status = SemanticStatusSame
			report.Summary.BindingSame++
			if isCrossAccount && lEntry.Source == SourceAutoexec && rEntry.Source == SourceAutoexec {
				diff.SharedAutoexecOverride = true
				report.Summary.SharedAutoexecOverrides++
				if underlyingValuesDiffer(lEntry.VCFGAction, rEntry.VCFGAction, false) {
					diff.UnderlyingVCFGDiffers = true
					report.Summary.UnderlyingVCFGDiffCount++
				}
			}
		default:
			diff.Status = SemanticStatusModified
			report.Summary.BindingModified++
			report.Summary.BindingChanged++
		}

		report.Bindings = append(report.Bindings, diff)
	}
	report.Summary.BindingTotal = len(report.Bindings)

	// 3. Launch options diff (cross-account only)
	if isCrossAccount {
		report.LeftLaunchOptionsRaw = left.LaunchOptions.Raw
		report.RightLaunchOptionsRaw = right.LaunchOptions.Raw
		report.LaunchOptions = diffLaunchOptions(left.LaunchOptions, right.LaunchOptions)
		report.Summary.LaunchOptionTotal = len(report.LaunchOptions)
		for _, item := range report.LaunchOptions {
			if item.Status != SemanticStatusSame {
				report.Summary.LaunchOptionChanged++
			}
		}
	}

	return report
}

func convarValuesEqual(a, b string) bool {
	ta := strings.TrimSpace(a)
	tb := strings.TrimSpace(b)
	if ta == tb {
		return true
	}

	// CS2 .vcfg stores booleans as "true"/"false" while CFG scripts use "1"/"0".
	la := strings.ToLower(ta)
	lb := strings.ToLower(tb)
	if la == "true" || la == "false" || lb == "true" || lb == "false" {
		ba, okA := parseCanonicalBool(la)
		bb, okB := parseCanonicalBool(lb)
		if okA && okB {
			return ba == bb
		}
	}

	// Numeric float formatting equivalence (e.g. "0.4" vs "0.400000", "1.25" vs "1.250000").
	if fa, errA := strconv.ParseFloat(ta, 64); errA == nil {
		if fb, errB := strconv.ParseFloat(tb, 64); errB == nil {
			if !math.IsNaN(fa) && !math.IsNaN(fb) && !math.IsInf(fa, 0) && !math.IsInf(fb, 0) {
				return math.Abs(fa-fb) < 1e-6
			}
		}
	}

	return false
}

func parseCanonicalBool(s string) (bool, bool) {
	switch s {
	case "true", "1":
		return true, true
	case "false", "0":
		return false, true
	default:
		return false, false
	}
}

func bindingActionsEqual(left, right BindingEntry) bool {
	if left.IsUnbound || right.IsUnbound {
		return left.IsUnbound == right.IsUnbound
	}
	if strings.TrimSpace(left.Action) != strings.TrimSpace(right.Action) {
		return false
	}
	return BindingLogicEqual(left.Logic, right.Logic)
}

func underlyingValuesDiffer(leftVal, rightVal string, numericAware bool) bool {
	tl := strings.TrimSpace(leftVal)
	tr := strings.TrimSpace(rightVal)
	if tl == "" && tr == "" {
		return false
	}
	if numericAware {
		return !convarValuesEqual(tl, tr)
	}
	return tl != tr
}

type launchItem struct {
	key   string
	kind  string
	value string
}

func collectLaunchItems(parsed ParsedLaunchOptions) map[string]launchItem {
	out := make(map[string]launchItem)
	for _, f := range parsed.Flags {
		key := "-" + strings.ToLower(strings.TrimSpace(f.Name))
		out[key] = launchItem{
			key:   key,
			kind:  "flag",
			value: strings.TrimSpace(f.Value),
		}
	}
	for _, e := range parsed.Execs {
		norm := normalizeLaunchExecTarget(e.Target)
		key := "+exec " + norm
		out[key] = launchItem{
			key:   key,
			kind:  "exec",
			value: norm,
		}
	}
	for _, c := range parsed.Convars {
		key := "+" + strings.ToLower(strings.TrimSpace(c.Name))
		out[key] = launchItem{
			key:   key,
			kind:  "convar",
			value: strings.TrimSpace(c.Value),
		}
	}
	return out
}

func normalizeLaunchExecTarget(target string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(target), "\\", "/")
	cleaned = path.Clean(cleaned)
	cleaned = strings.TrimPrefix(cleaned, "./")
	lower := strings.ToLower(cleaned)
	if lower != "" && !strings.HasSuffix(lower, ".cfg") {
		lower += ".cfg"
	}
	return lower
}

func diffLaunchOptions(left, right ParsedLaunchOptions) []SemanticLaunchOptionDiff {
	lMap := collectLaunchItems(left)
	rMap := collectLaunchItems(right)

	keySet := make(map[string]struct{}, len(lMap)+len(rMap))
	for k := range lMap {
		keySet[k] = struct{}{}
	}
	for k := range rMap {
		keySet[k] = struct{}{}
	}
	keys := make([]string, 0, len(keySet))
	for k := range keySet {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	diffs := make([]SemanticLaunchOptionDiff, 0, len(keys))
	for _, k := range keys {
		lItem, hasL := lMap[k]
		rItem, hasR := rMap[k]

		kind := lItem.kind
		if kind == "" {
			kind = rItem.kind
		}
		item := SemanticLaunchOptionDiff{
			Key:  k,
			Kind: kind,
		}

		switch {
		case hasL && !hasR:
			item.Status = SemanticStatusRemoved
			item.LeftValue = lItem.value
		case !hasL && hasR:
			item.Status = SemanticStatusAdded
			item.RightValue = rItem.value
		case convarValuesEqual(lItem.value, rItem.value):
			item.Status = SemanticStatusSame
			item.LeftValue = lItem.value
			item.RightValue = rItem.value
		default:
			item.Status = SemanticStatusModified
			item.LeftValue = lItem.value
			item.RightValue = rItem.value
		}
		diffs = append(diffs, item)
	}
	return diffs
}
