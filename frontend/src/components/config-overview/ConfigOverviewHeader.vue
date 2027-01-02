<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'

defineProps<{
  username: string
  accountId: string
  refreshDisabled: boolean
  refreshTitle: string
  feedback: string
  feedbackType: 'success' | 'error'
}>()

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'close'): void
}>()
</script>

<template>
  <!-- Standard WinUI 3 Dialog Header (consistent with VideoSettingsModal / CrosshairModal) -->
  <header class="winui-dialog-header">
    <div class="header-content">
      <div class="header-icon-box">
        <SvgIcon name="sliders" :size="18" />
      </div>
      <div class="header-titles">
        <div class="header-title-row">
          <h3 id="config-overview-title" class="modal-title">账号配置总览</h3>
          <span v-if="username || accountId" class="user-badge mono-font">
            <SvgIcon name="user" :size="11" />
            <span>{{ username || accountId }}</span>
            <span v-if="username && accountId" class="account-id">({{ accountId }})</span>
          </span>
        </div>
        <p class="modal-subtitle">查看与微调常用配置，改动仅写入 autoexec.cfg、不改游戏原配置</p>
      </div>
    </div>

    <div class="header-right">
      <button
        type="button"
        class="btn btn-secondary btn-sm"
        :disabled="refreshDisabled"
        :title="refreshTitle"
        @click="emit('refresh')"
      >
        <SvgIcon name="refresh" :size="13" />
        <span>刷新</span>
      </button>
      <button
        type="button"
        class="winui-close-btn"
        title="关闭 (Esc)"
        data-autofocus
        @click="emit('close')"
      >
        <SvgIcon name="close" :size="14" />
      </button>
    </div>
  </header>

  <!-- Feedback Toast Banner (identical to VideoSettingsModal) -->
  <transition name="toast-fade">
    <div
      v-if="feedback"
      class="toast-banner"
      :class="feedbackType"
      data-testid="keybind-feedback-banner"
    >
      <SvgIcon :name="feedbackType === 'error' ? 'alert-triangle' : 'check'" :size="14" />
      <span>{{ feedback }}</span>
    </div>
  </transition>
</template>

<style scoped>
/* ---- Standard WinUI 3 Dialog Header (matches VideoSettingsModal) ---- */
.winui-dialog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 20px;
  border-bottom: 1px solid var(--border-color);
  background: var(--surface-1);
  flex-shrink: 0;
}

.header-content {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.header-icon-box {
  width: 36px;
  height: 36px;
  border-radius: var(--radius-control);
  background: var(--accent-subtle);
  border: 1px solid var(--tone-accent-mid);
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

.header-title-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.modal-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text);
  white-space: nowrap;
}

.modal-subtitle {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.user-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 500;
  color: var(--accent-light);
  background: var(--accent-subtle);
  border: 1px solid var(--tone-accent-mid);
  padding: 1px 8px;
  border-radius: var(--radius-sm);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 280px;
}

.account-id {
  color: var(--color-text-muted);
  font-weight: 400;
}

.header-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.winui-close-btn {
  width: 32px;
  height: 32px;
  border-radius: var(--radius-control);
  background: transparent;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: var(--transition-fast);
}

.winui-close-btn:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

/* ---- Toast Banner ---- */
.toast-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 20px;
  font-size: 12px;
  font-weight: 500;
  flex-shrink: 0;
}

.toast-banner.success {
  background: var(--status-success-fill);
  color: var(--level-success);
  border-bottom: 1px solid var(--status-success-stroke);
}

.toast-banner.error {
  background: var(--status-error-fill);
  color: var(--level-error);
  border-bottom: 1px solid var(--status-error-stroke);
}

.toast-fade-enter-active,
.toast-fade-leave-active {
  transition: opacity 0.16s var(--ease-standard);
}

.toast-fade-enter-from,
.toast-fade-leave-to {
  opacity: 0;
}
</style>
