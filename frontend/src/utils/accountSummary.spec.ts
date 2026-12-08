import { describe, it, expect } from 'vitest'
import {
  emptyAccountSummary,
  describeCrosshairToggle,
  formatViewmodelSummary,
  describeViewmodelSource,
} from './accountSummary'

/**
 * 准星显示开关在 autoexec.cfg 里有三态，卡片上的徽标文案全靠这一个函数。
 * 三态里「没写」和「写了 0」在界面上必须能区分开——前者是跟随游戏内设置，
 * 后者是明确关掉了。
 */
describe('describeCrosshairToggle', () => {
  it('文件里没写这个键时是「跟随游戏内设置」', () => {
    expect(describeCrosshairToggle('')).toEqual({ label: '跟随游戏内设置', off: false })
    expect(describeCrosshairToggle('   ')).toEqual({ label: '跟随游戏内设置', off: false })
  })

  it('0 与 false 都算关闭，且大小写无关', () => {
    for (const raw of ['0', 'false', 'FALSE', ' False ']) {
      expect(describeCrosshairToggle(raw), raw).toEqual({ label: '已关闭', off: true })
    }
  })

  it('1 与 true 算开启', () => {
    for (const raw of ['1', 'true', 'TRUE']) {
      expect(describeCrosshairToggle(raw), raw).toEqual({ label: '已开启', off: false })
    }
  })

  it('无法识别的值按开启处理，而不是当成关闭', () => {
    expect(describeCrosshairToggle('2')).toEqual({ label: '已开启', off: false })
  })
})

describe('emptyAccountSummary', () => {
  it('返回两份空摘要，字段齐全且可安全读取', () => {
    const s = emptyAccountSummary()
    expect(s.video.resolutionText).toBe('')
    expect(s.video.defaultPresetName).toBeNull()
    expect(s.video.loading).toBe(false)
    expect(s.crosshair.text).toBe('')
    expect(s.crosshair.toggleOff).toBe(false)
  })

  it('每次返回新对象，避免多处共享同一份引用', () => {
    const a = emptyAccountSummary()
    const b = emptyAccountSummary()
    a.video.readOnly = true
    a.viewmodel.fromAutoexec = true
    expect(b.video.readOnly).toBe(false)
    expect(b.viewmodel.fromAutoexec).toBe(false)
  })
})

describe('formatViewmodelSummary & describeViewmodelSource', () => {
  it('格式化持枪视角核心参数与左右手', () => {
    expect(
      formatViewmodelSummary({
        fov: 68,
        offset_x: 2.5,
        offset_y: 0,
        offset_z: -1.5,
        presetpos: 3,
        left_handed: false,
      }),
    ).toBe('FOV 68 · X 2.5 Y 0 Z -1.5 · 右手')

    expect(
      formatViewmodelSummary({
        fov: 60,
        offset_x: -2,
        offset_y: 1.5,
        offset_z: -0.5,
        presetpos: 0,
        left_handed: true,
      }),
    ).toBe('FOV 60 · X -2 Y 1.5 Z -0.5 · 左手')

    expect(formatViewmodelSummary(null)).toBe('')
  })

  it('按优先级区分 autoexec、本地配置与引擎默认来源', () => {
    expect(describeViewmodelSource(null)).toEqual({ label: '', fromAutoexec: false })
    expect(
      describeViewmodelSource({
        from_autoexec: true,
        sources: { viewmodel_fov: 'autoexec' },
      }),
    ).toEqual({ label: '来自 autoexec.cfg', fromAutoexec: true })
    expect(
      describeViewmodelSource({
        from_autoexec: false,
        sources: { viewmodel_fov: 'user_convars', viewmodel_presetpos: 'machine_convars' },
      }),
    ).toEqual({ label: '来自本地配置', fromAutoexec: false })
    expect(
      describeViewmodelSource({
        from_autoexec: false,
        sources: { viewmodel_fov: 'default' },
      }),
    ).toEqual({ label: '引擎默认', fromAutoexec: false })
  })
})
