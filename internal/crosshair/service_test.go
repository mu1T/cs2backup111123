package crosshair

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupLiveCrosshairFixture(t *testing.T, accountID string) (steamDir, userCfgDir, gameCfgDir string) {
	t.Helper()
	root := tempDir(t)
	steamDir = filepath.Join(root, "steam")
	userCfgDir = filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	gameCfgDir = filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")

	if err := os.MkdirAll(userCfgDir, 0o755); err != nil {
		t.Fatalf("mkdir userCfgDir failed: %v", err)
	}
	if err := os.MkdirAll(gameCfgDir, 0o755); err != nil {
		t.Fatalf("mkdir gameCfgDir failed: %v", err)
	}
	return steamDir, userCfgDir, gameCfgDir
}

func TestServiceLoadEffective_VCFGOnlyWithoutAutoexec(t *testing.T) {
	steamDir, userCfgDir, gameCfgDir := setupLiveCrosshairFixture(t, "123456789")

	machineVCFG := `"config"
{
	"convars"
	{
		"cl_crosshairstyle$1" "2"
		"cl_crosshairstyle$3" "4"
		"cl_crosshair_thickness" "3.000000"
		"cl_crosshair_drawoutline" "2"
	}
}
`
	userVCFG := `"config"
{
	"convars"
	{
		"cl_crosshair_length$2" "6.000000"
		"cl_crosshair_gap$4" "-3.000000"
		"cl_crosshairdot" "true"
		"cl_crosshaircolor_r$2" "255"
		"cl_crosshaircolor_g$2" "128"
		"cl_crosshaircolor_b$2" "0"
		"cl_crosshair_screen_height" "1440"
		"cl_crosshairgap" "999"
		"cl_crosshairsize" "99"
		"crosshair" "true"
	}
}
`
	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_machine_convars.vcfg"), []byte(machineVCFG), 0o644); err != nil {
		t.Fatalf("write machine vcfg failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg"), []byte(userVCFG), 0o644); err != nil {
		t.Fatalf("write user vcfg failed: %v", err)
	}

	svc := NewService(gameCfgDir)
	st, err := svc.LoadEffective(steamDir, "123456789")
	if err != nil {
		t.Fatalf("LoadEffective failed: %v", err)
	}

	if st.Exists {
		t.Errorf("expected Exists=false when autoexec.cfg is absent")
	}
	if st.Source != SourceUserConvars {
		t.Errorf("Source = %q, want %q", st.Source, SourceUserConvars)
	}
	if st.FromAutoexec {
		t.Errorf("expected FromAutoexec=false")
	}
	if len(st.AutoexecFoundKeys) != 0 {
		t.Errorf("expected empty AutoexecFoundKeys, got %v", st.AutoexecFoundKeys)
	}

	got := st.Parsed.Crosshair
	if got.Style != 4 {
		t.Errorf("Style = %d, want 4 (highest $3 version from machine_convars)", got.Style)
	}
	if got.Thickness != 3 {
		t.Errorf("Thickness = %d, want 3", got.Thickness)
	}
	if got.OutlineMode != OutlineHalf {
		t.Errorf("OutlineMode = %d, want %d", got.OutlineMode, OutlineHalf)
	}
	if got.Length != 6 {
		t.Errorf("Length = %d, want 6", got.Length)
	}
	if got.Gap != -3 {
		t.Errorf("Gap = %d, want -3 (deleted cl_crosshairgap must be ignored)", got.Gap)
	}
	if !got.Dot {
		t.Errorf("Dot = false, want true")
	}
	if got.Color != (RGBA{R: 255, G: 128, B: 0, A: 255}) {
		t.Errorf("Color = %+v, want {255 128 0 255}", got.Color)
	}
	if got.ScreenHeight != 1440 {
		t.Errorf("ScreenHeight = %d, want 1440", got.ScreenHeight)
	}
	if !st.Parsed.DisplayTogglePresent || st.Parsed.DisplayToggle != "true" {
		t.Errorf("DisplayToggle = %q (present=%v), want true", st.Parsed.DisplayToggle, st.Parsed.DisplayTogglePresent)
	}

	// Per-key source attribution
	if st.Sources["cl_crosshairstyle"] != SourceMachineConvars {
		t.Errorf("sources[cl_crosshairstyle] = %q, want %q", st.Sources["cl_crosshairstyle"], SourceMachineConvars)
	}
	if st.Sources["cl_crosshair_length"] != SourceUserConvars {
		t.Errorf("sources[cl_crosshair_length] = %q, want %q", st.Sources["cl_crosshair_length"], SourceUserConvars)
	}
	if st.Sources["cl_crosshair_t"] != SourceDefault {
		t.Errorf("sources[cl_crosshair_t] = %q, want %q", st.Sources["cl_crosshair_t"], SourceDefault)
	}

	// Share code must round-trip the live merged crosshair cleanly.
	decoded, err := Decode(st.ShareCode)
	if err != nil {
		t.Fatalf("Decode(st.ShareCode) failed: %v", err)
	}
	if decoded.Style != got.Style || decoded.Length != got.Length || decoded.Gap != got.Gap || decoded.ScreenHeight != got.ScreenHeight {
		t.Errorf("share code round-trip mismatch: decoded=%+v, got=%+v", decoded, got)
	}
}

