import { onUnmounted, ref, type Ref } from 'vue'
import type { DoctorFixRequest } from '../ConfigDoctorPanel.vue'
import type {
  ManagedConvarsMutation,
  ManagedConvarsState,
  ManagedKeybindMutation,
  ManagedKeybindsState,
  ManagedScriptDeleteRequest,
  ManagedScriptMutation,
  ManagedScriptsState,
} from '../../types'
import {
  applyConfigDoctorFix,
  clearManagedConvars,
  clearManagedKeybinds,
  clearManagedScripts,
  deleteManagedScript,
  isSteamRunning,
  saveManagedConvars,
  saveManagedKeybind,
  saveManagedScript,
  shutdownSteam,
} from '../../utils/wails'
import type { ConfirmOptions } from '../../composables/useConfirm'
import {
  confirmIfCS2Running,
  CS2_RUNNING_STEAM_SHUTDOWN_BLOCK_MSG,
  ensureCS2NotRunningForSteamShutdown,
  isCS2RunningError,
} from '../../utils/cs2Guard'

export interface UseConfigOverviewActionsOptions {
  accountId: Readonly<Ref<string>>
  showConfirm: (opts: ConfirmOptions) => void
  guardedShowConfirm: (opts: ConfirmOptions) => void
  refreshAll: () => Promise<void>
  managedKeybindsState: Readonly<Ref<ManagedKeybindsState | null>>
  managedScriptsState: Readonly<Ref<ManagedScriptsState | null>>
  managedConvarsState: Readonly<Ref<ManagedConvarsState | null>>
  onKeybindsChanged: () => void
}

export function useConfigOverviewActions(options: UseConfigOverviewActionsOptions) {
  const {
    accountId,
    showConfirm,
    guardedShowConfirm,
    refreshAll,
    managedKeybindsState,
    managedScriptsState,
    managedConvarsState,
    onKeybindsChanged,
  } = options

  const savingKeybind = ref(false)
  const savingScript = ref(false)
  const savingConvars = ref(false)
  const fixingDoctorId = ref('')
  let keybindConfirmPending = false
  const keybindSaveSeq = ref(0)
  const scriptSaveSeq = ref(0)
  const convarSaveSeq = ref(0)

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

  function resetConfirmPending() {
    keybindConfirmPending = false
  }

  onUnmounted(() => {
    if (keybindFeedbackTimer) window.clearTimeout(keybindFeedbackTimer)
  })

  async function handleSaveManagedConvars(req: ManagedConvarsMutation) {
    if (savingConvars.value) return
    savingConvars.value = true
    try {
      const report = await saveManagedConvars(req)
      convarSaveSeq.value++
      await refreshAll()
      onKeybindsChanged()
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
          onKeybindsChanged()
          showKeybindFeedback('已清空常用参数设置', 'success')
        } catch (err) {
          showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
        } finally {
          savingConvars.value = false
        }
      },
    })
  }

  function handleApplyDoctorFix(req: DoctorFixRequest) {
    if (fixingDoctorId.value) return
    const isLaunchFix =
      req.fixKind === 'missing_autoexec_launch' || req.fixKind === 'deprecated_launch_flags'

    const executeFix = async () => {
      fixingDoctorId.value = req.fixKind
      try {
        const rep = await applyConfigDoctorFix(accountId.value, req.fixKind, req.target)
        await refreshAll()
        onKeybindsChanged()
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
              message:
                'Steam 运行期间修改启动项，退出 Steam 时可能会把刚改的内容覆盖回去，建议先安全退出 Steam 再写入。',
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
      onKeybindsChanged()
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
          onKeybindsChanged()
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
      onKeybindsChanged()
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
          onKeybindsChanged()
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
          onKeybindsChanged()
          showKeybindFeedback('已清空自定义脚本', 'success')
        } catch (err) {
          showKeybindFeedback(err instanceof Error ? err.message : String(err), 'error')
        } finally {
          savingScript.value = false
        }
      },
    })
  }

  return {
    savingKeybind,
    savingScript,
    savingConvars,
    fixingDoctorId,
    keybindSaveSeq,
    scriptSaveSeq,
    convarSaveSeq,
    keybindFeedback,
    keybindFeedbackType,
    resetConfirmPending,
    handleSaveManagedConvars,
    handleClearManagedConvars,
    handleApplyDoctorFix,
    handleSaveKeybind,
    handleUnbindKeybind,
    handleRemoveManagedKeybind,
    handleClearManagedKeybinds,
    handleSaveScript,
    handleDeleteScript,
    handleClearManagedScripts,
  }
}
