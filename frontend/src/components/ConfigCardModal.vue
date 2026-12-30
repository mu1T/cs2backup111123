<script setup lang="ts">
import { computed, nextTick, onUnmounted, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import type { ConfigProfile } from '../types'
import {
  buildConfigCardData,
  formatConfigCardText,
  renderConfigCardCanvas,
} from '../utils/configCard'
import { getCrosshairState, saveConfigCardFile } from '../utils/wails'
import { useEscapeHandler } from '../utils/modalStack'
import { useFocusTrap } from '../utils/a11y'

type CardViewMode = 'image' | 'plain' | 'markdown'

const props = withDefaults(
  defineProps<{
    visible: boolean
    playerName: string
    accountId?: string
    dpi: number
    profile: ConfigProfile | null
    videoResolutionText?: string
    videoRefreshRateText?: string
    crosshairShareCode?: string
    crosshairSummaryText?: string
    scriptCount?: number
  }>(),
  {
    accountId: '',
    videoResolutionText: '',
    videoRefreshRateText: '',
    crosshairShareCode: '',
    crosshairSummaryText: '',
    scriptCount: 0,
  },
)

const emit = defineEmits<{
  (e: 'close'): void
}>()

const modalContainerRef = ref<HTMLElement | null>(null)
const cardCanvasRef = ref<HTMLCanvasElement | null>(null)
const isOpen = computed(() => props.visible)
useEscapeHandler(isOpen, () => emit('close'))
useFocusTrap(isOpen, modalContainerRef)

const activeView = ref<CardViewMode>('image')
const hideAccountId = ref(true)
const fetchedShareCode = ref('')
const busyAction = ref<'copy-img' | 'save-png' | 'copy-txt' | 'save-md' | ''>('')
const feedbackMsg = ref('')
const feedbackType = ref<'success' | 'error'>('success')
let feedbackTimer: number | undefined

function showFeedback(msg: string, type: 'success' | 'error' = 'success') {
  feedbackMsg.value = msg
  feedbackType.value = type
  if (feedbackTimer) window.clearTimeout(feedbackTimer)
  feedbackTimer = window.setTimeout(() => {
    feedbackMsg.value = ''
  }, 4000)
}

onUnmounted(() => {
  if (feedbackTimer) window.clearTimeout(feedbackTimer)
})

const effectiveShareCode = computed(
  () => props.crosshairShareCode?.trim() || fetchedShareCode.value.trim(),
)

const cardData = computed(() =>
  buildConfigCardData({
    playerName: props.playerName,
    accountId: props.accountId,
    hideAccountId: hideAccountId.value,
    dpi: props.dpi,
    profile: props.profile,
    videoResolutionText: props.videoResolutionText,
    videoRefreshRateText: props.videoRefreshRateText,
    crosshairShareCode: effectiveShareCode.value,
    crosshairSummary: props.crosshairSummaryText,
    scriptCount: props.scriptCount,
  }),
)

const plainText = computed(() => formatConfigCardText(cardData.value, 'plain'))
const markdownText = computed(() => formatConfigCardText(cardData.value, 'markdown'))
const activeTextContent = computed(() =>
  activeView.value === 'markdown' ? markdownText.value : plainText.value,
)

function buildSuggestedFilename(ext: 'png' | 'md'): string {
  const safePlayer = (cardData.value.playerName || 'cs2-player')
    .replace(/[\\/:*?"<>|\s]+/g, '_')
    .slice(0, 32)
  return `CS2配置名片_${safePlayer}_${cardData.value.generatedDate}.${ext}`
}

function redrawPreviewCanvas() {
  if (!props.visible || activeView.value !== 'image') return
  const canvas = cardCanvasRef.value
  if (!canvas) return
  renderConfigCardCanvas(canvas, cardData.value)
}

function renderExportCanvas(): HTMLCanvasElement {
  if (cardCanvasRef.value && activeView.value === 'image') {
    renderConfigCardCanvas(cardCanvasRef.value, cardData.value)
    return cardCanvasRef.value
  }
  const offscreen = document.createElement('canvas')
  renderConfigCardCanvas(offscreen, cardData.value)
  return offscreen
}

watch(
  () => [props.visible, props.accountId] as const,
  async ([vis, acctId], prev) => {
    const accountChanged = prev && prev[1] !== acctId
    if (!vis || accountChanged) {
      fetchedShareCode.value = ''
      feedbackMsg.value = ''
      if (!vis) return
    }
    if (!props.crosshairShareCode?.trim() && acctId && acctId !== 'game_cfg') {
      try {
        const ch = await getCrosshairState(acctId)
        fetchedShareCode.value = ch?.share_code || ''
      } catch {
        fetchedShareCode.value = ''
      }
    }
    await nextTick()
    redrawPreviewCanvas()
  },
  { immediate: true },
)

watch([cardData, activeView], async () => {
  await nextTick()
  redrawPreviewCanvas()
})

async function handleCopyText() {
  if (busyAction.value) return
  busyAction.value = 'copy-txt'
  try {
    const text = activeTextContent.value
    if (navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else {
      throw new Error('当前环境不支持剪贴板写入')
    }
    showFeedback(
      activeView.value === 'markdown' ? '已复制 Markdown 清单到剪贴板' : '已复制文字清单，可直接发群',
      'success',
    )
  } catch (err) {
    showFeedback(err instanceof Error ? err.message : '复制失败', 'error')
  } finally {
    busyAction.value = ''
  }
}

async function handleCopyImage() {
  if (busyAction.value) return
  busyAction.value = 'copy-img'
  try {
    const canvas = renderExportCanvas()
    const blob = await new Promise<Blob | null>((resolve) => {
      if (typeof canvas.toBlob === 'function') {
        canvas.toBlob((b) => resolve(b), 'image/png')
      } else {
        resolve(null)
      }
    })
    if (!blob) {
      throw new Error('无法生成图片数据，请改用「保存 PNG」')
    }
    const ClipboardItemCtor = (globalThis as unknown as { ClipboardItem?: typeof ClipboardItem }).ClipboardItem
    if (!navigator.clipboard?.write || !ClipboardItemCtor) {
      throw new Error('当前环境不支持直接复制图片，请点右侧「保存 PNG」')
    }
    await navigator.clipboard.write([new ClipboardItemCtor({ 'image/png': blob })])
    showFeedback('已复制名片图片到剪贴板，可直接 Ctrl+V 粘贴发图', 'success')
  } catch (err) {
    showFeedback(
      err instanceof Error ? err.message : '复制图片失败，可改用「保存 PNG」',
      'error',
    )
  } finally {
    busyAction.value = ''
  }
}

async function handleSavePng() {
  if (busyAction.value) return
  busyAction.value = 'save-png'
  try {
    const canvas = renderExportCanvas()
    const dataUrl = canvas.toDataURL('image/png')
    const saved = await saveConfigCardFile(buildSuggestedFilename('png'), 'png', dataUrl)
    if (saved) {
      showFeedback(`已保存 PNG 名片：${saved}`, 'success')
    }
  } catch (err) {
    showFeedback(err instanceof Error ? err.message : String(err), 'error')
  } finally {
    busyAction.value = ''
  }
}

async function handleSaveMarkdown() {
  if (busyAction.value) return
  busyAction.value = 'save-md'
  try {
    const saved = await saveConfigCardFile(buildSuggestedFilename('md'), 'md', markdownText.value)
    if (saved) {
      showFeedback(`已导出 Markdown 清单：${saved}`, 'success')
    }
  } catch (err) {
    showFeedback(err instanceof Error ? err.message : String(err), 'error')
  } finally {
    busyAction.value = ''
  }
}
</script>

<template>
  <div v-if="visible" class="card-modal-backdrop" @click.self="emit('close')">
    <div
      ref="modalContainerRef"
      class="winui-dialog config-card-dialog"
      role="dialog"
      aria-modal="true"
      aria-labelledby="config-card-title"
      tabindex="-1"
      data-testid="config-card-modal"
    >
      <!-- Header -->
      <header class="winui-dialog-header">
        <div class="header-content">
          <div class="header-icon-box">
            <SvgIcon name="external-link" :size="18" />
          </div>
          <div class="header-titles">
            <h3 id="config-card-title" class="modal-title">我的 CS2 配置名片</h3>
            <p class="modal-subtitle">汇总分辨率、eDPI、准星分享码、持枪参数和常用键位，一键发群或保存</p>
          </div>
        </div>
        <button
          type="button"
          class="winui-close-btn"
          title="关闭 (Esc)"
          data-autofocus
          data-testid="btn-close-config-card"
          @click="emit('close')"
        >
          <SvgIcon name="close" :size="14" />
        </button>
      </header>

      <!-- Toolbar: Format Switch + Privacy Toggle -->
      <div class="card-toolbar">
        <div class="segmented-group" role="tablist" aria-label="名片预览格式">
          <button
            type="button"
            role="tab"
            :aria-selected="activeView === 'image'"
            class="seg-btn"
            :class="{ active: activeView === 'image' }"
            data-testid="card-tab-image"
            @click="activeView = 'image'"
          >
            图片名片
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="activeView === 'plain'"
            class="seg-btn"
            :class="{ active: activeView === 'plain' }"
            data-testid="card-tab-plain"
            @click="activeView = 'plain'"
          >
            纯文本清单
          </button>
          <button
            type="button"
            role="tab"
            :aria-selected="activeView === 'markdown'"
            class="seg-btn"
            :class="{ active: activeView === 'markdown' }"
            data-testid="card-tab-markdown"
            @click="activeView = 'markdown'"
          >
            Markdown
          </button>
        </div>

        <label class="privacy-toggle" data-testid="card-privacy-toggle">
          <input
            v-model="hideAccountId"
            type="checkbox"
            data-testid="card-hide-id-checkbox"
          />
          <span>隐藏 SteamID</span>
        </label>
      </div>

      <!-- Inline Feedback Banner -->
      <transition name="toast-fade">
        <div
          v-if="feedbackMsg"
          class="card-feedback"
          :class="feedbackType"
          data-testid="card-feedback-banner"
        >
          <SvgIcon :name="feedbackType === 'error' ? 'alert-triangle' : 'check'" :size="14" />
          <span>{{ feedbackMsg }}</span>
        </div>
      </transition>

      <!-- Preview Body -->
      <div class="card-preview-body">
        <div v-if="activeView === 'image'" class="canvas-stage">
          <canvas
            ref="cardCanvasRef"
            class="card-preview-canvas"
            data-testid="config-card-canvas"
          />
        </div>
        <pre
          v-else
          class="text-preview-box mono-font"
          data-testid="config-card-text-preview"
        >{{ activeTextContent }}</pre>
      </div>

      <!-- Footer Actions -->
      <footer class="card-footer">
        <div class="footer-meta">
          <SvgIcon name="shield" :size="13" />
          <span>仅包含公开游戏参数，不含登录凭证或本地路径</span>
        </div>
        <div class="footer-actions">
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="Boolean(busyAction)"
            data-testid="btn-copy-card-text"
            @click="handleCopyText"
          >
            <SvgIcon name="copy" :size="13" />
            <span>{{ activeView === 'markdown' ? '复制 Markdown' : '复制文字' }}</span>
          </button>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="Boolean(busyAction)"
            data-testid="btn-save-card-md"
            @click="handleSaveMarkdown"
          >
            <SvgIcon name="file-text" :size="13" />
            <span>导出 .md</span>
          </button>
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="Boolean(busyAction)"
            data-testid="btn-copy-card-image"
            @click="handleCopyImage"
          >
            <SvgIcon name="copy" :size="13" />
            <span>复制图片</span>
          </button>
          <button
            type="button"
            class="btn btn-primary btn-sm"
            :disabled="Boolean(busyAction)"
            data-testid="btn-save-card-png"
            @click="handleSavePng"
          >
            <SvgIcon name="download" :size="13" />
            <span>保存 PNG</span>
          </button>
        </div>
      </footer>
    </div>
  </div>
</template>

<style scoped>
.card-modal-backdrop {
  position: fixed;
  inset: 0;
  z-index: 1500;
  background: rgba(0, 0, 0, 0.62);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.winui-dialog.config-card-dialog {
  width: clamp(680px, 80vw, 1040px);
  max-width: calc(100vw - 32px);
  max-height: calc(100vh - 32px);
  display: flex;
  flex-direction: column;
  background: var(--bg-surface);
  border: 1px solid var(--stroke-2);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  overflow: hidden;
}

.winui-dialog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 14px 18px;
  border-bottom: 1px solid var(--divider);
  flex-shrink: 0;
}

.header-content {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.header-icon-box {
  width: 34px;
  height: 34px;
  border-radius: var(--radius-control);
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--accent-light);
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

.modal-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text);
}

.modal-subtitle {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-muted);
}

.winui-close-btn {
  width: 30px;
  height: 30px;
  border-radius: var(--radius-control);
  background: transparent;
  border: 1px solid transparent;
  color: var(--color-text-secondary);
  display: inline-flex;
  align-items: center;
  justify-content: center;
  cursor: pointer;
  transition: var(--transition-fast);
}

.winui-close-btn:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

.card-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 10px 18px;
  border-bottom: 1px solid var(--divider);
  background: var(--bg-surface-alt);
  flex-shrink: 0;
  flex-wrap: wrap;
}

.segmented-group {
  display: inline-flex;
  padding: 2px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--border-control);
  gap: 2px;
}

