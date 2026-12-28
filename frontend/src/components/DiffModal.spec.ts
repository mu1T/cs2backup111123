import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import DiffModal from './DiffModal.vue'
import type { FileDiffItem, SemanticDiffReport } from '../types'
import { resetEscapeStackForTesting } from '../utils/modalStack'

const mockCompareSnapshotSemanticDiff = vi.fn()

vi.mock('../utils/wails', () => ({
  compareSnapshotSemanticDiff: (...args: unknown[]) => mockCompareSnapshotSemanticDiff(...args),
}))

const sampleDiffItems: FileDiffItem[] = [
  {
    rel_path: 'local/cfg/cs2_user_convars_0_slot0.vcfg',
    status: 'modified',
    diff: {
      add_count: 0,
      del_count: 0,
      mod_count: 1,
      lines: [
        {
          type: 'mod',
          old_line_num: 4,
          new_line_num: 4,
          old_content: '"sensitivity" "1.4"',
          content: '"sensitivity" "1.9"',
        },
      ],
    },
  },
]

function createSnapshotSemanticReport(overrides: Partial<SemanticDiffReport> = {}): SemanticDiffReport {
  return {
    mode: 'snapshot_live',
    left_label: 'snap_001',
    right_label: '本地配置',
    live_autoexec_exists: true,
    autoexec_notice: '当前游戏目录存在 autoexec.cfg：快照语义对比仅评估两端 .vcfg 层，进游戏时本地 autoexec.cfg 可能会覆盖同名参数或按键。',
    left_aliases: {},
    right_aliases: {},
    convars: [
      {
        name: 'sensitivity',
        status: 'modified',
        left_value: '1.4',
        right_value: '1.9',
        left_source: 'user_convars',
        right_source: 'user_convars',
        shared_autoexec_override: false,
        underlying_vcfg_differs: false,
      },
      {
        name: 'cl_radar_scale',
        status: 'same',
        left_value: '0.4',
        right_value: '0.4',
        left_source: 'user_convars',
        right_source: 'user_convars',
        shared_autoexec_override: false,
        underlying_vcfg_differs: false,
      },
    ],
    bindings: [
      {
        key: 'q',
        raw_key: 'q',
        status: 'modified',
        left_action: 'lastinv',
        right_action: 'slot3',
        left_is_unbound: false,
        right_is_unbound: false,
        left_source: 'user_keys',
        right_source: 'user_keys',
        shared_autoexec_override: false,
        underlying_vcfg_differs: false,
      },
    ],
    launch_options: [],
    summary: {
      convar_total: 2,
      convar_changed: 1,
      convar_added: 0,
      convar_removed: 0,
      convar_modified: 1,
      convar_same: 1,
      binding_total: 1,
      binding_changed: 1,
      binding_added: 0,
      binding_removed: 0,
      binding_modified: 1,
      binding_same: 0,
      launch_option_total: 0,
      launch_option_changed: 0,
      shared_autoexec_overrides: 0,
      underlying_vcfg_diff_count: 0,
    },
    ...overrides,
  }
}

describe('DiffModal.vue', () => {
  const writeTextMock = vi.fn().mockResolvedValue(undefined)

  beforeEach(() => {
    resetEscapeStackForTesting()
    mockCompareSnapshotSemanticDiff.mockReset()
    writeTextMock.mockClear()
    Object.defineProperty(navigator, 'clipboard', {
      value: { writeText: writeTextMock },
      configurable: true,
    })
  })

  afterEach(() => {
    resetEscapeStackForTesting()
  })

  it('loads Snapshot vs Live semantic diff in 语义对比 mode with live autoexec notice and copy-commands', async () => {
    mockCompareSnapshotSemanticDiff.mockResolvedValue(createSnapshotSemanticReport())

    const wrapper = mount(DiffModal, {
      props: {
        visible: true,
        accountId: '123456',
        snapshotId: 'snap_001',
        diffItems: sampleDiffItems,
      },
    })

    // Raw side-by-side mode is active initially
    expect(wrapper.find('.side-by-side').exists()).toBe(true)

    // Switch to 语义对比
    await wrapper.get('[data-testid="btn-mode-semantic"]').trigger('click')
    await flushPromises()

    expect(mockCompareSnapshotSemanticDiff).toHaveBeenCalledWith('123456', 'snap_001', '')
    expect(wrapper.find('[data-testid="snapshot-autoexec-notice"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('autoexec.cfg')
    expect(wrapper.text()).toContain('sensitivity')
    expect(wrapper.text()).toContain('鼠标灵敏度')
    expect(wrapper.text()).toContain('slot3')
    // Defaults to changed only: unchanged cl_radar_scale hidden until toggled
    expect(wrapper.text()).not.toContain('cl_radar_scale')

    await wrapper.get('[data-testid="toggle-only-changed"]').trigger('click')
    expect(wrapper.text()).toContain('cl_radar_scale')

    await wrapper.get('[data-testid="btn-copy-right-commands"]').trigger('click')
    expect(writeTextMock).toHaveBeenCalledWith('sensitivity 1.9\nbind "q" "slot3"')
  })

  it('supports Snapshot A vs Snapshot B semantic diff mode and Escape dismissal', async () => {
    mockCompareSnapshotSemanticDiff.mockResolvedValue(
      createSnapshotSemanticReport({
        mode: 'snapshot_pair',
        left_label: 'snap_001',
        right_label: 'snap_002',
      }),
    )

    const wrapper = mount(DiffModal, {
      props: {
        visible: true,
        accountId: '123456',
        snapshotId: 'snap_001',
        targetSnapshotId: 'snap_002',
        diffItems: sampleDiffItems,
      },
    })

    await wrapper.get('[data-testid="btn-mode-semantic"]').trigger('click')
    await flushPromises()

    expect(mockCompareSnapshotSemanticDiff).toHaveBeenCalledWith('123456', 'snap_001', 'snap_002')
    expect(wrapper.text()).toContain('基准快照 (snap_001)')
    expect(wrapper.text()).toContain('目标快照 (snap_002)')

    // Switch back to unified raw diff
    await wrapper.get('[data-testid="btn-mode-unified"]').trigger('click')
    expect(wrapper.find('.unified').exists()).toBe(true)

    // Escape closes via modalStack
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    expect(wrapper.emitted('close')).toHaveLength(1)
  })
})
