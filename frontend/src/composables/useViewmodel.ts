import { shouldMirrorBackendLog } from '../utils/logMirror'
import { computed, ref } from 'vue'
import type {
  ViewmodelConfig,
  ViewmodelLoadResult,
  ViewmodelPreset,
  ViewmodelWriteReport,
} from '../types'
import {
  clampViewmodel,
  generateViewmodelAutoexecBlock,
  inferAspectModeFromResolution,
  type AspectModeKey,
} from '../utils/viewmodelProjection'
import { describeViewmodelSource, formatViewmodelSummary } from '../utils/accountSummary'
import {
  deleteViewmodelPreset,
  exportViewmodelCFG,
  hideBuiltinViewmodelPreset,
  listHiddenBuiltinViewmodelPresets,
  listViewmodelPresets,
  loadViewmodel,
  restoreBuiltinViewmodelPresets,
  saveViewmodelPreset,
  saveViewmodelToAutoexec,
} from '../utils/wails'

export type ViewmodelBackgroundMode = 'mirage' | 'solid'

export interface UseViewmodelOptions {
  showMessage?: (msg: string, isError?: boolean) => void
  logAction?: (msg: string) => void
  copyText?: (text: string) => Promise<void>
}

export function createDefaultViewmodel(): ViewmodelConfig {
  return {
    fov: 68,
    offset_x: 2.5,
    offset_y: 0,
    offset_z: -1.5,
    presetpos: 3,
    left_handed: false,
  }
}

function formatCompact(value: number): string {
  const rounded = Math.round(value * 100) / 100
  return String(rounded === 0 ? 0 : rounded)
}

/**
 * 生成多行换行的 CS2 控制台持枪视角指令。
 * 强制将 `viewmodel_presetpos 0` 排在首位，确保自定义三轴偏移生效。
 */
export function formatViewmodelConsoleCommands(vm: ViewmodelConfig): string {
  const clamped = clampViewmodel(vm)
  return [
    'viewmodel_presetpos 0',
    `viewmodel_fov ${formatCompact(clamped.fov)}`,
    `viewmodel_offset_x ${formatCompact(clamped.offset_x)}`,
    `viewmodel_offset_y ${formatCompact(clamped.offset_y)}`,
    `viewmodel_offset_z ${formatCompact(clamped.offset_z)}`,
    `cl_prefer_lefthanded ${clamped.left_handed ? 1 : 0}`,
  ].join('\n')
}

/**
 * 格式化 autoexec.cfg 持枪视角写入报告。
 */
export function formatViewmodelWriteReport(report: ViewmodelWriteReport | null | undefined): string {
  const replaced = report?.replaced_keys?.length ?? 0
  const appended = report?.appended_keys?.length ?? 0
  const commented = report?.commented_keys?.length ?? 0

  const parts: string[] = []
  if (replaced > 0) parts.push(`覆盖 ${replaced} 项`)
  if (appended > 0) parts.push(`新增 ${appended} 项`)
  if (commented > 0) parts.push(`注释旧键 ${commented} 项`)
  return parts.length > 0 ? parts.join('，') : '已同步至 autoexec.cfg'
}

function cloneViewmodel(vm: ViewmodelConfig): ViewmodelConfig {
  const clamped = clampViewmodel(vm)
  return {
    fov: clamped.fov,
    offset_x: clamped.offset_x,
    offset_y: clamped.offset_y,
    offset_z: clamped.offset_z,
    presetpos: vm.presetpos ?? 0,
    left_handed: clamped.left_handed,
  }
}

/**
 * 持枪视角（Viewmodel）摘要与工坊编辑状态 composable。
 *
 * 统一管理三层聚合读取、编辑态 draft、基准态 original、A/B 叠影锁定、
 * 纵横比初始化、背景模式、预设管理以及复制/导出/写回 autoexec.cfg 闭环。
 */
