<script setup lang="ts">
import { ref, computed } from 'vue'
import SvgIcon from '../SvgIcon.vue'
import type {
  WebDAVConfigView,
  WebDAVSyncDirection,
  WebDAVSyncPreview,
  WebDAVSyncResult,
} from '../../types'
import { previewWebDAVSync, syncWebDAV } from '../../utils/wails'
import { formatSize } from '../../utils/format'
import { useHibernationGuard } from '../../utils/hibernation'
import { formatSyncTimestamp, formatWebDAVError } from './webdavErrors'

interface Props {
  config: WebDAVConfigView | null
  hasUnsavedChanges?: boolean
}

const props = withDefaults(defineProps<Props>(), {
  hasUnsavedChanges: false,
})

const emit = defineEmits<{
  (e: 'synced', result: WebDAVSyncResult): void
  (e: 'log-action', msg: string): void
}>()

const previewing = ref(false)
const syncingDirection = ref<WebDAVSyncDirection | null>(null)
const preview = ref<WebDAVSyncPreview | null>(null)
const syncResult = ref<WebDAVSyncResult | null>(null)
const errorMessage = ref('')

const expandedSections = ref<{
  upload: boolean
  download: boolean
  conflicts: boolean
}>({
  upload: false,
  download: false,
  conflicts: false,
})

const isBusy = computed(() => previewing.value || syncingDirection.value !== null)
useHibernationGuard(isBusy)

const isConfigured = computed(() => Boolean(props.config?.endpoint_url?.trim()))
const isEnabled = computed(() => Boolean(props.config?.enabled))
const actionsDisabled = computed(() => !isConfigured.value || !isEnabled.value || isBusy.value)

const disabledReason = computed(() => {
  if (!isConfigured.value) {
    return '请先在左侧填写 WebDAV 服务器地址并保存。'
  }
  if (!isEnabled.value) {
    return '当前未开启云同步开关，请先在左侧开启并保存后再检查差异或同步。'
  }
  return ''
})

const formattedLastSyncAt = computed(() => {
  const raw = syncResult.value?.completed_at || props.config?.last_sync_at || ''
  return formatSyncTimestamp(raw)
})

const lastSyncSummaryText = computed(() => {
  return syncResult.value?.summary || props.config?.last_sync_summary || ''
})

const directionLabel = (dir: string) => {
  switch (dir.toLowerCase()) {
    case 'push':
      return '上传到云端完成'
    case 'pull':
      return '从云端拉取完成'
    default:
      return '双向同步完成'
  }
}

const toggleSection = (key: 'upload' | 'download' | 'conflicts') => {
  expandedSections.value[key] = !expandedSections.value[key]
}

const handlePreview = async () => {
  if (actionsDisabled.value) return
  previewing.value = true
  errorMessage.value = ''

  try {
    const res = await previewWebDAVSync()
    preview.value = {
      ...res,
      to_upload: res.to_upload || [],
      to_download: res.to_download || [],
      conflicts: res.conflicts || [],
    }
    expandedSections.value = {
      upload: preview.value.to_upload.length > 0 && preview.value.to_upload.length <= 5,
      download: preview.value.to_download.length > 0 && preview.value.to_download.length <= 5,
      conflicts: preview.value.conflicts.length > 0,
    }
    emit(
      'log-action',
      `云同步差异检查完成：要上传 ${preview.value.to_upload.length}，要下载 ${preview.value.to_download.length}，已一致 ${preview.value.skipped_count}，冲突 ${preview.value.conflicts.length}`
    )
  } catch (err) {
    errorMessage.value = formatWebDAVError(err, '检查云端差异失败，请稍后重试')
  } finally {
    previewing.value = false
  }
}

const handleSync = async (direction: WebDAVSyncDirection) => {
  if (actionsDisabled.value) return
  syncingDirection.value = direction
  errorMessage.value = ''

  try {
    const res = await syncWebDAV(direction)
    const normalized: WebDAVSyncResult = {
      ...res,
      uploaded: res.uploaded || [],
      downloaded: res.downloaded || [],
      conflicts: res.conflicts || [],
    }
    syncResult.value = normalized
    preview.value = null
    emit('synced', normalized)
    emit('log-action', `WebDAV 同步完成（${direction}）：${normalized.summary}`)
  } catch (err) {
    errorMessage.value = formatWebDAVError(err, '执行云同步失败，请稍后重试')
  } finally {
    syncingDirection.value = null
  }
}
</script>

