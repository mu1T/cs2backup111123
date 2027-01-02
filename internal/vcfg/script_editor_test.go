package vcfg

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestCompileAndRoundTripAllSixScriptKinds(t *testing.T) {
	cfgDir := filepath.Join(testutil.TempDir(t), "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir cfg: %v", err)
	}

	scripts := []ManagedScript{
		{
			ID:       "cs2b_buy_rifle",
			Title:    "一键步枪全甲套",
			Kind:     ScriptKindMacro,
			Commands: []string{"buy ak47", "buy m4a1_silencer", "buy vesthelm", "buy defuser"},
		},
		{
			ID:              "cs2b_smoke_xhair",
			Title:           "按住烟雾弹大准星",
			Kind:            ScriptKindHoldRelease,
			PressCommands:   []string{"cl_crosshairsize 1000"},
			ReleaseCommands: []string{"cl_crosshairsize 2.5"},
		},
		{
			ID:     "cs2b_vol_cycle",
			Title:  "音量三档循环",
			Kind:   ScriptKindToggle,
			Convar: "volume",
			Values: []string{"0.15", "0.4", "0.7"},
		},
		{
			ID:     "cs2b_radar_step",
			Title:  "雷达等差步进",
			Kind:   ScriptKindIncrementVar,
			Convar: "cl_radar_scale",
			Min:    "0.3",
			Max:    "0.9",
			Step:   "0.2",
		},
		{
			ID:     "cs2b_sens_mult",
			Title:  "灵敏度倍率缩放",
			Kind:   ScriptKindMultVar,
			Convar: "sensitivity",
			Min:    "0.5",
			Max:    "2",
			Step:   "2",
		},
		{
			ID:    "cs2b_clutch",
			Title: "残局一键静音",
			Kind:  ScriptKindStateMachine,
			States: []ManagedScriptStateStep{
				{Label: "残局静音", Commands: []string{"snd_voipvolume 0", "volume 0.8", "playvol buttons/blip2 0.4"}},
				{Label: "恢复正常", Commands: []string{"snd_voipvolume 0.5", "volume 0.4", "playvol buttons/blip1 0.4"}},
			},
		},
	}

	for _, sc := range scripts {
		report, err := SaveManagedScriptFile(cfgDir, ManagedScriptMutation{Script: sc})
		if err != nil {
			t.Fatalf("SaveManagedScriptFile(%s) failed: %v", sc.ID, err)
		}
		if report == nil || report.ScriptCount == 0 {
			t.Fatalf("unexpected empty report for %s", sc.ID)
		}
	}

	// Verify autoexec.cfg contains zero nested quotes inside alias lines
	rawBytes, err := os.ReadFile(filepath.Join(cfgDir, AutoexecFileName))
	if err != nil {
		t.Fatalf("read autoexec.cfg: %v", err)
	}
	rawText := string(rawBytes)
	for _, line := range strings.Split(rawText, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "alias ") {
			if strings.Count(trim, `"`) != 4 {
				t.Fatalf("expected exactly 4 double quotes (zero nested quotes) on alias line, got: %s", trim)
			}
		}
	}

	// Round-trip inspect
	state, err := InspectManagedScripts(cfgDir, "+exec autoexec.cfg")
	if err != nil {
		t.Fatalf("InspectManagedScripts: %v", err)
	}
	if !state.HasManagedBlock || state.MalformedBlock || !state.AutoexecInLaunchOptions {
		t.Fatalf("unexpected state flags: %+v", state)
	}
	if len(state.Scripts) != len(scripts) {
		t.Fatalf("restored %d scripts, want %d", len(state.Scripts), len(scripts))
	}

	// Verify state_machine titles & state labels survived round-trip losslessly
	clutch := state.Scripts[5]
	if clutch.Title != "残局一键静音" || len(clutch.States) != 2 || clutch.States[0].Label != "残局静音" || clutch.States[1].Label != "恢复正常" {
		t.Fatalf("state_machine metadata did not round-trip: %+v", clutch)
	}

	// Verify logic.go natively recognizes the generated state_machine when bound to a key
	stmts, _ := ParseCFGStatements(rawBytes, AutoexecFileName)
	aliasMap := make(map[string]AliasEntry)
	for _, st := range stmts {
		if st.Kind == StmtAlias && len(st.Args) >= 2 {
			aliasMap[strings.ToLower(st.Args[0])] = AliasEntry{
				Name: st.Args[0],
				Body: strings.Join(st.Args[1:], " "),
			}
		}
	}
	logic := AnalyzeBindingLogic("v", "cs2b_clutch", aliasMap)
	if logic == nil || logic.Kind != LogicKindStateMachine || !logic.IsCyclic || len(logic.Steps) != 2 {
		t.Fatalf("expected logic.go to recognize generated state machine, got %+v", logic)
	}
}

