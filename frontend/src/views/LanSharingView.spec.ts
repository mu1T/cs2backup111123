import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'

const h = vi.hoisted(() => ({
  getBackedUpAccounts: vi.fn(),
  getLANServerStatus: vi.fn(),
  startLANServer: vi.fn(),
  stopLANServer: vi.fn(),
  toggleLANPin: vi.fn(),
  regenerateLANPin: vi.fn(),
  setLANSharedBackups: vi.fn(),
  createLANPackage: vi.fn(),
  getLANPackages: vi.fn(),
  deleteLANPackage: vi.fn(),
  exportPortablePackage: vi.fn(),
  importPortablePackage: vi.fn(),
  getRemoteBackups: vi.fn(),
  deleteRemoteBackup: vi.fn(),
  getUsers: vi.fn(),
  startDiscovery: vi.fn(),
  stopDiscovery: vi.fn(),
  getDiscoveredDevices: vi.fn(),
  addManualDevice: vi.fn(),
  removeManualDevice: vi.fn(),
  connectRemoteDevice: vi.fn(),
  downloadRemoteBackup: vi.fn(),
  setLANRateLimit: vi.fn(),
  setLANBindAddress: vi.fn(),
  onWailsEvent: vi.fn(),
}))

vi.mock('../utils/wails', () => h)

import LanSharingView from './LanSharingView.vue'

