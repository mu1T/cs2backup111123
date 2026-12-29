package app

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/steam"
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

func TestAppService_GetAccountConfigProfile_RejectsEmptyAndTraversalAccountID(t *testing.T) {
	svc, _, _, _ := setupInspectorAppService(t, "123456789")
	for _, badID := range []string{"", "   ", "../evil", `..\evil`, "..", ".", "123/456", `123\456`} {
		if _, err := svc.GetAccountConfigProfile(badID); err == nil {
			t.Fatalf("expected GetAccountConfigProfile(%q) to reject invalid accountID", badID)
		}
		if _, err := svc.DiagnoseAccountConfig(badID); err == nil {
			t.Fatalf("expected DiagnoseAccountConfig(%q) to reject invalid accountID", badID)
		}
	}
	if _, err := svc.CompareAccountProfiles("123456789", "../evil"); err == nil {
		t.Fatalf("expected CompareAccountProfiles to reject traversal rightAccountID")
	}
}

func TestAppService_DiagnoseAccountConfig_DetectsWarningsSuggestionsAndIsReadOnly(t *testing.T) {
	const accountID = "123456789"
	svc, steamDir, cs2CfgDir, userCfgDir := setupInspectorAppService(t, accountID)

	restoreCS2 := steam.SetCS2RunningCheckerForTesting(func() (bool, error) {
		return true, nil
	})
	defer restoreCS2()

	machineVCFG := `"config" { "convars" { "sound_device_override" "{0.0.0.00000000}.{aaaaaaaa-bbbb-cccc-dddd-eeeeeeeeeeee}" } }`
	autoexecBytes := append([]byte{0xEF, 0xBB, 0xBF}, []byte("net_graph 1\nalias +jt \"+jump; -attack\"\nbind \"v\" \"+jt\"\n")...)
	doubleExtBytes := []byte("sensitivity 1.5\n")

	machinePath := filepath.Join(userCfgDir, vcfg.MachineConvarsFileName)
	autoexecPath := filepath.Join(cs2CfgDir, "autoexec.cfg")
	doubleExtPath := filepath.Join(cs2CfgDir, "autoexec.cfg.txt")

	if err := os.WriteFile(machinePath, []byte(machineVCFG), 0644); err != nil {
		t.Fatalf("write machine vcfg: %v", err)
	}
	if err := os.WriteFile(autoexecPath, autoexecBytes, 0644); err != nil {
		t.Fatalf("write autoexec.cfg: %v", err)
	}
	if err := os.WriteFile(doubleExtPath, doubleExtBytes, 0644); err != nil {
		t.Fatalf("write autoexec.cfg.txt: %v", err)
	}
	writeAccountLaunchOptionsVDF(t, steamDir, accountID, "-tickrate 128 -high")

	report, err := svc.DiagnoseAccountConfig(accountID)
	if err != nil {
		t.Fatalf("DiagnoseAccountConfig failed: %v", err)
	}
	if report.Healthy {
		t.Fatalf("expected unhealthy report, got %+v", report)
	}
	// Warnings: double_ext_cfg, utf8_bom, missing_autoexec_launch, restricted_multi_input, cs2_running_stale_vcfg
	if report.WarningCount != 5 {
		t.Fatalf("expected 5 warnings, got %d (%+v)", report.WarningCount, report.Findings)
	}
	// Suggestions: deprecated_launch_flags, removed_csgo_convars, hardware_sound_device_override
	if report.SuggestionCount != 3 {
		t.Fatalf("expected 3 suggestions, got %d (%+v)", report.SuggestionCount, report.Findings)
	}

	// Strictly read-only invariant
	for p, want := range map[string][]byte{
		machinePath:   []byte(machineVCFG),
		autoexecPath:  autoexecBytes,
		doubleExtPath: doubleExtBytes,
	} {
		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("read back %s: %v", p, err)
		}
		if string(got) != string(want) {
			t.Fatalf("read-only invariant violated on %s", p)
		}
	}
}

