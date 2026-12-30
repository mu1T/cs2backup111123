<script setup lang="ts">
import { computed, onUnmounted, ref, watch } from 'vue'
import SvgIcon from './SvgIcon.vue'
import ConfirmModal from './ConfirmModal.vue'
import ConfigOverviewTabView from './ConfigOverviewTab.vue'
import ConfigCardModal from './ConfigCardModal.vue'
import KeybindsAndScriptsTab, { type KeybindsSubView } from './KeybindsAndScriptsTab.vue'
import ConfigDoctorPanel, { type DoctorFixRequest } from './ConfigDoctorPanel.vue'
import SemanticDiffPanel from './SemanticDiffPanel.vue'
import type {
  ConfigProfile,
  DoctorReport,
  ManagedConvarsMutation,
  ManagedConvarsState,
  ManagedKeybindMutation,
  ManagedKeybindsState,
  ManagedScriptDeleteRequest,
  ManagedScriptMutation,
  ManagedScriptsState,
  SemanticDiffReport,
  UserCardInfo,
} from '../types'
import {
  applyConfigDoctorFix,
  clearManagedConvars,
  clearManagedKeybinds,
  clearManagedScripts,
  compareAccountProfiles,
  deleteManagedScript,
  diagnoseAccountConfig,
  getAccountConfigProfile,
  getManagedConvars,
  getManagedKeybinds,
  getManagedScripts,
  isSteamRunning,
  saveManagedConvars,
  saveManagedKeybind,
  saveManagedScript,
  shutdownSteam,
} from '../utils/wails'
import { readSavedMouseDpi } from '../utils/configOverview'
import { useEscapeHandler } from '../utils/modalStack'
import { useFocusTrap } from '../utils/a11y'
import { useConfirm, type ConfirmOptions } from '../composables/useConfirm'
import {
  confirmIfCS2Running,
  CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG,
  ensureCS2NotRunningForSteamShutdown,
  isCS2RunningError,
} from '../utils/cs2Guard'

export type ConfigOverviewTab = 'overview' | 'keybinds' | 'compare' | 'doctor'

const props = withDefaults(
  defineProps<{
    visible: boolean
    accountId: string
    username?: string
    /** 可选的外部预加载配置；打开弹窗时仍支持刷新。 */
    initialProfile?: ConfigProfile | null
    /** 可选的外部预加载配置检查报告；打开弹窗时仍支持刷新。 */
    initialDoctorReport?: DoctorReport | null
    /** 供账号卡健康状态徽标或入口直接跳转至指定页面。 */
    initialTab?: ConfigOverviewTab
    /** 来自主工作台准星摘要的可选展示文案。 */
    crosshairSummaryText?: string
    /** 来自主工作台的准星分享码（供配置名片展示）。 */
    crosshairShareCode?: string
    /** 来自主工作台的分辨率文本（供配置名片展示）。 */
    videoResolutionText?: string
    /** 来自主工作台的刷新率文本（供配置名片展示）。 */
    videoRefreshRateText?: string
    /** 已扫描的本地 Steam 账号列表，供「跨账号对比」选择右侧对比目标。 */
    accounts?: UserCardInfo[]
  }>(),
  {
    username: '',
    initialProfile: null,
    initialDoctorReport: null,
    initialTab: 'overview',
    crosshairSummaryText: '',
    crosshairShareCode: '',
    videoResolutionText: '',
    videoRefreshRateText: '',
    accounts: () => [],
  },
)

const emit = defineEmits<{
  (e: 'close'): void
  (e: 'open-viewmodel'): void
  (e: 'open-crosshair'): void
  (e: 'open-cfg-file', filename: string): void
  (e: 'focus-launch-options'): void
  (e: 'keybinds-changed'): void
}>()

const {
  confirmState,
  showConfirm,
  onConfirmModalConfirm,
  onConfirmModalSecondary,
  onConfirmModalCancel,
} = useConfirm()

function guardedShowConfirm(opts: ConfirmOptions) {
  if (!props.visible) {
    opts.onCancel?.()
    return
  }
  showConfirm(opts)
}

const modalContainerRef = ref<HTMLElement | null>(null)
const isOpen = computed(() => props.visible)
useEscapeHandler(isOpen, () => emit('close'))
useFocusTrap(isOpen, modalContainerRef)

// 左侧平铺 WinUI 3 导航：参数总览 / 按键绑定 / 自定义脚本 / 配置检查 / 跨账号对比
const activeTab = ref<ConfigOverviewTab>(props.initialTab)
const keybindsSubView = ref<KeybindsSubView>('binds')

function selectNav(tab: ConfigOverviewTab, subView?: KeybindsSubView) {
  activeTab.value = tab
  if (subView) {
    keybindsSubView.value = subView
  }
}

const loading = ref(false)
const loadError = ref('')
const profile = ref<ConfigProfile | null>(props.initialProfile ?? null)

const doctorLoading = ref(false)
const doctorError = ref('')
const doctorReport = ref<DoctorReport | null>(props.initialDoctorReport ?? null)

const managedKeybindsState = ref<ManagedKeybindsState | null>(null)
const managedScriptsState = ref<ManagedScriptsState | null>(null)
const managedConvarsState = ref<ManagedConvarsState | null>(null)
const savingKeybind = ref(false)
const savingScript = ref(false)
const savingConvars = ref(false)
const fixingDoctorId = ref('')
let keybindConfirmPending = false
const keybindSaveSeq = ref(0)
const scriptSaveSeq = ref(0)
const convarSaveSeq = ref(0)
const configCardVisible = ref(false)
const configCardDpi = ref(readSavedMouseDpi())
const keybindFeedback = ref('')
const keybindFeedbackType = ref<'success' | 'error'>('success')
let keybindFeedbackTimer: number | undefined

