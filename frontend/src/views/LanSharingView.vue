<script setup lang="ts">
import { ref, onMounted, onUnmounted, computed } from 'vue'
import { formatSize } from '../utils/format'
import {
  getBackedUpAccounts,
  getLANServerStatus,
  startLANServer,
  stopLANServer,
  toggleLANPin,
  regenerateLANPin,
  setLANSharedBackups,
  createLANPackage,
  getLANPackages,
  deleteLANPackage,
  exportPortablePackage,
  importPortablePackage,
  getRemoteBackups,
  deleteRemoteBackup,
  getUsers,
  startDiscovery,
  stopDiscovery,
  getDiscoveredDevices,
  addManualDevice,
  removeManualDevice,
  connectRemoteDevice,
  downloadRemoteBackup,
  setLANRateLimit,
  setLANBindAddress,
  onWailsEvent,
} from '../utils/wails'
import type {
  LANServerStatus,
  LANPackageInfo,
  UserCardInfo,
  DiscoveredDevice,
  RemoteBackupItem,
  DownloadedBackupResult,
} from '../types'
import ConfirmModal from '../components/ConfirmModal.vue'
import LanToastContainer from '../components/lan/LanToastContainer.vue'
import LanHeaderBanner from '../components/lan/LanHeaderBanner.vue'
import LanDeviceDiscoveryPanel from '../components/lan/LanDeviceDiscoveryPanel.vue'
import LanRemoteFetchCard from '../components/lan/LanRemoteFetchCard.vue'
import LanSavedRemoteBackupsCard from '../components/lan/LanSavedRemoteBackupsCard.vue'
import LanServerControlPanel from '../components/lan/LanServerControlPanel.vue'
import LanSharedContentPanel from '../components/lan/LanSharedContentPanel.vue'
import LanPackageModal from '../components/lan/LanPackageModal.vue'
import { useToast } from '../composables/useToast'
import { useConfirm } from '../composables/useConfirm'
import { useHibernationGuard } from '../utils/hibernation'
import { shouldMirrorBackendLog } from '../utils/logMirror'

const emit = defineEmits<{
  (e: 'log-action', message: string): void
  (e: 'lan-status-change', running: boolean): void
}>()

const mirrorLog = (msg: string) => {
  if (shouldMirrorBackendLog()) {
    emit('log-action', msg)
  }
}

const { errorMsg, successMsg, showMessage } = useToast()
const { confirmState, showConfirm, onConfirmModalConfirm, onConfirmModalCancel } = useConfirm()

// Active section tab: 'server' (local sharing) or 'discovery' (client remote sync)
const activeTab = ref<'server' | 'discovery'>('discovery')

// ===== Local Server State =====
const status = ref<LANServerStatus>({
  running: false,
  url: '',
  all_urls: [],
  port: 8765,
  share_name: '',
  pin: '123456',
  pin_enabled: false,
  shared_count: 0,
  connections: 0,
  shared_local_ids: [],
  shared_zip_paths: [],
  rate_limit: 0,
  bind_address: '',
  available_addresses: [],
})

const loading = ref(false)
const portInput = ref(8765)
const nameInput = ref('')

/** 限速档位（bytes/sec），0 表示不限。 */
const KB = 1024
const MB = 1024 * 1024
const RATE_OPTIONS = [
  { value: 0, label: '不限速' },
  { value: 300 * KB, label: '300 KB/s' },
  { value: 512 * KB, label: '512 KB/s' },
  { value: 1 * MB, label: '1 MB/s' },
  { value: 2 * MB, label: '2 MB/s' },
  { value: 5 * MB, label: '5 MB/s' },
  { value: 10 * MB, label: '10 MB/s' },
  { value: 20 * MB, label: '20 MB/s' },
]
const rateLimitInput = ref(0)
/** 只提供服务的网卡地址；空串表示全部网卡。 */
const bindAddressInput = ref('')

