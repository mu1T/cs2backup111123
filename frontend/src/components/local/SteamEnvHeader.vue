<script setup lang="ts">
import { ref } from 'vue'
import SvgIcon from '../SvgIcon.vue'
import DemoInspectorModal from '../DemoInspectorModal.vue'

defineProps<{
  isSteamActive: boolean
  steamCheckLoading: boolean
  steamActionLoading: boolean
  steamPath: string
  backupPath: string
}>()

const emit = defineEmits<{
  (e: 'shutdown-steam'): void
  (e: 'start-steam'): void
  (e: 'check-steam-status'): void
  (e: 'open-steam-explorer'): void
  (e: 'open-backup-explorer'): void
}>()

const demoModalVisible = ref(false)
</script>

<template>
  <!-- Section 1: 环境状态（只读概览 + 设置入口，避免与右侧重复编辑） -->
  <div class="master-env-section">
    <div class="steam-status-pill" :class="{ 'status-active': isSteamActive }">
      <div class="status-indicator-group">
        <span class="status-dot" :class="{ 'pulse-active': isSteamActive }"></span>
        <span class="status-name">{{ isSteamActive ? 'Steam 运行中' : 'Steam 未运行' }}</span>
      </div>
      <div class="status-btn-group">
        <button
          v-if="isSteamActive"
          class="btn-status-pill btn-shutdown"
          :disabled="steamActionLoading"
          title="退出 Steam 客户端"
          @click="emit('shutdown-steam')"
        >
          <SvgIcon name="power" size="12" />
          <span>退出</span>
        </button>
        <button
          v-else
          class="btn-status-pill btn-start"
          :disabled="steamActionLoading"
          title="启动 Steam 客户端"
          @click="emit('start-steam')"
        >
          <SvgIcon name="play" size="12" />
          <span>启动</span>
        </button>
        <button
          class="btn-status-refresh"
          :disabled="steamCheckLoading"
          title="刷新 Steam 运行状态"
          @click="emit('check-steam-status')"
        >
          <SvgIcon name="refresh" size="12" :class="{ spinning: steamCheckLoading }" />
        </button>
      </div>
    </div>

    <div class="env-summary">
      <button class="env-line" title="在资源管理器中打开 Steam 目录" @click="emit('open-steam-explorer')">
        <SvgIcon name="folder" size="12" class="env-line-icon" />
        <span class="env-line-text mono-font">{{ steamPath || '未配置 Steam 目录' }}</span>
      </button>
      <button class="env-line" title="在资源管理器中打开备份仓库" @click="emit('open-backup-explorer')">
        <SvgIcon name="archive" size="12" class="env-line-icon" />
        <span class="env-line-text mono-font">{{ backupPath || '未配置备份仓库' }}</span>
      </button>
      <button
        type="button"
        class="env-line env-line-action"
        data-testid="btn-open-demo-inspector"
        title="查看并清理 CS2 录像文件 (.dem)，释放磁盘空间"
        @click="demoModalVisible = true"
      >
        <SvgIcon name="film" size="12" class="env-line-icon text-accent" />
        <span class="env-line-text">录像清理</span>
        <span class="env-line-hint">清理 .dem</span>
        <SvgIcon name="chevron-right" size="11" class="env-line-chevron" />
      </button>
    </div>

    <DemoInspectorModal
      :visible="demoModalVisible"
      @close="demoModalVisible = false"
    />
  </div>
</template>

<style scoped>
/* Master Section 1: 环境状态 */
.master-env-section {
  display: flex;
  flex-direction: column;
  gap: 8px;
  padding-bottom: 10px;
  border-bottom: 1px solid var(--border-color);
  flex-shrink: 0;
}

.steam-status-pill {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  height: var(--control-height);
  padding: 0 6px 0 10px;
  background-color: var(--bg-control);
  border: 1px solid var(--border-control);
  border-radius: var(--radius-control);
  transition: background-color var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard);
}

.steam-status-pill.status-active {
  border-color: var(--status-success-stroke);
  background-color: var(--status-success-fill);
}

.status-indicator-group {
  display: flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
}

.status-dot {
  width: 7px;
  height: 7px;
  border-radius: 50%;
  background-color: var(--color-text-muted);
  flex-shrink: 0;
}

.status-active .status-dot {
  background-color: var(--level-success);
}

.status-name {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-secondary);
  white-space: nowrap;
}

.status-active .status-name {
  color: var(--color-text);
}

.status-btn-group {
  display: flex;
  align-items: center;
  gap: 4px;
  flex-shrink: 0;
}

.btn-status-pill {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  height: 24px;
  padding: 0 7px;
  font-family: var(--font-sans);
  font-size: 12px;
  font-weight: 500;
  border-radius: var(--radius-sm);
  cursor: pointer;
  border: 1px solid transparent;
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.btn-shutdown {
  background: var(--status-error-fill);
  color: var(--level-error);
  border-color: var(--status-error-stroke);
}

.btn-shutdown:hover:not(:disabled) {
  background: rgba(255, 153, 164, 0.2);
  color: #ffffff;
}

/* WinUI 中“启动/主操作”使用强调色，而非自定义绿色 */
.btn-start {
  background: var(--accent);
  color: #ffffff;
  border-color: var(--surface-4);
}

.btn-start:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn-status-refresh {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 24px;
  height: 24px;
  background: transparent;
  border: 1px solid transparent;
  border-radius: var(--radius-sm);
  color: var(--color-text-muted);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.btn-status-refresh:hover:not(:disabled) {
  color: var(--color-text);
  background: var(--bg-control-hover);
}

/* 路径概览：只读展示，点击直达资源管理器，编辑统一收敛到路径设置对话框 */
.env-summary {
  display: flex;
  flex-direction: column;
  gap: 1px;
}

.env-line {
  display: flex;
  align-items: center;
  gap: 6px;
  width: 100%;
  height: 24px;
  padding: 0 6px;
  background: transparent;
  border: none;
  border-radius: var(--radius-sm);
  color: var(--color-text-muted);
  font-size: 12px;
  text-align: left;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.env-line:hover {
  background: var(--bg-control-hover);
  color: var(--color-text-secondary);
}

.env-line-icon {
  flex-shrink: 0;
}

.env-line-text {
  flex: 1;
  min-width: 0;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.env-line-action {
  color: var(--color-text-secondary);
}

.env-line-action:hover {
  color: var(--color-text);
}

.env-line-hint {
  font-size: 11px;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.env-line-chevron {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.mono-font {
  font-family: var(--font-mono);
}

.spinning {
  animation: spin 1s linear infinite;
}

@keyframes spin {
  from {
    transform: rotate(0deg);
  }
  to {
    transform: rotate(360deg);
  }
}
</style>
