<script setup lang="ts">
import { computed, defineAsyncComponent, onUnmounted, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import type { Crosshair, ViewmodelPreset, ViewmodelWriteReport } from '../types'
import { ASPECT_MODES, VIEWMODEL_LIMITS, type AspectModeKey } from '../utils/viewmodelProjection'
import { formatViewmodelWriteReport, useViewmodel } from '../composables/useViewmodel'
import { useEscapeHandler } from '../utils/modalStack'
import { useFocusTrap } from '../utils/a11y'
import { setWindowFullscreen } from '../utils/wails'

/**
 * 懒加载 Three.js 3D 持枪视角画布：
 * 让 three 依赖自动拆入独立异步 chunk，不拖慢主工作台首屏加载。
 */
const AsyncViewmodelCanvas = defineAsyncComponent(() => import('./ViewmodelCanvas.vue'))

const props = withDefaults(
  defineProps<{
    visible: boolean
    accountId: string
    username?: string
    videoSettings?: Record<string, string> | null
    crosshair?: Crosshair | null
  }>(),
  {
    username: '',
    videoSettings: null,
    crosshair: null,
  },
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'saved', report: ViewmodelWriteReport): void
}>()

const {
  loading,
  saving,
  exporting,
  loaded,
  draft,
  isDirty,
  ghostViewmodel,
  showGhost,
  aspectMode,
  showCrosshair,
  hiddenBuiltinPresets,
  officialPresets,
  proPresets,
  userPresets,
  sourceLabel,
  fromAutoexec,
  consoleCommands,
  load,
  initAspectFromVideoSettings,
  resetDraft,
  updateDraft,
  pinGhost,
  clearGhost,
  loadPresets,
  applyPreset,
  saveUserPreset,
  deleteUserPreset,
  hideBuiltinPreset,
  restoreBuiltinPresets,
  copyCommands,
  exportCfg,
  saveToAutoexec,
} = useViewmodel()

const aspectModeList = Object.values(ASPECT_MODES)

const showSavePreset = ref(false)
const presetName = ref('')
const toastMsg = ref('')
const toastType = ref<'success' | 'error'>('success')
const isFullscreen = ref(false)
const fullscreenHudCollapsed = ref(false)
let toastTimer: number | undefined

async function enterFullscreen() {
  if (isFullscreen.value) return
  isFullscreen.value = true
  fullscreenHudCollapsed.value = false
  await setWindowFullscreen(true)
}

async function exitFullscreen() {
  if (!isFullscreen.value) return
  isFullscreen.value = false
  fullscreenHudCollapsed.value = false
  await setWindowFullscreen(false)
}

function toggleFullscreen() {
  if (isFullscreen.value) {
    void exitFullscreen()
  } else {
    void enterFullscreen()
  }
}

function showToast(msg: string, type: 'success' | 'error' = 'success') {
  toastMsg.value = msg
  toastType.value = type
  if (toastTimer) window.clearTimeout(toastTimer)
  toastTimer = window.setTimeout(() => {
    toastMsg.value = ''
  }, 4000)
}

function fieldSourceLabel(convarKey: string): string {
  const src = loaded.value?.sources?.[convarKey]
  if (src === 'autoexec') return 'autoexec'
  if (src === 'user_convars' || src === 'machine_convars') return '本地'
  return '默认'
}

const isLeftHanded = computed(() => draft.value.left_handed)

function onNumberInput(field: 'fov' | 'offset_x' | 'offset_y' | 'offset_z', raw: string) {
  const num = Number(raw)
  if (!Number.isFinite(num)) return
  updateDraft({ [field]: num })
}

const LIMIT_KEY_MAP = {
  fov: 'fov',
  offset_x: 'x',
  offset_y: 'y',
  offset_z: 'z',
} as const

function onNumericFieldInput(field: 'fov' | 'offset_x' | 'offset_y' | 'offset_z', e: Event) {
  const el = e.target as HTMLInputElement
  if (el.value.trim() === '') return
  const num = Number(el.value)
  if (!Number.isFinite(num)) return
  const [min, max] = VIEWMODEL_LIMITS[LIMIT_KEY_MAP[field]]
  if (num < min || num > max) return
  updateDraft({ [field]: num })
}

function onNumericFieldCommit(field: 'fov' | 'offset_x' | 'offset_y' | 'offset_z', e: Event) {
  const el = e.target as HTMLInputElement
  const raw = Number(el.value)
  if (Number.isFinite(raw) && el.value.trim() !== '') {
    updateDraft({ [field]: raw })
  }
  el.value = String(draft.value[field])
}

function onSelectAspect(raw: string) {
  if (raw in ASPECT_MODES) {
    aspectMode.value = raw as AspectModeKey
  }
}

