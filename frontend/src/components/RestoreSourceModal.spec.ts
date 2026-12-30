import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import RestoreSourceModal from './RestoreSourceModal.vue'
import type { SnapshotInfo, UserCardInfo } from '../types'

const sampleSnapshots: SnapshotInfo[] = [
  {
    id: '20261201_120000',
    account_id: '10001',
    created_at: '2026-12-01T12:00:00Z',
    note: '比赛基线',
    total_files: 6,
    total_bytes: 12345,
    file_hashes: {},
  },
  {
    id: '20261202_183000',
    account_id: '10001',
    created_at: '2026-12-02T18:30:00Z',
    note: '练枪配置',
    total_files: 5,
    total_bytes: 9876,
    file_hashes: {},
  },
]

const sampleUsers: UserCardInfo[] = [
  {
    account_id: '10001',
    steam64: '76561197960275729',
    username: 'MainAcc',
    is_recent: true,
    avatar_url: '',
    notes: '',
  },
  {
    account_id: '20002',
    steam64: '76561197960285730',
    username: 'SmurfAcc',
    is_recent: false,
    avatar_url: '',
    notes: '',
  },
]

const mountModal = (props: Record<string, unknown> = {}) =>
  mount(RestoreSourceModal, {
    props: {
      visible: true,
      targetAccountId: '10001',
      targetUsername: 'MainAcc',
      backedUpAccounts: ['10001', '20002'],
      snapshots: sampleSnapshots,
      users: sampleUsers,
      remoteBackups: [],
      ...props,
    },
    global: {
      stubs: {
        Teleport: true,
        SvgIcon: true,
      },
    },
  })

