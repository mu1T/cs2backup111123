<script setup lang="ts">
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import SvgIcon from './SvgIcon.vue'
import { useFocusTrap } from '../utils/a11y'
import { useEscapeHandler } from '../utils/modalStack'
import {
  getSteamPath,
  getBackupPath,
  getCS2Path,
  setSteamPath,
  setBackupPath,
  selectSteamDirectory,
  selectBackupDirectory,
  detectSteamPath,
  openPathInExplorer,
  setCS2Path,
  selectCS2Directory,
  getBackupRetention,
  setBackupRetention,
  getAppSettings,
  saveAppSettings,
  exportDiagnosticBundle,
  checkForUpdates,
  openReleasePage,
} from '../utils/wails'
import type { AppSettings, CS2LaunchServer, UpdateCheckResult } from '../types'

const props = withDefaults(
  defineProps<{
    visible: boolean
    steamPath?: string
    backupPath?: string
    /** 手动指定的 CS2 配置目录；空串表示自动探测。 */
    cs2Path?: string
    /** 为 true 时打开弹窗自动向后端拉取当前路径（用于全局顶栏入口）。 */
    autoLoadPaths?: boolean
    appSettings?: AppSettings
    /** 打开时默认展示的子页面：常规设置或路径设置。 */
    initialTab?: 'general' | 'paths'
    /** 当前应用版本号（用于轻量版本检查展示）。 */
    appVersion?: string
  }>(),
  {
    steamPath: '',
    backupPath: '',
    cs2Path: '',
    autoLoadPaths: false,
    initialTab: 'paths',
    appVersion: '',
  }
)

const emit = defineEmits<{
  (e: 'close'): void
  (
    e: 'saved',
    payload: {
      steamPath: string
      backupPath: string
      cs2Path: string
      appSettings: AppSettings
      pathsChanged: boolean
    }
  ): void
}>()

const defaultAppSettings = (): AppSettings => ({
  auto_start: false,
  minimize_to_tray: true,
  sniff_changes: true,
  auto_backup_on_cs2_exit: true,
  launch_cs2_after_switch: false,
  cs2_launch_server: '',
})

function normalizeLaunchServer(raw: string | undefined): CS2LaunchServer {
  if (raw === 'perfectworld' || raw === 'worldwide') return raw
  return ''
}

const exportingDiag = ref(false)
const diagFeedback = ref('')
const checkingUpdate = ref(false)
const updateResult = ref<UpdateCheckResult | null>(null)
const updateError = ref('')

const handleExportDiagnostics = async () => {
  if (exportingDiag.value) return
  exportingDiag.value = true
  diagFeedback.value = ''
  errorText.value = ''
  try {
    const saved = await exportDiagnosticBundle()
    if (saved) {
      diagFeedback.value = `已导出脱敏诊断包：${saved}`
    }
  } catch (err: any) {
    errorText.value = `导出诊断包失败: ${err?.message || err}`
  } finally {
    exportingDiag.value = false
  }
}

const handleCheckUpdates = async () => {
  if (checkingUpdate.value) return
  checkingUpdate.value = true
  updateError.value = ''
  try {
    updateResult.value = await checkForUpdates()
  } catch (err: any) {
    updateError.value = err?.message || String(err)
  } finally {
    checkingUpdate.value = false
  }
}

const handleOpenRelease = async () => {
  if (!updateResult.value?.release_url) return
  try {
    await openReleasePage(updateResult.value.release_url)
  } catch (err: any) {
    updateError.value = `打开发布页失败: ${err?.message || err}`
  }
}

const steamInput = ref('')
const backupInput = ref('')
const cs2Input = ref('')
const baselineSteamPath = ref('')
const baselineBackupPath = ref('')
const baselineCS2Path = ref('')
const retentionInput = ref(10)
const baselineRetention = ref(10)
const appSettingsInput = ref<AppSettings>(defaultAppSettings())
const baselineAppSettings = ref<AppSettings>(defaultAppSettings())
const saving = ref(false)
const detecting = ref(false)
const errorText = ref('')
const activeTab = ref<'general' | 'paths'>('paths')
const dialogRef = ref<HTMLElement | null>(null)
let openEpoch = 0

