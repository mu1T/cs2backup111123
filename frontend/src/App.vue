<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import TopBar from './components/TopBar.vue'
import SvgIcon from './components/SvgIcon.vue'
import LogDrawer from './components/LogDrawer.vue'
import PathSettingsModal from './components/PathSettingsModal.vue'
import LocalBackupView from './views/LocalBackupView.vue'
import LanSharingView from './views/LanSharingView.vue'
import CloudSyncView from './views/CloudSyncView.vue'
import LanWebShare from './views/LanWebShare.vue'
import type {
  ActiveTab,
  ActiveAccountChanges,
  AppSettings,
  LogEntry,
  AppInfo,
  TrayActionResult,
} from './types'
import { isHibernationBlocked } from './utils/hibernation'
import {
  getAppInfo,
  getAppSettings,
  getLogs,
  clearLogs,
  subscribeToLogs,
  onWailsEvent,
  isWailsAvailable,
  getLANServerStatus,
  checkActiveAccountChanges,
  backupUser,
  exportDiagnosticBundle,
} from './utils/wails'

// 运行宿主：Wails 桌面端呈现完整工作台；局域网浏览器访问时呈现轻量共享中心（ADR-0004）
// 开发态（vite dev）默认仍预览桌面工作台；本地环回地址（vite preview / 冒烟测试）
// 支持 ?mode=desktop 预览桌面工作台，?mode=share 强制预览共享中心
const query = new URLSearchParams(window.location.search)
const isLoopbackHost =
  window.location.hostname === '127.0.0.1' ||
  window.location.hostname === 'localhost' ||
  window.location.hostname === '[::1]'
const isDesktop =
  query.get('mode') !== 'share' &&
  (isWailsAvailable() ||
    import.meta.env.DEV ||
    (isLoopbackHost && query.get('mode') === 'desktop'))

const activeTab = ref<ActiveTab>('local')
const logs = ref<LogEntry[]>([])
const lanRunning = ref(false)
const isBackgroundSuspended = ref(false)
const lastSelectedAccountId = ref('')
const backupSyncSeq = ref(0)
const appInfo = ref<AppInfo>({
  name: 'CS2 Config Backup & Sync',
  version: '',
  description: 'CS2 配置备份与同步',
  os: 'windows',
  arch: 'amd64',
})

const HIBERNATE_DELAY_MS = 3000
const BACKGROUND_LOG_LIMIT = 100
const CHANGE_SNIFF_INTERVAL_MS = 15000

let unsubscribeLogs: (() => void) | null = null
let unsubscribeSecondInstance: (() => void) | null = null
let unsubscribeWindowHidden: (() => void) | null = null
let unsubscribeWindowShown: (() => void) | null = null
let unsubscribeBackupCompleted: (() => void) | null = null
let unsubscribeBackupUpdated: (() => void) | null = null
let unsubscribeAutoBackupCompleted: (() => void) | null = null
let unsubscribeTrayActionResult: (() => void) | null = null
let lanPollTimer: number | null = null
let sniffTimer: number | null = null
let hibernateTimer: number | null = null
let noticeTimer: number | null = null
let sniffEpoch = 0
let pendingAutoBackupSync = false
let unmounted = false
const systemNotice = ref('')
const systemNoticeTone = ref<'info' | 'success' | 'warning' | 'error'>('info')
const showSettingsModal = ref(false)
const settingsInitialTab = ref<'general' | 'paths'>('general')

const openSettingsModal = (tab: 'general' | 'paths' = 'general') => {
  settingsInitialTab.value = tab
  showSettingsModal.value = true
}
const savedPathsEvent = ref<{
  seq: number
  steamPath: string
  backupPath: string
  cs2Path: string
} | null>(null)
const appSettings = ref<AppSettings>({
  auto_start: false,
  minimize_to_tray: true,
  sniff_changes: true,
  auto_backup_on_cs2_exit: true,
  launch_cs2_after_switch: false,
  cs2_launch_server: '',
})
const activeChanges = ref<ActiveAccountChanges | null>(null)
const dismissedFingerprint = ref('')
const backingUpActiveAccount = ref(false)
const isWindowHidden = ref(false)
const exportingDiagnostics = ref(false)

const showBackupPrompt = computed(() => {
  if (!appSettings.value.sniff_changes) return false
  if (isWindowHidden.value || isBackgroundSuspended.value) return false
  const c = activeChanges.value
  if (!c || !c.hasChanges || !c.accountId) return false
  if (c.fingerprint && c.fingerprint === dismissedFingerprint.value) return false
  return true
})

