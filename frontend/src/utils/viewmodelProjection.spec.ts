import { describe, expect, it } from 'vitest'
import {
  AK47_CALIBRATION,
  ASPECT_MODES,
  VIEWMODEL_LIMITS,
  VIEWMODEL_MAP_BACKGROUNDS,
  VIEWMODEL_WEAPONS,
  clampViewmodel,
  computeGhostViewmodelTransform,
  computeHFOV,
  computeStretchFactor,
  computeVFOV,
  computeViewmodelCameraOffset,
  generateViewmodelAutoexecBlock,
  inferAspectModeFromResolution,
  type AspectModeKey,
  type ViewmodelParams,
} from './viewmodelProjection'

describe('viewmodelProjection - Hor+ FOV & aspect stretch', () => {
  it('computes exact Source 2 Hor+ vertical FOV for 54, 60, and 68', () => {
    // Source 2 Hor+: VFOV = 2 * atan((3/4) * tan(viewmodel_fov / 2))
    expect(computeVFOV(54)).toBeCloseTo(41.828122, 5)
    expect(computeVFOV(60)).toBeCloseTo(46.826449, 5)
    expect(computeVFOV(68)).toBeCloseTo(53.667999, 5)
  })

  it('computes horizontal FOV from VFOV and game aspect ratio', () => {
    // At 4:3 game ratio, HFOV must recover the original 4:3 viewmodel_fov
    expect(computeHFOV(computeVFOV(54), 4 / 3)).toBeCloseTo(54, 5)
    expect(computeHFOV(computeVFOV(60), 4 / 3)).toBeCloseTo(60, 5)
    expect(computeHFOV(computeVFOV(68), 4 / 3)).toBeCloseTo(68, 5)

    // At 16:9 game ratio, Hor+ expands horizontal FOV beyond 4:3 base
    expect(computeHFOV(computeVFOV(54), 16 / 9)).toBeCloseTo(68.38181, 4)
    expect(computeHFOV(computeVFOV(60), 16 / 9)).toBeCloseTo(75.178179, 4)
    expect(computeHFOV(computeVFOV(68), 16 / 9)).toBeCloseTo(83.932924, 4)
  })

  it('exposes all 5 aspect modes and computes image-space stretch factors', () => {
    expect(Object.keys(ASPECT_MODES)).toEqual([
      '16:9-native',
      '4:3-stretched',
      '4:3-blackbars',
      '16:10-stretched',
      '16:10-blackbars',
    ])

    expect(computeStretchFactor('16:9-native')).toBeCloseTo(1, 5)
    expect(computeStretchFactor('4:3-stretched')).toBeCloseTo(1.3333, 4)
    expect(computeStretchFactor('4:3-blackbars')).toBeCloseTo(1, 5)
    expect(computeStretchFactor('16:10-stretched')).toBeCloseTo(1.1111, 4)
    expect(computeStretchFactor('16:10-blackbars')).toBeCloseTo(1, 5)
  })
})