describe('LanSharingView 生命周期、设备切换、便携包与清理管理', () => {
  let activeWrappers: VueWrapper[] = []
  let eventHandlers: Record<string, (...args: any[]) => void> = {}
  let unsubMocks: Record<string, ReturnType<typeof vi.fn>> = {}

  const mountView = async () => {
    const wrapper = mount(LanSharingView, { attachTo: document.body })
    activeWrappers.push(wrapper)
    await flushPromises()
    return wrapper
  }

  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockReset())
    eventHandlers = {}
    unsubMocks = {}
    h.onWailsEvent.mockImplementation((eventName: string, cb: (...args: any[]) => void) => {
      eventHandlers[eventName] = cb
      const unsub = vi.fn()
      unsubMocks[eventName] = unsub
      return unsub
    })
    h.getLANServerStatus.mockResolvedValue({
      running: false,
      url: '',
      all_urls: [],
      port: 8765,
      share_name: 'MyPC',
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
    h.startDiscovery.mockResolvedValue(undefined)
    h.stopDiscovery.mockResolvedValue(undefined)
    h.getDiscoveredDevices.mockResolvedValue([
      { ip: '192.168.1.10', port: 8765, name: 'DeviceA', version: '2.2.0', last_seen: new Date().toISOString(), is_manual: false },
      { ip: '192.168.1.20', port: 8765, name: 'DeviceB', version: '2.2.0', last_seen: new Date().toISOString(), is_manual: false },
    ])
    h.getUsers.mockResolvedValue([
      { account_id: '12345', username: 'PlayerA', steam64: '76561198000012345', is_recent: true, avatar_url: '', notes: '' },
    ])
    h.getBackedUpAccounts.mockResolvedValue(['12345'])
    h.getLANPackages.mockResolvedValue([])
    h.getRemoteBackups.mockResolvedValue([])
    h.deleteLANPackage.mockResolvedValue(undefined)
    h.deleteRemoteBackup.mockResolvedValue(undefined)
    h.removeManualDevice.mockResolvedValue(undefined)
    h.exportPortablePackage.mockResolvedValue('')
    h.importPortablePackage.mockResolvedValue(null)
    h.connectRemoteDevice.mockResolvedValue([
      {
        id: 'backup-from-A',
        filename: 'a.zip',
        size: 1024,
        backup_name: 'A的备份',
        created_at: new Date().toISOString(),
        contains_cfg: false,
        contains_userdata: true,
        is_local: true,
      },
    ])
  })

  afterEach(() => {
    activeWrappers.forEach((w) => w.unmount())
    activeWrappers = []
  })

  it('卸载时停止 UDP 发现广播，不向后台泄漏', async () => {
    const wrapper = await mountView()
    expect(h.startDiscovery).toHaveBeenCalledTimes(1)

    wrapper.unmount()
    activeWrappers = []
    expect(h.stopDiscovery).toHaveBeenCalledTimes(1)
  })

  it('切换选中的远程设备时清空旧设备的备份列表，避免拿 A 的 ID 去向 B 发起下载', async () => {
    const wrapper = await mountView()

    const deviceCards = wrapper.findAll('.device-item')
    expect(deviceCards).toHaveLength(2)

    // Select Device A and connect
    await deviceCards[0].trigger('click')
    await flushPromises()
    const connectBtn = wrapper.find('.connection-bar .btn-primary')
    await connectBtn.trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('A的备份')

    // Switch to Device B -> stale backup from Device A MUST disappear
    await deviceCards[1].trigger('click')
    await flushPromises()
    expect(wrapper.text()).not.toContain('A的备份')
  })

  it('生成局域网备份包时取消勾选全部内容应禁用「生成并共享」按钮', async () => {
    const wrapper = await mountView()

    // Switch to server tab
    const tabBtns = wrapper.findAll('.tab-btn')
    await tabBtns[1].trigger('click')
    await flushPromises()

    // Open create package modal
    const openCreateBtn = wrapper.findAll('button').find((b) => b.text().includes('创建新备份包'))
    expect(openCreateBtn).toBeTruthy()
    await openCreateBtn!.trigger('click')
    await flushPromises()

    // Uncheck both Userdata and Global CFG checkboxes
    const checkboxes = wrapper.findAll('.checkbox-group input[type="checkbox"]')
    expect(checkboxes).toHaveLength(2)
    await checkboxes[0].setValue(false)
    await checkboxes[1].setValue(false)
    await flushPromises()

    const submitBtn = wrapper.find('.modal-footer .btn-primary')
    expect(submitBtn.attributes('disabled')).toBeDefined()
  })

  // ===== #10-UI: Offline Portable Package Export & Import =====

  it('导出便携包成功时调用 exportPortablePackage 并展示保存路径提示', async () => {
    h.exportPortablePackage.mockResolvedValue('D:\\Exports\\CS2Backup_PlayerA.zip')
    const wrapper = await mountView()

    const exportBtn = wrapper.findAll('button').find((b) => b.text().includes('导出便携包'))
    expect(exportBtn).toBeTruthy()
    await exportBtn!.trigger('click')
    await flushPromises()

    // Modal opens in portable export mode; submit with selected account & checkboxes
    const submitBtn = wrapper.find('.modal-footer .btn-primary')
    expect(submitBtn.exists()).toBe(true)
    await submitBtn.trigger('click')
    await flushPromises()

    expect(h.exportPortablePackage).toHaveBeenCalledWith('12345', 'PlayerA_Backup', true, true)
    expect(wrapper.find('.success-toast').exists()).toBe(true)
    expect(wrapper.find('.success-toast').text()).toContain('D:\\Exports\\CS2Backup_PlayerA.zip')
    expect(wrapper.find('.error-toast').exists()).toBe(false)
  })

  it('导出便携包取消保存对话框（返回空串）时静默取消且不弹错误或成功提示', async () => {
    h.exportPortablePackage.mockResolvedValue('')
    const wrapper = await mountView()

    const exportBtn = wrapper.findAll('button').find((b) => b.text().includes('导出便携包'))
    expect(exportBtn).toBeTruthy()
    await exportBtn!.trigger('click')
    await flushPromises()

    const submitBtn = wrapper.find('.modal-footer .btn-primary')
    await submitBtn.trigger('click')
    await flushPromises()

    expect(h.exportPortablePackage).toHaveBeenCalledTimes(1)
    expect(wrapper.find('.error-toast').exists()).toBe(false)
    expect(wrapper.find('.success-toast').exists()).toBe(false)
  })

  it('导入便携包成功时调用 importPortablePackage、展示摘要提示并刷新已导入远程备份列表', async () => {
    const importedResult = {
      account_id: 'remote_20261227_010000',
      dest_dir: 'backup/userdata_backup/remote_20261227_010000',
      total_files: 7,
      total_bytes: 24576,
      source_name: '本地导入',
      download_time: '2026-12-27 01:00:00',
    }
    h.importPortablePackage.mockResolvedValue(importedResult)
    h.getRemoteBackups
      .mockResolvedValueOnce([])
      .mockResolvedValueOnce([
        {
          account_id: 'remote_20261227_010000',
          steam64: '',
          username: 'PlayerA (本地导入)',
          is_recent: false,
          avatar_url: '',
          notes: '来源设备: 本地导入 (下载时间: 2026-12-27 01:00:00)',
        },
      ])

    const wrapper = await mountView()
    expect(h.getRemoteBackups).toHaveBeenCalledTimes(1)

    const importBtn = wrapper.findAll('button').find((b) => b.text().includes('导入便携包'))
    expect(importBtn).toBeTruthy()
    await importBtn!.trigger('click')
    await flushPromises()

    expect(h.importPortablePackage).toHaveBeenCalledTimes(1)
    expect(h.getRemoteBackups).toHaveBeenCalledTimes(2)
    expect(wrapper.find('.success-toast').exists()).toBe(true)
    expect(wrapper.find('.success-toast').text()).toContain('remote_20261227_010000')
    expect(wrapper.find('.error-toast').exists()).toBe(false)
    expect(wrapper.text()).toContain('PlayerA (本地导入)')
  })

  it('导入便携包取消文件选择器（返回 null）时静默取消且不弹错误或成功提示', async () => {
    h.importPortablePackage.mockResolvedValue(null)
    const wrapper = await mountView()

    const importBtn = wrapper.findAll('button').find((b) => b.text().includes('导入便携包'))
    expect(importBtn).toBeTruthy()
    await importBtn!.trigger('click')
    await flushPromises()

    expect(h.importPortablePackage).toHaveBeenCalledTimes(1)
    expect(h.getRemoteBackups).toHaveBeenCalledTimes(1)
    expect(wrapper.find('.error-toast').exists()).toBe(false)
    expect(wrapper.find('.success-toast').exists()).toBe(false)
  })

  // ===== #12-UI: Cleanup UI =====

  it('仅手动添加的设备显示删除按钮，确认后调用 removeManualDevice 并刷新设备列表', async () => {
    h.getDiscoveredDevices
      .mockResolvedValueOnce([
        { ip: '192.168.1.10', port: 8765, name: 'AutoPeer', version: '2.2.0', last_seen: new Date().toISOString(), is_manual: false },
        { ip: '192.168.1.99', port: 9000, name: 'ManualPeer', version: 'manual', last_seen: new Date().toISOString(), is_manual: true },
      ])
      .mockResolvedValueOnce([
        { ip: '192.168.1.10', port: 8765, name: 'AutoPeer', version: '2.2.0', last_seen: new Date().toISOString(), is_manual: false },
      ])

    const wrapper = await mountView()
    const deviceCards = wrapper.findAll('.device-item')
    expect(deviceCards).toHaveLength(2)

    // Auto-discovered device MUST NOT have a delete button
    expect(deviceCards[0].find('[data-testid="delete-manual-device"]').exists()).toBe(false)
    // Manual device MUST have a delete button
    const deleteBtn = deviceCards[1].find('[data-testid="delete-manual-device"]')
    expect(deleteBtn.exists()).toBe(true)

    // Click delete -> opens ConfirmModal with danger styling; test cancel first
    await deleteBtn.trigger('click')
    await flushPromises()
    const cancelBtn = document.body.querySelector('.confirm-modal-box .btn-cancel') as HTMLButtonElement | null
    expect(cancelBtn).toBeTruthy()
    cancelBtn!.click()
    await flushPromises()
    expect(h.removeManualDevice).not.toHaveBeenCalled()

    // Click delete again and confirm
    await deleteBtn.trigger('click')
    await flushPromises()
    const confirmDangerBtn = document.body.querySelector('.confirm-modal-box .btn-danger') as HTMLButtonElement | null
    expect(confirmDangerBtn).toBeTruthy()
    confirmDangerBtn!.click()
    await flushPromises()

    expect(h.removeManualDevice).toHaveBeenCalledWith('192.168.1.99', 9000)
    expect(h.getDiscoveredDevices).toHaveBeenCalledTimes(2)
    expect(wrapper.findAll('.device-item')).toHaveLength(1)
  })

  it('ZIP 备份包列表支持删除并经确认后调用 deleteLANPackage，同时刷新包列表与服务状态', async () => {
    const pkgPath = 'D:\\backup\\lan_packages\\CS2Backup_Test.zip'
    h.getLANPackages
      .mockResolvedValueOnce([{ filename: 'CS2Backup_Test.zip', path: pkgPath, size: 4096 }])
      .mockResolvedValueOnce([])

    const wrapper = await mountView()

    // Switch to server tab
    const tabBtns = wrapper.findAll('.tab-btn')
    await tabBtns[1].trigger('click')
    await flushPromises()

    const deleteBtn = wrapper.find('[data-testid="delete-lan-package"]')
    expect(deleteBtn.exists()).toBe(true)

    await deleteBtn.trigger('click')
    await flushPromises()
    // Must not toggle ZIP sharing when clicking delete
    expect(h.setLANSharedBackups).not.toHaveBeenCalled()

    const confirmDangerBtn = document.body.querySelector('.confirm-modal-box .btn-danger') as HTMLButtonElement | null
    expect(confirmDangerBtn).toBeTruthy()
    confirmDangerBtn!.click()
    await flushPromises()

    expect(h.deleteLANPackage).toHaveBeenCalledWith(pkgPath)
    expect(h.getLANPackages).toHaveBeenCalledTimes(2)
    expect(h.getLANServerStatus).toHaveBeenCalledTimes(2)
  })

  it('展示已下载/导入的远程备份列表（含来源、时间与类型），确认删除调用 deleteRemoteBackup 并刷新列表', async () => {
    h.getRemoteBackups
      .mockResolvedValueOnce([
        {
          account_id: 'remote_20261226_120000',
          steam64: '',
          username: '来自其它设备的备份 (TeammatePC)',
          is_recent: false,
          avatar_url: '',
          notes: '来源设备: TeammatePC (下载时间: 2026-12-26 12:00:00)',
        },
        {
          account_id: 'remote_20261227_090000',
          steam64: '',
          username: 'PlayerA (本地导入)',
          is_recent: false,
          avatar_url: '',
          notes: '来源设备: 本地导入 (下载时间: 2026-12-27 09:00:00)',
        },
      ])
      .mockResolvedValueOnce([
        {
          account_id: 'remote_20261227_090000',
          steam64: '',
          username: 'PlayerA (本地导入)',
          is_recent: false,
          avatar_url: '',
          notes: '来源设备: 本地导入 (下载时间: 2026-12-27 09:00:00)',
        },
      ])

    const wrapper = await mountView()
    const savedItems = wrapper.findAll('[data-testid="saved-remote-backup-item"]')
    expect(savedItems).toHaveLength(2)
    expect(savedItems[0].text()).toContain('TeammatePC')
    expect(savedItems[0].text()).toContain('2026-12-26 12:00:00')
    expect(savedItems[0].text()).toContain('局域网下载')
    expect(savedItems[1].text()).toContain('便携包导入')

    const deleteBtn = savedItems[0].find('[data-testid="delete-remote-backup"]')
    expect(deleteBtn.exists()).toBe(true)
    await deleteBtn.trigger('click')
    await flushPromises()

    const confirmDangerBtn = document.body.querySelector('.confirm-modal-box .btn-danger') as HTMLButtonElement | null
    expect(confirmDangerBtn).toBeTruthy()
    confirmDangerBtn!.click()
    await flushPromises()

    expect(h.deleteRemoteBackup).toHaveBeenCalledWith('remote_20261226_120000')
    expect(h.getRemoteBackups).toHaveBeenCalledTimes(2)
    expect(wrapper.findAll('[data-testid="saved-remote-backup-item"]')).toHaveLength(1)
  })

  it('订阅 backup:updated 事件并在收到事件时刷新已保存的远程备份列表，卸载时取消订阅', async () => {
    const wrapper = await mountView()
    expect(h.onWailsEvent).toHaveBeenCalledWith('backup:updated', expect.any(Function))
    expect(h.getRemoteBackups).toHaveBeenCalledTimes(1)

    eventHandlers['backup:updated']?.('remote_20261227_100000')
    await flushPromises()
    expect(h.getRemoteBackups).toHaveBeenCalledTimes(2)

    wrapper.unmount()
    activeWrappers = []
    expect(unsubMocks['backup:updated']).toHaveBeenCalledTimes(1)
  })

  it('带碰撞后缀的 remote_YYYYMMDD_HHMMSS_2 存档在无备注下载时间时仍能正确回退解析时间', async () => {
    h.getRemoteBackups.mockResolvedValueOnce([
      {
        account_id: 'remote_20261227_091530_2',
        steam64: '',
        username: 'PlayerB (本地导入 · PlayerB_Backup)',
        is_recent: false,
        avatar_url: '',
        notes: '',
      },
    ])

    const wrapper = await mountView()
    const item = wrapper.find('[data-testid="saved-remote-backup-item"]')
    expect(item.exists()).toBe(true)
    expect(item.text()).toContain('2026-12-27 09:15:30')
    expect(item.text()).toContain('便携包导入')
  })
})
