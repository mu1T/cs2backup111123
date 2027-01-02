package video

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"cs2backup/internal/testutil"
)

func TestCheckDisplayModeCompatibility(t *testing.T) {
	modes := []DisplayMode{
		{Width: 1920, Height: 1080, RefreshRate: 240},
		{Width: 1920, Height: 1080, RefreshRate: 144},
		{Width: 1920, Height: 1080, RefreshRate: 59},
		{Width: 1280, Height: 960, RefreshRate: 144},
	}

	t.Run("exact supported mode via numerator/denominator", func(t *testing.T) {
		res := CheckDisplayModeCompatibility(map[string]string{
			"setting.defaultres":              "1280",
			"setting.defaultresheight":        "960",
			"setting.refreshrate_numerator":   "144",
			"setting.refreshrate_denominator": "1",
		}, modes)
		if res.Status != DisplayCompatOK || !res.ResolutionSupported || !res.RefreshSupported {
			t.Fatalf("expected ok, got %+v", res)
		}
	})

	t.Run("tolerates 1Hz NTSC rounding (60 vs 59)", func(t *testing.T) {
		res := CheckDisplayModeCompatibility(map[string]string{
			"setting.defaultres":              "1920",
			"setting.defaultresheight":        "1080",
			"setting.refreshrate_numerator":   "60000",
			"setting.refreshrate_denominator": "1001",
		}, modes)
		if res.Status != DisplayCompatOK {
			t.Fatalf("expected ok with 1Hz tolerance, got %+v", res)
		}
	})

	t.Run("unsupported resolution emits warning", func(t *testing.T) {
		res := CheckDisplayModeCompatibility(map[string]string{
			"setting.defaultres":       "2560",
			"setting.defaultresheight": "1440",
			"setting.refreshrate":      "144",
		}, modes)
		if res.Status != DisplayCompatWarning || res.ResolutionSupported {
			t.Fatalf("expected warning for unsupported resolution, got %+v", res)
		}
		if !strings.Contains(res.Detail, "黑屏") {
			t.Fatalf("expected Chinese black-screen guidance, got %q", res.Detail)
		}
	})

	t.Run("unsupported refresh rate emits warning with max Hz", func(t *testing.T) {
		res := CheckDisplayModeCompatibility(map[string]string{
			"setting.defaultres":              "1280",
			"setting.defaultresheight":        "960",
			"setting.refreshrate_numerator":   "240",
			"setting.refreshrate_denominator": "1",
		}, modes)
		if res.Status != DisplayCompatWarning || !res.ResolutionSupported || res.RefreshSupported || res.MaxSupportedRefresh != 144 {
			t.Fatalf("expected refresh warning with max=144, got %+v", res)
		}
	})

	t.Run("missing resolution or empty modes skips cleanly", func(t *testing.T) {
		if r := CheckDisplayModeCompatibility(map[string]string{}, modes); r.Status != DisplayCompatSkipped {
			t.Fatalf("expected skipped when resolution missing, got %+v", r)
		}
		if r := CheckDisplayModeCompatibility(map[string]string{
			"setting.defaultres":       "1920",
			"setting.defaultresheight": "1080",
		}, nil); r.Status != DisplayCompatSkipped {
			t.Fatalf("expected skipped when modes empty, got %+v", r)
		}
	})
}

func TestCheckAccountVideoCompatibility_InjectableProvider(t *testing.T) {
	steamDir := testutil.TempDir(t)
	accountID := "987654"
	videoPath := GetAccountVideoPath(steamDir, accountID)
	if err := os.MkdirAll(filepath.Dir(videoPath), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := SaveConfigFile(videoPath, map[string]string{
		"setting.defaultres":              "1920",
		"setting.defaultresheight":        "1080",
		"setting.refreshrate_numerator":   "360",
		"setting.refreshrate_denominator": "1",
	}, false); err != nil {
		t.Fatalf("SaveConfigFile: %v", err)
	}

	restore := SetDisplayModesProviderForTesting(func() ([]DisplayMode, error) {
		return []DisplayMode{{Width: 1920, Height: 1080, RefreshRate: 144}}, nil
	})
	defer restore()

	res, err := CheckAccountVideoCompatibility(steamDir, accountID)
	if err != nil {
		t.Fatalf("CheckAccountVideoCompatibility: %v", err)
	}
	if res.Status != DisplayCompatWarning || res.MaxSupportedRefresh != 144 {
		t.Fatalf("expected warning max=144, got %+v", res)
	}
}
