package vcfg

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
)

// Layer source identifiers in precedence order (lowest to highest).
const (
	SourceDefault        = "default"
	SourceMachineConvars = "machine_convars"
	SourceUserConvars    = "user_convars"
	SourceUserKeys       = "user_keys"
	SourceAutoexec       = "autoexec"
	SourceLaunchExec     = "launch_exec"
	SourceLaunchConvar   = "launch_cvar"
)

// Standard CS2 config filenames.
const (
	MachineConvarsFileName = "cs2_machine_convars.vcfg"
	UserConvarsFileName    = "cs2_user_convars_0_slot0.vcfg"
	UserKeysFileName       = "cs2_user_keys_0_slot0.vcfg"
	AutoexecFileName       = "autoexec.cfg"
	UnboundSentinel        = "<unbound>"
)

// MaxExecDepth bounds recursive `exec` / `execifexists` expansion from an entry CFG file.
// Depth 0 is the entry file (autoexec.cfg or a launch +exec target); nested execs expand up to depth 3.
const MaxExecDepth = 3

// ExecIssueKind constants describe problems encountered during recursive `exec` expansion.
const (
	ExecIssueCycle         = "cycle"
	ExecIssueMaxDepth      = "max_depth"
	ExecIssueOutsideCFGDir = "outside_cfg_dir"
	ExecIssueMissing       = "missing"
)

// ResolveOptions configures read-only four-layer Config Profile resolution.
type ResolveOptions struct {
	LocalCFGDir     string
	GameCFGDir      string
	LaunchOptions   string
	IncludeGameCFG  bool
	IncludeDefaults bool
}

// ConvarEntry represents an effective convar with disk-key and four-layer source attribution.
type ConvarEntry struct {
	Name             string `json:"name"`
	Value            string `json:"value"`
	RawKey           string `json:"raw_key,omitempty"`
	Version          int    `json:"version"`
	Source           string `json:"source"`
	SourceFile       string `json:"source_file,omitempty"`
	OverriddenValue  string `json:"overridden_value,omitempty"`
	OverriddenSource string `json:"overridden_source,omitempty"`
	OverriddenByCFG  bool   `json:"overridden_by_cfg"`
	VCFGValue        string `json:"vcfg_value,omitempty"`
	VCFGSource       string `json:"vcfg_source,omitempty"`
}

// BindingEntry represents an effective keyboard/mouse key binding with override and unbound attribution.
type BindingEntry struct {
	Key              string        `json:"key"`
	RawKey           string        `json:"raw_key"`
	Action           string        `json:"action"`
	IsUnbound        bool          `json:"is_unbound"`
	Source           string        `json:"source"`
	SourceFile       string        `json:"source_file,omitempty"`
	OverriddenAction string        `json:"overridden_action,omitempty"`
	OverriddenSource string        `json:"overridden_source,omitempty"`
	OverriddenByCFG  bool          `json:"overridden_by_cfg"`
	VCFGAction       string        `json:"vcfg_action,omitempty"`
	VCFGSource       string        `json:"vcfg_source,omitempty"`
	Logic            *BindingLogic `json:"logic,omitempty"`
}

// AnalogBindingEntry represents a controller analog axis binding separated from keyboard/mouse binds.
type AnalogBindingEntry struct {
	Key        string `json:"key"`
	RawKey     string `json:"raw_key"`
	Action     string `json:"action"`
	Source     string `json:"source"`
	SourceFile string `json:"source_file,omitempty"`
}

// AliasEntry records a custom `alias` definition from Layer 4 CFG files.
// Map keys in ConfigProfile.Aliases are normalized to lowercase (matching CS2's
// case-insensitive console semantics), while Name preserves the latest original casing.
type AliasEntry struct {
	Name             string `json:"name"`
	Body             string `json:"body"`
	Source           string `json:"source"`
	SourceFile       string `json:"source_file,omitempty"`
	Line             int    `json:"line"`
	OverriddenBody   string `json:"overridden_body,omitempty"`
	OverriddenSource string `json:"overridden_source,omitempty"`
}

