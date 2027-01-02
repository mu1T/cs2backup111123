<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch, type CSSProperties } from 'vue'
import type { Crosshair } from '../types'
import { buildGeometry, rgbaString, type Shape } from '../utils/crosshairGeometry'
import {
  ASPECT_MODES,
  VIEWMODEL_MAP_BACKGROUNDS,
  clampViewmodel,
  computeHFOV,
  computeVFOV,
  type AspectModeKey,
  type ViewmodelParams,
} from '../utils/viewmodelProjection'
import {
  createViewmodelSceneController,
  type ViewmodelSceneController,
  type ViewmodelSceneFactory,
  type ViewmodelSceneStatus,
} from '../utils/viewmodelScene'

export type ViewmodelBackgroundId = 'mirage' | 'solid' | 'solid-dark'

const DISPLAY_RATIO_16_9 = 16 / 9

const props = withDefaults(
  defineProps<{
    viewmodel: ViewmodelParams
    aspectMode?: AspectModeKey
    backgroundId?: ViewmodelBackgroundId
    crosshair?: Crosshair | null
    ghostViewmodel?: ViewmodelParams | null
    showGhost?: boolean
    showCrosshair?: boolean
    weaponId?: string
    /** 可注入场景工厂，便于在无 WebGL 的单元测试中 mock */
    sceneFactory?: ViewmodelSceneFactory
  }>(),
  {
    aspectMode: '16:9-native',
    backgroundId: 'mirage',
    crosshair: null,
    ghostViewmodel: null,
    showGhost: false,
    showCrosshair: true,
    weaponId: 'ak47',
  },
)

const emit = defineEmits<{
  (e: 'status-change', status: ViewmodelSceneStatus, detail?: string): void
}>()

const viewportRef = ref<HTMLElement | null>(null)
const webglHostRef = ref<HTMLElement | null>(null)
const crosshairCanvasRef = ref<HTMLCanvasElement | null>(null)

const sceneStatus = ref<ViewmodelSceneStatus>('loading')
const statusDetail = ref('')
const viewportSize = ref({ width: 640, height: 360 })

let controller: ViewmodelSceneController | null = null
let resizeObserver: ResizeObserver | null = null

const clampedVm = computed(() => clampViewmodel(props.viewmodel))
const aspectSpec = computed(() => ASPECT_MODES[props.aspectMode] ?? ASPECT_MODES['16:9-native'])
const vfovDeg = computed(() => computeVFOV(clampedVm.value.fov))
const hfovDeg = computed(() => computeHFOV(vfovDeg.value, aspectSpec.value.gameRatio))

const isMirageBackground = computed(() => props.backgroundId === 'mirage')
const mirageSrc = computed(() => {
  const entry = VIEWMODEL_MAP_BACKGROUNDS.find((bg) => bg.id === 'mirage')
  return entry?.src ?? ''
})
const solidBgColor = computed(() => {
  const entry = VIEWMODEL_MAP_BACKGROUNDS.find((bg) => bg.kind === 'solid')
  return entry?.color ?? '#1e2229'
})

/**
 * 逻辑游戏视口（R_game 比例）在 16:9 舞台中的布局与投影后 X 轴拉伸：
 * - 宽度占外层 16:9 舞台的 R_game / (16/9)（4:3 为 75%，16:10 为 90%，16:9 为 100%）
 * - 拉伸模式在投影后的图像空间沿 X 轴缩放 S_x = R_display / R_game，绝不改 camera.aspect
 * - 黑边模式保持 scaleX(1)，外层纯黑背景自然形成两侧黑边
 */
const stageStyle = computed<CSSProperties>(() => {
  const spec = aspectSpec.value
  const widthPercent = (spec.gameRatio / DISPLAY_RATIO_16_9) * 100
  return {
    width: `${widthPercent.toFixed(4)}%`,
    transform: spec.stretched ? `scaleX(${spec.stretchFactor.toFixed(6)})` : 'none',
    backgroundColor: isMirageBackground.value ? '#0f1116' : solidBgColor.value,
  }
})

const statusBadgeText = computed(() => {
  if (sceneStatus.value === 'glb') return '3D 模型'
  if (sceneStatus.value === 'fallback') return '简化模型'
  return '加载中'
})

const showGhostBadge = computed(() => Boolean(props.showGhost && props.ghostViewmodel))

function computeLogicalGameSize(): { width: number; height: number } {
  const h = Math.max(1, Math.round(viewportSize.value.height))
  const w = Math.max(1, Math.round(h * aspectSpec.value.gameRatio))
  return { width: w, height: h }
}

