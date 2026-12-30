package vcfg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/steam"
	"cs2backup/internal/testutil"
)

func findDoctorFindingByPrefix(report *DoctorReport, idPrefix string) *DoctorFinding {
	if report == nil {
		return nil
	}
	for i := range report.Findings {
		if report.Findings[i].ID == idPrefix || strings.HasPrefix(report.Findings[i].ID, idPrefix+":") {
			return &report.Findings[i]
		}
	}
	return nil
}

func TestDiagnoseProfile_HealthyCleanProfile(t *testing.T) {
	tempDir := testutil.TempDir(t)
	cfgDir := filepath.Join(tempDir, "game", "csgo", "cfg")
	localDir := filepath.Join(tempDir, "userdata", "123456", "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatalf("mkdir cfgDir: %v", err)
	}
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("mkdir localDir: %v", err)
	}

	autoexecContent := "sensitivity 1.5\nbind \"w\" \"+forward\"\nalias +inspect_clear \"+lookatweapon; r_cleardecals\"\n"
	userVCFGContent := `"config" { "convars" { "cl_radar_scale" "0.4" "sound_device_override" "" } }`
	if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte(autoexecContent), 0644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}
	if err := os.WriteFile(filepath.Join(localDir, UserConvarsFileName), []byte(userVCFGContent), 0644); err != nil {
		t.Fatalf("write user vcfg: %v", err)
	}

	profile, err := ResolveProfile(ResolveOptions{
		LocalCFGDir:     localDir,
		GameCFGDir:      cfgDir,
		LaunchOptions:   "-freq 240 +exec autoexec.cfg",
		IncludeGameCFG:  true,
		IncludeDefaults: true,
	})
	if err != nil {
		t.Fatalf("ResolveProfile failed: %v", err)
	}

	report := DiagnoseProfile(profile, DoctorOptions{
		GameCFGDir: cfgDir,
		CS2Running: false,
	})
	if report == nil {
		t.Fatalf("expected non-nil DoctorReport")
	}
	if !report.Healthy {
		t.Fatalf("expected healthy report, got warnings=%d suggestions=%d findings=%+v",
			report.WarningCount, report.SuggestionCount, report.Findings)
	}
	if report.WarningCount != 0 || report.SuggestionCount != 0 {
		t.Fatalf("expected 0 warnings and 0 suggestions, got %d/%d", report.WarningCount, report.SuggestionCount)
	}
	if report.Findings == nil || len(report.Findings) != 0 {
		t.Fatalf("expected non-nil empty findings slice, got %#v", report.Findings)
	}
	if report.PassedCount != 9 || len(report.Checks) != 10 {
		t.Fatalf("expected 9 passed checks + 1 info check (total 10), got passed=%d len=%d", report.PassedCount, len(report.Checks))
	}
	for _, c := range report.Checks {
		if c.Evidence == nil {
			t.Fatalf("expected non-nil evidence, got %+v", c)
		}
		if c.ID == "steam_cloud_status" {
			if c.Status != DoctorStatusInfo {
				t.Fatalf("expected steam_cloud_status to have status %q, got %+v", DoctorStatusInfo, c)
			}
			continue
		}
		if c.Status != DoctorStatusPass {
			t.Fatalf("expected clean pass check, got %+v", c)
		}
	}
}

