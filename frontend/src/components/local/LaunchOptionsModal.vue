<script setup lang="ts">
import { computed, ref } from 'vue'
import type { UserCardInfo } from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { hasFlag } from '../../utils/launchOptions'
import { useEscapeHandler } from '../../utils/modalStack'
import { useFocusTrap } from '../../utils/a11y'

const props = defineProps<{
  visible: boolean
  steamPromptVisible: boolean
  modelValue: string
  selectedUser: UserCardInfo | null
  selectedAccountId: string
  actionLoading: boolean
}>()

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'toggle-preset', preset: string): void
  (e: 'save'): void
  (e: 'close'): void
  (e: 'confirm-steam-exit', shouldExitSteam: boolean): void
}>()

const launchOptionPresets = [
  { label: '-freq 240', desc: '240Hz 刷新率' },
  { label: '-freq 144', desc: '144Hz 刷新率' },
  { label: '+exec autoexec.cfg', desc: '自动执行 autoexec' },
  { label: '+fps_max 0', desc: '解除帧率上限' },
  { label: '-high', desc: '高 CPU 优先级' },
  { label: '-allow_third_party_software', desc: '允许第三方录屏滤镜' },
]

const isPresetActiveInModal = (preset: string) => hasFlag(props.modelValue, preset)

const dialogRef = ref<HTMLElement | null>(null)
const steamConfirmRef = ref<HTMLElement | null>(null)

useFocusTrap(
  computed(() => props.visible),
  dialogRef
)
useFocusTrap(
  computed(() => props.steamPromptVisible),
  steamConfirmRef
)

useEscapeHandler(
  computed(() => props.visible),
  () => emit('close')
)
useEscapeHandler(
  computed(() => props.steamPromptVisible),
  () => emit('confirm-steam-exit', false)
)
</script>

<template>
  <!-- Edit Launch Options Modal Dialog -->
  <div v-if="visible" class="modal-overlay" @click.self="emit('close')">
    <div ref="dialogRef" class="launch-modal-container" role="dialog" aria-modal="true" aria-labelledby="launch-modal-title" tabindex="-1">
      <div class="launch-modal-header">
        <div class="launch-modal-title">
          <SvgIcon name="terminal" size="16" class="text-accent" />
          <span id="launch-modal-title">修改 CS2 启动项</span>
        </div>
        <button class="shield-close-btn" title="关闭" aria-label="关闭启动项设置" @click="emit('close')">
          <SvgIcon name="close" size="14" />
        </button>
      </div>

      <div class="launch-modal-body">
        <div class="launch-modal-meta">
          <span>目标账号: <strong>{{ selectedUser?.username }}</strong> <span class="mono-font">({{ selectedAccountId }})</span></span>
          <span class="launch-modal-sub">直接安全写回 Steam 启动项（localconfig.vdf）</span>
        </div>

        <!-- Quick Preset Chips -->
        <div class="preset-chips-section">
          <span class="chips-label">常用预设快捷添加:</span>
          <div class="chips-grid">
            <button
              v-for="preset in launchOptionPresets"
              :key="preset.label"
              type="button"
              class="preset-chip"
              :class="{ active: isPresetActiveInModal(preset.label) }"
              :title="preset.desc"
              @click="emit('toggle-preset', preset.label)"
            >
              <div class="chip-main-row">
                <SvgIcon :name="isPresetActiveInModal(preset.label) ? 'check' : 'plus'" size="11" class="chip-status-icon" />
                <span class="chip-label mono-font">{{ preset.label }}</span>
              </div>
              <span class="chip-desc">{{ preset.desc }}</span>
            </button>
          </div>
        </div>

        <!-- Launch Options Textarea -->
        <div class="launch-input-group">
          <label class="launch-input-label">启动项参数:</label>
          <textarea
            :value="modelValue"
            class="launch-textarea mono-font"
            rows="4"
            placeholder="例如: -freq 240 +exec autoexec.cfg +fps_max 0"
            @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
          ></textarea>
        </div>
      </div>

      <div class="launch-modal-footer">
        <button
          class="btn btn-primary"
          :disabled="actionLoading"
          @click="emit('save')"
        >
          <SvgIcon name="check" size="14" />
          <span>保存启动项</span>
        </button>
        <button
          class="btn btn-secondary"
          @click="emit('close')"
        >
          取消
        </button>
      </div>
    </div>
  </div>

  <!-- Launch Options Steam Exit Check Confirmation Modal -->
  <div
    v-if="steamPromptVisible"
    class="modal-overlay"
    @click.self="emit('confirm-steam-exit', false)"
  >
    <div ref="steamConfirmRef" class="steam-confirm-dialog" role="dialog" aria-modal="true" tabindex="-1">
      <div class="confirm-dialog-header">
        <div class="confirm-dialog-title">
          <SvgIcon name="shield" size="16" class="text-accent" />
          <span>Steam 正在运行</span>
        </div>
        <button class="shield-close-btn" title="关闭" @click="emit('confirm-steam-exit', false)">
          <SvgIcon name="close" size="14" />
        </button>
      </div>
      <div class="confirm-dialog-body">
        <p class="confirm-text">
          Steam 正在运行中。修改启动项需要关闭 Steam 才能写入生效。是否立即退出 Steam 并保存？
        </p>
      </div>
      <div class="confirm-dialog-footer">
        <button
          class="btn btn-secondary"
          :disabled="actionLoading"
          @click="emit('confirm-steam-exit', false)"
        >
          暂不修改
        </button>
        <button
          class="btn btn-primary"
          :disabled="actionLoading"
          @click="emit('confirm-steam-exit', true)"
        >
          <SvgIcon v-if="!actionLoading" name="check" size="14" />
          <span v-if="actionLoading" class="spinner-small"></span>
          <span>{{ actionLoading ? '正在处理...' : '退出 Steam 并保存' }}</span>
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.modal-overlay {
  position: fixed;
  inset: 0;
  padding: 20px;
  background-color: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1600;
  backdrop-filter: blur(2px);
}

