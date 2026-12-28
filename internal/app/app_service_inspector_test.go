package app

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
	"cs2backup/internal/vcfg"
)

func setupInspectorAppService(t *testing.T, accountID string) (*AppService, string, string, string) {
	t.Helper()
	tempDir := testutil.TempDir(t)
	configDir := filepath.Join(tempDir, "config")
	steamDir := filepath.Join(tempDir, "steam")
	cs2CfgDir := filepath.Join(steamDir, "steamapps", "common", "Counter-Strike Global Offensive", "game", "csgo", "cfg")
	userCfgDir := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	userConfigDir := filepath.Join(steamDir, "userdata", accountID, "config")

	for _, dir := range []string{userCfgDir, userConfigDir, filepath.Join(steamDir, "config"), cs2CfgDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir %s failed: %v", dir, err)
		}
	}
	if err := os.WriteFile(filepath.Join(steamDir, "steam.exe"), []byte("dummy"), 0644); err != nil {
		t.Fatalf("write steam.exe failed: %v", err)
	}

	svc := NewAppServiceWithConfigDir(configDir)
	if err := svc.SetSteamPath(steamDir); err != nil {
		t.Fatalf("SetSteamPath failed: %v", err)
	}
	if err := svc.SetCS2Path(cs2CfgDir); err != nil {
		t.Fatalf("SetCS2Path failed: %v", err)
	}
	return svc, steamDir, cs2CfgDir, userCfgDir
}

func writeAccountLaunchOptionsVDF(t *testing.T, steamDir, accountID, launchOptions string) {
	t.Helper()
	vdf := `"UserLocalConfigStore"
{
	"Software"
	{
		"Valve"
		{
			"Steam"
			{
				"Apps"
				{
					"730"
					{
						"LaunchOptions"		"` + launchOptions + `"
					}
				}
			}
		}
	}
}
`
	path := filepath.Join(steamDir, "userdata", accountID, "config", "localconfig.vdf")
	if err := os.WriteFile(path, []byte(vdf), 0644); err != nil {
		t.Fatalf("write localconfig.vdf failed: %v", err)
	}
}

