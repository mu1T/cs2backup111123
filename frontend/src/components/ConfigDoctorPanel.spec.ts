import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import ConfigDoctorPanel from './ConfigDoctorPanel.vue'
import type { DoctorCheckItem, DoctorReport } from '../types'

function createAllPassChecks(): DoctorCheckItem[] {
  return [
    { id: 'double_ext_cfg', category: 'files', name: '配置文件扩展名（.cfg.txt）', status: 'pass', summary: '未发现误保存为 .cfg.txt 的配置文件', evidence: [], action_kind: '', action_target: '' },
    { id: 'utf8_bom', category: 'files', name: 'UTF-8 无 BOM 编码', status: 'pass', summary: '已扫描 CFG 文件均未包含 UTF-8 BOM 头', evidence: [], action_kind: '', action_target: '' },
    { id: 'missing_autoexec_launch', category: 'launch', name: '启动项 +exec autoexec.cfg', status: 'pass', summary: '已配置 +exec autoexec.cfg', evidence: [], action_kind: '', action_target: '' },
    { id: 'deprecated_launch_flags', category: 'launch', name: 'CS:GO 过时启动参数', status: 'pass', summary: '未检测到旧参数', evidence: [], action_kind: '', action_target: '' },
    { id: 'restricted_multi_input', category: 'compliance', name: '多输入自动化绑定合规（跳投等）', status: 'pass', summary: '未检测到组合多输入链', evidence: [], action_kind: '', action_target: '' },
    { id: 'restricted_socd', category: 'compliance', name: '反方向急停 / SOCD（Null-Bind）合规', status: 'pass', summary: '未检测到 SOCD 链', evidence: [], action_kind: '', action_target: '' },
    { id: 'removed_csgo_convars', category: 'compliance', name: '已移除 CS:GO 废弃指令', status: 'pass', summary: '未检测到废弃指令', evidence: [], action_kind: '', action_target: '' },
    { id: 'cs2_running_stale_vcfg', category: 'environment', name: 'CS2 运行与磁盘 .vcfg 同步状态', status: 'pass', summary: 'CS2 未运行', evidence: [], action_kind: '', action_target: '' },
    { id: 'hardware_sound_device_override', category: 'environment', name: '音频设备硬件 GUID 跨机兼容', status: 'pass', summary: '跟随系统默认设备', evidence: [], action_kind: '', action_target: '' },
  ]
}

describe('ConfigDoctorPanel', () => {
  it('renders healthy checklist grouped into 4 categories when all checks pass', () => {
    const report: DoctorReport = {
      warning_count: 0,
      suggestion_count: 0,
      passed_count: 9,
      healthy: true,
      findings: [],
      checks: createAllPassChecks(),
    }
    const wrapper = mount(ConfigDoctorPanel, {
      props: { accountId: '123456789', report, loading: false },
    })

    expect(wrapper.find('[data-testid="doctor-healthy"]').exists()).toBe(true)
    expect(wrapper.text()).toContain('配置健康')
    expect(wrapper.text()).toContain('仅检查，不改文件')
    expect(wrapper.find('[data-testid="doctor-category-files"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="doctor-category-launch"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="doctor-category-compliance"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="doctor-category-environment"]').exists()).toBe(true)
    expect(wrapper.findAll('.check-row')).toHaveLength(9)
    expect(wrapper.get('[data-testid="doctor-filter-abnormal"]').attributes('disabled')).toBeDefined()
  })

  it('defaults to abnormal-only when issues exist, renders structured evidence chips, switches to all checks, and emits navigation actions', async () => {
    const checks = createAllPassChecks()
    checks[1] = {
      id: 'utf8_bom',
      category: 'files',
      name: 'UTF-8 无 BOM 编码',
      status: 'warning',
      summary: '发现 1 个 CFG 含 UTF-8 BOM 头',
      evidence: ['autoexec.cfg'],
      action_kind: 'open_cfg',
      action_target: 'autoexec.cfg',
    }
    checks[3] = {
      id: 'deprecated_launch_flags',
      category: 'launch',
      name: 'CS:GO 过时启动参数',
      status: 'suggestion',
      summary: '检测到 2 项旧版启动参数',
      evidence: ['-tickrate 128', '-high'],
      action_kind: 'launch_options',
      action_target: '',
    }
    checks[4] = {
      id: 'restricted_multi_input',
      category: 'compliance',
      name: '多输入自动化绑定合规（跳投等）',
      status: 'warning',
      summary: '检测到 1 处组合多输入绑定',
      evidence: ['bind v (+jump; -attack)'],
      action_kind: 'open_keybinds',
      action_target: '',
    }

    const report: DoctorReport = {
      warning_count: 2,
      suggestion_count: 1,
      passed_count: 6,
      healthy: false,
      findings: [],
      checks,
    }

    const wrapper = mount(ConfigDoctorPanel, {
      props: { accountId: '123456789', report, loading: false },
    })

    expect(wrapper.find('[data-testid="doctor-healthy"]').exists()).toBe(false)
    // Defaults to abnormal-only (3 abnormal rows, hiding 6 passed items & clean environment category)
    expect(wrapper.findAll('.check-row')).toHaveLength(3)
    expect(wrapper.find('[data-testid="doctor-category-environment"]').exists()).toBe(false)

    // Structured evidence chips rendered cleanly
    expect(wrapper.get('[data-testid="doctor-evidence-deprecated_launch_flags"]').text()).toContain('-tickrate 128')
    expect(wrapper.get('[data-testid="doctor-evidence-deprecated_launch_flags"]').text()).toContain('-high')

    // Navigation emits
    await wrapper.get('[data-testid="doctor-action-utf8_bom"]').trigger('click')
    expect(wrapper.emitted('open-cfg-file')?.[0]).toEqual(['autoexec.cfg'])

    await wrapper.get('[data-testid="doctor-action-deprecated_launch_flags"]').trigger('click')
    expect(wrapper.emitted('focus-launch-options')).toHaveLength(1)

    await wrapper.get('[data-testid="doctor-action-restricted_multi_input"]').trigger('click')
    expect(wrapper.emitted('open-keybinds')).toHaveLength(1)

    // Switch to show all 9 checks (including passed items and environment category)
    await wrapper.get('[data-testid="doctor-filter-all"]').trigger('click')
    expect(wrapper.findAll('.check-row')).toHaveLength(9)
    expect(wrapper.find('[data-testid="doctor-category-environment"]').exists()).toBe(true)

    // Zero auto-fix wording anywhere and zero raw emojis
    expect(wrapper.text()).not.toContain('一键修复')
    expect(wrapper.text()).not.toContain('⚠️')
    expect(wrapper.text()).not.toContain('💡')
  })

  it('emits refresh when rescan button is clicked', async () => {
    const wrapper = mount(ConfigDoctorPanel, {
      props: {
        accountId: '123456789',
        report: { warning_count: 0, suggestion_count: 0, passed_count: 9, healthy: true, findings: [], checks: createAllPassChecks() },
        loading: false,
      },
    })
    await wrapper.find('[data-testid="doctor-refresh-btn"]').trigger('click')
    expect(wrapper.emitted('refresh')).toHaveLength(1)
  })
})