function showKeybindFeedback(msg: string, type: 'success' | 'error' = 'success') {
  keybindFeedback.value = msg
  keybindFeedbackType.value = type
  if (keybindFeedbackTimer) window.clearTimeout(keybindFeedbackTimer)
  keybindFeedbackTimer = window.setTimeout(() => {
    keybindFeedback.value = ''
  }, 4500)
}

onUnmounted(() => {
  if (keybindFeedbackTimer) window.clearTimeout(keybindFeedbackTimer)
})

// 导航侧栏计数与 autoexec 状态
const activeBindingsCount = computed(
  () => Object.values(profile.value?.bindings ?? {}).filter((b) => !b.is_unbound).length,
)

const totalScriptsNavCount = computed(() => {
  const managed = managedScriptsState.value?.scripts ?? []
  const covered = new Set<string>()
  for (const s of managed) {
    covered.add(s.id.toLowerCase())
    covered.add(s.entry_action.toLowerCase())
    for (const a of s.generated_aliases ?? []) covered.add(a.toLowerCase())
  }
  const activeBindings = Object.values(profile.value?.bindings ?? {}).filter((b) => !b.is_unbound)
  let logicCount = 0
  for (const b of activeBindings) {
    if (!b.logic) continue
    logicCount++
    if (b.logic.hold_alias) covered.add(b.logic.hold_alias.toLowerCase())
    if (b.logic.release_alias) covered.add(b.logic.release_alias.toLowerCase())
    if (b.logic.dispatcher_name && !b.logic.dispatcher_name.startsWith('bind ')) {
      covered.add(b.logic.dispatcher_name.toLowerCase())
    }
    for (const inv of b.logic.involved_aliases ?? []) covered.add(inv.toLowerCase())
    for (const st of b.logic.steps ?? []) {
      if (st.alias_name) covered.add(st.alias_name.toLowerCase())
    }
  }
  const plainAliases = Object.values(profile.value?.aliases ?? {}).filter(
    (a) => !covered.has(a.name.toLowerCase()),
  )
  return managed.length + logicCount + plainAliases.length
})

const autoexecMissingLaunch = computed(() => {
  if (managedKeybindsState.value) return !managedKeybindsState.value.autoexec_in_launch_options
  if (profile.value) return !profile.value.autoexec_in_launch_options
  return false
})

const autoexecExists = computed(
  () =>
    Boolean(
      managedKeybindsState.value?.autoexec_exists ||
        managedScriptsState.value?.autoexec_exists ||
        managedConvarsState.value?.autoexec_exists ||
        profile.value?.autoexec_exists,
    ),
)

const hasMalformedAutoexecBlock = computed(
  () =>
    Boolean(
      managedKeybindsState.value?.malformed_block ||
        managedScriptsState.value?.malformed_block ||
        managedConvarsState.value?.malformed_block,
    ),
)

// 跨账号对比状态（左侧固定为当前账号，右侧可选任意其他本地 Steam 账号）
const compareTargetId = ref('')
const compareLoading = ref(false)
const compareError = ref('')
const compareReport = ref<SemanticDiffReport | null>(null)
let compareSeq = 0

const otherAccounts = computed(() =>
  (props.accounts ?? []).filter(
    (u) => u.account_id && u.account_id !== props.accountId && u.account_id !== 'game_cfg',
  ),
)

const compareTargetAccount = computed(
  () => otherAccounts.value.find((u) => u.account_id === compareTargetId.value) ?? null,
)

const compareLeftTitle = computed(() =>
  props.username ? `${props.username} (${props.accountId})` : props.accountId,
)

const compareRightTitle = computed(() => {
  const target = compareTargetAccount.value
  if (!target) return compareTargetId.value
  return target.username ? `${target.username} (${target.account_id})` : target.account_id
})

async function fetchCrossAccountDiff() {
  if (!props.accountId || props.accountId === 'game_cfg' || !compareTargetId.value) {
    compareReport.value = null
    compareError.value = ''
    return
  }
  const reqId = ++compareSeq
  compareLoading.value = true
  compareError.value = ''
  try {
    const res = await compareAccountProfiles(props.accountId, compareTargetId.value)
    if (reqId !== compareSeq) return
    compareReport.value = res
  } catch (err) {
    if (reqId !== compareSeq) return
    compareReport.value = null
    compareError.value = err instanceof Error ? err.message : String(err)
  } finally {
    if (reqId === compareSeq) {
      compareLoading.value = false
    }
  }
}

function handleRefreshActiveTab() {
  if (activeTab.value === 'compare') {
    void fetchCrossAccountDiff()
    return
  }
  void refreshAll()
}

async function fetchProfile() {
  if (!props.accountId || props.accountId === 'game_cfg') {
    profile.value = null
    return
  }
  loading.value = true
  loadError.value = ''
  try {
    profile.value = await getAccountConfigProfile(props.accountId)
  } catch (err) {
    loadError.value = err instanceof Error ? err.message : String(err)
  } finally {
    loading.value = false
  }
}

async function fetchDoctorReport() {
  if (!props.accountId || props.accountId === 'game_cfg') {
    doctorReport.value = null
    return
  }
  doctorLoading.value = true
  doctorError.value = ''
  try {
    doctorReport.value = await diagnoseAccountConfig(props.accountId)
  } catch (err) {
    doctorError.value = err instanceof Error ? err.message : String(err)
  } finally {
    doctorLoading.value = false
  }
}

async function fetchManagedKeybinds() {
  if (!props.accountId || props.accountId === 'game_cfg') {
    managedKeybindsState.value = null
    return
  }
  try {
    managedKeybindsState.value = await getManagedKeybinds(props.accountId)
  } catch {
    managedKeybindsState.value = null
  }
}

async function fetchManagedScripts() {
  if (!props.accountId || props.accountId === 'game_cfg') {
    managedScriptsState.value = null
    return
  }
  try {
    managedScriptsState.value = await getManagedScripts(props.accountId)
  } catch {
    managedScriptsState.value = null
  }
}

