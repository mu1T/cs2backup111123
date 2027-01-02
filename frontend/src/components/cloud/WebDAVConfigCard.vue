<script setup lang="ts">
import { ref, computed, watch, onMounted } from 'vue'
import SvgIcon from '../SvgIcon.vue'
import type {
  WebDAVConfigView,
  WebDAVSaveConfigRequest,
  WebDAVConnectionTestResult,
} from '../../types'
import {
  getWebDAVConfig,
  saveWebDAVConfig,
  testWebDAVConnection,
} from '../../utils/wails'
import { useHibernationGuard } from '../../utils/hibernation'
import { formatWebDAVError } from './webdavErrors'

interface Props {
  config?: WebDAVConfigView | null
}

const props = withDefaults(defineProps<Props>(), {
  config: undefined,
})

const emit = defineEmits<{
  (e: 'loaded', view: WebDAVConfigView): void
  (e: 'saved', view: WebDAVConfigView): void
  (e: 'dirty-change', dirty: boolean): void
  (e: 'log-action', msg: string): void
}>()

interface WebDAVPreset {
  id: string
  label: string
  url: string
  hint: string
}

const PRESETS: WebDAVPreset[] = [
  {
    id: 'jianguoyun',
    label: '坚果云',
    url: 'https://dav.jianguoyun.com/dav/',
    hint: '填入坚果云 WebDAV 地址（请使用安全选项里的应用密码）',
  },
  {
    id: 'alist',
    label: 'Alist',
    url: 'https://你的域名/dav/',
    hint: '填入 Alist WebDAV 地址模板，请替换成你的域名',
  },
  {
    id: 'nextcloud',
    label: 'Nextcloud',
    url: 'https://你的域名/remote.php/dav/files/用户名/',
    hint: '填入 Nextcloud WebDAV 地址模板，请替换成你的域名和用户名',
  },
  {
    id: 'nas',
    label: 'NAS',
    url: 'http://192.168.1.2:5005/',
    hint: '填入局域网 NAS 地址模板（若用 http，需手动开启下方允许 HTTP 开关）',
  },
]

const loading = ref(false)
const saving = ref(false)
const testing = ref(false)

const enabled = ref(false)
const endpointUrl = ref('')
const remotePath = ref('/cs2backup')
const username = ref('')
const passwordInput = ref('')
const hasPassword = ref(false)
const clearPassword = ref(false)
const allowInsecureHttp = ref(false)
const showPassword = ref(false)

const savedBaseline = ref<{
  enabled: boolean
  endpoint_url: string
  remote_path: string
  username: string
  has_password: boolean
  allow_insecure_http: boolean
} | null>(null)

const testResult = ref<WebDAVConnectionTestResult | null>(null)
const feedbackError = ref('')
const saveSuccessText = ref('')

const isBusy = computed(() => testing.value || saving.value)
useHibernationGuard(isBusy)

const isDirty = computed(() => {
  const base = savedBaseline.value
  if (!base) return false
  return (
    enabled.value !== base.enabled ||
    endpointUrl.value.trim() !== base.endpoint_url ||
    (remotePath.value.trim() || '/cs2backup') !== base.remote_path ||
    username.value.trim() !== base.username ||
    allowInsecureHttp.value !== base.allow_insecure_http ||
    passwordInput.value !== '' ||
    clearPassword.value
  )
})

watch(
  isDirty,
  (dirty) => {
    emit('dirty-change', dirty)
  },
  { immediate: true }
)

const passwordPlaceholder = computed(() => {
  if (clearPassword.value) return '保存后将清除已保存的密码'
  if (hasPassword.value) return '已保存，留空不修改'
  return '请输入密码或应用专用密码'
})

const isHttpUrlWithoutToggle = computed(() => {
  const trimmed = endpointUrl.value.trim().toLowerCase()
  return trimmed.startsWith('http://') && !allowInsecureHttp.value
})

