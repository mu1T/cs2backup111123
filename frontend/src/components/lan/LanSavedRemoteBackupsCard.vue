<script setup lang="ts">
import { computed } from 'vue'
import type { UserCardInfo } from '../../types'
import SvgIcon from '../SvgIcon.vue'

interface Props {
  savedRemoteBackups: UserCardInfo[]
  refreshing: boolean
}

const props = defineProps<Props>()

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'delete-remote-backup', remote: UserCardInfo): void
}>()

const parseRemoteBackupMeta = (remote: UserCardInfo) => {
  const notes = remote.notes || ''
  const username = remote.username || ''

  const sourceMatch = notes.match(/来源设备:\s*([^()]+?)(?:\s*\(|$)/)
  const parenMatch = username.match(/\(([^)]+)\)\s*$/)
  const source = sourceMatch?.[1]?.trim() || parenMatch?.[1]?.trim() || '未知设备'

  const timeMatch = notes.match(/下载时间:\s*([^)]+)\)/)
  let time = timeMatch?.[1]?.trim() || ''
  if (!time) {
    const idMatch = remote.account_id.match(/^remote_(\d{4})(\d{2})(\d{2})_(\d{2})(\d{2})(\d{2})(?:_(\d+))?$/)
    if (idMatch) {
      time = `${idMatch[1]}-${idMatch[2]}-${idMatch[3]} ${idMatch[4]}:${idMatch[5]}:${idMatch[6]}`
    }
  }

  const isPortableImport = source.includes('本地导入') || notes.includes('本地导入') || username.includes('本地导入')
  return {
    source,
    time,
    isPortableImport,
    typeLabel: isPortableImport ? '便携包导入' : '局域网下载',
  }
}

const enrichedBackups = computed(() =>
  props.savedRemoteBackups.map((remote) => ({
    remote,
    meta: parseRemoteBackupMeta(remote),
  }))
)
</script>

<template>
  <!-- 3. 已下载 / 导入的远程备份清理列表 -->
  <div class="lan-card saved-remotes-card">
    <div class="card-header">
      <div class="header-title">
        <SvgIcon name="archive" :size="18" class="card-icon" />
        <div>
          <h3>已下载 / 导入的远程备份</h3>
          <span class="sub-caption">保存在本地仓库的远程配置，可在「本地备份」还原或在此清理</span>
        </div>
      </div>
      <div class="header-actions">
        <span class="count-badge">{{ savedRemoteBackups.length }} 项</span>
        <button
          class="btn btn-secondary btn-sm"
          :disabled="refreshing"
          title="刷新已下载或导入的远程备份列表"
          @click="emit('refresh')"
        >
          <SvgIcon name="refresh" :size="13" :class="{ spinning: refreshing }" />
          <span>刷新</span>
        </button>
      </div>
    </div>

    <div class="card-body">
      <div v-if="enrichedBackups.length === 0" class="empty-list compact-empty">
        暂无已下载或导入的远程备份，可通过上方局域网下载或点击「导入便携包」添加。
      </div>

      <div v-else class="saved-remote-list">
        <div
          v-for="{ remote, meta } in enrichedBackups"
          :key="remote.account_id"
          class="saved-remote-item"
          data-testid="saved-remote-backup-item"
        >
          <div class="saved-remote-icon">
            <SvgIcon :name="meta.isPortableImport ? 'upload' : 'download'" :size="16" />
          </div>
          <div class="saved-remote-info">
            <div class="saved-remote-title-row">
              <span class="saved-remote-name">{{ remote.username || remote.account_id }}</span>
              <span
                class="pill-tag"
                :class="meta.isPortableImport ? 'portable' : 'auto'"
              >
                {{ meta.typeLabel }}
              </span>
            </div>
            <div class="saved-remote-meta font-mono">
              <span>{{ remote.account_id }}</span>
              <span class="meta-dot">·</span>
              <span>来源: {{ meta.source }}</span>
              <template v-if="meta.time">
                <span class="meta-dot">·</span>
                <span>{{ meta.time }}</span>
              </template>
            </div>
          </div>
          <div class="saved-remote-actions">
            <button
              class="btn btn-icon-danger btn-sm"
              data-testid="delete-remote-backup"
              title="永久删除该远程备份"
              aria-label="删除远程备份"
              @click="emit('delete-remote-backup', remote)"
            >
              <SvgIcon name="trash" :size="13" />
              <span>删除</span>
            </button>
          </div>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.lan-card {
  padding: 22px;
  background-color: var(--bg-card);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  display: flex;
  flex-direction: column;
}

.saved-remotes-card {
  padding: 18px 20px;
}

.card-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 16px;
  padding-bottom: 12px;
  border-bottom: 1px solid var(--border-color);
}

.header-title {
  display: flex;
  align-items: center;
  gap: 10px;
}

.header-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.card-icon {
  font-size: 20px;
}

.card-header h3 {
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text);
  margin: 0;
}

.sub-caption {
  font-size: 12px;
  color: var(--color-text-muted);
}

.card-body {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.count-badge {
  font-size: 12px;
  background: var(--bg-surface);
  color: var(--color-text-secondary);
  padding: 2px 8px;
  border-radius: 12px;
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

.btn-secondary {
  background: var(--bg-surface);
  color: var(--color-text);
  border: 1px solid var(--border-color);
}

.btn-secondary:hover:not(:disabled) {
  background: var(--bg-surface-alt);
}

.btn-sm {
  height: var(--control-height-sm);
  padding: 0 10px;
  font-size: 12px;
}

.btn-icon-danger {
  background: transparent;
  color: var(--color-text-muted);
  border: 1px solid var(--border-color);
  padding: 0 8px;
}

.btn-icon-danger:hover:not(:disabled) {
  background: var(--status-error-fill);
  border-color: var(--status-error-stroke);
  color: var(--level-error);
}

.empty-list {
  text-align: center;
  padding: 30px;
  color: var(--color-text-muted);
  font-size: 12px;
  background: var(--bg-surface);
  border-radius: 6px;
}

.compact-empty {
  padding: 18px 16px;
}

.saved-remote-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 220px;
  overflow-y: auto;
}

.saved-remote-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 10px 12px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 6px;
  transition: background-color 0.15s ease, border-color 0.15s ease;
}

.saved-remote-item:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
}

.saved-remote-icon {
  width: 30px;
  height: 30px;
  border-radius: 6px;
  background: var(--accent-subtle);
  color: var(--accent-light);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.saved-remote-info {
  flex: 1;
  min-width: 0;
}

.saved-remote-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.saved-remote-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pill-tag {
  font-size: 12px;
  padding: 1px 6px;
  border-radius: 4px;
  font-weight: 600;
}

.pill-tag.auto {
  background: var(--accent-subtle);
  color: var(--accent-light);
}

.pill-tag.portable {
  background: var(--status-success-fill);
  color: var(--level-success);
}

.saved-remote-meta {
  font-size: 12px;
  color: var(--color-text-muted);
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 6px;
  margin-top: 2px;
}

.saved-remote-actions {
  display: inline-flex;
  align-items: center;
  flex-shrink: 0;
}
</style>
