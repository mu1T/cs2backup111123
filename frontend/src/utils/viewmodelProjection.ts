import mirageMapUrl from '../assets/maps/viewmodel-mirage.webp'

/**
 * CS2 持枪视角（Viewmodel）1:1 Hor+ 投影数学、标定参数与资源注册表。
 *
 * 零 DOM 依赖纯函数模块，所有公式与标定常数来自实机 1440×1080 11 点标定验证
 * （平均误差 0.65 px，ADR-0016）。
 */

export type AspectModeKey =
  | '16:9-native'
  | '4:3-stretched'
  | '4:3-blackbars'
  | '16:10-stretched'
  | '16:10-blackbars'

export interface AspectModeSpec {
  key: AspectModeKey
  label: string
  /** 游戏内部 3D 渲染纵横比（传给 PerspectiveCamera.aspect） */
  gameRatio: number
  /** 最终显示容器纵横比 */
  displayRatio: number
  /** 是否在投影后的图像空间沿 X 轴拉伸 */
  stretched: boolean
  /** 图像空间 X 轴拉伸系数 S_x = displayRatio / gameRatio */
  stretchFactor: number
}

const RATIO_16_9 = 16 / 9
const RATIO_4_3 = 4 / 3
const RATIO_16_10 = 16 / 10

export const ASPECT_MODES: Record<AspectModeKey, AspectModeSpec> = {
  '16:9-native': {
    key: '16:9-native',
    label: '16:9 原生',
    gameRatio: RATIO_16_9,
    displayRatio: RATIO_16_9,
    stretched: false,
    stretchFactor: 1,
  },
  '4:3-stretched': {
    key: '4:3-stretched',
    label: '4:3 拉伸',
    gameRatio: RATIO_4_3,
    displayRatio: RATIO_16_9,
    stretched: true,
    stretchFactor: RATIO_16_9 / RATIO_4_3,
  },
  '4:3-blackbars': {
    key: '4:3-blackbars',
    label: '4:3 黑边',
    gameRatio: RATIO_4_3,
    displayRatio: RATIO_4_3,
    stretched: false,
    stretchFactor: 1,
  },
  '16:10-stretched': {
    key: '16:10-stretched',
    label: '16:10 拉伸',
    gameRatio: RATIO_16_10,
    displayRatio: RATIO_16_9,
    stretched: true,
    stretchFactor: RATIO_16_9 / RATIO_16_10,
  },
  '16:10-blackbars': {
    key: '16:10-blackbars',
    label: '16:10 黑边',
    gameRatio: RATIO_16_10,
    displayRatio: RATIO_16_10,
    stretched: false,
    stretchFactor: 1,
  },
}

const DEG_TO_RAD = Math.PI / 180
const RAD_TO_DEG = 180 / Math.PI

/**
 * Source 2 Hor+ 垂直视角换算：
 * CS2 的 `viewmodel_fov` 是以 4:3 为基准的水平视角，
 * 垂直视角在任意显示比例下保持恒定：`VFOV = 2 * atan((3/4) * tan(viewmodel_fov / 2))`。
 */
export function computeVFOV(viewmodelFov43Deg: number): number {
  const halfRad = (viewmodelFov43Deg * DEG_TO_RAD) / 2
  return 2 * Math.atan((3 / 4) * Math.tan(halfRad)) * RAD_TO_DEG
}

/**
 * 由垂直视角与游戏渲染纵横比反算实际水平视角（度）。
 */
export function computeHFOV(vfovDeg: number, gameRatio: number): number {
  const halfRad = (vfovDeg * DEG_TO_RAD) / 2
  return 2 * Math.atan(gameRatio * Math.tan(halfRad)) * RAD_TO_DEG
}

export const VIEWMODEL_LIMITS = {
  fov: [54, 68] as const,
  x: [-2.0, 2.5] as const,
  y: [-2.0, 2.0] as const,
  z: [-2.0, 2.0] as const,
} as const

export interface ViewmodelParams {
  fov: number
  offset_x: number
  offset_y: number
  offset_z: number
  presetpos?: 0 | 1 | 2 | 3 | number
  left_handed: boolean
}

function clampRange(value: number, [min, max]: readonly [number, number]): number {
  if (!Number.isFinite(value)) return min
  if (value < min) return min
  if (value > max) return max
  return value === 0 ? 0 : value
}

/**
 * 按 CS2 实机引擎钳位边界裁剪 Viewmodel 参数（含实测负向 offset_x 下限 -2.0）。
 */
