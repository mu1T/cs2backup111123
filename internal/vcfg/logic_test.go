package vcfg

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"cs2backup/internal/testutil"
)

func TestAnalyzeBindingLogic_ToggleAndBindToggle(t *testing.T) {
	// Boolean bindtoggle (normalized to `toggle <cvar>`)
	boolLogic := AnalyzeBindingLogic("k", "toggle cl_radar_always_centered", nil)
	if boolLogic == nil {
		t.Fatal("expected toggle logic for boolean toggle, got nil")
	}
	if boolLogic.Kind != LogicKindToggle || boolLogic.Convar != "cl_radar_always_centered" {
		t.Fatalf("unexpected bool toggle logic: %+v", boolLogic)
	}
	if !reflect.DeepEqual(boolLogic.Values, []string{"0", "1"}) {
		t.Fatalf("Values = %v, want [0 1]", boolLogic.Values)
	}
	if !boolLogic.IsCyclic || len(boolLogic.Steps) != 2 {
		t.Fatalf("expected cyclic 2-step logic, got %+v", boolLogic)
	}

	// Multi-value toggle (normalized from `bindtoggle "k" "cl_radar_scale" "0.35 0.7 1.0"` -> unquoted args)
	multiLogic := AnalyzeBindingLogic("c", `toggle cl_radar_scale 0.35 0.7 1.0`, nil)
	if multiLogic == nil {
		t.Fatal("expected multi-value toggle logic, got nil")
	}
	if multiLogic.Kind != LogicKindToggle || multiLogic.Convar != "cl_radar_scale" {
		t.Fatalf("unexpected multi toggle: %+v", multiLogic)
	}
	if !reflect.DeepEqual(multiLogic.Values, []string{"0.35", "0.7", "1.0"}) {
		t.Fatalf("Values = %v, want [0.35 0.7 1.0]", multiLogic.Values)
	}
	if len(multiLogic.Steps) != 3 || multiLogic.Steps[2].NextTarget != "状态 1" {
		t.Fatalf("expected wrap-around 3 steps, got %+v", multiLogic.Steps)
	}

	// Quoted empty string and spaced values must be preserved intact
	emptyValLogic := AnalyzeBindingLogic("h", `toggle cl_custom "" "alpha beta"`, nil)
	if emptyValLogic == nil || !reflect.DeepEqual(emptyValLogic.Values, []string{`""`, `"alpha beta"`}) {
		t.Fatalf("expected preserved empty and spaced toggle values, got %+v", emptyValLogic)
	}

	// Nested `bindtoggle` inside another key's action rebinds another key; must NOT be misclassified as toggle on "p"
	if nested := AnalyzeBindingLogic("p", `bindtoggle k cl_radar_scale`, nil); nested != nil {
		t.Fatalf("nested bindtoggle inside action should not be classified as toggle on p, got %+v", nested)
	}

	// Alias-wrapped toggle
	aliases := map[string]AliasEntry{
		"rad_tog": {Name: "rad_tog", Body: "toggle cl_radar_scale 0.4 0.85", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 10},
	}
	wrapped := AnalyzeBindingLogic("x", "rad_tog", aliases)
	if wrapped == nil || wrapped.Kind != LogicKindToggle || wrapped.Convar != "cl_radar_scale" {
		t.Fatalf("expected alias-wrapped toggle, got %+v", wrapped)
	}
	if !reflect.DeepEqual(wrapped.Values, []string{"0.4", "0.85"}) {
		t.Fatalf("wrapped Values = %v, want [0.4 0.85]", wrapped.Values)
	}
}