.launch-modal-container {
  width: clamp(540px, 50vw, 760px);
  max-width: calc(100vw - 32px);
  max-height: calc(100vh - 32px);
  background-color: #2c2c2c;
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
}

.launch-modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  background-color: rgba(0, 0, 0, 0.25);
  border-bottom: 1px solid var(--surface-4);
}

.launch-modal-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 15px;
  font-weight: 700;
  color: #ffffff;
}

.shield-close-btn {
  background: none;
  border: none;
  color: var(--color-text-secondary);
  font-size: 16px;
  cursor: pointer;
  padding: 4px;
  display: flex;
  align-items: center;
}

.shield-close-btn:hover {
  color: #ffffff;
}

.launch-modal-body {
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.launch-modal-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 18px;
  background-color: rgba(0, 0, 0, 0.2);
  border-top: 1px solid var(--surface-4);
}

/* Preset Chips */
.preset-chips-section {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.chips-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-secondary);
}

.chips-grid {
  display: flex;
  flex-wrap: wrap;
  gap: 6px;
}

.preset-chip {
  display: inline-flex;
  flex-direction: column;
  align-items: flex-start;
  padding: 4px 8px;
  background-color: rgba(255, 255, 255, 0.05);
  border: 1px solid var(--stroke-2);
  border-radius: 4px;
  cursor: pointer;
  transition: all 0.15s;
}

.preset-chip:hover {
  background-color: rgba(99, 102, 241, 0.2);
  border-color: rgba(99, 102, 241, 0.4);
}

.preset-chip.active {
  background: rgba(59, 130, 246, 0.2);
  border-color: #3b82f6;
}

.preset-chip.active .chip-label {
  color: #60a5fa;
  font-weight: 700;
}

.preset-chip .chip-main-row {
  display: inline-flex;
  align-items: center;
  gap: 4px;
}

.preset-chip .chip-status-icon {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.preset-chip.active .chip-status-icon {
  color: #60a5fa;
}

.chip-label {
  font-family: var(--font-mono);
  font-size: 12px;
  font-weight: 600;
  color: #93c5fd;
}

.chip-desc {
  font-size: 12px;
  color: var(--color-text-secondary);
}

.launch-input-group {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.launch-input-label {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text-secondary);
}

.launch-textarea {
  width: 100%;
  padding: 8px 10px;
  background-color: rgba(0, 0, 0, 0.35);
  border: 1px solid var(--stroke-3);
  border-radius: 6px;
  color: #ffffff;
  font-size: 12px;
  resize: vertical;
}

.launch-textarea:focus {
  outline: none;
  border-color: #6366f1;
}

/* Steam Confirm Dialog (WinUI 3 style) */
.steam-confirm-dialog {
  width: 440px;
  max-width: 90vw;
  background: var(--bg-surface, #262626);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg, 8px);
  box-shadow: var(--shadow-dialog, 0 16px 32px rgba(0, 0, 0, 0.36));
  overflow: hidden;
  animation: modal-fade-in 0.2s cubic-bezier(0, 0, 0, 1);
}

.confirm-dialog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  border-bottom: 1px solid var(--border-color);
  background: var(--surface-1);
}

.confirm-dialog-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
}

.confirm-dialog-body {
  padding: 20px 18px;
}

.confirm-text {
  font-size: 13px;
  line-height: 1.6;
  color: var(--color-text-secondary);
}

.confirm-dialog-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  padding: 14px 18px;
  border-top: 1px solid var(--border-color);
  background: var(--surface-1);
}

.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 6px 12px;
  border-radius: 6px;
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: all 0.15s ease;
  border: 1px solid transparent;
}

.btn:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn-primary {
  background: var(--accent);
  color: #ffffff;
}

.btn-primary:hover:not(:disabled) {
  opacity: 0.9;
  transform: translateY(-1px);
}

.btn-secondary {
  background: #1f2330;
  border-color: var(--stroke-2);
  color: var(--color-text-secondary);
}

.btn-secondary:hover:not(:disabled) {
  background: #282d3d;
  color: #ffffff;
  border-color: rgba(255, 255, 255, 0.2);
}

.mono-font {
  font-family: var(--font-mono);
}

.text-accent {
  color: var(--accent-cs2);
}

.spinner-small {
  --spinner-border: rgba(255, 255, 255, 0.2);
  --spinner-top: var(--accent-cs2);
}
</style>
