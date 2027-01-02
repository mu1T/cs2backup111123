package app

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/steam"
	"cs2backup/internal/vcfg"
	"cs2backup/internal/video"
)

func findCheckByID(report *vcfg.DoctorReport, id string) *vcfg.DoctorCheckItem {
	if report == nil {
		return nil
	}
	for i := range report.Checks {
		if report.Checks[i].ID == id {
			return &report.Checks[i]
		}
	}
	return nil
}

func TestBuildMouseSettingsDoctorCheck(t *testing.T) {
	t.Run("optimal settings pass", func(t *testing.T) {
		item, finding := buildMouseSettingsDoctorCheck(evaluateMouseSettings("0", "0", "0", "10"), nil)
		if item.Status != vcfg.DoctorStatusPass || item.Category != vcfg.DoctorCategoryEnvironment || finding != nil {
			t.Fatalf("expected pass with no finding, got item=%+v finding=%+v", item, finding)
		}
	})

	t.Run("MouseSpeed 0 disables EPP even with non-zero thresholds 6/10", func(t *testing.T) {
		ms := evaluateMouseSettings("0", "6", "10", "10")
		if ms.EnhancePointerPrecision {
			t.Fatalf("expected EnhancePointerPrecision=false when MouseSpeed==0, got %+v", ms)
		}
		item, finding := buildMouseSettingsDoctorCheck(ms, nil)
		if item.Status != vcfg.DoctorStatusPass || finding != nil {
			t.Fatalf("expected pass with no finding for MouseSpeed=0 t1=6 t2=10 sens=10, got item=%+v finding=%+v", item, finding)
		}

		// With non-standard sensitivity, only sensitivity should warn — never EPP.
		msSens := evaluateMouseSettings("0", "6", "10", "12")
		if msSens.EnhancePointerPrecision {
			t.Fatalf("expected EnhancePointerPrecision=false when MouseSpeed==0, got %+v", msSens)
		}
		item2, finding2 := buildMouseSettingsDoctorCheck(msSens, nil)
		if item2.Status != vcfg.DoctorSeveritySuggestion || finding2 == nil {
			t.Fatalf("expected sensitivity suggestion only, got item=%+v finding=%+v", item2, finding2)
		}
		if strings.Contains(item2.Summary, "提高指针精确度") {
			t.Fatalf("must not emit false-positive EPP advice when MouseSpeed==0: %q", item2.Summary)
		}

		// Even if a caller passes stale EnhancePointerPrecision=true alongside MouseSpeed="0", Win32 semantics win.
		item3, finding3 := buildMouseSettingsDoctorCheck(&MouseSettings{
			Supported:               true,
			MouseSpeed:              "0",
			MouseThreshold1:         "6",
			MouseThreshold2:         "10",
			MouseSensitivity:        "10",
			EnhancePointerPrecision: true,
		}, nil)
		if item3.Status != vcfg.DoctorStatusPass || finding3 != nil {
			t.Fatalf("expected MouseSpeed=0 to override stale EPP flag, got item=%+v finding=%+v", item3, finding3)
		}
	})

	t.Run("enhance pointer precision enabled emits suggestion", func(t *testing.T) {
		item, finding := buildMouseSettingsDoctorCheck(evaluateMouseSettings("1", "6", "10", "10"), nil)
		if item.Status != vcfg.DoctorSeveritySuggestion || finding == nil {
			t.Fatalf("expected suggestion finding for EPP on, got item=%+v finding=%+v", item, finding)
		}
		if !strings.Contains(item.Summary, "提高指针精确度") {
			t.Fatalf("expected Chinese EPP advice, got %q", item.Summary)
		}
	})

	t.Run("non-6/11 sensitivity emits suggestion", func(t *testing.T) {
		item, finding := buildMouseSettingsDoctorCheck(evaluateMouseSettings("0", "0", "0", "12"), nil)
		if item.Status != vcfg.DoctorSeveritySuggestion || finding == nil {
			t.Fatalf("expected suggestion finding for sensitivity 12, got item=%+v finding=%+v", item, finding)
		}
		if !strings.Contains(item.Summary, "6/11") {
			t.Fatalf("expected 6/11 guidance, got %q", item.Summary)
		}
	})

	t.Run("unsupported or error returns info without finding", func(t *testing.T) {
		item, finding := buildMouseSettingsDoctorCheck(&MouseSettings{Supported: false}, nil)
		if item.Status != vcfg.DoctorStatusInfo || finding != nil {
			t.Fatalf("expected info for unsupported, got %+v / %+v", item, finding)
		}
		item2, finding2 := buildMouseSettingsDoctorCheck(nil, errors.New("access denied"))
		if item2.Status != vcfg.DoctorStatusInfo || finding2 != nil {
			t.Fatalf("expected info for error, got %+v / %+v", item2, finding2)
		}
	})
}

func TestAppService_DiagnoseAccountConfig_DisplayAndMouseEnvChecks(t *testing.T) {
	const accountID = "123456789"
	svc, steamDir, cs2CfgDir, userCfgDir := setupInspectorAppService(t, accountID)

	restoreCS2 := steam.SetCS2RunningCheckerForTesting(func() (bool, error) {
		return false, nil
	})
	defer restoreCS2()

	if err := os.WriteFile(filepath.Join(cs2CfgDir, "autoexec.cfg"), []byte("sensitivity 1.5\n"), 0o644); err != nil {
		t.Fatalf("write autoexec: %v", err)
	}
	writeAccountLaunchOptionsVDF(t, steamDir, accountID, "-freq 240 +exec autoexec.cfg")

	videoPath := filepath.Join(userCfgDir, "cs2_video.txt")
	if err := video.SaveConfigFile(videoPath, map[string]string{
		"setting.defaultres":              "2560",
		"setting.defaultresheight":        "1440",
		"setting.refreshrate_numerator":   "240",
		"setting.refreshrate_denominator": "1",
	}, false); err != nil {
		t.Fatalf("save cs2_video.txt: %v", err)
	}

	restoreModes := video.SetDisplayModesProviderForTesting(func() ([]video.DisplayMode, error) {
		return []video.DisplayMode{{Width: 1920, Height: 1080, RefreshRate: 144}}, nil
	})
	defer restoreModes()

	restoreMouse := SetMouseSettingsProviderForTesting(func() (*MouseSettings, error) {
		return evaluateMouseSettings("1", "6", "10", "8"), nil
	})
	defer restoreMouse()

	report, err := svc.DiagnoseAccountConfig(accountID)
	if err != nil {
		t.Fatalf("DiagnoseAccountConfig: %v", err)
	}
	if report.Healthy || report.WarningCount != 1 || report.SuggestionCount != 1 {
		t.Fatalf("expected 1 warning (display) + 1 suggestion (mouse), got %+v", report)
	}
	dc := findCheckByID(report, "display_mode_compat")
	if dc == nil || dc.Status != vcfg.DoctorSeverityWarning || dc.Category != vcfg.DoctorCategoryEnvironment {
		t.Fatalf("unexpected display_mode_compat check: %+v", dc)
	}
	mc := findCheckByID(report, "windows_mouse_settings")
	if mc == nil || mc.Status != vcfg.DoctorSeveritySuggestion || mc.Category != vcfg.DoctorCategoryEnvironment {
		t.Fatalf("unexpected windows_mouse_settings check: %+v", mc)
	}
}