func TestAnalyzeBindingLogic_IncrementVar(t *testing.T) {
	// Positive small step -> enumerated preview values
	inc := AnalyzeBindingLogic("mwheelup", "incrementvar cl_radar_scale 0.4 0.8 0.2", nil)
	if inc == nil {
		t.Fatal("expected incrementvar logic, got nil")
	}
	if inc.Kind != LogicKindIncrementVar || inc.Convar != "cl_radar_scale" {
		t.Fatalf("unexpected incrementvar: %+v", inc)
	}
	if inc.Min != "0.4" || inc.Max != "0.8" || inc.Delta != "0.2" {
		t.Fatalf("unexpected bounds: %+v", inc)
	}
	if !reflect.DeepEqual(inc.Values, []string{"0.4", "0.6", "0.8"}) {
		t.Fatalf("Values = %v, want [0.4 0.6 0.8]", inc.Values)
	}

	// Negative step -> descending enumerated preview values
	dec := AnalyzeBindingLogic("pgdn", "incrementvar volume 0.1 0.5 -0.2", nil)
	if dec == nil || dec.Kind != LogicKindIncrementVar {
		t.Fatalf("expected negative incrementvar, got %+v", dec)
	}
	if !reflect.DeepEqual(dec.Values, []string{"0.5", "0.3", "0.1"}) {
		t.Fatalf("descending Values = %v, want [0.5 0.3 0.1]", dec.Values)
	}

	// Large range (too many steps) -> falls back to summary step without overflowing pills
	large := AnalyzeBindingLogic("kp_plus", "incrementvar fps_max 60 400 10", nil)
	if large == nil || large.Kind != LogicKindIncrementVar {
		t.Fatalf("expected large incrementvar, got %+v", large)
	}
	if len(large.Values) != 0 || len(large.Steps) != 1 {
		t.Fatalf("expected empty Values and 1 summary step for large range, got %+v", large)
	}
}

func TestAnalyzeBindingLogic_HoldReleasePairedAliases(t *testing.T) {
	aliases := map[string]AliasEntry{
		"+BigRadar": {Name: "+BigRadar", Body: "cl_radar_scale 0.35; cl_radar_always_centered 0", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 3},
		"-bigradar": {Name: "-bigradar", Body: "cl_radar_scale 0.7; cl_radar_always_centered 1", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 4},
		"+onlyplus": {Name: "+onlyplus", Body: "+lookatweapon; r_cleardecals", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 6},
	}

	// Paired +foo / -foo (case-insensitive)
	hr := AnalyzeBindingLogic("capslock", "+bigradar", aliases)
	if hr == nil {
		t.Fatal("expected hold_release logic, got nil")
	}
	if hr.Kind != LogicKindHoldRelease {
		t.Fatalf("Kind = %q, want %q", hr.Kind, LogicKindHoldRelease)
	}
	if hr.HoldAlias != "+BigRadar" || hr.ReleaseAlias != "-bigradar" {
		t.Fatalf("unexpected pair: hold=%q release=%q", hr.HoldAlias, hr.ReleaseAlias)
	}
	if len(hr.Steps) != 2 || len(hr.Steps[0].Commands) != 2 || len(hr.Steps[1].Commands) != 2 {
		t.Fatalf("expected 2 hold/release steps with 2 cmds each, got %+v", hr.Steps)
	}

	// Unpaired +onlyplus is NOT falsely classified as hold_release
	if got := AnalyzeBindingLogic("f", "+onlyplus", aliases); got != nil {
		t.Fatalf("unpaired +onlyplus should not be classified as structured logic, got %+v", got)
	}

	// Engine built-in +forward without alias definitions is nil
	if got := AnalyzeBindingLogic("w", "+forward", aliases); got != nil {
		t.Fatalf("built-in +forward should return nil, got %+v", got)
	}

	// Compound bind containing +BigRadar does NOT auto-fire -bigradar in CS2 -> must not be classified as hold_release
	if got := AnalyzeBindingLogic("k", "slot1; +bigradar", aliases); got != nil {
		t.Fatalf("compound bind with +bigradar should not be classified as hold_release, got %+v", got)
	}
}