/**
 * 可选的本机地址。
 *
 * 直接用后端的 `available_addresses`，**不要从 all_urls 推**——那个只在服务
 * 运行时才填，而用户恰恰是在启动之前选网卡。后端已经把不能共享的地址过滤掉
 * （环回、链路本地、Clash TUN）并按 LANRank 排好序。
 */
const availableAddresses = computed(() => status.value.available_addresses || [])

/**
 * 改监听网卡。重启共享服务后才生效——监听地址在启动时绑定。
 */
const handleBindAddressChange = async (nextAddr = bindAddressInput.value) => {
  bindAddressInput.value = nextAddr
  try {
    await setLANBindAddress(nextAddr)
    status.value.bind_address = nextAddr
    mirrorLog(
      nextAddr
        ? `局域网共享将只监听 ${nextAddr}（重启服务后生效）`
        : '局域网共享将监听全部网卡（重启服务后生效）',
    )
  } catch (err: any) {
    mirrorLog(`设置监听地址失败: ${err?.message || err}`)
  }
}

/**
 * 改限速档位。服务端改完立即生效，不用重启共享服务。
 */
const handleRateLimitChange = async (nextLimit = rateLimitInput.value) => {
  rateLimitInput.value = nextLimit
  try {
    await setLANRateLimit(nextLimit)
    status.value.rate_limit = nextLimit
    mirrorLog(`局域网共享限速已调整为: ${RATE_OPTIONS.find((o) => o.value === nextLimit)?.label || '不限速'}`)
  } catch (err: any) {
    mirrorLog(`设置限速失败: ${err?.message || err}`)
  }
}

// Local accounts for sharing
const availableUsers = ref<UserCardInfo[]>([])
/** 全部 userdata 账号。创建备份包时从这里面选——没备份过的账号也能现场打包。 */
const allUsers = ref<UserCardInfo[]>([])
const sharedAccountIDs = ref<string[]>([])

// Packages
const packages = ref<LANPackageInfo[]>([])
const sharedZipPaths = ref<string[]>([])

// Package creation / portable export modal state
const showCreateModal = ref(false)
const packageModalMode = ref<'lan' | 'portable'>('lan')
const createTargetAccount = ref('')
const createPkgName = ref('')
const createIncludeCfg = ref(true)
const createIncludeUserdata = ref(true)
const creatingPackage = ref(false)
const exportingPortable = ref(false)
const importingPortable = ref(false)

// Saved downloaded/imported remote backups (local repository cleanup list)
const savedRemoteBackups = ref<UserCardInfo[]>([])
const refreshingSavedRemotes = ref(false)

// ===== Discovery & Client State =====
const discoveredDevices = ref<DiscoveredDevice[]>([])
const refreshingDevices = ref(false)
const manualIPInput = ref('')
const manualPortInput = ref(8765)
const manualAddError = ref('')

// Remote connection
const selectedDevice = ref<DiscoveredDevice | null>(null)
const remotePinInput = ref('')
const connectingRemote = ref(false)
const connectError = ref('')
const remoteBackups = ref<RemoteBackupItem[]>([])

// Download state
const downloadingBackupID = ref<string | null>(null)
const downloadResult = ref<DownloadedBackupResult | null>(null)
const downloadError = ref('')

let devicePollTimer: number | null = null
let unsubscribeBackupUpdated: (() => void) | null = null

const isPackageModalBusy = computed(() => creatingPackage.value || exportingPortable.value)

const openPackageModal = (mode: 'lan' | 'portable') => {
  packageModalMode.value = mode
  if (allUsers.value.length > 0 && !createTargetAccount.value) {
    createTargetAccount.value = allUsers.value[0].account_id
  }
  if (mode === 'portable' && allUsers.value.length === 0) {
    createIncludeUserdata.value = false
    createIncludeCfg.value = true
  }
  showCreateModal.value = true
}

