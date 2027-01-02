import { ref, computed, type Ref, type ComputedRef } from 'vue'
import type { GameCFGFile } from '../../types'
import type { ConfirmOptions } from '../../composables/useConfirm'
import { confirmIfCS2Running } from '../../utils/cs2Guard'
import {
  createConfigFile,
  createPracticeCFG,
  deleteConfigFile,
  renameConfigFile,
} from '../../utils/wails'
import { cfgNameHint, finalCfgName } from '../../utils/cfgName'

export interface UseTextEditorFileActionsOptions {
  currentScope: Ref<'user' | 'game'>
  selectedPresetPath: Ref<string>
  availableFiles: Ref<GameCFGFile[]>
  effectiveAccountId: ComputedRef<string>
  currentRelPath: ComputedRef<string>
  canManageCurrentFile: ComputedRef<boolean>
  fileContent: Ref<string>
  originalContent: Ref<string>
  loadAvailableFiles: () => Promise<GameCFGFile[]>
  loadFile: (showSuccessNotice?: boolean) => Promise<void>
  askConfirmDiscard: (message: string, action: () => void) => void
  showConfirm: (opts: ConfirmOptions) => void
  showToast: (msg: string, type?: 'success' | 'error') => void
  onSaved: (filename: string) => void
}

export function useTextEditorFileActions({
  currentScope,
  selectedPresetPath,
  availableFiles,
  effectiveAccountId,
  currentRelPath,
  canManageCurrentFile,
  fileContent,
  originalContent,
  loadAvailableFiles,
  loadFile,
  askConfirmDiscard,
  showConfirm,
  showToast,
  onSaved,
}: UseTextEditorFileActionsOptions) {
  const managingFile = ref(false)

  /* ---------------- 新建配置文件 ---------------- */

  const newFileOpen = ref(false)
  const newFileName = ref('')
  const newFileError = ref('')
  const creatingFile = ref(false)

  /** 即时反馈；真正的判定在 Go 侧，规则见 utils/cfgName.ts。 */
  const newFileHint = computed(() =>
    cfgNameHint(
      newFileName.value,
      availableFiles.value.map((f) => f.name)
    )
  )

  const newFilePreview = computed(() => finalCfgName(newFileName.value))

  function openNewFile() {
    newFileName.value = ''
    newFileError.value = ''
    newFileOpen.value = true
  }

  function closeNewFile() {
    newFileOpen.value = false
  }

  async function submitNewFile() {
    if (creatingFile.value) return
    const raw = newFileName.value.trim()
    if (!raw) {
      newFileError.value = '先给文件起个名字'
      return
    }
    if (newFileHint.value) {
      newFileError.value = newFileHint.value
      return
    }

    // 新建会切换当前文件，先问一句别把未保存的改动丢了
    askConfirmDiscard('当前文件有未保存的修改，新建文件将放弃这些修改，是否继续？', async () => {
      creatingFile.value = true
      newFileError.value = ''
      try {
        const created = await createConfigFile(effectiveAccountId.value, raw)
        newFileOpen.value = false
        // 先刷新列表（下拉里得有这一项），再选中它并载入。
        // 不靠「列表里有没有」来决定要不要打开：我们刚刚建的就是这个文件，
        // 直接打开比依赖扫描结果稳。
        await loadAvailableFiles()
        selectedPresetPath.value = created
        await loadFile()
        showToast(`已新建 ${created}`, 'success')
      } catch (err: any) {
        // 后端的错误直接显示在弹窗里，不吞掉
        newFileError.value = err?.message || String(err)
      } finally {
        creatingFile.value = false
      }
    })
  }

  /* ---------------- 跑图模板 / 重命名 / 删除 ---------------- */

  const handleCreatePracticeTemplate = async () => {
    if (managingFile.value || creatingFile.value) return
    const run = async () => {
      const allowed = await confirmIfCS2Running({
        confirm: showConfirm,
        actionLabel: '新建跑图练习模板 practice.cfg',
      })
      if (!allowed) return
      managingFile.value = true
      try {
        const created = await createPracticeCFG('game_cfg')
        currentScope.value = 'game'
        await loadAvailableFiles()
        selectedPresetPath.value = created
        await loadFile()
        showToast(
          '已新建跑图练习模板 practice.cfg，进本地地图后控制台输入 exec practice 即可启用',
          'success'
        )
        onSaved(created)
      } catch (err: any) {
        const msg = err?.message || String(err)
        if (msg.includes('已存在')) {
          currentScope.value = 'game'
          await loadAvailableFiles()
          const existing = availableFiles.value.find((f) => f.name.toLowerCase() === 'practice.cfg')
          if (existing) {
            selectedPresetPath.value = existing.name
            await loadFile()
            showToast('practice.cfg 已存在，已直接为你打开原文件（未覆盖）', 'success')
            return
          }
        }
        showToast(`新建跑图模板失败: ${msg}`, 'error')
      } finally {
        managingFile.value = false
      }
    }
    askConfirmDiscard('切换到新建的跑图模板 practice.cfg 将放弃当前未保存修改，确定吗？', () => {
      void run()
    })
  }

  const handleRenameCurrentFile = () => {
    if (!canManageCurrentFile.value || managingFile.value) return
    const oldRel = currentRelPath.value
    const oldBase = oldRel.split('/').pop() || oldRel
    const runPrompt = () => {
      showConfirm({
        title: '重命名配置文件',
        message: `请输入「${oldBase}」的新文件名（自动补全 .cfg 后缀）`,
        detail: '仅支持重命名自定义配置文件；官方和核心游戏配置受保护。',
        icon: 'info',
        confirmText: '确认重命名',
        cancelText: '取消',
        prompt: true,
        promptPlaceholder: '例如：my_practice.cfg',
        promptDefault: oldBase,
        onConfirm: async (nextName?: string) => {
          const trimmed = (nextName || '').trim()
          if (!trimmed || trimmed === oldBase) return
          const allowed = await confirmIfCS2Running({
            confirm: showConfirm,
            actionLabel: `重命名配置文件 [${oldBase}]`,
          })
          if (!allowed) return
          managingFile.value = true
          try {
            const renamed = await renameConfigFile(effectiveAccountId.value, oldRel, trimmed)
            await loadAvailableFiles()
            selectedPresetPath.value = renamed
            await loadFile()
            showToast(`已重命名为 ${renamed}`, 'success')
            onSaved(renamed)
          } catch (err: any) {
            showToast(`重命名失败: ${err?.message || err}`, 'error')
          } finally {
            managingFile.value = false
          }
        },
      })
    }
    askConfirmDiscard('重命名前请先保存或放弃当前未保存修改，确定放弃修改并继续重命名吗？', runPrompt)
  }

  const handleDeleteCurrentFile = () => {
    if (!canManageCurrentFile.value || managingFile.value) return
    const targetRel = currentRelPath.value
    showConfirm({
      title: '删除自定义配置文件',
      message: `确定删除「${targetRel}」吗？`,
      detail: '删除前会自动在备份仓库的 deleted_cfg 目录保留一份备份，方便误删时找回。',
      icon: 'warning',
      confirmText: '确认删除',
      cancelText: '取消',
      isDanger: true,
      onConfirm: async () => {
        const allowed = await confirmIfCS2Running({
          confirm: showConfirm,
          actionLabel: `删除配置文件 [${targetRel}]`,
        })
        if (!allowed) return
        managingFile.value = true
        try {
          await deleteConfigFile(effectiveAccountId.value, targetRel)
          const list = await loadAvailableFiles()
          selectedPresetPath.value = list[0]?.name || ''
          if (selectedPresetPath.value) {
            await loadFile()
          } else {
            fileContent.value = ''
            originalContent.value = ''
          }
          showToast(`已删除 ${targetRel}（已留底备份）`, 'success')
          onSaved(targetRel)
        } catch (err: any) {
          showToast(`删除失败: ${err?.message || err}`, 'error')
        } finally {
          managingFile.value = false
        }
      },
    })
  }

  return {
    managingFile,
    newFileOpen,
    newFileName,
    newFileError,
    creatingFile,
    newFileHint,
    newFilePreview,
    openNewFile,
    closeNewFile,
    submitNewFile,
    handleCreatePracticeTemplate,
    handleRenameCurrentFile,
    handleDeleteCurrentFile,
  }
}
