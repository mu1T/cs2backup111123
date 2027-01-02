import * as THREE from 'three'
import { GLTFLoader } from 'three/examples/jsm/loaders/GLTFLoader.js'
import * as SkeletonUtils from 'three/examples/jsm/utils/SkeletonUtils.js'
import {
  AK47_CALIBRATION,
  ASPECT_MODES,
  VIEWMODEL_WEAPONS,
  clampViewmodel,
  computeGhostViewmodelTransform,
  computeVFOV,
  computeViewmodelCameraOffset,
  type AspectModeKey,
  type ViewmodelParams,
  type ViewmodelWeaponSpec,
} from './viewmodelProjection'

export type ViewmodelSceneStatus = 'loading' | 'glb' | 'fallback'

export interface ViewmodelSceneState {
  viewmodel: ViewmodelParams
  aspectMode: AspectModeKey
  ghostViewmodel?: ViewmodelParams | null
  showGhost?: boolean
  weaponId?: string
}

export interface ViewmodelSceneOptions {
  container: HTMLElement
  initialState: ViewmodelSceneState
  onStatusChange?: (status: ViewmodelSceneStatus, detail?: string) => void
}

export interface ViewmodelSceneController {
  update: (state: Partial<ViewmodelSceneState>) => void
  resize: (width?: number, height?: number) => void
  getStatus: () => ViewmodelSceneStatus
  dispose: () => void
}

export type ViewmodelSceneFactory = (options: ViewmodelSceneOptions) => ViewmodelSceneController

interface PoseBoneTransform {
  pos?: [number, number, number]
  quat?: [number, number, number, number]
}

interface IdlePoseData {
  boneCount?: number
  bones: Record<string, PoseBoneTransform>
}

interface BindTransform {
  pos: THREE.Vector3
  quat: THREE.Quaternion
}

const DEG_TO_RAD = Math.PI / 180

const TEXTURE_KEYS = [
  'map',
  'normalMap',
  'roughnessMap',
  'metalnessMap',
  'aoMap',
  'emissiveMap',
  'bumpMap',
  'alphaMap',
  'envMap',
] as const

/**
 * 程序化 Mirage 沙漠天空 + 暖砂岩地面 IBL 环境贴图（严禁使用冷白 RoomEnvironment）。
 * 迁移自已实测通过的 pose-verify.html 渲染配方。
 */
export function createMirageEnvironment(webglRenderer: THREE.WebGLRenderer): THREE.WebGLRenderTarget {
  const envScene = new THREE.Scene()

  const canvas = document.createElement('canvas')
  canvas.width = 64
  canvas.height = 256
  const ctx = canvas.getContext('2d')
  if (ctx) {
    const grad = ctx.createLinearGradient(0, 0, 0, canvas.height)
    grad.addColorStop(0.0, '#78b4eb') // Clear Mirage zenith blue
    grad.addColorStop(0.32, '#9bc6ed') // Lower sky
    grad.addColorStop(0.49, '#efd5ab') // Warm desert horizon haze
    grad.addColorStop(0.58, '#c99f68') // Sunlit Mirage sandstone bounce
    grad.addColorStop(1.0, '#b0844e') // Warm sandstone ground
    ctx.fillStyle = grad
    ctx.fillRect(0, 0, canvas.width, canvas.height)
  }

  const domeTex = new THREE.CanvasTexture(canvas)
  domeTex.colorSpace = THREE.SRGBColorSpace
  const domeGeo = new THREE.SphereGeometry(40, 32, 24)
  const domeMat = new THREE.MeshBasicMaterial({
    map: domeTex,
    side: THREE.BackSide,
    toneMapped: false,
  })
  envScene.add(new THREE.Mesh(domeGeo, domeMat))

  // 左前上方暖阳高光圆盘（HDR > 1.0，提供 AK 机匣盖真实高光）
  const sunGeo = new THREE.CircleGeometry(5.5, 24)
  const sunMat = new THREE.MeshBasicMaterial({
    color: new THREE.Color(0xfff0cc).multiplyScalar(3.2),
    toneMapped: false,
  })
  const sunDisc = new THREE.Mesh(sunGeo, sunMat)
  sunDisc.position.set(-14, 22, 10)
  sunDisc.lookAt(0, 0, 0)
  envScene.add(sunDisc)

  // 暖砂岩墙面补光反射板
  const wallGeo = new THREE.PlaneGeometry(24, 14)
  const wallRightMat = new THREE.MeshBasicMaterial({
    color: new THREE.Color(0xefd5ab).multiplyScalar(1.15),
    toneMapped: false,
  })
  const wallRight = new THREE.Mesh(wallGeo, wallRightMat)
  wallRight.position.set(18, 2, 4)
  wallRight.lookAt(0, 0, 0)
  envScene.add(wallRight)

  const wallBackMat = new THREE.MeshBasicMaterial({
    color: new THREE.Color(0xdcb47c).multiplyScalar(1.0),
    toneMapped: false,
  })
  const wallBack = new THREE.Mesh(wallGeo, wallBackMat)
  wallBack.position.set(0, 1, -20)
  wallBack.lookAt(0, 0, 0)
  envScene.add(wallBack)

  const pmrem = new THREE.PMREMGenerator(webglRenderer)
  const rt = pmrem.fromScene(envScene, 0.04)
  pmrem.dispose()
  domeGeo.dispose()
  domeMat.dispose()
  domeTex.dispose()
  sunGeo.dispose()
  sunMat.dispose()
  wallGeo.dispose()
  wallRightMat.dispose()
  wallBackMat.dispose()
  return rt
}

