import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ConfigDoctorPanel from './ConfigDoctorPanel.vue'
import type { DoctorReport } from '../types'

describe('ConfigDoctorPanel', () => {
  it('renders green healthy empty state when report is clean', () => {
    const report: DoctorReport = {
      warning_count: 0,
      suggestion_count: 0,
      healthy: true,
      findings: [],
    }
    const wrapper = mount(ConfigDoctorPanel, {
      props: { accountId: '123456789', report, loading: false },
    })

    expect(wrapper.find('[data-testid="doctor-healthy"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('配置健康')
    expect(wrapper.text()).toContain('只读')
    expect(wrapper.find('[data-testid="doctor-warnings-group"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="doctor-suggestions-group"]').exists()).toBe(false)
  })

  it('groups warnings and suggestions separately and emits read-only navigation actions', async () => {
    const report: DoctorReport = {
      warning_count: 2,
      suggestion_count: 2,
      healthy: false,
      findings: [
        {
          id: 'utf8_bom:autoexec.cfg',
          severity: 'warning',
          title: '配置文件包含 UTF-8 BOM 头：autoexec.cfg',
          detail: '建议另存为无 BOM 的 UTF-8。',
          action_kind: 'open_cfg',
          action_target: 'autoexec.cfg',
        },
        {
          id: 'cs2_running_stale_vcfg',
          severity: 'warning',
          title: 'CS2 正在运行，磁盘 .vcfg 可能滞后',
          detail: '退出游戏后将刷写最新 .vcfg。',
          action_kind: '',
          action_target: '',
        },
        {
          id: 'deprecated_launch_flags',
          severity: 'suggestion',
          title: '启动项包含过时参数（-tickrate 128, -high）',
          detail: '建议清理 CS:GO 遗留启动项。',
          action_kind: 'launch_options',
          action_target: '',
        },
        {
          id: 'hardware_sound_device_override',
          severity: 'suggestion',
          title: '音频设备已绑定本机硬件 GUID',
          detail: '跨电脑还原可能无声。',
          action_kind: '',
          action_target: '',
        },
      ],
    }

    const wrapper = mount(ConfigDoctorPanel, {
      props: { accountId: '123456789', report, loading: false },
    })

    expect(wrapper.find('[data-testid="doctor-healthy"]').exists()).toBe(false)

    const warnGroup = wrapper.find('[data-testid="doctor-warnings-group"]')
    const sugGroup = wrapper.find('[data-testid="doctor-suggestions-group"]')
    expect(warnGroup.exists()).toBe(true)
    expect(sugGroup.exists()).toBe(true)
    expect(warnGroup.findAll('.doctor-finding-card')).toHaveLength(2)
    expect(sugGroup.findAll('.doctor-finding-card')).toHaveLength(2)

    // Read-only navigation button for open_cfg
    const openCfgBtn = wrapper.find('[data-testid="doctor-action-utf8_bom:autoexec.cfg"]')
    expect(openCfgBtn.exists()).toBe(true)
    await openCfgBtn.trigger('click')
    expect(wrapper.emitted('open-cfg-file')?.[0]).toEqual(['autoexec.cfg'])

    // Read-only navigation button for launch_options
    const launchBtn = wrapper.find('[data-testid="doctor-action-deprecated_launch_flags"]')
    expect(launchBtn.exists()).toBe(true)
    await launchBtn.trigger('click')
    expect(wrapper.emitted('focus-launch-options')).toHaveLength(1)

    // Findings with empty action_kind render no button
    expect(wrapper.find('[data-testid="doctor-action-cs2_running_stale_vcfg"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="doctor-action-hardware_sound_device_override"]').exists()).toBe(false)

    // Zero auto-fix wording anywhere and zero raw emojis (ADR-0009 pure SVG)
    expect(wrapper.text()).not.toContain('一键修复')
    expect(wrapper.text()).not.toContain('⚠️')
    expect(wrapper.text()).not.toContain('💡')
  })

  it('emits refresh when rescan button is clicked', async () => {
    const wrapper = mount(ConfigDoctorPanel, {
      props: {
        accountId: '123456789',
        report: { warning_count: 0, suggestion_count: 0, healthy: true, findings: [] },
        loading: false,
      },
    })
    await wrapper.find('[data-testid="doctor-refresh-btn"]').trigger('click')
    expect(wrapper.emitted('refresh')).toHaveLength(1)
  })
})