function drawCrosshairShape(ctx: CanvasRenderingContext2D, shape: Shape, fill: string): void {
  ctx.fillStyle = fill
  ctx.strokeStyle = fill
  if (shape.kind === 'rect') {
    ctx.fillRect(Math.round(shape.x), Math.round(shape.y), Math.round(shape.w), Math.round(shape.h))
    return
  }
  if (shape.kind === 'ring') {
    ctx.beginPath()
    ctx.lineWidth = Math.max(1, Math.round(shape.lineWidth))
    ctx.arc(shape.cx, shape.cy, Math.max(0.5, shape.radius), 0, Math.PI * 2)
    ctx.stroke()
    return
  }
  ctx.beginPath()
  ctx.lineWidth = Math.max(1, Math.round(shape.lineWidth))
  ctx.arc(shape.cx, shape.cy, Math.max(0.5, shape.radius), shape.start, shape.end)
  ctx.stroke()
}

function renderCrosshairOverlay(): void {
  const canvas = crosshairCanvasRef.value
  if (!canvas) return
  const { width, height } = computeLogicalGameSize()
  const dpr = window.devicePixelRatio || 1

  canvas.width = Math.max(1, Math.round(width * dpr))
  canvas.height = Math.max(1, Math.round(height * dpr))
  canvas.style.width = `${width}px`
  canvas.style.height = `${height}px`

  const ctx = canvas.getContext('2d')
  if (!ctx) return
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, width, height)

  if (!props.showCrosshair || !props.crosshair) return

  const refHeight = 1080
  const zoom = height / refHeight
  const geom = buildGeometry(props.crosshair, {
    viewSize: Math.min(width, height),
    zoom,
    currentHeight: refHeight,
    centerX: width / 2,
    centerY: height / 2,
  })

  const outlineColor = rgbaString(props.crosshair.outline_color)
  for (const s of geom.outlines) drawCrosshairShape(ctx, s, outlineColor)
  const fillColor = rgbaString(props.crosshair.color)
  for (const s of geom.fills) drawCrosshairShape(ctx, s, fillColor)
}

function syncViewportSize(): void {
  if (viewportRef.value) {
    const w = viewportRef.value.clientWidth || 640
    const h = viewportRef.value.clientHeight || Math.round(w / DISPLAY_RATIO_16_9)
    viewportSize.value = { width: w, height: h }
  }
  const logical = computeLogicalGameSize()
  controller?.resize(logical.width, logical.height)
  renderCrosshairOverlay()
}

onMounted(() => {
  if (viewportRef.value) {
    const w = viewportRef.value.clientWidth || 640
    const h = viewportRef.value.clientHeight || Math.round(w / DISPLAY_RATIO_16_9)
    viewportSize.value = { width: w, height: h }

    if (typeof ResizeObserver !== 'undefined') {
      resizeObserver = new ResizeObserver((entries) => {
        const rect = entries[0]?.contentRect
        if (!rect || rect.width <= 0 || rect.height <= 0) return
        viewportSize.value = {
          width: Math.round(rect.width),
          height: Math.round(rect.height),
        }
        const logical = computeLogicalGameSize()
        controller?.resize(logical.width, logical.height)
        renderCrosshairOverlay()
      })
      resizeObserver.observe(viewportRef.value)
    }
  }

  if (webglHostRef.value) {
    const factory = props.sceneFactory ?? createViewmodelSceneController
    controller = factory({
      container: webglHostRef.value,
      initialState: {
        viewmodel: props.viewmodel,
        aspectMode: props.aspectMode,
        ghostViewmodel: props.ghostViewmodel,
        showGhost: props.showGhost,
        weaponId: props.weaponId,
      },
      onStatusChange: (status, detail) => {
        sceneStatus.value = status
        statusDetail.value = detail ?? ''
        emit('status-change', status, detail)
      },
    })
    const logical = computeLogicalGameSize()
    controller.resize(logical.width, logical.height)
  }

  renderCrosshairOverlay()
})

watch(
  () => [props.viewmodel, props.aspectMode, props.ghostViewmodel, props.showGhost, props.weaponId] as const,
  () => {
    controller?.update({
      viewmodel: props.viewmodel,
      aspectMode: props.aspectMode,
      ghostViewmodel: props.ghostViewmodel,
      showGhost: props.showGhost,
      weaponId: props.weaponId,
    })
  },
  { deep: true },
)

watch(
  () => props.aspectMode,
  () => {
    syncViewportSize()
  },
)

watch(
  () => [props.crosshair, props.showCrosshair, props.aspectMode] as const,
  () => {
    renderCrosshairOverlay()
  },
  { deep: true },
)

onUnmounted(() => {
  resizeObserver?.disconnect()
  resizeObserver = null
  controller?.dispose()
  controller = null
})
</script>