async function fetchManagedConvars() {
  if (!props.accountId || props.accountId === 'game_cfg') {
    managedConvarsState.value = null
    return
  }
  try {
    managedConvarsState.value = await getManagedConvars(props.accountId)
  } catch {
    managedConvarsState.value = null
  }
}

async function refreshAll() {
  await Promise.all([
    fetchProfile(),
    fetchDoctorReport(),
    fetchManagedKeybinds(),
    fetchManagedScripts(),
    fetchManagedConvars(),
  ])
}

async function handleSaveManagedConvars(req: ManagedConvarsMutation) {
  if (savingConvars.value) return
  savingConvars.value = true
  try {
    const report = await saveManagedConvars(req)
    convarSaveSeq.value++
    await refreshAll()
    emit('keybinds-changed')
    const msg = report.removed_block
      ? '已移出全部常用参数设置，恢复游戏原配置'
      : `已保存常用参数到 autoexec.cfg（共 ${report.entry_count} 项）`
    showKeybindFeedback(msg, 'success')
  } catch (err) {
    showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
  } finally {
    savingConvars.value = false
  }
}

function handleClearManagedConvars() {
  if (savingConvars.value) return
  const count = managedConvarsState.value?.entries.length ?? 0
  showConfirm({
    title: '清空常用参数设置',
    message: `确定清空 autoexec.cfg 里全部 ${count} 条常用参数设置吗？`,
    detail: '只移出本工具写入的常用参数区，自动留份备份，不影响手写内容、准星、持枪和改键。',
    icon: 'warning',
    confirmText: '确认清空',
    cancelText: '取消',
    isDanger: true,
    onConfirm: async () => {
      savingConvars.value = true
      try {
        await clearManagedConvars()
        convarSaveSeq.value++
        await refreshAll()
        emit('keybinds-changed')
        showKeybindFeedback('已清空常用参数设置', 'success')
      } catch (err) {
        showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
      } finally {
        savingConvars.value = false
      }
    },
  })
}

function handleOpenConfigCard(dpi: number) {
  configCardDpi.value = dpi
  configCardVisible.value = true
}

function handleApplyDoctorFix(req: DoctorFixRequest) {
  if (fixingDoctorId.value) return
  const isLaunchFix =
    req.fixKind === 'missing_autoexec_launch' || req.fixKind === 'deprecated_launch_flags'

  const executeFix = async () => {
    fixingDoctorId.value = req.fixKind
    try {
      const rep = await applyConfigDoctorFix(props.accountId, req.fixKind, req.target)
      await refreshAll()
      emit('keybinds-changed')
      showKeybindFeedback(rep.summary || '已完成修复', 'success')
    } catch (err) {
      showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
    } finally {
      fixingDoctorId.value = ''
    }
  }

  showConfirm({
    title: req.title,
    message: req.message,
    detail: req.detail,
    icon: 'warning',
    confirmText: '确认修复',
    cancelText: '取消',
    onConfirm: async () => {
      if (isLaunchFix) {
        let steamRunning = false
        try {
          steamRunning = await isSteamRunning()
        } catch {
          steamRunning = false
        }
        if (steamRunning) {
          guardedShowConfirm({
            title: '检测到 Steam 正在运行',
            message: 'Steam 运行期间修改启动项，退出 Steam 时可能会把刚改的内容覆盖回去，建议先安全退出 Steam 再写入。',
            detail: '若 CS2 正在运行会拒绝退出 Steam，防止意外中断对局。',
            icon: 'warning',
            confirmText: '退出 Steam 并修复',
            secondaryText: '直接写入（不推荐）',
            cancelText: '取消',
            onConfirm: async () => {
              const allowed = await ensureCS2NotRunningForSteamShutdown({
                showMessage: (msg, isErr) => showKeybindFeedback(msg, isErr ? 'error' : 'success'),
              })
              if (!allowed) return
              try {
                await shutdownSteam()
              } catch (err) {
                if (isCS2RunningError(err)) {
                  showKeybindFeedback(CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG, 'error')
                } else {
                  showKeybindFeedback(
                    `退出 Steam 失败: ${err instanceof Error ? err.message : String(err)}`,
                    'error',
                  )
                }
                return
              }
              await executeFix()
            },
            onSecondary: async () => {
              await executeFix()
            },
          })
          return
        }
      } else {
        const allowed = await confirmIfCS2Running({
          confirm: guardedShowConfirm,
          actionLabel: req.title,
        })
        if (!allowed) return
      }
      await executeFix()
    },
  })
}

async function runKeybindMutation(
  req: ManagedKeybindMutation,
  actionLabel: string,
  successMessage: string,
) {
  if (savingKeybind.value || keybindConfirmPending) return
  keybindConfirmPending = true
  let allowed = false
  try {
    allowed = await confirmIfCS2Running({
      confirm: guardedShowConfirm,
      actionLabel,
    })
  } finally {
    keybindConfirmPending = false
  }
  if (!allowed) return

  savingKeybind.value = true
  try {
    await saveManagedKeybind(req)
    keybindSaveSeq.value++
    await refreshAll()
    emit('keybinds-changed')
    showKeybindFeedback(successMessage, 'success')
  } catch (err) {
    showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
  } finally {
    savingKeybind.value = false
  }
}

function handleSaveKeybind(req: ManagedKeybindMutation) {
  const msg =
    req.unbind_previous_key &&
    req.previous_key &&
    req.previous_key.toLowerCase() !== req.key.toLowerCase()
      ? `已将 ${req.key} 写入 autoexec.cfg，并解绑原按键 ${req.previous_key}`
      : `已保存按键 ${req.key} 到 autoexec.cfg`
  void runKeybindMutation(req, '保存改键到 autoexec.cfg', msg)
}