<template>
  <section class="winui-card sync-panel" data-testid="webdav-sync-panel">
    <div class="panel-header">
      <div class="panel-title-row">
        <SvgIcon name="cloud" :size="16" class="panel-icon" />
        <h3 class="panel-heading">快照同步</h3>
      </div>

      <div class="last-sync-meta" data-testid="webdav-last-sync">
        <SvgIcon name="clock" :size="13" />
        <span v-if="formattedLastSyncAt">上次同步：{{ formattedLastSyncAt }}</span>
        <span v-else>尚未同步</span>
      </div>
    </div>

    <div
      v-if="lastSyncSummaryText"
      class="last-sync-summary"
      data-testid="webdav-last-sync-summary"
    >
      {{ lastSyncSummaryText }}
    </div>

    <div
      v-if="disabledReason"
      class="info-callout muted"
      data-testid="webdav-disabled-notice"
    >
      <SvgIcon name="info" :size="14" />
      <span>{{ disabledReason }}</span>
    </div>

    <div
      v-else-if="hasUnsavedChanges"
      class="info-callout warning"
      data-testid="webdav-unsaved-notice"
    >
      <SvgIcon name="alert-triangle" :size="14" />
      <span>左侧配置有未保存修改，同步将按上次已保存的配置执行。</span>
    </div>

    <div class="sync-actions">
      <button
        type="button"
        class="btn btn-secondary"
        :disabled="actionsDisabled"
        data-testid="webdav-preview-btn"
        @click="handlePreview"
      >
        <SvgIcon
          name="refresh"
          :size="14"
          :class="{ spinning: previewing }"
        />
        <span>{{ previewing ? '检查中...' : '检查差异' }}</span>
      </button>

      <button
        type="button"
        class="btn btn-primary"
        :disabled="actionsDisabled"
        data-testid="webdav-sync-both-btn"
        @click="handleSync('both')"
      >
        <SvgIcon
          :name="syncingDirection === 'both' ? 'refresh' : 'cloud'"
          :size="14"
          :class="{ spinning: syncingDirection === 'both' }"
        />
        <span>{{ syncingDirection === 'both' ? '双向同步中...' : '双向同步' }}</span>
      </button>

      <button
        type="button"
        class="btn btn-secondary"
        :disabled="actionsDisabled"
        data-testid="webdav-sync-push-btn"
        @click="handleSync('push')"
      >
        <SvgIcon
          :name="syncingDirection === 'push' ? 'refresh' : 'cloud-upload'"
          :size="14"
          :class="{ spinning: syncingDirection === 'push' }"
        />
        <span>{{ syncingDirection === 'push' ? '上传中...' : '上传到云端' }}</span>
      </button>

      <button
        type="button"
        class="btn btn-secondary"
        :disabled="actionsDisabled"
        data-testid="webdav-sync-pull-btn"
        @click="handleSync('pull')"
      >
        <SvgIcon
          :name="syncingDirection === 'pull' ? 'refresh' : 'cloud-download'"
          :size="14"
          :class="{ spinning: syncingDirection === 'pull' }"
        />
        <span>{{ syncingDirection === 'pull' ? '拉取中...' : '从云端拉取' }}</span>
      </button>
    </div>

    <div class="repo-safety-note" data-testid="webdav-repo-note">
      <SvgIcon name="info" :size="13" class="safety-icon" />
      <span>拉取的快照只会放进本地备份库，不会改动游戏目录；还原仍需在本地备份页手动操作。</span>
    </div>

    <div
      v-if="errorMessage"
      class="panel-alert error"
      role="alert"
      data-testid="webdav-sync-error"
    >
      <SvgIcon name="alert-triangle" :size="14" class="alert-icon" />
      <span>{{ errorMessage }}</span>
    </div>

    <!-- 差异预览区域 -->
    <div v-if="preview" class="result-section" data-testid="webdav-preview-result">
      <div class="section-subhead">
        <span>差异检查结果</span>
        <span class="subhead-meta">
          本地 {{ preview.local_total }} 份 · 云端 {{ preview.remote_total }} 份
        </span>
      </div>

      <div class="stats-grid">
        <button
          type="button"
          class="stat-tile upload"
          :class="{ clickable: preview.to_upload.length > 0, active: expandedSections.upload }"
          :disabled="preview.to_upload.length === 0"
          :aria-expanded="expandedSections.upload"
          data-testid="preview-stat-upload"
          @click="toggleSection('upload')"
        >
          <span class="stat-label">要上传</span>
          <span class="stat-value mono-font">{{ preview.to_upload.length }}</span>
        </button>

        <button
          type="button"
          class="stat-tile download"
          :class="{ clickable: preview.to_download.length > 0, active: expandedSections.download }"
          :disabled="preview.to_download.length === 0"
          :aria-expanded="expandedSections.download"
          data-testid="preview-stat-download"
          @click="toggleSection('download')"
        >
          <span class="stat-label">要下载</span>
          <span class="stat-value mono-font">{{ preview.to_download.length }}</span>
        </button>

        <div class="stat-tile neutral" data-testid="preview-stat-skipped">
          <span class="stat-label">已一致</span>
          <span class="stat-value mono-font">{{ preview.skipped_count }}</span>
        </div>

        <button
          type="button"
          class="stat-tile conflict"
          :class="{
            clickable: preview.conflicts.length > 0,
            active: expandedSections.conflicts,
            'has-items': preview.conflicts.length > 0,
          }"
          :disabled="preview.conflicts.length === 0"
          :aria-expanded="expandedSections.conflicts"
          data-testid="preview-stat-conflicts"
          @click="toggleSection('conflicts')"
        >
          <span class="stat-label">冲突</span>
          <span class="stat-value mono-font">{{ preview.conflicts.length }}</span>
        </button>
      </div>

      <div
        v-if="
          preview.to_upload.length === 0 &&
          preview.to_download.length === 0 &&
          preview.conflicts.length === 0
        "
        class="all-synced-note"
        data-testid="webdav-all-synced"
      >
        <SvgIcon name="check" :size="14" />
        <span>本地快照和云端已一致，暂无需要传输的内容。</span>
      </div>

      <div class="expandable-lists">
        <!-- 要上传列表 -->
        <div v-if="preview.to_upload.length > 0" class="accordion-block">
          <button
            type="button"
            class="accordion-trigger"
            :aria-expanded="expandedSections.upload"
            data-testid="toggle-upload-list"
            @click="toggleSection('upload')"
          >
            <SvgIcon
              :name="expandedSections.upload ? 'chevron-down' : 'chevron-right'"
              :size="14"
            />
            <span>要上传的快照（{{ preview.to_upload.length }}）</span>
          </button>
          <ul
            v-if="expandedSections.upload"
            class="item-list"
            data-testid="preview-upload-list"
          >
            <li
              v-for="item in preview.to_upload"
              :key="`up-${item.account_id}-${item.snapshot_id}`"
              class="item-row"
            >
              <div class="item-main">
                <span class="item-id mono-font">{{ item.account_id }} / {{ item.snapshot_id }}</span>
                <span v-if="item.note" class="item-note">{{ item.note }}</span>
              </div>
              <div class="item-meta">
                <span v-if="item.total_files">{{ item.total_files }} 个文件</span>
                <span v-if="item.zip_size">{{ formatSize(item.zip_size) }}</span>
              </div>
            </li>
          </ul>
        </div>

        <!-- 要下载列表 -->
        <div v-if="preview.to_download.length > 0" class="accordion-block">
          <button
            type="button"
            class="accordion-trigger"
            :aria-expanded="expandedSections.download"
            data-testid="toggle-download-list"
            @click="toggleSection('download')"
          >
            <SvgIcon
              :name="expandedSections.download ? 'chevron-down' : 'chevron-right'"
              :size="14"
            />
            <span>要下载的快照（{{ preview.to_download.length }}）</span>
          </button>
          <ul
            v-if="expandedSections.download"
            class="item-list"
            data-testid="preview-download-list"
          >
            <li
              v-for="item in preview.to_download"
              :key="`down-${item.account_id}-${item.snapshot_id}`"
              class="item-row"
            >
              <div class="item-main">
                <span class="item-id mono-font">{{ item.account_id }} / {{ item.snapshot_id }}</span>
                <span v-if="item.note" class="item-note">{{ item.note }}</span>
              </div>
              <div class="item-meta">
                <span v-if="item.device_name">来自 {{ item.device_name }}</span>
                <span v-if="item.zip_size">{{ formatSize(item.zip_size) }}</span>
              </div>
            </li>
          </ul>
        </div>

        <!-- 冲突列表 -->
        <div v-if="preview.conflicts.length > 0" class="accordion-block conflict-block">
          <button
            type="button"
            class="accordion-trigger"
            :aria-expanded="expandedSections.conflicts"
            data-testid="toggle-conflict-list"
            @click="toggleSection('conflicts')"
          >
            <SvgIcon
              :name="expandedSections.conflicts ? 'chevron-down' : 'chevron-right'"
              :size="14"
            />
            <span>冲突快照（{{ preview.conflicts.length }}）</span>
          </button>
          <div v-if="expandedSections.conflicts" class="conflict-body" data-testid="preview-conflict-list">
            <p class="conflict-explain">
              两边都改过，已分别保留，不会覆盖任何一份。同步时会另存为独立副本。
            </p>
            <ul class="item-list">
              <li
                v-for="c in preview.conflicts"
                :key="`conf-${c.account_id}-${c.snapshot_id}`"
                class="item-row"
              >
                <div class="item-main">
                  <span class="item-id mono-font">{{ c.account_id }} / {{ c.snapshot_id }}</span>
                  <span v-if="c.reason" class="item-note">{{ c.reason }}</span>
                </div>
              </li>
            </ul>
          </div>
        </div>
      </div>
    </div>

    <!-- 同步完成摘要区域 -->
    <div v-if="syncResult" class="result-section sync-summary-card" data-testid="webdav-sync-result">
      <div class="section-subhead">
        <span class="summary-done-title">
          <SvgIcon name="check" :size="14" class="done-icon" />
          {{ directionLabel(syncResult.direction) }}
        </span>
        <span v-if="syncResult.completed_at" class="subhead-meta">
          {{ formatSyncTimestamp(syncResult.completed_at) }}
        </span>
      </div>

      <div class="summary-metrics">
        <div class="metric-pill" data-testid="result-uploaded">
          <span class="metric-name">已上传</span>
          <span class="metric-val mono-font">
            {{ syncResult.uploaded.length }} 份（{{ formatSize(syncResult.uploaded_bytes) }}）
          </span>
        </div>
        <div class="metric-pill" data-testid="result-downloaded">
          <span class="metric-name">已下载</span>
          <span class="metric-val mono-font">
            {{ syncResult.downloaded.length }} 份（{{ formatSize(syncResult.downloaded_bytes) }}）
          </span>
        </div>
        <div class="metric-pill" data-testid="result-skipped">
          <span class="metric-name">已一致</span>
          <span class="metric-val mono-font">{{ syncResult.skipped_count }} 份</span>
        </div>
        <div
          class="metric-pill"
          :class="{ warning: syncResult.conflicts.length > 0 }"
          data-testid="result-conflicts"
        >
          <span class="metric-name">冲突保留</span>
          <span class="metric-val mono-font">{{ syncResult.conflicts.length }} 份</span>
        </div>
      </div>

      <div
        v-if="syncResult.conflicts.length > 0"
        class="conflict-result-box"
        data-testid="result-conflict-box"
      >
        <div class="conflict-result-head">
          <SvgIcon name="shield-alert" :size="14" />
          <span>两边都改过，已分别保留，不会覆盖任何一份</span>
        </div>
        <ul class="item-list">
          <li
            v-for="c in syncResult.conflicts"
            :key="`res-conf-${c.account_id}-${c.snapshot_id}-${c.preserved_id || ''}`"
            class="item-row"
          >
            <div class="item-main">
              <span class="item-id mono-font">{{ c.account_id }} / {{ c.snapshot_id }}</span>
              <span v-if="c.preserved_id" class="item-note">已另存为 {{ c.preserved_id }}</span>
            </div>
          </li>
        </ul>
      </div>

      <div
        v-if="syncResult.downloaded.length > 0"
        class="pulled-hint"
        data-testid="result-pulled-hint"
      >
        本次拉取的 {{ syncResult.downloaded.length }} 份快照已存入本地备份库，需要应用时请到「本地备份」页手动还原。
      </div>
    </div>

    <div
      v-if="!preview && !syncResult && !errorMessage && !disabledReason"
      class="empty-guide"
      data-testid="webdav-empty-guide"
    >
      <SvgIcon name="cloud" :size="20" class="empty-icon" />
      <p>点击「检查差异」查看本地与云端快照的差别，或直接选择上传、拉取或双向同步。</p>
    </div>
  </section>