func TestDiagnoseProfile_SteamCloudInformationalCheck(t *testing.T) {
	findCheck := func(report *DoctorReport, id string) *DoctorCheckItem {
		for i := range report.Checks {
			if report.Checks[i].ID == id {
				return &report.Checks[i]
			}
		}
		return nil
	}

	profile, err := ResolveProfile(ResolveOptions{IncludeDefaults: true})
	if err != nil {
		t.Fatalf("ResolveProfile: %v", err)
	}

	t.Run("active steam cloud tracking reports informational check with conflict guidance and keeps profile healthy", func(t *testing.T) {
		cloud := &steam.SteamCloudStatus{
			State:             steam.SteamCloudStateActive,
			CloudTracked:      true,
			CloudEnabled:      true,
			RemoteCacheExists: true,
			TrackedFileCount:  2,
			TrackedFiles:      []string{"cfg/cs2_user_convars_0_slot0.vcfg", "cfg/cs2_user_keys_0_slot0.vcfg"},
			HasSyncRecord:     true,
		}
		report := DiagnoseProfile(profile, DoctorOptions{SteamCloud: cloud})
		if !report.Healthy || report.WarningCount != 0 || report.SuggestionCount != 0 {
			t.Fatalf("active Steam Cloud must stay informational and healthy, got %+v", report)
		}
		if report.SteamCloudStatus == nil || !report.SteamCloudStatus.CloudTracked {
			t.Fatalf("expected DoctorReport.SteamCloudStatus attached, got %+v", report.SteamCloudStatus)
		}
		item := findCheck(report, "steam_cloud_status")
		if item == nil {
			t.Fatalf("expected steam_cloud_status check item")
		}
		if item.Category != DoctorCategoryEnvironment || item.Status != DoctorStatusInfo || item.ActionKind != DoctorActionNone {
			t.Fatalf("unexpected steam_cloud_status check metadata: %+v", item)
		}
		if !strings.Contains(item.Summary, "上传本地文件") || !strings.Contains(item.Summary, "2") {
			t.Fatalf("expected summary to report 2 tracked files and conflict guidance '上传本地文件', got %q", item.Summary)
		}
	})

	t.Run("disabled steam cloud reports informational check without conflict alarm", func(t *testing.T) {
		cloud := &steam.SteamCloudStatus{
			State:            steam.SteamCloudStateDisabled,
			CloudTracked:     false,
			CloudEnabled:     false,
			CloudFlagPresent: true,
		}
		report := DiagnoseProfile(profile, DoctorOptions{SteamCloud: cloud})
		if !report.Healthy || report.WarningCount != 0 || report.SuggestionCount != 0 {
			t.Fatalf("disabled Steam Cloud must stay healthy, got %+v", report)
		}
		item := findCheck(report, "steam_cloud_status")
		if item == nil || item.Status != DoctorStatusInfo {
			t.Fatalf("unexpected steam_cloud_status item: %+v", item)
		}
		if !strings.Contains(item.Summary, "关闭") {
			t.Fatalf("expected disabled summary, got %q", item.Summary)
		}
	})

	t.Run("absent remotecache reports informational not-tracked status", func(t *testing.T) {
		cloud := &steam.SteamCloudStatus{
			State:             steam.SteamCloudStateNotTracked,
			CloudTracked:      false,
			CloudEnabled:      false,
			RemoteCacheExists: false,
			TrackedFiles:      []string{},
		}
		report := DiagnoseProfile(profile, DoctorOptions{SteamCloud: cloud})
		if !report.Healthy || report.WarningCount != 0 || report.SuggestionCount != 0 {
			t.Fatalf("not_tracked Steam Cloud must stay healthy, got %+v", report)
		}
		item := findCheck(report, "steam_cloud_status")
		if item == nil || item.Status != DoctorStatusInfo {
			t.Fatalf("unexpected steam_cloud_status item: %+v", item)
		}
		if !strings.Contains(item.Summary, "未检测到") {
			t.Fatalf("expected not-tracked summary, got %q", item.Summary)
		}
	})
}