func TestScriptChunkingLongCommandRoundTrip(t *testing.T) {
	longCmds := make([]string, 0, 12)
	for i := 1; i <= 12; i++ {
		longCmds = append(longCmds, "echo practice_setup_step_with_long_name_for_chunk_test")
	}

	compiled, pairs, err := CompileManagedScript(ManagedScript{
		ID:       "cs2b_long_macro",
		Title:    "超长命令自动分片",
		Kind:     ScriptKindMacro,
		Commands: longCmds,
	})
	if err != nil {
		t.Fatalf("CompileManagedScript: %v", err)
	}
	if len(pairs) < 3 {
		t.Fatalf("expected chunked aliases >= 3 pairs, got %d (%+v)", len(pairs), pairs)
	}
	for _, p := range pairs {
		if len(p.Body) > MaxAliasCommandLineLen {
			t.Fatalf("chunk %s exceeded MaxAliasCommandLineLen: len=%d", p.Name, len(p.Body))
		}
	}

	// Round-trip through parseManagedScriptsBlock restores original flat command list
	restored := parseManagedScriptsBlock(compiled.RawLines, 1)
	if len(restored) != 1 || !reflect.DeepEqual(restored[0].Commands, longCmds) {
		t.Fatalf("chunked macro failed round-trip: got %+v", restored)
	}
}

func TestScriptValidationCyclesReservedAndValveCompliance(t *testing.T) {
	// 1. Reserved built-in command rejected
	_, _, diags := ValidateManagedScript(ManagedScript{
		ID:       "toggle",
		Kind:     ScriptKindMacro,
		Commands: []string{"echo hi"},
	}, nil, "", nil, false)
	if blocked, _ := hasBlockingDiagnostic(diags); !blocked {
		t.Fatalf("expected reserved built-in ID to be blocked, got %+v", diags)
	}

	// 2. Synchronous alias cycle rejected (`a -> b -> a`)
	handwritten := []HandwrittenAliasConflict{
		{AliasName: "loop_b", Body: "cs2b_loop_a; echo x", SourceFile: AutoexecFileName, Line: 2},
	}
	_, _, cycleDiags := ValidateManagedScript(ManagedScript{
		ID:       "cs2b_loop_a",
		Kind:     ScriptKindMacro,
		Commands: []string{"loop_b"},
	}, nil, "", handwritten, false)
	hasCycleErr := false
	for _, d := range cycleDiags {
		if d.Code == "sync_alias_cycle" && d.Severity == "error" {
			hasCycleErr = true
		}
	}
	if !hasCycleErr {
		t.Fatalf("expected sync_alias_cycle error, got %+v", cycleDiags)
	}

	// 3. Delayed state-machine redefinition must NOT trigger sync_alias_cycle
	_, _, smDiags := ValidateManagedScript(ManagedScript{
		ID:   "cs2b_valid_sm",
		Kind: ScriptKindStateMachine,
		States: []ManagedScriptStateStep{
			{Label: "A", Commands: []string{"volume 0.2"}},
			{Label: "B", Commands: []string{"volume 0.6"}},
		},
	}, nil, "", nil, false)
	if blocked, msg := hasBlockingDiagnostic(smDiags); blocked {
		t.Fatalf("valid state machine should not be blocked: %s", msg)
	}

	// 4. Valve 24-action multi-input & SOCD blocked by default, allowed with AllowOfflineRestricted=true
	jumpThrow := ManagedScript{
		ID:       "cs2b_jt",
		Title:    "跳投测试",
		Kind:     ScriptKindMacro,
		Commands: []string{"+jump", "-attack"},
	}
	_, _, jtBlocked := ValidateManagedScript(jumpThrow, nil, "", nil, false)
	if blocked, _ := hasBlockingDiagnostic(jtBlocked); !blocked {
		t.Fatalf("expected +jump;-attack blocked by default, got %+v", jtBlocked)
	}
	_, _, jtAllowed := ValidateManagedScript(jumpThrow, nil, "", nil, true)
	if blocked, msg := hasBlockingDiagnostic(jtAllowed); blocked {
		t.Fatalf("expected AllowOfflineRestricted=true to allow with warning, got blocked: %s", msg)
	}

	// 5. Hold-release evaluates press & release independently (no false positive on +attack / -attack)
	_, _, hrDiags := ValidateManagedScript(ManagedScript{
		ID:              "cs2b_fire_wrap",
		Kind:            ScriptKindHoldRelease,
		PressCommands:   []string{"+attack"},
		ReleaseCommands: []string{"-attack"},
	}, nil, "", nil, false)
	if blocked, msg := hasBlockingDiagnostic(hrDiags); blocked {
		t.Fatalf("hold_release +attack/-attack should not false-positive as multi-input: %s", msg)
	}
}