function handleApplyPreset(preset: ViewmodelPreset) {
  applyPreset(preset)
  showToast(`已套用预设「${preset.name}」`)
}

async function handleSaveUserPreset() {
  try {
    const saved = await saveUserPreset(presetName.value)
    presetName.value = ''
    showSavePreset.value = false
    showToast(`已保存预设「${saved.name}」`)
  } catch (err) {
    showToast((err as Error)?.message || String(err), 'error')
  }
}

async function handleDeleteUserPreset(preset: ViewmodelPreset) {
  try {
    await deleteUserPreset(preset.id)
    showToast(`已删除预设「${preset.name}」`)
  } catch (err) {
    showToast(`删除失败：${(err as Error)?.message || err}`, 'error')
  }
}

async function handleHideBuiltinPreset(preset: ViewmodelPreset) {
  try {
    await hideBuiltinPreset(preset.id)
    showToast(`已隐藏预设「${preset.name}」`)
  } catch (err) {
    showToast(`隐藏失败：${(err as Error)?.message || err}`, 'error')
  }
}

async function handleRestoreBuiltinPresets() {
  try {
    await restoreBuiltinPresets()
    showToast('已恢复全部内置职业选手预设')
  } catch (err) {
    showToast(`恢复失败：${(err as Error)?.message || err}`, 'error')
  }
}

function handlePinGhost() {
  pinGhost()
  showToast('已保存当前视角作为对比参考')
}

function handleResetDraft() {
  resetDraft()
  showToast('已重置为当前账号配置')
}

async function handleCopyCommands() {
  try {
    await copyCommands()
    showToast('已复制持枪视角控制台指令')
  } catch (err) {
    showToast(`复制失败：${(err as Error)?.message || err}`, 'error')
  }
}

async function handleExportCfg() {
  try {
    const path = await exportCfg()
    showToast(`已导出至 ${path}`)
  } catch (err) {
    showToast(`导出失败：${(err as Error)?.message || err}`, 'error')
  }
}

async function handleSaveToAutoexec() {
  try {
    const report = await saveToAutoexec()
    const summary = formatViewmodelWriteReport(report)
    showToast(`已写入 autoexec.cfg（${summary}）`)
    emit('saved', report)
  } catch (err) {
    showToast(`写入失败：${(err as Error)?.message || err}`, 'error')
  }
}

function close() {
  if (isFullscreen.value) {
    void exitFullscreen()
  }
  emit('close')
}

const dialogRef = ref<HTMLElement | null>(null)
useFocusTrap(
  computed(() => props.visible),
  dialogRef
)

useEscapeHandler(
  computed(() => props.visible),
  () => {
    if (isFullscreen.value) {
      void exitFullscreen()
    } else {
      close()
    }
  }
)

function handleKeydown(e: KeyboardEvent) {
  if (!props.visible) return
  if (e.key === 'F11') {
    e.preventDefault()
    toggleFullscreen()
  }
}

watch(
  () => props.visible,
  async (open) => {
    if (open) {
      window.addEventListener('keydown', handleKeydown)
      toastMsg.value = ''
      showSavePreset.value = false
      presetName.value = ''
      clearGhost()
      initAspectFromVideoSettings(props.videoSettings)
      await Promise.all([load(props.accountId), loadPresets()])
    } else {
      if (isFullscreen.value) {
        void exitFullscreen()
      }
      window.removeEventListener('keydown', handleKeydown)
    }
  },
  { immediate: true },
)

onUnmounted(() => {
  if (isFullscreen.value) {
    void exitFullscreen()
  }
  window.removeEventListener('keydown', handleKeydown)
  if (toastTimer) window.clearTimeout(toastTimer)
})
</script>

