<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { CS2LaunchServer, SwitchLaunchConflict, UserCardInfo } from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { useEscapeHandler } from '../../utils/modalStack'
import { checkSwitchLaunchConflict } from '../../utils/wails'

export interface SwitchConfirmOptions {
  launchCS2: boolean
  serverMode: CS2LaunchServer
}

const props = withDefaults(
  defineProps<{
    visible: boolean
    targetUser: UserCardInfo | null
    loading: boolean
    defaultLaunchCS2?: boolean
    defaultLaunchServer?: CS2LaunchServer | string
  }>(),
  {
    defaultLaunchCS2: false,
    defaultLaunchServer: '',
  }
)

const emit = defineEmits<{
  (e: 'confirm', options: SwitchConfirmOptions): void
  (e: 'close'): void
}>()

function normalizeServer(raw: string | undefined): CS2LaunchServer {
  if (raw === 'perfectworld' || raw === 'worldwide') return raw
  return ''
}

const launchCS2 = ref(false)
const serverMode = ref<CS2LaunchServer>('')
const conflictInfo = ref<SwitchLaunchConflict | null>(null)
let conflictRequestSeq = 0

const requestedFlag = computed(() => {
  if (serverMode.value === 'perfectworld') return '-perfectworld'
  if (serverMode.value === 'worldwide') return '-worldwide'
  return ''
})

watch(
  () => props.visible,
  (vis) => {
    if (!vis) {
      conflictRequestSeq++
      conflictInfo.value = null
      return
    }
    launchCS2.value = Boolean(props.defaultLaunchCS2)
    serverMode.value = normalizeServer(props.defaultLaunchServer)
  },
  { immediate: true }
)

watch(
  [() => props.visible, () => props.targetUser?.account_id ?? '', launchCS2, serverMode],
  async ([vis, accountId, shouldLaunch, mode]) => {
    const seq = ++conflictRequestSeq
    if (!vis || !accountId || !shouldLaunch || (mode !== 'perfectworld' && mode !== 'worldwide')) {
      conflictInfo.value = null
      return
    }
    conflictInfo.value = null
    try {
      const res = await checkSwitchLaunchConflict(accountId, mode)
      if (seq !== conflictRequestSeq) return
      conflictInfo.value = res?.has_conflict ? res : null
    } catch {
      if (seq !== conflictRequestSeq) return
      conflictInfo.value = null
    }
  },
  { immediate: true }
)

useEscapeHandler(
  computed(() => props.visible),
  () => emit('close')
)

const SERVER_OPTIONS: { value: CS2LaunchServer; label: string; desc: string }[] = [
  { value: 'perfectworld', label: '国服', desc: '-perfectworld' },
  { value: 'worldwide', label: '国际服', desc: '-worldwide' },
  { value: '', label: '按账号启动项', desc: '不额外指定' },
]

function handleConfirm() {
  emit('confirm', {
    launchCS2: launchCS2.value,
    serverMode: launchCS2.value ? serverMode.value : '',
  })
}
</script>

<template>
  <!-- Switch Account WinUI 3 Confirmation Modal -->
  <div
    v-if="visible"
    class="modal-overlay"
    @click.self="emit('close')"
  >
    <div class="switch-modal-container" role="dialog" aria-modal="true" aria-labelledby="switch-modal-title">
      <div class="switch-modal-header">
        <div class="switch-modal-title">
          <SvgIcon name="user" size="16" class="text-accent" />
          <span id="switch-modal-title">切换 Steam 账号</span>
        </div>
        <button class="shield-close-btn" title="关闭" @click="emit('close')">
          <SvgIcon name="close" size="14" />
        </button>
      </div>
      <div class="switch-modal-body">
        <p class="switch-confirm-msg">
          确认切换 Steam 账号至 <strong>{{ targetUser?.username || targetUser?.account_name }}</strong> 吗？Steam 将自动退出并以该账号重新登录。
        </p>
        <div v-if="targetUser" class="switch-account-detail-box">
          <div class="switch-detail-row">
            <span class="detail-label">玩家昵称:</span>
            <span class="detail-value">{{ targetUser.username }}</span>
          </div>
          <div class="switch-detail-row">
            <span class="detail-label">SteamID:</span>
            <span class="detail-value mono-font">{{ targetUser.account_id }} ({{ targetUser.steam64 }})</span>
          </div>
          <div v-if="targetUser.account_name" class="switch-detail-row">
            <span class="detail-label">登录名:</span>
            <span class="detail-value mono-font">{{ targetUser.account_name }}</span>
          </div>
        </div>

        <!-- Optional Launch CS2 & Server Selector -->
        <div class="switch-launch-box">
          <label class="switch-launch-toggle">
            <input
              v-model="launchCS2"
              type="checkbox"
              data-testid="switch-launch-cs2-checkbox"
            />
            <span class="toggle-text">切完直接进 CS2（自动带 <code>-applaunch 730</code>）</span>
          </label>

          <div v-if="launchCS2" class="server-picker" data-testid="switch-server-picker">
            <span class="server-picker-label">启动哪个区服？</span>
            <div class="server-options" role="radiogroup" aria-label="CS2 启动区服">
              <button
                v-for="opt in SERVER_OPTIONS"
                :key="opt.value || 'default'"
                type="button"
                role="radio"
                :aria-checked="serverMode === opt.value"
                class="server-opt-btn"
                :class="{ active: serverMode === opt.value }"
                :data-testid="`switch-server-${opt.value || 'default'}`"
                @click="serverMode = opt.value"
              >
                <span class="opt-name">{{ opt.label }}</span>
                <span class="opt-flag mono-font">{{ opt.desc }}</span>
              </button>
            </div>
          </div>

          <div
            v-if="launchCS2 && conflictInfo?.has_conflict"
            class="launch-conflict-banner"
            role="alert"
            data-testid="switch-launch-conflict-banner"
          >
            <SvgIcon name="alert-triangle" :size="14" class="conflict-icon" />
            <div class="conflict-copy">
              <strong>启动项区服参数冲突</strong>
              <p>
                该账号的 <code class="mono-font">localconfig.vdf</code> 启动项里已有
                <code class="mono-font">{{ conflictInfo.existing_flag }}</code>，而本次选的是
                <code class="mono-font">{{ requestedFlag }}</code>，直接启动可能进错区服；如需调整请顺手修改该账号的启动项。
              </p>
            </div>
          </div>
        </div>
      </div>
      <div class="switch-modal-footer">
        <button
          class="btn btn-primary"
          :disabled="loading"
          data-testid="switch-confirm-btn"
          @click="handleConfirm"
        >
          <SvgIcon v-if="!loading" name="check" size="14" />
          <span v-if="loading" class="spinner-small"></span>
          <span>{{ loading ? '正在切换...' : launchCS2 ? '切换并启动 CS2' : '确认切换' }}</span>
        </button>
        <button
          class="btn btn-secondary"
          :disabled="loading"
          @click="emit('close')"
        >
          取消
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.modal-overlay {
  position: fixed;
  inset: 0;
  padding: 24px;
  background-color: rgba(0, 0, 0, 0.5);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
  backdrop-filter: blur(2px);
}

