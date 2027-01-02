import { describe, it, expect, vi, beforeEach } from 'vitest'
import { mount, flushPromises } from '@vue/test-utils'
import { resetEscapeStackForTesting } from '../../utils/modalStack'
import { resetFocusTrapStackForTesting } from '../../utils/a11y'
import type { NetcafeSessionStatus, UserCardInfo } from '../../types'
import NetcafeSessionModal from './NetcafeSessionModal.vue'

const USERS: UserCardInfo[] = [
  {
    account_id: '123456',
    steam64: '76561197960389184',
    username: 'NetcafeGuest',
    account_name: 'guest',
    avatar_url: '',
    is_recent: true,
    remember_password: true,
    notes: '',
  },
]

const ACTIVE_STATUS: NetcafeSessionStatus = {
  active: true,
  session_id: 'nc_101',
  target_account_id: '123456',
  source_type: 'zip',
  source_label: 'zywoo_portable.zip',
  source_id: 'remote_tmp_1',
  temp_imported_source_id: 'remote_tmp_1',
  started_at: '2027-01-02T12:00:00Z',
  baseline_had_730: true,
  baseline_had_cfg: true,
  baseline_video_read_only: false,
  baseline_cfg_inventory: ['autoexec.cfg'],
  added_cfg_files: ['my_nades.cfg', 'prac.cfg'],
  applied_userdata_730: true,
  applied_cfg_count: 2,
  launch_options_modified: true,
}

describe('NetcafeSessionModal', () => {
  beforeEach(() => {
    resetEscapeStackForTesting()
    resetFocusTrapStackForTesting()
  })

  it('shows 3-step explanation and enters netcafe mode from portable ZIP', async () => {
    const pickZip = vi.fn(async () => 'C:\\Users\\Me\\Desktop\\my_cfg.zip')
    const wrapper = mount(NetcafeSessionModal, {
      props: {
        visible: true,
        status: null,
        users: USERS,
        backedUpAccounts: ['123456'],
        selectedAccountId: '123456',
        busy: false,
        pickZip,
      },
      global: { stubs: { Teleport: true } },
    })

    const explain = wrapper.get('[data-testid="netcafe-flow-explain"]').text()
    expect(explain).toContain('先给这台电脑留底')
    expect(explain).toContain('套用你的配置')
    expect(explain).toContain('走之前一键还原')

    // Disabled until ZIP picked
    expect(wrapper.get('[data-testid="netcafe-enter-btn"]').attributes('disabled')).toBeDefined()

    await wrapper.get('[data-testid="netcafe-pick-zip-btn"]').trigger('click')
    await flushPromises()
    expect(pickZip).toHaveBeenCalledTimes(1)
    expect(wrapper.get('[data-testid="netcafe-zip-path"]').text()).toBe('my_cfg.zip')

    await wrapper.get('[data-testid="netcafe-enter-btn"]').trigger('click')
    expect(wrapper.emitted('enter')?.[0]).toEqual([
      {
        target_account_id: '123456',
        source_type: 'zip',
        zip_path: 'C:\\Users\\Me\\Desktop\\my_cfg.zip',
        source_backup_id: undefined,
        apply_userdata_730: true,
        apply_game_cfg: true,
        apply_launch_options: false,
      },
    ])

    wrapper.unmount()
  })

  it('switches to existing backup source and emits backup enter request', async () => {
    const wrapper = mount(NetcafeSessionModal, {
      props: {
        visible: true,
        status: null,
        users: USERS,
        backedUpAccounts: ['123456'],
        remoteBackups: [
          {
            ...USERS[0],
            account_id: 'remote_20270101_100000',
            username: 'U盘配置包',
          },
        ],
        selectedAccountId: '123456',
        busy: false,
        pickZip: vi.fn(async () => ''),
      },
      global: { stubs: { Teleport: true } },
    })

    await wrapper.get('[data-testid="netcafe-source-backup"]').trigger('click')
    await wrapper.get('[data-testid="netcafe-backup-select"]').setValue('remote_20270101_100000')
    await wrapper.get('[data-testid="netcafe-apply-lo"]').setValue(true)
    await wrapper.get('[data-testid="netcafe-enter-btn"]').trigger('click')

    expect(wrapper.emitted('enter')?.[0]).toEqual([
      {
        target_account_id: '123456',
        source_type: 'backup',
        zip_path: undefined,
        source_backup_id: 'remote_20270101_100000',
        apply_userdata_730: true,
        apply_game_cfg: true,
        apply_launch_options: true,
      },
    ])

    wrapper.unmount()
  })

  it('displays active session info and emits exit options when session is active', async () => {
    const wrapper = mount(NetcafeSessionModal, {
      props: {
        visible: true,
        status: ACTIVE_STATUS,
        users: USERS,
        backedUpAccounts: ['123456'],
        selectedAccountId: '123456',
        busy: false,
        errorMsg: 'Steam 正在运行，无法还原原机启动项。',
        pickZip: vi.fn(async () => ''),
      },
      global: { stubs: { Teleport: true } },
    })

    const detail = wrapper.get('[data-testid="netcafe-active-detail"]').text()
    expect(detail).toContain('zywoo_portable.zip')
    expect(detail).toContain('my_nades.cfg')
    expect(wrapper.get('[data-testid="netcafe-error-banner"]').text()).toContain('Steam 正在运行')

    await wrapper.get('[data-testid="netcafe-skip-launch-options"]').setValue(true)
    await wrapper.get('[data-testid="netcafe-modal-exit-btn"]').trigger('click')

    expect(wrapper.emitted('exit')?.[0]).toEqual([
      { deleteTempImport: true, skipLaunchOptions: true },
    ])

    wrapper.unmount()
  })
})