func TestDiagnoseProfile_WarningRules(t *testing.T) {
	t.Run("double extension cfg.txt files under game cfg dir", func(t *testing.T) {
		tempDir := testutil.TempDir(t)
		cfgDir := filepath.Join(tempDir, "game", "csgo", "cfg")
		if err := os.MkdirAll(cfgDir, 0755); err != nil {
			t.Fatalf("mkdir cfgDir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg.txt"), []byte("sensitivity 1.2\n"), 0644); err != nil {
			t.Fatalf("write autoexec.cfg.txt: %v", err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "practice.CFG.TXT"), []byte("sv_cheats 1\n"), 0644); err != nil {
			t.Fatalf("write practice.CFG.TXT: %v", err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "notes.txt"), []byte("readme\n"), 0644); err != nil {
			t.Fatalf("write notes.txt: %v", err)
		}

		profile, err := ResolveProfile(ResolveOptions{
			GameCFGDir:      cfgDir,
			IncludeGameCFG:  true,
			IncludeDefaults: true,
		})
		if err != nil {
			t.Fatalf("ResolveProfile: %v", err)
		}

		report := DiagnoseProfile(profile, DoctorOptions{GameCFGDir: cfgDir})
		if report.Healthy {
			t.Fatalf("expected unhealthy report for .cfg.txt files")
		}
		if report.WarningCount != 2 {
			t.Fatalf("expected 2 double-extension warnings, got %d (%+v)", report.WarningCount, report.Findings)
		}
		f := findDoctorFindingByPrefix(report, "double_ext_cfg:autoexec.cfg.txt")
		if f == nil || f.Severity != DoctorSeverityWarning || f.ActionKind != DoctorActionOpenCFG || f.ActionTarget != "autoexec.cfg.txt" {
			t.Fatalf("unexpected autoexec.cfg.txt finding: %+v", f)
		}
	})

	t.Run("utf8 bom in autoexec and +exec targets", func(t *testing.T) {
		tempDir := testutil.TempDir(t)
		cfgDir := filepath.Join(tempDir, "game", "csgo", "cfg")
		if err := os.MkdirAll(cfgDir, 0755); err != nil {
			t.Fatalf("mkdir cfgDir: %v", err)
		}
		bom := []byte{0xEF, 0xBB, 0xBF}
		if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), append(bom, []byte("sensitivity 1.5\n")...), 0644); err != nil {
			t.Fatalf("write autoexec: %v", err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "custom.cfg"), append(bom, []byte("volume 0.5\n")...), 0644); err != nil {
			t.Fatalf("write custom.cfg: %v", err)
		}

		profile, err := ResolveProfile(ResolveOptions{
			GameCFGDir:      cfgDir,
			LaunchOptions:   "+exec autoexec.cfg +exec custom.cfg",
			IncludeGameCFG:  true,
			IncludeDefaults: true,
		})
		if err != nil {
			t.Fatalf("ResolveProfile: %v", err)
		}

		report := DiagnoseProfile(profile, DoctorOptions{GameCFGDir: cfgDir})
		if report.WarningCount != 2 {
			t.Fatalf("expected 2 BOM warnings, got %d (%+v)", report.WarningCount, report.Findings)
		}
		f1 := findDoctorFindingByPrefix(report, "utf8_bom:autoexec.cfg")
		f2 := findDoctorFindingByPrefix(report, "utf8_bom:custom.cfg")
		if f1 == nil || f1.ActionKind != DoctorActionOpenCFG || f1.ActionTarget != "autoexec.cfg" {
			t.Fatalf("expected autoexec BOM finding with open_cfg, got %+v", f1)
		}
		if f2 == nil || f2.ActionKind != DoctorActionOpenCFG || f2.ActionTarget != "custom.cfg" {
			t.Fatalf("expected custom.cfg BOM finding with open_cfg, got %+v", f2)
		}
	})

	t.Run("autoexec exists without +exec autoexec.cfg in launch options", func(t *testing.T) {
		tempDir := testutil.TempDir(t)
		cfgDir := filepath.Join(tempDir, "game", "csgo", "cfg")
		if err := os.MkdirAll(cfgDir, 0755); err != nil {
			t.Fatalf("mkdir cfgDir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte("sensitivity 1.8\n"), 0644); err != nil {
			t.Fatalf("write autoexec: %v", err)
		}

		profile, err := ResolveProfile(ResolveOptions{
			GameCFGDir:      cfgDir,
			LaunchOptions:   "-freq 240",
			IncludeGameCFG:  true,
			IncludeDefaults: true,
		})
		if err != nil {
			t.Fatalf("ResolveProfile: %v", err)
		}

		report := DiagnoseProfile(profile, DoctorOptions{GameCFGDir: cfgDir})
		f := findDoctorFindingByPrefix(report, "missing_autoexec_launch")
		if f == nil || f.Severity != DoctorSeverityWarning || f.ActionKind != DoctorActionLaunchOptions {
			t.Fatalf("expected missing_autoexec_launch warning, got %+v (all: %+v)", f, report.Findings)
		}
	})

	t.Run("restricted multi-input jumpthrow and SOCD opposing movement alias/bind chains", func(t *testing.T) {
		tempDir := testutil.TempDir(t)
		cfgDir := filepath.Join(tempDir, "game", "csgo", "cfg")
		if err := os.MkdirAll(cfgDir, 0755); err != nil {
			t.Fatalf("mkdir cfgDir: %v", err)
		}
		autoexec := `alias +j "+jump"
alias -a "-attack"
alias +jt "+j; -a"
bind "v" "+jt"
alias +null_a "-moveright; +moveleft"
alias +null_d "-moveleft; +moveright"
bind "a" "+null_a"
`
		if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte(autoexec), 0644); err != nil {
			t.Fatalf("write autoexec: %v", err)
		}

		profile, err := ResolveProfile(ResolveOptions{
			GameCFGDir:      cfgDir,
			LaunchOptions:   "+exec autoexec.cfg",
			IncludeGameCFG:  true,
			IncludeDefaults: true,
		})
		if err != nil {
			t.Fatalf("ResolveProfile: %v", err)
		}

		report := DiagnoseProfile(profile, DoctorOptions{GameCFGDir: cfgDir})
		fMulti := findDoctorFindingByPrefix(report, "restricted_multi_input")
		fSOCD := findDoctorFindingByPrefix(report, "restricted_socd")
		if fMulti == nil || fMulti.Severity != DoctorSeverityWarning || fMulti.ActionKind != DoctorActionOpenCFG || fMulti.ActionTarget != "autoexec.cfg" {
			t.Fatalf("expected restricted_multi_input warning pointing to autoexec.cfg, got %+v", fMulti)
		}
		if fSOCD == nil || fSOCD.Severity != DoctorSeverityWarning || fSOCD.ActionKind != DoctorActionOpenCFG || fSOCD.ActionTarget != "autoexec.cfg" {
			t.Fatalf("expected restricted_socd warning pointing to autoexec.cfg, got %+v", fSOCD)
		}
	})

	t.Run("direct bind jumpthrow and CS2 +left/+right SOCD without alias", func(t *testing.T) {
		tempDir := testutil.TempDir(t)
		localDir := filepath.Join(tempDir, "userdata", "1", "730", "local", "cfg")
		if err := os.MkdirAll(localDir, 0755); err != nil {
			t.Fatalf("mkdir localDir: %v", err)
		}
		keys := `"config"
{
	"bindings"
	{
		"n" "+jump; -attack2"
		"w" "+forward; +back"
	}
}`
		if err := os.WriteFile(filepath.Join(localDir, UserKeysFileName), []byte(keys), 0644); err != nil {
			t.Fatalf("write user keys: %v", err)
		}

		profile, err := ResolveProfile(ResolveOptions{
			LocalCFGDir:     localDir,
			IncludeGameCFG:  false,
			IncludeDefaults: true,
		})
		if err != nil {
			t.Fatalf("ResolveProfile: %v", err)
		}

		report := DiagnoseProfile(profile, DoctorOptions{})
		if findDoctorFindingByPrefix(report, "restricted_multi_input") == nil {
			t.Fatalf("expected restricted_multi_input for direct bind, got %+v", report.Findings)
		}
		if findDoctorFindingByPrefix(report, "restricted_socd") == nil {
			t.Fatalf("expected restricted_socd for direct opposing bind, got %+v", report.Findings)
		}
	})

	t.Run("cs2 running warning", func(t *testing.T) {
		profile, err := ResolveProfile(ResolveOptions{IncludeDefaults: true})
		if err != nil {
			t.Fatalf("ResolveProfile: %v", err)
		}
		report := DiagnoseProfile(profile, DoctorOptions{CS2Running: true})
		f := findDoctorFindingByPrefix(report, "cs2_running_stale_vcfg")
		if f == nil || f.Severity != DoctorSeverityWarning || f.ActionKind != DoctorActionNone {
			t.Fatalf("expected cs2_running_stale_vcfg warning, got %+v", f)
		}
		if report.Healthy || report.WarningCount != 1 {
			t.Fatalf("expected warning_count=1 healthy=false, got %+v", report)
		}
	})
}