/**
 * 调校 CS2 PBR 材质以匹配 Mirage 暖日光：
 * - 皮肤 `bare_arm_133`：去除发白 sheen，叠加约 +5% 暖肤染色（0xffe9d4）与哑光参数
 * - 手套 `glove`：哑光战术织物/皮革
 * - 武器钢件与木托：控制环境反射强度
 */
function tuneMaterials(root: THREE.Object3D): void {
  root.traverse((obj) => {
    const mesh = obj as THREE.Mesh
    if (!mesh.isMesh || !mesh.material) return
    const mats = Array.isArray(mesh.material) ? mesh.material : [mesh.material]
    const nextMats = mats.map((rawMat) => {
      const mat = rawMat as THREE.MeshStandardMaterial
      const name = (mat.name || '').toLowerCase()
      if (name.includes('bare_arm')) {
        const skinColor = mat.color ? mat.color.clone().multiply(new THREE.Color(0xffe9d4)) : new THREE.Color(0xffe9d4)
        const skinMat = new THREE.MeshStandardMaterial({
          name: mat.name,
          color: skinColor,
          map: mat.map || null,
          normalMap: mat.normalMap || null,
          normalScale: new THREE.Vector2(0.45, 0.45),
          roughnessMap: mat.roughnessMap || null,
          roughness: 1.0,
          metalness: 0.0,
          aoMap: mat.aoMap || null,
          aoMapIntensity: 0.4,
          envMapIntensity: 0.35,
        })
        mat.dispose()
        return skinMat
      }
      if (name.includes('glove')) {
        mat.aoMapIntensity = 0.45
        mat.envMapIntensity = 0.4
        mat.needsUpdate = true
        return mat
      }
      mat.envMapIntensity = 0.6
      mat.needsUpdate = true
      return mat
    })
    mesh.material = Array.isArray(mesh.material) ? nextMats : nextMats[0]
  })
}

/**
 * Source 2 Bonemerge：将 glove_fullfinger.viewmodel 的 SkinnedMesh 重绑到 weapon_arms 同名骨骼，
 * 自动继承 armUpperStraighten_0_L/R 上臂拉直链，杜绝手臂露肘。
 */
function bonemergeGlovesToArms(glovesScene: THREE.Object3D, armsScene: THREE.Object3D): void {
  const armsBoneMap = new Map<string, THREE.Bone>()
  armsScene.traverse((obj) => {
    const bone = obj as THREE.Bone
    if (bone.isBone && bone.name) armsBoneMap.set(bone.name, bone)
  })
  glovesScene.traverse((obj) => {
    const skinned = obj as THREE.SkinnedMesh
    if (!skinned.isSkinnedMesh || !skinned.skeleton) return
    const mergedBones = skinned.skeleton.bones.map((bone) => {
      const exact = armsBoneMap.get(bone.name)
      if (exact) return exact
      const fallback = bone.name.replace(/_TWIST1?$/, '')
      return armsBoneMap.get(fallback) || bone
    })
    const mergedSkeleton = new THREE.Skeleton(mergedBones, skinned.skeleton.boneInverses)
    skinned.bind(mergedSkeleton, skinned.bindMatrix)
  })
}