const closePackageModal = () => {
  if (isPackageModalBusy.value) return
  showCreateModal.value = false
}

const refreshSavedRemoteBackups = async () => {
  refreshingSavedRemotes.value = true
  try {
    const list = await getRemoteBackups()
    savedRemoteBackups.value = list || []
  } catch (err) {
    console.warn('Failed to load remote backups:', err)
  } finally {
    refreshingSavedRemotes.value = false
  }
}

// ===== Server Methods =====
const refreshStatus = async () => {
  try {
    const s = await getLANServerStatus()
    status.value = s
    emit('lan-status-change', !!s.running)
    portInput.value = s.port || 8765
    nameInput.value = s.share_name || ''
    rateLimitInput.value = s.rate_limit || 0
    bindAddressInput.value = s.bind_address || ''
    sharedAccountIDs.value = [...s.shared_local_ids]
    sharedZipPaths.value = [...s.shared_zip_paths]
  } catch (err) {
    console.warn('Failed to get LAN server status:', err)
  }
}

const handleToggleServer = async () => {
  try {
    loading.value = true
    if (status.value.running) {
      await stopLANServer()
      mirrorLog('局域网共享服务已停止')
    } else {
      await startLANServer(Number(portInput.value), nameInput.value)
      mirrorLog(`局域网共享服务已启动: Port ${portInput.value}`)
    }
    await refreshStatus()
  } catch (err: any) {
    mirrorLog(`操作局域网共享服务失败: ${err?.message || err}`)
  } finally {
    loading.value = false
  }
}

const handleTogglePin = async () => {
  try {
    const nextState = !status.value.pin_enabled
    await toggleLANPin(nextState)
    status.value.pin_enabled = nextState
    mirrorLog(nextState ? `已启用局域网 PIN 码保护: ${status.value.pin}` : '已停用局域网 PIN 码保护')
  } catch (err: any) {
    mirrorLog(`切换 PIN 状态失败: ${err?.message || err}`)
  }
}

const handleRegeneratePin = async () => {
  try {
    const newPin = await regenerateLANPin()
    status.value.pin = newPin
    mirrorLog(`已生成全新 6 位 PIN 码: ${newPin}`)
  } catch (err: any) {
    mirrorLog(`生成 PIN 码失败: ${err?.message || err}`)
  }
}

const handleToggleAccountShare = async (accountId: string) => {
  const index = sharedAccountIDs.value.indexOf(accountId)
  if (index >= 0) {
    sharedAccountIDs.value.splice(index, 1)
  } else {
    sharedAccountIDs.value.push(accountId)
  }

  try {
    await setLANSharedBackups(sharedAccountIDs.value, sharedZipPaths.value)
    mirrorLog(`已更新本地备份共享列表 (${sharedAccountIDs.value.length} 个账号)`)
    await refreshStatus()
  } catch (err: any) {
    mirrorLog(`保存共享配置失败: ${err?.message || err}`)
  }
}

const handleToggleZipShare = async (zipPath: string) => {
  const index = sharedZipPaths.value.indexOf(zipPath)
  if (index >= 0) {
    sharedZipPaths.value.splice(index, 1)
  } else {
    sharedZipPaths.value.push(zipPath)
  }

  try {
    await setLANSharedBackups(sharedAccountIDs.value, sharedZipPaths.value)
    mirrorLog(`已更新 ZIP 备份包共享列表 (${sharedZipPaths.value.length} 个文件)`)
    await refreshStatus()
  } catch (err: any) {
    mirrorLog(`保存共享配置失败: ${err?.message || err}`)
  }
}

