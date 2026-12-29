<script setup lang="ts">
import { computed } from 'vue'
import type { DiscoveredDevice } from '../../types'
import SvgIcon from '../SvgIcon.vue'

interface Props {
  discoveredDevices: DiscoveredDevice[]
  selectedDevice: DiscoveredDevice | null
  refreshingDevices: boolean
  manualIp: string
  manualPort: number
  manualAddError: string
}

const props = defineProps<Props>()

const emit = defineEmits<{
  (e: 'refresh'): void
  (e: 'select-device', dev: DiscoveredDevice): void
  (e: 'remove-manual-device', dev: DiscoveredDevice): void
  (e: 'update:manualIp', value: string): void
  (e: 'update:manualPort', value: number): void
  (e: 'add-manual-device'): void
}>()

const manualIpModel = computed({
  get: () => props.manualIp,
  set: (val: string) => emit('update:manualIp', val),
})

const manualPortModel = computed({
  get: () => props.manualPort,
  set: (val: number) => emit('update:manualPort', val),
})

const formatRelativeTime = (lastSeenStr: string): string => {
  if (!lastSeenStr) return '未知'
  try {
    const diff = (Date.now() - new Date(lastSeenStr).getTime()) / 1000
    if (diff < 5) return '刚刚在线'
    if (diff < 60) return `${Math.floor(diff)} 秒前`
    return `${Math.floor(diff / 60)} 分钟前`
  } catch {
    return '在线'
  }
}

const isSelected = (dev: DiscoveredDevice) =>
  props.selectedDevice?.ip === dev.ip && props.selectedDevice?.port === dev.port
</script>

<template>
  <!-- 1. 局域网设备列表与手动添加 -->
  <div class="discovery-grid">
    <!-- Left: Discovered Devices Card -->
    <div class="lan-card">
      <div class="card-header">
        <div class="header-title">
          <SvgIcon name="search" :size="18" class="card-icon" />
          <div>
            <h3>局域网在线设备</h3>
            <span class="sub-caption">自动发现在线设备</span>
          </div>
        </div>
        <div class="header-actions">
          <button
            class="btn btn-secondary btn-sm"
            :disabled="refreshingDevices"
            title="重新广播并刷新在线设备"
            @click="emit('refresh')"
          >
            <SvgIcon name="refresh" :size="13" :class="{ spinning: refreshingDevices }" />
            <span>{{ refreshingDevices ? '扫描中...' : '刷新设备' }}</span>
          </button>
        </div>
      </div>

      <div class="card-body">
        <div v-if="discoveredDevices.length === 0" class="empty-list">
          <div class="empty-icon">
            <SvgIcon name="wifi" :size="36" />
          </div>
          <div class="empty-title">当前局域网暂未搜索到其他设备</div>
          <div class="empty-sub">
            请确认同一局域网（同一 Wi-Fi 或交换机）下的对方设备已开启共享服务；亦可在右侧手动输入对方 IP 直接连接。
          </div>
        </div>

        <div v-else class="device-list">
          <div
            v-for="dev in discoveredDevices"
            :key="dev.ip + ':' + dev.port"
            class="device-item"
            :class="{ selected: isSelected(dev) }"
            @click="emit('select-device', dev)"
          >
            <div class="device-avatar">
              <SvgIcon name="monitor" :size="20" />
            </div>
            <div class="device-info">
              <div class="device-name-row">
                <span class="device-name">{{ dev.name || 'CS2 客户端' }}</span>
                <span v-if="dev.is_manual" class="pill-tag manual">手动添加</span>
                <span v-else class="pill-tag auto">自动广播</span>
              </div>
              <div class="device-meta font-mono">
                <span class="meta-ip">{{ dev.ip }}:{{ dev.port }}</span>
                <span class="meta-dot">·</span>
                <span class="meta-seen">{{ formatRelativeTime(dev.last_seen) }}</span>
                <span v-if="dev.version && dev.version !== 'manual'" class="meta-ver">v{{ dev.version }}</span>
              </div>
            </div>

            <div class="device-action">
              <button
                class="btn btn-sm"
                :class="isSelected(dev) ? 'btn-primary' : 'btn-secondary'"
                title="选中这台设备作为下载目标，之后可在下方获取它的共享备份"
                @click.stop="emit('select-device', dev)"
              >
                <template v-if="isSelected(dev)">
                  <SvgIcon name="check" :size="13" /> 已选中
                </template>
                <template v-else>连接</template>
              </button>
              <button
                v-if="dev.is_manual"
                class="btn btn-icon-danger btn-sm"
                data-testid="delete-manual-device"
                title="移除该手动添加的设备"
                aria-label="移除手动添加的设备"
                @click.stop="emit('remove-manual-device', dev)"
              >
                <SvgIcon name="trash" :size="13" />
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <!-- Right: Manual Add Device Card -->
    <div class="lan-card">
      <div class="card-header">
        <div class="header-title">
          <SvgIcon name="plus" :size="18" class="card-icon" />
          <div>
            <h3>手动添加局域网设备</h3>
            <span class="sub-caption">适用于局域网路由器阻断 UDP 广播场景</span>
          </div>
        </div>
      </div>

      <div class="card-body">
        <p class="pin-desc">
          若由于路由器 AP 隔离、网吧交换机策略导致无法自动广播发现，可直接在此输入目标主机的局域网 IP 与端口进行直连。
        </p>
        <p class="field-hint">
          用 ZeroTier / Tailscale 这类内网穿透工具时，<strong>自动发现一定不会工作</strong>——UDP 广播过不了路由器，虚拟网段收不到。
          这种情况请用上面的方式手动填对方在虚拟网段里的 IP。
        </p>

        <div class="form-grid">
          <div class="form-col" style="flex: 2;">
            <label class="field-label">目标主机 IP 地址:</label>
            <input
              v-model="manualIpModel"
              type="text"
              placeholder="例如: 192.168.1.108"
              class="input-control font-mono"
              title="对方设备的局域网 IPv4 地址，可在对方「本机共享服务」面板的访问地址里看到"
              @keyup.enter="emit('add-manual-device')"
            />
          </div>
          <div class="form-col" style="flex: 1;">
            <label class="field-label">端口:</label>
            <input
              v-model.number="manualPortModel"
              type="number"
              min="1"
              max="65535"
              class="input-control font-mono"
              title="对方共享服务的监听端口，默认 8765；对方改过端口的话要跟着改"
              @keyup.enter="emit('add-manual-device')"
            />
          </div>
        </div>

        <div v-if="manualAddError" class="alert-error">
          {{ manualAddError }}
        </div>

        <div class="manual-actions">
          <button
            class="btn btn-primary btn-sm"
            :disabled="!manualIpModel.trim()"
            title="把该地址加入设备列表并立即尝试连接（适用于路由器阻断了自动广播的情况）"
            @click="emit('add-manual-device')"
          >
            <SvgIcon name="plus" :size="13" />
            <span>添加并开始连接</span>
          </button>
        </div>

        <div class="security-tips">
          <SvgIcon name="info" :size="14" class="tip-icon" />
          <span>提示：在对方电脑的「本机共享服务」面板中，即可查看到对方的局域网 IP 与当前端口。</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.discovery-grid {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(360px, 1fr));
  gap: 16px;
}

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

