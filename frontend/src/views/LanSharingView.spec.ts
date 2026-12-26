import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'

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
  getUsers: vi.fn(),
  startDiscovery: vi.fn(),
  stopDiscovery: vi.fn(),
  getDiscoveredDevices: vi.fn(),
  addManualDevice: vi.fn(),
  connectRemoteDevice: vi.fn(),
  downloadRemoteBackup: vi.fn(),
  setLANRateLimit: vi.fn(),
  setLANBindAddress: vi.fn(),
}))

vi.mock('../utils/wails', () => h)

import LanSharingView from './LanSharingView.vue'

describe('LanSharingView 生命周期、设备切换与空包保护', () => {
  beforeEach(() => {
    Object.values(h).forEach((fn) => fn.mockReset())
    h.getLANServerStatus.mockResolvedValue({
      running: false,
      url: '',
      all_urls: [],
      port: 8765,
      share_name: 'MyPC',
      pin: '123456',
      pin_enabled: false,
      shared_count: 0,
      shared_local_ids: [],
      shared_zip_paths: [],
      rate_limit: 0,
      bind_address: '',
      available_nics: [],
    })
    h.startDiscovery.mockResolvedValue(undefined)
    h.stopDiscovery.mockResolvedValue(undefined)
    h.getDiscoveredDevices.mockResolvedValue([
      { ip: '192.168.1.10', port: 8765, name: 'DeviceA', version: '2.2.0', last_seen: new Date().toISOString() },
      { ip: '192.168.1.20', port: 8765, name: 'DeviceB', version: '2.2.0', last_seen: new Date().toISOString() },
    ])
    h.getUsers.mockResolvedValue([
      { account_id: '12345', username: 'PlayerA', steam64: '76561198000012345' },
    ])
    h.getBackedUpAccounts.mockResolvedValue(['12345'])
    h.getLANPackages.mockResolvedValue([])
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

  it('卸载时停止 UDP 发现广播，不向后台泄漏', async () => {
    const wrapper = mount(LanSharingView)
    await flushPromises()
    expect(h.startDiscovery).toHaveBeenCalledTimes(1)

    wrapper.unmount()
    expect(h.stopDiscovery).toHaveBeenCalledTimes(1)
  })

  it('切换选中的远程设备时清空旧设备的备份列表，避免拿 A 的 ID 去向 B 发起下载', async () => {
    const wrapper = mount(LanSharingView)
    await flushPromises()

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

    wrapper.unmount()
  })

  it('生成局域网备份包时取消勾选全部内容应禁用「生成并共享」按钮', async () => {
    const wrapper = mount(LanSharingView)
    await flushPromises()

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

    wrapper.unmount()
  })
})