const handleCreatePackage = async () => {
  if (!createIncludeUserdata.value && !createIncludeCfg.value) return
  if (createIncludeUserdata.value && !createTargetAccount.value) return
  try {
    creatingPackage.value = true
    const targetUser = allUsers.value.find((u) => u.account_id === createTargetAccount.value)
    const defaultName = targetUser ? `${targetUser.username}_Backup` : `User_${createTargetAccount.value}`
    const pkgName = createPkgName.value.trim() || defaultName

    await createLANPackage(
      createTargetAccount.value,
      pkgName,
      createIncludeCfg.value,
      createIncludeUserdata.value
    )

    mirrorLog(`成功创建并共享 LAN 备份包: ${pkgName}`)
    showMessage(`已创建并共享备份包: ${pkgName}`)
    showCreateModal.value = false
    createPkgName.value = ''

    packages.value = await getLANPackages()
    await refreshStatus()
  } catch (err: any) {
    const msg = `创建备份包失败: ${err?.message || err}`
    showMessage(msg, true)
    mirrorLog(msg)
  } finally {
    creatingPackage.value = false
  }
}

const handleExportPortable = async () => {
  if (!createIncludeUserdata.value && !createIncludeCfg.value) return
  if (createIncludeUserdata.value && !createTargetAccount.value) return
  try {
    exportingPortable.value = true
    const targetUser = allUsers.value.find((u) => u.account_id === createTargetAccount.value)
    const defaultName = targetUser
      ? `${targetUser.username}_Backup`
      : createTargetAccount.value
        ? `User_${createTargetAccount.value}`
        : 'CS2_CFG_Backup'
    const pkgName = createPkgName.value.trim() || defaultName

    const savedPath = await exportPortablePackage(
      createTargetAccount.value,
      pkgName,
      createIncludeCfg.value,
      createIncludeUserdata.value
    )

    if (!savedPath || !savedPath.trim()) {
      return
    }

    showCreateModal.value = false
    createPkgName.value = ''
    showMessage(`便携包已导出至: ${savedPath}`)
    mirrorLog(`离线便携包已导出: ${savedPath}`)
  } catch (err: any) {
    const msg = `导出便携包失败: ${err?.message || err}`
    showMessage(msg, true)
    mirrorLog(msg)
  } finally {
    exportingPortable.value = false
  }
}

const handleSubmitPackageModal = async () => {
  if (packageModalMode.value === 'portable') {
    await handleExportPortable()
  } else {
    await handleCreatePackage()
  }
}

const handleImportPortable = async () => {
  if (importingPortable.value) return
  try {
    importingPortable.value = true
    const res = await importPortablePackage()
    if (!res) {
      return
    }
    showMessage(`已导入便携包 [${res.account_id}]（共 ${res.total_files} 个文件，${formatSize(res.total_bytes)}）`)
    mirrorLog(`便携包导入成功: 存档号 [${res.account_id}], 包含 ${res.total_files} 个文件`)
    await refreshSavedRemoteBackups()
  } catch (err: any) {
    const msg = `导入便携包失败: ${err?.message || err}`
    showMessage(msg, true)
    mirrorLog(msg)
  } finally {
    importingPortable.value = false
  }
}

const requestRemoveManualDevice = (dev: DiscoveredDevice) => {
  if (!dev.is_manual) return
  showConfirm({
    title: '移除手动设备',
    message: `确定要移除手动添加的设备「${dev.name || dev.ip}」吗？`,
    detail: `地址: ${dev.ip}:${dev.port}`,
    icon: 'danger',
    confirmText: '确认移除',
    cancelText: '取消',
    isDanger: true,
    onConfirm: async () => {
      try {
        await removeManualDevice(dev.ip, dev.port)
        if (selectedDevice.value?.ip === dev.ip && selectedDevice.value?.port === dev.port) {
          selectedDevice.value = null
          remoteBackups.value = []
          connectError.value = ''
          downloadError.value = ''
          downloadResult.value = null
        }
        await refreshDevices()
        showMessage(`已移除手动设备 ${dev.ip}:${dev.port}`)
        mirrorLog(`已移除手动局域网设备: ${dev.ip}:${dev.port}`)
      } catch (err: any) {
        const msg = `移除手动设备失败: ${err?.message || err}`
        showMessage(msg, true)
        mirrorLog(msg)
      }
    },
  })
}

