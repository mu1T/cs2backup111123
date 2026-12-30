package app

import (
	"bytes"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
	"cs2backup/internal/vcfg"
)

func setupIsolatedConvarAppService(t *testing.T) (*AppService, string) {
	t.Helper()
	tmp := testutil.TempDir(t)
	cfgDir := filepath.Join(tmp, "cs2", "game", "csgo", "cfg")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatalf("mkdir cfg dir: %v", err)
	}
	svc := NewAppServiceWithConfigDir(filepath.Join(tmp, "appconfig"))
	if err := svc.SetCS2Path(cfgDir); err != nil {
		t.Fatalf("SetCS2Path: %v", err)
	}
	return svc, cfgDir
}

func TestAppServiceManagedConvarsRoundTrip(t *testing.T) {
	svc, cfgDir := setupIsolatedConvarAppService(t)

	// Initial inspect on missing autoexec.cfg should succeed cleanly
	state, err := svc.GetManagedConvars("")
	if err != nil {
		t.Fatalf("GetManagedConvars empty: %v", err)
	}
	if state.AutoexecExists || state.HasManagedBlock || len(state.Entries) != 0 {
		t.Fatalf("expected clean initial state, got %+v", state)
	}

	// Save batch updates
	rep, err := svc.SaveManagedConvars(vcfg.ManagedConvarsMutation{
		Updates: map[string]string{
			"sensitivity":                     "1.45",
			"cl_hud_radar_scale":              "1.15",
			"cl_radar_always_centered":        "0",
			"cl_hud_telemetry_frametime_show": "2",
		},
	})
	if err != nil {
		t.Fatalf("SaveManagedConvars: %v", err)
	}
	if !rep.Created || rep.EntryCount != 4 || len(rep.Changes) != 4 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Re-inspect should reflect persisted values
	state2, err := svc.GetManagedConvars("")
	if err != nil {
		t.Fatalf("GetManagedConvars after save: %v", err)
	}
	if !state2.AutoexecExists || !state2.HasManagedBlock || len(state2.Entries) != 4 {
		t.Fatalf("expected 4 persisted entries, got %+v", state2)
	}

	// Remove one key and update another
	rep2, err := svc.SaveManagedConvars(vcfg.ManagedConvarsMutation{
		Updates:    map[string]string{"sensitivity": "1.6"},
		RemoveKeys: []string{"cl_radar_always_centered"},
	})
	if err != nil {
		t.Fatalf("SaveManagedConvars update+remove: %v", err)
	}
	if rep2.EntryCount != 3 {
		t.Fatalf("expected 3 entries after remove, got %d", rep2.EntryCount)
	}

	// Forbidden key (sound_device_override) must be rejected without modifying file
	beforeBytes, _ := os.ReadFile(filepath.Join(cfgDir, "autoexec.cfg"))
	if _, err := svc.SaveManagedConvars(vcfg.ManagedConvarsMutation{
		Updates: map[string]string{"sound_device_override": "some-guid"},
	}); err == nil {
		t.Fatalf("expected error for sound_device_override")
	}
	afterBytes, _ := os.ReadFile(filepath.Join(cfgDir, "autoexec.cfg"))
	if !bytes.Equal(beforeBytes, afterBytes) {
		t.Fatalf("autoexec.cfg was modified on rejected mutation")
	}

	// Clear managed block cleanly
	clearRep, err := svc.ClearManagedConvars()
	if err != nil {
		t.Fatalf("ClearManagedConvars: %v", err)
	}
	if !clearRep.RemovedBlock || len(clearRep.Changes) != 3 {
		t.Fatalf("unexpected clear report: %+v", clearRep)
	}

	state3, err := svc.GetManagedConvars("")
	if err != nil {
		t.Fatalf("GetManagedConvars after clear: %v", err)
	}
	if state3.HasManagedBlock || len(state3.Entries) != 0 {
		t.Fatalf("expected empty managed block after clear, got %+v", state3)
	}
}

func TestAppServiceSaveConfigCardFile(t *testing.T) {
	svc, _ := setupIsolatedConvarAppService(t)
	outDir := testutil.TempDir(t)

	// Valid minimal 1x1 PNG header + bytes
	validPNG := append([]byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}, []byte("fake-ihdr-body")...)
	pngDataURL := "data:image/png;base64," + base64.StdEncoding.EncodeToString(validPNG)

	// 1. Save PNG with automatic extension append
	pngTarget := filepath.Join(outDir, "my-card")
	svc.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		if !strings.HasSuffix(defaultFilename, ".png") {
			t.Errorf("expected .png default filename, got %q", defaultFilename)
		}
		return pngTarget, nil
	})
	savedPNG, err := svc.SaveConfigCardFile("player:card", "png", pngDataURL)
	if err != nil {
		t.Fatalf("SaveConfigCardFile png: %v", err)
	}
	if savedPNG != pngTarget+".png" {
		t.Fatalf("expected %q, got %q", pngTarget+".png", savedPNG)
	}
	gotBytes, err := os.ReadFile(savedPNG)
	if err != nil || !bytes.Equal(gotBytes, validPNG) {
		t.Fatalf("written PNG mismatch: err=%v len=%d", err, len(gotBytes))
	}

	// 2. Save Markdown
	mdTarget := filepath.Join(outDir, "my-card.md")
	svc.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		return mdTarget, nil
	})
	mdContent := "# 我的 CS2 配置名片\n- eDPI: 800\n"
	savedMD, err := svc.SaveConfigCardFile("my-card", "md", mdContent)
	if err != nil {
		t.Fatalf("SaveConfigCardFile md: %v", err)
	}
	if savedMD != mdTarget {
		t.Fatalf("expected %q, got %q", mdTarget, savedMD)
	}
	gotMD, err := os.ReadFile(savedMD)
	if err != nil || string(gotMD) != mdContent {
		t.Fatalf("written MD mismatch: err=%v got=%q", err, string(gotMD))
	}

	// 3. Cancel returns ("", nil)
	svc.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		return "", nil
	})
	cancelled, err := svc.SaveConfigCardFile("card", "md", mdContent)
	if err != nil || cancelled != "" {
		t.Fatalf("expected empty cancel result, got (%q, %v)", cancelled, err)
	}

	// 4. Reject invalid PNG magic / bad base64 / unsupported format before opening dialog
	pickerCalled := false
	svc.SetSaveFilePicker(func(title, defaultFilename, filterDisplay, filterPattern string) (string, error) {
		pickerCalled = true
		return filepath.Join(outDir, "should-not-write.png"), nil
	})
	if _, err := svc.SaveConfigCardFile("bad", "png", base64.StdEncoding.EncodeToString([]byte("not-a-png"))); err == nil {
		t.Fatalf("expected invalid PNG magic error")
	}
	if _, err := svc.SaveConfigCardFile("bad", "png", "!!!not-base64!!!"); err == nil {
		t.Fatalf("expected invalid base64 error")
	}
	if _, err := svc.SaveConfigCardFile("bad", "exe", "hello"); err == nil {
		t.Fatalf("expected unsupported format error")
	}
	if pickerCalled {
		t.Fatalf("save picker should not be invoked when payload validation fails")
	}
}
