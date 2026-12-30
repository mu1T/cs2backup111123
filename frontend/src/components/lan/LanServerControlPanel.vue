<script setup lang="ts">
import { ref, computed, watch, onUnmounted } from 'vue'
import type { LANServerStatus } from '../../types'
import { generateQrCodeSvg, type QrCodeSvgData } from '../../utils/qrcode'
import SvgIcon from '../SvgIcon.vue'

export interface RateOption {
  value: number
  label: string
}

interface Props {
  status: LANServerStatus
  port: number
  shareName: string
  rateLimit: number
  bindAddress: string
  availableAddresses: string[]
  rateOptions: RateOption[]
}

const props = defineProps<Props>()

const emit = defineEmits<{
  (e: 'update:port', value: number): void
  (e: 'update:shareName', value: string): void
  (e: 'update:rateLimit', value: number): void
  (e: 'update:bindAddress', value: string): void
  (e: 'rate-limit-change', value: number): void
  (e: 'bind-address-change', value: string): void
  (e: 'toggle-pin'): void
  (e: 'regenerate-pin'): void
}>()

const portModel = computed({
  get: () => props.port,
  set: (val: number) => emit('update:port', val),
})

const shareNameModel = computed({
  get: () => props.shareName,
  set: (val: string) => emit('update:shareName', val),
})

const copySuccess = ref(false)
const copyPinSuccess = ref(false)
const selectedQrUrl = ref('')
let copyUrlTimer: number | null = null
let copyPinTimer: number | null = null

const allShareUrls = computed(() => {
  const list = props.status.all_urls?.length ? props.status.all_urls : props.status.url ? [props.status.url] : []
  return list.filter(Boolean)
})

watch(
  [() => props.status.url, allShareUrls],
  ([primary, list]) => {
    if (!selectedQrUrl.value || !list.includes(selectedQrUrl.value)) {
      selectedQrUrl.value = primary || list[0] || ''
    }
  },
  { immediate: true }
)

const activeShareUrl = computed(() => selectedQrUrl.value || props.status.url || '')

const qrCode = computed<QrCodeSvgData | null>(() => {
  if (!props.status.running || !activeShareUrl.value) return null
  try {
    return generateQrCodeSvg(activeShareUrl.value, 4)
  } catch {
    return null
  }
})

const copyUrl = () => {
  if (!activeShareUrl.value) return
  navigator.clipboard.writeText(activeShareUrl.value)
  copySuccess.value = true
  if (copyUrlTimer) clearTimeout(copyUrlTimer)
  copyUrlTimer = window.setTimeout(() => {
    copySuccess.value = false
    copyUrlTimer = null
  }, 2000)
}

const copyPin = () => {
  if (!props.status.pin) return
  navigator.clipboard.writeText(props.status.pin)
  copyPinSuccess.value = true
  if (copyPinTimer) clearTimeout(copyPinTimer)
  copyPinTimer = window.setTimeout(() => {
    copyPinSuccess.value = false
    copyPinTimer = null
  }, 2000)
}

const onRateLimitChange = (event: Event) => {
  const val = Number((event.target as HTMLSelectElement).value)
  emit('update:rateLimit', val)
  emit('rate-limit-change', val)
}

const onBindAddressChange = (event: Event) => {
  const val = (event.target as HTMLSelectElement).value
  emit('update:bindAddress', val)
  emit('bind-address-change', val)
}

onUnmounted(() => {
  if (copyUrlTimer) clearTimeout(copyUrlTimer)
  if (copyPinTimer) clearTimeout(copyPinTimer)
})
</script>