/**
 * 前臂 TWIST 骨骼程序化插值（1/3 到 TWIST，2/3 到 TWIST1），消除手腕扭转塌陷。
 */
function applyForearmTwist(
  root: THREE.Object3D,
  bones: Record<string, PoseBoneTransform>,
  bindCache: Map<THREE.Object3D, BindTransform>,
): void {
  const qIdentity = new THREE.Quaternion()
  for (const side of ['L', 'R'] as const) {
    const handObj = root.getObjectByName(`hand_${side}`)
    const twist0 = root.getObjectByName(`arm_lower_${side}_TWIST`)
    const twist1 = root.getObjectByName(`arm_lower_${side}_TWIST1`)
    if (!handObj || (!twist0 && !twist1)) continue
    const bindHand = bindCache.get(handObj)
    const trHand = bones[`hand_${side}`]
    if (!bindHand || !trHand?.quat) continue

    const qIdle = new THREE.Quaternion(trHand.quat[0], trHand.quat[1], trHand.quat[2], trHand.quat[3])
    const qDelta = qIdle.clone().multiply(bindHand.quat.clone().invert())
    const qTwistFull = new THREE.Quaternion(qDelta.x, 0, 0, qDelta.w).normalize()

    if (twist0) {
      const b0 = bindCache.get(twist0)
      const qStep = qIdentity.clone().slerp(qTwistFull, 1 / 3)
      twist0.quaternion.copy(qStep).multiply(b0 ? b0.quat : qIdentity)
    }
    if (twist1) {
      const b1 = bindCache.get(twist1)
      const qStep = qIdentity.clone().slerp(qTwistFull, 2 / 3)
      twist1.quaternion.copy(qStep).multiply(b1 ? b1.quat : qIdentity)
    }
  }
}

function cacheBindTransforms(root: THREE.Object3D, cache: Map<THREE.Object3D, BindTransform>): void {
  root.traverse((obj) => {
    if (obj.name && !cache.has(obj)) {
      cache.set(obj, {
        pos: obj.position.clone(),
        quat: obj.quaternion.clone(),
      })
    }
  })
}

function applyIdlePose(
  poseData: IdlePoseData,
  armsRoot: THREE.Object3D,
  akRoot: THREE.Object3D,
  magRoot: THREE.Object3D | null,
  clipBone: THREE.Object3D | null,
  bindCache: Map<THREE.Object3D, BindTransform>,
): void {
  const bones = poseData.bones
  let wpnBone: THREE.Object3D | null = null

  armsRoot.traverse((obj) => {
    const tr = bones[obj.name]
    if (tr) {
      if (tr.pos) obj.position.set(tr.pos[0], tr.pos[1], tr.pos[2])
      if (tr.quat) obj.quaternion.set(tr.quat[0], tr.quat[1], tr.quat[2], tr.quat[3])
    }
    if (obj.name === 'wpn') wpnBone = obj
  })

  applyForearmTwist(armsRoot, bones, bindCache)

  akRoot.traverse((obj) => {
    if (obj.name === 'weapon' && wpnBone) {
      obj.position.copy(wpnBone.position)
      obj.quaternion.copy(wpnBone.quaternion)
      return
    }
    const tr = bones[obj.name]
    if (tr && obj.name !== 'weapon') {
      if (tr.pos) obj.position.set(tr.pos[0], tr.pos[1], tr.pos[2])
      if (tr.quat) obj.quaternion.set(tr.quat[0], tr.quat[1], tr.quat[2], tr.quat[3])
    }
  })

  if (magRoot && clipBone) {
    clipBone.add(magRoot)
    magRoot.position.set(0, 0, 0)
    magRoot.quaternion.set(0.5, 0.5, 0.5, 0.5)
  }
}

/**
 * 构建已标定锚点的程序化 AK-47 + 完整长臂几何体（GLB 缺失或加载失败时的无缝降级方案）。
 * 前臂延伸至相机后方，保证全范围拖动 viewmodel_offset_x/y/z 无断臂切口。
 */
