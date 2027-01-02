import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import type { SnapshotInfo, SnapshotIntegrityReport, UserCardInfo } from '../../types'
import { resetEscapeStackForTesting } from '../../utils/modalStack'
import { isHibernationBlocked, resetHibernationLocks } from '../../utils/hibernation'

const h = vi.hoisted(() => ({
  verifySnapshotIntegrity: vi.fn(),
}))

vi.mock('../../utils/wails', () => ({
  verifySnapshotIntegrity: h.verifySnapshotIntegrity,
}))

import SnapshotsModal from './SnapshotsModal.vue'

const sampleUser: UserCardInfo = {
  account_id: '123456',
  steam64: '76561197960389184',
  username: 'PlayerOne',
  account_name: 'player_one',
  avatar_url: '',
  is_recent: true,
  remember_password: true,
  notes: '',
}

const sampleSnapshots: SnapshotInfo[] = [
  {
    id: '20260401_120000',
    account_id: '123456',
    created_at: '2026-04-01T12:00:00Z',
    note: '赛前锁定',
    total_files: 3,
    total_bytes: 4096,
    pinned: false,
    file_hashes: {},
    launch_options: '-freq 240 +exec autoexec.cfg',
    launch_options_captured: true,
  },
  {
    id: '20260330_080000',
    account_id: '123456',
    created_at: '2026-03-30T08:00:00Z',
    note: '',
    total_files: 2,
    total_bytes: 1536,
    pinned: true,
    file_hashes: {},
  },
]

const healthyReport: SnapshotIntegrityReport = {
  account_id: '123456',
  snapshot_id: '20260401_120000',
  healthy: true,
  total_checked: 3,
  ok_count: 3,
  missing_count: 0,
  tampered_count: 0,
  extra_count: 0,
  skipped_count: 0,
  files: [
    {
      rel_path: 'local/cfg/cs2_user_convars_0_slot0.vcfg',
      status: 'ok',
      expected_prefix: 'a1b2c3d4e5f6',
      actual_prefix: 'a1b2c3d4e5f6',
      size: 2048,
    },
    {
      rel_path: 'local/cfg/cs2_user_keys_0_slot0.vcfg',
      status: 'ok',
      expected_prefix: '112233445566',
      actual_prefix: '112233445566',
      size: 1024,
    },
    {
      rel_path: 'local/cfg/cs2_video.txt',
      status: 'ok',
      expected_prefix: '998877665544',
      actual_prefix: '998877665544',
      size: 1024,
    },
  ],
}

const brokenReport: SnapshotIntegrityReport = {
  account_id: '123456',
  snapshot_id: '20260401_120000',
  healthy: false,
  total_checked: 4,
  ok_count: 1,
  missing_count: 1,
  tampered_count: 1,
  extra_count: 1,
  skipped_count: 0,
  files: [
    {
      rel_path: 'local/cfg/cs2_video.txt',
      status: 'tampered',
      expected_prefix: 'aaaa1111bbbb',
      actual_prefix: 'cccc2222dddd',
      size: 1200,
    },
    {
      rel_path: 'local/cfg/cs2_user_keys_0_slot0.vcfg',
      status: 'missing',
      expected_prefix: 'eeee3333ffff',
    },
    {
      rel_path: 'local/cfg/unexpected.cfg',
      status: 'extra',
      actual_prefix: '999900001111',
      size: 512,
    },
    {
      rel_path: 'local/cfg/cs2_user_convars_0_slot0.vcfg',
      status: 'ok',
      expected_prefix: '1234567890ab',
      actual_prefix: '1234567890ab',
      size: 2048,
    },
  ],
}

function mountSnapshots(overrides: Record<string, unknown> = {}) {
  return mount(SnapshotsModal, {
    props: {
      visible: true,
      selectedUser: sampleUser,
      selectedAccountId: '123456',
      snapshots: sampleSnapshots,
      snapshotsLoading: false,
      actionLoading: false,
      diffLoading: false,
      newSnapshotNote: '',
      compareBaseId: '',
      saveNote: vi.fn().mockResolvedValue(true),
      ...overrides,
    },
  })
}