<template>
  <!-- Two-column Grid: Server Control & PIN Security -->
  <div class="lan-grid">
    <!-- 1. 共享控制卡片 -->
    <div class="lan-card">
      <div class="card-header">
        <div class="header-title">
          <SvgIcon name="wifi" :size="18" class="card-icon" />
          <h3>局域网服务状态</h3>
        </div>
        <span class="status-pill" :class="status.running ? 'online' : 'offline'">
          <span class="dot"></span>
          {{ status.running ? '正在运行' : '已停止' }}
        </span>
      </div>

      <div class="card-body">
        <div class="form-row">
          <label class="field-label">共享访问地址:</label>
          <div class="url-copy-box">
            <input
              type="text"
              class="url-input"
              readonly
              title="本机共享服务的访问地址，发给同一局域网内的队友即可打开下载页"
              :value="status.running ? activeShareUrl : '服务未启动'"
              :placeholder="status.running ? '' : '请先点击上方按钮启动服务'"
            />
            <button
              class="btn btn-secondary btn-sm"
              :disabled="!status.running"
              title="复制访问链接"
              @click="copyUrl"
            >
              <span v-if="copySuccess"><SvgIcon name="check" :size="13" /> 已复制</span>
              <span v-else>复制</span>
            </button>
          </div>
        </div>

        <!-- Live SVG QR Code for mobile / netcafe scan -->
        <div v-if="status.running && qrCode" class="qr-share-box" data-testid="lan-qr-card">
          <div class="qr-svg-frame">
            <svg
              class="qr-svg"
              :viewBox="qrCode.viewBox"
              shape-rendering="crispEdges"
              role="img"
              :aria-label="`局域网共享二维码 ${activeShareUrl}`"
              data-testid="lan-qr-svg"
            >
              <rect width="100%" height="100%" fill="#ffffff" />
              <path :d="qrCode.pathData" fill="#111827" />
            </svg>
          </div>
          <div class="qr-share-info">
            <div class="qr-share-title">扫码直达网页下载</div>
            <p class="qr-share-hint">
              同一局域网下手机或另一台电脑扫码直接打开，免手输 IP；大文件自动走浏览器流式下载。
            </p>
            <div v-if="allShareUrls.length > 1" class="multi-ip-list">
              <button
                v-for="u in allShareUrls"
                :key="u"
                type="button"
                class="ip-chip ip-chip-btn"
                :class="{ active: u === activeShareUrl }"
                @click="selectedQrUrl = u"
              >
                {{ u }}
              </button>
            </div>
          </div>
        </div>

        <div class="form-grid">
          <div class="form-col">
            <label class="field-label">监听端口:</label>
            <input
              v-model.number="portModel"
              type="number"
              min="1024"
              max="65535"
              class="input-control"
              title="共享服务监听的端口，范围 1024-65535；被其他程序占用时换一个再启动"
              :disabled="status.running"
            />
          </div>
          <div class="form-col">
            <label class="field-label">设备主机名:</label>
            <input
              v-model="shareNameModel"
              type="text"
              class="input-control"
              placeholder="我的 CS2 共享主机"
              title="显示在其他设备「局域网设备」列表里的名字，方便队友认出是哪台电脑"
              :disabled="status.running"
            />
          </div>
          <div class="form-col">
            <label class="field-label">上传限速:</label>
            <select
              :value="rateLimit"
              class="input-control"
              title="限制别人从你这台机器下载的速度；改档立即生效，不用重启服务"
              @change="onRateLimitChange"
            >
              <option v-for="o in rateOptions" :key="o.value" :value="o.value">{{ o.label }}</option>
            </select>
          </div>
          <div class="form-col">
            <label class="field-label">监听网卡:</label>
            <select
              :value="bindAddress"
              class="input-control"
              title="只在这张网卡上提供服务；装 ZeroTier / Tailscale 时选虚拟网卡的地址。重启共享服务后生效"
              @change="onBindAddressChange"
            >
              <option value="">全部网卡（默认）</option>
              <option v-for="ip in availableAddresses" :key="ip" :value="ip">{{ ip }}</option>
            </select>
          </div>
        </div>

        <div class="stats-summary">
          <div class="stat-item">
            <span class="stat-label">已共享项:</span>
            <span class="stat-value text-accent">{{ status.shared_count }} 个</span>
          </div>
          <div class="stat-item">
            <span class="stat-label">当前活跃连接:</span>
            <span class="stat-value">{{ status.connections }}</span>
          </div>
        </div>
      </div>
    </div>

    <!-- 2. PIN 保护控制卡片 -->
    <div class="lan-card">
      <div class="card-header">
        <div class="header-title">
          <SvgIcon name="lock" :size="18" class="card-icon" />
          <h3>PIN 码访问保护</h3>
        </div>
        <label class="switch-container">
          <input
            type="checkbox"
            :checked="status.pin_enabled"
            title="开启后，其他设备访问本机共享服务需要输入 6 位 PIN 码"
            @change="emit('toggle-pin')"
          />
          <span class="switch-slider"></span>
        </label>
      </div>

      <div class="card-body">
        <p class="pin-desc">
          启用后，其他设备访问此客户端需要输入 6 位 PIN 码。
        </p>

        <div class="pin-display-card" :class="{ disabled: !status.pin_enabled }">
          <div class="pin-label">当前访问 PIN 码</div>
          <div class="pin-code-row">
            <span class="pin-number font-mono">{{ status.pin }}</span>
            <div class="pin-actions">
              <button
                class="btn btn-secondary btn-sm"
                title="复制 PIN 码"
                @click="copyPin"
              >
                <span v-if="copyPinSuccess"><SvgIcon name="check" :size="13" /> 已复制</span>
                <span v-else>复制</span>
              </button>
              <button
                class="btn btn-secondary btn-sm"
                title="随机重置"
                @click="emit('regenerate-pin')"
              >
                <SvgIcon name="refresh" :size="13" />
                <span>刷新</span>
              </button>
            </div>
          </div>
        </div>

        <div class="security-tips">
          <SvgIcon name="shield" :size="14" class="tip-icon" />
          <span>连续输错 5 次将临时锁定 30 秒。</span>
        </div>
      </div>
    </div>
  </div>
