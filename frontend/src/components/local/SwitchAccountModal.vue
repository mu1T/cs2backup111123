<script setup lang="ts">
import { computed } from 'vue'
import type { UserCardInfo } from '../../types'
import SvgIcon from '../SvgIcon.vue'
import { useEscapeHandler } from '../../utils/modalStack'

const props = defineProps<{
  visible: boolean
  targetUser: UserCardInfo | null
  loading: boolean
}>()

const emit = defineEmits<{
  (e: 'confirm'): void
  (e: 'close'): void
}>()

useEscapeHandler(
  computed(() => props.visible),
  () => emit('close')
)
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
      </div>
      <div class="switch-modal-footer">
        <button
          class="btn btn-primary"
          :disabled="loading"
          @click="emit('confirm')"
        >
          <SvgIcon v-if="!loading" name="check" size="14" />
          <span v-if="loading" class="spinner-small"></span>
          <span>{{ loading ? '正在切换...' : '确认切换' }}</span>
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
  max-width: 440px;
  background-color: #2c2c2c;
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
  color: #ffffff;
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
  color: #ffffff;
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