func TestServiceLoadEffective_MachineConvarsOnlySource(t *testing.T) {
	steamDir, userCfgDir, gameCfgDir := setupLiveCrosshairFixture(t, "123456789")

	machineVCFG := `"config"
{
	"convars"
	{
		"cl_crosshairstyle" "5"
	}
}
`
	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_machine_convars.vcfg"), []byte(machineVCFG), 0o644); err != nil {
		t.Fatalf("write machine vcfg failed: %v", err)
	}

	svc := NewService(gameCfgDir)
	st, err := svc.LoadEffective(steamDir, "123456789")
	if err != nil {
		t.Fatalf("LoadEffective failed: %v", err)
	}

	if st.Source != SourceMachineConvars {
		t.Errorf("Source = %q, want %q", st.Source, SourceMachineConvars)
	}
	if st.Parsed.Crosshair.Style != 5 {
		t.Errorf("Style = %d, want 5", st.Parsed.Crosshair.Style)
	}
	if st.FromAutoexec {
		t.Errorf("expected FromAutoexec=false")
	}
}

func TestServiceLoadEffective_AutoexecOverridesVCFG(t *testing.T) {
	steamDir, userCfgDir, gameCfgDir := setupLiveCrosshairFixture(t, "123456789")

	machineVCFG := `"config"
{
	"convars"
	{
		"cl_crosshair_thickness" "3"
		"cl_crosshair_gap" "1"
	}
}
`
	userVCFG := `"config"
{
	"convars"
	{
		"cl_crosshairstyle" "4"
		"cl_crosshair_gap" "-2"
		"cl_crosshair_length" "5"
	}
}
`
	autoexec := strings.Join([]string{
		"cl_crosshair_length 9",
		"cl_crosshaircolor_r 10",
		"crosshair 0",
	}, "\n")

	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_machine_convars.vcfg"), []byte(machineVCFG), 0o644); err != nil {
		t.Fatalf("write machine vcfg failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg"), []byte(userVCFG), 0o644); err != nil {
		t.Fatalf("write user vcfg failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gameCfgDir, AutoexecFileName), []byte(autoexec), 0o644); err != nil {
		t.Fatalf("write autoexec failed: %v", err)
	}

	svc := NewService(gameCfgDir)
	st, err := svc.LoadEffective(steamDir, "123456789")
	if err != nil {
		t.Fatalf("LoadEffective failed: %v", err)
	}

	if !st.Exists {
		t.Errorf("expected Exists=true")
	}
	if st.Source != SourceAutoexec {
		t.Errorf("Source = %q, want %q", st.Source, SourceAutoexec)
	}
	if !st.FromAutoexec {
		t.Errorf("expected FromAutoexec=true")
	}

	got := st.Parsed.Crosshair
	if got.Thickness != 3 {
		t.Errorf("Thickness = %d, want 3 (machine_convars)", got.Thickness)
	}
	if got.Style != 4 || got.Gap != -2 {
		t.Errorf("Style=%d Gap=%d, want 4, -2 (user_convars)", got.Style, got.Gap)
	}
	if got.Length != 9 || got.Color.R != 10 {
		t.Errorf("Length=%d Color.R=%d, want 9, 10 (autoexec override)", got.Length, got.Color.R)
	}
	if !st.Parsed.DisplayTogglePresent || st.Parsed.DisplayToggle != "0" {
		t.Errorf("DisplayToggle = %q (present=%v), want 0", st.Parsed.DisplayToggle, st.Parsed.DisplayTogglePresent)
	}

	if st.Sources["cl_crosshair_thickness"] != SourceMachineConvars {
		t.Errorf("sources[cl_crosshair_thickness] = %q, want %q", st.Sources["cl_crosshair_thickness"], SourceMachineConvars)
	}
	if st.Sources["cl_crosshair_gap"] != SourceUserConvars {
		t.Errorf("sources[cl_crosshair_gap] = %q, want %q", st.Sources["cl_crosshair_gap"], SourceUserConvars)
	}
	if st.Sources["cl_crosshair_length"] != SourceAutoexec {
		t.Errorf("sources[cl_crosshair_length] = %q, want %q", st.Sources["cl_crosshair_length"], SourceAutoexec)
	}
	if st.Sources["cl_crosshair_t"] != SourceDefault {
		t.Errorf("sources[cl_crosshair_t] = %q, want %q", st.Sources["cl_crosshair_t"], SourceDefault)
	}

	if len(st.AutoexecFoundKeys) != 2 || !contains(st.AutoexecFoundKeys, "cl_crosshair_length") || !contains(st.AutoexecFoundKeys, "cl_crosshaircolor_r") {
		t.Errorf("AutoexecFoundKeys = %v, want [cl_crosshair_length, cl_crosshaircolor_r]", st.AutoexecFoundKeys)
	}
}

