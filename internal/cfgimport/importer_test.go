package cfgimport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/crosshair"
	"cs2backup/internal/testutil"
	"cs2backup/internal/vcfg"
)

func findItemByID(items []ImportItem, id string) (ImportItem, bool) {
	for _, it := range items {
		if it.ID == id {
			return it, true
		}
	}
	return ImportItem{}, false
}

func findStrippedByCmd(stripped []StrippedItem, substr string) (StrippedItem, bool) {
	want := strings.ToLower(substr)
	for _, s := range stripped {
		if strings.Contains(strings.ToLower(s.Command), want) || strings.Contains(strings.ToLower(s.RawLine), want) {
			return s, true
		}
	}
	return StrippedItem{}, false
}

func TestParseAndSanitize_SingleLineConsoleSnippet(t *testing.T) {
	snippet := `cl_crosshairstyle 4; cl_crosshair_length 9; viewmodel_fov 68; viewmodel_offset_x 2.5; cl_radar_scale 0.45; sensitivity 1.35; volume 0.6; bind "mwheeldown" "+jump"; unbindall; sv_cheats 1; net_graph 1`

	res, err := ParseAndSanitize(snippet)
	if err != nil {
		t.Fatalf("ParseAndSanitize failed: %v", err)
	}

	wantSafe := map[string]struct {
		cat string
		val string
	}{
		"crosshair:cl_crosshairstyle":   {CategoryCrosshair, "4"},
		"crosshair:cl_crosshair_length": {CategoryCrosshair, "9"},
		"viewmodel:viewmodel_fov":       {CategoryViewmodel, "68"},
		"viewmodel:viewmodel_offset_x":  {CategoryViewmodel, "2.5"},
		"radar:cl_radar_scale":          {CategoryRadar, "0.45"},
		"sensitivity:sensitivity":       {CategorySensitivity, "1.35"},
		"other_convars:volume":          {CategoryOtherConvars, "0.6"},
		"keybind:mwheeldown":            {CategoryKeybinds, "+jump"},
	}

	if len(res.Items) != len(wantSafe) {
		t.Fatalf("expected %d safe items, got %d: %+v", len(wantSafe), len(res.Items), res.Items)
	}
	for id, want := range wantSafe {
		got, ok := findItemByID(res.Items, id)
		if !ok {
			t.Errorf("missing safe item %q", id)
			continue
		}
		if got.Category != want.cat || got.Value != want.val || !got.Selected {
			t.Errorf("item %q mismatch: got cat=%q val=%q sel=%v, want cat=%q val=%q sel=true",
				id, got.Category, got.Value, got.Selected, want.cat, want.val)
		}
	}

	// Verify the 3 dangerous/removed commands were stripped into exact categories.
	for cmd, wantCat := range map[string]string{
		"unbindall": StripDestructive,
		"sv_cheats": StripCheat,
		"net_graph": StripRemovedCSGO,
	} {
		st, ok := findStrippedByCmd(res.StrippedItems, cmd)
		if !ok {
			t.Errorf("expected %q to be stripped", cmd)
			continue
		}
		if st.Category != wantCat {
			t.Errorf("%q stripped category = %q, want %q", cmd, st.Category, wantCat)
		}
		if strings.TrimSpace(st.Reason) == "" {
			t.Errorf("%q missing Chinese strip reason", cmd)
		}
	}
}