<template>
  <div
    ref="viewportRef"
    class="vm-viewport"
    :data-aspect-mode="aspectMode"
    :data-background="backgroundId"
    :data-status="sceneStatus"
    :data-left-handed="clampedVm.left_handed ? 'true' : 'false'"
  >
    <!-- 逻辑 R_game 视口：黑边模式居中留黑，拉伸模式投影后图像空间 scaleX(S_x) -->
    <div class="vm-stage" :style="stageStyle">
      <img
        v-if="isMirageBackground && mirageSrc"
        class="vm-bg-image"
        :src="mirageSrc"
        alt="Mirage 16:9 竞技地图底图"
        draggable="false"
      />
      <div v-else class="vm-bg-solid" :style="{ backgroundColor: solidBgColor }" />

      <div ref="webglHostRef" class="vm-webgl-layer" />

      <canvas
        v-show="showCrosshair && Boolean(crosshair)"
        ref="crosshairCanvasRef"
        class="vm-crosshair-layer"
      />
    </div>

    <!-- 左上角克制的工程参数角标 -->
    <div class="vm-hud-left">
      <span class="vm-chip vm-chip-mode">{{ aspectSpec.label }}</span>
      <span class="vm-chip mono-font">VFOV {{ vfovDeg.toFixed(1) }}°</span>
      <span class="vm-chip mono-font">HFOV {{ hfovDeg.toFixed(1) }}°</span>
      <span class="vm-chip mono-font">Sx {{ aspectSpec.stretchFactor.toFixed(2) }}×</span>
      <span class="vm-chip vm-chip-status" :data-state="sceneStatus">{{ statusBadgeText }}</span>
      <span v-if="showGhostBadge" class="vm-chip vm-chip-ghost">A/B 虚影</span>
    </div>

    <!-- 右上角加载中 / 降级提示 -->
    <div v-if="sceneStatus === 'loading'" class="vm-hud-right">
      <span class="vm-notice vm-notice-loading">正在加载 3D 模型…</span>
    </div>
    <div v-else-if="sceneStatus === 'fallback'" class="vm-hud-right">
      <span class="vm-notice vm-notice-fallback" :title="statusDetail || '3D 模型加载失败，已切换简化预览'">
        3D 模型未加载，当前为简化预览
      </span>
    </div>
  </div>
</template>

<style scoped>
.vm-viewport {
  position: relative;
  width: 100%;
  aspect-ratio: 16 / 9;
  background: #0b0d11;
  border-radius: var(--radius-lg, 8px);
  border: 1px solid var(--stroke-2, rgba(255, 255, 255, 0.1));
  overflow: hidden;
  display: flex;
  align-items: center;
  justify-content: center;
  user-select: none;
}

.vm-stage {
  position: relative;
  height: 100%;
  flex-shrink: 0;
  transform-origin: center center;
  overflow: hidden;
}

.vm-bg-image,
.vm-bg-solid,
.vm-webgl-layer,
.vm-crosshair-layer {
  position: absolute;
  inset: 0;
  width: 100%;
  height: 100%;
}

.vm-bg-image {
  object-fit: cover;
  object-position: center;
  pointer-events: none;
  z-index: 1;
}

.vm-bg-solid {
  pointer-events: none;
  z-index: 1;
}

.vm-webgl-layer {
  z-index: 2;
  pointer-events: none;
}

.vm-crosshair-layer {
  z-index: 3;
  pointer-events: none;
}

.vm-hud-left {
  position: absolute;
  top: 10px;
  left: 10px;
  z-index: 5;
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 5px;
  pointer-events: none;
}

.vm-hud-right {
  position: absolute;
  top: 10px;
  right: 10px;
  z-index: 5;
  pointer-events: auto;
}

.vm-chip {
  display: inline-flex;
  align-items: center;
  padding: 2px 7px;
  border-radius: var(--radius-sm, 4px);
  background: rgba(15, 18, 24, 0.72);
  border: 1px solid rgba(255, 255, 255, 0.12);
  color: rgba(255, 255, 255, 0.86);
  font-size: 11px;
  line-height: 1.45;
  backdrop-filter: blur(6px);
}

.vm-chip-mode {
  color: #ffffff;
  font-weight: 500;
}

.vm-chip-status[data-state='glb'] {
  border-color: rgba(108, 203, 95, 0.35);
  color: #9be491;
}

.vm-chip-status[data-state='fallback'] {
  border-color: rgba(252, 225, 0, 0.35);
  color: #fce100;
}

.vm-chip-ghost {
  border-color: rgba(96, 205, 255, 0.4);
  background: rgba(14, 165, 233, 0.22);
  color: #bae6fd;
}

.vm-notice {
  display: inline-flex;
  align-items: center;
  padding: 3px 9px;
  border-radius: var(--radius-sm, 4px);
  font-size: 11px;
  line-height: 1.45;
  backdrop-filter: blur(6px);
}

.vm-notice-loading {
  background: rgba(15, 18, 24, 0.78);
  border: 1px solid rgba(96, 205, 255, 0.35);
  color: #bae6fd;
}

.vm-notice-fallback {
  background: rgba(36, 30, 12, 0.82);
  border: 1px solid rgba(252, 225, 0, 0.36);
  color: #fce100;
}

.mono-font {
  font-family: var(--font-mono, Consolas, monospace);
}
</style>
