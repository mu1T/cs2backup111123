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
    expect(wrapper.text()).toContain('默认只读检查')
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

    // Confirmed one-click fixes exist ONLY for mechanical issues (never for compliance/gameplay rules)
    expect(wrapper.find('[data-testid="doctor-fix-utf8_bom"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="doctor-fix-deprecated_launch_flags"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="doctor-fix-restricted_multi_input"]').exists()).toBe(false)

    await wrapper.get('[data-testid="doctor-fix-utf8_bom"]').trigger('click')
    expect(wrapper.emitted('apply-fix')?.[0]?.[0]).toMatchObject({ fixKind: 'utf8_bom' })

    // Zero raw emojis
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

  it('renders informational Steam Cloud Status check in healthy report and excludes info items from abnormal-only filter', async () => {
    const cloudCheck: DoctorCheckItem = {
      id: 'steam_cloud_status',
      category: 'environment',
      name: 'Steam 云同步状态',
      status: 'info',
      summary: '已开启 Steam 云同步（当前同步 2 个 CS2 配置文件）。还原配置后如遇 Steam 云冲突提示，请选择「上传本地文件」',
      evidence: ['已开启云同步', '同步 2 个配置文件', '冲突时选「上传本地文件」'],
      action_kind: '',
      action_target: '',
    }

    // 1. Healthy report with 9 passed checks + 1 info check
    const healthyReport: DoctorReport = {
      warning_count: 0,
      suggestion_count: 0,
      passed_count: 9,
      healthy: true,
      findings: [],
      checks: [...createAllPassChecks(), cloudCheck],
    }
    const healthyWrapper = mount(ConfigDoctorPanel, {
      props: { accountId: '123456789', report: healthyReport, loading: false },
    })

    expect(healthyWrapper.find('[data-testid="doctor-healthy"]').exists()).toBe(true)
    expect(healthyWrapper.get('[data-testid="doctor-filter-abnormal"]').attributes('disabled')).toBeDefined()
    expect(healthyWrapper.get('[data-testid="doctor-filter-abnormal"]').text()).toContain('只看问题 (0)')
    expect(healthyWrapper.get('[data-testid="doctor-filter-all"]').text()).toContain('全部 (10)')
    const cloudRow = healthyWrapper.get('[data-testid="doctor-check-steam_cloud_status"]')
    expect(cloudRow.text()).toContain('Steam 云同步状态')
    expect(cloudRow.text()).toContain('信息')
    expect(cloudRow.text()).toContain('上传本地文件')

    // 2. Unhealthy report with 1 warning + 8 passed + 1 info: abnormal-only must show ONLY the 1 warning
    const mixedChecks = [...createAllPassChecks(), cloudCheck]
    mixedChecks[0] = {
      ...mixedChecks[0],
      status: 'warning',
      summary: '有 1 个文件被存成了 .cfg.txt',
      evidence: ['bad.cfg.txt'],
    }
    const mixedWrapper = mount(ConfigDoctorPanel, {
      props: {
        accountId: '123456789',
        report: {
          warning_count: 1,
          suggestion_count: 0,
          passed_count: 8,
          healthy: false,
          findings: [],
          checks: mixedChecks,
        },
        loading: false,
      },
    })

    expect(mixedWrapper.get('[data-testid="doctor-filter-abnormal"]').text()).toContain('只看问题 (1)')
    expect(mixedWrapper.findAll('.check-row')).toHaveLength(1)
    expect(mixedWrapper.find('[data-testid="doctor-check-steam_cloud_status"]').exists()).toBe(false)

    await mixedWrapper.get('[data-testid="doctor-filter-all"]').trigger('click')
    expect(mixedWrapper.findAll('.check-row')).toHaveLength(10)
    expect(mixedWrapper.find('[data-testid="doctor-check-steam_cloud_status"]').exists()).toBe(true)
  })

  it('renders display_mode_compat (warning) and windows_mouse_settings (suggestion) under environment group with natural Chinese evidence', async () => {
    const checks: DoctorCheckItem[] = [
      ...createAllPassChecks(),
      {
        id: 'display_mode_compat',
        category: 'environment',
        name: '显示模式兼容性',
        status: 'warning',
        summary: '当前显示器在 1280x960 下不支持 360Hz（最高 240Hz）',
        evidence: ['1280x960 @ 360Hz', '最高 240Hz'],
        action_kind: '',
        action_target: '',
      },
      {
        id: 'windows_mouse_settings',
        category: 'environment',
        name: 'Windows 鼠标设置',
        status: 'suggestion',
        summary: '已开启「提高指针精确度」（鼠标加速），可能影响压枪与拉枪肌肉记忆；当前指针速度为 12（非标准 6/11 = 10）',
        evidence: ['EPP: 已开启', '指针速度: 12（建议 10 / 6/11）'],
        action_kind: '',
        action_target: '',
      },
    ]

    const report: DoctorReport = {
      warning_count: 1,
      suggestion_count: 1,
      passed_count: 9,
      healthy: false,
      findings: [],
      checks,
    }

    const wrapper = mount(ConfigDoctorPanel, {
      props: { accountId: '123456789', report, loading: false },
    })

    // Defaults to abnormal-only and shows only the environment category with both checks
    const envGroup = wrapper.get('[data-testid="doctor-category-environment"]')
    expect(envGroup.text()).toContain('运行环境')
    expect(envGroup.text()).toContain('1 警告')
    expect(envGroup.text()).toContain('1 建议')
    expect(wrapper.findAll('.check-row')).toHaveLength(2)

    const displayRow = envGroup.get('[data-testid="doctor-check-display_mode_compat"]')
    expect(displayRow.classes()).toContain('status-warning')
    expect(displayRow.text()).toContain('显示模式兼容性')
    expect(displayRow.text()).toContain('警告')
    expect(displayRow.text()).toContain('不支持 360Hz')
    expect(displayRow.get('[data-testid="doctor-evidence-display_mode_compat"]').text()).toContain('配置模式：1280x960 @ 360Hz')
    expect(displayRow.get('[data-testid="doctor-evidence-display_mode_compat"]').text()).toContain('显示器最高 240Hz')
    expect(displayRow.find('[data-testid="doctor-fix-display_mode_compat"]').exists()).toBe(false)

    const mouseRow = envGroup.get('[data-testid="doctor-check-windows_mouse_settings"]')
    expect(mouseRow.classes()).toContain('status-suggestion')
    expect(mouseRow.text()).toContain('Windows 鼠标设置')
    expect(mouseRow.text()).toContain('建议')
    expect(mouseRow.get('[data-testid="doctor-evidence-windows_mouse_settings"]').text()).toContain('提高指针精确度：已开启')
    expect(mouseRow.get('[data-testid="doctor-evidence-windows_mouse_settings"]').text()).toContain('指针速度：12（建议 10 / 6/11）')
    expect(mouseRow.find('[data-testid="doctor-fix-windows_mouse_settings"]').exists()).toBe(false)

    // Switch to all checks and verify total count includes both environment checks
    await wrapper.get('[data-testid="doctor-filter-all"]').trigger('click')
    expect(wrapper.findAll('.check-row')).toHaveLength(11)
  })
})