func TestAnalyzeBindingLogic_CyclicStateMachineDispatcherAndRebind(t *testing.T) {
	// Pattern A1: 3-state dispatcher alias (`alias ch_cycle ch_1`, ...)
	dispatcherAliases := map[string]AliasEntry{
		"ch_cycle": {Name: "ch_cycle", Body: "ch_rifle", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 10},
		"ch_rifle": {Name: "ch_rifle", Body: "cl_crosshair_length 3; alias ch_cycle ch_nade", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 11},
		"ch_nade":  {Name: "ch_nade", Body: "cl_crosshair_length 1000; alias ch_cycle ch_dot", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 12},
		"ch_dot":   {Name: "ch_dot", Body: "cl_crosshairdot 1; cl_crosshair_length 0; alias ch_cycle ch_rifle", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 13},
	}

	sm := AnalyzeBindingLogic("4", "ch_cycle", dispatcherAliases)
	if sm == nil {
		t.Fatal("expected dispatcher state_machine logic, got nil")
	}
	if sm.Kind != LogicKindStateMachine || !sm.IsCyclic || sm.DispatcherName != "ch_cycle" {
		t.Fatalf("unexpected dispatcher state machine: %+v", sm)
	}
	if len(sm.Steps) != 3 {
		t.Fatalf("len(Steps) = %d, want 3: %+v", len(sm.Steps), sm.Steps)
	}
	if sm.Steps[0].AliasName != "ch_rifle" || sm.Steps[0].NextTarget != "ch_nade" || !reflect.DeepEqual(sm.Steps[0].Commands, []string{"cl_crosshair_length 3"}) {
		t.Fatalf("unexpected step 0: %+v", sm.Steps[0])
	}
	if sm.Steps[2].AliasName != "ch_dot" || sm.Steps[2].NextTarget != "ch_rifle" {
		t.Fatalf("unexpected step 2: %+v", sm.Steps[2])
	}

	// Pattern B: Key re-bind loop (`bind "v" "voice_on"`, `alias voice_on "...; bind v voice_off"`)
	rebindAliases := map[string]AliasEntry{
		"voice_on":  {Name: "voice_on", Body: "voice_modenable 1; echo ON; bind v voice_off", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 20},
		"voice_off": {Name: "voice_off", Body: "voice_modenable 0; echo OFF; bind V voice_on", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 21},
	}
	rb := AnalyzeBindingLogic("V", "voice_on", rebindAliases)
	if rb == nil {
		t.Fatal("expected re-bind state_machine logic, got nil")
	}
	if rb.Kind != LogicKindStateMachine || !rb.IsCyclic {
		t.Fatalf("unexpected re-bind state machine: %+v", rb)
	}
	if len(rb.Steps) != 2 || rb.Steps[0].NextTarget != "voice_off" || rb.Steps[1].NextTarget != "voice_on" {
		t.Fatalf("unexpected re-bind steps: %+v", rb.Steps)
	}
	if !reflect.DeepEqual(rb.Steps[0].Commands, []string{"voice_modenable 1", "echo ON"}) {
		t.Fatalf("expected transition bind stripped from payload commands, got %v", rb.Steps[0].Commands)
	}

	// Safety: mutual non-transition recursion must terminate cleanly and return nil
	loopAliases := map[string]AliasEntry{
		"a": {Name: "a", Body: "b"},
		"b": {Name: "b", Body: "a"},
	}
	if got := AnalyzeBindingLogic("p", "a", loopAliases); got != nil {
		t.Fatalf("non-transition mutual recursion should return nil, got %+v", got)
	}

	// Wrapper alias pointing to a dispatcher state machine (`alias wrap "ch_cycle"`)
	wrappedAliases := map[string]AliasEntry{
		"wrap":     {Name: "wrap", Body: "ch_cycle", Source: SourceAutoexec, SourceFile: "autoexec.cfg", Line: 9},
		"ch_cycle": dispatcherAliases["ch_cycle"],
		"ch_rifle": dispatcherAliases["ch_rifle"],
		"ch_nade":  dispatcherAliases["ch_nade"],
		"ch_dot":   dispatcherAliases["ch_dot"],
	}
	wsm := AnalyzeBindingLogic("4", "wrap", wrappedAliases)
	if wsm == nil || wsm.Kind != LogicKindStateMachine || !wsm.IsCyclic || len(wsm.Steps) != 3 {
		t.Fatalf("expected wrapper alias to resolve 3-state cyclic state machine, got %+v", wsm)
	}

	// Cross-scancode key re-bind loop (`scancode25` == `v`)
	scRb := AnalyzeBindingLogic("scancode25", "voice_on", rebindAliases)
	if scRb == nil || scRb.Kind != LogicKindStateMachine || !scRb.IsCyclic || len(scRb.Steps) != 2 {
		t.Fatalf("expected scancode25 re-bind loop to match bind v, got %+v", scRb)
	}

	// Inline re-bind loop directly on the bind action (`bind "v" "voice_modenable 1; bind v voice_off"`)
	inlineRb := AnalyzeBindingLogic("v", "voice_modenable 1; bind v voice_off", rebindAliases)
	if inlineRb == nil || inlineRb.Kind != LogicKindStateMachine || len(inlineRb.Steps) < 2 {
		t.Fatalf("expected inline re-bind loop state machine, got %+v", inlineRb)
	}
}