function handleUnbindKeybind(rawKey: string) {
  void runKeybindMutation(
    {
      mode: 'unbind',
      key: rawKey,
      action: '',
      previous_key: '',
      unbind_previous_key: false,
    },
    `在 autoexec.cfg 中解绑按键 ${rawKey}`,
    `已解绑按键 ${rawKey}（写入 autoexec.cfg）`,
  )
}

function handleRemoveManagedKeybind(rawKey: string) {
  void runKeybindMutation(
    {
      mode: 'remove',
      key: rawKey,
      action: '',
      previous_key: '',
      unbind_previous_key: false,
    },
    `还原按键 ${rawKey}`,
    `已还原按键 ${rawKey}，恢复游戏原有设置`,
  )
}

function handleClearManagedKeybinds() {
  if (savingKeybind.value || keybindConfirmPending) return
  const count = managedKeybindsState.value?.entries.length ?? 0
  keybindConfirmPending = true
  showConfirm({
    title: '撤销全部改键',
    message: `确定撤销 autoexec.cfg 里全部 ${count} 条改键吗？`,
    detail: '只删这里改过的键，自动留份备份，不影响你手写的内容和游戏原配置。',
    icon: 'warning',
    confirmText: '确认撤销',
    cancelText: '取消',
    isDanger: true,
    onCancel: () => {
      keybindConfirmPending = false
    },
    onConfirm: async () => {
      let allowed = false
      try {
        allowed = await confirmIfCS2Running({
          confirm: guardedShowConfirm,
          actionLabel: '撤销 autoexec.cfg 里的工具改键',
        })
      } finally {
        keybindConfirmPending = false
      }
      if (!allowed) return
      savingKeybind.value = true
      try {
        await clearManagedKeybinds()
        keybindSaveSeq.value++
        await refreshAll()
        emit('keybinds-changed')
        showKeybindFeedback('已撤销全部改键', 'success')
      } catch (err) {
        showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
      } finally {
        savingKeybind.value = false
      }
    },
  })
}

async function handleSaveScript(req: ManagedScriptMutation) {
  if (savingScript.value || keybindConfirmPending) return
  keybindConfirmPending = true
  let allowed = false
  try {
    allowed = await confirmIfCS2Running({
      confirm: guardedShowConfirm,
      actionLabel: `保存脚本「${req.script.title || req.script.id}」到 autoexec.cfg`,
    })
  } finally {
    keybindConfirmPending = false
  }
  if (!allowed) return

  savingScript.value = true
  try {
    const report = await saveManagedScript(req)
    scriptSaveSeq.value++
    await refreshAll()
    emit('keybinds-changed')
    const boundHint =
      report.bound_keys_affected?.length > 0
        ? `，已绑到按键 ${report.bound_keys_affected.join('、')}`
        : ''
    showKeybindFeedback(`已保存脚本「${req.script.title || req.script.id}」${boundHint}`, 'success')
  } catch (err) {
    showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
  } finally {
    savingScript.value = false
  }
}

function handleDeleteScript(req: ManagedScriptDeleteRequest) {
  if (savingScript.value || keybindConfirmPending) return
  keybindConfirmPending = true
  showConfirm({
    title: `删除脚本「${req.id}」`,
    message: req.remove_bound_keybinds
      ? `确定删除脚本「${req.id}」，并顺带清掉绑了它的按键吗？`
      : `确定从 autoexec.cfg 删除脚本「${req.id}」吗？`,
    detail: '操作会自动留份备份，不影响你手写的 CFG 和游戏原配置。',
    icon: 'warning',
    confirmText: '确认删除',
    cancelText: '取消',
    isDanger: true,
    onCancel: () => {
      keybindConfirmPending = false
    },
    onConfirm: async () => {
      let allowed = false
      try {
        allowed = await confirmIfCS2Running({
          confirm: guardedShowConfirm,
          actionLabel: `删除脚本「${req.id}」`,
        })
      } finally {
        keybindConfirmPending = false
      }
      if (!allowed) return
      savingScript.value = true
      try {
        await deleteManagedScript(req)
        scriptSaveSeq.value++
        await refreshAll()
        emit('keybinds-changed')
        showKeybindFeedback(`已删除脚本「${req.id}」`, 'success')
      } catch (err) {
        showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
      } finally {
        savingScript.value = false
      }
    },
  })
}

function handleClearManagedScripts() {
  if (savingScript.value || keybindConfirmPending) return
  const count = managedScriptsState.value?.scripts.length ?? 0
  keybindConfirmPending = true
  showConfirm({
    title: '清空全部自定义脚本',
    message: `确定清空 autoexec.cfg 里全部 ${count} 个自定义脚本吗？`,
    detail: '绑了这些脚本的按键会顺带清掉，不影响你手写的内容和游戏原配置。',
    icon: 'warning',
    confirmText: '确认清空',
    cancelText: '取消',
    isDanger: true,
    onCancel: () => {
      keybindConfirmPending = false
    },
    onConfirm: async () => {
      let allowed = false
      try {
        allowed = await confirmIfCS2Running({
          confirm: guardedShowConfirm,
          actionLabel: '清空自定义脚本',
        })
      } finally {
        keybindConfirmPending = false
      }
      if (!allowed) return
      savingScript.value = true
      try {
        await clearManagedScripts(true)
        scriptSaveSeq.value++
        await refreshAll()
        emit('keybinds-changed')
        showKeybindFeedback('已清空自定义脚本', 'success')
      } catch (err) {
        showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
      } finally {
        savingScript.value = false
      }
    },
  })
}