// ScannedCFGFile captures read-only metadata about each CFG file inspected during Layer 4 resolution.
type ScannedCFGFile struct {
	Path      string `json:"path"`
	HasBOM    bool   `json:"has_bom"`
	Depth     int    `json:"depth"`
	Via       string `json:"via"`
	LineCount int    `json:"line_count"`
}

// ExecIssue reports a blocked, cyclic, too-deep, or missing `exec` directive encountered during expansion.
type ExecIssue struct {
	Kind       string `json:"kind"`
	Target     string `json:"target"`
	SourceFile string `json:"source_file"`
	Line       int    `json:"line,omitempty"`
	Message    string `json:"message"`
}

// ConfigProfile is the unified read-only four-layer effective CS2 configuration profile.
type ConfigProfile struct {
	Convars                 map[string]ConvarEntry        `json:"convars"`
	Bindings                map[string]BindingEntry       `json:"bindings"`
	AnalogBindings          map[string]AnalogBindingEntry `json:"analog_bindings"`
	Aliases                 map[string]AliasEntry         `json:"aliases"`
	LaunchOptions           ParsedLaunchOptions           `json:"launch_options"`
	FilesLoaded             []string                      `json:"files_loaded"`
	ScannedCFGFiles         []ScannedCFGFile              `json:"scanned_cfg_files"`
	CFGStatements           []CFGStatement                `json:"-"`
	ExecIssues              []ExecIssue                   `json:"exec_issues"`
	AutoexecExists          bool                          `json:"autoexec_exists"`
	AutoexecInLaunchOptions bool                          `json:"autoexec_in_launch_options"`
	AutoexecMissingLaunch   bool                          `json:"autoexec_missing_launch"`
	AutoexecHasBOM          bool                          `json:"autoexec_has_bom"`
	ExtraSlotFiles          []string                      `json:"extra_slot_files"`
	IgnoredFiles            []string                      `json:"ignored_files"`
	UnbindAllSeen           bool                          `json:"unbind_all_seen"`
}

// NormalizeBindKey returns the canonical case-folded lookup key for a CS2 bind key.
func NormalizeBindKey(rawKey string) string {
	return strings.ToLower(strings.TrimSpace(rawKey))
}

// ResolveGameCFGDir accepts either the CS2 install root or a direct `game/csgo/cfg` directory
// and returns the resolved CFG directory path (or empty string if input is empty).
func ResolveGameCFGDir(cs2Path string) string {
	cs2Path = strings.TrimSpace(cs2Path)
	if cs2Path == "" {
		return ""
	}
	nested := filepath.Join(cs2Path, "game", "csgo", "cfg")
	if info, err := os.Stat(nested); err == nil && info.IsDir() {
		return nested
	}
	if info, err := os.Stat(cs2Path); err == nil && info.IsDir() {
		if strings.EqualFold(filepath.Base(filepath.Clean(cs2Path)), "cfg") {
			return cs2Path
		}
		if _, err := os.Stat(filepath.Join(cs2Path, AutoexecFileName)); err == nil {
			return cs2Path
		}
	}
	if strings.EqualFold(filepath.Base(filepath.Clean(cs2Path)), "cfg") {
		return cs2Path
	}
	return nested
}

// ResolveAccountProfile resolves the full four-layer live Config Profile for a Steam Account ID.
func ResolveAccountProfile(steamPath, cs2Path, accountID, launchOptions string) (*ConfigProfile, error) {
	localCFGDir := ""
	if strings.TrimSpace(steamPath) != "" && strings.TrimSpace(accountID) != "" {
		localCFGDir = filepath.Join(strings.TrimSpace(steamPath), "userdata", strings.TrimSpace(accountID), "730", "local", "cfg")
	}
	return ResolveProfile(ResolveOptions{
		LocalCFGDir:     localCFGDir,
		GameCFGDir:      ResolveGameCFGDir(cs2Path),
		LaunchOptions:   launchOptions,
		IncludeGameCFG:  true,
		IncludeDefaults: true,
	})
}