useFocusTrap(
  computed(() => props.visible),
  dialogRef
)

watch(
  () => props.visible,
  (val) => {
    if (val) {
      openEpoch++
      const epoch = openEpoch
      activeTab.value = props.initialTab
      steamInput.value = props.steamPath || ''
      backupInput.value = props.backupPath || ''
      cs2Input.value = props.cs2Path || ''
      baselineSteamPath.value = props.steamPath || ''
      baselineBackupPath.value = props.backupPath || ''
      baselineCS2Path.value = props.cs2Path || ''
      const initialApp: AppSettings = props.appSettings
        ? {
            auto_start: !!props.appSettings.auto_start,
            minimize_to_tray: !!props.appSettings.minimize_to_tray,
            sniff_changes: !!props.appSettings.sniff_changes,
            auto_backup_on_cs2_exit:
              typeof props.appSettings.auto_backup_on_cs2_exit === 'boolean'
                ? props.appSettings.auto_backup_on_cs2_exit
                : true,
            launch_cs2_after_switch: !!props.appSettings.launch_cs2_after_switch,
            cs2_launch_server: normalizeLaunchServer(props.appSettings.cs2_launch_server),
          }
        : defaultAppSettings()
      appSettingsInput.value = { ...initialApp }
      baselineAppSettings.value = { ...initialApp }
      errorText.value = ''
      diagFeedback.value = ''
      updateError.value = ''
      if (props.autoLoadPaths) {
        void loadCurrentPaths(epoch)
      }
      void loadRetention(epoch)
      void loadAppSettings(epoch)
    }
  },
  { immediate: true }
)

const handleBrowseSteam = async () => {
  try {
    const picked = await selectSteamDirectory()
    if (picked) steamInput.value = picked
  } catch (err: any) {
    errorText.value = `选择目录失败: ${err?.message || err}`
  }
}

const handleDetectSteam = async () => {
  detecting.value = true
  errorText.value = ''
  try {
    const detected = await detectSteamPath()
    if (detected) steamInput.value = detected
  } catch (err: any) {
    errorText.value = `自动查找失败: ${err?.message || err}`
  } finally {
    detecting.value = false
  }
}

const handleBrowseBackup = async () => {
  try {
    const picked = await selectBackupDirectory()
    if (picked) backupInput.value = picked
  } catch (err: any) {
    errorText.value = `选择目录失败: ${err?.message || err}`
  }
}

const handleBrowseCS2 = async () => {
  try {
    const picked = await selectCS2Directory()
    if (picked) cs2Input.value = picked
  } catch (err: any) {
    errorText.value = `选择目录失败: ${err?.message || err}`
  }
}

/** 清空即恢复自动探测（后端会读 Steam 库配置，覆盖装在非默认库的 CS2）。 */
const handleClearCS2 = () => {
  cs2Input.value = ''
}

const handleOpen = async (path: string) => {
  if (!path) return
  try {
    await openPathInExplorer(path)
  } catch (err: any) {
    errorText.value = `打开目录失败: ${err?.message || err}`
  }
}

// 统一注册到全局 LIFO Esc 栈
useEscapeHandler(
  computed(() => props.visible),
  () => emit('close')
)

/**
 * 读当前的历史版本上限。读不到就用默认 10，不报错打断用户。
 *
 * 用函数声明而不是 const 箭头函数：上面那个 `watch(..., { immediate: true })`
 * 在 setup 期间就会调它，const 会踩 TDZ。
 */