const requestDeleteLANPackage = (pkg: LANPackageInfo) => {
  showConfirm({
    title: '删除 ZIP 备份包',
    message: `确定要永久删除备份包「${pkg.filename}」吗？`,
    detail: `${pkg.path} (${formatSize(pkg.size)})，删除后将同时移出局域网共享列表。`,
    icon: 'danger',
    confirmText: '确认删除',
    cancelText: '取消',
    isDanger: true,
    onConfirm: async () => {
      try {
        await deleteLANPackage(pkg.path)
        packages.value = await getLANPackages()
        await refreshStatus()
        showMessage(`已删除备份包: ${pkg.filename}`)
        mirrorLog(`已删除局域网 ZIP 备份包: ${pkg.filename}`)
      } catch (err: any) {
        const msg = `删除备份包失败: ${err?.message || err}`
        showMessage(msg, true)
        mirrorLog(msg)
      }
    },
  })
}

const requestDeleteRemoteBackup = (remote: UserCardInfo) => {
  showConfirm({
    title: '删除远程备份',
    message: `确定要删除远程备份「${remote.username || remote.account_id}」吗？`,
    detail: `存档编号: ${remote.account_id}（删除后无法恢复）`,
    icon: 'danger',
    confirmText: '确认删除',
    cancelText: '取消',
    isDanger: true,
    onConfirm: async () => {
      try {
        await deleteRemoteBackup(remote.account_id)
        await refreshSavedRemoteBackups()
        showMessage(`已删除远程备份: ${remote.account_id}`)
        mirrorLog(`已删除远程备份: ${remote.account_id}`)
      } catch (err: any) {
        const msg = `删除远程备份失败: ${err?.message || err}`
        showMessage(msg, true)
        mirrorLog(msg)
      }
    },
  })
}

// ===== Discovery & Client Methods =====
const refreshDevices = async () => {
  refreshingDevices.value = true
  try {
    const list = await getDiscoveredDevices()
    discoveredDevices.value = list
    // If selected device is not in list, keep it if manual
    if (selectedDevice.value) {
      const match = list.find(
        (d) => d.ip === selectedDevice.value?.ip && d.port === selectedDevice.value?.port
      )
      if (match) {
        selectedDevice.value = match
      }
    } else if (list.length > 0) {
      selectedDevice.value = list[0]
    }
  } catch (err) {
    console.warn('Failed to refresh discovered devices:', err)
  } finally {
    refreshingDevices.value = false
  }
}

const handleAddManualDevice = async () => {
  manualAddError.value = ''
  const ip = manualIPInput.value.trim()
  const port = Number(manualPortInput.value) || 8765

  if (!ip) {
    manualAddError.value = '请输入有效的 IP 地址'
    return
  }

  try {
    await addManualDevice(ip, port)
    mirrorLog(`已手动添加局域网设备: ${ip}:${port}`)
    manualIPInput.value = ''
    await refreshDevices()
    // Select newly added device
    const target = discoveredDevices.value.find((d) => d.ip === ip && d.port === port)
    if (target) {
      selectedDevice.value = target
    }
  } catch (err: any) {
    manualAddError.value = `添加失败: ${err?.message || err}`
  }
}

const handleSelectDevice = (dev: DiscoveredDevice) => {
  const isDifferent =
    !selectedDevice.value ||
    selectedDevice.value.ip !== dev.ip ||
    selectedDevice.value.port !== dev.port
  selectedDevice.value = dev
  if (isDifferent) {
    remoteBackups.value = []
  }
  connectError.value = ''
  downloadError.value = ''
  downloadResult.value = null
}