func TestServiceLoadEffective_FallbackToDefaultsAndNoNullJSON(t *testing.T) {
	steamDir, _, gameCfgDir := setupLiveCrosshairFixture(t, "123456789")

	svc := NewService(gameCfgDir)
	st, err := svc.LoadEffective(steamDir, "123456789")
	if err != nil {
		t.Fatalf("LoadEffective failed: %v", err)
	}

	if st.Exists {
		t.Errorf("expected Exists=false")
	}
	if st.Source != SourceDefault {
		t.Errorf("Source = %q, want %q", st.Source, SourceDefault)
	}
	if st.FromAutoexec {
		t.Errorf("expected FromAutoexec=false")
	}
	if st.Parsed.Crosshair != Default() {
		t.Errorf("Crosshair = %+v, want Default %+v", st.Parsed.Crosshair, Default())
	}
	if len(st.Parsed.FoundKeys) != 0 {
		t.Errorf("expected 0 FoundKeys, got %v", st.Parsed.FoundKeys)
	}
	if len(st.Parsed.MissingKeys) != len(Default().Convars()) {
		t.Errorf("expected %d MissingKeys, got %d", len(Default().Convars()), len(st.Parsed.MissingKeys))
	}

	raw, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	if strings.Contains(string(raw), ":null") {
		t.Errorf("State serialized with JSON null: %s", raw)
	}
}

