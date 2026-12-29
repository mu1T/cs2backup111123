<script setup lang="ts">
import SvgIcon from '../SvgIcon.vue'

interface Props {
  activeTab: 'server' | 'discovery'
  serverRunning: boolean
  loading: boolean
  exportingPortable: boolean
  importingPortable: boolean
  discoveredCount: number
}

defineProps<Props>()

const emit = defineEmits<{
  (e: 'update:activeTab', tab: 'server' | 'discovery'): void
  (e: 'export-portable'): void
  (e: 'import-portable'): void
  (e: 'toggle-server'): void
}>()
</script>

<template>
  <!-- Top Header Banner -->
  <section class="banner-card">
    <div class="banner-content">
      <div class="badge-tag">局域网共享</div>
      <h2 class="banner-title">局域网配置共享</h2>
      <p class="banner-desc">
        自动发现局域网内的其他设备并获取配置，启动本机服务共享，或导入/导出离线便携包。
      </p>
    </div>
    <div class="banner-actions">
      <button
        class="btn btn-secondary"
        :disabled="exportingPortable"
        title="将选中账号配置或全局 CFG 导出为带校验信息的离线 .zip 便携包"
        @click="emit('export-portable')"
      >
        <SvgIcon name="upload" :size="14" class="btn-icon" />
        <span>导出便携包</span>
      </button>
      <button
        class="btn btn-secondary"
        :disabled="importingPortable"
        title="选择离线便携 .zip 包，校验完整性后导入到本地远程备份仓库"
        @click="emit('import-portable')"
      >
        <SvgIcon
          :name="importingPortable ? 'refresh' : 'download'"
          :size="14"
          :class="{ spinning: importingPortable }"
          class="btn-icon"
        />
        <span>{{ importingPortable ? '导入中...' : '导入便携包' }}</span>
      </button>
      <button
        class="btn"
        :class="serverRunning ? 'btn-stop' : 'btn-start'"
        :disabled="loading"
        :title="serverRunning ? '停止本机共享服务，局域网内其他设备将无法再连接' : '启动本机共享服务，让局域网内的其他设备可以发现并下载你的配置'"
        @click="emit('toggle-server')"
      >
        <SvgIcon :name="serverRunning ? 'stop' : 'play'" :size="14" class="btn-icon" />
        <span>{{ serverRunning ? '停止本机服务' : '启动本机服务' }}</span>
      </button>
    </div>
  </section>

  <!-- Sub-tab Selector -->
  <div class="view-tabs">
    <button
      class="tab-btn"
      :class="{ active: activeTab === 'discovery' }"
      title="查看局域网内的其他设备，连接后下载它们的共享配置"
      @click="emit('update:activeTab', 'discovery')"
    >
      <SvgIcon name="search" :size="16" class="tab-icon" />
      <span>局域网设备</span>
      <span v-if="discoveredCount > 0" class="tab-badge count">
        {{ discoveredCount }} 台在线
      </span>
    </button>
    <button
      class="tab-btn"
      :class="{ active: activeTab === 'server' }"
      title="配置本机的共享服务：访问地址、PIN 保护与要共享的账号 / 压缩包"
      @click="emit('update:activeTab', 'server')"
    >
      <SvgIcon name="wifi" :size="16" class="tab-icon" />
      <span>本机共享服务</span>
      <span class="tab-badge" :class="serverRunning ? 'online' : 'offline'">
        {{ serverRunning ? '运行中' : '未启动' }}
      </span>
    </button>
  </div>
</template>

<style scoped>
.banner-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 16px 18px;
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-card);
  flex-shrink: 0;
}

.badge-tag {
  display: none;
}

.banner-title {
  font-family: var(--font-display);
  font-size: 16px;
  font-weight: 600;
  line-height: 22px;
  color: var(--color-text);
  margin-bottom: 2px;
}

.banner-desc {
  font-size: 13px;
  color: var(--color-text-secondary);
  max-width: 680px;
  line-height: 1.5;
}

.banner-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
  flex-wrap: wrap;
}

.view-tabs {
  display: flex;
  gap: 8px;
  border-bottom: 1px solid var(--border-color);
  padding-bottom: 4px;
}

.tab-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  height: 36px;
  padding: 0 14px;
  background: transparent;
  border: none;
  border-bottom: 2px solid transparent;
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 13px;
  font-weight: 400;
  cursor: pointer;
  transition: color var(--duration-fast) var(--ease-standard),
    background-color var(--duration-fast) var(--ease-standard);
}

.tab-btn:hover {
  color: var(--color-text);
}

.tab-btn.active {
  color: var(--color-text);
  font-weight: 600;
  border-bottom-color: var(--accent);
}

.tab-icon {
  font-size: 16px;
}

.tab-badge {
  font-size: 12px;
  padding: 2px 7px;
  border-radius: 12px;
  font-weight: 600;
}

.tab-badge.count {
  background: var(--accent-subtle);
  color: var(--accent-light);
}

.tab-badge.online {
  background: var(--status-success-fill);
  color: var(--level-success);
}

.tab-badge.offline {
  background: rgba(148, 163, 184, 0.15);
  color: var(--color-text-secondary);
}

.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  height: var(--control-height);
  padding: 0 14px;
  border-radius: var(--radius-control);
  font-family: var(--font-sans);
  font-size: 13px;
  font-weight: 500;
  line-height: 1;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard);
  border: 1px solid transparent;
}

.btn-start {
  background: var(--accent);
  color: #fff;
  box-shadow: none;
}

.btn-start:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn-stop {
  background: var(--status-error-fill);
  color: var(--level-error);
  border-color: var(--status-error-stroke);
}

.btn-stop:hover:not(:disabled) {
  background: var(--bg-control-hover);
  color: var(--level-error);
}

.btn-secondary {
  background: var(--bg-surface);
  color: var(--color-text);
  border: 1px solid var(--border-color);
}

.btn-secondary:hover:not(:disabled) {
  background: var(--bg-surface-alt);
}
</style>