<template>
  <div v-if="visible" class="modal-backdrop" :class="{ 'is-fullscreen-backdrop': isFullscreen }" @click.self="close">
    <div
      ref="dialogRef"
      class="winui-dialog"
      :class="{ 'is-fullscreen': isFullscreen }"
      role="dialog"
      aria-modal="true"
      aria-labelledby="viewmodel-dialog-title"
      tabindex="-1"
    >
      <div class="dialog-header">
        <div class="header-left">
          <div class="header-icon-box">
            <SvgIcon name="eye" :size="17" />
          </div>
          <div class="header-titles">
            <div class="header-title-row">
              <h3 id="viewmodel-dialog-title" class="modal-title">持枪视角</h3>
              <span class="user-badge mono-font">{{ username || '未选择账号' }}</span>
              <span class="scope-badge">实时预览</span>
            </div>
            <p class="modal-subtitle">
              写入 game/csgo/cfg/autoexec.cfg
            </p>
          </div>
        </div>
        <div class="header-right">
          <span class="status-chip" :class="{ accent: fromAutoexec }">
            <SvgIcon :name="fromAutoexec ? 'check' : 'info'" :size="11" />
            <span v-if="loading">读取中…</span>
            <span v-else>{{ sourceLabel || '游戏默认' }}</span>
          </span>
          <button type="button" class="winui-close-btn" title="关闭 (Esc)" @click="close">
            <SvgIcon name="close" :size="14" />
          </button>
        </div>
      </div>

      <transition name="toast-fade">
        <div v-if="toastMsg" class="toast-banner" :class="toastType">
          <SvgIcon :name="toastType === 'success' ? 'check' : 'alert-triangle'" :size="14" />
          <span>{{ toastMsg }}</span>
        </div>
      </transition>

      <div class="dialog-body">
        <!-- 左侧：16:9 3D 实时预览画布与快捷控制条 -->
        <section class="preview-column">
          <div class="preview-stage-wrap">
            <AsyncViewmodelCanvas
              :viewmodel="draft"
              :aspect-mode="aspectMode"
              background-id="mirage"
              :crosshair="crosshair"
              :ghost-viewmodel="ghostViewmodel"
              :show-ghost="showGhost"
              :show-crosshair="showCrosshair"
            />
          </div>

          <div class="preview-toolbar">
            <label class="toolbar-select-wrap" title="显示比例与拉伸模式">
              <span class="toolbar-label">比例</span>
              <select
                class="select-compact"
                :value="aspectMode"
                aria-label="显示比例与拉伸模式"
                @change="onSelectAspect(($event.target as HTMLSelectElement).value)"
              >
                <option v-for="mode in aspectModeList" :key="mode.key" :value="mode.key">
                  {{ mode.label }}
                </option>
              </select>
            </label>

            <div class="segmented" role="group" aria-label="持枪左右手">
              <button
                type="button"
                class="segment"
                :class="{ active: !isLeftHanded }"
                @click="updateDraft({ left_handed: false })"
              >
                右手
              </button>
              <button
                type="button"
                class="segment"
                :class="{ active: isLeftHanded }"
                @click="updateDraft({ left_handed: true })"
              >
                左手
              </button>
            </div>

            <button
              type="button"
              class="btn-toggle-chip"
              :class="{ active: showCrosshair }"
              title="在画面中心叠加当前账号的准星"
              @click="showCrosshair = !showCrosshair"
            >
              <span>叠加准星</span>
            </button>

            <div class="ghost-controls">
              <button
                type="button"
                class="btn-toggle-chip"
                title="锁定当前持枪位置为半透明虚影，拖动滑杆对比位移"
                @click="handlePinGhost"
              >
                <span>锁定对比虚影</span>
              </button>
              <button
                v-if="ghostViewmodel"
                type="button"
                class="btn-toggle-chip"
                :class="{ active: showGhost }"
                @click="showGhost = !showGhost"
              >
                <span>{{ showGhost ? '虚影开' : '虚影关' }}</span>
              </button>
              <button
                v-if="ghostViewmodel"
                type="button"
                class="btn-icon-chip"
                title="清除对比虚影"
                @click="clearGhost"
              >
                <SvgIcon name="close" :size="11" />
              </button>
            </div>

            <button
              type="button"
              class="btn-toggle-chip btn-fullscreen-trigger"
              title="铺满整块显示器直观预览 1:1 比例变化 (F11)"
              @click="enterFullscreen"
            >
              <svg width="12" height="12" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
                <path d="M2 6V2h4M10 2h4v4M14 10v4h-4M6 14H2v-4" />
              </svg>
              <span>全屏预览</span>
            </button>
          </div>

          <div v-if="isFullscreen" class="fullscreen-hud">
            <div class="fullscreen-hud-bar">
              <div class="fullscreen-hud-left">
                <label class="toolbar-select-wrap">
                  <span class="toolbar-label">比例</span>
                  <select
                    class="select-compact"
                    :value="aspectMode"
                    aria-label="全屏显示比例与拉伸模式"
                    @change="onSelectAspect(($event.target as HTMLSelectElement).value)"
                  >
                    <option v-for="mode in aspectModeList" :key="mode.key" :value="mode.key">
                      {{ mode.label }}
                    </option>
                  </select>
                </label>

                <div class="segmented" role="group" aria-label="全屏持枪左右手">
                  <button
                    type="button"
                    class="segment"
                    :class="{ active: !isLeftHanded }"
                    @click="updateDraft({ left_handed: false })"
                  >
                    右手
                  </button>
                  <button
                    type="button"
                    class="segment"
                    :class="{ active: isLeftHanded }"
                    @click="updateDraft({ left_handed: true })"
                  >
                    左手
                  </button>
                </div>

                <button
                  type="button"
                  class="btn-toggle-chip"
                  :class="{ active: showCrosshair }"
                  @click="showCrosshair = !showCrosshair"
                >
                  <span>叠加准星</span>
                </button>

                <button
                  type="button"
                  class="btn-toggle-chip"
                  @click="handlePinGhost"
                >
                  <span>锁定对比虚影</span>
                </button>
                <button
                  v-if="ghostViewmodel"
                  type="button"
                  class="btn-toggle-chip"
                  :class="{ active: showGhost }"
                  @click="showGhost = !showGhost"
                >
                  <span>{{ showGhost ? '虚影开' : '虚影关' }}</span>
                </button>
              </div>

              <div class="fullscreen-hud-right">
                <button
                  type="button"
                  class="btn-toggle-chip"
                  @click="fullscreenHudCollapsed = !fullscreenHudCollapsed"
                >
                  <span>{{ fullscreenHudCollapsed ? '展开调参' : '收起调参' }}</span>
                </button>
                <button
                  type="button"
                  class="btn btn-primary btn-sm"
                  @click="exitFullscreen"
                >
                  <span>退出全屏 (Esc)</span>
                </button>
              </div>
            </div>

            <div v-if="!fullscreenHudCollapsed" class="fullscreen-hud-sliders">
              <div class="hud-slider-item">
                <div class="hud-slider-label">
                  <span>FOV</span>
                  <span class="mono-font">{{ draft.fov }}</span>
                </div>
                <input
                  type="range"
                  class="winui-range"
                  :min="VIEWMODEL_LIMITS.fov[0]"
                  :max="VIEWMODEL_LIMITS.fov[1]"
                  step="0.5"
                  :value="draft.fov"
                  aria-label="全屏 viewmodel_fov 滑杆"
                  @input="onNumberInput('fov', ($event.target as HTMLInputElement).value)"
                />
              </div>

              <div class="hud-slider-item">
                <div class="hud-slider-label">
                  <span>X (左右)</span>
                  <span class="mono-font">{{ draft.offset_x }}</span>
                </div>
                <input
                  type="range"
                  class="winui-range"
                  :min="VIEWMODEL_LIMITS.x[0]"
                  :max="VIEWMODEL_LIMITS.x[1]"
                  step="0.1"
                  :value="draft.offset_x"
                  aria-label="全屏 viewmodel_offset_x 滑杆"
                  @input="onNumberInput('offset_x', ($event.target as HTMLInputElement).value)"
                />
              </div>

              <div class="hud-slider-item">
                <div class="hud-slider-label">
                  <span>Y (前后)</span>
                  <span class="mono-font">{{ draft.offset_y }}</span>
                </div>
                <input
                  type="range"
                  class="winui-range"
                  :min="VIEWMODEL_LIMITS.y[0]"
                  :max="VIEWMODEL_LIMITS.y[1]"
                  step="0.1"
                  :value="draft.offset_y"
                  aria-label="全屏 viewmodel_offset_y 滑杆"
                  @input="onNumberInput('offset_y', ($event.target as HTMLInputElement).value)"
                />
              </div>

              <div class="hud-slider-item">
                <div class="hud-slider-label">
                  <span>Z (上下)</span>
                  <span class="mono-font">{{ draft.offset_z }}</span>
                </div>
                <input
                  type="range"
                  class="winui-range"
                  :min="VIEWMODEL_LIMITS.z[0]"
                  :max="VIEWMODEL_LIMITS.z[1]"
                  step="0.1"
                  :value="draft.offset_z"
                  aria-label="全屏 viewmodel_offset_z 滑杆"
                  @input="onNumberInput('offset_z', ($event.target as HTMLInputElement).value)"
                />
              </div>
            </div>
          </div>

          <div class="command-preview-strip">
            <span class="command-preview-label">控制台指令</span>
            <pre class="command-preview-code mono-font">{{ consoleCommands }}</pre>
          </div>
        </section>

        <!-- 右侧：四轴参数滑杆 + 官方 / 职业 / 用户预设 -->
        <section class="controls-column">
          <div class="param-group">
            <div class="group-head">
              <h4 class="group-title">持枪视角参数</h4>
              <span class="group-meta mono-font">cl_prefer_lefthanded {{ isLeftHanded ? 1 : 0 }}</span>
            </div>

            <!-- FOV -->
            <div class="slider-row">
              <div class="slider-head">
                <span class="slider-label">视野角度 <code class="convar-key">viewmodel_fov</code></span>
                <span class="source-pill">{{ fieldSourceLabel('viewmodel_fov') }}</span>
              </div>
              <div class="slider-inputs">
                <input
                  type="range"
                  class="winui-range"
                  :min="VIEWMODEL_LIMITS.fov[0]"
                  :max="VIEWMODEL_LIMITS.fov[1]"
                  step="0.5"
                  :value="draft.fov"
                  aria-label="viewmodel_fov 滑杆"
                  @input="onNumberInput('fov', ($event.target as HTMLInputElement).value)"
                />
                <input
                  type="number"
                  class="num-input mono-font"
                  :min="VIEWMODEL_LIMITS.fov[0]"
                  :max="VIEWMODEL_LIMITS.fov[1]"
                  step="0.5"
                  :value="draft.fov"
                  aria-label="viewmodel_fov 数值"
                  @input="onNumericFieldInput('fov', $event)"
                  @change="onNumericFieldCommit('fov', $event)"
                  @blur="onNumericFieldCommit('fov', $event)"
                />
              </div>
            </div>

            <!-- Offset X -->
            <div class="slider-row">
              <div class="slider-head">
                <span class="slider-label">水平偏移 <code class="convar-key">viewmodel_offset_x</code></span>
                <span class="source-pill">{{ fieldSourceLabel('viewmodel_offset_x') }}</span>
              </div>
              <div class="slider-inputs">
                <input
                  type="range"
                  class="winui-range"
                  :min="VIEWMODEL_LIMITS.x[0]"
                  :max="VIEWMODEL_LIMITS.x[1]"
                  step="0.1"
                  :value="draft.offset_x"
                  aria-label="viewmodel_offset_x 滑杆"
                  @input="onNumberInput('offset_x', ($event.target as HTMLInputElement).value)"
                />
                <input
                  type="number"
                  class="num-input mono-font"
                  :min="VIEWMODEL_LIMITS.x[0]"
                  :max="VIEWMODEL_LIMITS.x[1]"
                  step="0.1"
                  :value="draft.offset_x"
                  aria-label="viewmodel_offset_x 数值"
                  @input="onNumericFieldInput('offset_x', $event)"
                  @change="onNumericFieldCommit('offset_x', $event)"
                  @blur="onNumericFieldCommit('offset_x', $event)"
                />
              </div>
            </div>

            <!-- Offset Y -->
            <div class="slider-row">
              <div class="slider-head">
                <span class="slider-label">前后偏移 <code class="convar-key">viewmodel_offset_y</code></span>
                <span class="source-pill">{{ fieldSourceLabel('viewmodel_offset_y') }}</span>
              </div>
              <div class="slider-inputs">
                <input
                  type="range"
                  class="winui-range"
                  :min="VIEWMODEL_LIMITS.y[0]"
                  :max="VIEWMODEL_LIMITS.y[1]"
                  step="0.1"
                  :value="draft.offset_y"
                  aria-label="viewmodel_offset_y 滑杆"
                  @input="onNumberInput('offset_y', ($event.target as HTMLInputElement).value)"
                />
                <input
                  type="number"
                  class="num-input mono-font"
                  :min="VIEWMODEL_LIMITS.y[0]"
                  :max="VIEWMODEL_LIMITS.y[1]"
                  step="0.1"
                  :value="draft.offset_y"
                  aria-label="viewmodel_offset_y 数值"
                  @input="onNumericFieldInput('offset_y', $event)"
                  @change="onNumericFieldCommit('offset_y', $event)"
                  @blur="onNumericFieldCommit('offset_y', $event)"
                />
              </div>
            </div>

            <!-- Offset Z -->
            <div class="slider-row">
              <div class="slider-head">
                <span class="slider-label">上下偏移 <code class="convar-key">viewmodel_offset_z</code></span>
                <span class="source-pill">{{ fieldSourceLabel('viewmodel_offset_z') }}</span>
              </div>
              <div class="slider-inputs">
                <input
                  type="range"
                  class="winui-range"
                  :min="VIEWMODEL_LIMITS.z[0]"
                  :max="VIEWMODEL_LIMITS.z[1]"
                  step="0.1"
                  :value="draft.offset_z"
                  aria-label="viewmodel_offset_z 滑杆"
                  @input="onNumberInput('offset_z', ($event.target as HTMLInputElement).value)"
                />
                <input
                  type="number"
                  class="num-input mono-font"
                  :min="VIEWMODEL_LIMITS.z[0]"
                  :max="VIEWMODEL_LIMITS.z[1]"
                  step="0.1"
                  :value="draft.offset_z"
                  aria-label="viewmodel_offset_z 数值"
                  @input="onNumericFieldInput('offset_z', $event)"
                  @change="onNumericFieldCommit('offset_z', $event)"
                  @blur="onNumericFieldCommit('offset_z', $event)"
                />
              </div>
            </div>
          </div>

          <!-- 官方三档预设 -->
          <div class="param-group">
            <div class="group-head">
              <h4 class="group-title">CS2 官方预设</h4>
            </div>
            <div class="preset-grid">
              <div v-for="p in officialPresets" :key="p.id" class="preset-chip" :title="p.note">
                <button type="button" class="preset-apply" @click="handleApplyPreset(p)">
                  {{ p.name }}
                </button>
              </div>
            </div>
          </div>

          <!-- 职业选手预设 -->
          <div class="param-group">
            <div class="group-head">
              <h4 class="group-title">职业选手预设</h4>
              <button
                v-if="hiddenBuiltinPresets.length > 0"
                type="button"
                class="btn-link"
                @click="handleRestoreBuiltinPresets"
              >
                恢复全部隐藏 ({{ hiddenBuiltinPresets.length }})
              </button>
            </div>
            <div class="preset-grid">
              <div v-for="p in proPresets" :key="p.id" class="preset-chip" :title="p.note">
                <button type="button" class="preset-apply" @click="handleApplyPreset(p)">
                  {{ p.name }}
                </button>
                <button
                  type="button"
                  class="preset-action"
                  :title="`隐藏 ${p.name}`"
                  @click.stop="handleHideBuiltinPreset(p)"
                >
                  <SvgIcon name="close" :size="9" />
                </button>
              </div>
              <span v-if="!proPresets.length" class="group-hint">职业选手预设已全部隐藏</span>
            </div>
          </div>

          <!-- 用户自定义预设 -->
          <div class="param-group">
            <div class="group-head">
              <h4 class="group-title">我的预设</h4>
              <button type="button" class="btn-link" @click="showSavePreset = !showSavePreset">
                {{ showSavePreset ? '收起' : '存为预设' }}
              </button>
            </div>
            <div v-if="showSavePreset" class="save-preset-row">
              <input
                v-model="presetName"
                class="input-control"
                placeholder="输入预设名称"
                maxlength="40"
                @keyup.enter="handleSaveUserPreset"
              />
              <button type="button" class="btn btn-primary btn-sm" @click="handleSaveUserPreset">
                保存
              </button>
            </div>
            <div class="preset-grid">
              <div v-for="p in userPresets" :key="p.id" class="preset-chip" :title="p.note">
                <button type="button" class="preset-apply" @click="handleApplyPreset(p)">
                  {{ p.name }}
                </button>
                <button
                  type="button"
                  class="preset-action danger"
                  :title="`删除 ${p.name}`"
                  @click.stop="handleDeleteUserPreset(p)"
                >
                  <SvgIcon name="trash" :size="9" />
                </button>
              </div>
              <span v-if="!userPresets.length" class="group-hint">还没有自定义预设</span>
            </div>
          </div>
        </section>
      </div>

      <div class="dialog-footer">
        <div class="footer-left">
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="!isDirty || loading"
            title="恢复为打开弹窗时当前账号的持枪视角配置"
            @click="handleResetDraft"
          >
            <SvgIcon name="refresh" :size="13" />
            <span>重置为当前账号配置</span>
          </button>
          <button type="button" class="btn btn-secondary" @click="handleCopyCommands">
            <SvgIcon name="terminal" :size="13" />
            <span>复制控制台指令</span>
          </button>
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="exporting"
            @click="handleExportCfg"
          >
            <SvgIcon name="download" :size="13" />
            <span>导出 viewmodel.cfg</span>
          </button>
        </div>
        <div class="footer-right">
          <button type="button" class="btn btn-secondary" @click="close">关闭</button>
          <button
            type="button"
            class="btn btn-primary"
            :disabled="saving || loading"
            @click="handleSaveToAutoexec"
          >
            <span>{{ saving ? '写入中…' : '写入 autoexec.cfg' }}</span>
          </button>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.modal-backdrop {
  position: fixed;
  inset: 0;
  background-color: rgba(10, 12, 16, 0.72);
  backdrop-filter: blur(8px);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1400;
  padding: 16px;
}