const applyConfigView = (view: WebDAVConfigView) => {
  const normalizedRemotePath = (view.remote_path || '/cs2backup').trim() || '/cs2backup'
  enabled.value = Boolean(view.enabled)
  endpointUrl.value = view.endpoint_url || ''
  remotePath.value = normalizedRemotePath
  username.value = view.username || ''
  hasPassword.value = Boolean(view.has_password)
  allowInsecureHttp.value = Boolean(view.allow_insecure_http)
  passwordInput.value = ''
  clearPassword.value = false
  showPassword.value = false
  savedBaseline.value = {
    enabled: Boolean(view.enabled),
    endpoint_url: (view.endpoint_url || '').trim(),
    remote_path: normalizedRemotePath,
    username: (view.username || '').trim(),
    has_password: Boolean(view.has_password),
    allow_insecure_http: Boolean(view.allow_insecure_http),
  }
}

const configIdentityKey = (view: WebDAVConfigView | null | undefined) => {
  if (!view) return ''
  return JSON.stringify([
    Boolean(view.enabled),
    (view.endpoint_url || '').trim(),
    (view.remote_path || '/cs2backup').trim() || '/cs2backup',
    (view.username || '').trim(),
    Boolean(view.has_password),
    Boolean(view.allow_insecure_http),
  ])
}

let lastAppliedExternalKey = ''

watch(
  () => props.config,
  (next) => {
    if (!next) return
    const key = configIdentityKey(next)
    if (key === lastAppliedExternalKey) return
    lastAppliedExternalKey = key
    applyConfigView(next)
  },
  { immediate: true }
)

const loadConfig = async () => {
  loading.value = true
  feedbackError.value = ''
  try {
    const view = await getWebDAVConfig()
    lastAppliedExternalKey = configIdentityKey(view)
    applyConfigView(view)
    emit('loaded', view)
  } catch (err) {
    feedbackError.value = formatWebDAVError(err, '读取云同步配置失败')
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  if (props.config === undefined) {
    void loadConfig()
  }
})

const buildRequest = (): WebDAVSaveConfigRequest => ({
  enabled: enabled.value,
  endpoint_url: endpointUrl.value.trim(),
  remote_path: remotePath.value.trim() || '/cs2backup',
  username: username.value.trim(),
  password: clearPassword.value ? '' : passwordInput.value,
  clear_password: clearPassword.value,
  allow_insecure_http: allowInsecureHttp.value,
})

const applyPreset = (preset: WebDAVPreset) => {
  endpointUrl.value = preset.url
  testResult.value = null
  feedbackError.value = ''
  saveSuccessText.value = ''
}

const handleClearSavedPassword = () => {
  clearPassword.value = true
  passwordInput.value = ''
  showPassword.value = false
  saveSuccessText.value = ''
}

const handleUndoClearPassword = () => {
  clearPassword.value = false
}

const handlePasswordInput = () => {
  if (passwordInput.value.length > 0 && clearPassword.value) {
    clearPassword.value = false
  }
}

const handleTestConnection = async () => {
  if (isBusy.value) return
  testing.value = true
  feedbackError.value = ''
  saveSuccessText.value = ''
  testResult.value = null

  try {
    const res = await testWebDAVConnection(buildRequest())
    if (res && res.success) {
      testResult.value = res
      emit('log-action', `WebDAV 连接测试通过（延迟 ${res.latency_ms} ms）`)
    } else {
      feedbackError.value = formatWebDAVError(res?.message, '连接测试失败，请检查服务器地址和账号密码')
    }
  } catch (err) {
    feedbackError.value = formatWebDAVError(err, '连接测试失败，请检查服务器地址和账号密码')
  } finally {
    testing.value = false
  }
}