export function clampViewmodel<T extends ViewmodelParams>(vm: T): T {
  return {
    ...vm,
    fov: clampRange(vm.fov, VIEWMODEL_LIMITS.fov),
    offset_x: clampRange(vm.offset_x, VIEWMODEL_LIMITS.x),
    offset_y: clampRange(vm.offset_y, VIEWMODEL_LIMITS.y),
    offset_z: clampRange(vm.offset_z, VIEWMODEL_LIMITS.z),
    left_handed: Boolean(vm.left_handed),
  }
}

/**
 * 根据账号 Video Config 的分辨率推断默认预览纵横比模式。
 * 4:3 与 16:10 竞技分辨率默认映射到对应的拉伸模式，16:9 或无效值回退到 16:9 原生。
 */
export function inferAspectModeFromResolution(
  width: number,
  height: number,
  aspectRatioMode?: string,
): AspectModeKey {
  if (aspectRatioMode === '0') return '4:3-stretched'
  if (aspectRatioMode === '1') return '16:9-native'
  if (aspectRatioMode === '2') return '16:10-stretched'

  if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) {
    return '16:9-native'
  }
  const ratio = width / height
  if (ratio <= 1.45) return '4:3-stretched'
  if (ratio <= 1.68) return '16:10-stretched'
  return '16:9-native'
}

/** 实机标定验证的三轴各向同性比例：1 Source unit = 1 inch = 0.0254 m */
export const SOURCE_UNIT_TO_METERS = 0.0254

export interface ViewmodelCameraOffset {
  x: number
  y: number
  z: number
  /** 1 表示右手正常朝向，-1 表示左手沿相机 X 轴镜像 */
  scaleX: 1 | -1
}

/**
 * 将 CS2 `viewmodel_offset_x/y/z`（英寸）转换为 Three.js 相机空间偏移（米）：
 * - CS2 `offset_x` (+右) → Three.js `+X`（左手镜像时取反）
 * - CS2 `offset_z` (+上) → Three.js `+Y`
 * - CS2 `offset_y` (+前) → Three.js `-Z`
 */
export function computeViewmodelCameraOffset(
  vm: ViewmodelParams,
  leftHandFlipX = true,
  scale: { kx: number; ky: number; kz: number } = {
    kx: SOURCE_UNIT_TO_METERS,
    ky: SOURCE_UNIT_TO_METERS,
    kz: SOURCE_UNIT_TO_METERS,
  },
): ViewmodelCameraOffset {
  const clamped = clampViewmodel(vm)
  const scaleX: 1 | -1 = clamped.left_handed && leftHandFlipX ? -1 : 1
  const normalizeZero = (v: number) => (v === 0 ? 0 : v)
  return {
    x: normalizeZero(scaleX * clamped.offset_x * scale.kx),
    y: normalizeZero(clamped.offset_z * scale.kz),
    z: normalizeZero(-clamped.offset_y * scale.ky),
    scaleX,
  }
}

export interface GhostViewmodelTransform {
  position: { x: number; y: number; z: number }
  scale: { x: number; y: number; z: number }
  fovScale: number
  scaleX: 1 | -1
}

/**
 * 计算 A/B 虚影在主视角相机（位于原点，垂直视角 `primaryVm.fov`）下的补偿变换：
 * - 当对比双方 `fov` 不同时，仅按正切比 `fovScale = tan(primaryVfov/2) / tan(ghostVfov/2)`
 *   缩放 X/Y 轴（位置与缩放），保持 Z 轴比例为 1，避免三轴等比缩放导致中心投影下 `fovScale` 互相抵消。
 * - 支持同手或左右手交叉对比（`scale.x = ghostOffset.scaleX * fovScale`）。
 */
export function computeGhostViewmodelTransform(
  primaryVm: ViewmodelParams,
  ghostVm: ViewmodelParams,
  leftHandFlipX = true,
  scale: { kx: number; ky: number; kz: number } = {
    kx: SOURCE_UNIT_TO_METERS,
    ky: SOURCE_UNIT_TO_METERS,
    kz: SOURCE_UNIT_TO_METERS,
  },
): GhostViewmodelTransform {
  const clampedPrimary = clampViewmodel(primaryVm)
  const clampedGhost = clampViewmodel(ghostVm)
  const primaryVfov = computeVFOV(clampedPrimary.fov)
  const ghostVfov = computeVFOV(clampedGhost.fov)
  const fovScale =
    Math.tan((primaryVfov * DEG_TO_RAD) / 2) / Math.tan((ghostVfov * DEG_TO_RAD) / 2)
  const ghostOffset = computeViewmodelCameraOffset(clampedGhost, leftHandFlipX, scale)
  const normalizeZero = (v: number) => (v === 0 ? 0 : v)
  return {
    position: {
      x: normalizeZero(ghostOffset.x * fovScale),
      y: normalizeZero(ghostOffset.y * fovScale),
      z: normalizeZero(ghostOffset.z),
    },
    scale: {
      x: normalizeZero(ghostOffset.scaleX * fovScale),
      y: normalizeZero(fovScale),
      z: 1,
    },
    fovScale,
    scaleX: ghostOffset.scaleX,
  }
}

