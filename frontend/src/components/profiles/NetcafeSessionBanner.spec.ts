import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import type { ExitNetcafeResult, NetcafeSessionStatus, UserCardInfo } from '../../types'
import NetcafeSessionBanner from './NetcafeSessionBanner.vue'

const USERS: UserCardInfo[] = [
  {
    account_id: '123456',
    steam64: '76561197960389184',
    username: 'PlayerOne',
    account_name: 'p1',
    avatar_url: '',
    is_recent: true,
    remember_password: true,
    notes: '',
  },
]

const ACTIVE_STATUS: NetcafeSessionStatus = {
  active: true,
  session_id: 'nc_1',
  target_account_id: '123456',
  source_type: 'zip',
  source_label: 'my_portable.zip',
  started_at: '2027-01-02T12:00:00Z',
  baseline_had_730: true,
  baseline_had_cfg: true,
  baseline_video_read_only: false,
  baseline_cfg_inventory: ['autoexec.cfg'],
  added_cfg_files: ['nades.cfg'],
  applied_userdata_730: true,
  applied_cfg_count: 1,
  launch_options_modified: true,
}

describe('NetcafeSessionBanner', () => {
  it('renders nothing when session is inactive and no exit result exists', () => {
    const wrapper = mount(NetcafeSessionBanner, {
      props: { status: { ...ACTIVE_STATUS, active: false }, exitResult: null },
    })
    expect(wrapper.find('[data-testid="netcafe-session-banner"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="netcafe-exit-summary"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('renders sticky active banner, emits exit/open-detail, and offers skip-launch-options fallback on Steam error', async () => {
    const wrapper = mount(NetcafeSessionBanner, {
      props: {
        status: ACTIVE_STATUS,
        users: USERS,
        busy: false,
        errorMsg: 'Steam 正在运行，无法还原原机启动项。',
      },
    })

    const banner = wrapper.get('[data-testid="netcafe-session-banner"]')
    expect(banner.text()).toContain('网吧临时模式进行中')
    expect(banner.text()).toContain('PlayerOne')
    expect(banner.text()).toContain('my_portable.zip')
    expect(banner.text()).toContain('新增 1 个临时 CFG')

    await wrapper.get('[data-testid="netcafe-banner-exit-btn"]').trigger('click')
    expect(wrapper.emitted('exit')).toHaveLength(1)

    await wrapper.get('[data-testid="netcafe-banner-detail-btn"]').trigger('click')
    expect(wrapper.emitted('open-detail')).toHaveLength(1)

    await wrapper.get('[data-testid="netcafe-banner-skip-lo-exit-btn"]').trigger('click')
    expect(wrapper.emitted('exit-skip-launch-options')).toHaveLength(1)

    wrapper.unmount()
  })

  it('renders post-exit result summary and emits dismiss-summary', async () => {
    const exitResult: ExitNetcafeResult = {
      session_id: 'nc_1',
      target_account_id: '123456',
      restored_userdata_730: true,
      restored_cfg_files: ['autoexec.cfg', 'boot.vcfg'],
      deleted_cfg_files: ['nades.cfg'],
      restored_launch_options: true,
      deleted_temp_import_id: 'remote_tmp_1',
      warnings: ['跳过符号链接文件'],
    }
    const wrapper = mount(NetcafeSessionBanner, {
      props: {
        status: { ...ACTIVE_STATUS, active: false },
        exitResult,
      },
    })

    const summary = wrapper.get('[data-testid="netcafe-exit-summary"]')
    expect(summary.text()).toContain('已还原这台电脑并退出网吧模式')
    expect(summary.text()).toContain('恢复 2 个原机 CFG')
    expect(summary.text()).toContain('清理 1 个新增临时文件')
    expect(summary.text()).toContain('跳过符号链接文件')

    await wrapper.get('[data-testid="netcafe-summary-dismiss-btn"]').trigger('click')
    expect(wrapper.emitted('dismiss-summary')).toHaveLength(1)

    wrapper.unmount()
  })
})