const handleConnectRemote = async () => {
  if (!selectedDevice.value) return
  connectingRemote.value = true
  connectError.value = ''
  downloadError.value = ''
  downloadResult.value = null

  const dev = selectedDevice.value
  try {
    const backups = await connectRemoteDevice(dev.ip, dev.port, remotePinInput.value.trim())
    remoteBackups.value = backups
    mirrorLog(`成功连接到 [${dev.name || dev.ip}]，获取到 ${backups.length} 个可用备份`)
  } catch (err: any) {
    connectError.value = err?.message || '连接失败，请确认该设备在线且 PIN 码正确'
    mirrorLog(`连接远程设备失败 [${dev.ip}:${dev.port}]: ${connectError.value}`)
  } finally {
    connectingRemote.value = false
  }
}

const handleDownloadBackup = async (item: RemoteBackupItem) => {
  if (!selectedDevice.value) return
  downloadingBackupID.value = item.id
  downloadError.value = ''
  downloadResult.value = null

  const dev = selectedDevice.value
  try {
    mirrorLog(`正在从 [${dev.name || dev.ip}] 下载备份: ${item.backup_name}...`)
    const res = await downloadRemoteBackup(dev.ip, dev.port, remotePinInput.value.trim(), item.id)
    downloadResult.value = res
    mirrorLog(`远程备份导入成功: 存档号 [${res.account_id}], 包含 ${res.total_files} 个文件`)
    await refreshSavedRemoteBackups()
  } catch (err: any) {
    downloadError.value = err?.message || '下载并解压备份失败'
    mirrorLog(`下载远程备份异常: ${downloadError.value}`)
  } finally {
    downloadingBackupID.value = null
  }
}

const loadData = async () => {
  loading.value = true
  try {
    await refreshStatus()

    // Start background discovery and load devices
    await startDiscovery()
    await refreshDevices()

    // Poll devices every 4 seconds
    devicePollTimer = window.setInterval(refreshDevices, 4000)

    // 只列「已备份」的账号——这一栏叫「本地已备份账号共享」，
    // 列出所有 userdata 账号会让用户勾了之后才发现下不到东西。
    const [users, backedUp] = await Promise.all([getUsers(), getBackedUpAccounts()])
    allUsers.value = users || []
    const backedSet = new Set(backedUp || [])
    // 共享列表只要「已备份」的；创建备份包用全部账号（没备份过也能现场打包）。
    availableUsers.value = allUsers.value.filter((u) => backedSet.has(u.account_id))
    if (allUsers.value.length > 0 && !createTargetAccount.value) {
      createTargetAccount.value = allUsers.value[0].account_id
    }

    // Load packages & saved remote backups
    const [pkgs] = await Promise.all([getLANPackages(), refreshSavedRemoteBackups()])
    packages.value = pkgs
  } catch (err) {
    console.warn('Error loading LAN sharing data:', err)
  } finally {
    loading.value = false
  }
}

onMounted(() => {
  unsubscribeBackupUpdated = onWailsEvent('backup:updated', () => {
    void refreshSavedRemoteBackups()
  })
  loadData()
})

useHibernationGuard(
  computed(
    () =>
      downloadingBackupID.value !== null ||
      creatingPackage.value ||
      exportingPortable.value ||
      importingPortable.value
  )
)

onUnmounted(() => {
  if (devicePollTimer) {
    clearInterval(devicePollTimer)
  }
  unsubscribeBackupUpdated?.()
  void stopDiscovery()
})
</script>