watch(
  () => [props.visible, props.accountId] as const,
  ([vis], prev) => {
    const accountChanged = prev && prev[1] !== props.accountId
    if (!vis || accountChanged) {
      keybindConfirmPending = false
      configCardVisible.value = false
      if (confirmState.value.visible) {
        onConfirmModalCancel()
      }
    }
    if (vis) {
      activeTab.value = props.initialTab
      keybindsSubView.value = 'binds'
      if (props.initialProfile) {
        profile.value = props.initialProfile
      }
      if (props.initialDoctorReport) {
        doctorReport.value = props.initialDoctorReport
      }
      void refreshAll()
    }
  },
  { immediate: true },
)

watch(
  () => props.initialProfile,
  (next) => {
    if (next && !loading.value) {
      profile.value = next
      if (props.visible) {
        void fetchManagedKeybinds()
        void fetchManagedScripts()
        void fetchManagedConvars()
      }
    }
  },
)

watch(
  () => props.initialDoctorReport,
  (next) => {
    if (next && !doctorLoading.value) {
      doctorReport.value = next
    }
  },
)

watch(
  [otherAccounts, () => props.accountId],
  ([list]) => {
    if (list.length === 0) {
      compareTargetId.value = ''
      compareReport.value = null
      return
    }
    if (!list.some((u) => u.account_id === compareTargetId.value)) {
      compareTargetId.value = list[0].account_id
    }
  },
  { immediate: true },
)

watch(
  [() => props.visible, activeTab, () => props.accountId, compareTargetId],
  ([vis, tab, leftId, rightId]) => {
    if (vis && tab === 'compare' && leftId && rightId) {
      void fetchCrossAccountDiff()
    }
  },
)
</script>

