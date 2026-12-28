package vcfg

import (
	"os"
	"path/filepath"
	"testing"

	"cs2backup/internal/testutil"
)

func findConvarDiff(t *testing.T, diffs []SemanticConvarDiff, name string) SemanticConvarDiff {
	t.Helper()
	for _, d := range diffs {
		if d.Name == name {
			return d
		}
	}
	t.Fatalf("convar diff %q not found", name)
	return SemanticConvarDiff{}
}

func findBindingDiff(t *testing.T, diffs []SemanticBindingDiff, key string) SemanticBindingDiff {
	t.Helper()
	for _, d := range diffs {
		if d.Key == key {
			return d
		}
	}
	t.Fatalf("binding diff %q not found", key)
	return SemanticBindingDiff{}
}

func findLaunchDiff(t *testing.T, diffs []SemanticLaunchOptionDiff, key string) SemanticLaunchOptionDiff {
	t.Helper()
	for _, d := range diffs {
		if d.Key == key {
			return d
		}
	}
	t.Fatalf("launch option diff %q not found", key)
	return SemanticLaunchOptionDiff{}
}

func TestBuildSemanticDiff_CrossAccount_ConvarsBindingsLaunchAndSharedAutoexec(t *testing.T) {
	root := testutil.TempDir(t)
	steamDir := filepath.Join(root, "steam")
	cfgDir := filepath.Join(root, "cs2", "game", "csgo", "cfg")
	leftCfgDir := filepath.Join(steamDir, "userdata", "1001", "730", "local", "cfg")
	rightCfgDir := filepath.Join(steamDir, "userdata", "1002", "730", "local", "cfg")

	for _, dir := range []string{cfgDir, leftCfgDir, rightCfgDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	// Shared autoexec.cfg overrides sensitivity (different underlying .vcfg) and cl_net_buffer_ticks (same/absent .vcfg) and key f
	autoexec := `sensitivity 1.8
cl_net_buffer_ticks 1
alias +jt "+jump"
bind "f" "+jt"
`
	if err := os.WriteFile(filepath.Join(cfgDir, AutoexecFileName), []byte(autoexec), 0644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}

	// Left account (1001)
	if err := os.WriteFile(filepath.Join(leftCfgDir, UserConvarsFileName), []byte(`"config"
{
	"convars"
	{
		"sensitivity$2" "1.5"
		"cl_radar_scale$2" "0.400000"
		"hud_scaling$3" "0.95"
		"cl_radar_always_centered" "true"
		"cl_only_left" "1"
	}
}
`), 0644); err != nil {
		t.Fatalf("write left user convars: %v", err)
	}
	if err := os.WriteFile(filepath.Join(leftCfgDir, UserKeysFileName), []byte(`"config"
{
	"bindings"
	{
		"w" "+forward"
		"f" "+lookatweapon"
		"mouse4" "slot7"
		"k" "noclip"
	}
}
`), 0644); err != nil {
		t.Fatalf("write left user keys: %v", err)
	}

	// Right account (1002)
	if err := os.WriteFile(filepath.Join(rightCfgDir, UserConvarsFileName), []byte(`"config"
{
	"convars"
	{
		"sensitivity$2" "2.0"
		"cl_radar_scale$3" "0.4"
		"hud_scaling$3" "0.85"
		"cl_radar_always_centered" "1"
		"cl_only_right" "2"
	}
}
`), 0644); err != nil {
		t.Fatalf("write right user convars: %v", err)
	}
	if err := os.WriteFile(filepath.Join(rightCfgDir, UserKeysFileName), []byte(`"config"
{
	"bindings"
	{
		"w" "+forward"
		"f" "drop"
		"mouse4" "slot8"
		"v" "+voicerecord"
	}
}
`), 0644); err != nil {
		t.Fatalf("write right user keys: %v", err)
	}

	leftProfile, err := ResolveAccountProfile(steamDir, cfgDir, "1001", "-freq 240 +exec autoexec.cfg")
	if err != nil {
		t.Fatalf("resolve left profile: %v", err)
	}
	rightProfile, err := ResolveAccountProfile(steamDir, cfgDir, "1002", "-freq 144 -allow_third_party_software +exec autoexec +fps_max 0")
	if err != nil {
		t.Fatalf("resolve right profile: %v", err)
	}

	report := BuildSemanticDiff(leftProfile, rightProfile, SemanticDiffOptions{
		Mode:               SemanticDiffModeCrossAccount,
		LeftLabel:          "1001",
		RightLabel:         "1002",
		LiveAutoexecExists: true,
	})

	if report.Mode != SemanticDiffModeCrossAccount {
		t.Fatalf("expected mode %q, got %q", SemanticDiffModeCrossAccount, report.Mode)
	}
	if report.LeftLabel != "1001" || report.RightLabel != "1002" {
		t.Fatalf("unexpected labels: %q vs %q", report.LeftLabel, report.RightLabel)
	}

	// Float / bool / version-suffix normalization must avoid false positives
	radarDiff := findConvarDiff(t, report.Convars, "cl_radar_scale")
	if radarDiff.Status != SemanticStatusSame {
		t.Fatalf("expected cl_radar_scale 0.400000 vs 0.4 to be same, got %+v", radarDiff)
	}
	centeredDiff := findConvarDiff(t, report.Convars, "cl_radar_always_centered")
	if centeredDiff.Status != SemanticStatusSame {
		t.Fatalf("expected cl_radar_always_centered true vs 1 to be same, got %+v", centeredDiff)
	}

	// Real account-specific .vcfg convar differences
	hudDiff := findConvarDiff(t, report.Convars, "hud_scaling")
	if hudDiff.Status != SemanticStatusModified || hudDiff.LeftValue != "0.95" || hudDiff.RightValue != "0.85" || hudDiff.SharedAutoexecOverride {
		t.Fatalf("unexpected hud_scaling diff: %+v", hudDiff)
	}
	onlyLeft := findConvarDiff(t, report.Convars, "cl_only_left")
	if onlyLeft.Status != SemanticStatusRemoved || onlyLeft.LeftValue != "1" || onlyLeft.RightValue != "" {
		t.Fatalf("unexpected cl_only_left diff: %+v", onlyLeft)
	}
	onlyRight := findConvarDiff(t, report.Convars, "cl_only_right")
	if onlyRight.Status != SemanticStatusAdded || onlyRight.LeftValue != "" || onlyRight.RightValue != "2" {
		t.Fatalf("unexpected cl_only_right diff: %+v", onlyRight)
	}
	// Launch +cvar override creates an effective difference on fps_max
	fpsDiff := findConvarDiff(t, report.Convars, "fps_max")
	if fpsDiff.Status != SemanticStatusModified || fpsDiff.RightValue != "0" || fpsDiff.RightSource != SourceLaunchConvar {
		t.Fatalf("unexpected fps_max diff: %+v", fpsDiff)
	}

	// Shared autoexec.cfg annotations
	sensDiff := findConvarDiff(t, report.Convars, "sensitivity")
	if sensDiff.Status != SemanticStatusSame || !sensDiff.SharedAutoexecOverride || !sensDiff.UnderlyingVCFGDiffers {
		t.Fatalf("expected sensitivity to be shared_autoexec_override with differing underlying .vcfg, got %+v", sensDiff)
	}
	if sensDiff.LeftVCFGValue != "1.5" || sensDiff.RightVCFGValue != "2.0" {
		t.Fatalf("expected underlying vcfg values 1.5 vs 2.0, got %+v", sensDiff)
	}

	netBufDiff := findConvarDiff(t, report.Convars, "cl_net_buffer_ticks")
	if netBufDiff.Status != SemanticStatusSame || !netBufDiff.SharedAutoexecOverride || netBufDiff.UnderlyingVCFGDiffers {
		t.Fatalf("expected cl_net_buffer_ticks shared_autoexec_override without underlying .vcfg diff, got %+v", netBufDiff)
	}

	// Key bindings
	mouse4 := findBindingDiff(t, report.Bindings, "mouse4")
	if mouse4.Status != SemanticStatusModified || mouse4.LeftAction != "slot7" || mouse4.RightAction != "slot8" {
		t.Fatalf("unexpected mouse4 diff: %+v", mouse4)
	}
	kBind := findBindingDiff(t, report.Bindings, "k")
	if kBind.Status != SemanticStatusRemoved || kBind.LeftAction != "noclip" {
		t.Fatalf("unexpected k diff: %+v", kBind)
	}
	vBind := findBindingDiff(t, report.Bindings, "v")
	if vBind.Status != SemanticStatusAdded || vBind.RightAction != "+voicerecord" {
		t.Fatalf("unexpected v diff: %+v", vBind)
	}
	fBind := findBindingDiff(t, report.Bindings, "f")
	if fBind.Status != SemanticStatusSame || !fBind.SharedAutoexecOverride || !fBind.UnderlyingVCFGDiffers {
		t.Fatalf("expected f binding shared_autoexec_override with differing underlying .vcfg, got %+v", fBind)
	}
	if fBind.LeftVCFGAction != "+lookatweapon" || fBind.RightVCFGAction != "drop" {
		t.Fatalf("expected f underlying actions +lookatweapon vs drop, got %+v", fBind)
	}

	// Launch options
	freq := findLaunchDiff(t, report.LaunchOptions, "-freq")
	if freq.Status != SemanticStatusModified || freq.LeftValue != "240" || freq.RightValue != "144" {
		t.Fatalf("unexpected -freq launch diff: %+v", freq)
	}
	thirdParty := findLaunchDiff(t, report.LaunchOptions, "-allow_third_party_software")
	if thirdParty.Status != SemanticStatusAdded {
		t.Fatalf("unexpected -allow_third_party_software launch diff: %+v", thirdParty)
	}
	execAuto := findLaunchDiff(t, report.LaunchOptions, "+exec autoexec.cfg")
	if execAuto.Status != SemanticStatusSame {
		t.Fatalf("expected +exec autoexec.cfg vs +exec autoexec to normalize as same, got %+v", execAuto)
	}

	// Summary counts
	if report.Summary.SharedAutoexecOverrides != 3 {
		t.Fatalf("expected 3 shared autoexec overrides (sensitivity, cl_net_buffer_ticks, f), got %d", report.Summary.SharedAutoexecOverrides)
	}
	if report.Summary.UnderlyingVCFGDiffCount != 2 {
		t.Fatalf("expected 2 underlying vcfg diffs (sensitivity, f), got %d", report.Summary.UnderlyingVCFGDiffCount)
	}
	if report.Summary.LaunchOptionChanged < 3 {
		t.Fatalf("expected at least 3 changed launch options (-freq, -allow_third_party_software, +fps_max), got %d", report.Summary.LaunchOptionChanged)
	}
	if _, ok := report.LeftAliases["+jt"]; !ok {
		t.Fatalf("expected +jt alias propagated to report.LeftAliases")
	}
}

func TestBuildSemanticDiff_SnapshotMode_VCFGOnlyWithAutoexecNotice(t *testing.T) {
	root := testutil.TempDir(t)
	snapDir := filepath.Join(root, "snap1", "local", "cfg")
	liveDir := filepath.Join(root, "live", "local", "cfg")
	for _, dir := range []string{snapDir, liveDir} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
	}

	if err := os.WriteFile(filepath.Join(snapDir, UserConvarsFileName), []byte(`"config" { "convars" { "sensitivity" "1.4" } }`), 0644); err != nil {
		t.Fatalf("write snap convars: %v", err)
	}
	if err := os.WriteFile(filepath.Join(liveDir, UserConvarsFileName), []byte(`"config" { "convars" { "sensitivity" "1.9" } }`), 0644); err != nil {
		t.Fatalf("write live convars: %v", err)
	}
	if err := os.WriteFile(filepath.Join(snapDir, UserKeysFileName), []byte(`"config" { "bindings" { "q" "lastinv" } }`), 0644); err != nil {
		t.Fatalf("write snap keys: %v", err)
	}
	if err := os.WriteFile(filepath.Join(liveDir, UserKeysFileName), []byte(`"config" { "bindings" { "q" "<unbound>" } }`), 0644); err != nil {
		t.Fatalf("write live keys: %v", err)
	}

	left, err := ResolveSnapshotProfile(filepath.Join(root, "snap1"))
	if err != nil {
		t.Fatalf("resolve snap1: %v", err)
	}
	right, err := ResolveSnapshotProfile(filepath.Join(root, "live"))
	if err != nil {
		t.Fatalf("resolve live: %v", err)
	}

	report := BuildSemanticDiff(left, right, SemanticDiffOptions{
		Mode:               SemanticDiffModeSnapshotLive,
		LeftLabel:          "snap_001",
		RightLabel:         "本地配置",
		LiveAutoexecExists: true,
	})

	if report.Mode != SemanticDiffModeSnapshotLive {
		t.Fatalf("unexpected mode %q", report.Mode)
	}
	if !report.LiveAutoexecExists || report.AutoexecNotice == "" {
		t.Fatalf("expected live_autoexec_exists=true and non-empty notice, got exists=%v notice=%q", report.LiveAutoexecExists, report.AutoexecNotice)
	}
	if report.LaunchOptions == nil || len(report.LaunchOptions) != 0 {
		t.Fatalf("expected empty non-nil LaunchOptions in snapshot mode, got %#v", report.LaunchOptions)
	}
	sens := findConvarDiff(t, report.Convars, "sensitivity")
	if sens.Status != SemanticStatusModified || sens.LeftValue != "1.4" || sens.RightValue != "1.9" || sens.SharedAutoexecOverride {
		t.Fatalf("unexpected sensitivity diff in snapshot mode: %+v", sens)
	}
	qBind := findBindingDiff(t, report.Bindings, "q")
	if qBind.Status != SemanticStatusModified || qBind.LeftIsUnbound || !qBind.RightIsUnbound || qBind.RightAction != UnboundSentinel {
		t.Fatalf("unexpected q binding diff: %+v", qBind)
	}
}