func TestProfileAndSemanticDiff_LogicAttachmentAndSemanticChangeDetection(t *testing.T) {
	root := testutil.TempDir(t)
	steamDir := filepath.Join(root, "steam")
	cfgDir := filepath.Join(root, "cs2", "game", "csgo", "cfg")
	leftLocal := filepath.Join(steamDir, "userdata", "1001", "730", "local", "cfg")
	rightLocal := filepath.Join(steamDir, "userdata", "1002", "730", "local", "cfg")

	for _, dir := range []string{cfgDir, leftLocal, rightLocal} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	// Both accounts bind "v" to "rad_mode" in .vcfg, but +exec different sub-CFGs defining rad_mode differently.
	userKeys := `"config"
{
	"bindings"
	{
		"v" "rad_mode"
		"x" "incrementvar volume 0.1 0.9 0.2"
	}
}
`
	_ = os.WriteFile(filepath.Join(leftLocal, UserKeysFileName), []byte(userKeys), 0o644)
	_ = os.WriteFile(filepath.Join(rightLocal, UserKeysFileName), []byte(userKeys), 0o644)

	_ = os.WriteFile(filepath.Join(cfgDir, "left.cfg"), []byte(`alias rad_mode "toggle cl_radar_scale 0.35 0.7"`), 0o644)
	_ = os.WriteFile(filepath.Join(cfgDir, "right.cfg"), []byte(`alias rad_mode "toggle cl_radar_scale 0.45 0.9"`), 0o644)

	leftProfile, err := ResolveAccountProfile(steamDir, cfgDir, "1001", "+exec left.cfg")
	if err != nil {
		t.Fatalf("left ResolveAccountProfile: %v", err)
	}
	rightProfile, err := ResolveAccountProfile(steamDir, cfgDir, "1002", "+exec right.cfg")
	if err != nil {
		t.Fatalf("right ResolveAccountProfile: %v", err)
	}

	if leftProfile.Bindings["v"].Logic == nil || leftProfile.Bindings["v"].Logic.Kind != LogicKindToggle {
		t.Fatalf("expected left v logic toggle, got %+v", leftProfile.Bindings["v"])
	}
	if leftProfile.Bindings["x"].Logic == nil || leftProfile.Bindings["x"].Logic.Kind != LogicKindIncrementVar {
		t.Fatalf("expected left x logic incrementvar, got %+v", leftProfile.Bindings["x"])
	}

	report := BuildSemanticDiff(leftProfile, rightProfile, SemanticDiffOptions{
		Mode:       SemanticDiffModeCrossAccount,
		LeftLabel:  "1001",
		RightLabel: "1002",
	})

	vDiff := findBindingDiff(t, report.Bindings, "v")
	if vDiff.Status != SemanticStatusModified {
		t.Fatalf("v status = %q, want modified when underlying alias logic differs", vDiff.Status)
	}
	if vDiff.LeftLogic == nil || vDiff.RightLogic == nil {
		t.Fatalf("expected LeftLogic and RightLogic populated on semantic binding diff: %+v", vDiff)
	}
	if !reflect.DeepEqual(vDiff.LeftLogic.Values, []string{"0.35", "0.7"}) || !reflect.DeepEqual(vDiff.RightLogic.Values, []string{"0.45", "0.9"}) {
		t.Fatalf("unexpected left/right logic values: %v vs %v", vDiff.LeftLogic.Values, vDiff.RightLogic.Values)
	}

	xDiff := findBindingDiff(t, report.Bindings, "x")
	if xDiff.Status != SemanticStatusSame {
		t.Fatalf("x status = %q, want same when incrementvar logic is identical", xDiff.Status)
	}
}