<template>
  <div v-if="visible" class="modal-backdrop" @click.self="emit('close')">
    <div
      ref="modalContainerRef"
      class="winui-dialog overview-dialog"
      role="dialog"
      aria-modal="true"
      aria-labelledby="config-overview-title"
      tabindex="-1"
    >
      <!-- Standard WinUI 3 Dialog Header (consistent with VideoSettingsModal / CrosshairModal) -->
      <header class="winui-dialog-header">
        <div class="header-content">
          <div class="header-icon-box">
            <SvgIcon name="sliders" :size="18" />
          </div>
          <div class="header-titles">
            <div class="header-title-row">
              <h3 id="config-overview-title" class="modal-title">账号配置总览</h3>
              <span v-if="username || accountId" class="user-badge mono-font">
                <SvgIcon name="user" :size="11" />
                <span>{{ username || accountId }}</span>
                <span v-if="username && accountId" class="account-id">({{ accountId }})</span>
              </span>
            </div>
            <p class="modal-subtitle">查看与微调常用配置，改动仅写入 autoexec.cfg、不改游戏原配置</p>
          </div>
        </div>

        <div class="header-right">
          <button
            type="button"
            class="btn btn-secondary btn-sm"
            :disabled="activeTab === 'compare' ? compareLoading : (loading || doctorLoading)"
            :title="activeTab === 'compare' ? '重新对比两个账号的配置' : '重新读取配置并检查'"
            @click="handleRefreshActiveTab"
          >
            <SvgIcon name="refresh" :size="13" />
            <span>刷新</span>
          </button>
          <button
            type="button"
            class="winui-close-btn"
            title="关闭 (Esc)"
            data-autofocus
            @click="emit('close')"
          >
            <SvgIcon name="close" :size="14" />
          </button>
        </div>
      </header>

      <!-- Feedback Toast Banner (identical to VideoSettingsModal) -->
      <transition name="toast-fade">
        <div
          v-if="keybindFeedback"
          class="toast-banner"
          :class="keybindFeedbackType"
          data-testid="keybind-feedback-banner"
        >
          <SvgIcon :name="keybindFeedbackType === 'error' ? 'alert-triangle' : 'check'" :size="14" />
          <span>{{ keybindFeedback }}</span>
        </div>
      </transition>

      <!-- Main WinUI 3 NavigationView Split: Left Flat Rail + Right Focused Pane -->
      <div class="overview-workspace">
        <aside class="nav-rail" aria-label="配置总览导航">
          <nav class="nav-list" role="tablist" aria-orientation="vertical">
            <div class="nav-group-label">账号配置</div>

            <button
              type="button"
              role="tab"
              :aria-selected="activeTab === 'overview'"
              class="nav-item"
              :class="{ active: activeTab === 'overview' }"
              data-testid="tab-btn-overview"
              @click="selectNav('overview')"
            >
              <SvgIcon name="list" :size="15" class="nav-icon" />
              <span class="nav-label">参数总览</span>
            </button>

            <button
              type="button"
              role="tab"
              :aria-selected="activeTab === 'keybinds' && keybindsSubView === 'binds'"
              class="nav-item"
              :class="{ active: activeTab === 'keybinds' && keybindsSubView === 'binds' }"
              data-testid="tab-btn-keybinds"
              @click="selectNav('keybinds', 'binds')"
            >
              <SvgIcon name="key" :size="15" class="nav-icon" />
              <span class="nav-label">按键绑定</span>
              <span
                v-if="activeBindingsCount > 0"
                class="nav-count mono-font"
                :class="{ accent: (managedKeybindsState?.entries.length ?? 0) > 0 }"
                :title="(managedKeybindsState?.entries.length ?? 0) > 0 ? `含 ${managedKeybindsState?.entries.length} 条工具改键` : undefined"
              >
                {{ activeBindingsCount }}
              </span>
            </button>

            <button
              type="button"
              role="tab"
              :aria-selected="activeTab === 'keybinds' && keybindsSubView === 'scripts'"
              class="nav-item"
              :class="{ active: activeTab === 'keybinds' && keybindsSubView === 'scripts' }"
              data-testid="subtab-scripts"
              @click="selectNav('keybinds', 'scripts')"
            >
              <SvgIcon name="zap" :size="15" class="nav-icon" />
              <span class="nav-label">自定义脚本</span>
              <span v-if="totalScriptsNavCount > 0" class="nav-count mono-font">
                {{ totalScriptsNavCount }}
              </span>
            </button>

            <div class="nav-divider"></div>
            <div class="nav-group-label">检查与对比</div>

            <button
              type="button"
              role="tab"
              :aria-selected="activeTab === 'doctor'"
              class="nav-item"
              :class="{ active: activeTab === 'doctor' }"
              data-testid="tab-btn-doctor"
              @click="selectNav('doctor')"
            >
              <SvgIcon name="shield" :size="15" class="nav-icon" />
              <span class="nav-label">配置检查</span>
              <span
                v-if="doctorReport && doctorReport.warning_count > 0"
                class="nav-badge warning"
              >
                {{ doctorReport.warning_count }}
              </span>
              <span
                v-else-if="doctorReport && doctorReport.suggestion_count > 0"
                class="nav-badge suggestion"
              >
                {{ doctorReport.suggestion_count }}
              </span>
              <span
                v-else-if="doctorReport && doctorReport.healthy"
                class="nav-status-dot healthy"
                title="配置健康"
              ></span>
            </button>

            <button
              type="button"
              role="tab"
              :aria-selected="activeTab === 'compare'"
              class="nav-item"
              :class="{ active: activeTab === 'compare' }"
              data-testid="tab-compare"
              @click="selectNav('compare')"
            >
              <SvgIcon name="columns" :size="15" class="nav-icon" />
              <span class="nav-label">跨账号对比</span>
            </button>
          </nav>

          <!-- Pinned Quiet autoexec.cfg Status Card -->
          <div class="nav-footer" data-testid="managed-bind-bar">
            <div class="autoexec-foot-head">
              <span class="autoexec-foot-title mono-font">autoexec.cfg</span>
              <span
                v-if="!autoexecMissingLaunch"
                class="autoexec-foot-state ok"
                title="当前账号启动项已包含 +exec autoexec.cfg"
              >
                <span class="foot-dot ok"></span>
                <span>+exec 正常</span>
              </span>
              <button
                v-else
                type="button"
                class="autoexec-foot-state warn clickable"
                data-testid="managed-jump-launch"
                title="点击前往启动项设置添加 +exec autoexec.cfg"
                @click="emit('focus-launch-options')"
              >
                <span class="foot-dot warn"></span>
                <span>缺 +exec</span>
              </button>
            </div>

            <button
              v-if="hasMalformedAutoexecBlock"
              type="button"
              class="autoexec-foot-error"
              data-testid="managed-malformed-banner"
              @click="emit('open-cfg-file', 'autoexec.cfg')"
            >
              <SvgIcon name="alert-triangle" :size="12" />
              <span>格式异常 · 去检查</span>
            </button>

            <button
              v-if="autoexecExists"
              type="button"
              class="btn btn-secondary btn-sm nav-foot-btn"
              data-testid="btn-open-autoexec-cfg"
              @click="emit('open-cfg-file', 'autoexec.cfg')"
            >
              <SvgIcon name="file-text" :size="12" />
              <span>打开 autoexec.cfg</span>
            </button>
          </div>
        </aside>

        <!-- Focused Right Content Pane -->
        <main class="overview-content">
          <ConfigOverviewTabView
            v-if="activeTab === 'overview'"
            :profile="profile"
            :loading="loading"
            :error="loadError"
            :crosshair-summary-text="crosshairSummaryText"
            :managed-state="managedKeybindsState"
            :managed-convars-state="managedConvarsState"
            :saving-convars="savingConvars"
            :convar-save-seq="convarSaveSeq"
            @open-viewmodel="emit('open-viewmodel')"
            @open-crosshair="emit('open-crosshair')"
            @open-keybinds="selectNav('keybinds', 'binds')"
            @focus-launch-options="emit('focus-launch-options')"
            @save-managed-convars="handleSaveManagedConvars"
            @clear-managed-convars="handleClearManagedConvars"
            @open-config-card="handleOpenConfigCard"
            @open-cfg-file="(file) => emit('open-cfg-file', file)"
          />

          <KeybindsAndScriptsTab
            v-else-if="activeTab === 'keybinds'"
            :active-sub-view="keybindsSubView"
            :profile="profile"
            :loading="loading"
            :error="loadError"
            :managed-state="managedKeybindsState"
            :managed-scripts-state="managedScriptsState"
            :saving-keybind="savingKeybind"
            :saving-script="savingScript"
            :keybind-save-seq="keybindSaveSeq"
            :script-save-seq="scriptSaveSeq"
            @update:active-sub-view="(v) => (keybindsSubView = v)"
            @save-keybind="handleSaveKeybind"
            @unbind-keybind="handleUnbindKeybind"
            @remove-managed-keybind="handleRemoveManagedKeybind"
            @clear-managed-keybinds="handleClearManagedKeybinds"
            @save-script="handleSaveScript"
            @delete-script="handleDeleteScript"
            @clear-managed-scripts="handleClearManagedScripts"
            @open-cfg-file="(file) => emit('open-cfg-file', file)"
            @focus-launch-options="emit('focus-launch-options')"
          />

          <div v-else-if="activeTab === 'compare'" class="compare-tab-pane" data-testid="compare-tab-pane">
            <div class="pane-header">
              <div class="pane-title-group">
                <h4 class="pane-title">跨账号对比</h4>
                <span class="pane-sub">对比当前账号与本机其他 Steam 账号的生效配置</span>
              </div>
              <div class="compare-picker-inline">
                <span class="compare-side-text mono-font">{{ compareLeftTitle }}</span>
                <span class="compare-vs">VS</span>
                <select
                  id="compare-target-account"
                  v-model="compareTargetId"
                  aria-label="选择对比账号"
                  data-testid="compare-target-select"
                  class="select-control compare-select"
                  :disabled="otherAccounts.length === 0"
                >
                  <option v-if="otherAccounts.length === 0" value="">暂无其他本地账号</option>
                  <option
                    v-for="acct in otherAccounts"
                    :key="acct.account_id"
                    :value="acct.account_id"
                  >
                    {{ acct.username ? `${acct.username} (${acct.account_id})` : acct.account_id }}
                  </option>
                </select>
              </div>
            </div>

            <div v-if="otherAccounts.length === 0" class="empty-state-card">
              <SvgIcon name="info" :size="16" />
              <span>目前只有一个本地 Steam 账号，登录其他账号后就能在这里对比配置。</span>
            </div>

            <SemanticDiffPanel
              v-else
              :report="compareReport"
              :loading="compareLoading"
              :error="compareError"
              :left-title="compareLeftTitle"
              :right-title="compareRightTitle"
            />
          </div>

          <ConfigDoctorPanel
            v-else-if="activeTab === 'doctor'"
            :account-id="accountId"
            :report="doctorReport"
            :loading="doctorLoading"
            :error="doctorError"
            :fixing-id="fixingDoctorId"
            @refresh="fetchDoctorReport"
            @open-cfg-file="(file) => emit('open-cfg-file', file)"
            @focus-launch-options="emit('focus-launch-options')"
            @open-keybinds="selectNav('keybinds', 'binds')"
            @apply-fix="handleApplyDoctorFix"
          />
        </main>
      </div>
    </div>

    <ConfigCardModal
      :visible="configCardVisible"
      :player-name="username || accountId"
      :account-id="accountId"
      :dpi="configCardDpi"
      :profile="profile"
      :video-resolution-text="videoResolutionText"
      :video-refresh-rate-text="videoRefreshRateText"
      :crosshair-share-code="crosshairShareCode"
      :crosshair-summary-text="crosshairSummaryText"
      :script-count="managedScriptsState?.scripts.length ?? 0"
      @close="configCardVisible = false"
    />

    <ConfirmModal
      :visible="confirmState.visible"
      :title="confirmState.title"
      :message="confirmState.message"
      :detail="confirmState.detail"
      :icon="confirmState.icon"
      :confirm-text="confirmState.confirmText"
      :secondary-text="confirmState.secondaryText"
      :cancel-text="confirmState.cancelText"
      :is-danger="confirmState.isDanger"
      :show-cancel="confirmState.showCancel"
      :prompt="confirmState.prompt"
      :prompt-placeholder="confirmState.promptPlaceholder"
      :prompt-default="confirmState.promptDefault"
      @confirm="onConfirmModalConfirm"
      @secondary="onConfirmModalSecondary"
      @cancel="onConfirmModalCancel"
    />
  </div>
