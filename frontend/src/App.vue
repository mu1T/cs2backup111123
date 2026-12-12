<script setup lang="ts">
import { ref, onMounted, onUnmounted } from 'vue'
import TopBar from './components/TopBar.vue'
import LogDrawer from './components/LogDrawer.vue'
import LocalBackupView from './views/LocalBackupView.vue'
import LanSharingView from './views/LanSharingView.vue'
import LanWebShare from './views/LanWebShare.vue'
import type { ActiveTab, LogEntry, AppInfo } from './types'
import {
  getAppInfo,
  getLogs,
  clearLogs,
  subscribeToLogs,
  onWailsEvent,
  isWailsAvailable,
  getLANServerStatus,
} from './utils/wails'

// 运行宿主：Wails 桌面端呈现完整工作台；局域网浏览器访问时呈现轻量共享中心（ADR-0004）
// 开发态（vite dev）默认仍预览桌面工作台，可用 ?mode=share 强制预览共享中心
const query = new URLSearchParams(window.location.search)
const isDesktop = query.get('mode') !== 'share' && (isWailsAvailable() || import.meta.env.DEV)

const activeTab = ref<ActiveTab>('local')
const logs = ref<LogEntry[]>([])
const lanRunning = ref(false)
const isBackgroundSuspended = ref(false)
const appInfo = ref<AppInfo>({
  name: 'CS2 Config Backup & Sync',
  version: '',
  description: 'CS2 配置备份与同步',
  os: 'windows',
  arch: 'amd64',
})

const HIBERNATE_DELAY_MS = 3000
const BACKGROUND_LOG_LIMIT = 100

let unsubscribeLogs: (() => void) | null = null
let unsubscribeSecondInstance: (() => void) | null = null
let unsubscribeWindowHidden: (() => void) | null = null
let unsubscribeWindowShown: (() => void) | null = null
let lanPollTimer: number | null = null
let hibernateTimer: number | null = null
let noticeTimer: number | null = null
const systemNotice = ref('')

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

const handleWindowHidden = () => {
  stopLanPolling()
  clearHibernateTimer()
  hibernateTimer = window.setTimeout(() => {
    isBackgroundSuspended.value = true
    if (logs.value.length > BACKGROUND_LOG_LIMIT) {
      logs.value = logs.value.slice(-BACKGROUND_LOG_LIMIT)
    }
    hibernateTimer = null
  }, HIBERNATE_DELAY_MS)
}

const handleWindowShown = async () => {
  clearHibernateTimer()
  const wasSuspended = isBackgroundSuspended.value
  isBackgroundSuspended.value = false
  startLanPolling()
  await refreshLanStatus()
  if (wasSuspended) {
    try {
      logs.value = await getLogs()
    } catch {
      // 恢复日志失败时保留当前内存中的日志
    }
  }
}

const showSystemNotice = (message: string) => {
  systemNotice.value = message
  if (noticeTimer !== null) {
    window.clearTimeout(noticeTimer)
  }
  noticeTimer = window.setTimeout(() => {
    if (systemNotice.value === message) {
      systemNotice.value = ''
    }
    noticeTimer = null
  }, 3500)
}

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

  try {
    appInfo.value = await getAppInfo()
    logs.value = await getLogs()
    addLog(`系统初始化完成: ${appInfo.value.name} v${appInfo.value.version}`)
  } catch (e: any) {
    addLog(`获取系统信息失败: ${e?.message || e}`, 'error')
  }

  // 订阅 Go 后端实时日志事件，避免运行日志只能看到前端本地动作
  unsubscribeLogs = subscribeToLogs((entry) => {
    if (!entry) return
    logs.value.push({ ...entry, id: entry.id || Date.now() + Math.random() })
    if (logs.value.length > 500) {
      logs.value.shift()
    }
  })

  // 检测到重复启动并由后端唤起当前窗口时，给出短暂提示
  unsubscribeSecondInstance = onWailsEvent('app:second-instance', () => {
    showSystemNotice('程序已在运行，已激活当前窗口')
  })

  // 窗口最小化至系统托盘时暂停轮询并延时卸载重视图释放 WebView2 内存，恢复时自动重载
  unsubscribeWindowHidden = onWailsEvent('app:window-hidden', handleWindowHidden)
  unsubscribeWindowShown = onWailsEvent('app:window-shown', handleWindowShown)

  await refreshLanStatus()
  startLanPolling()
})

onUnmounted(() => {
  if (unsubscribeLogs) unsubscribeLogs()
  if (unsubscribeSecondInstance) unsubscribeSecondInstance()
  if (unsubscribeWindowHidden) unsubscribeWindowHidden()
  if (unsubscribeWindowShown) unsubscribeWindowShown()
  stopLanPolling()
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
    />

    <transition name="fade">
      <div v-if="systemNotice" class="system-notice" role="status" aria-live="polite">
        {{ systemNotice }}
      </div>
    </transition>

    <main class="main-content">
      <transition v-if="!isBackgroundSuspended" name="fade" mode="out-in">
        <LocalBackupView
          v-if="activeTab === 'local'"
          key="local"
          @log-action="(msg) => addLog(msg, 'info')"
        />
        <LanSharingView
          v-else-if="activeTab === 'lan'"
          key="lan"
          @log-action="(msg) => addLog(msg, 'info')"
        />
      </transition>
    </main>

    <LogDrawer :logs="logs" @clear="handleClearLogs" />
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
  padding: 8px 16px;
  border-radius: 6px;
  background-color: var(--bg-surface-alt);
  border: 1px solid var(--tone-info-stroke);
  color: var(--color-text);
  font-size: 13px;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.36);
  pointer-events: none;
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