describe('viewmodelProjection - limits, clamping & resolution inference', () => {
  it('defines exact CS2 engine limits including -2.0 negative offset_x floor', () => {
    expect(VIEWMODEL_LIMITS).toEqual({
      fov: [54, 68],
      x: [-2.0, 2.5],
      y: [-2.0, 2.0],
      z: [-2.0, 2.0],
    })
  })

  it('clamps out-of-range viewmodel parameters to CS2 engine bounds', () => {
    expect(
      clampViewmodel({
        fov: 90,
        offset_x: -2.5,
        offset_y: 3.2,
        offset_z: -4.0,
        presetpos: 0,
        left_handed: true,
      }),
    ).toEqual({
      fov: 68,
      offset_x: -2.0,
      offset_y: 2.0,
      offset_z: -2.0,
      presetpos: 0,
      left_handed: true,
    })

    expect(
      clampViewmodel({
        fov: 40,
        offset_x: 5.0,
        offset_y: -3.5,
        offset_z: 2.8,
        presetpos: 3,
        left_handed: false,
      }),
    ).toEqual({
      fov: 54,
      offset_x: 2.5,
      offset_y: -2.0,
      offset_z: 2.0,
      presetpos: 3,
      left_handed: false,
    })
  })

  it('infers aspect mode from Video Config resolution', () => {
    expect(inferAspectModeFromResolution(1920, 1080)).toBe('16:9-native')
    expect(inferAspectModeFromResolution(2560, 1440)).toBe('16:9-native')
    expect(inferAspectModeFromResolution(1280, 960)).toBe('4:3-stretched')
    expect(inferAspectModeFromResolution(1440, 1080)).toBe('4:3-stretched')
    expect(inferAspectModeFromResolution(1024, 768)).toBe('4:3-stretched')
    expect(inferAspectModeFromResolution(1280, 1024)).toBe('4:3-stretched')
    expect(inferAspectModeFromResolution(1680, 1050)).toBe('16:10-stretched')
    expect(inferAspectModeFromResolution(1920, 1200)).toBe('16:10-stretched')
    expect(inferAspectModeFromResolution(0, 0)).toBe('16:9-native')
    expect(inferAspectModeFromResolution(Number.NaN, 1080)).toBe('16:9-native')
  })
})

