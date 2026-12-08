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
})