/**
 * 返回指定纵横比模式下的图像空间 X 轴拉伸系数 S_x。
 */
export function computeStretchFactor(modeKey: AspectModeKey): number {
  return ASPECT_MODES[modeKey].stretchFactor
}

export const VIEWMODEL_AUTOEXEC_START_MARKER =
  '// ===== 持枪视角设置（由 CS2 配置备份工具生成）====='
export const VIEWMODEL_AUTOEXEC_END_MARKER = '// ===== 持枪视角设置结束 ====='

function formatConvarNumber(value: number): string {
  const rounded = Math.round(value * 100) / 100
  return String(rounded === 0 ? 0 : rounded)
}

/**
 * 生成可独立写回 `autoexec.cfg` 的受管持枪视角区块。
 * 强制将 `viewmodel_presetpos 0` 排在首位，确保自定义三轴偏移不会被预设覆盖。
 */
export function generateViewmodelAutoexecBlock(vm: ViewmodelParams): string {
  const clamped = clampViewmodel(vm)
  return [
    VIEWMODEL_AUTOEXEC_START_MARKER,
    'viewmodel_presetpos 0',
    `viewmodel_fov ${formatConvarNumber(clamped.fov)}`,
    `viewmodel_offset_x ${formatConvarNumber(clamped.offset_x)}`,
    `viewmodel_offset_y ${formatConvarNumber(clamped.offset_y)}`,
    `viewmodel_offset_z ${formatConvarNumber(clamped.offset_z)}`,
    `cl_prefer_lefthanded ${clamped.left_handed ? 1 : 0}`,
    VIEWMODEL_AUTOEXEC_END_MARKER,
  ].join('\n')
}

export interface ViewmodelMapBackground {
  id: string
  name: string
  kind: 'image' | 'solid'
  src?: string
  aspectRatio?: number
  color?: string
}

export const VIEWMODEL_MAP_BACKGROUNDS: readonly ViewmodelMapBackground[] = [
  {
    id: 'mirage',
    name: 'Mirage (16:9)',
    kind: 'image',
    src: mirageMapUrl,
    aspectRatio: RATIO_16_9,
  },
  {
    id: 'solid-dark',
    name: '纯色暗灰',
    kind: 'solid',
    color: '#1e2229',
  },
] as const

export interface WeaponCalibration {
  basePos: { x: number; y: number; z: number }
  baseRotDeg: { x: number; y: number; z: number }
  scale: { kx: number; ky: number; kz: number }
}

export interface ViewmodelWeaponSpec {
  id: string
  name: string
  assets: {
    weapon: string
    mag: string
    arms: string
    gloves: string
    idlePose: string
  }
  calibration: WeaponCalibration
}

/** 来自 prototype/viewmodel-1to1 实机 1440×1080 10 点标定结果（平均误差 0.65 px） */
export const AK47_CALIBRATION: WeaponCalibration = {
  basePos: { x: 0.132, y: -0.095, z: -0.405 },
  baseRotDeg: { x: -0.4, y: 0.82, z: 0.0 },
  scale: {
    kx: SOURCE_UNIT_TO_METERS,
    ky: SOURCE_UNIT_TO_METERS,
    kz: SOURCE_UNIT_TO_METERS,
  },
}

export const VIEWMODEL_WEAPONS: readonly ViewmodelWeaponSpec[] = [
  {
    id: 'ak47',
    name: 'AK-47',
    assets: {
      weapon: '/models/ak47/weapon_rif_ak47.glb',
      mag: '/models/ak47/weapon_rif_ak47_mag.glb',
      arms: '/models/ak47/weapon_arms.glb',
      gloves: '/models/ak47/glove_fullfinger.glb',
      idlePose: '/models/ak47/ak47-idle-pose.json',
    },
    calibration: AK47_CALIBRATION,
  },
] as const