func TestParseAndSanitize_CrosshairShareCodeDetection(t *testing.T) {
	ch := crosshair.Default()
	ch.Style = crosshair.StyleStaticCross
	ch.Length = 10
	ch.Thickness = 3
	ch.Gap = -2
	ch.Dot = true
	ch.Color = crosshair.RGBA{R: 0, G: 255, B: 200, A: 255}
	ch.ScreenHeight = 1440
	code := crosshair.Encode(ch)

	// 1. Standalone share code mixed with console convars
	snippet := code + "\nsensitivity 1.8\n"
	res, err := ParseAndSanitize(snippet)
	if err != nil {
		t.Fatalf("ParseAndSanitize share code: %v", err)
	}
	if res.DetectedShareCode != code {
		t.Fatalf("DetectedShareCode = %q, want %q", res.DetectedShareCode, code)
	}
	if len(res.StrippedItems) != 0 {
		t.Fatalf("expected 0 stripped items for valid share code, got %+v", res.StrippedItems)
	}
	lenItem, ok := findItemByID(res.Items, "crosshair:cl_crosshair_length")
	if !ok || lenItem.Value != "10" {
		t.Fatalf("expected decoded cl_crosshair_length=10, got %+v", lenItem)
	}
	hItem, ok := findItemByID(res.Items, "crosshair:cl_crosshair_screen_height")
	if !ok || hItem.Value != "1440" {
		t.Fatalf("expected decoded cl_crosshair_screen_height=1440, got %+v", hItem)
	}

	// 2. apply_crosshair_code form
	res2, err := ParseAndSanitize("apply_crosshair_code " + code)
	if err != nil {
		t.Fatalf("ParseAndSanitize apply_crosshair_code: %v", err)
	}
	if res2.DetectedShareCode != code || len(res2.StrippedItems) != 0 {
		t.Fatalf("apply_crosshair_code failed: code=%q stripped=%+v", res2.DetectedShareCode, res2.StrippedItems)
	}

	// 3. Share code inside a comment when no explicit crosshair convars are present
	res3, err := ParseAndSanitize("// Pro crosshair: " + code + "\nvolume 0.5\n")
	if err != nil {
		t.Fatalf("ParseAndSanitize comment share code: %v", err)
	}
	if res3.DetectedShareCode != code {
		t.Fatalf("expected comment share code %q, got %q", code, res3.DetectedShareCode)
	}
	if _, ok := findItemByID(res3.Items, "crosshair:cl_crosshair_gap"); !ok {
		t.Fatalf("expected comment share code to populate crosshair items")
	}
}

