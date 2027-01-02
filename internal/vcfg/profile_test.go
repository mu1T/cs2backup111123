package vcfg

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func writeFixture(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestResolveProfile_FourLayerPrecedenceAndAttribution(t *testing.T) {
	steamDir := testutil.TempDir(t)
	cs2Dir := testutil.TempDir(t)
	accountID := "123456789"
	localCFG := filepath.Join(steamDir, "userdata", accountID, "730", "local", "cfg")
	gameCFG := filepath.Join(cs2Dir, "game", "csgo", "cfg")

	// Machine convars (Layer 2)
	writeFixture(t, filepath.Join(localCFG, "cs2_machine_convars.vcfg"), `"config"
{
	"convars"
	{
		"volume"				"0.400000"
		"fps_max"				"300"
		"sensitivity"			"1.800000"
		"r_fullscreen_gamma"	"2.4"
	}
}
`)

	// User convars (Layer 3) with versioned $n keys
	writeFixture(t, filepath.Join(localCFG, "cs2_user_convars_0_slot0.vcfg"), `"config"
{
	"convars"
	{
		"sensitivity"			"1.100000"
		"hud_scaling$1"			"0.75"
		"hud_scaling$3"			"0.90"
		"cl_radar_scale"		"0.45"
		"fps_max"				"360"
	}
}
`)

	// User keys (Layer 3) with <unbound> and analogbindings
	writeFixture(t, filepath.Join(localCFG, "cs2_user_keys_0_slot0.vcfg"), `"config"
{
	"bindings"
	{
		"SPACE"			"<unbound>"
		"MWHEELDOWN"	"+jump"
		"F"				"+lookatweapon"
		"scancode26"	"+forward"
	}
	"analogbindings"
	{
		"X_AXIS"		"rightleft"
	}
}
`)

	// Files that MUST be ignored (remotecache.vdf, *_lastclouded) and informational slot1
	writeFixture(t, filepath.Join(localCFG, "cs2_user_convars_0_slot0.vcfg_lastclouded"), `"config"
{
	"convars"
	{
		"sensitivity"	"99.0"
	}
}
`)
	writeFixture(t, filepath.Join(steamDir, "userdata", accountID, "730", "remotecache.vdf"), `"730" { "convars" { "sensitivity" "88.0" } }`)
	writeFixture(t, filepath.Join(localCFG, "cs2_user_convars_0_slot1.vcfg"), `"config"
{
	"convars"
	{
		"sensitivity"	"77.0"
	}
}
`)

	// Game CFG: autoexec.cfg (with BOM) and +exec target extra.cfg (Layer 4)
	writeFixture(t, filepath.Join(gameCFG, "autoexec.cfg"), "\xef\xbb\xbf"+`// player autoexec
sensitivity 1.35
cl_radar_scale 0.35
bind "f" "slot3"
bindtoggle "k" "cl_radar_scale" "0.35 0.7"
unbind "mwheeldown"
alias "+jt" "+jump; -attack"
`)
	writeFixture(t, filepath.Join(gameCFG, "extra.cfg"), `fps_max 500
bind "c" "+jt"
`)

	// Launch options with +exec extra.cfg and +fps_max 0 (no +exec autoexec.cfg!)
	launchOpts := `-freq 240 +exec extra.cfg +fps_max 0`

	profile, err := ResolveAccountProfile(steamDir, cs2Dir, accountID, launchOpts)
	if err != nil {
		t.Fatalf("ResolveAccountProfile error: %v", err)
	}

	// Default layer (untouched by any file)
	if got := profile.Convars["m_yaw"]; got.Value != "0.022" || got.Source != SourceDefault || got.OverriddenByCFG {
		t.Errorf("m_yaw = %+v, want default 0.022", got)
	}

	// Machine convars layer
	if got := profile.Convars["volume"]; got.Value != "0.400000" || got.Source != SourceMachineConvars || got.VCFGValue != "0.400000" {
		t.Errorf("volume = %+v, want machine_convars 0.400000", got)
	}

	// User convars layer with $n version resolution
	hud := profile.Convars["hud_scaling"]
	if hud.Value != "0.90" || hud.RawKey != "hud_scaling$3" || hud.Version != 3 || hud.Source != SourceUserConvars {
		t.Errorf("hud_scaling = %+v, want user_convars 0.90 (hud_scaling$3)", hud)
	}

	// Autoexec overriding user_convars preserves VCFG value & flags OverriddenByCFG
	sens := profile.Convars["sensitivity"]
	if sens.Value != "1.35" || sens.Source != SourceAutoexec || !sens.OverriddenByCFG || sens.VCFGValue != "1.100000" || sens.VCFGSource != SourceUserConvars || sens.OverriddenValue != "1.100000" {
		t.Errorf("sensitivity = %+v, want autoexec 1.35 overriding user_convars 1.100000", sens)
	}

	// +cvar beats +exec which beats user_convars & machine_convars
	fps := profile.Convars["fps_max"]
	if fps.Value != "0" || fps.Source != SourceLaunchConvar || !fps.OverriddenByCFG || fps.VCFGValue != "360" || fps.VCFGSource != SourceUserConvars || fps.OverriddenValue != "500" || fps.OverriddenSource != SourceLaunchExec {
		t.Errorf("fps_max = %+v, want launch_cvar 0 overriding launch_exec 500 with VCFGValue=360", fps)
	}

	// Bindings: <unbound> preserved, case-insensitive override from autoexec, bindtoggle, unbind, alias, +exec bind
	space := profile.Bindings["space"]
	if space.Action != UnboundSentinel || !space.IsUnbound || space.Source != SourceUserKeys || space.RawKey != "SPACE" {
		t.Errorf("space binding = %+v, want <unbound> from user_keys", space)
	}
	fBind := profile.Bindings["f"]
	if fBind.Action != "slot3" || fBind.Source != SourceAutoexec || !fBind.OverriddenByCFG || fBind.VCFGAction != "+lookatweapon" {
		t.Errorf("f binding = %+v, want slot3 from autoexec overriding +lookatweapon", fBind)
	}
	mw := profile.Bindings["mwheeldown"]
	if mw.Action != UnboundSentinel || !mw.IsUnbound || mw.Source != SourceAutoexec || !mw.OverriddenByCFG || mw.VCFGAction != "+jump" {
		t.Errorf("mwheeldown binding = %+v, want <unbound> from autoexec overriding +jump", mw)
	}
	kBind := profile.Bindings["k"]
	if kBind.Action != "toggle cl_radar_scale 0.35 0.7" || kBind.Source != SourceAutoexec {
		t.Errorf("k binding = %+v, want bindtoggle action from autoexec", kBind)
	}
	cBind := profile.Bindings["c"]
	if cBind.Action != "+jt" || cBind.Source != SourceLaunchExec || cBind.SourceFile != "extra.cfg" {
		t.Errorf("c binding = %+v, want +jt from launch_exec extra.cfg", cBind)
	}
	if scan := profile.Bindings["scancode26"]; scan.Action != "+forward" || scan.RawKey != "scancode26" {
		t.Errorf("scancode26 binding = %+v, want +forward", scan)
	}

	// Analog bindings kept separate from keyboard/mouse bindings
	if _, leaked := profile.Bindings["x_axis"]; leaked {
		t.Errorf("analog binding X_AXIS leaked into keyboard/mouse bindings")
	}
	if analog := profile.AnalogBindings["x_axis"]; analog.Action != "rightleft" || analog.RawKey != "X_AXIS" {
		t.Errorf("analog x_axis = %+v, want rightleft", analog)
	}

	// Alias recorded
	if al := profile.Aliases["+jt"]; al.Body != "+jump; -attack" || al.Source != SourceAutoexec || al.SourceFile != "autoexec.cfg" {
		t.Errorf("alias +jt = %+v, want +jump; -attack from autoexec.cfg", al)
	}

	// Missing +exec autoexec.cfg and BOM flags
	if !profile.AutoexecExists || profile.AutoexecInLaunchOptions || !profile.AutoexecMissingLaunch || !profile.AutoexecHasBOM {
		t.Errorf("autoexec flags = {Exists:%v InLaunch:%v MissingLaunch:%v BOM:%v}, want {true false true true}",
			profile.AutoexecExists, profile.AutoexecInLaunchOptions, profile.AutoexecMissingLaunch, profile.AutoexecHasBOM)
	}

	// Extra slot1 noted without polluting slot0
	if len(profile.ExtraSlotFiles) != 1 || profile.ExtraSlotFiles[0] != "cs2_user_convars_0_slot1.vcfg" {
		t.Errorf("ExtraSlotFiles = %v, want [cs2_user_convars_0_slot1.vcfg]", profile.ExtraSlotFiles)
	}
}

func TestResolveProfile_UnbindAllClearsPreviousBindings(t *testing.T) {
	localCFG := testutil.TempDir(t)
	gameCFG := testutil.TempDir(t)

	writeFixture(t, filepath.Join(localCFG, "cs2_user_keys_0_slot0.vcfg"), `"config"
{
	"bindings"
	{
		"w"		"+forward"
		"f"		"+lookatweapon"
	}
}
`)
	writeFixture(t, filepath.Join(gameCFG, "autoexec.cfg"), `unbindall
bind "w" "+forward"
`)

	profile, err := ResolveProfile(ResolveOptions{
		LocalCFGDir:     localCFG,
		GameCFGDir:      gameCFG,
		LaunchOptions:   "+exec autoexec.cfg",
		IncludeGameCFG:  true,
		IncludeDefaults: true,
	})
	if err != nil {
		t.Fatalf("ResolveProfile error: %v", err)
	}
	if !profile.UnbindAllSeen {
		t.Errorf("UnbindAllSeen = false, want true")
	}
	if _, exists := profile.Bindings["f"]; exists {
		t.Errorf("binding f should have been cleared by unbindall, got %+v", profile.Bindings["f"])
	}
	if got := profile.Bindings["w"]; got.Action != "+forward" || got.Source != SourceAutoexec {
		t.Errorf("binding w = %+v, want +forward from autoexec", got)
	}
	if profile.AutoexecMissingLaunch {
		t.Errorf("AutoexecMissingLaunch = true, want false when +exec autoexec.cfg is present")
	}
}

func TestResolveSnapshotProfile_IgnoresGameCFG(t *testing.T) {
	snapshotDir := testutil.TempDir(t)
	writeFixture(t, filepath.Join(snapshotDir, "local", "cfg", "cs2_user_convars_0_slot0.vcfg"), `"config"
{
	"convars"
	{
		"sensitivity"	"0.85"
	}
}
`)
	writeFixture(t, filepath.Join(snapshotDir, "local", "cfg", "cs2_user_keys_0_slot0.vcfg"), `"config"
{
	"bindings"
	{
		"q"		"lastinv"
	}
}
`)

	profile, err := ResolveSnapshotProfile(snapshotDir)
	if err != nil {
		t.Fatalf("ResolveSnapshotProfile error: %v", err)
	}
	if got := profile.Convars["sensitivity"]; got.Value != "0.85" || got.Source != SourceUserConvars {
		t.Errorf("sensitivity = %+v, want 0.85 from user_convars", got)
	}
	if got := profile.Bindings["q"]; got.Action != "lastinv" || got.Source != SourceUserKeys {
		t.Errorf("binding q = %+v, want lastinv from user_keys", got)
	}
	if profile.AutoexecExists || profile.AutoexecMissingLaunch {
		t.Errorf("snapshot profile should not report autoexec")
	}
}

func TestResolveProfile_RecursiveExecDepthLimitCycleAndContainment(t *testing.T) {
	outerDir := testutil.TempDir(t)
	gameCFG := filepath.Join(outerDir, "game", "csgo", "cfg")

	// Secret file outside Game CFG that MUST NOT be readable via exec traversal
	secretPath := filepath.Join(outerDir, "secret.cfg")
	writeFixture(t, secretPath, `sensitivity 999`)

	// Depth 0 -> Depth 1 -> Depth 2 -> Depth 3 -> Depth 4 (blocked)
	writeFixture(t, filepath.Join(gameCFG, "autoexec.cfg"), `sensitivity 1.0
exec level1
exec ../secret.cfg
exec ../../secret.cfg
exec "`+secretPath+`"
exec missing_required
execifexists missing_optional
`)
	writeFixture(t, filepath.Join(gameCFG, "level1.cfg"), `cl_radar_scale 0.5
exec sub/level2.cfg
`)
	writeFixture(t, filepath.Join(gameCFG, "sub", "level2.cfg"), "\xef\xbb\xbf"+`volume 0.6
exec sub/level3
`)
	writeFixture(t, filepath.Join(gameCFG, "sub", "level3.cfg"), `fps_max 240
exec sub/level4.cfg
`)
	writeFixture(t, filepath.Join(gameCFG, "sub", "level4.cfg"), `fps_max 999
`)

	profile, err := ResolveProfile(ResolveOptions{
		GameCFGDir:      gameCFG,
		LaunchOptions:   "+exec autoexec.cfg",
		IncludeGameCFG:  true,
		IncludeDefaults: true,
	})
	if err != nil {
		t.Fatalf("ResolveProfile error: %v", err)
	}

	// Depth 0..3 all applied
	if got := profile.Convars["sensitivity"].Value; got != "1.0" {
		t.Errorf("sensitivity = %q, want 1.0 (secret.cfg must not be loaded)", got)
	}
	if got := profile.Convars["cl_radar_scale"].Value; got != "0.5" {
		t.Errorf("cl_radar_scale = %q, want 0.5 from depth 1", got)
	}
	if got := profile.Convars["volume"].Value; got != "0.6" {
		t.Errorf("volume = %q, want 0.6 from depth 2", got)
	}
	// Depth 3 applied, depth 4 blocked
	if got := profile.Convars["fps_max"].Value; got != "240" {
		t.Errorf("fps_max = %q, want 240 from depth 3 (depth 4 must be blocked)", got)
	}

	// Verify BOM tracked on nested sub/level2.cfg
	bomByPath := make(map[string]bool)
	for _, f := range profile.ScannedCFGFiles {
		bomByPath[f.Path] = f.HasBOM
	}
	if !bomByPath["sub/level2.cfg"] {
		t.Errorf("expected BOM flag true for sub/level2.cfg, scanned=%+v", profile.ScannedCFGFiles)
	}
	if bomByPath["autoexec.cfg"] {
		t.Errorf("expected BOM flag false for autoexec.cfg")
	}

	// Verify issue kinds recorded accurately (3 outside_cfg_dir, 1 missing, 1 max_depth; 0 for missing_optional)
	issueCounts := make(map[string]int)
	for _, iss := range profile.ExecIssues {
		issueCounts[iss.Kind]++
	}
	if issueCounts[ExecIssueOutsideCFGDir] != 3 {
		t.Errorf("outside_cfg_dir count = %d, want 3; issues=%+v", issueCounts[ExecIssueOutsideCFGDir], profile.ExecIssues)
	}
	if issueCounts[ExecIssueMissing] != 1 {
		t.Errorf("missing count = %d, want 1 (execifexists must not emit missing); issues=%+v", issueCounts[ExecIssueMissing], profile.ExecIssues)
	}
	if issueCounts[ExecIssueMaxDepth] != 1 {
		t.Errorf("max_depth count = %d, want 1; issues=%+v", issueCounts[ExecIssueMaxDepth], profile.ExecIssues)
	}
}

func TestResolveProfile_ExecCycleDetection(t *testing.T) {
	gameCFG := testutil.TempDir(t)
	writeFixture(t, filepath.Join(gameCFG, "autoexec.cfg"), `sensitivity 1.5
exec a.cfg
`)
	writeFixture(t, filepath.Join(gameCFG, "a.cfg"), `volume 0.3
exec b.cfg
`)
	writeFixture(t, filepath.Join(gameCFG, "b.cfg"), `fps_max 300
exec a.cfg
exec autoexec.cfg
`)

	profile, err := ResolveProfile(ResolveOptions{
		GameCFGDir:      gameCFG,
		LaunchOptions:   "+exec autoexec.cfg",
		IncludeGameCFG:  true,
		IncludeDefaults: true,
	})
	if err != nil {
		t.Fatalf("ResolveProfile error: %v", err)
	}

	if profile.Convars["volume"].Value != "0.3" || profile.Convars["fps_max"].Value != "300" {
		t.Errorf("expected non-cyclic statements to apply before cycle break, got volume=%+v fps_max=%+v",
			profile.Convars["volume"], profile.Convars["fps_max"])
	}

	cycleCount := 0
	for _, iss := range profile.ExecIssues {
		if iss.Kind == ExecIssueCycle {
			cycleCount++
		}
	}
	if cycleCount != 2 {
		t.Errorf("cycle count = %d, want 2 (b->a and b->autoexec); issues=%+v", cycleCount, profile.ExecIssues)
	}
}

func TestResolveProfile_StrictlyReadOnly(t *testing.T) {
	localCFG := testutil.TempDir(t)
	gameCFG := testutil.TempDir(t)

	vcfgPath := filepath.Join(localCFG, UserConvarsFileName)
	cfgPath := filepath.Join(gameCFG, AutoexecFileName)
	vcfgContent := `"config" { "convars" { "sensitivity" "1.2" } }`
	cfgContent := `sensitivity 1.4`
	writeFixture(t, vcfgPath, vcfgContent)
	writeFixture(t, cfgPath, cfgContent)

	vcfgInfoBefore, err := os.Stat(vcfgPath)
	if err != nil {
		t.Fatalf("stat vcfg: %v", err)
	}
	cfgInfoBefore, err := os.Stat(cfgPath)
	if err != nil {
		t.Fatalf("stat cfg: %v", err)
	}

	if _, err := ResolveProfile(ResolveOptions{
		LocalCFGDir:     localCFG,
		GameCFGDir:      gameCFG,
		LaunchOptions:   "+exec autoexec.cfg",
		IncludeGameCFG:  true,
		IncludeDefaults: true,
	}); err != nil {
		t.Fatalf("ResolveProfile error: %v", err)
	}

	vcfgAfter, _ := os.ReadFile(vcfgPath)
	cfgAfter, _ := os.ReadFile(cfgPath)
	vcfgInfoAfter, _ := os.Stat(vcfgPath)
	cfgInfoAfter, _ := os.Stat(cfgPath)

	if string(vcfgAfter) != vcfgContent || !vcfgInfoAfter.ModTime().Equal(vcfgInfoBefore.ModTime()) {
		t.Errorf("vcfg file was modified during read-only resolution")
	}
	if string(cfgAfter) != cfgContent || !cfgInfoAfter.ModTime().Equal(cfgInfoBefore.ModTime()) {
		t.Errorf("cfg file was modified during read-only resolution")
	}
}