async function loadCurrentPaths(epoch: number) {
  try {
    const [sp, bp, cp] = await Promise.all([
      typeof getSteamPath === 'function' ? getSteamPath() : Promise.resolve(''),
      typeof getBackupPath === 'function' ? getBackupPath() : Promise.resolve(''),
      typeof getCS2Path === 'function' ? getCS2Path() : Promise.resolve(''),
    ])
    if (epoch !== openEpoch) return
    steamInput.value = sp || ''
    backupInput.value = bp || ''
    cs2Input.value = cp || ''
    baselineSteamPath.value = sp || ''
    baselineBackupPath.value = bp || ''
    baselineCS2Path.value = cp || ''
  } catch {
    // 路径加载失败时不打断弹窗展示
  }
}

async function loadAppSettings(epoch: number) {
  if (typeof getAppSettings !== 'function') return
  try {
    const loaded = await getAppSettings()
    if (epoch !== openEpoch) return
    if (loaded) {
      const normalized: AppSettings = {
        auto_start: !!loaded.auto_start,
        minimize_to_tray: !!loaded.minimize_to_tray,
        sniff_changes: !!loaded.sniff_changes,
        auto_backup_on_cs2_exit:
          typeof loaded.auto_backup_on_cs2_exit === 'boolean'
            ? loaded.auto_backup_on_cs2_exit
            : true,
        launch_cs2_after_switch: !!loaded.launch_cs2_after_switch,
        cs2_launch_server: normalizeLaunchServer(loaded.cs2_launch_server),
      }
      appSettingsInput.value = { ...normalized }
      baselineAppSettings.value = { ...normalized }
    }
  } catch {
    // 读取应用设置失败时保留当前值
  }
}

async function loadRetention(epoch: number) {
  try {
    const n = await getBackupRetention()
    if (epoch !== openEpoch) return
    const valid = typeof n === 'number' && Number.isFinite(n) && n >= 0 ? n : 10
    retentionInput.value = valid
    baselineRetention.value = valid
  } catch {
    if (epoch !== openEpoch) return
    retentionInput.value = 10
    baselineRetention.value = 10
  }
}