func TestParseAndSanitize_AllHardStripCategories(t *testing.T) {
	t.Run("destructive_session_exec_and_credentials", func(t *testing.T) {
		raw := strings.Join([]string{
			"unbindall",
			"binddefaults",
			"reset_gameconvars",
			"quit",
			"exit",
			"disconnect",
			"kill",
			"host_writeconfig",
			"writeip",
			"writeid",
			`exec "other.cfg"`,
			`execifexists "custom.cfg"`,
			`exec_async "async.cfg"`,
			"clear",
			`con_logfile "debug.log"`,
			`sv_password "secret"`,
			`rcon_password "adminpass"`,
			`rcon_address "1.2.3.4:27015"`,
			`password "joinpass"`,
			`connect "1.2.3.4:27015"`,
			`bind f10 "quit"`,
			`alias bye "disconnect"`,
			`bind f9 "bye"`,
		}, "\n")

		res, err := ParseAndSanitize(raw)
		if err != nil {
			t.Fatalf("ParseAndSanitize: %v", err)
		}
		if len(res.Items) != 0 {
			t.Fatalf("expected 0 safe items, got %+v", res.Items)
		}
		if len(res.StrippedItems) != 23 {
			t.Fatalf("expected 23 stripped items, got %d: %+v", len(res.StrippedItems), res.StrippedItems)
		}
		for _, s := range res.StrippedItems {
			if s.Category != StripDestructive {
				t.Errorf("expected StripDestructive for %q, got %q (%s)", s.RawLine, s.Category, s.Reason)
			}
		}
	})

	t.Run("cheats_and_sv_vars", func(t *testing.T) {
		raw := strings.Join([]string{
			"sv_cheats 1",
			"noclip",
			"god",
			"mat_wireframe 2",
			"r_drawothermodels 2",
			"sv_infinite_ammo 1",
			"sv_showimpacts 1",
			`bind n "noclip"`,
			`bind k "toggle sv_cheats 0 1"`,
			`alias prac "sv_rethrow_last_grenade"`,
		}, "\n")

		res, err := ParseAndSanitize(raw)
		if err != nil {
			t.Fatalf("ParseAndSanitize: %v", err)
		}
		if len(res.Items) != 0 {
			t.Fatalf("expected 0 safe items, got %+v", res.Items)
		}
		if len(res.StrippedItems) != 10 {
			t.Fatalf("expected 10 stripped items, got %d", len(res.StrippedItems))
		}
		for _, s := range res.StrippedItems {
			if s.Category != StripCheat {
				t.Errorf("expected StripCheat for %q, got %q (%s)", s.RawLine, s.Category, s.Reason)
			}
		}
	})

	t.Run("hardware_driver_video_guids", func(t *testing.T) {
		raw := strings.Join([]string{
			`sound_device_override "{0.0.0.00000000}.{deadbeef}"`,
			`voice_device_override "{0.0.1.00000000}.{cafebabe}"`,
			`vendorid "4318"`,
			`deviceid "9999"`,
			`setting.defaultres "1280"`,
			`setting.gpu_level "0"`,
			`mat_setvideomode 1280 960 0`,
			`sys_antialiasing 4`,
			`sdl_displayindex 1`,
			`joystick_force_disabled 1`,
		}, "\n")

		res, err := ParseAndSanitize(raw)
		if err != nil {
			t.Fatalf("ParseAndSanitize: %v", err)
		}
		if len(res.Items) != 0 {
			t.Fatalf("expected 0 safe items, got %+v", res.Items)
		}
		if len(res.StrippedItems) != 10 {
			t.Fatalf("expected 10 stripped hardware items, got %d", len(res.StrippedItems))
		}
		for _, s := range res.StrippedItems {
			if s.Category != StripHardware {
				t.Errorf("expected StripHardware for %q, got %q", s.RawLine, s.Category)
			}
		}
	})

	t.Run("automation_socd_multi_input_recoil_and_cycles", func(t *testing.T) {
		raw := strings.Join([]string{
			// Direct SOCD
			`bind a "+left; -right"`,
			// Alias-based null-bind SOCD
			`alias +null_d "-left; +right"`,
			`alias -null_d "-right"`,
			`bind d "+null_d"`,
			// Multi-input jumpthrow
			`alias +jt "+jump; -attack"`,
			`alias -jt "-jump"`,
			`bind v "+jt"`,
			// Split press/release jumpthrow
			`alias +split_jt "+jump"`,
			`alias -split_jt "-attack"`,
			`bind alt "+split_jt"`,
			// Duckjump
			`bind space "+jump; +duck"`,
			// Recoil macros (+attack paired with +lookdown / pitch / m_pitch)
			`bind mouse1 "+attack; +lookdown"`,
			`alias +spray "+attack; pitch 30"`,
			`alias -spray "-attack"`,
			`bind mouse5 "+attack; toggle m_pitch 0.022 0.044"`,
			// Cyclic self-alias auto-fire
			`alias autofire "+attack; -attack; autofire"`,
			`bind g "autofire"`,
			// Mutual recursion cycle
			`alias loop1 "echo a; loop2"`,
			`alias loop2 "echo b; loop1"`,
			// State machine tainted by sv_cheats in state 2
			`alias bad_sm "bad_s1"`,
			`alias bad_s1 "volume 0.5; alias bad_sm bad_s2"`,
			`alias bad_s2 "sv_cheats 1; alias bad_sm bad_s1"`,
			`bind h "bad_sm"`,
		}, "\n")

		res, err := ParseAndSanitize(raw)
		if err != nil {
			t.Fatalf("ParseAndSanitize: %v", err)
		}
		if len(res.Items) != 0 {
			t.Fatalf("expected 0 safe items for automation/cheat macros, got %+v", res.Items)
		}

		// Check specific categories
		for _, autoCmd := range []string{"bind a", "alias +null_d", "bind d", "alias +jt", "alias +split_jt", "bind alt", "bind space", "bind mouse1", "alias +spray", "bind mouse5", "alias autofire", "bind g", "alias loop1"} {
			st, ok := findStrippedByCmd(res.StrippedItems, autoCmd)
			if !ok {
				t.Errorf("expected %q to be stripped", autoCmd)
				continue
			}
			if st.Category != StripAutomation {
				t.Errorf("%q stripped category = %q, want %q (reason: %s)", autoCmd, st.Category, StripAutomation, st.Reason)
			}
		}
		// State machine tainted by sv_cheats should propagate cheat block to bad_s1, bad_sm, and bind h!
		for _, taintCmd := range []string{"alias bad_s2", "alias bad_s1", "alias bad_sm", "bind h"} {
			st, ok := findStrippedByCmd(res.StrippedItems, taintCmd)
			if !ok {
				t.Errorf("expected tainted %q to be stripped", taintCmd)
				continue
			}
			if st.Category != StripCheat {
				t.Errorf("tainted %q stripped category = %q, want %q", taintCmd, st.Category, StripCheat)
			}
		}
	})

	t.Run("removed_csgo_convars_with_cs2_hints", func(t *testing.T) {
		raw := strings.Join([]string{
			"net_graph 1",
			"cl_righthand 0",
			"cl_interp 0",
			"cl_interp_ratio 1",
			"cl_updaterate 128",
			"cl_cmdrate 128",
			"cl_bob_lower_amt 5",
			"cl_viewmodel_shift_left_amt 0.5",
			"m_rawinput 1",
			"r_cleardecals",
			`bind f "+lookatweapon; r_cleardecals"`,
			`bindtoggle q cl_righthand`,
			// Deleted & legacy hidden crosshair convars
			"cl_crosshairgap -2",
			"cl_crosshaircolor 5",
			"cl_crosshairusealpha 1",
			"cl_crosshairsize 2.5",
			"cl_crosshairthickness 1",
			"cl_crosshairalpha 255",
		}, "\n")

		res, err := ParseAndSanitize(raw)
		if err != nil {
			t.Fatalf("ParseAndSanitize: %v", err)
		}
		if len(res.Items) != 0 {
			t.Fatalf("expected 0 safe items, got %+v", res.Items)
		}
		if len(res.StrippedItems) != 18 {
			t.Fatalf("expected 18 stripped CS:GO items, got %d", len(res.StrippedItems))
		}
		for _, s := range res.StrippedItems {
			if s.Category != StripRemovedCSGO {
				t.Errorf("expected StripRemovedCSGO for %q, got %q", s.RawLine, s.Category)
			}
			if !strings.Contains(s.Reason, "CS2") {
				t.Errorf("expected helpful CS2 hint in reason for %q, got %q", s.RawLine, s.Reason)
			}
		}
	})
}

