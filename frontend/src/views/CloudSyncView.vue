<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import SvgIcon from '../components/SvgIcon.vue'
import WebDAVConfigCard from '../components/cloud/WebDAVConfigCard.vue'
import WebDAVSyncPanel from '../components/cloud/WebDAVSyncPanel.vue'
import type { WebDAVConfigView, WebDAVSyncResult } from '../types'
import { getWebDAVConfig } from '../utils/wails'
import { shouldMirrorBackendLog } from '../utils/logMirror'

const emit = defineEmits<{
  (e: 'log-action', message: string): void
}>()

const config = ref<WebDAVConfigView | null>(null)
const hasUnsavedChanges = ref(false)
const loadError = ref('')

const statusBadge = computed(() => {
  if (!config.value || !config.value.endpoint_url?.trim()) {
    return { label: '未配置', state: 'idle' }
  }
  if (config.value.enabled) {
    return { label: '已启用', state: 'enabled' }
  }
  return { label: '未启用', state: 'disabled' }
})

const mirrorLog = (msg: string) => {
  if (shouldMirrorBackendLog()) {
    emit('log-action', msg)
  }
}

const loadConfig = async () => {
  loadError.value = ''
  try {
    config.value = await getWebDAVConfig()
  } catch (err: any) {
    loadError.value = `读取 WebDAV 配置失败：${err?.message || err}`
    config.value = {
      enabled: false,
      endpoint_url: '',
      remote_path: '/cs2backup',
      username: '',
      has_password: false,
      allow_insecure_http: false,
      last_sync_at: '',
      last_sync_summary: '',
    }
  }
}

const handleConfigSaved = (view: WebDAVConfigView) => {
  config.value = view
  hasUnsavedChanges.value = false
}

const handleSynced = (result: WebDAVSyncResult) => {
  if (config.value) {
    config.value = {
      ...config.value,
      last_sync_at: result.completed_at || config.value.last_sync_at,
      last_sync_summary: result.summary || config.value.last_sync_summary,
    }
  }
}

onMounted(() => {
  void loadConfig()
})
</script>

<template>
  <div class="cloud-sync-view" data-testid="cloud-sync-view">
    <header class="winui-card cloud-header">
      <div class="header-text">
        <div class="header-title-row">
          <SvgIcon name="cloud" :size="18" class="header-icon" />
          <h2 class="header-title">WebDAV 云同步</h2>
        </div>
        <p class="header-desc">
          将本地备份快照增量同步到 WebDAV 网盘或 NAS，换设备时可随时拉回备份库。
        </p>
      </div>

      <span class="status-pill" :class="statusBadge.state" data-testid="cloud-status-pill">
        <span class="status-dot" />
        <span>{{ statusBadge.label }}</span>
      </span>
    </header>

    <div v-if="loadError" class="load-error-bar" role="alert" data-testid="cloud-load-error">
      <SvgIcon name="alert-triangle" :size="14" />
      <span>{{ loadError }}</span>
      <button type="button" class="btn btn-secondary btn-sm" @click="loadConfig">重试</button>
    </div>

    <div class="cloud-grid">
      <WebDAVConfigCard
        :config="config"
        @saved="handleConfigSaved"
        @dirty-change="(dirty) => (hasUnsavedChanges = dirty)"
        @log-action="mirrorLog"
      />

      <WebDAVSyncPanel
        :config="config"
        :has-unsaved-changes="hasUnsavedChanges"
        @synced="handleSynced"
        @log-action="mirrorLog"
      />
    </div>
  </div>
</template>

<style scoped>
.cloud-sync-view {
  display: flex;
  flex-direction: column;
  gap: 12px;
  height: 100%;
  min-height: 0;
  overflow-y: auto;
  padding-bottom: 12px;
}

.cloud-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 12px 16px;
  flex-shrink: 0;
}

.header-text {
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

.header-icon {
  color: var(--accent-light);
}

.header-title {
  margin: 0;
  font-family: var(--font-display);
  font-size: 16px;
  font-weight: 600;
  line-height: 22px;
  color: var(--color-text);
}

.header-desc {
  margin: 0;
  font-size: 12.5px;
  color: var(--color-text-secondary);
  line-height: 1.45;
}

.status-pill {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  height: 28px;
  padding: 0 12px;
  border-radius: var(--radius-pill);
  font-size: 12px;
  font-weight: 500;
  background: var(--bg-control);
  border: 1px solid var(--border-control);
  color: var(--color-text-secondary);
  flex-shrink: 0;
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-full);
  background: var(--color-text-muted);
}

.status-pill.enabled {
  background: var(--status-success-fill);
  border-color: var(--status-success-stroke);
  color: var(--level-success);
}

.status-pill.enabled .status-dot {
  background: var(--level-success);
}

.load-error-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  font-size: 12.5px;
  flex-shrink: 0;
}

.load-error-bar span {
  flex: 1;
  min-width: 0;
}

.cloud-grid {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(390px, 440px) minmax(0, 1fr);
  gap: 12px;
  align-items: stretch;
}

@media (max-width: 920px) {
  .load-error-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  font-size: 12.5px;
  flex-shrink: 0;
}

.load-error-bar span {
  flex: 1;
  min-width: 0;
}

.cloud-grid {
    grid-template-columns: minmax(0, 1fr);
  }
}
</style>
