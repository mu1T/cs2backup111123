package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
	"cs2backup/internal/viewmodel"
)

func setupViewmodelAppService(t *testing.T) (*AppService, string, string) {
	t.Helper()
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	cs2CfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")

	if err := os.MkdirAll(filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg"), 0755); err != nil {
		t.Fatalf("mkdir userdata failed: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(steamDir, "config"), 0755); err != nil {
		t.Fatalf("mkdir steam config failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0644); err != nil {
		t.Fatalf("write steam.exe failed: %v", err)
	}
	if err := os.MkdirAll(cs2CfgDir, 0755); err != nil {
		t.Fatalf("mkdir cs2 cfg failed: %v", err)
	}

	svc := NewAppServiceWithConfigDir(configDir)
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath failed: %v", err)
	}
	if err := svc.SetCS2Path(cs2CfgDir); err != nil {
		t.Fatalf("SetCS2Path failed: %v", err)
	}
	return svc, steamDir, cs2CfgDir
}

func TestAppService_LoadViewmodel_AggregatesThreeLayers(t *testing.T) {
	svc, steamDir, cs2CfgDir := setupViewmodelAppService(t)
	userCfgDir := filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg")

	machineVCFG := `"config"
{
	"convars"
	{
		"viewmodel_presetpos$2" "1"
	}
}
`
	userVCFG := `"config"
{
	"convars"
	{
		"viewmodel_fov$3" "65"
		"viewmodel_offset_x$3" "2.0"
		"cl_prefer_lefthanded$2" "true"
	}
}
`
	autoexec := `viewmodel_offset_y 2
viewmodel_offset_z -2
`

	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_machine_convars.vcfg"), []byte(machineVCFG), 0644); err != nil {
		t.Fatalf("write machine vcfg failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg"), []byte(userVCFG), 0644); err != nil {
		t.Fatalf("write user vcfg failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cs2CfgDir, "autoexec.cfg"), []byte(autoexec), 0644); err != nil {
		t.Fatalf("write autoexec failed: %v", err)
	}

	res, err := svc.LoadViewmodel("123456789")
	if err != nil {
		t.Fatalf("LoadViewmodel failed: %v", err)
	}

	if res.Viewmodel.PresetPos != viewmodel.PresetPosDesktop {
		t.Errorf("expected presetpos=1, got %d", res.Viewmodel.PresetPos)
	}
	if res.Viewmodel.FOV != 65 {
		t.Errorf("expected fov=65, got %v", res.Viewmodel.FOV)
	}
	if res.Viewmodel.OffsetX != 2.0 {
		t.Errorf("expected offset_x=2.0, got %v", res.Viewmodel.OffsetX)
	}
	if res.Viewmodel.OffsetY != 2.0 || res.Viewmodel.OffsetZ != -2.0 {
		t.Errorf("expected offset_y=2, offset_z=-2, got (%v, %v)", res.Viewmodel.OffsetY, res.Viewmodel.OffsetZ)
	}
	if !res.Viewmodel.LeftHanded {
		t.Errorf("expected left_handed=true")
	}
	if !res.FromAutoexec {
		t.Errorf("expected FromAutoexec=true")
	}
	if res.Sources[viewmodel.KeyPresetPos] != viewmodel.SourceMachineConvars {
		t.Errorf("expected presetpos source=%s, got %s", viewmodel.SourceMachineConvars, res.Sources[viewmodel.KeyPresetPos])
	}
	if res.Sources[viewmodel.KeyFOV] != viewmodel.SourceUserConvars {
		t.Errorf("expected fov source=%s, got %s", viewmodel.SourceUserConvars, res.Sources[viewmodel.KeyFOV])
	}
	if res.Sources[viewmodel.KeyOffsetY] != viewmodel.SourceAutoexec {
		t.Errorf("expected offset_y source=%s, got %s", viewmodel.SourceAutoexec, res.Sources[viewmodel.KeyOffsetY])
	}
}

func TestAppService_SaveViewmodelToAutoexec_AndReload(t *testing.T) {
	svc, _, cs2CfgDir := setupViewmodelAppService(t)

	autoexecPath := filepath.Join(cs2CfgDir, "autoexec.cfg")
	initial := "fps_max 400\nviewmodel_fov 60\n"
	if err := os.WriteFile(autoexecPath, []byte(initial), 0644); err != nil {
		t.Fatalf("write initial autoexec failed: %v", err)
	}

	target := viewmodel.Viewmodel{
		FOV:        68,
		OffsetX:    -2.0,
		OffsetY:    2.0,
		OffsetZ:    -2.0,
		PresetPos:  3,
		LeftHanded: true,
	}
	report, err := svc.SaveViewmodelToAutoexec(target)
	if err != nil {
		t.Fatalf("SaveViewmodelToAutoexec failed: %v", err)
	}
	if len(report.CommentedKeys) != 1 || report.CommentedKeys[0] != viewmodel.KeyFOV {
		t.Errorf("expected commented key [viewmodel_fov], got %v", report.CommentedKeys)
	}

	raw, err := os.ReadFile(autoexecPath)
	if err != nil {
		t.Fatalf("read autoexec failed: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "fps_max 400") {
		t.Errorf("expected unrelated command preserved, got:\n%s", text)
	}
	if !strings.Contains(text, "viewmodel_presetpos 0") {
		t.Errorf("expected viewmodel_presetpos 0 in managed block, got:\n%s", text)
	}

	loaded, err := svc.LoadViewmodel("123456789")
	if err != nil {
		t.Fatalf("LoadViewmodel after save failed: %v", err)
	}
	if loaded.Viewmodel.FOV != 68 || loaded.Viewmodel.OffsetX != -2.0 || loaded.Viewmodel.OffsetY != 2.0 || loaded.Viewmodel.OffsetZ != -2.0 || !loaded.Viewmodel.LeftHanded || loaded.Viewmodel.PresetPos != 0 {
		t.Errorf("unexpected reloaded viewmodel: %+v", loaded.Viewmodel)
	}
}

func TestAppService_ExportViewmodelCFG(t *testing.T) {
	svc, _, cs2CfgDir := setupViewmodelAppService(t)
	vm := viewmodel.Viewmodel{FOV: 64, OffsetX: 1.5, OffsetY: 0.5, OffsetZ: -1.5, PresetPos: 0, LeftHanded: false}

	// Default target path -> <cs2CfgDir>/viewmodel.cfg
	defaultPath, err := svc.ExportViewmodelCFG(vm, "")
	if err != nil {
		t.Fatalf("ExportViewmodelCFG default failed: %v", err)
	}
	expectedDefault := filepath.Join(cs2CfgDir, "viewmodel.cfg")
	if defaultPath != expectedDefault {
		t.Fatalf("expected default export path %q, got %q", expectedDefault, defaultPath)
	}
	data, err := os.ReadFile(defaultPath)
	if err != nil {
		t.Fatalf("read exported default file failed: %v", err)
	}
	if !strings.Contains(string(data), "viewmodel_presetpos 0") || !strings.Contains(string(data), "viewmodel_fov 64") {
		t.Errorf("unexpected exported content:\n%s", string(data))
	}

	// Explicit custom target path
	customTarget := filepath.Join(testutil.TempDir(t), "custom", "my_vm.cfg")
	exportedPath, err := svc.ExportViewmodelCFG(vm, customTarget)
	if err != nil {
		t.Fatalf("ExportViewmodelCFG custom failed: %v", err)
	}
	if exportedPath != customTarget {
		t.Fatalf("expected custom export path %q, got %q", customTarget, exportedPath)
	}
	if _, err := os.Stat(customTarget); err != nil {
		t.Fatalf("expected custom exported file to exist: %v", err)
	}
}

func TestAppService_ViewmodelPresetsLifecycle(t *testing.T) {
	svc, _, _ := setupViewmodelAppService(t)

	initial, err := svc.ListViewmodelPresets()
	if err != nil {
		t.Fatalf("ListViewmodelPresets failed: %v", err)
	}
	builtinCount := len(initial)
	if builtinCount < 10 {
		t.Fatalf("expected at least 10 builtin presets, got %d", builtinCount)
	}

	// Save user preset
	saved, err := svc.SaveViewmodelPreset("My Custom VM", viewmodel.Viewmodel{
		FOV: 68, OffsetX: 2.5, OffsetY: 1, OffsetZ: -2, PresetPos: 0, LeftHanded: true,
	}, "左撇子测试")
	if err != nil {
		t.Fatalf("SaveViewmodelPreset failed: %v", err)
	}
	if saved.Builtin || saved.Category != viewmodel.PresetCategoryUser {
		t.Errorf("expected user preset metadata, got %+v", saved)
	}

	afterSave, err := svc.ListViewmodelPresets()
	if err != nil {
		t.Fatalf("ListViewmodelPresets after save failed: %v", err)
	}
	if len(afterSave) != builtinCount+1 {
		t.Fatalf("expected %d presets, got %d", builtinCount+1, len(afterSave))
	}

	// Hide builtin preset
	if err := svc.HideBuiltinViewmodelPreset("pro-donk"); err != nil {
		t.Fatalf("HideBuiltinViewmodelPreset failed: %v", err)
	}
	hidden, err := svc.ListHiddenBuiltinViewmodelPresets()
	if err != nil {
		t.Fatalf("ListHiddenBuiltinViewmodelPresets failed: %v", err)
	}
	if len(hidden) != 1 || hidden[0].ID != "pro-donk" {
		t.Fatalf("expected [pro-donk] hidden, got %+v", hidden)
	}

	// Restore builtin presets
	if err := svc.RestoreBuiltinViewmodelPresets(); err != nil {
		t.Fatalf("RestoreBuiltinViewmodelPresets failed: %v", err)
	}
	hiddenAfterRestore, err := svc.ListHiddenBuiltinViewmodelPresets()
	if err != nil {
		t.Fatalf("ListHiddenBuiltinViewmodelPresets after restore failed: %v", err)
	}
	if len(hiddenAfterRestore) != 0 {
		t.Fatalf("expected 0 hidden presets after restore, got %d", len(hiddenAfterRestore))
	}

	// Delete user preset
	if err := svc.DeleteViewmodelPreset(saved.ID); err != nil {
		t.Fatalf("DeleteViewmodelPreset failed: %v", err)
	}
	afterDelete, err := svc.ListViewmodelPresets()
	if err != nil {
		t.Fatalf("ListViewmodelPresets after delete failed: %v", err)
	}
	if len(afterDelete) != builtinCount {
		t.Fatalf("expected %d presets after delete, got %d", builtinCount, len(afterDelete))
	}
}