func TestAnalyzeBindingLogicMultVarCompanionAndInvolvedAliases(t *testing.T) {
	// 1. Direct multvar growing & shrinking + companion command preservation
	grow := AnalyzeBindingLogic("m", "multvar volume 0.1 0.8 2; playvol buttons/blip1 0.4", nil)
	if grow == nil || grow.Kind != LogicKindMultVar || grow.Factor != "2" {
		t.Fatalf("expected multvar logic, got %+v", grow)
	}
	wantGrow := []string{"0.1", "0.2", "0.4", "0.8"}
	if !reflect.DeepEqual(grow.Values, wantGrow) {
		t.Fatalf("multvar grow values = %v, want %v", grow.Values, wantGrow)
	}
	if len(grow.Steps) != 4 || len(grow.Steps[0].Commands) != 2 || grow.Steps[0].Commands[1] != "playvol buttons/blip1 0.4" {
		t.Fatalf("expected companion command preserved on multvar step, got %+v", grow.Steps)
	}

	shrink := AnalyzeBindingLogic("n", "multvar sensitivity 0.5 2 0.5", nil)
	if shrink == nil || !reflect.DeepEqual(shrink.Values, []string{"2", "1", "0.5"}) {
		t.Fatalf("expected shrinking multvar values [2 1 0.5], got %+v", shrink)
	}

	// 2. Wrapper alias around toggle records InvolvedAliases so UI can deduplicate cleanly
	aliases := map[string]AliasEntry{
		"rad_wrap":  {Name: "rad_wrap", Body: "toggle cl_radar_scale 0.35 0.7; echo radar"},
		"+zoom_rad": {Name: "+zoom_rad", Body: "cl_radar_scale 0.3"},
		"-zoom_rad": {Name: "-zoom_rad", Body: "cl_radar_scale 0.7"},
	}
	wrapped := AnalyzeBindingLogic("c", "rad_wrap", aliases)
	if wrapped == nil || wrapped.Kind != LogicKindToggle {
		t.Fatalf("expected wrapped toggle, got %+v", wrapped)
	}
	if !reflect.DeepEqual(wrapped.InvolvedAliases, []string{"rad_wrap"}) {
		t.Fatalf("expected InvolvedAliases=[rad_wrap], got %v", wrapped.InvolvedAliases)
	}
	if len(wrapped.Steps) != 2 || len(wrapped.Steps[0].Commands) != 2 || wrapped.Steps[0].Commands[1] != "echo radar" {
		t.Fatalf("expected companion echo command preserved in toggle steps, got %+v", wrapped.Steps)
	}

	// 3. Standalone unbound +zoom_rad/-zoom_rad detected by AnalyzeStandaloneAliases
	standalone := AnalyzeStandaloneAliases(aliases, map[string]bool{"rad_wrap": true})
	if len(standalone) != 1 || standalone["+zoom_rad"] == nil || standalone["+zoom_rad"].Kind != LogicKindHoldRelease {
		t.Fatalf("expected standalone hold_release for +zoom_rad, got %+v", standalone)
	}
}