func TestServiceLoadEffective_EmptyAccountIDPreservesLegacyAutoexecOnly(t *testing.T) {
	steamDir, userCfgDir, gameCfgDir := setupLiveCrosshairFixture(t, "123456789")

	userVCFG := `"config"
{
	"convars"
	{
		"cl_crosshair_length" "15"
	}
}
`
	if err := os.WriteFile(filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg"), []byte(userVCFG), 0o644); err != nil {
		t.Fatalf("write user vcfg failed: %v", err)
	}
	if err := os.WriteFile(filepath.Join(gameCfgDir, AutoexecFileName), []byte("cl_crosshairstyle 4\n"), 0o644); err != nil {
		t.Fatalf("write autoexec failed: %v", err)
	}

	svc := NewService(gameCfgDir)
	for _, accountID := range []string{"", "   ", "game_cfg"} {
		st, err := svc.LoadEffective(steamDir, accountID)
		if err != nil {
			t.Fatalf("LoadEffective(%q) failed: %v", accountID, err)
		}
		if st.Parsed.Crosshair.Style != 4 {
			t.Errorf("accountID=%q: Style = %d, want 4", accountID, st.Parsed.Crosshair.Style)
		}
		// Must NOT read user_convars when accountID is empty / game_cfg
		if st.Parsed.Crosshair.Length != Default().Length {
			t.Errorf("accountID=%q: Length = %d, want default %d", accountID, st.Parsed.Crosshair.Length, Default().Length)
		}
		if st.Source != SourceAutoexec {
			t.Errorf("accountID=%q: Source = %q, want %q", accountID, st.Source, SourceAutoexec)
		}
	}
}

func TestServiceSaveNeverMutatesVCFGFiles(t *testing.T) {
	steamDir, userCfgDir, gameCfgDir := setupLiveCrosshairFixture(t, "123456789")

	userVCFGPath := filepath.Join(userCfgDir, "cs2_user_convars_0_slot0.vcfg")
	originalVCFG := "\"config\"\n{\n\t\"convars\"\n\t{\n\t\t\"cl_crosshair_length\" \"5\"\n\t}\n}\n"
	if err := os.WriteFile(userVCFGPath, []byte(originalVCFG), 0o644); err != nil {
		t.Fatalf("write user vcfg failed: %v", err)
	}

	svc := NewService(gameCfgDir)
	target := testCrosshair()
	target.Length = 12
	if _, err := svc.Save(target, SaveOptions{Backup: false}); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	afterVCFG, err := os.ReadFile(userVCFGPath)
	if err != nil {
		t.Fatalf("read user vcfg failed: %v", err)
	}
	if string(afterVCFG) != originalVCFG {
		t.Errorf("Save mutated .vcfg file!\nbefore:\n%s\nafter:\n%s", originalVCFG, string(afterVCFG))
	}

	// Reloading now sees autoexec.cfg overriding .vcfg
	st, err := svc.LoadEffective(steamDir, "123456789")
	if err != nil {
		t.Fatalf("LoadEffective after Save failed: %v", err)
	}
	if !st.Exists || st.Source != SourceAutoexec || !st.FromAutoexec {
		t.Errorf("expected Exists=true, Source=autoexec, FromAutoexec=true; got %+v", st)
	}
	if st.Parsed.Crosshair.Length != 12 {
		t.Errorf("Length = %d, want 12", st.Parsed.Crosshair.Length)
	}
}

func TestServiceLoadEffective_RejectsTraversalAccountID(t *testing.T) {
	steamDir, _, gameCfgDir := setupLiveCrosshairFixture(t, "123456789")
	svc := NewService(gameCfgDir)

	for _, badID := range []string{"../evil", `..\evil`, "..", ".", "123/456", `123\456`} {
		if _, err := svc.LoadEffective(steamDir, badID); err == nil {
			t.Fatalf("expected LoadEffective(steamDir, %q) to reject path traversal accountID", badID)
		}
		if _, err := svc.LoadEffective("", badID); err == nil {
			t.Fatalf("expected LoadEffective(\"\", %q) to reject path traversal accountID", badID)
		}
	}
}