// ResolveSnapshotProfile resolves a strictly .vcfg-only Config Profile from a snapshot directory
// (evaluating `<snapshotDir>/local/cfg/*.vcfg` without merging live Game CFG or autoexec.cfg).
func ResolveSnapshotProfile(snapshotDir string) (*ConfigProfile, error) {
	localCFGDir := ""
	if strings.TrimSpace(snapshotDir) != "" {
		candidate := filepath.Join(strings.TrimSpace(snapshotDir), "local", "cfg")
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			localCFGDir = candidate
		} else {
			localCFGDir = strings.TrimSpace(snapshotDir)
		}
	}
	return ResolveProfile(ResolveOptions{
		LocalCFGDir:     localCFGDir,
		IncludeGameCFG:  false,
		IncludeDefaults: true,
	})
}

// ResolveProfile performs purely read-only four-layer CS2 Config Profile resolution.
func ResolveProfile(opts ResolveOptions) (*ConfigProfile, error) {
	launch := ParseLaunchOptions(opts.LaunchOptions)
	profile := &ConfigProfile{
		Convars:                 make(map[string]ConvarEntry),
		Bindings:                make(map[string]BindingEntry),
		AnalogBindings:          make(map[string]AnalogBindingEntry),
		Aliases:                 make(map[string]AliasEntry),
		LaunchOptions:           launch,
		FilesLoaded:             []string{},
		ScannedCFGFiles:         []ScannedCFGFile{},
		CFGStatements:           []CFGStatement{},
		ExecIssues:              []ExecIssue{},
		AutoexecInLaunchOptions: launch.HasAutoexec,
		ExtraSlotFiles:          []string{},
		IgnoredFiles:            []string{},
	}

	// Layer 1: Curated engine defaults
	if opts.IncludeDefaults {
		for name, val := range defaultConvars {
			profile.Convars[name] = ConvarEntry{
				Name:    name,
				Value:   val,
				Version: -1,
				Source:  SourceDefault,
			}
		}
	}

	// Layer 2 & 3: Local Userdata .vcfg files (strictly read-only)
	localDir := strings.TrimSpace(opts.LocalCFGDir)
	if localDir != "" {
		inspectLocalCFGDir(localDir, profile)

		if err := applyVCFGConvarsFile(filepath.Join(localDir, MachineConvarsFileName), MachineConvarsFileName, SourceMachineConvars, profile); err != nil {
			return nil, err
		}
		if err := applyVCFGConvarsFile(filepath.Join(localDir, UserConvarsFileName), UserConvarsFileName, SourceUserConvars, profile); err != nil {
			return nil, err
		}
		if err := applyVCFGKeysFile(filepath.Join(localDir, UserKeysFileName), UserKeysFileName, SourceUserKeys, profile); err != nil {
			return nil, err
		}
	}

	// Snapshot of VCFG bindings before Layer 4 overlays (so overrides survive unbindall/rebind)
	vcfgBindings := make(map[string]BindingEntry, len(profile.Bindings))
	for k, v := range profile.Bindings {
		vcfgBindings[k] = v
	}

	// Layer 4: Game CFG overlay (autoexec.cfg -> launch +exec -> launch +cvar)
	if opts.IncludeGameCFG {
		gameCFGDir := ResolveGameCFGDir(opts.GameCFGDir)
		if gameCFGDir != "" {
			if err := applyAutoexecAndLaunchExecs(gameCFGDir, launch, profile, vcfgBindings); err != nil {
				return nil, err
			}
		}

		// Direct launch-option +cvar overrides (highest precedence)
		for _, cv := range launch.Convars {
			if cv.Name == "" || cv.Value == "" {
				continue
			}
			applyLayer4Convar(profile, cv.Name, cv.Value, SourceLaunchConvar, "launch_options")
		}
	}

	AttachProfileLogic(profile)
	profile.AutoexecMissingLaunch = profile.AutoexecExists && !profile.AutoexecInLaunchOptions
	return profile, nil
}