function buildFallbackAk47AndArms(): THREE.Group {
  const group = new THREE.Group()
  const cal = AK47_CALIBRATION
  group.position.set(cal.basePos.x, cal.basePos.y, cal.basePos.z)
  group.rotation.set(
    cal.baseRotDeg.x * DEG_TO_RAD,
    cal.baseRotDeg.y * DEG_TO_RAD,
    cal.baseRotDeg.z * DEG_TO_RAD,
  )

  const steelMat = new THREE.MeshStandardMaterial({
    color: 0x30343a,
    roughness: 0.42,
    metalness: 0.78,
    envMapIntensity: 0.65,
  })
  const woodMat = new THREE.MeshStandardMaterial({
    color: 0x7c4a26,
    roughness: 0.58,
    metalness: 0.05,
    envMapIntensity: 0.45,
  })
  const gloveMat = new THREE.MeshStandardMaterial({
    color: 0x26292e,
    roughness: 0.82,
    metalness: 0.04,
    envMapIntensity: 0.35,
  })
  const skinMat = new THREE.MeshStandardMaterial({
    color: 0xd9ad8b,
    roughness: 0.92,
    metalness: 0.0,
    envMapIntensity: 0.3,
  })

  // 机匣主体
  const receiver = new THREE.Mesh(new THREE.BoxGeometry(0.046, 0.068, 0.25), steelMat)
  receiver.position.set(0, 0, 0)
  group.add(receiver)

  // 机匣盖圆脊
  const dustCover = new THREE.Mesh(new THREE.CylinderGeometry(0.021, 0.023, 0.23, 12), steelMat)
  dustCover.rotation.x = Math.PI / 2
  dustCover.position.set(0, 0.036, 0.005)
  group.add(dustCover)

  // 木质护木与导气管
  const handguard = new THREE.Mesh(new THREE.BoxGeometry(0.044, 0.054, 0.19), woodMat)
  handguard.position.set(0, 0.004, -0.215)
  group.add(handguard)

  const gasTube = new THREE.Mesh(new THREE.CylinderGeometry(0.011, 0.011, 0.2, 10), steelMat)
  gasTube.rotation.x = Math.PI / 2
  gasTube.position.set(0, 0.034, -0.21)
  group.add(gasTube)

  // 枪管与准星座
  const barrel = new THREE.Mesh(new THREE.CylinderGeometry(0.009, 0.01, 0.28, 12), steelMat)
  barrel.rotation.x = Math.PI / 2
  barrel.position.set(0, 0.01, -0.43)
  group.add(barrel)

  const frontSight = new THREE.Mesh(new THREE.BoxGeometry(0.016, 0.046, 0.022), steelMat)
  frontSight.position.set(0, 0.036, -0.52)
  group.add(frontSight)

  // 弯曲弹匣（分段模拟）
  const magUpper = new THREE.Mesh(new THREE.BoxGeometry(0.032, 0.11, 0.068), steelMat)
  magUpper.position.set(0, -0.08, -0.095)
  magUpper.rotation.x = 0.2
  group.add(magUpper)

  const magLower = new THREE.Mesh(new THREE.BoxGeometry(0.03, 0.1, 0.062), steelMat)
  magLower.position.set(0, -0.17, -0.125)
  magLower.rotation.x = 0.42
  group.add(magLower)

  // 握把与木托
  const grip = new THREE.Mesh(new THREE.BoxGeometry(0.034, 0.1, 0.046), woodMat)
  grip.position.set(0, -0.078, 0.075)
  grip.rotation.x = -0.35
  group.add(grip)

  const stock = new THREE.Mesh(new THREE.BoxGeometry(0.04, 0.082, 0.24), woodMat)
  stock.position.set(0, -0.02, 0.23)
  stock.rotation.x = -0.08
  group.add(stock)

  // 右手手套 + 完整长右前臂（延伸至相机后方避免断臂）
  const rightHand = new THREE.Mesh(new THREE.BoxGeometry(0.056, 0.068, 0.082), gloveMat)
  rightHand.position.set(0.01, -0.082, 0.085)
  group.add(rightHand)

  const rightArm = new THREE.Mesh(new THREE.CylinderGeometry(0.038, 0.048, 0.56, 12), skinMat)
  rightArm.position.set(0.075, -0.155, 0.32)
  rightArm.rotation.set(1.28, 0, 0.24)
  group.add(rightArm)

  // 左手手套 + 完整长左前臂
  const leftHand = new THREE.Mesh(new THREE.BoxGeometry(0.06, 0.064, 0.09), gloveMat)
  leftHand.position.set(-0.016, -0.032, -0.21)
  group.add(leftHand)

  const leftArm = new THREE.Mesh(new THREE.CylinderGeometry(0.036, 0.048, 0.64, 12), skinMat)
  leftArm.position.set(-0.145, -0.16, 0.04)
  leftArm.rotation.set(1.18, 0, -0.42)
  group.add(leftArm)

  return group
}

