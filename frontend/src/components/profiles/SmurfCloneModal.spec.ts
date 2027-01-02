import { describe, it, expect, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { resetEscapeStackForTesting } from '../../utils/modalStack'
import { resetFocusTrapStackForTesting } from '../../utils/a11y'
import type { SmurfCloneResult, UserCardInfo } from '../../types'
import SmurfCloneModal from './SmurfCloneModal.vue'

const USERS: UserCardInfo[] = [
  {
    account_id: '111111',
    steam64: '76561197960376839',
    username: 'MainPro',
    account_name: 'main_pro',
    avatar_url: '',
    is_recent: true,
    remember_password: true,
    notes: '主力号',
  },
  {
    account_id: '222222',
    steam64: '76561197960487950',
    username: 'SmurfAlpha',
    account_name: 'smurf_a',
    avatar_url: '',
    is_recent: false,
    remember_password: true,
    notes: '小号 A',
  },
  {
    account_id: '333333',
    steam64: '76561197960599061',
    username: 'SmurfBeta',
    account_name: 'smurf_b',
    avatar_url: '',
    is_recent: false,
    remember_password: true,
    notes: '小号 B',
  },
]

function mountWizard(extraProps: Record<string, unknown> = {}) {
  return mount(SmurfCloneModal, {
    props: {
      visible: true,
      users: USERS,
      backedUpAccounts: ['111111'],
      selectedAccountId: '111111',
      busy: false,
      ...extraProps,
    },
    global: { stubs: { Teleport: true } },
  })
}

describe('SmurfCloneModal', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
    resetFocusTrapStackForTesting()
  })

  it('defaults source to selectedAccountId, excludes source from targets, and preserves target video by default', async () => {
    const wrapper = mountWizard()

    // Step 1: source defaults to 111111
    expect(wrapper.find('[data-testid="smurf-step-1"]').exists()).toBe(true)
    const srcRadio = wrapper.get('[data-testid="smurf-source-111111"] input').element as HTMLInputElement
    expect(srcRadio.checked).toBe(true)

    // Proceed to Step 2
    await wrapper.get('[data-testid="smurf-next-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="smurf-step-2"]').exists()).toBe(true)

    // Self-exclusion: 111111 must NOT appear in targets
    expect(wrapper.find('[data-testid="smurf-target-111111"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="smurf-target-222222"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="smurf-target-333333"]').exists()).toBe(true)

    // Next disabled until at least one target selected
    expect(wrapper.get('[data-testid="smurf-next-btn"]').attributes('disabled')).toBeDefined()

    // Select both smurfs
    await wrapper.get('[data-testid="smurf-target-222222"]').setValue(true)
    await wrapper.get('[data-testid="smurf-target-333333"]').setValue(true)
    await wrapper.get('[data-testid="smurf-next-btn"]').trigger('click')

    // Step 3: preserveTargetVideo is ON by default and video checkbox is disabled
    expect(wrapper.find('[data-testid="smurf-step-3"]').exists()).toBe(true)
    const preserveToggle = wrapper.get('[data-testid="smurf-preserve-video"]').element as HTMLInputElement
    expect(preserveToggle.checked).toBe(true)
    expect(wrapper.get('[data-testid="smurf-cat-video"]').attributes('disabled')).toBeDefined()

    // Proceed to Step 4 and execute
    await wrapper.get('[data-testid="smurf-next-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="smurf-step-4"]').exists()).toBe(true)
    await wrapper.get('[data-testid="smurf-execute-btn"]').trigger('click')

    expect(wrapper.emitted('execute')?.[0]).toEqual([
      {
        source_account_id: '111111',
        target_account_ids: ['222222', '333333'],
        categories: ['keys', 'convars', 'machine', 'other'],
        preserve_target_video: true,
      },
    ])

    wrapper.unmount()
  })

  it('allows unchecking preserveTargetVideo to include video and validates empty categories', async () => {
    const wrapper = mountWizard()
    await wrapper.get('[data-testid="smurf-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="smurf-target-222222"]').setValue(true)
    await wrapper.get('[data-testid="smurf-next-btn"]').trigger('click')

    // Uncheck all default categories -> shows empty error & disables Next
    await wrapper.get('[data-testid="smurf-cat-keys"]').setValue(false)
    await wrapper.get('[data-testid="smurf-cat-convars"]').setValue(false)
    await wrapper.get('[data-testid="smurf-cat-machine"]').setValue(false)
    await wrapper.get('[data-testid="smurf-cat-other"]').setValue(false)

    expect(wrapper.find('[data-testid="smurf-cat-empty-error"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="smurf-next-btn"]').attributes('disabled')).toBeDefined()

    // Turning off preserveTargetVideo enables and selects video
    await wrapper.get('[data-testid="smurf-preserve-video"]').setValue(false)
    expect(wrapper.get('[data-testid="smurf-cat-video"]').attributes('disabled')).toBeUndefined()
    await wrapper.get('[data-testid="smurf-cat-launch_options"]').setValue(true)

    await wrapper.get('[data-testid="smurf-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="smurf-execute-btn"]').trigger('click')

    expect(wrapper.emitted('execute')?.[0]).toEqual([
      {
        source_account_id: '111111',
        target_account_ids: ['222222'],
        categories: ['video', 'launch_options'],
        preserve_target_video: false,
      },
    ])

    wrapper.unmount()
  })

  it('renders per-target results with rollback snapshot IDs and error details', async () => {
    const result: SmurfCloneResult = {
      source_account_id: '111111',
      source_snapshot_id: 'src_snap_99',
      categories: ['keys', 'convars'],
      preserve_target_video: true,
      total_targets: 2,
      success_count: 1,
      failed_count: 1,
      results: [
        {
          target_account_id: '222222',
          success: true,
          rollback_snapshot_id: 'rb_snap_222',
          copied_count: 4,
          restored_files: [],
          launch_options_restored: false,
          launch_options_skipped: true,
        },
        {
          target_account_id: '333333',
          success: false,
          copied_count: 0,
          restored_files: [],
          launch_options_restored: false,
          launch_options_skipped: false,
          error: '写入权限不足',
        },
      ],
    }

    const wrapper = mountWizard()
    await wrapper.get('[data-testid="smurf-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="smurf-target-222222"]').setValue(true)
    await wrapper.get('[data-testid="smurf-next-btn"]').trigger('click')
    await wrapper.get('[data-testid="smurf-next-btn"]').trigger('click')

    await wrapper.setProps({ result })

    expect(wrapper.get('[data-testid="smurf-result-summary"]').text()).toContain('成功 1 / 2')
    const items = wrapper.findAll('[data-testid="smurf-result-item"]')
    expect(items).toHaveLength(2)
    expect(items[0].text()).toContain('SmurfAlpha')
    expect(items[0].text()).toContain('rb_snap_222')
    expect(items[1].text()).toContain('SmurfBeta')
    expect(items[1].text()).toContain('写入权限不足')

    wrapper.unmount()
  })

  it('warns and disables Next when fewer than 2 accounts exist', () => {
    const wrapper = mountWizard({ users: [USERS[0]] })
    expect(wrapper.find('[data-testid="smurf-need-two-accounts"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="smurf-next-btn"]').attributes('disabled')).toBeDefined()
    wrapper.unmount()
  })
})