</template>

<style scoped>
.modal-backdrop {
  position: fixed;
  inset: 0;
  z-index: 1200;
  background: rgba(0, 0, 0, 0.56);
  display: flex;
  align-items: center;
  justify-content: center;
  padding: 16px;
}

.winui-dialog.overview-dialog {
  width: clamp(960px, 90vw, 1680px);
  max-width: calc(100vw - 32px);
  height: clamp(600px, 90vh, 1180px);
  max-height: calc(100vh - 32px);
  background-color: var(--bg-surface);
  border: 1px solid var(--border-color);
  border-radius: var(--radius-lg);
  box-shadow: var(--shadow-dialog);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  outline: none;
  animation: dialog-pop 0.16s var(--ease-standard);
}

@keyframes dialog-pop {
  from {
    opacity: 0;
    transform: scale(0.98);
  }
  to {
    opacity: 1;
    transform: scale(1);
  }
}

/* ---- Standard WinUI 3 Dialog Header (matches VideoSettingsModal) ---- */
.winui-dialog-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 16px;
  padding: 14px 20px;
  border-bottom: 1px solid var(--border-color);
  background: var(--surface-1);
  flex-shrink: 0;
}

.header-content {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}

.header-icon-box {
  width: 36px;
  height: 36px;
  border-radius: var(--radius-control);
  background: var(--accent-subtle);
  border: 1px solid var(--tone-accent-mid);
  color: var(--accent-light);
  display: flex;
  align-items: center;
  justify-content: center;
  flex-shrink: 0;
}

.header-titles {
  display: flex;
  flex-direction: column;
  gap: 2px;
  min-width: 0;
}

.header-title-row {
  display: flex;
  align-items: center;
  gap: 10px;
  min-width: 0;
}

.modal-title {
  margin: 0;
  font-size: 15px;
  font-weight: 600;
  color: var(--color-text);
  white-space: nowrap;
}