function disposeMaterial(
  mat: THREE.Material,
  sharedSkip?: Set<THREE.Material>,
  disposedMaterials?: Set<THREE.Material>,
  disposedTextures?: Set<THREE.Texture>,
): void {
  if (sharedSkip?.has(mat) || disposedMaterials?.has(mat)) return
  disposedMaterials?.add(mat)
  const record = mat as unknown as Record<string, unknown>
  for (const key of TEXTURE_KEYS) {
    const tex = record[key] as THREE.Texture | undefined
    if (tex && typeof tex.dispose === 'function' && !disposedTextures?.has(tex)) {
      disposedTextures?.add(tex)
      tex.dispose()
    }
  }
  mat.dispose()
}

function disposeObject3D(root: THREE.Object3D, sharedSkip?: Set<THREE.Material>): void {
  const disposedMaterials = new Set<THREE.Material>()
  const disposedTextures = new Set<THREE.Texture>()
  root.traverse((obj) => {
    const mesh = obj as THREE.Mesh
    if (mesh.geometry && typeof mesh.geometry.dispose === 'function') {
      mesh.geometry.dispose()
    }
    if (mesh.material) {
      if (Array.isArray(mesh.material)) {
        for (const mat of mesh.material) {
          disposeMaterial(mat, sharedSkip, disposedMaterials, disposedTextures)
        }
      } else {
        disposeMaterial(mesh.material, sharedSkip, disposedMaterials, disposedTextures)
      }
    }
  })
}

/**
 * 复用主枪 GLB 的同名 PBR 材质给精简去重后的弹匣 GLB：
 * 若弹匣材质未内嵌贴图（无 `map`），直接共享主枪已调校好的同名材质，避免重复存储与重复上传显存。
 */
function bindSharedWeaponMaterials(magRoot: THREE.Object3D, weaponRoot: THREE.Object3D): void {
  const weaponMaterials = new Map<string, THREE.Material>()
  weaponRoot.traverse((obj) => {
    const mesh = obj as THREE.Mesh
    if (!mesh.isMesh || !mesh.material) return
    const mats = Array.isArray(mesh.material) ? mesh.material : [mesh.material]
    for (const mat of mats) {
      if (mat.name && (mat as THREE.MeshStandardMaterial).map) {
        weaponMaterials.set(mat.name, mat)
      }
    }
  })
  if (weaponMaterials.size === 0) return

  magRoot.traverse((obj) => {
    const mesh = obj as THREE.Mesh
    if (!mesh.isMesh || !mesh.material) return
    const replaceIfStub = (mat: THREE.Material): THREE.Material => {
      const std = mat as THREE.MeshStandardMaterial
      if (!std.map && mat.name && weaponMaterials.has(mat.name)) {
        const shared = weaponMaterials.get(mat.name)!
        mat.dispose()
        return shared
      }
      return mat
    }
    mesh.material = Array.isArray(mesh.material)
      ? mesh.material.map(replaceIfStub)
      : replaceIfStub(mesh.material)
  })
}