.seg-btn {
  height: 26px;
  padding: 0 12px;
  border: none;
  border-radius: var(--radius-xs);
  background: transparent;
  color: var(--color-text-secondary);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.seg-btn:hover {
  color: var(--color-text);
}

.seg-btn.active {
  background: var(--bg-control-hover);
  color: var(--color-text);
  font-weight: 600;
}

.privacy-toggle {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--color-text-secondary);
  cursor: pointer;
  user-select: none;
}

.privacy-toggle input {
  accent-color: var(--accent);
  cursor: pointer;
}

.card-feedback {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 10px 18px 0;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  font-size: 12px;
  flex-shrink: 0;
}

.card-feedback.success {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
}

.card-feedback.error {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
}

.card-preview-body {
  flex: 1;
  min-height: 0;
  overflow: auto;
  padding: 16px 18px;
  display: flex;
  align-items: center;
  justify-content: center;
  background: var(--bg-app-alt);
}

.canvas-stage {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: center;
}

.card-preview-canvas {
  width: 100%;
  max-width: 960px;
  height: auto;
  aspect-ratio: 1200 / 760;
  border-radius: var(--radius-card);
  border: 1px solid var(--stroke-2);
  display: block;
}

.text-preview-box {
  width: 100%;
  margin: 0;
  padding: 14px 16px;
  border-radius: var(--radius-card);
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  color: var(--color-text);
  font-size: 12.5px;
  line-height: 1.65;
  white-space: pre-wrap;
  word-break: break-word;
  user-select: text;
}

.card-footer {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  padding: 12px 18px;
  border-top: 1px solid var(--divider);
  background: var(--bg-surface);
  flex-shrink: 0;
  flex-wrap: wrap;
}

.footer-meta {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.footer-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}
</style>
