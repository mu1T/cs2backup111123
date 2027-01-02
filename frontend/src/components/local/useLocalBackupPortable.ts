import { ref, computed } from 'vue'
import { exportPortablePackage, importPortablePackage } from '../../utils/wails'
import { formatSize } from '../../utils/format'
import { useHibernationGuard } from '../../utils/hibernation'

export interface UseLocalBackupPortableOptions {
  showMessage: (msg: string, isError?: boolean) => void
  logAction: (msg: string) => void
  reloadBackedUpAccounts: () => Promise<void>
}

export interface PortableExportSubmitPayload {
  accountId: string
  name: string
  includeUserdata: boolean
  includeCfg: boolean
}

/**
 * 主工作台一键便携 ZIP 导入 / 导出状态与动作。
 */
export function useLocalBackupPortable(opts: UseLocalBackupPortableOptions) {
  const portableExportVisible = ref(false)
  const portableBusy = ref(false)

  useHibernationGuard(computed(() => portableExportVisible.value || portableBusy.value))

  const openPortableExportModal = () => {
    portableExportVisible.value = true
  }

  const closePortableExportModal = () => {
    portableExportVisible.value = false
  }

  const handleSubmitPortableExport = async (payload: PortableExportSubmitPayload) => {
    if (portableBusy.value) return
    portableBusy.value = true
    try {
      const savedPath = await exportPortablePackage(
        payload.accountId,
        payload.name,
        payload.includeCfg,
        payload.includeUserdata
      )
      if (!savedPath || !savedPath.trim()) return
      portableExportVisible.value = false
      opts.showMessage(`离线便携包已导出：${savedPath}`)
      opts.logAction(`主工作台导出便携包: ${savedPath}`)
    } catch (err: any) {
      opts.showMessage(`导出便携包失败: ${err?.message || err}`, true)
    } finally {
      portableBusy.value = false
    }
  }

  const handleImportPortable = async () => {
    if (portableBusy.value) return
    portableBusy.value = true
    try {
      const res = await importPortablePackage()
      if (!res) return
      await opts.reloadBackedUpAccounts()
      opts.showMessage(
        `已导入便携包 [${res.account_id}]（${res.total_files} 个文件，${formatSize(res.total_bytes)}），点账号卡「还原」即可选择应用`
      )
      opts.logAction(`主工作台导入便携包: ${res.account_id}`)
    } catch (err: any) {
      opts.showMessage(`导入便携包失败: ${err?.message || err}`, true)
    } finally {
      portableBusy.value = false
    }
  }

  return {
    portableExportVisible,
    portableBusy,
    openPortableExportModal,
    closePortableExportModal,
    handleSubmitPortableExport,
    handleImportPortable,
  }
}
