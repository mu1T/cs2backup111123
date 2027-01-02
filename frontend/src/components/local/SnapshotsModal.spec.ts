import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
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
    launch_options: '',
    launch_options_captured: true,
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

function pressEscape() {
  window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
}

describe('SnapshotsModal', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
    h.verifySnapshotIntegrity.mockReset()
  })

  afterEach(() => {
    resetEscapeStackForTesting()
    resetHibernationLocks()
  })

  it('renders loading, empty, and populated snapshot states with metadata and emits actions', async () => {
    const hiddenWrapper = mountSnapshots({ visible: false })
    expect(hiddenWrapper.find('.modal-overlay').exists()).toBe(false)
    hiddenWrapper.unmount()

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
    expect(wrapper.text()).toContain('3 个文件 · 4 KB')
    expect(wrapper.text()).toContain('2 个文件 · 1.5 KB')
    expect(wrapper.text()).toContain('自动备份（无备注）')
    expect(wrapper.text()).toContain('（空）')
    expect(wrapper.text()).toContain('置顶')
    expect(wrapper.text()).toContain('最近')

    const cards = wrapper.findAll('.snapshot-item-card')
    expect(cards).toHaveLength(2)
    expect(cards[0].find('.snap-latest-badge').exists()).toBe(true)
    expect(cards[0].classes()).not.toContain('is-pinned')
    expect(cards[1].find('.snap-latest-badge').exists()).toBe(false)
    expect(cards[1].classes()).toContain('is-pinned')
    expect(cards[1].find('.snap-pinned-badge').exists()).toBe(true)
    expect(cards[1].text()).toContain('取消置顶')

    // Create snapshot note input + Enter key + button click
    const noteInput = wrapper.get('.snap-note-input')
    await noteInput.setValue('打完排位')
    expect(wrapper.emitted('update:newSnapshotNote')?.[0]).toEqual(['打完排位'])
    await noteInput.trigger('keyup.enter')
    await wrapper.get('.create-snap-box .btn-winui-primary').trigger('click')
    expect(wrapper.emitted('create-snapshot')).toHaveLength(2)

    // Action buttons on first card
    const firstCard = cards[0]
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

    // Inline note edit save
    await firstCard.get('.snap-note-edit-btn').trigger('click')
    await firstCard.get('.snap-inline-note-input').setValue('新备注')
    await firstCard.get('.snap-note-edit-row .btn-winui-primary').trigger('click')
    await flushPromises()
    expect(saveNote).toHaveBeenCalledWith(sampleSnapshots[0], '新备注')
    wrapper.unmount()
  })

  it('handles inline note edit cancel, Enter save, failed save retention, hibernation guard, and close gestures', async () => {
    const saveNote = vi
      .fn()
      .mockResolvedValueOnce(false)
      .mockResolvedValueOnce(true)
    const wrapper = mountSnapshots({ saveNote })

    const firstCard = wrapper.findAll('.snapshot-item-card')[0]
    expect(isHibernationBlocked.value).toBe(false)

    // Enter edit mode -> prefilled with existing note and blocks hibernation
    await firstCard.get('.snap-note-edit-btn').trigger('click')
    expect(isHibernationBlocked.value).toBe(true)
    const input = firstCard.get('.snap-inline-note-input')
    expect((input.element as HTMLInputElement).value).toBe('赛前锁定')

    // Click Cancel button -> exits edit mode without saving and releases hibernation
    await firstCard.get('.snap-note-edit-row .btn-winui-ctrl').trigger('click')
    expect(firstCard.find('.snap-inline-note-input').exists()).toBe(false)
    expect(saveNote).not.toHaveBeenCalled()
    expect(isHibernationBlocked.value).toBe(false)

    // Failed save keeps inline editor open with typed text intact
    await firstCard.get('.snap-note-edit-btn').trigger('click')
    await firstCard.get('.snap-inline-note-input').setValue('保存失败的备注')
    await firstCard.get('.snap-inline-note-input').trigger('keyup.enter')
    await flushPromises()
    expect(saveNote).toHaveBeenNthCalledWith(1, sampleSnapshots[0], '保存失败的备注')
    expect(firstCard.find('.snap-inline-note-input').exists()).toBe(true)
    expect(isHibernationBlocked.value).toBe(true)

    // Second save succeeds and closes inline editor
    await firstCard.get('.snap-note-edit-row .btn-winui-primary').trigger('click')
    await flushPromises()
    expect(saveNote).toHaveBeenNthCalledWith(2, sampleSnapshots[0], '保存失败的备注')
    expect(firstCard.find('.snap-inline-note-input').exists()).toBe(false)
    expect(isHibernationBlocked.value).toBe(false)

    // Escape cancels inline edit first, then closes modal on second Escape
    await firstCard.get('.snap-note-edit-btn').trigger('click')
    pressEscape()
    await wrapper.vm.$nextTick()
    expect(firstCard.find('.snap-inline-note-input').exists()).toBe(false)
    expect(wrapper.emitted('close')).toBeUndefined()

    pressEscape()
    await wrapper.vm.$nextTick()
    expect(wrapper.emitted('close')).toHaveLength(1)

    // Backdrop click and header close button also emit close
    await wrapper.get('.modal-overlay').trigger('click')
    await wrapper.get('.shield-close-btn').trigger('click')
    expect(wrapper.emitted('close')).toHaveLength(3)

    wrapper.unmount()
  })

  it('supports compare-base pair banner, button states, single-snapshot hiding, and loading disables', async () => {
    // Single snapshot hides pair-compare button
    const singleWrapper = mountSnapshots({ snapshots: [sampleSnapshots[0]] })
    expect(singleWrapper.text()).not.toContain('设为基准')
    singleWrapper.unmount()

    // Two snapshots with compareBaseId selected
    const wrapper = mountSnapshots({ compareBaseId: '20260401_120000' })
    const banner = wrapper.get('.snap-compare-banner')
    expect(banner.text()).toContain('20260401_120000')
    await banner.get('button').trigger('click')
    expect(wrapper.emitted('update:compareBaseId')?.[0]).toEqual([''])

    const cards = wrapper.findAll('.snapshot-item-card')
    expect(cards[0].classes()).toContain('is-compare-base')
    expect(cards[0].find('.snap-base-badge').text()).toBe('对比基准')
    expect(cards[0].text()).toContain('取消基准')

    expect(cards[1].classes()).not.toContain('is-compare-base')
    const pairCompareBtn = cards[1].find('.btn-pair-active')
    expect(pairCompareBtn.exists()).toBe(true)
    expect(pairCompareBtn.text()).toContain('与基准对比')
    await pairCompareBtn.trigger('click')
    expect(wrapper.emitted('pair-action')?.[0]).toEqual([sampleSnapshots[1]])

    // diffLoading disables compare buttons only
    await wrapper.setProps({ diffLoading: true })
    const card0Btns = wrapper.findAll('.snapshot-item-card')[0].findAll('.snap-actions-row button')
    const findBtn = (label: string) => card0Btns.find((b) => b.text().includes(label))!
    expect(findBtn('取消基准').attributes('disabled')).toBeDefined()
    expect(findBtn('对比本地').attributes('disabled')).toBeDefined()
    expect(findBtn('还原').attributes('disabled')).toBeUndefined()

    // actionLoading disables create + all row action buttons
    await wrapper.setProps({ diffLoading: false, actionLoading: true })
    expect(wrapper.get('.create-snap-box .btn-winui-primary').attributes('disabled')).toBeDefined()
    for (const btn of wrapper.findAll('.snapshot-item-card')[0].findAll('.snap-actions-row button')) {
      expect(btn.attributes('disabled')).toBeDefined()
    }

    wrapper.unmount()
  })

  it('verifies snapshot integrity (all ok), guards hibernation during check, prevents duplicate runs, and toggles per-file details', async () => {
    let resolveVerify!: (report: SnapshotIntegrityReport) => void
    h.verifySnapshotIntegrity.mockImplementationOnce(
      () =>
        new Promise<SnapshotIntegrityReport>((resolve) => {
          resolveVerify = resolve
        }),
    )

    const wrapper = mountSnapshots()
    const verifyBtn = wrapper.get('[data-testid="btn-verify-snapshot-20260401_120000"]')
    await verifyBtn.trigger('click')
    await wrapper.vm.$nextTick()

    expect(h.verifySnapshotIntegrity).toHaveBeenCalledTimes(1)
    expect(h.verifySnapshotIntegrity).toHaveBeenCalledWith('123456', '20260401_120000')
    expect(isHibernationBlocked.value).toBe(true)
    expect(verifyBtn.attributes('disabled')).toBeDefined()
    expect(verifyBtn.text()).toContain('核验中')

    // Second click while in-flight is ignored
    await verifyBtn.trigger('click')
    expect(h.verifySnapshotIntegrity).toHaveBeenCalledTimes(1)

    resolveVerify(healthyReport)
    await flushPromises()

    expect(isHibernationBlocked.value).toBe(false)
    const badge = wrapper.get('[data-testid="snap-verify-badge-20260401_120000"]')
    expect(badge.classes()).toContain('is-healthy')
    expect(badge.text()).toContain('校验通过，共 3 个文件')

    // Collapsed by default for healthy snapshots, expandable and collapsible on toggle
    expect(wrapper.find('[data-testid="snap-verify-files-20260401_120000"]').exists()).toBe(false)
    const toggleBtn = wrapper.get('[data-testid="snap-verify-toggle-20260401_120000"]')
    expect(toggleBtn.text()).toContain('查看明细 (3)')

    await toggleBtn.trigger('click')
    const fileList = wrapper.get('[data-testid="snap-verify-files-20260401_120000"]')
    expect(fileList.findAll('[data-testid="snap-verify-file-ok"]')).toHaveLength(3)
    expect(fileList.text()).toContain('local/cfg/cs2_video.txt')
    expect(fileList.text()).toContain('998877665544')
    expect(toggleBtn.text()).toContain('收起文件明细')

    await toggleBtn.trigger('click')
    expect(wrapper.find('[data-testid="snap-verify-files-20260401_120000"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('renders missing, tampered, extra, and skipped breakdown with expected vs actual hash prefixes and fallbacks', async () => {
    h.verifySnapshotIntegrity.mockResolvedValueOnce({
      ...brokenReport,
      skipped_count: 2,
      files: [
        ...brokenReport.files,
        { rel_path: 'local/cfg/no_hash_missing.cfg', status: 'missing' },
        { rel_path: 'local/cfg/no_hash_extra.cfg', status: 'extra' },
      ],
    })

    const wrapper = mountSnapshots()
    await wrapper.get('[data-testid="btn-verify-snapshot-20260401_120000"]').trigger('click')
    await flushPromises()

    const badge = wrapper.get('[data-testid="snap-verify-badge-20260401_120000"]')
    expect(badge.classes()).toContain('is-unhealthy')
    expect(badge.text()).toContain('发现 1 项缺失、1 项被修改、1 项多余')
    expect(wrapper.get('.snap-verify-skipped').text()).toContain('含 2 项受保护路径已跳过')

    // Auto-expanded on anomaly
    const filesEl = wrapper.get('[data-testid="snap-verify-files-20260401_120000"]')
    const tamperedRow = filesEl.get('[data-testid="snap-verify-file-tampered"]')
    expect(tamperedRow.text()).toContain('cs2_video.txt')
    expect(tamperedRow.text()).toContain('期望 aaaa1111bbbb → 实际 cccc2222dddd')

    const missingRows = filesEl.findAll('[data-testid="snap-verify-file-missing"]')
    expect(missingRows[0].text()).toContain('cs2_user_keys_0_slot0.vcfg')
    expect(missingRows[0].text()).toContain('期望 eeee3333ffff')
    expect(missingRows[1].text()).toContain('清单记录缺失')

    const extraRows = filesEl.findAll('[data-testid="snap-verify-file-extra"]')
    expect(extraRows[0].text()).toContain('unexpected.cfg')
    expect(extraRows[0].text()).toContain('实际 999900001111')
    expect(extraRows[1].text()).toContain('未在清单中登记')

    expect(filesEl.findAll('[data-testid="snap-verify-file-ok"]')).toHaveLength(1)
    wrapper.unmount()
  })

  it('renders integrity verification error state, prunes removed snapshots, and clears stale results on close or account switch', async () => {
    h.verifySnapshotIntegrity.mockRejectedValueOnce(new Error('快照目录不存在'))

    const wrapper = mountSnapshots()
    await wrapper.get('[data-testid="btn-verify-snapshot-20260401_120000"]').trigger('click')
    await flushPromises()

    expect(wrapper.get('[data-testid="snap-verify-error-20260401_120000"]').text()).toContain('快照目录不存在')

    // Removing the snapshot from props prunes its stale verify state
    await wrapper.setProps({ snapshots: [sampleSnapshots[1]] })
    await wrapper.setProps({ snapshots: sampleSnapshots })
    expect(wrapper.find('[data-testid="snap-verify-panel-20260401_120000"]').exists()).toBe(false)

    // Verify again, then switching account clears stale verify results
    h.verifySnapshotIntegrity.mockResolvedValueOnce(healthyReport)
    await wrapper.get('[data-testid="btn-verify-snapshot-20260401_120000"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="snap-verify-panel-20260401_120000"]').exists()).toBe(true)

    await wrapper.setProps({ selectedAccountId: '999999' })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="snap-verify-panel-20260401_120000"]').exists()).toBe(false)

    // In-flight verify that finishes after modal closes must be discarded
    let resolveLate!: (report: SnapshotIntegrityReport) => void
    h.verifySnapshotIntegrity.mockImplementationOnce(
      () =>
        new Promise<SnapshotIntegrityReport>((resolve) => {
          resolveLate = resolve
        }),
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