func TestAppService_GetAccountConfigProfile_FourLayerReadOnly(t *testing.T) {
	const accountID = "123456789"
	svc, steamDir, cs2CfgDir, userCfgDir := setupInspectorAppService(t, accountID)

	machineVCFG := `"config"
{
	"convars"
	{
		"fps_max$2" "400"
		"r_fullscreen_gamma" "2.4"
	}
}
`
	userVCFG := `"config"
{
	"convars"
	{
		"sensitivity$3" "1.6"
		"cl_radar_scale$2" "0.4"
		"hud_scaling$3" "0.95"
		"m_yaw" "0.0165"
	}
}
`
	userKeysVCFG := `"config"
{
	"bindings"
	{
		"w" "+forward"
		"f" "+lookatweapon"
		"scancode225" "+sprint"
		"j" "<unbound>"
	}
	"analogbindings"
	{
		"X_AXIS" "rightleft"
	}
}
`
	autoexecCFG := `sensitivity 1.8
alias +jt "+jump"
bind "f" "+jt"
exec custom_net
`
	customNetCFG := `cl_net_buffer_ticks 1
`
	machinePath := filepath.Join(userCfgDir, vcfg.MachineConvarsFileName)
	userPath := filepath.Join(userCfgDir, vcfg.UserConvarsFileName)
	keysPath := filepath.Join(userCfgDir, vcfg.UserKeysFileName)

	if err := os.WriteFile(machinePath, []byte(machineVCFG), 0644); err != nil {
		t.Fatalf("write machine vcfg: %v", err)
	}
	if err := os.WriteFile(userPath, []byte(userVCFG), 0644); err != nil {
		t.Fatalf("write user vcfg: %v", err)
	}
	if err := os.WriteFile(keysPath, []byte(userKeysVCFG), 0644); err != nil {
		t.Fatalf("write keys vcfg: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cs2CfgDir, "autoexec.cfg"), []byte(autoexecCFG), 0644); err != nil {
		t.Fatalf("write autoexec.cfg: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cs2CfgDir, "custom_net.cfg"), []byte(customNetCFG), 0644); err != nil {
		t.Fatalf("write custom_net.cfg: %v", err)
	}
	writeAccountLaunchOptionsVDF(t, steamDir, accountID, "-freq 240 +exec autoexec.cfg +fps_max 0")

	profile, err := svc.GetAccountConfigProfile(accountID)
	if err != nil {
		t.Fatalf("GetAccountConfigProfile failed: %v", err)
	}

	// Layer 4 autoexec overrides user_convars sensitivity and tracks VCFG original
	sens := profile.Convars["sensitivity"]
	if sens.Value != "1.8" || sens.Source != vcfg.SourceAutoexec || !sens.OverriddenByCFG || sens.VCFGValue != "1.6" {
		t.Fatalf("unexpected sensitivity entry: %+v", sens)
	}
	// Layer 4 launch +cvar overrides machine_convars fps_max
	fps := profile.Convars["fps_max"]
	if fps.Value != "0" || fps.Source != vcfg.SourceLaunchConvar || !fps.OverriddenByCFG || fps.VCFGValue != "400" {
		t.Fatalf("unexpected fps_max entry: %+v", fps)
	}
	// Nested exec from autoexec.cfg
	netBuf := profile.Convars["cl_net_buffer_ticks"]
	if netBuf.Value != "1" || netBuf.Source != vcfg.SourceAutoexec || netBuf.SourceFile != "custom_net.cfg" {
		t.Fatalf("unexpected cl_net_buffer_ticks entry: %+v", netBuf)
	}
	// User convars versioned key resolution
	if got := profile.Convars["hud_scaling"]; got.Value != "0.95" || got.Source != vcfg.SourceUserConvars || got.RawKey != "hud_scaling$3" {
		t.Fatalf("unexpected hud_scaling entry: %+v", got)
	}
	// Bindings: override, scancode preserved, unbound preserved, analog separated
	if got := profile.Bindings["f"]; got.Action != "+jt" || !got.OverriddenByCFG || got.VCFGAction != "+lookatweapon" {
		t.Fatalf("unexpected f binding: %+v", got)
	}
	if got := profile.Bindings["scancode225"]; got.RawKey != "scancode225" || got.Action != "+sprint" {
		t.Fatalf("unexpected scancode binding: %+v", got)
	}
	if got := profile.Bindings["j"]; !got.IsUnbound || got.Action != vcfg.UnboundSentinel {
		t.Fatalf("unexpected unbound binding: %+v", got)
	}
	if got := profile.AnalogBindings["x_axis"]; got.Action != "rightleft" {
		t.Fatalf("unexpected analog binding: %+v", got)
	}
	if alias, ok := profile.Aliases["+jt"]; !ok || alias.Body != "+jump" {
		t.Fatalf("expected +jt alias, got %+v", profile.Aliases)
	}
	if !profile.AutoexecExists || !profile.AutoexecInLaunchOptions || profile.AutoexecMissingLaunch {
		t.Fatalf("unexpected autoexec flags: exists=%v inLaunch=%v missing=%v",
			profile.AutoexecExists, profile.AutoexecInLaunchOptions, profile.AutoexecMissingLaunch)
	}

	// Strictly read-only invariant: .vcfg files must remain untouched
	for path, expected := range map[string]string{
		machinePath: machineVCFG,
		userPath:    userVCFG,
		keysPath:    userKeysVCFG,
	} {
		after, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read back %s: %v", path, err)
		}
		if string(after) != expected {
			t.Fatalf("read-only invariant violated for %s", path)
		}
	}
}

func TestAppService_GetAccountConfigProfile_MissingAutoexecLaunchAndNoLocalConfig(t *testing.T) {
	const accountID = "987654321"
	svc, _, cs2CfgDir, userCfgDir := setupInspectorAppService(t, accountID)

	if err := os.WriteFile(filepath.Join(userCfgDir, vcfg.UserConvarsFileName), []byte(`"config" { "convars" { "cl_radar_scale" "0.35" } }`), 0644); err != nil {
		t.Fatalf("write user vcfg: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cs2CfgDir, "autoexec.cfg"), []byte("sensitivity 2.2\n"), 0644); err != nil {
		t.Fatalf("write autoexec.cfg: %v", err)
	}

	// No localconfig.vdf exists — should still succeed and flag AutoexecMissingLaunch=true
	profile, err := svc.GetAccountConfigProfile(accountID)
	if err != nil {
		t.Fatalf("GetAccountConfigProfile failed without localconfig.vdf: %v", err)
	}
	if !profile.AutoexecExists || profile.AutoexecInLaunchOptions || !profile.AutoexecMissingLaunch {
		t.Fatalf("expected autoexec missing launch flag, got exists=%v inLaunch=%v missing=%v",
			profile.AutoexecExists, profile.AutoexecInLaunchOptions, profile.AutoexecMissingLaunch)
	}
	if profile.Convars["cl_radar_scale"].Value != "0.35" {
		t.Fatalf("expected cl_radar_scale=0.35, got %+v", profile.Convars["cl_radar_scale"])
	}
	if profile.Convars["sensitivity"].Value != "2.2" {
		t.Fatalf("expected autoexec sensitivity=2.2 previewed, got %+v", profile.Convars["sensitivity"])
	}
}

func TestAppService_GetAccountConfigProfile_RejectsEmptyAccountID(t *testing.T) {
	svc, _, _, _ := setupInspectorAppService(t, "123456789")
	if _, err := svc.GetAccountConfigProfile("   "); err == nil {
		t.Fatalf("expected error for empty accountID")
	}
}