func TestDiagnoseProfile_SuggestionRules(t *testing.T) {
	t.Run("deprecated CS:GO launch flags", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			launch string
			expect string
		}{
			{"tickrate", "-tickrate 128", "-tickrate"},
			{"threads", "-threads 8", "-threads"},
			{"high", "-high", "-high"},
			{"novid", "-novid", "-novid"},
			{"all four", "-tickrate 128 -threads 8 -high -novid", "-novid"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				profile, err := ResolveProfile(ResolveOptions{
					LaunchOptions:   tc.launch,
					IncludeGameCFG:  false,
					IncludeDefaults: true,
				})
				if err != nil {
					t.Fatalf("ResolveProfile: %v", err)
				}
				report := DiagnoseProfile(profile, DoctorOptions{})
				f := findDoctorFindingByPrefix(report, "deprecated_launch_flags")
				if f == nil || f.Severity != DoctorSeveritySuggestion || f.ActionKind != DoctorActionLaunchOptions {
					t.Fatalf("expected deprecated_launch_flags suggestion for %q, got %+v", tc.launch, report.Findings)
				}
				if !strings.Contains(f.Detail, tc.expect) && !strings.Contains(f.Title, tc.expect) {
					t.Fatalf("expected finding to mention %q, got title=%q detail=%q", tc.expect, f.Title, f.Detail)
				}
				if report.WarningCount != 0 || report.SuggestionCount != 1 || report.Healthy {
					t.Fatalf("unexpected counts for %q: %+v", tc.launch, report)
				}
			})
		}
	})

	t.Run("removed CS:GO convars in autoexec, +exec, and .vcfg", func(t *testing.T) {
		tempDir := testutil.TempDir(t)
		cfgDir := filepath.Join(tempDir, "game", "csgo", "cfg")
		localDir := filepath.Join(tempDir, "userdata", "1", "730", "local", "cfg")
		if err := os.MkdirAll(cfgDir, 0755); err != nil {
			t.Fatalf("mkdir cfgDir: %v", err)
		}
		if err := os.MkdirAll(localDir, 0755); err != nil {
			t.Fatalf("mkdir localDir: %v", err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "autoexec.cfg"), []byte("net_graph 1\ncl_righthand 0\n"), 0644); err != nil {
			t.Fatalf("write autoexec: %v", err)
		}
		if err := os.WriteFile(filepath.Join(cfgDir, "legacy.cfg"), []byte("cl_interp 0.015625\n"), 0644); err != nil {
			t.Fatalf("write legacy.cfg: %v", err)
		}
		if err := os.WriteFile(filepath.Join(localDir, UserConvarsFileName), []byte(`"config" { "convars" { "cl_updaterate" "128" "cl_cmdrate" "128" } }`), 0644); err != nil {
			t.Fatalf("write user vcfg: %v", err)
		}

		profile, err := ResolveProfile(ResolveOptions{
			LocalCFGDir:     localDir,
			GameCFGDir:      cfgDir,
			LaunchOptions:   "+exec autoexec.cfg +exec legacy.cfg",
			IncludeGameCFG:  true,
			IncludeDefaults: true,
		})
		if err != nil {
			t.Fatalf("ResolveProfile: %v", err)
		}

		report := DiagnoseProfile(profile, DoctorOptions{GameCFGDir: cfgDir})
		f := findDoctorFindingByPrefix(report, "removed_csgo_convars")
		if f == nil || f.Severity != DoctorSeveritySuggestion || f.ActionKind != DoctorActionOpenCFG || f.ActionTarget != "autoexec.cfg" {
			t.Fatalf("expected removed_csgo_convars suggestion pointing to autoexec.cfg, got %+v", f)
		}
		for _, cvar := range []string{"net_graph", "cl_righthand", "cl_interp", "cl_updaterate", "cl_cmdrate"} {
			if !strings.Contains(f.Detail, cvar) {
				t.Fatalf("expected detail to mention %q, got %q", cvar, f.Detail)
			}
		}
	})

	t.Run("hardware-bound sound_device_override GUID", func(t *testing.T) {
		tempDir := testutil.TempDir(t)
		localDir := filepath.Join(tempDir, "userdata", "1", "730", "local", "cfg")
		if err := os.MkdirAll(localDir, 0755); err != nil {
			t.Fatalf("mkdir localDir: %v", err)
		}
		vcfgData := `"config" { "convars" { "sound_device_override" "{0.0.0.00000000}.{12345678-abcd-1234-efab-1234567890ab}" } }`
		if err := os.WriteFile(filepath.Join(localDir, MachineConvarsFileName), []byte(vcfgData), 0644); err != nil {
			t.Fatalf("write machine vcfg: %v", err)
		}

		profile, err := ResolveProfile(ResolveOptions{
			LocalCFGDir:     localDir,
			IncludeGameCFG:  false,
			IncludeDefaults: true,
		})
		if err != nil {
			t.Fatalf("ResolveProfile: %v", err)
		}

		report := DiagnoseProfile(profile, DoctorOptions{})
		f := findDoctorFindingByPrefix(report, "hardware_sound_device_override")
		if f == nil || f.Severity != DoctorSeveritySuggestion || f.ActionKind != DoctorActionNone {
			t.Fatalf("expected hardware_sound_device_override suggestion with no write action, got %+v", f)
		}
		if !strings.Contains(f.Detail, "12345678-abcd-1234-efab-1234567890ab") {
			t.Fatalf("expected detail to show bound GUID, got %q", f.Detail)
		}
	})
}