describe('RestoreSourceModal 选择性还原', () => {
  it('默认全选 5 档还原范围，直接确认时传出全部 5 项分类', async () => {
    const wrapper = mountModal()

    const checkboxes = wrapper.findAll('input[type="checkbox"]')
    expect(checkboxes).toHaveLength(5)
    for (const cb of checkboxes) {
      expect((cb.element as HTMLInputElement).checked).toBe(true)
    }

    const confirmBtn = wrapper.find('.modal-footer .btn-primary')
    expect((confirmBtn.element as HTMLButtonElement).disabled).toBe(false)

    await confirmBtn.trigger('click')
    expect(wrapper.emitted('confirm')).toEqual([
      [
        {
          type: 'self',
          sourceId: '10001',
          categories: ['keys', 'convars', 'video', 'machine', 'other'],
        },
      ],
    ])
    wrapper.unmount()
  })

  it('取消勾选画质设置（或点击保留画质）后 emit 正确的 4 项分类', async () => {
    const wrapper = mountModal()

    const videoCheckbox = wrapper.find('[data-testid="category-video"]')
    await videoCheckbox.setValue(false)

    await wrapper.find('.modal-footer .btn-primary').trigger('click')
    expect(wrapper.emitted('confirm')?.[0]).toEqual([
      {
        type: 'self',
        sourceId: '10001',
        categories: ['keys', 'convars', 'machine', 'other'],
      },
    ])

    // 点击「全选」后再点「保留画质」快捷按钮
    await wrapper.find('[data-testid="scope-select-all"]').trigger('click')
    expect((wrapper.find('[data-testid="category-video"]').element as HTMLInputElement).checked).toBe(true)

    await wrapper.find('[data-testid="scope-keep-video"]').trigger('click')
    expect((wrapper.find('[data-testid="category-video"]').element as HTMLInputElement).checked).toBe(false)

    await wrapper.find('.modal-footer .btn-primary').trigger('click')
    expect(wrapper.emitted('confirm')?.[1]).toEqual([
      {
        type: 'self',
        sourceId: '10001',
        categories: ['keys', 'convars', 'machine', 'other'],
      },
    ])
    wrapper.unmount()
  })

  it('全不选时禁用确认按钮并显示提示', async () => {
    const wrapper = mountModal()

    for (const cat of ['keys', 'convars', 'video', 'machine', 'other']) {
      await wrapper.find(`[data-testid="category-${cat}"]`).setValue(false)
    }

    const confirmBtn = wrapper.find('.modal-footer .btn-primary')
    expect((confirmBtn.element as HTMLButtonElement).disabled).toBe(true)
    expect(wrapper.text()).toContain('请至少选择 1 项还原范围')

    await confirmBtn.trigger('click')
    expect(wrapper.emitted('confirm')).toBeUndefined()
    wrapper.unmount()
  })

  it('重新打开弹窗时重置为默认全选 5 项', async () => {
    const wrapper = mountModal()
    await wrapper.find('[data-testid="category-video"]').setValue(false)
    expect((wrapper.find('[data-testid="category-video"]').element as HTMLInputElement).checked).toBe(false)

    await wrapper.setProps({ visible: false })
    await wrapper.setProps({ visible: true })

    expect((wrapper.find('[data-testid="category-video"]').element as HTMLInputElement).checked).toBe(true)
    wrapper.unmount()
  })

  it('跨号还原与历史快照来源传出正确的 type、sourceId 与 categories', async () => {
    const wrapper = mountModal({ visible: false })
    await wrapper.setProps({ visible: true })

    // 1. 切换至跨号还原，仅保留按键绑定与游戏参数
    await wrapper.find('input[type="radio"][value="other"]').setValue(true)
    await wrapper.find('[data-testid="category-video"]').setValue(false)
    await wrapper.find('[data-testid="category-machine"]').setValue(false)
    await wrapper.find('[data-testid="category-other"]').setValue(false)
    await wrapper.find('.modal-footer .btn-primary').trigger('click')

    expect(wrapper.emitted('confirm')?.[0]).toEqual([
      {
        type: 'other',
        sourceId: '20002',
        categories: ['keys', 'convars'],
      },
    ])

    // 2. 切换至历史快照来源
    await wrapper.find('input[type="radio"][value="snapshot"]').setValue(true)
    await wrapper.find('.modal-footer .btn-primary').trigger('click')

    expect(wrapper.emitted('confirm')?.[1]).toEqual([
      {
        type: 'snapshot',
        sourceId: '20261201_120000',
        categories: ['keys', 'convars'],
      },
    ])
    wrapper.unmount()
  })

  it('传入 initialType="snapshot" 与 initialSnapshotId 时预选指定快照并支持选择性还原', async () => {
    const wrapper = mountModal({
      visible: true,
      initialType: 'snapshot',
      initialSnapshotId: '20261202_183000',
    })

    const snapRadio = wrapper.find('input[type="radio"][value="snapshot"]')
    expect((snapRadio.element as HTMLInputElement).checked).toBe(true)

    const snapSelect = wrapper.find('select.subcontrol-select')
    expect((snapSelect.element as HTMLSelectElement).value).toBe('20261202_183000')

    await wrapper.find('[data-testid="category-video"]').setValue(false)
    await wrapper.find('.modal-footer .btn-primary').trigger('click')

    expect(wrapper.emitted('confirm')?.[0]).toEqual([
      {
        type: 'snapshot',
        sourceId: '20261202_183000',
        categories: ['keys', 'convars', 'machine', 'other'],
      },
    ])
    wrapper.unmount()
  })

  it('不传 initialType/initialSnapshotId 重新打开时重置为默认来源与首个快照', async () => {
    const wrapper = mountModal({
      visible: true,
      initialType: 'snapshot',
      initialSnapshotId: '20261202_183000',
    })

    expect((wrapper.find('input[type="radio"][value="snapshot"]').element as HTMLInputElement).checked).toBe(true)

    await wrapper.setProps({ visible: false })
    await wrapper.setProps({
      visible: true,
      initialType: undefined,
      initialSnapshotId: undefined,
    })

    expect((wrapper.find('input[type="radio"][value="self"]').element as HTMLInputElement).checked).toBe(true)

    await wrapper.find('input[type="radio"][value="snapshot"]').setValue(true)
    const snapSelect = wrapper.find('select.subcontrol-select')
    expect((snapSelect.element as HTMLSelectElement).value).toBe('20261201_120000')
    wrapper.unmount()
  })

  it('initialSnapshotId 不在快照列表内时回退到首个快照', async () => {
    const wrapper = mountModal({ visible: false })
    await wrapper.setProps({
      visible: true,
      initialType: 'snapshot',
      initialSnapshotId: 'non_existent_snap',
    })

    expect((wrapper.find('input[type="radio"][value="snapshot"]').element as HTMLInputElement).checked).toBe(true)
    const snapSelect = wrapper.find('select.subcontrol-select')
    expect((snapSelect.element as HTMLSelectElement).value).toBe('20261201_120000')
    wrapper.unmount()
  })

  it('跨号来源中的带碰撞后缀 remote_* 备份兜底渲染为可读时间标签', async () => {
    const wrapper = mountModal({
      visible: true,
      backedUpAccounts: ['10001', 'remote_20261224_183000_2'],
      remoteBackups: [],
      initialType: 'other',
    })

    const optionText = wrapper.find('select.subcontrol-select option').text()
    expect(optionText).toContain('远程备份 2026/12/24 18:30 #2')
    wrapper.unmount()
  })

  it('当来源已采集启动项时，显示第 6 项启动项复选框、默认勾选并预览精确参数', async () => {
    const capturedSnapshots: SnapshotInfo[] = [
      {
        ...sampleSnapshots[0],
        launch_options: '-freq 240 +exec autoexec.cfg',
        launch_options_captured: true,
      },
      {
        ...sampleSnapshots[1],
        launch_options: '',
        launch_options_captured: true,
      },
    ]

    const wrapper = mountModal({
      visible: true,
      snapshots: capturedSnapshots,
      initialType: 'snapshot',
      initialSnapshotId: capturedSnapshots[0].id,
    })

    const checkboxes = wrapper.findAll('input[type="checkbox"]')
    expect(checkboxes).toHaveLength(6)
    const loCheckbox = wrapper.find('[data-testid="category-launch_options"]')
    expect(loCheckbox.exists()).toBe(true)
    expect((loCheckbox.element as HTMLInputElement).checked).toBe(true)
    expect(wrapper.text()).not.toContain('启动参数')
    expect(wrapper.find('[data-testid="launch-options-preview"]').text()).toContain('-freq 240 +exec autoexec.cfg')

    // 点击「保留画质」仅取消画质设置，保留启动项勾选
    await wrapper.find('[data-testid="scope-keep-video"]').trigger('click')
    expect((loCheckbox.element as HTMLInputElement).checked).toBe(true)
    expect((wrapper.find('[data-testid="category-video"]').element as HTMLInputElement).checked).toBe(false)

    // 点击「全选」后确认应传出 6 项分类
    await wrapper.find('[data-testid="scope-select-all"]').trigger('click')
    await wrapper.find('.modal-footer .btn-primary').trigger('click')
    expect(wrapper.emitted('confirm')?.[0]).toEqual([
      {
        type: 'snapshot',
        sourceId: '20261201_120000',
        categories: ['keys', 'convars', 'video', 'machine', 'other', 'launch_options'],
      },
    ])

    // 切换至空启动项快照：预览显示「（空）」
    await wrapper.find('select.subcontrol-select').setValue(capturedSnapshots[1].id)
    expect(wrapper.find('[data-testid="category-launch_options"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="launch-options-preview"]').text()).toContain('（空）')
    wrapper.unmount()
  })

  it('从已采集启动项的来源切换至旧版未采集来源时，隐藏第 6 项且不再传出 launch_options', async () => {
    const wrapper = mountModal({
      visible: true,
      backupLaunchOptions: {
        '10001': {
          account_id: '10001',
          launch_options: '-freq 240',
          launch_options_captured: true,
        },
        '20002': {
          account_id: '20002',
          launch_options: '',
          launch_options_captured: false,
        },
      },
    })

    // 初始在 self（已采集）-> 6 项
    expect(wrapper.find('[data-testid="category-launch_options"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="launch-options-preview"]').text()).toContain('-freq 240')

    // 切换到 other（旧版未采集）-> 隐藏第 6 项
    await wrapper.find('input[type="radio"][value="other"]').setValue(true)
    expect(wrapper.find('[data-testid="category-launch_options"]').exists()).toBe(false)
    expect(wrapper.findAll('input[type="checkbox"]')).toHaveLength(5)

    await wrapper.find('.modal-footer .btn-primary').trigger('click')
    expect(wrapper.emitted('confirm')?.[0]).toEqual([
      {
        type: 'other',
        sourceId: '20002',
        categories: ['keys', 'convars', 'video', 'machine', 'other'],
      },
    ])
    wrapper.unmount()
  })
})