.device-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
  max-height: 280px;
  overflow-y: auto;
}

.device-item {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 12px 14px;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 6px;
  cursor: pointer;
  transition: all 0.15s ease;
}

.device-item:hover {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
}

.device-item.selected {
  border-color: var(--accent);
  background: var(--tone-accent-weak);
}

.device-avatar {
  font-size: 20px;
}

.device-info {
  flex: 1;
  overflow: hidden;
}

.device-name-row {
  display: flex;
  align-items: center;
  gap: 8px;
}

.device-name {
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

.pill-tag.manual {
  background: var(--accent-subtle);
  color: var(--accent);
}

.device-meta {
  font-size: 12px;
  color: var(--color-text-muted);
  display: flex;
  gap: 6px;
  margin-top: 2px;
}

.meta-ip {
  color: var(--color-text-secondary);
}

.meta-seen,
.meta-ver {
  color: var(--color-text-muted);
}

.device-action {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.pin-desc {
  font-size: 12px;
  color: var(--color-text-muted);
  line-height: 1.5;
}

.field-hint {
  margin: 0 0 10px;
  font-size: 11.5px;
  line-height: 1.6;
  color: var(--color-text-muted);
}

.field-hint strong {
  color: var(--color-text-secondary);
}

.form-grid {
  display: grid;
  grid-template-columns: 1fr 1fr;
  gap: 12px;
}

.form-col {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label {
  font-size: 12px;
  color: var(--color-text-muted);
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

.alert-error {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  padding: 10px 14px;
  border-radius: 6px;
  font-size: 12px;
  line-height: 1.4;
}

.manual-actions {
  display: flex;
  justify-content: flex-end;
}

.security-tips {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--color-text-muted);
  line-height: 1.4;
}

.empty-list {
  text-align: center;
  padding: 30px;
  color: var(--color-text-muted);
  font-size: 12px;
  background: var(--bg-surface);
  border-radius: 6px;
}

.empty-icon {
  font-size: 28px;
  margin-bottom: 8px;
}

.empty-title {
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
  margin-bottom: 4px;
}

.empty-sub {
  font-size: 12px;
  color: var(--color-text-muted);
  max-width: 400px;
  margin: 0 auto;
  line-height: 1.5;
}
</style>
