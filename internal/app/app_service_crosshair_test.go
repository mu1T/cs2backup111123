package app

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/crosshair"
	"cs2backup/internal/testutil"
)

func setupCrosshairAppService(t *testing.T) (*AppService, string, string) {
	t.Helper()
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	cs2CfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")

	if err := os.MkdirAll(filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg"), 0o755); err != nil {
		t.Fatalf("mkdir userdata failed: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(steamDir, "config"), 0o755); err != nil {
		t.Fatalf("mkdir steam config failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0o644); err != nil {
		t.Fatalf("write steam.exe failed: %v", err)
	}
	if err := os.MkdirAll(cs2CfgDir, 0o755); err != nil {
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

func TestAppService_GetCrosshairState_AggregatesFourLayers(t *testing.T) {
	svc, steamDir, cs2CfgDir := setupCrosshairAppService(t)
	userCfgDir := filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg")

	machineVCFG := `"config"
{
	"convars"
	{
		"cl_crosshair_thickness$2" "3"
		"cl_crosshair_gap$1" "1"
	}
}
`
	userVCFG := `"config"
{
	"convars"
	{
		"cl_crosshairstyle$3" "4"
		"cl_crosshair_gap$2" "-2"
		"cl_crosshair_length$2" "5"
	}
}
`
	autoexec := "cl_crosshair_length 9\n"

	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_machine_convars.vcfg"), []byte(machineVCFG), 0o644); err != nil {
		t.Fatalf("write machine vcfg failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg"), []byte(userVCFG), 0o644); err != nil {
		t.Fatalf("write user vcfg failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cs2CfgDir, "autoexec.cfg"), []byte(autoexec), 0o644); err != nil {
		t.Fatalf("write autoexec failed: %v", err)
	}

	st, err := svc.GetCrosshairState("123456789")
	if err != nil {
		t.Fatalf("GetCrosshairState failed: %v", err)
	}

	if st.Source != crosshair.SourceAutoexec || !st.FromAutoexec {
		t.Errorf("expected Source=autoexec and FromAutoexec=true, got source=%q fromAutoexec=%v", st.Source, st.FromAutoexec)
	}
	if st.Parsed.Crosshair.Thickness != 3 || st.Sources["cl_crosshair_thickness"] != crosshair.SourceMachineConvars {
		t.Errorf("expected thickness=3 from machine_convars, got %d (%q)", st.Parsed.Crosshair.Thickness, st.Sources["cl_crosshair_thickness"])
	}
	if st.Parsed.Crosshair.Style != 4 || st.Parsed.Crosshair.Gap != -2 || st.Sources["cl_crosshair_gap"] != crosshair.SourceUserConvars {
		t.Errorf("expected style=4, gap=-2 from user_convars, got style=%d gap=%d (%q)", st.Parsed.Crosshair.Style, st.Parsed.Crosshair.Gap, st.Sources["cl_crosshair_gap"])
	}
	if st.Parsed.Crosshair.Length != 9 || st.Sources["cl_crosshair_length"] != crosshair.SourceAutoexec {
		t.Errorf("expected length=9 from autoexec, got %d (%q)", st.Parsed.Crosshair.Length, st.Sources["cl_crosshair_length"])
	}
}

func TestAppService_GetCrosshairState_VCFGOnlyWithoutAutoexec(t *testing.T) {
	svc, steamDir, _ := setupCrosshairAppService(t)
	userCfgDir := filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg")

	userVCFG := `"config"
{
	"convars"
	{
		"cl_crosshairstyle$2" "4"
		"cl_crosshair_length$2" "6"
		"cl_crosshair_gap$2" "-4"
	}
}
`
	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg"), []byte(userVCFG), 0o644); err != nil {
		t.Fatalf("write user vcfg failed: %v", err)
	}

	st, err := svc.GetCrosshairState("123456789")
	if err != nil {
		t.Fatalf("GetCrosshairState failed: %v", err)
	}
	if st.Exists {
		t.Errorf("expected Exists=false when autoexec.cfg does not exist")
	}
	if st.Source != crosshair.SourceUserConvars || st.FromAutoexec {
		t.Errorf("expected Source=user_convars, FromAutoexec=false; got source=%q fromAutoexec=%v", st.Source, st.FromAutoexec)
	}
	if st.Parsed.Crosshair.Style != 4 || st.Parsed.Crosshair.Length != 6 || st.Parsed.Crosshair.Gap != -4 {
		t.Errorf("unexpected vcfg crosshair: %+v", st.Parsed.Crosshair)
	}
}

func TestAppService_GetCrosshairState_EmptyAccountIDLegacyBehavior(t *testing.T) {
	svc, steamDir, _ := setupCrosshairAppService(t)
	userCfgDir := filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg")

	userVCFG := `"config"
{
	"convars"
	{
		"cl_crosshair_length" "18"
	}
}
`
	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg"), []byte(userVCFG), 0o644); err != nil {
		t.Fatalf("write user vcfg failed: %v", err)
	}

	st, err := svc.GetCrosshairState("")
	if err != nil {
		t.Fatalf("GetCrosshairState(\"\") failed: %v", err)
	}
	if st.Source != crosshair.SourceDefault {
		t.Errorf("expected Source=default when accountID is empty and autoexec is absent, got %q", st.Source)
	}
	if st.Parsed.Crosshair.Length != crosshair.Default().Length {
		t.Errorf("expected default length %d, got %d", crosshair.Default().Length, st.Parsed.Crosshair.Length)
	}
}

func TestAppService_SaveCrosshair_OnlyWritesAutoexecNeverMutatesVCFG(t *testing.T) {
	svc, steamDir, _ := setupCrosshairAppService(t)
	userCfgDir := filepath.Join(steamDir, "userdata", "123456789", "730", "local", "cfg")
	userVCFGPath := filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg")
	originalVCFG := "\"config\"\n{\n\t\"convars\"\n\t{\n\t\t\"cl_crosshair_length\" \"5\"\n\t}\n}\n"
	if err := os.WriteFile(userVCFGPath, []byte(originalVCFG), 0o644); err != nil {
		t.Fatalf("write user vcfg failed: %v", err)
	}

	ch := crosshair.Default()
	ch.Style = crosshair.StyleStaticCross
	ch.Length = 11
	if _, err := svc.SaveCrosshair(ch); err != nil {
		t.Fatalf("SaveCrosshair failed: %v", err)
	}

	afterVCFG, err := os.ReadFile(userVCFGPath)
	if err != nil {
		t.Fatalf("read user vcfg failed: %v", err)
	}
	if string(afterVCFG) != originalVCFG {
		t.Errorf("SaveCrosshair mutated .vcfg!\nbefore:\n%s\nafter:\n%s", originalVCFG, string(afterVCFG))
	}

	st, err := svc.GetCrosshairState("123456789")
	if err != nil {
		t.Fatalf("GetCrosshairState after save failed: %v", err)
	}
	if st.Source != crosshair.SourceAutoexec || !st.FromAutoexec || st.Parsed.Crosshair.Length != 11 {
		t.Errorf("expected autoexec override length=11, got source=%q fromAutoexec=%v length=%d", st.Source, st.FromAutoexec, st.Parsed.Crosshair.Length)
	}
}