const handleSave = async () => {
  if (isBusy.value) return
  saving.value = true
  feedbackError.value = ''
  saveSuccessText.value = ''

  try {
    const savedView = await saveWebDAVConfig(buildRequest())
    lastAppliedExternalKey = configIdentityKey(savedView)
    applyConfigView(savedView)
    saveSuccessText.value = '配置已保存'
    emit('saved', savedView)
    emit('log-action', `已保存 WebDAV 云同步配置（${savedView.enabled ? '已启用' : '已停用'}）`)
  } catch (err) {
    feedbackError.value = formatWebDAVError(err, '保存配置失败')
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <section class="winui-card config-card" data-testid="webdav-config-card">
    <div class="card-top">
      <div class="card-title-row">
        <SvgIcon name="settings" :size="16" class="card-icon" />
        <h3 class="card-heading">WebDAV 连接配置</h3>
        <span v-if="isDirty" class="dirty-badge" data-testid="webdav-dirty-badge">未保存</span>
      </div>

      <label class="enable-toggle" title="开启后可在右侧检查差异并同步本地快照">
        <span class="enable-label">{{ enabled ? '已启用' : '未启用' }}</span>
        <input
          v-model="enabled"
          type="checkbox"
          class="win-switch"
          :disabled="loading || isBusy"
          aria-label="启用 WebDAV 云同步"
          data-testid="webdav-enabled-toggle"
        />
      </label>
    </div>

    <div class="presets-row">
      <span class="presets-label">常用地址模板：</span>
      <div class="presets-list">
        <button
          v-for="preset in PRESETS"
          :key="preset.id"
          type="button"
          class="preset-chip"
          :title="preset.hint"
          :disabled="loading || isBusy"
          :data-testid="`webdav-preset-${preset.id}`"
          @click="applyPreset(preset)"
        >
          {{ preset.label }}
        </button>
      </div>
    </div>

    <div class="form-body">
      <div class="field-group">
        <label class="field-label" for="webdav-endpoint-url">服务器地址</label>
        <input
          id="webdav-endpoint-url"
          v-model="endpointUrl"
          type="text"
          class="input-control full-input mono-font"
          placeholder="例如 https://dav.jianguoyun.com/dav/"
          autocomplete="off"
          :disabled="loading || isBusy"
          data-testid="webdav-endpoint-input"
        />
      </div>

      <div class="field-grid-2">
        <div class="field-group">
          <label class="field-label" for="webdav-remote-path">远程目录</label>
          <input
            id="webdav-remote-path"
            v-model="remotePath"
            type="text"
            class="input-control full-input mono-font"
            placeholder="/cs2backup"
            autocomplete="off"
            :disabled="loading || isBusy"
            data-testid="webdav-remote-path-input"
          />
        </div>

        <div class="field-group">
          <label class="field-label" for="webdav-username">用户名</label>
          <input
            id="webdav-username"
            v-model="username"
            type="text"
            class="input-control full-input"
            placeholder="网盘账号或邮箱"
            autocomplete="off"
            :disabled="loading || isBusy"
            data-testid="webdav-username-input"
          />
        </div>
      </div>

      <div class="field-group">
        <div class="field-label-row">
          <label class="field-label" for="webdav-password">密码 / 应用密码</label>
          <button
            v-if="hasPassword && !clearPassword"
            type="button"
            class="inline-danger-link"
            :disabled="loading || isBusy"
            data-testid="webdav-clear-password-btn"
            @click="handleClearSavedPassword"
          >
            清除已保存的密码
          </button>
          <button
            v-else-if="clearPassword"
            type="button"
            class="inline-neutral-link"
            :disabled="loading || isBusy"
            data-testid="webdav-undo-clear-password-btn"
            @click="handleUndoClearPassword"
          >
            撤销清除
          </button>
        </div>

        <div class="password-input-wrap">
          <input
            id="webdav-password"
            v-model="passwordInput"
            :type="showPassword ? 'text' : 'password'"
            class="input-control full-input password-input"
            :placeholder="passwordPlaceholder"
            autocomplete="new-password"
            :disabled="loading || isBusy"
            data-testid="webdav-password-input"
            @input="handlePasswordInput"
          />
          <button
            type="button"
            class="eye-toggle-btn"
            :title="showPassword ? '隐藏输入内容' : '显示输入内容'"
            :aria-label="showPassword ? '隐藏输入内容' : '显示输入内容'"
            :disabled="loading || isBusy"
            data-testid="webdav-toggle-password-visibility"
            @click="showPassword = !showPassword"
          >
            <SvgIcon :name="showPassword ? 'eye-off' : 'eye'" :size="14" />
          </button>
        </div>
      </div>

      <div class="http-toggle-box" :class="{ active: allowInsecureHttp }">
        <label class="http-toggle-row">
          <div class="http-toggle-text">
            <span class="http-toggle-title">允许 HTTP（仅局域网 NAS）</span>
            <span class="http-toggle-hint">默认仅支持 HTTPS；明文 HTTP 仅适合受信任的内网 NAS，公网勿开。</span>
          </div>
          <input
            v-model="allowInsecureHttp"
            type="checkbox"
            class="win-switch"
            :disabled="loading || isBusy"
            aria-label="允许 HTTP（仅局域网 NAS）"
            data-testid="webdav-http-toggle"
          />
        </label>

        <div
          v-if="allowInsecureHttp"
          class="http-warning-line"
          data-testid="webdav-http-warning"
        >
          <SvgIcon name="shield-alert" :size="13" />
          <span>明文 HTTP 传输不会加密账号与密码，请仅用于局域网设备。</span>
        </div>

        <div
          v-else-if="isHttpUrlWithoutToggle"
          class="http-hint-line"
          data-testid="webdav-http-needed-hint"
        >
          <SvgIcon name="info" :size="13" />
          <span>当前地址是 http://，测试或保存前请开启上方开关，或改用 https://。</span>
        </div>
      </div>

      <div class="dpapi-note" data-testid="webdav-dpapi-note">
        <SvgIcon name="shield-check" :size="14" class="dpapi-icon" />
        <span>密码使用 Windows 的账户加密（DPAPI）保存，不会以明文形式离开这台电脑。</span>
      </div>

      <div
        v-if="testResult"
        class="status-banner success"
        role="status"
        data-testid="webdav-test-result"
      >
        <SvgIcon name="check" :size="14" class="banner-icon" />
        <div class="banner-text">
          <span>
            连接正常<template v-if="testResult.status_code">（HTTP {{ testResult.status_code }}）</template>，延迟
            {{ testResult.latency_ms }} ms；{{
              testResult.remote_path_exists
                ? '远程目录已存在'
                : '远程目录暂未创建（首次同步会自动新建）'
            }}。
          </span>
        </div>
      </div>

      <div
        v-if="saveSuccessText && !feedbackError"
        class="status-banner success"
        role="status"
        data-testid="webdav-save-success"
      >
        <SvgIcon name="check" :size="14" class="banner-icon" />
        <span>{{ saveSuccessText }}</span>
      </div>

      <div
        v-if="feedbackError"
        class="status-banner error"
        role="alert"
        data-testid="webdav-config-error"
      >
        <SvgIcon name="alert-triangle" :size="14" class="banner-icon" />
        <span>{{ feedbackError }}</span>
      </div>
    </div>

    <div class="card-actions">
      <button
        type="button"
        class="btn btn-secondary"
        :disabled="loading || isBusy"
        data-testid="webdav-test-btn"
        @click="handleTestConnection"
      >
        <SvgIcon
          :name="testing ? 'refresh' : 'link'"
          :size="14"
          :class="{ spinning: testing }"
        />
        <span>{{ testing ? '测试中...' : '测试连接' }}</span>
      </button>

      <button
        type="button"
        class="btn btn-primary"
        :disabled="loading || isBusy"
        data-testid="webdav-save-btn"
        @click="handleSave"
      >
        <SvgIcon
          :name="saving ? 'refresh' : 'check'"
          :size="14"
          :class="{ spinning: saving }"
        />
        <span>{{ saving ? '保存中...' : '保存' }}</span>
      </button>
    </div>
  </section>
</template>

<style scoped>
.config-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 14px 16px;
  min-height: 0;
}

.card-top {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
}

.card-title-row {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}

.card-icon {
  color: var(--accent-light);
}

.card-heading {
  margin: 0;
  font-size: 14px;
  font-weight: 600;
  color: var(--color-text);
}

.dirty-badge {
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  font-size: 11px;
  font-weight: 500;
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
  color: var(--level-warning);
}

.enable-toggle {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  cursor: pointer;
  flex-shrink: 0;
}

.enable-label {
  font-size: 12px;
  color: var(--color-text-secondary);
}

.presets-row {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.presets-label {
  font-size: 12px;
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.presets-list {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-wrap: wrap;
}

.preset-chip {
  height: 24px;
  padding: 0 9px;
  border-radius: var(--radius-pill);
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.preset-chip:hover:not(:disabled) {
  background: var(--bg-control-hover);
  border-color: var(--border-control-hover);
  color: var(--color-text);
}

.preset-chip:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}

.form-body {
  display: flex;
  flex-direction: column;
  gap: 10px;
}

.field-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
  min-width: 0;
}

.field-grid-2 {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  gap: 10px;
}

.field-label-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
}

.field-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-secondary);
}

