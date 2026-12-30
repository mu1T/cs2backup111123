package vcfg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestValidateManagedConvar(t *testing.T) {
	cases := []struct {
		key     string
		val     string
		wantKey string
		wantVal string
		wantErr bool
	}{
		{"sensitivity", "1.2500", "sensitivity", "1.25", false},
		{"m_yaw", "0.01650", "m_yaw", "0.0165", false},
		{"cl_radar_scale", "0.45", "cl_radar_scale", "0.45", false},
		{"cl_radar_always_centered", "true", "cl_radar_always_centered", "1", false},
		{"cl_radar_rotate", "false", "cl_radar_rotate", "0", false},
		{"cl_hud_color", "9", "cl_hud_color", "9", false},
		{"fps_max", "0", "fps_max", "0", false},
		{"fps_max", "400.4", "fps_max", "400", false},
		{"volume", "0.35", "volume", "0.35", false},
		{"rate", "786432", "rate", "786432", false},
		// Rejections
		{"sound_device_override", "guid-123", "", "", true},
		{"sv_cheats", "1", "", "", true},
		{"sensitivity", "1.2; quit", "", "", true},
		{"sensitivity", "0", "", "", true},
		{"cl_radar_scale", "2.5", "", "", true},
		{"cl_hud_color", "99", "", "", true},
		{"cl_radar_rotate", "maybe", "", "", true},
	}

	for _, tc := range cases {
		gotK, gotV, err := ValidateManagedConvar(tc.key, tc.val)
		if tc.wantErr {
			if err == nil {
				t.Errorf("ValidateManagedConvar(%q, %q) expected error, got (%q, %q)", tc.key, tc.val, gotK, gotV)
			}
			continue
		}
		if err != nil {
			t.Errorf("ValidateManagedConvar(%q, %q) unexpected error: %v", tc.key, tc.val, err)
			continue
		}
		if gotK != tc.wantKey || gotV != tc.wantVal {
			t.Errorf("ValidateManagedConvar(%q, %q) = (%q, %q), want (%q, %q)", tc.key, tc.val, gotK, gotV, tc.wantKey, tc.wantVal)
		}
	}
}

func TestManagedConvars_SaveInspectRemoveAndClearPreservingOtherBlocks(t *testing.T) {
	dir := testutil.TempDir(t)
	autoexecPath := filepath.Join(dir, AutoexecFileName)
	initial := strings.Join([]string{
		"// User custom header",
		"echo hello",
		"",
		ManagedKeybindsStartMarker,
		`bind "v" "noclip"`,
		ManagedKeybindsEndMarker,
		"",
	}, "\r\n")
	if err := os.WriteFile(autoexecPath, []byte(initial), 0644); err != nil {
		t.Fatal(err)
	}

	// 1. Save batch of overview convars
	rep, err := SaveManagedConvarsFile(dir, ManagedConvarsMutation{
		Updates: map[string]string{
			"volume":                   "0.4",
			"sensitivity":              "1.15",
			"cl_radar_scale":           "0.45",
			"cl_radar_always_centered": "0",
			"fps_max":                  "0",
		},
	})
	if err != nil {
		t.Fatalf("SaveManagedConvarsFile: %v", err)
	}
	if rep.EntryCount != 5 || len(rep.Changes) != 5 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.BackupPath == "" {
		t.Fatalf("expected backup path when modifying existing autoexec.cfg")
	}

	// Inspect confirms managed block and untouched keybinds block
	state, err := InspectManagedConvars(dir, "+exec autoexec.cfg")
	if err != nil {
		t.Fatalf("InspectManagedConvars: %v", err)
	}
	if !state.HasManagedBlock || state.MalformedBlock || !state.AutoexecInLaunchOptions || len(state.Entries) != 5 {
		t.Fatalf("unexpected state: %+v", state)
	}
	if state.Entries[0].Name != "sensitivity" || state.Entries[0].Value != "1.15" {
		t.Fatalf("expected canonical ordering starting with sensitivity, got %+v", state.Entries)
	}

	rawAfter, _ := os.ReadFile(autoexecPath)
	content := string(rawAfter)
	if !strings.Contains(content, `bind "v" "noclip"`) || !strings.Contains(content, "// User custom header") {
		t.Fatalf("other blocks were damaged:\n%s", content)
	}
	if !strings.Contains(content, "\r\n") {
		t.Fatalf("expected CRLF preservation")
	}

	// 2. Single-key update + single-key remove
	rep2, err := SaveManagedConvarsFile(dir, ManagedConvarsMutation{
		Updates:    map[string]string{"sensitivity": "1.3"},
		RemoveKeys: []string{"fps_max"},
	})
	if err != nil {
		t.Fatalf("second SaveManagedConvarsFile: %v", err)
	}
	if rep2.EntryCount != 4 || len(rep2.Changes) != 2 {
		t.Fatalf("unexpected second report: %+v", rep2)
	}

	// 3. Clear entire block leaves user content and keybinds intact
	clearRep, err := ClearManagedConvarsFile(dir)
	if err != nil {
		t.Fatalf("ClearManagedConvarsFile: %v", err)
	}
	if !clearRep.RemovedBlock || len(clearRep.Changes) != 4 {
		t.Fatalf("unexpected clear report: %+v", clearRep)
	}

	stateAfterClear, err := InspectManagedConvars(dir, "")
	if err != nil {
		t.Fatalf("InspectManagedConvars after clear: %v", err)
	}
	if stateAfterClear.HasManagedBlock || len(stateAfterClear.Entries) != 0 {
		t.Fatalf("block should be cleared: %+v", stateAfterClear)
	}
	rawFinal, _ := os.ReadFile(autoexecPath)
	if !strings.Contains(string(rawFinal), `bind "v" "noclip"`) {
		t.Fatalf("keybinds block lost after clearing convars")
	}
}

func TestManagedConvars_RefusesMalformedBlock(t *testing.T) {
	dir := testutil.TempDir(t)
	autoexecPath := filepath.Join(dir, AutoexecFileName)
	broken := ManagedConvarsStartMarker + "\nsensitivity 1.2\n"
	if err := os.WriteFile(autoexecPath, []byte(broken), 0644); err != nil {
		t.Fatal(err)
	}

	state, err := InspectManagedConvars(dir, "")
	if err != nil {
		t.Fatalf("InspectManagedConvars: %v", err)
	}
	if !state.MalformedBlock {
		t.Fatalf("expected MalformedBlock=true")
	}

	if _, err := SaveManagedConvarsFile(dir, ManagedConvarsMutation{Updates: map[string]string{"volume": "0.5"}}); err == nil {
		t.Fatalf("expected save to refuse malformed block")
	}
	if _, err := ClearManagedConvarsFile(dir); err == nil {
		t.Fatalf("expected clear to refuse malformed block")
	}
}