.winui-dialog {
  position: relative;
  display: flex;
  flex-direction: column;
  width: clamp(1020px, 94vw, 1760px);
  max-width: calc(100vw - 24px);
  max-height: calc(100vh - 24px);
  background-color: var(--bg-surface, #262626);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg, 8px);
  box-shadow: var(--shadow-dialog, 0 16px 32px rgba(0, 0, 0, 0.36));
  overflow: hidden;
  animation: dialog-pop 0.18s cubic-bezier(0, 0, 0, 1);
}

@keyframes dialog-pop {
  from {
    opacity: 0;
    transform: scale(0.97);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}

.dialog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 18px;
  border-bottom: 1px solid var(--border-color);
  background: var(--surface-1);
  flex-shrink: 0;
}

.header-left {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.header-icon-box {
  width: 34px;
  height: 34px;
  border-radius: var(--radius-md, 6px);
  background: var(--accent-subtle, rgba(0, 120, 212, 0.12));
  border: 1px solid var(--tone-accent-mid);
  color: var(--accent, #0078d4);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.header-titles {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.header-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.modal-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  letter-spacing: -0.2px;
}

.modal-subtitle {
  font-size: 11.5px;
  color: var(--color-text-muted);
  margin: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.user-badge,
.scope-badge {
  display: inline-flex;
  align-items: center;
  padding: 1px 7px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  font-size: 10.5px;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.scope-badge {
  color: var(--accent-light);
  background: var(--tone-info-weak);
  border-color: var(--tone-info-stroke);
}

.header-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.status-chip {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  border-radius: var(--radius-pill);
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  font-size: 10.5px;
  color: var(--color-text-muted);
  white-space: nowrap;
}

.status-chip.accent {
  color: #b6e8af;
  background: var(--status-success-fill);
  border-color: var(--status-success-stroke);
}

.winui-close-btn {
  width: 30px;
  height: 30px;
  display: flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  cursor: pointer;
}

.winui-close-btn:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

.toast-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 8px 18px 0;
  padding: 7px 12px;
  border-radius: var(--radius-control);
  font-size: 12px;
  flex-shrink: 0;
}

.toast-banner.success {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
}

.toast-banner.error {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
}

.dialog-body {
  display: grid;
  grid-template-columns: minmax(0, 1fr) 340px;
  gap: 16px;
  padding: 14px 18px 20px;
  flex: 1 1 auto;
  overflow-y: auto;
  min-height: 0;
  align-items: start;
}

.preview-column {
  display: flex;
  flex-direction: column;
  gap: 10px;
  min-width: 0;
}

.preview-stage-wrap {
  width: 100%;
  border-radius: var(--radius-md, 6px);
  overflow: hidden;
  border: 1px solid var(--border-color);
  background: #0a0c10;
}

.preview-toolbar {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px;
}

.toolbar-select-wrap {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--color-text-secondary);
}

.toolbar-label {
  white-space: nowrap;
}

.select-compact {
  height: 26px;
  padding: 0 8px;
  border-radius: var(--radius-control);
  border: 1px solid var(--stroke-1);
  background: var(--surface-2);
  color: var(--color-text);
  font-size: 11.5px;
}

.segmented {
  display: inline-flex;
  border: 1px solid var(--stroke-1);
  border-radius: var(--radius-control);
  overflow: hidden;
  background: var(--surface-2);
}

.segment {
  height: 26px;
  padding: 0 9px;
  border: none;
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 11.5px;
  cursor: pointer;
}

.segment.active {
  background: var(--accent, #0078d4);
  color: #ffffff;
}

.ghost-controls {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.btn-toggle-chip,
.btn-icon-chip {
  height: 26px;
  padding: 0 9px;
  border-radius: var(--radius-control);
  border: 1px solid var(--stroke-1);
  background: var(--surface-2);
  color: var(--color-text-secondary);
  font-size: 11.5px;
  display: inline-flex;
  align-items: center;
  gap: 4px;
  cursor: pointer;
}

.btn-toggle-chip.active {
  border-color: var(--accent, #0078d4);
  background: var(--accent-subtle, rgba(0, 120, 212, 0.16));
  color: var(--color-text);
}

.btn-icon-chip {
  padding: 0 7px;
}

.command-preview-strip {
  display: flex;
  flex-direction: column;
  align-items: stretch;
  gap: 6px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  border: 1px solid var(--border-color);
  background: rgba(0, 0, 0, 0.24);
  font-size: 11px;
}

.command-preview-label {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.command-preview-code {
  margin: 0;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
  word-break: break-word;
  line-height: 1.5;
}

.controls-column {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}

.param-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding: 10px 12px;
  border-radius: var(--radius-md, 6px);
  border: 1px solid var(--border-color);
  background: var(--surface-1);
}

.group-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.group-title {
  margin: 0;
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text);
}

.group-meta {
  font-size: 11px;
  color: var(--color-text-muted);
}

.slider-row {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.slider-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 11.5px;
}

.slider-label {
  color: var(--color-text-secondary);
}

.convar-key {
  margin-left: 4px;
  font-size: 10.5px;
  color: var(--color-text-muted);
}

.source-pill {
  font-size: 10px;
  padding: 0 6px;
  height: 18px;
  line-height: 18px;
  border-radius: var(--radius-pill);
  background: var(--surface-3);
  color: var(--color-text-muted);
}

.slider-inputs {
  display: grid;
  grid-template-columns: 1fr 72px;
  gap: 8px;
  align-items: center;
}

.winui-range {
  width: 100%;
  accent-color: var(--accent, #0078d4);
}

.num-input {
  height: 26px;
  padding: 0 6px;
  border-radius: var(--radius-control);
  border: 1px solid var(--stroke-1);
  background: var(--surface-2);
  color: var(--color-text);
  font-size: 12px;
  text-align: right;
}

.preset-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.preset-chip {
  display: inline-flex;
  align-items: center;
  border-radius: var(--radius-control);
  border: 1px solid var(--stroke-1);
  background: var(--surface-2);
  overflow: hidden;
}

.preset-apply {
  height: 26px;
  padding: 0 9px;
  border: none;
  background: transparent;
  color: var(--color-text);
  font-size: 11.5px;
  cursor: pointer;
}

.preset-apply:hover {
  background: var(--surface-4);
}

.preset-action {
  height: 26px;
  width: 22px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-left: 1px solid var(--stroke-1);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
}

.preset-action:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

.preset-action.danger:hover {
  color: var(--level-error);
}

.save-preset-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.input-control {
  flex: 1;
  height: 28px;
  padding: 0 8px;
  border-radius: var(--radius-control);
  border: 1px solid var(--stroke-1);
  background: var(--surface-2);
  color: var(--color-text);
  font-size: 12px;
}

.btn-link {
  border: none;
  background: transparent;
  color: var(--accent-light, #60cdff);
  font-size: 11.5px;
  cursor: pointer;
  padding: 0;
}

.btn-link:hover {
  text-decoration: underline;
}

.group-hint {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.modal-backdrop.is-fullscreen-backdrop {
  padding: 0;
  background-color: #05070a;
  backdrop-filter: none;
}

.winui-dialog.is-fullscreen {
  position: fixed;
  inset: 0;
  width: 100vw;
  height: 100vh;
  max-width: none;
  max-height: none;
  border: none;
  border-radius: 0;
  background-color: #05070a;
  box-shadow: none;
  animation: none;
}

.winui-dialog.is-fullscreen .dialog-header,
.winui-dialog.is-fullscreen .dialog-footer,
.winui-dialog.is-fullscreen .controls-column,
.winui-dialog.is-fullscreen .preview-toolbar,
.winui-dialog.is-fullscreen .command-preview-strip {
  display: none;
}

.winui-dialog.is-fullscreen .dialog-body {
  display: flex;
  flex: 1;
  padding: 0;
  overflow: hidden;
  align-items: center;
  justify-content: center;
  background: #05070a;
}

.winui-dialog.is-fullscreen .preview-column {
  width: 100%;
  height: 100%;
  align-items: center;
  justify-content: center;
  position: relative;
}

.winui-dialog.is-fullscreen .preview-stage-wrap {
  width: min(100vw, calc(100vh * 16 / 9));
  border: none;
  border-radius: 0;
}

.btn-fullscreen-trigger {
  margin-left: auto;
}

.fullscreen-hud {
  position: fixed;
  left: 50%;
  bottom: 18px;
  transform: translateX(-50%);
  width: min(920px, calc(100vw - 32px));
  padding: 10px 14px;
  border-radius: 8px;
  border: 1px solid rgba(255, 255, 255, 0.14);
  background: rgba(15, 18, 24, 0.84);
  backdrop-filter: blur(12px);
  box-shadow: 0 10px 30px rgba(0, 0, 0, 0.48);
  z-index: 1500;
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.fullscreen-hud-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  flex-wrap: wrap;
}

.fullscreen-hud-left,
.fullscreen-hud-right {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.fullscreen-hud-sliders {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 12px;
  padding-top: 8px;
  border-top: 1px solid rgba(255, 255, 255, 0.1);
}

.hud-slider-item {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.hud-slider-label {
  display: flex;
  align-items: center;
  justify-content: space-between;
  font-size: 11px;
  color: var(--color-text-secondary);
}

.dialog-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 12px 18px;
  border-top: 1px solid var(--border-color);
  background: var(--surface-1);
  flex-shrink: 0;
  flex-wrap: wrap;
}

.footer-left,
.footer-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.btn {
  height: 30px;
  padding: 0 12px;
  border-radius: var(--radius-control);
  border: 1px solid transparent;
  font-size: 12px;
  font-weight: 500;
  display: inline-flex;
  align-items: center;
  gap: 6px;
  cursor: pointer;
}

.btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn-sm {
  height: 28px;
  padding: 0 10px;
}

.btn-secondary {
  background: var(--surface-3);
  border-color: var(--stroke-1);
  color: var(--color-text);
}

.btn-secondary:hover:not(:disabled) {
  background: var(--surface-4);
}

.btn-primary {
  background: var(--accent, #0078d4);
  color: #ffffff;
}

.btn-primary:hover:not(:disabled) {
  filter: brightness(1.08);
}

@media (max-width: 900px) {
  .dialog-body {
    grid-template-columns: 1fr;
  }
}
</style>