const changeFilesPreview = computed(() => {
  const files = activeChanges.value?.changedFiles || []
  if (files.length === 0) return ''
  const shown = files.slice(0, 2).map((f) => f.split('/').pop() || f)
  const total = activeChanges.value?.changedCount || files.length
  if (total > shown.length) {
    return `${shown.join('、')} 等 ${total} 个文件`
  }
  return shown.join('、')
})

const stopChangeSniffing = () => {
  if (sniffTimer !== null) {
    window.clearInterval(sniffTimer)
    sniffTimer = null
  }
}

const sniffActiveAccountChanges = async () => {
  if (unmounted || !appSettings.value.sniff_changes || isWindowHidden.value || isBackgroundSuspended.value) return
  const epoch = ++sniffEpoch
  try {
    const res = await checkActiveAccountChanges()
    if (unmounted || epoch !== sniffEpoch || isWindowHidden.value || !appSettings.value.sniff_changes) {
      return
    }
    if (!res || !res.hasChanges) {
      activeChanges.value = null
      return
    }
    activeChanges.value = res
  } catch {
    // 嗅探失败保持静默，不打扰用户
  }
}

const startChangeSniffing = () => {
  stopChangeSniffing()
  if (unmounted || !appSettings.value.sniff_changes || isWindowHidden.value) return
  sniffTimer = window.setInterval(sniffActiveAccountChanges, CHANGE_SNIFF_INTERVAL_MS)
}

const handleSettingsSaved = async (payload: {
  steamPath: string
  backupPath: string
  cs2Path: string
  appSettings: AppSettings
  pathsChanged: boolean
}) => {
  appSettings.value = { ...payload.appSettings }
  if (payload.pathsChanged) {
    savedPathsEvent.value = {
      seq: (savedPathsEvent.value?.seq || 0) + 1,
      steamPath: payload.steamPath,
      backupPath: payload.backupPath,
      cs2Path: payload.cs2Path,
    }
  } else {
    showSystemNotice('设置已保存')
  }
  if (payload.appSettings.sniff_changes) {
    await sniffActiveAccountChanges()
    startChangeSniffing()
  } else {
    sniffEpoch++
    stopChangeSniffing()
    activeChanges.value = null
  }
}

const dismissBackupPrompt = () => {
  sniffEpoch++
  if (activeChanges.value?.fingerprint) {
    dismissedFingerprint.value = activeChanges.value.fingerprint
  }
  activeChanges.value = null
}

const handleQuickBackupActiveAccount = async () => {
  const target = activeChanges.value
  if (!target?.accountId || backingUpActiveAccount.value) return
  backingUpActiveAccount.value = true
  try {
    await backupUser(target.accountId)
    backupSyncSeq.value++
    sniffEpoch++
    activeChanges.value = null
    dismissedFingerprint.value = ''
    showSystemNotice(`已完成当前账号 ${target.username || target.accountId} 的配置备份`)
  } catch (e: any) {
    showSystemNotice(`备份失败: ${e?.message || e}`)
  } finally {
    backingUpActiveAccount.value = false
  }
}

const stopLanPolling = () => {
  if (lanPollTimer !== null) {
    window.clearInterval(lanPollTimer)
    lanPollTimer = null
  }
}

const startLanPolling = () => {
  stopLanPolling()
  lanPollTimer = window.setInterval(refreshLanStatus, 5000)
}

const clearHibernateTimer = () => {
  if (hibernateTimer !== null) {
    window.clearTimeout(hibernateTimer)
    hibernateTimer = null
  }
}

const canHibernateNow = () =>
  !isHibernationBlocked.value && !showSettingsModal.value && !exportingDiagnostics.value

const scheduleHibernateIfEligible = () => {
  clearHibernateTimer()
  if (!isWindowHidden.value || isBackgroundSuspended.value || !canHibernateNow()) {
    return
  }
  hibernateTimer = window.setTimeout(() => {
    hibernateTimer = null
    if (!isWindowHidden.value || !canHibernateNow()) {
      return
    }
    isBackgroundSuspended.value = true
    if (logs.value.length > BACKGROUND_LOG_LIMIT) {
      logs.value = logs.value.slice(-BACKGROUND_LOG_LIMIT)
    }
  }, HIBERNATE_DELAY_MS)
}

