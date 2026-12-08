// Package viewmodel 实现 CS2 持枪视角（Viewmodel）领域模型与三层配置聚合读取。
package viewmodel

import "math"

// 实机验证的 CS2 Viewmodel 参数合法范围。
//
// viewmodel_offset_x 在 CS2 实机负向钳位为 -2.0（详见 spec.md 与标定结论）。
const (
	FOVMin = 54.0
	FOVMax = 68.0

	OffsetXMin = -2.0
	OffsetXMax = 2.5

	OffsetYMin = -2.0
	OffsetYMax = 2.0

	OffsetZMin = -2.0
	OffsetZMax = 2.0

	PresetPosCustom  = 0
	PresetPosDesktop = 1
	PresetPosCouch   = 2
	PresetPosClassic = 3

	PresetPosMin = PresetPosCustom
	PresetPosMax = PresetPosClassic
)

// 持枪视角核心 ConVar 规范键名。
const (
	KeyFOV        = "viewmodel_fov"
	KeyOffsetX    = "viewmodel_offset_x"
	KeyOffsetY    = "viewmodel_offset_y"
	KeyOffsetZ    = "viewmodel_offset_z"
	KeyPresetPos  = "viewmodel_presetpos"
	KeyLeftHanded = "cl_prefer_lefthanded"
)

// Viewmodel 表示 CS2 持枪视角的 6 个核心参数。
type Viewmodel struct {
	FOV        float64 `json:"fov"`
	OffsetX    float64 `json:"offset_x"`
	OffsetY    float64 `json:"offset_y"`
	OffsetZ    float64 `json:"offset_z"`
	PresetPos  int     `json:"presetpos"`
	LeftHanded bool    `json:"left_handed"`
}

// Default 返回 CS2 默认持枪视角参数（Classic 预设，右手持枪）。
func Default() Viewmodel {
	return Viewmodel{
		FOV:        68,
		OffsetX:    2.5,
		OffsetY:    0,
		OffsetZ:    -1.5,
		PresetPos:  PresetPosClassic,
		LeftHanded: false,
	}
}

// OfficialPreset 返回 CS2 官方三档预设（1=Desktop, 2=Couch, 3=Classic）对应的视野与三轴偏移。
//
// LeftHanded 不受 viewmodel_presetpos 影响，调用方应保留原有左右手设置。
func OfficialPreset(presetPos int) (Viewmodel, bool) {
	switch presetPos {
	case PresetPosDesktop:
		return Viewmodel{
			FOV:       60,
			OffsetX:   1,
			OffsetY:   1,
			OffsetZ:   -1.5,
			PresetPos: PresetPosDesktop,
		}, true
	case PresetPosCouch:
		return Viewmodel{
			FOV:       54,
			OffsetX:   0,
			OffsetY:   0,
			OffsetZ:   -2,
			PresetPos: PresetPosCouch,
		}, true
	case PresetPosClassic:
		return Viewmodel{
			FOV:       68,
			OffsetX:   2.5,
			OffsetY:   0,
			OffsetZ:   -1.5,
			PresetPos: PresetPosClassic,
		}, true
	default:
		return Viewmodel{}, false
	}
}

// Normalize 就地将全部参数钳位至 CS2 实机合法范围，并将浮点字段规范为保留 2 位小数。
func (v *Viewmodel) Normalize() {
	def := Default()
	v.FOV = clampFloat2(v.FOV, FOVMin, FOVMax, def.FOV)
	v.OffsetX = clampFloat2(v.OffsetX, OffsetXMin, OffsetXMax, def.OffsetX)
	v.OffsetY = clampFloat2(v.OffsetY, OffsetYMin, OffsetYMax, def.OffsetY)
	v.OffsetZ = clampFloat2(v.OffsetZ, OffsetZMin, OffsetZMax, def.OffsetZ)
	v.PresetPos = clampInt(v.PresetPos, PresetPosMin, PresetPosMax)
}

// Clamp 返回经过 Normalize 处理的副本，不修改原值。
func (v Viewmodel) Clamp() Viewmodel {
	v.Normalize()
	return v
}

func clampFloat2(val, lo, hi, fallback float64) float64 {
	if math.IsNaN(val) {
		val = fallback
	}
	if val < lo {
		val = lo
	} else if val > hi {
		val = hi
	}
	rounded := math.Round(val*100) / 100
	if rounded == 0 {
		return 0 // 消除 -0.0
	}
	return rounded
}

func clampInt(val, lo, hi int) int {
	if val < lo {
		return lo
	}
	if val > hi {
		return hi
	}
	return val
}