.full-input {
  width: 100%;
}

.password-input-wrap {
  position: relative;
  display: flex;
  align-items: center;
}

.password-input {
  padding-right: 34px;
}

.eye-toggle-btn {
  position: absolute;
  right: 4px;
  width: 26px;
  height: 24px;
  display: inline-flex;
  align-items: center;
  justify-content: center;
  border: none;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-muted);
  cursor: pointer;
  transition: var(--transition-fast);
}

.eye-toggle-btn:hover:not(:disabled) {
  background: var(--surface-3);
  color: var(--color-text);
}

.inline-danger-link,
.inline-neutral-link {
  border: none;
  background: transparent;
  padding: 0;
  font-family: var(--font-sans);
  font-size: 12px;
  cursor: pointer;
  transition: var(--transition-fast);
}

.inline-danger-link {
  color: var(--level-error);
}

.inline-danger-link:hover:not(:disabled) {
  text-decoration: underline;
}

.inline-neutral-link {
  color: var(--accent-light);
}

.inline-neutral-link:hover:not(:disabled) {
  text-decoration: underline;
}

.http-toggle-box {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: var(--surface-2);
  border: 1px solid var(--stroke-1);
}

.http-toggle-box.active {
  background: var(--status-warning-fill);
  border-color: var(--status-warning-stroke);
}