const handleWindowHidden = () => {
  isWindowHidden.value = true
  sniffEpoch++
  stopLanPolling()
  stopChangeSniffing()
  if (logs.value.length > BACKGROUND_LOG_LIMIT) {
    logs.value = logs.value.slice(-BACKGROUND_LOG_LIMIT)
  }
  scheduleHibernateIfEligible()
}

watch([isHibernationBlocked, showSettingsModal, exportingDiagnostics], () => {
  if (isWindowHidden.value && !isBackgroundSuspended.value) {
    if (canHibernateNow()) {
      scheduleHibernateIfEligible()
    } else {
      clearHibernateTimer()
    }
  }
})

const handleWindowShown = async () => {
  isWindowHidden.value = false
  clearHibernateTimer()
  const wasSuspended = isBackgroundSuspended.value
  isBackgroundSuspended.value = false
  if (pendingAutoBackupSync) {
    pendingAutoBackupSync = false
    if (!wasSuspended) {
      backupSyncSeq.value++
    }
  }
  startLanPolling()
  startChangeSniffing()
  await refreshLanStatus()
  await sniffActiveAccountChanges()
  if (wasSuspended) {
    try {
      logs.value = await getLogs()
    } catch {
      // 恢复日志失败时保留当前内存中的日志
    }
  }
}

const showSystemNotice = (
  message: string,
  tone: 'info' | 'success' | 'warning' | 'error' = 'info'
) => {
  systemNotice.value = message
  systemNoticeTone.value = tone
  if (noticeTimer !== null) {
    window.clearTimeout(noticeTimer)
  }
  const durationMs = tone === 'warning' || tone === 'error' ? 5000 : 3500
  noticeTimer = window.setTimeout(() => {
    if (systemNotice.value === message) {
      systemNotice.value = ''
      systemNoticeTone.value = 'info'
    }
    noticeTimer = null
  }, durationMs)
}

const systemNoticeIcon = computed(() => {
  switch (systemNoticeTone.value) {
    case 'success':
      return 'check'
    case 'warning':
      return 'shield-alert'
    case 'error':
      return 'alert-triangle'
    default:
      return 'info'
  }
})

const handleTabChange = (tab: ActiveTab) => {
  activeTab.value = tab
}

const addLog = (message: string, level: LogEntry['level'] = 'info') => {
  const newLog: LogEntry = {
    id: Date.now() + Math.random(),
    timestamp: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
    level,
    message,
  }
  logs.value.push(newLog)
  if (logs.value.length > 500) {
    logs.value.shift()
  }
}

const handleClearLogs = async () => {
  await clearLogs()
  logs.value = []
}

const handleExportDiagnostics = async () => {
  if (exportingDiagnostics.value) return
  exportingDiagnostics.value = true
  try {
    const saved = await exportDiagnosticBundle()
    if (saved) {
      showSystemNotice(`已导出脱敏诊断包：${saved}`)
    }
  } catch (err: any) {
    showSystemNotice(`导出诊断包失败: ${err?.message || err}`)
  } finally {
    exportingDiagnostics.value = false
  }
}

const refreshLanStatus = async () => {
  try {
    const s = await getLANServerStatus()
    lanRunning.value = !!s.running
  } catch {
    lanRunning.value = false
  }
}