function setDoubleSideForMirror(
  root: THREE.Object3D,
  mirrored: boolean,
  originalSides: WeakMap<THREE.Material, THREE.Side>,
  originalNormalScaleY: WeakMap<THREE.Material, number>,
): void {
  const visited = new Set<THREE.Material>()
  root.traverse((obj) => {
    const mesh = obj as THREE.Mesh
    if (!mesh.isMesh || !mesh.material) return
    const mats = Array.isArray(mesh.material) ? mesh.material : [mesh.material]
    for (const mat of mats) {
      if (visited.has(mat)) continue
      visited.add(mat)

      if (!originalSides.has(mat)) {
        originalSides.set(mat, mat.side)
      }
      const nextSide = mirrored ? THREE.DoubleSide : (originalSides.get(mat) ?? THREE.FrontSide)
      if (mat.side !== nextSide) {
        mat.side = nextSide
        mat.needsUpdate = true
      }

      // 左手 X 轴镜像（det = -1）会使带顶点 TANGENT 的网格在着色器中 cross(N, T) 得到的副切线反向；
      // 按镜像符号翻转 normalScale.y，使左手模式的法线贴图光影与右手保持严格镜像一致。
      const std = mat as THREE.MeshStandardMaterial
      if (std.normalMap && std.normalScale) {
        if (!originalNormalScaleY.has(mat)) {
          originalNormalScaleY.set(mat, std.normalScale.y)
        }
        const baseY = originalNormalScaleY.get(mat) ?? 1
        std.normalScale.y = mirrored ? -baseY : baseY
      }
    }
  })
}

function resolveWeaponSpec(weaponId?: string): ViewmodelWeaponSpec {
  return VIEWMODEL_WEAPONS.find((w) => w.id === weaponId) ?? VIEWMODEL_WEAPONS[0]
}