const handleSave = async () => {
  const sp = steamInput.value.trim()
  const bp = backupInput.value.trim()
  const cp = cs2Input.value.trim()
  const rawRetention = Number(retentionInput.value)

  const pathsChanged =
    sp !== baselineSteamPath.value ||
    bp !== baselineBackupPath.value ||
    cp !== baselineCS2Path.value
  const retentionInvalid =
    !Number.isFinite(rawRetention) ||
    !Number.isInteger(rawRetention) ||
    rawRetention < 0 ||
    rawRetention > 100
  const retentionChanged = retentionInvalid || rawRetention !== baselineRetention.value
  const shouldValidatePaths = activeTab.value === 'paths' || pathsChanged || retentionChanged

  if (shouldValidatePaths) {
    if (!sp) {
      activeTab.value = 'paths'
      errorText.value = '请填写 Steam 安装目录'
      return
    }
    if (!bp) {
      activeTab.value = 'paths'
      errorText.value = '请填写备份仓库目录'
      return
    }
    if (retentionInvalid) {
      activeTab.value = 'paths'
      errorText.value = '历史快照保留上限需为 0 到 100 之间的整数（0 表示不自动清理）'
      return
    }
  }

  const nextRetention = rawRetention
  const nextApp: AppSettings = {
    auto_start: !!appSettingsInput.value.auto_start,
    minimize_to_tray: !!appSettingsInput.value.minimize_to_tray,
    sniff_changes: !!appSettingsInput.value.sniff_changes,
    auto_backup_on_cs2_exit: !!appSettingsInput.value.auto_backup_on_cs2_exit,
    launch_cs2_after_switch: !!appSettingsInput.value.launch_cs2_after_switch,
    cs2_launch_server: normalizeLaunchServer(appSettingsInput.value.cs2_launch_server),
  }

  saving.value = true
  errorText.value = ''
  let persistedAnyPath = false
  let persistedAny = false
  try {
    if (pathsChanged) {
      if (sp !== baselineSteamPath.value) {
        await setSteamPath(sp)
        baselineSteamPath.value = sp
        persistedAnyPath = true
        persistedAny = true
      }
      if (bp !== baselineBackupPath.value) {
        await setBackupPath(bp)
        baselineBackupPath.value = bp
        persistedAnyPath = true
        persistedAny = true
      }
      // CS2 目录允许留空：留空 = 自动探测
      if (cp !== baselineCS2Path.value) {
        await setCS2Path(cp)
        baselineCS2Path.value = cp
        persistedAnyPath = true
        persistedAny = true
      }
    }
    if (retentionChanged || activeTab.value === 'paths') {
      await setBackupRetention(nextRetention)
      baselineRetention.value = nextRetention
      persistedAny = true
    }

    const appChanged =
      nextApp.auto_start !== baselineAppSettings.value.auto_start ||
      nextApp.minimize_to_tray !== baselineAppSettings.value.minimize_to_tray ||
      nextApp.sniff_changes !== baselineAppSettings.value.sniff_changes ||
      nextApp.auto_backup_on_cs2_exit !== baselineAppSettings.value.auto_backup_on_cs2_exit ||
      nextApp.launch_cs2_after_switch !== baselineAppSettings.value.launch_cs2_after_switch ||
      nextApp.cs2_launch_server !== baselineAppSettings.value.cs2_launch_server
    if (appChanged && typeof saveAppSettings === 'function') {
      await saveAppSettings(nextApp)
      baselineAppSettings.value = { ...nextApp }
      persistedAny = true
    }

    emit('saved', {
      steamPath: baselineSteamPath.value,
      backupPath: baselineBackupPath.value,
      cs2Path: baselineCS2Path.value,
      appSettings: { ...baselineAppSettings.value },
      pathsChanged: persistedAnyPath,
    })
    emit('close')
  } catch (err: any) {
    if (persistedAny) {
      // Partial save occurred: sync already-committed values back to parent workbench
      emit('saved', {
        steamPath: baselineSteamPath.value,
        backupPath: baselineBackupPath.value,
        cs2Path: baselineCS2Path.value,
        appSettings: { ...baselineAppSettings.value },
        pathsChanged: persistedAnyPath,
      })
    }
    errorText.value = `保存设置失败: ${err?.message || err}`
  } finally {
    saving.value = false
  }
}
</script>