func TestParseAndSanitize_AllowsSafeScriptsAndSingleActionHoldRelease(t *testing.T) {
	raw := `
// Safe hold-release radar zoom
alias "+radarzoom" "cl_radar_scale 0.85"
alias "-radarzoom" "cl_radar_scale 0.35"
bind "capslock" "+radarzoom"

// Safe hold-release with single restricted action (+duck / -duck) + volume boost
alias "+crouchvol" "+duck; volume 0.8"
alias "-crouchvol" "-duck; volume 0.3"
bind "ctrl" "+crouchvol"

// Safe toggle alias & state machine
alias "voice_tog" "toggle voice_modenable 0 1"
alias "vol_mode" "vol_low"
alias "vol_low" "volume 0.2; alias vol_mode vol_high"
alias "vol_high" "volume 0.7; alias vol_mode vol_low"
bind "j" "vol_mode"

// Safe plain macro
alias "dropc4" "use weapon_knife; use weapon_c4; drop; slot1"
bind "x" "dropc4"
bindtoggle "k" cl_radar_always_centered
`
	res, err := ParseAndSanitize(raw)
	if err != nil {
		t.Fatalf("ParseAndSanitize safe scripts: %v", err)
	}
	if len(res.StrippedItems) != 0 {
		t.Fatalf("expected 0 stripped items for safe scripts, got %+v", res.StrippedItems)
	}

	for _, id := range []string{
		"script:radarzoom",
		"script:crouchvol",
		"script:voice_tog",
		"script:vol_mode",
		"script:dropc4",
		"keybind:capslock",
		"keybind:ctrl",
		"keybind:j",
		"keybind:x",
		"keybind:k",
	} {
		if _, ok := findItemByID(res.Items, id); !ok {
			t.Errorf("missing expected safe item %q", id)
		}
	}
}