</template>

<style scoped>
.sync-panel {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px;
  min-height: 0;
  overflow-y: auto;
}

.panel-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.panel-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.panel-icon {
  color: var(--accent-light);
}

.panel-heading {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
}

.last-sync-meta {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--color-text-muted);
}

.last-sync-summary {
  padding: 6px 10px;
  border-radius: var(--radius-control);
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  font-size: 12px;
  color: var(--color-text-secondary);
}

.info-callout {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  font-size: 12px;
  line-height: 1.45;
}

.info-callout.muted {
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
  color: var(--color-text-secondary);
}

.info-callout.warning {
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.sync-actions {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.repo-safety-note {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  line-height: 1.45;
  color: var(--color-text-muted);
}

.safety-icon {
  color: var(--level-info);
}

.panel-alert {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  font-size: 12px;
  line-height: 1.45;
}

.panel-alert.error {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
}

.alert-icon {
  margin-top: 2px;
}

.result-section {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 12px;
  border-radius: var(--radius-card);
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
}

.section-subhead {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  font-size: 12.5px;
  font-weight: 600;
  color: var(--color-text);
}

.subhead-meta {
  font-size: 12px;
  font-weight: 400;
  color: var(--color-text-muted);
}

.stats-grid {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
}

.stat-tile {
  display: flex;
  flex-direction: column;
  align-items: flex-start;
  gap: 2px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  color: var(--color-text);
  font-family: var(--font-sans);
  text-align: left;
  transition: var(--transition-fast);
}

.stat-tile.clickable {
  cursor: pointer;
}

.stat-tile.clickable:hover {
  background: var(--surface-4);
  border-color: var(--stroke-2);
}

.stat-tile.active {
  border-color: var(--accent);
}

.stat-tile.conflict.has-items {
  background: var(--status-warning-fill);
  border-color: var(--status-warning-stroke);
}

.stat-tile.conflict.has-items .stat-value {
  color: var(--level-warning);
}

.stat-tile.upload .stat-value {
  color: var(--accent-light);
}

.stat-tile.download .stat-value {
  color: var(--level-success);
}

.stat-label {
  font-size: 11.5px;
  color: var(--color-text-secondary);
}

.stat-value {
  font-size: 18px;
  font-weight: 600;
  line-height: 1.2;
}

.all-synced-note {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  color: var(--level-success);
}

.expandable-lists {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.accordion-block {
  border-radius: var(--radius-control);
  background: var(--surface-1);
  border: 1px solid var(--stroke-1);
  overflow: hidden;
}

.accordion-block.conflict-block {
  border-color: var(--status-warning-stroke);
}

.accordion-trigger {
  width: 100%;
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 7px 10px;
  background: transparent;
  border: none;
  color: var(--color-text);
  font-family: var(--font-sans);
  font-size: 12px;
  font-weight: 500;
  cursor: pointer;
  text-align: left;
  transition: var(--transition-fast);
}

.accordion-trigger:hover {
  background: var(--surface-3);
}

.conflict-body {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 0 10px 8px;
}

.conflict-explain {
  margin: 0;
  font-size: 12px;
  line-height: 1.45;
  color: var(--level-warning);
}

.item-list {
  list-style: none;
  margin: 0;
  padding: 0 10px 8px;
  display: flex;
  flex-direction: column;
  gap: 4px;
  max-height: 150px;
  overflow-y: auto;
}

.conflict-body .item-list,
.conflict-result-box .item-list {
  padding: 0;
}

.item-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 5px 8px;
  border-radius: var(--radius-control);
  background: var(--surface-2);
  font-size: 12px;
}

.item-main {
  display: flex;
  flex-direction: column;
  gap: 1px;
  min-width: 0;
}

.item-id {
  color: var(--color-text);
  font-size: 12px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.item-note {
  font-size: 11px;
  color: var(--color-text-muted);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.item-meta {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
  font-size: 11.5px;
  color: var(--color-text-muted);
}

.summary-done-title {
  display: inline-flex;
  align-items: center;
  gap: 6px;
}

.done-icon {
  color: var(--level-success);
}

.summary-metrics {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 8px;
}

.metric-pill {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  padding: 7px 10px;
  border-radius: var(--radius-control);
  background: var(--surface-3);
  border: 1px solid var(--stroke-1);
  font-size: 12px;
}

.metric-pill.warning {
  background: var(--status-warning-fill);
  border-color: var(--status-warning-stroke);
}

.metric-name {
  color: var(--color-text-secondary);
}

.metric-val {
  color: var(--color-text);
  font-weight: 500;
}

.conflict-result-box {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
}

.conflict-result-head {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 500;
  color: var(--level-warning);
}

.pulled-hint {
  font-size: 12px;
  line-height: 1.45;
  color: var(--level-info);
}

.empty-guide {
  flex: 1;
  min-height: 120px;
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 18px;
  border-radius: var(--radius-card);
  background: var(--surface-1);
  border: 1px dashed var(--stroke-2);
  color: var(--color-text-muted);
  font-size: 12.5px;
  text-align: center;
}

.empty-icon {
  color: var(--color-text-disabled);
}
</style>