export function useViewmodel(opts: UseViewmodelOptions = {}) {
  const modalVisible = ref(false)
  const currentAccountId = ref('')
  const loading = ref(false)
  const saving = ref(false)
  const exporting = ref(false)

  const loaded = ref<ViewmodelLoadResult | null>(null)
  const original = ref<ViewmodelConfig>(createDefaultViewmodel())
  const draft = ref<ViewmodelConfig>(createDefaultViewmodel())

  const ghostViewmodel = ref<ViewmodelConfig | null>(null)
  const showGhost = ref(false)

  const aspectMode = ref<AspectModeKey>('16:9-native')
  const backgroundMode = ref<ViewmodelBackgroundMode>('mirage')
  const showCrosshair = ref(true)

  const presets = ref<ViewmodelPreset[]>([])
  const hiddenBuiltinPresets = ref<ViewmodelPreset[]>([])
  const lastWriteReport = ref<ViewmodelWriteReport | null>(null)

  const officialPresets = computed(() => presets.value.filter((p) => p.category === 'official'))
  const proPresets = computed(() => presets.value.filter((p) => p.category === 'pro'))
  const userPresets = computed(() => presets.value.filter((p) => p.category === 'user'))

  const summaryText = computed(() => (loaded.value ? formatViewmodelSummary(loaded.value.viewmodel) : ''))
  const sourceInfo = computed(() => describeViewmodelSource(loaded.value))
  const sourceLabel = computed(() => sourceInfo.value.label)
  const fromAutoexec = computed(() => sourceInfo.value.fromAutoexec)

  const consoleCommands = computed(() => formatViewmodelConsoleCommands(draft.value))
  const autoexecBlock = computed(() => generateViewmodelAutoexecBlock(draft.value))

  const isDirty = computed(() => {
    const a = draft.value
    const b = original.value
    return (
      a.fov !== b.fov ||
      a.offset_x !== b.offset_x ||
      a.offset_y !== b.offset_y ||
      a.offset_z !== b.offset_z ||
      a.left_handed !== b.left_handed
    )
  })

  function open() {
    modalVisible.value = true
  }

  function close() {
    modalVisible.value = false
  }

  function resetLoadedState() {
    currentAccountId.value = ''
    loaded.value = null
    const def = createDefaultViewmodel()
    original.value = { ...def }
    draft.value = { ...def }
  }

  /** 按账号 Video Config 原始键值自动初始化预览纵横比模式。 */
  function initAspectFromVideoSettings(settings?: Record<string, string> | null): AspectModeKey {
    const width = Number(settings?.['setting.defaultres'] ?? 0)
    const height = Number(settings?.['setting.defaultresheight'] ?? 0)
    const ratioMode = settings?.['setting.aspectratiomode']
    const next = inferAspectModeFromResolution(width, height, ratioMode)
    aspectMode.value = next
    return next
  }

  /** 读取指定账号的三层聚合持枪视角配置。 */
  async function load(accountID: string): Promise<ViewmodelLoadResult | null> {
    if (!accountID || accountID === 'game_cfg') {
      resetLoadedState()
      return null
    }
    currentAccountId.value = accountID
    loading.value = true
    try {
      const result = await loadViewmodel(accountID)
      const normalized = cloneViewmodel(result.viewmodel)
      const normalizedResult: ViewmodelLoadResult = {
        ...result,
        viewmodel: normalized,
        sources: result.sources || {},
        autoexec_found_keys: result.autoexec_found_keys || [],
      }
      loaded.value = normalizedResult
      original.value = { ...normalized }
      draft.value = { ...normalized }
      return normalizedResult
    } catch (err) {
      loaded.value = null
      console.warn(`Failed to load viewmodel for ${accountID}:`, err)
      return null
    } finally {
      loading.value = false
    }
  }

  function resetDraft() {
    draft.value = { ...original.value }
  }

  function updateDraft(patch: Partial<ViewmodelConfig>) {
    draft.value = cloneViewmodel({
      ...draft.value,
      ...patch,
      presetpos: patch.presetpos ?? 0,
    })
  }

  function pinGhost() {
    ghostViewmodel.value = { ...draft.value }
    showGhost.value = true
  }

  function clearGhost() {
    ghostViewmodel.value = null
    showGhost.value = false
  }

  async function loadPresets(): Promise<void> {
    const [visibleList, hiddenList] = await Promise.all([
      listViewmodelPresets(),
      listHiddenBuiltinViewmodelPresets(),
    ])
    presets.value = Array.isArray(visibleList) ? visibleList : []
    hiddenBuiltinPresets.value = Array.isArray(hiddenList) ? hiddenList : []
  }

  function applyPreset(preset: ViewmodelPreset) {
    if (preset.category === 'official') {
      draft.value = cloneViewmodel({
        ...preset.viewmodel,
        left_handed: draft.value.left_handed,
      })
      return
    }
    draft.value = cloneViewmodel(preset.viewmodel)
  }

  async function saveUserPreset(name: string, note = ''): Promise<ViewmodelPreset> {
    const trimmed = name.trim()
    if (!trimmed) {
      throw new Error('请输入预设名称')
    }
    const saved = await saveViewmodelPreset(trimmed, cloneViewmodel(draft.value), note.trim())
    await loadPresets()
    return saved
  }

  async function deleteUserPreset(id: string): Promise<void> {
    await deleteViewmodelPreset(id)
    await loadPresets()
  }

  async function hideBuiltinPreset(id: string): Promise<void> {
    await hideBuiltinViewmodelPreset(id)
    await loadPresets()
  }

  async function restoreBuiltinPresets(): Promise<void> {
    await restoreBuiltinViewmodelPresets()
    await loadPresets()
  }

  async function copyCommands(): Promise<string> {
    const text = consoleCommands.value
    if (opts.copyText) {
      await opts.copyText(text)
    } else if (typeof navigator !== 'undefined' && navigator.clipboard?.writeText) {
      await navigator.clipboard.writeText(text)
    } else {
      throw new Error('当前环境不支持剪贴板写入')
    }
    return text
  }

  async function exportCfg(targetPath = ''): Promise<string> {
    exporting.value = true
    try {
      return await exportViewmodelCFG(cloneViewmodel(draft.value), targetPath)
    } finally {
      exporting.value = false
    }
  }

  async function saveToAutoexec(): Promise<ViewmodelWriteReport> {
    saving.value = true
    try {
      const payload = cloneViewmodel({ ...draft.value, presetpos: 0 })
      const report = await saveViewmodelToAutoexec(payload)
      const normalizedReport: ViewmodelWriteReport = {
        replaced_keys: report?.replaced_keys || [],
        appended_keys: report?.appended_keys || [],
        commented_keys: report?.commented_keys || [],
        ...(report?.changes ? { changes: report.changes } : {}),
      }
      lastWriteReport.value = normalizedReport
      original.value = { ...payload }
      draft.value = { ...payload }
      if (loaded.value) {
        loaded.value = {
          ...loaded.value,
          viewmodel: { ...payload },
          from_autoexec: true,
        }
      }
      return normalizedReport
    } finally {
      saving.value = false
    }
  }

  /** 主工作台在弹窗保存完成后调用：刷新摘要条并反馈写入报告。 */
  async function handleSaved(report: ViewmodelWriteReport, accountID?: string) {
    const targetId = accountID ?? currentAccountId.value
    if (targetId) {
      await load(targetId)
    }
    const detail = formatViewmodelWriteReport(report)
    opts.showMessage?.(`持枪视角已写入 autoexec.cfg（${detail}）。重启 CS2 或输入 exec autoexec 生效。`)
    if (shouldMirrorBackendLog()) {
      opts.logAction?.(`持枪视角设置已写入 autoexec.cfg（${detail}）`)
    }
  }

  return {
    modalVisible,
    currentAccountId,
    loading,
    saving,
    exporting,
    loaded,
    original,
    draft,
    isDirty,
    ghostViewmodel,
    showGhost,
    aspectMode,
    backgroundMode,
    showCrosshair,
    presets,
    hiddenBuiltinPresets,
    officialPresets,
    proPresets,
    userPresets,
    lastWriteReport,
    summaryText,
    sourceInfo,
    sourceLabel,
    fromAutoexec,
    consoleCommands,
    autoexecBlock,
    open,
    close,
    load,
    initAspectFromVideoSettings,
    resetDraft,
    updateDraft,
    pinGhost,
    clearGhost,
    loadPresets,
    applyPreset,
    saveUserPreset,
    deleteUserPreset,
    hideBuiltinPreset,
    restoreBuiltinPresets,
    copyCommands,
    exportCfg,
    saveToAutoexec,
    handleSaved,
  }
}
