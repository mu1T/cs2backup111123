<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { UserCardInfo } from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { hasFlag, diffLaunchOptions, type LaunchOptionsDiff } from '../../utils/launchOptions'
import { useEscapeHandler } from '../../utils/modalStack'
import { useFocusTrap } from '../../utils/a11y'

const props = withDefaults(
  defineProps<{
    visible: boolean
    steamPromptVisible: boolean
    modelValue: string
    selectedUser: UserCardInfo | null
    selectedAccountId: string
    actionLoading: boolean
    users?: UserCardInfo[]
    accountLaunchOptions?: Record<string, string>
    syncOptionsLoading?: boolean
  }>(),
  {
    users: () => [],
    accountLaunchOptions: () => ({}),
    syncOptionsLoading: false,
  }
)

const emit = defineEmits<{
  (e: 'update:modelValue', value: string): void
  (e: 'toggle-preset', preset: string): void
  (e: 'save', syncTargetIds?: string[]): void
  (e: 'close'): void
  (e: 'confirm-steam-exit', shouldExitSteam: boolean): void
  (e: 'load-sync-options', accountIds: string[]): void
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

const syncExpanded = ref(false)
const selectedSyncIds = ref<string[]>([])

const otherUsers = computed(() =>
  props.users.filter((u) => u.account_id && u.account_id !== props.selectedAccountId)
)

const accountDiffs = computed<Record<string, LaunchOptionsDiff>>(() => {
  const out: Record<string, LaunchOptionsDiff> = {}
  for (const u of otherUsers.value) {
    const cur = props.accountLaunchOptions[u.account_id] ?? ''
    out[u.account_id] = diffLaunchOptions(cur, props.modelValue)
  }
  return out
})

watch(
  () => [props.visible, props.selectedAccountId],
  () => {
    syncExpanded.value = false
    selectedSyncIds.value = []
  }
)

const toggleSyncSection = () => {
  syncExpanded.value = !syncExpanded.value
  if (syncExpanded.value && otherUsers.value.length > 0) {
    emit(
      'load-sync-options',
      otherUsers.value.map((u) => u.account_id)
    )
  }
}

const selectAllDifferentSyncAccounts = () => {
  selectedSyncIds.value = otherUsers.value
    .filter((u) => !accountDiffs.value[u.account_id]?.same)
    .map((u) => u.account_id)
}

const selectAllSyncAccounts = () => {
  selectedSyncIds.value = otherUsers.value.map((u) => u.account_id)
}

const clearSyncAccounts = () => {
  selectedSyncIds.value = []
}

const handleSaveClick = () => {
  if (selectedSyncIds.value.length > 0) {
    emit('save', [...selectedSyncIds.value])
  } else {
    emit('save')
  }
}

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
            rows="3"
            placeholder="例如: -freq 240 +exec autoexec.cfg +fps_max 0"
            @input="emit('update:modelValue', ($event.target as HTMLTextAreaElement).value)"
          ></textarea>
        </div>

        <!-- Collapsible Cross-Account Sync Panel -->
        <div v-if="otherUsers.length > 0" class="sync-accounts-section">
          <button
            type="button"
            class="sync-accounts-toggle"
            data-testid="sync-accounts-toggle"
            :aria-expanded="syncExpanded"
            @click="toggleSyncSection"
          >
            <span class="sync-toggle-left">
              <SvgIcon :name="syncExpanded ? 'chevron-down' : 'chevron-right'" size="13" />
              <span>同步到其他账号</span>
              <span v-if="selectedSyncIds.length > 0" class="sync-selected-badge">
                已选 {{ selectedSyncIds.length }} 个
              </span>
            </span>
            <span class="sync-toggle-hint">共 {{ otherUsers.length }} 个其他账号</span>
          </button>

          <div v-if="syncExpanded" class="sync-accounts-panel" data-testid="sync-accounts-panel">
            <div class="sync-panel-toolbar">
              <span class="sync-panel-note">保存时将一并覆盖已勾选账号的 CS2 启动项</span>
              <div class="sync-panel-actions">
                <button type="button" class="sync-mini-btn" @click="selectAllDifferentSyncAccounts">
                  仅选有差异
                </button>
                <button type="button" class="sync-mini-btn" @click="selectAllSyncAccounts">
                  全选
                </button>
                <button type="button" class="sync-mini-btn" @click="clearSyncAccounts">
                  清空
                </button>
              </div>
            </div>

            <div v-if="syncOptionsLoading" class="sync-loading-row">
              <span class="spinner-small"></span>
              <span>正在读取其他账号启动项...</span>
            </div>

            <div v-else class="sync-account-list">
              <label
                v-for="u in otherUsers"
                :key="u.account_id"
                class="sync-account-row"
                :class="{ checked: selectedSyncIds.includes(u.account_id) }"
              >
                <input
                  v-model="selectedSyncIds"
                  type="checkbox"
                  :value="u.account_id"
                  :data-testid="`sync-account-${u.account_id}`"
                />
                <div class="sync-account-info">
                  <div class="sync-account-head">
                    <span class="sync-account-name">{{ u.username || u.account_id }}</span>
                    <span class="sync-account-id mono-font">{{ u.account_id }}</span>
                    <span v-if="accountDiffs[u.account_id]?.same" class="sync-diff-same">已一致</span>
                  </div>
                  <div v-if="!accountDiffs[u.account_id]?.same" class="sync-diff-preview">
                    <span
                      v-for="ch in accountDiffs[u.account_id]?.changed"
                      :key="`chg-${ch.key}`"
                      class="diff-pill diff-pill-mod mono-font"
                    >
                      {{ ch.key }}: {{ ch.from }} → {{ ch.to }}
                    </span>
                    <span
                      v-for="addItem in accountDiffs[u.account_id]?.added"
                      :key="`add-${addItem}`"
                      class="diff-pill diff-pill-add mono-font"
                    >
                      + {{ addItem }}
                    </span>
                    <span
                      v-for="rmItem in accountDiffs[u.account_id]?.removed"
                      :key="`rm-${rmItem}`"
                      class="diff-pill diff-pill-rm mono-font"
                    >
                      - {{ rmItem }}
                    </span>
                  </div>
                  <div v-else class="sync-current-raw mono-font">
                    {{ accountLaunchOptions[u.account_id] || '（空）' }}
                  </div>
                </div>
              </label>
            </div>
          </div>
        </div>
      </div>

      <div class="launch-modal-footer">
        <button
          class="btn btn-primary"
          :disabled="actionLoading"
          @click="handleSaveClick"
        >
          <SvgIcon name="check" size="14" />
          <span>{{ selectedSyncIds.length > 0 ? `保存并同步（共 ${selectedSyncIds.length + 1} 个账号）` : '保存启动项' }}</span>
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
  overflow-y: auto;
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

/* Cross-Account Sync Section */
.sync-accounts-section {
  border: 1px solid var(--stroke-2);
  border-radius: var(--radius-md);
  background-color: var(--surface-1);
  overflow: hidden;
}

.sync-accounts-toggle {
  width: 100%;
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 9px 12px;
  background: transparent;
  border: none;
  color: var(--color-text);
  font-size: 12px;
  font-weight: 600;
  cursor: pointer;
  transition: background-color 0.15s ease;
}

.sync-accounts-toggle:hover {
  background-color: var(--surface-3);
}

.sync-toggle-left {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.sync-selected-badge {
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  background-color: var(--tone-accent-mid);
  color: var(--accent-light);
}

.sync-toggle-hint {
  font-size: 11px;
  font-weight: 400;
  color: var(--color-text-muted);
}

.sync-accounts-panel {
  border-top: 1px solid var(--stroke-1);
  padding: 10px 12px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.sync-panel-toolbar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.sync-panel-note {
  font-size: 11px;
  color: var(--color-text-muted);
}

.sync-panel-actions {
  display: flex;
  align-items: center;
  gap: 6px;
}

.sync-mini-btn {
  padding: 2px 7px;
  font-size: 11px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--stroke-2);
  background: var(--surface-2);
  color: var(--color-text-secondary);
  cursor: pointer;
}

.sync-mini-btn:hover {
  border-color: var(--accent);
  color: var(--color-text);
}

.sync-loading-row {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 10px 4px;
  font-size: 12px;
  color: var(--color-text-muted);
}

.sync-account-list {
  display: flex;
  flex-direction: column;
  gap: 6px;
  max-height: 172px;
  overflow-y: auto;
}

.sync-account-row {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 7px 9px;
  border-radius: var(--radius-sm);
  border: 1px solid var(--stroke-1);
  background: var(--surface-2);
  cursor: pointer;
  transition: border-color 0.15s ease, background-color 0.15s ease;
}

.sync-account-row:hover {
  border-color: var(--stroke-3);
}

.sync-account-row.checked {
  border-color: var(--accent);
  background: var(--tone-accent-weak);
}

.sync-account-row input[type='checkbox'] {
  margin-top: 2px;
}

.sync-account-info {
  flex: 1;
  min-width: 0;
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.sync-account-head {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.sync-account-name {
  font-size: 12px;
  font-weight: 600;
  color: var(--color-text);
}

.sync-account-id {
  font-size: 11px;
  color: var(--color-text-muted);
}

.sync-diff-same {
  font-size: 11px;
  padding: 0 5px;
  border-radius: var(--radius-xs);
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
}

.sync-diff-preview {
  display: flex;
  flex-wrap: wrap;
  gap: 4px;
}

.diff-pill {
  font-size: 11px;
  padding: 1px 5px;
  border-radius: var(--radius-xs);
  line-height: 1.4;
}

.diff-pill-add {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
}

.diff-pill-rm {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
}

.diff-pill-mod {
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
  color: var(--level-info);
}

.sync-current-raw {
  font-size: 11px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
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