onMounted(async () => {
  if (!isDesktop) return

  // 先注册 Wails 事件监听，确保 --autostart 静默启动时 OnDomReady 推送的 app:window-hidden 不会漏接
  unsubscribeLogs = subscribeToLogs((entry) => {
    if (!entry) return
    logs.value.push({ ...entry, id: entry.id || Date.now() + Math.random() })
    if (logs.value.length > 500) {
      logs.value.shift()
    }
  })

  unsubscribeSecondInstance = onWailsEvent('app:second-instance', () => {
    showSystemNotice('程序已在运行，已激活当前窗口')
  })

  unsubscribeWindowHidden = onWailsEvent('app:window-hidden', handleWindowHidden)
  unsubscribeWindowShown = onWailsEvent('app:window-shown', handleWindowShown)
  const handleBackupSyncEvent = (payload?: string | { account_id?: string }) => {
    const accountID = typeof payload === 'string' ? payload : payload?.account_id
    if (!accountID || activeChanges.value?.accountId === accountID) {
      sniffEpoch++
      activeChanges.value = null
      dismissedFingerprint.value = ''
    }
    if (isWindowHidden.value || isBackgroundSuspended.value) {
      pendingAutoBackupSync = true
      return
    }
    backupSyncSeq.value++
  }

  unsubscribeBackupCompleted = onWailsEvent('app:backup-completed', (accountID?: string) => {
    if (!accountID || activeChanges.value?.accountId === accountID) {
      sniffEpoch++
      activeChanges.value = null
      dismissedFingerprint.value = ''
    }
  })

  unsubscribeBackupUpdated = onWailsEvent('backup:updated', handleBackupSyncEvent)

  unsubscribeAutoBackupCompleted = onWailsEvent(
    'app:auto-backup-completed',
    handleBackupSyncEvent
  )

  unsubscribeTrayActionResult = onWailsEvent(
    'tray:action-result',
    (payload?: TrayActionResult) => {
      const msg = payload?.message?.trim()
      if (!msg) return
      const tone = payload?.success ? 'success' : payload?.blocked ? 'warning' : 'error'
      showSystemNotice(msg, tone)
    }
  )

  try {
    appInfo.value = await getAppInfo()
    appSettings.value = await getAppSettings()
    logs.value = await getLogs()
    addLog(`已启动: ${appInfo.value.name} v${appInfo.value.version}`)
  } catch (e: any) {
    addLog(`读取程序信息失败: ${e?.message || e}`, 'error')
  }

  if (unmounted || isWindowHidden.value) return

  await refreshLanStatus()
  if (unmounted || isWindowHidden.value) return
  startLanPolling()
  await sniffActiveAccountChanges()
  if (unmounted || isWindowHidden.value) return
  startChangeSniffing()
})

onUnmounted(() => {
  unmounted = true
  sniffEpoch++
  if (unsubscribeLogs) unsubscribeLogs()
  if (unsubscribeSecondInstance) unsubscribeSecondInstance()
  if (unsubscribeWindowHidden) unsubscribeWindowHidden()
  if (unsubscribeWindowShown) unsubscribeWindowShown()
  if (unsubscribeBackupCompleted) unsubscribeBackupCompleted()
  if (unsubscribeBackupUpdated) unsubscribeBackupUpdated()
  if (unsubscribeAutoBackupCompleted) unsubscribeAutoBackupCompleted()
  if (unsubscribeTrayActionResult) unsubscribeTrayActionResult()
  stopLanPolling()
  stopChangeSniffing()
  clearHibernateTimer()
  if (noticeTimer !== null) window.clearTimeout(noticeTimer)
})
</script>

<template>
  <!-- 局域网网页端：同一份静态资源，浏览器访问时呈现共享中心 -->
  <LanWebShare v-if="!isDesktop" />

  <div v-else class="app-layout">
    <TopBar
      :active-tab="activeTab"
      :version="appInfo.version"
      :lan-running="lanRunning"
      @change-tab="handleTabChange"
      @open-lan="handleTabChange('lan')"
      @open-settings="openSettingsModal('general')"
    />

    <PathSettingsModal
      :visible="showSettingsModal"
      :auto-load-paths="true"
      :initial-tab="settingsInitialTab"
      :app-settings="appSettings"
      :app-version="appInfo.version"
      @close="showSettingsModal = false"
      @saved="handleSettingsSaved"
    />

    <transition name="fade">
      <div
        v-if="systemNotice"
        class="system-notice"
        :class="`is-${systemNoticeTone}`"
        :data-tone="systemNoticeTone"
        role="status"
        aria-live="polite"
      >
        <SvgIcon :name="systemNoticeIcon" :size="14" class="system-notice-icon" />
        <span>{{ systemNotice }}</span>
      </div>
    </transition>

    <main class="main-content">
      <template v-if="!isBackgroundSuspended">
        <LocalBackupView
          v-if="activeTab === 'local'"
          key="local"
          :saved-paths="savedPathsEvent"
          :remembered-account-id="lastSelectedAccountId"
          :backup-sync-seq="backupSyncSeq"
          :app-settings="appSettings"
          @select-account="(id) => (lastSelectedAccountId = id)"
          @open-settings="openSettingsModal('paths')"
          @log-action="(msg) => addLog(msg, 'info')"
        />
        <LanSharingView
          v-else-if="activeTab === 'lan'"
          key="lan"
          @lan-status-change="(running) => (lanRunning = running)"
          @log-action="(msg) => addLog(msg, 'info')"
        />
        <CloudSyncView
          v-else-if="activeTab === 'cloud'"
          key="cloud"
          @log-action="(msg) => addLog(msg, 'info')"
        />
      </template>
    </main>

    <transition name="fade">
      <div
        v-if="showBackupPrompt && activeChanges"
        class="backup-sniff-banner"
        role="status"
        aria-live="polite"
      >
        <div class="sniff-text">
          <div class="sniff-title">
            <template v-if="activeChanges.hasBackup">
              当前登录账号 {{ activeChanges.username }} 有 {{ activeChanges.changedCount }} 个配置文件已变更
            </template>
            <template v-else>
              当前登录账号 {{ activeChanges.username }} 尚未备份（共 {{ activeChanges.changedCount }} 个配置文件）
            </template>
          </div>
          <div v-if="changeFilesPreview" class="sniff-detail">{{ changeFilesPreview }}</div>
        </div>
        <div class="sniff-actions">
          <button
            class="sniff-btn primary"
            :disabled="backingUpActiveAccount"
            @click="handleQuickBackupActiveAccount"
          >
            {{ backingUpActiveAccount ? '备份中...' : '立即备份' }}
          </button>
          <button
            class="sniff-btn"
            :disabled="backingUpActiveAccount"
            @click="dismissBackupPrompt"
          >
            暂不
          </button>
        </div>
      </div>
    </transition>

    <LogDrawer
      :logs="logs"
      @clear="handleClearLogs"
      @export-diagnostics="handleExportDiagnostics"
    />
  </div>
