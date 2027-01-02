import { ref, computed } from 'vue'
import type { GameCFGFile } from '../../types'
import type { ConfirmOptions } from '../../composables/useConfirm'
import { confirmIfCS2Running } from '../../utils/cs2Guard'
import {
  readConfigFile,
  getConfigFileReadOnly,
  saveConfigFileText,
  getGameCFGFiles,
  getUserCFGFiles,
} from '../../utils/wails'

// 常见文件的展示优先级（存在才排前面，不存在则忽略）
const PREFERRED_ORDER = [
  'cs2_video.txt',
  'cs2_user_keys_0_slot0.vcfg',
  'cs2_machine_convars.vcfg',
  'autoexec.cfg',
  'cs2_user_convars_0_slot0.vcfg',
]

export interface TextEditorModalProps {
  visible: boolean
  accountId: string
  initialFile: string
  initialScope: 'user' | 'game'
}

export interface UseTextEditorSessionOptions {
  props: TextEditorModalProps
  showConfirm: (opts: ConfirmOptions) => void
  onClose: () => void
  onSaved: (filename: string) => void
}

export function useTextEditorSession({
  props,
  showConfirm,
  onClose,
  onSaved,
}: UseTextEditorSessionOptions) {
  // State
  const currentScope = ref<'user' | 'game'>('user')
  const selectedPresetPath = ref('')
  const availableFiles = ref<GameCFGFile[]>([])
  const filesLoading = ref(false)
  const filesError = ref('')

  const fileContent = ref('')
  const originalContent = ref('')
  const currentFileReadOnly = ref(false)
  const restoreReadOnly = ref(true)
  const loading = ref(false)
  const saving = ref(false)
  let loadSeq = 0
  let saveConfirmPending = false

  // Toast message
  const toastMessage = ref('')
  const toastType = ref<'success' | 'error'>('success')
  let toastTimer: ReturnType<typeof setTimeout> | null = null

  const showToast = (msg: string, type: 'success' | 'error' = 'success') => {
    if (toastTimer) clearTimeout(toastTimer)
    toastMessage.value = msg
    toastType.value = type
    toastTimer = setTimeout(() => {
      toastMessage.value = ''
    }, 3500)
  }

  const clearToast = () => {
    toastMessage.value = ''
  }

  const disposeToast = () => {
    if (toastTimer) clearTimeout(toastTimer)
  }

  // Normalize raw file path to scope & clean relative path
  const normalizePath = (raw: string): { scope: 'user' | 'game'; path: string } => {
    const p = raw.replace(/\\/g, '/').trim()
    if (p.startsWith('game/csgo/cfg/')) {
      return { scope: 'game', path: p.replace(/^game\/csgo\/cfg\//, '') }
    }
    if (p.startsWith('csgo/cfg/')) {
      return { scope: 'game', path: p.replace(/^csgo\/cfg\//, '') }
    }
    if (p.startsWith('730/local/cfg/')) {
      return { scope: 'user', path: p.replace(/^730\/local\/cfg\//, '') }
    }
    if (p.startsWith('local/cfg/')) {
      return { scope: 'user', path: p.replace(/^local\/cfg\//, '') }
    }
    return { scope: props.initialScope || 'user', path: p }
  }

  // Effective Account ID for backend calls
  const effectiveAccountId = computed(() => {
    return currentScope.value === 'game' ? 'game_cfg' : props.accountId
  })

  // Effective clean relative path
  const currentRelPath = computed(() => normalizePath(selectedPresetPath.value.trim()).path)

  const currentFileEntry = computed(
    () => availableFiles.value.find((f) => f.name === currentRelPath.value) ?? null
  )

  // 仅允许对自定义 .cfg 执行重命名或删除（官方内置与账号核心 .vcfg / cs2_video.txt 及 .txt 受保护）
  const canManageCurrentFile = computed(() => {
    const rel = currentRelPath.value
    if (!rel) return false
    const base = rel.split('/').pop()?.toLowerCase() || ''
    if (currentScope.value === 'game') {
      if (currentFileEntry.value?.source === 'valve') return false
      return base.endsWith('.cfg')
    }
    if (
      base.endsWith('.vcfg') ||
      base === 'cs2_video.txt' ||
      base === 'video.txt' ||
      base === 'config.cfg'
    ) {
      return false
    }
    return base.endsWith('.cfg')
  })

  // Dirty state check
  const isDirty = computed(() => {
    return fileContent.value !== originalContent.value
  })

  // Line numbers and character metrics
  const lines = computed(() => {
    return fileContent.value.split('\n')
  })

  const lineCount = computed(() => {
    return lines.value.length
  })

  const charCount = computed(() => {
    return fileContent.value.length
  })

  // Unsaved changes confirmation dialog
  const askConfirmDiscard = (message: string, action: () => void) => {
    if (!isDirty.value) {
      action()
      return
    }
    showConfirm({
      title: '未保存的修改',
      message,
      detail: '放弃后，刚才没保存的改动会丢失。',
      icon: 'warning',
      confirmText: '放弃修改',
      cancelText: '继续编辑',
      isDanger: true,
      onConfirm: () => action(),
    })
  }

  // Load file from backend
  const loadFile = async (showSuccessNotice = false) => {
    const targetPath = currentRelPath.value
    if (!targetPath) {
      showToast('请选择要打开的配置文件', 'error')
      return
    }

    const reqId = ++loadSeq
    const accountId = effectiveAccountId.value
    loading.value = true
    try {
      const fileEntry = availableFiles.value.find((f) => f.name === targetPath)
      const [content, detectedReadOnly] = await Promise.all([
        readConfigFile(accountId, targetPath),
        getConfigFileReadOnly(accountId, targetPath).catch(() => Boolean(fileEntry?.read_only)),
      ])
      if (reqId !== loadSeq) return

      fileContent.value = content
      originalContent.value = content
      currentFileReadOnly.value = Boolean(detectedReadOnly)
      restoreReadOnly.value = currentFileReadOnly.value
      if (fileEntry) {
        fileEntry.read_only = currentFileReadOnly.value
      }
      if (showSuccessNotice) {
        showToast(`已重新载入文件: ${targetPath}`)
      }
    } catch (err: any) {
      if (reqId !== loadSeq) return
      const errMsg = err?.message || String(err)
      showToast(`读取文件失败: ${errMsg}`, 'error')
      fileContent.value = ''
      originalContent.value = ''
      currentFileReadOnly.value = false
      restoreReadOnly.value = false
    } finally {
      if (reqId === loadSeq) {
        loading.value = false
      }
    }
  }

  // Save file modifications to backend
  const handleSave = async () => {
    if (saving.value || saveConfirmPending) return
    const targetPath = currentRelPath.value
    if (!targetPath) {
      showToast('请选择要打开的配置文件', 'error')
      return
    }

    saveConfirmPending = true
    let allowed = false
    try {
      allowed = await confirmIfCS2Running({
        confirm: showConfirm,
        actionLabel: `保存配置文件 [${targetPath}]`,
      })
    } finally {
      saveConfirmPending = false
    }
    if (!allowed) return

    saving.value = true
    try {
      const fileEntry = availableFiles.value.find((f) => f.name === targetPath)
      const wasReadOnly = currentFileReadOnly.value
      const shouldRestoreReadOnly = wasReadOnly && restoreReadOnly.value
      await saveConfigFileText(
        effectiveAccountId.value,
        targetPath,
        fileContent.value,
        shouldRestoreReadOnly
      )
      originalContent.value = fileContent.value
      currentFileReadOnly.value = shouldRestoreReadOnly
      restoreReadOnly.value = shouldRestoreReadOnly
      if (fileEntry) {
        fileEntry.read_only = shouldRestoreReadOnly
      }
      if (wasReadOnly && shouldRestoreReadOnly) {
        showToast(`文件 [${targetPath}] 保存成功（已恢复只读锁定）`, 'success')
      } else if (wasReadOnly) {
        showToast(`文件 [${targetPath}] 保存成功（已解除只读锁定）`, 'success')
      } else {
        showToast(`文件 [${targetPath}] 保存成功！`, 'success')
      }
      onSaved(targetPath)
    } catch (err: any) {
      const errMsg = err?.message || String(err)
      showToast(`保存文件失败: ${errMsg}`, 'error')
    } finally {
      saving.value = false
    }
  }

  // 扫描当前作用域下真实存在的配置文件
  const loadAvailableFiles = async (): Promise<GameCFGFile[]> => {
    filesLoading.value = true
    filesError.value = ''
    try {
      const list =
        currentScope.value === 'game'
          ? await getGameCFGFiles()
          : await getUserCFGFiles(props.accountId)

      // 按常见文件优先级排序，其余按名称
      const rank = (n: string) => {
        const i = PREFERRED_ORDER.indexOf(n.toLowerCase())
        return i === -1 ? 999 : i
      }
      list.sort((a, b) => {
        const ra = rank(a.name)
        const rb = rank(b.name)
        if (ra !== rb) return ra - rb
        return a.name.localeCompare(b.name)
      })

      availableFiles.value = list
      return list
    } catch (err: any) {
      availableFiles.value = []
      filesError.value = err?.message || '扫描配置目录失败'
      return []
    } finally {
      filesLoading.value = false
    }
  }

  const switchScope = async (scope: 'user' | 'game') => {
    if (currentScope.value === scope) return

    askConfirmDiscard('当前文件还有没保存的改动，切换目录会放弃这些改动，确定继续吗？', async () => {
      currentScope.value = scope
      const list = await loadAvailableFiles()
      if (list.length > 0) {
        selectedPresetPath.value = list[0].name
        await loadFile()
      } else {
        selectedPresetPath.value = ''
        fileContent.value = ''
        originalContent.value = ''
        currentFileReadOnly.value = false
        restoreReadOnly.value = false
      }
    })
  }

  // 下拉切换文件：受控读取目标值，仅在用户确认放弃未保存修改后再更新 selectedPresetPath，
  // 避免点「取消」后 currentRelPath 已被提前改写导致后续保存覆盖错误文件。
  const handlePresetChange = (event: Event) => {
    const select = event.target as HTMLSelectElement | null
    const nextPath = select?.value ?? ''
    if (!nextPath || nextPath === selectedPresetPath.value) return

    if (!isDirty.value) {
      selectedPresetPath.value = nextPath
      void loadFile()
      return
    }

    if (select) {
      select.value = selectedPresetPath.value
    }

    askConfirmDiscard('当前文件有未保存的修改，切换文件将放弃修改，是否继续？', async () => {
      selectedPresetPath.value = nextPath
      await loadFile()
    })
  }

  // 重新扫描
  const handleRefreshFiles = async () => {
    const previous = selectedPresetPath.value
    const list = await loadAvailableFiles()
    if (previous && list.some((f) => f.name === previous)) {
      selectedPresetPath.value = previous
      showToast('已刷新文件列表')
    } else if (list.length > 0) {
      selectedPresetPath.value = list[0].name
      await loadFile()
    }
  }

  // Close dialog
  const handleClose = () => {
    askConfirmDiscard('当前文件有未保存的修改，确定要关闭编辑器吗？', () => {
      onClose()
    })
  }

  // Initialize when modal is shown or inputs change
  const initialize = async () => {
    if (!props.visible) return

    // Determine initial scope and path
    let targetScope: 'user' | 'game' =
      props.initialScope || (props.accountId === 'game_cfg' ? 'game' : 'user')
    let targetFile = props.initialFile || ''

    if (targetFile) {
      const normalized = normalizePath(targetFile)
      targetScope = normalized.scope
      targetFile = normalized.path
    }

    currentScope.value = targetScope
    const list = await loadAvailableFiles()

    if (targetFile) {
      // 来自 Diff 等外部入口的文件可能不在扫描结果里，补一条以便直接打开
      if (!list.some((f) => f.name === targetFile)) {
        const dotIdx = targetFile.lastIndexOf('.')
        availableFiles.value = [
          {
            name: targetFile,
            size: 0,
            modified: '',
            ext: dotIdx >= 0 ? targetFile.slice(dotIdx).toLowerCase() : '',
            source: 'player',
            read_only: false,
          },
          ...list,
        ]
      }
      selectedPresetPath.value = targetFile
    } else if (list.length > 0) {
      selectedPresetPath.value = list[0].name
    } else {
      selectedPresetPath.value = ''
    }

    await loadFile()
  }

  return {
    currentScope,
    selectedPresetPath,
    availableFiles,
    filesLoading,
    filesError,
    effectiveAccountId,
    currentRelPath,
    canManageCurrentFile,
    fileContent,
    originalContent,
    currentFileReadOnly,
    restoreReadOnly,
    loading,
    saving,
    isDirty,
    lineCount,
    charCount,
    toastMessage,
    toastType,
    showToast,
    clearToast,
    disposeToast,
    askConfirmDiscard,
    loadAvailableFiles,
    loadFile,
    handleSave,
    switchScope,
    handlePresetChange,
    handleRefreshFiles,
    handleClose,
    initialize,
    isSaveConfirmPending: () => saveConfirmPending,
  }
}
