package vcfg

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestManagedKeybinds_CreateUpsertRebindUnbindRemoveAndClear(t *testing.T) {
	root := testutil.TempDir(t)
	cfgDir := filepath.Join(root, "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// 1. Fresh autoexec.cfg creation (UTF-8 no BOM)
	rep1, err := SaveManagedKeybindFile(cfgDir, ManagedKeybindMutation{
		Mode:   ManagedKeybindModeUpsert,
		Key:    "mouse4",
		Action: "slot7",
	})
	if err != nil {
		t.Fatalf("SaveManagedKeybindFile create: %v", err)
	}
	if !rep1.Created || rep1.EntryCount != 1 {
		t.Fatalf("unexpected create report: %+v", rep1)
	}
	raw1, err := os.ReadFile(filepath.Join(cfgDir, AutoexecFileName))
	if err != nil {
		t.Fatalf("read created autoexec: %v", err)
	}
	if HasUTF8BOM(raw1) {
		t.Fatal("newly created autoexec.cfg must NOT contain UTF-8 BOM")
	}
	if !strings.Contains(string(raw1), ManagedKeybindsStartMarker) ||
		!strings.Contains(string(raw1), `bind "mouse4" "slot7"`) ||
		!strings.Contains(string(raw1), ManagedKeybindsEndMarker) {
		t.Fatalf("unexpected created content:\n%s", string(raw1))
	}

	// 2. Rebind mouse4 -> mouse5 WITH UnbindPreviousKey = true
	rep2, err := SaveManagedKeybindFile(cfgDir, ManagedKeybindMutation{
		Mode:              ManagedKeybindModeUpsert,
		Key:               "mouse5",
		Action:            "slot7",
		PreviousKey:       "mouse4",
		UnbindPreviousKey: true,
	})
	if err != nil {
		t.Fatalf("rebind with unbind previous: %v", err)
	}
	if rep2.EntryCount != 2 || rep2.BackupPath == "" {
		t.Fatalf("expected 2 entries and backup path, got %+v", rep2)
	}
	state, err := InspectManagedKeybinds(cfgDir, "-freq 240 +exec autoexec.cfg")
	if err != nil {
		t.Fatalf("InspectManagedKeybinds: %v", err)
	}
	if !state.HasManagedBlock || !state.AutoexecInLaunchOptions || len(state.Entries) != 2 {
		t.Fatalf("unexpected inspected state: %+v", state)
	}
	if !state.Entries[0].IsUnbound || state.Entries[0].Key != "mouse4" {
		t.Fatalf("expected mouse4 unbound entry, got %+v", state.Entries[0])
	}
	if state.Entries[1].IsUnbound || state.Entries[1].Key != "mouse5" || state.Entries[1].Action != "slot7" {
		t.Fatalf("expected mouse5 bound to slot7, got %+v", state.Entries[1])
	}

	// 3. Rebind mouse5 -> c WITHOUT unbinding previous key removes old managed mouse5 entry
	rep3, err := SaveManagedKeybindFile(cfgDir, ManagedKeybindMutation{
		Mode:              ManagedKeybindModeUpsert,
		Key:               "c",
		Action:            "slot8",
		PreviousKey:       "mouse5",
		UnbindPreviousKey: false,
	})
	if err != nil {
		t.Fatalf("rebind without unbind previous: %v", err)
	}
	if rep3.EntryCount != 2 {
		t.Fatalf("expected 2 entries (unbind mouse4 + bind c), got %+v", rep3.Entries)
	}

	// 4. Explicit unbind mode
	rep4, err := SaveManagedKeybindFile(cfgDir, ManagedKeybindMutation{
		Mode: ManagedKeybindModeUnbind,
		Key:  "j",
	})
	if err != nil {
		t.Fatalf("unbind j: %v", err)
	}
	if rep4.EntryCount != 3 {
		t.Fatalf("expected 3 entries after unbind j, got %+v", rep4.Entries)
	}

	// 5. Remove single key from managed block
	rep5, err := SaveManagedKeybindFile(cfgDir, ManagedKeybindMutation{
		Mode: ManagedKeybindModeRemove,
		Key:  "j",
	})
	if err != nil {
		t.Fatalf("remove j: %v", err)
	}
	if rep5.EntryCount != 2 {
		t.Fatalf("expected 2 entries after remove j, got %+v", rep5.Entries)
	}

	// 6. One-click ClearManagedKeybindsFile removes the entire block cleanly
	clearRep, err := ClearManagedKeybindsFile(cfgDir)
	if err != nil {
		t.Fatalf("ClearManagedKeybindsFile: %v", err)
	}
	if !clearRep.RemovedBlock || clearRep.EntryCount != 0 || len(clearRep.Changes) != 2 {
		t.Fatalf("unexpected clear report: %+v", clearRep)
	}

	stateAfter, err := InspectManagedKeybinds(cfgDir, "")
	if err != nil {
		t.Fatalf("InspectManagedKeybinds after clear: %v", err)
	}
	if stateAfter.HasManagedBlock || len(stateAfter.Entries) != 0 || stateAfter.AutoexecInLaunchOptions {
		t.Fatalf("expected clean state after clear, got %+v", stateAfter)
	}
}

func TestManagedKeybinds_PreservesCoexistingBlocksAndFormatting(t *testing.T) {
	original := strings.Join([]string{
		"// player handwritten settings",
		"sensitivity 1.5",
		`bind "v" "+voicerecord"`,
		"",
		"// ===== 准星设置（由 CS2 配置备份工具生成）=====",
		"cl_crosshairstyle 4",
		"// ===== 准星设置结束 =====",
		"",
		"// ===== 持枪视角设置（由 CS2 配置备份工具生成）=====",
		"viewmodel_presetpos 0",
		"viewmodel_fov 68",
		"// ===== 持枪视角设置结束 =====",
	}, "\r\n") + "\r\n"

	updated, rep, err := ApplyManagedKeybindText(original, ManagedKeybindMutation{
		Mode:   ManagedKeybindModeUpsert,
		Key:    "v",
		Action: "noclip",
	})
	if err != nil {
		t.Fatalf("ApplyManagedKeybindText: %v", err)
	}
	// CRLF preserved
	if !strings.Contains(updated, "\r\n") {
		t.Fatal("expected CRLF line endings to be preserved")
	}
	// Crosshair, viewmodel, and handwritten bind untouched
	for _, mustKeep := range []string{
		"sensitivity 1.5",
		`bind "v" "+voicerecord"`,
		"cl_crosshairstyle 4",
		"viewmodel_fov 68",
	} {
		if !strings.Contains(updated, mustKeep) {
			t.Fatalf("missing preserved line %q in:\n%s", mustKeep, updated)
		}
	}
	// Conflict detected for handwritten bind "v" before our block
	if len(rep.Conflicts) != 1 || rep.Conflicts[0].Key != "v" || rep.Conflicts[0].Position != ConflictPosBeforeBlock || rep.Conflicts[0].Overrides {
		t.Fatalf("expected 1 before_block conflict on v, got %+v", rep.Conflicts)
	}

	// Clearing restores exact original content byte-for-byte
	reverted, clearRep, err := ClearManagedKeybindsText(updated)
	if err != nil {
		t.Fatalf("ClearManagedKeybindsText: %v", err)
	}
	if !clearRep.RemovedBlock {
		t.Fatal("expected RemovedBlock=true")
	}
	if reverted != original {
		t.Fatalf("reverted text mismatch!\n--- got ---\n%q\n--- want ---\n%q", reverted, original)
	}
}

func TestManagedKeybinds_DetectsHandwrittenConflictsBeforeAfterAndIncludedCFG(t *testing.T) {
	root := testutil.TempDir(t)
	cfgDir := filepath.Join(root, "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	// Escape file outside cfgDir must NOT be read
	_ = os.WriteFile(filepath.Join(root, "escape.cfg"), []byte(`bind "mouse4" "quit"`), 0o644)
	_ = os.WriteFile(filepath.Join(cfgDir, "sub.cfg"), []byte("bind \"mouse4\" \"slot6\"\nbind \"z\" \"radio\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(cfgDir, "launch_extra.cfg"), []byte("bind \"shift\" \"+duck\"\nbind \"p\" \"say unrelated\"\n"), 0o644)

	autoexec := strings.Join([]string{
		`bind "f" "+lookatweapon"`,
		`exec "../escape.cfg"`,
		ManagedKeybindsStartMarker,
		`bind "f" "slot3"`,
		`bind "mouse4" "slot7"`,
		`bind "scancode225" "+sprint"`,
		ManagedKeybindsEndMarker,
		`bind "f" "drop"`,
		`bind "h" "say unrelated after block"`,
		`exec sub.cfg`,
	}, "\n") + "\n"

	if err := os.WriteFile(filepath.Join(cfgDir, AutoexecFileName), []byte(autoexec), 0o644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}

	state, err := InspectManagedKeybinds(cfgDir, "+exec autoexec.cfg +exec launch_extra.cfg")
	if err != nil {
		t.Fatalf("InspectManagedKeybinds: %v", err)
	}
	if !state.HasManagedBlock || state.MalformedBlock {
		t.Fatalf("expected valid managed block, got %+v", state)
	}

	// Should detect ONLY real conflicts (NOT unrelated keys `h`, `z`, `p` after the block):
	// 1) line 1: f before_block (overrides=false)
	// 2) line 8: f after_block (overrides=true)
	// 3) sub.cfg line 1: mouse4 included_cfg (overrides=true because exec sub.cfg is after the managed block)
	// 4) launch_extra.cfg line 1: shift launch_exec (overrides=true, matches managed `scancode225` via scancode equivalence)
	if len(state.Conflicts) != 4 {
		t.Fatalf("expected 4 real conflicts (no unrelated binds), got %d: %+v", len(state.Conflicts), state.Conflicts)
	}
	if state.Conflicts[0].Position != ConflictPosBeforeBlock || state.Conflicts[0].Overrides {
		t.Fatalf("conflict 0 = %+v, want before_block overrides=false", state.Conflicts[0])
	}
	if state.Conflicts[1].Position != ConflictPosAfterBlock || !state.Conflicts[1].Overrides {
		t.Fatalf("conflict 1 = %+v, want after_block overrides=true", state.Conflicts[1])
	}
	if state.Conflicts[2].SourceFile != "sub.cfg" || state.Conflicts[2].Position != ConflictPosIncludedCFG || !state.Conflicts[2].Overrides {
		t.Fatalf("conflict 2 = %+v, want sub.cfg included_cfg overrides=true", state.Conflicts[2])
	}
	if state.Conflicts[3].SourceFile != "launch_extra.cfg" || state.Conflicts[3].Position != ConflictPosLaunchExec || !state.Conflicts[3].Overrides {
		t.Fatalf("conflict 3 = %+v, want launch_extra.cfg launch_exec overrides=true", state.Conflicts[3])
	}

	// unbindall placed after managed block IS always reported as an overriding conflict
	withUnbindAll := autoexec + "unbindall\n"
	parsedUnbindAll := parseAutoexecManagedState(withUnbindAll, "")
	conflictsWithUnbindAll := filterActiveConflicts(parsedUnbindAll.entries, parsedUnbindAll.handwritten, parsedUnbindAll.hasBlock)
	foundUnbindAll := false
	for _, c := range conflictsWithUnbindAll {
		if c.Kind == "unbindall" && c.Overrides {
			foundUnbindAll = true
		}
	}
	if !foundUnbindAll {
		t.Fatalf("expected trailing unbindall to be flagged as overriding conflict, got %+v", conflictsWithUnbindAll)
	}

	// Upserting `shift` replaces equivalent managed `scancode225` in-place rather than duplicating the physical key
	repShift, err := SaveManagedKeybindFile(cfgDir, ManagedKeybindMutation{
		Mode:   ManagedKeybindModeUpsert,
		Key:    "shift",
		Action: "+duck",
	})
	if err != nil {
		t.Fatalf("scancode-equivalent upsert: %v", err)
	}
	if repShift.EntryCount != 3 {
		t.Fatalf("expected 3 deduplicated entries after scancode225 -> shift upsert, got %d: %+v", repShift.EntryCount, repShift.Entries)
	}

	// Saving relocates our managed block cleanly to the END of autoexec.cfg (no in-file conflicts override anymore)
	rep, err := SaveManagedKeybindFile(cfgDir, ManagedKeybindMutation{
		Mode:   ManagedKeybindModeUpsert,
		Key:    "f",
		Action: "slot2",
	})
	if err != nil {
		t.Fatalf("relocate save: %v", err)
	}
	for _, c := range rep.Conflicts {
		if c.Overrides {
			t.Fatalf("after saving at end of autoexec.cfg, no in-file conflict should override managed block, got %+v", c)
		}
	}
}

func TestManagedKeybinds_MalformedBlockAndInputValidation(t *testing.T) {
	malformed := ManagedKeybindsStartMarker + "\nbind \"f\" \"slot3\"\n"
	_, _, err := ApplyManagedKeybindText(malformed, ManagedKeybindMutation{
		Mode:   ManagedKeybindModeUpsert,
		Key:    "g",
		Action: "drop",
	})
	if !errors.Is(err, ErrMalformedManagedBindBlock) {
		t.Fatalf("expected ErrMalformedManagedBindBlock, got %v", err)
	}

	_, _, err = ClearManagedKeybindsText(malformed)
	if !errors.Is(err, ErrMalformedManagedBindBlock) {
		t.Fatalf("expected ErrMalformedManagedBindBlock on clear, got %v", err)
	}

	badKeys := []string{"", "   ", "a b", "f;quit", `f"g`, "f\ng", "f//x"}
	for _, k := range badKeys {
		if _, err := ValidateBindKey(k); err == nil {
			t.Errorf("ValidateBindKey(%q) expected error, got nil", k)
		}
	}

	badActions := []string{"", "  ", "slot1\nquit", `say "hi"`}
	for _, a := range badActions {
		if _, err := ValidateBindAction(a); err == nil {
			t.Errorf("ValidateBindAction(%q) expected error, got nil", a)
		}
	}

	// Semicolon compound action without quotes IS valid
	if got, err := ValidateBindAction("+lookatweapon; r_cleardecals"); err != nil || got != "+lookatweapon; r_cleardecals" {
		t.Fatalf("expected compound action valid, got %q, %v", got, err)
	}

	// `<unbound>` passed to upsert mode safely emits `unbind` rather than `bind "k" "<unbound>"`
	out, rep, err := ApplyManagedKeybindText("", ManagedKeybindMutation{
		Mode:   ManagedKeybindModeUpsert,
		Key:    "k",
		Action: UnboundSentinel,
	})
	if err != nil {
		t.Fatalf("unbound sentinel upsert: %v", err)
	}
	if !strings.Contains(out, `unbind "k"`) || strings.Contains(out, `<unbound>`) || !rep.Entries[0].IsUnbound {
		t.Fatalf("expected unbind statement, got:\n%s\nentries=%+v", out, rep.Entries)
	}
}

func TestResolveProfile_AutoexecLogicalKeyOverridesEquivalentVCFGScancodeWithoutDuplicate(t *testing.T) {
	root := testutil.TempDir(t)
	steamDir := filepath.Join(root, "steam")
	cfgDir := filepath.Join(root, "cs2", "game", "csgo", "cfg")
	localDir := filepath.Join(steamDir, "userdata", "1001", "730", "local", "cfg")

	for _, dir := range []string{cfgDir, localDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	_ = os.WriteFile(filepath.Join(localDir, UserKeysFileName), []byte(`"config" { "bindings" { "scancode225" "+sprint" } }`), 0o644)
	_ = os.WriteFile(filepath.Join(cfgDir, AutoexecFileName), []byte(`bind "shift" "+duck"`+"\n"), 0o644)

	profile, err := ResolveAccountProfile(steamDir, cfgDir, "1001", "+exec autoexec.cfg")
	if err != nil {
		t.Fatalf("ResolveAccountProfile: %v", err)
	}
	if _, staleExists := profile.Bindings["scancode225"]; staleExists {
		t.Fatalf("expected superseded scancode225 removed after shift override, got %+v", profile.Bindings)
	}
	shiftEntry, ok := profile.Bindings["shift"]
	if !ok || shiftEntry.Action != "+duck" || !shiftEntry.OverriddenByCFG || shiftEntry.VCFGAction != "+sprint" {
		t.Fatalf("expected shift to override scancode225 (+sprint), got %+v", shiftEntry)
	}
}