describe('viewmodelProjection - camera offset & left-hand mirror', () => {
  it('maps CS2 right-handed offsets (inches) to Three.js camera space (+X right, +Y up, -Z forward)', () => {
    const offset = computeViewmodelCameraOffset({
      fov: 68,
      offset_x: 2.5,
      offset_y: 2.0,
      offset_z: -1.5,
      left_handed: false,
    })

    expect(offset.x).toBeCloseTo(0.0635, 6)
    expect(offset.y).toBeCloseTo(-0.0381, 6)
    expect(offset.z).toBeCloseTo(-0.0508, 6)
    expect(offset.scaleX).toBe(1)
  })

  it('mirrors X axis when left_handed is true and leftHandFlipX is enabled', () => {
    const flipped = computeViewmodelCameraOffset(
      {
        fov: 68,
        offset_x: 2.5,
        offset_y: 1.0,
        offset_z: -1.0,
        left_handed: true,
      },
      true,
    )
    expect(flipped.x).toBeCloseTo(-0.0635, 6)
    expect(flipped.y).toBeCloseTo(-0.0254, 6)
    expect(flipped.z).toBeCloseTo(-0.0254, 6)
    expect(flipped.scaleX).toBe(-1)

    const unflipped = computeViewmodelCameraOffset(
      {
        fov: 68,
        offset_x: 2.5,
        offset_y: 1.0,
        offset_z: -1.0,
        left_handed: true,
      },
      false,
    )
    expect(unflipped.x).toBeCloseTo(0.0635, 6)
    expect(unflipped.scaleX).toBe(1)
  })

  it('clamps negative offset_x at -2.0 before computing camera offset', () => {
    const offset = computeViewmodelCameraOffset({
      fov: 60,
      offset_x: -2.5,
      offset_y: 0,
      offset_z: 0,
      left_handed: false,
    })
    expect(offset.x).toBeCloseTo(-0.0508, 6)
    expect(offset.y).toBe(0)
    expect(offset.z).toBe(0)
  })

  it('mirrors calibrated AK-47 anchor & full offset_x range symmetrically across X=0 in NDC', () => {
    const DEG_TO_RAD = Math.PI / 180
    const anchor = AK47_CALIBRATION.basePos
    const projectPoint = (vm: ViewmodelParams, mode: AspectModeKey) => {
      const off = computeViewmodelCameraOffset(vm, true, AK47_CALIBRATION.scale)
      const wx = off.scaleX * anchor.x + off.x
      const wy = anchor.y + off.y
      const wz = anchor.z + off.z
      const vfov = computeVFOV(clampViewmodel(vm).fov)
      const tanHalfV = Math.tan((vfov * DEG_TO_RAD) / 2)
      const ratio = ASPECT_MODES[mode].gameRatio
      return {
        wx,
        wy,
        wz,
        ndcX: wx / (-wz * ratio * tanHalfV),
        ndcY: wy / (-wz * tanHalfV),
      }
    }

    const offsetXSamples = [-2.0, -1.0, 0, 1.0, 2.5]
    const modes: AspectModeKey[] = [
      '16:9-native',
      '4:3-stretched',
      '4:3-blackbars',
      '16:10-stretched',
      '16:10-blackbars',
    ]

    for (const ox of offsetXSamples) {
      const rightVm: ViewmodelParams = {
        fov: 68,
        offset_x: ox,
        offset_y: 1.5,
        offset_z: -1.5,
        left_handed: false,
      }
      const leftVm: ViewmodelParams = { ...rightVm, left_handed: true }

      for (const mode of modes) {
        const right = projectPoint(rightVm, mode)
        const left = projectPoint(leftVm, mode)

        // Exact horizontal mirror in camera space and projected NDC across all aspect ratios
        expect(left.wx).toBeCloseTo(-right.wx, 6)
        expect(left.wy).toBeCloseTo(right.wy, 6)
        expect(left.wz).toBeCloseTo(right.wz, 6)
        expect(left.ndcX).toBeCloseTo(-right.ndcX, 6)
        expect(left.ndcY).toBeCloseTo(right.ndcY, 6)
      }
    }

    // Increasing offset_x in left-hand mode moves outward (more negative X), matching CS2 behavior
    const leftInward = projectPoint(
      { fov: 68, offset_x: -2.0, offset_y: 0, offset_z: -1.5, left_handed: true },
      '16:9-native',
    )
    const leftOutward = projectPoint(
      { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5, left_handed: true },
      '16:9-native',
    )
    expect(leftOutward.wx).toBeLessThan(leftInward.wx)
    expect(leftOutward.ndcX).toBeLessThan(leftInward.ndcX)
  })

  it('computes A/B ghost FOV compensation without cancelling in Z for same-hand and cross-hand pairs', () => {
    const DEG_TO_RAD = Math.PI / 180
    const anchor = AK47_CALIBRATION.basePos
    const gameRatio = ASPECT_MODES['4:3-stretched'].gameRatio

    const cases: Array<{ primary: ViewmodelParams; ghost: ViewmodelParams }> = [
      {
        primary: { fov: 68, offset_x: 2.5, offset_y: 0, offset_z: -1.5, left_handed: false },
        ghost: { fov: 54, offset_x: 2.5, offset_y: 0, offset_z: -1.5, left_handed: false },
      },
      {
        primary: { fov: 68, offset_x: 2.5, offset_y: 1.0, offset_z: -1.5, left_handed: false },
        ghost: { fov: 60, offset_x: 1.5, offset_y: -1.0, offset_z: -2.0, left_handed: true },
      },
      {
        primary: { fov: 54, offset_x: -2.0, offset_y: 2.0, offset_z: 1.0, left_handed: true },
        ghost: { fov: 68, offset_x: 2.5, offset_y: 0.0, offset_z: -1.5, left_handed: false },
      },
    ]

    for (const { primary, ghost } of cases) {
      const tr = computeGhostViewmodelTransform(primary, ghost, true, AK47_CALIBRATION.scale)

      // Z scale must stay 1 so fovScale does not cancel under perspective division
      expect(tr.scale.z).toBe(1)
      expect(tr.scaleX).toBe(ghost.left_handed ? -1 : 1)

      // Projected through primary camera using ghost transform
      const gx = tr.scale.x * anchor.x + tr.position.x
      const gy = tr.scale.y * anchor.y + tr.position.y
      const gz = tr.scale.z * anchor.z + tr.position.z
      const tanPrimary = Math.tan((computeVFOV(primary.fov) * DEG_TO_RAD) / 2)
      const ghostNdcThroughPrimaryX = gx / (-gz * gameRatio * tanPrimary)
      const ghostNdcThroughPrimaryY = gy / (-gz * tanPrimary)

      // Ground truth: projected natively through ghost's own camera FOV
      const nativeOff = computeViewmodelCameraOffset(ghost, true, AK47_CALIBRATION.scale)
      const nx = nativeOff.scaleX * anchor.x + nativeOff.x
      const ny = anchor.y + nativeOff.y
      const nz = anchor.z + nativeOff.z
      const tanGhost = Math.tan((computeVFOV(ghost.fov) * DEG_TO_RAD) / 2)
      const expectedNdcX = nx / (-nz * gameRatio * tanGhost)
      const expectedNdcY = ny / (-nz * tanGhost)

      expect(ghostNdcThroughPrimaryX).toBeCloseTo(expectedNdcX, 6)
      expect(ghostNdcThroughPrimaryY).toBeCloseTo(expectedNdcY, 6)
    }
  })
})