.modal-subtitle {
  margin: 0;
  font-size: 12px;
  color: var(--color-text-muted);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.user-badge {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  font-weight: 500;
  color: var(--accent-light);
  background: var(--accent-subtle);
  border: 1px solid var(--tone-accent-mid);
  padding: 1px 8px;
  border-radius: var(--radius-sm);
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
  max-width: 280px;
}

.account-id {
  color: var(--color-text-muted);
  font-weight: 400;
}

.header-right {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-shrink: 0;
}

.winui-close-btn {
  width: 32px;
  height: 32px;
  border-radius: var(--radius-control);
  background: transparent;
  border: none;
  color: var(--color-text-muted);
  cursor: pointer;
  display: flex;
  align-items: center;
  justify-content: center;
  transition: var(--transition-fast);
}

.winui-close-btn:hover {
  background: var(--surface-4);
  color: var(--color-text);
}

/* ---- Toast Banner ---- */
.toast-banner {
  display: flex;
  align-items: center;
  gap: 8px;
  padding: 8px 20px;
  font-size: 12px;
  font-weight: 500;
  flex-shrink: 0;
}

.toast-banner.success {
  background: var(--status-success-fill);
  color: var(--level-success);
  border-bottom: 1px solid var(--status-success-stroke);
}

.toast-banner.error {
  background: var(--status-error-fill);
  color: var(--level-error);
  border-bottom: 1px solid var(--status-error-stroke);
}

.toast-fade-enter-active,
.toast-fade-leave-active {
  transition: opacity 0.16s var(--ease-standard);
}

.toast-fade-enter-from,
.toast-fade-leave-to {
  opacity: 0;
}

/* ---- WinUI 3 Master-Detail Workspace ---- */
.overview-workspace {
  flex: 1;
  min-height: 0;
  display: flex;
  overflow: hidden;
}

.nav-rail {
  width: 196px;
  flex-shrink: 0;
  background: var(--bg-app-alt);
  border-right: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  padding: 12px 8px;
  gap: 12px;
}

.nav-list {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.nav-group-label {
  padding: 6px 10px 4px;
  font-size: 11px;
  font-weight: 600;
  color: var(--color-text-muted);
  letter-spacing: 0.3px;
}

.nav-divider {
  height: 1px;
  background: var(--divider);
  margin: 8px 10px 4px;
}

.nav-item {
  position: relative;
  display: flex;
  align-items: center;
  gap: 10px;
  height: 36px;
  padding: 0 10px 0 12px;
  border: none;
  border-radius: var(--radius-control);
  background: transparent;
  color: var(--color-text-secondary);
  font-family: var(--font-sans);
  font-size: 13px;
  font-weight: 400;
  text-align: left;
  cursor: pointer;
  transition: var(--transition-fast);
}

.nav-item:hover {
  background: var(--bg-control);
  color: var(--color-text);
}

.nav-item.active {
  background: var(--bg-control-hover);
  color: var(--color-text);
  font-weight: 600;
}

/* Iconic Windows 11 3px Fluent vertical indicator pill */
.nav-item.active::before {
  content: '';
  position: absolute;
  left: 2px;
  top: 9px;
  bottom: 9px;
  width: 3px;
  border-radius: var(--radius-pill);
  background: var(--accent-light);
}

.nav-icon {
  color: var(--color-text-muted);
  flex-shrink: 0;
}

.nav-item.active .nav-icon {
  color: var(--accent-light);
}

.nav-label {
  flex: 1;
  min-width: 0;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}

.nav-count {
  font-size: 11px;
  color: var(--color-text-muted);
  padding: 1px 6px;
  border-radius: var(--radius-pill);
  background: var(--surface-2);
}

.nav-count.accent {
  color: var(--accent-light);
  background: var(--accent-subtle);
}

.nav-badge {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  min-width: 18px;
  height: 18px;
  padding: 0 5px;
  border-radius: var(--radius-pill);
  font-size: 10.5px;
  font-weight: 600;
}

.nav-badge.warning {
  color: var(--level-warning);
  background: var(--status-warning-fill);
  border: 1px solid var(--status-warning-stroke);
}

.nav-badge.suggestion {
  color: var(--accent-light);
  background: var(--tone-info-weak);
  border: 1px solid var(--tone-info-stroke);
}

.nav-status-dot.healthy {
  width: 7px;
  height: 7px;
  border-radius: var(--radius-pill);
  background: var(--level-success);
  flex-shrink: 0;
}

/* Pinned quiet autoexec status footer in left rail */
.nav-footer {
  padding: 10px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  display: flex;
  flex-direction: column;
  gap: 8px;
}

.autoexec-foot-head {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 6px;
}

.autoexec-foot-title {
  font-size: 11.5px;
  font-weight: 600;
  color: var(--color-text-secondary);
}

.autoexec-foot-state {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  font-size: 11px;
  border: none;
  background: transparent;
  padding: 0;
}

.autoexec-foot-state.ok {
  color: var(--level-success);
}

.autoexec-foot-state.warn {
  color: var(--level-warning);
}

.autoexec-foot-state.clickable {
  cursor: pointer;
  text-decoration: underline;
  text-underline-offset: 2px;
}

.foot-dot {
  width: 6px;
  height: 6px;
  border-radius: var(--radius-pill);
  flex-shrink: 0;
}

.foot-dot.ok {
  background: var(--level-success);
}

.foot-dot.warn {
  background: var(--level-warning);
}

.autoexec-foot-error {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  padding: 5px 8px;
  border-radius: var(--radius-control);
  border: 1px solid var(--status-error-stroke);
  background: var(--status-error-fill);
  color: var(--level-error);
  font-size: 11px;
  cursor: pointer;
  text-align: left;
}

.nav-foot-btn {
  width: 100%;
  justify-content: center;
  font-size: 11.5px;
}

/* ---- Right Focused Content Area ---- */
.overview-content {
  flex: 1;
  min-width: 0;
  min-height: 0;
  overflow-y: auto;
  padding: 18px 24px 24px;
  display: flex;
  flex-direction: column;
}

/* ---- Cross-Account Compare Pane Header ---- */
.compare-tab-pane {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.pane-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  flex-wrap: wrap;
}

.pane-title-group {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.pane-title {
  margin: 0;
  font-size: 16px;
  font-weight: 600;
  color: var(--color-text);
}

.pane-sub {
  font-size: 12px;
  color: var(--color-text-muted);
}

.compare-picker-inline {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
}

.compare-side-text {
  font-size: 12px;
  color: var(--color-text-secondary);
  padding: 4px 8px;
  border-radius: var(--radius-control);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
}

.compare-vs {
  font-size: 11px;
  font-weight: 600;
  color: var(--color-text-muted);
}

.compare-select {
  height: var(--control-height-sm);
  min-width: 190px;
  max-width: 280px;
  font-size: 12px;
}

.empty-state-card {
  display: flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 36px 20px;
  border-radius: var(--radius-card);
  background: var(--bg-card);
  border: 1px solid var(--border-color);
  color: var(--color-text-secondary);
  font-size: 13px;
}

@media (max-width: 820px) {
  .nav-rail {
    width: 168px;
  }
  .overview-content {
    padding: 14px 16px 20px;
  }
}
</style>