</template>

<style scoped>
.lan-grid {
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

.card-icon {
  font-size: 20px;
}

.card-header h3 {
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text);
  margin: 0;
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

.form-row {
  display: flex;
  flex-direction: column;
  gap: 6px;
}

.field-label {
  font-size: 12px;
  color: var(--color-text-muted);
}

.url-copy-box {
  display: flex;
  gap: 8px;
}

.url-input {
  flex: 1;
  background: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: 6px;
  padding: 8px 12px;
  color: var(--accent-light);
  font-family: monospace;
  font-size: 13px;
}

.multi-ip-box {
  background: var(--bg-app-alt);
  padding: 8px 12px;
  border-radius: 6px;
  font-size: 12px;
}

.multi-ip-title {
  color: var(--color-text-muted);
  margin-right: 8px;
}

.multi-ip-list {
  display: inline-flex;
  gap: 6px;
  flex-wrap: wrap;
}

.ip-chip {
  background: var(--bg-surface);
  padding: 2px 6px;
  border-radius: 4px;
  color: var(--color-text-secondary);
  font-family: monospace;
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

select.input-control {
  padding: 0 10px;
  cursor: pointer;
}

.input-control:focus {
  outline: none;
  border-color: var(--accent);
}

.stats-summary {
  display: flex;
  justify-content: space-between;
  padding: 10px 14px;
  background: var(--bg-surface);
  border-radius: 6px;
  font-size: 12px;
}

.stat-item {
  display: flex;
  gap: 6px;
}

.stat-label {
  color: var(--color-text-muted);
}

.text-accent {
  color: var(--accent);
  font-weight: 600;
}

/* Switch */
.switch-container {
  position: relative;
  display: inline-block;
  width: 44px;
  height: 24px;
}

.switch-container input {
  opacity: 0;
  width: 0;
  height: 0;
}

.switch-slider {
  position: absolute;
  cursor: pointer;
  top: 0;
  left: 0;
  right: 0;
  bottom: 0;
  background-color: var(--border-control);
  transition: 0.3s;
  border-radius: 24px;
}

.switch-slider:before {
  position: absolute;
  content: "";
  height: 18px;
  width: 18px;
  left: 3px;
  bottom: 3px;
  background-color: white;
  transition: 0.3s;
  border-radius: 50%;
}

input:checked + .switch-slider {
  background-color: var(--accent);
}

input:checked + .switch-slider:before {
  transform: translateX(20px);
}

.pin-desc {
  font-size: 12px;
  color: var(--color-text-muted);
  line-height: 1.5;
}

.pin-display-card {
  background: var(--bg-app-alt);
  border: 1px solid var(--border-color);
  border-radius: 8px;
  padding: 14px 16px;
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.pin-display-card.disabled {
  opacity: 0.5;
}

.pin-label {
  font-size: 12px;
  color: var(--color-text-muted);
  text-transform: uppercase;
  letter-spacing: 1px;
}

.pin-code-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
}

.pin-number {
  font-size: 24px;
  font-weight: 700;
  letter-spacing: 4px;
  color: var(--accent);
}

.pin-actions {
  display: flex;
  gap: 6px;
}

.security-tips {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 12px;
  color: var(--color-text-muted);
  line-height: 1.4;
}

.qr-share-box {
  display: flex;
  align-items: center;
  gap: 14px;
  padding: 12px;
  border-radius: var(--radius-card);
  background: var(--bg-app-alt);
  border: 1px solid var(--border-color);
}

.qr-svg-frame {
  width: 112px;
  height: 112px;
  padding: 6px;
  border-radius: var(--radius-control);
  background: #ffffff;
  flex-shrink: 0;
  display: flex;
  align-items: center;
  justify-content: center;
}

.qr-svg {
  width: 100%;
  height: 100%;
  display: block;
}

.qr-share-info {
  display: flex;
  flex-direction: column;
  gap: 6px;
  min-width: 0;
  flex: 1;
}

.qr-share-title {
  font-size: 13px;
  font-weight: 600;
  color: var(--color-text);
}

.qr-share-hint {
  margin: 0;
  font-size: 12px;
  line-height: 1.45;
  color: var(--color-text-muted);
}

.ip-chip-btn {
  cursor: pointer;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  transition: var(--transition-fast);
}

.ip-chip-btn:hover {
  border-color: var(--border-control-hover);
  color: var(--color-text);
}

.ip-chip-btn.active {
  background: var(--tone-info-weak);
  border-color: var(--tone-info-stroke);
  color: var(--accent-light);
}
</style>