func TestApplyToAutoexecText_DeterministicOrderPreservesUserLinesAndDiff(t *testing.T) {
	existing := strings.Join([]string{
		"// My personal custom lines (MUST NOT BE TOUCHED)",
		"crosshair 1",
		`echo "my autoexec loaded"`,
		"",
	}, "\n")

	external := `
// External pro CFG snippet
unbindall
sv_cheats 1
sound_device_override "{GUID}"
net_graph 1
cl_crosshair_screen_height 1440
cl_crosshairstyle 4
cl_crosshair_length 9
cl_crosshair_gap -2
viewmodel_fov 68
viewmodel_offset_x 2.5
viewmodel_offset_y 1
viewmodel_offset_z -1.5
viewmodel_presetpos 3
cl_prefer_lefthanded 1
sensitivity 1.45
cl_radar_scale 0.45
volume 0.55
alias "+radarzoom" "cl_radar_scale 0.85"
alias "-radarzoom" "cl_radar_scale 0.35"
bind "capslock" "+radarzoom"
bind "mwheeldown" "+jump"
`

	// 1. Selective cherry-pick: pick only sensitivity + viewmodel_fov
	previewPartial, err := BuildPreview(existing, "", PreviewRequest{
		RawText:      external,
		SelectedIDs:  []string{"sensitivity:sensitivity", "viewmodel:viewmodel_fov"},
		UseSelection: true,
	})
	if err != nil {
		t.Fatalf("BuildPreview partial: %v", err)
	}
	if previewPartial.SelectedCount != 2 {
		t.Fatalf("expected SelectedCount=2, got %d", previewPartial.SelectedCount)
	}
	if !previewPartial.HasChanges || previewPartial.Diff == nil || previewPartial.Diff.AddCount == 0 {
		t.Fatalf("expected non-empty diff preview, got %+v", previewPartial.Diff)
	}
	if strings.Contains(previewPartial.AfterText, "cl_crosshair_length") {
		t.Fatalf("unselected crosshair item leaked into partial preview:\n%s", previewPartial.AfterText)
	}
	if !strings.Contains(previewPartial.AfterText, "viewmodel_presetpos 0") || !strings.Contains(previewPartial.AfterText, "sensitivity 1.45") {
		t.Fatalf("expected viewmodel + sensitivity in partial preview:\n%s", previewPartial.AfterText)
	}

	// 2. Full safe selection (UseSelection=false, SelectedIDs=nil)
	fullPreview, err := BuildPreview(existing, "", PreviewRequest{
		RawText: external,
	})
	if err != nil {
		t.Fatalf("BuildPreview full: %v", err)
	}
	after := fullPreview.AfterText

	// Verify user custom lines & crosshair display toggle preserved untouched
	if !strings.Contains(after, "// My personal custom lines (MUST NOT BE TOUCHED)") ||
		!strings.Contains(after, "crosshair 1") ||
		!strings.Contains(after, `echo "my autoexec loaded"`) {
		t.Fatalf("user custom lines were lost:\n%s", after)
	}

	// Verify NONE of the stripped commands appear anywhere in output
	for _, forbidden := range []string{"unbindall", "sv_cheats", "sound_device_override", "net_graph"} {
		if strings.Contains(after, forbidden) {
			t.Fatalf("stripped command %q leaked into autoexec output:\n%s", forbidden, after)
		}
	}

	// Verify deterministic block order: crosshair -> viewmodel -> convars -> scripts -> keybinds
	idxCrosshair := strings.Index(after, "// ===== 准星设置")
	idxViewmodel := strings.Index(after, "// ===== 持枪视角设置")
	idxConvars := strings.Index(after, vcfg.ManagedConvarsStartMarker)
	idxScripts := strings.Index(after, vcfg.ManagedScriptsStartMarker)
	idxKeybinds := strings.Index(after, vcfg.ManagedKeybindsStartMarker)
	if !(idxCrosshair > 0 && idxCrosshair < idxViewmodel && idxViewmodel < idxConvars && idxConvars < idxScripts && idxScripts < idxKeybinds) {
		t.Fatalf("managed blocks out of deterministic order: crosshair=%d viewmodel=%d convars=%d scripts=%d keybinds=%d\n%s",
			idxCrosshair, idxViewmodel, idxConvars, idxScripts, idxKeybinds, after)
	}

	// Verify cl_crosshair_screen_height is LAST inside crosshair block
	chEnd := strings.Index(after, "// ===== 准星设置结束 =====")
	chBlock := after[idxCrosshair:chEnd]
	chLines := strings.Split(strings.TrimSpace(chBlock), "\n")
	lastCHLine := strings.TrimSpace(chLines[len(chLines)-1])
	if !strings.HasPrefix(lastCHLine, "cl_crosshair_screen_height ") {
		t.Fatalf("expected cl_crosshair_screen_height last in crosshair block, got %q\n%s", lastCHLine, chBlock)
	}

	// Verify viewmodel_presetpos 0 is FIRST inside viewmodel block and explicit offset_y 1 was preserved
	// even though viewmodel_presetpos 3 appeared after viewmodel_offset_y in the pasted snippet.
	vmEnd := strings.Index(after, "// ===== 持枪视角设置结束 =====")
	vmBlock := after[idxViewmodel:vmEnd]
	vmLines := strings.Split(strings.TrimSpace(vmBlock), "\n")
	if len(vmLines) < 2 || strings.TrimSpace(vmLines[1]) != "viewmodel_presetpos 0" {
		t.Fatalf("expected viewmodel_presetpos 0 first in viewmodel block, got:\n%s", vmBlock)
	}
	if !strings.Contains(vmBlock, "viewmodel_offset_y 1") {
		t.Fatalf("expected explicit viewmodel_offset_y 1 to survive trailing viewmodel_presetpos 3:\n%s", vmBlock)
	}

	// 3. Re-applying the exact same import must be idempotent (zero diff on second run)
	secondPreview, err := BuildPreview(after, "", PreviewRequest{
		RawText: external,
	})
	if err != nil {
		t.Fatalf("second BuildPreview: %v", err)
	}
	if secondPreview.HasChanges {
		t.Fatalf("expected idempotent re-import to have HasChanges=false, got diff add=%d del=%d mod=%d",
			secondPreview.Diff.AddCount, secondPreview.Diff.DelCount, secondPreview.Diff.ModCount)
	}
}