<template>
  <Teleport to="body">
    <div v-if="visible" class="path-overlay" @click.self="emit('close')">
      <div ref="dialogRef" class="path-dialog" role="dialog" aria-modal="true" aria-labelledby="path-dialog-title" tabindex="-1">
        <header class="dialog-header">
          <div class="header-text">
            <h3 id="path-dialog-title" class="dialog-title">设置</h3>
            <p class="dialog-subtitle">
              {{ activeTab === 'general' ? '设置开机自启、最小化到托盘、退出自动备份和变更提醒' : '设置 Steam、CS2、备份目录和历史快照上限' }}
            </p>
          </div>
          <button class="btn-close" title="关闭" @click="emit('close')">
            <SvgIcon name="close" :size="14" />
          </button>
        </header>

        <nav class="settings-tabs" role="tablist" aria-label="设置分类">
          <button
            type="button"
            role="tab"
            class="settings-tab"
            :class="{ active: activeTab === 'general' }"
            :aria-selected="activeTab === 'general'"
            data-testid="tab-general"
            @click="activeTab = 'general'"
          >
            <SvgIcon name="sliders" :size="14" />
            <span>常规设置</span>
          </button>
          <button
            type="button"
            role="tab"
            class="settings-tab"
            :class="{ active: activeTab === 'paths' }"
            :aria-selected="activeTab === 'paths'"
            data-testid="tab-paths"
            @click="activeTab = 'paths'"
          >
            <SvgIcon name="folder" :size="14" />
            <span>路径设置</span>
          </button>
        </nav>

        <div class="dialog-body">
          <template v-if="activeTab === 'paths'">
          <div class="setting-row">
            <div class="setting-label">
              <span class="label-text">Steam 安装目录</span>
              <span class="label-hint">用于读取 userdata 与 config 下的账号信息</span>
            </div>
            <div class="setting-control">
              <input v-model="steamInput" type="text" class="input-control mono-font" data-autofocus placeholder="例如 C:\Program Files (x86)\Steam" />
              <div class="control-actions">
                <button class="btn btn-secondary btn-sm" title="浏览并选择 Steam 安装根目录" @click="handleBrowseSteam">
                  <SvgIcon name="folder" :size="13" /><span>浏览</span>
                </button>
                <button class="btn btn-secondary btn-sm" :disabled="detecting" title="自动查找本机的 Steam 安装目录" @click="handleDetectSteam">
                  <SvgIcon name="zap" :size="13" :class="{ spinning: detecting }" /><span>自动查找</span>
                </button>
                <button class="btn btn-secondary btn-sm" :disabled="!steamInput" title="在资源管理器中打开" @click="handleOpen(steamInput)">
                  <SvgIcon name="external-link" :size="13" />
                </button>
              </div>
            </div>
          </div>

          <div class="setting-row">
            <div class="setting-label">
              <span class="label-text">CS2 安装目录</span>
              <span class="label-hint">
                留空则自动查找；装了多份 CS2 或不在 Steam 默认库时在这里选
              </span>
            </div>
            <div class="setting-control">
              <input
                v-model="cs2Input"
                type="text"
                class="input-control mono-font"
                placeholder="留空自动查找；可填 CS2 目录或 game/csgo/cfg"
                title="选 CS2 目录、game/csgo 或 cfg 都可以，保存时会自动定位到 cfg 文件夹"
              />
              <div class="control-actions">
                <button
                  class="btn btn-secondary btn-sm"
                  title="选择 CS2 目录"
                  @click="handleBrowseCS2"
                >
                  <SvgIcon name="folder" :size="13" /><span>浏览</span>
                </button>
                <button
                  class="btn btn-secondary btn-sm"
                  :disabled="!cs2Input"
                  title="清空并恢复自动查找"
                  @click="handleClearCS2"
                >
                  <SvgIcon name="refresh" :size="13" /><span>自动</span>
                </button>
                <button
                  class="btn btn-secondary btn-sm"
                  :disabled="!cs2Input"
                  title="在资源管理器中打开"
                  @click="handleOpen(cs2Input)"
                >
                  <SvgIcon name="external-link" :size="13" />
                </button>
              </div>
            </div>
          </div>

          <div class="setting-row">
            <div class="setting-label">
              <span class="label-text">备份仓库目录</span>
              <span class="label-hint">快照、通用 CFG 与局域网安装包的存放位置</span>
            </div>
            <div class="setting-control">
              <input v-model="backupInput" type="text" class="input-control mono-font" placeholder="例如 D:\CS2_Backups" />
              <div class="control-actions">
                <button class="btn btn-secondary btn-sm" title="浏览并选择备份仓库目录" @click="handleBrowseBackup">
                  <SvgIcon name="folder" :size="13" /><span>浏览</span>
                </button>
                <button class="btn btn-secondary btn-sm" :disabled="!backupInput" title="在资源管理器中打开" @click="handleOpen(backupInput)">
                  <SvgIcon name="external-link" :size="13" />
                </button>
              </div>
              <div class="retention-field">
                <label for="retention-limit-input" class="retention-label">历史快照保留上限</label>
                <div class="retention-input-row">
                  <input
                    id="retention-limit-input"
                    v-model.number="retentionInput"
                    type="number"
                    min="0"
                    max="100"
                    class="input-control retention-input"
                    title="每个账号保留的历史快照数量；超出时自动清理最旧版本，0 表示不自动清理"
                  />
                  <span class="label-hint">0 表示不自动清理</span>
                </div>
              </div>
            </div>
          </div>

          </template>

          <div v-else class="toggle-group">
            <label class="toggle-row">
              <div class="toggle-info">
                <span class="toggle-title">开机自启动</span>
                <span class="label-hint">登录 Windows 时自动打开（同时开启托盘最小化时会在后台启动）</span>
              </div>
              <input
                v-model="appSettingsInput.auto_start"
                type="checkbox"
                class="win-switch"
                data-testid="toggle-auto-start"
              />
            </label>

            <label class="toggle-row">
              <div class="toggle-info">
                <span class="toggle-title">托盘最小化</span>
                <span class="label-hint">点关闭按钮时收进右下角托盘并降低内存占用；不勾选则直接退出</span>
              </div>
              <input
                v-model="appSettingsInput.minimize_to_tray"
                type="checkbox"
                class="win-switch"
                data-testid="toggle-minimize-to-tray"
              />
            </label>

            <label class="toggle-row">
              <div class="toggle-info">
                <span class="toggle-title">CS2 退出时自动静默备份</span>
                <span class="label-hint">关闭 CS2 后自动检查当前账号配置与启动项，有改动才创建快照，不弹出窗口</span>
              </div>
              <input
                v-model="appSettingsInput.auto_backup_on_cs2_exit"
                type="checkbox"
                class="win-switch"
                data-testid="toggle-auto-backup-on-cs2-exit"
              />
            </label>

            <label class="toggle-row">
              <div class="toggle-info">
                <span class="toggle-title">变更提醒</span>
                <span class="label-hint">打开软件时检查当前账号配置有没有变动，有变动时提醒备份</span>
              </div>
              <input
                v-model="appSettingsInput.sniff_changes"
                type="checkbox"
                class="win-switch"
                data-testid="toggle-sniff-changes"
              />
            </label>

            <div class="switch-launch-setting-card">
              <label class="toggle-row-plain">
                <div class="toggle-info">
                  <span class="toggle-title">切号后默认勾选「直接启动 CS2」</span>
                  <span class="label-hint">开启后，在切换 Steam 账号弹窗里默认勾选直接进 CS2，并可选择国服或国际服</span>
                </div>
                <input
                  v-model="appSettingsInput.launch_cs2_after_switch"
                  type="checkbox"
                  class="win-switch"
                  data-testid="toggle-launch-cs2-after-switch"
                />
              </label>

              <div v-if="appSettingsInput.launch_cs2_after_switch" class="server-default-row">
                <span class="label-hint">切号启动默认区服：</span>
                <select
                  v-model="appSettingsInput.cs2_launch_server"
                  class="select-control server-select"
                  aria-label="切号启动默认区服"
                  data-testid="select-cs2-launch-server"
                >
                  <option value="">按账号启动项（不额外加参数）</option>
                  <option value="perfectworld">国服 (-perfectworld)</option>
                  <option value="worldwide">国际服 (-worldwide)</option>
                </select>
              </div>
            </div>

            <!-- Diagnostics & Lightweight Version Check -->
            <div class="maintenance-card">
              <div class="maint-row">
                <div class="toggle-info">
                  <span class="toggle-title">滚动日志与脱敏诊断包</span>
                  <span class="label-hint">运行日志自动滚动落盘；导出诊断包会自动隐藏用户名、Steam64、PIN 与令牌</span>
                </div>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :disabled="exportingDiag"
                  data-testid="btn-export-diagnostics"
                  @click="handleExportDiagnostics"
                >
                  <SvgIcon name="archive" :size="13" />
                  <span>{{ exportingDiag ? '打包中…' : '导出诊断包' }}</span>
                </button>
              </div>
              <div v-if="diagFeedback" class="maint-feedback success">{{ diagFeedback }}</div>

              <div class="maint-divider"></div>

              <div class="maint-row">
                <div class="toggle-info">
                  <span class="toggle-title">
                    检查新版本
                    <span v-if="appVersion" class="ver-pill mono-font">v{{ appVersion }}</span>
                  </span>
                  <span class="label-hint">仅查询 GitHub Releases 并提示跳转下载，不会静默替换本地程序</span>
                </div>
                <button
                  type="button"
                  class="btn btn-secondary btn-sm"
                  :disabled="checkingUpdate"
                  data-testid="btn-check-updates"
                  @click="handleCheckUpdates"
                >
                  <SvgIcon name="refresh" :size="13" :class="{ spinning: checkingUpdate }" />
                  <span>{{ checkingUpdate ? '检查中…' : '检查新版' }}</span>
                </button>
              </div>

              <div v-if="updateError" class="maint-feedback error">{{ updateError }}</div>
              <div
                v-else-if="updateResult"
                class="update-result-box"
                :class="{ 'has-update': updateResult.has_update }"
                data-testid="update-check-result"
              >
                <div class="update-result-head">
                  <span v-if="updateResult.has_update" class="update-headline">
                    发现新版本 <strong>{{ updateResult.latest_version }}</strong>
                  </span>
                  <span v-else class="update-headline">
                    当前已是最新版本（{{ updateResult.latest_version || updateResult.current_version }}）
                  </span>
                  <button
                    v-if="updateResult.release_url"
                    type="button"
                    class="btn btn-primary btn-sm"
                    data-testid="btn-open-release"
                    @click="handleOpenRelease"
                  >
                    <SvgIcon name="external-link" :size="12" />
                    <span>{{ updateResult.has_update ? '前往 GitHub 下载' : '查看发布页' }}</span>
                  </button>
                </div>
                <p v-if="updateResult.notes_summary" class="update-notes">
                  {{ updateResult.notes_summary }}
                </p>
              </div>
            </div>
          </div>

          <div v-if="errorText" class="error-banner">
            <SvgIcon name="alert-triangle" :size="14" />
            <span>{{ errorText }}</span>
          </div>
        </div>

        <footer class="dialog-footer">
          <button class="btn btn-secondary" title="放弃本次修改" @click="emit('close')">取消</button>
          <button class="btn btn-primary" :disabled="saving" title="保存设置" data-testid="save-settings" @click="handleSave">
            <span v-if="saving" class="spinner-small"></span>
            <span>{{ saving ? '正在保存...' : '保存' }}</span>
          </button>
        </footer>
      </div>
    </div>
  </Teleport>