describe('viewmodelProjection - autoexec managed block & asset registries', () => {
  it('generates managed autoexec.cfg block with viewmodel_presetpos 0 strictly first', () => {
    const block = generateViewmodelAutoexecBlock({
      fov: 68,
      offset_x: 2.5,
      offset_y: 0,
      offset_z: -1.5,
      presetpos: 3,
      left_handed: true,
    })

    const lines = block.split('\n').map((l) => l.trim()).filter(Boolean)
    expect(lines[0]).toContain('持枪视角设置')
    expect(lines[lines.length - 1]).toContain('持枪视角设置结束')

    const cmdLines = lines.filter((l) => !l.startsWith('//'))
    expect(cmdLines).toEqual([
      'viewmodel_presetpos 0',
      'viewmodel_fov 68',
      'viewmodel_offset_x 2.5',
      'viewmodel_offset_y 0',
      'viewmodel_offset_z -1.5',
      'cl_prefer_lefthanded 1',
    ])
  })

  it('clamps out-of-range values when generating autoexec.cfg block', () => {
    const block = generateViewmodelAutoexecBlock({
      fov: 99,
      offset_x: -2.5,
      offset_y: -3.0,
      offset_z: 5.0,
      left_handed: false,
    })

    const cmdLines = block
      .split('\n')
      .map((l) => l.trim())
      .filter((l) => l && !l.startsWith('//'))
    expect(cmdLines).toEqual([
      'viewmodel_presetpos 0',
      'viewmodel_fov 68',
      'viewmodel_offset_x -2',
      'viewmodel_offset_y -2',
      'viewmodel_offset_z 2',
      'cl_prefer_lefthanded 0',
    ])
  })

  it('registers Mirage 16:9 background and solid dark gray background', () => {
    const mirage = VIEWMODEL_MAP_BACKGROUNDS.find((bg) => bg.id === 'mirage')
    const solid = VIEWMODEL_MAP_BACKGROUNDS.find((bg) => bg.id === 'solid-dark')

    expect(mirage).toBeDefined()
    expect(mirage?.kind).toBe('image')
    expect(mirage?.src).toBeTruthy()
    expect(mirage?.aspectRatio).toBeCloseTo(16 / 9, 5)

    expect(solid).toBeDefined()
    expect(solid?.kind).toBe('solid')
    expect(solid?.color).toMatch(/^#[0-9a-fA-F]{6}$/)
  })

  it('registers AK-47 weapon assets and 10-point calibrated parameters', () => {
    const ak47 = VIEWMODEL_WEAPONS.find((w) => w.id === 'ak47')
    expect(ak47).toBeDefined()
    expect(ak47?.assets).toEqual({
      weapon: '/models/ak47/weapon_rif_ak47.glb',
      mag: '/models/ak47/weapon_rif_ak47_mag.glb',
      arms: '/models/ak47/weapon_arms.glb',
      gloves: '/models/ak47/glove_fullfinger.glb',
      idlePose: '/models/ak47/ak47-idle-pose.json',
    })
    expect(ak47?.calibration).toEqual({
      basePos: { x: 0.132, y: -0.095, z: -0.405 },
      baseRotDeg: { x: -0.4, y: 0.82, z: 0.0 },
      scale: { kx: 0.0254, ky: 0.0254, kz: 0.0254 },
    })
  })
})