func TestReadExternalCFGFile_BOMSizeAndBinaryChecks(t *testing.T) {
	dir := testutil.TempDir(t)

	// 1. UTF-8 BOM file stripped cleanly
	bomPath := filepath.Join(dir, "pro.cfg")
	bomData := append([]byte{0xEF, 0xBB, 0xBF}, []byte("sensitivity 1.25\n")...)
	if err := os.WriteFile(bomPath, bomData, 0644); err != nil {
		t.Fatalf("write bom file: %v", err)
	}
	loaded, err := ReadExternalCFGFile(bomPath)
	if err != nil {
		t.Fatalf("ReadExternalCFGFile bom: %v", err)
	}
	if !loaded.HasBOM || loaded.FileName != "pro.cfg" || loaded.Content != "sensitivity 1.25\n" {
		t.Fatalf("unexpected BOM load result: %+v", loaded)
	}

	// 2. Oversized (> 1 MB) rejected
	bigPath := filepath.Join(dir, "huge.cfg")
	if err := os.WriteFile(bigPath, make([]byte, MaxExternalCFGBytes+10), 0644); err != nil {
		t.Fatalf("write huge file: %v", err)
	}
	if _, err := ReadExternalCFGFile(bigPath); err == nil {
		t.Fatalf("expected error for >1MB file")
	}

	// 3. Binary file containing NUL rejected
	binPath := filepath.Join(dir, "binary.cfg")
	if err := os.WriteFile(binPath, []byte{'M', 'Z', 0x00, 0x01, 0x02}, 0644); err != nil {
		t.Fatalf("write binary file: %v", err)
	}
	if _, err := ReadExternalCFGFile(binPath); err == nil {
		t.Fatalf("expected error for binary NUL file")
	}

	// 4. Directory rejected
	if _, err := ReadExternalCFGFile(dir); err == nil {
		t.Fatalf("expected error when path is a directory")
	}
}

func TestImportPreviewJSONNeverEmitsNullArrays(t *testing.T) {
	preview, err := BuildPreview("", "", PreviewRequest{
		RawText:      "",
		UseSelection: true,
		SelectedIDs:  []string{},
	})
	if err != nil {
		t.Fatalf("BuildPreview empty: %v", err)
	}
	raw, err := json.Marshal(preview)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	s := string(raw)
	for _, field := range []string{`"items":null`, `"stripped_items":null`, `"categories":null`, `"warnings":null`} {
		if strings.Contains(s, field) {
			t.Errorf("JSON emitted null array %s in %s", field, s)
		}
	}
}