</template>

<style scoped>
.path-overlay {
  position: fixed;
  inset: 0;
  z-index: 9998;
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 24px;
  background-color: rgba(0, 0, 0, 0.5);
  backdrop-filter: blur(2px);
}

.path-dialog {
  width: clamp(580px, 52vw, 760px);
  max-width: calc(100vw - 32px);
  max-height: calc(100vh - 36px);
  background-color: #2c2c2c;
  border: 1px solid rgba(255, 255, 255, 0.09);
  border-radius: var(--radius-card);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  animation: dialogIn var(--duration-normal) var(--ease-standard);
}

@keyframes dialogIn {
  from {
    opacity: 0;
    transform: translateY(8px) scale(0.99);
  }
  to {
    opacity: 1;
    transform: none;
  }
}

.dialog-header {
  display: flex;
  align-items: flex-start;
  justify-content: space-between;
  gap: 12px;
  padding: 20px 24px 12px;
}

.dialog-title {
  font-family: var(--font-display);
  font-size: 18px;
  font-weight: 600;
  line-height: 24px;
}

.dialog-subtitle {
  margin-top: 2px;
  font-size: 12px;
  color: var(--color-text-muted);
}

.btn-close {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 28px;
  height: 28px;
  background: transparent;
  border: none;
  border-radius: var(--radius-control);
  color: var(--color-text-secondary);
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard);
}