func inspectLocalCFGDir(localDir string, profile *ConfigProfile) {
	entries, err := os.ReadDir(localDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		lower := strings.ToLower(name)
		if lower == "remotecache.vdf" || strings.HasSuffix(lower, "_lastclouded") {
			profile.IgnoredFiles = append(profile.IgnoredFiles, name)
			continue
		}
		if isExtraSlotFile(lower) {
			if info, err := entry.Info(); err == nil && info.Size() > 0 {
				profile.ExtraSlotFiles = append(profile.ExtraSlotFiles, name)
			}
		}
	}
	sort.Strings(profile.IgnoredFiles)
	sort.Strings(profile.ExtraSlotFiles)
}

func isExtraSlotFile(lowerName string) bool {
	if !strings.HasSuffix(lowerName, ".vcfg") {
		return false
	}
	for _, slot := range []string{"_slot1.vcfg", "_slot2.vcfg", "_slot3.vcfg"} {
		if strings.HasSuffix(lowerName, slot) {
			return true
		}
	}
	return false
}

func applyVCFGConvarsFile(fullPath, fileName, source string, profile *ConfigProfile) error {
	parsed, err := ParseVCFGFile(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	profile.FilesLoaded = append(profile.FilesLoaded, fileName)

	for normKey, cv := range parsed.Convars {
		prev, exists := profile.Convars[normKey]
		entry := ConvarEntry{
			Name:       normKey,
			Value:      cv.Value,
			RawKey:     cv.RawKey,
			Version:    cv.Version,
			Source:     source,
			SourceFile: fileName,
			VCFGValue:  cv.Value,
			VCFGSource: source,
		}
		if exists && prev.Source != source {
			entry.OverriddenValue = prev.Value
			entry.OverriddenSource = prev.Source
		}
		profile.Convars[normKey] = entry
	}
	return nil
}

func applyVCFGKeysFile(fullPath, fileName, source string, profile *ConfigProfile) error {
	parsed, err := ParseVCFGFile(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	profile.FilesLoaded = append(profile.FilesLoaded, fileName)

	for rawKey, action := range parsed.Bindings {
		normKey := NormalizeBindKey(rawKey)
		if normKey == "" {
			continue
		}
		profile.Bindings[normKey] = BindingEntry{
			Key:        normKey,
			RawKey:     rawKey,
			Action:     action,
			IsUnbound:  action == UnboundSentinel,
			Source:     source,
			SourceFile: fileName,
			VCFGAction: action,
			VCFGSource: source,
		}
	}

	for rawKey, action := range parsed.AnalogBindings {
		normKey := NormalizeBindKey(rawKey)
		if normKey == "" {
			continue
		}
		profile.AnalogBindings[normKey] = AnalogBindingEntry{
			Key:        normKey,
			RawKey:     rawKey,
			Action:     action,
			Source:     source,
			SourceFile: fileName,
		}
	}
	return nil
}

func applyAutoexecAndLaunchExecs(gameCFGDir string, launch ParsedLaunchOptions, profile *ConfigProfile, vcfgBindings map[string]BindingEntry) error {
	autoexecPath := filepath.Join(gameCFGDir, AutoexecFileName)
	if info, err := os.Stat(autoexecPath); err == nil && !info.IsDir() {
		profile.AutoexecExists = true
		exp := &cfgExpander{
			cfgDir:       gameCFGDir,
			profile:      profile,
			vcfgBindings: vcfgBindings,
			activeStack:  make(map[string]bool),
		}
		if err := exp.expandFile(AutoexecFileName, SourceAutoexec, "autoexec", 0, false, "", 0); err != nil {
			return err
		}
	}

	for _, le := range launch.Execs {
		if profile.AutoexecExists && isAutoexecTarget(le.Target) {
			// autoexec.cfg was already loaded as Layer 4a (SourceAutoexec).
			continue
		}
		exp := &cfgExpander{
			cfgDir:       gameCFGDir,
			profile:      profile,
			vcfgBindings: vcfgBindings,
			activeStack:  make(map[string]bool),
		}
		if err := exp.expandFile(le.Target, SourceLaunchExec, "launch_exec", 0, le.Optional, "launch_options", 0); err != nil {
			return err
		}
	}
	return nil
}

type cfgExpander struct {
	cfgDir       string
	realCFGDir   string
	realChecked  bool
	profile      *ConfigProfile
	vcfgBindings map[string]BindingEntry
	activeStack  map[string]bool
}

func (e *cfgExpander) resolveContainedPath(rawTarget string) (fullPath string, relSlash string, outside bool, missing bool) {
	return resolveContainedCFGPath(e.cfgDir, &e.realCFGDir, &e.realChecked, rawTarget)
}

// resolveContainedCFGPath resolves rawTarget strictly inside cfgDir, evaluating symlinks
// to prevent directory/junction escapes while trying both `<target>.cfg` and `<target>`.
func resolveContainedCFGPath(cfgDir string, realCFGDir *string, realChecked *bool, rawTarget string) (fullPath string, relSlash string, outside bool, missing bool) {
	cleaned := strings.TrimSpace(rawTarget)
	cleaned = strings.Trim(cleaned, `"`)
	if cleaned == "" {
		return "", "", true, false
	}
	// Reject Windows drive letters or leading path separators / absolute paths.
	if filepath.IsAbs(cleaned) || strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, `\`) || (len(cleaned) >= 2 && cleaned[1] == ':') {
		return "", "", true, false
	}

	slash := strings.ReplaceAll(cleaned, `\`, "/")
	norm := path.Clean(slash)
	if norm == "." || norm == ".." || strings.HasPrefix(norm, "../") || strings.HasPrefix(norm, "/") {
		return "", "", true, false
	}

	candidates := []string{norm}
	if !strings.HasSuffix(strings.ToLower(norm), ".cfg") {
		candidates = append([]string{norm + ".cfg"}, candidates...)
	}

	absBase, err := filepath.Abs(cfgDir)
	if err != nil {
		return "", "", true, false
	}
	resolvedBase := absBase
	if realChecked != nil && realCFGDir != nil {
		if !*realChecked {
			if resolved, err := filepath.EvalSymlinks(absBase); err == nil {
				*realCFGDir = resolved
			} else {
				*realCFGDir = absBase
			}
			*realChecked = true
		}
		resolvedBase = *realCFGDir
	} else if resolved, err := filepath.EvalSymlinks(absBase); err == nil {
		resolvedBase = resolved
	}

	for _, cand := range candidates {
		joined := filepath.Join(absBase, filepath.FromSlash(cand))
		rel, err := filepath.Rel(absBase, joined)
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
			return "", "", true, false
		}

		info, err := os.Lstat(joined)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			continue
		}
		// Resolve symlinks to ensure symlink/junction targets do not escape Game CFG.
		realTarget, err := filepath.EvalSymlinks(joined)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return "", "", true, false
		}
		realRel, err := filepath.Rel(resolvedBase, realTarget)
		if err != nil || realRel == ".." || strings.HasPrefix(realRel, ".."+string(filepath.Separator)) || filepath.IsAbs(realRel) {
			return "", "", true, false
		}
		realInfo, err := os.Stat(realTarget)
		if err != nil || realInfo.IsDir() {
			if info.IsDir() {
				continue
			}
			continue
		}
		return realTarget, filepath.ToSlash(rel), false, false
	}

	return "", norm, false, true
}

func (e *cfgExpander) expandFile(rawTarget, layerSource, via string, depth int, optional bool, callerFile string, callerLine int) error {
	fullPath, relSlash, outside, missing := e.resolveContainedPath(rawTarget)
	if outside {
		e.profile.ExecIssues = append(e.profile.ExecIssues, ExecIssue{
			Kind:       ExecIssueOutsideCFGDir,
			Target:     rawTarget,
			SourceFile: callerFile,
			Line:       callerLine,
			Message:    fmt.Sprintf("blocked exec target outside Game CFG directory: %s", rawTarget),
		})
		return nil
	}
	if missing {
		if !optional {
			e.profile.ExecIssues = append(e.profile.ExecIssues, ExecIssue{
				Kind:       ExecIssueMissing,
				Target:     rawTarget,
				SourceFile: callerFile,
				Line:       callerLine,
				Message:    fmt.Sprintf("exec target not found in Game CFG: %s", rawTarget),
			})
		}
		return nil
	}

	canonicalKey := strings.ToLower(filepath.Clean(fullPath))
	if e.activeStack[canonicalKey] {
		e.profile.ExecIssues = append(e.profile.ExecIssues, ExecIssue{
			Kind:       ExecIssueCycle,
			Target:     rawTarget,
			SourceFile: callerFile,
			Line:       callerLine,
			Message:    fmt.Sprintf("cyclic exec skipped: %s", relSlash),
		})
		return nil
	}

	data, err := os.ReadFile(fullPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}

	stmts, hasBOM := ParseCFGStatements(data, relSlash)
	lineCount := countLines(data)
	e.profile.FilesLoaded = append(e.profile.FilesLoaded, relSlash)
	e.profile.ScannedCFGFiles = append(e.profile.ScannedCFGFiles, ScannedCFGFile{
		Path:      relSlash,
		HasBOM:    hasBOM,
		Depth:     depth,
		Via:       via,
		LineCount: lineCount,
	})
	if depth == 0 && strings.EqualFold(relSlash, AutoexecFileName) && hasBOM {
		e.profile.AutoexecHasBOM = true
	}

	e.activeStack[canonicalKey] = true
	defer delete(e.activeStack, canonicalKey)

	for _, stmt := range stmts {
		e.profile.CFGStatements = append(e.profile.CFGStatements, stmt)

		switch stmt.Kind {
		case StmtConvar:
			if len(stmt.Args) > 0 {
				val := strings.Join(stmt.Args, " ")
				applyLayer4Convar(e.profile, stmt.Command, val, layerSource, relSlash)
			}
		case StmtBind:
			if len(stmt.Args) >= 2 {
				applyLayer4Binding(e.profile, e.vcfgBindings, stmt.Args[0], strings.Join(stmt.Args[1:], " "), layerSource, relSlash)
			}
		case StmtBindToggle:
			if len(stmt.Args) >= 2 {
				action := "toggle " + strings.Join(stmt.Args[1:], " ")
				applyLayer4Binding(e.profile, e.vcfgBindings, stmt.Args[0], action, layerSource, relSlash)
			}
		case StmtUnbind:
			if len(stmt.Args) >= 1 {
				applyLayer4Binding(e.profile, e.vcfgBindings, stmt.Args[0], UnboundSentinel, layerSource, relSlash)
			}
		case StmtUnbindAll:
			e.profile.UnbindAllSeen = true
			e.profile.Bindings = make(map[string]BindingEntry)
		case StmtAlias:
			if len(stmt.Args) >= 1 {
				name := strings.TrimSpace(stmt.Args[0])
				body := ""
				if len(stmt.Args) >= 2 {
					body = strings.Join(stmt.Args[1:], " ")
				}
				if name != "" {
					normName := strings.ToLower(name)
					entry := AliasEntry{
						Name:       name,
						Body:       body,
						Source:     layerSource,
						SourceFile: relSlash,
						Line:       stmt.Line,
					}
					if prev, existed := e.profile.Aliases[normName]; existed {
						entry.OverriddenBody = prev.Body
						if prev.SourceFile != "" {
							entry.OverriddenSource = prev.SourceFile
						} else {
							entry.OverriddenSource = prev.Source
						}
					}
					e.profile.Aliases[normName] = entry
				}
			}
		case StmtExec:
			if len(stmt.Args) >= 1 {
				target := stmt.Args[0]
				if depth >= MaxExecDepth {
					e.profile.ExecIssues = append(e.profile.ExecIssues, ExecIssue{
						Kind:       ExecIssueMaxDepth,
						Target:     target,
						SourceFile: relSlash,
						Line:       stmt.Line,
						Message:    fmt.Sprintf("exec recursion limit (%d) reached for: %s", MaxExecDepth, target),
					})
					continue
				}
				if err := e.expandFile(target, layerSource, "exec", depth+1, stmt.Command == "execifexists", relSlash, stmt.Line); err != nil {
					return err
				}
			}
		}
	}

	return nil
}

func applyLayer4Convar(profile *ConfigProfile, name, val, source, sourceFile string) {
	normKey := strings.ToLower(strings.TrimSpace(name))
	if normKey == "" {
		return
	}
	prev, exists := profile.Convars[normKey]
	entry := ConvarEntry{
		Name:       normKey,
		Value:      val,
		Version:    -1,
		Source:     source,
		SourceFile: sourceFile,
	}
	if exists {
		entry.VCFGValue = prev.VCFGValue
		entry.VCFGSource = prev.VCFGSource
		if prev.RawKey != "" {
			entry.RawKey = prev.RawKey
			entry.Version = prev.Version
		}
		if prev.Source != source {
			entry.OverriddenValue = prev.Value
			entry.OverriddenSource = prev.Source
		} else {
			entry.OverriddenValue = prev.OverriddenValue
			entry.OverriddenSource = prev.OverriddenSource
		}
	}
	if entry.VCFGSource != "" {
		entry.OverriddenByCFG = true
	}
	profile.Convars[normKey] = entry
}

func findEquivalentBinding(bindings map[string]BindingEntry, normKey string) (string, BindingEntry, bool) {
	if entry, ok := bindings[normKey]; ok {
		return normKey, entry, true
	}
	for k, entry := range bindings {
		if BindKeysEquivalent(k, normKey) {
			return k, entry, true
		}
	}
	return "", BindingEntry{}, false
}

func applyLayer4Binding(profile *ConfigProfile, vcfgBindings map[string]BindingEntry, rawKey, action, source, sourceFile string) {
	normKey := NormalizeBindKey(rawKey)
	if normKey == "" {
		return
	}
	prevKey, prev, exists := findEquivalentBinding(profile.Bindings, normKey)
	_, vb, hasVB := findEquivalentBinding(vcfgBindings, normKey)

	displayKey := rawKey
	if exists && prevKey == normKey && prev.RawKey != "" {
		displayKey = prev.RawKey
	} else if hasVB && vb.Key == normKey && vb.RawKey != "" {
		displayKey = vb.RawKey
	}

	// Remove superseded equivalent physical key (e.g. `.vcfg` `scancode225` overridden by `autoexec` `shift`)
	// so the same physical key never appears twice in effective bindings.
	if exists && prevKey != normKey {
		delete(profile.Bindings, prevKey)
	}

	entry := BindingEntry{
		Key:        normKey,
		RawKey:     displayKey,
		Action:     action,
		IsUnbound:  action == UnboundSentinel,
		Source:     source,
		SourceFile: sourceFile,
	}
	if hasVB {
		entry.VCFGAction = vb.VCFGAction
		entry.VCFGSource = vb.VCFGSource
		entry.OverriddenByCFG = true
	}
	if exists {
		if prev.Source != source {
			entry.OverriddenAction = prev.Action
			entry.OverriddenSource = prev.Source
		} else {
			entry.OverriddenAction = prev.OverriddenAction
			entry.OverriddenSource = prev.OverriddenSource
		}
	} else if entry.VCFGSource != "" {
		entry.OverriddenAction = entry.VCFGAction
		entry.OverriddenSource = entry.VCFGSource
	}

	profile.Bindings[normKey] = entry
}

func countLines(data []byte) int {
	if len(data) == 0 {
		return 0
	}
	n := 1
	for _, b := range data {
		if b == '\n' {
			n++
		}
	}
	return n
}
