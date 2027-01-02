package app

import (
	"fmt"
	"strings"
	"sync"

	"cs2backup/internal/vcfg"
)

// MouseSettings holds read-only Windows pointer settings from HKCU\Control Panel\Mouse.
type MouseSettings struct {
	Supported               bool   `json:"supported"`
	MouseSpeed              string `json:"mouse_speed"`
	MouseThreshold1         string `json:"mouse_threshold1"`
	MouseThreshold2         string `json:"mouse_threshold2"`
	MouseSensitivity        string `json:"mouse_sensitivity"`
	EnhancePointerPrecision bool   `json:"enhance_pointer_precision"`
	IsDefaultSensitivity    bool   `json:"is_default_sensitivity"`
}

var (
	mouseProviderMu sync.RWMutex
	mouseProvider   = readMouseSettingsOS
)

// SetMouseSettingsProviderForTesting overrides Windows mouse registry reads for isolated unit tests.
func SetMouseSettingsProviderForTesting(fn func() (*MouseSettings, error)) func() {
	mouseProviderMu.Lock()
	orig := mouseProvider
	if fn == nil {
		mouseProvider = readMouseSettingsOS
	} else {
		mouseProvider = fn
	}
	mouseProviderMu.Unlock()
	return func() {
		mouseProviderMu.Lock()
		mouseProvider = orig
		mouseProviderMu.Unlock()
	}
}

func currentMouseSettings() (*MouseSettings, error) {
	mouseProviderMu.RLock()
	fn := mouseProvider
	mouseProviderMu.RUnlock()
	return fn()
}

// isEnhancePointerPrecisionEnabled evaluates Windows Enhance Pointer Precision (EPP)
// according to Win32 SPI_SETMOUSE semantics: MouseSpeed == "0" disables pointer acceleration
// regardless of MouseThreshold1/MouseThreshold2 values.
func isEnhancePointerPrecisionEnabled(speed, t1, t2 string) bool {
	sSpeed := strings.TrimSpace(speed)
	if sSpeed == "0" {
		return false
	}
	if sSpeed != "" {
		return true
	}
	sT1 := strings.TrimSpace(t1)
	sT2 := strings.TrimSpace(t2)
	return (sT1 != "" && sT1 != "0") || (sT2 != "" && sT2 != "0")
}

func evaluateMouseSettings(speed, t1, t2, sens string) *MouseSettings {
	sSpeed := strings.TrimSpace(speed)
	sT1 := strings.TrimSpace(t1)
	sT2 := strings.TrimSpace(t2)
	sSens := strings.TrimSpace(sens)

	eppOn := isEnhancePointerPrecisionEnabled(sSpeed, sT1, sT2)

	return &MouseSettings{
		Supported:               true,
		MouseSpeed:              sSpeed,
		MouseThreshold1:         sT1,
		MouseThreshold2:         sT2,
		MouseSensitivity:        sSens,
		EnhancePointerPrecision: eppOn,
		IsDefaultSensitivity:    sSens == "10",
	}
}

func buildMouseSettingsDoctorCheck(ms *MouseSettings, readErr error) (vcfg.DoctorCheckItem, *vcfg.DoctorFinding) {
	item := vcfg.DoctorCheckItem{
		ID:           "windows_mouse_settings",
		Category:     vcfg.DoctorCategoryEnvironment,
		Name:         "Windows 鼠标设置",
		ActionKind:   vcfg.DoctorActionNone,
		ActionTarget: "",
	}

	if readErr != nil || ms == nil || !ms.Supported {
		item.Status = vcfg.DoctorStatusInfo
		if readErr != nil {
			item.Summary = "无法读取 Windows 鼠标设置，跳过指针精确度与速度检查"
		} else {
			item.Summary = "当前平台不支持读取 Windows 鼠标设置"
		}
		item.Evidence = []string{}
		return item, nil
	}

	sSpeed := strings.TrimSpace(ms.MouseSpeed)
	var eppOn bool
	if sSpeed == "0" {
		eppOn = false
	} else {
		eppOn = ms.EnhancePointerPrecision || isEnhancePointerPrecisionEnabled(ms.MouseSpeed, ms.MouseThreshold1, ms.MouseThreshold2)
	}
	sens := strings.TrimSpace(ms.MouseSensitivity)
	sensOK := sens == "10"

	if !eppOn && sensOK {
		item.Status = vcfg.DoctorStatusPass
		item.Summary = "已关闭「提高指针精确度」，指针速度为标准 6/11（10）"
		item.Evidence = []string{"EPP: 关闭", "指针速度: 6/11 (10)"}
		return item, nil
	}

	var evidence []string
	var details []string
	if eppOn {
		evidence = append(evidence, "EPP: 已开启")
		details = append(details, "已开启「提高指针精确度」（鼠标加速），可能影响压枪与拉枪肌肉记忆，建议在「控制面板 → 鼠标 → 指针选项」中取消勾选")
	} else {
		evidence = append(evidence, "EPP: 关闭")
	}
	if !sensOK {
		label := sens
		if label == "" {
			label = "未知"
		}
		evidence = append(evidence, fmt.Sprintf("指针速度: %s（建议 10 / 6/11）", label))
		details = append(details, fmt.Sprintf("当前指针速度为 %s（非标准 6/11 = 10），建议调回中间档 6/11 以避免像素跳帧", label))
	} else {
		evidence = append(evidence, "指针速度: 6/11 (10)")
	}

	item.Status = vcfg.DoctorSeveritySuggestion
	item.Summary = strings.Join(details, "；")
	item.Evidence = evidence

	finding := &vcfg.DoctorFinding{
		ID:           "windows_mouse_settings",
		Severity:     vcfg.DoctorSeveritySuggestion,
		Category:     vcfg.DoctorCategoryEnvironment,
		Title:        "Windows 鼠标设置可优化",
		Detail:       strings.Join(details, "；") + "。",
		Evidence:     evidence,
		ActionKind:   vcfg.DoctorActionNone,
		ActionTarget: "",
	}
	return item, finding
}