describe('SnapshotsModal', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
    h.verifySnapshotIntegrity.mockReset()
  })

  it('renders loading, empty, and populated snapshot states with metadata and emits actions', async () => {
    const loadingWrapper = mountSnapshots({ snapshotsLoading: true })
    expect(loadingWrapper.text()).toContain('正在读取历史快照')
    loadingWrapper.unmount()

    const emptyWrapper = mountSnapshots({ snapshots: [] })
    expect(emptyWrapper.text()).toContain('还没有历史快照')
    emptyWrapper.unmount()

    const saveNote = vi.fn().mockResolvedValue(true)
    const wrapper = mountSnapshots({ saveNote })

    expect(wrapper.text()).toContain('PlayerOne - 123456')
    expect(wrapper.text()).toContain('20260401_120000')
    expect(wrapper.text()).toContain('赛前锁定')
    expect(wrapper.text()).toContain('-freq 240 +exec autoexec.cfg')
    expect(wrapper.text()).toContain('置顶')
    expect(wrapper.text()).toContain('最近')

    // Create snapshot note input + button
    const noteInput = wrapper.get('.snap-note-input')
    await noteInput.setValue('打完排位')
    expect(wrapper.emitted('update:newSnapshotNote')?.[0]).toEqual(['打完排位'])
    await wrapper.get('.create-snap-box .btn-winui-primary').trigger('click')
    expect(wrapper.emitted('create-snapshot')).toHaveLength(1)

    // Action buttons on first card
    const firstCard = wrapper.findAll('.snapshot-item-card')[0]
    const actionBtns = firstCard.findAll('.snap-actions-row button')
    const byText = (label: string) => {
      const btn = actionBtns.find((b) => b.text().includes(label))
      if (!btn) throw new Error(`button not found: ${label}`)
      return btn
    }

    await byText('置顶').trigger('click')
    expect(wrapper.emitted('toggle-pin')?.[0]).toEqual([sampleSnapshots[0]])

    await byText('设为基准').trigger('click')
    expect(wrapper.emitted('pair-action')?.[0]).toEqual([sampleSnapshots[0]])

    await byText('对比本地').trigger('click')
    expect(wrapper.emitted('open-diff')?.[0]).toEqual([sampleSnapshots[0]])

    await byText('还原').trigger('click')
    expect(wrapper.emitted('restore-snapshot')?.[0]).toEqual([sampleSnapshots[0]])

    await byText('选择性还原').trigger('click')
    expect(wrapper.emitted('selective-restore-snapshot')?.[0]).toEqual([sampleSnapshots[0]])

    await byText('删除').trigger('click')
    expect(wrapper.emitted('delete-snapshot')?.[0]).toEqual([sampleSnapshots[0]])

    // Inline note edit
    await firstCard.get('.snap-note-edit-btn').trigger('click')
    await firstCard.get('.snap-inline-note-input').setValue('新备注')
    await firstCard.get('.snap-note-edit-row .btn-winui-primary').trigger('click')
    await flushPromises()
    expect(saveNote).toHaveBeenCalledWith(sampleSnapshots[0], '新备注')
    wrapper.unmount()
  })

  it('verifies snapshot integrity (all ok), guards hibernation during check, and expands per-file details', async () => {
    let resolveVerify!: (report: SnapshotIntegrityReport) => void
    h.verifySnapshotIntegrity.mockImplementationOnce(
      () =>
        new Promise<SnapshotIntegrityReport>((resolve) => {
          resolveVerify = resolve
        })
    )

    const wrapper = mountSnapshots()
    await wrapper.get('[data-testid="btn-verify-snapshot-20260401_120000"]').trigger('click')
    await wrapper.vm.$nextTick()

    expect(h.verifySnapshotIntegrity).toHaveBeenCalledWith('123456', '20260401_120000')
    expect(isHibernationBlocked.value).toBe(true)

    resolveVerify(healthyReport)
    await flushPromises()

    expect(isHibernationBlocked.value).toBe(false)
    const badge = wrapper.get('[data-testid="snap-verify-badge-20260401_120000"]')
    expect(badge.classes()).toContain('is-healthy')
    expect(badge.text()).toContain('校验通过，共 3 个文件')

    // Collapsed by default for healthy snapshots, expandable on click
    expect(wrapper.find('[data-testid="snap-verify-files-20260401_120000"]').exists()).toBe(false)
    await wrapper.get('[data-testid="snap-verify-toggle-20260401_120000"]').trigger('click')
    const fileList = wrapper.get('[data-testid="snap-verify-files-20260401_120000"]')
    expect(fileList.findAll('[data-testid="snap-verify-file-ok"]')).toHaveLength(3)
    expect(fileList.text()).toContain('local/cfg/cs2_video.txt')
    expect(fileList.text()).toContain('998877665544')
    wrapper.unmount()
  })

  it('renders missing, tampered, and extra breakdown with expected vs actual hash prefixes', async () => {
    h.verifySnapshotIntegrity.mockResolvedValueOnce(brokenReport)

    const wrapper = mountSnapshots()
    await wrapper.get('[data-testid="btn-verify-snapshot-20260401_120000"]').trigger('click')
    await flushPromises()

    const badge = wrapper.get('[data-testid="snap-verify-badge-20260401_120000"]')
    expect(badge.classes()).toContain('is-unhealthy')
    expect(badge.text()).toContain('发现 1 项缺失、1 项被修改、1 项多余')

    // Auto-expanded on anomaly
    const filesEl = wrapper.get('[data-testid="snap-verify-files-20260401_120000"]')
    const tamperedRow = filesEl.get('[data-testid="snap-verify-file-tampered"]')
    expect(tamperedRow.text()).toContain('cs2_video.txt')
    expect(tamperedRow.text()).toContain('期望 aaaa1111bbbb → 实际 cccc2222dddd')

    const missingRow = filesEl.get('[data-testid="snap-verify-file-missing"]')
    expect(missingRow.text()).toContain('cs2_user_keys_0_slot0.vcfg')
    expect(missingRow.text()).toContain('期望 eeee3333ffff')

    const extraRow = filesEl.get('[data-testid="snap-verify-file-extra"]')
    expect(extraRow.text()).toContain('unexpected.cfg')
    expect(extraRow.text()).toContain('实际 999900001111')

    expect(filesEl.findAll('[data-testid="snap-verify-file-ok"]')).toHaveLength(1)
    wrapper.unmount()
  })

  it('renders integrity verification error state and clears stale results on close or account switch', async () => {
    h.verifySnapshotIntegrity.mockRejectedValueOnce(new Error('快照目录不存在'))

    const wrapper = mountSnapshots()
    await wrapper.get('[data-testid="btn-verify-snapshot-20260401_120000"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="snap-verify-error-20260401_120000"]').text()).toContain('快照目录不存在')

    // Switching account clears stale verify results
    await wrapper.setProps({ selectedAccountId: '999999' })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="snap-verify-panel-20260401_120000"]').exists()).toBe(false)

    // In-flight verify that finishes after modal closes must be discarded
    let resolveLate!: (report: SnapshotIntegrityReport) => void
    h.verifySnapshotIntegrity.mockImplementationOnce(
      () =>
        new Promise<SnapshotIntegrityReport>((resolve) => {
          resolveLate = resolve
        })
    )
    await wrapper.get('[data-testid="btn-verify-snapshot-20260401_120000"]').trigger('click')
    await wrapper.setProps({ visible: false })
    resolveLate(healthyReport)
    await flushPromises()

    await wrapper.setProps({ visible: true })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="snap-verify-panel-20260401_120000"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