.http-toggle-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  cursor: pointer;
}

.http-toggle-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.http-toggle-title {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text);
}

.http-toggle-hint {
  font-size: 11px;
  line-height: 1.4;
  color: var(--color-text-muted);
}

.http-warning-line {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  line-height: 1.4;
  color: var(--level-warning);
}

.http-hint-line {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  line-height: 1.4;
  color: var(--level-info);
}

.dpapi-note {
  display: flex;
  align-items: center;
  gap: 6px;
  font-size: 11.5px;
  line-height: 1.45;
  color: var(--color-text-muted);
}

.dpapi-icon {
  color: var(--level-success);
}

.status-banner {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  font-size: 12px;
  line-height: 1.45;
}

.status-banner.success {
  background: var(--status-success-fill);
  border: 1px solid var(--status-success-stroke);
  color: var(--color-text);
}

.status-banner.success .banner-icon {
  color: var(--level-success);
  margin-top: 2px;
}

.status-banner.error {
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
}

.status-banner.error .banner-icon {
  color: var(--level-error);
  margin-top: 2px;
}

.banner-text {
  min-width: 0;
  word-break: break-word;
}

.card-actions {
  display: flex;
  align-items: center;
  justify-content: flex-end;
  gap: 8px;
  padding-top: 4px;
  border-top: 1px solid var(--divider);
}

.win-switch {
  position: relative;
  flex-shrink: 0;
  width: 38px;
  height: 20px;
  appearance: none;
  border-radius: var(--radius-pill);
  border: 1px solid var(--stroke-3);
  background: var(--bg-control);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard);
}

.win-switch::after {
  content: '';
  position: absolute;
  top: 2px;
  left: 2px;
  width: 14px;
  height: 14px;
  border-radius: var(--radius-full);
  background: var(--color-text-secondary);
  transition: transform var(--duration-fast) var(--ease-standard),
    background-color var(--duration-fast) var(--ease-standard);
}

.win-switch:checked {
  background: var(--accent);
  border-color: var(--accent);
}

.win-switch:checked::after {
  transform: translateX(18px);
  background: var(--accent-text);
}

.win-switch:disabled {
  opacity: 0.45;
  cursor: not-allowed;
}
</style>