.switch-modal-container {
  width: 90%;
  max-width: 460px;
  background-color: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  animation: modalScaleIn 0.2s cubic-bezier(0.16, 1, 0.3, 1);
}

.switch-modal-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 18px;
  background-color: var(--surface-1);
  border-bottom: 1px solid var(--border-color);
}

.switch-modal-title {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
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
  color: var(--color-text);
}

.switch-modal-body {
  padding: 18px;
  display: flex;
  flex-direction: column;
  gap: 12px;
}

.switch-confirm-msg {
  font-size: 13px;
  line-height: 1.5;
  color: var(--color-text-secondary);
}

.switch-confirm-msg strong {
  color: var(--color-text);
}

.switch-account-detail-box {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 10px 12px;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-md);
}

.switch-detail-row {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
}

.switch-detail-row .detail-label {
  color: var(--color-text-muted);
  width: 70px;
  flex-shrink: 0;
}

.switch-detail-row .detail-value {
  color: var(--color-text);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.switch-launch-box {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-md);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
}

.switch-launch-toggle {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12.5px;
  color: var(--color-text);
  cursor: pointer;
  user-select: none;
}

.switch-launch-toggle input {
  accent-color: var(--accent);
  cursor: pointer;
}

.switch-launch-toggle code {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 0 4px;
  border-radius: var(--radius-xs);
  background: var(--surface-3);
  color: var(--accent-light);
}

.server-picker {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding-top: 6px;
  border-top: 1px solid var(--divider);
}

.server-picker-label {
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.server-options {
  display: grid;
  grid-template-columns: repeat(3, minmax(0, 1fr));
  gap: 6px;
}

.server-opt-btn {
  display: flex;
  flex-direction: column;
  align-items: center;
  gap: 2px;
  padding: 7px 6px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: var(--transition-fast);
}

.server-opt-btn:hover {
  border-color: var(--border-control-hover);
  color: var(--color-text);
}

.server-opt-btn.active {
  background: var(--tone-info-weak);
  border-color: var(--tone-info-stroke);
  color: var(--color-text);
}

.opt-name {
  font-size: 12px;
  font-weight: 600;
}

.opt-flag {
  font-size: 10.5px;
  color: var(--color-text-muted);
}

.server-opt-btn.active .opt-flag {
  color: var(--accent-light);
}

.launch-conflict-banner {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
}

.conflict-icon {
  color: var(--level-warning);
  margin-top: 2px;
  flex-shrink: 0;
}

.conflict-copy {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.conflict-copy strong {
  font-size: 12px;
  font-weight: 600;
  color: var(--level-warning);
}

.conflict-copy p {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.45;
  color: var(--color-text-secondary);
}

.conflict-copy code {
  font-family: var(--font-mono);
  font-size: 11px;
  padding: 0 4px;
  border-radius: var(--radius-xs);
  background: var(--surface-3);
  color: var(--color-text);
}

.switch-modal-footer {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 10px;
  padding: 12px 18px;
  background-color: rgba(0, 0, 0, 0.15);
  border-top: 1px solid var(--border-color);
}

.btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 14px;
  border-radius: var(--radius-control);
  font-size: 12.5px;
  font-weight: 500;
  cursor: pointer;
}

.spinner-small {
  width: 12px;
  height: 12px;
  border: 2px solid rgba(255, 255, 255, 0.35);
  border-top-color: var(--accent-text);
  border-radius: var(--radius-full);
  animation: spin 0.7s linear infinite;
}

@keyframes spin {
  to {
    transform: rotate(360deg);
  }
}

@keyframes modalScaleIn {
  from {
    opacity: 0;
    transform: scale(0.96);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}
</style>