export function createViewmodelSceneController(options: ViewmodelSceneOptions): ViewmodelSceneController {
  const { container, onStatusChange } = options
  let currentState: ViewmodelSceneState = {
    viewmodel: clampViewmodel(options.initialState.viewmodel),
    aspectMode: options.initialState.aspectMode,
    ghostViewmodel: options.initialState.ghostViewmodel
      ? clampViewmodel(options.initialState.ghostViewmodel)
      : null,
    showGhost: Boolean(options.initialState.showGhost),
    weaponId: options.initialState.weaponId ?? 'ak47',
  }

  let status: ViewmodelSceneStatus = 'loading'
  let disposed = false
  let rafId = 0

  const renderer = new THREE.WebGLRenderer({
    antialias: true,
    alpha: true,
    powerPreference: 'high-performance',
  })
  renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2))
  renderer.outputColorSpace = THREE.SRGBColorSpace
  renderer.toneMapping = THREE.ACESFilmicToneMapping
  renderer.toneMappingExposure = 1.0
  renderer.domElement.style.display = 'block'
  renderer.domElement.style.width = '100%'
  renderer.domElement.style.height = '100%'
  container.appendChild(renderer.domElement)

  const scene = new THREE.Scene()

  // Mirage 沙漠天空 + 暖砂岩 IBL
  const envRT = createMirageEnvironment(renderer)
  scene.environment = envRT.texture
  scene.environmentIntensity = 0.85

  // 相机严格遵循 ADR-0016：按 Hor+ VFOV 与游戏渲染比例 R_game 投影
  const initialSpec = ASPECT_MODES[currentState.aspectMode]
  const camera = new THREE.PerspectiveCamera(
    computeVFOV(currentState.viewmodel.fov),
    initialSpec.gameRatio,
    0.01,
    100,
  )
  camera.position.set(0, 0, 0)

  // Mirage 室外暖金日光 + 暖砂岩半球光 + 墙面补光
  const hemi = new THREE.HemisphereLight(0xa8cdf0, 0xd4a76a, 0.85)
  scene.add(hemi)
  const sun = new THREE.DirectionalLight(0xffe2b0, 2.2)
  sun.position.set(-2.2, 3.4, 1.6)
  scene.add(sun)
  const sandBounce = new THREE.DirectionalLight(0xf0c992, 0.45)
  sandBounce.position.set(2.0, 0.6, 1.4)
  scene.add(sandBounce)

  const vmOffsetGroup = new THREE.Group()
  const ghostOffsetGroup = new THREE.Group()
  ghostOffsetGroup.visible = false
  scene.add(vmOffsetGroup)
  scene.add(ghostOffsetGroup)

  const ghostMaterial = new THREE.MeshStandardMaterial({
    color: 0x38bdf8,
    emissive: 0x0ea5e9,
    emissiveIntensity: 0.45,
    transparent: true,
    opacity: 0.28,
    roughness: 0.5,
    metalness: 0.1,
    depthWrite: false,
    side: THREE.DoubleSide,
  })
  const sharedMaterials = new Set<THREE.Material>([ghostMaterial])
  const originalSides = new WeakMap<THREE.Material, THREE.Side>()
  const originalNormalScaleY = new WeakMap<THREE.Material, number>()

  const setStatus = (next: ViewmodelSceneStatus, detail?: string) => {
    if (disposed) return
    status = next
    onStatusChange?.(next, detail)
  }

  const renderNow = () => {
    if (disposed) return
    renderer.render(scene, camera)
  }

  const scheduleRender = () => {
    if (disposed || rafId) return
    rafId = window.requestAnimationFrame(() => {
      rafId = 0
      renderNow()
    })
  }

  const applyCameraAndTransforms = () => {
    if (disposed) return
    const vm = clampViewmodel(currentState.viewmodel)
    const spec = ASPECT_MODES[currentState.aspectMode]
    const vfov = computeVFOV(vm.fov)

    camera.fov = vfov
    // 绝不为拉伸模式修改 camera.aspect，始终使用 R_game
    camera.aspect = spec.gameRatio
    camera.updateProjectionMatrix()

    const weaponSpec = resolveWeaponSpec(currentState.weaponId)
    const offset = computeViewmodelCameraOffset(vm, true, weaponSpec.calibration.scale)
    vmOffsetGroup.position.set(offset.x, offset.y, offset.z)
    vmOffsetGroup.scale.set(offset.scaleX, 1, 1)
    setDoubleSideForMirror(vmOffsetGroup, offset.scaleX < 0, originalSides, originalNormalScaleY)

    const ghostVm = currentState.ghostViewmodel ? clampViewmodel(currentState.ghostViewmodel) : null
    const showGhost = Boolean(currentState.showGhost && ghostVm)
    ghostOffsetGroup.visible = showGhost
    if (showGhost && ghostVm) {
      const ghostTransform = computeGhostViewmodelTransform(
        vm,
        ghostVm,
        true,
        weaponSpec.calibration.scale,
      )
      ghostOffsetGroup.position.set(
        ghostTransform.position.x,
        ghostTransform.position.y,
        ghostTransform.position.z,
      )
      ghostOffsetGroup.scale.set(
        ghostTransform.scale.x,
        ghostTransform.scale.y,
        ghostTransform.scale.z,
      )
    }

    scheduleRender()
  }

  const buildGhostFromPrimary = (primaryRoot: THREE.Object3D, isSkinnedGlb: boolean) => {
    while (ghostOffsetGroup.children.length > 0) {
      const child = ghostOffsetGroup.children[0]
      ghostOffsetGroup.remove(child)
      disposeObject3D(child, sharedMaterials)
    }

    primaryRoot.updateMatrixWorld(true)
    const ghostClone = isSkinnedGlb ? SkeletonUtils.clone(primaryRoot) : primaryRoot.clone(true)
    ghostClone.traverse((obj) => {
      const mesh = obj as THREE.Mesh
      if (!mesh.isMesh) return
      if ((mesh as THREE.SkinnedMesh).isSkinnedMesh) {
        mesh.frustumCulled = false
      }
      mesh.material = ghostMaterial
      mesh.renderOrder = 2
    })
    ghostOffsetGroup.add(ghostClone)
  }

  const mountFallback = (reason: string) => {
    if (disposed) return
    while (vmOffsetGroup.children.length > 0) {
      const child = vmOffsetGroup.children[0]
      vmOffsetGroup.remove(child)
      disposeObject3D(child, sharedMaterials)
    }
    const fallbackRoot = buildFallbackAk47AndArms()
    vmOffsetGroup.add(fallbackRoot)
    buildGhostFromPrimary(fallbackRoot, false)
    setStatus('fallback', reason)
    applyCameraAndTransforms()
  }

  const loadWeaponAssets = async () => {
    setStatus('loading')
    const spec = resolveWeaponSpec(currentState.weaponId)
    const loader = new GLTFLoader()
    const loadedRoots: THREE.Object3D[] = []

    try {
      const poseResp = await fetch(spec.assets.idlePose)
      if (!poseResp.ok) {
        throw new Error(`无法加载姿态文件 (${poseResp.status})`)
      }
      const poseData = (await poseResp.json()) as IdlePoseData
      if (disposed) return

      const [armsGltf, glovesGltf, akGltf, magGltf] = await Promise.all([
        loader.loadAsync(spec.assets.arms),
        loader.loadAsync(spec.assets.gloves),
        loader.loadAsync(spec.assets.weapon),
        loader.loadAsync(spec.assets.mag),
      ])

      const armsRoot = armsGltf.scene
      const glovesRoot = glovesGltf.scene
      const akRoot = akGltf.scene
      const magRoot = magGltf.scene
      loadedRoots.push(armsRoot, glovesRoot, akRoot, magRoot)

      if (disposed) {
        for (const root of loadedRoots) disposeObject3D(root, sharedMaterials)
        return
      }

      const bindCache = new Map<THREE.Object3D, BindTransform>()
      const vmRoot = new THREE.Group()
      // Source 2 glTF (+Z fwd, +X left) -> Three.js (-Z fwd, +X right)
      vmRoot.rotation.y = Math.PI

      cacheBindTransforms(armsRoot, bindCache)
      armsRoot.traverse((obj) => {
        const mesh = obj as THREE.Mesh
        if (mesh.isMesh || (obj as THREE.SkinnedMesh).isSkinnedMesh) {
          obj.visible = false
        }
      })
      vmRoot.add(armsRoot)

      cacheBindTransforms(glovesRoot, bindCache)
      glovesRoot.traverse((obj) => {
        if (obj.name.includes('worldmodel')) obj.visible = false
        if ((obj as THREE.SkinnedMesh).isSkinnedMesh) obj.frustumCulled = false
      })
      tuneMaterials(glovesRoot)
      bonemergeGlovesToArms(glovesRoot, armsRoot)
      vmRoot.add(glovesRoot)

      let clipBone: THREE.Object3D | null = null
      cacheBindTransforms(akRoot, bindCache)
      akRoot.traverse((obj) => {
        if (obj.name.includes('body_legacy')) obj.visible = false
        if (obj.name === 'clip') clipBone = obj
        if ((obj as THREE.SkinnedMesh).isSkinnedMesh) obj.frustumCulled = false
      })
      tuneMaterials(akRoot)
      vmRoot.add(akRoot)

      tuneMaterials(magRoot)
      bindSharedWeaponMaterials(magRoot, akRoot)
      vmRoot.add(magRoot)

      applyIdlePose(poseData, armsRoot, akRoot, magRoot, clipBone, bindCache)

      vmOffsetGroup.add(vmRoot)
      buildGhostFromPrimary(vmRoot, true)
      setStatus('glb')
      applyCameraAndTransforms()
    } catch (err) {
      for (const root of loadedRoots) disposeObject3D(root, sharedMaterials)
      if (disposed) return
      const msg = err instanceof Error ? err.message : String(err)
      mountFallback(msg)
    }
  }

  const resize = (width?: number, height?: number) => {
    if (disposed) return
    const w = Math.max(1, Math.round(width ?? container.clientWidth ?? 640))
    const h = Math.max(1, Math.round(height ?? container.clientHeight ?? 360))
    renderer.setPixelRatio(Math.min(window.devicePixelRatio || 1, 2))
    renderer.setSize(w, h, false)
    applyCameraAndTransforms()
  }

  const update = (patch: Partial<ViewmodelSceneState>) => {
    if (disposed) return
    currentState = {
      ...currentState,
      ...patch,
      viewmodel: patch.viewmodel ? clampViewmodel(patch.viewmodel) : currentState.viewmodel,
      ghostViewmodel:
        patch.ghostViewmodel !== undefined
          ? patch.ghostViewmodel
            ? clampViewmodel(patch.ghostViewmodel)
            : null
          : currentState.ghostViewmodel,
    }
    applyCameraAndTransforms()
  }

  const dispose = () => {
    if (disposed) return
    disposed = true
    if (rafId) {
      window.cancelAnimationFrame(rafId)
      rafId = 0
    }

    disposeObject3D(scene, sharedMaterials)
    ghostMaterial.dispose()
    envRT.dispose()

    renderer.renderLists?.dispose()
    renderer.dispose()
    try {
      renderer.forceContextLoss()
    } catch {
      // 某些无头/降级 WebGL 环境不支持 WEBGL_lose_context，安全忽略
    }
    if (renderer.domElement.parentNode === container) {
      container.removeChild(renderer.domElement)
    }
  }

  // 初始化尺寸并触发异步资产加载
  resize()
  void loadWeaponAssets()

  return {
    update,
    resize,
    getStatus: () => status,
    dispose,
  }
}
