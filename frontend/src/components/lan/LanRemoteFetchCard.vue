<script setup lang="ts">
import { computed } from 'vue'
import { formatSize } from '../../utils/format'
import type {
  DiscoveredDevice,
  RemoteBackupItem,
  DownloadedBackupResult,
} from '../../types'
import SvgIcon from '../SvgIcon.vue'

interface Props {
  selectedDevice: DiscoveredDevice | null
  remotePin: string
  connectingRemote: boolean
  connectError: string
  downloadResult: DownloadedBackupResult | null
  downloadError: string
  remoteBackups: RemoteBackupItem[]
  downloadingBackupId: string | null
}

const props = defineProps<Props>()

const emit = defineEmits<{
  (e: 'update:remotePin', value: string): void
  (e: 'connect'): void
  (e: 'download', item: RemoteBackupItem): void
}>()

const remotePinModel = computed({
  get: () => props.remotePin,
  set: (val: string) => emit('update:remotePin', val),
})
</script>

<template>
  <!-- 2. 远程备份获取与导入 -->
  <div class="lan-card fetch-card">
    <div class="card-header">
      <div class="header-title">
        <SvgIcon name="download" :size="18" class="card-icon" />
        <div>
          <h3>获取并导入远程备份</h3>
          <span class="sub-caption">连接所选设备并获取备份</span>
        </div>
      </div>
    </div>

    <div class="card-body">
      <!-- Device connection bar -->
      <div class="connection-bar">
        <div class="conn-target">
          <span class="conn-label">当前目标设备:</span>
          <div v-if="selectedDevice" class="conn-device-chip">
            <span class="chip-name">{{ selectedDevice.name }}</span>
            <span class="chip-addr font-mono">({{ selectedDevice.ip }}:{{ selectedDevice.port }})</span>
          </div>
          <span v-else class="conn-none">未选择设备，请在上方面板选择或添加设备</span>
        </div>

        <div class="conn-pin-box">
          <label class="conn-label">PIN 码:</label>
          <input
            v-model="remotePinModel"
            type="text"
            maxlength="6"
            placeholder="6 位 PIN（可留空）"
            class="input-control pin-input font-mono"
            title="对方开启了 PIN 保护时填入它的 6 位 PIN 码；对方没开启就留空"
            :disabled="!selectedDevice || connectingRemote"
            @keyup.enter="emit('connect')"
          />
        </div>

        <button
          class="btn btn-primary"
          :disabled="!selectedDevice || connectingRemote"
          title="用当前目标设备与 PIN 码拉取它共享的备份列表"
          @click="emit('connect')"
        >
          <SvgIcon
            :name="connectingRemote ? 'refresh' : 'link'"
            :size="14"
            :class="{ spinning: connectingRemote }"
            class="btn-icon"
          />
          <span>{{ connectingRemote ? '正在连接...' : '连接并获取备份列表' }}</span>
        </button>
      </div>

      <!-- Connection error message -->
      <div v-if="connectError" class="alert-error">
        <SvgIcon name="alert-triangle" :size="14" /> {{ connectError }}
      </div>

      <!-- Download success alert -->
      <div v-if="downloadResult" class="alert-success">
        <div class="success-title">
          <SvgIcon name="check" :size="15" /> 已导入到本地备份！
        </div>
        <div class="success-details">
          本地存档编号: <code>{{ downloadResult.account_id }}</code> · 共写入 {{ downloadResult.total_files }} 个文件 ({{ formatSize(downloadResult.total_bytes) }})
          <br />
          来源主机: {{ downloadResult.source_name }} · 下载时间: {{ downloadResult.download_time }}
        </div>
        <div class="success-hint">
          可在「<strong>本地备份</strong>」中查看该配置，并一键还原或对比差异。
        </div>
      </div>

      <!-- Download error message -->
      <div v-if="downloadError" class="alert-error">
        <SvgIcon name="alert-triangle" :size="14" /> {{ downloadError }}
      </div>

      <!-- Remote Backups Card List -->
      <div class="remote-backups-container">
        <div class="backups-header">
          <h4>设备共享的备份列表</h4>
          <span class="count-badge">{{ remoteBackups.length }} 项就绪</span>
        </div>

        <div v-if="remoteBackups.length === 0" class="empty-list remote-empty">
          <span v-if="connectingRemote">正在获取对方的共享列表...</span>
          <span v-else-if="selectedDevice">点上面「连接并获取备份列表」看看对方共享了什么</span>
          <span v-else>请先选择一个目标设备</span>
        </div>

        <div v-else class="remote-backup-grid">
          <div
            v-for="item in remoteBackups"
            :key="item.id"
            class="remote-backup-card"
          >
            <div class="pkg-card-top">
              <div class="pkg-icon-box">
                <SvgIcon name="archive" :size="24" />
              </div>
              <div class="pkg-main-info">
                <div class="pkg-title">{{ item.backup_name }}</div>
                <div class="pkg-filename font-mono">{{ item.filename }}</div>
              </div>
              <div class="pkg-size font-mono text-accent">
                {{ formatSize(item.size) }}
              </div>
            </div>

            <div class="pkg-badges-row">
              <span v-if="item.contains_cfg" class="badge-tag-feature cfg">
                <SvgIcon name="monitor" :size="11" /> CS2 游戏 CFG
              </span>
              <span v-if="item.contains_userdata" class="badge-tag-feature ud">
                <SvgIcon name="user" :size="11" /> 730 准星与键位
              </span>
              <span v-if="item.is_local" class="badge-tag-feature live">
                <SvgIcon name="zap" :size="11" /> 实时打包
              </span>
              <span v-else class="badge-tag-feature zip">
                <SvgIcon name="archive" :size="11" /> ZIP 备份
              </span>
              <span v-if="item.created_at" class="badge-tag-feature time font-mono">
                <SvgIcon name="clock" :size="11" /> {{ item.created_at.replace('T', ' ').slice(0, 16) }}
              </span>
            </div>

            <div class="pkg-card-footer">
              <button
                class="btn btn-primary btn-sm btn-download"
                :disabled="downloadingBackupId !== null"
                title="下载并解压到本地备份列表，之后可在「本地备份」里直接还原或对比"
                @click="emit('download', item)"
              >
                <span v-if="downloadingBackupId === item.id">
                  <SvgIcon name="refresh" :size="13" class="spinning" /> 正在下载并解压...
                </span>
                <span v-else>
                  <SvgIcon name="download" :size="13" /> 下载并导入到本地
                </span>
              </button>
            </div>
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