</template>

<style scoped>
.app-layout {
  position: relative;
  display: flex;
  flex-direction: column;
  width: 100vw;
  height: 100vh;
  background-color: var(--bg-app);
  overflow: hidden;
}

.system-notice {
  position: fixed;
  top: 56px;
  left: 50%;
  transform: translateX(-50%);
  z-index: 1200;
  display: inline-flex;
  align-items: center;
  gap: 8px;
  max-width: min(640px, calc(100vw - 32px));
  padding: 8px 14px;
  border-radius: 6px;
  background-color: var(--bg-surface-alt);
  border: 1px solid var(--tone-info-stroke);
  color: var(--color-text);
  font-size: 13px;
  box-shadow: var(--shadow-flyout);
  pointer-events: none;
}

.system-notice-icon {
  color: var(--level-info);
}

.system-notice.is-success {
  border-color: var(--status-success-stroke);
}

.system-notice.is-success .system-notice-icon {
  color: var(--level-success);
}

.system-notice.is-warning {
  border-color: var(--status-warning-stroke);
}

.system-notice.is-warning .system-notice-icon {
  color: var(--level-warning);
}

.system-notice.is-error {
  border-color: var(--status-error-stroke);
}

.system-notice.is-error .system-notice-icon {
  color: var(--level-error);
}

.backup-sniff-banner {
  position: fixed;
  right: 20px;
  bottom: 48px;
  z-index: 1150;
  display: flex;
  align-items: center;
  gap: 14px;
  max-width: 460px;
  padding: 10px 14px;
  border-radius: 8px;
  background-color: var(--bg-surface-alt);
  border: 1px solid var(--tone-info-stroke);
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.42);
}

.sniff-text {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.sniff-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text);
}

.sniff-detail {
  font-size: 12px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.sniff-actions {
  display: flex;
  align-items: center;
  gap: 6px;
  flex-shrink: 0;
}

.sniff-btn {
  height: 28px;
  padding: 0 10px;
  border-radius: 4px;
  border: 1px solid var(--border-control);
  background: var(--bg-control);
  color: var(--color-text);
  font-size: 12px;
  cursor: pointer;
}

.sniff-btn:hover:not(:disabled) {
  background: var(--bg-control-hover);
}

.sniff-btn.primary {
  background: var(--accent);
  border-color: var(--accent);
  color: var(--accent-text);
}

.sniff-btn.primary:hover:not(:disabled) {
  background: var(--accent-hover);
}

.sniff-btn:disabled {
  opacity: 0.6;
  cursor: not-allowed;
}

.main-content {
  flex: 1;
  min-height: 0;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  padding: 12px 16px 0;
  background-color: var(--bg-app);
}

.fade-enter-active,
.fade-leave-active {
  transition: opacity var(--duration-fast) var(--ease-standard);
}

.fade-enter-from,
.fade-leave-to {
  opacity: 0;
}
</style>