<template>
  <div class="lan-sharing-view">
    <LanToastContainer
      :success-msg="successMsg"
      :error-msg="errorMsg"
      @clear-success="successMsg = ''"
      @clear-error="errorMsg = ''"
    />

    <LanHeaderBanner
      v-model:active-tab="activeTab"
      :server-running="status.running"
      :loading="loading"
      :exporting-portable="exportingPortable"
      :importing-portable="importingPortable"
      :discovered-count="discoveredDevices.length"
      @export-portable="openPackageModal('portable')"
      @import-portable="handleImportPortable"
      @toggle-server="handleToggleServer"
    />

    <!-- TAB 1: 局域网设备 -->
    <div v-if="activeTab === 'discovery'" class="discovery-section">
      <LanDeviceDiscoveryPanel
        v-model:manual-ip="manualIPInput"
        v-model:manual-port="manualPortInput"
        :discovered-devices="discoveredDevices"
        :selected-device="selectedDevice"
        :refreshing-devices="refreshingDevices"
        :manual-add-error="manualAddError"
        @refresh="refreshDevices"
        @select-device="handleSelectDevice"
        @remove-manual-device="requestRemoveManualDevice"
        @add-manual-device="handleAddManualDevice"
      />

      <LanRemoteFetchCard
        v-model:remote-pin="remotePinInput"
        :selected-device="selectedDevice"
        :connecting-remote="connectingRemote"
        :connect-error="connectError"
        :download-result="downloadResult"
        :download-error="downloadError"
        :remote-backups="remoteBackups"
        :downloading-backup-id="downloadingBackupID"
        @connect="handleConnectRemote"
        @download="handleDownloadBackup"
      />

      <LanSavedRemoteBackupsCard
        :saved-remote-backups="savedRemoteBackups"
        :refreshing="refreshingSavedRemotes"
        @refresh="refreshSavedRemoteBackups"
        @delete-remote-backup="requestDeleteRemoteBackup"
      />
    </div>

    <!-- TAB 2: 本机共享服务 -->
    <div v-else class="server-section">
      <LanServerControlPanel
        v-model:port="portInput"
        v-model:share-name="nameInput"
        v-model:rate-limit="rateLimitInput"
        v-model:bind-address="bindAddressInput"
        :status="status"
        :available-addresses="availableAddresses"
        :rate-options="RATE_OPTIONS"
        @rate-limit-change="handleRateLimitChange"
        @bind-address-change="handleBindAddressChange"
        @toggle-pin="handleTogglePin"
        @regenerate-pin="handleRegeneratePin"
      />

      <LanSharedContentPanel
        :available-users="availableUsers"
        :shared-account-ids="sharedAccountIDs"
        :packages="packages"
        :shared-zip-paths="sharedZipPaths"
        @toggle-account-share="handleToggleAccountShare"
        @toggle-zip-share="handleToggleZipShare"
        @open-create-package="openPackageModal('lan')"
        @delete-package="requestDeleteLANPackage"
      />
    </div>

    <!-- Create LAN Package / Export Portable Package Modal -->
    <LanPackageModal
      v-model:target-account="createTargetAccount"
      v-model:pkg-name="createPkgName"
      v-model:include-userdata="createIncludeUserdata"
      v-model:include-cfg="createIncludeCfg"
      :visible="showCreateModal"
      :mode="packageModalMode"
      :all-users="allUsers"
      :creating-package="creatingPackage"
      :exporting-portable="exportingPortable"
      @close="closePackageModal"
      @submit="handleSubmitPackageModal"
    />

    <!-- WinUI 3 Confirm Modal -->
    <ConfirmModal
      :visible="confirmState.visible"
      :title="confirmState.title"
      :message="confirmState.message"
      :detail="confirmState.detail"
      :icon="confirmState.icon"
      :confirm-text="confirmState.confirmText"
      :cancel-text="confirmState.cancelText"
      :is-danger="confirmState.isDanger"
      :show-cancel="confirmState.showCancel"
      :prompt="confirmState.prompt"
      :prompt-placeholder="confirmState.promptPlaceholder"
      :prompt-default="confirmState.promptDefault"
      @confirm="onConfirmModalConfirm"
      @cancel="onConfirmModalCancel"
    />
  </div>
</template>

<style scoped>
.lan-sharing-view {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-height: 0;
  height: 100%;
  overflow-y: auto;
  padding-bottom: 12px;
}

.discovery-section,
.server-section {
  display: flex;
  flex-direction: column;
  gap: 20px;
}
</style>
