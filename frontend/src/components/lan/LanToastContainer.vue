<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'

interface Props {
  successMsg: string
  errorMsg: string
}

defineProps<Props>()

const emit = defineEmits<{
  (e: 'clear-success'): void
  (e: 'clear-error'): void
}>()
</script>

<template>
  <!-- Floating Toast Notification Container (Non-intrusive, zero-shift) -->
  <transition-group name="toast-slide" tag="div" class="toast-floating-container">
    <div v-if="successMsg" key="success-toast" class="toast-item success-toast">
      <div class="toast-icon-wrap">
        <SvgIcon name="check" :size="16" />
      </div>
      <div class="toast-body">
        <span class="toast-title">操作成功</span>
        <span class="toast-msg">{{ successMsg }}</span>
      </div>
      <button
        class="toast-close-btn"
        title="关闭通知"
        aria-label="关闭通知"
        @click="emit('clear-success')"
      >
        <SvgIcon name="close" :size="12" />
      </button>
    </div>

    <div v-if="errorMsg" key="error-toast" class="toast-item error-toast">
      <div class="toast-icon-wrap">
        <SvgIcon name="alert-triangle" :size="16" />
      </div>
      <div class="toast-body">
        <span class="toast-title">操作提示与警告</span>
        <span class="toast-msg">{{ errorMsg }}</span>
      </div>
      <button
        class="toast-close-btn"
        title="关闭通知"
        aria-label="关闭通知"
        @click="emit('clear-error')"
      >
        <SvgIcon name="close" :size="12" />
      </button>
    </div>
  </transition-group>
</template>

<style scoped>
.toast-floating-container {
  position: fixed;
  top: 62px;
  right: 20px;
  z-index: 2000;
  display: flex;
  flex-direction: column;
  gap: 10px;
  max-width: 440px;
  pointer-events: none;
}

.toast-item {
  pointer-events: auto;
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  border-radius: var(--radius-card);
  background-color: #2c2c2c;
  border: 1px solid rgba(255, 255, 255, 0.09);
  box-shadow: var(--shadow-flyout);
  color: #ffffff;
  font-size: 13px;
  box-sizing: border-box;
}

.toast-item.success-toast {
  border-color: var(--status-success-stroke);
}

.toast-item.success-toast .toast-icon-wrap {
  color: var(--level-success);
  background-color: var(--status-success-fill);
}

.toast-item.error-toast {
  border-color: var(--status-error-stroke);
}

.toast-item.error-toast .toast-icon-wrap {
  color: var(--level-error);
  background-color: var(--status-error-fill);
}

.toast-icon-wrap {
  width: 28px;
  height: 28px;
  border-radius: 6px;
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.toast-body {
  display: flex;
  flex-direction: column;
  gap: 2px;
  flex: 1;
  min-width: 0;
}

.toast-title {
  font-size: 13px;
  font-weight: 600;
  color: #ffffff;
}

.toast-msg {
  font-size: 12px;
  color: var(--color-text-secondary);
  line-height: 1.4;
  word-break: break-all;
}

.toast-close-btn {
  background: transparent;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  padding: 4px;
  display: flex;
  align-items: center;
  justify-content: center;
  border-radius: 4px;
  transition: all 0.15s ease;
}

.toast-close-btn:hover {
  color: #ffffff;
  background-color: var(--stroke-2);
}

.toast-slide-enter-active,
.toast-slide-leave-active {
  transition: all 0.25s cubic-bezier(0.16, 1, 0.3, 1);
}

.toast-slide-enter-from {
  opacity: 0;
  transform: translateX(30px);
}

.toast-slide-leave-to {
  opacity: 0;
  transform: translateX(30px) scale(0.95);
}
</style>