func TestDualBlockOrderingAtomicBindRenameDeleteAndClear(t *testing.T) {
	cfgDir := filepath.Join(testutil.TempDir(t), "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir cfg: %v", err)
	}
	autoexecPath := filepath.Join(cfgDir, AutoexecFileName)

	// Start with handwritten lines AND an existing managed keybinds block
	initial := strings.Join([]string{
		`// player handwritten`,
		`alias "hand_radar" "cl_radar_scale 0.5"`,
		`bind "f" "+lookatweapon"`,
		``,
		ManagedKeybindsStartMarker,
		`bind "v" "+voicerecord"`,
		ManagedKeybindsEndMarker,
		``,
	}, "\n")
	if err := os.WriteFile(autoexecPath, []byte(initial), 0o644); err != nil {
		t.Fatalf("write initial autoexec: %v", err)
	}

	// 1. Save a managed script WITH same-transaction BindKey="alt"
	saveRep, err := SaveManagedScriptFile(cfgDir, ManagedScriptMutation{
		Script: ManagedScript{
			ID:              "cs2b_radar",
			Title:           "按住放大雷达",
			Kind:            ScriptKindHoldRelease,
			PressCommands:   []string{"cl_radar_scale 0.35"},
			ReleaseCommands: []string{"cl_radar_scale 0.7"},
		},
		BindKey: "alt",
	})
	if err != nil {
		t.Fatalf("SaveManagedScriptFile: %v", err)
	}
	if !reflect.DeepEqual(saveRep.BoundKeysAffected, []string{"alt"}) {
		t.Fatalf("BoundKeysAffected = %v, want [alt]", saveRep.BoundKeysAffected)
	}

	// Verify scripts block sits STRICTLY BEFORE keybinds block
	data1, _ := os.ReadFile(autoexecPath)
	text1 := string(data1)
	sIdx := strings.Index(text1, ManagedScriptsStartMarker)
	kIdx := strings.Index(text1, ManagedKeybindsStartMarker)
	if sIdx < 0 || kIdx < 0 || sIdx >= kIdx {
		t.Fatalf("expected scripts block before keybinds block (sIdx=%d, kIdx=%d):\n%s", sIdx, kIdx, text1)
	}
	if !strings.Contains(text1, `bind "alt" "+cs2b_radar"`) {
		t.Fatalf("expected atomic bind line in keybinds block:\n%s", text1)
	}

	// Keybind inspector reports zero false-positive handwritten conflicts from scripts block
	kbState, err := InspectManagedKeybinds(cfgDir, "+exec autoexec.cfg")
	if err != nil {
		t.Fatalf("InspectManagedKeybinds: %v", err)
	}
	if len(kbState.Conflicts) != 0 || len(kbState.Entries) != 2 {
		t.Fatalf("expected 2 managed keybinds and 0 conflicts, got %+v", kbState)
	}

	// 2. Subsequent SaveManagedKeybind still preserves scripts block strictly BEFORE keybinds block
	if _, err := SaveManagedKeybindFile(cfgDir, ManagedKeybindMutation{
		Mode:   ManagedKeybindModeUpsert,
		Key:    "c",
		Action: "slot7",
	}); err != nil {
		t.Fatalf("SaveManagedKeybindFile: %v", err)
	}
	data2, _ := os.ReadFile(autoexecPath)
	text2 := string(data2)
	if strings.Index(text2, ManagedScriptsStartMarker) >= strings.Index(text2, ManagedKeybindsStartMarker) {
		t.Fatalf("scripts block must remain before keybinds block after keybind save:\n%s", text2)
	}

	// 3. Rename script `cs2b_radar` -> `cs2b_bigmap` automatically updates bound key `alt` -> `+cs2b_bigmap`
	renRep, err := SaveManagedScriptFile(cfgDir, ManagedScriptMutation{
		PreviousID: "cs2b_radar",
		Script: ManagedScript{
			ID:              "cs2b_bigmap",
			Title:           "按住放大全景图",
			Kind:            ScriptKindHoldRelease,
			PressCommands:   []string{"cl_radar_scale 0.3"},
			ReleaseCommands: []string{"cl_radar_scale 0.7"},
		},
	})
	if err != nil {
		t.Fatalf("rename SaveManagedScriptFile: %v", err)
	}
	if !reflect.DeepEqual(renRep.BoundKeysAffected, []string{"alt"}) {
		t.Fatalf("expected rename to update bound key alt, got %v", renRep.BoundKeysAffected)
	}
	data3, _ := os.ReadFile(autoexecPath)
	if !strings.Contains(string(data3), `bind "alt" "+cs2b_bigmap"`) {
		t.Fatalf("expected alt bind updated to +cs2b_bigmap:\n%s", string(data3))
	}

	// 4. Delete script with RemoveBoundKeybinds=true removes both script block and `alt` bind while keeping `v` and `c`
	delRep, err := DeleteManagedScriptFile(cfgDir, ManagedScriptDeleteRequest{
		ID:                  "cs2b_bigmap",
		RemoveBoundKeybinds: true,
	})
	if err != nil {
		t.Fatalf("DeleteManagedScriptFile: %v", err)
	}
	if !delRep.RemovedBlock || !reflect.DeepEqual(delRep.BoundKeysAffected, []string{"alt"}) {
		t.Fatalf("unexpected delete report: %+v", delRep)
	}
	data4, _ := os.ReadFile(autoexecPath)
	text4 := string(data4)
	if strings.Contains(text4, ManagedScriptsStartMarker) || strings.Contains(text4, `bind "alt"`) {
		t.Fatalf("expected scripts block & alt bind removed:\n%s", text4)
	}
	if !strings.Contains(text4, `bind "v" "+voicerecord"`) || !strings.Contains(text4, `alias "hand_radar"`) {
		t.Fatalf("expected untouched keybinds and handwritten lines preserved:\n%s", text4)
	}
}