func TestAppService_DiagnoseAccountConfig_HealthyAndEmptyAccountGuard(t *testing.T) {
	const accountID = "123456789"
	svc, steamDir, cs2CfgDir, _ := setupInspectorAppService(t, accountID)

	restoreCS2 := steam.SetCS2RunningCheckerForTesting(func() (bool, error) {
		return false, nil
	})
	defer restoreCS2()

	if err := os.WriteFile(filepath.Join(cs2CfgDir, "autoexec.cfg"), []byte("sensitivity 1.5\n"), 0644); err != nil {
		t.Fatalf("write autoexec.cfg: %v", err)
	}
	writeAccountLaunchOptionsVDF(t, steamDir, accountID, "-freq 240 +exec autoexec.cfg")

	report, err := svc.DiagnoseAccountConfig(accountID)
	if err != nil {
		t.Fatalf("DiagnoseAccountConfig failed: %v", err)
	}
	if !report.Healthy || report.WarningCount != 0 || report.SuggestionCount != 0 || len(report.Findings) != 0 {
		t.Fatalf("expected clean healthy report, got %+v", report)
	}

	if _, err := svc.DiagnoseAccountConfig("   "); err == nil {
		t.Fatalf("expected error for empty accountID")
	}
}

func TestAppService_CompareAccountProfiles_CrossAccountAndSharedAutoexec(t *testing.T) {
	const leftID = "111111"
	const rightID = "222222"
	svc, steamDir, cs2CfgDir, leftUserCfgDir := setupInspectorAppService(t, leftID)

	rightUserCfgDir := filepath.Join(steamDir, "userdata", rightID, "730", "local", "cfg")
	rightUserConfigDir := filepath.Join(steamDir, "userdata", rightID, "config")
	for _, dir := range []string{rightUserCfgDir, rightUserConfigDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	leftConvars := `"config" { "convars" { "sensitivity" "1.5" "cl_radar_scale" "0.4" } }`
	rightConvars := `"config" { "convars" { "sensitivity" "2.1" "cl_radar_scale" "0.55" } }`
	leftKeys := `"config" { "bindings" { "mouse4" "slot7" "f" "+lookatweapon" } }`
	rightKeys := `"config" { "bindings" { "mouse4" "slot8" "f" "drop" } }`

	if err := os.WriteFile(filepath.Join(leftUserCfgDir, vcfg.UserConvarsFileName), []byte(leftConvars), 0644); err != nil {
		t.Fatalf("write left convars: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rightUserCfgDir, vcfg.UserConvarsFileName), []byte(rightConvars), 0644); err != nil {
		t.Fatalf("write right convars: %v", err)
	}
	if err := os.WriteFile(filepath.Join(leftUserCfgDir, vcfg.UserKeysFileName), []byte(leftKeys), 0644); err != nil {
		t.Fatalf("write left keys: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rightUserCfgDir, vcfg.UserKeysFileName), []byte(rightKeys), 0644); err != nil {
		t.Fatalf("write right keys: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cs2CfgDir, vcfg.AutoexecFileName), []byte("sensitivity 1.8\nbind \"f\" \"+jump\"\n"), 0644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}
	writeAccountLaunchOptionsVDF(t, steamDir, leftID, "-freq 240 +exec autoexec.cfg")
	writeAccountLaunchOptionsVDF(t, steamDir, rightID, "-freq 144 +exec autoexec.cfg")

	report, err := svc.CompareAccountProfiles(leftID, rightID)
	if err != nil {
		t.Fatalf("CompareAccountProfiles failed: %v", err)
	}
	if report.Mode != vcfg.SemanticDiffModeCrossAccount {
		t.Fatalf("expected cross_account mode, got %q", report.Mode)
	}

	var foundRadar, foundSens bool
	for _, c := range report.Convars {
		if c.Name == "cl_radar_scale" {
			foundRadar = true
			if c.Status != vcfg.SemanticStatusModified || c.LeftValue != "0.4" || c.RightValue != "0.55" {
				t.Fatalf("unexpected cl_radar_scale diff: %+v", c)
			}
		}
		if c.Name == "sensitivity" {
			foundSens = true
			if !c.SharedAutoexecOverride || !c.UnderlyingVCFGDiffers || c.LeftVCFGValue != "1.5" || c.RightVCFGValue != "2.1" {
				t.Fatalf("unexpected shared autoexec sensitivity diff: %+v", c)
			}
		}
	}
	if !foundRadar || !foundSens {
		t.Fatalf("missing expected convar diffs: radar=%v sens=%v", foundRadar, foundSens)
	}
	if report.Summary.LaunchOptionChanged == 0 {
		t.Fatalf("expected launch option diff for -freq 240 vs 144")
	}
	if _, err := svc.CompareAccountProfiles("", rightID); err == nil {
		t.Fatalf("expected error for empty leftAccountID")
	}
	if _, err := svc.CompareAccountProfiles(leftID, "game_cfg"); err == nil {
		t.Fatalf("expected error for game_cfg accountID")
	}
}

func TestAppService_CompareSnapshotSemanticDiff_LiveAndPair_VCFGOnly(t *testing.T) {
	const accountID = "333333"
	svc, _, cs2CfgDir, userCfgDir := setupInspectorAppService(t, accountID)
	backupDir := filepath.Join(testutil.TempDir(t), "backups")
	if err := svc.SetBackupPath(backupDir); err != nil {
		t.Fatalf("SetBackupPath failed: %v", err)
	}

	// Snapshot 1 state
	if err := os.WriteFile(filepath.Join(userCfgDir, vcfg.UserConvarsFileName), []byte(`"config" { "convars" { "sensitivity" "1.4" "cl_radar_scale" "0.4" } }`), 0644); err != nil {
		t.Fatalf("write snap1 convars: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userCfgDir, vcfg.UserKeysFileName), []byte(`"config" { "bindings" { "q" "lastinv" } }`), 0644); err != nil {
		t.Fatalf("write snap1 keys: %v", err)
	}
	snap1, err := svc.CreateSnapshot(accountID, "snap1")
	if err != nil {
		t.Fatalf("CreateSnapshot 1 failed: %v", err)
	}

	// Modify live .vcfg AND write a live autoexec.cfg with conflicting sensitivity 9.9
	if err := os.WriteFile(filepath.Join(userCfgDir, vcfg.UserConvarsFileName), []byte(`"config" { "convars" { "sensitivity" "2.0" "cl_radar_scale" "0.4" } }`), 0644); err != nil {
		t.Fatalf("write live convars: %v", err)
	}
	if err := os.WriteFile(filepath.Join(userCfgDir, vcfg.UserKeysFileName), []byte(`"config" { "bindings" { "q" "slot3" } }`), 0644); err != nil {
		t.Fatalf("write live keys: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cs2CfgDir, vcfg.AutoexecFileName), []byte("sensitivity 9.9\n"), 0644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}

	// 1. Snapshot vs Live: must NOT be masked by live autoexec.cfg (9.9), must report live .vcfg (2.0) + LiveAutoexecExists=true
	liveReport, err := svc.CompareSnapshotSemanticDiff(accountID, snap1.ID, "")
	if err != nil {
		t.Fatalf("CompareSnapshotSemanticDiff (live) failed: %v", err)
	}
	if liveReport.Mode != vcfg.SemanticDiffModeSnapshotLive {
		t.Fatalf("expected snapshot_live mode, got %q", liveReport.Mode)
	}
	if !liveReport.LiveAutoexecExists || liveReport.AutoexecNotice == "" {
		t.Fatalf("expected live_autoexec_exists=true and notice, got %+v", liveReport)
	}
	foundSens := false
	for _, c := range liveReport.Convars {
		if c.Name == "sensitivity" {
			foundSens = true
			if c.Status != vcfg.SemanticStatusModified || c.LeftValue != "1.4" || c.RightValue != "2.0" {
				t.Fatalf("expected sensitivity 1.4 -> 2.0 (strictly .vcfg), got %+v", c)
			}
		}
	}
	if !foundSens {
		t.Fatalf("sensitivity diff not found in snapshot_live report")
	}

	// Create Snapshot 2 and compare Snapshot 1 vs Snapshot 2
	snap2, err := svc.CreateSnapshot(accountID, "snap2")
	if err != nil {
		t.Fatalf("CreateSnapshot 2 failed: %v", err)
	}
	pairReport, err := svc.CompareSnapshotSemanticDiff(accountID, snap1.ID, snap2.ID)
	if err != nil {
		t.Fatalf("CompareSnapshotSemanticDiff (pair) failed: %v", err)
	}
	if pairReport.Mode != vcfg.SemanticDiffModeSnapshotPair {
		t.Fatalf("expected snapshot_pair mode, got %q", pairReport.Mode)
	}
	if pairReport.LeftLabel != snap1.ID || pairReport.RightLabel != snap2.ID {
		t.Fatalf("unexpected pair labels: %q vs %q", pairReport.LeftLabel, pairReport.RightLabel)
	}
	if pairReport.Summary.BindingChanged != 1 {
		t.Fatalf("expected 1 binding change (q), got %d", pairReport.Summary.BindingChanged)
	}

	// Reject traversal / missing snapshot
	if _, err := svc.CompareSnapshotSemanticDiff(accountID, "../escape", ""); err == nil {
		t.Fatalf("expected path traversal rejection for snapshotID")
	}
	if _, err := svc.CompareSnapshotSemanticDiff(accountID, snap1.ID, "nonexistent_snap"); err == nil {
		t.Fatalf("expected error for nonexistent targetSnapshotID")
	}
}

func TestAppService_ManagedKeybinds_LifecycleAndZeroVCFGMutation(t *testing.T) {
	const accountID = "444444"
	svc, steamDir, cs2CfgDir, userCfgDir := setupInspectorAppService(t, accountID)

	userKeysPath := filepath.Join(userCfgDir, vcfg.UserKeysFileName)
	userKeysOriginal := `"config"
{
	"bindings"
	{
		"v" "+voicerecord"
		"f" "+lookatweapon"
	}
}
`
	if err := os.WriteFile(userKeysPath, []byte(userKeysOriginal), 0644); err != nil {
		t.Fatalf("write user keys: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cs2CfgDir, vcfg.AutoexecFileName), []byte("sensitivity 1.5\nbind \"v\" \"+voicerecord\"\n"), 0644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}
	writeAccountLaunchOptionsVDF(t, steamDir, accountID, "-freq 240 +exec autoexec.cfg")

	// 1. Initial inspect
	state0, err := svc.GetManagedKeybinds(accountID)
	if err != nil {
		t.Fatalf("GetManagedKeybinds: %v", err)
	}
	if !state0.AutoexecExists || state0.HasManagedBlock || !state0.AutoexecInLaunchOptions || len(state0.HandwrittenBinds) != 1 {
		t.Fatalf("unexpected initial state: %+v", state0)
	}

	// 2. Rebind v -> mouse5 with UnbindPreviousKey=true
	saveRep, err := svc.SaveManagedKeybind(vcfg.ManagedKeybindMutation{
		Mode:              vcfg.ManagedKeybindModeUpsert,
		Key:               "mouse5",
		Action:            "+voicerecord",
		PreviousKey:       "v",
		UnbindPreviousKey: true,
	})
	if err != nil {
		t.Fatalf("SaveManagedKeybind: %v", err)
	}
	if saveRep.EntryCount != 2 || len(saveRep.Conflicts) != 1 {
		t.Fatalf("expected 2 entries and 1 handwritten conflict on v, got %+v", saveRep)
	}

	// Profile reflects updated autoexec managed binds while preserving .vcfg untouched
	profile, err := svc.GetAccountConfigProfile(accountID)
	if err != nil {
		t.Fatalf("GetAccountConfigProfile after save: %v", err)
	}
	if !profile.Bindings["v"].IsUnbound || profile.Bindings["mouse5"].Action != "+voicerecord" {
		t.Fatalf("unexpected effective bindings after save: v=%+v mouse5=%+v", profile.Bindings["v"], profile.Bindings["mouse5"])
	}

	// 3. Clear managed bind block
	clearRep, err := svc.ClearManagedKeybinds()
	if err != nil {
		t.Fatalf("ClearManagedKeybinds: %v", err)
	}
	if !clearRep.RemovedBlock || clearRep.EntryCount != 0 {
		t.Fatalf("unexpected clear report: %+v", clearRep)
	}

	// Verify .vcfg remained 100% untouched throughout
	afterVCFG, err := os.ReadFile(userKeysPath)
	if err != nil {
		t.Fatalf("read back user keys: %v", err)
	}
	if string(afterVCFG) != userKeysOriginal {
		t.Fatalf("read-only .vcfg invariant violated!")
	}

	// Reject traversal accountID on GetManagedKeybinds
	if _, err := svc.GetManagedKeybinds("../evil"); err == nil {
		t.Fatalf("expected error on traversal accountID")
	}
}

func TestAppService_ManagedScripts_LifecycleAndZeroVCFGMutation(t *testing.T) {
	const accountID = "555555"
	svc, steamDir, cs2CfgDir, userCfgDir := setupInspectorAppService(t, accountID)

	userKeysPath := filepath.Join(userCfgDir, vcfg.UserKeysFileName)
	userKeysOriginal := `"config"
{
	"bindings"
	{
		"f" "+lookatweapon"
	}
}
`
	if err := os.WriteFile(userKeysPath, []byte(userKeysOriginal), 0644); err != nil {
		t.Fatalf("write user keys: %v", err)
	}
	writeAccountLaunchOptionsVDF(t, steamDir, accountID, "-freq 240 +exec autoexec.cfg")

	// 1. Initial inspect
	state0, err := svc.GetManagedScripts(accountID)
	if err != nil {
		t.Fatalf("GetManagedScripts: %v", err)
	}
	if state0.HasManagedBlock || !state0.AutoexecInLaunchOptions {
		t.Fatalf("unexpected initial scripts state: %+v", state0)
	}

	// 2. Restricted jump-throw script blocked unless AllowOfflineRestricted=true
	if _, err := svc.SaveManagedScript(vcfg.ManagedScriptMutation{
		Script: vcfg.ManagedScript{
			ID:       "cs2b_jt",
			Title:    "跳投",
			Kind:     vcfg.ScriptKindMacro,
			Commands: []string{"+jump", "-attack"},
		},
	}); err == nil {
		t.Fatalf("expected restricted multi-input script to be blocked by default")
	}

	// 3. Save hold_release radar script + bind to alt atomically
	saveRep, err := svc.SaveManagedScript(vcfg.ManagedScriptMutation{
		Script: vcfg.ManagedScript{
			ID:              "cs2b_radar",
			Title:           "按住放大雷达",
			Kind:            vcfg.ScriptKindHoldRelease,
			PressCommands:   []string{"cl_radar_scale 0.35"},
			ReleaseCommands: []string{"cl_radar_scale 0.7"},
		},
		BindKey: "alt",
	})
	if err != nil {
		t.Fatalf("SaveManagedScript: %v", err)
	}
	if saveRep.ScriptCount != 1 || len(saveRep.BoundKeysAffected) != 1 || saveRep.BoundKeysAffected[0] != "alt" {
		t.Fatalf("unexpected save report: %+v", saveRep)
	}

	// Profile reflects both aliases and structured hold_release binding logic
	profile, err := svc.GetAccountConfigProfile(accountID)
	if err != nil {
		t.Fatalf("GetAccountConfigProfile: %v", err)
	}
	if profile.Bindings["alt"].Logic == nil || profile.Bindings["alt"].Logic.Kind != vcfg.LogicKindHoldRelease {
		t.Fatalf("expected hold_release logic on alt bind, got %+v", profile.Bindings["alt"])
	}

	// 4. Delete script with RemoveBoundKeybinds=true
	delRep, err := svc.DeleteManagedScript(vcfg.ManagedScriptDeleteRequest{
		ID:                  "cs2b_radar",
		RemoveBoundKeybinds: true,
	})
	if err != nil {
		t.Fatalf("DeleteManagedScript: %v", err)
	}
	if !delRep.RemovedBlock || len(delRep.BoundKeysAffected) != 1 {
		t.Fatalf("unexpected delete report: %+v", delRep)
	}

	// 5. Save again + ClearManagedScripts(true)
	if _, err := svc.SaveManagedScript(vcfg.ManagedScriptMutation{
		Script: vcfg.ManagedScript{
			ID:     "cs2b_vol",
			Title:  "音量切换",
			Kind:   vcfg.ScriptKindToggle,
			Convar: "volume",
			Values: []string{"0.2", "0.6"},
		},
		BindKey: "p",
	}); err != nil {
		t.Fatalf("second SaveManagedScript: %v", err)
	}
	clearRep, err := svc.ClearManagedScripts(true)
	if err != nil {
		t.Fatalf("ClearManagedScripts: %v", err)
	}
	if !clearRep.RemovedBlock || len(clearRep.BoundKeysAffected) != 1 {
		t.Fatalf("unexpected clear report: %+v", clearRep)
	}

	// Verify .vcfg strictly untouched & autoexec.cfg preserved cleanly
	afterVCFG, err := os.ReadFile(userKeysPath)
	if err != nil || string(afterVCFG) != userKeysOriginal {
		t.Fatalf("read-only .vcfg invariant violated! err=%v", err)
	}
	if _, err := svc.GetManagedScripts("../evil"); err == nil {
		t.Fatalf("expected traversal rejection on GetManagedScripts")
	}
	_ = cs2CfgDir
}