func TestDiagnoseProfile_ZeroFileMutationAndWarningsSortedFirst(t *testing.T) {
	tempDir := testutil.TempDir(t)
	cfgDir := filepath.Join(tempDir, "game", "csgo", "cfg")
	localDir := filepath.Join(tempDir, "userdata", "1", "730", "local", "cfg")
	if err := os.MkdirAll(cfgDir, 0755); err != nil {
		t.Fatalf("mkdir cfgDir: %v", err)
	}
	if err := os.MkdirAll(localDir, 0755); err != nil {
		t.Fatalf("mkdir localDir: %v", err)
	}

	autoexecPath := filepath.Join(cfgDir, "autoexec.cfg")
	doubleExtPath := filepath.Join(cfgDir, "bad.cfg.txt")
	vcfgPath := filepath.Join(localDir, MachineConvarsFileName)

	autoexecBytes := append([]byte{0xEF, 0xBB, 0xBF}, []byte("net_graph 1\n")...)
	doubleExtBytes := []byte("sensitivity 1\n")
	vcfgBytes := []byte(`"config" { "convars" { "sound_device_override" "{GUID-ABC}" } }`)

	if err := os.WriteFile(autoexecPath, autoexecBytes, 0644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}
	if err := os.WriteFile(doubleExtPath, doubleExtBytes, 0644); err != nil {
		t.Fatalf("write bad.cfg.txt: %v", err)
	}
	if err := os.WriteFile(vcfgPath, vcfgBytes, 0644); err != nil {
		t.Fatalf("write machine vcfg: %v", err)
	}

	profile, err := ResolveProfile(ResolveOptions{
		LocalCFGDir:     localDir,
		GameCFGDir:      cfgDir,
		LaunchOptions:   "-high",
		IncludeGameCFG:  true,
		IncludeDefaults: true,
	})
	if err != nil {
		t.Fatalf("ResolveProfile: %v", err)
	}

	report := DiagnoseProfile(profile, DoctorOptions{
		GameCFGDir: cfgDir,
		CS2Running: true,
	})

	if report.WarningCount == 0 || report.SuggestionCount == 0 {
		t.Fatalf("expected both warnings and suggestions, got %+v", report)
	}
	// Warnings must appear before suggestions
	seenSuggestion := false
	for _, f := range report.Findings {
		if f.Severity == DoctorSeveritySuggestion {
			seenSuggestion = true
		} else if f.Severity == DoctorSeverityWarning && seenSuggestion {
			t.Fatalf("warning appeared after suggestion: %+v", report.Findings)
		}
	}

	// Strictly read-only: files untouched
	for p, want := range map[string][]byte{
		autoexecPath:  autoexecBytes,
		doubleExtPath: doubleExtBytes,
		vcfgPath:      vcfgBytes,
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