func TestScriptFallbackInferenceAndMalformedBlockRefusal(t *testing.T) {
	// 1. Hand-edited managed block without @cs2b-script metadata still infers hold_release & macro cleanly
	handEdited := strings.Join([]string{
		ManagedScriptsStartMarker,
		`alias "+custom_rad" "cl_radar_scale 0.35"`,
		`alias "-custom_rad" "cl_radar_scale 0.7"`,
		`alias "quick_buy" "buy ak47; buy vesthelm"`,
		ManagedScriptsEndMarker,
	}, "\n")
	parsed := parseAutoexecScriptsState(handEdited, "")
	if !parsed.hasBlock || parsed.malformed || len(parsed.scripts) != 2 {
		t.Fatalf("expected 2 inferred scripts, got %+v", parsed)
	}
	if parsed.scripts[0].Kind != ScriptKindHoldRelease || parsed.scripts[0].ID != "custom_rad" {
		t.Fatalf("expected inferred hold_release custom_rad, got %+v", parsed.scripts[0])
	}
	if parsed.scripts[1].Kind != ScriptKindMacro || parsed.scripts[1].ID != "quick_buy" {
		t.Fatalf("expected inferred macro quick_buy, got %+v", parsed.scripts[1])
	}

	// 2. Malformed block refuses writes
	broken := ManagedScriptsStartMarker + "\nalias a b\n"
	if _, _, err := ApplyManagedScriptText(broken, "", ManagedScriptMutation{
		Script: ManagedScript{ID: "cs2b_ok", Kind: ScriptKindMacro, Commands: []string{"echo ok"}},
	}); !errors.Is(err, ErrMalformedManagedScriptBlock) {
		t.Fatalf("expected ErrMalformedManagedScriptBlock, got %v", err)
	}

	// 3. Included exec sub-CFG & launch +exec handwritten alias conflicts detected
	cfgDir := filepath.Join(testutil.TempDir(t), "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir cfg: %v", err)
	}
	_ = os.WriteFile(filepath.Join(cfgDir, "sub.cfg"), []byte(`alias "cs2b_clash" "echo from_sub"`), 0o644)
	_ = os.WriteFile(filepath.Join(cfgDir, "launch_override.cfg"), []byte(`alias "cs2b_clash" "echo from_launch"`), 0o644)
	autoexec := strings.Join([]string{
		`exec sub.cfg`,
		ManagedScriptsStartMarker,
		`// @cs2b-script {"id":"cs2b_clash","kind":"macro","title":"冲突测试"}`,
		`alias "cs2b_clash" "echo managed"`,
		ManagedScriptsEndMarker,
	}, "\n")
	_ = os.WriteFile(filepath.Join(cfgDir, AutoexecFileName), []byte(autoexec), 0o644)

	state, err := InspectManagedScripts(cfgDir, "+exec autoexec.cfg +exec launch_override.cfg")
	if err != nil {
		t.Fatalf("InspectManagedScripts: %v", err)
	}
	if len(state.Conflicts) != 2 {
		t.Fatalf("expected 2 conflicts (sub.cfg + launch_override.cfg), got %+v", state.Conflicts)
	}
}
