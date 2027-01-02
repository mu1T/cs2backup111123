package video

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
)

// Display mode compatibility check statuses.
const (
	DisplayCompatOK      = "ok"
	DisplayCompatWarning = "warning"
	DisplayCompatSkipped = "skipped"
)

var (
	displayModesProviderMu sync.RWMutex
	displayModesProvider   = GetDisplayModes
)

// SetDisplayModesProviderForTesting overrides GetDisplayModes for isolated unit tests.
func SetDisplayModesProviderForTesting(fn func() ([]DisplayMode, error)) func() {
	displayModesProviderMu.Lock()
	orig := displayModesProvider
	if fn == nil {
		displayModesProvider = GetDisplayModes
	} else {
		displayModesProvider = fn
	}
	displayModesProviderMu.Unlock()
	return func() {
		displayModesProviderMu.Lock()
		displayModesProvider = orig
		displayModesProviderMu.Unlock()
	}
}

func currentDisplayModes() ([]DisplayMode, error) {
	displayModesProviderMu.RLock()
	fn := displayModesProvider
	displayModesProviderMu.RUnlock()
	return fn()
}

// DisplayModeCompatibility reports whether cs2_video.txt resolution and refresh rate
// are supported by the active monitor modes.
type DisplayModeCompatibility struct {
	Status              string `json:"status"`
	ConfiguredWidth     int    `json:"configured_width"`
	ConfiguredHeight    int    `json:"configured_height"`
	ConfiguredRefresh   int    `json:"configured_refresh"`
	ResolutionSupported bool   `json:"resolution_supported"`
	RefreshSupported    bool   `json:"refresh_supported"`
	MaxSupportedRefresh int    `json:"max_supported_refresh"`
	Summary             string `json:"summary"`
	Detail              string `json:"detail"`
}

func parsePositiveInt(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

func parseConfiguredRefresh(settings map[string]string) int {
	num := parsePositiveInt(settings["setting.refreshrate_numerator"])
	den := parsePositiveInt(settings["setting.refreshrate_denominator"])
	if num > 0 && den > 0 {
		return int(math.Round(float64(num) / float64(den)))
	}
	return parsePositiveInt(settings["setting.refreshrate"])
}

func refreshRateMatches(configured, modeRefresh int) bool {
	if configured <= 0 {
		return true
	}
	diff := configured - modeRefresh
	if diff < 0 {
		diff = -diff
	}
	// Tolerate 1 Hz rounding differences (e.g. 59.94Hz reported as 59 vs 60, 119.88Hz as 119 vs 120).
	return diff <= 1
}

// CheckDisplayModeCompatibility cross-checks parsed cs2_video.txt settings against monitor DisplayModes.
func CheckDisplayModeCompatibility(settings map[string]string, modes []DisplayMode) *DisplayModeCompatibility {
	width := parsePositiveInt(settings["setting.defaultres"])
	height := parsePositiveInt(settings["setting.defaultresheight"])
	refresh := parseConfiguredRefresh(settings)

	out := &DisplayModeCompatibility{
		Status:            DisplayCompatSkipped,
		ConfiguredWidth:   width,
		ConfiguredHeight:  height,
		ConfiguredRefresh: refresh,
	}

	if width == 0 || height == 0 {
		out.Summary = "cs2_video.txt 中未配置有效分辨率，跳过显示模式检查"
		return out
	}
	if len(modes) == 0 {
		out.Summary = "未能读取当前显示器支持的显示模式，跳过兼容性检查"
		return out
	}

	maxRefresh := 0
	for _, m := range modes {
		if m.Width == width && m.Height == height {
			out.ResolutionSupported = true
			if m.RefreshRate > maxRefresh {
				maxRefresh = m.RefreshRate
			}
			if refreshRateMatches(refresh, m.RefreshRate) {
				out.RefreshSupported = true
			}
		}
	}
	out.MaxSupportedRefresh = maxRefresh

	if !out.ResolutionSupported {
		out.Status = DisplayCompatWarning
		if refresh > 0 {
			out.Summary = fmt.Sprintf("分辨率 %dx%d @ %dHz 不在当前显示器支持列表中", width, height, refresh)
		} else {
			out.Summary = fmt.Sprintf("分辨率 %dx%d 不在当前显示器支持列表中", width, height)
		}
		out.Detail = fmt.Sprintf("cs2_video.txt 配置的分辨率 %dx%d 未出现在当前显示器枚举模式中，进游戏可能导致黑屏、花屏或超出显示范围。", width, height)
		return out
	}

	if refresh > 0 && !out.RefreshSupported {
		out.Status = DisplayCompatWarning
		out.Summary = fmt.Sprintf("当前显示器在 %dx%d 下不支持 %dHz（最高 %dHz）", width, height, refresh, maxRefresh)
		out.Detail = fmt.Sprintf("cs2_video.txt 配置了 %dx%d @ %dHz，但当前显示器在该分辨率下最高仅支持 %dHz，可能导致黑屏或无信号。", width, height, refresh, maxRefresh)
		return out
	}

	out.Status = DisplayCompatOK
	if refresh > 0 {
		out.Summary = fmt.Sprintf("显示模式 %dx%d @ %dHz 受当前显示器支持", width, height, refresh)
	} else {
		out.Summary = fmt.Sprintf("分辨率 %dx%d 受当前显示器支持（刷新率自动）", width, height)
	}
	return out
}

// CheckAccountVideoCompatibility loads an account's cs2_video.txt and checks it against real monitor modes
// (or the test provider registered via SetDisplayModesProviderForTesting).
func CheckAccountVideoCompatibility(steamPath, accountID string) (*DisplayModeCompatibility, error) {
	if strings.TrimSpace(steamPath) == "" || strings.TrimSpace(accountID) == "" {
		return &DisplayModeCompatibility{
			Status:  DisplayCompatSkipped,
			Summary: "未配置 Steam 路径或账号 ID，跳过显示模式检查",
		}, nil
	}

	cfgPath := GetAccountVideoPath(steamPath, accountID)
	cf, err := LoadConfigFile(cfgPath)
	if err != nil {
		return &DisplayModeCompatibility{
			Status:  DisplayCompatSkipped,
			Summary: "未找到该账号的 cs2_video.txt，跳过显示模式检查",
		}, nil
	}

	modes, err := currentDisplayModes()
	if err != nil || len(modes) == 0 {
		return &DisplayModeCompatibility{
			Status:            DisplayCompatSkipped,
			ConfiguredWidth:   parsePositiveInt(cf.Settings["setting.defaultres"]),
			ConfiguredHeight:  parsePositiveInt(cf.Settings["setting.defaultresheight"]),
			ConfiguredRefresh: parseConfiguredRefresh(cf.Settings),
			Summary:           "无法枚举当前显示器支持的显示模式，跳过兼容性检查",
		}, nil
	}

	return CheckDisplayModeCompatibility(cf.Settings, modes), nil
}