.btn-primary {
  background: var(--accent);
  color: #fff;
}

.btn-primary:hover:not(:disabled) {
  background: var(--accent-hover);
}

.btn-sm {
  height: var(--control-height-sm);
  padding: 0 10px;
  font-size: 12px;
}

.connection-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 18px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 6px;
  flex-wrap: wrap;
}

.conn-target {
  display: flex;
  align-items: center;
  gap: 8px;
  flex: 1;
  min-width: 240px;
}

.conn-label {
  font-size: 12px;
  color: var(--color-text-muted);
}

.conn-device-chip {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  background: var(--bg-surface);
  padding: 4px 10px;
  border-radius: 4px;
  border: 1px solid var(--border-control);
}

.chip-name {
  font-size: 12px;
  font-weight: 600;
  color: var(--accent-light);
}

.chip-addr {
  font-size: 12px;
  color: var(--color-text-secondary);
}

.conn-none {
  font-size: 12px;
  color: var(--color-text-muted);
  font-style: italic;
}

.conn-pin-box {
  display: flex;
  align-items: center;
  gap: 8px;
}

.input-control {
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 6px;
  padding: 8px 12px;
  color: var(--color-text);
  font-size: 13px;
  height: 36px;
  line-height: 20px;
}

.input-control:focus {
  outline: none;
  border-color: var(--accent);
}

.pin-input {
  width: 170px;
  text-align: center;
  letter-spacing: 2px;
}

.pin-input::placeholder {
  letter-spacing: normal;
}

.alert-error {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  padding: 10px 14px;
  border-radius: 6px;
  font-size: 12px;
  line-height: 1.4;
}

.alert-success {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--level-success);
  padding: 14px 18px;
  border-radius: 6px;
  font-size: 13px;
  line-height: 1.5;
}

.success-title {
  font-weight: 700;
  margin-bottom: 4px;
}

.success-details {
  font-size: 12px;
  color: var(--color-text-secondary);
}

.success-hint {
  font-size: 12px;
  color: var(--color-text);
  margin-top: 6px;
}

.remote-backups-container {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-top: 6px;
}

.backups-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.backups-header h4 {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
  margin: 0;
}

.count-badge {
  font-size: 12px;
  background: var(--bg-surface);
  color: var(--color-text-secondary);
  padding: 2px 8px;
  border-radius: 12px;
}

.empty-list {
  text-align: center;
  padding: 30px;
  color: var(--color-text-muted);
  font-size: 12px;
  background: var(--bg-surface);
  border-radius: 6px;
}

.remote-empty {
  padding: 36px 20px;
}

.remote-backup-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(320px, 1fr));
  gap: 12px;
}

.remote-backup-card {
  padding: 16px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 6px;
  display: flex;
  flex-direction: column;
  gap: 12px;
  transition: all 0.15s ease;
}

.remote-backup-card:hover {
  border-color: var(--accent-light);
  background: var(--bg-surface);
}

.pkg-card-top {
  display: flex;
  align-items: center;
  gap: 12px;
}

.pkg-icon-box {
  font-size: 24px;
}

.pkg-main-info {
  flex: 1;
  overflow: hidden;
}

.pkg-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pkg-filename {
  font-size: 12px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.pkg-size {
  font-size: 13px;
  font-weight: 600;
}

.text-accent {
  color: var(--accent);
  font-weight: 600;
}

.pkg-badges-row {
  display: flex;
  gap: 6px;
  flex-wrap: wrap;
}

.badge-tag-feature {
  font-size: 12px;
  padding: 2px 7px;
  border-radius: 4px;
  font-weight: 600;
}

.badge-tag-feature.cfg {
  background: var(--accent-subtle);
  color: var(--accent);
}

.badge-tag-feature.ud {
  background: var(--status-success-fill);
  color: var(--level-success);
}

.badge-tag-feature.live,
.badge-tag-feature.zip {
  background: var(--accent-subtle);
  color: var(--accent-light);
}

.badge-tag-feature.time {
  background: rgba(148, 163, 184, 0.1);
  color: var(--color-text-secondary);
}

.pkg-card-footer {
  display: flex;
  justify-content: flex-end;
  border-top: 1px solid rgba(255, 255, 255, 0.05);
  padding-top: 10px;
}

.btn-download {
  width: 100%;
  justify-content: center;
}
</style>
