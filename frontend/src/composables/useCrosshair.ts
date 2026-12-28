import { ref } from 'vue'
import { describeCrosshair } from '../utils/crosshairGeometry'
import { describeCrosshairSource } from '../utils/accountSummary'
import { getCrosshairState } from '../utils/wails'
import { shouldMirrorBackendLog } from '../utils/logMirror'
import type { Crosshair, CrosshairSaveResult, CrosshairSource } from '../types'

export interface UseCrosshairOptions {
  /** 弹一条提示条。 */
  showMessage: (msg: string, isError?: boolean) => void
  /** 往日志面板写一行。 */
  logAction: (msg: string) => void
}

/**
 * 准星摘要条与准星编辑器弹窗。
 *
 * 读取链路按四层只读优先级（default < machine_convars < user_convars < autoexec.cfg）
 * 结合选中账号聚合生效准星；写入仍只落盘到全局 `game/csgo/cfg/autoexec.cfg` 受管区块。
 */
export function useCrosshair(opts: UseCrosshairOptions) {
  const modalVisible = ref(false)
  const currentAccountId = ref('')
  const summary = ref('')
  const shareCode = ref('')
  const toggle = ref('')
  const source = ref<CrosshairSource | ''>('')
  const sourceLabel = ref('')
  const sourceKind = ref<'autoexec' | 'vcfg' | 'default' | ''>('')
  const fromAutoexec = ref(false)
  const currentCrosshair = ref<Crosshair | null>(null)

  /** 读取当前账号的生效准星设置（空 accountID 时退回仅读 autoexec.cfg）。 */
  async function load(accountID = '') {
    currentAccountId.value = accountID
    try {
      const state = await getCrosshairState(accountID)
      summary.value = describeCrosshair(state.parsed.crosshair)
      shareCode.value = state.share_code
      toggle.value = state.parsed.display_toggle
      currentCrosshair.value = state.parsed.crosshair
      const info = describeCrosshairSource(state)
      source.value = state.source ?? (info.fromAutoexec ? 'autoexec' : 'default')
      sourceLabel.value = info.label
      sourceKind.value = info.kind
      fromAutoexec.value = info.fromAutoexec
    } catch (err) {
      summary.value = ''
      shareCode.value = ''
      toggle.value = ''
      source.value = ''
      sourceLabel.value = ''
      sourceKind.value = ''
      fromAutoexec.value = false
      currentCrosshair.value = null
      console.warn('Failed to load crosshair state:', err)
    }
  }

  function open() {
    modalVisible.value = true
  }

  function close() {
    modalVisible.value = false
  }

  /**
   * 编辑器保存完之后的反馈。
   *
   * 三个清单都可能为空。Go 侧已经保证是空数组而不是 null，但这里仍然兜一层：
   * 历史上就是因为一次 `null.length` 抛了 TypeError，Vue 中止 patch，
   * 整个界面卡在「读取中…」，看起来像「点了没反应」。
   */
  async function handleSaved(result: CrosshairSaveResult, accountID?: string) {
    await load(accountID ?? currentAccountId.value)

    const replaced = result.report?.replaced_keys?.length ?? 0
    const appended = result.report?.appended_keys?.length ?? 0
    const commented = result.report?.commented_keys?.length ?? 0

    const parts: string[] = [result.created ? '已新建 autoexec.cfg' : '已写入 autoexec.cfg']
    if (replaced) parts.push(`覆盖 ${replaced} 项`)
    if (appended) parts.push(`新增 ${appended} 项`)
    if (commented) parts.push(`注释旧键 ${commented} 项`)

    opts.showMessage(`准星设置已生效：${parts.join('，')}。重启 CS2 后加载。`)
    if (shouldMirrorBackendLog()) {
      opts.logAction('准星设置已写入 autoexec.cfg')
    }
  }

  return {
    modalVisible,
    currentAccountId,
    summary,
    shareCode,
    toggle,
    source,
    sourceLabel,
    sourceKind,
    fromAutoexec,
    currentCrosshair,
    load,
    open,
    close,
    handleSaved,
  }
}