.btn-close:hover {
  background: var(--bg-control-hover);
  color: var(--color-text);
}

.dialog-body {
  display: flex;
  flex-direction: column;
  gap: 16px;
  padding: 4px 24px 20px;
  overflow-y: auto;
}

.setting-row {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.setting-label {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.label-text {
  font-size: 13px;
  font-weight: 600;
}

.label-hint {
  font-size: 12px;
  color: var(--color-text-muted);
}

.setting-control {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.control-actions {
  display: flex;
  align-items: center;
  gap: 8px;
}

.retention-field {
  display: flex;
  flex-direction: column;
  gap: 6px;
  margin-top: 6px;
}

.retention-label {
  font-size: 12px;
  font-weight: 500;
  color: var(--color-text-secondary);
}

.retention-input-row {
  display: flex;
  align-items: center;
  gap: 10px;
}

.retention-input {
  width: 96px;
}

.error-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 12px;
  border-radius: var(--radius-control);
  background: var(--status-error-fill);
  border: 1px solid var(--status-error-stroke);
  color: var(--level-error);
  font-size: 12px;
}

.dialog-footer {
  display: flex;
  justify-content: flex-end;
  gap: 8px;
  padding: 16px 24px;
  border-top: 1px solid var(--border-color);
  flex-shrink: 0;
}

.settings-tabs {
  display: flex;
  align-items: center;
  gap: 6px;
  padding: 0 24px 12px;
  border-bottom: 1px solid var(--border-color);
  margin-bottom: 12px;
  flex-shrink: 0;
}

.settings-tab {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  height: 32px;
  padding: 0 12px;
  border-radius: var(--radius-control);
  border: 1px solid transparent;
  background: transparent;
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 13px;
  font-weight: 500;
  cursor: pointer;
  transition: background-color var(--duration-fast) var(--ease-standard),
    border-color var(--duration-fast) var(--ease-standard),
    color var(--duration-fast) var(--ease-standard);
}

.settings-tab:hover {
  background: var(--bg-control);
  color: var(--color-text);
}

.settings-tab.active {
  background: var(--accent-subtle);
  border-color: var(--tone-accent-mid);
  color: var(--color-text);
}

.toggle-group {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.toggle-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  padding: 10px 12px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  cursor: pointer;
}

.toggle-row:hover {
  background: var(--bg-card-hover);
}

.toggle-info {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.toggle-title {
  font-size: 13px;
  font-weight: 500;
  color: var(--color-text);
}

.win-switch {
  position: relative;
  flex-shrink: 0;
  width: 40px;
  height: 20px;
  appearance: none;
  border-radius: 999px;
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
  border-radius: 50%;
  background: var(--color-text-secondary);
  transition: transform var(--duration-fast) var(--ease-standard),
    background-color var(--duration-fast) var(--ease-standard);
}

.win-switch:checked {
  background: var(--accent);
  border-color: var(--accent);
}

.win-switch:checked::after {
  transform: translateX(20px);
  background: var(--accent-text);
}

.switch-launch-setting-card,
.maintenance-card {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding: 10px 12px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
}

.toggle-row-plain {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 14px;
  cursor: pointer;
}

.server-default-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 10px;
  padding-top: 8px;
  border-top: 1px solid var(--divider);
}

.server-select {
  height: 28px;
  font-size: 12px;
  min-width: 220px;
}

.maint-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}

.maint-divider {
  height: 1px;
  background: var(--divider);
}

.ver-pill {
  margin-left: 6px;
  font-size: 11px;
  padding: 1px 6px;
  border-radius: var(--radius-xs);
  background: var(--surface-3);
  color: var(--color-text-secondary);
}

.maint-feedback {
  font-size: 11.5px;
  line-height: 1.4;
}

.maint-feedback.success {
  color: var(--level-success);
}

.maint-feedback.error {
  color: var(--level-error);
}

.update-result-box {
  display: flex;
  flex-direction: column;
  gap: 6px;
  padding: 8px 10px;
  border-radius: var(--radius-control);
  background: var(--bg-app);
  border: 1px solid var(--border-control);
}

.update-result-box.has-update {
  border-color: var(--tone-info-stroke);
  background: var(--tone-info-weak);
}

.update-result-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 8px;
  flex-wrap: wrap;
}

.update-headline {
  font-size: 12px;
  color: var(--color-text);
}

.update-notes {
  margin: 0;
  font-size: 11.5px;
  line-height: 1.45;
  color: var(--color-text-secondary);
  white-space: pre-wrap;
}

</style>
